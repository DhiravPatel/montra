package loancalc

import (
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"montra/backend/internal/domain/money"
)

// LenderRow is one installment of the lender's own table.
type LenderRow struct {
	N           int
	Due         time.Time
	Installment int64
	Interest    int64
	Principal   int64
}

// BuildLender turns the lender's table into a schedule (opening and
// closing balances derived). Every row must have installment = interest +
// principal, numbers 1..n in order and due dates strictly increasing. The
// table opens with the principal its rows repay (Σ principal), so it ends
// at exactly zero; a difference from the loan's principal (a prepayment
// the lender already applied, or a different amount disbursed) is the
// caller's to show. An optional foreclosure ends it early.
func BuildLender(rows []LenderRow, foreclosure *Event) (*Schedule, error) {
	if len(rows) == 0 || len(rows) > MaxPeriods {
		return nil, fail(CodeLenderRow, "row", 0, "problem", "count")
	}
	var sum int64
	for i, r := range rows {
		switch {
		case r.N != i+1:
			return nil, fail(CodeLenderRow, "row", i+1, "problem", "number")
		case r.Due.IsZero() || (i > 0 && !r.Due.After(rows[i-1].Due)):
			return nil, fail(CodeLenderRow, "row", r.N, "problem", "date")
		case r.Interest < 0 || r.Principal < 0 || r.Installment < 0 || r.Installment > MaxBalance:
			return nil, fail(CodeLenderRow, "row", r.N, "problem", "negative")
		case r.Installment != r.Interest+r.Principal:
			return nil, fail(CodeLenderRow, "row", r.N, "problem", "sum")
		}
		sum += r.Principal
		if sum > MaxBalance {
			return nil, fail(CodeLenderRow, "row", r.N, "problem", "negative")
		}
	}
	if sum == 0 {
		return nil, fail(CodeLenderRow, "row", 0, "problem", "principal")
	}
	if foreclosure != nil && (foreclosure.After < 1 || foreclosure.After >= len(rows)) {
		if foreclosure.After < 1 {
			return nil, fail(CodeBeforeFirst)
		}
		return nil, fail(CodeEventAfterEnd, "installment", foreclosure.After)
	}
	s := &Schedule{EMI: rows[0].Installment, Tenure: len(rows)}
	bal := sum
	for i, r := range rows {
		row := Row{N: r.N, Due: Day(r.Due), Kind: RowInstallment, EMI: r.Installment, Opening: bal, Installment: r.Installment,
			Interest: r.Interest, Principal: r.Principal}
		bal -= r.Principal
		row.Closing = bal
		if i == len(rows)-1 {
			row.Kind = RowFinal
		}
		s.Rows = append(s.Rows, row)
		if foreclosure != nil && foreclosure.After == r.N {
			on := foreclosure.On
			if on.IsZero() {
				on = row.Due
			}
			s.Rows = append(s.Rows, Row{N: r.N + 1, Due: Day(on), Kind: RowForeclosure, EMI: r.Installment, Opening: bal, Principal: bal,
				Charge: foreclosure.Amount, Installment: bal + foreclosure.Amount, Refs: []string{foreclosure.Ref}})
			s.Foreclosed = true
			break
		}
	}
	s.total()
	s.RoundingDifference = 0
	return s, nil
}

// RowDiff is a lender row against Montra's formula row of the same number
// (lender − formula; Missing when the formula has no such row).
type RowDiff struct {
	N           int
	Missing     bool
	Formula     Row
	Installment int64
	Interest    int64
	Principal   int64
	Closing     int64
}

// Compare lines the lender's schedule up with the formula's, row by row,
// and returns the differences plus the total-interest difference
// (lender − formula).
func Compare(lender, formula *Schedule) ([]RowDiff, int64) {
	by := map[int]Row{}
	for _, r := range formula.Rows {
		by[r.N] = r
	}
	out := make([]RowDiff, 0, len(lender.Rows))
	for _, r := range lender.Rows {
		f, ok := by[r.N]
		if !ok || r.Kind == RowForeclosure {
			out = append(out, RowDiff{N: r.N, Missing: true})
			continue
		}
		out = append(out, RowDiff{N: r.N, Formula: f, Installment: r.Installment - f.Installment, Interest: r.Interest - f.Interest,
			Principal: r.Principal - f.Principal, Closing: r.Closing - f.Closing})
	}
	return out, lender.Totals.Interest - formula.Totals.Interest
}

// CSV import of a lender's table.

// CSVProblem is one line of a pasted table that could not be read.
type CSVProblem struct {
	Line    int
	Problem string // columns | number | date | amount | sum
}

