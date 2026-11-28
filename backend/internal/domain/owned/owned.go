// Package owned holds the pure rules of Things I Own
// (docs/PENDING_FEATURE.md §5): the item state machine, coverage dates and
// badges, reminder thresholds, service schedules (by time, by usage or
// whichever comes first), total cost of ownership per currency, cost per
// use and its falling curve, straight-line depreciation and price shares.
// Dates are calendar dates (UTC midnight values); amounts are integer
// minor units and currencies are never added together. Nothing here reads
// the clock: callers pass today.
package owned

import (
	"errors"
	"sort"
	"time"
)

// Statuses.
const (
	StatusOwned     = "owned"
	StatusLent      = "lent"
	StatusInRepair  = "in_repair"
	StatusSold      = "sold"
	StatusGivenAway = "given_away"
	StatusDiscarded = "discarded"
	StatusLost      = "lost"
	StatusStolen    = "stolen"
)

// EndKinds are the terminal statuses (the end of the item's life).
var EndKinds = []string{StatusSold, StatusGivenAway, StatusDiscarded, StatusLost, StatusStolen}

// Terminal reports whether a status ends the item's life (history kept,
// reminders stop).
func Terminal(status string) bool {
	for _, k := range EndKinds {
		if k == status {
			return true
		}
	}
	return false
}

// Status changes.
const (
	ActionLend     = "lend"      // Lend & Borrow: lent to someone
	ActionReturned = "returned"  // Lend & Borrow: back from the borrower
	ActionRepair   = "in_repair" // sent for repair
	ActionBack     = "back"      // back from repair
	ActionEnd      = "end"       // sold, given away, discarded, lost or stolen
	ActionLoanLost = "loan_lost" // Lend & Borrow: lost or damaged while lent
	ActionLoanGift = "loan_gift" // Lend & Borrow: the borrower kept it
)

// ErrTransition is a status change the state machine does not allow.
var ErrTransition = errors.New("status transition not allowed")

// Next returns the status after an action (end: the end kind).
func Next(status, action, end string) (string, error) {
	switch action {
	case ActionLend:
		if status == StatusOwned {
			return StatusLent, nil
		}
	case ActionReturned:
		if status == StatusLent {
			return StatusOwned, nil
		}
	case ActionLoanLost:
		if status == StatusLent {
			return StatusLost, nil
		}
	case ActionLoanGift:
		if status == StatusLent {
			return StatusGivenAway, nil
		}
	case ActionRepair:
		if status == StatusOwned {
			return StatusInRepair, nil
		}
	case ActionBack:
		if status == StatusInRepair {
			return StatusOwned, nil
		}
	case ActionEnd:
		// A lent item ends through Lend & Borrow (return it first).
		if (status == StatusOwned || status == StatusInRepair) && Terminal(end) {
			return end, nil
		}
	}
	return "", ErrTransition
}

// Day is the calendar date of t (UTC midnight).
func Day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// AddMonths adds n calendar months, clamping to the last day of the target
// month (31 January + 1 month = 28 or 29 February).
func AddMonths(d time.Time, n int) time.Time {
	y, m := d.Year(), int(d.Month())-1+n
	y += m / 12
	m %= 12
	if m < 0 {
		m += 12
		y--
	}
	last := time.Date(y, time.Month(m+2), 0, 0, 0, 0, 0, time.UTC).Day()
	day := min(d.Day(), last)
	return time.Date(y, time.Month(m+1), day, 0, 0, 0, 0, time.UTC)
}

// ReturnPresets are the return-window lengths offered (days).
var ReturnPresets = []int{7, 10, 15, 30}

// ReturnClosesOn is the last day the item can be returned: the purchase
// date plus the window.
func ReturnClosesOn(purchased time.Time, days int) time.Time {
	return Day(purchased).AddDate(0, 0, days)
}

// WarrantyEndsOn is the last covered day of a warranty of months starting
// on start (12 months from 15 Jan 2026 ends on 14 Jan 2027).
func WarrantyEndsOn(start time.Time, months int) time.Time {
	return AddMonths(Day(start), months).AddDate(0, 0, -1)
}

