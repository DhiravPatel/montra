package splitwise

import (
	"errors"
	"math/big"
	"sort"
	"strings"
	"unicode/utf8"

	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/split"
)

// Record kinds.
const (
	RecordExpense    = "expense"     // one payer for the full cost
	RecordNetExpense = "net_expense" // a balance-preserving entry ("imported (net)")
	RecordPayment    = "payment"     // a settlement between two members
)

// Alloc is a member (by index into File.Members) and an amount.
type Alloc struct {
	Member int
	Amount int64
}

// Record is a row rebuilt as a group expense or settlement (docs/
// WAVE3_FEATURES.md §7.4). Amounts are in Currency until Convert moves them
// into the group currency (the original amount and rate are then kept).
type Record struct {
	Row         int // index into File.Rows
	Kind        string
	Date        string
	Description string
	CategoryKey string // a Montra starter category key, or empty
	Currency    string
	Amount      int64   // expense total / payment amount
	Cost        int64   // the row's full cost (net entries keep it for the note)
	Payers      []Alloc // expenses: who paid how much (sums to Amount)
	Shares      []Alloc // expenses: who owes how much (sums to Amount)
	From, To    int     // payments: payer → payee
	// Set by Convert for a row in another currency than the group's.
	OriginalAmount   int64
	OriginalCurrency string
	Rate             string
}

// ErrNotReconstructable is a row that cannot become a record (it was
// skipped by the parser).
var ErrNotReconstructable = errors.New("row was skipped")

// Reconstruct rebuilds one row:
//
//   - a payment becomes a settlement from the member whose net is positive
//     (they paid) to the member whose net is negative, for that amount;
//   - an expense with one positive member whose net is at most the cost is
//     that member paying the full cost; each negative member owes −net and
//     the payer's own share is cost − Σ others' shares;
//   - any other expense (several positive members, or a cost smaller than
//     the payer's net) is a balance-preserving entry: each positive member
//     pays their net, each negative member owes −net and the total is
//     Σ positive nets. The full cost goes in the note.
//
// Either way every member's paid − owed equals their net in the file.
func Reconstruct(f *File, i int) (Record, error) {
	r := f.Rows[i]
	if r.Skip != "" {
		return Record{}, ErrNotReconstructable
	}
	rec := Record{Row: i, Date: r.Date, Description: Description(r), CategoryKey: CategoryKey(r.Category), Currency: r.Currency, Cost: r.Cost}
	var pos, neg []Alloc
	var posSum int64
	for m, n := range r.Nets {
		switch {
		case n > 0:
			pos = append(pos, Alloc{m, n})
			posSum += n
		case n < 0:
			neg = append(neg, Alloc{m, -n})
		}
	}
	if r.Kind == KindPayment {
		rec.Kind, rec.CategoryKey = RecordPayment, ""
		rec.From, rec.To, rec.Amount = pos[0].Member, neg[0].Member, pos[0].Amount
		return rec, nil
	}
	if len(pos) == 1 && r.Cost >= posSum {
		payer := pos[0].Member
		rec.Kind, rec.Amount = RecordExpense, r.Cost
		rec.Payers = []Alloc{{payer, r.Cost}}
		rec.Shares = append(rec.Shares, neg...)
		if own := r.Cost - posSum; own > 0 {
			rec.Shares = append(rec.Shares, Alloc{payer, own})
		}
		sortAllocs(rec.Shares)
		return rec, nil
	}
	rec.Kind, rec.Amount = RecordNetExpense, posSum
	rec.Payers, rec.Shares = pos, neg
	return rec, nil
}

func sortAllocs(a []Alloc) {
	sort.SliceStable(a, func(i, j int) bool { return a[i].Member < a[j].Member })
}

// Description is the record's description: the row's, trimmed to the 200
// characters a group expense allows, or a plain label when it is empty.
func Description(r Row) string {
	d := strings.Join(strings.Fields(r.Description), " ")
	if d == "" {
		if r.Kind == KindPayment {
			return "Payment"
		}
		return "Splitwise expense"
	}
	if utf8.RuneCountInString(d) > 200 {
		d = string([]rune(d)[:200])
	}
	return d
}

// Nets returns each member's paid − owed for the record (in its current
// currency): what it adds to their group balance.
func (r Record) Nets(members int) []int64 {
	out := make([]int64, members)
	if r.Kind == RecordPayment {
		out[r.From] += r.Amount
		out[r.To] -= r.Amount
		return out
	}
	for _, p := range r.Payers {
		out[p.Member] += p.Amount
	}
	for _, s := range r.Shares {
		out[s.Member] -= s.Amount
	}
	return out
}

