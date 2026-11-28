// Package cashflow is the pure engine behind the Cash-flow Forecast and
// Safe to Spend (docs/WAVE4_FEATURES.md §1, docs/FEATURES.md §3.49,
// ADR-069): given today's balance of each account, the dated items already
// scheduled or planned, each account's buffer and a horizon, it returns the
// projected balance of every account for every day, the lowest point, the
// low days, and the safe-to-spend figure with every item it counted.
//
// It is deterministic (R1): the same input gives the same output, nothing
// is predicted and nothing reads the clock (the caller passes Today). Every
// amount is an integer in minor units; currencies and accounts are never
// added together (R3). Arithmetic that would leave the int64 range returns
// money.ErrOverflow instead of wrapping. The package imports no platform,
// store or feature package.
//
// The invariants the tests prove:
//
//   - the balance of an account on day d = its opening balance + every
//     counted effect on that account dated on or before d, to the minor unit;
//   - every input item ends up exactly once in Counted or in Excluded, and
//     a key seen twice is counted once;
//   - switching an item off changes only the days from its date on;
//   - a transfer moves the same amount between two lines on the same day.
package cashflow

import (
	"errors"
	"sort"
	"time"

	"montra/backend/internal/domain/money"
)

// Directions of an item.
const (
	In       = "in"       // money arrives in Account
	Out      = "out"      // money leaves Account
	Transfer = "transfer" // money leaves Account and arrives in ToAccount the same day
)

// Reasons an item is not counted.
const (
	ReasonAmountUnknown    = "amount_unknown"    // R2: no amount and no history to estimate from
	ReasonNoAccount        = "no_account"        // the item names no account and no default applies
	ReasonAccountInactive  = "account_inactive"  // its account is archived, closed or not part of the forecast
	ReasonCurrencyMismatch = "currency_mismatch" // its currency is not its account's (currencies are never added)
	ReasonInvalid          = "invalid"           // not a positive amount or an unknown direction
	ReasonAfterHorizon     = "after_horizon"     // dated after the last forecast day
	ReasonDuplicate        = "duplicate"         // its key was already counted (counted once)
	ReasonSwitchedOff      = "switched_off"      // R6: switched off in a what-if
	ReasonSameAccount      = "same_account"      // a transfer from an account to itself moves nothing
)

// MaxHorizonDays bounds the horizon (the product offers 30, 60 and 90).
const MaxHorizonDays = 366

// Errors returned by Project (money.ErrOverflow for range errors).
var (
	ErrHorizon          = errors.New("cashflow: horizon must be between 1 and 366 days")
	ErrDuplicateAccount = errors.New("cashflow: an account is listed twice")
	ErrBuffer           = errors.New("cashflow: a buffer cannot be negative")
)

// Account is one forecast line.
type Account struct {
	ID       string
	Currency string
	// Opening is today's balance before anything scheduled: the tracked
	// ledger balance (a liability is negative while money is owed).
	Opening int64
	// Buffer is the balance the person does not want to go below (R4).
	// Liabilities have none: it is ignored for them.
	Buffer    int64
	Liability bool
	// Spending marks an account that counts towards safe to spend (R5).
	// A liability never does.
	Spending bool
}

// Item is one dated, scheduled or planned movement.
type Item struct {
	// Key is the item's stable identity (source kind, record and
	// occurrence). An item whose key was already seen is not counted
	// again; an empty key is never a duplicate.
	Key string
	// Date is the item's own day. A date before Today is overdue and counts
	// today.
	Date      time.Time
	Direction string
	// Account receives (In) or pays (Out, Transfer); ToAccount receives a
	// Transfer.
	Account   string
	ToAccount string
	Amount    int64
	// Known is false when the amount is unknown (R2): the item is excluded.
	Known    bool
	Currency string
	// Off switches the item off (R6, what-if).
	Off bool
}

// Input is everything a forecast is computed from.
type Input struct {
	// Today is the person's local day. The series runs from Today to
	// Today + Horizon days, both included.
	Today    time.Time
	Horizon  int
	Accounts []Account
	Items    []Item
}

// Effect is a counted item's change to one account's balance.
type Effect struct {
	Account string
	Delta   int64
}

// Counted is an item that is part of the forecast.
type Counted struct {
	Index int // position in Input.Items
	Key   string
	// Date is the day it counts on: its own date, or Today when overdue.
	Date    time.Time
	Overdue bool
	// Effects has one entry (In, Out) or two (Transfer: paying account
	// first).
	Effects []Effect
}

