package taxcalc

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func r(n int64) *int64 { return &n }

// testTable is a complete, valid table with the FY 2025-26 shape.
func testTable() *Table {
	return &Table{FY: "2025-26", StartYear: 2025, Act: Act1961, ActLabel: "Income-tax Act, 1961", Status: StatusPendingReview,
		ReviewNote: "verify before release", Source: "test", Categories: []Limit{
			{Category: InvestmentsAndInsurance, SectionLabel: "80C", Limit: r(150000)},
			{Category: HomeLoanPrincipal, SectionLabel: "80C", Within: WithinInvestments},
			{Category: NPSAdditional, SectionLabel: "80CCD(1B)", Limit: r(50000)},
			{Category: HealthSelfFamily, SectionLabel: "80D", Limit: r(25000), SeniorLimit: r(50000), SeniorBasis: SeniorSelf},
			{Category: HealthParents, SectionLabel: "80D", Limit: r(25000), SeniorLimit: r(50000), SeniorBasis: SeniorParents},
			{Category: PreventiveCheckup, SectionLabel: "80D", Limit: r(5000), Within: WithinHealth},
			{Category: EducationLoanInterest, SectionLabel: "80E"},
			{Category: HomeLoanInterest, SectionLabel: "24(b)", Limit: r(200000)},
			{Category: SavingsInterest, SectionLabel: "80TTA", Limit: r(10000), SeniorLimit: r(50000), SeniorBasis: SeniorSelf},
			{Category: Donations, SectionLabel: "80G"},
			{Category: RentPaid, SectionLabel: "HRA"},
		}}
}

func rowOf(t *testing.T, rows []Row, c string) Row {
	t.Helper()
	for _, x := range rows {
		if x.Category == c {
			return x
		}
	}
	t.Fatalf("no row %s", c)
	return Row{}
}

