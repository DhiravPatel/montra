package insurance

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/inscalc"
)

// The hooks other features read the Insurance Tracker through. Each runs
// inside the caller's RLS transaction, so it only ever sees uid's own
// policies. They are wired in internal/app (insurance_wiring.go and the
// wiring of the features that use them); this package imports none of
// those features.

// PremiumOutflow is one premium still to pay, as the cash-flow forecast
// reads it: a dated outflow in the policy's currency.
type PremiumOutflow struct {
	PolicyID uuid.UUID
	// Label is the policy's own label (shown only to its owner).
	Label string
	Date  time.Time // the premium's due date
	// AmountMinor is the term's premium in minor units of Currency.
	AmountMinor int64
	Currency    string
	// AccountID is the account the policy's latest premium that counts was
	// paid from, when there is one: where the next one will most likely
	// come from. Nil when no premium of the policy has been paid yet.
	AccountID *uuid.UUID
	// InGrace is true for a premium that is past due but still within its
	// grace days on the person's today.
	InGrace bool
}

// UpcomingPremiumsInTx lists uid's unpaid premiums due from `from` to
// `to` (both inclusive, calendar dates) on policies that are active or in
// grace as recorded (ended and lapsed policies are left out: nothing is
// expected on them), soonest first. Only due dates inside the range are
// returned: to include premiums already in grace, start the range before
// today. Every due date of the range is listed, not just the next one, so
// a monthly premium appears once per month. Amounts are never converted.
func (s *Service) UpcomingPremiumsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]PremiumOutflow, error) {
	from, to = inscalc.Day(from), inscalc.Day(to)
	out := []PremiumOutflow{}
	if to.Before(from) {
		return out, nil
	}
	vs, today, err := s.loadViews(ctx, tx, uid, `p.status = 'active'`)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		p := v.P
		if !p.Term.hasPremium() || (v.Status != inscalc.StatusActive && v.Status != inscalc.StatusInGrace) {
			continue
		}
		var account *uuid.UUID
		var latest time.Time
		for _, pp := range v.Paid {
			if pp.TxAccountID != nil && (account == nil || pp.DueOn.After(latest)) {
				a := *pp.TxAccountID
				account, latest = &a, pp.DueOn
			}
		}
		for _, d := range inscalc.DueDates(*p.Term.FirstDue, *p.Term.Frequency, p.Term.EndOn, to) {
			if d.Before(from) || v.Paid[dateStr(d)] != nil {
				continue
			}
			// A premium missed before a reinstatement is not expected any more.
			if p.ReinstatedOn != nil && !d.After(*p.ReinstatedOn) {
				continue
			}
			out = append(out, PremiumOutflow{PolicyID: p.ID, Label: p.Label, Date: d, AmountMinor: *p.Term.Premium, Currency: p.Currency, AccountID: account,
				InGrace: inscalc.DueState(d, int(p.Term.GraceDays), today) == inscalc.DueInGrace})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out, nil
}

// CoverOnRecord is what the Money Health Check reads: whether a health
// policy and a life policy are in force, and the cover totals per currency
// (never added across currencies).
type CoverOnRecord struct {
	// HasActiveHealth: at least one health policy that is active or in
	// grace and whose term has not ended.
	HasActiveHealth bool
	// HasActiveLife: at least one term or savings-linked life policy that is
	// active or in grace and whose term has not ended.
	HasActiveLife bool
	// LifeMinor and HealthMinor are the cover totals per currency (minor
	// units): Σ cover of those policies that have a cover amount. A policy
	// in force without a cover amount makes Has… true and adds nothing.
	LifeMinor   map[string]int64
	HealthMinor map[string]int64
	// LifeTargetMinor and HealthTargetMinor are the person's own targets per
	// currency, where they set one.
	LifeTargetMinor   map[string]int64
	HealthTargetMinor map[string]int64
}

// CoverOnRecordInTx returns uid's cover on record (R4) inside tx, with the
// same rules as GET /insurance/overview.
func (s *Service) CoverOnRecordInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*CoverOnRecord, error) {
	out := &CoverOnRecord{LifeMinor: map[string]int64{}, HealthMinor: map[string]int64{}, LifeTargetMinor: map[string]int64{},
		HealthTargetMinor: map[string]int64{}}
	vs, _, err := s.loadViews(ctx, tx, uid, `p.status = 'active' and p.kind in ('term_life','savings_life','health')`)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if !v.inForce() {
			continue
		}
		p := v.P
		if Life(p.Kind) {
			out.HasActiveLife = true
			if p.Term.Cover != nil {
				out.LifeMinor[p.Currency] += *p.Term.Cover
			}
		} else {
			out.HasActiveHealth = true
			if p.Term.Cover != nil {
				out.HealthMinor[p.Currency] += *p.Term.Cover
			}
		}
	}
	targets, err := loadTargets(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	for _, t := range targets {
		if t.Kind == CoverLife {
			out.LifeTargetMinor[t.Currency] = t.Minor
		} else {
			out.HealthTargetMinor[t.Currency] = t.Minor
		}
	}
	return out, nil
}

