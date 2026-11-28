package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/taxcalc"
	"montra/backend/internal/testutil/apitest"
)

// Tax Saver Tracker (India) (docs/WAVE3_FEATURES.md §6, ADR-064): section
// totals equal their entries and stay within the year's limits table
// (remaining room never negative), pulled loan figures equal the Loans
// feature's per-FY figures, PPF contributions pulled from Investments,
// lock and unlock, rent receipts that never carry a PAN, the disclaimer /
// FY / Act / pending-review status on every response, reminders sent once,
// secrets refused, fair use, 404 for everyone else, export and deletion.

// taxYear is the financial year today (IST) is in; the tests need its
// limits table.
func taxYear(t *testing.T, c *apitest.Client) int {
	t.Helper()
	fy := taxcalc.FYStart(istToday(t))
	ys := c.Do(t, http.MethodGet, "/tax-saver/years", nil).Expect(t, http.StatusOK).Data()
	if int(ys["current_start_year"].(float64)) != fy {
		t.Fatalf("current year %v want %d", ys["current_start_year"], fy)
	}
	for _, y := range ys["years"].([]any) {
		if int(ttMap(ttMap(y)["limits"])["start_year"].(float64)) == fy {
			return fy
		}
	}
	t.Skipf("no limits table for FY %s yet: ship backend/internal/taxsaver/limits/fy%d_%02d.json", taxcalc.FYLabel(fy), fy, (fy+1)%100)
	return 0
}

func taxOverview(t *testing.T, c *apitest.Client, fy int) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/tax-saver/years/"+strconv.Itoa(fy), nil).Expect(t, http.StatusOK).Data()
}

func taxRow(t *testing.T, ov map[string]any, cat string) map[string]any {
	t.Helper()
	for _, x := range ov["categories"].([]any) {
		if r := ttMap(x); r["category"] == cat {
			return r
		}
	}
	t.Fatalf("no category %s", cat)
	return nil
}

func taxEntry(t *testing.T, c *apitest.Client, fy int, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/tax-saver/years/"+strconv.Itoa(fy)+"/entries", body, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()
}

func taxDate(fy int, md string) string { return fmt.Sprintf("%d-%s", fy, md) }

// taxLimits checks the limits information every response carries.
func taxLimits(t *testing.T, v any, fy int) {
	t.Helper()
	l := ttMap(v)
	want := "Limits for FY " + taxcalc.FYLabel(fy) + " as recorded by Montra. These deductions apply only under the old tax regime. Check with a tax professional."
	if l["fy"] != taxcalc.FYLabel(fy) || l["disclaimer"] != want || l["act_label"] == "" || l["table_status"] != "pending_review" ||
		l["pending_review"] != true || !strings.Contains(l["review_note"].(string), "verify before release") ||
		l["from"] != taxDate(fy, "04-01") || l["to"] != taxDate(fy+1, "03-31") {
		t.Fatalf("limits info %v", l)
	}
	if fy >= 2026 && l["act_label"] != "Income-tax Act, 2025" || fy == 2025 && l["act_label"] != "Income-tax Act, 1961" {
		t.Fatalf("act %v", l["act_label"])
	}
}

// taxPDFText extracts the text drawn by the report renderer (embedded
// Unicode fonts, read back through their ToUnicode maps).
func taxPDFText(t *testing.T, raw []byte) string {
	t.Helper()
	return pdfText(t, raw)
}

