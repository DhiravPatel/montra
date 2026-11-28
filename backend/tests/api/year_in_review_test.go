package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/apitest"
	"montra/backend/internal/yearreview"
)

// Year in Review (docs/WAVE3_FEATURES.md §8, ADR-065): every figure equals
// the Analytics endpoint (or the owning feature's endpoint) for the same
// period and currency; empty sections are hidden; recaps open on their
// availability dates; the notifications fire once; the settings are
// private, exported and deleted.

func yrRecap(t *testing.T, c *apitest.Client, period string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/year-in-review/recaps/"+period, nil).Expect(t, http.StatusOK).Data()
}

func yrList(m map[string]any, field string) []map[string]any {
	var out []map[string]any
	for _, x := range m[field].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func yrSections(r map[string]any) []string {
	var out []string
	for _, s := range r["sections"].([]any) {
		out = append(out, s.(string))
	}
	return out
}

func yrHas(r map[string]any, section string) bool { return contains(yrSections(r), section) }

func yrMinor(v any) int64 { return int64(v.(map[string]any)["amount_minor"].(float64)) }

// yrMoneyList turns a list of money objects into currency → minor.
func yrMoneyList(v any) map[string]int64 {
	out := map[string]int64{}
	for _, x := range v.([]any) {
		m := x.(map[string]any)
		out[m["currency"].(string)] = int64(m["amount_minor"].(float64))
	}
	return out
}

// yrAt sets the recap service's clock (the API process).
func yrAt(s *apitest.Server, at time.Time) { s.Svcs.YearReview.Now = func() time.Time { return at } }

// yrCheckAnalytics compares a recap's Analytics figures with the Analytics
// endpoints for the same dates (and the person's reimbursement view).
func yrCheckAnalytics(t *testing.T, c *apitest.Client, r map[string]any) {
	t.Helper()
	p := r["period"].(map[string]any)
	q := "from=" + p["from"].(string) + "&to=" + p["to"].(string)
	cf := c.Do(t, http.MethodGet, "/analytics/cash-flow?granularity=month&"+q, nil).Expect(t, http.StatusOK).Data()
	if r["reimbursement_view"] != cf["reimbursement_view"] {
		t.Fatalf("view %v vs %v", r["reimbursement_view"], cf["reimbursement_view"])
	}
	// Money in, money out, net and the savings rate, per currency.
	var want []string
	unexplained := map[string]int64{}
	for _, tt := range yrList(cf, "totals") {
		cur := tt["currency"].(string)
		if u, ok := tt["unexplained_cash"]; ok && yrMinor(u) > 0 {
			unexplained[cur] = yrMinor(u)
		}
		if tt["transaction_count"].(float64) == 0 || (yrMinor(tt["income"]) == 0 && yrMinor(tt["net_expense"]) == 0) {
			continue
		}
		want = append(want, fmt.Sprint(cur, yrMinor(tt["income"]), yrMinor(tt["net_expense"]), yrMinor(tt["net_cash_flow"]), tt["savings_rate_bp"],
			tt["transaction_count"]))
	}
	var got []string
	for _, m := range yrList(r, "money") {
		got = append(got, fmt.Sprint(m["currency"], yrMinor(m["money_in"]), yrMinor(m["money_out"]), yrMinor(m["net"]), m["savings_rate_bp"],
			m["transaction_count"]))
	}
	if strings.Join(got, "|") != strings.Join(want, "|") || yrHas(r, "money") != (len(want) > 0) {
		t.Fatalf("money %v\nanalytics %v", got, want)
	}
	// Cash Drawer unexplained cash.
	if cd, ok := r["cash_drawer"]; ok {
		if fmt.Sprint(yrMoneyList(cd.(map[string]any)["unexplained"])) != fmt.Sprint(unexplained) {
			t.Fatalf("unexplained %v vs %v", cd, unexplained)
		}
	} else if len(unexplained) > 0 || yrHas(r, "cash_drawer") {
		t.Fatalf("unexplained cash hidden: %v", unexplained)
	}
	// Top 5 categories per currency (positive net spending).
	cats := c.Do(t, http.MethodGet, "/analytics/categories?"+q, nil).Expect(t, http.StatusOK).Data()
	want, got = nil, nil
	n := map[string]int{}
	for _, x := range yrList(cats, "categories") {
		cur := x["currency"].(string)
		if yrMinor(x["amount"]) <= 0 || n[cur] == 5 {
			continue
		}
		n[cur]++
		want = append(want, fmt.Sprint(cur, n[cur], x["name"], yrMinor(x["amount"]), x["share_bp"], x["count"]))
	}
	for _, x := range yrList(r, "top_categories") {
		got = append(got, fmt.Sprint(x["currency"], x["rank"], x["name"], yrMinor(x["amount"]), x["share_bp"], x["count"]))
	}
	if strings.Join(got, "|") != strings.Join(want, "|") || yrHas(r, "top_categories") != (len(want) > 0) {
		t.Fatalf("categories %v\nanalytics %v", got, want)
	}
	// Top 5 merchants per currency.
	mers := c.Do(t, http.MethodGet, "/analytics/merchants?limit=5&"+q, nil).Expect(t, http.StatusOK).Data()
	want, got = nil, nil
	n = map[string]int{}
	for _, x := range yrList(mers, "merchants") {
		cur := x["currency"].(string)
		n[cur]++
		want = append(want, fmt.Sprint(cur, n[cur], x["name"], yrMinor(x["net_expense"]), x["count"]))
	}
	for _, x := range yrList(r, "top_merchants") {
		got = append(got, fmt.Sprint(x["currency"], x["rank"], x["name"], yrMinor(x["amount"]), x["count"]))
	}
	if strings.Join(got, "|") != strings.Join(want, "|") || yrHas(r, "top_merchants") != (len(want) > 0) {
		t.Fatalf("merchants %v\nanalytics %v", got, want)
	}
	// Biggest and quietest month per currency from the monthly series
	// (years only; months with spending; earlier month on a tie).
	type mo struct {
		month string
		v     int64
	}
	byCur := map[string][]mo{}
	for _, x := range yrList(cf, "series") {
		if v := yrMinor(x["net_expense"]); v > 0 {
			byCur[x["currency"].(string)] = append(byCur[x["currency"].(string)], mo{x["bucket"].(string)[:7], v})
		}
	}
	want, got = nil, nil
	curs := make([]string, 0, len(byCur))
	for cur := range byCur {
		curs = append(curs, cur)
	}
	sort.Strings(curs)
	for _, cur := range curs {
		ms := byCur[cur]
		if len(ms) < 2 || p["kind"] == "month" {
			continue
		}
		sort.Slice(ms, func(i, j int) bool { return ms[i].month < ms[j].month })
		b, q := ms[0], ms[0]
		for _, m := range ms[1:] {
			if m.v > b.v {
				b = m
			}
			if m.v < q.v {
				q = m
			}
		}
		want = append(want, fmt.Sprint(cur, b.month, b.v, q.month, q.v, len(ms)))
	}
	for _, x := range yrList(r, "months") {
		b, q := x["biggest"].(map[string]any), x["quietest"].(map[string]any)
		got = append(got, fmt.Sprint(x["currency"], b["month"], yrMinor(b["amount"]), q["month"], yrMinor(q["amount"]), x["months_with_spending"]))
	}
	if strings.Join(got, "|") != strings.Join(want, "|") || yrHas(r, "months") != (len(want) > 0) {
		t.Fatalf("months %v\nanalytics %v", got, want)
	}
}

// yrNoSpend is the expected no-spend figure for the days with spending.
func yrNoSpend(from, to, first, today time.Time, spend map[string]bool) (days, tracked, streak int, streakFrom string) {
	if first.After(from) {
		from = first
	}
	if today.Before(to) {
		to = today
	}
	run := 0
	var start string
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		tracked++
		if spend[d.Format(day)] {
			run = 0
			continue
		}
		days++
		if run == 0 {
			start = d.Format(day)
		}
		run++
		if run > streak {
			streak, streakFrom = run, start
		}
	}
	return
}

