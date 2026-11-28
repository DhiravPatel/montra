package giftregister

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/outbox"
)

// Sharing with one co-editor (docs/PENDING_FEATURE.md §3.4 E). The owner
// invites one friend; the friend sees nothing of the register until they
// accept. Removing the co-editor, and the co-editor leaving, end their
// access in the same transaction; their past entries stay, shown as added
// by a former editor.

// Invitation statuses.
const (
	InvitePending   = "pending"
	InviteAccepted  = "accepted"
	InviteDeclined  = "declined"
	InviteCancelled = "cancelled"
)

// GiftOwnerInvitation is the pending co-editor invitation, as its owner sees
// it.
type GiftOwnerInvitation struct {
	ID        uuid.UUID  `json:"id"`
	Invitee   GiftPerson `json:"invitee"`
	InvitedAt time.Time  `json:"invited_at"`
}

// GiftInvitation is a co-editor invitation addressed to you.
type GiftInvitation struct {
	ID         uuid.UUID  `json:"id"`
	RegisterID uuid.UUID  `json:"register_id"`
	Owner      GiftPerson `json:"owner" doc:"Who invited you (the register's owner)"`
	Status     string     `json:"status" enum:"pending,accepted,declined,cancelled"`
	InvitedAt  time.Time  `json:"invited_at"`
}

// pendingInvitation is a register's pending invitation, if any (owner).
func pendingInvitation(ctx context.Context, tx pgx.Tx, registerID uuid.UUID) (*GiftOwnerInvitation, error) {
	var x GiftOwnerInvitation
	err := tx.QueryRow(ctx, `select i.id, i.invitee_user_id, p.display_name, i.created_at from gift_register_invitations i
		left join lateral montra.minimal_profile(i.invitee_user_id) p on true
		where i.register_id = $1 and i.status = 'pending'`, registerID).Scan(&x.ID, &x.Invitee.UserID, &x.Invitee.DisplayName, &x.InvitedAt)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &x, nil
}

// lockOwn locks the caller's own register (created on first use) and checks
// its version.
func lockOwn(ctx context.Context, tx pgx.Tx, me uuid.UUID) (*register, error) {
	own, err := ensureOwn(ctx, tx, me)
	if err != nil {
		return nil, err
	}
	return loadRegister(ctx, tx, own.ID, true)
}

// GiftCoEditorInput invites the one co-editor (a friend).
type GiftCoEditorInput struct {
	Version int32     `json:"version" doc:"The register's version"`
	UserID  uuid.UUID `json:"user_id" doc:"One of your friends"`
}

// InviteCoEditor invites one friend to co-edit the caller's own register
// (owner only). Nothing is shared until they accept. Inviting the person
// already invited (or already the co-editor) answers the register as it is,
// so a retry is safe.
func (s *Service) InviteCoEditor(ctx context.Context, in GiftCoEditorInput) (*GiftRegister, error) {
	var out *GiftRegister
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := lockOwn(ctx, tx, me)
		if err != nil {
			return err
		}
		pending, err := pendingInvitation(ctx, tx, r.ID)
		if err != nil {
			return err
		}
		if (r.CoEditor != nil && *r.CoEditor == in.UserID) || (pending != nil && pending.Invitee.UserID == in.UserID) {
			out, err = s.registerDTO(ctx, tx, me, r)
			return err
		}
		if in.Version != r.Version {
			return apperr.VersionConflict()
		}
		if r.CoEditor != nil {
			return apperr.ConflictCode("co_editor_exists", "Your register already has a co-editor. Remove them first.", nil)
		}
		if pending != nil {
			return apperr.ConflictCode("co_editor_invitation_pending", "You have already invited someone. Cancel that invitation first.", nil)
		}
		var friends bool
		if err := tx.QueryRow(ctx, `select $1::uuid <> $2::uuid and montra.are_connected($1::uuid, $2::uuid) and not montra.is_blocked_between($1::uuid, $2::uuid)`,
			me, in.UserID).Scan(&friends); err != nil {
			return err
		}
		if !friends {
			return apperr.Rule("co_editor_must_be_friend", "Choose one of your friends.", nil)
		}
		id := uuid.New()
		if _, err := tx.Exec(ctx, `insert into gift_register_invitations (id, register_id, invitee_user_id, invited_by) values ($1,$2,$3,$4)`,
			id, r.ID, in.UserID, me); err != nil {
			if database.IsUniqueViolation(err, "gift_register_invitations_pending_key") {
				return apperr.ConflictCode("co_editor_invitation_pending", "You have already invited someone. Cancel that invitation first.", nil)
			}
			return err
		}
		if _, err := tx.Exec(ctx, `update gift_registers set version = version + 1 where id = $1`, r.ID); err != nil {
			return err
		}
		if err := record(ctx, tx, me, r, "gift_register", r.ID, "co_editor_invited", map[string]any{"invitation_id": id,
			"invitee_user_id": in.UserID}); err != nil {
			return err
		}
		uid := in.UserID
		if err := outbox.Emit(ctx, tx, outbox.Event{Type: EventInvited, AggregateType: "gift_register", AggregateID: r.ID, UserID: &uid,
			Payload: map[string]any{"invitation_id": id, "register_id": r.ID}}); err != nil {
			return err
		}
		if r, err = loadRegister(ctx, tx, r.ID, false); err != nil {
			return err
		}
		out, err = s.registerDTO(ctx, tx, me, r)
		return err
	})
	return out, err
}

