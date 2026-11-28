package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Money Map is owner-only at the table level: a stranger and even a
// trusted contact read nothing from any Money Map table. A contact reaches
// only their own contact row's safe fields and, once released, their own
// copy through the narrow security-definer functions, which check the
// caller. The API role never deletes maps, contacts, copies or the log,
// never writes requests directly and never fakes a log entry for someone
// else.
func TestMoneyMapIsOwnerOnly(t *testing.T) {
	env := dbtest.Setup(t)
	owner := env.CreateUser(t, "Map RLS Owner")
	contact := env.CreateUser(t, "Map RLS Contact")
	stranger := env.CreateUser(t, "Map RLS Stranger")
	cid, eid, sid, rid := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into money_maps (user_id, rules_enabled, rules_saved_at, state, cycle, check_in_started_at)
		values ($1, true, now(), 'contact_may_request', 1, now())`, owner.ID)
	env.ExecWorker(t, `insert into money_map_entries (id, user_id, section, content_ciphertext, content_key_id) values ($1,$2,'accounts','\x01','k')`,
		eid, owner.ID)
	env.ExecWorker(t, `insert into money_map_contacts (id, owner_user_id, contact_user_id, status, sections) values ($1,$2,$3,'accepted','{accounts}')`,
		cid, owner.ID, contact.ID)
	env.ExecWorker(t, `insert into money_map_snapshots (id, owner_user_id, contact_id, contact_user_id, owner_name, kind, sections,
		content_ciphertext, content_key_id, taken_at) values ($1,$2,$3,$4,'Owner','manual','{accounts}','\x02','k',now())`, sid, owner.ID, cid, contact.ID)
	env.ExecWorker(t, `insert into money_map_access_log (owner_user_id, actor_user_id, contact_id, action, at) values ($1,$2,$3,'nominated',now())`,
		owner.ID, owner.ID, cid)

	tables := map[string]string{
		"money_maps": "user_id", "money_map_entries": "user_id", "money_map_contacts": "owner_user_id",
		"money_map_snapshots": "owner_user_id", "money_map_access_log": "owner_user_id",
	}
	for tbl, col := range tables {
		q := `select count(*) from ` + tbl + ` where ` + col + ` = $1`
		if n := countAsUser(t, env, owner.ID, q, owner.ID); n == 0 {
			t.Fatalf("the owner reads nothing from %s", tbl)
		}
		for _, u := range []uuid.UUID{contact.ID, stranger.ID} {
			if n := countAsUser(t, env, u, q, owner.ID); n != 0 {
				t.Fatalf("%s reads %d rows of %s directly", u, n, tbl)
			}
			if n, err := execAsUser(env, u, `update `+tbl+` set `+col+` = `+col+` where `+col+` = $1`, owner.ID); err == nil && n != 0 {
				t.Fatalf("%s updated %s", u, tbl)
			}
		}
	}
	// The contact cannot read the copy row directly either.
	if n := countAsUser(t, env, contact.ID, `select count(*) from money_map_snapshots where contact_user_id = $1`, contact.ID); n != 0 {
		t.Fatal("the contact reads the snapshot table directly")
	}
	// The API role deletes no maps, contacts, copies or log rows, and writes no request directly.
	for _, tbl := range []string{"money_maps", "money_map_contacts", "money_map_snapshots", "money_map_access_log"} {
		if _, err := execAsUser(env, owner.ID, `delete from `+tbl+` where `+tables[tbl]+` = $1`, owner.ID); err == nil {
			t.Fatalf("the API role deleted from %s", tbl)
		}
	}
	if _, err := execAsUser(env, contact.ID, `insert into money_map_requests (owner_user_id, contact_id, cycle, requested_at) values ($1,$2,1,now())`,
		owner.ID, cid); err == nil {
		t.Fatal("a contact inserted a request directly")
	}
	// Nobody writes a log row in someone else's name, and only manual copies are made through the API role.
	if _, err := execAsUser(env, stranger.ID, `insert into money_map_access_log (owner_user_id, actor_user_id, action, at) values ($1,$2,'viewed',now())`,
		owner.ID, stranger.ID); err == nil {
		t.Fatal("a stranger wrote to the owner's access log")
	}
	if _, err := execAsUser(env, owner.ID, `insert into money_map_snapshots (owner_user_id, contact_user_id, owner_name, kind, sections,
		content_ciphertext, content_key_id, taken_at) values ($1,$2,'Owner','release','{accounts}','\x02','k',now())`, owner.ID, contact.ID); err == nil {
		t.Fatal("the API role made a release copy")
	}
	if _, err := execAsUser(env, stranger.ID, `insert into money_map_entries (user_id, section, content_ciphertext, content_key_id)
		values ($1,'accounts','\x01','k')`, owner.ID); err == nil {
		t.Fatal("a stranger added to the owner's map")
	}

	// The narrow functions: the contact sees their own row and copy; a stranger nothing.
	if n := countAsUser(t, env, contact.ID, `select count(*) from montra.money_map_contact_rows(null)`); n != 1 {
		t.Fatalf("the contact sees %d rows", n)
	}
	if n := countAsUser(t, env, stranger.ID, `select count(*) from montra.money_map_contact_rows(null)`); n != 0 {
		t.Fatal("a stranger sees contact rows")
	}
	if n := countAsUser(t, env, contact.ID, `select count(*) from montra.money_map_snapshot_read($1)`, sid); n != 1 {
		t.Fatal("the contact reads their copy through the function")
	}
	for _, u := range []uuid.UUID{stranger.ID, owner.ID} {
		if n := countAsUser(t, env, u, `select count(*) from montra.money_map_snapshot_read($1)`, sid); n != 0 {
			t.Fatalf("%s reads the contact's copy through the function", u)
		}
		if n := countAsUser(t, env, u, `select count(*) from montra.money_map_contact_rows($1)`, cid); n != 0 {
			t.Fatalf("%s reads the contact row through the function", u)
		}
	}
	if n := countAsUser(t, env, stranger.ID, `select count(*) from (select montra.money_map_contact_request($1, $2, 1, null, null, now()) r) x
		where r is not null`, cid, rid); n != 0 {
		t.Fatal("a stranger requested access")
	}
	if n := countAsUser(t, env, stranger.ID, `select count(*) from (select montra.money_map_snapshot_log($1, 'viewed', now()) r) x where r`, sid); n != 0 {
		t.Fatal("a stranger logged a view")
	}
	if n := countAsUser(t, env, stranger.ID, `select count(*) from (select montra.money_map_contact_respond($1, true, now()) r) x
		where r is not null`, cid); n != 0 {
		t.Fatal("a stranger answered the invitation")
	}
	// The contact's request goes through the function, once per cycle.
	if n := countAsUser(t, env, contact.ID, `select montra.money_map_contact_request($1, $2, 1, null, null, now())`, cid, rid); n != 1 {
		t.Fatalf("the contact's request counts %d", n)
	}
	if _, err := execAsUser(env, contact.ID, `select montra.money_map_contact_request($1, $2, 1, null, null, now())`, cid, uuid.New()); err == nil {
		t.Fatal("a second request in the same cycle")
	}
	// Revoked copies are unreadable.
	env.ExecWorker(t, `update money_map_snapshots set revoked_at = now(), content_ciphertext = null, content_key_id = null where id = $1`, sid)
	if n := countAsUser(t, env, contact.ID, `select count(*) from montra.money_map_snapshot_read($1)`, sid); n != 0 {
		t.Fatal("a revoked copy is still readable")
	}
}

// Review fixes (migration 20261119000074): the requests table is owner-only
// too, and the narrow functions cannot be used to learn more than the
// contact needs or to get around a rule: names only for linked people, a
// contact-safe state (no check-in signal, nothing for an invitation), no
// request within 30 days of a denial, no waiting period without the
// caller's own request, no answer or copy across a block, and no copy
// without its own accepted contact row. The API role can only make a
// manual copy for one of the owner's accepted contacts.
func TestMoneyMapNarrowFunctionsDoNotOverReturn(t *testing.T) {
	env := dbtest.Setup(t)
	owner := env.CreateUser(t, "Map Probe Owner")
	contact := env.CreateUser(t, "Map Probe Contact")
	invited := env.CreateUser(t, "Map Probe Invited")
	stranger := env.CreateUser(t, "Map Probe Stranger")
	cid, iid, rid := uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into money_maps (user_id, rules_enabled, rules_saved_at, state, cycle, check_in_started_at)
		values ($1, true, now(), 'check_in_pending', 3, now())`, owner.ID)
	env.ExecWorker(t, `insert into money_map_contacts (id, owner_user_id, contact_user_id, status, sections) values ($1,$2,$3,'accepted','{accounts}'),
		($4,$2,$5,'invited','{accounts}')`, cid, owner.ID, contact.ID, iid, invited.ID)

	// Requests are owner-only at the table level.
	env.ExecWorker(t, `insert into money_map_requests (id, owner_user_id, contact_id, cycle, requested_at, status, decided_at)
		values ($1,$2,$3,1,now(),'denied',now())`, rid, owner.ID, cid)
	if n := countAsUser(t, env, owner.ID, `select count(*) from money_map_requests where owner_user_id = $1`, owner.ID); n != 1 {
		t.Fatalf("the owner reads %d requests", n)
	}
	for _, u := range []uuid.UUID{contact.ID, stranger.ID} {
		if n := countAsUser(t, env, u, `select count(*) from money_map_requests where owner_user_id = $1`, owner.ID); n != 0 {
			t.Fatalf("%s reads the owner's requests", u)
		}
		if n, err := execAsUser(env, u, `update money_map_requests set status = 'pending' where owner_user_id = $1`, owner.ID); err == nil && n != 0 {
			t.Fatalf("%s updated the owner's requests", u)
		}
	}

	// Names only between linked people.
	if got := scalarAsUser(t, env, stranger.ID, `select montra.money_map_party_name($1)`, owner.ID); got != "" {
		t.Fatalf("a stranger probed the owner's name: %q", got)
	}
	if got := scalarAsUser(t, env, contact.ID, `select montra.money_map_party_name($1)`, owner.ID); got != "Test Map Probe Owner" {
		t.Fatalf("the contact sees the owner's name: %q", got)
	}
	if got := scalarAsUser(t, env, contact.ID, `select montra.money_map_party_name($1)`, invited.ID); got != "" {
		t.Fatalf("a contact probed another contact's name: %q", got)
	}

	// A contact-safe state: check-ins under way read active_owner, and an
	// invited contact learns neither the state nor the cycle.
	state := func(u uuid.UUID) string {
		return scalarAsUser(t, env, u, `select map_state || ':' || map_cycle from montra.money_map_contact_rows(null)`)
	}
	if got := state(contact.ID); got != "active_owner:3" {
		t.Fatalf("check-ins under way are visible to the contact: %s", got)
	}
	env.ExecWorker(t, `update money_maps set state = 'contact_may_request' where user_id = $1`, owner.ID)
	if got := state(contact.ID); got != "contact_may_request:3" {
		t.Fatalf("the accepted contact sees they can request: %s", got)
	}
	if got := state(invited.ID); got != "active_owner:0" {
		t.Fatalf("an invited contact sees the map's state: %s", got)
	}

	// A stranger locks, answers and starts nothing.
	if got := scalarAsUser(t, env, stranger.ID, `select montra.money_map_contact_lock($1)::text`, cid); got != "false" {
		t.Fatal("a stranger locked the contact row")
	}
	if got := scalarAsUser(t, env, stranger.ID, `select montra.money_map_contact_begin_waiting($1, 3, now())::text`, cid); got != "false" {
		t.Fatal("a stranger started the waiting period")
	}
	// No waiting period without the caller's own request.
	if got := scalarAsUser(t, env, contact.ID, `select montra.money_map_contact_begin_waiting($1, 3, now())::text`, cid); got != "false" {
		t.Fatal("a waiting period started without a request")
	}
	// No request within 30 days of a denial.
	env.ExecWorker(t, `update money_map_contacts set request_blocked_until = now() + interval '30 days' where id = $1`, cid)
	if got := scalarAsUser(t, env, contact.ID, `select montra.money_map_contact_request($1, $2, 3, null, null, now())::text`, cid, uuid.New()); got != "" {
		t.Fatal("a denied contact requested within 30 days")
	}
	env.ExecWorker(t, `update money_map_contacts set request_blocked_until = now() - interval '1 day' where id = $1`, cid)
	if got := scalarAsUser(t, env, contact.ID, `select montra.money_map_contact_request($1, $2, 3, null, null, now())::text`, cid, uuid.New()); got != "1" {
		t.Fatalf("the contact requests after the block: %q", got)
	}
	if got := scalarAsUser(t, env, contact.ID, `select montra.money_map_contact_begin_waiting($1, 3, now())::text`, cid); got != "true" {
		t.Fatal("the contact's own request starts the waiting period")
	}

	// A block stops an answer to an invitation.
	env.ExecWorker(t, `insert into user_blocks (blocker_id, blocked_id) values ($1, $2)`, owner.ID, invited.ID)
	if got := scalarAsUser(t, env, invited.ID, `select montra.money_map_contact_respond($1, true, now())::text`, iid); got != "" {
		t.Fatal("a blocked contact accepted")
	}

	// Copies: only with their own accepted contact row, or after the
	// owner's account deletion (purge_after set).
	orphan, foreign, own := uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into money_map_snapshots (id, owner_user_id, contact_id, contact_user_id, owner_name, kind, sections,
		content_ciphertext, content_key_id, taken_at) values
		($1,$4,null,$5,'Owner','manual','{accounts}','\x02','k',now()),
		($2,$6,$7,$5,'Owner','manual','{accounts}','\x02','k',now()),
		($3,$4,$7,$5,'Owner','manual','{accounts}','\x02','k',now())`, orphan, foreign, own, owner.ID, contact.ID, stranger.ID, cid)
	for _, id := range []uuid.UUID{orphan, foreign} {
		if n := countAsUser(t, env, contact.ID, `select count(*) from montra.money_map_snapshot_read($1)`, id); n != 0 {
			t.Fatalf("copy %s without its own contact row is readable", id)
		}
		if got := scalarAsUser(t, env, contact.ID, `select montra.money_map_snapshot_log($1, 'viewed', now())::text`, id); got != "false" {
			t.Fatalf("copy %s without its own contact row was logged", id)
		}
	}
	if n := countAsUser(t, env, contact.ID, `select count(*) from montra.money_map_snapshot_read($1)`, own); n != 1 {
		t.Fatal("the contact's own copy is readable")
	}
	env.ExecWorker(t, `update money_map_snapshots set purge_after = now() + interval '90 days' where id = $1`, orphan)
	if n := countAsUser(t, env, contact.ID, `select count(*) from montra.money_map_snapshot_read($1)`, orphan); n != 1 {
		t.Fatal("a copy kept after the owner's account deletion is readable")
	}

	// The API role makes manual copies for its own accepted contacts only.
	if _, err := execAsUser(env, owner.ID, `insert into money_map_snapshots (owner_user_id, contact_id, contact_user_id, owner_name, kind, sections,
		content_ciphertext, content_key_id, taken_at) values ($1,null,$2,'Owner','manual','{accounts}','\x02','k',now())`, owner.ID, stranger.ID); err == nil {
		t.Fatal("the owner pushed a copy to someone who is not their contact")
	}
	if _, err := execAsUser(env, owner.ID, `insert into money_map_snapshots (owner_user_id, contact_id, contact_user_id, owner_name, kind, sections,
		content_ciphertext, content_key_id, taken_at) values ($1,$2,$3,'Owner','manual','{accounts}','\x02','k',now())`, owner.ID, cid, stranger.ID); err == nil {
		t.Fatal("a copy on a contact row for someone else")
	}
	if _, err := execAsUser(env, owner.ID, `insert into money_map_snapshots (owner_user_id, contact_id, contact_user_id, owner_name, kind, sections,
		content_ciphertext, content_key_id, taken_at) values ($1,$2,$3,'Owner','manual','{accounts}','\x02','k',now())`, owner.ID, iid, invited.ID); err == nil {
		t.Fatal("a copy for a contact who has not accepted")
	}
	if _, err := execAsUser(env, owner.ID, `insert into money_map_snapshots (owner_user_id, contact_id, contact_user_id, owner_name, kind, sections,
		content_ciphertext, content_key_id, taken_at) values ($1,$2,$3,'Owner','manual','{accounts}','\x02','k',now())`, owner.ID, cid, contact.ID); err != nil {
		t.Fatalf("a manual copy for an accepted contact: %v", err)
	}
	if _, err := execAsUser(env, owner.ID, `update money_map_snapshots set contact_user_id = $2 where id = $1`, own, stranger.ID); err == nil {
		t.Fatal("the owner moved a live copy to someone else")
	}
	if n, err := execAsUser(env, owner.ID, `update money_map_snapshots set revoked_at = now(), content_ciphertext = null, content_key_id = null
		where id = $1`, own); err != nil || n != 1 {
		t.Fatalf("the owner revokes a copy: %d %v", n, err)
	}
}
