package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Conversions and dismissed suggestions (convert to transfer, ADR-051) are
// owner-only: another user reads, forges and changes nothing; the API role
// never deletes them, and never edits a dismissal.
func TestTransferConversionTablesAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Convert A")
	b := env.CreateUser(t, "Convert B")
	bank, savings := uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date)
		values ($1,$3,'Bank','bank','INR',current_date), ($2,$3,'Savings','savings','INR',current_date)`, bank, savings, a.ID)
	out, in, tr, conv := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	// One statement: the legs and the transfer reference each other (deferred keys).
	env.ExecWorker(t, `with tr as (insert into transfers (id, user_id, from_account_id, to_account_id, from_transaction_id, to_transaction_id,
		from_amount_minor, from_currency, to_amount_minor, to_currency) values ($6,$3,$4,$5,$1,$2,500,'INR',500,'INR') returning id)
		insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone, transfer_id)
		values ($1,$3,$4,'transfer','outflow',500,'INR',now(),current_date,'Asia/Kolkata',(select id from tr)),
		       ($2,$3,$5,'transfer','inflow',500,'INR',now(),current_date,'Asia/Kolkata',(select id from tr))`, out, in, a.ID, bank, savings, tr)
	env.ExecWorker(t, `insert into transfer_conversions (id, user_id, transfer_id, from_transaction_id, to_transaction_id, from_previous_type,
		to_previous_type, origin) values ($1,$2,$3,$4,$5,'expense','income','manual')`, conv, a.ID, tr, out, in)
	env.ExecWorker(t, `insert into transfer_pair_dismissals (user_id, from_transaction_id, to_transaction_id) values ($1,$2,$3)`, a.ID, out, in)

	for _, table := range []string{"transfer_conversions", "transfer_pair_dismissals"} {
		q := `select count(*) from ` + table + ` where from_transaction_id = $1`
		if n := countAsUser(t, env, a.ID, q, out); n != 1 {
			t.Fatalf("owner reads %d rows of %s", n, table)
		}
		if n := countAsUser(t, env, b.ID, q, out); n != 0 {
			t.Fatalf("another user reads %d rows of %s", n, table)
		}
		if n, err := execAsUser(env, a.ID, `delete from `+table+` where user_id = $1`, a.ID); pgCode(err) != "42501" {
			t.Errorf("owner delete from %s: rows=%d err=%v (must be denied)", table, n, err)
		}
	}
	if n, err := execAsUser(env, b.ID, `update transfer_conversions set status = 'undone', undone_at = now() where id = $1`, conv); err != nil || n != 0 {
		t.Fatalf("another user's update: rows=%d err=%v", n, err)
	}
	if n, err := execAsUser(env, a.ID, `update transfer_conversions set status = 'undone', undone_at = now() where id = $1`, conv); err != nil || n != 1 {
		t.Fatalf("owner's undo update: rows=%d err=%v", n, err)
	}
	if _, err := execAsUser(env, a.ID, `update transfer_pair_dismissals set created_at = now() where user_id = $1`, a.ID); pgCode(err) != "42501" {
		t.Fatalf("dismissals must not be editable, got %v", err)
	}
	if _, err := execAsUser(env, b.ID, `insert into transfer_pair_dismissals (user_id, from_transaction_id, to_transaction_id) values ($1,$2,$3)`,
		a.ID, in, out); pgCode(err) != "42501" {
		t.Fatalf("forging a dismissal for another user must violate RLS, got %v", err)
	}
	if _, err := execAsUser(env, b.ID, `insert into transfer_conversions (user_id, transfer_id, from_transaction_id, to_transaction_id,
		from_previous_type, to_previous_type, origin) values ($1,$2,$3,$4,'expense','income','manual')`, a.ID, tr, in, out); pgCode(err) != "42501" {
		t.Fatalf("forging a conversion for another user must violate RLS, got %v", err)
	}
}
