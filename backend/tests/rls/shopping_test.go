package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Shopping Lists (000080, ADR-072): the owner, the friends added (still
// friends, not blocked) and the current members of the group a list is
// shared with read and change the list and its items; nobody else reads or
// writes anything. Only the owner changes the list's settings, members and
// group. Unfriending or blocking ends a friend share for good; leaving the
// group ends group access at once.
func TestShoppingListAccess(t *testing.T) {
	env := dbtest.Setup(t)
	owner := env.CreateUser(t, "Shop Owner")
	friend := env.CreateUser(t, "Shop Friend")
	groupie := env.CreateUser(t, "Shop Groupie")
	stranger := env.CreateUser(t, "Shop Stranger")
	g := uuid.New()
	env.ExecWorker(t, `insert into groups (id, created_by, name, group_type, base_currency, timezone) values ($1,$2,'Flat','household','INR','Asia/Kolkata')`,
		g, owner.ID)
	env.ExecWorker(t, `insert into group_members (group_id, user_id, role, status) values ($1,$2,'owner','active'),($1,$3,'member','active')`,
		g, owner.ID, groupie.ID)
	env.ExecWorker(t, `insert into user_connections (user_id, friend_id) values ($1,$2), ($2,$1)`, owner.ID, friend.ID)
	list, item := uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into shopping_lists (id, owner_user_id, name, currency, group_id) values ($1,$2,'Weekly','INR',$3)`, list, owner.ID, g)
	env.ExecWorker(t, `insert into shopping_list_members (list_id, user_id, added_by) values ($1,$2,$3)`, list, friend.ID, owner.ID)
	env.ExecWorker(t, `insert into shopping_list_items (id, list_id, name, added_by, added_by_name) values ($1,$2,'Milk',$3,'Shop Owner')`, item, list, owner.ID)
	env.ExecWorker(t, `insert into shopping_list_change_notices (list_id, user_id) values ($1,$2)`, list, friend.ID)

	tables := []string{
		`select count(*) from shopping_lists where id = $1`,
		`select count(*) from shopping_list_members where list_id = $1`,
		`select count(*) from shopping_list_items where list_id = $1`,
	}
	visible := func(u uuid.UUID) bool {
		t.Helper()
		seen := 0
		for _, q := range tables {
			if countAsUser(t, env, u, q, list) > 0 {
				seen++
			}
		}
		if seen != 0 && seen != len(tables) {
			t.Fatalf("%s sees part of the list (%d of %d tables)", u, seen, len(tables))
		}
		return seen == len(tables)
	}
	if !visible(owner.ID) || !visible(friend.ID) || !visible(groupie.ID) || visible(stranger.ID) {
		t.Fatal("the owner, the friend and the group member see the list; a stranger sees nothing")
	}
	// "Shared with me" and the people on the list follow the same rule.
	if countAsUser(t, env, friend.ID, `select count(*) from montra.shopping_lists_shared_with($1)`, friend.ID) != 1 ||
		countAsUser(t, env, stranger.ID, `select count(*) from montra.shopping_lists_shared_with($1)`, stranger.ID) != 0 ||
		countAsUser(t, env, stranger.ID, `select count(*) from montra.shopping_lists_shared_with($1)`, friend.ID) != 0 {
		t.Fatal("shared-with-me lists")
	}
	if countAsUser(t, env, groupie.ID, `select count(*) from montra.shopping_list_people($1)`, list) != 3 ||
		countAsUser(t, env, stranger.ID, `select count(*) from montra.shopping_list_people($1)`, list) != 0 {
		t.Fatal("people on the list")
	}
	// Change notices are each person's own.
	if countAsUser(t, env, friend.ID, `select count(*) from shopping_list_change_notices where list_id = $1`, list) != 1 ||
		countAsUser(t, env, owner.ID, `select count(*) from shopping_list_change_notices where list_id = $1`, list) != 0 {
		t.Fatal("change notices visibility")
	}
	if _, err := execAsUser(env, friend.ID, `insert into shopping_list_change_notices (list_id, user_id) values ($1,$2)
		on conflict (list_id, user_id) do update set notified_at = now()`, list, friend.ID); err == nil {
		t.Fatal("the API role wrote a change notice")
	}

	// A stranger changes and adds nothing.
	if n, _ := execAsUser(env, stranger.ID, `update shopping_list_items set name = 'x' where id = $1`, item); n != 0 {
		t.Fatal("a stranger changed an item")
	}
	if n, _ := execAsUser(env, stranger.ID, `update shopping_lists set name = 'x' where id = $1`, list); n != 0 {
		t.Fatal("a stranger changed a list")
	}
	if n, _ := execAsUser(env, stranger.ID, `delete from shopping_list_items where id = $1`, item); n != 0 {
		t.Fatal("a stranger deleted an item")
	}
	if _, err := execAsUser(env, stranger.ID, `insert into shopping_list_items (list_id, name) values ($1,'Injected')`, list); pgCode(err) != "42501" {
		t.Fatalf("a stranger added an item: %v", err)
	}
	if _, err := execAsUser(env, stranger.ID, `insert into shopping_list_members (list_id, user_id, added_by) values ($1,$2,$2)`, list, stranger.ID); err == nil {
		t.Fatal("a stranger added themselves to a list")
	}
	if _, err := execAsUser(env, stranger.ID, `insert into shopping_lists (owner_user_id, name, currency) values ($1,'Forged','INR')`, owner.ID); pgCode(err) != "42501" {
		t.Fatalf("a list was created for someone else: %v", err)
	}

	// Members add, change and tick items, with their own ID on the tick.
	if n, err := execAsUser(env, friend.ID, `update shopping_list_items set ticked_at = now(), ticked_by = $2, ticked_by_name = 'Shop Friend' where id = $1`,
		item, friend.ID); err != nil || n != 1 {
		t.Fatalf("friend tick: %d %v", n, err)
	}
	if _, err := execAsUser(env, groupie.ID, `update shopping_list_items set ticked_at = null, ticked_by = null, ticked_by_name = null where id = $1`, item); err != nil {
		t.Fatalf("group member untick: %v", err)
	}
	if _, err := execAsUser(env, groupie.ID, `update shopping_list_items set ticked_at = now(), ticked_by = $2 where id = $1`, item, friend.ID); pgCode(err) != "42501" {
		t.Fatalf("a tick was forged in someone else's name: %v", err)
	}
	if _, err := execAsUser(env, groupie.ID, `insert into shopping_list_items (list_id, name) values ($1,'Bread')`, list); err != nil {
		t.Fatalf("group member add: %v", err)
	}
	// A member moves the list along but never changes its settings, its
	// sharing or its owner, and never deletes it.
	if n, err := execAsUser(env, friend.ID, `update shopping_lists set status = 'shopping' where id = $1`, list); err != nil || n != 1 {
		t.Fatalf("member start: %d %v", n, err)
	}
	for _, q := range []string{
		`update shopping_lists set name = 'Renamed' where id = $1`,
		`update shopping_lists set group_id = null where id = $1`,
		`update shopping_lists set budget_id = null, is_usuals = true where id = $1`,
		`update shopping_lists set status = 'archived', status_before_archive = 'shopping', archived_at = now() where id = $1`,
	} {
		if _, err := execAsUser(env, friend.ID, q, list); pgCode(err) != "42501" {
			t.Fatalf("a member ran %q: %v", q, err)
		}
	}
	if _, err := execAsUser(env, friend.ID, `update shopping_lists set owner_user_id = $2 where id = $1`, list, friend.ID); err == nil {
		t.Fatal("a member took the list over")
	}
	if n, _ := execAsUser(env, friend.ID, `delete from shopping_lists where id = $1`, list); n != 0 {
		t.Fatal("a member deleted the list")
	}
	if _, err := execAsUser(env, friend.ID, `insert into shopping_list_members (list_id, user_id, added_by) values ($1,$2,$3)`, list, stranger.ID, friend.ID); err == nil {
		t.Fatal("a member added someone")
	}
	// The owner adds only friends.
	if _, err := execAsUser(env, owner.ID, `insert into shopping_list_members (list_id, user_id, added_by) values ($1,$2,$3)`, list, stranger.ID, owner.ID); err == nil {
		t.Fatal("the owner added someone who is not a friend")
	}
	// The owner shares only with a group they are in.
	other := uuid.New()
	env.ExecWorker(t, `insert into groups (id, created_by, name, group_type, base_currency, timezone) values ($1,$2,'Other','household','INR','Asia/Kolkata')`,
		other, stranger.ID)
	env.ExecWorker(t, `insert into group_members (group_id, user_id, role, status) values ($1,$2,'owner','active')`, other, stranger.ID)
	if _, err := execAsUser(env, owner.ID, `update shopping_lists set group_id = $2 where id = $1`, list, other); pgCode(err) != "42501" {
		t.Fatalf("a list was shared with a group its owner is not in: %v", err)
	}

	// Leaving the group ends group access at once.
	env.ExecWorker(t, `update group_members set status = 'left', left_at = now() where group_id = $1 and user_id = $2`, g, groupie.ID)
	if visible(groupie.ID) {
		t.Fatal("someone who left the group still sees the list")
	}
	// A block hides the list; lifting it does not bring the share back,
	// because the block removed the membership.
	env.ExecWorker(t, `insert into user_blocks (blocker_id, blocked_id) values ($1,$2)`, friend.ID, owner.ID)
	if visible(friend.ID) {
		t.Fatal("a blocked friend still sees the list")
	}
	env.ExecWorker(t, `delete from user_blocks where blocker_id = $1`, friend.ID)
	if visible(friend.ID) {
		t.Fatal("the share came back after the block was lifted")
	}
	if countAsUser(t, env, owner.ID, `select count(*) from shopping_list_members where list_id = $1`, list) != 0 {
		t.Fatal("the block did not remove the membership")
	}
	// Unfriending removes the membership too.
	env.ExecWorker(t, `insert into shopping_list_members (list_id, user_id, added_by) values ($1,$2,$3)`, list, friend.ID, owner.ID)
	if !visible(friend.ID) {
		t.Fatal("the friend was added again and should see the list")
	}
	env.ExecWorker(t, `delete from user_connections where user_id = $1 and friend_id = $2`, friend.ID, owner.ID)
	if visible(friend.ID) || countAsUser(t, env, owner.ID, `select count(*) from shopping_list_members where list_id = $1`, list) != 0 {
		t.Fatal("unfriending did not end the share")
	}
	// A membership row alone (no longer friends) grants nothing.
	env.ExecWorker(t, `delete from user_connections where user_id = $1 and friend_id = $2`, owner.ID, friend.ID)
	env.ExecWorker(t, `insert into shopping_list_members (list_id, user_id, added_by) values ($1,$2,$3)`, list, friend.ID, owner.ID)
	if countAsUser(t, env, friend.ID, `select count(*) from shopping_lists where id = $1`, list) != 0 ||
		countAsUser(t, env, friend.ID, `select count(*) from shopping_list_items where list_id = $1`, list) != 0 {
		t.Fatal("a membership without friendship opened the list")
	}
}

// A person links only their own Price Book products to an item, and a
// product link never exposes the product to anyone else on the list.
func TestShoppingItemLinksOwnProductsOnly(t *testing.T) {
	env := dbtest.Setup(t)
	owner := env.CreateUser(t, "Shop Linker")
	friend := env.CreateUser(t, "Shop Other")
	env.ExecWorker(t, `insert into user_connections (user_id, friend_id) values ($1,$2), ($2,$1)`, owner.ID, friend.ID)
	list, item, product := uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into price_book_products (id, user_id, name, name_normalized, unit, default_pack_size, default_pack_unit)
		values ($1,$2,'Milk','milk','L',1,'L')`, product, owner.ID)
	env.ExecWorker(t, `insert into shopping_lists (id, owner_user_id, name, currency) values ($1,$2,'Weekly','INR')`, list, owner.ID)
	env.ExecWorker(t, `insert into shopping_list_members (list_id, user_id, added_by) values ($1,$2,$3)`, list, friend.ID, owner.ID)
	env.ExecWorker(t, `insert into shopping_list_items (id, list_id, name) values ($1,$2,'Milk')`, item, list)

	if _, err := execAsUser(env, friend.ID, `update shopping_list_items set product_id = $2, product_owner_user_id = $3 where id = $1`,
		item, product, owner.ID); pgCode(err) != "42501" {
		t.Fatalf("someone linked another person's product: %v", err)
	}
	if n, err := execAsUser(env, owner.ID, `update shopping_list_items set product_id = $2, product_owner_user_id = $3 where id = $1`,
		item, product, owner.ID); err != nil || n != 1 {
		t.Fatalf("own link: %d %v", n, err)
	}
	// The friend edits the linked item, and may unlink it, but never reads
	// the product itself.
	if n, err := execAsUser(env, friend.ID, `update shopping_list_items set note = 'full cream' where id = $1`, item); err != nil || n != 1 {
		t.Fatalf("friend edit of a linked item: %d %v", n, err)
	}
	if countAsUser(t, env, friend.ID, `select count(*) from price_book_products where id = $1`, product) != 0 {
		t.Fatal("a list member reads the linked product")
	}
	// Deleting the product (account deletion) unlinks the item.
	env.ExecWorker(t, `delete from price_book_products where id = $1`, product)
	if countAsUser(t, env, owner.ID, `select count(*) from shopping_list_items where id = $1 and product_id is null and product_owner_user_id is null`, item) != 1 {
		t.Fatal("the item kept a link to a deleted product")
	}
}
