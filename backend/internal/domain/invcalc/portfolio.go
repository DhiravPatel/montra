package invcalc

import (
	"errors"
	"math/big"
	"sort"
	"time"
)

// Flow kinds. invest, sip and fee are money put in; redeem and payout are
// money back.
const (
	FlowInvest = "invest"
	FlowSIP    = "sip"
	FlowRedeem = "redeem"
	FlowPayout = "payout"
	FlowFee    = "fee"
)

// FlowKinds lists the kinds in display order.
var FlowKinds = []string{FlowInvest, FlowSIP, FlowRedeem, FlowPayout, FlowFee}

// ValidFlowKind reports whether k is a flow kind.
func ValidFlowKind(k string) bool {
	for _, x := range FlowKinds {
		if x == k {
			return true
		}
	}
	return false
}

// MoneyIn reports whether a flow kind is money put in (an outflow for the
// person, negative in XIRR).
func MoneyIn(kind string) bool { return kind == FlowInvest || kind == FlowSIP || kind == FlowFee }

// Signed is a flow's amount from the investor's side (XIRR sign).
func Signed(kind string, amount int64) int64 {
	if MoneyIn(kind) {
		return -amount
	}
	return amount
}

// Totals are a holding's cash-flow totals.
type Totals struct {
	PutIn    int64 // invest + sip + fee
	TakenOut int64 // redeem + payout
}

// NetInvested is money put in minus money taken out.
func (t Totals) NetInvested() int64 { return t.PutIn - t.TakenOut }

// Gain is the current value minus the net invested amount.
func (t Totals) Gain(value int64) int64 { return value - t.NetInvested() }

// Sum adds up flows by kind.
func Sum(kinds []string, amounts []int64) Totals {
	var t Totals
	for i, k := range kinds {
		if MoneyIn(k) {
			t.PutIn += amounts[i]
		} else {
			t.TakenOut += amounts[i]
		}
	}
	return t
}

// Share is one slice of an allocation.
type Share struct {
	Key   string
	Value int64
	BP    int64 // share in basis points; the shares of one allocation add up to exactly 10000
}

// Allocate splits values into shares that add up to exactly 10000 basis
// points (largest remainder; ties by key). Zero and negative values get
// 0 and are left out of the base. Sorted by value, largest first.
func Allocate(values map[string]int64) []Share {
	out := make([]Share, 0, len(values))
	var total int64
	for k, v := range values {
		out = append(out, Share{Key: k, Value: v})
		if v > 0 {
			total += v
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Value != out[j].Value {
			return out[i].Value > out[j].Value
		}
		return out[i].Key < out[j].Key
	})
	if total <= 0 {
		return out
	}
	type rem struct {
		i int
		r int64
	}
	var given int64
	rems := []rem{}
	for i := range out {
		if out[i].Value <= 0 {
			continue
		}
		num := mulDiv(out[i].Value, 10000, total)
		out[i].BP = num.q
		given += num.q
		rems = append(rems, rem{i, num.r})
	}
	sort.SliceStable(rems, func(a, b int) bool {
		if rems[a].r != rems[b].r {
			return rems[a].r > rems[b].r
		}
		return out[rems[a].i].Key < out[rems[b].i].Key
	})
	for k := 0; given < 10000 && k < len(rems); k++ {
		out[rems[k].i].BP++
		given++
	}
	return out
}

type qr struct{ q, r int64 }

// mulDiv is a × b ÷ c with its remainder (exact, no overflow).
func mulDiv(a, b, c int64) qr {
	q, r := new(big.Int).QuoRem(new(big.Int).Mul(big.NewInt(a), big.NewInt(b)), big.NewInt(c), new(big.Int))
	return qr{q.Int64(), r.Int64()}
}

// SIPDueDates lists the monthly due dates of a schedule on day (1–28)
// from start (the first due date is the first one on or after start) up
// to through and, when set, end, inclusive.
func SIPDueDates(start time.Time, end *time.Time, day int, through time.Time) []time.Time {
	if day < 1 || day > 28 {
		return nil
	}
	start, through = Day(start), Day(through)
	d := time.Date(start.Year(), start.Month(), day, 0, 0, 0, 0, time.UTC)
	if d.Before(start) {
		d = d.AddDate(0, 1, 0)
	}
	var out []time.Time
	for !d.After(through) && (end == nil || !d.After(Day(*end))) && len(out) < 1200 {
		out = append(out, d)
		d = d.AddDate(0, 1, 0)
	}
	return out
}

// NetWorth is one day's net worth in one currency. Total is always the
// sum of its parts.
type NetWorth struct {
	AccountsAssets      int64 // asset accounts' ledger balances (negative when overdrawn)
	AccountsLiabilities int64 // owed on cards and loans (negative when in credit)
	Holdings            int64 // holdings not already counted in an account
	OwedToMe            int64 // Lend & Borrow, recorded
	IOwe                int64 // Lend & Borrow, recorded
	ClaimsReceivable    int64 // outstanding reimbursement claims, recorded
}

// ErrNegativePart is returned when a recorded or holdings part is negative.
var ErrNegativePart = errors.New("invcalc: negative net-worth part")

// Total is assets − liabilities + holdings + owed to me − I owe + claims.
func (n NetWorth) Total() (int64, error) {
	if n.Holdings < 0 || n.OwedToMe < 0 || n.IOwe < 0 || n.ClaimsReceivable < 0 {
		return 0, ErrNegativePart
	}
	return n.AccountsAssets - n.AccountsLiabilities + n.Holdings + n.OwedToMe - n.IOwe + n.ClaimsReceivable, nil
}
