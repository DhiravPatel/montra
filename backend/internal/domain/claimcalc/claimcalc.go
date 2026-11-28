// Package claimcalc holds the deterministic rules of Reimbursement Claims
// (docs/WAVE3_FEATURES.md §4, ADR-060): the claim states, an item's claim
// amount with a disclosed exchange rate, approved-amount limits, how much
// of a payment applies to a claim (and when the extra is other income),
// the outstanding amount, how payments are shared between items, and when
// the waiting reminder is due. Money is exact integer minor units; every
// conversion rounds half away from zero. It has no I/O.
package claimcalc

import (
	"errors"
	"math/big"
	"time"

	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/money"
)

// Claim statuses.
const (
	StatusDraft     = "draft"
	StatusSubmitted = "submitted"
	StatusApproved  = "approved"
	StatusPaid      = "paid"
	StatusClosed    = "closed"
	StatusCancelled = "cancelled"
)

// Statuses lists every status in lifecycle order.
func Statuses() []string {
	return []string{StatusDraft, StatusSubmitted, StatusApproved, StatusPaid, StatusClosed, StatusCancelled}
}

// Item decisions and where a rejected item goes.
const (
	DecisionPending  = "pending"
	DecisionApproved = "approved"
	DecisionRejected = "rejected"

	RejectedNotClaimed = "not_claimed" // back among the payer's reimbursable expenses
	RejectedWrittenOff = "written_off" // given up: it stays personal spending
)

// ReminderAfterDays is when "A claim has been waiting for {n} days" is sent.
const ReminderAfterDays = 30

// Errors.
var (
	ErrTransition       = errors.New("claimcalc: this status change is not allowed")
	ErrRateRequired     = errors.New("claimcalc: an expense in another currency needs an exchange rate")
	ErrRateNotAllowed   = errors.New("claimcalc: an expense in the claim currency takes no exchange rate")
	ErrRate             = errors.New("claimcalc: the exchange rate is not a positive decimal")
	ErrNotClaimable     = errors.New("claimcalc: nothing of this expense can be claimed")
	ErrApprovedTooHigh  = errors.New("claimcalc: the approved amount is more than the item's claim amount")
	ErrApprovedNotZero  = errors.New("claimcalc: an approved item needs an amount above zero")
	ErrNothingOwed      = errors.New("claimcalc: nothing is owed on this claim")
	ErrOverpaid         = errors.New("claimcalc: the payment is more than what is still owed")
	ErrPaidAboveApprove = errors.New("claimcalc: the paid total is more than the approved total")
	ErrNegative         = errors.New("claimcalc: amounts cannot be negative")
)

// Open reports whether a claim is open: it still holds its expenses for
// the payer and counts toward the fair-use cap (draft, submitted, approved).
func Open(status string) bool {
	return status == StatusDraft || status == StatusSubmitted || status == StatusApproved
}

// Live reports whether a claim's items still hold their expenses: any
// status except cancelled (a paid or closed claim keeps its expenses, which
// were paid back).
func Live(status string) bool { return status != StatusCancelled }

var transitions = map[string][]string{
	StatusDraft:     {StatusSubmitted, StatusCancelled},
	StatusSubmitted: {StatusApproved, StatusCancelled},
	// approved → closed (approved total of zero, or closed short), paid
	// (payments reach the approved total) or cancelled (no payments).
	StatusApproved: {StatusPaid, StatusClosed, StatusCancelled},
	// paid → approved when a payment is removed.
	StatusPaid: {StatusApproved, StatusClosed},
}

