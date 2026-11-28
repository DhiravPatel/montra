package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Things I Own records are owner-only: nobody else reads, changes or adds
// to them; the API role never deletes items, coverages, services, claims,
// claim packs, history or reminder markers; and a child row cannot point
// at someone else's item.
func TestThingsIOwnIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Own Owner")
	b := env.CreateUser(t, "Own Stranger")
	item := uuid.New()
	env.ExecWorker(t, `insert into ownership_settings (user_id, prompt_currency) values ($1,'INR')`, a.ID)
	env.ExecWorker(t, `insert into owned_items (id, user_id, name, currency, purchase_price_minor, purchased_on, source, serial_number)
		values ($1,$2,'Phone','INR',5900000,current_date,'manual','SN-1')`, item, a.ID)
	env.ExecWorker(t, `insert into owned_item_events (item_id, user_id, kind, to_status) values ($1,$2,'created','owned')`, item, a.ID)
	env.ExecWorker(t, `insert into owned_item_coverages (item_id, user_id, kind, provider, ends_on) values ($1,$2,'insurance','Acme',current_date + 30)`, item, a.ID)
	env.ExecWorker(t, `insert into owned_item_service_schedules (item_id, user_id, label, every_months, anchor_on, next_due_on)
		values ($1,$2,'Service',6,current_date,current_date + 180)`, item, a.ID)
	env.ExecWorker(t, `insert into owned_item_services (item_id, user_id, serviced_on, kind) values ($1,$2,current_date,'repair')`, item, a.ID)
	env.ExecWorker(t, `insert into owned_item_usage (item_id, user_id, kind, recorded_on) values ($1,$2,'check_in',current_date)`, item, a.ID)
	env.ExecWorker(t, `insert into owned_item_claims (item_id, user_id, opened_on) values ($1,$2,current_date)`, item, a.ID)
	env.ExecWorker(t, `insert into owned_item_claim_packs (item_id, user_id, parts, expires_at) values ($1,$2,'{serial}',now() + interval '1 day')`, item, a.ID)
	env.ExecWorker(t, `insert into owned_item_reminders (item_id, user_id, kind, ref_id, due_key) values ($1,$2,'return_window',$1,'2030-01-01')`, item, a.ID)

	tables := []string{"ownership_settings", "owned_items", "owned_item_events", "owned_item_coverages", "owned_item_service_schedules",
		"owned_item_services", "owned_item_usage", "owned_item_claims", "owned_item_claim_packs", "owned_item_reminders"}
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
	}
	// History is kept: the API role cannot delete.
	for _, tbl := range []string{"owned_items", "owned_item_events", "owned_item_coverages", "owned_item_services", "owned_item_claims",
		"owned_item_claim_packs", "owned_item_reminders", "owned_item_service_schedules"} {
		if _, err := execAsUser(env, a.ID, `delete from `+tbl+` where user_id = $1`, a.ID); err == nil {
			t.Fatalf("the owner deleted from %s through the API role", tbl)
		}
	}
	// Reminder markers are written by the worker only.
	if _, err := execAsUser(env, a.ID, `insert into owned_item_reminders (item_id, user_id, kind, ref_id, due_key) values ($1,$2,'service_due',$1,'x')`,
		item, a.ID); err == nil {
		t.Fatal("the API role wrote a reminder marker")
	}
	// A stranger cannot attach rows to the owner's item, nor claim it as theirs.
	for _, q := range []string{
		`insert into owned_item_usage (item_id, user_id, kind, recorded_on) values ($1,$2,'check_in',current_date)`,
		`insert into owned_item_claims (item_id, user_id, opened_on) values ($1,$2,current_date)`,
		`insert into owned_item_coverages (item_id, user_id, kind, provider, ends_on) values ($1,$2,'insurance','X',current_date)`,
	} {
		if _, err := execAsUser(env, b.ID, q, item, b.ID); err == nil {
			t.Fatalf("a stranger added to the owner's item: %s", q)
		}
	}
	if _, err := execAsUser(env, b.ID, `insert into owned_items (user_id, name, currency, purchase_price_minor, purchased_on, source)
		values ($1,'Fake','INR',1,current_date,'manual')`, a.ID); err == nil {
		t.Fatal("a stranger created an item for the owner")
	}
}