// A year of spending and income last year: money, top categories and
// merchants, the biggest and quietest month, no-spend days and loan
// interest equal Analytics and Loans for the calendar year, a financial
// year and a month; transfers are never spending.
func TestYearReviewFiguresEqualAnalytics(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "yrfigures"))
	today := istToday(t)
	y := today.Year() - 1
	d := func(m time.Month, dd int) string { return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC).Format(day) }
	open := time.Date(y-1, 12, 1, 0, 0, 0, 0, time.UTC).Format(day)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "500000", "opening_date": open})["id"].(string)
	wallet := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "0", "opening_date": open})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "US card", "account_type": "bank", "currency": "USD", "opening_balance": "2000", "opening_date": open})["id"].(string)
	keys := []string{"food_dining", "groceries", "transport", "utilities", "shopping", "healthcare", "entertainment"}
	cat := map[string]string{}
	for _, k := range keys {
		cat[k] = rcCategory(t, c, k)
	}
	spend := map[string]bool{}
	exp := func(acct, amount, date, key, merchant string) string {
		t.Helper()
		spend[date] = true
		return createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": amount, "local_date": date, "category_id": cat[key],
			"merchant_name": merchant})["id"].(string)
	}
	for _, m := range []time.Month{1, 2, 3, 6} {
		createTx(t, c, map[string]any{"type": "income", "account_id": bank, "amount": "80000", "local_date": d(m, 3), "description": "Salary"})
	}
	exp(bank, "1200", d(1, 5), "food_dining", "Cafe One")
	exp(bank, "3400", d(1, 6), "groceries", "Fresh Mart")
	exp(bank, "560", d(1, 7), "transport", "City Cabs")
	exp(bank, "2100", d(2, 10), "utilities", "Power Co")
	big := exp(bank, "9000", d(3, 15), "shopping", "Mega Store")
	exp(bank, "700", d(3, 16), "food_dining", "Cafe One")
	exp(bank, "4500", d(6, 1), "healthcare", "Good Clinic")
	exp(bank, "300", d(6, 20), "entertainment", "Cinema Hall")
	exp(bank, "850", d(7, 4), "groceries", "Corner Shop")
	exp(bank, "1500", d(9, 9), "transport", "Rail Desk")
	exp(bank, "2600", d(12, 24), "shopping", "Gift Hub")
	exp(usd, "45", d(3, 2), "entertainment", "Stream Box")
	exp(usd, "120", d(8, 12), "shopping", "Gadget Shop")
	// A refund reduces spending without being a spend day; a transfer is never spending.
	c.Do(t, http.MethodPost, "/transactions/"+big+"/refunds", map[string]any{"amount": "1000", "local_date": d(3, 20)}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": bank, "to_account_id": wallet, "amount": "5000",
		"local_date": d(4, 1)}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)

	// A loan whose first three EMIs (January–March) were paid before tracking.
	loanAcct := createAccount(t, c, map[string]any{"name": "Car loan", "account_type": "loan", "currency": "INR", "opening_balance": "-120000",
		"opening_date": open})["id"].(string)
	first := time.Date(y, 1, loanEMIDay, 0, 0, 0, 0, time.UTC)
	loan := loanCreate(t, c, loanBody(loanAcct, first, map[string]any{"lender_label": "Car", "loan_type": "car", "principal": "120000",
		"annual_rate": "9", "tenure_months": 12, "paid_through": 3}))
	var interest3, march int64
	for _, row := range loanRows(loanSchedule(t, c, loan["id"].(string))) {
		if n := int(row["number"].(float64)); n <= 3 {
			interest3 += minorOf(row, "interest")
			if n == 3 {
				march = minorOf(row, "interest")
			}
		}
	}
	var fyInterest int64 = -1
	for _, x := range c.Do(t, http.MethodGet, "/loans/"+loan["id"].(string)+"/financial-years", nil).Expect(t, http.StatusOK).Data()["years"].([]any) {
		if m := x.(map[string]any); int(m["start_year"].(float64)) == y-1 {
			fyInterest = minorOf(m, "interest_paid")
		}
	}
	if fyInterest != interest3 {
		t.Fatalf("loan FY interest %d vs schedule %d", fyInterest, interest3)
	}

	firstTracked, _ := time.Parse(day, d(1, 3))
	for _, period := range []string{fmt.Sprint(y), fmt.Sprintf("FY%d", y-1), fmt.Sprintf("FY%d", y), fmt.Sprintf("%d-03", y), fmt.Sprintf("%d-04", y)} {
		r := yrRecap(t, c, period)
		yrCheckAnalytics(t, c, r)
		p := r["period"].(map[string]any)
		from, _ := time.Parse(day, p["from"].(string))
		to, _ := time.Parse(day, p["to"].(string))
		if p["key"] != period || r["timezone"] != "Asia/Kolkata" {
			t.Fatalf("%s period %v", period, p)
		}
		// No-spend days in the person's calendar.
		days, tracked, streak, streakFrom := yrNoSpend(from, to, firstTracked, today, spend)
		anySpend := false
		for k := range spend {
			if k >= p["from"].(string) && k <= p["to"].(string) {
				anySpend = true
			}
		}
		if ns, ok := r["no_spend"].(map[string]any); ok {
			if int(ns["days"].(float64)) != days || int(ns["tracked_days"].(float64)) != tracked || int(ns["longest_streak"].(float64)) != streak ||
				ns["streak_from"] != streakFrom {
				t.Fatalf("%s no-spend %v want %d/%d streak %d from %s", period, ns, days, tracked, streak, streakFrom)
			}
		} else if anySpend {
			t.Fatalf("%s no-spend hidden", period)
		}
		// Loan interest equals Loans for the same installments.
		li, hasLoan := r["loan_interest"].(map[string]any)
		switch period {
		case fmt.Sprint(y), fmt.Sprintf("FY%d", y-1):
			if !hasLoan || yrMoneyList(li["paid"])["INR"] != interest3 || li["count"].(float64) != 1 {
				t.Fatalf("%s loan interest %v want %d", period, li, interest3)
			}
		case fmt.Sprintf("FY%d", y), fmt.Sprintf("%d-04", y):
			if hasLoan || yrHas(r, "loan_interest") {
				t.Fatalf("%s: nothing paid, yet %v", period, li)
			}
		case fmt.Sprintf("%d-03", y):
			if !hasLoan || yrMoneyList(li["paid"])["INR"] != march {
				t.Fatalf("%s loan interest %v", period, li)
			}
		}
		// Every figure shown has a rule; hidden sections have none.
		for _, e := range yrList(r, "how_we_counted") {
			if !yrHas(r, e["section"].(string)) || e["rule"] == "" {
				t.Fatalf("%s explanation for a hidden section %v", period, e)
			}
		}
	}
	// April: a transfer only (and no expense) → no money, no no-spend, nothing but… nothing.
	apr := yrRecap(t, c, fmt.Sprintf("%d-04", y))
	if len(yrSections(apr)) != 0 || len(yrList(apr, "how_we_counted")) != 0 {
		t.Fatalf("a month with a transfer only shows %v", apr["sections"])
	}
	full := yrRecap(t, c, fmt.Sprint(y))
	for _, sec := range []string{"money", "top_categories", "top_merchants", "months", "no_spend", "loan_interest"} {
		if !yrHas(full, sec) {
			t.Fatalf("year misses %s: %v", sec, full["sections"])
		}
	}
	for _, sec := range []string{"subscriptions", "goals", "think_twice", "groups", "cash_drawer", "card_interest", "net_worth", "reimbursements"} {
		if yrHas(full, sec) || full[sec] != nil {
			t.Fatalf("year shows %s without data: %v", sec, full[sec])
		}
	}
	// Currencies are never added: INR and USD stay apart, five categories at most each.
	if len(yrList(full, "money")) != 2 || len(yrList(full, "top_categories")) != 7 {
		t.Fatalf("money %v categories %d", full["money"], len(yrList(full, "top_categories")))
	}
}

