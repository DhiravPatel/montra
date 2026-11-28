package lendborrow

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/iou"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// LendBorrowGroupConversionInput moves a pair's group balance to Lend & Borrow.
type LendBorrowGroupConversionInput struct {
	GroupID     uuid.UUID `json:"group_id"`
	OtherUserID uuid.UUID `json:"other_user_id" doc:"The member you owe, or who owes you"`
	Amount      string    `json:"amount,omitempty" doc:"Default: what the group suggests between you two, at most what either of you is owed or owes"`
	PromiseDate string    `json:"promise_date,omitempty"`
	Note        string    `json:"note,omitempty" maxLength:"2000" doc:"Private to you"`
}

// ConvertGroupBalance asks the other member to move the pair's balance into
// a shared IOU (idempotent). Nothing changes in the group until they
// confirm: then a confirmed settlement marked converted_to_iou is recorded
// for the same amount and the IOU opens.
func (s *Service) ConvertGroupBalance(ctx context.Context, key string, in LendBorrowGroupConversionInput) (*IOUDetailDTO, bool, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out IOUDetailDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "lend_borrow.group_conversion.create", in, func() (IOUDetailDTO, error) {
			id, err := s.convert(ctx, tx, me, in)
			if err != nil {
				return IOUDetailDTO{}, err
			}
			d, err := s.detail(ctx, tx, me, id)
			if err != nil {
				return IOUDetailDTO{}, err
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

func (s *Service) convert(ctx context.Context, tx pgx.Tx, me uuid.UUID, in LendBorrowGroupConversionInput) (uuid.UUID, error) {
	if in.OtherUserID == me {
		return uuid.Nil, apperr.FieldError("body.other_user_id", "Choose another member.")
	}
	pos, err := s.Groups.PairPositionInTx(ctx, tx, in.GroupID, me, in.OtherUserID)
	if err != nil {
		return uuid.Nil, err
	}
	if !pos.GroupActive {
		return uuid.Nil, apperr.ConflictCode("group_archived", "This group is archived; restore it to make changes.", nil)
	}
	if !pos.ActiveA || !pos.ActiveB {
		return uuid.Nil, apperr.NotFound("member")
	}
	var blocked bool
	if err := tx.QueryRow(ctx, `select montra.is_blocked_between($1, $2)`, me, in.OtherUserID).Scan(&blocked); err != nil {
		return uuid.Nil, err
	}
	if blocked {
		return uuid.Nil, apperr.NotFound("member")
	}
	var direction string
	var debtorIsMe bool
	switch {
	case pos.NetA < 0 && pos.NetB > 0:
		direction, debtorIsMe = DirBorrowed, true
	case pos.NetA > 0 && pos.NetB < 0:
		direction = DirLent
	default:
		return uuid.Nil, apperr.Rule("no_balance_to_move", "There is no balance between you two to move.", nil)
	}
	limit := pos.MaxConvertible(debtorIsMe)
	amount := limit
	if suggested := pos.Suggested; (debtorIsMe && suggested > 0) || (!debtorIsMe && suggested < 0) {
		if suggested < 0 {
			suggested = -suggested
		}
		amount = min(suggested, limit)
	}
	if in.Amount != "" {
		if amount, err = finance.ParseAmount("body.amount", in.Amount, pos.Currency); err != nil {
			return uuid.Nil, err
		}
	}
	if amount <= 0 || amount > limit {
		return uuid.Nil, apperr.Rule("amount_exceeds_group_balance", "The amount is more than the balance between you two in this group.",
			map[string]string{"max_minor": itoa(limit), "currency": pos.Currency})
	}
	var pending bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from ious where origin = 'group_conversion' and group_id = $1 and status = 'pending_confirmation'
		and ((owner_user_id = $2 and counterpart_user_id = $3) or (owner_user_id = $3 and counterpart_user_id = $2)))`, in.GroupID, me, in.OtherUserID).
		Scan(&pending); err != nil {
		return uuid.Nil, err
	}
	if pending {
		return uuid.Nil, apperr.ConflictCode("conversion_pending", "A move of this balance is already waiting for confirmation.", nil)
	}
	if err := caps.Check(ctx, tx, me, "ious", `select count(*) from ious where (owner_user_id = $1 or counterpart_user_id = $1)
		and status in ('draft','pending_confirmation','open')`, MaxOpenIOUs); err != nil {
		return uuid.Nil, err
	}
	name, err := counterpartFor(ctx, tx, me, in.OtherUserID, false)
	if err != nil {
		return uuid.Nil, err
	}
	u, err := finance.LoadUser(ctx, tx, me)
	if err != nil {
		return uuid.Nil, err
	}
	today := s.today(u.Timezone)
	var promise any
	if in.PromiseDate != "" {
		p, err := parseDate("body.promise_date", in.PromiseDate)
		if err != nil {
			return uuid.Nil, err
		}
		if p.Before(today) {
			return uuid.Nil, apperr.FieldError("body.promise_date", "The promise date must be today or later.")
		}
		promise = p
	}
	id := uuid.New()
	if _, err := tx.Exec(ctx, `insert into ious (id, owner_user_id, counterpart_user_id, counterpart_name, direction, visibility, status, currency,
		principal_minor, given_on, promise_date, timezone, origin, group_id)
		values ($1,$2,$3,$4,$5,'shared','pending_confirmation',$6,$7,$8,$9,$10,'group_conversion',$11)`,
		id, me, in.OtherUserID, clip(name, 80), direction, pos.Currency, amount, today, promise, u.Timezone, in.GroupID); err != nil {
		return uuid.Nil, err
	}
	amt := amount
	if err := event(ctx, tx, me, &id, nil, "created", nil, &amt, map[string]any{"direction": direction, "origin": "group_conversion"}); err != nil {
		return uuid.Nil, err
	}
	if err := event(ctx, tx, me, &id, nil, "sent", nil, nil, nil); err != nil {
		return uuid.Nil, err
	}
	if err := setNote(ctx, tx, me, &id, nil, in.Note); err != nil {
		return uuid.Nil, err
	}
	if err := record(ctx, tx, me, "iou", id, "created", map[string]any{"origin": "group_conversion", "group_id": in.GroupID}); err != nil {
		return uuid.Nil, err
	}
	return id, notify(ctx, tx, me, &in.OtherUserID, NoticeRecorded, "iou", id)
}

// completeConversion records the group settlement when the other person
// confirms: the debtor pays the creditor the IOU's amount, confirmed, so
// the pair's group balances move by exactly that amount.
func (s *Service) completeConversion(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *row) error {
	debtor, creditor := x.borrower(), x.lender()
	if debtor == nil || creditor == nil {
		return apperr.Internal(nil)
	}
	pos, err := s.Groups.PairPositionInTx(ctx, tx, *x.GroupID, *debtor, *creditor)
	if err != nil {
		return err
	}
	if !pos.GroupActive || !pos.ActiveA || !pos.ActiveB {
		return apperr.ConflictCode("group_balance_changed", "The group balance changed; ask for a new move to Lend & Borrow.", nil)
	}
	if limit := pos.MaxConvertible(true); x.Principal > limit {
		return apperr.ConflictCode("group_balance_changed", "The group balance changed; ask for a new move to Lend & Borrow.",
			map[string]string{"max_minor": itoa(limit), "currency": pos.Currency})
	}
	today := s.today(x.Timezone)
	sid, err := s.Groups.RecordIOUConversionInTx(ctx, tx, me, *x.GroupID, *debtor, *creditor, x.Principal, today, x.ID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update ious set group_settlement_id = $2, given_on = least(given_on, $3) where id = $1`, x.ID, sid, today); err != nil {
		return err
	}
	x.GroupSettlementID = &sid
	if x.Status != iou.StatusPendingConfirmation {
		return apperr.Internal(nil)
	}
	return event(ctx, tx, me, &x.ID, nil, "converted_from_group", &sid, nil, map[string]any{"group_id": *x.GroupID})
}
