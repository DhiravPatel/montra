package api_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/analytics"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/testutil/apitest"
)

// Year in Review review (docs/WAVE3_FEATURES.md §8.4, ADR-065): figures
// from real managed cards, claims, Think Twice and the ledger in several
// currencies equal their sources; the edge cases (income only, transfers
// only, voided transactions, refunds, reimbursements in both views,
// lending and kitty transfers) equal Analytics; the person's time zone
// decides every boundary; notifications keep to their catch-up windows
// and never fire for a period with only transfers.

// yrCardInterest sums a managed card's finance charges dated from..to as
// the card's own fee list (GET /cards/{id}) shows them.
func yrCardInterest(t *testing.T, c *apitest.Client, card, from, to string) (int64, string) {
	t.Helper()
	d := cardGet(t, c, card)
	var sum int64
	var cur string
	for _, cy := range d["fees"].([]any) {
		for _, f := range cy.(map[string]any)["fees"].([]any) {
			m := f.(map[string]any)
			if m["kind"] == "finance_charge" && m["local_date"].(string) >= from && m["local_date"].(string) <= to {
				sum += yrMinor(m["amount"])
				cur = m["amount"].(map[string]any)["currency"].(string)
			}
		}
	}
	return sum, cur
}

// yrClaimTotals is /claims/summary totals[].total per currency.
func yrClaimTotals(t *testing.T, c *apitest.Client) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for _, x := range c.Do(t, http.MethodGet, "/claims/summary", nil).Expect(t, http.StatusOK).Data()["totals"].([]any) {
		m := x.(map[string]any)
		out[m["currency"].(string)] = yrMinor(m["total"])
	}
	return out
}

