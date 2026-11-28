package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
	"montra/backend/internal/testutil/apitest"
)

// Reimbursement Claims review (docs/WAVE3_FEATURES.md §4, ADR-060): no
// double counting anywhere, every lifecycle refusal, races, every edit
// path of a claimed expense, and the pack's CSV and links.

// rcvMinor parses a report's plain money cell ("-12.50") into minor units.
func rcvMinor(t *testing.T, s string) int64 {
	t.Helper()
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	for len(frac) < 2 {
		frac += "0"
	}
	n, err := strconv.ParseInt(whole+frac[:2], 10, 64)
	if err != nil {
		t.Fatalf("money cell %q: %v", s, err)
	}
	if neg {
		n = -n
	}
	return n
}

func rcvFmt(minor int64) string {
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	return fmt.Sprintf("%s%d.%02d", sign, minor/100, minor%100)
}

type rcvDoc struct {
	Sections []struct {
		Title   string `json:"title"`
		Columns []struct {
			Title string `json:"title"`
		} `json:"columns"`
		Rows [][]string `json:"rows"`
	} `json:"sections"`
}

// column sums (per the row's Currency column, or keyed by the first cell)
// one column of a report section.
func (d rcvDoc) column(t *testing.T, section, col, key string) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	found := false
	for _, s := range d.Sections {
		if s.Title != section {
			continue
		}
		found = true
		vi, ki := -1, -1
		for i, c := range s.Columns {
			if c.Title == col {
				vi = i
			}
			if c.Title == key {
				ki = i
			}
		}
		if vi < 0 || ki < 0 {
			t.Fatalf("section %q has no %q/%q column", section, col, key)
		}
		for _, r := range s.Rows {
			out[r[ki]] += rcvMinor(t, r[vi])
		}
	}
	if !found {
		t.Fatalf("report has no %q section", section)
	}
	return out
}

