package api_test

import (
	"net/http"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// Round 9 insights: savings suggestions with their calculation, horizon,
// assumptions and trade-offs (SAV-001), and seasonality in anomaly
// detection (ANOM-005). The insight clock is fixed at 2026-11-13.

var r9Clock = time.Date(2026, 11, 13, 6, 0, 0, 0, time.UTC) // 11:30 in India

// r9Clone copies one API-created transaction to another date, amount and
// (optionally) category in SQL, so long histories do not trip the per-user
// write rate limit; rules read transactions only.
func r9Clone(t *testing.T, s *apitest.Server, tmpl, date string, amountMinor int64) {
	t.Helper()
	s.Env.ExecWorker(t, `insert into transactions (id, user_id, account_id, type, direction, status, amount_minor, currency, occurred_at,
		local_date, timezone, posted_at, merchant_id, category_id, description, source)
		select gen_random_uuid(), user_id, account_id, type, direction, status, $3, currency, $2::date + time '06:00',
		$2::date, timezone, $2::date + time '06:00', merchant_id, category_id, description, source from transactions where id = $1`, tmpl, date, amountMinor)
}

func r9Generate(t *testing.T, c *apitest.Client) map[string][]map[string]any {
	t.Helper()
	out := map[string][]map[string]any{}
	for _, x := range c.Do(t, http.MethodPost, "/ai/insights/generate", nil).Expect(t, http.StatusOK).Data()["insights"].([]any) {
		m := x.(map[string]any)
		out[m["subtype"].(string)] = append(out[m["subtype"].(string)], m)
	}
	return out
}

func r9Money(t *testing.T, v any) string {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("not a Money object: %v", v)
	}
	return m["amount"].(string) + " " + m["currency"].(string)
}

func r9Horizon(t *testing.T, ins map[string]any) []string {
	t.Helper()
	sv, ok := ins["savings"].(map[string]any)
	if !ok {
		t.Fatalf("no savings block: %v", ins)
	}
	var out []string
	for i, h := range sv["horizon"].([]any) {
		hm := h.(map[string]any)
		if want := []float64{1, 6, 12}[i]; hm["months"] != want {
			t.Fatalf("horizon months: %v", sv["horizon"])
		}
		out = append(out, r9Money(t, hm["amount"]))
	}
	calc := sv["calculation"].(map[string]any)
	if r9Money(t, sv["monthly"]) != out[0] || r9Money(t, calc["result"]) != out[0] || calc["rounding"] != "half_away_from_zero" ||
		len(calc["rates"].([]any)) == 0 || len(calc["inputs"].([]any)) == 0 {
		t.Fatalf("calculation: %v", sv)
	}
	return out
}

func r9Codes(list any) map[string]bool {
	out := map[string]bool{}
	for _, x := range list.([]any) {
		out[x.(map[string]any)["code"].(string)] = true
	}
	return out
}

// r9OwnRefs checks every cited record exists and belongs to the user.
func r9OwnRefs(t *testing.T, s *apitest.Server, ins map[string]any, owner string) {
	t.Helper()
	refs, _ := ins["evidence_refs"].([]any)
	if len(refs) == 0 {
		t.Fatalf("%s cites no records", ins["subtype"])
	}
	table := map[string]string{"transaction": "transactions", "subscription": "subscriptions", "recurring_rule": "recurring_rules",
		"budget": "budgets", "category": "categories", "merchant": "merchants", "account": "financial_accounts",
		"recurring_occurrence": "recurring_occurrences", "subscription_event": "subscription_events"}
	for _, r := range refs {
		m := r.(map[string]any)
		col := "user_id"
		if m["type"] == "budget" {
			col = "owner_user_id"
		}
		tbl := table[m["type"].(string)]
		if tbl == "" {
			t.Fatalf("unknown ref type %v", m)
		}
		if n := workerCount(t, s, `select count(*) from `+tbl+` where id = $1 and `+col+` = $2`, m["id"], owner); n != 1 {
			t.Fatalf("%s cites %v, which is not the user's own", ins["subtype"], m)
		}
	}
}

