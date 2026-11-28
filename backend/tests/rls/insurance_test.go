package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Insurance Tracker records are owner-only: nobody else reads, changes,
// deletes or adds to them. The API role keeps history (it never deletes
// terms, payments or settings, and only reads reminder markers), cannot
// link someone else's transaction or file, and never stores more than the
// last 4 characters of a policy number.
func TestInsuranceIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Policy Owner")
	b := env.CreateUser(t, "Policy Stranger")
	policy, claim := uuid.New(), uuid.New()
	acct := func(user uuid.UUID) uuid.UUID {
		id := uuid.New()
		env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Bank','bank','INR',current_date)`, id, user)
		return id
	}
	tx := func(user, account uuid.UUID) uuid.UUID {
		id := uuid.New()
		env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, status, amount_minor, currency, occurred_at, local_date, timezone)
			values ($1,$2,$3,'expense','outflow','posted',150000,'INR',now(),current_date,'UTC')`, id, user, account)
		return id
	}
	file := func(user uuid.UUID, purpose string) uuid.UUID {
		id := uuid.New()
		env.ExecWorker(t, `insert into files (id, owner_user_id, purpose, status, storage_area, provider, bucket, object_key)
			values ($1,$2,$3,'ready','private','local_disk','private',$4)`, id, user, purpose, uuid.NewString())
		return id
	}
	aTx, bTx := tx(a.ID, acct(a.ID)), tx(b.ID, acct(b.ID))
	aTx2 := tx(a.ID, acct(a.ID))
	aFile, bFile, aReceipt := file(a.ID, "insurance_document"), file(b.ID, "insurance_document"), file(a.ID, "receipt")

	env.ExecWorker(t, `insert into insurance_policies (id, user_id, kind, label, currency, ref_last4) values ($1,$2,'health','Floater','INR','4321')`,
		policy, a.ID)
	env.ExecWorker(t, `insert into insurance_policy_terms (policy_id, user_id, term_no, start_on, end_on, cover_minor, premium_minor, frequency,
		first_due_on) values ($1,$2,1,current_date - 30,current_date + 335,50000000,150000,'yearly',current_date - 30)`, policy, a.ID)
	env.ExecWorker(t, `insert into insurance_premium_payments (policy_id, user_id, term_no, due_on, amount_minor, paid_on, transaction_id)
		values ($1,$2,1,current_date - 30,150000,current_date,$3)`, policy, a.ID, aTx)
	env.ExecWorker(t, `insert into insurance_policy_documents (policy_id, user_id, file_id) values ($1,$2,$3)`, policy, a.ID, aFile)
	env.ExecWorker(t, `insert into insurance_claims (id, policy_id, user_id, claim_date, what_for, claimed_minor) values ($1,$2,$3,current_date,'Surgery',100)`,
		claim, policy, a.ID)
	env.ExecWorker(t, `insert into insurance_claim_documents (claim_id, user_id, file_id) values ($1,$2,$3)`, claim, a.ID, aFile)
	env.ExecWorker(t, `insert into insurance_cover_targets (user_id, cover_kind, currency, target_minor) values ($1,'health','INR',70000000)`, a.ID)
	env.ExecWorker(t, `insert into insurance_settings (user_id, remind_in_grace) values ($1, false)`, a.ID)
	env.ExecWorker(t, `insert into insurance_reminders (user_id, kind, ref_id, due_key) values ($1,'premium_due_7',$2,'2026-12-01')`, a.ID, policy)

	tables := []string{"insurance_policies", "insurance_policy_terms", "insurance_premium_payments", "insurance_policy_documents", "insurance_claims",
		"insurance_claim_documents", "insurance_cover_targets", "insurance_settings", "insurance_reminders"}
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
	// History is kept: the API role never deletes terms, payments, settings or reminder markers on their own.
	for _, tbl := range []string{"insurance_policy_terms", "insurance_premium_payments", "insurance_settings", "insurance_reminders"} {
		if n, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil && n != 0 {
			t.Fatalf("the owner deleted %d rows from %s through the API role", n, tbl)
		}
	}
	// Reminder markers are written by the worker only.
	if _, err := execAsUser(env, a.ID, `insert into insurance_reminders (user_id, kind, ref_id, due_key) values ($1,'premium_due_1',$2,'x')`,
		a.ID, policy); err == nil {
		t.Fatal("the owner wrote a reminder marker")
	}
	// A stranger cannot add to the owner's policy, nor create records for the owner.
	for _, q := range []string{
		`insert into insurance_policy_terms (policy_id, user_id, term_no, start_on) values ($1,$2,2,current_date)`,
		`insert into insurance_claims (policy_id, user_id, claim_date, what_for, claimed_minor) values ($1,$2,current_date,'x',1)`,
	} {
		if _, err := execAsUser(env, b.ID, q, policy, b.ID); err == nil {
			t.Fatalf("a stranger added to the owner's policy: %s", q)
		}
	}
	if _, err := execAsUser(env, b.ID, `insert into insurance_premium_payments (policy_id, user_id, term_no, due_on, amount_minor, paid_on, transaction_id)
		values ($1,$2,1,current_date,1,current_date,$3)`, policy, b.ID, bTx); err == nil {
		t.Fatal("a stranger paid a premium on the owner's policy")
	}
	if _, err := execAsUser(env, b.ID, `insert into insurance_policies (user_id, kind, label, currency) values ($1,'other','Fake','INR')`, a.ID); err == nil {
		t.Fatal("a stranger created a policy for the owner")
	}
	// The owner cannot pay with someone else's transaction, nor attach someone else's file or a file of another purpose.
	if _, err := execAsUser(env, a.ID, `insert into insurance_premium_payments (policy_id, user_id, term_no, due_on, amount_minor, paid_on, transaction_id)
		values ($1,$2,1,current_date + 335,1,current_date,$3)`, policy, a.ID, bTx); err == nil {
		t.Fatal("a premium was paid with a stranger's transaction")
	}
	for _, f := range []uuid.UUID{bFile, aReceipt} {
		if _, err := execAsUser(env, a.ID, `insert into insurance_policy_documents (policy_id, user_id, file_id) values ($1,$2,$3)`, policy, a.ID, f); err == nil {
			t.Fatal("a file that is not the owner's insurance document was attached to a policy")
		}
		if _, err := execAsUser(env, a.ID, `insert into insurance_claim_documents (claim_id, user_id, file_id) values ($1,$2,$3)`, claim, a.ID, f); err == nil {
			t.Fatal("a file that is not the owner's insurance document was attached to a claim")
		}
	}
	if _, err := execAsUser(env, a.ID, `update insurance_claims set status = 'settled', settled_minor = 100, transaction_id = $2 where id = $1`,
		claim, bTx); err == nil {
		t.Fatal("a claim was linked to a stranger's transaction")
	}
	// A transaction pays at most one premium, and a due date has one live payment.
	if _, err := execAsUser(env, a.ID, `insert into insurance_premium_payments (policy_id, user_id, term_no, due_on, amount_minor, paid_on, transaction_id)
		values ($1,$2,1,current_date + 1,1,current_date,$3)`, policy, a.ID, aTx); err == nil {
		t.Fatal("one transaction paid two premiums")
	}
	if _, err := execAsUser(env, a.ID, `insert into insurance_premium_payments (policy_id, user_id, term_no, due_on, amount_minor, paid_on, transaction_id)
		values ($1,$2,1,current_date - 30,1,current_date,$3)`, policy, a.ID, aTx2); err == nil {
		t.Fatal("one premium was paid twice")
	}
	// Never a full policy number: the reference keeps at most 4 characters.
	if _, err := execAsUser(env, a.ID, `update insurance_policies set ref_last4 = '123456' where id = $1`, policy); err == nil {
		t.Fatal("a full policy number was stored")
	}
	// The owner may delete a policy; everything under it goes with it and the linked transaction stays.
	if n, err := execAsUser(env, a.ID, `delete from insurance_policies where id = $1`, policy); err != nil || n != 1 {
		t.Fatalf("the owner could not delete the policy: %d %v", n, err)
	}
	for _, tbl := range []string{"insurance_policy_terms", "insurance_premium_payments", "insurance_policy_documents", "insurance_claims",
		"insurance_claim_documents"} {
		if n := countAsUser(t, env, a.ID, `select count(*) from `+tbl+` where user_id = $1`, a.ID); n != 0 {
			t.Fatalf("%s keeps %d rows of a deleted policy", tbl, n)
		}
	}
	if n := countAsUser(t, env, a.ID, `select count(*) from transactions where id = $1`, aTx); n != 1 {
		t.Fatal("deleting a policy removed its linked transaction")
	}
}