// rcvDo sends a request, waiting for the per-person rate limits the
// scenario's many requests share rather than failing on them.
func rcvDo(t *testing.T, c *apitest.Client, method, path string, body map[string]any) *apitest.Response {
	t.Helper()
	var r *apitest.Response
	for i := 0; i < 60; i++ {
		if r = c.Do(t, method, path, body); r.Status != http.StatusTooManyRequests {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	return r
}

func rcvReport(t *testing.T, s *apitest.Server, c *apitest.Client, typ, format string, filters map[string]any) []byte {
	t.Helper()
	r := rcvDo(t, c, http.MethodPost, "/reports", map[string]any{"report_type": typ, "format": format, "filters": filters}).Expect(t, http.StatusAccepted)
	s.RunJobs(t)
	rep := rcvDo(t, c, http.MethodGet, "/reports/"+r.Data()["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if rep["status"] != "completed" {
		t.Fatalf("%s report = %v", typ, rep)
	}
	// The download link shares the default read budget with the many
	// analytics reads in these tests, so ask for it through rcvDo (which waits
	// on 429) rather than the shared download helper.
	acc := rcvDo(t, c, http.MethodGet, "/reports/"+rep["id"].(string)+"/download", nil).Expect(t, http.StatusOK).Data()
	resp, err := http.Get(strings.Replace(acc["url"].(string), s.Cfg.HTTP.PublicBaseURL, s.URL, 1))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download %d: %s", resp.StatusCode, b)
	}
	return b
}

// rcvSQLSpending sums finance.SQLNetSpending (the expression budgets,
// insights, My Price Book, the cash leak report and label spending use)
// over the user's posted transactions dated in [from, to].
func rcvSQLSpending(t *testing.T, s *apitest.Server, uid, from, to string) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	ctx := context.Background()
	err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select t.currency, coalesce(sum(`+finance.SQLNetSpending("t")+`), 0)::bigint from transactions t
			where t.user_id = $1 and t.deleted_at is null and t.status = 'posted' and t.local_date between $2::date and $3::date group by 1`, uid, from, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var cur string
			var v int64
			if err := rows.Scan(&cur, &v); err != nil {
				return err
			}
			out[cur] = v
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// xlsxText is every XML part of an XLSX file, for value checks.
func xlsxText(t *testing.T, raw []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		b.Write(data)
	}
	return b.String()
}

func rcvSetNet(t *testing.T, c *apitest.Client, on bool) {
	t.Helper()
	st := rcvDo(t, c, http.MethodGet, "/claims/settings", nil).Expect(t, http.StatusOK).Data()
	rcvDo(t, c, http.MethodPatch, "/claims/settings", map[string]any{"version": st["version"], "net_of_reimbursements": on}).Expect(t, http.StatusOK)
}

// A realistic scenario checked everywhere, in both views: several claims,
// partial payments, a rejected item written off and one returned, a USD
// expense with a disclosed rate, an income linked with an "other income"
// extra, an ordinary refund and personal spending. Dashboard, Analytics
// (cash flow, categories, payment methods), Reports (cash flow, expense,
// monthly summary, category and budget; JSON, CSV, XLSX and PDF), budgets,
// the shared spending SQL (insights and the rest) and the rollups agree,
// and toggling the setting moves every default view together.
func TestReimbursementClaimsReviewNoDoubleCounting(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "claimreview"))
	uid := c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()["account"].(map[string]any)["id"].(string)
	today := istToday(t).Format(day)

	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "USD card", "account_type": "bank", "currency": "USD", "opening_balance": "1000"})["id"].(string)
	travel, food, work, groceries := rcCategory(t, c, "travel"), rcCategory(t, c, "food_dining"), rcCategory(t, c, "work_expenses"), rcCategory(t, c, "groceries")

	// Budgets this month: refunds restore (the default), refunds do not
	// restore, and a Travel category budget.
	budget := func(body map[string]any) string {
		body["period"], body["currency"], body["alert_forecast"] = "monthly", "INR", false
		return c.Do(t, http.MethodPost, "/budgets", body).Expect(t, http.StatusCreated).Data()["id"].(string)
	}
	bRestore := budget(map[string]any{"name": "Everything", "budget_type": "total", "limit": "100000"})
	bNoRestore := budget(map[string]any{"name": "Everything gross", "budget_type": "total", "limit": "100000", "refunds_restore": false})
	bTravel := budget(map[string]any{"name": "Travel", "budget_type": "category", "limit": "10000",
		"allocations": []any{map[string]any{"category_id": travel, "limit": "10000"}}})

	e1 := rcExpense(t, c, bank, "4000", today, travel, "Flight to client")
	e2 := rcExpense(t, c, bank, "2500", today, food, "Client dinner")
	e3 := rcExpense(t, c, usd, "50", today, travel, "Taxi abroad")
	e4 := rcExpense(t, c, bank, "1000", today, work, "Conference ticket")
	e5 := rcExpense(t, c, bank, "600", today, food, "Team lunch")
	e6 := rcExpense(t, c, bank, "300", today, travel, "Courier")
	g := rcExpense(t, c, bank, "700", today, groceries, "Personal groceries")
	c.Do(t, http.MethodPost, "/transactions/"+g+"/refunds", map[string]any{"amount": "200"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	createTx(t, c, map[string]any{"type": "income", "account_id": bank, "amount": "50000", "local_date": today, "description": "Salary"})
	acme := createTx(t, c, map[string]any{"type": "income", "account_id": bank, "amount": "5662.75", "local_date": today, "description": "ACME"})["id"].(string)

	// Claim A (Acme, INR): partial approval, a rejected item written off,
	// one returned to not claimed, a USD item at a disclosed rate.
	a := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Client visit", "payer_name": "Acme Corp", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": e1}, map[string]any{"transaction_id": e2}, map[string]any{"transaction_id": e3, "fx_rate": "83.255"},
			map[string]any{"transaction_id": e4}, map[string]any{"transaction_id": e5}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	aid := a["id"].(string)
	item := map[string]string{}
	for _, x := range a["items"].([]any) {
		it := x.(map[string]any)
		item[it["transaction_id"].(string)] = it["id"].(string)
	}
	rcPost(t, c, aid, "submit", nil, http.StatusOK)
	ap := rcPost(t, c, aid, "approve", map[string]any{"items": []any{
		map[string]any{"item_id": item[e2], "decision": "approved", "approved_amount": "2000"},
		map[string]any{"item_id": item[e4], "decision": "rejected", "rejected_to": "written_off"},
		map[string]any{"item_id": item[e5], "decision": "rejected", "rejected_to": "not_claimed"}}}, http.StatusOK).Data()
	rcCheckOutstanding(t, ap)
	if tot := rcTotals(ap); tot["approved"] != 1016275 || tot["outstanding"] != 1016275 || tot["rejected"] != 160000 {
		t.Fatalf("claim A approved = %v", tot)
	}
	p1 := rcPost(t, c, aid, "payments", map[string]any{"account_id": bank, "amount": "5000"}, http.StatusCreated).Data()
	rcCheckOutstanding(t, p1)
	paid := rcPost(t, c, aid, "payments", map[string]any{"transaction_id": acme, "extra_as_other_income": true}, http.StatusCreated).Data()
	rcCheckOutstanding(t, paid)
	if tot := rcTotals(paid); paid["status"] != "paid" || tot["paid"] != 1016275 || tot["other_income"] != 50000 || tot["outstanding"] != 0 {
		t.Fatalf("claim A paid = %v %v", paid["status"], tot)
	}
	// Claim B (Client X): partly paid.
	b := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Courier", "payer_name": "Client X", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": e6}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	rcPost(t, c, b["id"].(string), "submit", nil, http.StatusOK)
	rcPost(t, c, b["id"].(string), "approve", nil, http.StatusOK)
	pb := rcPost(t, c, b["id"].(string), "payments", map[string]any{"account_id": bank, "amount": "100"}, http.StatusCreated).Data()
	rcCheckOutstanding(t, pb)
	if tot := rcTotals(pb); pb["status"] != "approved" || tot["outstanding"] != 20000 {
		t.Fatalf("claim B = %v %v", pb["status"], tot)
	}
	// The returned item is unclaimed again; the written-off one is not.
	if st := c.Do(t, http.MethodGet, "/transactions/"+e5, nil).Data()["reimbursable"].(map[string]any)["status"]; st != "unclaimed" {
		t.Fatalf("returned item = %v", st)
	}

	// Expected, per currency (minor units). Gross INR spending 9100.00,
	// refunds 200.00, paid back through claims 4000 + 2000 + 100 = 6100.00;
	// USD 50.00 spent and paid back in full. Income: salary plus only the
	// 500.00 marked as other income.
	type want struct{ net, claims, income int64 }
	views := map[string]map[string]want{
		"net":   {"INR": {280000, 610000, 5050000}, "USD": {0, 5000, 0}},
		"gross": {"INR": {890000, 610000, 5050000}, "USD": {5000, 5000, 0}},
	}
	catWant := map[string]map[string]int64{
		"net":   {travel: 20000, food: 110000, work: 100000, groceries: 50000},
		"gross": {travel: 430000, food: 310000, work: 100000, groceries: 50000},
	}
	budgetWant := map[string]map[string]string{
		"net":   {bRestore: "2800.00", bNoRestore: "9100.00", bTravel: "200.00"},
		"gross": {bRestore: "8900.00", bNoRestore: "9100.00", bTravel: "4300.00"},
	}
	q := "?from=" + today + "&to=" + today
	filters := map[string]any{"from": today, "to": today}

	check := func(view, param string, formats bool) {
		t.Helper()
		w := views[view]
		qq := q + param
		// Analytics cash flow and the dashboard.
		for _, path := range []string{"/analytics/cash-flow" + qq, "/dashboard/summary" + qq} {
			d := rcvDo(t, c, http.MethodGet, path, nil).Expect(t, http.StatusOK).Data()
			list, _ := d["totals"].([]any)
			if list == nil {
				list = d["cash_flow"].([]any)
			}
			got := rcFlow(list)
			if d["reimbursement_view"] != view {
				t.Fatalf("%s: view %v, want %s", path, d["reimbursement_view"], view)
			}
			for cur, x := range w {
				g := got[cur]
				if g[0] != x.net || g[3] != x.claims || g[2] != x.income {
					t.Fatalf("%s %s: net/refunds/income/claims %v, want %+v", path, cur, g, x)
				}
				if gross := views["gross"][cur].net; view == "net" && g[0] != gross-x.claims {
					t.Fatalf("%s %s: net %d ≠ gross %d − reimbursed %d", path, cur, g[0], gross, x.claims)
				}
			}
		}
		// Categories and payment methods add up to the same net spending.
		cats, perCur := map[string]int64{}, map[string]int64{}
		for _, x := range rcvDo(t, c, http.MethodGet, "/analytics/categories"+qq, nil).Expect(t, http.StatusOK).Data()["categories"].([]any) {
			m := x.(map[string]any)
			perCur[m["currency"].(string)] += rcMinor(m["amount"])
			if m["currency"] == "INR" && m["category_id"] != nil {
				cats[m["category_id"].(string)] += rcMinor(m["amount"])
			}
		}
		for id, v := range catWant[view] {
			if cats[id] != v {
				t.Fatalf("%s category %s = %d, want %d", view, id, cats[id], v)
			}
		}
		pm := map[string]int64{}
		for _, x := range rcvDo(t, c, http.MethodGet, "/analytics/payment-methods"+qq, nil).Expect(t, http.StatusOK).Data()["payment_methods"].([]any) {
			m := x.(map[string]any)
			pm[m["currency"].(string)] += rcMinor(m["net_expense"])
		}
		for cur, x := range w {
			if perCur[cur] != x.net || pm[cur] != x.net {
				t.Fatalf("%s %s: categories %d, payment methods %d, want %d", view, cur, perCur[cur], pm[cur], x.net)
			}
		}
		// Reports, from the same figures, in every format.
		f := map[string]any{}
		for k, v := range filters {
			f[k] = v
		}
		if param != "" {
			f["reimbursements"] = view
		}
		types := []string{"cash_flow"}
		if formats {
			types = append(types, "expense", "monthly_summary")
		}
		for _, typ := range types {
			var doc rcvDoc
			if err := json.Unmarshal(rcvReport(t, s, c, typ, "json", f), &doc); err != nil {
				t.Fatal(err)
			}
			got := doc.column(t, "Totals", "Net expense", "Currency")
			for cur, x := range w {
				if got[cur] != x.net {
					t.Fatalf("%s report %s %s: %d, want %d", typ, view, cur, got[cur], x.net)
				}
			}
		}
		if !formats {
			return
		}
		var cdoc rcvDoc
		if err := json.Unmarshal(rcvReport(t, s, c, "category", "json", f), &cdoc); err != nil {
			t.Fatal(err)
		}
		if got := cdoc.column(t, "Spending by category", "Net expense", "Currency"); got["INR"] != w["INR"].net {
			t.Fatalf("category report %s = %v", view, got)
		}
		inr := rcvFmt(w["INR"].net)
		if csv := string(rcvReport(t, s, c, "cash_flow", "csv", f)); !strings.Contains(csv, inr) {
			t.Fatalf("cash flow CSV %s misses %s:\n%s", view, inr, csv)
		}
		if xlsx := rcvReport(t, s, c, "cash_flow", "xlsx", f); !strings.Contains(xlsxText(t, xlsx), inr) {
			t.Fatalf("cash flow XLSX %s misses %s", view, inr)
		}
		if pdf := pdfText(t, rcvReport(t, s, c, "cash_flow", "pdf", f)); !strings.Contains(pdf, inr) {
			t.Fatalf("cash flow PDF %s misses %s:\n%s", view, inr, pdf)
		}
	}
	check("net", "&reimbursements=net", true)
	check("gross", "&reimbursements=gross", true)

	// Defaults follow the setting everywhere: Analytics, Dashboard, Reports,
	// budgets and the shared spending SQL (insights and the rest).
	defaults := func(view string) {
		t.Helper()
		check(view, "", false)
		s.RunJobs(t)
		for id, w := range budgetWant[view] {
			if got := money(rcvDo(t, c, http.MethodGet, "/budgets/"+id, nil).Expect(t, http.StatusOK).Data()["progress"].(map[string]any), "spent"); got != w {
				t.Fatalf("%s budget %s spent %s, want %s", view, id, got, w)
			}
		}
		var bdoc rcvDoc
		if err := json.Unmarshal(rcvReport(t, s, c, "budget", "json", map[string]any{}), &bdoc); err != nil {
			t.Fatal(err)
		}
		spent := bdoc.column(t, "Budgets", "Spent", "Budget")
		if spent["Everything"] != rcvMinor(t, budgetWant[view][bRestore]) || spent["Travel"] != rcvMinor(t, budgetWant[view][bTravel]) {
			t.Fatalf("%s budget report = %v", view, spent)
		}
		sql := rcvSQLSpending(t, s, uid, today, today)
		for cur, w := range views[view] {
			if sql[cur] != w.net {
				t.Fatalf("%s shared spending SQL %s = %d, want %d", view, cur, sql[cur], w.net)
			}
		}
	}
	defaults("net")
	rcvSetNet(t, c, false)
	defaults("gross")
	rcvSetNet(t, c, true)

	// The rollups serve both views exactly. The checks above spend this
	// person's read budget (the default rate limit), so wait for it to refill
	// the way a client would, honouring Retry-After, rather than relaxing the
	// limit for tests.
	rcvAwaitReadBudget(t, c)
	if err := s.WorkerSvcs.Analytics.RollupUser(context.Background(), uuid.MustParse(uid)); err != nil {
		t.Fatal(err)
	}
	long := "?from=" + istToday(t).AddDate(0, 0, -100).Format(day) + "&to=" + today
	r10RollupMatchesLive(t, s, c, uid, []string{"/analytics/cash-flow" + long + "&reimbursements=net", "/analytics/cash-flow" + long + "&reimbursements=gross",
		"/analytics/expenses" + long + "&reimbursements=net", "/analytics/expenses" + long + "&reimbursements=gross"})
}

// Every status change a claim cannot make answers its code; two claims
// racing for one expense, or two payments on one version, never both win;
// the timeline keeps the order things happened in.
func TestReimbursementClaimsReviewTransitionsAndRaces(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "claimrace"))
	today := istToday(t).Format(day)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	exp := func(amount string) string { return rcExpense(t, c, bank, amount, today, "", "Work "+amount) }
	draft := func(title string, ids ...string) map[string]any {
		items := []any{}
		for _, id := range ids {
			items = append(items, map[string]any{"transaction_id": id})
		}
		return c.Do(t, http.MethodPost, "/claims", map[string]any{"title": title, "payer_name": "Acme", "currency": "INR", "items": items},
			"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	}
	code := func(r *apitest.Response, detail string) {
		t.Helper()
		ttExpectCode(t, r, http.StatusUnprocessableEntity, detail)
	}
	post := func(id, action string, body map[string]any) *apitest.Response {
		t.Helper()
		return rcPost(t, c, id, action, body, http.StatusUnprocessableEntity)
	}

	// Writes are rate-limited per person: each part below starts with a
	// new person.
	people := 0
	fresh := func() {
		people++
		c, _ = s.Login(t, s.Register(t, fmt.Sprintf("claimrace%d", people)))
		bank = createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	}

	empty := draft("Empty")["id"].(string)
	code(post(empty, "submit", nil), "claim_empty")
	code(c.Do(t, http.MethodPost, "/claims/"+empty+"/packs", map[string]any{"parts": []string{}}, "Idempotency-Key", key()), "claim_empty")

	d := draft("Lifecycle", exp("1000"))
	id := d["id"].(string)
	itemID := d["items"].([]any)[0].(map[string]any)["id"].(string)
	code(post(id, "approve", nil), "claim_status_invalid")
	code(post(id, "close", nil), "claim_status_invalid")
	code(post(id, "payments", map[string]any{"account_id": bank, "amount": "10"}), "claim_not_approved")
	rcPost(t, c, id, "submit", nil, http.StatusOK)
	code(post(id, "submit", nil), "claim_status_invalid")
	code(post(id, "close", nil), "claim_status_invalid")
	code(post(id, "items", map[string]any{"items": []any{map[string]any{"transaction_id": exp("5")}}}), "claim_not_draft")
	code(c.Do(t, http.MethodDelete, fmt.Sprintf("/claims/%s/items/%s?version=%v", id, itemID, rcGet(t, c, id)["version"]), nil), "claim_not_draft")
	code(c.Do(t, http.MethodPatch, "/claims/"+id, map[string]any{"version": rcGet(t, c, id)["version"], "currency": "USD"}), "claim_has_items")
	rcPost(t, c, id, "approve", nil, http.StatusOK)
	code(post(id, "approve", nil), "claim_status_invalid")
	code(post(id, "close", nil), "claim_not_fully_paid")
	code(post(id, "payments", map[string]any{"account_id": bank, "amount": "1000.01"}), "claim_overpaid")
	p := rcPost(t, c, id, "payments", map[string]any{"account_id": bank, "amount": "400"}, http.StatusCreated).Data()
	code(post(id, "cancel", nil), "claim_has_payments")
	full := rcPost(t, c, id, "payments", map[string]any{"account_id": bank, "amount": "600"}, http.StatusCreated).Data()
	if full["status"] != "paid" {
		t.Fatalf("status = %v", full["status"])
	}
	code(post(id, "payments", map[string]any{"account_id": bank, "amount": "1"}), "claim_overpaid") // nothing owed
	code(post(id, "cancel", nil), "claim_status_invalid")
	closed := rcPost(t, c, id, "close", nil, http.StatusOK).Data()
	payID := p["payments"].([]any)[0].(map[string]any)["id"].(string)
	code(c.Do(t, http.MethodDelete, fmt.Sprintf("/claims/%s/payments/%s?version=%v", id, payID, closed["version"]), nil), "claim_payment_locked")
	code(post(id, "cancel", nil), "claim_status_invalid")
	code(post(id, "submit", nil), "claim_status_invalid")
	c.Do(t, http.MethodPatch, "/claims/"+id, map[string]any{"version": closed["version"], "notes": "Filed"}).Expect(t, http.StatusOK)

	// Closed short: the rest is written off, nothing stays outstanding.
	fresh()
	w := draft("Short", exp("800"))
	rcPost(t, c, w["id"].(string), "submit", nil, http.StatusOK)
	rcPost(t, c, w["id"].(string), "approve", nil, http.StatusOK)
	rcPost(t, c, w["id"].(string), "payments", map[string]any{"account_id": bank, "amount": "300"}, http.StatusCreated)
	short := rcPost(t, c, w["id"].(string), "close", map[string]any{"write_off_rest": true}, http.StatusOK).Data()
	if tot := rcTotals(short); short["status"] != "closed" || tot["written_off"] != 50000 || tot["outstanding"] != 0 || tot["paid"] != 30000 {
		t.Fatalf("closed short = %v %v", short["status"], tot)
	}
	// Cancelled: no edits, no transitions; its expense is free again.
	fresh()
	cx := exp("250")
	cc := draft("Cancelled", cx)
	cancelled := rcPost(t, c, cc["id"].(string), "cancel", nil, http.StatusOK).Data()
	code(c.Do(t, http.MethodPatch, "/claims/"+cc["id"].(string), map[string]any{"version": cancelled["version"], "title": "x"}), "claim_status_invalid")
	code(post(cc["id"].(string), "submit", nil), "claim_status_invalid")
	draft("Takes the freed expense", cx)

	fresh()
	// Nothing approved: approved then closed, in that order on the timeline.
	z := draft("Rejected", exp("90"))
	zi := z["items"].([]any)[0].(map[string]any)["id"].(string)
	rcPost(t, c, z["id"].(string), "submit", nil, http.StatusOK)
	zc := rcPost(t, c, z["id"].(string), "approve", map[string]any{"items": []any{map[string]any{"item_id": zi, "decision": "rejected"}}}, http.StatusOK).Data()
	kinds := []string{}
	for _, x := range zc["timeline"].([]any) {
		kinds = append(kinds, x.(map[string]any)["kind"].(string))
	}
	if strings.Join(kinds, ",") != "created,item_added,submitted,approved,closed" || zc["status"] != "closed" {
		t.Fatalf("timeline = %v (%v)", kinds, zc["status"])
	}

	// Two drafts race for one expense: exactly one wins.
	fresh()
	for round := 0; round < 3; round++ {
		x := exp(fmt.Sprintf("7%d", round))
		r1, r2 := draft("Race A"), draft("Race B")
		var wg sync.WaitGroup
		res := make([]*apitest.Response, 2)
		for i, r := range []map[string]any{r1, r2} {
			wg.Add(1)
			go func(i int, r map[string]any) {
				defer wg.Done()
				res[i] = c.Do(t, http.MethodPost, "/claims/"+r["id"].(string)+"/items", map[string]any{"version": r["version"],
					"items": []any{map[string]any{"transaction_id": x}}})
			}(i, r)
		}
		wg.Wait()
		ok, lost := 0, 0
		for _, r := range res {
			switch r.Status {
			case http.StatusOK:
				ok++
			case http.StatusUnprocessableEntity:
				if _, dd := ttCode(r); dd == "expense_in_claim" {
					lost++
				}
			}
		}
		if ok != 1 || lost != 1 {
			t.Fatalf("race %d: %d won, %d refused expense_in_claim: %s / %s", round, ok, lost, res[0].Raw, res[1].Raw)
		}
	}

	// Two payments on the same version: one is recorded, the other is stale.
	fresh()
	pc := draft("Pay race", exp("500"))
	rcPost(t, c, pc["id"].(string), "submit", nil, http.StatusOK)
	ver := rcPost(t, c, pc["id"].(string), "approve", nil, http.StatusOK).Data()["version"]
	var wg sync.WaitGroup
	res := make([]*apitest.Response, 2)
	for i := range res {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res[i] = c.Do(t, http.MethodPost, "/claims/"+pc["id"].(string)+"/payments", map[string]any{"version": ver, "account_id": bank, "amount": "300"},
				"Idempotency-Key", key())
		}(i)
	}
	wg.Wait()
	if got := []int{res[0].Status, res[1].Status}; got[0]+got[1] != http.StatusCreated+http.StatusConflict || (got[0] != http.StatusCreated && got[1] != http.StatusCreated) {
		t.Fatalf("payment race: %d %s / %d %s", res[0].Status, res[0].Raw, res[1].Status, res[1].Raw)
	}
	if tot := rcTotals(rcGet(t, c, pc["id"].(string))); tot["paid"] != 30000 || tot["outstanding"] != 20000 {
		t.Fatalf("after the race = %v", tot)
	}
}

// Every way to change a claimed expense or a claim payment: amount edits
// (a posted transaction never moves back to pending or draft), void, bulk delete, refunds and transfer conversion answer
// 422 claim_linked (atomically); a group proposal is not confirmed for it;
// category, account and notes edits (by hand, in bulk or by a rule) are
// allowed and the net view follows the expense's new category.
func TestReimbursementClaimsReviewEditPaths(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "claimedits"))
	uid := c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()["account"].(map[string]any)["id"].(string)
	today := istToday(t).Format(day)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	bank2 := createAccount(t, c, map[string]any{"name": "Bank 2", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	travel, food := rcCategory(t, c, "travel"), rcCategory(t, c, "food_dining")
	cx := rcExpense(t, c, bank, "1234", today, travel, "Claimed taxi")
	plain := rcExpense(t, c, bank, "99", today, "", "Plain")
	cl := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Edits", "payer_name": "Acme", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": cx}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	id := cl["id"].(string)
	linked := func(r *apitest.Response) {
		t.Helper()
		ttExpectCode(t, r, http.StatusUnprocessableEntity, "claim_linked")
	}
	ver := func(txID string) any {
		return c.Do(t, http.MethodGet, "/transactions/"+txID, nil).Expect(t, http.StatusOK).Data()["version"]
	}

	linked(c.Do(t, http.MethodPatch, "/transactions/"+cx, map[string]any{"version": ver(cx), "amount": "1000"}))
	linked(c.Do(t, http.MethodPost, "/transactions/bulk-delete", map[string]any{"transaction_ids": []string{plain, cx}, "confirm": true}))
	if st := c.Do(t, http.MethodGet, "/transactions/"+plain, nil).Expect(t, http.StatusOK).Data()["status"]; st != "posted" {
		t.Fatalf("a refused bulk delete voided another transaction: %v", st)
	}
	linked(c.Do(t, http.MethodPost, "/transactions/"+cx+"/refunds", map[string]any{"amount": "1"}, "Idempotency-Key", key()))
	// Converting the claimed expense into a transfer leg.
	inc := createTx(t, c, map[string]any{"type": "income", "account_id": bank2, "amount": "1234", "local_date": today, "description": "Move"})
	exp := c.Do(t, http.MethodGet, "/transactions/"+cx, nil).Data()
	linked(c.Do(t, http.MethodPost, "/transactions/transfers/convert", convBody(exp, inc), "Idempotency-Key", key()))
	// A rule's group proposal for a claimed expense is not confirmed.
	gid := c.Do(t, http.MethodPost, "/groups", map[string]any{"name": "Flatmates", "group_type": "roommates", "base_currency": "INR"}).
		Expect(t, http.StatusCreated).Data()["id"].(string)
	var sid string
	if err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `insert into automation_suggestions (user_id, transaction_id, group_id) values ($1,$2,$3) returning id`,
			uid, cx, gid).Scan(&sid)
	}); err != nil {
		t.Fatal(err)
	}
	linked(c.Do(t, http.MethodPost, "/automation/suggestions/"+sid+"/confirm", map[string]any{"version": 1}))

	// Allowed: category and account in bulk, notes by hand.
	c.Do(t, http.MethodPost, "/transactions/bulk-update", map[string]any{"transaction_ids": []string{cx}, "category_id": food, "account_id": bank2}).
		Expect(t, http.StatusOK)
	c.Do(t, http.MethodPatch, "/transactions/"+cx, map[string]any{"version": ver(cx), "notes": "Receipt in email"}).Expect(t, http.StatusOK)
	it := rcGet(t, c, id)["items"].([]any)[0].(map[string]any)
	if it["category"].(map[string]any)["id"] != food {
		t.Fatalf("claim item category = %v", it["category"])
	}
	// Paid back in full: the net view takes it out of its new category.
	rcPost(t, c, id, "submit", nil, http.StatusOK)
	rcPost(t, c, id, "approve", nil, http.StatusOK)
	rcPost(t, c, id, "payments", map[string]any{"account_id": bank, "amount": "1234"}, http.StatusCreated)
	for _, x := range c.Do(t, http.MethodGet, "/analytics/categories?from="+today+"&to="+today+"&reimbursements=net", nil).Expect(t, http.StatusOK).Data()["categories"].([]any) {
		if m := x.(map[string]any); m["category_id"] == food || m["category_id"] == travel {
			t.Fatalf("a reimbursed expense still counts in the net view: %v", m)
		}
	}
	// The payment Montra recorded keeps its money facts too.
	pay := rcGet(t, c, id)["payments"].([]any)[0].(map[string]any)["transaction_id"].(string)
	linked(c.Do(t, http.MethodPatch, "/transactions/"+pay, map[string]any{"version": ver(pay), "amount": "1"}))
	linked(c.Do(t, http.MethodDelete, "/transactions/"+pay, nil))
	// A direct write the API never makes is still refused by the trigger.
	err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `update transactions set type = 'income' where id = $1`, cx)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "transactions_claim_link") && !strings.Contains(err.Error(), "reimbursement claim") {
		t.Fatalf("the guard trigger let a claimed expense change type: %v", err)
	}
}

// The pack CSV neutralizes spreadsheet formulas, its download link is
// short-lived and signed, and a pack past its expiry answers 410.
func TestReimbursementClaimsReviewPackSafety(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "claimpack"))
	today := istToday(t).Format(day)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	e := rcExpense(t, c, bank, "120", today, "", `=HYPERLINK("https://example.invalid","x")`)
	cl := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "@SUM(A1)", "payer_name": "+Acme", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": e}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	id := cl["id"].(string)
	p := c.Do(t, http.MethodPost, "/claims/"+id+"/packs", map[string]any{"parts": []string{"csv", "descriptions"}}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()
	path := "/claims/" + id + "/packs/" + p["id"].(string) + "/access"
	acc := c.Do(t, http.MethodPost, path, map[string]any{"file": "csv"}).Expect(t, http.StatusOK).Data()
	exp, err := time.Parse(time.RFC3339, acc["expires_at"].(string))
	if err != nil || time.Until(exp) > s.Cfg.Storage.SignedURLTTL+time.Minute {
		t.Fatalf("link expires at %v (ttl %v): %v", acc["expires_at"], s.Cfg.Storage.SignedURLTTL, err)
	}
	csv := string(ownDownload(t, s, acc["url"].(string)))
	for _, bad := range []string{"\n=HYPERLINK", ",=HYPERLINK", "\"=HYPERLINK", ",@SUM", ",+Acme"} {
		if strings.Contains(csv, bad) {
			t.Fatalf("CSV keeps a live formula %q:\n%s", bad, csv)
		}
	}
	if !strings.Contains(csv, "'=HYPERLINK") {
		t.Fatalf("CSV misses the neutralized description:\n%s", csv)
	}
	// A tampered signature is refused.
	tampered := strings.Replace(strings.Replace(acc["url"].(string), s.Cfg.HTTP.PublicBaseURL, s.URL, 1), "sig=", "sig=0", 1)
	resp, err := http.Get(tampered)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatal("a tampered link downloaded the pack")
	}
	// Past the pack's expiry: 410, no new link.
	s.Svcs.Claims.Now = func() time.Time { return time.Now().Add(s.Cfg.Product.Retention.ExportFiles + time.Hour) }
	defer func() { s.Svcs.Claims.Now = nil }()
	if r := c.Do(t, http.MethodPost, path, map[string]any{"file": "pdf"}); r.Status != http.StatusGone {
		t.Fatalf("expired pack access = %d %s", r.Status, r.Raw)
	}
	if pk := rcGet(t, c, id)["packs"].([]any)[0].(map[string]any); pk["expired"] != true {
		t.Fatalf("pack = %v", pk)
	}
}

// rcvAwaitReadBudget waits until the person may read again (the default rate
// limit refills over a few seconds), honouring each 429's Retry-After.
func rcvAwaitReadBudget(t *testing.T, c *apitest.Client) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		r := c.Do(t, http.MethodGet, "/claims/settings", nil)
		if r.Status != http.StatusTooManyRequests {
			// The default policy refills a token every 100 ms; give the next
			// checks (which use the shared helpers without retries) headroom.
			time.Sleep(3 * time.Second)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("read budget did not refill in 30s: %s", r.Raw)
		}
		wait, err := strconv.Atoi(r.Headers.Get("Retry-After"))
		if err != nil || wait < 1 {
			wait = 1
		}
		time.Sleep(time.Duration(wait) * time.Second)
	}
}
