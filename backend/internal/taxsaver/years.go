package taxsaver

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/taxcalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// ---------------------------------------------------------------- DTOs

// TaxExplainInput is one input of a calculation.
type TaxExplainInput struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// TaxExplanation shows how a figure is calculated (formula, inputs and
// rounding: amounts are exact, nothing is rounded).
type TaxExplanation struct {
	Formula  string            `json:"formula"`
	Inputs   []TaxExplainInput `json:"inputs"`
	Result   string            `json:"result"`
	Rounding string            `json:"rounding"`
}

// TaxCategoryRow is one deduction category of a year against its limit.
type TaxCategoryRow struct {
	Category      string          `json:"category" enum:"investments_and_insurance,home_loan_principal,nps_additional,health_insurance_self_family,health_insurance_parents,preventive_health_checkup,education_loan_interest,home_loan_interest_self_occupied,savings_interest,donations,rent_paid"`
	SectionLabel  string          `json:"section_label" doc:"From the year's limits table (FY 2026-27: \"Income-tax Act, 2025 — section reference pending review\")"`
	FormerSection *string         `json:"former_section,omitempty" doc:"The Income-tax Act, 1961 section it replaces, shown as a hint (\"formerly 80C\")"`
	Note          string          `json:"note,omitempty"`
	Limit         *apitypes.Money `json:"limit,omitempty" doc:"Absent: tracked without a limit (education-loan interest, donations, rent paid) or counted inside another category (home-loan principal)"`
	SeniorVariant bool            `json:"senior_variant" doc:"The senior-citizen limit applies (your choice for the year)"`
	Within        *string         `json:"within,omitempty" enum:"investments_and_insurance,health_insurance" doc:"Counted inside this other limit"`
	Entered       apitypes.Money  `json:"entered" doc:"Σ your live entries in this category (exactly)"`
	Pulled        apitypes.Money  `json:"pulled" doc:"Σ confirmed amounts pulled from Loans and Investments"`
	Included      apitypes.Money  `json:"included" doc:"Amounts of categories counted inside this limit (home-loan principal; preventive check-ups)"`
	Total         apitypes.Money  `json:"total" doc:"entered + pulled + included"`
	Counted       apitypes.Money  `json:"counted" doc:"min(total, limit): the bar never goes past the limit"`
	Excess        apitypes.Money  `json:"excess" doc:"total − counted, shown separately"`
	Remaining     *apitypes.Money `json:"remaining,omitempty" doc:"max(limit − total, 0): never negative"`
	EntryCount    int             `json:"entry_count"`
	Donation50    *apitypes.Money `json:"donation_50,omitempty" doc:"Donations marked 50 % eligible (no qualifying amount is computed)"`
	Donation100   *apitypes.Money `json:"donation_100,omitempty" doc:"Donations marked 100 % eligible"`
	CheckupSelf   *apitypes.Money `json:"checkup_self_family,omitempty" doc:"Preventive check-ups: the part counted inside the self/family limit"`
	CheckupParent *apitypes.Money `json:"checkup_parents,omitempty" doc:"Preventive check-ups: the part counted inside the parents' limit"`
	Explanation   TaxExplanation  `json:"explanation"`
}

// TaxSourceLine is one figure a pulled source contributes.
type TaxSourceLine struct {
	Part     string         `json:"part" enum:"interest_paid,principal_paid,contribution"`
	Category string         `json:"category" enum:"investments_and_insurance,home_loan_principal,nps_additional,health_insurance_self_family,health_insurance_parents,preventive_health_checkup,education_loan_interest,home_loan_interest_self_occupied,savings_interest,donations,rent_paid"`
	Amount   apitypes.Money `json:"amount" doc:"Paid in the financial year, in the source's currency"`
}