// Section totals equal their entries; caps against the limit with the
// excess shown separately and remaining room never negative; pulled loan
// interest and principal equal loans.FinancialYearInTx; sources count only
// once confirmed; lock takes a snapshot and unlock (confirmed) goes live
// again; every response carries the limits information.
func TestTaxSaverTotalsLoansAndLock(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "taxsaver")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	fy := taxYear(t, c)
	home := createAccount(t, c, map[string]any{"name": "Home loan", "account_type": "loan", "currency": "INR", "opening_balance": "-2500000"})["id"].(string)
	edu := createAccount(t, c, map[string]any{"name": "Edu loan", "account_type": "loan", "currency": "INR", "opening_balance": "-500000"})["id"].(string)
	first := loanFirstDue(t, 14)
	homeLoan := loanCreate(t, c, loanBody(home, first, map[string]any{"lender_label": "SBI Home", "loan_type": "home", "principal": "2500000",
		"annual_rate": "8.5", "tenure_months": 240, "paid_through": 14}))["id"].(string)
	eduLoan := loanCreate(t, c, loanBody(edu, first, map[string]any{"lender_label": "Edu", "loan_type": "education", "principal": "500000",
		"annual_rate": "9", "tenure_months": 60, "paid_through": 14}))["id"].(string)
	car := createAccount(t, c, map[string]any{"name": "Car", "account_type": "loan", "currency": "INR", "opening_balance": "-300000"})["id"].(string)
	loanCreate(t, c, loanBody(car, first, map[string]any{"lender_label": "Car", "loan_type": "car", "principal": "300000", "paid_through": 14}))

	// Before any decision: both loans are pending, nothing pulled counts.
	ov := taxOverview(t, c, fy)
	taxLimits(t, ov["limits"], fy)
	if ov["pending_sources"] != 2.0 || ov["loans_connected"] != true || ov["investments_connected"] != true || ov["locked"] != false ||
		ov["pulled_from"] != "live" || ov["version"] != 0.0 {
		t.Fatalf("overview %v", ov)
	}
	if !strings.Contains(fmt.Sprint(ov["warnings"]), "table_pending_review") || !strings.Contains(fmt.Sprint(ov["warnings"]), "pending_sources") {
		t.Fatalf("warnings %v", ov["warnings"])
	}
	if minorOf(taxRow(t, ov, taxcalc.HomeLoanInterest), "pulled") != 0 {
		t.Fatal("a pending source counted")
	}
	// The pulled figures are the Loans feature's per-FY paid figures.
	want := map[string][2]int64{}
	err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		ys, err := s.WorkerSvcs.Loans.FinancialYearInTx(context.Background(), tx, uid, fy)
		for _, y := range ys {
			want[y.LoanID.String()] = [2]int64{y.InterestPaid.AmountMinor, y.PrincipalPaid.AmountMinor}
		}
		return err
	})
	if err != nil || len(want) != 3 {
		t.Fatalf("FinancialYearInTx %v %v", want, err)
	}
	for _, x := range ov["sources"].([]any) {
		src := ttMap(x)
		w := want[src["id"].(string)]
		if src["kind"] != "loan" || src["status"] != "pending" || src["counted"] != false || src["version"] != 0.0 {
			t.Fatalf("source %v", src)
		}
		for _, l := range src["lines"].([]any) {
			ln := ttMap(l)
			got := minorOf(ln, "amount")
			if ln["part"] == "interest_paid" && got != w[0] || ln["part"] == "principal_paid" && got != w[1] {
				t.Fatalf("line %v want %v", ln, w)
			}
		}
		if src["id"] == homeLoan && len(src["lines"].([]any)) != 2 || src["id"] == eduLoan && len(src["lines"].([]any)) != 1 {
			t.Fatalf("lines %v", src)
		}
	}
	if len(ov["sources"].([]any)) != 2 {
		t.Fatalf("a car loan is not a tax source: %v", ov["sources"])
	}
	// Confirm both (the first time), then the pulled amounts count.
	fys := strconv.Itoa(fy)
	c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/loan/"+homeLoan, map[string]any{"version": 0, "decision": "confirm"}).Expect(t, http.StatusOK)
	ttExpectCode(t, c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/loan/"+eduLoan, map[string]any{"version": 3, "decision": "confirm"}),
		http.StatusConflict, "")
	ov = c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/loan/"+eduLoan, map[string]any{"version": 0, "decision": "confirm"}).
		Expect(t, http.StatusOK).Data()
	taxLimits(t, ov["limits"], fy)
	if ov["pending_sources"] != 0.0 || minorOf(taxRow(t, ov, taxcalc.HomeLoanPrincipal), "pulled") != want[homeLoan][1] ||
		minorOf(taxRow(t, ov, taxcalc.HomeLoanInterest), "pulled") != want[homeLoan][0] ||
		minorOf(taxRow(t, ov, taxcalc.EducationLoanInterest), "pulled") != want[eduLoan][0] {
		t.Fatalf("pulled %v", ov["categories"])
	}

	// Entries: totals equal their entries; the principal counts inside
	// investments and insurance; capped at 1,50,000 with the excess apart.
	taxEntry(t, c, fy, map[string]any{"category": "investments_and_insurance", "description": "LIC premium", "amount": "140000",
		"date": taxDate(fy, "06-15"), "reference_last4": "7788"})
	taxEntry(t, c, fy, map[string]any{"category": "investments_and_insurance", "description": "PPF deposit", "amount": "20000.50",
		"date": taxDate(fy+1, "03-31")})
	taxEntry(t, c, fy, map[string]any{"category": "health_insurance_parents", "description": "Parents' policy", "amount": "30000",
		"date": taxDate(fy, "09-01")})
	taxEntry(t, c, fy, map[string]any{"category": "preventive_health_checkup", "description": "Check-up", "amount": "6000",
		"date": taxDate(fy, "10-01"), "checkup_for": "self_family"})
	taxEntry(t, c, fy, map[string]any{"category": "donations", "description": "Relief fund", "amount": "1000", "date": taxDate(fy, "08-15"),
		"donation_eligibility": 100})
	taxEntry(t, c, fy, map[string]any{"category": "rent_paid", "description": "Rent April", "amount": "15000", "date": taxDate(fy, "04-05")})
	ov = taxOverview(t, c, fy)
	list := c.Do(t, http.MethodGet, "/tax-saver/years/"+fys+"/entries", nil).Expect(t, http.StatusOK).Data()
	taxLimits(t, list["limits"], fy)
	sums := map[string]int64{}
	for _, e := range list["entries"].([]any) {
		sums[ttMap(e)["category"].(string)] += minorOf(ttMap(e), "amount")
	}
	for _, x := range ov["categories"].([]any) {
		r := ttMap(x)
		total, counted, excess := minorOf(r, "total"), minorOf(r, "counted"), minorOf(r, "excess")
		if minorOf(r, "entered") != sums[r["category"].(string)] {
			t.Fatalf("%s entered %v want %d", r["category"], r["entered"], sums[r["category"].(string)])
		}
		if total != minorOf(r, "entered")+minorOf(r, "pulled")+minorOf(r, "included") || counted+excess != total || excess < 0 {
			t.Fatalf("row %v", r)
		}
		if r["limit"] != nil {
			lim := minorOf(r, "limit")
			if counted > lim || minorOf(r, "remaining") < 0 || minorOf(r, "remaining") != max(lim-total, 0) {
				t.Fatalf("capped row %v", r)
			}
		} else if r["remaining"] != nil || excess != 0 {
			t.Fatalf("uncapped row %v", r)
		}
		if ttMap(r["explanation"])["formula"] == "" || r["section_label"] == "" {
			t.Fatalf("explanation %v", r)
		}
	}
	inv := taxRow(t, ov, taxcalc.InvestmentsAndInsurance)
	if minorOf(inv, "entered") != 16_000_050 || minorOf(inv, "included") != want[homeLoan][1] || minorOf(inv, "counted") != 15_000_000 ||
		minorOf(inv, "excess") != 1_000_050+want[homeLoan][1] || minorOf(inv, "remaining") != 0 {
		t.Fatalf("investments %v", inv)
	}
	if fy >= 2026 && (inv["former_section"] != "80C" || inv["section_label"] != "Income-tax Act, 2025 — section reference pending review") {
		t.Fatalf("labels %v", inv)
	}
	pc := taxRow(t, ov, taxcalc.PreventiveCheckup)
	if minorOf(pc, "counted") != 500_000 || minorOf(pc, "excess") != 100_000 || minorOf(taxRow(t, ov, taxcalc.HealthSelfFamily), "included") != 500_000 {
		t.Fatalf("check-up %v", pc)
	}
	par := taxRow(t, ov, taxcalc.HealthParents)
	if minorOf(par, "limit") != 2_500_000 || minorOf(par, "excess") != 500_000 || par["senior_variant"] != false {
		t.Fatalf("parents %v", par)
	}
	// The senior choice switches the parents' limit to 50,000.
	ov = c.Do(t, http.MethodPatch, "/tax-saver/years/"+fys, map[string]any{"version": 0, "self_senior": false, "parents_senior": true}).
		Expect(t, http.StatusOK).Data()
	if par = taxRow(t, ov, taxcalc.HealthParents); minorOf(par, "limit") != 5_000_000 || minorOf(par, "remaining") != 2_000_000 || par["senior_variant"] != true {
		t.Fatalf("senior parents %v", par)
	}
	version := ov["version"]

	// Lock: a snapshot. Entries cannot change; ignoring a source later does
	// not change the locked year.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/lock", map[string]any{"version": 0}), http.StatusConflict, "")
	locked := c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/lock", map[string]any{"version": version}).Expect(t, http.StatusOK).Data()
	taxLimits(t, locked["limits"], fy)
	if locked["locked"] != true || locked["pulled_from"] != "snapshot" || locked["locked_at"] == nil {
		t.Fatalf("locked %v", locked)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/entries", map[string]any{"category": "rent_paid", "description": "May",
		"amount": "1", "date": taxDate(fy, "05-05")}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "tax_year_locked")
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/tax-saver/years/"+fys, map[string]any{"version": locked["version"], "self_senior": false,
		"parents_senior": false}),
		http.StatusUnprocessableEntity, "tax_year_locked")
	c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/loan/"+homeLoan, map[string]any{"version": 1, "decision": "ignore"}).Expect(t, http.StatusOK)
	again := taxOverview(t, c, fy)
	if minorOf(taxRow(t, again, taxcalc.HomeLoanInterest), "pulled") != want[homeLoan][0] || again["pulled_from"] != "snapshot" {
		t.Fatalf("the snapshot changed: %v", taxRow(t, again, taxcalc.HomeLoanInterest))
	}
	// Unlock needs confirmation; then the live (ignored) source no longer counts.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/unlock", map[string]any{"version": again["version"], "confirm": false}),
		http.StatusUnprocessableEntity, "unlock_not_confirmed")
	open := c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/unlock", map[string]any{"version": again["version"], "confirm": true}).
		Expect(t, http.StatusOK).Data()
	if open["locked"] != false || open["pulled_from"] != "live" || minorOf(taxRow(t, open, taxcalc.HomeLoanInterest), "pulled") != 0 {
		t.Fatalf("unlocked %v", open)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/unlock", map[string]any{"version": open["version"], "confirm": true}),
		http.StatusUnprocessableEntity, "tax_year_not_locked")
	ttExpectCode(t, c.Do(t, http.MethodGet, "/tax-saver/years/2019", nil), http.StatusUnprocessableEntity, "tax_year_not_supported")
}

