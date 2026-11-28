package statement

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/ledongthuc/pdf"

	"montra/backend/internal/domain/statement/pdfgen"
)

var pdfBase = time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)

// pdfRows parses a PDF, applies the suggested mapping and returns the
// normalized rows (by row number) and the row errors.
func pdfRows(t *testing.T, data []byte) (*Table, Suggestion, []NumberedRow, map[int]*RowError) {
	t.Helper()
	tb := mustParse(t, data, "pdf")
	if tb.Format != "pdf" || tb.ParserVersion != PDFParserVersion || tb.HeaderRow != 0 {
		t.Fatalf("table meta = %+v", tb)
	}
	sg := Suggest(tb)
	if !sg.Complete {
		t.Fatalf("mapping incomplete: %+v notes %v header %v", sg.Mapping, sg.Notes, tb.Rows[0])
	}
	ok, bad := normalizeAll(t, tb, sg.Mapping, "INR")
	return tb, sg, ok, bad
}

func noteCodes(notes []Note) []string {
	out := make([]string, len(notes))
	for i, n := range notes {
		out[i] = n.Code
	}
	return out
}

func hasCode(codes []string, want string) bool {
	for _, c := range codes {
		if c == want {
			return true
		}
	}
	return false
}

type wantRow struct {
	date    string
	minor   int64
	dir     string
	balance int64
	desc    string // substring
}

func checkRows(t *testing.T, rows []NumberedRow, want []wantRow) {
	t.Helper()
	if len(rows) != len(want) {
		for _, r := range rows {
			t.Logf("row %d: %s %d %s bal=%v %q", r.Number, r.Row.Date.Format("2006-01-02"), r.Row.AmountMinor, r.Row.Direction, r.Row.Balance, r.Row.Description)
		}
		t.Fatalf("got %d rows, want %d", len(rows), len(want))
	}
	for i, w := range want {
		r := rows[i].Row
		if r.Date.Format("2006-01-02") != w.date || r.AmountMinor != w.minor || r.Direction != w.dir {
			t.Errorf("row %d = %s %d %s, want %s %d %s", rows[i].Number, r.Date.Format("2006-01-02"), r.AmountMinor, r.Direction, w.date, w.minor, w.dir)
		}
		if w.balance != 0 && (r.Balance == nil || *r.Balance != w.balance) {
			t.Errorf("row %d balance = %v, want %d", rows[i].Number, r.Balance, w.balance)
		}
		if !strings.Contains(r.Description, w.desc) {
			t.Errorf("row %d description %q lacks %q", rows[i].Number, r.Description, w.desc)
		}
	}
}