func r9UserID(t *testing.T, c *apitest.Client) string {
	t.Helper()
	return c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()["account"].(map[string]any)["id"].(string)
}

// A yearly premium in its usual month is not unusual; the same premium
// off-season is; with under 12 months of history the rules behave as before.
func TestInsightSeasonalityYearlyExpense(t *testing.T) {
	s := apitest.New(t, nil)
	s.Svcs.Insights.Now = func() time.Time { return r9Clock }

	setup := func(name, firstMonth, lastYearPremium string) *apitest.Client {
		c, _ := s.Login(t, s.Register(t, name))
		acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "900000"})["id"].(string)
		ins := categoryID(t, c, "Insurance")
		// Health cover every two weeks from firstMonth (enough history for the usual size).
		start, _ := time.Parse(day, firstMonth)
		tmpl := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "500.00", "category_id": ins,
			"description": "Health cover", "local_date": firstMonth})["id"].(string)
		for d := start.AddDate(0, 0, 14); d.Before(time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 14) {
			r9Clone(t, s, tmpl, d.Format(day), 50000)
		}
		if lastYearPremium != "" {
			createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "12000.00", "category_id": ins,
				"description": "Car insurance", "local_date": lastYearPremium})
		}
		createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "12500.00", "category_id": ins,
			"description": "Car insurance", "local_date": "2026-11-10"})
		return c
	}

	// Usual month: last November's premium makes this one seasonal; the
	// category's month is seasonal too.
	usual := setup("r9usual", "2025-05-05", "2025-11-08")
	got := r9Generate(t, usual)
	if len(got["unusual_amount"]) != 0 || len(got["category_spike"]) != 0 {
		t.Fatalf("a yearly premium in its usual month was flagged: %v", got)
	}

	// Off-season: last year it was paid in July, so November is unusual and
	// the evidence says nothing similar happened at this time of year.
	off := setup("r9offseason", "2025-05-05", "2025-07-08")
	got = r9Generate(t, off)
	if len(got["unusual_amount"]) != 1 {
		t.Fatalf("off-season premium not flagged: %v", got)
	}
	season := got["unusual_amount"][0]["seasonality"].(map[string]any)
	params := season["params"].(map[string]any)
	if season["code"] != "no_seasonal_pattern" || params["years_compared"] != float64(1) || params["window_days"] != float64(30) ||
		r9Money(t, params["compared"]) != "12500.00 INR" {
		t.Fatalf("off-season seasonality: %v", season)
	}
	if _, inEvidence := got["unusual_amount"][0]["evidence"].(map[string]any)["seasonality"]; inEvidence {
		t.Fatal("seasonality must be served as its own field, not inside evidence")
	}
	if len(got["category_spike"]) != 1 || got["category_spike"][0]["seasonality"].(map[string]any)["code"] == "seasonal_pattern" {
		t.Fatalf("off-season category month: %v", got["category_spike"])
	}
	r9OwnRefs(t, s, got["unusual_amount"][0], r9UserID(t, off))

	// Sparse history (8 months): seasonality is not checked; the premium is
	// flagged as before and says why seasonality was not used.
	sparse := setup("r9sparse", "2026-03-02", "")
	got = r9Generate(t, sparse)
	if len(got["unusual_amount"]) != 1 {
		t.Fatalf("sparse history: %v", got)
	}
	season = got["unusual_amount"][0]["seasonality"].(map[string]any)
	if season["code"] != "seasonal_history_insufficient" || season["params"].(map[string]any)["history_months"] != float64(8) ||
		season["params"].(map[string]any)["required_months"] != float64(12) {
		t.Fatalf("sparse seasonality: %v", season)
	}
	// False-positive suppression still applies: muting the category stops it.
	id := got["unusual_amount"][0]["id"].(string)
	sparse.Do(t, http.MethodPost, "/insights/"+id+"/actions", map[string]any{"action": "mute"}).Expect(t, http.StatusOK)
	if again := r9Generate(t, sparse); len(again["unusual_amount"]) != 0 {
		t.Fatalf("muted rule fired again: %v", again)
	}
}

