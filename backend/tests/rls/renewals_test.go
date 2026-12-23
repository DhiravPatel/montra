package rls_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/dbtest"
)

// Renewals and Documents are owner-only: nobody else reads, changes,
// deletes or adds to them. Reminder markers are written by the worker only
// (the API role reads them) and go with their document; a document keeps
// at most the last 4 characters of its number.
func TestRenewalDocumentsAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Document Owner")
	b := env.CreateUser(t, "Document Stranger")
	doc := uuid.New()
	env.ExecWorker(t, `insert into renewal_documents (id, user_id, kind, label, ref_last4, expires_on) values ($1,$2,'passport','Passport','4321',current_date + 40)`,
		doc, a.ID)
	env.ExecWorker(t, `insert into renewal_reminders (user_id, document_id, kind, due_key) values ($1,$2,'expires_soon',current_date + 40)`, a.ID, doc)

	for _, tbl := range []string{"renewal_documents", "renewal_reminders"} {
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
	if _, err := execAsUser(env, b.ID, `insert into renewal_documents (user_id, kind, label, expires_on) values ($1,'other','Fake',current_date)`, a.ID); err == nil {
		t.Fatal("a stranger created a document for the owner")
	}
	if n, err := execAsUser(env, b.ID, `update renewal_documents set user_id = $1 where id = $2`, b.ID, doc); err == nil && n != 0 {
		t.Fatal("a stranger took over the owner's document")
	}
	// Reminder markers are the worker's: the owner neither writes nor deletes them through the API role.
	if _, err := execAsUser(env, a.ID, `insert into renewal_reminders (user_id, document_id, kind, due_key) values ($1,$2,'expired',current_date)`,
		a.ID, doc); err == nil {
		t.Fatal("the owner wrote a reminder marker")
	}
	if n, err := execAsUser(env, a.ID, `delete from renewal_reminders where user_id = $1`, a.ID); err == nil && n != 0 {
		t.Fatal("the owner deleted reminder markers through the API role")
	}
	// Only the last 4 characters of a number fit.
	if _, err := execAsUser(env, a.ID, `insert into renewal_documents (user_id, kind, label, ref_last4, expires_on) values ($1,'passport','P','K1234567',current_date)`,
		a.ID); err == nil {
		t.Fatal("a full document number was stored")
	}
	// The owner may delete a document; its reminder markers go with it.
	if n, err := execAsUser(env, a.ID, `delete from renewal_documents where id = $1`, doc); err != nil || n != 1 {
		t.Fatalf("the owner could not delete the document: %v (%d rows)", err, n)
	}
	var left int
	if err := env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `select count(*) from renewal_reminders where document_id = $1`, doc).Scan(&left)
	}); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d reminder markers outlived their document", left)
	}
}