// This year's figures that other features own equal those features'
// endpoints: subscriptions, goals reached, Think Twice Kept, group
// expenses and settle-ups, unexplained cash, net-worth change and
// reimbursements recovered.
func TestYearReviewFeatureFigures(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { ttResetClock(s) })
	a := newPerson(t, s, "yrana", nil)
	b := newPerson(t, s, "yrben", nil)
	c := a.c
	today := istToday(t)
	y := today.Year()
	at := time.Date(y, 12, 15, 9, 0, 0, 0, ttIST(t))
	if time.Now().After(at) {
		at = time.Now()
	}
	yrAt(s, at)
	period := fmt.Sprint(y)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "200000",
		"opening_date": time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).Format(day)})["id"].(string)

	// Subscriptions: one paid, one cancelled today.
	sub := c.Do(t, http.MethodPost, "/subscriptions", map[string]any{"name": "Music", "amount": "199", "billing_frequency": "monthly",
		"start_date": today.AddDate(0, 0, -20).Format(day), "payment_account_id": bank}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	pay := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "199", "local_date": today.Format(day)})["id"].(string)
	c.Do(t, http.MethodPost, "/subscriptions/"+sub["id"].(string)+"/payments", map[string]any{"transaction_id": pay}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated)
	gone := c.Do(t, http.MethodPost, "/subscriptions", map[string]any{"name": "Video", "amount": "499", "billing_frequency": "monthly",
		"start_date": today.AddDate(0, -3, 0).Format(day)}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/subscriptions/"+gone["id"].(string)+"/cancelled", map[string]any{"confirm": true, "cancelled_on": today.Format(day)}).
		Expect(t, http.StatusOK)
	detail := c.Do(t, http.MethodGet, "/subscriptions/"+sub["id"].(string), nil).Expect(t, http.StatusOK).Data()

	// A goal reached.
	goal := c.Do(t, http.MethodPost, "/goals", map[string]any{"name": "Laptop", "goal_type": "device", "target_amount": "50000"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/goals/"+goal["id"].(string)+"/achieve", nil).Expect(t, http.StatusOK)

	// Think Twice: skip an item after its wait.
	item := ttCreate(t, c, map[string]any{"name": "Headphones", "price": "2500"})
	ttSetClock(s, time.Now().Add(80*time.Hour))
	ttAct(t, c, item["id"].(string), "skip", nil)
	stats := ttStats(t, c)

	// Groups: an expense split with Ben and a confirmed settle-up.
	gid := createGroup(t, c, map[string]any{"name": "Flat", "group_type": "household", "base_currency": "INR"})["id"].(string)
	joinByLink(t, a, b, gid)
	c.Do(t, http.MethodPost, "/groups/"+gid+"/expenses", map[string]any{"description": "Rent", "amount": "1000", "split_method": "equal",
		"participants": []any{map[string]any{"user_id": a.id}, map[string]any{"user_id": b.id}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	st := b.c.Do(t, http.MethodPost, "/groups/"+gid+"/settlements", map[string]any{"payer_user_id": b.id, "payee_user_id": a.id, "amount": "500",
		"method": "upi"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/groups/"+gid+"/settlements/"+st["id"].(string)+"/confirm", map[string]any{"version": st["version"]}).Expect(t, http.StatusOK)

	// Cash Drawer: a count ₹40 short, left unexplained.
	cash := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "540",
		"opening_date": today.AddDate(0, 0, -2).Format(day)})["id"].(string)
	count := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/counts", map[string]any{"lines": cashLines("note", "500", 1)},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/cash-drawer/counts/"+count["id"].(string)+"/resolve", map[string]any{"version": count["version"], "remainder": "unexplained"},
		"Idempotency-Key", key()).Expect(t, http.StatusOK)

	// Reimbursement Claims: a claim paid back today.
	work := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "3000", "local_date": today.Format(day)})["id"].(string)
	cl := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Trip", "payer_name": "Acme", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": work}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	cid := cl["id"].(string)
	rcPost(t, c, cid, "submit", map[string]any{"submitted_on": today.Format(day)}, http.StatusOK)
	itemID := rcGet(t, c, cid)["items"].([]any)[0].(map[string]any)["id"]
	rcPost(t, c, cid, "approve", map[string]any{"approved_on": today.Format(day), "items": []any{map[string]any{"item_id": itemID, "decision": "approved",
		"approved_amount": "3000"}}}, http.StatusOK)
	rcPost(t, c, cid, "payments", map[string]any{"account_id": bank, "amount": "2500", "received_on": today.Format(day)}, http.StatusCreated)
	var paid int64
	for _, p := range rcGet(t, c, cid)["payments"].([]any) {
		paid += rcMinor(p.(map[string]any)["amount"])
	}

	// Net worth: a snapshot on 2 January, the end is today (live).
	uid := a.id
	jan := time.Date(y, 1, 2, 0, 0, 0, 0, time.UTC).Format(day)
	s.Env.ExecWorker(t, `insert into net_worth_snapshots (user_id, snapshot_date, currency, accounts_assets_minor, accounts_liabilities_minor, holdings_minor,
		recorded_owed_to_me_minor, recorded_i_owe_minor, claims_receivable_minor, total_minor) values ($1, $2, 'INR', 10000000, 0, 0, 0, 0, 0, 10000000)`, uid, jan)
	startNW := c.Do(t, http.MethodGet, "/net-worth/breakdown?date="+jan, nil).Expect(t, http.StatusOK).Data()
	endNW := c.Do(t, http.MethodGet, "/net-worth/breakdown", nil).Expect(t, http.StatusOK).Data()
	totalOf := func(p map[string]any) int64 {
		for _, x := range p["currencies"].([]any) {
			if m := x.(map[string]any); m["currency"] == "INR" {
				return yrMinor(m["total"])
			}
		}
		return 0
	}

	r := yrRecap(t, c, period)
	yrCheckAnalytics(t, c, r)
	subs := r["subscriptions"].(map[string]any)
	var linked int64
	for _, p := range detail["payments"].([]any) {
		linked += yrMinor(p.(map[string]any)["amount"])
	}
	if yrMoneyList(subs["cost"])["INR"] != linked || linked != 19900 || subs["cancelled"].(float64) != 1 || subs["payments"].(float64) != 1 {
		t.Fatalf("subscriptions %v (linked %d)", subs, linked)
	}
	if r["goals"].(map[string]any)["count"].(float64) != 1 {
		t.Fatalf("goals %v", r["goals"])
	}
	var keptYear int64
	for _, k := range stats["kept"].([]any) {
		if m := k.(map[string]any); m["currency"] == "INR" {
			keptYear = yrMinor(m["this_year"])
		}
	}
	tt := r["think_twice"].(map[string]any)
	if yrMoneyList(tt["kept"])["INR"] != keptYear || keptYear != 250000 || tt["items"].(float64) != 1 {
		t.Fatalf("kept %v vs stats %d", tt, keptYear)
	}
	if g := r["groups"].(map[string]any); g["expenses_split"].(float64) != 1 || g["settle_ups"].(float64) != 1 {
		t.Fatalf("groups %v", g)
	}
	if yrMoneyList(r["cash_drawer"].(map[string]any)["unexplained"])["INR"] != 4000 {
		t.Fatalf("cash leak %v", r["cash_drawer"])
	}
	rec := r["reimbursements"].(map[string]any)
	if yrMoneyList(rec["recovered"])["INR"] != paid || paid != 250000 || rec["claims"].(float64) != 1 {
		t.Fatalf("recovered %v vs %d", rec, paid)
	}
	nw := r["net_worth"].(map[string]any)
	ch := yrList(nw, "currencies")[0]
	if nw["start_date"] != jan || nw["end_live"] != true || yrMinor(ch["start"]) != totalOf(startNW) || yrMinor(ch["end"]) != totalOf(endNW) ||
		yrMinor(ch["change"]) != totalOf(endNW)-totalOf(startNW) {
		t.Fatalf("net worth %v vs %d → %d", nw, totalOf(startNW), totalOf(endNW))
	}
	if yrHas(r, "card_interest") || r["card_interest"] != nil {
		t.Fatal("card interest shown without any card charges")
	}
	for _, sec := range []string{"subscriptions", "goals", "think_twice", "groups", "cash_drawer", "net_worth", "reimbursements"} {
		if !yrHas(r, sec) {
			t.Fatalf("missing %s in %v", sec, r["sections"])
		}
	}

	// The card-interest source (CardInterestSource) shows its section when it has interest.
	wired := s.Svcs.YearReview.CardInterest
	s.Svcs.YearReview.CardInterest = yrCards{}
	t.Cleanup(func() { s.Svcs.YearReview.CardInterest = wired })
	r = yrRecap(t, c, period)
	if ci := r["card_interest"].(map[string]any); yrMoneyList(ci["paid"])["INR"] != 12345 || ci["count"].(float64) != 1 || !yrHas(r, "card_interest") {
		t.Fatalf("card interest %v", r["card_interest"])
	}

	// Ben's recap holds only Ben's own records: his share and the settle-up, never Ana's money.
	rb := yrRecap(t, b.c, period)
	if yrHas(rb, "subscriptions") || yrHas(rb, "reimbursements") || yrHas(rb, "net_worth") {
		t.Fatalf("ben sees %v", rb["sections"])
	}
	if g := rb["groups"].(map[string]any); g["expenses_split"].(float64) != 1 || g["settle_ups"].(float64) != 1 {
		t.Fatalf("ben groups %v", g)
	}
}

// yrCards is a stand-in CardInterestSource for the hook test.
type yrCards struct{}

func (yrCards) CardInterestInTx(context.Context, pgx.Tx, uuid.UUID, time.Time, time.Time) ([]yearreview.CardInterest, error) {
	return []yearreview.CardInterest{{Currency: "INR", InterestMinor: 12345}, {Currency: "INR", InterestMinor: 0}}, nil
}

// Recaps open on their availability dates, the overview lists only open
// periods with data, the dashboard card follows the season or the pin, a
// person without data sees every section hidden, and bad periods are
// refused.
func TestYearReviewAvailabilityAndEmpty(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "yropen"))
	ist := ttIST(t)
	today := istToday(t)
	y := today.Year()
	code := func(r *apitest.Response) (string, map[string]any) {
		t.Helper()
		if r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("status %d: %s", r.Status, r.Raw)
		}
		det := r.Body["error"].(map[string]any)["details"].([]any)[0].(map[string]any)
		params, _ := det["params"].(map[string]any)
		return det["code"].(string), params
	}

	// No data: nothing to open, every section hidden, no dashboard card.
	yrAt(s, time.Date(y, 12, 5, 10, 0, 0, 0, ist))
	ov := c.Do(t, http.MethodGet, "/year-in-review", nil).Expect(t, http.StatusOK).Data()
	if ov["has_data"] != false || len(ov["years"].([]any))+len(ov["months"].([]any))+len(ov["financial_years"].([]any)) != 0 || ov["featured"] != nil ||
		ov["dashboard_card"] != false || ov["in_season"] != true {
		t.Fatalf("empty overview %v", ov)
	}
	empty := yrRecap(t, c, fmt.Sprint(y-1))
	if len(yrSections(empty)) != 0 || len(yrList(empty, "money")) != 0 || len(yrList(empty, "top_categories")) != 0 ||
		len(yrList(empty, "how_we_counted")) != 0 {
		t.Fatalf("empty recap %v", empty)
	}
	for _, f := range []string{"no_spend", "subscriptions", "goals", "think_twice", "groups", "cash_drawer", "loan_interest", "card_interest", "net_worth",
		"reimbursements"} {
		if _, ok := empty[f]; ok {
			t.Fatalf("empty recap carries %s", f)
		}
	}

	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "10", "local_date": today.Format(day)})

	// This calendar year opens on 1 December (in the person's time zone).
	yrAt(s, time.Date(y, 11, 30, 23, 0, 0, 0, ist))
	got, params := code(c.Do(t, http.MethodGet, fmt.Sprintf("/year-in-review/recaps/%d", y), nil))
	if got != "recap_not_available" || params["available_from"] != fmt.Sprintf("%d-12-01", y) {
		t.Fatalf("before December: %s %v", got, params)
	}
	yrAt(s, time.Date(y, 11, 30, 18, 31, 0, 0, time.UTC)) // 1 December 00:01 in Kolkata
	r := yrRecap(t, c, fmt.Sprint(y))
	if r["period"].(map[string]any)["complete"] != false || !yrHas(r, "money") {
		t.Fatalf("1 December: %v", r["period"])
	}
	ov = c.Do(t, http.MethodGet, "/year-in-review", nil).Expect(t, http.StatusOK).Data()
	if ov["dashboard_card"] != true || ov["featured"].(map[string]any)["key"] != fmt.Sprint(y) || ov["years"].([]any)[0].(map[string]any)["key"] != fmt.Sprint(y) {
		t.Fatalf("December overview %v", ov)
	}
	// A month opens on the 1st of the next one; a financial year on 1 March.
	yrAt(s, time.Date(y+1, 2, 28, 12, 0, 0, 0, ist))
	if got, _ := code(c.Do(t, http.MethodGet, fmt.Sprintf("/year-in-review/recaps/%d-02", y+1), nil)); got != "recap_not_available" {
		t.Fatal("the running month opened")
	}
	yrRecap(t, c, fmt.Sprintf("%d-01", y+1))
	if got, params := code(c.Do(t, http.MethodGet, fmt.Sprintf("/year-in-review/recaps/FY%d", y), nil)); got != "recap_not_available" ||
		params["available_from"] != fmt.Sprintf("%d-03-01", y+1) {
		t.Fatalf("FY before March: %s %v", got, params)
	}
	// Out of season the card hides unless pinned.
	ov = c.Do(t, http.MethodGet, "/year-in-review", nil).Expect(t, http.StatusOK).Data()
	if ov["dashboard_card"] != false || ov["in_season"] != false {
		t.Fatalf("February card %v", ov["dashboard_card"])
	}
	set := c.Do(t, http.MethodPut, "/year-in-review/settings", map[string]any{"yearly_notification": true, "monthly_notification": false,
		"dashboard_pinned": true, "version": 0}).Expect(t, http.StatusOK).Data()
	if set["version"].(float64) != 1 || set["dashboard_pinned"] != true {
		t.Fatalf("settings %v", set)
	}
	if c.Do(t, http.MethodGet, "/year-in-review", nil).Expect(t, http.StatusOK).Data()["dashboard_card"] != true {
		t.Fatal("pinned card hidden")
	}
	if r := c.Do(t, http.MethodPut, "/year-in-review/settings", map[string]any{"yearly_notification": false, "monthly_notification": false,
		"dashboard_pinned": true, "version": 0}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale settings: %s", r.Raw)
	}
	// Malformed periods.
	for _, bad := range []string{"1999", "FY20", "2026-13", "abc", "FY2026-01"} {
		if r := c.Do(t, http.MethodGet, "/year-in-review/recaps/"+bad, nil); r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d", bad, r.Status)
		}
	}
	// Signed out: refused.
	if r := s.NewClient("android").Do(t, http.MethodGet, "/year-in-review", nil); r.Status != http.StatusUnauthorized {
		t.Fatalf("signed out: %d", r.Status)
	}
}

