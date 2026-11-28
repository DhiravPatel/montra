package rls_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Import from Splitwise (000062, ADR-063): active members of the group read
// its import batches and rows; only admins create or change them; outsiders
// and former members read nothing and forge nothing; the app role never
// deletes them; the "changed" check answers only admins.
func TestSplitwiseImportVisibility(t *testing.T) {
	env := dbtest.Setup(t)
	owner := env.CreateUser(t, "SW Owner")
	member := env.CreateUser(t, "SW Member")
	outsider := env.CreateUser(t, "SW Outsider")
	former := env.CreateUser(t, "SW Former")
	g := uuid.New()
	env.ExecWorker(t, `insert into groups (id, created_by, name, group_type, base_currency, timezone) values ($1,$2,'Flat','roommates','INR','Asia/Kolkata')`, g, owner.ID)
	env.ExecWorker(t, `insert into group_members (group_id, user_id, role, status) values ($1,$2,'owner','active'),($1,$3,'member','active'),
		($1,$4,'admin','left')`, g, owner.ID, member.ID, former.ID)
	b, e := uuid.New(), uuid.New()
	sha := strings.Repeat("a", 64)
	env.ExecWorker(t, `insert into splitwise_import_batches (id, group_id, created_by, file_sha256, parser_version, status, imported_at, imported_by)
		values ($1,$2,$3,$4,'splitwise-csv-1','imported',now(),$3)`, b, g, owner.ID, sha)
	env.ExecWorker(t, `insert into group_expenses (id, group_id, created_by, description, amount_minor, currency, expense_date, split_method, split_input)
		values ($1,$2,$3,'Dinner',1000,'INR',current_date,'exact','{}')`, e, g, owner.ID)
	env.ExecWorker(t, `insert into splitwise_import_rows (batch_id, group_id, row_number, fingerprint, kind, expense_id) values ($1,$2,2,$3,'expense',$4)`,
		b, g, strings.Repeat("b", 64), e)

	for _, c := range []struct {
		user  uuid.UUID
		label string
		want  int
	}{{owner.ID, "owner", 1}, {member.ID, "member", 1}, {outsider.ID, "outsider", 0}, {former.ID, "former admin", 0}} {
		if n := countAsUser(t, env, c.user, `select count(*) from splitwise_import_batches where id = $1`, b); n != c.want {
			t.Errorf("%s reads the batch %d times, want %d", c.label, n, c.want)
		}
		if n := countAsUser(t, env, c.user, `select count(*) from splitwise_import_rows where batch_id = $1`, b); n != c.want {
			t.Errorf("%s reads the rows %d times, want %d", c.label, n, c.want)
		}
	}
	// Only admins change batches and rows; nobody deletes them.
	for _, u := range []uuid.UUID{member.ID, outsider.ID, former.ID} {
		if n, err := execAsUser(env, u, `update splitwise_import_batches set status = 'undone', undone_at = now() where id = $1`, b); err != nil || n != 0 {
			t.Errorf("non-admin update of a batch: rows=%d err=%v", n, err)
		}
		if n, err := execAsUser(env, u, `update splitwise_import_rows set active = false where batch_id = $1`, b); err != nil || n != 0 {
			t.Errorf("non-admin update of rows: rows=%d err=%v", n, err)
		}
		if _, err := execAsUser(env, u, `insert into splitwise_import_batches (group_id, created_by, file_sha256, parser_version) values ($1,$2,$3,'x')`,
			g, u, strings.Repeat("c", 64)); pgCode(err) != "42501" {
			t.Errorf("non-admin creating a batch: %v", err)
		}
		if _, err := execAsUser(env, u, `insert into splitwise_import_rows (batch_id, group_id, row_number, fingerprint, kind, expense_id)
			values ($1,$2,9,$3,'expense',$4)`, b, g, strings.Repeat("d", 64), e); pgCode(err) != "42501" {
			t.Errorf("non-admin forging a row: %v", err)
		}
	}
	if n, err := execAsUser(env, owner.ID, `update splitwise_import_rows set active = false where batch_id = $1`, b); err != nil || n != 1 {
		t.Errorf("admin update of rows: rows=%d err=%v", n, err)
	}
	if _, err := execAsUser(env, owner.ID, `insert into splitwise_import_batches (group_id, created_by, file_sha256, parser_version) values ($1,$2,$3,'x')`,
		g, member.ID, strings.Repeat("e", 64)); pgCode(err) != "42501" {
		t.Errorf("an admin creating a batch in someone else's name: %v", err)
	}
	if _, err := execAsUser(env, owner.ID, `delete from splitwise_import_batches where id = $1`, b); pgCode(err) != "42501" {
		t.Errorf("app role deleting a batch: %v", err)
	}
	// The changed check answers admins only (null for everyone else).
	if n := countAsUser(t, env, owner.ID, `select count(*) from (select montra.splitwise_batch_change($1) c) x where c = ''`, b); n != 1 {
		t.Errorf("admin change check: %d", n)
	}
	if n := countAsUser(t, env, member.ID, `select count(*) from (select montra.splitwise_batch_change($1) c) x where c is null`, b); n != 1 {
		t.Errorf("member change check should be null: %d", n)
	}
	env.ExecWorker(t, `update group_expenses set version = 2 where id = $1`, e)
	env.ExecWorker(t, `update splitwise_import_rows set active = true where batch_id = $1`, b)
	if n := countAsUser(t, env, owner.ID, `select count(*) from (select montra.splitwise_batch_change($1) c) x where c = 'expense_changed'`, b); n != 1 {
		t.Errorf("edited expense not detected: %d", n)
	}
	// Outsiders, former admins and unknown batches learn nothing either (the
	// same null as a member), and the function runs with a fixed search_path.
	for _, c := range []struct {
		user  uuid.UUID
		batch uuid.UUID
		label string
	}{{outsider.ID, b, "outsider"}, {former.ID, b, "former admin"}, {owner.ID, uuid.New(), "unknown batch"}} {
		if n := countAsUser(t, env, c.user, `select count(*) from (select montra.splitwise_batch_change($1) c) x where c is null`, c.batch); n != 1 {
			t.Errorf("%s change check should be null: %d", c.label, n)
		}
	}
	if n := countAsUser(t, env, owner.ID, `select count(*) from pg_proc where proname = 'splitwise_batch_change' and prosecdef
		and proconfig @> array['search_path=montra, pg_temp']`); n != 1 {
		t.Errorf("splitwise_batch_change must be security definer with a fixed search_path: %d", n)
	}
}
