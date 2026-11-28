package rls_test

import (
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/dbtest"
)

// Lend & Borrow (000043, ADR-052): a private IOU is the owner's only; a
// shared one is visible to the owner and the counterpart (a draft only to
// the owner); child rows follow their IOU; notes are their author's only;
// nobody else reads or forges anything; history is never deleted by the
// API role; item photos are readable by both parties of a shared loan.
func TestLendBorrowVisibility(t *testing.T) {
	env := dbtest.Setup(t)
	owner := env.CreateUser(t, "LB Owner")
	cp := env.CreateUser(t, "LB Counterpart")
	other := env.CreateUser(t, "LB Other")
	shared, private, draft := uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into ious (id, owner_user_id, counterpart_user_id, counterpart_name, direction, visibility, status, currency, principal_minor,
		given_on, timezone) values
		($1,$4,$5,'Cp','lent','shared','open','INR',1000,current_date,'Asia/Kolkata'),
		($2,$4,null,'Typed','lent','private','open','INR',1000,current_date,'Asia/Kolkata'),
		($3,$4,$5,'Cp','lent','shared','draft','INR',1000,current_date,'Asia/Kolkata')`, shared, private, draft, owner.ID, cp.ID)
	rep := uuid.New()
	env.ExecWorker(t, `insert into iou_repayments (id, iou_id, recorded_by, recorded_role, amount_minor, currency, paid_on, status)
		values ($1,$2,$3,'borrower',100,'INR',current_date,'reported')`, rep, shared, cp.ID)
	env.ExecWorker(t, `insert into iou_forgivenesses (iou_id, forgiven_by, amount_minor, currency, forgiven_on) values ($1,$2,50,'INR',current_date)`, shared, owner.ID)
	env.ExecWorker(t, `insert into iou_reminders (iou_id, sender_id, recipient_id, delivered) values ($1,$2,$3,true)`, shared, owner.ID, cp.ID)
	env.ExecWorker(t, `insert into iou_change_proposals (iou_id, proposed_by, principal_minor) values ($1,$2,2000)`, shared, owner.ID)
	env.ExecWorker(t, `insert into lend_borrow_events (iou_id, actor_user_id, kind) values ($1,$2,'created'),($3,$2,'created'),($4,$2,'created')`,
		shared, owner.ID, private, draft)
	env.ExecWorker(t, `insert into lend_borrow_notes (author_user_id, iou_id, body) values ($1,$2,'owner note'),($3,$2,'cp note')`, owner.ID, shared, cp.ID)

	vis := func(u uuid.UUID, id uuid.UUID) int {
		return countAsUser(t, env, u, `select count(*) from ious where id = $1`, id)
	}
	cases := []struct {
		user  uuid.UUID
		id    uuid.UUID
		want  int
		label string
	}{
		{owner.ID, shared, 1, "owner/shared"}, {cp.ID, shared, 1, "counterpart/shared"}, {other.ID, shared, 0, "other/shared"},
		{owner.ID, private, 1, "owner/private"}, {cp.ID, private, 0, "counterpart/private"}, {other.ID, private, 0, "other/private"},
		{owner.ID, draft, 1, "owner/draft"}, {cp.ID, draft, 0, "counterpart/draft"},
	}
	for _, c := range cases {
		if got := vis(c.user, c.id); got != c.want {
			t.Errorf("%s: sees %d, want %d", c.label, got, c.want)
		}
	}
	for _, table := range []string{"iou_repayments", "iou_forgivenesses", "iou_reminders", "iou_change_proposals", "lend_borrow_events"} {
		q := `select count(*) from ` + table + ` where iou_id = $1`
		if n := countAsUser(t, env, cp.ID, q, shared); n != 1 {
			t.Errorf("counterpart reads %d rows of %s", n, table)
		}
		if n := countAsUser(t, env, other.ID, q, shared); n != 0 {
			t.Errorf("another user reads %d rows of %s", n, table)
		}
	}
	if n := countAsUser(t, env, cp.ID, `select count(*) from lend_borrow_events where iou_id in ($1,$2)`, private, draft); n != 0 {
		t.Errorf("counterpart reads the timeline of private records: %d", n)
	}
	// Notes are their author's only.
	if n := countAsUser(t, env, cp.ID, `select count(*) from lend_borrow_notes where iou_id = $1`, shared); n != 1 {
		t.Errorf("counterpart reads %d notes (only their own)", n)
	}
	if n := countAsUser(t, env, cp.ID, `select count(*) from lend_borrow_notes where body = 'owner note'`); n != 0 {
		t.Error("the owner's note is visible to the counterpart")
	}
	// Nobody forges or changes what they cannot see.
	if n, err := execAsUser(env, other.ID, `update ious set principal_minor = 1 where id = $1`, shared); err != nil || n != 0 {
		t.Errorf("another user's update: rows=%d err=%v", n, err)
	}
	if n, err := execAsUser(env, cp.ID, `update ious set principal_minor = 1 where id = $1`, draft); err != nil || n != 0 {
		t.Errorf("counterpart updated a draft: rows=%d err=%v", n, err)
	}
	if _, err := execAsUser(env, other.ID, `insert into ious (owner_user_id, counterpart_name, direction, visibility, status, currency, principal_minor,
		given_on, timezone) values ($1,'x','lent','private','open','INR',1,current_date,'UTC')`, owner.ID); pgCode(err) != "42501" {
		t.Errorf("forging an IOU for another user: %v", err)
	}
	if _, err := execAsUser(env, other.ID, `insert into iou_repayments (iou_id, recorded_by, recorded_role, amount_minor, currency, paid_on, status)
		values ($1,$2,'lender',1,'INR',current_date,'confirmed')`, shared, other.ID); pgCode(err) != "42501" {
		t.Errorf("a repayment on someone else's IOU: %v", err)
	}
	if _, err := execAsUser(env, cp.ID, `insert into lend_borrow_notes (author_user_id, iou_id, body) values ($1,$2,'x')`, owner.ID, private); pgCode(err) != "42501" {
		t.Errorf("a note on an invisible IOU: %v", err)
	}
	if _, err := execAsUser(env, other.ID, `insert into lend_borrow_events (iou_id, actor_user_id, kind) values ($1,$2,'created')`, shared, other.ID); pgCode(err) != "42501" {
		t.Errorf("an event on someone else's IOU: %v", err)
	}
	// History is never deleted or rewritten by the API role.
	for _, q := range []string{`delete from ious where id = $1`, `delete from iou_repayments where iou_id = $1`, `delete from iou_forgivenesses where iou_id = $1`,
		`delete from iou_reminders where iou_id = $1`, `delete from lend_borrow_events where iou_id = $1`, `delete from iou_change_proposals where iou_id = $1`,
		`update lend_borrow_events set kind = 'settled' where iou_id = $1`, `update iou_forgivenesses set amount_minor = 1 where iou_id = $1`} {
		if _, err := execAsUser(env, owner.ID, q, shared); pgCode(err) != "42501" {
			t.Errorf("%s: must be denied, got %v", q, err)
		}
	}

	// Item loans and their photos.
	file, item := uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into files (id, owner_user_id, storage_area, provider, bucket, object_key, purpose, status)
		values ($1,$2,'private','local_disk','b',$3,'item_loan_photo','ready')`, file, owner.ID, "k"+uuid.NewString()[:8])
	env.ExecWorker(t, `insert into item_loans (id, owner_user_id, counterpart_user_id, counterpart_name, direction, visibility, item_name, photo_file_id,
		condition_lent, lent_on, timezone) values ($1,$2,$3,'Cp','lent','shared','Drill',$4,'good',current_date,'Asia/Kolkata')`, item, owner.ID, cp.ID, file)
	for _, c := range []struct {
		user uuid.UUID
		want int
	}{{owner.ID, 1}, {cp.ID, 1}, {other.ID, 0}} {
		if n := countAsUser(t, env, c.user, `select count(*) from item_loans where id = $1`, item); n != c.want {
			t.Errorf("item loan visible %d times, want %d", n, c.want)
		}
		if n := countAsUser(t, env, c.user, `select count(*) from files where id = $1`, file); n != c.want {
			t.Errorf("item photo visible %d times, want %d", n, c.want)
		}
	}
	if _, err := execAsUser(env, owner.ID, `delete from item_loans where id = $1`, item); pgCode(err) != "42501" {
		t.Errorf("item loans must not be deleted by the API role: %v", err)
	}
}

