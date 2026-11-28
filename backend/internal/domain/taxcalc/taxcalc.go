// Package taxcalc holds the deterministic rules of the Tax Saver Tracker
// (India) (docs/WAVE3_FEATURES.md §6, ADR-064): the stable deduction
// categories, the versioned limits table of each financial year and its
// validation, financial-year boundaries, how the pulled Loans and
// Investments figures map to categories, and each category's tracked
// total against its limit (counted part, excess and remaining room).
//
// It is a tracker, not tax advice: nothing here computes tax, a taxable
// income, a qualifying donation amount or an HRA exemption, and nothing
// chooses a regime. Everything is keyed on categories, never on section
// numbers: the Income-tax Act, 2025 replaces the 1961 Act from 1 April
// 2026 with different numbering, so section labels are data of each
// year's table. Money is exact integer minor units (paise); it has no I/O.
package taxcalc

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// Deduction categories (stable keys; the old 1961 Act section in brackets).
const (
	InvestmentsAndInsurance = "investments_and_insurance"        // old 80C
	NPSAdditional           = "nps_additional"                   // old 80CCD(1B)
	HealthSelfFamily        = "health_insurance_self_family"     // old 80D
	HealthParents           = "health_insurance_parents"         // old 80D
	PreventiveCheckup       = "preventive_health_checkup"        // old 80D, within those limits
	EducationLoanInterest   = "education_loan_interest"          // old 80E
	HomeLoanInterest        = "home_loan_interest_self_occupied" // old 24(b)
	HomeLoanPrincipal       = "home_loan_principal"              // inside investments_and_insurance
	Donations               = "donations"                        // old 80G
	SavingsInterest         = "savings_interest"                 // old 80TTA / 80TTB
	RentPaid                = "rent_paid"                        // HRA tracking (no exemption computed)
)

// Categories lists every category in display order.
var Categories = []string{InvestmentsAndInsurance, HomeLoanPrincipal, NPSAdditional, HealthSelfFamily, HealthParents, PreventiveCheckup,
	EducationLoanInterest, HomeLoanInterest, SavingsInterest, Donations, RentPaid}

// IsCategory reports whether c is a known category.
func IsCategory(c string) bool {
	for _, k := range Categories {
		if k == c {
			return true
		}
	}
	return false
}

// Who a preventive health check-up was for (it counts inside that health
// insurance limit).
const (
	CheckupSelfFamily = "self_family"
	CheckupParents    = "parents"
)

// Table statuses: a table is "reviewed" once the owner signed it off;
// "pending_review" until then (every screen shows a badge).
const (
	StatusReviewed      = "reviewed"
	StatusPendingReview = "pending_review"
)

// Senior bases: which choice picks a limit's senior-citizen variant.
const (
	SeniorSelf    = "self"    // you (health insurance for yourself and family; savings interest)
	SeniorParents = "parents" // your parents (their health insurance)
)

// Roles of a category inside another's limit.
const (
	WithinInvestments = InvestmentsAndInsurance // home-loan principal
	WithinHealth      = "health_insurance"      // preventive check-ups, inside the self/family or parents limit
)

// Limit is one category of a year's table. Amounts are whole rupees in the
// JSON; LimitMinor and SeniorMinor are paise.
type Limit struct {
	Category      string `json:"category"`
	SectionLabel  string `json:"section_label"`
	FormerSection string `json:"former_section,omitempty"`
	Limit         *int64 `json:"limit"`
	SeniorLimit   *int64 `json:"senior_limit,omitempty"`
	SeniorBasis   string `json:"senior_basis,omitempty"`
	Within        string `json:"within,omitempty"`
	Note          string `json:"note,omitempty"`
}

// LimitMinor is the cap in paise for the senior choice (nil: no cap).
func (l Limit) LimitMinor(senior bool) (*int64, bool) {
	if senior && l.SeniorLimit != nil {
		v := *l.SeniorLimit * 100
		return &v, true
	}
	if l.Limit == nil {
		return nil, false
	}
	v := *l.Limit * 100
	return &v, false
}

// Table is a financial year's limits table: versioned data shipped with
// Montra, documented with its source and review status.
type Table struct {
	FY         string  `json:"fy"`
	StartYear  int     `json:"start_year"`
	Act        string  `json:"act"`
	ActLabel   string  `json:"act_label"`
	Status     string  `json:"status"`
	ReviewNote string  `json:"review_note"`
	Source     string  `json:"source"`
	Categories []Limit `json:"categories"`
}

// Limit returns a category's row of the table.
func (t *Table) Limit(category string) (Limit, bool) {
	for _, l := range t.Categories {
		if l.Category == category {
			return l, true
		}
	}
	return Limit{}, false
}

