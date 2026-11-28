package splitwise

import (
	"math/big"
	"sort"
)

// MemberCheck compares one member's balance rebuilt from the rows with the
// file's Total balance row, in one currency.
type MemberCheck struct {
	Member    int
	Imported  int64 // Σ of the member's nets over every usable row (rows imported before included)
	FileTotal int64 // the Total balance row's value
	Equal     bool
}

// CurrencyCheck is the comparison for one currency.
type CurrencyCheck struct {
	Currency     string
	Members      []MemberCheck
	MissingTotal bool // rows in this currency but no Total balance row for it
	Equal        bool
}

// Skipped is a row that will not be imported, with its reason code.
type Skipped struct {
	Row    int // index into File.Rows
	Line   int
	Reason string
}

// Plan is what confirming would do: the records to write (converted into
// the group currency) and the checks that must pass first.
type Plan struct {
	Records     []Record // rows to import now, in file order
	Expenses    int      // full-cost expenses among Records
	NetExpenses int      // balance-preserving entries among Records
	Payments    int
	Already     []int // rows imported before (by fingerprint)
	DateFrom    string
	DateTo      string
	Currencies  []string // currencies of the rows to import (and of their totals)
	Checks      []CurrencyCheck
	Skipped     []Skipped
	// MissingRates are currencies other than the group's that need a rate.
	MissingRates []string
	// Balanced is every check equal: the import may go ahead (given a full
	// member mapping and the rates).
	Balanced bool
	// GroupNets is each member's change to their group balance (group
	// currency) once Records are written.
	GroupNets []int64
}

// BuildPlan reconstructs every usable row, converts rows in other
// currencies at rates (group-currency units per unit), leaves out rows
// already imported (by fingerprint) and compares the rebuilt balances with
// the Total balance rows, per currency.
func BuildPlan(f *File, groupCurrency string, rates map[string]*big.Rat, already map[string]bool) Plan {
	p := Plan{GroupNets: make([]int64, len(f.Members))}
	rebuilt := map[string][]int64{}
	curSeen, missing := map[string]bool{}, map[string]bool{}
	for i, r := range f.Rows {
		if r.Skip != "" {
			p.Skipped = append(p.Skipped, Skipped{Row: i, Line: r.Line, Reason: r.Skip})
			continue
		}
		rec, err := Reconstruct(f, i)
		if err != nil {
			p.Skipped = append(p.Skipped, Skipped{Row: i, Line: r.Line, Reason: SkipMalformed})
			continue
		}
		conv := rec
		if rec.Currency != groupCurrency {
			if rate := rates[rec.Currency]; rate != nil {
				c, err := Convert(rec, groupCurrency, rate)
				if err != nil {
					p.Skipped = append(p.Skipped, Skipped{Row: i, Line: r.Line, Reason: SkipConvertedTooSmall})
					continue
				}
				conv = c
			} else {
				missing[rec.Currency] = true
			}
		}
		nets := rec.Nets(len(f.Members))
		if rebuilt[rec.Currency] == nil {
			rebuilt[rec.Currency] = make([]int64, len(f.Members))
		}
		for m, n := range nets {
			rebuilt[rec.Currency][m] += n
		}
		if already[r.Fingerprint] {
			p.Already = append(p.Already, i)
			continue
		}
		curSeen[rec.Currency] = true
		p.Records = append(p.Records, conv)
		switch conv.Kind {
		case RecordExpense:
			p.Expenses++
		case RecordNetExpense:
			p.NetExpenses++
		case RecordPayment:
			p.Payments++
		}
		if p.DateFrom == "" || r.Date < p.DateFrom {
			p.DateFrom = r.Date
		}
		if r.Date > p.DateTo {
			p.DateTo = r.Date
		}
		if conv.Currency == groupCurrency { // converted records included
			for m, n := range conv.Nets(len(f.Members)) {
				p.GroupNets[m] += n
			}
		}
	}
	totals := map[string][]int64{}
	for _, t := range f.Totals {
		totals[t.Currency] = t.Nets
		if _, ok := rebuilt[t.Currency]; !ok {
			rebuilt[t.Currency] = make([]int64, len(f.Members))
		}
	}
	curs := make([]string, 0, len(rebuilt))
	for c := range rebuilt {
		curs = append(curs, c)
	}
	sort.Strings(curs)
	p.Balanced = true
	for _, c := range curs {
		chk := CurrencyCheck{Currency: c, Equal: true}
		tot, ok := totals[c]
		if !ok {
			chk.MissingTotal, chk.Equal = true, false
			tot = make([]int64, len(f.Members))
		}
		for m := range f.Members {
			mc := MemberCheck{Member: m, Imported: rebuilt[c][m], FileTotal: tot[m]}
			mc.Equal = mc.Imported == mc.FileTotal
			chk.Equal = chk.Equal && mc.Equal
			chk.Members = append(chk.Members, mc)
		}
		p.Balanced = p.Balanced && chk.Equal
		p.Checks = append(p.Checks, chk)
		if curSeen[c] {
			p.Currencies = append(p.Currencies, c)
		}
		if missing[c] && curSeen[c] {
			p.MissingRates = append(p.MissingRates, c)
		}
	}
	return p
}
