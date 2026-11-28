// Package transfer holds the pairing rules for a transfer between two of a
// user's accounts (spec §18 "Transfer", BE-008): a transfer is exactly two
// posted legs in opposite directions on different accounts, moving the same
// amount in one currency or a converted amount across currencies, plus an
// optional fee charged to the source. The package builds a valid pair from
// an input, validates existing legs, derives a deterministic pair identity
// for idempotent creation and matches the legs of imported statements.
//
// Amounts are integer minor units (domain/money); validation failures are
// typed values (Error) that features map to their coded API errors. Nothing
// here touches HTTP, the database or the clock.
package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/domain/money"
)

// Error is a typed pairing/validation failure. Code is stable; Field names
// the input the failure concerns (the feature prefixes "body.").
type Error struct {
	Code, Field, Message string
}

func (e *Error) Error() string { return "transfer: " + e.Code + ": " + e.Message }

// Is lets errors.Is match an Error by code.
func (e *Error) Is(target error) bool {
	var t *Error
	return errors.As(target, &t) && t.Code == e.Code
}

// Validation errors returned by Build and Validate.
var (
	ErrSameAccount         = &Error{"same_account", "to_account_id", "a transfer needs two different accounts"}
	ErrAmountNotPositive   = &Error{"amount_not_positive", "amount", "the amount leaving the source must be positive"}
	ErrReceivedNotPositive = &Error{"received_not_positive", "to_amount", "the amount received must be positive"}
	ErrReceivedMismatch    = &Error{"received_mismatch", "to_amount", "same-currency transfers move the same amount; fees are separate"}
	ErrRateRequired        = &Error{"rate_required", "to_amount", "cross-currency transfers need the received amount or an exchange rate"}
	ErrInvalidRate         = &Error{"invalid_rate", "fx_rate", "the exchange rate must be positive"}
	ErrConvertedOutOfRange = &Error{"converted_out_of_range", "fx_rate", "the converted amount is out of range"}
	ErrConvertedZero       = &Error{"converted_zero", "fx_rate", "the converted amount rounds to zero"}
	ErrNegativeFee         = &Error{"negative_fee", "fee", "the fee must be zero or positive"}
	ErrOutOfRange          = &Error{"out_of_range", "amount", "the amounts are out of range"}
	ErrDirections          = &Error{"directions", "legs", "a transfer is one outflow and one inflow"}
	ErrCurrencyMismatch    = &Error{"currency_mismatch", "legs", "a leg's currency must be its account's currency"}
	ErrUnknownCurrency     = &Error{"unknown_currency", "currency", "unsupported currency"}
)

// Leg is one side of a transfer: a posted transaction on an account.
type Leg struct {
	AccountID   string
	Direction   string // ledger.Outflow (source) or ledger.Inflow (destination)
	AmountMinor int64
	Currency    string
}

// Spec is the input for a new transfer. AmountMinor leaves the source in
// FromCurrency. For a cross-currency transfer give either ToAmountMinor
// (the amount received, from which the rate is derived) or Rate
// (destination units per source unit, converted exactly); ToAmountMinor
// wins when both are set. FeeMinor is charged to the source separately.
type Spec struct {
	FromAccount, ToAccount   string
	FromCurrency, ToCurrency string
	AmountMinor              int64
	ToAmountMinor            *int64
	Rate                     *big.Rat
	FeeMinor                 int64
}

// Pair is a valid transfer: its two legs, the optional fee leg and the rate.
type Pair struct {
	From, To Leg
	Fee      *Leg     // nil without a fee; an expense outflow on the source account
	Rate     *big.Rat // nil for a same-currency transfer
	// RateDerived is true when Rate was computed from the two amounts rather
	// than given; RoundingDelta is then empty.
	RateDerived bool
	// RoundingDelta is the exact difference between the converted rational
	// and the rounded destination amount, in destination minor units as a
	// decimal string, when a given Rate was applied (money.Conversion).
	RoundingDelta string
	// TotalDebitMinor is what leaves the source account: amount + fee.
	TotalDebitMinor int64
}