// PPF contributions from Investments are pulled into investments and
// insurance once confirmed; a mutual fund is offered as ELSS only with the
// confirm_only_if_elss hint; NPS counts in the additional NPS category or,
// by choice, in investments and insurance.
func TestTaxSaverInvestmentContributions(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "taxinv"))
	fy := taxYear(t, c)
	fys := strconv.Itoa(fy)
	td := istToday(t).Format(day)
	start := taxDate(fy, "04-01")
	ppf := invID(invCreate(t, c, map[string]any{"holding_type": "ppf", "label": "PPF SBI", "currency": "INR", "started_on": start}))
	invFlow(t, c, ppf, map[string]any{"kind": "invest", "date": start, "amount": "50000"})
	invFlow(t, c, ppf, map[string]any{"kind": "invest", "date": td, "amount": "25000.25"})
	voidedID := ""
	for _, f := range invFlow(t, c, ppf, map[string]any{"kind": "invest", "date": td, "amount": "999"})["flows"].([]any) {
		if invMinor(ttMap(f)["amount"]) == 99_900 {
			voidedID = ttMap(f)["id"].(string)
		}
	}
	c.Do(t, http.MethodPost, "/investments/holdings/"+ppf+"/flows/"+voidedID+"/void", nil).Expect(t, http.StatusOK)
	mf := invID(invCreate(t, c, map[string]any{"holding_type": "mutual_fund", "label": "Tax saver fund", "currency": "INR", "started_on": start}))
	invFlow(t, c, mf, map[string]any{"kind": "sip", "date": td, "amount": "12000"})
	nps := invID(invCreate(t, c, map[string]any{"holding_type": "nps", "label": "NPS Tier 1", "currency": "INR", "started_on": start}))
	invFlow(t, c, nps, map[string]any{"kind": "invest", "date": td, "amount": "40000"})

	ov := taxOverview(t, c, fy)
	srcs := map[string]map[string]any{}
	for _, x := range ov["sources"].([]any) {
		srcs[ttMap(x)["id"].(string)] = ttMap(x)
	}
	p := srcs[ppf]
	if p == nil || p["kind"] != "investment" || p["detail"] != "ppf" || p["status"] != "pending" || p["hint"] != nil ||
		minorOf(ttMap(p["lines"].([]any)[0]), "amount") != 7_500_025 || ttMap(p["lines"].([]any)[0])["category"] != "investments_and_insurance" {
		t.Fatalf("ppf source %v", p)
	}
	if m := srcs[mf]; m == nil || m["detail"] != "elss" || m["hint"] != "confirm_only_if_elss" || m["status"] != "pending" {
		t.Fatalf("mutual fund %v", m)
	}
	if n := srcs[nps]; n == nil || n["category"] != "nps_additional" || len(n["category_options"].([]any)) != 2 {
		t.Fatalf("nps %v", n)
	}
	if minorOf(taxRow(t, ov, taxcalc.InvestmentsAndInsurance), "pulled") != 0 {
		t.Fatal("pending contributions counted")
	}
	ov = c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/investment/"+ppf, map[string]any{"version": 0, "decision": "confirm"}).
		Expect(t, http.StatusOK).Data()
	if minorOf(taxRow(t, ov, taxcalc.InvestmentsAndInsurance), "pulled") != 7_500_025 {
		t.Fatalf("ppf pulled %v", taxRow(t, ov, taxcalc.InvestmentsAndInsurance))
	}
	ttExpectCode(t, c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/investment/"+ppf, map[string]any{"version": 1, "decision": "confirm",
		"category": "nps_additional"}), http.StatusUnprocessableEntity, "")
	ov = c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/investment/"+nps, map[string]any{"version": 0, "decision": "confirm",
		"category": "investments_and_insurance"}).Expect(t, http.StatusOK).Data()
	if minorOf(taxRow(t, ov, taxcalc.InvestmentsAndInsurance), "pulled") != 11_500_025 || minorOf(taxRow(t, ov, taxcalc.NPSAdditional), "pulled") != 0 {
		t.Fatalf("nps by choice %v", ov["categories"])
	}
	ov = c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/investment/"+mf, map[string]any{"version": 0, "decision": "ignore"}).
		Expect(t, http.StatusOK).Data()
	if minorOf(taxRow(t, ov, taxcalc.InvestmentsAndInsurance), "pulled") != 11_500_025 || ov["pending_sources"] != 0.0 {
		t.Fatalf("ignored fund %v", ov)
	}
	// Someone else's holding is not a source of yours.
	other, _ := s.Login(t, s.Register(t, "taxinvsnoop"))
	ttExpectCode(t, other.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/investment/"+ppf, map[string]any{"version": 0, "decision": "confirm"}),
		http.StatusNotFound, "")
}

