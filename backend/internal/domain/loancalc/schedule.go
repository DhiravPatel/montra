package loancalc

import (
	"math/big"
	"sort"
	"time"
)

// Terms are a loan's terms for the monthly reducing-balance formula.
type Terms struct {
	Principal int64 // minor units, > 0
	RatePPM   int64 // annual, 0..MaxRatePPM
	// Tenure is the number of installments (1..MaxPeriods). It is derived
	// (and ignored here) when EMI is set.
	Tenure int
	// EMI is the installment the person entered ("tenure from EMI"); 0 uses
	// the formula over Tenure.
	EMI      int64
	FirstDue time.Time // due date of installment 1
	EMIDay   int       // 1..31: later installments fall on this day (or the month's last day)
}

// Event kinds.
const (
	KindPrepayment  = "prepayment"
	KindRateChange  = "rate_change"
	KindMoratorium  = "moratorium"
	KindForeclosure = "foreclosure"
)

// Event modes.
const (
	ModeReduceTenure = "reduce_tenure" // prepayment: keep the EMI, finish sooner
	ModeReduceEMI    = "reduce_emi"    // prepayment: keep the end date, lower the EMI
	ModeKeepEMI      = "keep_emi"      // rate change: keep the EMI, the tenure changes (Indian default)
	ModeChangeEMI    = "change_emi"    // rate change: keep the end date, the EMI changes
	ModeExtendTenure = "extend_tenure" // moratorium: keep the EMI afterwards, finish later
	ModeKeepEndDate  = "keep_end_date" // moratorium: keep the end date, the EMI rises afterwards
)

// Row kinds.
const (
	RowInstallment          = "installment"
	RowFinal                = "final"
	RowMoratoriumCapitalize = "moratorium_capitalized"
	RowMoratoriumInterest   = "moratorium_interest_paid"
	RowForeclosure          = "foreclosure"
)

// Event changes a loan from an installment boundary.
type Event struct {
	Ref  string // the caller's reference (an event ID), echoed on the rows it touches
	Kind string
	// After: prepayment and foreclosure happen after installment After
	// (≥ 1; DueBy maps a date to it).
	After int
	// On is the prepayment's or foreclosure's date (a foreclosure row is dated on it).
	On time.Time
	// From: the first installment a rate change or moratorium affects (≥ 1).
	From int
	// Months: a moratorium's length.
	Months int
	// Amount: the prepayment (each month when Monthly) or the foreclosure charge.
	Amount  int64
	RatePPM int64 // rate change: the new annual rate
	Mode    string
	// InterestPaid: during a moratorium the interest is paid each month
	// instead of being added to the principal (capitalized).
	InterestPaid bool
	// Monthly: the prepayment repeats after every installment from After
	// until the loan is repaid (always reduce tenure).
	Monthly bool
}

// Row is one installment period of a schedule.
type Row struct {
	N           int
	Due         time.Time
	Kind        string
	RatePPM     int64 // annual rate this period's interest used
	EMI         int64 // the EMI in effect this period
	Opening     int64
	Installment int64 // what is due this period (0 for a capitalized moratorium month)
	Interest    int64 // round(opening × r)
	Principal   int64
	Capitalized int64 // moratorium interest added to the balance
	Prepayment  int64 // paid after this installment
	Charge      int64 // foreclosure charge
	Closing     int64
	Refs        []string
}

// Totals add up a schedule.
type Totals struct {
	Installments int64 // Σ installment
	Interest     int64 // Σ interest (capitalized interest included)
	Principal    int64 // Σ principal repaid through installments (and the foreclosure)
	Prepaid      int64 // Σ prepayments
	Capitalized  int64 // Σ interest added to the principal
	Charges      int64 // Σ foreclosure charges
	Paid         int64 // Σ installment + Σ prepayment: everything paid
}

// Schedule is a full amortization schedule.
type Schedule struct {
	Rows []Row
	// EMI is the first EMI; EMIExact its unrounded value (nil when the
	// person entered the EMI or the schedule is the lender's).
	EMI      int64
	EMIExact *big.Rat
	// Tenure is the number of installments the terms asked for (derived
	// from the EMI when it was entered).
	Tenure int
	Totals Totals
	// Foreclosed: the schedule ends with a foreclosure row.
	Foreclosed bool
	// RoundingDifference is the final installment minus the EMI in effect
	// on it (the remainder the last installment absorbs; 0 after a
	// foreclosure).
	RoundingDifference int64
}

