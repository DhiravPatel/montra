package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Quick Add records are owner-only: nobody else reads, changes, deletes or
// adds to them; a template can only point at its owner's own accounts; the
// API role never deletes the pinned list's version row and never changes or
// deletes a dismissed suggestion; and the database itself holds at most 8
// favourites per person, each position once.
func TestQuickAddIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Quick Add Owner")
	b := env.CreateUser(t, "Quick Add Stranger")
	acctA, acctB, tpl := uuid.New(), uuid.New(), uuid.New()
	for _, x := range []struct{ id, user uuid.UUID }{{acctA, a.ID}, {acctB, b.ID}} {
		env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date)
			values ($1,$2,'Bank','bank','INR',current_date)`, x.id, x.user)
	}
	env.ExecWorker(t, `insert into quick_add_templates (id, user_id, name, type, account_id, currency, amount_minor, pinned_position)
		values ($1,$2,'Chai','expense',$3,'INR',4500,1)`, tpl, a.ID, acctA)
	env.ExecWorker(t, `insert into quick_add_settings (user_id) values ($1)`, a.ID)
	env.ExecWorker(t, `insert into quick_add_suggestion_dismissals (user_id, type, merchant_id, category_id, amount_minor, currency)
		values ($1,'expense',$2,$3,4500,'INR')`, a.ID, uuid.New(), uuid.New())

	tables := []string{"quick_add_templates", "quick_add_settings", "quick_add_suggestion_dismissals"}
	for _, tbl := range tables {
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
		if n := countAsUser(t, env, a.ID, q, a.ID); n != 1 {
			t.Fatalf("%s lost its row to a stranger", tbl)
		}
	}
	// A stranger cannot create records for the owner.
	for _, q := range []string{
		`insert into quick_add_templates (user_id, name, type, account_id, currency) values ($1,'Fake','expense',$2,'INR')`,
		`insert into quick_add_suggestion_dismissals (user_id, type, merchant_id, category_id, amount_minor, currency)
			values ($1,'expense',$2,$2,1,'INR')`,
	} {
		if _, err := execAsUser(env, b.ID, q, a.ID, acctA); pgCode(err) != "42501" {
			t.Fatalf("a stranger wrote for the owner (%v): %s", err, q)
		}
	}
	if _, err := execAsUser(env, b.ID, `insert into quick_add_settings (user_id) values ($1)`, a.ID); pgCode(err) != "42501" && pgCode(err) != "23505" {
		t.Fatalf("a stranger wrote the owner's pin version: %v", err)
	}
	// A template may only point at its owner's own accounts: on insert, and
	// when an existing one is repointed, as source or as destination.
	if _, err := execAsUser(env, b.ID, `insert into quick_add_templates (user_id, name, type, account_id, currency)
		values ($1,'Theirs','expense',$2,'INR')`, b.ID, acctA); pgCode(err) != "42501" {
		t.Fatalf("a template on a stranger's account was stored: %v", err)
	}
	if _, err := execAsUser(env, b.ID, `insert into quick_add_templates (user_id, name, type, account_id, to_account_id, currency)
		values ($1,'Theirs','transfer',$2,$3,'INR')`, b.ID, acctB, acctA); pgCode(err) != "42501" {
		t.Fatalf("a transfer template into a stranger's account was stored: %v", err)
	}
	if n, err := execAsUser(env, b.ID, `insert into quick_add_templates (user_id, name, type, account_id, currency)
		values ($1,'Mine','expense',$2,'INR')`, b.ID, acctB); err != nil || n != 1 {
		t.Fatalf("a person cannot save their own template: %d %v", n, err)
	}
	if _, err := execAsUser(env, b.ID, `update quick_add_templates set account_id = $2 where user_id = $1`, b.ID, acctA); pgCode(err) != "42501" {
		t.Fatalf("a template was repointed at a stranger's account: %v", err)
	}

	// The owner edits and deletes their own template through the API role.
	if n, err := execAsUser(env, a.ID, `update quick_add_templates set usage_count = usage_count + 1 where id = $1`, tpl); err != nil || n != 1 {
		t.Fatalf("owner update: %d %v", n, err)
	}
	// The version row is never deleted and a dismissal is for good.
	if _, err := execAsUser(env, a.ID, `delete from quick_add_settings where user_id = $1`, a.ID); pgCode(err) != "42501" {
		t.Fatalf("the owner deleted the pin version row: %v", err)
	}
	for _, q := range []string{
		`update quick_add_suggestion_dismissals set amount_minor = 1 where user_id = $1`,
		`delete from quick_add_suggestion_dismissals where user_id = $1`,
	} {
		if _, err := execAsUser(env, a.ID, q, a.ID); pgCode(err) != "42501" {
			t.Fatalf("the owner changed a dismissal (%v): %s", err, q)
		}
	}
	// At most 8 favourites, each position once: position 9 and a second
	// position 1 are refused by the database itself.
	if _, err := execAsUser(env, a.ID, `insert into quick_add_templates (user_id, name, type, account_id, currency, pinned_position)
		values ($1,'Ninth','expense',$2,'INR',9)`, a.ID, acctA); pgCode(err) != "23514" {
		t.Fatalf("pinned position 9 was stored: %v", err)
	}
	if _, err := execAsUser(env, a.ID, `insert into quick_add_templates (user_id, name, type, account_id, currency, pinned_position)
		values ($1,'Second first','expense',$2,'INR',1)`, a.ID, acctA); pgCode(err) != "23505" {
		t.Fatalf("two favourites share position 1: %v", err)
	}
	// A transfer template needs two different accounts and holds no category.
	if _, err := execAsUser(env, a.ID, `insert into quick_add_templates (user_id, name, type, account_id, to_account_id, currency)
		values ($1,'Loop','transfer',$2,$2,'INR')`, a.ID, acctA); pgCode(err) != "23514" {
		t.Fatalf("a transfer template to the same account was stored: %v", err)
	}
	if n, err := execAsUser(env, a.ID, `delete from quick_add_templates where id = $1`, tpl); err != nil || n != 1 {
		t.Fatalf("owner delete: %d %v", n, err)
	}
}