// Item loan change proposals (000052): visible to both parties of the loan
// through it, never to anyone else; nobody forges one on a loan they cannot
// see or deletes one; a photo in a pending proposal is readable by the
// other party only while it waits.
func TestLendBorrowItemProposalVisibility(t *testing.T) {
	env := dbtest.Setup(t)
	owner := env.CreateUser(t, "LBP Owner")
	cp := env.CreateUser(t, "LBP Counterpart")
	other := env.CreateUser(t, "LBP Other")
	item, private, photo, prop := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into item_loans (id, owner_user_id, counterpart_user_id, counterpart_name, direction, visibility, acknowledgement, item_name,
		condition_lent, lent_on, timezone) values ($1,$2,$3,'Cp','lent','shared','confirmed','Drill','good',current_date,'Asia/Kolkata'),
		($4,$2,null,'Typed','lent','private','not_needed','Saw','good',current_date,'Asia/Kolkata')`, item, owner.ID, cp.ID, private)
	env.ExecWorker(t, `insert into files (id, owner_user_id, storage_area, provider, bucket, object_key, purpose, status)
		values ($1,$2,'private','local_disk','b',$3,'item_loan_photo','ready')`, photo, cp.ID, "k"+uuid.NewString()[:8])
	env.ExecWorker(t, `insert into item_loan_change_proposals (id, item_loan_id, proposed_by, photo_file_id) values ($1,$2,$3,$4)`, prop, item, cp.ID, photo)
	for _, c := range []struct {
		user uuid.UUID
		want int
	}{{owner.ID, 1}, {cp.ID, 1}, {other.ID, 0}} {
		if n := countAsUser(t, env, c.user, `select count(*) from item_loan_change_proposals where item_loan_id = $1`, item); n != c.want {
			t.Errorf("proposal visible %d times, want %d", n, c.want)
		}
		if n := countAsUser(t, env, c.user, `select count(*) from files where id = $1`, photo); n != c.want {
			t.Errorf("proposed photo visible %d times, want %d", n, c.want)
		}
	}
	// Once answered, the proposed photo is the proposer's again.
	env.ExecWorker(t, `update item_loan_change_proposals set status = 'withdrawn', decided_at = now() where id = $1`, prop)
	if n := countAsUser(t, env, owner.ID, `select count(*) from files where id = $1`, photo); n != 0 {
		t.Errorf("a withdrawn proposal's photo stays readable: %d", n)
	}
	if _, err := execAsUser(env, other.ID, `insert into item_loan_change_proposals (item_loan_id, proposed_by, item_name) values ($1,$2,'x')`,
		item, other.ID); pgCode(err) != "42501" {
		t.Errorf("a proposal on someone else's item loan: %v", err)
	}
	if _, err := execAsUser(env, cp.ID, `insert into item_loan_change_proposals (item_loan_id, proposed_by, item_name) values ($1,$2,'x')`,
		private, cp.ID); pgCode(err) != "42501" {
		t.Errorf("a proposal on a private item loan of someone else: %v", err)
	}
	if _, err := execAsUser(env, cp.ID, `insert into item_loan_change_proposals (item_loan_id, proposed_by, item_name) values ($1,$2,'x')`,
		item, owner.ID); pgCode(err) != "42501" {
		t.Errorf("a proposal in someone else's name: %v", err)
	}
	if n, err := execAsUser(env, other.ID, `update item_loan_change_proposals set status = 'accepted', decided_at = now() where id = $1`, prop); err != nil || n != 0 {
		t.Errorf("another user answered a proposal: rows=%d err=%v", n, err)
	}
	if _, err := execAsUser(env, owner.ID, `delete from item_loan_change_proposals where id = $1`, prop); pgCode(err) != "42501" {
		t.Errorf("proposals must not be deleted by the API role: %v", err)
	}
}