func TestPDFSBILikeDebitCreditColumnsWrappedNarrationAndOpeningBalance(t *testing.T) {
	tb, sg, rows, bad := pdfRows(t, pdfgen.SBILike(pdfBase, pdfgen.Options{}))
	if got := tb.Rows[0]; strings.Join(got, "|") != "Txn Date|Value Date|Description|Ref No./Cheque No.|Debit|Credit|Balance" {
		t.Fatalf("header = %q", got)
	}
	m := sg.Mapping
	if m.DateColumn != 0 || m.DateFormat != "DD MMM YYYY" || m.DebitColumn == nil || *m.DebitColumn != 4 || m.CreditColumn == nil || *m.CreditColumn != 5 ||
		m.BalanceColumn == nil || *m.BalanceColumn != 6 || m.ReferenceColumn == nil || *m.ReferenceColumn != 3 {
		t.Fatalf("mapping = %+v", m)
	}
	d := func(n int) string { return pdfBase.AddDate(0, 0, -n).Format("2006-01-02") }
	checkRows(t, rows, []wantRow{
		{d(9), 125050, "outflow", 4874950, "TO TRANSFER-UPI/DR/51011234 5678/GROCER MART WEEKLY SHOP/HDFC/grocer@okbank/Pay ment for groceries"},
		{d(8), 6000000, "inflow", 10874950, "ACME WIDGETS PVT LTD"},
		{d(5), 200000, "outflow", 10674950, "ATM WDL"},
		{d(2), 35000, "inflow", 10709950, "REFUND ONLINE STORE ORDER 77213"},
	})
	// The opening balance line is a row of its own (visible, invalid), not dropped.
	if len(bad) != 1 || bad[2] == nil || bad[2].Code != "missing_date" || tb.Rows[1][2] != "Opening Balance" || tb.Rows[1][6] != "50,000.00" {
		t.Fatalf("opening balance row: bad=%v row=%v", bad, tb.Rows[1])
	}
	if rows[0].Row.Reference != "UPI-510112345678" {
		t.Fatalf("reference = %q", rows[0].Row.Reference)
	}
	totals, err := ComputeTotals(rows)
	if err != nil || totals.BalanceCheck != "ok" || *totals.OpeningBalance != 5000000 || *totals.ClosingBalance != 10709950 {
		t.Fatalf("totals = %+v %v", totals, err)
	}
	codes := noteCodes(sg.Notes)
	if codes[0] != NotePDFTextLayer || codes[1] != NotePDFTableDetectedByHeader || !hasCode(codes, NotePDFRowsJoined) || hasCode(codes, NotePDFBalanceColumnUsedForSign) {
		t.Fatalf("notes = %v", codes)
	}
	for _, n := range sg.Notes {
		if n.Code == NotePDFRowsJoined && n.Params["joined_lines"] == "" || n.Code == NotePDFTableDetectedByHeader && n.Params["header_page"] != "1" {
			t.Fatalf("note params = %+v", n)
		}
	}
	// Title lines and footers never become rows.
	for _, r := range tb.Rows {
		if j := strings.Join(r, " "); strings.Contains(j, "Account No") || strings.Contains(j, "Page 1") || strings.Contains(j, "Fictional Bank") {
			t.Fatalf("noise row %v", r)
		}
	}
}

func TestPDFHDFCLikeTwoLineHeaderAndRepeatedHeaderAcrossPages(t *testing.T) {
	for _, opt := range []pdfgen.Options{{}, {Compress: true}, {NoWidths: true}} {
		tb, sg, rows, bad := pdfRows(t, pdfgen.HDFCLike(pdfBase, opt))
		if got := tb.Rows[0]; strings.Join(got, "|") != "Date|Narration|Chq./Ref.No.|Value Dt|Withdrawal Amt.|Deposit Amt.|Closing Balance" {
			t.Fatalf("%+v header = %q", opt, got)
		}
		if sg.Mapping.DateFormat != "DD/MM/YY" || sg.Mapping.DebitColumn == nil || *sg.Mapping.DebitColumn != 4 || *sg.Mapping.CreditColumn != 5 {
			t.Fatalf("%+v mapping = %+v", opt, sg.Mapping)
		}
		if len(bad) != 0 || len(rows) != 45 {
			t.Fatalf("%+v rows=%d bad=%v", opt, len(rows), bad)
		}
		if rows[0].Row.AmountMinor != 7500000 || rows[0].Row.Direction != "inflow" || rows[44].Row.AmountMinor != 10000 || rows[44].Row.Direction != "outflow" ||
			*rows[44].Row.Balance != 12060000 || !strings.HasPrefix(rows[44].Row.Description, "UPI-CHAI POINT") {
			t.Fatalf("%+v rows = %+v ... %+v", opt, rows[0].Row, rows[44].Row)
		}
		totals, err := ComputeTotals(rows)
		if err != nil || totals.BalanceCheck != "ok" || totals.ChronologicalHint != "ascending" {
			t.Fatalf("%+v totals = %+v %v", opt, totals, err)
		}
		if tb.Encoding != "utf-8" || len(tb.Rows) != 46 {
			t.Fatalf("%+v table rows = %d", opt, len(tb.Rows))
		}
	}
}