// Period is a coverage period (extended warranty or insurance).
type Period struct {
	Starts *time.Time
	Ends   time.Time
}

func (p Period) active(today time.Time) bool {
	return (p.Starts == nil || !today.Before(*p.Starts)) && !today.After(p.Ends)
}

// Badges.
const (
	BadgeReturnable    = "returnable"
	BadgeInWarranty    = "in_warranty"
	BadgeExtended      = "extended_warranty"
	BadgeInsured       = "insured"
	BadgeOutOfWarranty = "out_of_warranty"
)

// CoverageInput is what the badges are computed from.
type CoverageInput struct {
	Status           string
	PurchasedOn      time.Time
	ReturnWindowDays int        // 0: none recorded
	WarrantyMonths   int        // 0: none recorded
	WarrantyStart    time.Time  // purchase, installation or carried-over date
	Extended         []Period   //
	Insurance        []Period   //
	WarrantyEnds     *time.Time // optional precomputed end (else from months)
}

// ManufacturerEnds returns the manufacturer warranty end, if recorded.
func (c CoverageInput) ManufacturerEnds() *time.Time {
	if c.WarrantyEnds != nil {
		return c.WarrantyEnds
	}
	if c.WarrantyMonths <= 0 {
		return nil
	}
	e := WarrantyEndsOn(c.WarrantyStart, c.WarrantyMonths)
	return &e
}

// Badges returns the coverage badges in a fixed order. An item that has
// ended its life has none. out_of_warranty is shown only when a warranty
// was recorded (manufacturer or extended) and none is active today.
func Badges(c CoverageInput, today time.Time) []string {
	out := []string{}
	if Terminal(c.Status) {
		return out
	}
	today = Day(today)
	if c.ReturnWindowDays > 0 && !today.After(ReturnClosesOn(c.PurchasedOn, c.ReturnWindowDays)) && !today.Before(Day(c.PurchasedOn)) {
		out = append(out, BadgeReturnable)
	}
	inWarranty := false
	if e := c.ManufacturerEnds(); e != nil && !today.Before(Day(c.WarrantyStart)) && !today.After(*e) {
		inWarranty = true
		out = append(out, BadgeInWarranty)
	}
	extended := false
	for _, p := range c.Extended {
		if p.active(today) {
			extended = true
		}
	}
	if extended {
		out = append(out, BadgeExtended)
	}
	for _, p := range c.Insurance {
		if p.active(today) {
			out = append(out, BadgeInsured)
			break
		}
	}
	if !inWarranty && !extended && (c.WarrantyMonths > 0 || c.WarrantyEnds != nil || len(c.Extended) > 0) {
		out = append(out, BadgeOutOfWarranty)
	}
	return out
}

// Reminder kinds.
const (
	RemindReturn  = "return_window" // 2 days before the return window closes
	RemindWarr30  = "warranty_30"   // 30 days before a warranty ends
	RemindWarr7   = "warranty_7"    // 7 days before a warranty ends
	RemindService = "service_due"   // a service is due (by date or usage)
	RemindCover   = "cover_renewal" // 30 days before insurance ends
)

// Reminder thresholds (days before the date).
const (
	ReturnLeadDays   = 2
	WarrantyLeadLong = 30
	WarrantyLeadShrt = 7
	CoverLeadDays    = 30
	CheckItNowDays   = 30 // the "Check it now" checklist shows this close to a warranty end
)

// Reminder is one threshold that is due now. Ref is the item (return
// window, manufacturer warranty), coverage or schedule it is about; Key
// identifies the threshold (the date or service cycle), so a reminder is
// sent once per (Kind, Ref, Key).
type Reminder struct {
	Kind       string
	Ref        string
	Key        string
	Superseded bool // a 30-day warning not sent because the 7-day one is already due
}

// WarrantyEnd is a warranty end date (manufacturer or extended).
type WarrantyEnd struct {
	Ref  string
	Ends time.Time
}

// CoverEnd is an insurance end date.
type CoverEnd struct {
	Ref  string
	Ends time.Time
}

// ScheduleDue is a schedule's due state now.
type ScheduleDue struct {
	Ref   string
	Cycle string // identifies the service cycle (the last service)
	Due   bool
}