// Entries: by hand and from a transaction, FY boundaries, sub-limit
// fields, secrets and masked references refused, versions, removal kept as
// history, the 2,000-per-year cap, and 404 for everyone else.
func TestTaxSaverEntriesValidationCapsAndPrivacy(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "taxentry")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	other, _ := s.Login(t, s.Register(t, "taxentrysnoop"))
	fy := taxYear(t, c)
	fys := strconv.Itoa(fy)
	post := func(body map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/entries", body, "Idempotency-Key", key())
	}
	base := func(extra map[string]any) map[string]any {
		b := map[string]any{"category": "investments_and_insurance", "description": "ELSS", "amount": "1000", "date": taxDate(fy, "07-01")}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	// FY boundaries: 31 March is in the year, 1 April is the next.
	post(base(map[string]any{"date": taxDate(fy+1, "03-31")})).Expect(t, http.StatusCreated)
	post(base(map[string]any{"date": taxDate(fy, "04-01")})).Expect(t, http.StatusCreated)
	ttExpectCode(t, post(base(map[string]any{"date": taxDate(fy+1, "04-01")})), http.StatusUnprocessableEntity, "date_outside_year")
	ttExpectCode(t, post(base(map[string]any{"date": taxDate(fy, "03-31")})), http.StatusUnprocessableEntity, "date_outside_year")
	// Secrets: PAN, Aadhaar, account numbers; references keep 4 characters.
	for field, v := range map[string]string{"description": "Landlord PAN ABCPE1234F", "notes": "aadhaar 2345 6789 0124",
		"description2": "policy number 123456789012"} {
		f := strings.TrimSuffix(field, "2")
		r := post(base(map[string]any{f: v}))
		if got, _ := convDetail(t, r); r.Status != http.StatusUnprocessableEntity || got != "contains_secret" {
			t.Fatalf("%s %q = %d %s", f, v, r.Status, r.Raw)
		}
	}
	if got, _ := convDetail(t, post(base(map[string]any{"reference_last4": "POL12345"}))); got != "masked_only" {
		t.Fatal("a full reference was accepted")
	}
	// Sub-limit fields.
	ttExpectCode(t, post(base(map[string]any{"category": "preventive_health_checkup"})), http.StatusUnprocessableEntity, "")
	ttExpectCode(t, post(base(map[string]any{"category": "donations"})), http.StatusUnprocessableEntity, "")
	ttExpectCode(t, post(base(map[string]any{"checkup_for": "parents"})), http.StatusUnprocessableEntity, "")

	// From a transaction: amount and date from it; one live entry per transaction.
	today := istToday(t)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "900000",
		"opening_date": today.AddDate(-1, 0, 0).Format(day)})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "USD", "account_type": "bank", "currency": "USD", "opening_balance": "900"})["id"].(string)
	prem := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "25000", "local_date": today.Format(day),
		"description": "LIC premium"})["id"].(string)
	e := taxEntry(t, c, fy, map[string]any{"category": "investments_and_insurance", "transaction_id": prem})
	if e["source"] != "transaction" || minorOf(e, "amount") != 2_500_000 || e["description"] != "LIC premium" || e["date"] != today.Format(day) {
		t.Fatalf("from a transaction %v", e)
	}
	taxLimits(t, e["limits"], fy)
	r := post(map[string]any{"category": "investments_and_insurance", "transaction_id": prem})
	if got, _ := convDetail(t, r); r.Status != http.StatusConflict || got != "transaction_already_used" {
		t.Fatalf("reused %d %s", r.Status, r.Raw)
	}
	small := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "100", "local_date": today.Format(day)})["id"].(string)
	ttExpectCode(t, post(map[string]any{"category": "rent_paid", "transaction_id": small, "amount": "101"}), http.StatusUnprocessableEntity,
		"amount_exceeds_transaction")
	ttExpectCode(t, post(map[string]any{"category": "savings_interest", "transaction_id": small}), http.StatusUnprocessableEntity, "transaction_not_usable")
	dollars := createTx(t, c, map[string]any{"type": "expense", "account_id": usd, "amount": "10", "local_date": today.Format(day)})["id"].(string)
	ttExpectCode(t, post(map[string]any{"category": "rent_paid", "transaction_id": dollars}), http.StatusUnprocessableEntity, "currency_not_inr")
	ttExpectCode(t, other.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/entries", map[string]any{"category": "rent_paid", "transaction_id": prem},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "")

	// Versioned edits; removal keeps the entry as history.
	id := e["id"].(string)
	upd := map[string]any{"version": e["version"], "category": "investments_and_insurance", "description": "LIC premium (self)", "amount": "20000"}
	e = c.Do(t, http.MethodPatch, "/tax-saver/entries/"+id, upd).Expect(t, http.StatusOK).Data()
	if minorOf(e, "amount") != 2_000_000 || e["version"] != 2.0 {
		t.Fatalf("edit %v", e)
	}
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/tax-saver/entries/"+id, upd), http.StatusConflict, "")
	gone := c.Do(t, http.MethodPost, "/tax-saver/entries/"+id+"/remove", map[string]any{"version": 2}).Expect(t, http.StatusOK).Data()
	if gone["removed"] != true {
		t.Fatalf("removed %v", gone)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/entries/"+id+"/remove", map[string]any{"version": 3}), http.StatusUnprocessableEntity, "entry_removed")
	hist := c.Do(t, http.MethodGet, "/tax-saver/years/"+fys+"/entries?include_removed=true", nil).Expect(t, http.StatusOK).Data()
	live := c.Do(t, http.MethodGet, "/tax-saver/years/"+fys+"/entries", nil).Expect(t, http.StatusOK).Data()
	if len(hist["entries"].([]any)) != len(live["entries"].([]any))+1 {
		t.Fatal("a removed entry is kept as history only")
	}
	// The transaction is free again once its entry is removed.
	taxEntry(t, c, fy, map[string]any{"category": "investments_and_insurance", "transaction_id": prem})

	// Everyone else gets 404 on every route of an entry.
	keep := taxEntry(t, c, fy, base(nil))
	kid := keep["id"].(string)
	for _, rq := range []struct {
		m, p string
		b    any
	}{
		{http.MethodGet, "/tax-saver/entries/" + kid, nil},
		{http.MethodPatch, "/tax-saver/entries/" + kid, map[string]any{"version": 1, "category": "rent_paid", "description": "x", "amount": "1"}},
		{http.MethodPost, "/tax-saver/entries/" + kid + "/remove", map[string]any{"version": 1}},
		{http.MethodPost, "/tax-saver/entries/" + kid + "/proofs", map[string]any{"version": 1, "file_id": kid}},
		{http.MethodDelete, "/tax-saver/entries/" + kid + "/proofs/" + kid + "?version=1", nil},
	} {
		ttExpectCode(t, other.Do(t, rq.m, rq.p, rq.b), http.StatusNotFound, "")
	}
	if ov := taxOverview(t, other, fy); ov["entry_count"] != 0.0 || len(ov["sources"].([]any)) != 0 {
		t.Fatalf("someone else's year shows nothing of yours: %v", ov)
	}

	// Fair use: 2,000 live entries per year (removed ones do not count).
	s.Env.ExecWorker(t, `insert into tax_saver_entries (user_id, fy_start, category, description, amount_minor, entry_date)
		select $1, $2, 'rent_paid', 'Bulk ' || g, 100, make_date($2, 5, 1) from generate_series(1, 2000 - (select count(*)::int
		from tax_saver_entries where user_id = $1 and fy_start = $2 and removed_at is null)) g`, uid, fy)
	ttExpectCode(t, post(base(nil)), http.StatusUnprocessableEntity, "record_limit_reached")
	c.Do(t, http.MethodPost, "/tax-saver/entries/"+kid+"/remove", map[string]any{"version": 1}).Expect(t, http.StatusOK)
	post(base(nil)).Expect(t, http.StatusCreated)
	if l := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); l["max_tax_saver_entries_per_year"] != 2000.0 {
		t.Fatalf("limits %v", l["max_tax_saver_entries_per_year"])
	}
}

