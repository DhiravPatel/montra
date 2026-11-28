package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Automation Rules tables are owner-only: another user reads nothing,
// forges nothing and changes nothing; versions and applications are
// append-only for the API role, and the API role deletes nothing. The
// envelope-undo helper clears only a choice a rule made, for its owner.
func TestAutomationTablesAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Auto A")
	b := env.CreateUser(t, "Auto B")
	acct, tx, rule, run, app, grp, cat := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Cash','cash','INR',current_date)`,
		acct, a.ID)
	env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone)
		values ($1,$2,$3,'expense','outflow',500,'INR',now(),current_date,'Asia/Kolkata')`, tx, a.ID, acct)
	env.ExecWorker(t, `insert into categories (id, user_id, name, kind) values ($1,$2,'Food','expense')`, cat, a.ID)
	env.ExecWorker(t, `insert into automation_rules (id, user_id, name, position, conditions, actions, sources)
		values ($1,$2,'R',0,'[{"field":"type","operator":"is","value":"expense"}]','[{"kind":"notify"}]','{manual}')`, rule, a.ID)
	env.ExecWorker(t, `insert into automation_rule_versions (rule_id, version, user_id, name, definition) values ($1,1,$2,'R','{}')`, rule, a.ID)
	env.ExecWorker(t, `insert into automation_runs (id, user_id, rule_id, rule_version, from_date, to_date, status) values ($1,$2,$3,1,current_date,current_date,'completed')`,
		run, a.ID, rule)
	env.ExecWorker(t, `insert into automation_applications (id, user_id, transaction_id, rule_id, rule_version, run_id, trigger_kind) values ($1,$2,$3,$4,1,$5,'apply')`,
		app, a.ID, tx, rule, run)
	env.ExecWorker(t, `insert into automation_changes (application_id, user_id, transaction_id, field, old_value, new_value)
		values ($1,$2,$3,'category','{}',jsonb_build_object('id',$4::text))`, app, a.ID, tx, cat)
	env.ExecWorker(t, `insert into automation_manual_fields (transaction_id, field, user_id) values ($1,'notes',$2)`, tx, a.ID)
	env.ExecWorker(t, `insert into groups (id, name, group_type, base_currency, timezone, created_by) values ($1,'G','friends','INR','Asia/Kolkata',$2)`, grp, a.ID)
	env.ExecWorker(t, `insert into automation_suggestions (user_id, transaction_id, application_id, rule_id, group_id) values ($1,$2,$3,$4,$5)`,
		a.ID, tx, app, rule, grp)

	tables := []string{"automation_rules", "automation_rule_versions", "automation_runs", "automation_applications", "automation_changes",
		"automation_suggestions", "automation_manual_fields"}
	for _, table := range tables {
		if n := countAsUser(t, env, a.ID, `select count(*) from `+table+` where user_id = $1`, a.ID); n != 1 {
			t.Fatalf("owner reads %d rows of %s", n, table)
		}
		if n := countAsUser(t, env, b.ID, `select count(*) from `+table); n != 0 {
			t.Fatalf("another user reads %d rows of %s", n, table)
		}
		if n, err := execAsUser(env, b.ID, `update `+table+` set user_id = user_id where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("another user updated %d rows of %s", n, table)
		}
		if _, err := execAsUser(env, a.ID, `delete from `+table+` where user_id = $1`, a.ID); pgCode(err) != "42501" {
			t.Errorf("owner delete from %s: %v (must be denied)", table, err)
		}
	}
	for _, table := range []string{"automation_rule_versions", "automation_applications"} {
		if _, err := execAsUser(env, a.ID, `update `+table+` set user_id = user_id where user_id = $1`, a.ID); pgCode(err) != "42501" {
			t.Errorf("owner update of %s: %v (must be denied: append-only)", table, err)
		}
	}
	// The owner can edit a rule and mark a change undone.
	if n, err := execAsUser(env, a.ID, `update automation_rules set enabled = false, version = version + 1 where id = $1`, rule); err != nil || n != 1 {
		t.Fatalf("owner edit: rows=%d err=%v", n, err)
	}
	if n, err := execAsUser(env, a.ID, `update automation_changes set undone_at = now() where application_id = $1`, app); err != nil || n != 1 {
		t.Fatalf("owner undo mark: rows=%d err=%v", n, err)
	}
	// Forging rows for someone else violates RLS.
	forged := []struct {
		sql  string
		args []any
	}{
		{`insert into automation_rules (user_id, name, conditions, actions, sources) values ($1,'X','[{}]','[{}]','{manual}')`, []any{a.ID}},
		{`insert into automation_manual_fields (transaction_id, field, user_id) values ($2,'category',$1)`, []any{a.ID, tx}},
		{`insert into automation_suggestions (user_id, transaction_id, group_id) values ($1,$2,$3)`, []any{a.ID, tx, grp}},
	}
	for _, f := range forged {
		if _, err := execAsUser(env, b.ID, f.sql, f.args...); pgCode(err) != "42501" && pgCode(err) != "23503" {
			t.Errorf("forged row for another user: %v (%s)", err, f.sql)
		}
	}
	// The envelope-undo helper refuses anyone but the owner, and anything
	// a rule did not choose.
	env.ExecWorker(t, `insert into cash_envelope_assignments (transaction_id, user_id, account_id, envelope_id) values ($1,$2,$3,null)`, tx, a.ID, acct)
	clear := func(user uuid.UUID) bool {
		t.Helper()
		var ok bool
		if n := countAsUser(t, env, user, `select case when montra.automation_clear_cash_envelope($1) then 1 else 0 end`, tx); n == 1 {
			ok = true
		}
		return ok
	}
	if clear(b.ID) || clear(a.ID) {
		t.Fatal("no rule chose this envelope: the helper must refuse")
	}
	env.ExecWorker(t, `insert into automation_changes (application_id, user_id, transaction_id, field, old_value, new_value)
		values ($1,$2,$3,'envelope','{}','{"explicit":true}')`, app, a.ID, tx)
	if clear(b.ID) {
		t.Fatal("another user cleared the owner's envelope choice")
	}
	if !clear(a.ID) {
		t.Fatal("the owner's undo must clear the choice a rule made")
	}
}