// Excluded is an item left out, with the reason.
type Excluded struct {
	Index  int
	Key    string
	Reason string
}

// DayPoint is one day of a series.
type DayPoint struct {
	Date    time.Time
	Balance int64 // at the end of the day
	Change  int64 // the day's counted items
	Low     bool  // under the buffer (never for liabilities or currency totals)
}

// Stretch is a run of consecutive low days of one account.
type Stretch struct {
	From, To time.Time
	Days     int
	Lowest   int64
	LowestOn time.Time
}

// AccountSeries is one account's projection.
type AccountSeries struct {
	Account   string
	Currency  string
	Liability bool
	Buffer    int64 // 0 for liabilities
	Opening   int64
	Closing   int64
	Days      []DayPoint
	// Lowest is the earliest day with the lowest projected balance.
	Lowest    DayPoint
	LowDays   int
	Stretches []Stretch
}

// CurrencySeries is the sum of one currency's asset accounts per day
// (liabilities are shown on their own lines and are not netted in).
type CurrencySeries struct {
	Currency string
	Days     []DayPoint
	Lowest   DayPoint
}

// SafeToSpend is R5 for one currency:
// Amount = Balance − Outflows − Buffers.
type SafeToSpend struct {
	Currency string
	Accounts []string // the spending accounts, in input order
	Balance  int64    // Σ today's balances of the spending accounts
	// Outflows is the scheduled and planned money leaving the spending
	// accounts from WindowFrom to WindowTo, both included.
	Outflows int64
	Buffers  int64
	// Amount may be negative: then Short is true and ShortBy is the
	// shortfall ("Short by X before <Before>").
	Amount  int64
	Short   bool
	ShortBy int64
	// WindowFrom is Today. WindowTo is the day before the next income, or
	// the last forecast day when no income is scheduled in the horizon.
	WindowFrom, WindowTo time.Time
	// NextIncomeOn is the first day after Today on which scheduled or
	// planned money arrives in a spending account from outside them; nil
	// when there is none in the horizon (NoIncomeInHorizon).
	NextIncomeOn      *time.Time
	NoIncomeInHorizon bool
	// Before is the date a shortfall is reported against: the next income
	// day, or the last forecast day.
	Before time.Time
	// Items are the counted outflows, as indexes into Result.Counted, with
	// the amount each one takes out of the spending accounts.
	Items []SafeItem
	// IncomeNotCounted are inflows dated today or overdue (indexes into
	// Result.Counted): they are not in the balance yet and are not counted
	// as the next income.
	IncomeNotCounted []int
}

// SafeItem is one outflow counted in safe to spend.
type SafeItem struct {
	Counted int // index into Result.Counted
	Amount  int64
}

// Result is a forecast.
type Result struct {
	Today, End time.Time
	Accounts   []AccountSeries
	Currencies []CurrencySeries
	Counted    []Counted
	Excluded   []Excluded
	Safe       []SafeToSpend
	// LowDays is the number of days on which at least one account is under
	// its buffer; FirstLowOn the first of them.
	LowDays    int
	FirstLowOn *time.Time
}

// Day is the calendar day of t at UTC midnight.
func Day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// daysBetween is the number of calendar days from a to b.
func daysBetween(a, b time.Time) int {
	return int(Day(b).Sub(Day(a)) / (24 * time.Hour))
}