// A festival month as high as the same month last year is not a spike;
// another currency with a short history is judged on its own.
func TestInsightSeasonalityFestivalMonthAndCurrencies(t *testing.T) {
	s := apitest.New(t, nil)
	s.Svcs.Insights.Now = func() time.Time { return r9Clock }
	c, _ := s.Login(t, s.Register(t, "r9festival"))
	inr := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "900000"})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "USD", "account_type": "bank", "currency": "USD", "opening_balance": "9000"})["id"].(string)
	shop := categoryID(t, c, "Shopping")
	tmpl := createTx(t, c, map[string]any{"type": "expense", "account_id": inr, "amount": "2000.00", "category_id": shop, "local_date": "2025-09-12"})["id"].(string)
	for m := time.Date(2025, 10, 12, 0, 0, 0, 0, time.UTC); m.Before(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)); m = m.AddDate(0, 1, 0) {
		amount := int64(200000)
		if m.Month() == time.November {
			amount = 600000 // last year's festival month
		}
		r9Clone(t, s, tmpl, m.Format(day), amount)
	}
	createTx(t, c, map[string]any{"type": "expense", "account_id": inr, "amount": "5500.00", "category_id": shop, "local_date": "2026-11-08"})
	// USD history starts in August: three months of 100, then 500 in November.
	ut := createTx(t, c, map[string]any{"type": "expense", "account_id": usd, "amount": "100.00", "category_id": shop, "local_date": "2026-08-05"})["id"].(string)
	r9Clone(t, s, ut, "2026-09-05", 10000)
	r9Clone(t, s, ut, "2026-10-05", 10000)
	createTx(t, c, map[string]any{"type": "expense", "account_id": usd, "amount": "500.00", "category_id": shop, "local_date": "2026-11-09"})

	got := r9Generate(t, c)
	if len(got["category_spike"]) != 1 {
		t.Fatalf("category spikes: %v", got["category_spike"])
	}
	spike := got["category_spike"][0]
	if r9Money(t, spike["message_params"].(map[string]any)["so_far"]) != "500.00 USD" {
		t.Fatalf("the INR festival month was flagged, or USD was mixed in: %v", spike)
	}
	season := spike["seasonality"].(map[string]any)
	if season["code"] != "seasonal_history_insufficient" || season["params"].(map[string]any)["history_months"] != float64(3) {
		t.Fatalf("USD history is its own: %v", season)
	}

	// Well above last year's festival month is flagged, noting the pattern.
	createTx(t, c, map[string]any{"type": "expense", "account_id": inr, "amount": "4000.00", "category_id": shop, "local_date": "2026-11-11"})
	got = r9Generate(t, c)
	var inrSpike map[string]any
	for _, x := range got["category_spike"] {
		if r9Money(t, x["message_params"].(map[string]any)["so_far"]) == "9500.00 INR" {
			inrSpike = x
		}
	}
	if inrSpike == nil {
		t.Fatalf("a festival month 58%% above last year's must be flagged: %v", got["category_spike"])
	}
	season = inrSpike["seasonality"].(map[string]any)
	p := season["params"].(map[string]any)
	if season["code"] != "above_seasonal_pattern" || r9Money(t, p["reference"]) != "6000.00 INR" || p["reference_month"] != "2025-11" ||
		p["tolerance_percent"] != float64(25) {
		t.Fatalf("above festival pattern: %v", season)
	}
}

