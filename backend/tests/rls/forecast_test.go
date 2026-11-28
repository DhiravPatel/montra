package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Cash-flow Forecast records are owner-only: nobody else reads, changes or
// adds to them; a planned item or an account option cannot point at
// someone else's account, nor a planned item at someone else's
// transaction; the API role never deletes planned items (removed ones are
// kept) or settings, and only reads the worker's alert markers.
func TestForecastIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Forecast Owner")
	b := env.CreateUser(t, "Forecast Stranger")
	acctA, acctB, item, txB := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, x := range []struct {
		id, user uuid.UUID
	}{{acctA, a.ID}, {acctB, b.ID}} {
		env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Bank','bank','INR',current_date)`,
			x.id, x.user)
	}
	env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, status, amount_minor, currency, occurred_at, local_date, timezone, source)
		values ($1,$2,$3,'expense','outflow','posted',100,'INR',now(),current_date,'UTC','manual')`, txB, b.ID, acctB)
	env.ExecWorker(t, `insert into forecast_settings (user_id, horizon_days, alert_low_balance) values ($1, 60, true)`, a.ID)
	env.ExecWorker(t, `insert into forecast_account_settings (account_id, user_id, is_spending, buffer_minor) values ($1,$2,true,500000)`, acctA, a.ID)
	env.ExecWorker(t, `insert into forecast_planned_items (id, user_id, account_id, direction, label, amount_minor, currency, planned_on)
		values ($1,$2,$3,'expense','School fees',4000000,'INR',current_date + 8)`, item, a.ID, acctA)
	env.ExecWorker(t, `insert into forecast_low_alerts (user_id, account_id, stretch_start, stretch_end) values ($1,$2,current_date + 3,current_date + 6)`, a.ID, acctA)
	env.ExecWorker(t, `insert into forecast_alert_runs (user_id, run_date) values ($1, current_date)`, a.ID)

	tables := []string{"forecast_settings", "forecast_account_settings", "forecast_planned_items", "forecast_low_alerts", "forecast_alert_runs"}
	for _, tbl := range tables {
		q := `select count(*) from ` + tbl + ` where user_id = $1`
		if n := countAsUser(t, env, a.ID, q, a.ID); n != 1 {
			t.Fatalf("owner reads %d rows from %s", n, tbl)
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
	// History is kept: the API role never deletes planned items or settings, and never writes the worker's markers.
	for _, tbl := range []string{"forecast_planned_items", "forecast_settings", "forecast_low_alerts", "forecast_alert_runs"} {
		if n, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("the owner deleted %d rows from %s through the API role", n, tbl)
		}
	}
	if _, err := execAsUser(env, a.ID, `insert into forecast_low_alerts (user_id, account_id, stretch_start, stretch_end) values ($1,$2,current_date,current_date)`,
		a.ID, acctA); err == nil {
		t.Fatal("the owner wrote a low-alert marker")
	}
	if n, err := execAsUser(env, a.ID, `update forecast_alert_runs set run_date = current_date - 1 where user_id = $1`, a.ID); err == nil && n != 0 {
		t.Fatal("the owner rewrote the daily run marker")
	}
	// Nobody creates records for someone else.
	if _, err := execAsUser(env, b.ID, `insert into forecast_planned_items (user_id, account_id, direction, label, amount_minor, currency, planned_on)
		values ($1,$2,'expense','Fake',1,'INR',current_date)`, a.ID, acctA); err == nil {
		t.Fatal("a stranger created a planned item for the owner")
	}
	// A planned item or an account option cannot point at someone else's account.
	if _, err := execAsUser(env, b.ID, `insert into forecast_planned_items (user_id, account_id, direction, label, amount_minor, currency, planned_on)
		values ($1,$2,'expense','On your account',1,'INR',current_date)`, b.ID, acctA); err == nil {
		t.Fatal("a planned item was put on someone else's account")
	}
	if _, err := execAsUser(env, b.ID, `insert into forecast_account_settings (account_id, user_id, is_spending) values ($1,$2,true)`, acctA, b.ID); err == nil {
		t.Fatal("an account option was saved for someone else's account")
	}
	if n, err := execAsUser(env, a.ID, `update forecast_planned_items set account_id = $2 where id = $1`, item, acctB); err == nil && n != 0 {
		t.Fatal("a planned item was moved to someone else's account")
	}
	// A planned item cannot be linked to someone else's transaction.
	if n, err := execAsUser(env, a.ID, `update forecast_planned_items set status = 'done', done_at = now(), transaction_id = $2 where id = $1`, item, txB); err == nil && n != 0 {
		t.Fatal("a planned item was linked to someone else's transaction")
	}
	// The owner's own writes work: an option on their account, marking the item done, saving the settings again.
	if n, err := execAsUser(env, a.ID, `update forecast_planned_items set status = 'done', done_at = now() where id = $1`, item); err != nil || n != 1 {
		t.Fatalf("the owner could not mark their item done: %d, %v", n, err)
	}
	if n, err := execAsUser(env, a.ID, `delete from forecast_account_settings where user_id = $1`, a.ID); err != nil || n != 1 {
		t.Fatalf("saving the settings replaces the owner's rows: %d, %v", n, err)
	}
	// Shapes the database refuses: a horizon other than 30, 60 or 90; a negative buffer; done without done_at.
	if _, err := execAsUser(env, a.ID, `update forecast_settings set horizon_days = 45 where user_id = $1`, a.ID); err == nil {
		t.Fatal("a horizon of 45 days was stored")
	}
	if _, err := execAsUser(env, a.ID, `insert into forecast_account_settings (account_id, user_id, buffer_minor) values ($1,$2,-1)`, acctA, a.ID); err == nil {
		t.Fatal("a negative buffer was stored")
	}
	if _, err := execAsUser(env, a.ID, `update forecast_planned_items set done_at = null where id = $1`, item); err == nil {
		t.Fatal("a done item without done_at was stored")
	}
}
