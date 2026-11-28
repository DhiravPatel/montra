package api_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/ai"
	"montra/backend/internal/ai/llm"
	"montra/backend/internal/domain/statement/pdfgen"
	"montra/backend/internal/testutil/apitest"
)

// startPDFImport uploads a PDF statement and creates the import.
func startPDFImport(t *testing.T, s *apitest.Server, c *apitest.Client, acct string, pdf []byte, allowAI bool) map[string]any {
	t.Helper()
	fid := uploadFile(t, c, "statement_import", "statement.pdf", "application/pdf", pdf)
	body := map[string]any{"account_id": acct, "file_id": fid}
	if allowAI {
		body["allow_ai_extraction"] = true
	}
	b := c.Do(t, http.MethodPost, "/imports", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	if b["status"] != "uploaded" || b["source_format"] != "pdf" {
		t.Fatalf("pdf import created = %v", b)
	}
	s.RunJobs(t)
	return batch(t, c, b["id"].(string))
}

func codesOf(b map[string]any) []string {
	var out []string
	for _, c := range b["mapping_note_codes"].([]any) {
		out = append(out, c.(string))
	}
	return out
}

func pdfAccount(t *testing.T, c *apitest.Client, name string) string {
	t.Helper()
	return createAccount(t, c, map[string]any{"name": name, "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"opening_date": time.Now().AddDate(0, -3, 0).Format(day)})["id"].(string)
}

// wirePDFFake installs a scripted model on both processes and the AI
// statement reader, so the test can prove the text path never calls it.
func wirePDFFake(s *apitest.Server) *fakeLLM {
	fake := newFake()
	s.Svcs.AI.Provider = fake
	s.WorkerSvcs.AI.Provider = fake
	s.Svcs.Imports.PDF = ai.StatementReader{AI: s.Svcs.AI}
	s.WorkerSvcs.Imports.PDF = ai.StatementReader{AI: s.WorkerSvcs.AI}
	return fake
}

func TestPDFStatementImportTextLayerEndToEnd(t *testing.T) {
	s := apitest.New(t, nil)
	fake := wirePDFFake(s)
	c, _ := s.Login(t, s.Register(t, "pdfimporter"))
	acct := pdfAccount(t, c, "Fictional Bank")
	today := time.Now()
	pdf := pdfgen.SBILike(today, pdfgen.Options{Compress: true})
	// allow_ai_extraction is set, yet a readable text layer never reaches the model.
	b := startPDFImport(t, s, c, acct, pdf, true)
	bid := b["id"].(string)
	if b["status"] != "preview_ready" || b["parser_version"] != "pdf-text-1" {
		t.Fatalf("batch = %v", b)
	}
	codes := strings.Join(codesOf(b), " ")
	if !strings.HasPrefix(codes, "pdf_text_layer pdf_table_detected_by_header") || !strings.Contains(codes, "pdf_rows_joined") || strings.Contains(codes, "pdf_read_by_ai") {
		t.Fatalf("note codes = %s", codes)
	}
	params := b["mapping_note_params"].(map[string]any)
	if params["header_page"] != "1" || params["joined_lines"] == nil {
		t.Fatalf("note params = %v", params)
	}
	notes := strings.Join(toStrings(b["mapping_notes"].([]any)), " | ")
	if !strings.Contains(notes, "text layer") || !strings.Contains(notes, "Txn Date, Value Date, Description") {
		t.Fatalf("notes = %s", notes)
	}
	if b["total_rows"] != float64(5) || b["valid_rows"] != float64(4) || b["invalid_rows"] != float64(1) || b["duplicate_rows"] != float64(0) {
		t.Fatalf("counts = total %v valid %v invalid %v dup %v", b["total_rows"], b["valid_rows"], b["invalid_rows"], b["duplicate_rows"])
	}
	m := b["mapping"].(map[string]any)
	if m["date_format"] != "DD MMM YYYY" || m["debit_column"] != float64(4) || m["credit_column"] != float64(5) || m["balance_column"] != float64(6) {
		t.Fatalf("mapping = %v", m)
	}
	totals := b["totals"].(map[string]any)
	if totals["balance_check"] != "ok" || totals["opening_balance"].(map[string]any)["amount"] != "50000.00" ||
		totals["closing_balance"].(map[string]any)["amount"] != "107099.50" {
		t.Fatalf("totals = %v", totals)
	}
	// Exact amounts, signs, balances and joined narrations.
	ready := importRows(t, c, bid, "ready")
	want := []struct{ amount, dir, balance, desc string }{
		{"1250.50", "outflow", "48749.50", "GROCER MART WEEKLY SHOP/HDFC/grocer@okbank/Pay ment for groceries"},
		{"60000.00", "inflow", "108749.50", "ACME WIDGETS PVT LTD"},
		{"2000.00", "outflow", "106749.50", "ATM WDL-SBI ATM MG ROAD BRANCH"},
		{"350.00", "inflow", "107099.50", "REFUND ONLINE STORE ORDER 77213"},
	}
	if len(ready) != len(want) {
		t.Fatalf("ready rows = %v", ready)
	}
	for i, w := range want {
		r := ready[i]
		if r["amount"].(map[string]any)["amount"] != w.amount || r["direction"] != w.dir || r["balance"].(map[string]any)["amount"] != w.balance ||
			!strings.Contains(r["description"].(string), w.desc) {
			t.Fatalf("row %d = %v, want %+v", i, r, w)
		}
	}
	if ready[0]["reference"] != "UPI-510112345678" || ready[0]["posted_date"] != today.AddDate(0, 0, -9).Format(day) {
		t.Fatalf("row 0 = %v", ready[0])
	}
	invalid := importRows(t, c, bid, "invalid")
	if len(invalid) != 1 || invalid[0]["error_code"] != "missing_date" || !strings.Contains(strings.Join(toStrings(invalid[0]["raw"].([]any)), " "), "Opening Balance") {
		t.Fatalf("invalid rows = %v", invalid)
	}
	// Confirm → transactions with exact amounts.
	c.Do(t, http.MethodPost, "/imports/"+bid+"/confirm", map[string]any{"version": b["version"]}, "Idempotency-Key", key()).Expect(t, http.StatusAccepted)
	s.RunJobs(t)
	b = batch(t, c, bid)
	if b["status"] != "completed" || b["imported_count"] != float64(4) {
		t.Fatalf("after processing = %v imported %v", b["status"], b["imported_count"])
	}
	if bal := balance(t, c, acct); bal != "107099.50" {
		t.Fatalf("balance = %s", bal)
	}
	if n := workerCount(t, s, `select count(*) from transactions where account_id = $1 and source = 'import'`, uuid.MustParse(acct)); n != 4 {
		t.Fatalf("imported transactions = %d", n)
	}
	// Re-importing the same PDF flags every imported row as already imported.
	b2 := startPDFImport(t, s, c, acct, pdf, false)
	if b2["previous_import_of_file"] != bid || b2["duplicate_rows"] != float64(4) || b2["to_import_rows"] != float64(0) {
		t.Fatalf("re-import = %v", b2)
	}
	for _, r := range importRows(t, c, b2["id"].(string), "duplicate") {
		if r["error_code"] != "already_imported" {
			t.Fatalf("duplicate row = %v", r)
		}
	}
	// Rollback voids the imported transactions.
	c.Do(t, http.MethodPost, "/imports/"+bid+"/rollback", nil).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if b = batch(t, c, bid); b["status"] != "cancelled" || b["error_code"] != "rolled_back" {
		t.Fatalf("rollback = %v", b)
	}
	if bal := balance(t, c, acct); bal != "50000.00" {
		t.Fatalf("balance after rollback = %s", bal)
	}
	if fake.calls["statement"] != 0 {
		t.Fatalf("the model was called %d times for a text-based PDF", fake.calls["statement"])
	}
}

func TestPDFStatementImportOtherLayouts(t *testing.T) {
	s := apitest.New(t, nil)
	fake := wirePDFFake(s)
	c, _ := s.Login(t, s.Register(t, "pdflayouts"))
	today := time.Now()
	// HDFC-like: two-line header, header repeated on page 2, 45 rows.
	acct := pdfAccount(t, c, "Housing Bank")
	b := startPDFImport(t, s, c, acct, pdfgen.HDFCLike(today, pdfgen.Options{}), false)
	if b["status"] != "preview_ready" || b["valid_rows"] != float64(45) || b["invalid_rows"] != float64(0) || b["totals"].(map[string]any)["balance_check"] != "ok" {
		t.Fatalf("hdfc batch = %v", b)
	}
	if h := strings.Join(toStrings(b["header"].([]any)), "|"); h != "Date|Narration|Chq./Ref.No.|Value Dt|Withdrawal Amt.|Deposit Amt.|Closing Balance" {
		t.Fatalf("hdfc header = %s", h)
	}
	// ICICI-like: single amount with Dr/Cr suffixes.
	b = startPDFImport(t, s, c, pdfAccount(t, c, "Commerce Bank"), pdfgen.ICICILike(today, pdfgen.Options{}), false)
	rows := importRows(t, c, b["id"].(string), "ready")
	if b["status"] != "preview_ready" || len(rows) != 3 || rows[0]["direction"] != "outflow" || rows[0]["amount"].(map[string]any)["amount"] != "1250.50" ||
		rows[1]["direction"] != "inflow" || rows[1]["amount"].(map[string]any)["amount"] != "75000.00" {
		t.Fatalf("icici = %v rows %v", b, rows)
	}
	// Card-like: Cr suffix means money in, plain amounts money out, (350.00) a reversal.
	b = startPDFImport(t, s, c, pdfAccount(t, c, "Card"), pdfgen.CardLike(today, pdfgen.Options{}), false)
	rows = importRows(t, c, b["id"].(string), "ready")
	if b["status"] != "preview_ready" || len(rows) != 4 || b["mapping"].(map[string]any)["sign_convention"] != "positive_is_outflow" ||
		!strings.Contains(strings.Join(codesOf(b), " "), "pdf_credit_suffix_used_for_sign") {
		t.Fatalf("card = %v", b)
	}
	if rows[0]["direction"] != "outflow" || rows[1]["direction"] != "inflow" || rows[2]["direction"] != "inflow" || rows[2]["amount"].(map[string]any)["amount"] != "350.00" {
		t.Fatalf("card rows = %v", rows)
	}
	// Balance-derived signs.
	b = startPDFImport(t, s, c, pdfAccount(t, c, "Savings"), pdfgen.BalanceSignLike(today, pdfgen.Options{}), false)
	rows = importRows(t, c, b["id"].(string), "ready")
	if len(rows) != 3 || rows[0]["direction"] != "outflow" || rows[1]["direction"] != "inflow" || rows[2]["direction"] != "outflow" ||
		!strings.Contains(strings.Join(codesOf(b), " "), "pdf_balance_column_used_for_sign") || b["mapping_note_params"].(map[string]any)["unsigned_rows"] != "0" {
		t.Fatalf("balance-sign = %v rows %v", b, rows)
	}
	if fake.calls["statement"] != 0 {
		t.Fatalf("the model was called %d times", fake.calls["statement"])
	}
}

func TestPDFStatementImportFailuresNeverReachAI(t *testing.T) {
	s := apitest.New(t, nil)
	fake := wirePDFFake(s)
	c, _ := s.Login(t, s.Register(t, "pdffail"))
	acct := pdfAccount(t, c, "Bank")
	today := time.Now()
	cases := []struct {
		name, code string
		pdf        []byte
		allowAI    bool
	}{
		{"scanned", "pdf_no_text_layer", pdfgen.Scanned(), false},
		{"scanned with opt-in but AI off", "pdf_needs_ai", pdfgen.Scanned(), true},
		{"no table", "pdf_table_not_found", pdfgen.Letter(), false},
		{"too many pages", "pdf_too_many_pages", pdfgen.ManyPages(61), true},
	}
	for _, x := range cases {
		b := startPDFImport(t, s, c, acct, x.pdf, x.allowAI)
		if b["status"] != "failed" || b["error_code"] != x.code || b["error_message"] == "" {
			t.Errorf("%s: batch = %v", x.name, b)
		}
		if x.code == "pdf_no_text_layer" && !strings.Contains(b["error_message"].(string), "scanned") {
			t.Errorf("%s: message = %v", x.name, b["error_message"])
		}
	}
	if fake.calls["statement"] != 0 {
		t.Fatalf("the model was called %d times while AI was off", fake.calls["statement"])
	}
	if n := workerCount(t, s, `select count(*) from import_batches where account_id = $1 and status = 'failed'`, uuid.MustParse(acct)); n != len(cases) {
		t.Fatalf("failed batches = %d", n)
	}
	// A password-protected PDF is refused when its content is uploaded
	// (internal/files/sniff.go), before any import exists; the parser's own
	// pdf_encrypted code covers files that slip past that check.
	enc := pdfgen.Encrypted(today, "secret")
	sum := sha256.Sum256(enc)
	intent := c.Do(t, http.MethodPost, "/files/upload-intent", map[string]any{"purpose": "statement_import", "filename": "locked.pdf",
		"content_type": "application/pdf", "size_bytes": len(enc), "checksum_sha256": hex.EncodeToString(sum[:])}).Expect(t, http.StatusCreated).Data()
	if r := putContent(t, c, intent, enc); r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Raw), "password-protected") {
		t.Fatalf("encrypted upload = %d %s", r.Status, r.Raw)
	}
}

func TestPDFStatementImportAIFallbackOnlyWhenTextFails(t *testing.T) {
	s := apitest.New(t, nil)
	fake := wirePDFFake(s)
	c, _ := s.Login(t, s.Register(t, "pdffallback"))
	grantAI(t, c, false)
	acct := pdfAccount(t, c, "Bank")
	today := time.Now()
	fake.answer["statement"] = func(llm.Request, []llm.ToolRecord) (string, error) {
		return `{"currency":"INR","period_start":"","period_end":"","closing_balance":"","rows":[{"date":"` + today.AddDate(0, 0, -2).Format(day) +
			`","description":"Scanned grocer","amount":"-1,234.50","balance":""}],"warnings":[]}`, nil
	}
	// A readable PDF with the opt-in: the text path wins, the model is not called.
	b := startPDFImport(t, s, c, acct, pdfgen.ICICILike(today, pdfgen.Options{}), true)
	if b["status"] != "preview_ready" || b["parser_version"] != "pdf-text-1" || fake.calls["statement"] != 0 {
		t.Fatalf("text pdf with opt-in = %v calls %d", b, fake.calls["statement"])
	}
	// A scanned PDF without the opt-in fails even though AI is on.
	b = startPDFImport(t, s, c, acct, pdfgen.Scanned(), false)
	if b["status"] != "failed" || b["error_code"] != "pdf_no_text_layer" || fake.calls["statement"] != 0 {
		t.Fatalf("scanned without opt-in = %v calls %d", b, fake.calls["statement"])
	}
	// With the opt-in the AI reader takes over, and the batch says so.
	b = startPDFImport(t, s, c, acct, pdfgen.Scanned(), true)
	if b["status"] != "preview_ready" || b["parser_version"] != "pdf-ai-1" || fake.calls["statement"] != 1 || codesOf(b)[0] != "pdf_read_by_ai" {
		t.Fatalf("scanned with opt-in = %v calls %d", b, fake.calls["statement"])
	}
	if rows := importRows(t, c, b["id"].(string), "ready"); len(rows) != 1 || rows[0]["amount"].(map[string]any)["amount"] != "1234.50" || rows[0]["direction"] != "outflow" {
		t.Fatalf("ai rows = %v", rows)
	}
}