func TestPDFICICILikeSingleAmountWithDrCrSuffix(t *testing.T) {
	_, sg, rows, bad := pdfRows(t, pdfgen.ICICILike(pdfBase, pdfgen.Options{}))
	if sg.Mapping.AmountColumn == nil || *sg.Mapping.AmountColumn != 2 || sg.Mapping.DateFormat != "DD-MM-YY" || len(bad) != 0 {
		t.Fatalf("mapping = %+v bad=%v", sg.Mapping, bad)
	}
	d := func(n int) string { return pdfBase.AddDate(0, 0, -n).Format("2006-01-02") }
	checkRows(t, rows, []wantRow{
		{d(7), 125050, "outflow", 4874950, "GROCER MART"},
		{d(6), 7500000, "inflow", 12374950, "SALARY"},
		{d(1), 49900, "outflow", 12325050, "STREAM SERVICE"},
	})
	codes := noteCodes(sg.Notes)
	if hasCode(codes, NotePDFBalanceColumnUsedForSign) || hasCode(codes, NotePDFCreditSuffixUsedForSign) {
		t.Fatalf("explicit Dr/Cr must not trigger derived signs: %v", codes)
	}
}

func TestPDFCardLikeCreditSuffixAndParenthesisedReversal(t *testing.T) {
	_, sg, rows, bad := pdfRows(t, pdfgen.CardLike(pdfBase, pdfgen.Options{}))
	if sg.Mapping.DateColumn != 0 || sg.Mapping.DateFormat != "DD/MM/YYYY" || sg.Mapping.AmountColumn == nil || *sg.Mapping.AmountColumn != 3 ||
		sg.Mapping.SignConvention != SignPositiveIsOutflow || len(bad) != 0 {
		t.Fatalf("mapping = %+v bad=%v", sg.Mapping, bad)
	}
	d := func(n int) string { return pdfBase.AddDate(0, 0, -n).Format("2006-01-02") }
	checkRows(t, rows, []wantRow{
		{d(12), 249900, "outflow", 0, "ONLINE STORE ORDER"},
		{d(9), 1500000, "inflow", 0, "PAYMENT RECEIVED"},
		{d(5), 35000, "inflow", 0, "REVERSAL"},
		{d(2), 119900, "outflow", 0, "STREAM SERVICE"},
	})
	if !hasCode(noteCodes(sg.Notes), NotePDFCreditSuffixUsedForSign) {
		t.Fatalf("notes = %v", noteCodes(sg.Notes))
	}
}

func TestPDFBalanceColumnDerivesSign(t *testing.T) {
	tb, sg, rows, bad := pdfRows(t, pdfgen.BalanceSignLike(pdfBase, pdfgen.Options{}))
	if len(bad) != 1 || bad[2] == nil || bad[2].Code != "missing_date" || sg.Mapping.SignConvention != SignNegativeIsOutflow {
		t.Fatalf("bad=%v mapping=%+v", bad, sg.Mapping)
	}
	d := func(n int) string { return pdfBase.AddDate(0, 0, -n).Format("2006-01-02") }
	checkRows(t, rows, []wantRow{
		{d(6), 125050, "outflow", 4874950, "GROCER"},
		{d(4), 6000000, "inflow", 10874950, "SALARY"},
		{d(1), 200000, "outflow", 10674950, "ATM"},
	})
	if tb.Rows[2][2] != "-1,250.50" || tb.Rows[3][2] != "60,000.00" || tb.Rows[4][2] != "-2,000.00" || !hasCode(noteCodes(sg.Notes), NotePDFBalanceColumnUsedForSign) {
		t.Fatalf("rows = %v notes = %v", tb.Rows, noteCodes(sg.Notes))
	}
	for _, n := range sg.Notes {
		if n.Code == NotePDFBalanceColumnUsedForSign && n.Params["unsigned_rows"] != "0" {
			t.Fatalf("note = %+v", n)
		}
	}
}

