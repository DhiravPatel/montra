// Package wishlist holds the pure rules of Think Twice, the cooling-off
// wishlist (docs/PENDING_FEATURE.md §4): which wait a price earns, the item
// state machine, Kept accounting per currency, purchase matching and the
// regret-history suggestion. Every rule is deterministic and visible to the
// person; amounts are integer minor units and currencies are never added
// together.
package wishlist

import (
	"errors"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Statuses.
const (
	StatusWaiting  = "waiting"
	StatusReady    = "ready_to_decide"
	StatusBought   = "bought"
	StatusSkipped  = "skipped"
	StatusReviewed = "reviewed"
	StatusRemoved  = "removed"
)

// Actions on an item.
const (
	ActionEdit   = "edit"   // name, price, link, category, why, photo
	ActionWait   = "wait"   // change the wait (lengthen, or wait longer at the decision)
	ActionBuy    = "buy"    // decide to buy (from waiting: "buy now anyway", impulse)
	ActionSkip   = "skip"   // decide not to buy (Kept)
	ActionReopen = "reopen" // a skipped item goes back to the decision (Kept removed)
	ActionRemove = "remove" // not counted anywhere
	ActionLink   = "link"   // link (or unlink) the purchase transaction
	ActionReview = "review" // answer the regret check
	ActionBuddy  = "buddy"  // ask or withdraw an accountability buddy
	ActionPlan   = "plan"   // plan the kept amount into a goal
	ActionTrack  = "track"  // link a Things I Own item (feature 5)
	ActionRegret = "regret" // receive the regret-check reminder
	ActionNotify = "notify" // receive the wait-ended reminder
	ActionShare  = "share"  // share (or stop sharing) the decision with the buddy
)

const (
	maxWaitHours  = 8760    // one year
	minWaitHours  = 1       // one hour
	hoursPerDay   = 24      //
	matchDays     = 14      // purchase matching window after buying
	matchPercent  = 10      // ± tolerance of the purchase amount
	suggestMinRev = 5       // reviews in a category before "make waits longer" is offered
	historyMinRev = 3       // reviews in a category before the decision screen shows history
	suggestBase   = 14 * 24 // suggested minimum wait without an override (14 days)
	suggestCap    = 90 * 24 // suggestions never exceed 90 days
	regretDefault = 30      // default regret-check delay in days
)

// MaxWaitHours is the longest wait (one year).
const MaxWaitHours = maxWaitHours

// MatchDays is how many days after buying a transaction can match.
const MatchDays = matchDays

// MatchPercent is the ± tolerance of a matching purchase amount.
const MatchPercent = matchPercent

// HistoryMinReviews is how many reviews a category needs before the
// decision screen shows its regret history.
const HistoryMinReviews = historyMinRev

// SuggestMinReviews is how many reviews a category needs before "Make waits
// longer" is offered.
const SuggestMinReviews = suggestMinRev

// DefaultRegretDays is the default regret-check delay.
const DefaultRegretDays = regretDefault

// RegretDays are the allowed regret-check delays.
var RegretDays = []int{7, 30, 90}

// Tier is one price tier: prices at or above MinMinor (in the rules
// currency) wait WaitHours.
type Tier struct {
	MinMinor  int64
	WaitHours int
}

// DefaultTiers returns the default tiers for a currency with exponent exp
// (minor units per major unit = 10^exp): under 1,000 → 24 hours; 1,000 to
// 9,999 → 72 hours; 10,000 to 49,999 → 7 days; 50,000 and above → 30 days
// (amounts in major units of the rules currency).
func DefaultTiers(exp int) []Tier {
	unit := int64(1)
	for i := 0; i < exp; i++ {
		unit *= 10
	}
	return []Tier{
		{MinMinor: 0, WaitHours: 24},
		{MinMinor: 1000 * unit, WaitHours: 72},
		{MinMinor: 10000 * unit, WaitHours: 7 * hoursPerDay},
		{MinMinor: 50000 * unit, WaitHours: 30 * hoursPerDay},
	}
}

// Tier validation errors (stable reasons for API detail codes).
var (
	ErrTiersEmpty     = errors.New("tiers_empty")
	ErrTiersStart     = errors.New("tiers_must_start_at_zero")
	ErrTiersOrder     = errors.New("tiers_not_ascending")
	ErrTiersWait      = errors.New("tier_wait_out_of_range")
	ErrTiersTooMany   = errors.New("tiers_too_many")
	ErrTiersShortened = errors.New("tiers_wait_decreases")
)

// MaxTiers bounds the number of tiers.
const MaxTiers = 8

// ValidateTiers checks that tiers start at zero, have strictly ascending
// minimums, waits within 1 hour to 1 year, and never wait less for a higher
// price.
func ValidateTiers(t []Tier) error {
	switch {
	case len(t) == 0:
		return ErrTiersEmpty
	case len(t) > MaxTiers:
		return ErrTiersTooMany
	case t[0].MinMinor != 0:
		return ErrTiersStart
	}
	for i, x := range t {
		if x.WaitHours < minWaitHours || x.WaitHours > maxWaitHours {
			return ErrTiersWait
		}
		if i > 0 && x.MinMinor <= t[i-1].MinMinor {
			return ErrTiersOrder
		}
		if i > 0 && x.WaitHours < t[i-1].WaitHours {
			return ErrTiersShortened
		}
	}
	return nil
}

// Basis explains how a rule wait was chosen.
type Basis struct {
	TierIndex      int   // index of the tier that matched
	TierMinMinor   int64 // its minimum (rules currency)
	TierWaitHours  int
	OverrideHours  int  // category minimum (0 = none)
	OverrideRaised bool // the category minimum is longer than the tier
}

// RuleWait returns the wait for a price already expressed in the rules
// currency: the highest tier whose minimum the price reaches, raised to the
// category minimum when that is longer (overrideHours 0 = no override).
// tiers must be valid (ValidateTiers).
func RuleWait(price int64, tiers []Tier, overrideHours int) (int, Basis) {
	idx := 0
	for i, x := range tiers {
		if price >= x.MinMinor {
			idx = i
		}
	}
	b := Basis{TierIndex: idx, TierMinMinor: tiers[idx].MinMinor, TierWaitHours: tiers[idx].WaitHours, OverrideHours: overrideHours}
	h := tiers[idx].WaitHours
	if overrideHours > h {
		h, b.OverrideRaised = overrideHours, true
	}
	return h, b
}

// Wait sources.
const (
	SourceRule    = "rule"              // the rule wait as is
	SourceLonger  = "longer_than_rule"  // the person lengthened it
	SourceShorter = "shorter_than_rule" // the person shortened it (confirmed)
	SourceNoRate  = "chosen_no_rate"    // no exchange rate: the person chose
)

// Wait choice errors.
var (
	ErrWaitRange        = errors.New("wait_out_of_range")
	ErrWaitRequired     = errors.New("wait_required_no_rate")
	ErrShorterUnconfirm = errors.New("shorter_wait_needs_confirmation")
)

// ChooseWait resolves the wait for a new item. rule is the rule wait (nil
// when no exchange rate exists); chosen is the person's choice (0 = take
// the rule). Shortening below the rule needs confirmShorter; without a rule
// the person must choose.
func ChooseWait(rule *int, chosen int, confirmShorter bool) (hours int, source string, err error) {
	if chosen != 0 && (chosen < minWaitHours || chosen > maxWaitHours) {
		return 0, "", ErrWaitRange
	}
	if rule == nil {
		if chosen == 0 {
			return 0, "", ErrWaitRequired
		}
		return chosen, SourceNoRate, nil
	}
	switch {
	case chosen == 0 || chosen == *rule:
		return *rule, SourceRule, nil
	case chosen > *rule:
		return chosen, SourceLonger, nil
	case !confirmShorter:
		return 0, "", ErrShorterUnconfirm
	default:
		return chosen, SourceShorter, nil
	}
}

// ChangeWait checks a new end time for an item that is waiting (or ready to
// decide, when it waits longer). Lengthening is always allowed; ending
// before the rule's end (addedAt + rule hours) needs confirmShorter. A new
// end must be in the future and at most a year after now.
func ChangeWait(now, addedAt time.Time, rule *int, newEnd time.Time, confirmShorter bool) error {
	if !newEnd.After(now) || newEnd.After(now.Add(maxWaitHours*time.Hour)) {
		return ErrWaitRange
	}
	if rule != nil && newEnd.Before(addedAt.Add(time.Duration(*rule)*time.Hour)) && !confirmShorter {
		return ErrShorterUnconfirm
	}
	return nil
}

// Effective returns the status the person sees: a waiting item whose wait
// has ended is ready to decide (the scheduler stores the change and sends
// the reminder; reads never depend on its timing).
func Effective(status string, waitEndsAt, now time.Time) string {
	if status == StatusWaiting && !now.Before(waitEndsAt) {
		return StatusReady
	}
	return status
}

// ErrTransition is a state-machine refusal.
type ErrTransition struct{ From, Action string }

func (e *ErrTransition) Error() string { return "cannot " + e.Action + " an item that is " + e.From }

// allowed lists the effective statuses each action accepts.
var allowed = map[string][]string{
	ActionEdit:   {StatusWaiting, StatusReady},
	ActionWait:   {StatusWaiting, StatusReady},
	ActionBuy:    {StatusWaiting, StatusReady},
	ActionSkip:   {StatusReady},
	ActionReopen: {StatusSkipped},
	ActionRemove: {StatusWaiting, StatusReady},
	ActionLink:   {StatusBought, StatusReviewed},
	ActionReview: {StatusBought},
	ActionBuddy:  {StatusWaiting, StatusReady},
	ActionPlan:   {StatusSkipped},
	ActionTrack:  {StatusBought, StatusReviewed},
	ActionRegret: {StatusBought},
	ActionNotify: {StatusWaiting},
	ActionShare:  {StatusWaiting, StatusReady, StatusBought, StatusSkipped, StatusReviewed},
}

// Check reports whether action is allowed from the effective status.
func Check(effective, action string) error {
	for _, s := range allowed[action] {
		if s == effective {
			return nil
		}
	}
	return &ErrTransition{From: effective, Action: action}
}

// Next returns the stored status after an allowed action from the
// effective status.
func Next(effective, action string) string {
	switch action {
	case ActionBuy:
		return StatusBought
	case ActionSkip:
		return StatusSkipped
	case ActionReopen:
		return StatusReady
	case ActionRemove:
		return StatusRemoved
	case ActionReview:
		return StatusReviewed
	case ActionWait:
		return StatusWaiting
	}
	return effective
}

// IsImpulse reports whether buying from this effective status is an
// impulse purchase ("buy now anyway" before the wait ended).
func IsImpulse(effective string) bool { return effective == StatusWaiting }

// Decisions the owner can share with the buddy (spec §4.6).
const (
	DecisionWaiting = "waiting"
	DecisionBought  = "bought"
	DecisionSkipped = "skipped"
)

// SharedDecision is what a buddy sees of the decision when the owner shares
// it: waiting (still waiting or ready to decide), bought (bought or
// reviewed) or skipped; "" for a removed item. It mirrors
// montra.wishlist_shared_decision, the buddy's only path to it.
func SharedDecision(status string) string {
	switch status {
	case StatusWaiting, StatusReady:
		return DecisionWaiting
	case StatusBought, StatusReviewed:
		return DecisionBought
	case StatusSkipped:
		return DecisionSkipped
	}
	return ""
}

// IsOpen reports whether an item counts toward the open-items cap.
func IsOpen(status string) bool { return status == StatusWaiting || status == StatusReady }

// KeptItem is a skipped item's Kept amount.
type KeptItem struct {
	Currency  string
	Minor     int64
	DecidedAt time.Time
}

// KeptTotals is Kept for one currency.
type KeptTotals struct {
	Currency string
	Month    int64
	Year     int64
	AllTime  int64
	Count    int
}

// Kept sums skipped items per currency for the local month and year that
// contain now (loc) and all time. Currencies are never added together;
// the result is sorted by currency.
func Kept(items []KeptItem, now time.Time, loc *time.Location) []KeptTotals {
	if loc == nil {
		loc = time.UTC
	}
	n := now.In(loc)
	by := map[string]*KeptTotals{}
	for _, it := range items {
		t := by[it.Currency]
		if t == nil {
			t = &KeptTotals{Currency: it.Currency}
			by[it.Currency] = t
		}
		d := it.DecidedAt.In(loc)
		t.AllTime += it.Minor
		t.Count++
		if d.Year() == n.Year() {
			t.Year += it.Minor
			if d.Month() == n.Month() {
				t.Month += it.Minor
			}
		}
	}
	out := make([]KeptTotals, 0, len(by))
	for _, t := range by {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

// MatchItem is a bought item for purchase matching.
type MatchItem struct {
	Currency     string
	PriceMinor   int64 // price at the decision
	CategoryID   string
	ParentID     string // the category's parent, when it has one
	MerchantName string
	LinkURL      string
	BoughtOn     time.Time // local date of buying
}

// MatchTx is a candidate transaction.
type MatchTx struct {
	Currency       string
	AmountMinor    int64
	CategoryID     string
	CategoryParent string
	MerchantName   string
	Description    string
	LocalDate      time.Time
}

// Match reasons.
const (
	ReasonAmount   = "amount_within_10_percent"
	ReasonCategory = "same_category"
	ReasonMerchant = "merchant_matches"
	ReasonDate     = "within_14_days"
)

// Match reports whether tx can be the item's purchase: same currency, an
// amount within ±10 % of the price (exact integer arithmetic), a matching
// category (or parent) or merchant, and a date from the day of buying
// through 14 days later. Reasons explain the match.
func Match(it MatchItem, tx MatchTx) (bool, []string) {
	if tx.Currency != it.Currency || it.PriceMinor <= 0 || tx.AmountMinor <= 0 {
		return false, nil
	}
	diff := tx.AmountMinor - it.PriceMinor
	if diff < 0 {
		diff = -diff
	}
	if diff*matchPercent > it.PriceMinor {
		return false, nil
	}
	start := dateOnly(it.BoughtOn)
	d := dateOnly(tx.LocalDate)
	if d.Before(start) || d.After(start.AddDate(0, 0, matchDays)) {
		return false, nil
	}
	reasons := []string{ReasonAmount}
	cat := it.CategoryID != "" && (tx.CategoryID == it.CategoryID || (tx.CategoryParent != "" && tx.CategoryParent == it.CategoryID) ||
		(it.ParentID != "" && tx.CategoryID == it.ParentID))
	if cat {
		reasons = append(reasons, ReasonCategory)
	}
	merch := merchantMatches(it, tx)
	if merch {
		reasons = append(reasons, ReasonMerchant)
	}
	if !cat && !merch {
		return false, nil
	}
	return true, append(reasons, ReasonDate)
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// norm keeps letters and digits, lower-cased.
func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// LinkLabel returns the shop name a link points to, from its host only
// (never fetched): "https://www.amazon.in/x" → "amazon". Hosts whose label
// is shorter than 3 characters give "".
func LinkLabel(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	parts := strings.Split(strings.ToLower(u.Hostname()), ".")
	for len(parts) > 0 && (parts[0] == "www" || parts[0] == "m" || parts[0] == "shop" || parts[0] == "store") {
		parts = parts[1:]
	}
	// The label before the public suffix: the first remaining label works
	// for the common "brand.tld" and "brand.co.in" shapes.
	if len(parts) < 2 {
		return ""
	}
	label := norm(parts[0])
	if len(label) < 3 {
		return ""
	}
	return label
}

func merchantMatches(it MatchItem, tx MatchTx) bool {
	hay := norm(tx.MerchantName) + " " + norm(tx.Description)
	if n := norm(it.MerchantName); len(n) >= 3 && strings.Contains(hay, n) {
		return true
	}
	if l := LinkLabel(it.LinkURL); l != "" && strings.Contains(hay, l) {
		return true
	}
	return false
}

// Review answers.
const (
	AnswerWorthIt = "worth_it"
	AnswerMeh     = "meh"
	AnswerRegret  = "regret"
)

// CategoryReviews counts regret-check answers in one category.
type CategoryReviews struct {
	WorthIt, Meh, Regret int
}

// Total is the number of reviews.
func (c CategoryReviews) Total() int { return c.WorthIt + c.Meh + c.Regret }

// RegretRateBP is the share of Regret answers in basis points (0 when
// there are no reviews), rounded half up.
func (c CategoryReviews) RegretRateBP() int64 {
	n := int64(c.Total())
	if n == 0 {
		return 0
	}
	return (int64(c.Regret)*10000*2 + n) / (2 * n)
}

// ShowHistory reports whether the decision screen shows the category's
// regret history (3 or more reviews).
func (c CategoryReviews) ShowHistory() bool { return c.Total() >= historyMinRev }

// SuggestLongerWait returns the minimum wait offered by "Make waits longer
// for {category}" once the category has 5 or more reviews: 14 days when
// there is no override, otherwise double the current override, capped at
// 90 days. ok is false when there are too few reviews or the current
// override is already at the cap. Montra never applies it on its own.
func SuggestLongerWait(c CategoryReviews, currentOverrideHours int) (hours int, ok bool) {
	if c.Total() < suggestMinRev {
		return 0, false
	}
	h := suggestBase
	if currentOverrideHours > 0 {
		h = currentOverrideHours * 2
	}
	if h > suggestCap {
		h = suggestCap
	}
	if h <= currentOverrideHours {
		return 0, false
	}
	return h, true
}

// RegretDue returns the local date of the regret check for an item bought
// on boughtOn (a local date) with a delay of days.
func RegretDue(boughtOn time.Time, days int) time.Time {
	return dateOnly(boughtOn).AddDate(0, 0, days)
}

// ValidRegretDays reports whether days is 7, 30 or 90.
func ValidRegretDays(days int) bool {
	for _, d := range RegretDays {
		if d == days {
			return true
		}
	}
	return false
}

// PriceDropped reports whether the price at the decision is below the price
// when the item was added.
func PriceDropped(added, decided int64) bool { return decided > 0 && decided < added }
