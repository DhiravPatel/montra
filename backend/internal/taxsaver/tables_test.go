package taxsaver

import (
	"strings"
	"testing"
	"time"

	"montra/backend/internal/domain/taxcalc"
)

// The shipped limits tables load, cover every category, carry the Act and
// a review status, and stay pending review until the owner signs them off.
func TestTaxSaverLimitsTablesShipped(t *testing.T) {
	ts, err := Tables()
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) < 2 || ts[2025] == nil || ts[2026] == nil {
		t.Fatalf("tables %v", Years())
	}
	if ys := Years(); ys[0] != 2026 || ys[len(ys)-1] != 2025 {
		t.Fatalf("newest first: %v", ys)
	}
	for y, tb := range ts {
		for _, c := range taxcalc.Categories {
			if _, ok := tb.Limit(c); !ok {
				t.Fatalf("FY %d misses %s", y, c)
			}
		}
		if tb.Status != taxcalc.StatusReviewed && tb.Status != taxcalc.StatusPendingReview {
			t.Fatalf("FY %d status %s", y, tb.Status)
		}
		// Neither table has been signed off yet: both stay pending review.
		if tb.Reviewed() || !strings.Contains(tb.ReviewNote, "verify before release") {
			t.Fatalf("FY %d must stay pending review until the owner signs it off: %q", y, tb.ReviewNote)
		}
	}
	old := ts[2025]
	if old.Act != taxcalc.Act1961 || old.ActLabel != "Income-tax Act, 1961" {
		t.Fatalf("FY 2025-26 act %s", old.Act)
	}
	want := map[string][2]int64{ // rupees: limit, senior limit (0 = none)
		taxcalc.InvestmentsAndInsurance: {150000, 0},
		taxcalc.NPSAdditional:           {50000, 0},
		taxcalc.HealthSelfFamily:        {25000, 50000},
		taxcalc.HealthParents:           {25000, 50000},
		taxcalc.PreventiveCheckup:       {5000, 0},
		taxcalc.EducationLoanInterest:   {0, 0},
		taxcalc.HomeLoanInterest:        {200000, 0},
		taxcalc.SavingsInterest:         {10000, 50000},
		taxcalc.Donations:               {0, 0},
		taxcalc.RentPaid:                {0, 0},
		taxcalc.HomeLoanPrincipal:       {0, 0},
	}
	sections := map[string]string{taxcalc.InvestmentsAndInsurance: "80C", taxcalc.NPSAdditional: "80CCD(1B)", taxcalc.HealthSelfFamily: "80D",
		taxcalc.HealthParents: "80D", taxcalc.PreventiveCheckup: "80D", taxcalc.EducationLoanInterest: "80E", taxcalc.HomeLoanInterest: "24(b)",
		taxcalc.SavingsInterest: "80TTA / 80TTB", taxcalc.Donations: "80G"}
	for _, y := range []int{2025, 2026} {
		for c, w := range want {
			l, _ := ts[y].Limit(c)
			got := [2]int64{}
			if l.Limit != nil {
				got[0] = *l.Limit
			}
			if l.SeniorLimit != nil {
				got[1] = *l.SeniorLimit
			}
			if got != w {
				t.Fatalf("FY %d %s limits %v want %v", y, c, got, w)
			}
		}
	}
	for c, sec := range sections {
		l, _ := old.Limit(c)
		if !strings.Contains(l.SectionLabel, sec) || l.FormerSection != "" {
			t.Fatalf("FY 2025-26 %s label %q", c, l.SectionLabel)
		}
	}
	// FY 2026-27 is under the Income-tax Act, 2025: no new section number is
	// named; the old one is a hint.
	nw := ts[2026]
	if nw.Act != taxcalc.Act2025 || nw.ActLabel != "Income-tax Act, 2025" {
		t.Fatalf("FY 2026-27 act %s", nw.Act)
	}
	for _, l := range nw.Categories {
		if l.SectionLabel != "Income-tax Act, 2025 — section reference pending review" || l.FormerSection == "" {
			t.Fatalf("FY 2026-27 %s label %q former %q", l.Category, l.SectionLabel, l.FormerSection)
		}
	}
	if l, _ := nw.Limit(taxcalc.InvestmentsAndInsurance); l.FormerSection != "80C" {
		t.Fatal(l.FormerSection)
	}
	info := limitsInfo(nw)
	if !info.PendingReview || info.TableStatus != "pending_review" || info.FY != "2026-27" || info.From != "2026-04-01" || info.To != "2027-03-31" ||
		info.Disclaimer != "Limits for FY 2026-27 as recorded by Montra. These deductions apply only under the old tax regime. Check with a tax professional." {
		t.Fatalf("info %+v", info)
	}
	if _, err := table(2019); err == nil {
		t.Fatal("a year without a table is not supported")
	}
}