// Convert moves a record into the group currency at rate (group-currency
// units per one unit of the record's currency), keeping the original
// amount and the rate. The total converts like money.Convert (half away
// from zero); payers and shares are then allocated from it in proportion
// to their original amounts (largest remainder), so both still add up to
// the total exactly. It returns SkipConvertedTooSmall as an error string
// when the total converts to zero.
func Convert(r Record, groupCurrency string, rate *big.Rat) (Record, error) {
	if r.Currency == groupCurrency {
		return r, nil
	}
	c, err := money.Convert(r.Amount, r.Currency, groupCurrency, rate)
	if err != nil {
		return Record{}, err
	}
	if c.ToMinor <= 0 {
		return Record{}, errConvertedTooSmall
	}
	out := r
	out.OriginalAmount, out.OriginalCurrency, out.Rate = r.Amount, r.Currency, money.FormatRate(rate)
	out.Currency, out.Amount = groupCurrency, c.ToMinor
	if cc, err := money.Convert(r.Cost, r.Currency, groupCurrency, rate); err == nil {
		out.Cost = cc.ToMinor
	}
	if r.Kind == RecordPayment {
		return out, nil
	}
	if out.Payers, err = reallocate(c.ToMinor, r.Payers); err != nil {
		return Record{}, err
	}
	if out.Shares, err = reallocate(c.ToMinor, r.Shares); err != nil {
		return Record{}, err
	}
	return out, nil
}

var errConvertedTooSmall = errors.New(SkipConvertedTooSmall)

// IsConvertedTooSmall reports whether Convert refused a record whose total
// converts to zero.
func IsConvertedTooSmall(err error) bool { return errors.Is(err, errConvertedTooSmall) }

func reallocate(total int64, in []Alloc) ([]Alloc, error) {
	w := make([]int64, len(in))
	for i, a := range in {
		w[i] = a.Amount
	}
	amts, err := split.ByWeights(total, w)
	if err != nil {
		return nil, err
	}
	out := make([]Alloc, 0, len(in))
	for i, a := range in {
		if amts[i] > 0 {
			out = append(out, Alloc{a.Member, amts[i]})
		}
	}
	return out, nil
}

// categories maps Splitwise's category names (folded) to Montra starter
// category keys. Names without a sensible match stay uncategorized.
var categories = map[string]string{
	"dining out": "food_dining", "food and drink": "food_dining", "food & drink": "food_dining", "liquor": "food_dining",
	"groceries": "groceries",
	"rent":      "housing_rent", "mortgage": "housing_rent", "home": "housing_rent", "household supplies": "shopping",
	"furniture": "shopping", "maintenance": "housing_rent", "pets": "family", "services": "other",
	"electronics": "shopping", "clothing": "shopping", "shopping": "shopping",
	"electricity": "utilities", "heat/gas": "utilities", "water": "utilities", "tv/phone/internet": "utilities",
	"trash": "utilities", "cleaning": "utilities", "utilities": "utilities",
	"bus/train": "transport", "car": "transport", "parking": "transport", "taxi": "transport", "bicycle": "transport",
	"transportation": "transport", "gas/fuel": "fuel", "fuel": "fuel",
	"plane": "travel", "hotel": "travel", "travel": "travel",
	"games": "entertainment", "movies": "entertainment", "music": "entertainment", "sports": "entertainment",
	"entertainment": "entertainment",
	"gifts":         "gifts_donations", "medical expenses": "healthcare", "insurance": "insurance", "taxes": "taxes_fees",
	"education": "education", "childcare": "family", "life": "family",
	"general": "", "other": "other", "payment": "",
}

// CategoryKey maps a Splitwise category name to a Montra starter category
// key, or "" when there is no match.
func CategoryKey(name string) string {
	return categories[NormalizeName(name)]
}

// Candidate is a current group member a Splitwise name may map to.
type Candidate struct {
	ID          string
	DisplayName string
}

// SuggestMapping proposes, for each Splitwise name, the one candidate whose
// display name is exactly the same (ignoring case and extra spaces). Names
// with no match or more than one match get no suggestion, and a candidate
// is never suggested for two names.
func SuggestMapping(names []string, cands []Candidate) map[string]string {
	byName := map[string][]string{}
	for _, c := range cands {
		k := NormalizeName(c.DisplayName)
		byName[k] = append(byName[k], c.ID)
	}
	out := map[string]string{}
	used := map[string]int{}
	for _, n := range names {
		if ids := byName[NormalizeName(n)]; len(ids) == 1 {
			out[n] = ids[0]
			used[ids[0]]++
		}
	}
	for n, id := range out {
		if used[id] > 1 {
			delete(out, n)
		}
	}
	return out
}
