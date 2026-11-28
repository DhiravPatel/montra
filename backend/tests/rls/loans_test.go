package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Loans & EMI Planner records are owner-only: nobody else reads, changes or
// adds to them; the API role never deletes loans, events, links, lender
// tables, the timeline or reminder markers (history is kept) and never
// writes a reminder marker; and a child row cannot point at someone
// else's loan.
func TestLoansAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Loan Owner")
	b := env.CreateUser(t, "Loan Stranger")
	acct, loan, txID := uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Home loan','loan','INR',current_date)`, acct, a.ID)
	env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone)
		values ($1,$2,$3,'income','inflow',2224400,'INR',now(),current_date,'Asia/Kolkata')`, txID, a.ID, acct)
	env.ExecWorker(t, `insert into loans (id, user_id, account_id, lender_label, loan_type, currency, principal_minor, annual_rate_ppm, start_on,
		first_due_on, emi_day, tenure_months) values ($1,$2,$3,'SBI','home','INR',200000000,85000,current_date - 40,current_date - 10,10,240)`, loan, a.ID, acct)
	env.ExecWorker(t, `insert into loan_events (loan_id, user_id, kind, effective_on, amount_minor, mode) values ($1,$2,'prepayment',current_date,100000,'reduce_tenure')`,
		loan, a.ID)
	env.ExecWorker(t, `insert into loan_installments (loan_id, user_id, number, due_on, kind, rate_ppm, emi_minor, opening_minor, installment_minor,
		interest_minor, principal_minor, closing_minor) values ($1,$2,1,current_date - 10,'installment',85000,1735647,200000000,1735647,1416667,318980,199681020)`,
		loan, a.ID)
	env.ExecWorker(t, `insert into loan_lender_rows (loan_id, user_id, revision, number, due_on, installment_minor, interest_minor, principal_minor)
		values ($1,$2,1,1,current_date - 10,1735647,1416667,318980)`, loan, a.ID)
	env.ExecWorker(t, `insert into loan_installment_links (loan_id, user_id, installment_number, transaction_id, amount_minor, source)
		values ($1,$2,1,$3,1735647,'manual')`, loan, a.ID, txID)
	env.ExecWorker(t, `insert into loan_timeline (loan_id, user_id, kind) values ($1,$2,'created')`, loan, a.ID)
	env.ExecWorker(t, `insert into loan_reminders (loan_id, user_id, kind, installment_number) values ($1,$2,'due_soon',2)`, loan, a.ID)
	env.ExecWorker(t, `insert into loan_planner_presets (user_id) values ($1)`, a.ID)

	tables := []string{"loans", "loan_events", "loan_installments", "loan_lender_rows", "loan_installment_links", "loan_timeline", "loan_reminders",
		"loan_planner_presets"}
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
	// History is kept: the API role cannot delete (the stored schedule is
	// derived and regenerated, so it may be replaced by its owner).
	for _, tbl := range []string{"loans", "loan_events", "loan_lender_rows", "loan_installment_links", "loan_timeline", "loan_reminders",
		"loan_planner_presets"} {
		if _, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil {
			t.Fatalf("the owner deleted from %s through the API role", tbl)
		}
	}
	if n, err := execAsUser(env, a.ID, `delete from loan_installments where loan_id = $1`, loan); err != nil || n != 1 {
		t.Fatalf("the owner cannot regenerate the schedule: %d %v", n, err)
	}
	// Lender tables and the timeline are append-only.
	for _, q := range []string{`update loan_lender_rows set interest_minor = interest_minor where loan_id = $1`,
		`update loan_timeline set kind = kind where loan_id = $1`} {
		if _, err := execAsUser(env, a.ID, q, loan); err == nil {
			t.Fatalf("the owner rewrote history: %s", q)
		}
	}
	// Reminder markers are written by the worker only.
	if _, err := execAsUser(env, a.ID, `insert into loan_reminders (loan_id, user_id, kind, installment_number) values ($1,$2,'overdue',3)`,
		loan, a.ID); err == nil {
		t.Fatal("the API role wrote a reminder marker")
	}
	// A stranger cannot attach rows to the owner's loan, nor create a loan for them.
	for _, q := range []string{
		`insert into loan_events (loan_id, user_id, kind, from_installment, rate_ppm, mode) values ($1,$2,'rate_change',2,90000,'keep_emi')`,
		`insert into loan_timeline (loan_id, user_id, kind) values ($1,$2,'archived')`,
		`insert into loan_installments (loan_id, user_id, number, due_on, kind, rate_ppm, emi_minor, opening_minor, installment_minor, interest_minor,
			principal_minor, closing_minor) values ($1,$2,9,current_date,'installment',1,1,1,1,0,1,0)`,
	} {
		if _, err := execAsUser(env, b.ID, q, loan, b.ID); err == nil {
			t.Fatalf("a stranger added to the owner's loan: %s", q)
		}
	}
	if _, err := execAsUser(env, b.ID, `insert into loans (user_id, account_id, lender_label, loan_type, currency, principal_minor, annual_rate_ppm,
		start_on, first_due_on, emi_day, tenure_months) values ($1,$2,'Fake','home','INR',1,0,current_date,current_date + 1,1,1)`, a.ID, acct); err == nil {
		t.Fatal("a stranger created a loan for the owner")
	}
	// Lender references are labels of at most 4 characters, never numbers.
	if _, err := execAsUser(env, a.ID, `update loans set lender_ref = '501000123456' where id = $1`, loan); err == nil {
		t.Fatal("a full lender reference was stored")
	}
}