// TaxSource is a loan or investment holding Montra can pull from.
type TaxSource struct {
	Kind            string          `json:"kind" enum:"loan,investment"`
	ID              uuid.UUID       `json:"id" doc:"The loan's or holding's ID"`
	Label           string          `json:"label"`
	Detail          string          `json:"detail" enum:"home,education,ppf,elss,nps" doc:"Loan type or contribution kind"`
	Currency        string          `json:"currency"`
	Status          string          `json:"status" enum:"pending,confirmed,ignored" doc:"pending: confirm it the first time before it counts"`
	Counted         bool            `json:"counted" doc:"Confirmed and in INR: its lines are in the category totals"`
	Category        *string         `json:"category,omitempty" enum:"investments_and_insurance,nps_additional" doc:"NPS: the category its contributions count in"`
	CategoryOptions []string        `json:"category_options,omitempty" doc:"The categories you may choose for it (NPS)"`
	Reason          *string         `json:"reason,omitempty" enum:"currency_not_inr" doc:"Why it cannot count"`
	Hint            *string         `json:"hint,omitempty" enum:"confirm_only_if_elss" doc:"confirm_only_if_elss: a mutual fund (Investments has no ELSS marker): confirm it only if it is an ELSS fund, otherwise ignore it"`
	Lines           []TaxSourceLine `json:"lines"`
	Version         int32           `json:"version" doc:"Your decision's version (0: not decided yet)"`
}

// TaxYearOverview is a financial year's overview: every category against
// its limit, the pulled sources and the lock.
type TaxYearOverview struct {
	Limits               TaxLimitsInfo    `json:"limits"`
	Current              bool             `json:"current" doc:"Today (in your time zone) is in this financial year"`
	SelfSenior           bool             `json:"self_senior" doc:"You are a senior citizen this year (health insurance for yourself and family; savings interest)"`
	ParentsSenior        bool             `json:"parents_senior" doc:"A parent is a senior citizen this year (their health insurance)"`
	Locked               bool             `json:"locked"`
	LockedAt             *time.Time       `json:"locked_at,omitempty"`
	PulledFrom           string           `json:"pulled_from" enum:"live,snapshot" doc:"live: pulled amounts follow Loans and Investments; snapshot: taken when the year was locked"`
	Version              int32            `json:"version" doc:"The year's version (0 until you save a choice or lock it)"`
	Categories           []TaxCategoryRow `json:"categories"`
	Sources              []TaxSource      `json:"sources"`
	PendingSources       int              `json:"pending_sources" doc:"Sources to confirm before they count"`
	LoansConnected       bool             `json:"loans_connected"`
	InvestmentsConnected bool             `json:"investments_connected" doc:"false: PPF, ELSS and NPS contributions are not pulled yet (enter them by hand)"`
	EntryCount           int              `json:"entry_count"`
	MaxEntries           int              `json:"max_entries" doc:"Fair use: live entries per financial year"`
	Warnings             []string         `json:"warnings" enum:"table_pending_review,pending_sources,investments_not_connected,non_inr_sources_skipped"`
}

// TaxYearInput sets the year's senior-citizen choices.
type TaxYearInput struct {
	Version       int32 `json:"version" minimum:"0" doc:"The year's current version (0 before its first save; 409 VERSION_CONFLICT when stale)"`
	SelfSenior    bool  `json:"self_senior"`
	ParentsSenior bool  `json:"parents_senior"`
}

// TaxYearVersion carries a year's version for lock.
type TaxYearVersion struct {
	Version int32 `json:"version" minimum:"0"`
}

// TaxUnlockInput unlocks a year (confirm must be true).
type TaxUnlockInput struct {
	Version int32 `json:"version" minimum:"1"`
	Confirm bool  `json:"confirm" doc:"Must be true: unlocking drops the snapshot and the pulled amounts become live again"`
}

// TaxSourceDecision confirms or ignores a pulled source.
type TaxSourceDecision struct {
	Version  int32  `json:"version" minimum:"0" doc:"The decision's current version (0 for the first decision)"`
	Decision string `json:"decision" enum:"confirm,ignore"`
	Category string `json:"category,omitempty" enum:"investments_and_insurance,nps_additional," doc:"NPS only: where its contributions count (default nps_additional)"`
}

