package lendborrow

import (
	"context"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/iou"
	"montra/backend/internal/domain/ledger"
	dmoney "montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// IOURepaymentInput records a repayment (partial or full).
type IOURepaymentInput struct {
	Amount           string     `json:"amount" doc:"In the IOU currency; counts toward the remaining amount (interest first)"`
	PaidOn           string     `json:"paid_on,omitempty" doc:"YYYY-MM-DD (default today)"`
	MethodLabel      string     `json:"method_label,omitempty" maxLength:"60" doc:"How it was paid outside Montra, e.g. cash or UPI"`
	OriginalAmount   string     `json:"original_amount,omitempty" doc:"When paid in another currency: the amount actually paid"`
	OriginalCurrency string     `json:"original_currency,omitempty" pattern:"^([A-Z]{3})?$" doc:"Currency actually paid; the rate is derived and disclosed"`
	AccountID        *uuid.UUID `json:"account_id,omitempty" doc:"Also record it in one of your accounts (lender: money in; borrower: money out) as a lending transfer"`
	TransactionID    *uuid.UUID `json:"transaction_id,omitempty" doc:"Or link one of your existing transactions of this amount (lender: an income; borrower: an expense; the original amount counts too). It becomes a lending transfer. The lender links once the repayment is confirmed"`
}

// IOURepaymentDTO is a repayment.
type IOURepaymentDTO struct {
	ID                  uuid.UUID       `json:"id"`
	Amount              apitypes.Money  `json:"amount"`
	OriginalAmount      *apitypes.Money `json:"original_amount,omitempty"`
	FXRate              *string         `json:"fx_rate,omitempty" doc:"IOU-currency units per unit of the original currency, as entered"`
	FXRateSource        *string         `json:"fx_rate_source,omitempty" enum:"manual"`
	PaidOn              string          `json:"paid_on"`
	MethodLabel         *string         `json:"method_label,omitempty"`
	Status              string          `json:"status" enum:"reported,confirmed,rejected" doc:"reported: waiting for the lender's confirmation (not counted yet)"`
	RecordedByMe        bool            `json:"recorded_by_me"`
	RecordedRole        string          `json:"recorded_role" enum:"lender,borrower"`
	ConfirmedAt         *time.Time      `json:"confirmed_at,omitempty"`
	RejectReason        *string         `json:"reject_reason,omitempty"`
	ToInterest          *apitypes.Money `json:"to_interest,omitempty" doc:"Confirmed: part that paid interest (interest first)"`
	ToPrincipal         *apitypes.Money `json:"to_principal,omitempty"`
	RemainingAfter      *apitypes.Money `json:"remaining_after,omitempty"`
	MyTransactionID     *uuid.UUID      `json:"my_transaction_id,omitempty" doc:"Your own lending transfer for it"`
	MyTransactionVoided bool            `json:"my_transaction_voided" doc:"Your linked transaction was voided; the repayment stays"`
	Version             int32           `json:"version"`
	CreatedAt           time.Time       `json:"created_at"`
}

const repaymentCols = `id, recorded_by, recorded_role, amount_minor, currency, original_amount_minor, original_currency, fx_rate::text,
	fx_rate_source, paid_on, method_label, status, confirmed_at, reject_reason, lender_transaction_id, borrower_transaction_id, version, created_at`

type repaymentRow struct {
	IOURepaymentDTO
	By       uuid.UUID
	AmountMi int64
	PaidDate time.Time
	LenderTx *uuid.UUID
	BorrowTx *uuid.UUID
}

func scanRepayment(r pgx.Row, me uuid.UUID) (*repaymentRow, error) {
	var x repaymentRow
	var cur string
	var orig *int64
	var origCur *string
	if err := r.Scan(&x.ID, &x.By, &x.RecordedRole, &x.AmountMi, &cur, &orig, &origCur, &x.FXRate, &x.FXRateSource, &x.PaidDate, &x.MethodLabel,
		&x.Status, &x.ConfirmedAt, &x.RejectReason, &x.LenderTx, &x.BorrowTx, &x.Version, &x.CreatedAt); err != nil {
		return nil, err
	}
	x.Amount, x.PaidOn, x.RecordedByMe = money(x.AmountMi, cur), dateStr(x.PaidDate), x.By == me
	if orig != nil && origCur != nil {
		x.OriginalAmount = apitypes.MP(orig, *origCur)
	}
	if x.FXRate != nil {
		r, ok := new(big.Rat).SetString(*x.FXRate)
		if ok {
			f := dmoney.FormatRate(r)
			x.FXRate = &f
		}
	}
	return &x, nil
}

func (s *Service) repayments(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *row, r *iou.Result) ([]IOURepaymentDTO, error) {
	applied := map[string]iou.Applied{}
	for _, a := range r.Applied {
		applied[a.Ref] = a
	}
	rows, err := tx.Query(ctx, `select `+repaymentCols+` from iou_repayments where iou_id = $1 order by paid_on desc, created_at desc`, x.ID)
	if err != nil {
		return nil, err
	}
	var list []*repaymentRow
	for rows.Next() {
		rp, err := scanRepayment(rows, me)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, rp)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []IOURepaymentDTO{}
	for _, rp := range list {
		if a, ok := applied[rp.ID.String()]; ok {
			i, p, rem := money(a.Interest, x.Currency), money(a.Principal, x.Currency), money(a.RemainingAfter, x.Currency)
			rp.ToInterest, rp.ToPrincipal, rp.RemainingAfter = &i, &p, &rem
		}
		rp.MyTransactionID = rp.BorrowTx
		if x.roleOf(me) == RoleLender {
			rp.MyTransactionID = rp.LenderTx
		}
		if rp.MyTransactionVoided, err = finance.LinkedTransactionVoided(ctx, tx, me, rp.MyTransactionID); err != nil {
			return nil, err
		}
		out = append(out, rp.IOURepaymentDTO)
	}
	return out, nil
}

// RecordRepayment records a repayment (idempotent). The lender's record is
// confirmed at once; the borrower's is reported until the lender confirms.
func (s *Service) RecordRepayment(ctx context.Context, key string, id uuid.UUID, in IOURepaymentInput) (*IOUDetailDTO, bool, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out IOUDetailDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "lend_borrow.repayment.create", struct {
			ID uuid.UUID
			In IOURepaymentInput
		}{id, in}, func() (IOUDetailDTO, error) {
			x, err := loadIOU(ctx, tx, id, true)
			if err != nil {
				return IOUDetailDTO{}, err
			}
			if err := s.recordRepayment(ctx, tx, me, x, in); err != nil {
				return IOUDetailDTO{}, err
			}
			if _, err := tx.Exec(ctx, `update ious set version = version + 1 where id = $1`, id); err != nil {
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

func (s *Service) recordRepayment(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *row, in IOURepaymentInput) error {
	if x.readOnly() {
		return errReadOnly()
	}
	if x.Status != iou.StatusOpen {
		return errFinal(x.Status)
	}
	amount, err := finance.ParseAmount("body.amount", in.Amount, x.Currency)
	if err != nil {
		return err
	}
	today := s.today(x.Timezone)
	paid := today
	if in.PaidOn != "" {
		if paid, err = parseDate("body.paid_on", in.PaidOn); err != nil {
			return err
		}
		if paid.After(today) {
			return apperr.FieldError("body.paid_on", "The repayment date cannot be in the future.")
		}
	}
	var orig *int64
	var origCur, rate *string
	if in.OriginalCurrency != "" || in.OriginalAmount != "" {
		if in.OriginalCurrency == "" || in.OriginalAmount == "" {
			return apperr.FieldError("body.original_amount", "Enter both the amount paid and its currency.")
		}
		if in.OriginalCurrency == x.Currency || currency.Exponent(in.OriginalCurrency) < 0 {
			return apperr.FieldError("body.original_currency", "Choose a currency other than the loan's.")
		}
		o, err := finance.ParseAmount("body.original_amount", in.OriginalAmount, in.OriginalCurrency)
		if err != nil {
			return err
		}
		rt := rateOf(amount, x.Currency, o, in.OriginalCurrency)
		orig, origCur, rate = &o, &in.OriginalCurrency, &rt
	}
	to, err := targetOf(in.AccountID, in.TransactionID)
	if err != nil {
		return err
	}
	role := x.roleOf(me)
	status := "reported"
	if x.actsAsLender(me) {
		status = "confirmed"
	}
	extra := iou.Event{Ref: "new", Kind: iou.EventRepayment, Date: paid, Amount: amount}
	if err := s.checkFits(ctx, tx, x, extra, status == "reported", nil); err != nil {
		return err
	}
	rid := uuid.New()
	var src *string
	if rate != nil {
		m := "manual"
		src = &m
	}
	if _, err := tx.Exec(ctx, `insert into iou_repayments (id, iou_id, recorded_by, recorded_role, amount_minor, currency, original_amount_minor,
		original_currency, fx_rate, fx_rate_source, paid_on, method_label, status, confirmed_by, confirmed_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9::numeric,$10,$11,$12,$13, case when $13 = 'confirmed' then $3::uuid end, case when $13 = 'confirmed' then now() end)`,
		rid, x.ID, me, role, amount, x.Currency, orig, origCur, rate, src, paid, trimOrNil(in.MethodLabel, 60), status); err != nil {
		return err
	}
	kind := "repayment_" + status
	amt := amount
	if err := event(ctx, tx, me, &x.ID, nil, kind, &rid, &amt, nil); err != nil {
		return err
	}
	if err := record(ctx, tx, me, "iou_repayment", rid, "created", map[string]any{"iou_id": x.ID, "status": status}); err != nil {
		return err
	}
	if to.set() {
		if err := s.linkRepayment(ctx, tx, me, x, rid, to); err != nil {
			return err
		}
	}
	if status == "reported" {
		return notify(ctx, tx, me, x.other(me), NoticeRepaymentWaiting, "iou", x.ID)
	}
	return s.afterMoneyEvent(ctx, tx, me, x, NoticeUpdated)
}

// rateOf is the disclosed rate: IOU-currency major units per original
// major unit.
func rateOf(amount int64, cur string, orig int64, origCur string) string {
	num := new(big.Rat).SetFrac(big.NewInt(amount), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(currency.Exponent(cur))), nil))
	den := new(big.Rat).SetFrac(big.NewInt(orig), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(currency.Exponent(origCur))), nil))
	return dmoney.FormatRate(new(big.Rat).Quo(num, den))
}

