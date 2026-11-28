package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

const xlsxMIME = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// xlsxEscape escapes text for an XML element body.
func xlsxEscape(t *testing.T, s string) string {
	t.Helper()
	var b strings.Builder
	if err := xml.EscapeText(&b, []byte(s)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// xlsxBook builds a minimal Office Open XML workbook by hand so formula
// cells carry a cached <v> value (as Excel saves them). Parts are stored
// uncompressed: the upload sniffer refuses archives that expand too much.
// Styles: 0 general, 1 built-in date format 14, 2 custom "dd/mm/yyyy".
func xlsxBook(t *testing.T, shared []string, sheetRows string) []byte {
	t.Helper()
	var sst strings.Builder
	fmt.Fprintf(&sst, `<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="%d" uniqueCount="%d">`, len(shared), len(shared))
	for _, s := range shared {
		sst.WriteString(`<si><t xml:space="preserve">` + xlsxEscape(t, s) + `</t></si>`)
	}
	sst.WriteString(`</sst>`)
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`</Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<workbook ` + ns + ` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="Statement" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>` +
			`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`</Relationships>`},
		{"xl/styles.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<styleSheet ` + ns + `><numFmts count="1"><numFmt numFmtId="164" formatCode="dd/mm/yyyy"/></numFmts>` +
			`<cellXfs count="3"><xf numFmtId="0"/><xf numFmtId="14" applyNumberFormat="1"/><xf numFmtId="164" applyNumberFormat="1"/></cellXfs></styleSheet>`},
		{"xl/sharedStrings.xml", sst.String()},
		{"xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<worksheet ` + ns + `><sheetData>` + sheetRows + `</sheetData></worksheet>`},
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, p := range parts {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(p.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// excelSerial is the 1900-system serial number of a calendar day.
func excelSerial(d time.Time) int {
	return int(time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC).
		Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

func startXLSXImport(t *testing.T, s *apitest.Server, c *apitest.Client, acct string, book []byte) map[string]any {
	t.Helper()
	fid := uploadFile(t, c, "statement_import", "statement.xlsx", xlsxMIME, book)
	b := c.Do(t, http.MethodPost, "/imports", map[string]any{"account_id": acct, "file_id": fid}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()
	if b["source_format"] != "xlsx" || b["status"] != "uploaded" {
		t.Fatalf("new xlsx import = %v", b)
	}
	s.RunJobs(t)
	return batch(t, c, b["id"].(string))
}

func rowByNumber(rows []map[string]any) map[int]map[string]any {
	out := map[int]map[string]any{}
	for _, r := range rows {
		out[int(r["row_number"].(float64))] = r
	}
	return out
}

func TestXLSXImportEndToEnd(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "xlsximporter"))
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"opening_date": today.AddDate(0, -2, 0).Format(day)})["id"].(string)
	d := func(n int) time.Time { return today.AddDate(0, 0, -n) }

	const evil = `=HYPERLINK("http://evil.example","x")`
	// Shared strings: 0 Date, 1 Description, 2 Amount, 3 Grocer, 4 Salary,
	// 5 the formula-injection text (a plain string cell), 6 abc, 7 Bookstore, 8 No date.
	shared := []string{"Date", "Description", "Amount", "Grocer weekly shop", "Salary ACME", evil, "abc", "Bookstore", "No date row"}
	sheet := fmt.Sprintf(
		`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c></row>`+
			// Serial date with the built-in date format 14.
			`<row r="2"><c r="A2" s="1"><v>%d</v></c><c r="B2" t="s"><v>3</v></c><c r="C2"><v>-1250.5</v></c></row>`+
			// Serial date with a time fraction and a custom date format.
			`<row r="3"><c r="A3" s="2"><v>%d.75</v></c><c r="B3" t="s"><v>4</v></c><c r="C3"><v>60000</v></c></row>`+
			// Formula cells: the cached values are used, never the formulas.
			`<row r="4"><c r="A4" s="1"><v>%d</v></c><c r="B4" t="str"><f>CONCATENATE("Coffee ","house")</f><v>Coffee house</v></c>`+
			`<c r="C4"><f>-(10+2.5)</f><v>-12.5</v></c></row>`+
			// A formula-looking description stored as a plain string.
			`<row r="5"><c r="A5" s="1"><v>%d</v></c><c r="B5" t="s"><v>5</v></c><c r="C5"><v>-99</v></c></row>`+
			// Bad rows: an unparseable amount, then a missing date.
			`<row r="6"><c r="A6" s="1"><v>%d</v></c><c r="B6" t="s"><v>7</v></c><c r="C6" t="s"><v>6</v></c></row>`+
			`<row r="7"><c r="B7" t="s"><v>8</v></c><c r="C7"><v>-5</v></c></row>`,
		excelSerial(d(10)), excelSerial(d(9)), excelSerial(d(8)), excelSerial(d(7)), excelSerial(d(6)))
	book := xlsxBook(t, shared, sheet)

	// Upload → parse job → suggested mapping → preview.
	b := startXLSXImport(t, s, c, acct, book)
	bid := b["id"].(string)
	m := b["mapping"].(map[string]any)
	if b["status"] != "preview_ready" || b["source_format"] != "xlsx" || m["header_row"] != float64(0) || m["date_column"] != float64(0) ||
		m["amount_column"] != float64(2) || m["date_format"] != "YYYY-MM-DD" || fmt.Sprint(m["description_columns"]) != "[1]" {
		t.Fatalf("suggested mapping / status = %v / %v", b["status"], m)
	}
	if b["total_rows"] != float64(6) || b["invalid_rows"] != float64(2) || b["duplicate_rows"] != float64(0) || b["valid_rows"] != float64(4) {
		t.Fatalf("counts = total %v invalid %v dup %v valid %v", b["total_rows"], b["invalid_rows"], b["duplicate_rows"], b["valid_rows"])
	}
	invalid := importRows(t, c, bid, "invalid")
	if len(invalid) != 2 || invalid[0]["row_number"] != float64(6) || invalid[0]["error_code"] != "bad_amount" || invalid[0]["error_field"] != "amount" ||
		invalid[1]["row_number"] != float64(7) || invalid[1]["error_code"] != "missing_date" || invalid[1]["error_field"] != "posted_date" {
		t.Fatalf("row-level errors = %v", invalid)
	}
	ready := rowByNumber(importRows(t, c, bid, "ready"))
	type want struct {
		date        time.Time
		minor       float64
		amount, dir string
		desc        string
	}
	wants := map[int]want{
		2: {d(10), 125050, "1250.50", "outflow", "Grocer weekly shop"},
		3: {d(9), 6000000, "60000.00", "inflow", "Salary ACME"},
		4: {d(8), 1250, "12.50", "outflow", "Coffee house"},
		5: {d(7), 9900, "99.00", "outflow", evil},
	}
	if len(ready) != len(wants) {
		t.Fatalf("ready rows = %v", ready)
	}
	for n, w := range wants {
		r := ready[n]
		amt, _ := r["amount"].(map[string]any)
		if r == nil || r["posted_date"] != w.date.Format(day) || amt["amount_minor"] != w.minor || amt["amount"] != w.amount ||
			amt["currency"] != "INR" || r["direction"] != w.dir || r["description"] != w.desc {
			t.Fatalf("row %d = %v, want %+v", n, r, w)
		}
	}
	// Raw cells are as read: the cached formula results, the serial date
	// rendered as a date, and the formula-like text verbatim.
	if raw := fmt.Sprint(ready[4]["raw"]); raw != fmt.Sprintf("[%s Coffee house -12.5]", d(8).Format(day)) {
		t.Fatalf("formula row raw = %s", raw)
	}
	if raw := ready[5]["raw"].([]any); raw[1] != evil {
		t.Fatalf("formula-like text raw = %v", raw)
	}

	// Confirm; a replay with the same key creates nothing new.
	k, previewVersion := key(), b["version"]
	conf := c.Do(t, http.MethodPost, "/imports/"+bid+"/confirm", map[string]any{"version": previewVersion}, "Idempotency-Key", k).Expect(t, http.StatusAccepted)
	again := c.Do(t, http.MethodPost, "/imports/"+bid+"/confirm", map[string]any{"version": previewVersion}, "Idempotency-Key", k).Expect(t, http.StatusAccepted)
	if conf.Data()["status"] != "confirmed" || again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != bid {
		t.Fatalf("confirm %s / replay %s", conf.Raw, again.Raw)
	}
	s.RunJobs(t)
	b = batch(t, c, bid)
	if b["status"] != "completed" || b["imported_count"] != float64(4) {
		t.Fatalf("after processing = %v (imported %v)", b["status"], b["imported_count"])
	}
	countImported := func() int {
		return workerCount(t, s, `select count(*) from transactions where account_id = $1 and source = 'import' and deleted_at is null`, uuid.MustParse(acct))
	}
	if n := countImported(); n != 4 {
		t.Fatalf("imported transactions = %d", n)
	}
	// A second confirmation (new key) of a finished import is refused.
	if r := c.Do(t, http.MethodPost, "/imports/"+bid+"/confirm", map[string]any{"version": b["version"]}, "Idempotency-Key", key()); r.Status != http.StatusConflict ||
		r.ErrorCode() != "CONFLICT" {
		t.Fatalf("second confirm: %d %s", r.Status, r.Raw)
	}
	// Replaying the original request still answers with the first result;
	// the same key with a different body is refused.
	if r := c.Do(t, http.MethodPost, "/imports/"+bid+"/confirm", map[string]any{"version": b["version"]}, "Idempotency-Key", k); r.Status != http.StatusConflict ||
		r.ErrorCode() != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("reused key, new body: %d %s", r.Status, r.Raw)
	}
	if r := c.Do(t, http.MethodPost, "/imports/"+bid+"/confirm", map[string]any{"version": previewVersion}, "Idempotency-Key", k); r.Status != http.StatusAccepted ||
		r.Headers.Get("Idempotent-Replayed") != "true" || r.Data()["status"] != "confirmed" {
		t.Fatalf("late replay: %d %s", r.Status, r.Raw)
	}
	s.RunJobs(t)
	if n := countImported(); n != 4 {
		t.Fatalf("imported transactions after re-confirm = %d", n)
	}
	if bal := balance(t, c, acct); bal != "108638.00" {
		t.Fatalf("balance = %s", bal)
	}
	// The created transactions carry the exact minor amounts and dates.
	var evilTx string
	for _, r := range importRows(t, c, bid, "imported") {
		n := int(r["row_number"].(float64))
		w := wants[n]
		tx := c.Do(t, http.MethodGet, "/transactions/"+r["transaction_id"].(string), nil).Expect(t, http.StatusOK).Data()
		amt := tx["amount"].(map[string]any)
		typ := map[string]string{"outflow": "expense", "inflow": "income"}[w.dir]
		if tx["source"] != "import" || amt["amount_minor"] != w.minor || amt["amount"] != w.amount || tx["type"] != typ ||
			tx["local_date"] != w.date.Format(day) || tx["description"] != w.desc {
			t.Fatalf("transaction from row %d = %v, want %+v", n, tx, w)
		}
		if n == 5 {
			evilTx = tx["id"].(string)
		}
	}
	if evilTx == "" {
		t.Fatal("formula-like row was not imported")
	}

	// Re-importing the same workbook: every imported row is a duplicate.
	b2 := startXLSXImport(t, s, c, acct, book)
	b2id := b2["id"].(string)
	if b2["status"] != "preview_ready" || b2["previous_import_of_file"] != bid || b2["duplicate_rows"] != float64(4) || b2["invalid_rows"] != float64(2) {
		t.Fatalf("re-import = %v", b2)
	}
	dups := importRows(t, c, b2id, "duplicate")
	if len(dups) != 4 {
		t.Fatalf("re-import duplicates = %v", dups)
	}
	for _, r := range dups {
		if r["error_code"] != "already_imported" {
			t.Fatalf("re-import duplicate = %v", r)
		}
	}
	if rdy := importRows(t, c, b2id, "ready"); len(rdy) != 0 {
		t.Fatalf("re-import ready rows = %v", rdy)
	}
	if r := c.Do(t, http.MethodPost, "/imports/"+b2id+"/confirm", map[string]any{"version": b2["version"]}, "Idempotency-Key", key()); r.ErrorCode() != "DOMAIN_RULE_VIOLATION" ||
		!strings.Contains(string(r.Raw), "no_rows") {
		t.Fatalf("confirm of an all-duplicate re-import: %d %s", r.Status, r.Raw)
	}
	if n := countImported(); n != 4 {
		t.Fatalf("imported transactions after re-import = %d", n)
	}

	// CSV export neutralizes the formula-like description (render.SafeCell
	// prefixes an apostrophe); the stored text stays verbatim.
	rep := reportOf(t, s, c, map[string]any{"report_type": "transactions", "format": "csv"})
	if rep["status"] != "completed" {
		t.Fatalf("csv report = %v", rep)
	}
	body := bytes.TrimPrefix(download(t, s, c, rep["id"].(string)), []byte{0xEF, 0xBB, 0xBF})
	cr := csv.NewReader(bytes.NewReader(body))
	cr.FieldsPerRecord = -1
	recs, err := cr.ReadAll()
	if err != nil {
		t.Fatalf("csv: %v\n%s", err, body)
	}
	neutralized := false
	for _, rec := range recs {
		for _, cell := range rec {
			if cell == evil {
				t.Fatalf("formula exported unneutralized: %q", rec)
			}
			if cell == "'"+evil {
				neutralized = true
			}
		}
	}
	if !neutralized {
		t.Fatalf("csv lacks the neutralized description:\n%s", body)
	}
	if tx := c.Do(t, http.MethodGet, "/transactions/"+evilTx, nil).Expect(t, http.StatusOK).Data(); tx["description"] != evil {
		t.Fatalf("stored description = %v", tx["description"])
	}

	// Another user sees none of it.
	other, _ := s.Login(t, s.Register(t, "xlsxsnoop"))
	for _, id := range []string{bid, b2id} {
		other.Do(t, http.MethodGet, "/imports/"+id, nil).Expect(t, http.StatusNotFound)
		other.Do(t, http.MethodGet, "/imports/"+id+"/rows", nil).Expect(t, http.StatusNotFound)
		other.Do(t, http.MethodGet, "/imports/"+id+"/rows?status=invalid", nil).Expect(t, http.StatusNotFound)
		other.Do(t, http.MethodPost, "/imports/"+id+"/confirm", map[string]any{"version": b2["version"]}, "Idempotency-Key", key()).
			Expect(t, http.StatusNotFound)
	}
	other.Do(t, http.MethodPatch, "/imports/"+bid+"/rows/"+invalid[0]["id"].(string), map[string]any{"decision": "skip"}).Expect(t, http.StatusNotFound)
	if l := other.Do(t, http.MethodGet, "/imports", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("other user's import list = %v", l)
	}
}