// Proofs (private tax_proof files; location refused), rent receipts whose
// PDF carries a blank Landlord PAN line and never a PAN, and the proof pack
// (PDF + CSV) with the limits information; signed downloads only.
func TestTaxSaverProofsRentReceiptsAndProofPack(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "taxdocs"))
	other, _ := s.Login(t, s.Register(t, "taxdocsnoop"))
	fy := taxYear(t, c)
	fys := strconv.Itoa(fy)
	// A proof photo that records a location is refused.
	gps := intentFor(t, c, "tax_proof", "geo.jpg", gpsJPEG(t))
	if r := putContent(t, c, gps, gpsJPEG(t)); r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Raw), "location_metadata") {
		t.Fatalf("location photo = %d %s", r.Status, r.Raw)
	}
	proof := uploadFile(t, c, "tax_proof", "premium.png", "image/png", pngBytes(t))
	e := taxEntry(t, c, fy, map[string]any{"category": "health_insurance_self_family", "description": "Star Health premium", "amount": "18000",
		"date": taxDate(fy, "06-10"), "reference_last4": "7788", "proof_file_ids": []string{proof}})
	if len(e["proofs"].([]any)) != 1 || ttMap(e["proofs"].([]any)[0])["file_id"] != proof {
		t.Fatalf("proof %v", e["proofs"])
	}
	taxEntry(t, c, fy, map[string]any{"category": "donations", "description": "=HYPERLINK(\"http://x.example\") relief", "amount": "500",
		"date": taxDate(fy, "08-01"), "donation_eligibility": 50})
	receipt := uploadFile(t, c, "receipt", "r.png", "image/png", pngBytes(t))
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/entries/"+e["id"].(string)+"/proofs", map[string]any{"version": e["version"], "file_id": receipt}),
		http.StatusUnprocessableEntity, "")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/entries/"+e["id"].(string)+"/proofs", map[string]any{"version": e["version"], "file_id": proof}),
		http.StatusConflict, "proof_already_attached")

	// Rent receipts: quarterly, no stored PAN anywhere, the PAN line blank.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/rent-receipts", map[string]any{"tenant_name": "Asha Rao",
		"landlord_name": "Ravi ABCPE1234F", "property_label": "Flat 2", "monthly_rent": "15000", "from_month": taxDate(fy, "04"),
		"to_month": taxDate(fy, "09"), "frequency": "monthly"}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "contains_secret")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/rent-receipts", map[string]any{"tenant_name": "Asha Rao",
		"landlord_name": "Ravi Kumar", "property_label": "Flat 2", "monthly_rent": "15000", "from_month": taxDate(fy+1, "04"),
		"to_month": taxDate(fy+1, "04"), "frequency": "monthly"}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "date_outside_year")
	rentKey := key()
	rentBody := map[string]any{"tenant_name": "Asha Rao", "landlord_name": "Ravi Kumar", "property_label": "Flat 2, MG Road, Pune",
		"monthly_rent": "15000", "from_month": taxDate(fy, "05"), "to_month": taxDate(fy+1, "02"), "frequency": "quarterly"}
	doc := c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/rent-receipts", rentBody, "Idempotency-Key", rentKey).Expect(t, http.StatusCreated).Data()
	if doc["kind"] != "rent_receipts" || doc["receipt_count"] != 4.0 || doc["has_csv"] != false {
		t.Fatalf("receipts %v", doc)
	}
	again := c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/rent-receipts", rentBody, "Idempotency-Key", rentKey).Expect(t, http.StatusCreated)
	if ttMap(again.Data())["id"] != doc["id"] {
		t.Fatal("a retried generation made a second document")
	}
	acc := c.Do(t, http.MethodPost, "/tax-saver/documents/"+doc["id"].(string)+"/access", map[string]any{"file": "pdf"}).Expect(t, http.StatusOK).Data()
	txt := taxPDFText(t, ownDownload(t, s, acc["url"].(string)))
	for _, want := range []string{"Asha Rao", "Ravi Kumar", "Flat 2, MG Road, Pune", "Landlord PAN", "______________________ (fill in by hand)",
		"Rent receipt 4 of 4", "Rs 30000.00 (2 month(s) at Rs 15000.00)", "Rs 45000.00 (3 month(s)", "FY " + taxcalc.FYLabel(fy),
		"These deductions apply only under the old tax regime", "pending review", "Act: Income-tax Act, "} {
		if !strings.Contains(txt, want) {
			t.Fatalf("receipts PDF lacks %q:\n%s", want, txt)
		}
	}
	if flat := strings.Join(strings.Fields(txt), " "); !strings.Contains(flat, taxcalc.Disclaimer(fy)) {
		t.Fatalf("the receipts do not carry the whole disclaimer:\n%s", txt)
	}
	if regexp.MustCompile(`(?i)\b[a-z]{3}[abcfghjlpt][a-z][0-9]{4}[a-z]\b`).MatchString(txt) {
		t.Fatalf("a PAN in the receipts:\n%s", txt)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/documents/"+doc["id"].(string)+"/access", map[string]any{"file": "csv"}), http.StatusNotFound, "")

	// The proof pack: PDF (with the proof as a page) and CSV.
	pack := c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/proof-pack", map[string]any{"include_proofs": true}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()
	if pack["kind"] != "proof_pack" || pack["has_csv"] != true {
		t.Fatalf("pack %v", pack)
	}
	pa := c.Do(t, http.MethodPost, "/tax-saver/documents/"+pack["id"].(string)+"/access", map[string]any{"file": "pdf"}).Expect(t, http.StatusOK).Data()
	raw := ownDownload(t, s, pa["url"].(string))
	ptxt := taxPDFText(t, raw)
	for _, want := range []string{"Tax Saver proof pack, FY " + taxcalc.FYLabel(fy), "Star Health premium", "18000.00", "7788", "Proof for entry 2",
		"Limits for FY " + taxcalc.FYLabel(fy) + " as recorded by Montra"} {
		if !strings.Contains(ptxt, want) {
			t.Fatalf("pack PDF lacks %q:\n%s", want, ptxt)
		}
	}
	// Every PDF carries the FY, the Act, the review status and the whole
	// disclaimer; FY 2026-27 shows "formerly …" hints and no new section
	// numbers; FY 2025-26 the 1961 Act labels.
	flatPack := strings.Join(strings.Fields(ptxt), " ")
	for _, want := range []string{"Financial year: FY " + taxcalc.FYLabel(fy), "Limits table: pending review", taxcalc.Disclaimer(fy),
		"Limits table pending review: verify before release"} {
		if !strings.Contains(flatPack, want) {
			t.Fatalf("pack PDF lacks %q:\n%s", want, ptxt)
		}
	}
	if fy >= 2026 {
		for _, want := range []string{"Act: Income-tax Act, 2025", "(formerly 80C)", "(formerly 80CCD(1B))", "(formerly 80TTA / 80TTB)", "(formerly 24(b))"} {
			if !strings.Contains(flatPack, want) {
				t.Fatalf("pack PDF lacks %q:\n%s", want, ptxt)
			}
		}
		if regexp.MustCompile(`Section \d`).MatchString(ptxt) {
			t.Fatalf("an FY 2026-27 pack names a section number:\n%s", ptxt)
		}
	} else if !strings.Contains(flatPack, "Act: Income-tax Act, 1961") || !strings.Contains(flatPack, "Section 80C") {
		t.Fatalf("FY 2025-26 labels:\n%s", ptxt)
	}
	if !bytes.Contains(raw, []byte("/Subtype /Image")) {
		t.Fatal("the proof picture is not a page")
	}
	ca := c.Do(t, http.MethodPost, "/tax-saver/documents/"+pack["id"].(string)+"/access", map[string]any{"file": "csv"}).Expect(t, http.StatusOK).Data()
	csv := string(ownDownload(t, s, ca["url"].(string)))
	if !strings.Contains(csv, "Star Health premium") || !strings.Contains(csv, "Health ins.: self & family") ||
		!strings.Contains(csv, "pending review") || !strings.Contains(csv, taxcalc.Disclaimer(fy)) {
		t.Fatalf("csv %s", csv)
	}
	// Formula-injection safe: a cell that starts with = is quoted as text.
	if !strings.Contains(csv, "'=HYPERLINK") || regexp.MustCompile(`(^|,|\n)"?=HYPERLINK`).MatchString(csv) {
		t.Fatalf("csv formula cell not neutralised:\n%s", csv)
	}
	docs := c.Do(t, http.MethodGet, "/tax-saver/years/"+fys+"/documents", nil).Expect(t, http.StatusOK).Data()
	taxLimits(t, docs["limits"], fy)
	if len(docs["documents"].([]any)) != 2 {
		t.Fatalf("documents %v", docs)
	}
	ttExpectCode(t, other.Do(t, http.MethodPost, "/tax-saver/documents/"+pack["id"].(string)+"/access", map[string]any{"file": "pdf"}), http.StatusNotFound, "")
	if d := other.Do(t, http.MethodGet, "/tax-saver/years/"+fys+"/documents", nil).Expect(t, http.StatusOK).Data(); len(d["documents"].([]any)) != 0 {
		t.Fatal("someone else sees the documents")
	}
	// An empty year has nothing to export.
	ttExpectCode(t, other.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/proof-pack", map[string]any{}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "tax_year_empty")
}

// "Time to gather your investment proofs." is sent once in December and
// once in January (from 9:00 in the person's time zone), never to someone
// who turned it off, with safe text and no IDs in the link.
func TestTaxSaverRemindersSentOnce(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "taxremind")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	quiet, _ := s.Login(t, s.Register(t, "taxquiet"))
	// Someone who only looked at the Tax Saver (no write) has not used it.
	never, _ := s.Login(t, s.Register(t, "taxnever"))
	fy := taxYear(t, c)
	taxOverview(t, never, fy)
	never.Do(t, http.MethodGet, "/tax-saver/settings", nil).Expect(t, http.StatusOK)
	taxEntry(t, c, fy, map[string]any{"category": "rent_paid", "description": "Rent", "amount": "15000", "date": taxDate(fy, "04-05")})
	st := quiet.Do(t, http.MethodGet, "/tax-saver/settings", nil).Expect(t, http.StatusOK).Data()
	if st["reminders_enabled"] != true || st["version"] != 0.0 {
		t.Fatalf("defaults %v", st)
	}
	if st = quiet.Do(t, http.MethodPut, "/tax-saver/settings", map[string]any{"version": 0, "reminders_enabled": false, "widget_pinned": false}).
		Expect(t, http.StatusOK).Data(); st["reminders_enabled"] != false || st["version"] != 1.0 {
		t.Fatalf("opted out %v", st)
	}
	ttExpectCode(t, quiet.Do(t, http.MethodPut, "/tax-saver/settings", map[string]any{"version": 0, "reminders_enabled": true,
		"widget_pinned": false}), http.StatusConflict, "")
	ist := ttIST(t)
	run := func(at time.Time) {
		t.Helper()
		s.WorkerSvcs.TaxSaver.Now = func() time.Time { return at }
		for i := 0; i < 2; i++ {
			if err := s.WorkerSvcs.TaxSaver.Reminders(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		s.RunJobs(t)
	}
	count := func(cl *apitest.Client) int {
		n := 0
		for _, x := range cl.Do(t, http.MethodGet, "/notifications?limit=100", nil).Expect(t, http.StatusOK).List() {
			m := ttMap(x)
			if m["event_type"] != "tax_saver_proofs_reminder" {
				continue
			}
			n++
			if m["title"] != "Time to gather your investment proofs." || m["category"] != "tax_saver" || m["deep_link"] != "/tax-saver" ||
				regexp.MustCompile(`\d`).MatchString(m["title"].(string)+m["body"].(string)) {
				t.Fatalf("notification %v", m)
			}
		}
		return n
	}
	run(time.Date(fy, time.November, 30, 23, 0, 0, 0, ist))
	run(time.Date(fy, time.December, 1, 8, 0, 0, 0, ist))
	if count(c) != 0 {
		t.Fatal("reminded before December 9:00")
	}
	run(time.Date(fy, time.December, 1, 9, 30, 0, 0, ist))
	run(time.Date(fy, time.December, 20, 10, 0, 0, 0, ist))
	if count(c) != 1 {
		t.Fatalf("december %d", count(c))
	}
	run(time.Date(fy+1, time.January, 2, 9, 0, 0, 0, ist))
	run(time.Date(fy+1, time.January, 31, 18, 0, 0, 0, ist))
	run(time.Date(fy+1, time.February, 2, 9, 0, 0, 0, ist))
	if count(c) != 2 || count(quiet) != 0 || count(never) != 0 {
		t.Fatalf("january %d quiet %d never used %d", count(c), count(quiet), count(never))
	}
	if n := ownWorkerCount(t, s, `select count(*) from tax_saver_reminders where user_id = $1 and fy_start = $2`, uid, fy); n != 2 {
		t.Fatalf("markers %d", n)
	}
}

// The dashboard widget shows January–March unless pinned; search finds
// entries; the export carries every Tax Saver record and deletion removes
// them.
func TestTaxSaverWidgetSearchExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "taxlife")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	fy := taxYear(t, c)
	ist := ttIST(t)
	defer func() { s.Svcs.TaxSaver.Now = nil }()
	s.Svcs.TaxSaver.Now = func() time.Time { return time.Date(fy, time.November, 10, 12, 0, 0, 0, ist) }
	w := c.Do(t, http.MethodGet, "/tax-saver/summary", nil).Expect(t, http.StatusOK).Data()
	if w["show"] != false || w["in_season"] != false || w["supported"] != true {
		t.Fatalf("november %v", w)
	}
	taxLimits(t, w["limits"], fy)
	st := c.Do(t, http.MethodPut, "/tax-saver/settings", map[string]any{"version": 0, "reminders_enabled": true, "widget_pinned": true}).
		Expect(t, http.StatusOK).Data()
	if w = c.Do(t, http.MethodGet, "/tax-saver/summary", nil).Expect(t, http.StatusOK).Data(); w["show"] != true || w["pinned"] != true {
		t.Fatalf("pinned %v", w)
	}
	c.Do(t, http.MethodPut, "/tax-saver/settings", map[string]any{"version": st["version"], "reminders_enabled": true, "widget_pinned": false}).
		Expect(t, http.StatusOK)
	s.Svcs.TaxSaver.Now = func() time.Time { return time.Date(fy+1, time.February, 10, 12, 0, 0, 0, ist) }
	if w = c.Do(t, http.MethodGet, "/tax-saver/summary", nil).Expect(t, http.StatusOK).Data(); w["show"] != true || w["in_season"] != true {
		t.Fatalf("february %v", w)
	}
	s.Svcs.TaxSaver.Now = nil
	ws := c.Do(t, http.MethodGet, "/dashboard/widgets", nil).Expect(t, http.StatusOK).List()
	if !strings.Contains(fmt.Sprint(ws), "tax_saver") {
		t.Fatal("the widget is not in the registry")
	}

	e := taxEntry(t, c, fy, map[string]any{"category": "donations", "description": "Prime Minister relief fund", "amount": "5000",
		"date": taxDate(fy, "08-15"), "donation_eligibility": 100, "proof_file_ids": []string{uploadFile(t, c, "tax_proof", "80g.pdf", "application/pdf",
			[]byte("%PDF-1.4\n1 0 obj\n<< >>\nendobj\ntrailer\n<< >>\n%%EOF\n"))}})
	hits := c.Do(t, http.MethodGet, "/search?q=relief&scope=tax_entries", nil).Expect(t, http.StatusOK).Data()["tax_entries"].([]any)
	if len(hits) != 1 || ttMap(hits[0])["id"] != e["id"] || ttMap(hits[0])["start_year"] != float64(fy) {
		t.Fatalf("search %v", hits)
	}
	other, _ := s.Login(t, s.Register(t, "taxlifesnoop"))
	if h := other.Do(t, http.MethodGet, "/search?q=relief&scope=tax_entries", nil).Expect(t, http.StatusOK).Data()["tax_entries"].([]any); len(h) != 0 {
		t.Fatal("someone else finds the entry")
	}
	c.Do(t, http.MethodPost, "/tax-saver/years/"+strconv.Itoa(fy)+"/rent-receipts", map[string]any{"tenant_name": "A", "landlord_name": "B",
		"property_label": "C", "monthly_rent": "100", "from_month": taxDate(fy, "04"), "to_month": taxDate(fy, "04"), "frequency": "monthly"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)
	ov := taxOverview(t, c, fy)
	c.Do(t, http.MethodPost, "/tax-saver/years/"+strconv.Itoa(fy)+"/lock", map[string]any{"version": ov["version"]}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `insert into tax_saver_reminders (user_id, fy_start, month) values ($1, $2, 12)`, uid, fy)

	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	ex := c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := c.Do(t, http.MethodGet, "/me/export/"+ex["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
	raw := ownDownload(t, s, acc["url"].(string))
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, zf := range zr.File {
		rc, _ := zf.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[zf.Name] = string(b)
	}
	for name, want := range map[string]string{"tax_saver_entries.json": "Prime Minister relief fund", "tax_saver_entry_proofs.json": e["id"].(string),
		"tax_saver_years.json": "locked_snapshot", "tax_saver_documents.json": "rent_receipts", "tax_saver_settings.json": "widget_pinned",
		"tax_saver_reminders.json": strconv.Itoa(fy)} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.200q (want %q)", name, got, want)
		}
	}
	if _, ok := files["tax_saver_sources.json"]; !ok {
		t.Fatal("export has no tax_saver_sources")
	}

	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"tax_saver_settings", "tax_saver_years", "tax_saver_entries", "tax_saver_entry_proofs", "tax_saver_sources",
		"tax_saver_documents", "tax_saver_reminders"} {
		if n := ownWorkerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, uid); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}

