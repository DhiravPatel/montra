package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Tax Saver records are owner-only: nobody else reads, changes or adds to
// them; the API role never deletes entries, years, source decisions,
// documents or reminder markers (history is kept), never writes a reminder
// marker and never rewrites a generated document; a proof must be the
// owner's own tax_proof file; references keep at most 4 characters; and
// entries stay INR and inside their financial year.
func TestTaxSaverIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Tax Owner")
	b := env.CreateUser(t, "Tax Stranger")
	entry, proof, strangerProof, receipt := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, f := range []struct {
		id      uuid.UUID
		owner   uuid.UUID
		purpose string
	}{{proof, a.ID, "tax_proof"}, {strangerProof, b.ID, "tax_proof"}, {receipt, a.ID, "receipt"}} {
		env.ExecWorker(t, `insert into files (id, owner_user_id, storage_area, provider, bucket, object_key, purpose, status)
			values ($1,$2,'private','local_disk','private',$3,$4,'ready')`, f.id, f.owner, uuid.NewString(), f.purpose)
	}
	env.ExecWorker(t, `insert into tax_saver_settings (user_id) values ($1)`, a.ID)
	env.ExecWorker(t, `insert into tax_saver_years (user_id, fy_start, locked_at, locked_snapshot) values ($1, 2026, now(), '{}')`, a.ID)
	env.ExecWorker(t, `insert into tax_saver_entries (id, user_id, fy_start, category, description, amount_minor, entry_date, reference_last4)
		values ($1,$2,2026,'investments_and_insurance','LIC',1500000,'2026-06-01','7788')`, entry, a.ID)
	env.ExecWorker(t, `insert into tax_saver_entry_proofs (entry_id, user_id, file_id) values ($1,$2,$3)`, entry, a.ID, proof)
	env.ExecWorker(t, `insert into tax_saver_sources (user_id, source_kind, source_id, decision) values ($1,'loan',$2,'confirmed')`, a.ID, uuid.New())
	env.ExecWorker(t, `insert into tax_saver_documents (user_id, fy_start, kind, receipt_count, expires_at) values ($1, 2026, 'rent_receipts', 12, now())`, a.ID)
	env.ExecWorker(t, `insert into tax_saver_reminders (user_id, fy_start, month) values ($1, 2026, 12)`, a.ID)

	tables := []string{"tax_saver_settings", "tax_saver_years", "tax_saver_entries", "tax_saver_entry_proofs", "tax_saver_sources",
		"tax_saver_documents", "tax_saver_reminders"}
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
	// History is kept: the API role cannot delete (only a proof link may be removed by its owner).
	for _, tbl := range []string{"tax_saver_settings", "tax_saver_years", "tax_saver_entries", "tax_saver_sources", "tax_saver_documents",
		"tax_saver_reminders"} {
		if _, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil {
			t.Fatalf("the owner deleted from %s through the API role", tbl)
		}
	}
	// Generated documents and reminder markers are append-only; markers are the worker's.
	if _, err := execAsUser(env, a.ID, `update tax_saver_documents set receipt_count = 1 where user_id = $1`, a.ID); err == nil {
		t.Fatal("the owner rewrote a generated document")
	}
	if _, err := execAsUser(env, a.ID, `insert into tax_saver_reminders (user_id, fy_start, month) values ($1, 2026, 1)`, a.ID); err == nil {
		t.Fatal("the API role wrote a reminder marker")
	}
	// A stranger cannot add to the owner's records.
	for _, q := range []string{
		`insert into tax_saver_entries (user_id, fy_start, category, description, amount_minor, entry_date) values ($1,2026,'rent_paid','x',1,'2026-05-01')`,
		`insert into tax_saver_sources (user_id, source_kind, source_id, decision) values ($1,'loan',gen_random_uuid(),'ignored')`,
		`insert into tax_saver_years (user_id, fy_start) values ($1, 2025)`,
	} {
		if _, err := execAsUser(env, b.ID, q, a.ID); err == nil {
			t.Fatalf("a stranger wrote for the owner: %s", q)
		}
	}
	if _, err := execAsUser(env, b.ID, `insert into tax_saver_entry_proofs (entry_id, user_id, file_id) values ($1,$2,$3)`, entry, b.ID, strangerProof); err == nil {
		t.Fatal("a stranger attached a proof to the owner's entry")
	}
	// A proof is the owner's own tax_proof file.
	for _, f := range []uuid.UUID{strangerProof, receipt} {
		if _, err := execAsUser(env, a.ID, `insert into tax_saver_entry_proofs (entry_id, user_id, file_id) values ($1,$2,$3)`, entry, a.ID, f); err == nil {
			t.Fatalf("file %s attached as a proof", f)
		}
	}
	// Constraints: masked references, INR only, dates inside the year, sub-limit fields.
	for _, q := range []string{
		`update tax_saver_entries set reference_last4 = 'ABCPE1234F' where id = $1`,
		`update tax_saver_entries set currency = 'USD' where id = $1`,
		`update tax_saver_entries set entry_date = '2027-04-01' where id = $1`,
		`update tax_saver_entries set entry_date = '2026-03-31' where id = $1`,
		`update tax_saver_entries set category = 'donations' where id = $1`,
		`update tax_saver_entries set checkup_for = 'parents' where id = $1`,
	} {
		if _, err := execAsUser(env, a.ID, q, entry); err == nil {
			t.Fatalf("stored: %s", q)
		}
	}
	if n, err := execAsUser(env, a.ID, `update tax_saver_entries set entry_date = '2027-03-31' where id = $1`, entry); err != nil || n != 1 {
		t.Fatalf("31 March is in the year: %d %v", n, err)
	}
}
