package insurance

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/inscalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// Cover kinds a target can be set for (R4).
const (
	CoverLife   = "life"
	CoverHealth = "health"
)

// InsuranceCoverPart is one policy's part of a cover total.
type InsuranceCoverPart struct {
	PolicyID uuid.UUID      `json:"policy_id"`
	Label    string         `json:"label"`
	Kind     string         `json:"kind" enum:"term_life,savings_life,health"`
	Status   string         `json:"status" enum:"active,in_grace"`
	Cover    apitypes.Money `json:"cover"`
}

// InsuranceCoverFigure is the cover on record of one kind in one currency
// against the person's own target.
type InsuranceCoverFigure struct {
	Total       apitypes.Money       `json:"total" doc:"Σ cover of the parts"`
	Parts       []InsuranceCoverPart `json:"parts" doc:"The policies added up: active or in grace, with a cover amount, whose term has not ended"`
	Target      *apitypes.Money      `json:"target,omitempty" doc:"Your own target; absent when you set none (then no judgement is shown)"`
	TargetState string               `json:"target_state" enum:"none,met,below" doc:"none: no target; met: total ≥ target; below: total < target"`
	Shortfall   *apitypes.Money      `json:"shortfall,omitempty" doc:"target − total, when below"`
}

// InsuranceCover is cover on record in one currency (R4). Currencies are
// never added together.
type InsuranceCover struct {
	Currency      string               `json:"currency"`
	Life          InsuranceCoverFigure `json:"life" doc:"Term and savings-linked life policies"`
	Health        InsuranceCoverFigure `json:"health" doc:"Health policies"`
	LifeFormula   string               `json:"life_formula"`
	HealthFormula string               `json:"health_formula"`
}

// InsurancePremiumYearPart is one policy's part of the yearly premiums.
type InsurancePremiumYearPart struct {
	PolicyID     uuid.UUID      `json:"policy_id"`
	Label        string         `json:"label"`
	Kind         string         `json:"kind" enum:"term_life,savings_life,health,personal_accident,critical_illness,motor,home,travel,other"`
	Premium      apitypes.Money `json:"premium"`
	Frequency    string         `json:"frequency" enum:"monthly,quarterly,half_yearly,yearly"`
	TimesPerYear int            `json:"times_per_year" doc:"12, 4, 2 or 1"`
	PerYear      apitypes.Money `json:"per_year" doc:"premium × times_per_year"`
}

// InsurancePremiumsPerYear is the yearly premium total of one currency
// with its formula (R6).
type InsurancePremiumsPerYear struct {
	Currency       string                     `json:"currency"`
	Total          apitypes.Money             `json:"total" doc:"Σ per_year of the parts"`
	Parts          []InsurancePremiumYearPart `json:"parts" doc:"Policies that are active or in grace, whose term has not ended, with a repeating premium"`
	SinglePremiums int                        `json:"single_premiums" doc:"Policies with a single premium, left out (not a yearly cost)"`
	Formula        string                     `json:"formula"`
}

// InsuranceUpcomingPremium is a premium waiting to be paid.
type InsuranceUpcomingPremium struct {
	PolicyID     uuid.UUID      `json:"policy_id"`
	Label        string         `json:"label"`
	InsurerLabel *string        `json:"insurer_label,omitempty"`
	Kind         string         `json:"kind" enum:"term_life,savings_life,health,personal_accident,critical_illness,motor,home,travel,other"`
	DueOn        string         `json:"due_on"`
	Amount       apitypes.Money `json:"amount"`
	State        string         `json:"state" enum:"upcoming,due,in_grace,overdue"`
	DaysLeft     int            `json:"days_left" doc:"Days until due_on (negative after it)"`
	GraceEndsOn  string         `json:"grace_ends_on"`
}