// TaxYearListItem is one financial year Montra has a table for.
type TaxYearListItem struct {
	Limits     TaxLimitsInfo `json:"limits"`
	Current    bool          `json:"current"`
	Locked     bool          `json:"locked"`
	EntryCount int           `json:"entry_count"`
}

// TaxYears lists the financial years with a limits table.
type TaxYears struct {
	CurrentStartYear int               `json:"current_start_year" doc:"The financial year today is in (your time zone)"`
	Years            []TaxYearListItem `json:"years" doc:"Newest first"`
}

// TaxSaverSettings are the person's Tax Saver settings.
type TaxSaverSettings struct {
	RemindersEnabled bool  `json:"reminders_enabled" doc:"\"Time to gather your investment proofs.\" in December and January"`
	WidgetPinned     bool  `json:"widget_pinned" doc:"Show the dashboard widget all year (otherwise January–March only)"`
	Version          int32 `json:"version" doc:"0 until the first save"`
}

// TaxSaverSettingsInput replaces the settings.
type TaxSaverSettingsInput struct {
	Version          int32 `json:"version" minimum:"0"`
	RemindersEnabled bool  `json:"reminders_enabled"`
	WidgetPinned     bool  `json:"widget_pinned"`
}

// TaxSaverSummary is the dashboard widget tax_saver.
type TaxSaverSummary struct {
	Supported      bool             `json:"supported" doc:"false: Montra has no limits table for the current financial year"`
	Limits         *TaxLimitsInfo   `json:"limits,omitempty"`
	InSeason       bool             `json:"in_season" doc:"January–March in your time zone"`
	Pinned         bool             `json:"pinned"`
	Show           bool             `json:"show" doc:"in_season or pinned: clients draw the widget only then"`
	Locked         bool             `json:"locked"`
	Categories     []TaxCategoryRow `json:"categories" doc:"Categories with a limit or anything tracked"`
	PendingSources int              `json:"pending_sources"`
	EntryCount     int              `json:"entry_count"`
}

// ---------------------------------------------------------------- year rows

type yearRow struct {
	exists                    bool
	SelfSenior, ParentsSenior bool
	LockedAt                  *time.Time
	Snapshot                  []byte
	Version                   int32
}

// snapshot is what a locked year keeps.
type snapshot struct {
	TakenAt              time.Time   `json:"taken_at"`
	TableStatus          string      `json:"table_status"`
	LoansConnected       bool        `json:"loans_connected"`
	InvestmentsConnected bool        `json:"investments_connected"`
	Sources              []TaxSource `json:"sources"`
}

func loadYear(ctx context.Context, tx pgx.Tx, uid uuid.UUID, start int, lock bool) (*yearRow, error) {
	q := `select self_senior, parents_senior, locked_at, locked_snapshot, version from tax_saver_years where user_id = $1 and fy_start = $2`
	if lock {
		q += ` for update`
	}
	y := &yearRow{exists: true}
	err := tx.QueryRow(ctx, q, uid, start).Scan(&y.SelfSenior, &y.ParentsSenior, &y.LockedAt, &y.Snapshot, &y.Version)
	if database.IsNoRows(err) {
		return &yearRow{}, nil
	}
	return y, err
}

// lockYear loads a year for a change and checks its version (0 before its
// first save).
func lockYear(ctx context.Context, tx pgx.Tx, uid uuid.UUID, start int, version int32) (*yearRow, error) {
	if _, err := tx.Exec(ctx, `insert into tax_saver_years (user_id, fy_start, version) values ($1,$2,0) on conflict do nothing`, uid, start); err != nil {
		return nil, err
	}
	y, err := loadYear(ctx, tx, uid, start, true)
	if err != nil {
		return nil, err
	}
	if y.Version != version {
		return nil, apperr.VersionConflict()
	}
	return y, nil
}

// ---------------------------------------------------------------- sources

type decision struct {
	Decision string
	Category *string
	Version  int32
}