// yrPaidClaim records an expense, claims it, approves it in full and
// records a payment of pay (extra above the claim is other income).
func yrPaidClaim(t *testing.T, c *apitest.Client, acct, payer, currency, amount, pay, spent, received string) string {
	t.Helper()
	work := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": amount, "local_date": spent})["id"].(string)
	cl := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Trip", "payer_name": payer, "currency": currency,
		"items": []any{map[string]any{"transaction_id": work}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	cid := cl["id"].(string)
	rcPost(t, c, cid, "submit", map[string]any{"submitted_on": spent}, http.StatusOK)
	itemID := rcGet(t, c, cid)["items"].([]any)[0].(map[string]any)["id"]
	rcPost(t, c, cid, "approve", map[string]any{"approved_on": spent, "items": []any{map[string]any{"item_id": itemID, "decision": "approved",
		"approved_amount": amount}}}, http.StatusOK)
	body := map[string]any{"account_id": acct, "amount": pay, "received_on": received}
	if pay != amount {
		body["extra_as_other_income"] = true
	}
	rcPost(t, c, cid, "payments", body, http.StatusCreated)
	return cid
}

// Real managed cards (INR and USD) with finance charges recorded and
// tagged through the Credit Card API, Think Twice items skipped in two
// currencies and claims paid back in two currencies: each section equals
// its feature's own figures, per currency and never added together.
func TestYearReviewMixedCurrencyFeatureSources(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { ttResetClock(s) })
	c, _ := s.Login(t, s.Register(t, "yrmixed"))
	today := istToday(t)
	y := today.Year()
	at := time.Date(y, 12, 15, 9, 0, 0, 0, ttIST(t))
	if time.Now().After(at) {
		at = time.Now()
	}
	yrAt(s, at)
	pm := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	pmFrom, pmTo := pm.Format(day), pm.AddDate(0, 1, -1).Format(day)
	pd := func(d int) string { return pm.AddDate(0, 0, d-1).Format(day) }
	older := pm.AddDate(0, -1, 3).Format(day)
	jan := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).Format(day)

	// Cards: INR and USD, managed in Credit Card Manager.
	inr := cardSetup(t, c, "Gold", map[string]any{"opening_date": jan})
	usd := cardSetup(t, c, "Travel", map[string]any{"currency": "USD", "opening_date": jan, "credit_limit": "5000"})
	fee := func(card string, body map[string]any) map[string]any {
		t.Helper()
		return c.Do(t, http.MethodPost, "/cards/"+card+"/fees", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	}
	fee(inr, map[string]any{"kind": "finance_charge", "amount": "350.25", "local_date": pd(5)})
	spend := cardSpend(t, c, inr, "expense", "1200", pd(20))
	fee(inr, map[string]any{"kind": "finance_charge", "transaction_id": spend}) // an existing charge tagged as interest
	fee(inr, map[string]any{"kind": "late_fee", "amount": "500", "local_date": pd(6)})
	fee(inr, map[string]any{"kind": "gst", "amount": "63", "local_date": pd(6)})
	fee(inr, map[string]any{"kind": "finance_charge", "amount": "99", "local_date": older}) // an earlier month
	removed := fee(inr, map[string]any{"kind": "finance_charge", "amount": "75", "local_date": pd(25)})
	var removedID string
	for _, cy := range removed["fees"].([]any) {
		for _, f := range cy.(map[string]any)["fees"].([]any) {
			if m := f.(map[string]any); m["local_date"] == pd(25) {
				removedID = m["id"].(string)
			}
		}
	}
	c.Do(t, http.MethodDelete, fmt.Sprintf("/cards/%s/fees/%s?version=%v", inr, removedID, removed["version"]), nil).Expect(t, http.StatusOK)
	voided := fee(inr, map[string]any{"kind": "finance_charge", "amount": "40", "local_date": pd(26)})
	for _, cy := range voided["fees"].([]any) {
		for _, f := range cy.(map[string]any)["fees"].([]any) {
			if m := f.(map[string]any); m["local_date"] == pd(26) {
				c.Do(t, http.MethodDelete, "/transactions/"+m["transaction_id"].(string), nil).Expect(t, http.StatusOK) // a voided charge
			}
		}
	}
	fee(usd, map[string]any{"kind": "finance_charge", "amount": "12.50", "local_date": pd(10)})
	// An archived card's history still counts.
	c.Do(t, http.MethodPost, "/cards/"+usd+"/archive", map[string]any{"version": cardGet(t, c, usd)["version"]}).Expect(t, http.StatusOK)

	wantINR, curINR := yrCardInterest(t, c, inr, pmFrom, pmTo)
	wantUSD, curUSD := yrCardInterest(t, c, usd, pmFrom, pmTo)
	if wantINR != 35025+120000 || curINR != "INR" || wantUSD != 1250 || curUSD != "USD" {
		t.Fatalf("card fee lists: INR %d %s, USD %d %s", wantINR, curINR, wantUSD, curUSD)
	}
	for _, period := range []string{pm.Format("2006-01"), fmt.Sprint(pm.Year())} {
		r := yrRecap(t, c, period)
		yrCheckAnalytics(t, c, r)
		p := r["period"].(map[string]any)
		ci, ok := r["card_interest"].(map[string]any)
		if !ok || !yrHas(r, "card_interest") {
			t.Fatalf("%s card interest hidden: %v", period, r["sections"])
		}
		gotINR, _ := yrCardInterest(t, c, inr, p["from"].(string), p["to"].(string))
		gotUSD, _ := yrCardInterest(t, c, usd, p["from"].(string), p["to"].(string))
		paid := yrMoneyList(ci["paid"])
		if len(paid) != 2 || paid["INR"] != gotINR || paid["USD"] != gotUSD || ci["count"].(float64) != 2 {
			t.Fatalf("%s card interest %v, cards say INR %d USD %d", period, ci, gotINR, gotUSD)
		}
	}
	if r := yrRecap(t, c, pm.AddDate(0, -1, 0).Format("2006-01")); yrMoneyList(r["card_interest"].(map[string]any)["paid"])["INR"] != 9900 {
		t.Fatalf("earlier month card interest %v", r["card_interest"])
	}

	// Think Twice Kept in INR and USD.
	ttCreate(t, c, map[string]any{"name": "Headphones", "price": "2500"})
	ttCreate(t, c, map[string]any{"name": "Shoes", "price": "80", "currency": "USD", "wait_hours": 72})
	ttCreate(t, c, map[string]any{"name": "Lamp", "price": "900"}) // still waiting: never Kept
	ttSetClock(s, time.Now().Add(80*time.Hour))
	for _, it := range c.Do(t, http.MethodGet, "/think-twice/items", nil).Expect(t, http.StatusOK).List() {
		if m := it.(map[string]any); m["name"] != "Lamp" {
			ttAct(t, c, m["id"].(string), "skip", nil)
		}
	}
	keptStats := map[string]int64{}
	for _, k := range ttStats(t, c)["kept"].([]any) {
		m := k.(map[string]any)
		keptStats[m["currency"].(string)] = yrMinor(m["this_year"])
	}

	// Claims paid back in INR and USD (the USD one overpaid: the extra is other income, not recovered).
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000", "opening_date": jan})["id"].(string)
	usBank := createAccount(t, c, map[string]any{"name": "US bank", "account_type": "bank", "currency": "USD", "opening_balance": "5000", "opening_date": jan})["id"].(string)
	before := yrClaimTotals(t, c)
	ci1 := yrPaidClaim(t, c, bank, "Acme", "INR", "3000", "2500", today.Format(day), today.Format(day))
	ci2 := yrPaidClaim(t, c, usBank, "Globex", "USD", "120", "150", today.Format(day), today.Format(day))
	paid := map[string]int64{}
	for _, cid := range []string{ci1, ci2} {
		d := rcGet(t, c, cid)
		paid[d["currency"].(string)] += yrMinor(d["totals"].(map[string]any)["paid"])
	}
	after := yrClaimTotals(t, c)
	if paid["INR"] != 250000 || paid["USD"] != 12000 || after["INR"]-before["INR"] != 300000-paid["INR"] || after["USD"] != 0 {
		t.Fatalf("claims paid %v, summary %v → %v", paid, before, after)
	}

	r := yrRecap(t, c, fmt.Sprint(y))
	yrCheckAnalytics(t, c, r)
	tt := r["think_twice"].(map[string]any)
	if k := yrMoneyList(tt["kept"]); len(k) != 2 || k["INR"] != keptStats["INR"] || k["USD"] != keptStats["USD"] || k["INR"] != 250000 ||
		k["USD"] != 8000 || tt["items"].(float64) != 2 {
		t.Fatalf("kept %v, stats %v", tt, keptStats)
	}
	rec := r["reimbursements"].(map[string]any)
	if got := yrMoneyList(rec["recovered"]); len(got) != 2 || got["INR"] != paid["INR"] || got["USD"] != paid["USD"] || rec["claims"].(float64) != 2 {
		t.Fatalf("recovered %v, claims %v", rec, paid)
	}
	// Mixed-currency money: one entry per currency, each equal to Analytics (checked above), never a sum.
	curs := map[string]bool{}
	for _, m := range yrList(r, "money") {
		if curs[m["currency"].(string)] {
			t.Fatalf("currency twice in money %v", r["money"])
		}
		curs[m["currency"].(string)] = true
	}
	if !curs["INR"] || !curs["USD"] {
		t.Fatalf("money %v", r["money"])
	}
}