// Pulled sources at the edges: non-INR loans and holdings never count (even
// once confirmed) and are not waiting for a decision; a mutual fund counts
// only once the person confirms it is ELSS; a confirmed loan or holding
// that is archived afterwards keeps counting what was paid in the year
// (archiving hides it from lists, it does not undo the payments), and the
// locked snapshot keeps it either way; a locked year refuses entry edits
// and removals but still takes proofs.
func TestTaxSaverSourceEdgesAndLockedEntries(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "taxedges"))
	fy := taxYear(t, c)
	fys := strconv.Itoa(fy)
	first := loanFirstDue(t, 4)
	inrAcct := createAccount(t, c, map[string]any{"name": "Home loan", "account_type": "loan", "currency": "INR", "opening_balance": "-2500000"})["id"].(string)
	usdAcct := createAccount(t, c, map[string]any{"name": "US loan", "account_type": "loan", "currency": "USD", "opening_balance": "-50000"})["id"].(string)
	home := loanCreate(t, c, loanBody(inrAcct, first, map[string]any{"lender_label": "HDFC Home", "loan_type": "home", "principal": "2500000",
		"annual_rate": "8.5", "tenure_months": 240, "paid_through": 4}))
	usd := loanCreate(t, c, loanBody(usdAcct, first, map[string]any{"lender_label": "US Home", "loan_type": "home", "principal": "50000",
		"annual_rate": "6", "tenure_months": 120, "paid_through": 4}))
	td := istToday(t).Format(day)
	start := taxDate(fy, "04-01")
	mf := invCreate(t, c, map[string]any{"holding_type": "mutual_fund", "label": "Tax saver ELSS", "currency": "INR", "started_on": start})
	invFlow(t, c, invID(mf), map[string]any{"kind": "sip", "date": td, "amount": "12000"})
	usPPF := invID(invCreate(t, c, map[string]any{"holding_type": "nps", "label": "US NPS", "currency": "USD", "started_on": start}))
	invFlow(t, c, usPPF, map[string]any{"kind": "invest", "date": td, "amount": "500"})

	ov := taxOverview(t, c, fy)
	srcs := map[string]map[string]any{}
	for _, x := range ov["sources"].([]any) {
		srcs[ttMap(x)["id"].(string)] = ttMap(x)
	}
	for _, id := range []string{usd["id"].(string), usPPF} {
		if src := srcs[id]; src == nil || src["reason"] != "currency_not_inr" || src["counted"] != false || src["currency"] != "USD" {
			t.Fatalf("non-INR source %v", src)
		}
	}
	// Only the two INR sources wait for a decision.
	if ov["pending_sources"] != 2.0 || !strings.Contains(fmt.Sprint(ov["warnings"]), "non_inr_sources_skipped") {
		t.Fatalf("pending %v warnings %v", ov["pending_sources"], ov["warnings"])
	}
	// Confirming a non-INR source records the decision but it never counts.
	before := minorOf(taxRow(t, ov, taxcalc.HomeLoanInterest), "total")
	c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/loan/"+usd["id"].(string), map[string]any{"version": 0, "decision": "confirm"}).
		Expect(t, http.StatusOK)
	c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/investment/"+usPPF, map[string]any{"version": 0, "decision": "confirm"}).Expect(t, http.StatusOK)
	ov = taxOverview(t, c, fy)
	if minorOf(taxRow(t, ov, taxcalc.HomeLoanInterest), "total") != before || minorOf(taxRow(t, ov, taxcalc.NPSAdditional), "total") != 0 {
		t.Fatalf("a non-INR source counted: %v", ov["categories"])
	}
	// The ELSS candidate counts only after it is confirmed.
	if minorOf(taxRow(t, ov, taxcalc.InvestmentsAndInsurance), "pulled") != 0 {
		t.Fatal("an unconfirmed mutual fund counted")
	}
	ov = c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/investment/"+invID(mf), map[string]any{"version": 0, "decision": "confirm"}).
		Expect(t, http.StatusOK).Data()
	if minorOf(taxRow(t, ov, taxcalc.InvestmentsAndInsurance), "pulled") != 1_200_000 {
		t.Fatalf("confirmed ELSS %v", taxRow(t, ov, taxcalc.InvestmentsAndInsurance))
	}
	ov = c.Do(t, http.MethodPut, "/tax-saver/years/"+fys+"/sources/loan/"+home["id"].(string), map[string]any{"version": 0, "decision": "confirm"}).
		Expect(t, http.StatusOK).Data()
	interest := minorOf(taxRow(t, ov, taxcalc.HomeLoanInterest), "pulled")
	principal := minorOf(taxRow(t, ov, taxcalc.HomeLoanPrincipal), "pulled")
	if interest <= 0 || principal <= 0 {
		t.Fatalf("home loan pulled %d %d", interest, principal)
	}
	// Archive both confirmed sources: the payments of the year still count.
	c.Do(t, http.MethodPost, "/loans/"+home["id"].(string)+"/archive", map[string]any{"version": loanGet(t, c, home["id"].(string))["version"]}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/investments/holdings/"+invID(mf)+"/archive", map[string]any{"version": invVersion(invGet(t, c, invID(mf)))}).Expect(t, http.StatusOK)
	ov = taxOverview(t, c, fy)
	if minorOf(taxRow(t, ov, taxcalc.HomeLoanInterest), "pulled") != interest || minorOf(taxRow(t, ov, taxcalc.HomeLoanPrincipal), "pulled") != principal ||
		minorOf(taxRow(t, ov, taxcalc.InvestmentsAndInsurance), "pulled") != 1_200_000 {
		t.Fatalf("archived sources %v", ov["categories"])
	}

	// A locked year: entry edits and removals are refused; proofs are not.
	e := taxEntry(t, c, fy, map[string]any{"category": "rent_paid", "description": "Rent", "amount": "15000", "date": taxDate(fy, "04-05")})
	ov = taxOverview(t, c, fy)
	c.Do(t, http.MethodPost, "/tax-saver/years/"+fys+"/lock", map[string]any{"version": ov["version"]}).Expect(t, http.StatusOK)
	id := e["id"].(string)
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/tax-saver/entries/"+id, map[string]any{"version": e["version"], "category": "rent_paid",
		"description": "Rent", "amount": "16000"}), http.StatusUnprocessableEntity, "tax_year_locked")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/tax-saver/entries/"+id+"/remove", map[string]any{"version": e["version"]}),
		http.StatusUnprocessableEntity, "tax_year_locked")
	proof := uploadFile(t, c, "tax_proof", "rent.png", "image/png", pngBytes(t))
	d := c.Do(t, http.MethodPost, "/tax-saver/entries/"+id+"/proofs", map[string]any{"version": e["version"], "file_id": proof}).Expect(t, http.StatusOK).Data()
	if d["year_locked"] != true || len(d["proofs"].([]any)) != 1 {
		t.Fatalf("proof in a locked year %v", d)
	}
	// The snapshot keeps the archived sources' figures.
	if locked := taxOverview(t, c, fy); locked["pulled_from"] != "snapshot" || minorOf(taxRow(t, locked, taxcalc.HomeLoanInterest), "pulled") != interest {
		t.Fatalf("snapshot %v", taxRow(t, locked, taxcalc.HomeLoanInterest))
	}
}