func loadDecisions(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (map[string]decision, error) {
	rows, err := tx.Query(ctx, `select source_kind, source_id, decision, category, version from tax_saver_sources where user_id = $1`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]decision{}
	for rows.Next() {
		var kind string
		var id uuid.UUID
		var d decision
		if err := rows.Scan(&kind, &id, &d.Decision, &d.Category, &d.Version); err != nil {
			return nil, err
		}
		out[kind+":"+id.String()] = d
	}
	return out, rows.Err()
}

// liveSources reads the pulled sources of a year from Loans and
// Investments, with the person's decisions.
func (s *Service) liveSources(ctx context.Context, tx pgx.Tx, uid uuid.UUID, start int) ([]TaxSource, bool, bool, error) {
	dec, err := loadDecisions(ctx, tx, uid)
	if err != nil {
		return nil, false, false, err
	}
	out := []TaxSource{}
	apply := func(src *TaxSource) {
		d, ok := dec[src.Kind+":"+src.ID.String()]
		src.Status = "pending"
		if ok {
			src.Version = d.Version
			src.Status = map[string]string{"confirmed": "confirmed", "ignored": "ignored"}[d.Decision]
		}
		if src.Currency != Currency {
			src.Reason = ptr("currency_not_inr")
		}
		src.Counted = src.Status == "confirmed" && src.Reason == nil
	}
	if s.Loans != nil {
		ls, err := s.Loans(ctx, tx, uid, start)
		if err != nil {
			return nil, false, false, err
		}
		for _, l := range ls {
			parts, ok := taxcalc.LoanParts(l.LoanType, l.InterestPaid, l.PrincipalPaid)
			if !ok {
				continue
			}
			src := TaxSource{Kind: "loan", ID: l.LoanID, Label: l.Label, Detail: l.LoanType, Currency: l.Currency, Lines: []TaxSourceLine{}}
			for _, p := range parts {
				src.Lines = append(src.Lines, TaxSourceLine{Part: p.Part, Category: p.Category, Amount: apitypes.M(p.Amount, l.Currency)})
			}
			apply(&src)
			out = append(out, src)
		}
	}
	if s.Contributions != nil {
		cs, err := s.Contributions.ContributionsInTx(ctx, tx, uid, start)
		if err != nil {
			return nil, false, false, err
		}
		for _, c := range cs {
			opts := taxcalc.ContributionCategories(c.Kind)
			if opts == nil {
				continue
			}
			src := TaxSource{Kind: "investment", ID: c.SourceID, Label: c.Label, Detail: c.Kind, Currency: c.Currency}
			if c.OnlyIfELSS {
				src.Hint = ptr("confirm_only_if_elss")
			}
			apply(&src)
			cat := opts[0]
			if d, ok := dec[src.Kind+":"+src.ID.String()]; ok && d.Category != nil {
				for _, o := range opts {
					if o == *d.Category {
						cat = o
					}
				}
			}
			if len(opts) > 1 {
				src.Category, src.CategoryOptions = ptr(cat), opts
			}
			src.Lines = []TaxSourceLine{{Part: taxcalc.PartContribution, Category: cat, Amount: apitypes.M(c.AmountMinor, c.Currency)}}
			out = append(out, src)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind > out[j].Kind // loans first
		}
		if out[i].Label != out[j].Label {
			return out[i].Label < out[j].Label
		}
		return out[i].ID.String() < out[j].ID.String()
	})
	return out, s.Loans != nil, s.Contributions != nil, nil
}

// ---------------------------------------------------------------- overview

type entryLine struct {
	Category    string
	Amount      int64
	CheckupFor  *string
	Eligibility *int16
}

func loadEntryLines(ctx context.Context, tx pgx.Tx, uid uuid.UUID, start int) ([]entryLine, error) {
	rows, err := tx.Query(ctx, `select category, amount_minor, checkup_for, donation_eligibility from tax_saver_entries
		where user_id = $1 and fy_start = $2 and removed_at is null`, uid, start)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (entryLine, error) {
		var e entryLine
		err := r.Scan(&e.Category, &e.Amount, &e.CheckupFor, &e.Eligibility)
		return e, err
	})
}