func TestRentReceiptPeriods(t *testing.T) {
	mo := func(y int, m time.Month) time.Time { return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC) }
	ps := periods(mo(2025, time.April), mo(2026, time.March), false)
	if len(ps) != 12 || ps[0].to != time.Date(2025, time.April, 30, 0, 0, 0, 0, time.UTC) ||
		ps[10].to != time.Date(2026, time.February, 28, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("monthly %+v", ps)
	}
	ps = periods(mo(2025, time.May), mo(2026, time.February), true)
	if len(ps) != 4 || ps[0].months != 2 || ps[1].months != 3 || ps[2].months != 3 || ps[3].months != 2 ||
		ps[3].from != mo(2026, time.January) || ps[3].to != time.Date(2026, time.February, 28, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("quarterly %+v", ps)
	}
	ps = periods(mo(2025, time.December), mo(2026, time.January), true)
	if len(ps) != 2 {
		t.Fatalf("December and January are different quarters: %+v", ps)
	}
}

func TestTextRefusesIdentityNumbers(t *testing.T) {
	for _, s := range []string{"Landlord PAN ABCPE1234F", "aadhaar 2345 6789 0124", "policy no 123456789012"} {
		if _, err := cleanText("body.notes", s, 1000); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	if v, err := cleanText("body.notes", "LIC premium for 2025, Rs 12,500", 1000); err != nil || v == nil {
		t.Fatalf("refused ordinary text: %v", err)
	}
	if _, err := lastFour("body.reference_last4", "12345"); err == nil {
		t.Fatal("5 characters accepted")
	}
	if v, err := lastFour("body.reference_last4", "A1b2"); err != nil || *v != "A1b2" {
		t.Fatal(err)
	}
}

// The Money Map secret check folds disguised digits (other scripts,
// full-width, no-break spaces, invisible characters) and knows Hindi
// labels, so none of these slip into a Tax Saver text field.
func TestTextRefusesDisguisedAndHindiIdentityNumbers(t *testing.T) {
	for _, s := range []string{
		"PAN ＡＢＣＰＥ１２３４Ｆ",                   // full-width PAN
		"पैन ABCPE१२३४F",                   // Devanagari digits inside a PAN
		"आधार २३४५ ६७८९ ०१२४",              // Aadhaar in Devanagari digits
		"aadhaar 2345\u00a06789\u00a00124", // no-break spaces
		"2345\u200b6789\u200b0124 card",    // zero-width spaces
		"पॉलिसी नंबर 123456789",            // Hindi "policy number"
		"खाता संख्या: 30012345678",         // Hindi "account number"
		"पिन 4321",                         // Hindi "PIN"
		"policy no １２３４５６７８９０１２",           // full-width digits
	} {
		if _, err := cleanText("body.notes", s, 1000); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	for _, s := range []string{"एलआईसी प्रीमियम 12,500", "Rent for April 2026", "Check-up on 17-11-2026, Rs 4,500"} {
		if v, err := cleanText("body.notes", s, 1000); err != nil || v == nil {
			t.Errorf("refused ordinary text %q: %v", s, err)
		}
	}
	// masked_only: only up to 4 ASCII letters or digits are kept.
	for _, s := range []string{"१२३४५", "ABCDE", "12-34"} {
		if _, err := lastFour("body.reference_last4", s); err == nil {
			t.Errorf("reference %q accepted", s)
		}
	}
}

// "Today" is the calendar date in the person's time zone: 31 March 19:00
// UTC is 1 April 00:30 in India, so the financial year has already turned.
func TestTodayIsInThePersonsTimeZone(t *testing.T) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Skip(err)
	}
	s := &Service{Now: func() time.Time { return time.Date(2026, time.March, 31, 19, 0, 0, 0, time.UTC) }}
	if d := s.today(ist); d != time.Date(2026, time.April, 1, 0, 0, 0, 0, time.UTC) || taxcalc.FYStart(d) != 2026 {
		t.Fatalf("IST today %v", d)
	}
	if d := s.today(nil); taxcalc.FYStart(d) != 2025 {
		t.Fatalf("UTC today %v", d)
	}
	// 31 March 23:59 IST is still FY 2025-26 and in season; 1 April is not.
	s.Now = func() time.Time { return time.Date(2026, time.March, 31, 23, 59, 0, 0, ist) }
	if d := s.today(ist); taxcalc.FYStart(d) != 2025 || !taxcalc.InSeason(d) {
		t.Fatalf("31 March %v", d)
	}
}
