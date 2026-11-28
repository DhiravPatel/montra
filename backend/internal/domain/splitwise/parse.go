package splitwise

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/statement"
)

// ParserVersion is stored on every import batch. Change it whenever the
// way a file is read or a row is reconstructed changes, so an imported
// batch always says which rules produced it.
//
// splitwise-csv-2: expenses with a negative cost (refunds) are imported
// instead of skipped as invalid_amount.
const ParserVersion = "splitwise-csv-2"

// Limits bound the work done on an untrusted file.
type Limits struct {
	MaxBytes     int
	MaxRows      int // data rows, the Total balance rows excluded
	MaxColumns   int // Date, Description, Category, Cost, Currency + members
	MaxCellRunes int
}

// DefaultLimits are the statement-import limits (statement.DefaultLimits:
// columns and cell length; the 10 MB statement_import file cap), with the
// row cap lowered to 5,000 because every row becomes a group record written
// in one transaction (all or nothing, so the balances always match).
var DefaultLimits = Limits{
	MaxBytes:     10 << 20,
	MaxRows:      min(5000, statement.DefaultLimits.MaxRows),
	MaxColumns:   statement.DefaultLimits.MaxColumns,
	MaxCellRunes: statement.DefaultLimits.MaxCellRunes,
}

// Error is a file that cannot be read as a Splitwise group export. Code is
// stable (clients localize by it); Params carry the values it refers to.
type Error struct {
	Code    string // empty | malformed | not_splitwise | too_large | too_many_rows | too_many_columns | cell_too_long | duplicate_member | no_total_row
	Message string
	Params  map[string]string
}

func (e *Error) Error() string { return e.Message }

func fail(code, msg string, params map[string]string) *Error {
	return &Error{Code: code, Message: msg, Params: params}
}

// Row kinds.
const (
	KindExpense = "expense"
	KindPayment = "payment"
)

// Skip reasons (stable codes).
const (
	SkipZero              = "zero_row"            // every member's net is zero
	SkipUnknownCurrency   = "unknown_currency"    // not an ISO 4217 code Montra knows
	SkipInvalidDate       = "invalid_date"        // not YYYY-MM-DD
	SkipInvalidAmount     = "invalid_amount"      // cost or a member cell is not a number in the row's currency
	SkipUnbalanced        = "unbalanced"          // the members' nets do not add up to zero
	SkipPaymentShape      = "payment_shape"       // a payment that is not one payer and one payee for the same amount
	SkipMalformed         = "malformed_row"       // the row has a different number of cells than the header
	SkipConvertedTooSmall = "converted_too_small" // converts to less than the group currency's smallest unit
)

// Row is one expense or payment of the file.
type Row struct {
	Line        int    // 1-based record number in the file (header = 1)
	Date        string // YYYY-MM-DD (empty when invalid)
	Description string
	Category    string
	Cost        int64 // minor units of Currency (0 when invalid)
	Currency    string
	Nets        []int64 // per member (File.Members order): paid − owed, minor units
	Kind        string  // expense | payment
	Skip        string  // empty, or a skip reason
	Fingerprint string  // stable identity of the row (see fingerprint)
}

// Total is a "Total balance" row: each member's balance in one currency.
type Total struct {
	Line     int
	Currency string
	Nets     []int64
}

// File is a parsed Splitwise group export.
type File struct {
	Version string
	Members []string // display names from the header, as written
	Rows    []Row
	Totals  []Total // one per currency, in file order
	// SkippedTotals are Total balance rows in a currency Montra does not
	// know; their rows are skipped too.
	SkippedTotals []string
}

var header = []string{"date", "description", "category", "cost", "currency"}