// InsuranceEndingPolicy is a policy whose term ends soon (or has ended and
// waits for a renewal or an end to be recorded).
type InsuranceEndingPolicy struct {
	PolicyID  uuid.UUID `json:"policy_id"`
	Label     string    `json:"label"`
	Kind      string    `json:"kind" enum:"term_life,savings_life,health,personal_accident,critical_illness,motor,home,travel,other"`
	EndOn     string    `json:"end_on"`
	DaysLeft  int       `json:"days_left" doc:"Negative after the end date"`
	Renewable bool      `json:"renewable"`
}

// InsuranceCounts counts the caller's policies by status.
type InsuranceCounts struct {
	Active  int `json:"active"`
	InGrace int `json:"in_grace"`
	Lapsed  int `json:"lapsed"`
	Ended   int `json:"ended" doc:"Matured, surrendered, claimed out or closed"`
}

// InsuranceOverview is the Insurance home.
type InsuranceOverview struct {
	Today      string                     `json:"today" doc:"Your date, which the statuses are computed for"`
	Counts     InsuranceCounts            `json:"counts"`
	Cover      []InsuranceCover           `json:"cover" doc:"Cover on record, one entry per currency of a policy or a target"`
	Premiums   []InsurancePremiumsPerYear `json:"premiums_per_year" doc:"One entry per currency"`
	Upcoming   []InsuranceUpcomingPremium `json:"upcoming" doc:"Each open policy's next premium when it is due within 60 days or already past due, soonest first"`
	EndingSoon []InsuranceEndingPolicy    `json:"ending_soon" doc:"Open policies whose term ends within 60 days or has ended"`
	Disclaimer string                     `json:"disclaimer"`
}

const (
	lifeFormula     = "Life cover on record = Σ cover of term life and savings-linked life policies that are active or in grace."
	healthFormula   = "Health cover on record = Σ cover of health policies that are active or in grace."
	premiumFormula  = "Premiums per year = Σ (premium × premiums per year) over policies that are active or in grace: monthly × 12, quarterly × 4, half-yearly × 2, yearly × 1. Single premiums are left out."
	upcomingHorizon = 60
)

type target struct {
	Kind, Currency string
	Minor          int64
}

func loadTargets(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]target, error) {
	rows, err := tx.Query(ctx, `select cover_kind, currency, target_minor from insurance_cover_targets where user_id = $1 order by currency, cover_kind`, uid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (target, error) {
		var t target
		err := r.Scan(&t.Kind, &t.Currency, &t.Minor)
		return t, err
	})
}

func emptyFigure(cur string) InsuranceCoverFigure {
	return InsuranceCoverFigure{Total: money(0, cur), Parts: []InsuranceCoverPart{}, TargetState: "none"}
}