// ReminderInput lists the dates an item's reminders come from.
type ReminderInput struct {
	Status         string
	ItemRef        string
	ReturnClosesOn *time.Time
	Warranties     []WarrantyEnd
	Covers         []CoverEnd
	Schedules      []ScheduleDue
}

func dateKey(d time.Time) string { return d.Format("2006-01-02") }

func within(today, date time.Time, lead int) bool {
	return !today.Before(date.AddDate(0, 0, -lead)) && !today.After(date)
}

// DueReminders returns the thresholds reached today. Nothing is due for an
// item that has ended its life. A threshold whose date has passed is not
// sent late (a warranty that already ended needs no warning), except a
// service that is due, which stays due until it is logged.
func DueReminders(in ReminderInput, today time.Time) []Reminder {
	var out []Reminder
	if Terminal(in.Status) {
		return out
	}
	today = Day(today)
	if in.ReturnClosesOn != nil && within(today, *in.ReturnClosesOn, ReturnLeadDays) {
		out = append(out, Reminder{Kind: RemindReturn, Ref: in.ItemRef, Key: dateKey(*in.ReturnClosesOn)})
	}
	for _, w := range in.Warranties {
		short := within(today, w.Ends, WarrantyLeadShrt)
		long := within(today, w.Ends, WarrantyLeadLong)
		if long {
			out = append(out, Reminder{Kind: RemindWarr30, Ref: w.Ref, Key: dateKey(w.Ends), Superseded: short})
		}
		if short {
			out = append(out, Reminder{Kind: RemindWarr7, Ref: w.Ref, Key: dateKey(w.Ends)})
		}
	}
	for _, c := range in.Covers {
		if within(today, c.Ends, CoverLeadDays) {
			out = append(out, Reminder{Kind: RemindCover, Ref: c.Ref, Key: dateKey(c.Ends)})
		}
	}
	for _, s := range in.Schedules {
		if s.Due {
			out = append(out, Reminder{Kind: RemindService, Ref: s.Ref, Key: s.Cycle})
		}
	}
	return out
}

// CheckItNow reports whether the "Check it now" checklist shows: a
// warranty ends within CheckItNowDays (and has not ended).
func CheckItNow(status string, ends []time.Time, today time.Time) (*time.Time, bool) {
	if Terminal(status) {
		return nil, false
	}
	today = Day(today)
	var best *time.Time
	for _, e := range ends {
		if within(today, e, CheckItNowDays) && (best == nil || e.Before(*best)) {
			x := e
			best = &x
		}
	}
	return best, best != nil
}

// Schedule is a service schedule: every EveryMonths months, every
// EveryUsage km or hours, or both (whichever comes first). The anchor is
// the last service (or the day the schedule started) and the reading then.
type Schedule struct {
	EveryMonths   int
	EveryUsage    int64
	AnchorOn      time.Time
	AnchorReading *int64
}

// ErrSchedule is a schedule without a rule.
var ErrSchedule = errors.New("a schedule needs months, usage or both")

// NextDue returns the next due date (time rule) and reading (usage rule,
// once a reading is known).
func NextDue(s Schedule) (on *time.Time, reading *int64, err error) {
	if s.EveryMonths <= 0 && s.EveryUsage <= 0 {
		return nil, nil, ErrSchedule
	}
	if s.EveryMonths > 0 {
		d := AddMonths(Day(s.AnchorOn), s.EveryMonths)
		on = &d
	}
	if s.EveryUsage > 0 && s.AnchorReading != nil {
		r := *s.AnchorReading + s.EveryUsage
		reading = &r
	}
	return on, reading, nil
}

// Due says whether a schedule is due today given the latest reading, and
// which rule made it due first ("time" or "usage"; both: "time").
func Due(s Schedule, today time.Time, latest *int64) (bool, string) {
	on, reading, err := NextDue(s)
	if err != nil {
		return false, ""
	}
	if on != nil && !Day(today).Before(*on) {
		return true, "time"
	}
	if reading != nil && latest != nil && *latest >= *reading {
		return true, "usage"
	}
	return false, ""
}

