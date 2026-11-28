package rls_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/dbtest"
)

// Think Twice records are owner-only. The buddy reads only the request
// addressed to them and, through montra.wishlist_shared_item, the shared
// fields of that one item; they can change only their answer. Nobody else
// sees anything, the API role never deletes items or price history, and a
// request cannot point at someone else's item.
func TestThinkTwiceIsOwnerOnlyAndTheBuddyPathIsNarrow(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Wish Owner")
	b := env.CreateUser(t, "Wish Buddy")
	c := env.CreateUser(t, "Wish Stranger")
	item, other, req := uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into wishlist_settings (user_id, currency) values ($1,'INR')`, a.ID)
	env.ExecWorker(t, `insert into wishlist_wait_tiers (user_id, min_amount_minor, wait_hours) values ($1,0,24)`, a.ID)
	env.ExecWorker(t, `insert into wishlist_items (id, user_id, name, price_minor, added_price_minor, currency, reason, link_url, wait_hours,
		wait_source, wait_ends_at) values ($1,$3,'Drone',4500000,4500000,'INR','Photos','https://shop.example/x',168,'rule',now() + interval '7 days'),
		($2,$3,'Private thing',1000,1000,'INR','secret',null,24,'rule',now() + interval '1 day')`, item, other, a.ID)
	env.ExecWorker(t, `insert into wishlist_price_points (item_id, user_id, price_minor, currency, source) values ($1,$2,4500000,'INR','added')`, item, a.ID)
	env.ExecWorker(t, `insert into wishlist_buddy_requests (id, item_id, owner_user_id, buddy_user_id) values ($1,$2,$3,$4)`, req, item, a.ID, b.ID)

	// Owner-only tables.
	for _, q := range []string{
		`select count(*) from wishlist_items where user_id = $1`,
		`select count(*) from wishlist_price_points where user_id = $1`,
		`select count(*) from wishlist_settings where user_id = $1`,
		`select count(*) from wishlist_wait_tiers where user_id = $1`,
	} {
		if n := countAsUser(t, env, a.ID, q, a.ID); n == 0 {
			t.Fatalf("owner reads nothing: %s", q)
		}
		for _, u := range []dbtest.User{b, c} {
			if n := countAsUser(t, env, u.ID, q, a.ID); n != 0 {
				t.Fatalf("%s reads %d rows: %s", u.ID, n, q)
			}
		}
	}
	// The request: owner and buddy only.
	q := `select count(*) from wishlist_buddy_requests where id = $1`
	if countAsUser(t, env, a.ID, q, req) != 1 || countAsUser(t, env, b.ID, q, req) != 1 || countAsUser(t, env, c.ID, q, req) != 0 {
		t.Fatal("request visibility")
	}
	// The narrow path: the buddy gets the shared fields of this item only
	// (no "why" unless shared); the owner and strangers get nothing from it.
	shared := func(u uuid.UUID) (n int, name string, reason *string) {
		ctx := context.Background()
		if err := env.App.WithUserTx(ctx, u, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select item_name, reason from montra.wishlist_shared_item($1)`, req)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				n++
				if err := rows.Scan(&name, &reason); err != nil {
					return err
				}
			}
			return rows.Err()
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	if n, name, reason := shared(b.ID); n != 1 || name != "Drone" || reason != nil {
		t.Fatalf("buddy shared view: %d %q %v", n, name, reason)
	}
	for _, u := range []uuid.UUID{a.ID, c.ID} {
		if n, _, _ := shared(u); n != 0 {
			t.Fatalf("%s reads the shared view", u)
		}
	}
	env.ExecWorker(t, `update wishlist_buddy_requests set share_reason = true where id = $1`, req)
	if _, _, reason := shared(b.ID); reason == nil || *reason != "Photos" {
		t.Fatalf("shared why = %v", reason)
	}

	// The buddy answers; nothing else.
	if n, err := execAsUser(env, b.ID, `update wishlist_buddy_requests set status = 'answered', answer = 'yes', answered_at = now() where id = $1`, req); err != nil || n != 1 {
		t.Fatalf("buddy answer: rows=%d err=%v", n, err)
	}
	for _, sql := range []string{
		`update wishlist_buddy_requests set share_reason = false where id = $1`,
		`update wishlist_buddy_requests set item_id = '` + other.String() + `' where id = $1`,
		`update wishlist_buddy_requests set buddy_user_id = '` + c.ID.String() + `' where id = $1`,
		`update wishlist_buddy_requests set status = 'withdrawn', withdrawn_at = now() where id = $1`,
	} {
		if _, err := execAsUser(env, b.ID, sql, req); pgCode(err) != "42501" {
			t.Errorf("buddy %s: %v (must be denied)", sql, err)
		}
	}
	if n, err := execAsUser(env, c.ID, `update wishlist_buddy_requests set answer = 'no' where id = $1`, req); err != nil || n != 0 {
		t.Fatalf("stranger update: rows=%d err=%v", n, err)
	}
	if n, err := execAsUser(env, b.ID, `update wishlist_items set name = 'x' where id = $1`, item); err != nil || n != 0 {
		t.Fatalf("buddy item update: rows=%d err=%v", n, err)
	}
	// No forged requests: not for someone else, not on someone else's item.
	if _, err := execAsUser(env, b.ID, `insert into wishlist_buddy_requests (item_id, owner_user_id, buddy_user_id) values ($1,$2,$3)`,
		other, a.ID, c.ID); pgCode(err) != "42501" {
		t.Fatalf("forged request for the owner: %v", err)
	}
	if _, err := execAsUser(env, b.ID, `insert into wishlist_buddy_requests (item_id, owner_user_id, buddy_user_id) values ($1,$2,$3)`,
		other, b.ID, c.ID); pgCode(err) != "23503" {
		t.Fatalf("a request on someone else's item: %v", err)
	}
	if _, err := execAsUser(env, c.ID, `insert into wishlist_price_points (item_id, user_id, price_minor, currency, source) values ($1,$2,1,'INR','updated')`,
		item, a.ID); pgCode(err) != "42501" {
		t.Fatalf("forged price point: %v", err)
	}
	// History is kept: the API role never deletes items or price history.
	for _, sql := range []string{`delete from wishlist_items where id = $1`, `delete from wishlist_price_points where item_id = $1`,
		`delete from wishlist_buddy_requests where item_id = $1`} {
		if _, err := execAsUser(env, a.ID, sql, item); pgCode(err) != "42501" {
			t.Errorf("owner %s: %v (must be denied)", sql, err)
		}
	}
	// Withdrawn: the buddy loses access.
	if n, err := execAsUser(env, a.ID, `update wishlist_buddy_requests set status = 'withdrawn', withdrawn_at = now(), answer = null, answered_at = null where id = $1`, req); err != nil || n != 1 {
		t.Fatalf("owner withdraw: rows=%d err=%v", n, err)
	}
	if countAsUser(t, env, b.ID, q, req) != 0 {
		t.Fatal("the buddy still reads a withdrawn request")
	}
	if n, _, _ := shared(b.ID); n != 0 {
		t.Fatal("the buddy still reads the item of a withdrawn request")
	}
}