// Reviewed reports whether the owner signed the table off.
func (t *Table) Reviewed() bool { return t.Status == StatusReviewed }

// Acts a table may name.
const (
	Act1961 = "income_tax_act_1961"
	Act2025 = "income_tax_act_2025"
)

// Act2025FirstYear is the first financial year (start year) under the
// Income-tax Act, 2025: FY 2026-27.
const Act2025FirstYear = 2026

// PendingSectionLabel is the section label of every category in a 2025 Act
// table until the owner reviews it (Montra never invents section numbers).
const PendingSectionLabel = "Income-tax Act, 2025 — section reference pending review"

// maxRupees bounds any limit in a table (well within int64 paise).
const maxRupees = 1_000_000_000

var fyRe = regexp.MustCompile(`^\d{4}-\d{2}$`)

// ParseTable reads and validates one year's table: the FY label matches its
// start year, the Act is known, the status is reviewed or pending_review
// (a pending table names what to verify), every category is present exactly
// once with a section label, limits are positive, a senior variant names
// its basis, the Act is the one in force that year (1961 up to FY 2025-26,
// 2025 from FY 2026-27), a 2025 Act table names each former 1961 section
// as a hint and, while pending review, uses PendingSectionLabel (no
// invented section numbers), and the categories counted inside another's
// limit are the two the rules know (home-loan principal inside investments and insurance,
// preventive check-ups inside health insurance).
func ParseTable(b []byte) (*Table, error) {
	var t Table
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("taxcalc: table: %w", err)
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return &t, nil
}

// Validate checks a table (see ParseTable).
func (t *Table) Validate() error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("taxcalc: table %s: %s", t.FY, fmt.Sprintf(format, a...))
	}
	if !fyRe.MatchString(t.FY) || t.FY != FYLabel(t.StartYear) {
		return bad("fy %q does not match start_year %d", t.FY, t.StartYear)
	}
	switch t.Act {
	case Act1961, Act2025:
	default:
		return bad("unknown act %q", t.Act)
	}
	// The Income-tax Act, 2025 applies from FY 2026-27 (1 April 2026); the
	// 1961 Act up to FY 2025-26.
	if (t.StartYear >= Act2025FirstYear) != (t.Act == Act2025) {
		return bad("act %q does not apply to FY %s", t.Act, t.FY)
	}
	if strings.TrimSpace(t.ActLabel) == "" || strings.TrimSpace(t.Source) == "" {
		return bad("act_label and source are required")
	}
	switch t.Status {
	case StatusReviewed:
	case StatusPendingReview:
		if strings.TrimSpace(t.ReviewNote) == "" {
			return bad("a pending_review table needs a review_note")
		}
	default:
		return bad("unknown status %q", t.Status)
	}
	seen := map[string]bool{}
	for _, l := range t.Categories {
		if !IsCategory(l.Category) {
			return bad("unknown category %q", l.Category)
		}
		if seen[l.Category] {
			return bad("category %q listed twice", l.Category)
		}
		seen[l.Category] = true
		if strings.TrimSpace(l.SectionLabel) == "" {
			return bad("category %q has no section_label", l.Category)
		}
		// Never invent section numbers: until the owner reviews a 2025 Act
		// table, every label is the pending placeholder and the old 1961
		// section is only a hint. A 1961 Act table names its own sections
		// and has no "formerly" hint.
		switch {
		case t.Act == Act1961 && l.FormerSection != "":
			return bad("category %q: a 1961 Act table has no former_section", l.Category)
		case t.Act == Act2025 && strings.TrimSpace(l.FormerSection) == "":
			return bad("category %q: a 2025 Act table names the former 1961 section as a hint", l.Category)
		case t.Act == Act2025 && t.Status == StatusPendingReview && l.SectionLabel != PendingSectionLabel:
			return bad("category %q: an unreviewed 2025 Act table must use the label %q", l.Category, PendingSectionLabel)
		}
		for _, v := range []*int64{l.Limit, l.SeniorLimit} {
			if v != nil && (*v <= 0 || *v > maxRupees) {
				return bad("category %q has a limit out of range", l.Category)
			}
		}
		if l.SeniorLimit != nil {
			if l.Limit == nil || (l.SeniorBasis != SeniorSelf && l.SeniorBasis != SeniorParents) {
				return bad("category %q: a senior_limit needs a limit and a senior_basis", l.Category)
			}
		} else if l.SeniorBasis != "" {
			return bad("category %q: senior_basis without senior_limit", l.Category)
		}
		want := ""
		switch l.Category {
		case HomeLoanPrincipal:
			want = WithinInvestments
		case PreventiveCheckup:
			want = WithinHealth
		}
		if l.Within != want {
			return bad("category %q: within must be %q", l.Category, want)
		}
		if l.Category == HomeLoanPrincipal && l.Limit != nil {
			return bad("home_loan_principal is counted inside investments_and_insurance and has no limit of its own")
		}
		if (l.Category == Donations || l.Category == RentPaid) && l.Limit != nil {
			return bad("category %q is tracked without a limit", l.Category)
		}
	}
	for _, c := range Categories {
		if !seen[c] {
			return bad("category %q is missing", c)
		}
	}
	return nil
}