// Edge cases equal Analytics month by month: a month with income only
// (money only, savings 100 %), a month with only transfers (between
// accounts, lending and kitty: nothing at all), a voided expense and a
// refund (never spend days), and a reimbursement through a claim, in the
// net and the gross view.
func TestYearReviewEdgeCasesEqualAnalytics(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "yredges")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	y := istToday(t).Year() - 1
	d := func(m time.Month, dd int) string { return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC).Format(day) }
	open := time.Date(y-1, 12, 1, 0, 0, 0, 0, time.UTC).Format(day)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000", "opening_date": open})["id"].(string)
	wallet := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "0", "opening_date": open})["id"].(string)

	// January: income only.
	createTx(t, c, map[string]any{"type": "income", "account_id": bank, "amount": "50000", "local_date": d(1, 10), "description": "Salary"})
	// February: transfers only — between accounts, a loan to a friend, and a kitty contribution.
	c.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": bank, "to_account_id": wallet, "amount": "3000",
		"local_date": d(2, 3)}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_name": "Ravi", "amount": "2000", "currency": "INR",
		"given_on": d(2, 8), "account_id": bank}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	s.Env.ExecWorker(t, `insert into transactions (user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone)
		values ($1, $2, 'kitty_transfer', 'outflow', 150000, 'INR', $3::date + time '12:00', $3::date, 'Asia/Kolkata')`, uid, bank, d(2, 12))
	if n := ownWorkerCount(t, s, `select count(distinct type) from transactions where user_id = $1 and deleted_at is null
		and type in ('transfer','lending_transfer','kitty_transfer') and local_date between $2::date and $3::date`, uid, d(2, 1), d(2, 28)); n != 3 {
		t.Fatalf("February has %d kinds of transfer, want 3", n)
	}
	// March: a voided expense, an expense and a refund of part of it.
	gone := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "1000", "local_date": d(3, 4), "merchant_name": "Gone"})["id"].(string)
	c.Do(t, http.MethodDelete, "/transactions/"+gone, nil).Expect(t, http.StatusOK)
	kept := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "400", "local_date": d(3, 9), "merchant_name": "Corner",
		"category_id": rcCategory(t, c, "groceries")})["id"].(string)
	c.Do(t, http.MethodPost, "/transactions/"+kept+"/refunds", map[string]any{"amount": "100", "local_date": d(3, 15)}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated)
	// April: a work expense claimed and paid back (with ₹200 extra as other income).
	yrPaidClaim(t, c, bank, "Acme", "INR", "3000", "3200", d(4, 5), d(4, 20))

	jan := yrRecap(t, c, fmt.Sprintf("%d-01", y))
	yrCheckAnalytics(t, c, jan)
	if m := yrList(jan, "money"); strings.Join(yrSections(jan), ",") != "money" || len(m) != 1 || yrMinor(m[0]["money_in"]) != 5000000 ||
		yrMinor(m[0]["money_out"]) != 0 || m[0]["savings_rate_bp"].(float64) != 10000 {
		t.Fatalf("income-only month %v %v", jan["sections"], jan["money"])
	}
	feb := yrRecap(t, c, fmt.Sprintf("%d-02", y))
	yrCheckAnalytics(t, c, feb)
	if len(yrSections(feb)) != 0 || len(yrList(feb, "money")) != 0 || feb["no_spend"] != nil {
		t.Fatalf("transfer-only month shows %v", feb["sections"])
	}
	mar := yrRecap(t, c, fmt.Sprintf("%d-03", y))
	yrCheckAnalytics(t, c, mar)
	ns := mar["no_spend"].(map[string]any)
	if m := yrList(mar, "money"); len(m) != 1 || yrMinor(m[0]["money_out"]) != 30000 || ns["spend_days"].(float64) != 1 || ns["days"].(float64) != 30 {
		t.Fatalf("March money %v no-spend %v", mar["money"], ns)
	}
	if mers := yrList(mar, "top_merchants"); len(mers) != 1 || mers[0]["name"] != "Corner" || yrMinor(mers[0]["amount"]) != 30000 {
		t.Fatalf("March merchants %v", mers)
	}

	// April in the net view (the default): the claim payment takes the expense out of spending.
	apr := yrRecap(t, c, fmt.Sprintf("%d-04", y))
	yrCheckAnalytics(t, c, apr)
	rec := apr["reimbursements"].(map[string]any)
	if m := yrList(apr, "money"); apr["reimbursement_view"] != "net" || len(m) != 1 || yrMinor(m[0]["money_out"]) != 0 || yrMinor(m[0]["money_in"]) != 20000 ||
		yrMoneyList(rec["recovered"])["INR"] != 300000 || yrHas(apr, "top_categories") {
		t.Fatalf("April net %v %v %v", apr["sections"], apr["money"], rec)
	}
	// …and in the gross view it stays in, exactly as Analytics shows it.
	st := c.Do(t, http.MethodGet, "/claims/settings", nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/claims/settings", map[string]any{"version": st["version"], "net_of_reimbursements": false}).Expect(t, http.StatusOK)
	for _, period := range []string{fmt.Sprintf("%d-04", y), fmt.Sprint(y), fmt.Sprintf("FY%d", y-1), fmt.Sprintf("FY%d", y)} {
		r := yrRecap(t, c, period)
		if r["reimbursement_view"] != "gross" {
			t.Fatalf("%s view %v", period, r["reimbursement_view"])
		}
		yrCheckAnalytics(t, c, r)
	}
	if m := yrList(yrRecap(t, c, fmt.Sprintf("%d-04", y)), "money"); yrMinor(m[0]["money_out"]) != 300000 {
		t.Fatalf("April gross %v", m)
	}
	st = c.Do(t, http.MethodGet, "/claims/settings", nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/claims/settings", map[string]any{"version": st["version"], "net_of_reimbursements": true}).Expect(t, http.StatusOK)
	// Net worth over a past year: the first and last daily snapshots in it, per currency, as /net-worth/breakdown shows them.
	for _, snap := range []struct {
		date, cur string
		total     int64
	}{{d(1, 5), "INR", 10000000}, {d(1, 5), "USD", 50000}, {d(12, 20), "INR", 12500000}, {d(12, 20), "USD", 50000}, {d(6, 1), "INR", 1}} {
		s.Env.ExecWorker(t, `insert into net_worth_snapshots (user_id, snapshot_date, currency, accounts_assets_minor, accounts_liabilities_minor,
			holdings_minor, recorded_owed_to_me_minor, recorded_i_owe_minor, claims_receivable_minor, total_minor) values ($1, $2, $3, $4, 0, 0, 0, 0, 0, $4)`,
			uid, snap.date, snap.cur, snap.total)
	}
	breakdown := func(date string) map[string]int64 {
		out := map[string]int64{}
		for _, x := range c.Do(t, http.MethodGet, "/net-worth/breakdown?date="+date, nil).Expect(t, http.StatusOK).Data()["currencies"].([]any) {
			m := x.(map[string]any)
			out[m["currency"].(string)] = yrMinor(m["total"])
		}
		return out
	}
	year := yrRecap(t, c, fmt.Sprint(y))
	yrCheckAnalytics(t, c, year)
	nw := year["net_worth"].(map[string]any)
	start, end := breakdown(d(1, 5)), breakdown(d(12, 20))
	ch := yrList(nw, "currencies")
	if nw["start_date"] != d(1, 5) || nw["end_date"] != d(12, 20) || nw["end_live"] != false || len(ch) != 1 || ch[0]["currency"] != "INR" ||
		yrMinor(ch[0]["start"]) != start["INR"] || yrMinor(ch[0]["end"]) != end["INR"] || yrMinor(ch[0]["change"]) != end["INR"]-start["INR"] ||
		start["USD"] != end["USD"] {
		t.Fatalf("net worth %v, breakdown %v → %v (USD did not change, so it is left out)", nw, start, end)
	}
	if ns := year["no_spend"].(map[string]any); ns["spend_days"].(float64) != 2 || ns["counted_from"] != d(1, 10) {
		t.Fatalf("year no-spend %v", ns)
	}
}

// The person's time zone decides when a recap opens, which day is today
// for no-spend days, and when the notification is due.
func TestYearReviewTimeZoneBoundaries(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { s.WorkerSvcs.YearReview.Now = nil })
	c, _ := s.Login(t, s.Register(t, "yrla"))
	c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"timezone": "America/Los_Angeles"}).Expect(t, http.StatusOK)
	y := istToday(t).Year()
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000",
		"opening_date": time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).Format(day)})["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "10", "local_date": time.Date(y, 1, 15, 0, 0, 0, 0, time.UTC).Format(day)})

	// 1 December 07:59 UTC is still 30 November in Los Angeles.
	yrAt(s, time.Date(y, 12, 1, 7, 59, 0, 0, time.UTC))
	if r := c.Do(t, http.MethodGet, fmt.Sprintf("/year-in-review/recaps/%d", y), nil); r.Status != http.StatusUnprocessableEntity ||
		!strings.Contains(string(r.Raw), "recap_not_available") {
		t.Fatalf("opened before local 1 December: %d %s", r.Status, r.Raw)
	}
	ov := c.Do(t, http.MethodGet, "/year-in-review", nil).Expect(t, http.StatusOK).Data()
	if ov["today"] != fmt.Sprintf("%d-11-30", y) || ov["in_season"] != false || ov["dashboard_card"] != false || ov["timezone"] != "America/Los_Angeles" {
		t.Fatalf("30 November overview %v", ov)
	}
	// 2 December 07:00 UTC is 1 December 23:00 there: open, and no-spend days stop at the local today.
	yrAt(s, time.Date(y, 12, 2, 7, 0, 0, 0, time.UTC))
	r := yrRecap(t, c, fmt.Sprint(y))
	if ns := r["no_spend"].(map[string]any); ns["counted_to"] != fmt.Sprintf("%d-12-01", y) || ns["counted_from"] != fmt.Sprintf("%d-01-15", y) ||
		r["timezone"] != "America/Los_Angeles" {
		t.Fatalf("no-spend %v", ns)
	}
	if ov := c.Do(t, http.MethodGet, "/year-in-review", nil).Expect(t, http.StatusOK).Data(); ov["dashboard_card"] != true || ov["in_season"] != true {
		t.Fatalf("1 December overview %v", ov)
	}
	// The month opens on the local 1st: 1 November 06:59 UTC is still 31 October there.
	yrAt(s, time.Date(y, 11, 1, 6, 59, 0, 0, time.UTC))
	if r := c.Do(t, http.MethodGet, fmt.Sprintf("/year-in-review/recaps/%d-10", y), nil); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("October opened on 31 October: %d", r.Status)
	}
	yrAt(s, time.Date(y, 11, 1, 7, 0, 0, 0, time.UTC))
	yrRecap(t, c, fmt.Sprintf("%d-10", y))

	// "Your year in review is ready." from 9:00 on 1 January local time (17:00 UTC).
	count := func() int {
		n := 0
		for _, x := range c.Do(t, http.MethodGet, "/notifications?limit=100", nil).Expect(t, http.StatusOK).List() {
			if x.(map[string]any)["event_type"] == "year_review_ready" {
				n++
			}
		}
		return n
	}
	for _, at := range []time.Time{time.Date(y+1, 1, 1, 16, 59, 0, 0, time.UTC), time.Date(y+1, 1, 1, 17, 0, 0, 0, time.UTC)} {
		s.WorkerSvcs.YearReview.Now = func() time.Time { return at }
		if err := s.WorkerSvcs.YearReview.Notify(context.Background()); err != nil {
			t.Fatal(err)
		}
		s.RunJobs(t)
		want := 0
		if at.Hour() == 17 {
			want = 1
		}
		if n := count(); n != want {
			t.Fatalf("at %s: %d notifications, want %d", at, n, want)
		}
	}
}