// Last is the schedule's final row.
func (s *Schedule) Last() Row { return s.Rows[len(s.Rows)-1] }

// End is the final row's due date.
func (s *Schedule) End() time.Time { return s.Last().Due }

// RemainingInterest is Σ interest of rows numbered after n.
func (s *Schedule) RemainingInterest(after int) int64 {
	var t int64
	for _, r := range s.Rows {
		if r.N > after {
			t += r.Interest
		}
	}
	return t
}

// OutstandingAfter is the balance after installment n (and anything
// prepaid with it); the principal before the first installment.
func (s *Schedule) OutstandingAfter(n int) int64 {
	if n <= 0 || len(s.Rows) == 0 {
		if len(s.Rows) == 0 {
			return 0
		}
		return s.Rows[0].Opening
	}
	for _, r := range s.Rows {
		if r.N == n {
			return r.Closing
		}
	}
	if n > s.Last().N {
		return 0
	}
	return s.Rows[0].Opening
}

func (s *Schedule) total() {
	var t Totals
	for _, r := range s.Rows {
		t.Installments += r.Installment
		t.Interest += r.Interest
		t.Principal += r.Principal
		t.Prepaid += r.Prepayment
		t.Capitalized += r.Capitalized
		t.Charges += r.Charge
	}
	t.Paid = t.Installments + t.Prepaid
	s.Totals = t
	if last := s.Last(); last.Kind == RowFinal {
		s.RoundingDifference = last.Installment - last.EMI
	}
}

func validTerms(t Terms) error {
	switch {
	case t.Principal <= 0 || t.Principal > MaxBalance:
		return fail(CodeInvalid, "field", "principal")
	case t.RatePPM < 0 || t.RatePPM > MaxRatePPM:
		return fail(CodeInvalid, "field", "rate")
	case t.EMIDay < 1 || t.EMIDay > 31:
		return fail(CodeInvalid, "field", "emi_day")
	case t.FirstDue.IsZero():
		return fail(CodeInvalid, "field", "first_due")
	case t.EMI < 0 || t.EMI > MaxBalance:
		return fail(CodeInvalid, "field", "emi")
	case t.EMI == 0 && (t.Tenure < 1 || t.Tenure > MaxPeriods):
		return fail(CodeInvalid, "field", "tenure")
	}
	return nil
}

// project is the last installment number when paying e each month from
// installment `from` on balance b at ratePPM (the last one pays what
// remains). emi_below_interest when e does not cover the first month's
// interest; tenure_limit_exceeded past MaxPeriods.
func project(b, e, ratePPM int64, from int) (int, error) {
	if i := Interest(b, ratePPM); e <= i {
		return 0, fail(CodeEMIBelowInterest, "installment", from, "emi", e, "interest", i)
	}
	k := from
	for {
		i := Interest(b, ratePPM)
		if b+i <= e {
			return k, nil
		}
		b -= e - i
		k++
		if k > MaxPeriods {
			return 0, fail(CodeTenureLimit, "installment", from, "limit", MaxPeriods)
		}
	}
}

// Validate checks an event's own fields (the engine checks positions).
func (e Event) Validate() error {
	switch e.Kind {
	case KindPrepayment:
		if e.Amount <= 0 || e.Amount > MaxBalance {
			return fail(CodeInvalid, "field", "amount")
		}
		if e.Mode != ModeReduceTenure && e.Mode != ModeReduceEMI {
			return fail(CodeInvalid, "field", "mode")
		}
		if e.Monthly && e.Mode != ModeReduceTenure {
			return fail(CodeInvalid, "field", "mode")
		}
		if e.After < 1 {
			return fail(CodeBeforeFirst)
		}
	case KindForeclosure:
		if e.Amount < 0 || e.Amount > MaxBalance {
			return fail(CodeInvalid, "field", "amount")
		}
		if e.After < 1 {
			return fail(CodeBeforeFirst)
		}
	case KindRateChange:
		if e.RatePPM < 0 || e.RatePPM > MaxRatePPM {
			return fail(CodeInvalid, "field", "rate")
		}
		if e.Mode != ModeKeepEMI && e.Mode != ModeChangeEMI {
			return fail(CodeInvalid, "field", "mode")
		}
		if e.From < 1 {
			return fail(CodeBeforeFirst)
		}
	case KindMoratorium:
		if e.Months < 1 || e.Months > 36 {
			return fail(CodeInvalid, "field", "months")
		}
		if e.Mode != ModeExtendTenure && e.Mode != ModeKeepEndDate {
			return fail(CodeInvalid, "field", "mode")
		}
		if e.From < 1 {
			return fail(CodeBeforeFirst)
		}
	default:
		return fail(CodeInvalid, "field", "kind")
	}
	return nil
}

