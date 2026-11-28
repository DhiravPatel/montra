package kitty

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// KittyHandoverInput asks another member to take over holding the money.
type KittyHandoverInput struct {
	ToUserID uuid.UUID `json:"to_user_id" doc:"An active member of the group (added to the kitty if needed); they must accept"`
}

// KittyHandoverAction accepts, declines or cancels a handover.
type KittyHandoverAction struct {
	Version  int32  `json:"version"`
	Received string `json:"received,omitempty" doc:"accept: the amount you actually received. A difference from cash on hand is a discrepancy attributed to the outgoing holder, who absorbs it (an advance when more, their debt when less). A replacement receives nothing (leave it out or 0)"`
}

type handoverRow struct {
	ID          uuid.UUID
	From, To    uuid.UUID
	Status      string
	Replacement bool
	Version     int32
}

// HandOver asks a member to become the holder (idempotent). The holder
// hands over; when the holder deleted their account, a group admin asks
// instead (a replacement). Either way the new holder must accept.
func (s *Service) HandOver(ctx context.Context, key string, id uuid.UUID, in KittyHandoverInput) (*KittyDetailDTO, bool, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out KittyDetailDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "kitty.handover.create", struct {
			Kitty uuid.UUID
			In    KittyHandoverInput
		}{id, in}, func() (KittyDetailDTO, error) {
			k, a, err := s.access(ctx, tx, me, id, true)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			replacement := !a.Holder
			if replacement && (!a.Admin || !a.HolderDeleted) {
				return KittyDetailDTO{}, apperr.Forbidden()
			}
			if err := requireGroupActive(a); err != nil {
				return KittyDetailDTO{}, err
			}
			// A replacement may also happen while closing: a deleted holder
			// must not leave the close stuck (ADR-056).
			if !k.open() && (!replacement || k.State != StateClosing) {
				return KittyDetailDTO{}, errState(k.State)
			}
			if in.ToUserID == k.Holder {
				return KittyDetailDTO{}, apperr.FieldError("body.to_user_id", "This person already holds this kitty.")
			}
			active, _, err := activeGroupMembers(ctx, tx, k.GroupID)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			if !active[in.ToUserID] {
				return KittyDetailDTO{}, apperr.FieldError("body.to_user_id", "Choose an active member of the group.")
			}
			var pending bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from kitty_handovers where kitty_id = $1 and status = 'pending')`, k.ID).Scan(&pending); err != nil {
				return KittyDetailDTO{}, err
			}
			if pending {
				return KittyDetailDTO{}, apperr.ConflictCode("kitty_handover_pending", "A handover is already waiting for an answer.", nil)
			}
			if _, err := tx.Exec(ctx, `insert into kitty_members (kitty_id, group_id, user_id) values ($1,$2,$3) on conflict do nothing`, k.ID, k.GroupID,
				in.ToUserID); err != nil {
				return KittyDetailDTO{}, err
			}
			hid := uuid.New()
			if _, err := tx.Exec(ctx, `insert into kitty_handovers (id, kitty_id, group_id, from_user_id, to_user_id, replacement, requested_by)
				values ($1,$2,$3,$4,$5,$6,$7)`, hid, k.ID, k.GroupID, k.Holder, in.ToUserID, replacement, me); err != nil {
				return KittyDetailDTO{}, err
			}
			to := in.ToUserID
			kind, action := "handover_requested", "requested"
			if replacement {
				kind, action = "holder_replacement_requested", "replacement_requested"
			}
			if err := event(ctx, tx, k, &me, kind, &to, &hid, nil, nil); err != nil {
				return KittyDetailDTO{}, err
			}
			if err := record(ctx, tx, &me, k, "kitty_handover", hid, action, map[string]any{"to": to, "from": k.Holder}); err != nil {
				return KittyDetailDTO{}, err
			}
			if err := bump(ctx, tx, k.ID); err != nil {
				return KittyDetailDTO{}, err
			}
			if err := notify(ctx, tx, k, &me, NoticeAskedToHold, []uuid.UUID{to}); err != nil {
				return KittyDetailDTO{}, err
			}
			d, err := s.detail(ctx, tx, me, id)
			if err != nil {
				return KittyDetailDTO{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// ActOnHandover accepts (new holder), declines (new holder) or cancels
// (outgoing holder; for a replacement, a group admin) a handover.
func (s *Service) ActOnHandover(ctx context.Context, id, hid uuid.UUID, action string, in KittyHandoverAction) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		var h handoverRow
		err := tx.QueryRow(ctx, `select id, from_user_id, to_user_id, status, replacement, version from kitty_handovers
			where id = $1 and kitty_id = $2 for update`, hid, k.ID).Scan(&h.ID, &h.From, &h.To, &h.Status, &h.Replacement, &h.Version)
		if database.IsNoRows(err) {
			return apperr.NotFound("handover")
		}
		if err != nil {
			return err
		}
		if h.Version != in.Version {
			return apperr.VersionConflict()
		}
		if h.Status != "pending" {
			return apperr.ConflictCode("kitty_handover_state", "This handover was already answered.", map[string]string{"status": h.Status})
		}
		switch action {
		case "accept":
			if me != h.To {
				return apperr.Forbidden()
			}
			if err := requireGroupActive(a); err != nil {
				return err
			}
			if !k.open() && (!h.Replacement || k.State != StateClosing) {
				return errState(k.State)
			}
			var received int64
			switch {
			case h.Replacement:
				// Nothing can be handed over by a deleted holder: the cash on
				// hand becomes a discrepancy attributed to them.
				if in.Received != "" {
					r, err := parseAmountZero("body.received", in.Received, k.Currency)
					if err != nil {
						return err
					}
					if r != 0 {
						return apperr.FieldError("body.received", "Nothing can be received from a deleted holder; leave the amount out.")
					}
				}
			case in.Received == "":
				return apperr.FieldError("body.received", "Enter the amount you received.")
			default:
				if received, err = parseAmountZero("body.received", in.Received, k.Currency); err != nil {
					return err
				}
			}
			l, err := loadLedger(ctx, tx, k, nil)
			if err != nil {
				return err
			}
			// Closing with settlements already made: what is left of the cash
			// is the outgoing holder's own share and the refunds they still
			// owe, which stay theirs (members confirm or waive them). The new
			// holder takes over with nothing expected.
			settled := k.State == StateClosing && !k.awaitingRule() && !k.treatPending()
			expected := l.cash
			if settled {
				expected = 0
			}
			if _, err := tx.Exec(ctx, `update kitty_handovers set status = 'accepted', expected_minor = $2, received_minor = $3, decided_at = now(),
				version = version + 1 where id = $1`, hid, expected, received); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update kitties set holder_user_id = $2, holder_accepted_at = now(), version = version + 1 where id = $1`, k.ID, me); err != nil {
				return err
			}
			from := h.From
			k.Holder = me
			params := map[string]any{"expected_minor": expected, "received_minor": received}
			if k.State == StateClosing {
				params["while_closing"] = true
			}
			kind := "handover_accepted"
			if h.Replacement {
				kind = "holder_replaced"
			}
			if err := event(ctx, tx, k, &me, kind, &from, &hid, &received, params); err != nil {
				return err
			}
			// A handover difference is attributed to the outgoing holder and,
			// by default, they absorb it (spec §1.6 G3): an advance when more
			// was received, a debt of theirs when less.
			if d := received - expected; d != 0 {
				if err := recordDiscrepancy(ctx, tx, k, &me, "handover", nil, &hid, d, "holder_absorbs", from); err != nil {
					return err
				}
			}
			if k.treatPending() {
				// The frozen treat counted cash the new holder never received:
				// the plan goes back to rule selection.
				if err := s.backToRuleSelection(ctx, tx, &me, k, "holder_replaced"); err != nil {
					return err
				}
				admins, err := holderAndAdmins(ctx, tx, k)
				if err != nil {
					return err
				}
				if err := notify(ctx, tx, k, &me, NoticeRuleNeeded, admins); err != nil {
					return err
				}
			}
			if err := record(ctx, tx, &me, k, "kitty_handover", hid, "accepted", params); err != nil {
				return err
			}
			return s.recheck(ctx, tx, k, &me)
		case "decline", "cancel":
			if (action == "decline" && me != h.To) || (action == "cancel" && !canCancelHandover(me, a, h.From, h.Replacement)) {
				return apperr.Forbidden()
			}
			status := map[string]string{"decline": "declined", "cancel": "cancelled"}[action]
			if _, err := tx.Exec(ctx, `update kitty_handovers set status = $2, decided_at = now(), version = version + 1 where id = $1`, hid, status); err != nil {
				return err
			}
			to := h.To
			if err := event(ctx, tx, k, &me, "handover_"+status, &to, &hid, nil, nil); err != nil {
				return err
			}
			if err := bump(ctx, tx, k.ID); err != nil {
				return err
			}
			return record(ctx, tx, &me, k, "kitty_handover", hid, status, nil)
		}
		return apperr.BadRequest("Unknown action.")
	})
}

// canCancelHandover: the outgoing holder cancels their handover; a
// replacement (the holder deleted their account) is cancelled by any
// group admin.
func canCancelHandover(me uuid.UUID, a actor, from uuid.UUID, replacement bool) bool {
	if replacement {
		return a.Admin
	}
	return me == from
}