// Build validates a Spec and returns the pair of legs it describes.
func Build(s Spec) (Pair, error) {
	if s.FromAccount == s.ToAccount {
		return Pair{}, ErrSameAccount
	}
	if !currency.Valid(s.FromCurrency) || !currency.Valid(s.ToCurrency) {
		return Pair{}, ErrUnknownCurrency
	}
	if s.AmountMinor <= 0 {
		return Pair{}, ErrAmountNotPositive
	}
	if s.AmountMinor > money.MaxMinor || s.FeeMinor > money.MaxMinor {
		return Pair{}, ErrOutOfRange
	}
	p := Pair{From: Leg{s.FromAccount, ledger.Outflow, s.AmountMinor, s.FromCurrency}}
	toAmount := s.AmountMinor
	switch {
	case s.FromCurrency != s.ToCurrency && s.ToAmountMinor != nil:
		if *s.ToAmountMinor <= 0 {
			return Pair{}, ErrReceivedNotPositive
		}
		if *s.ToAmountMinor > money.MaxMinor {
			return Pair{}, ErrOutOfRange
		}
		toAmount = *s.ToAmountMinor
		p.Rate, p.RateDerived = RatePerUnit(toAmount, s.ToCurrency, s.AmountMinor, s.FromCurrency), true
	case s.FromCurrency != s.ToCurrency && s.Rate != nil:
		if s.Rate.Sign() <= 0 {
			return Pair{}, ErrInvalidRate
		}
		conv, err := money.Convert(s.AmountMinor, s.FromCurrency, s.ToCurrency, s.Rate)
		if err != nil {
			return Pair{}, ErrConvertedOutOfRange
		}
		if conv.ToMinor <= 0 {
			return Pair{}, ErrConvertedZero
		}
		toAmount, p.Rate, p.RoundingDelta = conv.ToMinor, new(big.Rat).Set(s.Rate), conv.RoundingDelta
	case s.FromCurrency != s.ToCurrency:
		return Pair{}, ErrRateRequired
	case s.ToAmountMinor != nil && *s.ToAmountMinor != s.AmountMinor:
		return Pair{}, ErrReceivedMismatch
	}
	p.To = Leg{s.ToAccount, ledger.Inflow, toAmount, s.ToCurrency}
	if s.FeeMinor < 0 {
		return Pair{}, ErrNegativeFee
	}
	total, err := money.Add(s.AmountMinor, s.FeeMinor)
	if err != nil || total > money.MaxMinor {
		return Pair{}, ErrOutOfRange
	}
	p.TotalDebitMinor = total
	if s.FeeMinor > 0 {
		p.Fee = &Leg{s.FromAccount, ledger.Outflow, s.FeeMinor, s.FromCurrency}
	}
	return p, nil
}

// RatePerUnit is the exact exchange rate implied by two amounts: destination
// major units per source major unit, accounting for each currency's
// exponent (so 83.50 INR for 1.00 USD is 83.5 whatever the minor units).
func RatePerUnit(toMinor int64, toCur string, fromMinor int64, fromCur string) *big.Rat {
	r := new(big.Rat).SetFrac64(toMinor, fromMinor)
	return r.Mul(r, new(big.Rat).SetFrac(pow10(currency.Exponent(fromCur)), pow10(currency.Exponent(toCur))))
}

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// Validate checks that two existing legs form a transfer: one outflow and
// one inflow on different accounts, each leg positive and in a supported
// currency, and, within one currency, either equal amounts or an outflow
// that exceeds the inflow by exactly feeMinor (the fee was debited inside
// the outgoing leg). Cross-currency legs only need to be positive: the rate
// is implied (RatePerUnit).
func Validate(out, in Leg, feeMinor int64) error {
	if out.AccountID == in.AccountID {
		return ErrSameAccount
	}
	if out.Direction != ledger.Outflow || in.Direction != ledger.Inflow {
		return ErrDirections
	}
	if !currency.Valid(out.Currency) || !currency.Valid(in.Currency) {
		return ErrUnknownCurrency
	}
	if out.AmountMinor <= 0 || out.AmountMinor > money.MaxMinor {
		return ErrAmountNotPositive
	}
	if in.AmountMinor <= 0 || in.AmountMinor > money.MaxMinor {
		return ErrReceivedNotPositive
	}
	if feeMinor < 0 {
		return ErrNegativeFee
	}
	if out.Currency == in.Currency && out.AmountMinor != in.AmountMinor && out.AmountMinor-in.AmountMinor != feeMinor {
		return ErrReceivedMismatch
	}
	return nil
}

// Identity is a deterministic key for a pair on a civil date: the same
// accounts, amounts, currencies, fee and date always give the same key, so
// a retried or re-imported transfer can be recognized without a client
// idempotency key. It is a hex SHA-256 of the canonical fields.
func Identity(p Pair, date time.Time) string {
	var fee int64
	if p.Fee != nil {
		fee = p.Fee.AmountMinor
	}
	canon := strings.Join([]string{
		"transfer", p.From.AccountID, p.To.AccountID, p.From.Currency, strconv.FormatInt(p.From.AmountMinor, 10),
		p.To.Currency, strconv.FormatInt(p.To.AmountMinor, 10), strconv.FormatInt(fee, 10), date.UTC().Format("2006-01-02"),
	}, "|")
	sum := sha256.Sum256([]byte(canon))
	return hex.EncodeToString(sum[:])
}