// CancelInvitation withdraws the pending invitation (owner only).
func (s *Service) CancelInvitation(ctx context.Context, version int32) (*GiftRegister, error) {
	var out *GiftRegister
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := lockOwn(ctx, tx, me)
		if err != nil {
			return err
		}
		if version != r.Version {
			return apperr.VersionConflict()
		}
		pending, err := pendingInvitation(ctx, tx, r.ID)
		if err != nil {
			return err
		}
		if pending == nil {
			return apperr.NotFound("invitation")
		}
		if _, err := tx.Exec(ctx, `update gift_register_invitations set status = 'cancelled', responded_at = $2, version = version + 1
			where id = $1`, pending.ID, s.now()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update gift_registers set version = version + 1 where id = $1`, r.ID); err != nil {
			return err
		}
		if err := record(ctx, tx, me, r, "gift_register", r.ID, "co_editor_invitation_cancelled", map[string]any{"invitation_id": pending.ID,
			"invitee_user_id": pending.Invitee.UserID}); err != nil {
			return err
		}
		if r, err = loadRegister(ctx, tx, r.ID, false); err != nil {
			return err
		}
		out, err = s.registerDTO(ctx, tx, me, r)
		return err
	})
	return out, err
}

// RemoveCoEditor ends the co-editor's access at once (owner only). Their
// past entries stay, shown as added by a former editor.
func (s *Service) RemoveCoEditor(ctx context.Context, version int32) (*GiftRegister, error) {
	var out *GiftRegister
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := lockOwn(ctx, tx, me)
		if err != nil {
			return err
		}
		if version != r.Version {
			return apperr.VersionConflict()
		}
		if r.CoEditor == nil {
			return apperr.NotFound("co-editor")
		}
		if _, err := tx.Exec(ctx, `update gift_registers set co_editor_user_id = null, co_editor_since = null, version = version + 1 where id = $1`,
			r.ID); err != nil {
			return err
		}
		if err := record(ctx, tx, me, r, "gift_register", r.ID, "co_editor_removed", map[string]any{"co_editor_user_id": *r.CoEditor}); err != nil {
			return err
		}
		// Their season alerts are hidden at once (RLS) and cleared by the
		// next season evaluation.
		if err := changed(ctx, tx, r); err != nil {
			return err
		}
		if r, err = loadRegister(ctx, tx, r.ID, false); err != nil {
			return err
		}
		out, err = s.registerDTO(ctx, tx, me, r)
		return err
	})
	return out, err
}

// Leave lets the co-editor stop editing someone's register. Their access
// ends in this transaction; their past entries stay, shown as added by a
// former editor.
func (s *Service) Leave(ctx context.Context, registerID uuid.UUID) error {
	return s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		r, err := loadRegister(ctx, tx, registerID, false)
		if err != nil {
			return err
		}
		if r.Owner == me {
			return apperr.Rule("owner_cannot_leave", "This is your own register. Remove your co-editor instead.", nil)
		}
		// Their own season alerts go with them (read while they can still
		// open the register).
		if _, err := tx.Exec(ctx, `delete from budget_alerts where user_id = $1 and gift_season_id in
			(select id from gift_seasons where register_id = $2)`, me, r.ID); err != nil {
			return err
		}
		var left *bool
		if err := tx.QueryRow(ctx, `select montra.leave_gift_register($1)`, r.ID).Scan(&left); err != nil {
			return err
		}
		if left == nil || !*left {
			return apperr.NotFound("gift register")
		}
		if err := record(ctx, tx, me, r, "gift_register", r.ID, "co_editor_left", nil); err != nil {
			return err
		}
		return changed(ctx, tx, r)
	})
}

// Invitations lists the pending co-editor invitations addressed to the
// caller (the inbox), newest first.
func (s *Service) Invitations(ctx context.Context) ([]GiftInvitation, error) {
	out := []GiftInvitation{}
	err := s.read(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		rows, err := tx.Query(ctx, `select i.id, i.register_id, i.invited_by, p.display_name, i.status, i.created_at
			from gift_register_invitations i left join lateral montra.minimal_profile(i.invited_by) p on true
			where i.invitee_user_id = $1 and i.status = 'pending' and i.invited_by is not null
			  and not montra.is_blocked_between(i.invited_by, $1)
			order by i.created_at desc, i.id limit 50`, me)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (GiftInvitation, error) {
			var x GiftInvitation
			err := row.Scan(&x.ID, &x.RegisterID, &x.Owner.UserID, &x.Owner.DisplayName, &x.Status, &x.InvitedAt)
			return x, err
		})
		return err
	})
	return out, err
}

// invitationFor reads an invitation addressed to the caller (404 for anyone
// else, and between people who blocked each other).
func invitationFor(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (registerID, owner uuid.UUID, status string, err error) {
	var by *uuid.UUID
	var blocked bool
	err = tx.QueryRow(ctx, `select register_id, invited_by, status, invited_by is not null and montra.is_blocked_between(invited_by, $2)
		from gift_register_invitations where id = $1 and invitee_user_id = $2`, id, me).Scan(&registerID, &by, &status, &blocked)
	if database.IsNoRows(err) || (err == nil && (by == nil || blocked)) {
		return registerID, owner, status, apperr.NotFound("invitation")
	}
	if err != nil {
		return registerID, owner, status, err
	}
	return registerID, *by, status, nil
}

func errNotPending() error {
	return apperr.ConflictCode("invitation_not_pending", "This invitation was already answered or withdrawn.", nil)
}

// answered tells the owner the invitation was answered (no names).
func answered(ctx context.Context, tx pgx.Tx, registerID, owner, invitation uuid.UUID, answer string) error {
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventInvitationAnswered, AggregateType: "gift_register", AggregateID: registerID, UserID: &owner,
		Payload: map[string]any{"invitation_id": invitation, "register_id": registerID, "answer": answer}})
}

// AcceptInvitation makes the caller the register's co-editor: from now on
// they see and edit the whole register.
func (s *Service) AcceptInvitation(ctx context.Context, id uuid.UUID) (*GiftRegister, error) {
	var out *GiftRegister
	err := s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		regID, owner, _, err := invitationFor(ctx, tx, me, id)
		if err != nil {
			return err
		}
		var res string
		if err := tx.QueryRow(ctx, `select montra.accept_gift_register_invitation($1)`, id).Scan(&res); err != nil {
			return err
		}
		switch res {
		case InviteAccepted:
		case "not_found":
			return apperr.NotFound("invitation")
		case "not_friends":
			return apperr.Rule("co_editor_must_be_friend", "Choose one of your friends.", nil)
		default: // not_pending, co_editor_exists
			return errNotPending()
		}
		r, err := loadRegister(ctx, tx, regID, false)
		if err != nil {
			return err
		}
		if err := record(ctx, tx, me, r, "gift_register", r.ID, "co_editor_invitation_accepted", map[string]any{"invitation_id": id}); err != nil {
			return err
		}
		if err := answered(ctx, tx, r.ID, owner, id, InviteAccepted); err != nil {
			return err
		}
		if err := changed(ctx, tx, r); err != nil {
			return err
		}
		out, err = s.registerDTO(ctx, tx, me, r)
		return err
	})
	return out, err
}

// DeclineInvitation turns the invitation down; nothing of the register was
// ever shared.
func (s *Service) DeclineInvitation(ctx context.Context, id uuid.UUID) error {
	return s.write(ctx, func(tx pgx.Tx, me uuid.UUID) error {
		regID, owner, status, err := invitationFor(ctx, tx, me, id)
		if err != nil {
			return err
		}
		if status != InvitePending {
			return errNotPending()
		}
		tag, err := tx.Exec(ctx, `update gift_register_invitations set status = 'declined', responded_at = $3, version = version + 1
			where id = $1 and invitee_user_id = $2 and status = 'pending'`, id, me, s.now())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotPending()
		}
		rid := regID
		if err := audit.Record(ctx, tx, audit.Event{UserID: &owner, ActorUserID: &me, EntityType: "gift_register", EntityID: &rid,
			Action: "co_editor_invitation_declined", Changes: map[string]any{"invitation_id": id}}); err != nil {
			return err
		}
		return answered(ctx, tx, regID, owner, id, InviteDeclined)
	})
}