// ---------------------------------------------------------------- financial years

// FYStart is the start year of the Indian financial year (April–March)
// containing d: 31 March 2026 → 2025, 1 April 2026 → 2026.
func FYStart(d time.Time) int {
	if d.Month() >= time.April {
		return d.Year()
	}
	return d.Year() - 1
}

// FYLabel names a financial year: 2025 → "2025-26".
func FYLabel(start int) string { return fmt.Sprintf("%d-%02d", start, (start+1)%100) }

// Bounds returns the first and last day of a financial year (UTC dates).
func Bounds(start int) (time.Time, time.Time) {
	return time.Date(start, time.April, 1, 0, 0, 0, 0, time.UTC), time.Date(start+1, time.March, 31, 0, 0, 0, 0, time.UTC)
}

// InYear reports whether the calendar date d falls in the financial year.
func InYear(start int, d time.Time) bool { return FYStart(d) == start }

// InSeason reports whether the dashboard widget shows without being pinned:
// January to March, when proofs are due.
func InSeason(d time.Time) bool { return d.Month() >= time.January && d.Month() <= time.March }

// ReminderMonth reports whether d is in a proofs-reminder month (December
// or January) and returns the month number.
func ReminderMonth(d time.Time) (int, bool) {
	switch d.Month() {
	case time.December:
		return 12, true
	case time.January:
		return 1, true
	}
	return 0, false
}

// Disclaimer is shown on every Tax Saver screen and document.
func Disclaimer(start int) string {
	return "Limits for FY " + FYLabel(start) + " as recorded by Montra. These deductions apply only under the old tax regime. " +
		"Check with a tax professional."
}

// ---------------------------------------------------------------- pulled sources

// Pulled parts.
const (
	PartInterestPaid  = "interest_paid"
	PartPrincipalPaid = "principal_paid"
	PartContribution  = "contribution"
)

// Pulled is one figure a source contributes to a category.
type Pulled struct {
	Part     string
	Category string
	Amount   int64
}

// LoanParts maps a loan's paid figures for a year to categories: a home
// loan's principal to home-loan principal (inside investments and
// insurance) and its interest to self-occupied home-loan interest; an
// education loan's interest to education-loan interest. Other loan types
// contribute nothing (ok false).
func LoanParts(loanType string, interestPaid, principalPaid int64) ([]Pulled, bool) {
	switch loanType {
	case "home":
		return []Pulled{{Part: PartPrincipalPaid, Category: HomeLoanPrincipal, Amount: principalPaid},
			{Part: PartInterestPaid, Category: HomeLoanInterest, Amount: interestPaid}}, true
	case "education":
		return []Pulled{{Part: PartInterestPaid, Category: EducationLoanInterest, Amount: interestPaid}}, true
	}
	return nil, false
}

// Contribution kinds from Investments.
const (
	ContributionPPF  = "ppf"
	ContributionELSS = "elss"
	ContributionNPS  = "nps"
)

// ContributionCategories lists the categories a contribution kind may count
// in, the default first: PPF and ELSS in investments and insurance; NPS in
// the additional NPS category or, when the person chooses, in investments
// and insurance.
func ContributionCategories(kind string) []string {
	switch kind {
	case ContributionPPF, ContributionELSS:
		return []string{InvestmentsAndInsurance}
	case ContributionNPS:
		return []string{NPSAdditional, InvestmentsAndInsurance}
	}
	return nil
}

// ---------------------------------------------------------------- totals

// Line is one amount tracked in a category: an entry, or a confirmed pulled
// figure. CheckupFor is set on preventive check-ups; Eligibility (50 or 100)
// on donations.
type Line struct {
	Category    string
	Amount      int64
	Pulled      bool
	CheckupFor  string
	Eligibility int
}

// Options are the person's senior-citizen choices for the year.
type Options struct {
	SelfSenior    bool
	ParentsSenior bool
}

// Row is one category's figures for a year.
type Row struct {
	Category string
	Entered  int64 // Σ entries in the category
	Pulled   int64 // Σ confirmed pulled figures in the category
	Included int64 // amounts of categories counted inside this one's limit
	Total    int64 // Entered + Pulled + Included
	Limit    *int64
	Senior   bool  // the senior-citizen variant of the limit applies
	Counted  int64 // the part of Total within the limit (Total when there is no limit)
	Excess   int64 // Total − Counted, shown separately
	// Remaining is the room left under the limit, never negative (nil when
	// the category has no limit).
	Remaining *int64
	Within    string
	Lines     int
	// Donations: the totals the person marked 50 % and 100 % eligible.
	Donation50, Donation100 int64
	// Preventive check-ups: how much counted inside each health limit.
	CheckupSelf, CheckupParents int64
}