// ParseLenderCSV reads a lender's table pasted as CSV (comma, semicolon or
// tab separated). With a header row the columns are found by name (no/#,
// date/due, emi/installment/amount, interest, principal, and an optional
// balance/closing/outstanding that is ignored: Montra derives it);
// without one they are: number, date, installment, interest, principal.
// One of installment, interest and principal may be left out: it is
// derived from the other two. Dates are YYYY-MM-DD, DD/MM/YYYY,
// DD-MM-YYYY or DD-Mon-YYYY; amounts may carry ₹, Rs, INR and thousands
// separators. Blank lines are skipped. Rows come back in table order
// (numbers are checked by BuildLender).
func ParseLenderCSV(text, currency string) ([]LenderRow, []CSVProblem) {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	sep := ','
	first := strings.SplitN(text, "\n", 2)[0]
	switch {
	case strings.Count(first, "\t") > strings.Count(first, ","):
		sep = '\t'
	case strings.Count(first, ";") > strings.Count(first, ","):
		sep = ';'
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma, r.FieldsPerRecord, r.TrimLeadingSpace = sep, -1, true
	cols := map[string]int{"n": 0, "date": 1, "installment": 2, "interest": 3, "principal": 4}
	var rows []LenderRow
	var problems []CSVProblem
	line := 0
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line++
		if err != nil {
			problems = append(problems, CSVProblem{Line: line, Problem: "columns"})
			continue
		}
		if blank(rec) {
			continue
		}
		if len(rows) == 0 && len(problems) == 0 && header(rec, cols) {
			continue
		}
		row, problem := parseLenderRecord(rec, cols, currency)
		if problem != "" {
			problems = append(problems, CSVProblem{Line: line, Problem: problem})
			continue
		}
		if row.N == 0 {
			row.N = len(rows) + 1
		}
		rows = append(rows, row)
		if len(rows) > MaxPeriods {
			problems = append(problems, CSVProblem{Line: line, Problem: "columns"})
			break
		}
	}
	return rows, problems
}

func blank(rec []string) bool {
	for _, f := range rec {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

// header recognises a header row and maps its columns.
func header(rec []string, cols map[string]int) bool {
	found := map[string]int{}
	for i, f := range rec {
		k := strings.ToLower(strings.TrimSpace(f))
		switch {
		case k == "no" || k == "no." || k == "#" || k == "sr" || k == "sr." || k == "number" || strings.HasPrefix(k, "inst no") || k == "emi no" || k == "emi no.":
			found["n"] = i
		case strings.Contains(k, "date") || k == "due" || k == "due on":
			found["date"] = i
		case strings.Contains(k, "balance") || strings.Contains(k, "closing") || strings.Contains(k, "outstanding") || strings.Contains(k, "opening"):
			found["closing"] = i
		case strings.Contains(k, "interest"):
			found["interest"] = i
		case strings.Contains(k, "principal"):
			found["principal"] = i
		case strings.Contains(k, "emi") || strings.Contains(k, "installment") || strings.Contains(k, "instalment") || strings.Contains(k, "amount"):
			found["installment"] = i
		}
	}
	if _, ok := found["date"]; !ok {
		return false
	}
	if _, ok := found["interest"]; !ok {
		if _, ok := found["principal"]; !ok {
			return false
		}
	}
	for _, k := range []string{"n", "date", "installment", "interest", "principal"} {
		if i, ok := found[k]; ok {
			cols[k] = i
		} else {
			cols[k] = -1
		}
	}
	return true
}

func field(rec []string, i int) string {
	if i < 0 || i >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[i])
}

func parseLenderRecord(rec []string, cols map[string]int, currency string) (LenderRow, string) {
	var row LenderRow
	if s := field(rec, cols["n"]); s != "" {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "."))
		if err != nil || n < 1 {
			return row, "number"
		}
		row.N = n
	}
	d, ok := parseLenderDate(field(rec, cols["date"]))
	if !ok {
		return row, "date"
	}
	row.Due = d
	amt := func(k string) (int64, bool, bool) {
		s := field(rec, cols[k])
		if s == "" || s == "-" {
			return 0, false, true
		}
		v, ok := parseLenderAmount(s, currency)
		return v, true, ok
	}
	inst, hasInst, ok1 := amt("installment")
	intr, hasInt, ok2 := amt("interest")
	prin, hasPrin, ok3 := amt("principal")
	if !ok1 || !ok2 || !ok3 {
		return row, "amount"
	}
	switch {
	case hasInst && hasInt && hasPrin:
	case hasInst && hasInt:
		prin = inst - intr
	case hasInst && hasPrin:
		intr = inst - prin
	case hasInt && hasPrin:
		inst = intr + prin
	default:
		return row, "columns"
	}
	if inst != intr+prin || intr < 0 || prin < 0 {
		return row, "sum"
	}
	row.Installment, row.Interest, row.Principal = inst, intr, prin
	return row, ""
}

var monthNames = map[string]time.Month{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10,
	"nov": 11, "dec": 12}

func parseLenderDate(s string) (time.Time, bool) {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, true
	}
	for _, sep := range []string{"/", "-", "."} {
		parts := strings.Split(s, sep)
		if len(parts) != 3 {
			continue
		}
		d, err1 := strconv.Atoi(parts[0])
		y, err2 := strconv.Atoi(parts[2])
		if err1 != nil || err2 != nil {
			continue
		}
		if y < 100 {
			y += 2000
		}
		var m time.Month
		if mi, err := strconv.Atoi(parts[1]); err == nil {
			m = time.Month(mi)
		} else if mn, ok := monthNames[strings.ToLower(parts[1])[:min(3, len(parts[1]))]]; ok {
			m = mn
		}
		if m < 1 || m > 12 || d < 1 || d > daysIn(y, m) || y < 1900 || y > 2200 {
			continue
		}
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), true
	}
	return time.Time{}, false
}

func parseLenderAmount(s, currency string) (int64, bool) {
	s = strings.TrimSpace(s)
	for _, p := range []string{"₹", "INR", "Rs.", "Rs", "rs.", "rs"} {
		s = strings.TrimSpace(strings.TrimPrefix(s, p))
	}
	s = strings.NewReplacer(",", "", " ", "", " ", "").Replace(s)
	v, err := money.Parse(s, currency, money.ParseOptions{AllowZero: true})
	if err != nil {
		return 0, false
	}
	return v, true
}