// overview computes a year's overview inside tx.
func (s *Service) overview(ctx context.Context, tx pgx.Tx, uid uuid.UUID, t *taxcalc.Table) (*TaxYearOverview, error) {
	start := t.StartYear
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	y, err := loadYear(ctx, tx, uid, start, false)
	if err != nil {
		return nil, err
	}
	out := &TaxYearOverview{Limits: limitsInfo(t), Current: taxcalc.FYStart(s.today(u.Loc)) == start, SelfSenior: y.SelfSenior,
		ParentsSenior: y.ParentsSenior, Locked: y.LockedAt != nil, LockedAt: y.LockedAt, Version: y.Version, MaxEntries: MaxEntriesPerYear,
		PulledFrom: "live", Warnings: []string{}}
	if y.LockedAt != nil {
		var snap snapshot
		if err := json.Unmarshal(y.Snapshot, &snap); err != nil {
			return nil, err
		}
		out.PulledFrom, out.Sources, out.LoansConnected, out.InvestmentsConnected = "snapshot", snap.Sources, snap.LoansConnected, snap.InvestmentsConnected
		if out.Sources == nil {
			out.Sources = []TaxSource{}
		}
	} else if out.Sources, out.LoansConnected, out.InvestmentsConnected, err = s.liveSources(ctx, tx, uid, start); err != nil {
		return nil, err
	}
	entries, err := loadEntryLines(ctx, tx, uid, start)
	if err != nil {
		return nil, err
	}
	out.EntryCount = len(entries)
	lines := make([]taxcalc.Line, 0, len(entries)+len(out.Sources))
	for _, e := range entries {
		ln := taxcalc.Line{Category: e.Category, Amount: e.Amount}
		if e.CheckupFor != nil {
			ln.CheckupFor = *e.CheckupFor
		}
		if e.Eligibility != nil {
			ln.Eligibility = int(*e.Eligibility)
		}
		lines = append(lines, ln)
	}
	nonINR := false
	for _, src := range out.Sources {
		if src.Status == "pending" && src.Reason == nil {
			out.PendingSources++
		}
		nonINR = nonINR || src.Reason != nil
		if !src.Counted {
			continue
		}
		for _, l := range src.Lines {
			if l.Amount.AmountMinor > 0 {
				lines = append(lines, taxcalc.Line{Category: l.Category, Amount: l.Amount.AmountMinor, Pulled: true})
			}
		}
	}
	rows, err := taxcalc.Compute(t, lines, taxcalc.Options{SelfSenior: y.SelfSenior, ParentsSenior: y.ParentsSenior})
	if err != nil {
		return nil, apperr.Rule("tax_amount_too_large", "These amounts are too large to add up.", nil)
	}
	count := map[string]int{}
	for _, e := range entries {
		count[e.Category]++
	}
	for _, r := range rows {
		out.Categories = append(out.Categories, categoryDTO(t, r, count[r.Category]))
	}
	if !t.Reviewed() {
		out.Warnings = append(out.Warnings, "table_pending_review")
	}
	if out.PendingSources > 0 {
		out.Warnings = append(out.Warnings, "pending_sources")
	}
	if !out.InvestmentsConnected {
		out.Warnings = append(out.Warnings, "investments_not_connected")
	}
	if nonINR {
		out.Warnings = append(out.Warnings, "non_inr_sources_skipped")
	}
	return out, nil
}

func amt(minor int64) string { return m(minor).Amount }