// "Your year in review is ready." fires once on 1 January from 9:00, and
// the opt-in monthly recap once on the 1st; nobody without data or with
// the notification turned off is notified.
func TestYearReviewNotificationsSentOnce(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { s.WorkerSvcs.YearReview.Now = nil })
	ist := ttIST(t)
	today := istToday(t)
	y := today.Year()
	addr := s.Register(t, "yrnotify")
	c, _ := s.Login(t, addr)
	quiet, _ := s.Login(t, s.Register(t, "yrquiet"))
	off, _ := s.Login(t, s.Register(t, "yroff"))
	for _, x := range []*apitest.Client{c, off} {
		bank := createAccount(t, x, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
		createTx(t, x, map[string]any{"type": "expense", "account_id": bank, "amount": "10", "local_date": today.Format(day)})
	}
	off.Do(t, http.MethodPut, "/year-in-review/settings", map[string]any{"yearly_notification": false, "monthly_notification": false,
		"dashboard_pinned": false, "version": 0}).Expect(t, http.StatusOK)
	run := func(at time.Time) {
		t.Helper()
		s.WorkerSvcs.YearReview.Now = func() time.Time { return at }
		for i := 0; i < 2; i++ {
			if err := s.WorkerSvcs.YearReview.Notify(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		s.RunJobs(t)
	}
	notes := func(x *apitest.Client) map[string]int {
		t.Helper()
		out := map[string]int{}
		for _, n := range x.Do(t, http.MethodGet, "/notifications?limit=100", nil).Expect(t, http.StatusOK).List() {
			m := n.(map[string]any)
			if m["category"] != "year_in_review" {
				continue
			}
			out[m["event_type"].(string)]++
			want := map[string]string{"year_review_ready": "Your year in review is ready.", "month_review_ready": "Your monthly recap is ready."}[m["event_type"].(string)]
			if m["title"] != want || !strings.HasPrefix(m["deep_link"].(string), "/year-in-review/") {
				t.Fatalf("notification %v", m)
			}
			out[m["deep_link"].(string)]++
		}
		return out
	}
	run(time.Date(y+1, 1, 1, 8, 59, 0, 0, ist))
	if n := notes(c); n["year_review_ready"] != 0 {
		t.Fatalf("before 9:00 %v", n)
	}
	run(time.Date(y+1, 1, 1, 9, 0, 0, 0, ist))
	run(time.Date(y+1, 1, 3, 12, 0, 0, 0, ist))
	if n := notes(c); n["year_review_ready"] != 1 || n[fmt.Sprintf("/year-in-review/%d", y)] != 1 || n["month_review_ready"] != 0 {
		t.Fatalf("yearly %v", n)
	}
	if n := notes(quiet); len(n) != 0 {
		t.Fatalf("no data, yet %v", n)
	}
	if n := notes(off); len(n) != 0 {
		t.Fatalf("turned off, yet %v", n)
	}
	// Monthly: opt in; the month with data is notified once on the 1st of the next one.
	c.Do(t, http.MethodPut, "/year-in-review/settings", map[string]any{"yearly_notification": true, "monthly_notification": true,
		"dashboard_pinned": false, "version": 0}).
		Expect(t, http.StatusOK)
	next := time.Date(today.Year(), today.Month()+1, 1, 10, 0, 0, 0, ist)
	run(next)
	run(next.Add(24 * time.Hour))
	month := fmt.Sprintf("/year-in-review/%04d-%02d", today.Year(), int(today.Month()))
	if n := notes(c); n["month_review_ready"] != 1 || n[month] != 1 {
		t.Fatalf("monthly %v", n)
	}
	if n := ownWorkerCount(t, s, `select count(*) from year_review_notifications where user_id = $1`, userID(t, s, addr)); n != 2 {
		t.Fatalf("markers %d", n)
	}
}

// The settings and sent-markers are in the data export and go with the
// account; the recap figures themselves are never stored.
func TestYearReviewExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "yrexport")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	c.Do(t, http.MethodPut, "/year-in-review/settings", map[string]any{"yearly_notification": true, "monthly_notification": true,
		"dashboard_pinned": true, "version": 0}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `insert into year_review_notifications (user_id, period_key) values ($1, '2025')`, uid)
	// Another person cannot read them (RLS: nothing, so the API never exposes them).
	other, _ := s.Login(t, s.Register(t, "yrother"))
	if ov := other.Do(t, http.MethodGet, "/year-in-review", nil).Expect(t, http.StatusOK).Data(); ov["settings"].(map[string]any)["version"].(float64) != 0 {
		t.Fatalf("other sees settings %v", ov["settings"])
	}

	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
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
	if !strings.Contains(files["year_review_settings.json"], `"monthly_notification": true`) &&
		!strings.Contains(files["year_review_settings.json"], `"monthly_notification":true`) {
		t.Fatalf("export settings %.300q", files["year_review_settings.json"])
	}
	if !strings.Contains(files["year_review_notifications.json"], "2025") {
		t.Fatalf("export markers %.300q", files["year_review_notifications.json"])
	}

	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"year_review_settings", "year_review_notifications"} {
		if n := ownWorkerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, uid); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}
