package moneymap

import (
	"bytes"
	"strings"
	"testing"
	"time"

	pdfread "github.com/ledongthuc/pdf"

	"montra/backend/internal/apitypes"
	mm "montra/backend/internal/domain/moneymap"
)

// The watermarked copy prints Hindi entries, the letter and a Hindi
// contact name (in the watermark and footer) as typed: the text extracts
// back exactly.
func TestMoneyMapPDFHindi(t *testing.T) {
	str := func(s string) *string { return &s }
	letter := "प्रिय रवि,\nदो बार सोचें। किराया रसीद अलमारी में है।"
	doc := &MoneyMapDocument{OwnerName: "आशा राव", SnapshotAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Disclaimer: "केवल जानकारी के लिए",
		Sections: []MoneyMapDocSection{
			{Key: mm.SecInvestments, Items: []MoneyMapDocItem{{Fields: MoneyMapFields{Type: str("ppf"), Label: str("पीपीएफ खाता"),
				Institution: str("भारतीय स्टेट बैंक"), Note: str("₹1,500 हर महीने")}}}},
			{Key: mm.SecLetter, Letter: &letter},
		}}
	raw, err := pdf(doc, "रवि कुमार", time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	txt := extract(t, raw)
	for _, want := range []string{"आशा राव's Money Map", "Prepared for: रवि कुमार", "Note: केवल जानकारी के लिए", "पीपीएफ खाता", "भारतीय स्टेट बैंक",
		"₹1,500 हर महीने", "प्रिय रवि,", "दो बार सोचें। किराया रसीद अलमारी में है।", "For रवि कुमार - 2026-11-19"} {
		if !strings.Contains(txt, want) {
			t.Errorf("Money Map PDF lacks %q:\n%s", want, txt)
		}
	}
	if !bytes.Contains(raw, []byte("+NotoSansDevanagari-Bold")) || !bytes.Contains(raw, []byte("+NotoSansDevanagari-Regular")) {
		t.Error("the Devanagari font is not embedded")
	}
}

// Holdings (Investments & Net Worth, W3 §9) print their type, the value
// with its date or "at cost", the stale mark and a deposit's maturity; a
// label that looks like a full number is masked before printing.
func TestMoneyMapPDFHoldings(t *testing.T) {
	str := func(s string) *string { return &s }
	fd := MoneyMapLive{Kind: SrcHolding, Available: true, Name: "SBI FD 30012345678901", Detail: str("SBI"), HoldingType: str("fd"),
		Amount: &apitypes.Money{Amount: "100000.00", Currency: "INR"}, ValueBasis: str("cost"), MaturesOn: str("2031-11-10")}
	mf := MoneyMapLive{Kind: SrcHolding, Available: true, Name: "Index fund", Detail: str("AMC"), HoldingType: str("mutual_fund"),
		Amount: &apitypes.Money{Amount: "22374.64", Currency: "INR"}, ValueBasis: str("recorded"), ValueAsOf: str("2026-07-01"), ValueStale: true}
	doc := &MoneyMapDocument{OwnerName: "Asha", SnapshotAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Disclaimer: Disclaimer,
		Sections: []MoneyMapDocSection{{Key: mm.SecInvestments, Items: []MoneyMapDocItem{
			{SourceType: str(SrcHolding), Record: &fd}, {SourceType: str(SrcHolding), Record: &mf}}}}}
	maskDocument(doc)
	if !doc.Masked || fd.Name != "SBI FD ••••8901" || mf.Name != "Index fund" {
		t.Fatalf("masked %v: %q %q", doc.Masked, fd.Name, mf.Name)
	}
	raw, err := pdf(doc, "Ravi", time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	txt := extract(t, raw)
	for _, want := range []string{"SBI FD ••••8901 - Fixed deposit", "100000.00 INR at cost - SBI - Matures: 2031-11-10", "Index fund - Mutual fund",
		"22374.64 INR as of 2026-07-01 (stale) - AMC"} {
		if !strings.Contains(txt, want) {
			t.Errorf("Money Map PDF lacks %q:\n%s", want, txt)
		}
	}
	if strings.Contains(strings.ReplaceAll(txt, " ", ""), "30012345678901") {
		t.Errorf("the full number reached the PDF:\n%s", txt)
	}
}

func extract(t *testing.T, data []byte) string {
	t.Helper()
	r, err := pdfread.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i := 1; i <= r.NumPage(); i++ {
		rows, err := r.Page(i).GetTextByRow()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			for _, w := range row.Content {
				b.WriteString(w.S)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}
