package api_test

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"montra/backend/internal/testutil/apitest"
)

// Generated PDFs print Hindi (Devanagari) and the rupee sign as typed:
// the shared renderer embeds Noto Sans and Noto Sans Devanagari and shapes
// the text (ADR-068). Each test reads the text back with the same
// extraction the other PDF tests use.

func pdfHasHindiFonts(t *testing.T, raw []byte) {
	t.Helper()
	if !bytes.Contains(raw, []byte("+NotoSansDevanagari-")) || !bytes.Contains(raw, []byte("/ToUnicode")) || bytes.Contains(raw, []byte("/Helvetica")) {
		t.Fatal("the PDF does not embed the Devanagari font")
	}
}

func pdfWants(t *testing.T, what, txt string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(txt, want) {
			t.Errorf("%s lacks %q:\n%s", what, want, txt)
		}
	}
}

// A report with a Hindi title and Hindi merchant names.
func TestReportPDFHindi(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "hindireport"))
	acct := createAccount(t, c, map[string]any{"name": "बचत खाता", "account_type": "bank", "currency": "INR", "opening_balance": "20000"})["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "1500", "merchant_name": "किराना स्टोर", "description": "दो बार सोचें"})
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "250", "merchant_name": "क्षत्रिय मेडिकल"})
	rep := reportOf(t, s, c, map[string]any{"report_type": "merchant", "format": "pdf", "title": "किराया रसीद — मासिक"})
	if rep["status"] != "completed" {
		t.Fatalf("report = %v", rep)
	}
	raw := download(t, s, c, rep["id"].(string))
	pdfHasHindiFonts(t, raw)
	pdfWants(t, "report PDF", pdfText(t, raw), "किराया रसीद — मासिक", "किराना स्टोर", "क्षत्रिय मेडिकल", "1500.00", "Spending by merchant")
}

// Tax Saver rent receipts with Hindi names and address.
func TestTaxSaverRentReceiptPDFHindi(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "hindirent"))
	fy := taxYear(t, c)
	doc := c.Do(t, http.MethodPost, "/tax-saver/years/"+strconv.Itoa(fy)+"/rent-receipts", map[string]any{"tenant_name": "आशा राव",
		"landlord_name": "रवि कुमार", "property_label": "फ्लैट 2, एमजी रोड, पुणे", "monthly_rent": "1500", "from_month": taxDate(fy, "05"),
		"to_month": taxDate(fy, "06"), "frequency": "monthly"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	acc := c.Do(t, http.MethodPost, "/tax-saver/documents/"+doc["id"].(string)+"/access", map[string]any{"file": "pdf"}).Expect(t, http.StatusOK).Data()
	raw := ownDownload(t, s, acc["url"].(string))
	pdfHasHindiFonts(t, raw)
	txt := taxPDFText(t, raw)
	pdfWants(t, "rent receipts PDF", txt, "आशा राव", "रवि कुमार", "फ्लैट 2, एमजी रोड, पुणे", "Rent receipt 2 of 2", "Rs 1500.00 (1 month(s) at Rs 1500.00)",
		"Landlord PAN")
	if !strings.Contains(strings.Join(strings.Fields(txt), " "), "These deductions apply only under the old tax regime") {
		t.Errorf("the disclaimer is missing:\n%s", txt)
	}
}

// The Money Map copy a trusted contact downloads: Hindi entries and letter,
// watermarked with the contact's name.
func TestMoneyMapPDFHindiCopy(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "MapHindi"), lbNew(t, s, "MapHindiC")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	mmEntry(t, owner, map[string]any{"section": "investments", "fields": map[string]any{"type": "ppf", "label": "पीपीएफ खाता",
		"institution": "भारतीय स्टेट बैंक", "note": "₹1,500 हर महीने जमा करें"}})
	owner.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, owner),
		"letter": "प्रिय परिवार,\nदो बार सोचें। किराया रसीद अलमारी में है।"}).Expect(t, http.StatusOK)
	cid := mmAddContact(t, owner, contact, "investments", "letter")["id"].(string)
	mmAccept(t, contact, cid)
	snap := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	raw := contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusOK).Raw
	pdfHasHindiFonts(t, raw)
	pdfWants(t, "Money Map PDF", pdfText(t, raw), "पीपीएफ खाता", "भारतीय स्टेट बैंक", "₹1,500 हर महीने जमा करें", "प्रिय परिवार,",
		"दो बार सोचें। किराया रसीद अलमारी में है।", "For "+contact.name)
}