func TestComputeTotalsEqualEntriesAndCapsWithExcess(t *testing.T) {
	tb := testTable()
	lines := []Line{
		{Category: InvestmentsAndInsurance, Amount: 10_000_000}, // 1,00,000
		{Category: InvestmentsAndInsurance, Amount: 4_000_000},  // 40,000
		{Category: HomeLoanPrincipal, Amount: 3_000_000, Pulled: true},
		{Category: NPSAdditional, Amount: 2_000_000},
		{Category: EducationLoanInterest, Amount: 90_000_000},
		{Category: Donations, Amount: 100_000, Eligibility: 50},
		{Category: Donations, Amount: 200_000, Eligibility: 100},
		{Category: RentPaid, Amount: 1_500_000},
	}
	rows, err := Compute(tb, lines, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(Categories) {
		t.Fatalf("rows %d", len(rows))
	}
	inv := rowOf(t, rows, InvestmentsAndInsurance)
	// Entered is exactly the entries; principal is included; capped at 1.5 lakh.
	if inv.Entered != 14_000_000 || inv.Included != 3_000_000 || inv.Total != 17_000_000 || *inv.Limit != 15_000_000 ||
		inv.Counted != 15_000_000 || inv.Excess != 2_000_000 || *inv.Remaining != 0 || inv.Lines != 2 {
		t.Fatalf("investments %+v", inv)
	}
	hp := rowOf(t, rows, HomeLoanPrincipal)
	if hp.Pulled != 3_000_000 || hp.Limit != nil || hp.Remaining != nil || hp.Counted != 3_000_000 || hp.Within != InvestmentsAndInsurance {
		t.Fatalf("principal %+v", hp)
	}
	nps := rowOf(t, rows, NPSAdditional)
	if nps.Counted != 2_000_000 || *nps.Remaining != 3_000_000 || nps.Excess != 0 {
		t.Fatalf("nps %+v", nps)
	}
	edu := rowOf(t, rows, EducationLoanInterest)
	if edu.Limit != nil || edu.Remaining != nil || edu.Counted != 90_000_000 || edu.Excess != 0 {
		t.Fatalf("education has no cap: %+v", edu)
	}
	don := rowOf(t, rows, Donations)
	if don.Total != 300_000 || don.Donation50 != 100_000 || don.Donation100 != 200_000 || don.Limit != nil {
		t.Fatalf("donations %+v", don)
	}
	// Remaining room is never negative anywhere.
	for _, x := range rows {
		if x.Remaining != nil && *x.Remaining < 0 || x.Excess < 0 || x.Counted > x.Total {
			t.Fatalf("row %+v", x)
		}
		if x.Total != x.Entered+x.Pulled+x.Included {
			t.Fatalf("total %+v", x)
		}
	}
}

func TestComputeHealthSubLimitsAndSeniorVariants(t *testing.T) {
	tb := testTable()
	lines := []Line{
		{Category: HealthSelfFamily, Amount: 2_200_000},
		{Category: HealthParents, Amount: 2_400_000},
		{Category: PreventiveCheckup, Amount: 400_000, CheckupFor: CheckupSelfFamily},
		{Category: PreventiveCheckup, Amount: 300_000, CheckupFor: CheckupParents},
		{Category: SavingsInterest, Amount: 1_200_000},
	}
	rows, err := Compute(tb, lines, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pc := rowOf(t, rows, PreventiveCheckup)
	// 7,000 of check-ups: 5,000 counts (self/family first), 2,000 is excess.
	if pc.Total != 700_000 || pc.Counted != 500_000 || pc.Excess != 200_000 || pc.CheckupSelf != 400_000 || pc.CheckupParents != 100_000 {
		t.Fatalf("check-ups %+v", pc)
	}
	self := rowOf(t, rows, HealthSelfFamily)
	if self.Included != 400_000 || self.Total != 2_600_000 || self.Counted != 2_500_000 || self.Excess != 100_000 || *self.Remaining != 0 || self.Senior {
		t.Fatalf("self %+v", self)
	}
	par := rowOf(t, rows, HealthParents)
	if par.Included != 100_000 || par.Total != 2_500_000 || par.Counted != 2_500_000 || *par.Remaining != 0 {
		t.Fatalf("parents %+v", par)
	}
	sav := rowOf(t, rows, SavingsInterest)
	if *sav.Limit != 1_000_000 || sav.Excess != 200_000 {
		t.Fatalf("savings %+v", sav)
	}
	// Senior variants: 50,000 for each health limit and savings interest.
	rows, err = Compute(tb, lines, Options{SelfSenior: true, ParentsSenior: true})
	if err != nil {
		t.Fatal(err)
	}
	self = rowOf(t, rows, HealthSelfFamily)
	if !self.Senior || *self.Limit != 5_000_000 || self.Counted != 2_600_000 || *self.Remaining != 2_400_000 {
		t.Fatalf("senior self %+v", self)
	}
	par = rowOf(t, rows, HealthParents)
	if !par.Senior || *par.Limit != 5_000_000 {
		t.Fatalf("senior parents %+v", par)
	}
	sav = rowOf(t, rows, SavingsInterest)
	if !sav.Senior || *sav.Limit != 5_000_000 || sav.Excess != 0 || *sav.Remaining != 3_800_000 {
		t.Fatalf("senior savings %+v", sav)
	}
	// Only the parents' choice: self stays at 25,000.
	rows, _ = Compute(tb, lines, Options{ParentsSenior: true})
	if s := rowOf(t, rows, HealthSelfFamily); s.Senior || *s.Limit != 2_500_000 {
		t.Fatalf("self with parents senior %+v", s)
	}
}

func TestComputeRejectsBadLines(t *testing.T) {
	tb := testTable()
	for _, ln := range []Line{
		{Category: "80C", Amount: 1},
		{Category: Donations, Amount: 1},
		{Category: PreventiveCheckup, Amount: 1},
		{Category: RentPaid, Amount: -1},
	} {
		if _, err := Compute(tb, []Line{ln}, Options{}); err == nil {
			t.Fatalf("accepted %+v", ln)
		}
	}
	if _, err := Compute(tb, []Line{{Category: RentPaid, Amount: 1 << 62}, {Category: RentPaid, Amount: 1 << 62}}, Options{}); !errors.Is(err, ErrOverflow) {
		t.Fatalf("overflow: %v", err)
	}
}

func TestFinancialYearBoundaries(t *testing.T) {
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }
	if FYStart(d(2026, time.March, 31)) != 2025 || FYStart(d(2026, time.April, 1)) != 2026 {
		t.Fatal("31 March belongs to the year before 1 April")
	}
	if !InYear(2025, d(2026, time.March, 31)) || InYear(2025, d(2026, time.April, 1)) || InYear(2025, d(2025, time.March, 31)) {
		t.Fatal("InYear")
	}
	from, to := Bounds(2025)
	if from != d(2025, time.April, 1) || to != d(2026, time.March, 31) {
		t.Fatalf("bounds %v %v", from, to)
	}
	if FYLabel(2025) != "2025-26" || FYLabel(2099) != "2099-00" {
		t.Fatal(FYLabel(2099))
	}
	if !InSeason(d(2026, time.January, 1)) || !InSeason(d(2026, time.March, 31)) || InSeason(d(2026, time.April, 1)) || InSeason(d(2026, time.December, 31)) {
		t.Fatal("season")
	}
	if m, ok := ReminderMonth(d(2026, time.December, 1)); !ok || m != 12 {
		t.Fatal("december")
	}
	if m, ok := ReminderMonth(d(2027, time.January, 31)); !ok || m != 1 {
		t.Fatal("january")
	}
	if _, ok := ReminderMonth(d(2027, time.February, 1)); ok {
		t.Fatal("february")
	}
	if got := Disclaimer(2026); got != "Limits for FY 2026-27 as recorded by Montra. These deductions apply only under the old tax regime. Check with a tax professional." {
		t.Fatal(got)
	}
}

func TestLoanPartsAndContributionCategories(t *testing.T) {
	ps, ok := LoanParts("home", 500, 700)
	if !ok || len(ps) != 2 || ps[0].Category != HomeLoanPrincipal || ps[0].Amount != 700 || ps[1].Category != HomeLoanInterest || ps[1].Amount != 500 {
		t.Fatalf("home %+v", ps)
	}
	ps, ok = LoanParts("education", 300, 900)
	if !ok || len(ps) != 1 || ps[0].Category != EducationLoanInterest || ps[0].Amount != 300 {
		t.Fatalf("education %+v", ps)
	}
	if _, ok := LoanParts("car", 1, 1); ok {
		t.Fatal("car loans contribute nothing")
	}
	if c := ContributionCategories(ContributionNPS); len(c) != 2 || c[0] != NPSAdditional {
		t.Fatal(c)
	}
	if c := ContributionCategories(ContributionELSS); len(c) != 1 || c[0] != InvestmentsAndInsurance {
		t.Fatal(c)
	}
	if ContributionCategories("gold") != nil {
		t.Fatal("gold")
	}
}

func TestTableValidation(t *testing.T) {
	good, _ := json.Marshal(testTable())
	if _, err := ParseTable(good); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*Table){
		"missing category": func(x *Table) { x.Categories = x.Categories[:len(x.Categories)-1] },
		"duplicate":        func(x *Table) { x.Categories = append(x.Categories, x.Categories[0]) },
		"unknown status":   func(x *Table) { x.Status = "approved" },
		"pending no note":  func(x *Table) { x.ReviewNote = "" },
		"fy mismatch":      func(x *Table) { x.FY = "2026-27" },
		"unknown act":      func(x *Table) { x.Act = "finance_act" },
		"no label":         func(x *Table) { x.Categories[0].SectionLabel = " " },
		"zero limit":       func(x *Table) { x.Categories[0].Limit = r(0) },
		"senior no basis":  func(x *Table) { x.Categories[3].SeniorBasis = "" },
		"basis no senior":  func(x *Table) { x.Categories[0].SeniorBasis = SeniorSelf },
		"principal capped": func(x *Table) { x.Categories[1].Limit = r(1) },
		"principal within": func(x *Table) { x.Categories[1].Within = "" },
		"checkup within":   func(x *Table) { x.Categories[5].Within = WithinInvestments },
		"other within":     func(x *Table) { x.Categories[2].Within = WithinHealth },
		"donations capped": func(x *Table) { x.Categories[9].Limit = r(10) },
		"no source":        func(x *Table) { x.Source = "" },
	}
	for name, mutate := range cases {
		tb := testTable()
		mutate(tb)
		b, _ := json.Marshal(tb)
		if _, err := ParseTable(b); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ParseTable([]byte(strings.Replace(string(good), `"fy"`, `"fy_label"`, 1))); err == nil {
		t.Fatal("unknown field accepted")
	}
	reviewed := testTable()
	reviewed.Status, reviewed.ReviewNote = StatusReviewed, ""
	b, _ := json.Marshal(reviewed)
	tb, err := ParseTable(b)
	if err != nil || !tb.Reviewed() {
		t.Fatalf("reviewed table: %v", err)
	}
}

// testTable2026 is testTable under the Income-tax Act, 2025: every label is
// the pending placeholder and the 1961 section is a hint.
func testTable2026() *Table {
	tb := testTable()
	tb.FY, tb.StartYear, tb.Act, tb.ActLabel = "2026-27", 2026, Act2025, "Income-tax Act, 2025"
	for i := range tb.Categories {
		tb.Categories[i].FormerSection = tb.Categories[i].SectionLabel
		tb.Categories[i].SectionLabel = PendingSectionLabel
	}
	return tb
}

// The Act must be the one in force that year, and a 2025 Act table never
// names a section number of its own until the owner reviews it.
func TestTableValidationActAndLabels(t *testing.T) {
	parse := func(tb *Table) error {
		b, _ := json.Marshal(tb)
		_, err := ParseTable(b)
		return err
	}
	if err := parse(testTable2026()); err != nil {
		t.Fatal(err)
	}
	cases := map[string]*Table{}
	x := testTable()
	x.Act = Act2025
	cases["2025 act for FY 2025-26"] = x
	x = testTable2026()
	x.Act = Act1961
	cases["1961 act for FY 2026-27"] = x
	x = testTable()
	x.Categories[0].FormerSection = "80C"
	cases["1961 table with a former section"] = x
	x = testTable2026()
	x.Categories[0].SectionLabel = "Section 123"
	cases["invented section number while pending"] = x
	x = testTable2026()
	x.Categories[0].SectionLabel = "Section 80C"
	cases["1961 number under the 2025 act while pending"] = x
	x = testTable2026()
	x.Categories[2].FormerSection = ""
	cases["2025 table without the former hint"] = x
	for name, tb := range cases {
		if err := parse(tb); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Once the owner reviews it, the 2025 table may name its section.
	rev := testTable2026()
	rev.Status, rev.ReviewNote = StatusReviewed, ""
	rev.Categories[0].SectionLabel = "Section (as reviewed)"
	if err := parse(rev); err != nil {
		t.Fatalf("reviewed 2025 table: %v", err)
	}
}

// Reference results for tricky combinations (amounts in paise; limits from
// testTable: 1,50,000 / 25,000 / 50,000 senior / 5,000 check-ups / 10,000
// savings, 50,000 senior).
func TestComputeReferenceCombinations(t *testing.T) {
	tb := testTable()
	type want struct {
		cat                             string
		total, counted, excess, remains int64 // remains -1: no limit
	}
	check := func(name string, lines []Line, o Options, ws []want) map[string]Row {
		t.Helper()
		rows, err := Compute(tb, lines, o)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		by := map[string]Row{}
		for _, r := range rows {
			by[r.Category] = r
			if r.Remaining != nil && *r.Remaining < 0 || r.Excess < 0 || r.Counted+r.Excess != r.Total {
				t.Fatalf("%s: invariant broken %+v", name, r)
			}
		}
		for _, w := range ws {
			r := by[w.cat]
			rem := int64(-1)
			if r.Remaining != nil {
				rem = *r.Remaining
			}
			if r.Total != w.total || r.Counted != w.counted || r.Excess != w.excess || rem != w.remains {
				t.Fatalf("%s: %s = total %d counted %d excess %d remaining %d; want %+v", name, w.cat, r.Total, r.Counted, r.Excess, rem, w)
			}
		}
		return by
	}
	// 1. Home-loan principal alone above the 1,50,000 limit: it fills
	// investments and insurance and the rest is excess there; the principal
	// row itself has no limit of its own.
	check("principal alone", []Line{{Category: HomeLoanPrincipal, Amount: 20_000_000, Pulled: true}}, Options{}, []want{
		{InvestmentsAndInsurance, 20_000_000, 15_000_000, 5_000_000, 0},
		{HomeLoanPrincipal, 20_000_000, 20_000_000, 0, -1},
	})
	// 2. Exactly at the limit: no excess, no room left.
	check("exactly at limit", []Line{{Category: InvestmentsAndInsurance, Amount: 10_000_000}, {Category: HomeLoanPrincipal, Amount: 5_000_000, Pulled: true}},
		Options{}, []want{{InvestmentsAndInsurance, 15_000_000, 15_000_000, 0, 0}})
	// 3. A full self/family premium plus a check-up: the check-up counts in
	// its own 5,000 but the health limit is already full, so the self/family
	// row shows the 5,000 as excess (check-ups never raise a health limit).
	check("full premium plus check-up", []Line{{Category: HealthSelfFamily, Amount: 2_500_000},
		{Category: PreventiveCheckup, Amount: 500_000, CheckupFor: CheckupSelfFamily}}, Options{}, []want{
		{HealthSelfFamily, 3_000_000, 2_500_000, 500_000, 0},
		{PreventiveCheckup, 500_000, 500_000, 0, 0},
	})
	// 4. Check-ups only for parents, beyond 5,000: 5,000 counts inside the
	// parents' limit, the rest stays in the check-up row's excess.
	by := check("parents check-ups", []Line{{Category: PreventiveCheckup, Amount: 800_000, CheckupFor: CheckupParents}}, Options{ParentsSenior: true}, []want{
		{PreventiveCheckup, 800_000, 500_000, 300_000, 0},
		{HealthParents, 500_000, 500_000, 0, 4_500_000},
		{HealthSelfFamily, 0, 0, 0, 2_500_000},
	})
	if by[PreventiveCheckup].CheckupSelf != 0 || by[PreventiveCheckup].CheckupParents != 500_000 || !by[HealthParents].Senior {
		t.Fatalf("parents check-ups %+v", by[PreventiveCheckup])
	}
	// 5. Self/family check-ups first: 4,000 self + 3,000 parents → 4,000 in
	// self/family, 1,000 in parents, 2,000 excess.
	check("self first", []Line{{Category: PreventiveCheckup, Amount: 300_000, CheckupFor: CheckupParents},
		{Category: PreventiveCheckup, Amount: 400_000, CheckupFor: CheckupSelfFamily}}, Options{}, []want{
		{PreventiveCheckup, 700_000, 500_000, 200_000, 0},
		{HealthSelfFamily, 400_000, 400_000, 0, 2_100_000},
		{HealthParents, 100_000, 100_000, 0, 2_400_000},
	})
	// 6. Savings interest: 10,000 (old 80TTA) normally, 50,000 (old 80TTB)
	// when you are a senior; the parents' choice does not change it.
	sav := []Line{{Category: SavingsInterest, Amount: 1_500_000}}
	check("80TTA", sav, Options{ParentsSenior: true}, []want{{SavingsInterest, 1_500_000, 1_000_000, 500_000, 0}})
	check("80TTB", sav, Options{SelfSenior: true}, []want{{SavingsInterest, 1_500_000, 1_500_000, 0, 3_500_000}})
	// 7. Self senior: self/family limit 50,000; parents stay at 25,000.
	check("self senior", []Line{{Category: HealthSelfFamily, Amount: 4_000_000}, {Category: HealthParents, Amount: 4_000_000}},
		Options{SelfSenior: true}, []want{
			{HealthSelfFamily, 4_000_000, 4_000_000, 0, 1_000_000},
			{HealthParents, 4_000_000, 2_500_000, 1_500_000, 0},
		})
	// 8. Uncapped categories never show remaining room or excess; donations
	// keep the 50 % / 100 % split and nothing else.
	by = check("uncapped", []Line{{Category: EducationLoanInterest, Amount: 99_999_999, Pulled: true},
		{Category: Donations, Amount: 1, Eligibility: 50}, {Category: Donations, Amount: 2, Eligibility: 100}, {Category: RentPaid, Amount: 3}},
		Options{}, []want{{EducationLoanInterest, 99_999_999, 99_999_999, 0, -1}, {Donations, 3, 3, 0, -1}, {RentPaid, 3, 3, 0, -1}})
	if by[Donations].Donation50 != 1 || by[Donations].Donation100 != 2 {
		t.Fatalf("donations %+v", by[Donations])
	}
	// 9. NPS above its 50,000 does not spill into investments and insurance.
	check("nps", []Line{{Category: NPSAdditional, Amount: 7_000_000, Pulled: true}}, Options{}, []want{
		{NPSAdditional, 7_000_000, 5_000_000, 2_000_000, 0}, {InvestmentsAndInsurance, 0, 0, 0, 15_000_000},
	})
	// 10. One paisa: exact, nothing rounded.
	check("one paisa", []Line{{Category: InvestmentsAndInsurance, Amount: 15_000_001}}, Options{}, []want{
		{InvestmentsAndInsurance, 15_000_001, 15_000_000, 1, 0},
	})
}

// FY boundaries hold for any time zone's calendar date: the date is what
// the caller computed in the person's zone.
func TestFYStartAtTheBoundaryInIST(t *testing.T) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Skip(err)
	}
	instant := time.Date(2026, time.March, 31, 19, 0, 0, 0, time.UTC) // 1 April 00:30 IST
	if FYStart(instant.In(ist)) != 2026 || FYStart(instant) != 2025 {
		t.Fatal("31 March 19:00 UTC is FY 2026-27 in India and FY 2025-26 in UTC")
	}
}
