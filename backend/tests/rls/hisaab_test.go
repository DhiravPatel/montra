package rls_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/dbtest"
)

// Household Help and Daily Hisaab is owner-only: nobody else reads,
// changes, deletes or adds to an item, its rates, its days or its money.
// Rates, days and money can only hang off the owner's own item, an entry
// can only link the owner's own transaction, entries are never edited, and
// everything goes with the item.
func TestHisaabIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Hisaab Owner")
	b := env.CreateUser(t, "Hisaab Stranger")
	item := uuid.New()
	env.ExecWorker(t, `insert into hisaab_items (id, user_id, kind, role, label, currency, pay_basis, work_days, start_on)
		values ($1,$2,'helper','cook','Cook','INR','monthly',63,current_date - 30)`, item, a.ID)
	env.ExecWorker(t, `insert into hisaab_rates (item_id, user_id, effective_from, amount_minor) values ($1,$2,current_date - 30,600000)`, item, a.ID)
	env.ExecWorker(t, `insert into hisaab_days (item_id, user_id, day, status) values ($1,$2,current_date - 2,'absent')`, item, a.ID)
	env.ExecWorker(t, `insert into hisaab_entries (item_id, user_id, kind, month, on_date, amount_minor)
		values ($1,$2,'bonus',date_trunc('month', current_date)::date,current_date,100000)`, item, a.ID)

	tables := []string{"hisaab_items", "hisaab_rates", "hisaab_days", "hisaab_entries"}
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
	// Nothing can be added for the owner, nor hung off the owner's item by a stranger.
	if _, err := execAsUser(env, b.ID, `insert into hisaab_items (user_id, kind, role, label, currency, pay_basis, work_days, start_on)
		values ($1,'helper','maid','Fake','INR','monthly',1,current_date)`, a.ID); err == nil {
		t.Fatal("a stranger created an item for the owner")
	}
	for _, q := range []string{
		`insert into hisaab_rates (item_id, user_id, effective_from, amount_minor) values ($1,$2,current_date,1)`,
		`insert into hisaab_days (item_id, user_id, day, status) values ($1,$2,current_date,'absent')`,
		`insert into hisaab_entries (item_id, user_id, kind, month, on_date, amount_minor) values ($1,$2,'bonus',date_trunc('month', current_date)::date,current_date,1)`,
	} {
		if _, err := execAsUser(env, b.ID, q, item, b.ID); err == nil {
			t.Fatalf("a stranger attached to the owner's item: %s", q)
		}
	}
	// An entry can only link the person's own transaction.
	if _, err := execAsUser(env, a.ID, `insert into hisaab_entries (item_id, user_id, kind, month, on_date, amount_minor, transaction_id)
		values ($1,$2,'payment',date_trunc('month', current_date)::date,current_date,1,$3)`, item, a.ID, uuid.New()); err == nil {
		t.Fatal("an entry linked a transaction that is not the owner's")
	}
	// Entries are never edited, only removed.
	if n, err := execAsUser(env, a.ID, `update hisaab_entries set amount_minor = 1 where user_id = $1`, a.ID); err == nil && n != 0 {
		t.Fatal("the owner edited a money entry")
	}
	// The owner may delete the item; its rates, days and money go with it.
	if n, err := execAsUser(env, a.ID, `delete from hisaab_items where id = $1`, item); err != nil || n != 1 {
		t.Fatalf("the owner could not delete the item: %v (%d rows)", err, n)
	}
	for _, tbl := range tables[1:] {
		var left int
		if err := env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), `select count(*) from `+tbl+` where item_id = $1`, item).Scan(&left)
		}); err != nil {
			t.Fatal(err)
		}
		if left != 0 {
			t.Fatalf("%d rows of %s outlived their item", left, tbl)
		}
	}
}
