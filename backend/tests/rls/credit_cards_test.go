package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Credit Card Manager records are owner-only: nobody else reads, changes or
// adds to them; nobody can manage someone else's account (or an account
// that is not a credit card) as a card; the API role never deletes cards,
// statements, revisions, fee tags or card EMIs (history is kept), never
// rewrites a revision or an EMI, and never writes a reminder marker.
func TestCreditCardsAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Card Owner")
	b := env.CreateUser(t, "Card Stranger")
	card, bank, txID, stmt := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date, statement_day, payment_due_day)
		values ($1,$2,'Regalia','credit_card','INR',current_date,15,5)`, card, a.ID)
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Bank','bank','INR',current_date)`,
		bank, a.ID)
	env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone)
		values ($1,$2,$3,'expense','outflow',50000,'INR',now(),current_date,'Asia/Kolkata')`, txID, a.ID, card)
	env.ExecWorker(t, `insert into credit_cards (account_id, user_id, apr_ppm) values ($1,$2,420000)`, card, a.ID)
	env.ExecWorker(t, `insert into card_statements (id, account_id, user_id, cycle_start, statement_date, statement_amount_minor, minimum_due_minor, due_date)
		values ($1,$2,$3,current_date - 30,current_date - 1,50000,5000,current_date + 20)`, stmt, card, a.ID)
	env.ExecWorker(t, `insert into card_statement_revisions (statement_id, user_id, revision, change, statement_amount_minor, minimum_due_minor, due_date)
		values ($1,$2,1,'recorded',50000,5000,current_date + 20)`, stmt, a.ID)
	env.ExecWorker(t, `insert into card_fees (account_id, user_id, transaction_id, kind) values ($1,$2,$3,'late_fee')`, card, a.ID, txID)
	env.ExecWorker(t, `insert into card_emis (account_id, user_id, transaction_id, kind, tenure_months) values ($1,$2,$3,'no_cost',6)`, card, a.ID, txID)
	env.ExecWorker(t, `insert into card_reminders (account_id, user_id, kind, statement_date) values ($1,$2,'due_soon',current_date - 1)`, card, a.ID)

	tables := []string{"credit_cards", "card_statements", "card_statement_revisions", "card_fees", "card_emis", "card_reminders"}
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
		// History is kept: the API role cannot delete.
		if _, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil {
			t.Fatalf("the owner deleted from %s through the API role", tbl)
		}
	}
	// Revisions and EMIs are append-only; reminder markers are the worker's.
	for _, q := range []string{`update card_statement_revisions set statement_amount_minor = 1 where user_id = $1`,
		`update card_emis set tenure_months = 3 where user_id = $1`} {
		if _, err := execAsUser(env, a.ID, q, a.ID); err == nil {
			t.Fatalf("the owner rewrote history: %s", q)
		}
	}
	if _, err := execAsUser(env, a.ID, `insert into card_reminders (account_id, user_id, kind, statement_date) values ($1,$2,'overdue',current_date)`,
		card, a.ID); err == nil {
		t.Fatal("the API role wrote a reminder marker")
	}
	// Nobody manages someone else's account, and only credit cards are cards.
	if _, err := execAsUser(env, b.ID, `insert into credit_cards (account_id, user_id) values ($1,$2)`, card, b.ID); err == nil {
		t.Fatal("a stranger managed the owner's card")
	}
	if _, err := execAsUser(env, a.ID, `insert into credit_cards (account_id, user_id) values ($1,$2)`, bank, a.ID); err == nil {
		t.Fatal("a bank account became a card")
	}
	// A stranger cannot attach rows to the owner's card.
	for _, q := range []string{
		`insert into card_statements (account_id, user_id, cycle_start, statement_date, statement_amount_minor, minimum_due_minor, due_date)
			values ($1,$2,current_date - 60,current_date - 31,1,1,current_date)`,
		`insert into card_fees (account_id, user_id, transaction_id, kind) values ($1,$2,'` + txID.String() + `','gst')`,
	} {
		if _, err := execAsUser(env, b.ID, q, card, b.ID); err == nil {
			t.Fatalf("a stranger added to the owner's card: %s", q)
		}
	}
	// Statement figures are checked: the minimum never exceeds the amount.
	if _, err := execAsUser(env, a.ID, `update card_statements set minimum_due_minor = 60000 where id = $1`, stmt); err == nil {
		t.Fatal("a minimum due above the statement amount was stored")
	}
}
