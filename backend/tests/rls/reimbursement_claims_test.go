package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Reimbursement Claims records are owner-only: nobody else reads, changes
// or adds to them; the API role never deletes claims, payments, history,
// packs or reminder markers, never writes reminder markers, removes only a
// draft's items; an expense is in at most one live claim item; and a
// claimed expense keeps its amount and status on every path.
func TestReimbursementClaimsAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Claim Owner")
	b := env.CreateUser(t, "Claim Stranger")
	acct, txID, txB, payer, claim := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Bank','savings','INR',current_date)`, acct, a.ID)
	env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone)
		values ($1,$2,$3,'expense','outflow',50000,'INR',now(),current_date,'UTC')`, txID, a.ID, acct)
	acctB := uuid.New()
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'B','savings','INR',current_date)`, acctB, b.ID)
	env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone)
		values ($1,$2,$3,'expense','outflow',100,'INR',now(),current_date,'UTC')`, txB, b.ID, acctB)
	env.ExecWorker(t, `insert into reimbursement_settings (user_id) values ($1)`, a.ID)
	env.ExecWorker(t, `insert into reimbursement_payers (id, user_id, name, name_key) values ($1,$2,'Acme','acme')`, payer, a.ID)
	env.ExecWorker(t, `insert into reimbursable_expenses (transaction_id, user_id, payer_id) values ($1,$2,$3)`, txID, a.ID, payer)
	env.ExecWorker(t, `insert into reimbursement_claims (id, user_id, payer_id, title, currency, status, submitted_on) values ($1,$2,$3,'Trip','INR','submitted',current_date)`,
		claim, a.ID, payer)
	env.ExecWorker(t, `insert into reimbursement_claim_items (claim_id, user_id, transaction_id, spent_on, expense_amount_minor, expense_currency, claim_amount_minor)
		values ($1,$2,$3,current_date,50000,'INR',50000)`, claim, a.ID, txID)
	env.ExecWorker(t, `insert into reimbursement_claim_payments (claim_id, user_id, amount_minor, received_on, origin) values ($1,$2,100,current_date,'recorded')`, claim, a.ID)
	env.ExecWorker(t, `insert into reimbursement_claim_events (claim_id, user_id, kind) values ($1,$2,'created')`, claim, a.ID)
	env.ExecWorker(t, `insert into reimbursement_claim_packs (claim_id, user_id, parts, expires_at) values ($1,$2,'{}',now() + interval '1 day')`, claim, a.ID)
	env.ExecWorker(t, `insert into reimbursement_claim_reminders (claim_id, user_id, kind, due_key) values ($1,$2,'waiting_30d','2030-01-01')`, claim, a.ID)

	tables := []string{"reimbursement_settings", "reimbursement_payers", "reimbursable_expenses", "reimbursement_claims", "reimbursement_claim_items",
		"reimbursement_claim_payments", "reimbursement_claim_events", "reimbursement_claim_packs", "reimbursement_claim_reminders"}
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
	// History is kept: the API role cannot delete it.
	for _, tbl := range []string{"reimbursement_claims", "reimbursement_claim_payments", "reimbursement_claim_events", "reimbursement_claim_packs",
		"reimbursement_claim_reminders", "reimbursement_payers", "reimbursement_settings"} {
		if n, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("the owner deleted from %s through the API role", tbl)
		}
	}
	// A submitted claim's items stay; marks of claimed expenses stay.
	if n, _ := execAsUser(env, a.ID, `delete from reimbursement_claim_items where claim_id = $1`, claim); n != 0 {
		t.Fatal("a submitted claim's item was deleted")
	}
	if n, _ := execAsUser(env, a.ID, `delete from reimbursable_expenses where transaction_id = $1`, txID); n != 0 {
		t.Fatal("the mark of a claimed expense was deleted")
	}
	// Reminder markers are the worker's.
	if _, err := execAsUser(env, a.ID, `insert into reimbursement_claim_reminders (claim_id, user_id, kind, due_key) values ($1,$2,'waiting_30d','x')`,
		claim, a.ID); err == nil {
		t.Fatal("the API role wrote a reminder marker")
	}
	// Nobody adds to someone else's claim, nor claims someone else's transaction.
	if _, err := execAsUser(env, b.ID, `insert into reimbursement_claim_events (claim_id, user_id, kind) values ($1,$2,'edited')`, claim, b.ID); err == nil {
		t.Fatal("a stranger added to the owner's claim")
	}
	if _, err := execAsUser(env, a.ID, `insert into reimbursable_expenses (transaction_id, user_id, payer_id) values ($1,$2,$3)`, txB, a.ID, payer); err == nil {
		t.Fatal("the owner marked a stranger's transaction")
	}
	// One live claim item per expense.
	other := uuid.New()
	env.ExecWorker(t, `insert into reimbursement_claims (id, user_id, payer_id, title, currency) values ($1,$2,$3,'Again','INR')`, other, a.ID, payer)
	if _, err := execAsUser(env, a.ID, `insert into reimbursement_claim_items (claim_id, user_id, transaction_id, spent_on, expense_amount_minor, expense_currency,
		claim_amount_minor) values ($1,$2,$3,current_date,50000,'INR',50000)`, other, a.ID, txID); err == nil {
		t.Fatal("an expense went into a second live claim item")
	}
	// The guard: a claimed expense keeps its amount and is never voided.
	if _, err := execAsUser(env, a.ID, `update transactions set amount_minor = 40000 where id = $1`, txID); err == nil {
		t.Fatal("a claimed expense changed amount")
	}
	if _, err := execAsUser(env, a.ID, `update transactions set status = 'voided', deleted_at = now() where id = $1`, txID); err == nil {
		t.Fatal("a claimed expense was voided")
	}
	if n, err := execAsUser(env, a.ID, `update transactions set description = 'still fine' where id = $1`, txID); err != nil || n != 1 {
		t.Fatalf("a description edit was refused: %v", err)
	}
	if _, err := execAsUser(env, a.ID, `update transactions set type = 'income', direction = 'inflow' where id = $1`, txID); err == nil {
		t.Fatal("a claimed expense changed type")
	}
	if _, err := execAsUser(env, a.ID, `insert into transactions (user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone,
		original_transaction_id) values ($1,$2,'refund','inflow',100,'INR',now(),current_date,'UTC',$3)`, a.ID, acct, txID); err == nil {
		t.Fatal("a refund was added to a claimed expense")
	}
	// The claim figures on transactions (ADR-060) are as private as the rest
	// of the row: nobody else reads or writes them.
	env.ExecWorker(t, `update transactions set claim_reimbursed_minor = 100 where id = $1`, txID)
	if n := countAsUser(t, env, b.ID, `select count(*) from transactions where id = $1 and claim_reimbursed_minor > 0`, txID); n != 0 {
		t.Fatal("a stranger reads a claimed expense's reimbursed amount")
	}
	if n, err := execAsUser(env, b.ID, `update transactions set claim_reimbursed_minor = 0, claim_settled_minor = 0 where id = $1`, txID); err == nil && n != 0 {
		t.Fatal("a stranger changed a transaction's claim figures")
	}
	// The figures stay consistent with the row: only a reimbursement settles
	// claims.
	if _, err := execAsUser(env, b.ID, `update transactions set claim_settled_minor = 1 where id = $1`, txB); err == nil {
		t.Fatal("an expense was marked as settling claims")
	}
}