// Project computes the forecast.
func Project(in Input) (*Result, error) {
	if in.Horizon < 1 || in.Horizon > MaxHorizonDays {
		return nil, ErrHorizon
	}
	today := Day(in.Today)
	n := in.Horizon + 1
	res := &Result{Today: today, End: today.AddDate(0, 0, in.Horizon), Counted: []Counted{}, Excluded: []Excluded{}}

	acct := make(map[string]int, len(in.Accounts))
	for i, a := range in.Accounts {
		if _, dup := acct[a.ID]; dup || a.ID == "" {
			return nil, ErrDuplicateAccount
		}
		if a.Buffer < 0 {
			return nil, ErrBuffer
		}
		acct[a.ID] = i
	}

	// changes[account][day] = the day's counted items.
	changes := make([][]int64, len(in.Accounts))
	for i := range changes {
		changes[i] = make([]int64, n)
	}
	seen := make(map[string]bool, len(in.Items))
	exclude := func(i int, reason string) {
		res.Excluded = append(res.Excluded, Excluded{Index: i, Key: in.Items[i].Key, Reason: reason})
	}
	for i, it := range in.Items {
		if it.Key != "" && seen[it.Key] {
			exclude(i, ReasonDuplicate)
			continue
		}
		if it.Key != "" {
			seen[it.Key] = true
		}
		reason, effects := place(it, in.Accounts, acct)
		if reason == "" && it.Off {
			reason = ReasonSwitchedOff
		}
		day := daysBetween(today, it.Date)
		overdue := day < 0
		if overdue {
			day = 0
		}
		if reason == "" && day > in.Horizon {
			reason = ReasonAfterHorizon
		}
		if reason != "" {
			exclude(i, reason)
			continue
		}
		for _, e := range effects {
			ai := acct[e.Account]
			v, err := money.Add(changes[ai][day], e.Delta)
			if err != nil {
				return nil, err
			}
			changes[ai][day] = v
		}
		res.Counted = append(res.Counted, Counted{Index: i, Key: it.Key, Date: today.AddDate(0, 0, day), Overdue: overdue, Effects: effects})
	}
	// Counted items in date order (stable: input order within a day).
	sort.SliceStable(res.Counted, func(a, b int) bool { return res.Counted[a].Date.Before(res.Counted[b].Date) })

	lowAny := make([]bool, n)
	curIndex := map[string]int{}
	for i, a := range in.Accounts {
		s := AccountSeries{Account: a.ID, Currency: a.Currency, Liability: a.Liability, Opening: a.Opening, Days: make([]DayPoint, n),
			Stretches: []Stretch{}}
		if !a.Liability {
			s.Buffer = a.Buffer
		}
		bal := a.Opening
		for d := 0; d < n; d++ {
			var err error
			if bal, err = money.Add(bal, changes[i][d]); err != nil {
				return nil, err
			}
			p := DayPoint{Date: today.AddDate(0, 0, d), Balance: bal, Change: changes[i][d], Low: !a.Liability && bal < a.Buffer}
			s.Days[d] = p
			if d == 0 || bal < s.Lowest.Balance {
				s.Lowest = p
			}
			if p.Low {
				s.LowDays++
				lowAny[d] = true
				if k := len(s.Stretches) - 1; k >= 0 && daysBetween(s.Stretches[k].To, p.Date) == 1 {
					st := &s.Stretches[k]
					st.To, st.Days = p.Date, st.Days+1
					if bal < st.Lowest {
						st.Lowest, st.LowestOn = bal, p.Date
					}
				} else {
					s.Stretches = append(s.Stretches, Stretch{From: p.Date, To: p.Date, Days: 1, Lowest: bal, LowestOn: p.Date})
				}
			}
		}
		s.Closing = bal
		res.Accounts = append(res.Accounts, s)
		if a.Liability {
			continue
		}
		ci, ok := curIndex[a.Currency]
		if !ok {
			ci = len(res.Currencies)
			curIndex[a.Currency] = ci
			cs := CurrencySeries{Currency: a.Currency, Days: make([]DayPoint, n)}
			for d := range cs.Days {
				cs.Days[d].Date = today.AddDate(0, 0, d)
			}
			res.Currencies = append(res.Currencies, cs)
		}
		cs := &res.Currencies[ci]
		for d := 0; d < n; d++ {
			var err error
			if cs.Days[d].Balance, err = money.Add(cs.Days[d].Balance, s.Days[d].Balance); err != nil {
				return nil, err
			}
			if cs.Days[d].Change, err = money.Add(cs.Days[d].Change, s.Days[d].Change); err != nil {
				return nil, err
			}
		}
	}
	if res.Accounts == nil {
		res.Accounts = []AccountSeries{}
	}
	if res.Currencies == nil {
		res.Currencies = []CurrencySeries{}
	}
	for i := range res.Currencies {
		cs := &res.Currencies[i]
		cs.Lowest = cs.Days[0]
		for _, p := range cs.Days {
			if p.Balance < cs.Lowest.Balance {
				cs.Lowest = p
			}
		}
	}
	sort.SliceStable(res.Currencies, func(a, b int) bool { return res.Currencies[a].Currency < res.Currencies[b].Currency })
	for d, low := range lowAny {
		if !low {
			continue
		}
		res.LowDays++
		if res.FirstLowOn == nil {
			on := today.AddDate(0, 0, d)
			res.FirstLowOn = &on
		}
	}

	safe, err := safeToSpend(in.Accounts, res)
	if err != nil {
		return nil, err
	}
	res.Safe = safe
	return res, nil
}