// Savings opportunities from the user's own data, each with exact
// arithmetic, horizon, assumptions, trade-offs and evidence that is the
// user's own; another user's data never appears.
func TestInsightSavingsOpportunities(t *testing.T) {
	s := apitest.New(t, nil)
	s.Svcs.Insights.Now = func() time.Time { return r9Clock }
	c, _ := s.Login(t, s.Register(t, "r9saver"))
	me := r9UserID(t, c)
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "900000"})["id"].(string)
	ent, util, food, taxes := categoryID(t, c, "Entertainment"), categoryID(t, c, "Utilities"), categoryID(t, c, "Food & dining"), categoryID(t, c, "Taxes & fees")

	// Subscriptions: two in Entertainment overlap; three in all cost money.
	subscribe := func(name, amount, freq, cat string) string {
		return c.Do(t, http.MethodPost, "/subscriptions", map[string]any{"name": name, "amount": amount, "billing_frequency": freq,
			"start_date": "2026-11-20", "payment_account_id": acct, "category_id": cat}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
	}
	netflix := subscribe("Netflix", "649.00", "monthly", ent)
	prime := subscribe("Prime", "1499.00", "yearly", ent)
	subscribe("Cloud", "99.00", "monthly", util)

	// Food & dining: 2000, 1800, 2600, then 3000 in October (+50% on the median).
	tmpl := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "2000.00", "category_id": food, "local_date": "2026-07-15"})["id"].(string)
	r9Clone(t, s, tmpl, "2026-08-15", 180000)
	r9Clone(t, s, tmpl, "2026-09-15", 260000)
	october := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "3000.00", "category_id": food, "local_date": "2026-10-15"})["id"].(string)

	// A broadband bill that rose from 499 to 549.
	rule := c.Do(t, http.MethodPost, "/recurring-rules", map[string]any{"kind": "expense", "name": "Broadband", "frequency": "monthly", "start_date": "2026-09-05",
		"timezone": "Asia/Kolkata", "local_time": "09:00", "amount": "499.00", "account_id": acct, "auto_post": false},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
	var payments []string
	for _, p := range []struct{ amount, date string }{{"499.00", "2026-09-05"}, {"499.00", "2026-10-05"}, {"549.00", "2026-11-05"}} {
		id := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": p.amount, "category_id": util, "description": "Broadband",
			"local_date": p.date})["id"].(string)
		s.Env.ExecWorker(t, `update transactions set recurring_rule_id = $1 where id = $2`, rule, id)
		payments = append(payments, id)
	}

	// Fees in a fees category; taxes are never treated as fees.
	fees := c.Do(t, http.MethodPost, "/categories", map[string]any{"name": "Bank fees", "kind": "expense"}).Expect(t, http.StatusCreated).Data()["id"].(string)
	ft := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "150.00", "category_id": fees, "description": "ATM fee", "local_date": "2026-08-10"})["id"].(string)
	r9Clone(t, s, ft, "2026-09-10", 15000)
	r9Clone(t, s, ft, "2026-10-12", 30000)
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "8000.00", "category_id": taxes, "description": "Property tax", "local_date": "2026-09-20"})
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "100.00", "category_id": taxes, "description": "Stamp duty", "local_date": "2026-10-20"})

	// Another user with similar data: never mixed in.
	o, _ := s.Login(t, s.Register(t, "r9other"))
	oacct := createAccount(t, o, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "900000"})["id"].(string)
	ofood := categoryID(t, o, "Food & dining")
	otmpl := createTx(t, o, map[string]any{"type": "expense", "account_id": oacct, "amount": "1000.00", "category_id": ofood, "local_date": "2026-07-15"})["id"].(string)
	r9Clone(t, s, otmpl, "2026-08-15", 100000)
	r9Clone(t, s, otmpl, "2026-09-15", 100000)
	r9Clone(t, s, otmpl, "2026-10-15", 900000)

	got := r9Generate(t, c)
	for _, st := range []string{"overlapping_subscriptions", "subscription_costs", "category_above_median", "recurring_bill_increase", "fees_paid"} {
		if len(got[st]) != 1 {
			t.Fatalf("%s: want 1, got %v (all: %v)", st, got[st], got)
		}
		ins := got[st][0]
		if ins["kind"] != "savings" || ins["message_code"] != st || ins["rule_code"] == "" {
			t.Fatalf("%s codes: %v", st, ins)
		}
		sv := ins["savings"].(map[string]any)
		as := r9Codes(sv["assumptions"])
		if !as["past_records_only"] || !as["not_guaranteed"] || !as["same_currency_only"] || len(sv["trade_offs"].([]any)) == 0 {
			t.Fatalf("%s assumptions/trade-offs: %v", st, sv)
		}
		if _, inEvidence := ins["evidence"].(map[string]any)["savings"]; inEvidence {
			t.Fatalf("%s: savings must be its own field", st)
		}
		r9OwnRefs(t, s, ins, me)
	}

	// Overlap: cancelling even the cheapest (Prime, 1499 a year).
	ov := got["overlapping_subscriptions"][0]
	if h := r9Horizon(t, ov); h[0] != "124.92 INR" || h[1] != "749.50 INR" || h[2] != "1499.00 INR" {
		t.Fatalf("overlap horizon: %v", h)
	}
	if ov["savings"].(map[string]any)["projection"] != "saving" || ov["message_params"].(map[string]any)["cheapest_name"] != "Prime" ||
		r9Money(t, ov["message_params"].(map[string]any)["monthly_total"]) != "773.92 INR" {
		t.Fatalf("overlap: %v", ov)
	}
	refs := map[string]bool{}
	for _, r := range ov["evidence_refs"].([]any) {
		refs[r.(map[string]any)["id"].(string)] = true
	}
	if !refs[netflix] || !refs[prime] || !refs[ent] {
		t.Fatalf("overlap cites %v", ov["evidence_refs"])
	}
	if !r9Codes(ov["savings"].(map[string]any)["trade_offs"])["cancellation_fees_unknown"] {
		t.Fatalf("overlap trade-offs: %v", ov["savings"])
	}

	// Subscription costs: a cost, not a saving; 12 months exact.
	sc := got["subscription_costs"][0]
	if h := r9Horizon(t, sc); h[0] != "872.92 INR" || h[1] != "5237.50 INR" || h[2] != "10475.00 INR" || sc["savings"].(map[string]any)["projection"] != "cost" {
		t.Fatalf("subscription cost horizon: %v", h)
	}

	// Category above its median: 3000 against 2000, 1000 a month.
	ca := got["category_above_median"][0]
	if h := r9Horizon(t, ca); h[0] != "1000.00 INR" || h[1] != "6000.00 INR" || h[2] != "12000.00 INR" {
		t.Fatalf("category horizon: %v", h)
	}
	steps := ca["savings"].(map[string]any)["calculation"].(map[string]any)["steps"].([]any)
	if st := steps[0].(map[string]any); st["op"] != "median" || r9Money(t, st["result"]) != "2000.00 INR" {
		t.Fatalf("median step: %v", st)
	}
	cp := ca["message_params"].(map[string]any)
	if cp["percent"] != "50.00" || cp["month"] != "2026-10" || ca["seasonality"].(map[string]any)["code"] != "seasonal_history_insufficient" {
		t.Fatalf("category params: %v", ca)
	}
	if ids := ca["evidence"].(map[string]any)["transaction_ids"].([]any); len(ids) != 1 || ids[0] != october {
		t.Fatalf("category evidence: %v", ids)
	}

	// Bill increase: 50 more a month.
	bi := got["recurring_bill_increase"][0]
	if h := r9Horizon(t, bi); h[0] != "50.00 INR" || h[1] != "300.00 INR" || h[2] != "600.00 INR" {
		t.Fatalf("bill horizon: %v", h)
	}
	if ids := bi["evidence"].(map[string]any)["transaction_ids"].([]any); len(ids) != 2 || ids[0] != payments[1] || ids[1] != payments[2] ||
		bi["message_params"].(map[string]any)["percent"] != "10.02" {
		t.Fatalf("bill evidence: %v", bi)
	}

	// Fees: 600 over 3 months, up to 2400 a year; taxes are not counted.
	fp := got["fees_paid"][0]
	if h := r9Horizon(t, fp); h[0] != "200.00 INR" || h[1] != "1200.00 INR" || h[2] != "2400.00 INR" ||
		fp["savings"].(map[string]any)["projection"] != "saving_up_to" || r9Money(t, fp["message_params"].(map[string]any)["total"]) != "600.00 INR" {
		t.Fatalf("fees: %v", fp)
	}

	// The other user's data never appears, and they cannot read these insights.
	og := r9Generate(t, o)
	if len(og["category_above_median"]) != 1 || len(og["fees_paid"]) != 0 || len(og["overlapping_subscriptions"]) != 0 {
		t.Fatalf("other user: %v", og)
	}
	oid := r9UserID(t, o)
	r9OwnRefs(t, s, og["category_above_median"][0], oid)
	if r9Money(t, og["category_above_median"][0]["message_params"].(map[string]any)["month_total"]) != "9000.00 INR" {
		t.Fatalf("other user's numbers: %v", og["category_above_median"][0])
	}
	o.Do(t, http.MethodGet, "/insights/"+ov["id"].(string), nil).Expect(t, http.StatusNotFound)
	for _, x := range o.Do(t, http.MethodGet, "/insights?all=true", nil).Expect(t, http.StatusOK).List() {
		for _, r := range x.(map[string]any)["evidence_refs"].([]any) {
			if refs[r.(map[string]any)["id"].(string)] {
				t.Fatalf("other user sees this user's record: %v", r)
			}
		}
	}

	// Detail read returns the same blocks; existing actions still work.
	one := c.Do(t, http.MethodGet, "/insights/"+fp["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if one["savings"] == nil || len(one["evidence_refs"].([]any)) == 0 {
		t.Fatalf("detail: %v", one)
	}
	c.Do(t, http.MethodPost, "/insights/"+fp["id"].(string)+"/feedback", map[string]any{"feedback": "helpful"}).Expect(t, http.StatusOK)
	if st := c.Do(t, http.MethodPost, "/insights/"+fp["id"].(string)+"/actions", map[string]any{"action": "dismiss"}).Expect(t, http.StatusOK).Data()["status"]; st != "dismissed" {
		t.Fatalf("dismiss: %v", st)
	}
	// Reruns never duplicate.
	if again := c.Do(t, http.MethodPost, "/ai/insights/generate", nil).Expect(t, http.StatusOK).Data(); again["created"].(float64) != 0 {
		t.Fatalf("rerun created %v", again["created"])
	}
}

