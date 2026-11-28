package lendborrow

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/iou"
	"montra/backend/internal/platform/apperr"
)

// exactPlaces is how many decimals of a minor unit exact interest shows.
const exactPlaces = 6

// IOUSegmentDTO is one accrual period of the interest calculation.
type IOUSegmentDTO struct {
	From               string         `json:"from"`
	To                 string         `json:"to"`
	Days               int64          `json:"days"`
	Principal          apitypes.Money `json:"principal" doc:"Remaining principal during the period"`
	RateBP             int64          `json:"rate_bp"`
	InterestExactMinor string         `json:"interest_exact_minor" doc:"principal × rate × days / 365, exact to 6 decimals of a minor unit"`
}

// IOUCalculationDTO is the full remaining-amount calculation, as of a date.
type IOUCalculationDTO struct {
	AsOf                    string          `json:"as_of" doc:"The date figures are computed to (the closing date once settled or forgiven)"`
	RateBP                  *int64          `json:"rate_bp,omitempty" doc:"Simple interest a year in basis points (1200 = 12 %); omitted without interest"`
	DayCount                string          `json:"day_count" enum:"actual_365"`
	Segments                []IOUSegmentDTO `json:"segments" doc:"Interest periods; a repayment or forgiveness that reduces principal starts a new one"`
	AccruedExactMinor       string          `json:"accrued_interest_exact_minor" doc:"Sum of the segments, exact to 6 decimals of a minor unit"`
	Accrued                 apitypes.Money  `json:"accrued_interest" doc:"Rounded half away from zero"`
	RoundingDifferenceMinor string          `json:"rounding_difference_minor" doc:"exact − rounded accrued interest, in minor units"`
	Principal               apitypes.Money  `json:"principal"`
	Repaid                  apitypes.Money  `json:"repaid" doc:"Confirmed repayments"`
	Forgiven                apitypes.Money  `json:"forgiven"`
	InterestPaid            apitypes.Money  `json:"interest_paid" doc:"Part of repayments and forgiveness that went to interest (interest first)"`
	PrincipalPaid           apitypes.Money  `json:"principal_paid"`
	PrincipalRemaining      apitypes.Money  `json:"principal_remaining"`
	InterestOutstanding     apitypes.Money  `json:"interest_outstanding"`
	Remaining               apitypes.Money  `json:"remaining" doc:"principal + accrued interest − confirmed repayments − forgiven"`
	Compounding             bool            `json:"compounding" doc:"Always false: interest is simple and never compounds"`
}

// moneyEvent is a confirmed repayment or a forgiven amount.
type moneyEvent struct {
	ID     uuid.UUID
	Kind   string
	Date   time.Time
	Amount int64
	At     time.Time
}

// loadMoneyEvents returns the IOU's confirmed repayments and forgiven
// amounts (plus, when withReported, reported repayments) in recording order.
func loadMoneyEvents(ctx context.Context, tx pgx.Tx, iouID uuid.UUID, withReported bool) ([]moneyEvent, error) {
	rows, err := tx.Query(ctx, `select id, 'repayment', paid_on, amount_minor, created_at from iou_repayments
		where iou_id = $1 and (status = 'confirmed' or ($2 and status = 'reported'))
		union all
		select id, 'forgiveness', forgiven_on, amount_minor, created_at from iou_forgivenesses where iou_id = $1
		order by 3, 5, 1`, iouID, withReported)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (moneyEvent, error) {
		var e moneyEvent
		err := r.Scan(&e.ID, &e.Kind, &e.Date, &e.Amount, &e.At)
		return e, err
	})
}

func terms(x *row) iou.Terms {
	t := iou.Terms{PrincipalMinor: x.Principal, GivenOn: x.GivenOn}
	if x.RateBP != nil {
		t.RateBP = int64(*x.RateBP)
	}
	return t
}

func toDomain(evs []moneyEvent) []iou.Event {
	out := make([]iou.Event, 0, len(evs))
	for _, e := range evs {
		out = append(out, iou.Event{Ref: e.ID.String(), Kind: e.Kind, Date: e.Date, Amount: e.Amount})
	}
	return iou.SortEvents(out)
}

// compute replays the IOU as of the record's today (or its closing date).
func (s *Service) compute(ctx context.Context, tx pgx.Tx, x *row) (*iou.Result, error) {
	evs, err := loadMoneyEvents(ctx, tx, x.ID, false)
	if err != nil {
		return nil, err
	}
	r, err := iou.Compute(terms(x), toDomain(evs), s.today(x.Timezone))
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return r, nil
}

// checkFits refuses an extra repayment or forgiveness larger than what
// remains at its date (principal + interest accrued to then), with the
// other confirmed (and, for reports, reported) amounts in place.
func (s *Service) checkFits(ctx context.Context, tx pgx.Tx, x *row, extra iou.Event, withReported bool, excluding *uuid.UUID) error {
	evs, err := loadMoneyEvents(ctx, tx, x.ID, withReported)
	if err != nil {
		return err
	}
	kept := evs[:0]
	for _, e := range evs {
		if excluding == nil || e.ID != *excluding {
			kept = append(kept, e)
		}
	}
	all := append(toDomain(kept), extra)
	_, err = iou.Compute(terms(x), iou.SortEvents(all), s.today(x.Timezone))
	return fitError(err, x.Currency)
}

func fitError(err error, cur string) error {
	if err == nil {
		return nil
	}
	var ex *iou.ExceedsError
	switch {
	case errors.As(err, &ex):
		return apperr.Rule("repayment_exceeds_remaining", "This is more than the remaining amount (including interest) on that date.",
			map[string]string{"remaining_minor": strconv.FormatInt(ex.Remaining, 10), "currency": cur})
	case errors.Is(err, iou.ErrBeforeGiven):
		return apperr.Rule("date_before_given", "The date is before the money was given.", nil)
	}
	return err
}

func calculationDTO(x *row, r *iou.Result) IOUCalculationDTO {
	cur := x.Currency
	c := IOUCalculationDTO{AsOf: dateStr(r.AccrualEnd), DayCount: "actual_365", Segments: []IOUSegmentDTO{},
		AccruedExactMinor: iou.FormatExact(r.AccruedExact, exactPlaces), Accrued: money(r.Accrued, cur),
		RoundingDifferenceMinor: iou.FormatExact(r.RoundingDelta(), exactPlaces), Principal: money(x.Principal, cur),
		Repaid: money(r.Repaid, cur), Forgiven: money(r.Forgiven, cur), InterestPaid: money(r.InterestPaid, cur),
		PrincipalPaid: money(r.PrincipalPaid, cur), PrincipalRemaining: money(r.PrincipalRemaining, cur),
		InterestOutstanding: money(r.InterestOutstanding, cur), Remaining: money(r.Remaining, cur)}
	if x.RateBP != nil {
		bp := int64(*x.RateBP)
		c.RateBP = &bp
	}
	for _, sg := range r.Segments {
		c.Segments = append(c.Segments, IOUSegmentDTO{From: dateStr(sg.From), To: dateStr(sg.To), Days: sg.Days,
			Principal: money(sg.PrincipalMinor, cur), RateBP: sg.RateBP, InterestExactMinor: iou.FormatExact(sg.Exact, exactPlaces)})
	}
	return c
}

// validCurrency guards the currency registry.
func validCurrency(code string) bool { return currency.Exponent(code) >= 0 }