// CanTransition reports whether a claim may move from one status to another.
func CanTransition(from, to string) bool {
	for _, t := range transitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

// Claimable is what can still be claimed of an expense: its amount less
// the refunds and reimbursements already linked to it.
func Claimable(amountMinor, refundedMinor int64) (int64, error) {
	if amountMinor < 0 || refundedMinor < 0 {
		return 0, ErrNegative
	}
	if amountMinor-refundedMinor <= 0 {
		return 0, ErrNotClaimable
	}
	return amountMinor - refundedMinor, nil
}

// Conversion is an item's claim amount and the rate it was converted at.
type Conversion struct {
	ClaimMinor int64
	Rate       string // normalized decimal; "" when the currencies are the same
	// RoundingDelta is the exact (unrounded − rounded) amount in claim
	// minor units, shown with the calculation.
	RoundingDelta string
}

// ItemAmount converts what is claimable of an expense into the claim
// currency. In the claim currency it is unchanged and takes no rate; in
// another currency the person's rate (claim-currency units per one unit of
// the expense currency) converts it, rounded half away from zero.
func ItemAmount(expenseMinor int64, expenseCur, claimCur, rate string) (Conversion, error) {
	if expenseMinor <= 0 {
		return Conversion{}, ErrNotClaimable
	}
	if expenseCur == claimCur {
		if rate != "" {
			return Conversion{}, ErrRateNotAllowed
		}
		return Conversion{ClaimMinor: expenseMinor, RoundingDelta: "0"}, nil
	}
	if rate == "" {
		return Conversion{}, ErrRateRequired
	}
	r, err := money.ParseRate(rate)
	if err != nil {
		return Conversion{}, ErrRate
	}
	c, err := money.Convert(expenseMinor, expenseCur, claimCur, r)
	if err != nil {
		return Conversion{}, err
	}
	if c.ToMinor <= 0 {
		return Conversion{}, ErrNotClaimable
	}
	return Conversion{ClaimMinor: c.ToMinor, Rate: money.FormatRate(r), RoundingDelta: c.RoundingDelta}, nil
}

// Item is one expense in a claim.
type Item struct {
	ExpenseMinor    int64  // what could be claimed, in the expense currency
	ExpenseCurrency string // the expense's currency
	ClaimCurrency   string
	Rate            string // "" when the currencies are the same
	ClaimMinor      int64  // the item's amount in the claim currency
	Decision        string // pending, approved or rejected
	ApprovedMinor   int64  // approved items only
}

// CheckApproved validates the amount approved for an item: above zero and
// at most the item's claim amount (a rejection has no amount).
func CheckApproved(claimMinor, approvedMinor int64) error {
	switch {
	case approvedMinor <= 0:
		return ErrApprovedNotZero
	case approvedMinor > claimMinor:
		return ErrApprovedTooHigh
	}
	return nil
}

// Totals are a claim's figures in its currency.
type Totals struct {
	Claimed     int64 // every item, as submitted (rejected ones included)
	Approved    int64 // approved items only: rejected items never count
	Rejected    int64 // claim amounts of rejected items
	Paid        int64 // payments applied to the claim
	OtherIncome int64 // extra above what was owed, marked as other income
	Outstanding int64 // approved − paid while the claim waits for money; 0 once closed or cancelled
	WrittenOff  int64 // what was still owed when the claim was closed short
	// AwaitingApproval is the claimed total of a submitted claim (owed by
	// the payer if approved in full); 0 otherwise.
	AwaitingApproval int64
}

// Payment is money received for a claim.
type Payment struct {
	AmountMinor      int64 // applied to the claim
	OtherIncomeMinor int64 // marked as other income
}

// Sums are a claim's raw sums in its currency: every item's claim amount,
// approved amounts of approved items, claim amounts of rejected items, the
// payments applied and marked as other income, and what was written off.
type Sums struct {
	Claimed, Approved, Rejected, Paid, OtherIncome, WrittenOff int64
}

// FromSums returns the claim's totals: outstanding = approved − paid,
// exactly, for an approved or paid claim (never below zero, and paid never
// above approved); a submitted claim's claimed total awaits approval.
func FromSums(status string, s Sums) (Totals, error) {
	if s.Claimed < 0 || s.Approved < 0 || s.Rejected < 0 || s.Paid < 0 || s.OtherIncome < 0 || s.WrittenOff < 0 {
		return Totals{}, ErrNegative
	}
	t := Totals{Claimed: s.Claimed, Approved: s.Approved, Rejected: s.Rejected, Paid: s.Paid, OtherIncome: s.OtherIncome, WrittenOff: s.WrittenOff}
	switch status {
	case StatusApproved, StatusPaid:
		if s.Paid > s.Approved {
			return Totals{}, ErrPaidAboveApprove
		}
		t.Outstanding = s.Approved - s.Paid
	case StatusSubmitted:
		t.AwaitingApproval = s.Claimed
	}
	return t, nil
}

// Compute sums a claim's items and payments and returns its totals
// (FromSums): rejected items never count toward approved or outstanding.
func Compute(status string, items []Item, payments []Payment, writtenOff int64) (Totals, error) {
	var s Sums
	var err error
	for _, it := range items {
		if s.Claimed, err = money.Add(s.Claimed, it.ClaimMinor); err != nil {
			return Totals{}, err
		}
		switch it.Decision {
		case DecisionApproved:
			if s.Approved, err = money.Add(s.Approved, it.ApprovedMinor); err != nil {
				return Totals{}, err
			}
		case DecisionRejected:
			if s.Rejected, err = money.Add(s.Rejected, it.ClaimMinor); err != nil {
				return Totals{}, err
			}
		}
	}
	for _, p := range payments {
		if p.AmountMinor < 0 || p.OtherIncomeMinor < 0 {
			return Totals{}, ErrNegative
		}
		if s.Paid, err = money.Add(s.Paid, p.AmountMinor); err != nil {
			return Totals{}, err
		}
		if s.OtherIncome, err = money.Add(s.OtherIncome, p.OtherIncomeMinor); err != nil {
			return Totals{}, err
		}
	}
	s.WrittenOff = writtenOff
	return FromSums(status, s)
}

// ApplyPayment decides how much of an amount received applies to a claim
// with outstanding still owed: all of it when it is at most what is owed;
// above that, what is owed applies and the extra is other income when the
// person marked it so, otherwise the payment is refused (claim_overpaid).
func ApplyPayment(outstanding, amount int64, extraAsOtherIncome bool) (applied, otherIncome int64, err error) {
	switch {
	case amount <= 0 || outstanding < 0:
		return 0, 0, ErrNegative
	case outstanding == 0:
		return 0, 0, ErrNothingOwed
	case amount <= outstanding:
		return amount, 0, nil
	case !extraAsOtherIncome:
		return 0, 0, ErrOverpaid
	}
	return outstanding, amount - outstanding, nil
}

// Allocate shares paid between items in proportion to their approved
// amounts (largest remainder; ties go to the earlier item), never above an
// item's approved amount. When paid equals the approved total every item
// gets exactly its approved amount, and the shares always add up to paid.
func Allocate(paid int64, approved []int64) ([]int64, error) {
	out := make([]int64, len(approved))
	var total int64
	for _, a := range approved {
		if a < 0 {
			return nil, ErrNegative
		}
		var err error
		if total, err = money.Add(total, a); err != nil {
			return nil, err
		}
	}
	switch {
	case paid < 0:
		return nil, ErrNegative
	case paid > total:
		return nil, ErrPaidAboveApprove
	case paid == 0:
		return out, nil
	case paid == total:
		copy(out, approved)
		return out, nil
	}
	type frac struct {
		i   int
		rem *big.Int
	}
	P, T := big.NewInt(paid), big.NewInt(total)
	var given int64
	rems := make([]frac, 0, len(approved))
	for i, a := range approved {
		q, r := new(big.Int).QuoRem(new(big.Int).Mul(P, big.NewInt(a)), T, new(big.Int))
		out[i] = q.Int64()
		given += out[i]
		rems = append(rems, frac{i, r})
	}
	// Largest remainder first; equal remainders keep item order.
	for left := paid - given; left > 0; left-- {
		best := -1
		for k, f := range rems {
			if out[f.i] >= approved[f.i] {
				continue
			}
			if best < 0 || f.rem.Cmp(rems[best].rem) > 0 {
				best = k
			}
		}
		if best < 0 {
			return nil, ErrPaidAboveApprove
		}
		out[rems[best].i]++
		rems[best].rem = big.NewInt(-1) // each item takes at most one extra unit
	}
	return out, nil
}

// Back converts part of an item's claim amount into the expense currency:
// the whole expense when all of its claim amount came back, the same
// amount in the claim currency, otherwise the inverse of the item's rate,
// rounded half away from zero and never more than the expense.
func Back(it Item, claimMinor int64) (int64, error) {
	switch {
	case claimMinor < 0:
		return 0, ErrNegative
	case claimMinor == 0:
		return 0, nil
	case claimMinor >= it.ClaimMinor:
		return it.ExpenseMinor, nil
	case it.ExpenseCurrency == it.ClaimCurrency || it.Rate == "":
		return min(claimMinor, it.ExpenseMinor), nil
	}
	r, err := money.ParseRate(it.Rate)
	if err != nil {
		return 0, ErrRate
	}
	c, err := money.Convert(claimMinor, it.ClaimCurrency, it.ExpenseCurrency, new(big.Rat).Inv(r))
	if err != nil {
		return 0, err
	}
	return min(c.ToMinor, it.ExpenseMinor), nil
}

// Reimbursed shares the paid total between a claim's approved items and
// returns, per item, the reimbursed amount in the claim currency and in
// the expense currency (what leaves spending in the net-of-reimbursements
// view). Rejected and pending items get nothing.
func Reimbursed(items []Item, paid int64) (claimMinor, expenseMinor []int64, err error) {
	approved := make([]int64, len(items))
	for i, it := range items {
		if it.Decision == DecisionApproved {
			approved[i] = it.ApprovedMinor
		}
	}
	shares, err := Allocate(paid, approved)
	if err != nil {
		return nil, nil, err
	}
	expenseMinor = make([]int64, len(items))
	for i, it := range items {
		if expenseMinor[i], err = Back(it, shares[i]); err != nil {
			return nil, nil, err
		}
	}
	return shares, expenseMinor, nil
}

// Day is the calendar date of t (time of day dropped, UTC).
func Day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// WaitingDays is the number of calendar days since submission.
func WaitingDays(submittedOn, today time.Time) int {
	d := int(Day(today).Sub(Day(submittedOn)).Hours() / 24)
	if d < 0 {
		return 0
	}
	return d
}

// ReminderDue reports whether "A claim has been waiting for {n} days" is
// due: the claim is submitted, or approved and not fully paid, at least 30
// days after submission, and the person keeps the reminder on. The caller
// sends it once per submission (a durable sent-marker).
func ReminderDue(status string, submittedOn time.Time, today time.Time, enabled bool) bool {
	if !enabled || (status != StatusSubmitted && status != StatusApproved) {
		return false
	}
	return WaitingDays(submittedOn, today) >= ReminderAfterDays
}

// ValidCurrency reports whether a claim may use the currency.
func ValidCurrency(code string) bool { return currency.Selectable(code) }