// afterMoneyEvent settles or forgives the IOU when nothing remains and
// tells the other person.
func (s *Service) afterMoneyEvent(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *row, notice string) error {
	r, err := s.compute(ctx, tx, x)
	if err != nil {
		return err
	}
	if r.ClosedOn != nil && x.Status == iou.StatusOpen {
		status := iou.StatusSettled
		if r.ClosedBy == iou.EventForgiveness {
			status = iou.StatusForgiven
		}
		if _, err := tx.Exec(ctx, `update ious set status = $2, closed_on = $3, closed_at = now() where id = $1`, x.ID, status, *r.ClosedOn); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update iou_change_proposals set status = 'withdrawn', decided_by = $2, decided_at = now()
			where iou_id = $1 and status = 'pending'`, x.ID, me); err != nil {
			return err
		}
		x.Status = status
		if status == iou.StatusSettled {
			if err := event(ctx, tx, me, &x.ID, nil, "settled", nil, nil, map[string]any{"on": dateStr(*r.ClosedOn)}); err != nil {
				return err
			}
			if err := record(ctx, tx, me, "iou", x.ID, "settled", nil); err != nil {
				return err
			}
			return notify(ctx, tx, me, x.other(me), NoticeSettled, "iou", x.ID)
		}
		if err := record(ctx, tx, me, "iou", x.ID, "forgiven", nil); err != nil {
			return err
		}
	}
	return notify(ctx, tx, me, x.other(me), notice, "iou", x.ID)
}

// IOURepaymentActionInput answers a reported repayment.
type IOURepaymentActionInput struct {
	Version       int32      `json:"version" doc:"The repayment's version"`
	Reason        string     `json:"reason,omitempty" maxLength:"500" doc:"Reject: optional, shown to the borrower"`
	AccountID     *uuid.UUID `json:"account_id,omitempty" doc:"Confirm: also record the money received in one of your accounts"`
	TransactionID *uuid.UUID `json:"transaction_id,omitempty" doc:"Confirm: or link one of your existing incomes of this amount (it becomes a lending transfer)"`
}

// RepaymentAction confirms or rejects a reported repayment (the lender).
func (s *Service) RepaymentAction(ctx context.Context, id, rid uuid.UUID, action string, in IOURepaymentActionInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, nil, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if x.readOnly() {
			return errReadOnly()
		}
		rp, err := scanRepayment(tx.QueryRow(ctx, `select `+repaymentCols+` from iou_repayments where id = $1 and iou_id = $2 for update`, rid, x.ID), me)
		if err != nil {
			if isNoRows(err) {
				return apperr.NotFound("repayment")
			}
			return err
		}
		if !x.actsAsLender(me) {
			return apperr.Forbidden()
		}
		if rp.Version != in.Version {
			return apperr.VersionConflict()
		}
		if rp.Status != "reported" {
			return apperr.ConflictCode("repayment_not_reported", "This repayment was already answered.", map[string]string{"status": rp.Status})
		}
		if x.Status != iou.StatusOpen {
			return errFinal(x.Status)
		}
		to, err := targetOf(in.AccountID, in.TransactionID)
		if err != nil {
			return err
		}
		if action == "reject" {
			if _, err := tx.Exec(ctx, `update iou_repayments set status = 'rejected', rejected_by = $2, rejected_at = now(), reject_reason = $3,
				version = version + 1 where id = $1`, rid, me, trimOrNil(in.Reason, 500)); err != nil {
				return err
			}
			if err := event(ctx, tx, me, &x.ID, nil, "repayment_rejected", &rid, nil, nil); err != nil {
				return err
			}
			if err := record(ctx, tx, me, "iou_repayment", rid, "rejected", nil); err != nil {
				return err
			}
			return notify(ctx, tx, me, x.other(me), NoticeUpdated, "iou", x.ID)
		}
		extra := iou.Event{Ref: rid.String(), Kind: iou.EventRepayment, Date: rp.PaidDate, Amount: rp.AmountMi}
		if err := s.checkFits(ctx, tx, x, extra, false, &rid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update iou_repayments set status = 'confirmed', confirmed_by = $2, confirmed_at = now(), version = version + 1
			where id = $1`, rid, me); err != nil {
			return err
		}
		amt := rp.AmountMi
		if err := event(ctx, tx, me, &x.ID, nil, "repayment_confirmed", &rid, &amt, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "iou_repayment", rid, "confirmed", nil); err != nil {
			return err
		}
		if to.set() {
			if err := s.linkRepayment(ctx, tx, me, x, rid, to); err != nil {
				return err
			}
		}
		return s.afterMoneyEvent(ctx, tx, me, x, NoticeUpdated)
	})
}

