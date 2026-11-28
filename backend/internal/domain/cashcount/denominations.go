// Package cashcount is the exact arithmetic of counting physical cash: the
// denomination sets of currencies, a count's total (the sum of denomination
// × quantity), comparing a count with an expected balance, and splitting a
// balance into envelopes. It knows nothing about accounts, envelopes'
// storage or who counts, so Cash Drawer, a kitty held as cash and the gift
// register's envelope checks all use it.
//
// Every amount is integer minor units of one currency; nothing is ever
// added across currencies and no floating point is used.
package cashcount

import (
	"errors"
	"sort"
)

// Denomination kinds.
const (
	KindNote = "note"
	KindCoin = "coin"
)

// Bounds.
const (
	// MaxValueMinor bounds one denomination (10^12 minor units).
	MaxValueMinor int64 = 1_000_000_000_000
	// MaxQuantity bounds how many pieces of one denomination a count holds.
	MaxQuantity int64 = 1_000_000
	// MaxTotalMinor bounds a count's total (the ledger's per-amount limit).
	MaxTotalMinor int64 = 1_000_000_000_000_000
	// MaxLines bounds the lines of one count and a person's custom set.
	MaxLines = 60
)

// Errors.
var (
	ErrInvalidKind     = errors.New("denomination kind must be note or coin")
	ErrInvalidValue    = errors.New("denomination value must be positive and within range")
	ErrInvalidQuantity = errors.New("quantity must be between 0 and the maximum")
	ErrDuplicate       = errors.New("the same denomination is listed twice")
	ErrTooMany         = errors.New("too many denominations")
	ErrTotalOutOfRange = errors.New("the total is out of range")
)

// Denomination is one note or coin of a currency, in minor units.
type Denomination struct {
	ValueMinor int64
	Kind       string
}

// Key identifies a denomination (INR has both a 20 note and a 20 coin).
type Key struct {
	Kind       string
	ValueMinor int64
}

// Key returns the denomination's key.
func (d Denomination) Key() Key { return Key{Kind: d.Kind, ValueMinor: d.ValueMinor} }

// Validate checks the kind and value bounds.
func (d Denomination) Validate() error {
	if d.Kind != KindNote && d.Kind != KindCoin {
		return ErrInvalidKind
	}
	if d.ValueMinor <= 0 || d.ValueMinor > MaxValueMinor {
		return ErrInvalidValue
	}
	return nil
}

// defaults are the notes and coins in everyday circulation, in minor units
// of each currency (exponent from ISO 4217: INR, USD, EUR, GBP and AED have
// 2 decimals, JPY none). Currencies not listed get no defaults: people add
// the denominations they hold.
var defaults = map[string][]Denomination{
	"INR": notesCoins(2, []int64{500, 200, 100, 50, 20, 10}, []int64{20, 10, 5, 2, 1}),
	"USD": append(notesCoins(2, []int64{100, 50, 20, 10, 5, 2, 1}, []int64{1}),
		cents(50, 25, 10, 5, 1)...),
	"EUR": append(notesCoins(2, []int64{200, 100, 50, 20, 10, 5}, []int64{2, 1}),
		cents(50, 20, 10, 5, 2, 1)...),
	"GBP": append(notesCoins(2, []int64{50, 20, 10, 5}, []int64{2, 1}),
		cents(50, 20, 10, 5, 2, 1)...),
	"AED": append(notesCoins(2, []int64{1000, 500, 200, 100, 50, 20, 10, 5}, []int64{1}),
		cents(50, 25)...),
	"JPY": notesCoins(0, []int64{10000, 5000, 2000, 1000}, []int64{500, 100, 50, 10, 5, 1}),
}

func pow10(exp int) int64 {
	p := int64(1)
	for i := 0; i < exp; i++ {
		p *= 10
	}
	return p
}

// notesCoins builds whole-unit notes and coins for a currency exponent.
func notesCoins(exp int, notes, coins []int64) []Denomination {
	unit := pow10(exp)
	out := make([]Denomination, 0, len(notes)+len(coins))
	for _, n := range notes {
		out = append(out, Denomination{ValueMinor: n * unit, Kind: KindNote})
	}
	for _, c := range coins {
		out = append(out, Denomination{ValueMinor: c * unit, Kind: KindCoin})
	}
	return out
}

// cents builds coins worth less than one unit of a 2-decimal currency.
func cents(values ...int64) []Denomination {
	out := make([]Denomination, 0, len(values))
	for _, v := range values {
		out = append(out, Denomination{ValueMinor: v, Kind: KindCoin})
	}
	return out
}

// Defaults returns the default set of a currency (notes, then coins, each
// largest first) and whether the currency has one.
func Defaults(currency string) ([]Denomination, bool) {
	d, ok := defaults[currency]
	if !ok {
		return []Denomination{}, false
	}
	return append([]Denomination(nil), d...), true
}

// Entry is a denomination in a person's set: a default or one they added,
// possibly hidden from the counter.
type Entry struct {
	Denomination
	Default bool
	Custom  bool
	Hidden  bool
}

// Pref is a person's choice for one denomination: added (Custom) and/or
// hidden.
type Pref struct {
	Denomination
	Custom bool
	Hidden bool
}

// Merge combines a currency's defaults with a person's preferences: custom
// denominations are added, hidden ones keep their place but are marked.
// The result is ordered notes first, then coins, each largest first.
// A preference for a default denomination only hides or shows it.
func Merge(defs []Denomination, prefs []Pref) []Entry {
	byKey := map[Key]*Entry{}
	out := make([]*Entry, 0, len(defs)+len(prefs))
	for _, d := range defs {
		e := &Entry{Denomination: d, Default: true}
		byKey[d.Key()] = e
		out = append(out, e)
	}
	for _, p := range prefs {
		if e, ok := byKey[p.Key()]; ok {
			e.Hidden = p.Hidden
			continue
		}
		if !p.Custom {
			continue // a preference for a default the currency no longer has
		}
		e := &Entry{Denomination: p.Denomination, Custom: true, Hidden: p.Hidden}
		byKey[p.Key()] = e
		out = append(out, e)
	}
	res := make([]Entry, len(out))
	for i, e := range out {
		res[i] = *e
	}
	SortEntries(res)
	return res
}

// SortEntries orders notes before coins, each largest first.
func SortEntries(es []Entry) {
	sort.SliceStable(es, func(i, j int) bool { return less(es[i].Denomination, es[j].Denomination) })
}

func less(a, b Denomination) bool {
	if a.Kind != b.Kind {
		return a.Kind == KindNote
	}
	return a.ValueMinor > b.ValueMinor
}
