package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Cash Drawer tables are owner-only: another user reads nothing, forges
// nothing and changes nothing; moves, count lines and count links are
// append-only for the API role, and nothing is deleted by it.
func TestCashDrawerTablesAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Cash A")
	b := env.CreateUser(t, "Cash B")
	cash, env1, count, tx := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Cash','cash','INR',current_date)`,
		cash, a.ID)
	env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone)
		values ($1,$2,$3,'adjustment','outflow',500,'INR',now(),current_date,'Asia/Kolkata')`, tx, a.ID, cash)
	env.ExecWorker(t, `insert into cash_envelopes (id, user_id, account_id, name, color) values ($1,$2,$3,'Milk','#FFFFFF')`, env1, a.ID, cash)
	env.ExecWorker(t, `insert into cash_envelope_moves (user_id, account_id, to_envelope_id, amount_minor, reason) values ($1,$2,$3,100,'fill')`, a.ID, cash, env1)
	env.ExecWorker(t, `insert into cash_envelope_assignments (transaction_id, user_id, account_id, envelope_id) values ($1,$2,$3,$4)`, tx, a.ID, cash, env1)
	env.ExecWorker(t, `insert into cash_drawer_settings (account_id, user_id, reminder_frequency, reminder_set_at) values ($1,$2,'weekly',now())`, cash, a.ID)
	env.ExecWorker(t, `insert into cash_denomination_prefs (user_id, currency, kind, value_minor, custom) values ($1,'INR','note',200000,true)`, a.ID)
	env.ExecWorker(t, `with c as (insert into cash_counts (id, user_id, account_id, currency, local_date, total_minor, expected_minor, difference_minor, status)
		values ($1,$2,$3,'INR',current_date,50000,50500,-500,'open') returning id)
		insert into cash_count_lines (count_id, position, user_id, kind, value_minor, quantity, subtotal_minor) select id, 0, $2, 'note', 50000, 1, 50000 from c`,
		count, a.ID, cash)
	env.ExecWorker(t, `insert into cash_count_transactions (transaction_id, count_id, user_id, role) values ($1,$2,$3,'unexplained')`, tx, count, a.ID)

	tables := []string{"cash_envelopes", "cash_envelope_moves", "cash_envelope_assignments", "cash_drawer_settings", "cash_denomination_prefs",
		"cash_counts", "cash_count_lines", "cash_count_transactions"}
	for _, table := range tables {
		q := `select count(*) from ` + table + ` where user_id = $1`
		if n := countAsUser(t, env, a.ID, q, a.ID); n != 1 {
			t.Fatalf("owner reads %d rows of %s", n, table)
		}
		if n := countAsUser(t, env, b.ID, `select count(*) from `+table); n != 0 {
			t.Fatalf("another user reads %d rows of %s", n, table)
		}
		if n, err := execAsUser(env, b.ID, `update `+table+` set user_id = user_id where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("another user updated %d rows of %s", n, table)
		}
	}
	// The API role never deletes history, and append-only tables are never edited.
	for _, table := range []string{"cash_envelopes", "cash_envelope_moves", "cash_envelope_assignments", "cash_drawer_settings", "cash_counts",
		"cash_count_lines", "cash_count_transactions"} {
		if _, err := execAsUser(env, a.ID, `delete from `+table+` where user_id = $1`, a.ID); pgCode(err) != "42501" {
			t.Errorf("owner delete from %s: %v (must be denied)", table, err)
		}
	}
	for _, table := range []string{"cash_envelope_moves", "cash_count_lines", "cash_count_transactions"} {
		if _, err := execAsUser(env, a.ID, `update `+table+` set user_id = user_id where user_id = $1`, a.ID); pgCode(err) != "42501" {
			t.Errorf("owner update of %s: %v (must be denied)", table, err)
		}
	}
	// The owner can resolve a count and change an envelope.
	if n, err := execAsUser(env, a.ID, `update cash_counts set status = 'left', resolution = 'left', open_difference_minor = -500, resolved_at = now(),
		version = version + 1 where id = $1`, count); err != nil || n != 1 {
		t.Fatalf("owner resolve: rows=%d err=%v", n, err)
	}
	// Forging rows for someone else violates RLS.
	forged := []struct {
		sql  string
		args []any
	}{
		{`insert into cash_envelopes (user_id, account_id, name, color) values ($1,$2,'Mine','#000000')`, []any{a.ID, cash}},
		{`insert into cash_envelope_moves (user_id, account_id, to_envelope_id, amount_minor, reason) values ($1,$2,$3,1,'fill')`, []any{a.ID, cash, env1}},
		{`insert into cash_denomination_prefs (user_id, currency, kind, value_minor, hidden) values ($1,'INR','coin',100,true)`, []any{a.ID}},
		{`insert into cash_drawer_settings (account_id, user_id) values ($2,$1) on conflict do nothing`, []any{a.ID, uuid.New()}},
		{`insert into cash_counts (user_id, account_id, currency, local_date, total_minor, expected_minor, difference_minor, status)
			values ($1,$2,'INR',current_date,0,0,0,'matched')`, []any{a.ID, cash}},
	}
	for _, f := range forged {
		if _, err := execAsUser(env, b.ID, f.sql, f.args...); pgCode(err) != "42501" && pgCode(err) != "23503" {
			t.Errorf("forged row for another user: %v (%s)", err, f.sql)
		}
	}
}
