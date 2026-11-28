package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Investments & Net Worth records are owner-only: nobody else reads,
// changes or adds to them; the API role never deletes holdings, flows,
// values or settings (history is kept) and only reads reminder markers; a
// flow or value cannot be attached to someone else's holding; and a
// snapshot's total must equal its parts.
func TestInvestmentsAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Investment Owner")
	b := env.CreateUser(t, "Investment Stranger")
	holding := uuid.New()
	env.ExecWorker(t, `insert into investment_holdings (id, user_id, holding_type, label, currency, started_on, principal_minor, rate_ppm,
		compounding, tenure_months, tenure_days, maturity_date) values ($1,$2,'fd','FD','INR',current_date,100000,70000,'quarterly',12,0,current_date + 365)`,
		holding, a.ID)
	env.ExecWorker(t, `insert into investment_flows (holding_id, user_id, kind, flow_date, amount_minor, source) values ($1,$2,'invest',current_date,100000,'opening')`,
		holding, a.ID)
	env.ExecWorker(t, `insert into investment_values (holding_id, user_id, value_date, method, value_minor) values ($1,$2,current_date,'amount',100500)`,
		holding, a.ID)
	env.ExecWorker(t, `insert into investment_settings (user_id, value_reminder) values ($1, true)`, a.ID)
	env.ExecWorker(t, `insert into investment_reminders (user_id, kind, ref_id, due_key) values ($1,'maturity_30',$2,'2026-12-01')`, a.ID, holding)
	env.ExecWorker(t, `insert into net_worth_snapshots (user_id, snapshot_date, currency, accounts_assets_minor, accounts_liabilities_minor, holdings_minor,
		recorded_owed_to_me_minor, recorded_i_owe_minor, claims_receivable_minor, total_minor) values ($1,current_date,'INR',1000,100,500,10,5,20,1425)`, a.ID)

	tables := []string{"investment_holdings", "investment_flows", "investment_values", "investment_settings", "investment_reminders", "net_worth_snapshots"}
	for _, tbl := range tables {
		q := `select count(*) from ` + tbl + ` where user_id = $1`
		if n := countAsUser(t, env, a.ID, q, a.ID); n == 0 {
			t.Fatalf("owner reads nothing from %s", tbl)
		}
		if n := countAsUser(t, env, b.ID, q, a.ID); n != 0 {
			t.Fatalf("a stranger reads %d rows of %s", n, tbl)
		}
		if n, err := execAsUser(env, b.ID, `update `+tbl+` set user_id = user_id where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("a stranger updated %s", tbl)
		}
		if n, err := execAsUser(env, b.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("a stranger deleted from %s", tbl)
		}
	}
	// History is kept: the API role never deletes these (holdings are archived, flows and values voided).
	for _, tbl := range []string{"investment_holdings", "investment_flows", "investment_values", "investment_settings", "investment_reminders"} {
		if n, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("the owner deleted %d rows from %s through the API role", n, tbl)
		}
	}
	// Reminder markers are written by the worker only.
	if _, err := execAsUser(env, a.ID, `insert into investment_reminders (user_id, kind, ref_id, due_key) values ($1,'maturity_7',$2,'x')`,
		a.ID, holding); err == nil {
		t.Fatal("the owner wrote a reminder marker")
	}
	// A stranger cannot attach flows or values to the owner's holding, nor create records for the owner.
	for _, q := range []string{
		`insert into investment_flows (holding_id, user_id, kind, flow_date, amount_minor) values ($1,$2,'invest',current_date,1)`,
		`insert into investment_values (holding_id, user_id, value_date, method, value_minor) values ($1,$2,current_date,'amount',1)`,
	} {
		if _, err := execAsUser(env, b.ID, q, holding, b.ID); err == nil {
			t.Fatalf("a stranger added to the owner's holding: %s", q)
		}
	}
	if _, err := execAsUser(env, b.ID, `insert into investment_holdings (user_id, holding_type, label, currency, started_on)
		values ($1,'stock','Fake','INR',current_date)`, a.ID); err == nil {
		t.Fatal("a stranger created a holding for the owner")
	}
	// A snapshot's total equals its parts.
	if _, err := execAsUser(env, a.ID, `insert into net_worth_snapshots (user_id, snapshot_date, currency, accounts_assets_minor, accounts_liabilities_minor,
		holdings_minor, recorded_owed_to_me_minor, recorded_i_owe_minor, claims_receivable_minor, total_minor)
		values ($1,current_date - 1,'INR',1000,0,0,0,0,0,999)`, a.ID); err == nil {
		t.Fatal("a snapshot whose total differs from its parts was stored")
	}
	// Past snapshots are history: the API role may (re)take only the current
	// day (±1 day for time zones), never rewrite, backdate or delete older ones.
	env.ExecWorker(t, `insert into net_worth_snapshots (user_id, snapshot_date, currency, accounts_assets_minor, accounts_liabilities_minor, holdings_minor,
		recorded_owed_to_me_minor, recorded_i_owe_minor, claims_receivable_minor, total_minor) values ($1,current_date - 30,'INR',1000,0,0,0,0,0,1000)`, a.ID)
	if n, err := execAsUser(env, a.ID, `delete from net_worth_snapshots where user_id = $1 and snapshot_date < current_date - 2`, a.ID); err == nil && n != 0 {
		t.Fatal("the API role deleted a past snapshot")
	}
	if n, err := execAsUser(env, a.ID, `update net_worth_snapshots set total_minor = total_minor where user_id = $1 and snapshot_date < current_date - 2`,
		a.ID); err == nil && n != 0 {
		t.Fatal("the API role rewrote a past snapshot")
	}
	if _, err := execAsUser(env, a.ID, `insert into net_worth_snapshots (user_id, snapshot_date, currency, accounts_assets_minor, accounts_liabilities_minor,
		holdings_minor, recorded_owed_to_me_minor, recorded_i_owe_minor, claims_receivable_minor, total_minor)
		values ($1,current_date - 10,'USD',1,0,0,0,0,0,1)`, a.ID); err == nil {
		t.Fatal("the API role backdated a snapshot")
	}
	if n, err := execAsUser(env, a.ID, `delete from net_worth_snapshots where user_id = $1 and snapshot_date = current_date`, a.ID); err != nil || n != 1 {
		t.Fatalf("re-taking today: deleted %d (%v)", n, err)
	}
	// Labels only: the reference keeps at most 4 characters.
	if _, err := execAsUser(env, a.ID, `update investment_holdings set ref_last4 = '123456' where id = $1`, holding); err == nil {
		t.Fatal("a full reference number was stored")
	}
}
