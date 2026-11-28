package rls_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/dbtest"
)

// Money Health Check records are owner-only: nobody else reads, changes or
// adds to them; a liquid account or an essential category cannot point at
// someone else's account or category (and never at a card or a loan);
// snapshots are immutable, even for the worker, and the API role only
// adds manual ones.
func TestHealthCheckIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Health Owner")
	b := env.CreateUser(t, "Health Stranger")
	acctA, acctB, cardA, catA, catB, snap := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, x := range []struct {
		id, user uuid.UUID
		typ      string
	}{{acctA, a.ID, "bank"}, {acctB, b.ID, "bank"}, {cardA, a.ID, "credit_card"}} {
		env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Acct',$3,'INR',current_date)`,
			x.id, x.user, x.typ)
	}
	env.ExecWorker(t, `insert into categories (id, user_id, name, kind) values ($1,$2,'Rent A','expense'), ($3,$4,'Rent B','expense')`, catA, a.ID, catB, b.ID)
	env.ExecWorker(t, `insert into health_check_settings (user_id, liquid_source, notify_monthly) values ($1,'chosen',true)`, a.ID)
	env.ExecWorker(t, `insert into health_check_liquid_accounts (account_id, user_id) values ($1,$2)`, acctA, a.ID)
	env.ExecWorker(t, `insert into health_check_essential_categories (user_id, category_id) values ($1,$2)`, a.ID, catA)
	env.ExecWorker(t, `insert into health_check_activity (user_id) values ($1)`, a.ID)
	env.ExecWorker(t, `insert into health_check_snapshots (id, user_id, kind, taken_on, period_month, base_currency, good_count, shown_count, headline, measures)
		values ($1,$2,'monthly',current_date,date_trunc('month', current_date)::date,'INR',3,8,'{"good":3}','[]')`, snap, a.ID)

	tables := []string{"health_check_settings", "health_check_liquid_accounts", "health_check_essential_categories", "health_check_activity",
		"health_check_snapshots"}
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
	// Nobody creates records for someone else.
	for _, q := range []string{
		`insert into health_check_settings (user_id) values ($1)`,
		`insert into health_check_activity (user_id) values ($1)`,
	} {
		if _, err := execAsUser(env, b.ID, q, a.ID); err == nil {
			t.Fatalf("a stranger wrote %q for the owner", q)
		}
	}
	if _, err := execAsUser(env, b.ID, `insert into health_check_snapshots (user_id, kind, taken_on, base_currency, good_count, shown_count, headline, measures)
		values ($1,'manual',current_date,'INR',0,0,'{}','[]')`, a.ID); err == nil {
		t.Fatal("a stranger saved a snapshot for the owner")
	}
	// Choices point only at the person's own asset accounts and categories.
	if _, err := execAsUser(env, b.ID, `insert into health_check_liquid_accounts (account_id, user_id) values ($1,$2)`, acctA, b.ID); err == nil {
		t.Fatal("someone else's account was chosen as liquid")
	}
	if _, err := execAsUser(env, a.ID, `insert into health_check_liquid_accounts (account_id, user_id) values ($1,$2)`, cardA, a.ID); err == nil {
		t.Fatal("a credit card was stored as liquid")
	}
	if _, err := execAsUser(env, a.ID, `insert into health_check_essential_categories (user_id, category_id) values ($1,$2)`, a.ID, catB); err == nil {
		t.Fatal("someone else's category was chosen as essential")
	}
	// Snapshots: the API role adds manual ones only, never changes or deletes one.
	if _, err := execAsUser(env, a.ID, `insert into health_check_snapshots (user_id, kind, taken_on, period_month, base_currency, good_count, shown_count, headline, measures)
		values ($1,'monthly',current_date - 40,date_trunc('month', current_date - 40)::date,'INR',0,0,'{}','[]')`, a.ID); err == nil {
		t.Fatal("the API role saved a monthly snapshot")
	}
	if n, err := execAsUser(env, a.ID, `insert into health_check_snapshots (user_id, kind, taken_on, base_currency, good_count, shown_count, headline, measures)
		values ($1,'manual',current_date,'INR',2,8,'{}','[]')`, a.ID); err != nil || n != 1 {
		t.Fatalf("the owner could not save a manual snapshot: %d, %v", n, err)
	}
	// At most one manual snapshot a day.
	if _, err := execAsUser(env, a.ID, `insert into health_check_snapshots (user_id, kind, taken_on, base_currency, good_count, shown_count, headline, measures)
		values ($1,'manual',current_date,'INR',2,8,'{}','[]')`, a.ID); err == nil {
		t.Fatal("a second manual snapshot was saved on the same day")
	}
	if n, err := execAsUser(env, a.ID, `update health_check_snapshots set good_count = 8 where user_id = $1`, a.ID); err == nil && n != 0 {
		t.Fatal("the owner changed a snapshot")
	}
	if n, err := execAsUser(env, a.ID, `delete from health_check_snapshots where user_id = $1`, a.ID); err == nil && n != 0 {
		t.Fatal("the owner deleted a snapshot through the API role")
	}
	// Immutable even for the worker (the trigger), which may only delete them with the account.
	err := env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `update health_check_snapshots set good_count = 0 where id = $1`, snap)
		return err
	})
	if err == nil {
		t.Fatal("the worker changed a snapshot")
	}
	// The owner's own writes work: settings, liquid choices and essential choices are replaced on save.
	if n, err := execAsUser(env, a.ID, `update health_check_settings set notify_monthly = false, version = version + 1 where user_id = $1`, a.ID); err != nil || n != 1 {
		t.Fatalf("the owner could not save settings: %d, %v", n, err)
	}
	for _, tbl := range []string{"health_check_liquid_accounts", "health_check_essential_categories"} {
		if n, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err != nil || n != 1 {
			t.Fatalf("saving replaces the owner's %s: %d, %v", tbl, n, err)
		}
	}
	// Shapes the database refuses.
	if _, err := execAsUser(env, a.ID, `update health_check_settings set hidden_measures = array['score'] where user_id = $1`, a.ID); err == nil {
		t.Fatal("an unknown hidden measure was stored")
	}
	if _, err := execAsUser(env, a.ID, `update health_check_settings set liquid_source = 'some' where user_id = $1`, a.ID); err == nil {
		t.Fatal("an unknown liquid source was stored")
	}
}