// Advance moves a schedule forward after a service on servicedOn (with
// the reading then, when known). A service older than the anchor does not
// move it back.
func Advance(s Schedule, servicedOn time.Time, reading *int64) Schedule {
	servicedOn = Day(servicedOn)
	if servicedOn.Before(Day(s.AnchorOn)) {
		return s
	}
	s.AnchorOn = servicedOn
	if reading != nil {
		r := *reading
		s.AnchorReading = &r
	}
	return s
}

// CycleKey identifies a schedule's current service cycle (its anchor).
func CycleKey(s Schedule) string {
	k := "c:" + dateKey(Day(s.AnchorOn))
	if s.AnchorReading != nil {
		k += ":" + itoa(*s.AnchorReading)
	}
	return k
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// Cost-of-ownership part kinds.
const (
	PartPurchase  = "purchase"
	PartExtended  = "extended_warranty"
	PartInsurance = "insurance"
	PartService   = "service" // scheduled service, repair, part replacement or cleaning
	PartAccessory = "accessory"
	PartSale      = "sale" // negative: the sale price
)

// Part is one itemized part of the cost of ownership.
type Part struct {
	Kind     string
	Ref      string
	Currency string
	Amount   int64 // minor units; the sale part is negative
	On       time.Time
}

// CurrencyTotal is the cost of ownership in one currency: its parts and
// their exact sum.
type CurrencyTotal struct {
	Currency string
	Parts    []Part
	Total    int64
}

// CostOfOwnership groups parts per currency (never added across
// currencies). The first currency is first (the item's), the rest follow
// alphabetically; parts keep their order. Each total is the exact sum of
// its parts.
func CostOfOwnership(first string, parts []Part) []CurrencyTotal {
	by := map[string]*CurrencyTotal{}
	var order []string
	for _, p := range parts {
		t, ok := by[p.Currency]
		if !ok {
			t = &CurrencyTotal{Currency: p.Currency}
			by[p.Currency] = t
			order = append(order, p.Currency)
		}
		t.Parts = append(t.Parts, p)
		t.Total += p.Amount
	}
	sort.SliceStable(order, func(i, j int) bool {
		if (order[i] == first) != (order[j] == first) {
			return order[i] == first
		}
		return order[i] < order[j]
	})
	out := make([]CurrencyTotal, 0, len(order))
	for _, c := range order {
		out = append(out, *by[c])
	}
	return out
}

// Use-count methods.
const (
	UsesCheckIns  = "check_ins"
	UsesEstimated = "estimated"
	UsesReadings  = "readings"
)

// periodDays are the estimate periods in days (a month is 365/12 days,
// computed exactly as days*count*12/365).
const (
	PeriodDay   = "day"
	PeriodWeek  = "week"
	PeriodMonth = "month"
)

// EstimatedUses is the estimated number of uses from purchased through
// asOf (inclusive) at count uses per period. It is an estimate and must be
// labelled as one.
func EstimatedUses(purchased, asOf time.Time, count int, period string) int64 {
	days := int64(Day(asOf).Sub(Day(purchased))/(24*time.Hour)) + 1
	if days <= 0 || count <= 0 {
		return 0
	}
	c := int64(count)
	switch period {
	case PeriodDay:
		return days * c
	case PeriodWeek:
		return days * c / 7
	case PeriodMonth:
		return days * c * 12 / 365
	}
	return 0
}

// DivRound divides with rounding half away from zero (d > 0).
func DivRound(n, d int64) int64 {
	if d <= 0 {
		return 0
	}
	if n >= 0 {
		return (n + d/2) / d
	}
	return -((-n + d/2) / d)
}

// Dated is an amount on a date (a cost of ownership part).
type Dated struct {
	On     time.Time
	Amount int64
}

// UseEvent is a check-in (Count 1) or a reading (Reading set) on a date.
type UseEvent struct {
	On      time.Time
	Reading *int64
}

// UseSpec says how uses are counted.
type UseSpec struct {
	Method        string // check_ins, estimated, readings
	Purchased     time.Time
	EstimateCount int
	EstimatePer   string
	Events        []UseEvent // check-ins or readings
}

// UsesAsOf counts uses up to asOf: check-ins on or before it, estimated
// uses, or the distance (latest reading minus the first reading).
func UsesAsOf(u UseSpec, asOf time.Time) int64 {
	asOf = Day(asOf)
	switch u.Method {
	case UsesCheckIns:
		var n int64
		for _, e := range u.Events {
			if e.Reading == nil && !Day(e.On).After(asOf) {
				n++
			}
		}
		return n
	case UsesEstimated:
		return EstimatedUses(u.Purchased, asOf, u.EstimateCount, u.EstimatePer)
	case UsesReadings:
		var first, last *int64
		var firstOn, lastOn time.Time
		for _, e := range u.Events {
			if e.Reading == nil || Day(e.On).After(asOf) {
				continue
			}
			d := Day(e.On)
			if first == nil || d.Before(firstOn) || (d.Equal(firstOn) && *e.Reading < *first) {
				first, firstOn = e.Reading, d
			}
			if last == nil || d.After(lastOn) || (d.Equal(lastOn) && *e.Reading > *last) {
				last, lastOn = e.Reading, d
			}
		}
		if first == nil || last == nil || *last <= *first {
			return 0
		}
		return *last - *first
	}
	return 0
}

// CurvePoint is the cost per use at the end of one month.
type CurvePoint struct {
	Month      string // YYYY-MM
	Cost       int64  // cumulative cost of ownership to the month end (one currency)
	Uses       int64
	CostPerUse int64
}

// MaxCurvePoints bounds the curve (the most recent months are kept).
const MaxCurvePoints = 120

// Curve returns the cost per use at the end of each month from the
// purchase month to today's month (the current month ends today). Months
// without uses yet are skipped. Costs are one currency's parts.
func Curve(costs []Dated, u UseSpec, today time.Time) []CurvePoint {
	today = Day(today)
	start := Day(u.Purchased)
	if today.Before(start) {
		return []CurvePoint{}
	}
	out := []CurvePoint{}
	m := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	for !m.After(today) {
		end := AddMonths(m, 1).AddDate(0, 0, -1)
		if end.After(today) {
			end = today
		}
		var cost int64
		for _, c := range costs {
			if !Day(c.On).After(end) {
				cost += c.Amount
			}
		}
		if uses := UsesAsOf(u, end); uses > 0 {
			out = append(out, CurvePoint{Month: m.Format("2006-01"), Cost: cost, Uses: uses, CostPerUse: DivRound(cost, uses)})
		}
		m = AddMonths(m, 1)
	}
	if len(out) > MaxCurvePoints {
		out = out[len(out)-MaxCurvePoints:]
	}
	return out
}

// MonthsBetween counts whole months from a to b (0 when b is before a).
func MonthsBetween(a, b time.Time) int {
	a, b = Day(a), Day(b)
	if b.Before(a) {
		return 0
	}
	n := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	if AddMonths(a, n).After(b) {
		n--
	}
	return max(n, 0)
}

// StraightLine is the estimated value after straight-line depreciation to
// zero over years, by whole months since purchase (rounded down to minor
// units). It is an estimate and must be labelled as one.
func StraightLine(price int64, purchased, today time.Time, years int) int64 {
	if years <= 0 || price <= 0 {
		return max(price, 0)
	}
	total := int64(years) * 12
	elapsed := min(int64(MonthsBetween(purchased, today)), total)
	return price * (total - elapsed) / total
}

// ErrShareExceeded is a set of price shares above the transaction amount.
var ErrShareExceeded = errors.New("price shares exceed the transaction amount")

// Remaining is what is left of a transaction amount after other items'
// shares (never negative).
func Remaining(amount int64, others []int64) int64 {
	left := amount
	for _, o := range others {
		left -= o
	}
	return max(left, 0)
}

// CheckShare checks that share plus the other items' shares of one
// transaction add up to no more than its amount.
func CheckShare(amount int64, others []int64, share int64) error {
	if share < 0 {
		return ErrShareExceeded
	}
	sum := share
	for _, o := range others {
		sum += o
	}
	if sum > amount {
		return ErrShareExceeded
	}
	return nil
}