// coverOf adds up cover on record per currency (R4) and applies the
// person's targets.
func coverOf(vs []*view, targets []target) []InsuranceCover {
	by := map[string]*InsuranceCover{}
	get := func(cur string) *InsuranceCover {
		c := by[cur]
		if c == nil {
			c = &InsuranceCover{Currency: cur, Life: emptyFigure(cur), Health: emptyFigure(cur), LifeFormula: lifeFormula, HealthFormula: healthFormula}
			by[cur] = c
		}
		return c
	}
	for _, v := range vs {
		p := v.P
		get(p.Currency)
		if !v.inForce() || p.Term.Cover == nil {
			continue
		}
		var f *InsuranceCoverFigure
		switch {
		case Life(p.Kind):
			f = &get(p.Currency).Life
		case p.Kind == KindHealth:
			f = &get(p.Currency).Health
		default:
			continue
		}
		f.Parts = append(f.Parts, InsuranceCoverPart{PolicyID: p.ID, Label: p.Label, Kind: p.Kind, Status: v.Status, Cover: money(*p.Term.Cover, p.Currency)})
		f.Total = money(f.Total.AmountMinor+*p.Term.Cover, p.Currency)
	}
	for _, t := range targets {
		c := get(t.Currency)
		f := &c.Life
		if t.Kind == CoverHealth {
			f = &c.Health
		}
		tm := money(t.Minor, t.Currency)
		f.Target = &tm
	}
	out := make([]InsuranceCover, 0, len(by))
	for _, c := range by {
		for _, f := range []*InsuranceCoverFigure{&c.Life, &c.Health} {
			var tgt *int64
			if f.Target != nil {
				tgt = &f.Target.AmountMinor
			}
			state, short := inscalc.CoverState(f.Total.AmountMinor, tgt)
			f.TargetState = state
			if state == "below" {
				s := money(short, c.Currency)
				f.Shortfall = &s
			}
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

// premiumsOf adds up the yearly premiums per currency with their parts (R6).
func premiumsOf(vs []*view) []InsurancePremiumsPerYear {
	by := map[string]*InsurancePremiumsPerYear{}
	for _, v := range vs {
		p := v.P
		if !v.inForce() || !p.Term.hasPremium() {
			continue
		}
		t := by[p.Currency]
		if t == nil {
			t = &InsurancePremiumsPerYear{Currency: p.Currency, Total: money(0, p.Currency), Parts: []InsurancePremiumYearPart{}, Formula: premiumFormula}
			by[p.Currency] = t
		}
		n := inscalc.PerYear(*p.Term.Frequency)
		if n == 0 {
			t.SinglePremiums++
			continue
		}
		yearly := inscalc.AnnualPremium(*p.Term.Premium, *p.Term.Frequency)
		t.Parts = append(t.Parts, InsurancePremiumYearPart{PolicyID: p.ID, Label: p.Label, Kind: p.Kind, Premium: money(*p.Term.Premium, p.Currency),
			Frequency: *p.Term.Frequency, TimesPerYear: n, PerYear: money(yearly, p.Currency)})
		t.Total = money(t.Total.AmountMinor+yearly, p.Currency)
	}
	out := make([]InsurancePremiumsPerYear, 0, len(by))
	for _, t := range by {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

// upcomingOf lists each open policy's next premium when it is due within
// horizon days or already past due, soonest first.
func upcomingOf(vs []*view, today time.Time, horizon int) []InsuranceUpcomingPremium {
	out := []InsuranceUpcomingPremium{}
	for _, v := range vs {
		p := v.P
		if !v.open() || v.Sched.NextDue == nil {
			continue
		}
		due := *v.Sched.NextDue
		left := inscalc.DaysBetween(today, due)
		if left > horizon {
			continue
		}
		out = append(out, InsuranceUpcomingPremium{PolicyID: p.ID, Label: p.Label, InsurerLabel: p.Insurer, Kind: p.Kind, DueOn: dateStr(due),
			Amount: money(*p.Term.Premium, p.Currency), State: inscalc.DueState(due, int(p.Term.GraceDays), today), DaysLeft: left,
			GraceEndsOn: dateStr(inscalc.GraceEnds(due, int(p.Term.GraceDays)))})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DueOn < out[j].DueOn })
	return out
}

func countsOf(vs []*view) InsuranceCounts {
	var c InsuranceCounts
	for _, v := range vs {
		switch v.Status {
		case inscalc.StatusActive:
			c.Active++
		case inscalc.StatusInGrace:
			c.InGrace++
		case inscalc.StatusLapsed:
			c.Lapsed++
		default:
			c.Ended++
		}
	}
	return c
}

func (s *Service) overviewInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*InsuranceOverview, error) {
	vs, today, err := s.loadViews(ctx, tx, uid, `true`)
	if err != nil {
		return nil, err
	}
	targets, err := loadTargets(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	out := &InsuranceOverview{Today: dateStr(today), Counts: countsOf(vs), Cover: coverOf(vs, targets), Premiums: premiumsOf(vs),
		Upcoming: upcomingOf(vs, today, upcomingHorizon), EndingSoon: []InsuranceEndingPolicy{}, Disclaimer: disclaimer}
	for _, v := range vs {
		p := v.P
		if !v.open() || p.Term.EndOn == nil {
			continue
		}
		left := inscalc.DaysBetween(today, *p.Term.EndOn)
		if left > upcomingHorizon {
			continue
		}
		out.EndingSoon = append(out.EndingSoon, InsuranceEndingPolicy{PolicyID: p.ID, Label: p.Label, Kind: p.Kind, EndOn: dateStr(*p.Term.EndOn),
			DaysLeft: left, Renewable: Renewable(p.Kind)})
	}
	sort.SliceStable(out.EndingSoon, func(i, j int) bool { return out.EndingSoon[i].EndOn < out.EndingSoon[j].EndOn })
	return out, nil
}

// Overview returns cover on record, premiums per year, the premiums coming
// up and the policies ending soon.
func (s *Service) Overview(ctx context.Context) (*InsuranceOverview, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *InsuranceOverview
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.overviewInTx(ctx, tx, uid)
		return err
	})
	return out, database.MapError(err)
}

// InsuranceCoverTargetInput sets or clears the person's own cover target.
type InsuranceCoverTargetInput struct {
	CoverKind string `json:"cover_kind" enum:"life,health"`
	Currency  string `json:"currency" minLength:"3" maxLength:"3"`
	Target    string `json:"target" doc:"Your own target as a decimal string; \"\" removes it (then no judgement is shown)"`
}

// SetCoverTarget saves the caller's own target for life or health cover in
// a currency ("" removes it) and answers the overview.
func (s *Service) SetCoverTarget(ctx context.Context, in InsuranceCoverTargetInput) (*InsuranceOverview, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if in.CoverKind != CoverLife && in.CoverKind != CoverHealth {
		return nil, apperr.FieldError("body.cover_kind", "Choose life or health.")
	}
	if _, err := amount("body.currency", "1", in.Currency); err != nil {
		return nil, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	var minor *int64
	if in.Target != "" {
		v, err := amount("body.target", in.Target, in.Currency)
		if err != nil {
			return nil, err
		}
		minor = &v
	}
	var out *InsuranceOverview
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if minor == nil {
			if _, err := tx.Exec(ctx, `delete from insurance_cover_targets where user_id = $1 and cover_kind = $2 and currency = $3`, uid,
				in.CoverKind, in.Currency); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `insert into insurance_cover_targets (user_id, cover_kind, currency, target_minor) values ($1,$2,$3,$4)
			on conflict (user_id, cover_kind, currency) do update set target_minor = excluded.target_minor`, uid, in.CoverKind, in.Currency,
			*minor); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, "insurance_cover_target", uid, "updated", map[string]any{"cover_kind": in.CoverKind, "currency": in.Currency,
			"set": minor != nil}); err != nil {
			return err
		}
		out, err = s.overviewInTx(ctx, tx, uid)
		return err
	})
	return out, database.MapError(err)
}

// InsuranceSummary feeds the dashboard widget "Premiums coming up".
type InsuranceSummary struct {
	HasPolicies bool                       `json:"has_policies"`
	Counts      InsuranceCounts            `json:"counts"`
	Upcoming    []InsuranceUpcomingPremium `json:"upcoming" doc:"The next premium of each open policy when it is due within 30 days or already past due, soonest first (at most 5)"`
	More        int                        `json:"more" doc:"How many more are waiting beyond the ones listed"`
}

const (
	summaryHorizon = 30
	summaryLimit   = 5
)

// Summary returns the premiums coming up for the dashboard widget.
func (s *Service) Summary(ctx context.Context) (*InsuranceSummary, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &InsuranceSummary{Upcoming: []InsuranceUpcomingPremium{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		vs, today, err := s.loadViews(ctx, tx, uid, `true`)
		if err != nil {
			return err
		}
		out.HasPolicies, out.Counts = len(vs) > 0, countsOf(vs)
		up := upcomingOf(vs, today, summaryHorizon)
		if len(up) > summaryLimit {
			out.More = len(up) - summaryLimit
			up = up[:summaryLimit]
		}
		out.Upcoming = up
		return nil
	})
	return out, database.MapError(err)
}
