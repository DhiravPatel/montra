package rls_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/dbtest"
)

// scalarAsUser runs a query returning one text value as the user.
func scalarAsUser(t *testing.T, env *dbtest.Env, user uuid.UUID, sql string, args ...any) string {
	t.Helper()
	var v *string
	ctx := context.Background()
	if err := env.App.WithUserTx(ctx, user, func(tx pgx.Tx) error { return tx.QueryRow(ctx, sql, args...).Scan(&v) }); err != nil {
		t.Fatalf("query as user: %v", err)
	}
	if v == nil {
		return ""
	}
	return *v
}

// Gift Register: the owner and the one co-editor (while they have not
// blocked each other) see and change every part of a register; nobody else
// reads or writes anything. The co-editor cannot change who the co-editor
// is, and nobody can put rows into a register they cannot open.
func TestGiftRegisterIsOwnerAndCoEditorOnly(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Gift Owner")
	b := env.CreateUser(t, "Gift CoEditor")
	c := env.CreateUser(t, "Gift Stranger")
	reg, fam, ev, gift, season, photo := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into gift_registers (id, owner_user_id, default_currency, co_editor_user_id, co_editor_since) values ($1,$2,'INR',$3,now())`,
		reg, a.ID, b.ID)
	env.ExecWorker(t, `insert into gift_relation_amounts (register_id, relation, currency, amount_minor) values ($1,'friend','INR',110100)`, reg)
	env.ExecWorker(t, `insert into gift_families (id, register_id, name, added_by_user_id) values ($1,$2,'Sharma family',$3)`, fam, reg, a.ID)
	env.ExecWorker(t, `insert into gift_events (id, register_id, title, event_type, event_date, side) values ($1,$2,'Our wedding','wedding','2025-02-14','ours')`,
		ev, reg)
	env.ExecWorker(t, `insert into files (id, owner_user_id, storage_area, provider, bucket, object_key, purpose, status)
		values ($1,$2,'private','local_disk','b',$3,'gift_photo','ready')`, photo, a.ID, "k"+uuid.NewString()[:8])
	env.ExecWorker(t, `insert into gifts (id, register_id, family_id, event_id, direction, kind, amount_minor, currency, gift_date, photo_file_id, added_by_user_id)
		values ($1,$2,$3,$4,'received','cash',210100,'INR','2025-02-14',$5,$6)`, gift, reg, fam, ev, photo, a.ID)
	env.ExecWorker(t, `insert into gift_event_counts (event_id, register_id, currency, entries_minor, entries_count, counted_minor, difference_minor)
		values ($1,$2,'INR',210100,1,210100,0)`, ev, reg)
	env.ExecWorker(t, `insert into gift_seasons (id, register_id, name, starts_on, ends_on) values ($1,$2,'Season','2025-01-01','2025-03-01')`, season, reg)
	env.ExecWorker(t, `insert into gift_season_budgets (season_id, register_id, currency, amount_minor) values ($1,$2,'INR',100000)`, season, reg)
	alertA, alertB := uuid.New(), uuid.New()
	for _, x := range []struct{ id, user uuid.UUID }{{alertA, a.ID}, {alertB, b.ID}} {
		env.ExecWorker(t, `insert into budget_alerts (id, gift_season_id, user_id, period_start, kind, threshold, spent_minor, limit_minor, currency)
			values ($1,$2,$3,'2025-01-01','threshold',80,90000,100000,'INR')`, x.id, season, x.user)
	}

	tables := []string{
		`select count(*) from gift_registers where id = $1`,
		`select count(*) from gift_relation_amounts where register_id = $1`,
		`select count(*) from gift_families where register_id = $1`,
		`select count(*) from gift_events where register_id = $1`,
		`select count(*) from gifts where register_id = $1`,
		`select count(*) from gift_event_counts where register_id = $1`,
		`select count(*) from gift_seasons where register_id = $1`,
		`select count(*) from gift_season_budgets where register_id = $1`,
		`select count(*) from budget_alerts a join gift_seasons s on s.id = a.gift_season_id where s.register_id = $1`,
	}
	visible := func(u uuid.UUID) bool {
		t.Helper()
		seen := 0
		for _, q := range tables {
			if countAsUser(t, env, u, q, reg) > 0 {
				seen++
			}
		}
		if seen != 0 && seen != len(tables) {
			t.Fatalf("%s sees part of the register (%d of %d tables)", u, seen, len(tables))
		}
		return seen == len(tables)
	}
	photoVisible := func(u uuid.UUID) bool {
		return countAsUser(t, env, u, `select count(*) from files where id = $1`, photo) == 1
	}
	if !visible(a.ID) || !visible(b.ID) || visible(c.ID) {
		t.Fatal("owner and co-editor see everything, a stranger nothing")
	}
	if !photoVisible(b.ID) || photoVisible(c.ID) {
		t.Fatal("gift photo visibility")
	}

	// Writes: the stranger can neither change nor add anything.
	if n, _ := execAsUser(env, c.ID, `update gifts set amount_minor = 1 where id = $1`, gift); n != 0 {
		t.Fatal("a stranger changed a gift")
	}
	if n, _ := execAsUser(env, c.ID, `delete from gift_families where id = $1`, fam); n != 0 {
		t.Fatal("a stranger deleted a card")
	}
	if _, err := execAsUser(env, c.ID, `insert into gift_families (register_id, name) values ($1,'Injected')`, reg); err == nil {
		t.Fatal("a stranger added a card to someone's register")
	}
	if _, err := execAsUser(env, c.ID, `insert into gift_registers (owner_user_id, default_currency) values ($1,'INR')`, a.ID); err == nil {
		t.Fatal("a register was created for someone else")
	}
	// The co-editor edits entries and the rule, but not the co-editor.
	if n, err := execAsUser(env, b.ID, `update gifts set amount_minor = 250100 where id = $1`, gift); err != nil || n != 1 {
		t.Fatalf("co-editor edit: %d %v", n, err)
	}
	if n, err := execAsUser(env, b.ID, `update gift_registers set rule_kind = 'average' where id = $1`, reg); err != nil || n != 1 {
		t.Fatalf("co-editor rule: %d %v", n, err)
	}
	if _, err := execAsUser(env, b.ID, `update gift_registers set co_editor_user_id = $2 where id = $1`, reg, c.ID); err == nil {
		t.Fatal("the co-editor replaced themselves")
	}
	if _, err := execAsUser(env, b.ID, `delete from gift_registers where id = $1`, reg); err == nil {
		t.Fatal("the API role deleted a register")
	}
	// Season alerts are budget alerts: each person sees only their own.
	if countAsUser(t, env, b.ID, `select count(*) from budget_alerts where id = $1`, alertA) != 0 ||
		countAsUser(t, env, a.ID, `select count(*) from budget_alerts where id = $1`, alertB) != 0 {
		t.Fatal("a season alert of the other person is visible")
	}
	if _, err := execAsUser(env, c.ID, `insert into budget_alerts (gift_season_id, user_id, period_start, kind, threshold, spent_minor, limit_minor, currency)
		values ($1,$2,'2025-01-01','threshold',100,1,1,'INR')`, season, c.ID); err == nil {
		t.Fatal("a stranger attached an alert to someone's season")
	}
	// The co-editor cannot hand the register to someone else or change
	// when they joined.
	if _, err := execAsUser(env, b.ID, `update gift_registers set co_editor_since = now() - interval '1 year' where id = $1`, reg); err == nil {
		t.Fatal("the co-editor changed co_editor_since")
	}

	// A block ends the co-editor's access.
	env.ExecWorker(t, `insert into user_blocks (blocker_id, blocked_id) values ($1,$2)`, a.ID, b.ID)
	if visible(b.ID) || photoVisible(b.ID) {
		t.Fatal("a blocked co-editor still sees the register")
	}
	env.ExecWorker(t, `delete from user_blocks where blocker_id = $1`, a.ID)
	// Removal by the owner ends it at once, season alerts included.
	if n, err := execAsUser(env, a.ID, `update gift_registers set co_editor_user_id = null, co_editor_since = null where id = $1`, reg); err != nil || n != 1 {
		t.Fatalf("owner removal: %d %v", n, err)
	}
	if visible(b.ID) || !visible(a.ID) {
		t.Fatal("a removed co-editor still sees the register")
	}
	if countAsUser(t, env, b.ID, `select count(*) from budget_alerts where id = $1`, alertB) != 0 {
		t.Fatal("a removed co-editor still sees their season alert")
	}
}

// Co-editor invitations: the owner and the invitee see an invitation,
// nobody else (the co-editor included). Only the owner invites and
// cancels; only the invitee declines; accepting goes through
// montra.accept_gift_register_invitation, which is the only way an invitee
// becomes the co-editor. Leaving goes through montra.leave_gift_register.
func TestGiftRegisterInvitationsAndLeave(t *testing.T) {
	env := dbtest.Setup(t)
	a := env.CreateUser(t, "Inv Owner")
	b := env.CreateUser(t, "Inv Friend")
	c := env.CreateUser(t, "Inv Stranger")
	reg, inv := uuid.New(), uuid.New()
	env.ExecWorker(t, `insert into gift_registers (id, owner_user_id, default_currency) values ($1,$2,'INR')`, reg, a.ID)
	env.ExecWorker(t, `insert into user_connections (user_id, friend_id) values ($1,$2), ($2,$1)`, a.ID, b.ID)
	seesRegister := func(u uuid.UUID) bool {
		return countAsUser(t, env, u, `select count(*) from gift_registers where id = $1`, reg) == 1
	}

	// Inviting: only the owner, for their own register, as themselves.
	if _, err := execAsUser(env, c.ID, `insert into gift_register_invitations (register_id, invitee_user_id, invited_by) values ($1,$2,$2)`, reg, c.ID); err == nil {
		t.Fatal("a stranger invited themselves")
	}
	if _, err := execAsUser(env, a.ID, `insert into gift_register_invitations (register_id, invitee_user_id, invited_by, status) values ($1,$2,$3,'accepted')`,
		reg, b.ID, a.ID); err == nil {
		t.Fatal("an invitation was created as accepted")
	}
	if n, err := execAsUser(env, a.ID, `insert into gift_register_invitations (id, register_id, invitee_user_id, invited_by) values ($1,$2,$3,$4)`,
		inv, reg, b.ID, a.ID); err != nil || n != 1 {
		t.Fatalf("owner invites: %d %v", n, err)
	}
	q := `select count(*) from gift_register_invitations where id = $1`
	if countAsUser(t, env, a.ID, q, inv) != 1 || countAsUser(t, env, b.ID, q, inv) != 1 || countAsUser(t, env, c.ID, q, inv) != 0 {
		t.Fatal("invitation visibility: owner and invitee only")
	}
	if seesRegister(b.ID) {
		t.Fatal("the invitee sees the register before accepting")
	}
	// The invitee cannot make themselves co-editor or mark it accepted.
	if n, _ := execAsUser(env, b.ID, `update gift_registers set co_editor_user_id = $2, co_editor_since = now() where id = $1`, reg, b.ID); n != 0 {
		t.Fatal("the invitee wrote the register")
	}
	if _, err := execAsUser(env, b.ID, `update gift_register_invitations set status = 'accepted', responded_at = now() where id = $1`, inv); err == nil {
		t.Fatal("the invitee accepted without the function")
	}
	if _, err := execAsUser(env, a.ID, `update gift_register_invitations set status = 'declined', responded_at = now() where id = $1`, inv); err == nil {
		t.Fatal("the owner declined on the invitee's behalf")
	}
	if n, _ := execAsUser(env, c.ID, `update gift_register_invitations set status = 'cancelled', responded_at = now() where id = $1`, inv); n != 0 {
		t.Fatal("a stranger cancelled the invitation")
	}
	if _, err := execAsUser(env, a.ID, `delete from gift_register_invitations where id = $1`, inv); err == nil {
		t.Fatal("the API role deleted an invitation")
	}
	// A stranger cannot accept it; the invitee can.
	if got := scalarAsUser(t, env, c.ID, `select montra.accept_gift_register_invitation($1)`, inv); got != "not_found" {
		t.Fatalf("stranger accept: %s", got)
	}
	if got := scalarAsUser(t, env, b.ID, `select montra.accept_gift_register_invitation($1)`, inv); got != "accepted" {
		t.Fatalf("invitee accept: %s", got)
	}
	if !seesRegister(b.ID) || scalarAsUser(t, env, b.ID, `select montra.accept_gift_register_invitation($1)`, inv) != "not_pending" {
		t.Fatal("accepted once")
	}
	// The co-editor sees no invitations of the register (owner business).
	inv2 := uuid.New()
	env.ExecWorker(t, `insert into gift_register_invitations (id, register_id, invitee_user_id, invited_by, status, responded_at) values ($1,$2,$3,$4,'declined',now())`,
		inv2, reg, c.ID, a.ID)
	if countAsUser(t, env, b.ID, q, inv2) != 0 {
		t.Fatal("the co-editor sees the register's other invitations")
	}
	// Someone else cannot use the leave function on the co-editor's behalf.
	if got := scalarAsUser(t, env, c.ID, `select coalesce(montra.leave_gift_register($1), false)::text`, reg); got != "false" || !seesRegister(b.ID) {
		t.Fatal("a stranger removed the co-editor")
	}
	if got := scalarAsUser(t, env, b.ID, `select coalesce(montra.leave_gift_register($1), false)::text`, reg); got != "true" || seesRegister(b.ID) {
		t.Fatalf("leave: %s", got)
	}
}