// Parse reads a Splitwise group CSV export: a header (Date, Description,
// Category, Cost, Currency, then one column per member), one row per
// expense or payment where each member cell is that member's net for the
// row (paid − owed), and a final "Total balance" row per currency. It
// accepts a UTF-8 BOM, CRLF or LF line ends, quoted fields, blank lines,
// thousands separators and negative zero. Rows it cannot use are kept with
// a skip reason; a file it cannot read at all is an *Error.
func Parse(data []byte, lim Limits) (*File, error) {
	if lim.MaxBytes > 0 && len(data) > lim.MaxBytes {
		return nil, fail("too_large", fmt.Sprintf("Splitwise exports may be at most %d MB.", lim.MaxBytes>>20),
			map[string]string{"max_bytes": strconv.Itoa(lim.MaxBytes)})
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fail("empty", "The file is empty.", nil)
	}
	if !utf8.Valid(data) {
		return nil, fail("malformed", "The file is not UTF-8 text. Export the group again from Splitwise as CSV.", nil)
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	f := &File{Version: ParserVersion}
	var cols int
	seen := map[string]int{} // fingerprint base → occurrences so far
	totals := map[string]bool{}
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fail("malformed", "The file is not a readable CSV export.", nil)
		}
		line, _ := r.FieldPos(0)
		if blank(rec) {
			continue
		}
		for _, c := range rec {
			if lim.MaxCellRunes > 0 && utf8.RuneCountInString(c) > lim.MaxCellRunes {
				return nil, fail("cell_too_long", fmt.Sprintf("A cell on line %d is longer than %d characters.", line, lim.MaxCellRunes),
					map[string]string{"line": strconv.Itoa(line), "max": strconv.Itoa(lim.MaxCellRunes)})
			}
		}
		if f.Members == nil {
			if err := f.readHeader(rec, lim); err != nil {
				return nil, err
			}
			cols = len(header) + len(f.Members)
			continue
		}
		if strings.EqualFold(strings.TrimSpace(at(rec, 1)), "Total balance") {
			cur := strings.ToUpper(strings.TrimSpace(at(rec, 4)))
			if !currency.Valid(cur) {
				f.SkippedTotals = append(f.SkippedTotals, cur)
				continue
			}
			if totals[cur] {
				return nil, fail("malformed", "The file has two Total balance rows for "+cur+".", map[string]string{"currency": cur})
			}
			nets, ok := parseNets(rec, cols, cur)
			if !ok {
				return nil, fail("malformed", fmt.Sprintf("The Total balance row on line %d cannot be read.", line),
					map[string]string{"line": strconv.Itoa(line)})
			}
			totals[cur] = true
			f.Totals = append(f.Totals, Total{Line: line, Currency: cur, Nets: nets})
			continue
		}
		if lim.MaxRows > 0 && len(f.Rows) >= lim.MaxRows {
			return nil, fail("too_many_rows", fmt.Sprintf("Splitwise exports may have at most %d rows; export a shorter period.", lim.MaxRows),
				map[string]string{"max": strconv.Itoa(lim.MaxRows)})
		}
		row := readRow(rec, cols, line)
		if row.Skip != SkipMalformed {
			base := fingerprintBase(f.Members, row)
			row.Fingerprint = fingerprint(base, seen[base])
			seen[base]++
		}
		f.Rows = append(f.Rows, row)
	}
	if f.Members == nil {
		return nil, fail("empty", "The file has no header row.", nil)
	}
	if len(f.Totals) == 0 {
		return nil, fail("no_total_row", "The file has no Total balance row. Export the whole group from Splitwise (Export as spreadsheet).", nil)
	}
	return f, nil
}

func (f *File) readHeader(rec []string, lim Limits) error {
	if len(rec) < len(header)+1 {
		return fail("not_splitwise", "This is not a Splitwise group export: the header must be Date, Description, Category, Cost, Currency and the members.", nil)
	}
	for i, h := range header {
		if !strings.EqualFold(strings.TrimSpace(rec[i]), h) {
			return fail("not_splitwise", "This is not a Splitwise group export: the header must be Date, Description, Category, Cost, Currency and the members.", nil)
		}
	}
	// Trailing empty header cells (a trailing comma) are not members.
	end := len(rec)
	for end > len(header) && strings.TrimSpace(rec[end-1]) == "" {
		end--
	}
	if lim.MaxColumns > 0 && end > lim.MaxColumns {
		return fail("too_many_columns", fmt.Sprintf("Splitwise exports may have at most %d members.", lim.MaxColumns-len(header)),
			map[string]string{"max": strconv.Itoa(lim.MaxColumns - len(header))})
	}
	seen := map[string]bool{}
	for _, c := range rec[len(header):end] {
		name := strings.TrimSpace(c)
		if name == "" {
			return fail("not_splitwise", "A member column in the header has no name.", nil)
		}
		k := NormalizeName(name)
		if seen[k] {
			return fail("duplicate_member", "Two member columns are both called "+name+".", map[string]string{"name": name})
		}
		seen[k] = true
		f.Members = append(f.Members, name)
	}
	if len(f.Members) == 0 {
		return fail("not_splitwise", "The header lists no members.", nil)
	}
	return nil
}