func categoryDTO(t *taxcalc.Table, r taxcalc.Row, entries int) TaxCategoryRow {
	l, _ := t.Limit(r.Category)
	out := TaxCategoryRow{Category: r.Category, SectionLabel: l.SectionLabel, Note: l.Note, Limit: mp(r.Limit), SeniorVariant: r.Senior,
		Entered: m(r.Entered), Pulled: m(r.Pulled), Included: m(r.Included), Total: m(r.Total), Counted: m(r.Counted), Excess: m(r.Excess),
		Remaining: mp(r.Remaining), EntryCount: entries}
	if l.FormerSection != "" {
		out.FormerSection = ptr(l.FormerSection)
	}
	if r.Within != "" {
		out.Within = ptr(r.Within)
	}
	in := []TaxExplainInput{{Name: "entered", Value: amt(r.Entered)}, {Name: "pulled", Value: amt(r.Pulled)}, {Name: "included", Value: amt(r.Included)}}
	ex := TaxExplanation{Formula: "total = entered + pulled + included; no limit: counted = total", Rounding: "none (exact paise)", Result: amt(r.Counted)}
	if r.Limit != nil {
		in = append(in, TaxExplainInput{Name: "limit", Value: amt(*r.Limit)})
		ex.Formula = "total = entered + pulled + included; counted = min(total, limit); excess = total − counted; remaining = max(limit − total, 0)"
	}
	switch r.Category {
	case taxcalc.Donations:
		out.Donation50, out.Donation100 = ptr(m(r.Donation50)), ptr(m(r.Donation100))
		ex.Formula += "; the 50 % and 100 % eligibility you chose is shown, no qualifying amount is computed"
	case taxcalc.PreventiveCheckup:
		out.CheckupSelf, out.CheckupParent = ptr(m(r.CheckupSelf)), ptr(m(r.CheckupParents))
		ex.Formula += "; within the limit, check-ups for yourself and family count first in that health limit, then parents'"
	case taxcalc.HomeLoanPrincipal:
		ex.Formula += "; counted inside investments and insurance"
	}
	if r.Senior {
		in = append(in, TaxExplainInput{Name: "senior_variant", Value: "true"})
	}
	ex.Inputs = in
	out.Explanation = ex
	return out
}

// ---------------------------------------------------------------- endpoints

