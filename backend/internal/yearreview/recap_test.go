package yearreview

import (
	"testing"
	"time"

	"montra/backend/internal/domain/recap"
)

func TestNetWorthChangeHidesUnchangedAndKeepsCurrenciesApart(t *testing.T) {
	jan, dec := recap.Date(2026, 1, 2), recap.Date(2026, 12, 15)
	got := netWorthChange(&NetWorthPoint{Date: jan, Totals: map[string]int64{"INR": 100000, "USD": 500, "EUR": 70}},
		&NetWorthPoint{Date: dec, Live: true, Totals: map[string]int64{"INR": 125000, "USD": 500, "GBP": 900}})
	if got == nil || got.StartDate != "2026-01-02" || !got.EndLive || len(got.Currencies) != 3 {
		t.Fatalf("%+v", got)
	}
	// EUR left (−70), GBP arrived (+900, no rate without a start), INR +25 %; USD unchanged is left out.
	byCur := map[string]YearReviewNetWorthChange{}
	for _, c := range got.Currencies {
		byCur[c.Currency] = c
	}
	if byCur["INR"].Change.AmountMinor != 25000 || *byCur["INR"].ChangeBP != 2500 || byCur["GBP"].ChangeBP != nil || byCur["EUR"].Change.AmountMinor != -70 {
		t.Fatalf("%+v", byCur)
	}
	if netWorthChange(nil, &NetWorthPoint{Date: dec}) != nil || netWorthChange(&NetWorthPoint{Date: dec}, &NetWorthPoint{Date: dec}) != nil {
		t.Fatal("a single point is no change")
	}
	same := map[string]int64{"INR": 5}
	if netWorthChange(&NetWorthPoint{Date: jan, Totals: same}, &NetWorthPoint{Date: dec, Totals: same}) != nil {
		t.Fatal("no change is hidden, never shown as zero")
	}
}

func TestMoneyListDropsZeroAndNeverAddsCurrencies(t *testing.T) {
	list, n, extra := moneyList([]CountedFigure{{Currency: "USD", Minor: 300, Count: 1, Extra: 1}, {Currency: "INR", Minor: 0, Count: 4},
		{Currency: "INR", Minor: 1000, Count: 2, Extra: 1}, {Currency: "USD", Minor: 200, Count: 1}})
	if len(list) != 2 || list[0].Currency != "INR" || list[0].AmountMinor != 1000 || list[1].AmountMinor != 500 || n != 4 || extra != 2 {
		t.Fatalf("%v %d %d", list, n, extra)
	}
}

func TestExplainOnlyShownFigures(t *testing.T) {
	r := &YearReviewRecap{Sections: []string{recap.SectionMoney, recap.SectionGroups}, Money: []YearReviewMoney{{Currency: "INR"}},
		Groups: &YearReviewGroups{SettleUps: 2}}
	got := map[string]bool{}
	for _, e := range explain(r) {
		got[e.Figure] = true
		if e.Rule == "" || e.Source == "" {
			t.Fatalf("%+v", e)
		}
	}
	// No savings rate without income; no group-expense rule without expenses split.
	if !got["money_in"] || !got["money_out"] || got["savings_rate"] || got["group_expenses"] || !got["settle_ups"] || got["kept"] || len(got) != 3 {
		t.Fatalf("%v", got)
	}
}

func TestMonthsOfPerCurrency(t *testing.T) {
	m := func(mo time.Month, cur string, v int64) MonthFigure {
		return MonthFigure{Month: recap.Date(2026, mo, 1), Currency: cur, NetExpense: v}
	}
	got := monthsOf([]MonthFigure{m(1, "INR", 500), m(2, "INR", 900), m(3, "INR", 0), m(1, "USD", 40), m(2, "USD", 0)})
	if len(got) != 1 || got[0].Currency != "INR" || got[0].Biggest.Month != "2026-02" || got[0].Quietest.Month != "2026-01" || got[0].MonthsWithSpending != 2 {
		t.Fatalf("%+v", got)
	}
}