// ------------------------------------------------------------ matching

// Candidate is an imported or recorded transaction that may be one leg of a
// transfer. ID is opaque and only used to report matches deterministically.
type Candidate struct {
	ID          string
	AccountID   string
	Direction   string
	AmountMinor int64
	Currency    string
	Date        time.Time
}

// Match pairs an outflow with an inflow.
type Match struct {
	OutID, InID string
	FeeMinor    int64    // outflow − inflow within one currency (0 = exact)
	DaysApart   int      // |date difference| in whole days
	Rate        *big.Rat // implied rate for a cross-currency match, nil otherwise
}

// MatchOptions tunes MatchLegs. Zero values match exact amounts on the same
// day within one currency only.
type MatchOptions struct {
	MaxDaysApart int   // legs may post on different days (0 = same day)
	MaxFeeMinor  int64 // an outflow may exceed its inflow by up to this (fee debited in the leg)
	// Rate returns the rate to convert from one currency to another for
	// cross-currency matching; nil or a false result disables it for that pair.
	Rate func(fromCur, toCur string) (*big.Rat, bool)
	// ToleranceBP is the allowed relative difference (basis points of the
	// inflow) between the converted outflow and the actual inflow.
	ToleranceBP int64
}

// MatchLegs finds the transfer pairs among candidates: an outflow and an
// inflow on different accounts within MaxDaysApart, moving the same amount
// (or the inflow plus a fee ≤ MaxFeeMinor) in one currency, or amounts
// that agree within ToleranceBP at the given Rate across currencies. Each
// candidate is used at most once; exact amounts win over fees, then closer
// dates, then smaller fees, then IDs, so the result is deterministic.
func MatchLegs(items []Candidate, opt MatchOptions) []Match {
	type scored struct {
		m         Match
		o, i      int
		fee, days int64
		crossRate bool
	}
	var all []scored
	for o, out := range items {
		if out.Direction != ledger.Outflow || out.AmountMinor <= 0 {
			continue
		}
		for i, in := range items {
			if in.Direction != ledger.Inflow || in.AmountMinor <= 0 || in.AccountID == out.AccountID {
				continue
			}
			days := daysApart(out.Date, in.Date)
			if days > opt.MaxDaysApart {
				continue
			}
			m := Match{OutID: out.ID, InID: in.ID, DaysApart: days}
			if out.Currency == in.Currency {
				fee := out.AmountMinor - in.AmountMinor
				if fee < 0 || fee > opt.MaxFeeMinor {
					continue
				}
				m.FeeMinor = fee
				all = append(all, scored{m: m, o: o, i: i, fee: fee, days: int64(days)})
				continue
			}
			if opt.Rate == nil {
				continue
			}
			rate, ok := opt.Rate(out.Currency, in.Currency)
			if !ok || rate == nil || rate.Sign() <= 0 {
				continue
			}
			conv, err := money.Convert(out.AmountMinor, out.Currency, in.Currency, rate)
			if err != nil {
				continue
			}
			diff := conv.ToMinor - in.AmountMinor
			if diff < 0 {
				diff = -diff
			}
			allowed, err := money.MulRatio(in.AmountMinor, opt.ToleranceBP, 10000)
			if err != nil || diff > allowed {
				continue
			}
			m.Rate = RatePerUnit(in.AmountMinor, in.Currency, out.AmountMinor, out.Currency)
			all = append(all, scored{m: m, o: o, i: i, fee: diff, days: int64(days), crossRate: true})
		}
	}
	sort.SliceStable(all, func(x, y int) bool {
		a, b := all[x], all[y]
		if (a.fee == 0) != (b.fee == 0) {
			return a.fee == 0
		}
		if a.days != b.days {
			return a.days < b.days
		}
		if a.fee != b.fee {
			return a.fee < b.fee
		}
		if a.crossRate != b.crossRate {
			return !a.crossRate
		}
		if a.m.OutID != b.m.OutID {
			return a.m.OutID < b.m.OutID
		}
		return a.m.InID < b.m.InID
	})
	used := make([]bool, len(items))
	var out []Match
	for _, s := range all {
		if used[s.o] || used[s.i] {
			continue
		}
		used[s.o], used[s.i] = true, true
		out = append(out, s.m)
	}
	return out
}

func daysApart(a, b time.Time) int {
	da, db := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC), time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	d := int(db.Sub(da).Hours() / 24)
	if d < 0 {
		d = -d
	}
	return d
}

// String renders a leg for logs and tests.
func (l Leg) String() string {
	return fmt.Sprintf("%s %s %s %s", l.AccountID, l.Direction, money.Format(l.AmountMinor, l.Currency), l.Currency)
}