// place checks an item against the accounts and returns why it cannot be
// counted, or its effects.
func place(it Item, accounts []Account, acct map[string]int) (string, []Effect) {
	switch it.Direction {
	case In, Out, Transfer:
	default:
		return ReasonInvalid, nil
	}
	if !it.Known {
		return ReasonAmountUnknown, nil
	}
	if it.Amount <= 0 || it.Amount > money.MaxMinor {
		return ReasonInvalid, nil
	}
	if it.Account == "" || (it.Direction == Transfer && it.ToAccount == "") {
		return ReasonNoAccount, nil
	}
	ai, ok := acct[it.Account]
	if !ok {
		return ReasonAccountInactive, nil
	}
	if accounts[ai].Currency != it.Currency {
		return ReasonCurrencyMismatch, nil
	}
	switch it.Direction {
	case In:
		return "", []Effect{{Account: it.Account, Delta: it.Amount}}
	case Out:
		return "", []Effect{{Account: it.Account, Delta: -it.Amount}}
	}
	if it.ToAccount == it.Account {
		return ReasonSameAccount, nil
	}
	ti, ok := acct[it.ToAccount]
	if !ok {
		return ReasonAccountInactive, nil
	}
	if accounts[ti].Currency != it.Currency {
		return ReasonCurrencyMismatch, nil
	}
	return "", []Effect{{Account: it.Account, Delta: -it.Amount}, {Account: it.ToAccount, Delta: it.Amount}}
}

// safeToSpend computes R5 per currency of the spending accounts.
//
// For a counted item, "net" is its total effect on the spending accounts of
// the currency: an expense paid from one is negative, an income into one is
// positive, a transfer between two of them is zero, a transfer out of them
// (to savings, to a card) is negative and one into them is positive.
//
// The next income is the first day after Today with an item whose net is
// positive. The window is Today up to the day before it (or the whole
// horizon when there is none); Outflows adds the items in the window whose
// net is negative. Money expected today or overdue has not arrived, so it
// is neither spendable nor the "next income": it is listed in
// IncomeNotCounted.
func safeToSpend(accounts []Account, res *Result) ([]SafeToSpend, error) {
	byCur := map[string]*SafeToSpend{}
	order := []string{}
	spending := map[string]string{} // account → currency
	for _, a := range accounts {
		if !a.Spending || a.Liability {
			continue
		}
		s, ok := byCur[a.Currency]
		if !ok {
			s = &SafeToSpend{Currency: a.Currency, Items: []SafeItem{}, IncomeNotCounted: []int{}, WindowFrom: res.Today, WindowTo: res.End,
				Before: res.End, NoIncomeInHorizon: true}
			byCur[a.Currency] = s
			order = append(order, a.Currency)
		}
		spending[a.ID] = a.Currency
		s.Accounts = append(s.Accounts, a.ID)
		var err error
		if s.Balance, err = money.Add(s.Balance, a.Opening); err != nil {
			return nil, err
		}
		if s.Buffers, err = money.Add(s.Buffers, a.Buffer); err != nil {
			return nil, err
		}
	}
	sort.Strings(order)
	out := make([]SafeToSpend, 0, len(order))
	for _, cur := range order {
		s := byCur[cur]
		nets := make([]int64, len(res.Counted))
		for i, c := range res.Counted {
			for _, e := range c.Effects {
				if spending[e.Account] != cur {
					continue
				}
				v, err := money.Add(nets[i], e.Delta)
				if err != nil {
					return nil, err
				}
				nets[i] = v
			}
		}
		// Counted is in date order: the first positive net after today is
		// the next income.
		for i, c := range res.Counted {
			if nets[i] > 0 && c.Date.After(res.Today) {
				on := c.Date
				s.NextIncomeOn, s.NoIncomeInHorizon = &on, false
				s.WindowTo, s.Before = on.AddDate(0, 0, -1), on
				break
			}
		}
		for i, c := range res.Counted {
			if c.Date.After(s.WindowTo) {
				break
			}
			switch {
			case nets[i] < 0:
				v, err := money.Add(s.Outflows, -nets[i])
				if err != nil {
					return nil, err
				}
				s.Outflows = v
				s.Items = append(s.Items, SafeItem{Counted: i, Amount: -nets[i]})
			case nets[i] > 0:
				s.IncomeNotCounted = append(s.IncomeNotCounted, i)
			}
		}
		rest, err := money.Sub(s.Balance, s.Outflows)
		if err != nil {
			return nil, err
		}
		if s.Amount, err = money.Sub(rest, s.Buffers); err != nil {
			return nil, err
		}
		if s.Amount < 0 {
			s.Short, s.ShortBy = true, -s.Amount
		}
		out = append(out, *s)
	}
	return out, nil
}