// ErrOverflow is returned when totals would not fit in int64.
var ErrOverflow = errors.New("taxcalc: amount overflow")

func add(a, b int64) (int64, error) {
	if b > 0 && a > math.MaxInt64-b {
		return 0, ErrOverflow
	}
	return a + b, nil
}

// Compute totals each category for a year:
//
//   - Total = Σ entries + Σ confirmed pulled figures + amounts counted
//     inside it (home-loan principal inside investments and insurance;
//     preventive check-ups inside the self/family or parents health limit).
//   - Counted = min(Total, limit); Excess = Total − Counted; Remaining =
//     max(limit − Total, 0). A category without a limit counts its total
//     and has no remaining room.
//   - Preventive check-ups have their own limit for yourself, family and
//     parents together. Within it, check-ups for yourself and family count
//     first, then those for parents; what is beyond it stays in the
//     check-up row's excess and is not added to a health limit.
//   - The senior variant applies when the person chose it (self: health
//     insurance for yourself and family, and savings interest; parents:
//     their health insurance).
func Compute(t *Table, lines []Line, o Options) ([]Row, error) {
	if t == nil {
		return nil, errors.New("taxcalc: no table")
	}
	rows := map[string]*Row{}
	for _, c := range Categories {
		l, _ := t.Limit(c)
		rows[c] = &Row{Category: c, Within: l.Within}
	}
	var prevSelf, prevParents int64
	var err error
	for _, ln := range lines {
		r := rows[ln.Category]
		if r == nil {
			return nil, fmt.Errorf("taxcalc: unknown category %q", ln.Category)
		}
		if ln.Amount < 0 {
			return nil, errors.New("taxcalc: negative amount")
		}
		r.Lines++
		if ln.Pulled {
			r.Pulled, err = add(r.Pulled, ln.Amount)
		} else {
			r.Entered, err = add(r.Entered, ln.Amount)
		}
		if err != nil {
			return nil, err
		}
		switch ln.Category {
		case Donations:
			switch ln.Eligibility {
			case 50:
				r.Donation50, err = add(r.Donation50, ln.Amount)
			case 100:
				r.Donation100, err = add(r.Donation100, ln.Amount)
			default:
				return nil, errors.New("taxcalc: a donation needs 50 or 100 percent eligibility")
			}
		case PreventiveCheckup:
			switch ln.CheckupFor {
			case CheckupSelfFamily:
				prevSelf, err = add(prevSelf, ln.Amount)
			case CheckupParents:
				prevParents, err = add(prevParents, ln.Amount)
			default:
				return nil, errors.New("taxcalc: a preventive check-up needs who it was for")
			}
		}
		if err != nil {
			return nil, err
		}
	}
	senior := func(l Limit) bool {
		switch l.SeniorBasis {
		case SeniorSelf:
			return o.SelfSenior
		case SeniorParents:
			return o.ParentsSenior
		}
		return false
	}
	finish := func(r *Row) error {
		l, _ := t.Limit(r.Category)
		var e error
		if r.Total, e = add(r.Entered, r.Pulled); e != nil {
			return e
		}
		if r.Total, e = add(r.Total, r.Included); e != nil {
			return e
		}
		r.Limit, r.Senior = l.LimitMinor(senior(l))
		r.Counted = r.Total
		if r.Limit != nil {
			r.Counted = min(r.Total, *r.Limit)
			rem := max(*r.Limit-r.Total, 0)
			r.Remaining = &rem
		}
		r.Excess = r.Total - r.Counted
		return nil
	}
	// Categories counted inside another's limit first.
	hp := rows[HomeLoanPrincipal]
	if err := finish(hp); err != nil {
		return nil, err
	}
	pc := rows[PreventiveCheckup]
	if err := finish(pc); err != nil {
		return nil, err
	}
	pc.CheckupSelf = min(prevSelf, pc.Counted)
	pc.CheckupParents = min(prevParents, pc.Counted-pc.CheckupSelf)
	rows[InvestmentsAndInsurance].Included = hp.Counted
	rows[HealthSelfFamily].Included = pc.CheckupSelf
	rows[HealthParents].Included = pc.CheckupParents
	out := make([]Row, 0, len(Categories))
	for _, c := range Categories {
		r := rows[c]
		if c != HomeLoanPrincipal && c != PreventiveCheckup {
			if err := finish(r); err != nil {
				return nil, err
			}
		}
		out = append(out, *r)
	}
	return out, nil
}