// position is where an event takes effect, for ordering and the end check.
func (e Event) position() int {
	if e.Kind == KindPrepayment || e.Kind == KindForeclosure {
		return e.After
	}
	return e.From
}

// Build computes the schedule of formula terms with events applied in
// order. Within an installment: a moratorium that ended just before is
// resolved first (keep the EMI or keep the end date), then rate changes
// from it, then the installment, then prepayments after it, then a
// foreclosure after it. Errors are *Error.
func Build(t Terms, events []Event) (*Schedule, error) {
	if err := validTerms(t); err != nil {
		return nil, err
	}
	evs, err := order(events)
	if err != nil {
		return nil, err
	}
	s := &Schedule{}
	b, rate := t.Principal, t.RatePPM
	var e int64
	var end int    // the last installment when the end is fixed (or last projected)
	fixed := true  // the EMI was set to finish at end; otherwise the end floats (keep the EMI)
	if t.EMI > 0 { // tenure from EMI: keep the person's EMI
		e = t.EMI
		n, err := project(b, e, rate, 1)
		if err != nil {
			return nil, err
		}
		end, fixed, s.Tenure = n, false, n
	} else {
		e, s.EMIExact = EMI(b, rate, t.Tenure)
		end, s.Tenure = t.Tenure, t.Tenure
		if e <= 0 && rate > 0 {
			return nil, fail(CodeInvalid, "field", "principal")
		}
	}
	s.EMI = e
	// currentEnd is the last installment under the current terms from k.
	currentEnd := func(k int) (int, error) {
		if fixed {
			return end, nil
		}
		return project(b, e, rate, k)
	}
	type mor struct {
		ev        Event
		keepUntil int // keep_end_date: the end before the moratorium
	}
	var active *mor
	var monthly []Event
	for k := 1; ; k++ {
		if k > MaxPeriods {
			return nil, fail(CodeTenureLimit, "limit", MaxPeriods)
		}
		row := Row{N: k, Due: Due(t.FirstDue, t.EMIDay, k), Opening: b}
		// A moratorium that ended with the previous installment.
		if active != nil && k == active.ev.From+active.ev.Months {
			m := active
			active = nil
			if m.ev.Mode == ModeKeepEndDate {
				if m.keepUntil < k {
					return nil, fail(CodeMoratoriumPastEnd, "installment", m.ev.From, "end", m.keepUntil)
				}
				e, _ = EMI(b, rate, m.keepUntil-k+1)
				end, fixed = m.keepUntil, true
			} else {
				n, err := project(b, e, rate, k)
				if err != nil {
					return nil, err
				}
				end, fixed = n, false
			}
		}
		// A moratorium starting here.
		for _, ev := range evs {
			if ev.Kind != KindMoratorium || ev.From != k {
				continue
			}
			if active != nil {
				return nil, fail(CodeEventsOverlap, "installment", k)
			}
			m := &mor{ev: ev}
			if ev.Mode == ModeKeepEndDate {
				n, err := currentEnd(k)
				if err != nil {
					return nil, err
				}
				m.keepUntil = n
			}
			active = m
		}
		// Rate changes from here.
		for _, ev := range evs {
			if ev.Kind != KindRateChange || ev.From != k {
				continue
			}
			row.Refs = appendRef(row.Refs, ev.Ref)
			if active != nil { // the moratorium's mode decides when it ends
				rate = ev.RatePPM
				continue
			}
			if ev.Mode == ModeChangeEMI {
				n, err := currentEnd(k)
				if err != nil {
					return nil, err
				}
				rate = ev.RatePPM
				e, _ = EMI(b, rate, n-k+1)
				end, fixed = n, true
				continue
			}
			rate = ev.RatePPM
			n, err := project(b, e, rate, k)
			if err != nil {
				return nil, err
			}
			end, fixed = n, false
		}
		// The installment.
		i := Interest(b, rate)
		row.Interest, row.RatePPM = i, rate
		switch {
		case active != nil:
			row.Refs = appendRef(row.Refs, active.ev.Ref)
			if active.ev.InterestPaid {
				row.Kind, row.Installment = RowMoratoriumInterest, i
			} else {
				row.Kind, row.Capitalized = RowMoratoriumCapitalize, i
				b += i
				if b > MaxBalance {
					return nil, fail(CodeBalanceTooLarge, "installment", k)
				}
			}
		case (fixed && k >= end) || b+i <= e:
			row.Kind, row.Principal, row.Installment = RowFinal, b, b+i
			b = 0
		default:
			// A formula EMI always covers the interest (it can equal it
			// only through rounding); a kept EMI was checked by project.
			if e < i {
				return nil, fail(CodeEMIBelowInterest, "installment", k, "emi", e, "interest", i)
			}
			row.Kind, row.Principal, row.Installment = RowInstallment, e-i, e
			b -= e - i
		}
		row.EMI = e
		// Prepayments after this installment.
		for _, ev := range evs {
			if ev.Kind != KindPrepayment || ev.After != k {
				continue
			}
			if ev.Monthly {
				monthly = append(monthly, ev)
				continue
			}
			if b == 0 {
				return nil, fail(CodeEventAfterEnd, "installment", k)
			}
			if ev.Amount >= b {
				return nil, fail(CodePrepaymentExceedsBalance, "installment", k, "balance", b)
			}
			row.Refs = appendRef(row.Refs, ev.Ref)
			if ev.Mode == ModeReduceEMI {
				n, err := currentEnd(k + 1)
				if err != nil {
					return nil, err
				}
				b -= ev.Amount
				row.Prepayment += ev.Amount
				e, _ = EMI(b, rate, n-k)
				end, fixed = n, true
				continue
			}
			b -= ev.Amount
			row.Prepayment += ev.Amount
			fixed = false
		}
		for _, ev := range monthly {
			if b == 0 {
				break
			}
			a := min(ev.Amount, b)
			b -= a
			row.Prepayment += a
			row.Refs = appendRef(row.Refs, ev.Ref)
			fixed = false
		}
		row.Closing = b
		// A foreclosure after this installment.
		var fc *Event
		for _, ev := range evs {
			if ev.Kind == KindForeclosure && ev.After == k {
				if fc != nil {
					return nil, fail(CodeEventsOverlap, "installment", k)
				}
				v := ev
				fc = &v
			}
		}
		if fc != nil && b == 0 {
			return nil, fail(CodeEventAfterEnd, "installment", k)
		}
		if b == 0 && row.Kind == RowInstallment {
			row.Kind = RowFinal
		}
		s.Rows = append(s.Rows, row)
		if fc != nil {
			on := fc.On
			if on.IsZero() {
				on = row.Due
			}
			s.Rows = append(s.Rows, Row{N: k + 1, Due: Day(on), Kind: RowForeclosure, RatePPM: rate, EMI: e, Opening: b, Principal: b,
				Charge: fc.Amount, Installment: b + fc.Amount, Refs: []string{fc.Ref}})
			s.Foreclosed = true
			b = 0
		}
		if b == 0 {
			break
		}
	}
	// Events placed after the last installment were never applied. After a
	// foreclosure they no longer matter (they apply again if it is voided).
	lastInst := s.Rows[len(s.Rows)-1].N
	for _, ev := range evs {
		if !s.Foreclosed && ev.position() > lastInst {
			return nil, fail(CodeEventAfterEnd, "installment", ev.position())
		}
	}
	s.total()
	return s, nil
}

// order validates and sorts events by position (stable: same-position
// events keep their order). Overlapping moratoriums are refused.
func order(events []Event) ([]Event, error) {
	evs := make([]Event, len(events))
	copy(evs, events)
	for _, ev := range evs {
		if err := ev.Validate(); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].position() < evs[j].position() })
	var mors []Event
	for _, ev := range evs {
		if ev.Kind == KindMoratorium {
			mors = append(mors, ev)
		}
	}
	for i := 1; i < len(mors); i++ {
		if mors[i].From < mors[i-1].From+mors[i-1].Months {
			return nil, fail(CodeEventsOverlap, "installment", mors[i].From)
		}
	}
	fcs := 0
	for _, ev := range evs {
		if ev.Kind == KindForeclosure {
			fcs++
		}
	}
	if fcs > 1 {
		return nil, fail(CodeEventsOverlap, "kind", KindForeclosure)
	}
	return evs, nil
}

func appendRef(refs []string, ref string) []string {
	if ref == "" {
		return refs
	}
	for _, r := range refs {
		if r == ref {
			return refs
		}
	}
	return append(refs, ref)
}