// Category minimum waits and stored possible purchases are owner-only; the
// matching job (worker) alone writes possible purchases. The decision the
// owner shares reaches the buddy only through montra.wishlist_shared_decision
// (waiting, bought or skipped, only while shared), and the buddy cannot
// turn sharing on or mark themselves deleted.
func TestThinkTwiceCategoryWaitsMatchesAndSharedDecision(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Share Owner")
	b := env.CreateUser(t, "Share Buddy")
	c := env.CreateUser(t, "Share Stranger")
	cat, item, req, acct, tx := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into categories (id, user_id, name, kind) values ($1,$2,'Gadgets','expense')`, cat, a.ID)
	env.ExecWorker(t, `insert into wishlist_settings (user_id, currency) values ($1,'INR')`, a.ID)
	env.ExecWorker(t, `insert into wishlist_category_waits (user_id, category_id, min_wait_hours) values ($1,$2,168)`, a.ID, cat)
	env.ExecWorker(t, `insert into wishlist_items (id, user_id, name, price_minor, added_price_minor, currency, wait_hours, wait_source, wait_ends_at)
		values ($1,$2,'Drone',4500000,4500000,'INR',168,'rule',now() + interval '7 days')`, item, a.ID)
	env.ExecWorker(t, `insert into wishlist_buddy_requests (id, item_id, owner_user_id, buddy_user_id) values ($1,$2,$3,$4)`, req, item, a.ID, b.ID)
	env.ExecWorker(t, `insert into financial_accounts (id, user_id, name, account_type, currency, opening_date) values ($1,$2,'Card','bank','INR',current_date)`,
		acct, a.ID)
	env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone)
		values ($1,$2,$3,'expense','outflow',4500000,'INR',now(),current_date,'Asia/Kolkata')`, tx, a.ID, acct)
	env.ExecWorker(t, `update wishlist_items set status = 'bought', bought_at = now(), decided_at = now(), decision_price_minor = price_minor where id = $1`, item)
	env.ExecWorker(t, `insert into wishlist_purchase_matches (item_id, user_id, transaction_id, reason_codes) values ($1,$2,$3,'{amount_within_10_percent}')`,
		item, a.ID, tx)

	for _, q := range []string{`select count(*) from wishlist_category_waits where user_id = $1`,
		`select count(*) from wishlist_purchase_matches where user_id = $1`} {
		if n := countAsUser(t, env, a.ID, q, a.ID); n != 1 {
			t.Fatalf("owner reads %d: %s", n, q)
		}
		for _, u := range []uuid.UUID{b.ID, c.ID} {
			if n := countAsUser(t, env, u, q, a.ID); n != 0 {
				t.Fatalf("%s reads %d: %s", u, n, q)
			}
		}
	}
	// Category waits: the owner manages them; nobody else touches them.
	if n, err := execAsUser(env, c.ID, `update wishlist_category_waits set min_wait_hours = 1 where user_id = $1`, a.ID); err != nil || n != 0 {
		t.Fatalf("stranger update: rows=%d err=%v", n, err)
	}
	if n, err := execAsUser(env, c.ID, `delete from wishlist_category_waits where user_id = $1`, a.ID); err != nil || n != 0 {
		t.Fatalf("stranger delete: rows=%d err=%v", n, err)
	}
	if _, err := execAsUser(env, c.ID, `insert into wishlist_category_waits (user_id, category_id, min_wait_hours) values ($1,$2,1)`, a.ID, cat); pgCode(err) != "42501" {
		t.Fatalf("forged category wait: %v", err)
	}
	if n, err := execAsUser(env, a.ID, `update wishlist_category_waits set min_wait_hours = 336 where user_id = $1`, a.ID); err != nil || n != 1 {
		t.Fatalf("owner update: rows=%d err=%v", n, err)
	}
	// Possible purchases: written by the worker only.
	for _, sql := range []string{`update wishlist_purchase_matches set still_matches = false where item_id = $1`,
		`delete from wishlist_purchase_matches where item_id = $1`} {
		if _, err := execAsUser(env, a.ID, sql, item); pgCode(err) != "42501" {
			t.Errorf("owner %s: %v (must be denied)", sql, err)
		}
	}
	if _, err := execAsUser(env, a.ID, `insert into wishlist_purchase_matches (item_id, user_id, transaction_id) values ($1,$2,$3)`, item, a.ID, tx); pgCode(err) != "42501" {
		t.Fatalf("the API role wrote a possible purchase: %v", err)
	}

	decision := func(u uuid.UUID) *string {
		var d *string
		ctx := context.Background()
		if err := env.App.WithUserTx(ctx, u, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `select montra.wishlist_shared_decision($1)`, req).Scan(&d)
		}); err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, u := range []uuid.UUID{a.ID, b.ID, c.ID} {
		if d := decision(u); d != nil {
			t.Fatalf("%s reads an unshared decision: %s", u, *d)
		}
	}
	// The buddy cannot share it themselves, nor mark themselves deleted.
	for _, sql := range []string{`update wishlist_buddy_requests set share_decision = true where id = $1`,
		`update wishlist_buddy_requests set status = 'answered', answer = 'yes', answered_at = now(), buddy_deleted = true where id = $1`} {
		if _, err := execAsUser(env, b.ID, sql, req); pgCode(err) != "42501" {
			t.Errorf("buddy %s: %v (must be denied)", sql, err)
		}
	}
	if n, err := execAsUser(env, a.ID, `update wishlist_buddy_requests set share_decision = true where id = $1`, req); err != nil || n != 1 {
		t.Fatalf("owner share: rows=%d err=%v", n, err)
	}
	if d := decision(b.ID); d == nil || *d != "bought" {
		t.Fatalf("shared decision = %v", d)
	}
	for _, u := range []uuid.UUID{a.ID, c.ID} {
		if d := decision(u); d != nil {
			t.Fatalf("%s reads the buddy's shared decision", u)
		}
	}
	env.ExecWorker(t, `update wishlist_items set status = 'skipped', bought_at = null, kept_minor = price_minor where id = $1`, item)
	if d := decision(b.ID); d == nil || *d != "skipped" {
		t.Fatalf("skipped decision = %v", d)
	}
	// Withdrawing the request ends it.
	env.ExecWorker(t, `update wishlist_buddy_requests set status = 'withdrawn', withdrawn_at = now() where id = $1`, req)
	if d := decision(b.ID); d != nil {
		t.Fatal("the buddy reads the decision of a withdrawn request")
	}
}