func blank(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func at(rec []string, i int) string {
	if i < len(rec) {
		return rec[i]
	}
	return ""
}

// cellsFit reports whether a record has the header's cells (cols: the five
// fixed columns plus the members); trailing empty cells are ignored.
func cellsFit(rec []string, cols int) bool {
	if len(rec) < cols {
		return false
	}
	for _, c := range rec[cols:] {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func parseNets(rec []string, cols int, cur string) ([]int64, bool) {
	if !cellsFit(rec, cols) {
		return nil, false
	}
	nets := make([]int64, cols-len(header))
	for i := range nets {
		v, err := ParseAmount(rec[len(header)+i], cur)
		if err != nil {
			return nil, false
		}
		nets[i] = v
	}
	return nets, true
}

func readRow(rec []string, cols, line int) Row {
	row := Row{Line: line, Description: strings.TrimSpace(at(rec, 1)), Category: strings.TrimSpace(at(rec, 2)),
		Currency: strings.ToUpper(strings.TrimSpace(at(rec, 4))), Kind: KindExpense}
	if strings.EqualFold(row.Category, "Payment") {
		row.Kind = KindPayment
	}
	if !cellsFit(rec, cols) {
		row.Skip = SkipMalformed
		return row
	}
	if d, ok := parseDate(at(rec, 0)); ok {
		row.Date = d
	}
	if !currency.Valid(row.Currency) {
		row.Skip = SkipUnknownCurrency
		return row
	}
	nets, ok := parseNets(rec, cols, row.Currency)
	if !ok {
		row.Skip = SkipInvalidAmount
		return row
	}
	row.Nets = nets
	cost, err := ParseAmount(at(rec, 3), row.Currency)
	switch {
	case err != nil && row.Kind == KindExpense:
		row.Skip = SkipInvalidAmount
		return row
	case err != nil || (cost < 0 && row.Kind == KindPayment):
		cost = 0 // a payment's cost is not used
	}
	// An expense may have a negative cost: Splitwise exports a refund that
	// way (the members' nets are reversed). It is rebuilt like any other
	// row (Reconstruct: a balance-preserving entry, the cost in the note).
	row.Cost = cost
	switch {
	case row.Date == "":
		row.Skip = SkipInvalidDate
	case allZero(nets):
		row.Skip = SkipZero
	case sum(nets) != 0:
		row.Skip = SkipUnbalanced
	case row.Kind == KindPayment && !paymentShape(nets):
		row.Skip = SkipPaymentShape
	}
	return row
}

func parseDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) > 10 && (s[10] == ' ' || s[10] == 'T') {
		s = s[:10]
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Year() < 1900 || t.Year() > 2999 {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

// ParseAmount reads a Splitwise number in minor units of cur: an optional
// sign ("-", "+" or the Unicode minus), digits with optional thousands
// separators (1,234.56) and up to the currency's decimals. Negative zero is
// zero. An empty cell is zero (Splitwise leaves members who were not part of
// a row empty in some exports).
func ParseAmount(s, cur string) (int64, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, nil
	}
	s = strings.Replace(s, "−", "-", 1)
	sign := ""
	if s[0] == '-' || s[0] == '+' {
		sign, s = s[:1], strings.TrimSpace(s[1:])
	}
	if strings.Contains(s, ",") {
		intPart, frac, hasDot := strings.Cut(s, ".")
		groups := strings.Split(intPart, ",")
		for i, g := range groups {
			if g == "" || len(g) > 3 || (i > 0 && len(g) != 3) {
				return 0, money.ErrInvalidAmount
			}
		}
		s = strings.Join(groups, "")
		if hasDot {
			s += "." + frac
		}
	}
	v, err := money.Parse(sign+s, cur, money.ParseOptions{AllowNegative: true, AllowZero: true})
	if err != nil {
		return 0, err
	}
	return v, nil // money.Parse already folds -0 into 0
}

func allZero(v []int64) bool {
	for _, x := range v {
		if x != 0 {
			return false
		}
	}
	return true
}

func sum(v []int64) int64 {
	var s int64
	for _, x := range v {
		s += x // each |x| ≤ money.MaxMinor and at most MaxColumns members: no overflow
	}
	return s
}

func paymentShape(nets []int64) bool {
	pos, neg := 0, 0
	for _, x := range nets {
		switch {
		case x > 0:
			pos++
		case x < 0:
			neg++
		}
	}
	return pos == 1 && neg == 1
}

// NormalizeName folds a display name for comparisons: surrounding and
// repeated spaces removed, case folded.
func NormalizeName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// fingerprintBase identifies a row's content: date, description, category,
// cost, currency and every non-zero member net by (normalized) name, so the
// same row in a later export of the same group is recognised even if the
// member columns are in another order.
func fingerprintBase(members []string, r Row) string {
	type mn struct {
		name string
		net  int64
	}
	var ms []mn
	for i, n := range r.Nets {
		if n != 0 && i < len(members) {
			ms = append(ms, mn{NormalizeName(members[i]), n})
		}
	}
	sort.Slice(ms, func(a, b int) bool { return ms[a].name < ms[b].name })
	var b strings.Builder
	fmt.Fprintf(&b, "%s\x1f%s\x1f%s\x1f%d\x1f%s", r.Date, NormalizeName(r.Description), NormalizeName(r.Category), r.Cost, r.Currency)
	for _, m := range ms {
		fmt.Fprintf(&b, "\x1f%s=%d", m.name, m.net)
	}
	return b.String()
}

// fingerprint is the row's identity: its content plus how many identical
// rows came before it in the file (two coffees on the same day are two
// records).
func fingerprint(base string, occurrence int) string {
	h := sha256.Sum256([]byte("splitwise-row-v1\x1e" + base + "\x1e" + strconv.Itoa(occurrence)))
	return hex.EncodeToString(h[:])
}

// FileHash is the hex SHA-256 of the file's bytes.
func FileHash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