// Text refused through the API: disguised digits and Hindi labels.
func TestTaxSaverRefusesDisguisedIdentityNumbers(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "taxdisguise"))
	fy := taxYear(t, c)
	for _, v := range []string{"पैन ABCPE१२३४F", "आधार २३४५ ६७८९ ०१२४", "PAN ＡＢＣＰＥ１２３４Ｆ", "पॉलिसी नंबर 123456789", "aadhaar 2345\u200b6789\u200b0124"} {
		r := c.Do(t, http.MethodPost, "/tax-saver/years/"+strconv.Itoa(fy)+"/entries", map[string]any{"category": "investments_and_insurance",
			"description": "LIC", "notes": v, "amount": "1000", "date": taxDate(fy, "07-01")}, "Idempotency-Key", key())
		if got, _ := convDetail(t, r); r.Status != http.StatusUnprocessableEntity || got != "contains_secret" {
			t.Fatalf("%q = %d %s", v, r.Status, r.Raw)
		}
		r = c.Do(t, http.MethodPost, "/tax-saver/years/"+strconv.Itoa(fy)+"/rent-receipts", map[string]any{"tenant_name": "Asha", "landlord_name": "Ravi " + v,
			"property_label": "Flat 2", "monthly_rent": "100", "from_month": taxDate(fy, "04"), "to_month": taxDate(fy, "04"), "frequency": "monthly"},
			"Idempotency-Key", key())
		if got, _ := convDetail(t, r); r.Status != http.StatusUnprocessableEntity || got != "contains_secret" {
			t.Fatalf("landlord %q = %d %s", v, r.Status, r.Raw)
		}
	}
}