// Notifications keep to their catch-up windows (the yearly one until 7
// January, the monthly one until the 3rd), never fire for a period with
// only transfers, carry safe text and link to the period.
func TestYearReviewNotificationWindowsAndData(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { s.WorkerSvcs.YearReview.Now = nil })
	ist := ttIST(t)
	y := istToday(t).Year()
	late, _ := s.Login(t, s.Register(t, "yrlate"))
	moves, _ := s.Login(t, s.Register(t, "yrmoves"))
	monthOnly, _ := s.Login(t, s.Register(t, "yrmonthly"))
	open := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).Format(day)
	for _, x := range []*apitest.Client{late, moves, monthOnly} {
		a := createAccount(t, x, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000", "opening_date": open})["id"].(string)
		b := createAccount(t, x, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "0", "opening_date": open})["id"].(string)
		if x == moves {
			x.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": a, "to_account_id": b, "amount": "100",
				"local_date": time.Date(y, 3, 3, 0, 0, 0, 0, time.UTC).Format(day)}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
			continue
		}
		createTx(t, x, map[string]any{"type": "expense", "account_id": a, "amount": "10", "local_date": time.Date(y, 3, 3, 0, 0, 0, 0, time.UTC).Format(day)})
	}
	for _, x := range []*apitest.Client{moves, monthOnly} {
		x.Do(t, http.MethodPut, "/year-in-review/settings", map[string]any{"yearly_notification": x == moves, "monthly_notification": true,
			"dashboard_pinned": false, "version": 0}).Expect(t, http.StatusOK)
	}
	run := func(at time.Time) {
		t.Helper()
		s.WorkerSvcs.YearReview.Now = func() time.Time { return at }
		if err := s.WorkerSvcs.YearReview.Notify(context.Background()); err != nil {
			t.Fatal(err)
		}
		s.RunJobs(t)
	}
	digits := regexp.MustCompile(`[0-9₹$€£]`)
	notes := func(x *apitest.Client) []string {
		t.Helper()
		var out []string
		for _, n := range x.Do(t, http.MethodGet, "/notifications?limit=100", nil).Expect(t, http.StatusOK).List() {
			m := n.(map[string]any)
			if m["category"] != "year_in_review" {
				continue
			}
			if digits.MatchString(m["title"].(string)) || digits.MatchString(m["body"].(string)) {
				t.Fatalf("unsafe notification text %v", m)
			}
			out = append(out, m["event_type"].(string)+" "+m["deep_link"].(string))
		}
		sort.Strings(out)
		return out
	}
	// April 4 and 8 January are past the catch-up windows: nothing.
	run(time.Date(y, 4, 4, 10, 0, 0, 0, ist))
	run(time.Date(y+1, 1, 8, 10, 0, 0, 0, ist))
	for _, x := range []*apitest.Client{late, moves, monthOnly} {
		if n := notes(x); len(n) != 0 {
			t.Fatalf("outside the windows: %v", n)
		}
	}
	// 3 April is inside the monthly window: March is notified to the opted-in person with spending,
	// never to the one with only a transfer, and never to the one who did not opt in.
	run(time.Date(y, 4, 3, 23, 0, 0, 0, ist))
	run(time.Date(y, 4, 3, 23, 30, 0, 0, ist))
	if n := notes(monthOnly); strings.Join(n, "|") != fmt.Sprintf("month_review_ready /year-in-review/%d-03", y) {
		t.Fatalf("monthly %v", n)
	}
	if n := notes(moves); len(n) != 0 {
		t.Fatalf("transfer-only month notified: %v", n)
	}
	if n := notes(late); len(n) != 0 {
		t.Fatalf("monthly without opting in: %v", n)
	}
	// 7 January is the yearly catch-up's last day; the transfer-only person still gets nothing,
	// and the person who turned the yearly one off gets nothing.
	run(time.Date(y+1, 1, 7, 22, 0, 0, 0, ist))
	if n := notes(late); strings.Join(n, "|") != fmt.Sprintf("year_review_ready /year-in-review/%d", y) {
		t.Fatalf("yearly catch-up %v", n)
	}
	if n := notes(moves); len(n) != 0 {
		t.Fatalf("transfer-only year notified: %v", n)
	}
	if n := notes(monthOnly); len(n) != 1 {
		t.Fatalf("yearly turned off, yet %v", n)
	}
}

