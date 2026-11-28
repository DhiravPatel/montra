package lendborrow

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/iou"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// A declined loan's lending transfer (ADR-052). The creator may record the
// money leaving or arriving in their account while the loan waits for the
// other person. When the other person declines, Montra never voids the
// creator's transaction on someone else's answer: the transfer stays, the
// creator is warned (warning declined_transfer_open, waiting_for_me
// resolve_transfer) and chooses:
//   - void: the money never moved (or the record was wrong); the transfer is
//     voided and the balance goes back.
//   - keep: the money did move; the transfer stays a lending_transfer (never
//     income or spending) and the warning stops.
// Net worth stays honest either way: a declined loan is never "Owed to me"
// or "I owe", so until the creator chooses, the account shows exactly the
// money that left or arrived, with no receivable or debt beside it.

// declinedTransferOpen selects (alias i, $1 the caller) declined loans the
// caller created whose own lending transfer is still live and not kept.
const declinedTransferOpen = `i.owner_user_id = $1 and i.status = 'declined' and i.declined_transfer_kept_at is null
	and exists (select 1 from transactions t where t.user_id = $1 and t.status <> 'voided'
	  and t.id = case when i.direction = 'lent' then i.lender_transaction_id else i.borrower_transaction_id end)`

func declinedTransferWaiting(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (bool, error) {
	var open bool
	err := tx.QueryRow(ctx, `select exists (select 1 from ious i where i.id = $2 and `+declinedTransferOpen+`)`, me, id).Scan(&open)
	return open, err
}

// IOUDeclinedTransferInput is the creator's choice for the lending transfer
// of a declined loan.
type IOUDeclinedTransferInput struct {
	Version int32  `json:"version"`
	Action  string `json:"action" enum:"void,keep" doc:"void: the money never moved, void the transfer (the balance goes back); keep: it moved, keep it as a lending transfer (never income or spending)"`
}

// ResolveDeclinedTransfer voids or keeps the creator's lending transfer of
// a declined loan.
func (s *Service) ResolveDeclinedTransfer(ctx context.Context, id uuid.UUID, in IOUDeclinedTransferInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if x.Owner != me {
			return apperr.Forbidden()
		}
		if in.Action != "void" && in.Action != "keep" {
			return apperr.FieldError("body.action", "Choose void or keep.")
		}
		if x.Status != iou.StatusDeclined {
			return apperr.ConflictCode("iou_not_declined", "Only a declined loan's transfer is resolved here.", map[string]string{"status": x.Status})
		}
		open, err := declinedTransferWaiting(ctx, tx, me, x.ID)
		if err != nil {
			return err
		}
		if !open {
			return apperr.ConflictCode("no_declined_transfer", "There is no transfer to resolve for this loan.", nil)
		}
		txID := *x.myTx(me)
		kind := "declined_transfer_kept"
		if in.Action == "void" {
			kind = "declined_transfer_voided"
			if err := s.Finance.VoidInTx(ctx, tx, me, txID); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `update ious set declined_transfer_kept_at = now() where id = $1`, x.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, me, &x.ID, nil, kind, nil, nil, nil); err != nil {
			return err
		}
		return record(ctx, tx, me, "iou", x.ID, kind, map[string]any{"transaction_id": txID})
	})
}

// LendBorrowLinkCandidatesInput selects what to link: the money given
// (default) or one repayment.
type LendBorrowLinkCandidatesInput struct {
	ID          uuid.UUID `path:"id"`
	RepaymentID uuid.UUID `query:"repayment_id" doc:"Candidates for this repayment instead of the money given"`
}

// LinkCandidates lists the caller's own transactions that could stand for
// their side of the loan (or of one repayment): posted expenses (money out)
// or incomes (money in) of exactly the amount, within 30 days of its date,
// eligible like a transfer leg, closest first.
func (s *Service) LinkCandidates(ctx context.Context, in LendBorrowLinkCandidatesInput) ([]finance.LendingCandidate, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out []finance.LendingCandidate
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		x, err := loadIOU(ctx, tx, in.ID, false)
		if err != nil {
			return err
		}
		lender := x.roleOf(me) == RoleLender
		want := finance.LendingMatch{Direction: ledger.Inflow, Amounts: []finance.LendingAmount{{AmountMinor: x.Principal, Currency: x.Currency}}}
		around := x.GivenOn
		if in.RepaymentID == uuid.Nil {
			if lender {
				want.Direction = ledger.Outflow
			}
		} else {
			rp, err := scanRepayment(tx.QueryRow(ctx, `select `+repaymentCols+` from iou_repayments where id = $1 and iou_id = $2`, in.RepaymentID, x.ID), me)
			if err != nil {
				if isNoRows(err) {
					return apperr.NotFound("repayment")
				}
				return err
			}
			if !lender {
				want.Direction = ledger.Outflow
			}
			want.Amounts = []finance.LendingAmount{{AmountMinor: rp.AmountMi, Currency: x.Currency}}
			if rp.OriginalAmount != nil {
				want.Amounts = append(want.Amounts, finance.LendingAmount{AmountMinor: rp.OriginalAmount.AmountMinor, Currency: rp.OriginalAmount.Currency})
			}
			around = rp.PaidDate
		}
		out, err = finance.LendingCandidatesInTx(ctx, tx, me, want, around)
		return err
	})
	return out, database.MapError(err)
}