// Repeated overspend now carries its calculation: 800 over the limit across
// 3 monthly periods is 266.67 a month and exactly 3200.00 over 12 months.
func TestInsightOverspendSavingsBlock(t *testing.T) {
	s := apitest.New(t, nil)
	today := todayIn(t, "Asia/Kolkata")
	o, _ := s.Login(t, s.Register(t, "r9overspend"))
	acct := createAccount(t, o, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "90000"})["id"].(string)
	dining := categoryID(t, o, "Food & dining")
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	o.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Dining out", "budget_type": "category", "period": "monthly", "currency": "INR",
		"limit": "1000", "starts_on": monthStart.AddDate(0, -4, 0).Format(day),
		"allocations": []any{map[string]any{"category_id": dining, "limit": "1000"}}}).Expect(t, http.StatusCreated)
	for i, amount := range []string{"1500.00", "1300.00", "500.00"} {
		createTx(t, o, map[string]any{"type": "expense", "account_id": acct, "amount": amount, "category_id": dining,
			"local_date": monthStart.AddDate(0, -(i + 1), 9).Format(day)})
	}
	got := r9Generate(t, o)
	if len(got["repeated_budget_overspend"]) != 1 {
		t.Fatalf("overspend: %v", got)
	}
	ins := got["repeated_budget_overspend"][0]
	if h := r9Horizon(t, ins); h[0] != "266.67 INR" || h[1] != "1600.00 INR" || h[2] != "3200.00 INR" {
		t.Fatalf("overspend horizon: %v", h)
	}
	sv := ins["savings"].(map[string]any)
	if len(sv["calculation"].(map[string]any)["inputs"].([]any)) != 3 || !r9Codes(sv["assumptions"])["monthly_equivalent_from_budget_period"] {
		t.Fatalf("overspend block: %v", sv)
	}
	r9OwnRefs(t, s, ins, r9UserID(t, o))
}