// Documents, end-of-life records and dismissed "Track warranty?" prompts
// are owner-only too: a stranger reads, changes and adds nothing; nobody
// attaches a document or a disposal to someone else's item; the API role
// never deletes an end-of-life record or a dismissal (history is kept),
// while documents can be detached by their owner only.
func TestThingsIOwnDocumentsDisposalsAndDismissalsAreOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Docs Owner")
	b := env.CreateUser(t, "Docs Stranger")
	item, sold, file, theirFile, acct, tx := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into owned_items (id, user_id, name, currency, purchase_price_minor, purchased_on, source)
		values ($1,$3,'Fridge','INR',4500000,current_date,'manual'), ($2,$3,'Old TV','INR',1000000,current_date,'manual')`, item, sold, a.ID)
	env.ExecWorker(t, `update owned_items set status = 'sold', ended_at = now() where id = $1`, sold)
	env.ExecWorker(t, `insert into files (id, owner_user_id, storage_area, provider, bucket, object_key, purpose, status)
		values ($1,$3,'private','local_disk','b',$4,'owned_item_document','ready'), ($2,$5,'private','local_disk','b',$6,'owned_item_document','ready')`,
		file, theirFile, a.ID, "k"+uuid.NewString()[:8], b.ID, "k"+uuid.NewString()[:8])
	env.ExecWorker(t, `insert into owned_item_documents (item_id, file_id, user_id, kind) values ($1,$2,$3,'invoice')`, item, file, a.ID)
	env.ExecWorker(t, `insert into owned_item_disposals (item_id, user_id, kind, disposed_on, sale_price_minor, sale_currency)
		values ($1,$2,'sold',current_date,500000,'INR')`, sold, a.ID)
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Cash','cash','INR',current_date)`,
		acct, a.ID)
	env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone)
		values ($1,$2,$3,'expense','outflow',4500000,'INR',now(),current_date,'Asia/Kolkata')`, tx, a.ID, acct)
	env.ExecWorker(t, `insert into owned_item_prompt_dismissals (user_id, transaction_id) values ($1,$2)`, a.ID, tx)

	for _, tbl := range []string{"owned_item_documents", "owned_item_disposals", "owned_item_prompt_dismissals"} {
		q := `select count(*) from ` + tbl + ` where user_id = $1`
		if n := countAsUser(t, env, a.ID, q, a.ID); n != 1 {
			t.Fatalf("owner reads %d rows of %s", n, tbl)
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
	// History is kept: the owner cannot delete end-of-life records or
	// dismissals through the API role, nor rewrite a dismissal.
	for _, sql := range []string{`delete from owned_item_disposals where user_id = $1`, `delete from owned_item_prompt_dismissals where user_id = $1`,
		`update owned_item_prompt_dismissals set created_at = now() where user_id = $1`} {
		if _, err := execAsUser(env, a.ID, sql, a.ID); pgCode(err) != "42501" {
			t.Errorf("owner %s: %v (must be denied)", sql, err)
		}
	}
	// No forged rows: not on someone else's item, not as someone else.
	forge := []struct {
		sql  string
		args func(user uuid.UUID) []any
	}{
		{`insert into owned_item_documents (item_id, file_id, user_id, kind) values ($1,$2,$3,'photo')`,
			func(u uuid.UUID) []any { return []any{item, theirFile, u} }},
		{`insert into owned_item_disposals (item_id, user_id, kind, disposed_on) values ($1,$2,'discarded',current_date)`,
			func(u uuid.UUID) []any { return []any{item, u} }},
	}
	for _, f := range forge {
		if _, err := execAsUser(env, b.ID, f.sql, f.args(b.ID)...); err == nil {
			t.Fatalf("a stranger attached to the owner's item: %s", f.sql)
		}
		if _, err := execAsUser(env, b.ID, f.sql, f.args(a.ID)...); pgCode(err) != "42501" {
			t.Fatalf("a stranger wrote a row as the owner: %s: %v", f.sql, err)
		}
	}
	if _, err := execAsUser(env, b.ID, `insert into owned_item_prompt_dismissals (user_id, transaction_id) values ($1,$2)`, a.ID, tx); pgCode(err) != "42501" {
		t.Fatalf("a stranger dismissed the owner's prompt: %v", err)
	}
	// The owner can detach their own document.
	if n, err := execAsUser(env, a.ID, `delete from owned_item_documents where item_id = $1 and file_id = $2`, item, file); err != nil || n != 1 {
		t.Fatalf("owner detach: rows=%d err=%v", n, err)
	}
}