// TestYearReviewHeavyUserTiming measures a calendar-year recap for a heavy
// user (thousands of transactions across many features). It is skipped
// unless YR_PERF=1 (it takes about a minute to seed).
func TestYearReviewHeavyUserTiming(t *testing.T) {
	if os.Getenv("YR_PERF") != "1" {
		t.Skip("set YR_PERF=1 to measure")
	}
	s := apitest.New(t, nil)
	t.Cleanup(func() { ttResetClock(s) })
	addr := s.Register(t, "yrheavy")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	y := istToday(t).Year() - 1
	open := time.Date(y-1, 12, 1, 0, 0, 0, 0, time.UTC).Format(day)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000000", "opening_date": open})["id"].(string)
	wallet := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "0", "opening_date": open})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "US", "account_type": "bank", "currency": "USD", "opening_balance": "50000", "opening_date": open})["id"].(string)
	keys := []string{"food_dining", "groceries", "transport", "utilities", "shopping", "healthcare", "entertainment"}
	cats := make([]string, len(keys))
	for i, k := range keys {
		cats[i] = rcCategory(t, c, k)
	}
	seedStart := time.Now()
	pace := func(writes int) { time.Sleep(time.Duration(writes) * 260 * time.Millisecond) } // the API write limit: 4 a second
	// The ledger rows go through the finance service's own create path
	// (the one POST /transactions uses) in one transaction per day: the
	// API's write rate limit would make thousands of POSTs take minutes.
	fin := s.Svcs.Finance
	cat := func(i int) *uuid.UUID { id := uuid.MustParse(cats[i%len(cats)]); return &id }
	n := 0
	for dd := 0; dd < 365; dd++ {
		date := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, dd).Format(day)
		if dd%9 == 4 { // some no-spend days
			continue
		}
		err := fin.DB.WithUserTx(context.Background(), uid, func(tx pgx.Tx) error {
			for k := 0; k < 12; k++ {
				acct := bank
				if k == 11 {
					acct = usd
				}
				if _, err := fin.CreateInTx(context.Background(), tx, uid, finance.TransactionInput{Type: "expense", AccountID: uuid.MustParse(acct),
					Amount: fmt.Sprint(50 + (dd*7+k*13)%900), LocalDate: date, CategoryID: cat(dd + k), MerchantName: fmt.Sprintf("Shop %d", (dd*3+k)%60)},
					"manual", nil); err != nil {
					return err
				}
				n++
			}
			if dd%30 == 0 {
				if _, err := fin.CreateInTx(context.Background(), tx, uid, finance.TransactionInput{Type: "income", AccountID: uuid.MustParse(bank),
					Amount: "90000", LocalDate: date, Description: "Salary"}, "manual", nil); err != nil {
					return err
				}
				n++
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for m := 1; m <= 12; m++ {
		pace(1)
		c.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": bank, "to_account_id": wallet, "amount": "2000",
			"local_date": time.Date(y, time.Month(m), 5, 0, 0, 0, 0, time.UTC).Format(day)}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	}
	// Loans, a managed card with monthly finance charges, subscriptions, claims and net-worth snapshots, through the API
	// (paced to stay inside the per-person write rate limit).
	for i := 0; i < 4; i++ {
		la := createAccount(t, c, map[string]any{"name": fmt.Sprint("Loan ", i), "account_type": "loan", "currency": "INR", "opening_balance": "-240000",
			"opening_date": open})["id"].(string)
		loanCreate(t, c, loanBody(la, time.Date(y, 1, loanEMIDay, 0, 0, 0, 0, time.UTC), map[string]any{"lender_label": fmt.Sprint("Lender ", i),
			"loan_type": "personal", "principal": "240000", "annual_rate": "11", "tenure_months": 36, "paid_through": 10}))
		pace(2)
	}
	card := cardSetup(t, c, "Heavy card", map[string]any{"opening_date": open})
	for m := 1; m <= 12; m++ {
		c.Do(t, http.MethodPost, "/cards/"+card+"/fees", map[string]any{"kind": "finance_charge", "amount": "321", "local_date": time.Date(y, time.Month(m), 16, 0, 0, 0, 0, time.UTC).Format(day)},
			"Idempotency-Key", key()).Expect(t, http.StatusCreated)
		pace(1)
	}
	for i := 0; i < 3; i++ {
		sub := c.Do(t, http.MethodPost, "/subscriptions", map[string]any{"name": fmt.Sprint("Sub ", i), "amount": "199", "billing_frequency": "monthly",
			"start_date": time.Date(y, 1, 2, 0, 0, 0, 0, time.UTC).Format(day), "payment_account_id": bank}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
		for m := 1; m <= 12; m++ {
			p := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "199", "local_date": time.Date(y, time.Month(m), 2, 0, 0, 0, 0, time.UTC).Format(day)})["id"].(string)
			c.Do(t, http.MethodPost, "/subscriptions/"+sub["id"].(string)+"/payments", map[string]any{"transaction_id": p}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
			pace(2)
		}
	}
	for m := 1; m <= 6; m++ {
		yrPaidClaim(t, c, bank, "Acme", "INR", "1500", "1500", time.Date(y, time.Month(m), 8, 0, 0, 0, 0, time.UTC).Format(day),
			time.Date(y, time.Month(m), 25, 0, 0, 0, 0, time.UTC).Format(day))
		pace(6)
	}
	s.Env.ExecWorker(t, `insert into net_worth_snapshots (user_id, snapshot_date, currency, accounts_assets_minor, accounts_liabilities_minor, holdings_minor,
		recorded_owed_to_me_minor, recorded_i_owe_minor, claims_receivable_minor, total_minor)
		select $1, d::date, 'INR', 10000000 + i * 1000, 0, 0, 0, 0, 0, 10000000 + i * 1000
		from generate_series($2::date, $3::date, interval '1 day') with ordinality as g(d, i)`, uid, time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).Format(day),
		time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC).Format(day))
	total := ownWorkerCount(t, s, `select count(*) from transactions where user_id = $1`, uid)
	t.Logf("seeded %d transactions through the finance service (%d ledger rows in all) in %s", n, total, time.Since(seedStart).Round(time.Second))

	{ // where a recap's time goes: each Analytics call, the feature sources, the whole recap (in process)
		ctx := identity.With(context.Background(), identity.Principal{UserID: uid})
		an := s.Svcs.Analytics
		f := analytics.Filter{From: fmt.Sprintf("%d-01-01", y), To: fmt.Sprintf("%d-12-31", y)}
		timeIt := func(label string, fn func() error) {
			start := time.Now()
			for i := 0; i < 10; i++ {
				if err := fn(); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("%-20s %6.1f ms", label, yrMS(time.Since(start)/10))
		}
		timeIt("cash flow", func() error { _, err := an.CashFlow(ctx, f, "month"); return err })
		timeIt("categories", func() error {
			_, err := an.CategoryBreakdown(ctx, f, analytics.CategoryOptions{Rollup: true, Kind: analytics.KindExpense})
			return err
		})
		timeIt("merchants", func() error { _, err := an.Merchants(ctx, f, 5); return err })
		timeIt("spend days", func() error { _, err := an.SpendDays(ctx, f); return err })
		yr := s.Svcs.YearReview
		ledger := yr.Ledger
		yr.Ledger = nil
		timeIt("sources only", func() error { _, err := yr.Recap(ctx, fmt.Sprint(y)); return err })
		yr.Ledger = ledger
		timeIt("whole recap", func() error { _, err := yr.Recap(ctx, fmt.Sprint(y)); return err })
	}
	measure := func(label, path string) {
		t.Helper()
		var ds []time.Duration
		time.Sleep(4 * time.Second) // the per-person read rate limit
		for i := 0; i < 10; i++ {
			start := time.Now()
			c.Do(t, http.MethodGet, path, nil).Expect(t, http.StatusOK)
			ds = append(ds, time.Since(start))
		}
		sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
		t.Logf("%-46s p50 %6.1f ms  p90 %6.1f ms  max %6.1f ms", label, yrMS(ds[len(ds)/2]), yrMS(ds[len(ds)*9/10]), yrMS(ds[len(ds)-1]))
	}
	period := fmt.Sprint(y)
	q := fmt.Sprintf("from=%d-01-01&to=%d-12-31", y, y)
	measure("recap "+period+" (live ledger)", "/year-in-review/recaps/"+period)
	measure("/analytics/cash-flow?granularity=month (live)", "/analytics/cash-flow?granularity=month&"+q)
	s.RunJobs(t) // analytics rollups
	measure("recap "+period+" (rollups fresh)", "/year-in-review/recaps/"+period)
	measure("/analytics/cash-flow?granularity=month (rollups)", "/analytics/cash-flow?granularity=month&"+q)
	measure("/analytics/categories", "/analytics/categories?"+q)
	measure("/analytics/merchants", "/analytics/merchants?limit=5&"+q)
	measure("recap FY"+fmt.Sprint(y), "/year-in-review/recaps/FY"+fmt.Sprint(y))
	measure("recap "+period+"-06", "/year-in-review/recaps/"+period+"-06")
	r := yrRecap(t, c, period)
	yrCheckAnalytics(t, c, r)
	t.Logf("sections %v", r["sections"])
}

func yrMS(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
