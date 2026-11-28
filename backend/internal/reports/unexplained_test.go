package reports

import (
	"slices"
	"strings"
	"testing"

	"montra/backend/internal/analytics"
	"montra/backend/internal/apitypes"
)

// Unexplained cash (Cash Drawer) is its own line in cash-flow reports, never
// a converted figure or a category, and absent when there is none; income
// reports never show it.
func TestReportsShowUnexplainedCashAsItsOwnLine(t *testing.T) {
	cf := cashFlowSample()
	unx := apitypes.M(2200, "INR")
	cf.Totals[0].UnexplainedCash = &unx
	cf.Series[0].UnexplainedCash = &unx

	secs := cashFlowSections(cf, "cash_flow")
	tot := secs[0]
	last := tot.Columns[len(tot.Columns)-3] // … Net cash flow, Unexplained cash, Savings rate %, Transactions
	if last.Title != "Unexplained cash" || tot.Rows[0][len(tot.Rows[0])-3] != "22.00" {
		t.Fatalf("totals = %+v", tot)
	}
	if !slices.ContainsFunc(tot.Notes, func(n string) bool { return strings.Contains(n, "never part of spending") }) {
		t.Errorf("totals notes = %v", tot.Notes)
	}
	if prev := secs[1]; prev.Rows[0][len(prev.Rows[0])-3] != "0.00" {
		t.Errorf("previous period without unexplained cash = %v", prev.Rows)
	}
	for _, r := range secs[2].Rows { // converted: no unexplained row (never converted or summed)
		if r[0] == "Unexplained cash" {
			t.Errorf("converted section has %v", r)
		}
	}
	series := secs[3]
	if series.Columns[len(series.Columns)-1].Title != "Unexplained cash" || series.Rows[0][len(series.Rows[0])-1] != "22.00" {
		t.Errorf("series = %+v", series)
	}
	// Net expense is untouched by it.
	if tot.Rows[0][4] != "1250.50" {
		t.Errorf("net expense = %v", tot.Rows[0])
	}

	_, cols, _ := titlesOf(cashFlowSections(cf, "income"))
	for _, c := range cols {
		if strings.Contains(c, "Unexplained") {
			t.Errorf("income report column %q", c)
		}
	}
	cf.Totals[0].UnexplainedCash, cf.Series[0].UnexplainedCash = nil, nil
	_, cols, _ = titlesOf(cashFlowSections(cf, "cash_flow"))
	for _, c := range cols {
		if strings.Contains(c, "Unexplained") {
			t.Errorf("report without unexplained cash has column %q", c)
		}
	}
}

func TestUnexplainedSectionIsOutsideTheCategories(t *testing.T) {
	cr := &analytics.CategoryReport{Kind: analytics.KindExpense, Categories: []analytics.CategorySlice{{Name: "Food", Currency: "INR",
		Amount: apitypes.M(32000, "INR"), NetExpense: apitypes.M(32000, "INR"), ShareBP: 10000, Count: 2}},
		UnexplainedCash: []apitypes.Money{apitypes.M(2000, "INR"), apitypes.M(-150, "USD")}}
	cats := categorySection(cr)
	for _, r := range cats.Rows {
		if strings.Contains(r[0], "Unexplained") {
			t.Fatalf("unexplained cash inside the categories: %v", r)
		}
	}
	sec, ok := unexplainedSection(cr)
	if !ok || sec.Title != "Unexplained cash" || !slices.Equal(sec.Rows[0], []string{"INR", "20.00"}) || !slices.Equal(sec.Rows[1], []string{"USD", "-1.50"}) {
		t.Fatalf("unexplained section = %+v", sec)
	}
	cr.Kind = analytics.KindIncome
	if _, ok := unexplainedSection(cr); ok {
		t.Error("income category report shows unexplained cash")
	}
	cr.Kind, cr.UnexplainedCash = analytics.KindExpense, nil
	if _, ok := unexplainedSection(cr); ok {
		t.Error("section without unexplained cash")
	}
}