// LinkRepayment records a repayment in one of the caller's accounts.
func (s *Service) LinkRepayment(ctx context.Context, id, rid uuid.UUID, in LendBorrowLinkAccountInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, nil, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		to, err := requireTarget(in.AccountID, in.TransactionID)
		if err != nil {
			return err
		}
		return s.linkRepayment(ctx, tx, me, x, rid, to)
	})
}

// linkRepayment: the lender records money in (once confirmed), the
// borrower money out. A repayment in another currency links the amount
// actually paid when the account is in that currency.
func (s *Service) linkRepayment(ctx context.Context, tx pgx.Tx, me uuid.UUID, x *row, rid uuid.UUID, to linkTarget) error {
	rp, err := scanRepayment(tx.QueryRow(ctx, `select `+repaymentCols+` from iou_repayments where id = $1 and iou_id = $2 for update`, rid, x.ID), me)
	if err != nil {
		if isNoRows(err) {
			return apperr.NotFound("repayment")
		}
		return err
	}
	role := x.roleOf(me)
	cur, col, dir, desc := rp.BorrowTx, "borrower_transaction_id", ledger.Outflow, "Repayment to "+x.PersonName
	if role == RoleLender {
		cur, col, dir, desc = rp.LenderTx, "lender_transaction_id", ledger.Inflow, "Repayment from "+x.PersonName
		if rp.Status != "confirmed" {
			return apperr.ConflictCode("repayment_not_confirmed", "Confirm the repayment before recording it in your account.", nil)
		}
	}
	if rp.Status == "rejected" {
		return apperr.ConflictCode("repayment_rejected", "This repayment was rejected.", nil)
	}
	if cur != nil {
		voided, err := finance.LinkedTransactionVoided(ctx, tx, me, cur)
		if err != nil {
			return err
		}
		if !voided {
			return apperr.ConflictCode("account_already_linked", "This repayment is already recorded in one of your accounts.", nil)
		}
	}
	amount, ccy := rp.AmountMi, x.Currency
	accepted := []finance.LendingAmount{{AmountMinor: rp.AmountMi, Currency: x.Currency}}
	if rp.OriginalAmount != nil {
		accepted = append(accepted, finance.LendingAmount{AmountMinor: rp.OriginalAmount.AmountMinor, Currency: rp.OriginalAmount.Currency})
	}
	if to.Account != nil {
		var acctCur string
		if err := tx.QueryRow(ctx, `select currency from financial_accounts where id = $1 and user_id = $2`, *to.Account, me).Scan(&acctCur); err != nil {
			if database.IsNoRows(err) {
				return apperr.FieldError("body.account_id", "Choose one of your accounts.")
			}
			return err
		}
		if rp.OriginalAmount != nil && acctCur == rp.OriginalAmount.Currency {
			amount, ccy = rp.OriginalAmount.AmountMinor, rp.OriginalAmount.Currency
		}
	}
	txID, err := s.linkTx(ctx, tx, me, to, finance.LendingLink{Direction: dir, AmountMinor: amount, Currency: ccy, LocalDate: rp.PaidDate,
		Description: strings.TrimSpace(desc)}, accepted)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update iou_repayments set `+col+` = $2 where id = $1`, rid, txID); err != nil {
		return err
	}
	existing := to.Transaction != nil
	if err := event(ctx, tx, me, &x.ID, nil, "account_linked", &rid, nil, map[string]any{"existing_transaction": existing}); err != nil {
		return err
	}
	return record(ctx, tx, me, "iou_repayment", rid, "account_linked", map[string]any{"iou_id": x.ID, "side": role, "transaction_id": txID,
		"existing_transaction": existing})
}