// OpenPolicy is a policy as Money Map lists it: its label, kind and
// insurer label only. It never carries the ref_last4, the nominees, the
// agent, notes or any number.
type OpenPolicy struct {
	ID      uuid.UUID
	Kind    string  // term_life, savings_life, health, …
	Label   string  // the policy's label
	Insurer *string // the insurer, as a label
	Status  string  // active, in_grace or lapsed (as recorded here)
}

// OpenPoliciesInTx lists uid's policies that have not ended (active, in
// grace or lapsed), newest first, at most 500.
func (s *Service) OpenPoliciesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]OpenPolicy, error) {
	vs, _, err := s.loadViews(ctx, tx, uid, `p.status = 'active'`)
	if err != nil {
		return nil, err
	}
	out := make([]OpenPolicy, 0, len(vs))
	for _, v := range vs {
		out = append(out, OpenPolicy{ID: v.P.ID, Kind: v.P.Kind, Label: v.P.Label, Insurer: v.P.Insurer, Status: v.Status})
	}
	return out, nil
}

// CalendarEntry is a premium due date or a policy's end date for the
// planning calendar.
type CalendarEntry struct {
	Kind     string // premium_due | policy_ends
	Date     time.Time
	Title    string // the policy's label (shown in the app only, never in notifications)
	Amount   *apitypes.Money
	Status   string // expected | paid | overdue
	EntityID uuid.UUID
}

// Calendar kinds.
const (
	CalendarPremiumDue = "premium_due"
	CalendarPolicyEnds = "policy_ends"
)

// CalendarInTx lists the premium due dates (paid ones included) and term
// end dates of uid's open policies between from and to (inclusive). A
// policy without an end date never ends, so it has no end entry.
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CalendarEntry, error) {
	from, to = inscalc.Day(from), inscalc.Day(to)
	out := []CalendarEntry{}
	vs, today, err := s.loadViews(ctx, tx, uid, `p.status = 'active'`)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		p := v.P
		if p.Term.EndOn != nil && !p.Term.EndOn.Before(from) && !p.Term.EndOn.After(to) {
			out = append(out, CalendarEntry{Kind: CalendarPolicyEnds, Date: *p.Term.EndOn, Title: p.Label, Status: "expected", EntityID: p.ID})
		}
		if !p.Term.hasPremium() {
			continue
		}
		for _, d := range inscalc.DueDates(*p.Term.FirstDue, *p.Term.Frequency, p.Term.EndOn, to) {
			if d.Before(from) {
				continue
			}
			e := CalendarEntry{Kind: CalendarPremiumDue, Date: d, Title: p.Label, Status: "expected", EntityID: p.ID}
			amt := money(*p.Term.Premium, p.Currency)
			switch pp := v.Paid[dateStr(d)]; {
			case pp != nil:
				e.Status = "paid"
				amt = money(pp.Amount, p.Currency)
			case p.ReinstatedOn != nil && !d.After(*p.ReinstatedOn):
				// Missed before a reinstatement: no longer expected.
				continue
			case d.Before(today):
				e.Status = "overdue"
			}
			e.Amount = &amt
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out, nil
}