func TestPDFFailureCodes(t *testing.T) {
	cases := []struct {
		name, code string
		data       []byte
		lim        Limits
	}{
		{"scanned image", "pdf_no_text_layer", pdfgen.Scanned(), DefaultLimits},
		{"encrypted", "pdf_encrypted", pdfgen.Encrypted(pdfBase, "secret"), DefaultLimits},
		{"letter without table", "pdf_table_not_found", pdfgen.Letter(), DefaultLimits},
		{"too many pages", "pdf_too_many_pages", pdfgen.ManyPages(61), DefaultLimits},
		{"not a pdf", "malformed", []byte("%PDF-1.4\nhello"), DefaultLimits},
		{"minimal without xref", "malformed", []byte("%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n"), DefaultLimits},
		{"decompression bomb", "too_large", pdfgen.Build([]pdfgen.Page{{Texts: []pdfgen.Text{{X: 40, Y: 800, S: "Date Debit Credit Balance"}}, Padding: 3 << 20}},
			pdfgen.Options{Compress: true}), Limits{MaxRows: 100, MaxColumns: 10, MaxCellRunes: 100, MaxPDFUncompressed: 1 << 20}},
		{"too many rows", "too_many_rows", pdfgen.HDFCLike(pdfBase, pdfgen.Options{}), Limits{MaxRows: 10, MaxColumns: 64, MaxCellRunes: 100}},
	}
	for _, c := range cases {
		_, err := Parse(c.data, "pdf", c.lim)
		if err == nil || codeOf(err) != c.code {
			t.Errorf("%s: err = %v, want %s", c.name, err, c.code)
		}
	}
	// The encrypted fixture is a real PDF 1.4 encryption: the reader opens it with the password.
	enc := pdfgen.Encrypted(pdfBase, "secret")
	r, err := pdf.NewReaderEncrypted(bytes.NewReader(enc), int64(len(enc)), func() func() string {
		tried := false
		return func() string {
			if tried {
				return ""
			}
			tried = true
			return "secret"
		}
	}())
	if err != nil || r.NumPage() != 1 {
		t.Fatalf("encrypted fixture with its password: %v", err)
	}
	if _, err := Parse([]byte("x"), "pdf", DefaultLimits); err == nil || codeOf(err) != "malformed" {
		t.Fatalf("junk = %v", err)
	}
	// 60 pages is still within the limit.
	if _, err := Parse(pdfgen.ManyPages(60), "pdf", DefaultLimits); codeOf(err) != "pdf_table_not_found" {
		t.Fatalf("60 pages = %v", err)
	}
}

func TestPDFHelpers(t *testing.T) {
	for s, want := range map[string]int64{"1,23,456.78": 12345678, "(350.00)": -35000, "1,250.50 Dr": -125050, "75,000.00 Cr": 7500000, "Rs. 12": 1200, "-2,000.00": -200000} {
		if got, ok := minorOf(s); !ok || got != want {
			t.Errorf("minorOf(%q) = %d %v, want %d", s, got, ok, want)
		}
	}
	for _, s := range []string{"abc", "1.234", "", "01/04/2026"} {
		if _, ok := minorOf(s); ok {
			t.Errorf("minorOf(%q) accepted", s)
		}
	}
	for s, want := range map[string]bool{"1,23,456.78": true, "(350.00)": true, "499.00 Dr": true, "Rs. 1,000": true, "UPI123": false, "01/04/2026": false, "-": false, "50000": true} {
		if looksAmount(s) != want {
			t.Errorf("looksAmount(%q) = %v", s, !want)
		}
	}
	for s, want := range map[string]string{"Txn Date": colDate, "Value Dt": colValueDate, "Withdrawal Amt.": colDebit, "Deposit Amt.": colCredit, "Amount (INR)": colAmount,
		"Closing Balance": colBalance, "Chq./Ref.No.": colRef, "Narration": colDesc, "Dr/Cr": colIndicator, "Sr No": colOther, "Transaction Remarks": colDesc} {
		if got := headerClass(s); got != want {
			t.Errorf("headerClass(%q) = %q, want %q", s, got, want)
		}
	}
	if pdfgen.Indian(12345678) != "1,23,456.78" || pdfgen.Indian(99900) != "999.00" || pdfgen.Indian(100000) != "1,000.00" {
		t.Fatalf("Indian grouping: %s %s %s", pdfgen.Indian(12345678), pdfgen.Indian(99900), pdfgen.Indian(100000))
	}
}