// Overview returns a financial year's overview.
func (s *Service) Overview(ctx context.Context, year int) (*TaxYearOverview, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	t, err := table(year)
	if err != nil {
		return nil, err
	}
	var out *TaxYearOverview
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.overview(ctx, tx, uid, t)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// yearChange runs a change to a year and returns its overview.
func (s *Service) yearChange(ctx context.Context, year int, fn func(tx pgx.Tx, uid uuid.UUID, t *taxcalc.Table) error) (*TaxYearOverview, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	t, err := table(year)
	if err != nil {
		return nil, err
	}
	var out *TaxYearOverview
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := fn(tx, uid, t); err != nil {
			return err
		}
		if err := ensureSettings(ctx, tx, uid); err != nil {
			return err
		}
		out, err = s.overview(ctx, tx, uid, t)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// UpdateYear sets the year's senior-citizen choices (refused while locked).
func (s *Service) UpdateYear(ctx context.Context, year int, in TaxYearInput) (*TaxYearOverview, error) {
	return s.yearChange(ctx, year, func(tx pgx.Tx, uid uuid.UUID, t *taxcalc.Table) error {
		y, err := lockYear(ctx, tx, uid, year, in.Version)
		if err != nil {
			return err
		}
		if y.LockedAt != nil {
			return errLocked()
		}
		if _, err := tx.Exec(ctx, `update tax_saver_years set self_senior = $3, parents_senior = $4, version = version + 1
			where user_id = $1 and fy_start = $2`, uid, year, in.SelfSenior, in.ParentsSenior); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "tax_saver_year", nil, "updated", map[string]any{"fy_start": year, "self_senior": in.SelfSenior,
			"parents_senior": in.ParentsSenior})
	})
}

// Lock takes a snapshot of the pulled amounts; the year then shows it and
// its entries cannot change until it is unlocked.
func (s *Service) Lock(ctx context.Context, year int, version int32) (*TaxYearOverview, error) {
	return s.yearChange(ctx, year, func(tx pgx.Tx, uid uuid.UUID, t *taxcalc.Table) error {
		y, err := lockYear(ctx, tx, uid, year, version)
		if err != nil {
			return err
		}
		if y.LockedAt != nil {
			return apperr.Rule("tax_year_locked", "This financial year is already locked.", nil)
		}
		srcs, loans, inv, err := s.liveSources(ctx, tx, uid, year)
		if err != nil {
			return err
		}
		snap, err := json.Marshal(snapshot{TakenAt: s.now().UTC(), TableStatus: t.Status, LoansConnected: loans, InvestmentsConnected: inv, Sources: srcs})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update tax_saver_years set locked_at = $3, locked_snapshot = $4, version = version + 1
			where user_id = $1 and fy_start = $2`, uid, year, s.now(), snap); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "tax_saver_year", nil, "locked", map[string]any{"fy_start": year, "sources": len(srcs)})
	})
}

// Unlock drops a locked year's snapshot (confirm must be true): the pulled
// amounts are live again.
func (s *Service) Unlock(ctx context.Context, year int, in TaxUnlockInput) (*TaxYearOverview, error) {
	return s.yearChange(ctx, year, func(tx pgx.Tx, uid uuid.UUID, t *taxcalc.Table) error {
		if !in.Confirm {
			return apperr.Rule("unlock_not_confirmed", "Confirm that the snapshot is dropped and the pulled amounts become live again.", nil)
		}
		y, err := lockYear(ctx, tx, uid, year, in.Version)
		if err != nil {
			return err
		}
		if y.LockedAt == nil {
			return apperr.Rule("tax_year_not_locked", "This financial year is not locked.", nil)
		}
		if _, err := tx.Exec(ctx, `update tax_saver_years set locked_at = null, locked_snapshot = null, version = version + 1
			where user_id = $1 and fy_start = $2`, uid, year); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "tax_saver_year", nil, "unlocked", map[string]any{"fy_start": year})
	})
}

// DecideSource confirms or ignores a pulled source the first time (or
// changes the decision). The source must appear in the year's live sources
// (so it is the caller's own loan or holding; anyone else's answers 404).
// A locked year keeps its snapshot; the decision applies to unlocked years.
func (s *Service) DecideSource(ctx context.Context, year int, kind string, id uuid.UUID, in TaxSourceDecision) (*TaxYearOverview, error) {
	return s.yearChange(ctx, year, func(tx pgx.Tx, uid uuid.UUID, t *taxcalc.Table) error {
		srcs, _, _, err := s.liveSources(ctx, tx, uid, year)
		if err != nil {
			return err
		}
		var src *TaxSource
		for i := range srcs {
			if srcs[i].Kind == kind && srcs[i].ID == id {
				src = &srcs[i]
			}
		}
		if src == nil {
			return apperr.NotFound("tax saver source")
		}
		if src.Version != in.Version {
			return apperr.VersionConflict()
		}
		var cat *string
		if in.Category != "" {
			if len(src.CategoryOptions) == 0 {
				return apperr.FieldError("body.category", "This source counts in a fixed category.")
			}
			ok := false
			for _, o := range src.CategoryOptions {
				ok = ok || o == in.Category
			}
			if !ok {
				return apperr.FieldError("body.category", "Choose one of the categories offered for this source.")
			}
			cat = ptr(in.Category)
		} else if src.Category != nil {
			cat = src.Category
		}
		d := map[string]string{"confirm": "confirmed", "ignore": "ignored"}[in.Decision]
		if d == "" {
			return apperr.FieldError("body.decision", "Choose confirm or ignore.")
		}
		if _, err := tx.Exec(ctx, `insert into tax_saver_sources (user_id, source_kind, source_id, decision, category) values ($1,$2,$3,$4,$5)
			on conflict (user_id, source_kind, source_id) do update set decision = excluded.decision, category = excluded.category,
			decided_at = now(), version = tax_saver_sources.version + 1`, uid, kind, id, d, cat); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "tax_saver_source", &id, d, map[string]any{"kind": kind, "fy_start": year})
	})
}

// ListYears lists the financial years with a table.
func (s *Service) ListYears(ctx context.Context) (*TaxYears, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if tablesErr != nil {
		return nil, tablesErr
	}
	out := &TaxYears{Years: []TaxYearListItem{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		out.CurrentStartYear = taxcalc.FYStart(s.today(u.Loc))
		locked := map[int]bool{}
		rows, err := tx.Query(ctx, `select fy_start from tax_saver_years where user_id = $1 and locked_at is not null`, uid)
		if err != nil {
			return err
		}
		ys, err := pgx.CollectRows(rows, pgx.RowTo[int16])
		if err != nil {
			return err
		}
		for _, y := range ys {
			locked[int(y)] = true
		}
		counts := map[int]int{}
		rows, err = tx.Query(ctx, `select fy_start, count(*) from tax_saver_entries where user_id = $1 and removed_at is null group by fy_start`, uid)
		if err != nil {
			return err
		}
		for rows.Next() {
			var y int16
			var n int
			if err := rows.Scan(&y, &n); err != nil {
				rows.Close()
				return err
			}
			counts[int(y)] = n
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, y := range Years() {
			out.Years = append(out.Years, TaxYearListItem{Limits: limitsInfo(tables[y]), Current: y == out.CurrentStartYear, Locked: locked[y],
				EntryCount: counts[y]})
		}
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// Settings returns the person's settings (defaults before the first save:
// reminders on once they use the Tax Saver, widget not pinned).
func (s *Service) Settings(ctx context.Context) (*TaxSaverSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &TaxSaverSettings{RemindersEnabled: true}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		return loadSettings(ctx, tx, uid, out, false)
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

func loadSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID, out *TaxSaverSettings, lock bool) error {
	q := `select reminders_enabled, widget_pinned, version from tax_saver_settings where user_id = $1`
	if lock {
		q += ` for update`
	}
	err := tx.QueryRow(ctx, q, uid).Scan(&out.RemindersEnabled, &out.WidgetPinned, &out.Version)
	if database.IsNoRows(err) {
		*out = TaxSaverSettings{RemindersEnabled: true}
		return nil
	}
	return err
}

// UpdateSettings replaces the settings (version 0 before the first save).
func (s *Service) UpdateSettings(ctx context.Context, in TaxSaverSettingsInput) (*TaxSaverSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &TaxSaverSettings{}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := loadSettings(ctx, tx, uid, out, true); err != nil {
			return err
		}
		if out.Version != in.Version {
			return apperr.VersionConflict()
		}
		if err := tx.QueryRow(ctx, `insert into tax_saver_settings (user_id, reminders_enabled, widget_pinned) values ($1,$2,$3)
			on conflict (user_id) do update set reminders_enabled = excluded.reminders_enabled, widget_pinned = excluded.widget_pinned,
			version = tax_saver_settings.version + 1 returning reminders_enabled, widget_pinned, version`, uid, in.RemindersEnabled, in.WidgetPinned).
			Scan(&out.RemindersEnabled, &out.WidgetPinned, &out.Version); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "tax_saver_settings", nil, "updated", map[string]any{"reminders_enabled": in.RemindersEnabled,
			"widget_pinned": in.WidgetPinned})
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// Summary is the dashboard widget: the current financial year's categories,
// shown January–March unless pinned.
func (s *Service) Summary(ctx context.Context) (*TaxSaverSummary, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &TaxSaverSummary{Categories: []TaxCategoryRow{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := s.today(u.Loc)
		var st TaxSaverSettings
		if err := loadSettings(ctx, tx, uid, &st, false); err != nil {
			return err
		}
		out.InSeason, out.Pinned = taxcalc.InSeason(today), st.WidgetPinned
		out.Show = out.InSeason || out.Pinned
		t, err := table(taxcalc.FYStart(today))
		if err != nil {
			return nil // no table for this year: supported stays false
		}
		ov, err := s.overview(ctx, tx, uid, t)
		if err != nil {
			return err
		}
		out.Supported, out.Limits, out.Locked, out.PendingSources, out.EntryCount = true, &ov.Limits, ov.Locked, ov.PendingSources, ov.EntryCount
		for _, c := range ov.Categories {
			if c.Limit != nil || c.Total.AmountMinor > 0 {
				out.Categories = append(out.Categories, c)
			}
		}
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

func itoa(n int) string { return strconv.Itoa(n) }
