package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// cashToday is a date relative to today in the test users' time zone.
func cashDay(n int) string {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	return time.Now().In(loc).AddDate(0, 0, -n).Format(day)
}

func cashLines(pairs ...any) []map[string]any {
	var out []map[string]any
	for i := 0; i+2 < len(pairs)+1; i += 3 {
		out = append(out, map[string]any{"kind": pairs[i], "value": pairs[i+1], "quantity": pairs[i+2]})
	}
	return out
}

func cashCount(t *testing.T, c *apitest.Client, acct string, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+acct+"/counts", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func cashBoard(t *testing.T, c *apitest.Client, acct string) map[string]any {
	t.Helper()
	b := c.Do(t, http.MethodGet, "/cash-drawer/accounts/"+acct+"/envelopes", nil).Expect(t, http.StatusOK).Data()
	cashAssertSplit(t, b)
	return b
}

// cashAssertSplit checks the envelope invariant: every envelope plus
// Unassigned equals the account balance exactly (minor units).
func cashAssertSplit(t *testing.T, b map[string]any) {
	t.Helper()
	sum := minor(b["unassigned"])
	for _, e := range b["envelopes"].([]any) {
		sum += minor(e.(map[string]any)["balance"])
	}
	if sum != minor(b["balance"]) {
		t.Fatalf("envelopes + unassigned = %d, balance = %d: %v", sum, minor(b["balance"]), b)
	}
}

func minor(m any) int64 { return int64(m.(map[string]any)["amount_minor"].(float64)) }

func cashEnvelope(b map[string]any, name string) map[string]any {
	for _, e := range b["envelopes"].([]any) {
		if e.(map[string]any)["name"] == name {
			return e.(map[string]any)
		}
	}
	return nil
}

func cashCategory(t *testing.T, c *apitest.Client, systemKey string) string {
	t.Helper()
	for _, x := range c.Do(t, http.MethodGet, "/categories", nil).Expect(t, http.StatusOK).List() {
		if m := x.(map[string]any); m["system_key"] == systemKey {
			return m["id"].(string)
		}
	}
	t.Fatalf("no %s category", systemKey)
	return ""
}

func cashTotals(t *testing.T, c *apitest.Client, from, to string) map[string]any {
	t.Helper()
	cf := c.Do(t, http.MethodGet, "/analytics/cash-flow?from="+from+"&to="+to+"&currency=INR", nil).Expect(t, http.StatusOK).Data()
	return cf["totals"].([]any)[0].(map[string]any)
}

// A count's total is exactly the sum of value × quantity; the difference
// is resolved with forgotten expenses plus an unexplained adjustment, after
// which the balance equals the count. Unexplained cash is its own line in
// analytics (never in a category, never spending), equal in the live
// figures and the rollups, and in the cash-leak report. Retries are
// idempotent, stale versions are refused, back-dated entries flag the
// count, and "leave it" changes nothing.
func TestCashDrawerCountResolveAndUnexplainedAnalytics(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "cashcount")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	cash := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "1000",
		"opening_date": cashDay(80)})["id"].(string)
	food := cashCategory(t, c, "food_dining")
	transport := cashCategory(t, c, "transport")

	// Denominations: the INR defaults of the spec.
	den := c.Do(t, http.MethodGet, "/cash-denominations?currency=INR", nil).Expect(t, http.StatusOK).Data()
	var notes, coins []string
	for _, x := range den["denominations"].([]any) {
		d := x.(map[string]any)
		if d["kind"] == "note" {
			notes = append(notes, money(d, "value"))
		} else {
			coins = append(coins, money(d, "value"))
		}
	}
	if strings.Join(notes, ",") != "500.00,200.00,100.00,50.00,20.00,10.00" || strings.Join(coins, ",") != "20.00,10.00,5.00,2.00,1.00" {
		t.Fatalf("INR denominations: notes %v coins %v", notes, coins)
	}

	// Count ₹660: 1×500, 1×100, 2×20 (notes), 1×10 coin, 4×2, 2×1 → less than the ₹1000 tracked.
	body := map[string]any{"lines": cashLines("note", "500", 1, "note", "100", 1, "note", "20", 2, "coin", "10", 1, "coin", "2", 4,
		"coin", "1", 2, "note", "200", 0)}
	k := key()
	r := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/counts", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	count := r.Data()
	if money(count, "total") != "660.00" || money(count, "expected") != "1000.00" || money(count, "difference") != "-340.00" || count["status"] != "open" {
		t.Fatalf("count = %v", count)
	}
	var sum int64
	for _, l := range count["lines"].([]any) {
		lm := l.(map[string]any)
		if minor(lm["subtotal"]) != minor(lm["value"])*int64(lm["quantity"].(float64)) {
			t.Fatalf("line subtotal = %v", lm)
		}
		sum += minor(lm["subtotal"])
	}
	if sum != minor(count["total"]) || len(count["lines"].([]any)) != 6 { // the zero line is not stored
		t.Fatalf("total %v != sum of lines %d (%d lines)", count["total"], sum, len(count["lines"].([]any)))
	}
	// Idempotent: the same key replays, a different body with it conflicts.
	again := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/counts", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Data()["id"] != count["id"] || again.Headers.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay = %v", again.Data())
	}
	if got := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/counts", map[string]any{"lines": cashLines("note", "500", 2)},
		"Idempotency-Key", k).Expect(t, http.StatusConflict).ErrorCode(); got != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("reused key = %s", got)
	}
	// Bad lines are field errors.
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/counts", map[string]any{"lines": cashLines("note", "500", 1, "note", "500.00", 2)},
		"Idempotency-Key", key()).Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/counts", map[string]any{"lines": cashLines("coin", "0.005", 1)},
		"Idempotency-Key", key()).Expect(t, http.StatusUnprocessableEntity)

	id := count["id"].(string)
	resolve := func(b map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPost, "/cash-drawer/counts/"+id+"/resolve", b, "Idempotency-Key", key())
	}
	if got := resolve(map[string]any{"version": 7, "remainder": "leave"}).Expect(t, http.StatusConflict).ErrorCode(); got != "VERSION_CONFLICT" {
		t.Fatalf("stale version = %s", got)
	}
	// Forgotten: chai and snacks ₹120, an auto ₹200; the remaining ₹20 is unexplained.
	resolved := resolve(map[string]any{"version": count["version"], "remainder": "unexplained", "items": []map[string]any{
		{"type": "expense", "amount": "120", "category_id": food, "note": "Chai and snacks"},
		{"type": "expense", "amount": "200", "category_id": transport},
	}}).Expect(t, http.StatusOK).Data()
	if resolved["status"] != "resolved" || resolved["resolution"] != "forgotten_items_and_unexplained" || len(resolved["transactions"].([]any)) != 3 {
		t.Fatalf("resolved = %v", resolved)
	}
	if b := balance(t, c, cash); b != "660.00" {
		t.Fatalf("balance after resolution = %s, want the count", b)
	}
	var adjID string
	for _, x := range resolved["transactions"].([]any) {
		if xm := x.(map[string]any); xm["role"] == "unexplained" {
			adjID = xm["transaction_id"].(string)
			if xm["type"] != "adjustment" || money(xm, "amount") != "20.00" || xm["direction"] != "outflow" {
				t.Fatalf("unexplained = %v", xm)
			}
		}
	}
	adj := c.Do(t, http.MethodGet, "/transactions/"+adjID, nil).Expect(t, http.StatusOK).Data()
	// It names itself by code (clients translate it), with no stored English.
	if adj["type"] != "adjustment" || adj["description_code"] != "cash_count_unexplained" || adj["description"] != nil ||
		adj["notes"] != nil || adj["category_id"] != nil {
		t.Fatalf("adjustment = %v", adj)
	}
	if got := resolve(map[string]any{"version": resolved["version"], "remainder": "leave"}).Expect(t, http.StatusUnprocessableEntity); func() string {
		code, _ := convDetail(t, got)
		return code
	}() != "count_not_open" {
		t.Fatalf("second resolve = %s", got.Raw)
	}
	// The account audit trail has the adjustment with its reason.
	var audited int
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select count(*) from audit_events where entity_type = 'account' and entity_id = $1
		and action = 'balance_adjusted' and changes->>'reason' = 'cash_count_unexplained'`, cash).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audit events = %d (%v)", audited, err)
	}

	// Analytics: unexplained cash is its own line, not spending, not a category.
	from, to := cashDay(85), cashDay(0)
	tot := cashTotals(t, c, from, to)
	if money(tot, "unexplained_cash") != "20.00" || money(tot, "net_expense") != "320.00" {
		t.Fatalf("totals = %v", tot)
	}
	cats := c.Do(t, http.MethodGet, "/analytics/categories?from="+from+"&to="+to, nil).Expect(t, http.StatusOK).Data()
	var catSum int64
	for _, x := range cats["categories"].([]any) {
		catSum += minor(x.(map[string]any)["amount"])
	}
	if unx := cats["unexplained_cash"].([]any); catSum != 32000 || len(unx) != 1 || money(map[string]any{"v": unx[0]}, "v") != "20.00" {
		t.Fatalf("categories sum %d, unexplained %v", catSum, cats["unexplained_cash"])
	}
	// Rollups equal the live series, unexplained line included.
	s.RunJobs(t)
	if err := s.WorkerSvcs.Analytics.RollupUser(context.Background(), uid); err != nil {
		t.Fatal(err)
	}
	long := "/analytics/cash-flow?from=" + from + "&to=" + to
	_, series := r10Series(t, c, long)
	var seriesUnx int64
	for _, p := range series.([]any) {
		if u, ok := p.(map[string]any)["unexplained_cash"]; ok {
			seriesUnx += minor(u)
		}
	}
	if seriesUnx != 2000 {
		t.Fatalf("series unexplained = %d", seriesUnx)
	}
	r10RollupMatchesLive(t, s, c, uid.String(), []string{long, "/analytics/cash-flow?from=" + from + "&to=" + to + "&account_id=" + cash})

	// Cash leak: this month's unexplained and its share of cash spending (20 / (320 + 20)).
	leak := c.Do(t, http.MethodGet, "/cash-drawer/leak?months=3", nil).Expect(t, http.StatusOK).Data()
	accts := leak["accounts"].([]any)
	if len(accts) != 1 {
		t.Fatalf("leak accounts = %v", accts)
	}
	la := accts[0].(map[string]any)
	if money(la, "unexplained") != "20.00" || money(la, "cash_spending") != "320.00" || la["unexplained_share_bp"] != float64(588) ||
		len(la["months"].([]any)) != 3 {
		t.Fatalf("leak = %v", la)
	}

	// A count that matches; last counted shows on the account.
	m := cashCount(t, c, cash, map[string]any{"lines": cashLines("note", "500", 1, "note", "50", 3, "note", "10", 1)})
	if m["status"] != "matched" || money(m, "difference") != "0.00" {
		t.Fatalf("matched = %v", m)
	}
	acct := c.Do(t, http.MethodGet, "/accounts/"+cash, nil).Expect(t, http.StatusOK).Data()
	if acct["last_counted_at"] == nil {
		t.Fatalf("last_counted_at missing: %v", acct)
	}
	// A back-dated expense entered later flags the count.
	createTx(t, c, map[string]any{"type": "expense", "account_id": cash, "amount": "45", "local_date": cashDay(3)})
	got := c.Do(t, http.MethodGet, "/cash-drawer/counts/"+m["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if got["balance_changed_since"] != true || money(got, "changed_by") != "-45.00" {
		t.Fatalf("back-dated = %v", got)
	}
	// Leave it: the difference stays open and nothing changes.
	open := cashCount(t, c, cash, map[string]any{"lines": cashLines("note", "500", 1)})
	if money(open, "difference") != "-115.00" {
		t.Fatalf("open = %v", open)
	}
	left := c.Do(t, http.MethodPost, "/cash-drawer/counts/"+open["id"].(string)+"/resolve", map[string]any{"version": open["version"],
		"remainder": "leave"}, "Idempotency-Key", key()).Expect(t, http.StatusOK).Data()
	if left["status"] != "left" || money(left, "open_difference") != "-115.00" || balance(t, c, cash) != "615.00" {
		t.Fatalf("left = %v", left)
	}
	// More cash than tracked: a forgotten income explains part, the rest is unexplained (extra cash).
	more := cashCount(t, c, cash, map[string]any{"lines": cashLines("note", "500", 2)})
	done := c.Do(t, http.MethodPost, "/cash-drawer/counts/"+more["id"].(string)+"/resolve", map[string]any{"version": more["version"],
		"remainder": "unexplained", "items": []map[string]any{{"type": "income", "amount": "300", "note": "Refund from a friend"}}},
		"Idempotency-Key", key()).Expect(t, http.StatusOK).Data()
	if done["status"] != "resolved" || balance(t, c, cash) != "1000.00" {
		t.Fatalf("more cash = %v, balance %s", done, balance(t, c, cash))
	}
	if tot := cashTotals(t, c, from, to); money(tot, "unexplained_cash") != "-65.00" {
		t.Fatalf("net unexplained = %v", tot["unexplained_cash"])
	}
	// History, newest first, paged.
	page := c.Do(t, http.MethodGet, "/cash-drawer/accounts/"+cash+"/counts?limit=2", nil).Expect(t, http.StatusOK)
	if l := page.List(); len(l) != 2 || l[0].(map[string]any)["id"] != more["id"] {
		t.Fatalf("history = %v", l)
	}
	if meta := page.Body["meta"].(map[string]any); meta["has_more"] != true {
		t.Fatalf("meta = %v", meta)
	}
	// The database refuses a count whose total differs from its lines.
	if err := func() error {
		_, err := s.Env.Worker.Pool.Exec(context.Background(), `with c as (insert into cash_counts (user_id, account_id, currency, local_date, total_minor,
			expected_minor, difference_minor, status) values ($1,$2,'INR',current_date,100,100,0,'matched') returning id)
			insert into cash_count_lines (count_id, position, user_id, kind, value_minor, quantity, subtotal_minor)
			select id, 0, $1, 'note', 50, 1, 50 from c`, uid, cash)
		return err
	}(); err == nil || !strings.Contains(err.Error(), "23514") {
		t.Fatalf("mismatched total accepted: %v", err)
	}
}

// Envelopes always add up to the balance; a split that does not, or that
// was made from a stale balance, is refused. Moves are not transactions;
// expenses pick an envelope (category default, chosen, Unassigned), warn
// before going negative and can take the shortfall from another envelope.
// Envelopes can be counted one at a time, archived and reset monthly.
func TestCashDrawerEnvelopes(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "envelopes")
	c, _ := s.Login(t, addr)
	cash := createAccount(t, c, map[string]any{"name": "Home cash", "account_type": "cash", "currency": "INR", "opening_balance": "1000",
		"opening_date": cashDay(20)})["id"].(string)
	groceries := cashCategory(t, c, "groceries")
	newEnv := func(b map[string]any) map[string]any {
		return c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", b, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	}
	g := newEnv(map[string]any{"name": "Groceries", "color": "#2E7D32", "monthly_target": "500", "category_id": groceries})
	rent := newEnv(map[string]any{"name": "Rent", "color": "#1565C0"})
	if money(g, "balance") != "0.00" || money(g, "monthly_target") != "500.00" || g["category_id"] != groceries {
		t.Fatalf("envelope = %v", g)
	}
	if got := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", map[string]any{"name": " groceries ", "color": "#000000"},
		"Idempotency-Key", key()).Expect(t, http.StatusConflict); func() string { c, _ := convDetail(t, got); return c }() != "envelope_name_taken" {
		t.Fatalf("duplicate name: %s", got.Raw)
	}
	b := cashBoard(t, c, cash)
	if money(b, "unassigned") != "1000.00" {
		t.Fatalf("board = %v", b)
	}
	split := func(bal, gr, re, un string) *apitest.Response {
		return c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes/split", map[string]any{"balance": bal, "unassigned": un,
			"envelopes": []map[string]any{{"envelope_id": g["id"], "amount": gr}, {"envelope_id": rent["id"], "amount": re}}}, "Idempotency-Key", key())
	}
	// A mismatch is impossible to save.
	bad := split("1000", "400", "300", "299.99").Expect(t, http.StatusUnprocessableEntity)
	if code, p := convDetail(t, bad); code != "envelope_sum_mismatch" || p["total"] != "999.99" || p["balance"] != "1000.00" {
		t.Fatalf("mismatch = %s %v", code, p)
	}
	stale := split("900", "400", "300", "200").Expect(t, http.StatusConflict)
	if code, _ := convDetail(t, stale); code != "envelope_balance_changed" {
		t.Fatalf("stale = %s", stale.Raw)
	}
	split("1000", "-1", "301", "700").Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes/split", map[string]any{"balance": "1000", "unassigned": "600",
		"envelopes": []map[string]any{{"envelope_id": g["id"], "amount": "400"}}}, "Idempotency-Key", key()).Expect(t, http.StatusUnprocessableEntity)
	txBefore := len(c.Do(t, http.MethodGet, "/transactions?account_id="+cash, nil).Expect(t, http.StatusOK).List())
	b = split("1000", "400", "300", "300").Expect(t, http.StatusOK).Data()
	cashAssertSplit(t, b)
	if money(cashEnvelope(b, "Groceries"), "balance") != "400.00" || money(b, "unassigned") != "300.00" || money(b, "balance") != "1000.00" {
		t.Fatalf("after split = %v", b)
	}
	// Moves are not transactions.
	mv := func(from, to any, amount string) *apitest.Response {
		body := map[string]any{"amount": amount}
		if from != nil {
			body["from_envelope_id"] = from
		}
		if to != nil {
			body["to_envelope_id"] = to
		}
		return c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelope-moves", body, "Idempotency-Key", key())
	}
	b = mv(rent["id"], g["id"], "50").Expect(t, http.StatusCreated).Data()
	cashAssertSplit(t, b)
	if over := mv(rent["id"], nil, "251").Expect(t, http.StatusUnprocessableEntity); func() string { c, _ := convDetail(t, over); return c }() != "envelope_insufficient" {
		t.Fatalf("over-move: %s", over.Raw)
	}
	if n := len(c.Do(t, http.MethodGet, "/transactions?account_id="+cash, nil).Expect(t, http.StatusOK).List()); n != txBefore || balance(t, c, cash) != "1000.00" {
		t.Fatalf("moves created transactions (%d → %d)", txBefore, n)
	}

	// An expense in the linked category is paid from Groceries by default.
	createTx(t, c, map[string]any{"type": "expense", "account_id": cash, "amount": "80", "category_id": groceries})
	b = cashBoard(t, c, cash)
	if money(cashEnvelope(b, "Groceries"), "balance") != "370.00" || money(b, "unassigned") != "300.00" || money(b, "balance") != "920.00" {
		t.Fatalf("category default = %v", b)
	}
	// Rent holds 250: spending 600 from it warns, then takes the shortfall from Groceries.
	exp := func(body map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/expenses", body, "Idempotency-Key", key())
	}
	warn := exp(map[string]any{"amount": "600", "envelope": map[string]any{"mode": "envelope", "envelope_id": rent["id"]}}).
		Expect(t, http.StatusUnprocessableEntity)
	if code, p := convDetail(t, warn); code != "envelope_would_go_negative" || p["available"] != "250.00" || p["shortfall"] != "350.00" {
		t.Fatalf("warning = %s %v", code, p)
	}
	spent := exp(map[string]any{"amount": "600", "description": "Rent part", "envelope": map[string]any{"mode": "envelope", "envelope_id": rent["id"]},
		"cover": map[string]any{"mode": "envelope", "envelope_id": g["id"]}}).Expect(t, http.StatusCreated).Data()
	cashAssertSplit(t, spent["board"].(map[string]any))
	if money(spent, "envelope_balance") != "0.00" || money(spent, "covered") != "350.00" ||
		money(cashEnvelope(spent["board"].(map[string]any), "Groceries"), "balance") != "20.00" {
		t.Fatalf("covered = %v", spent)
	}
	// Allowed to go negative; the board flags it and still adds up.
	neg := exp(map[string]any{"amount": "30", "category_id": groceries, "allow_negative": true}).Expect(t, http.StatusCreated).Data()
	gb := cashEnvelope(neg["board"].(map[string]any), "Groceries")
	if money(gb, "balance") != "-10.00" || gb["negative"] != true {
		t.Fatalf("negative = %v", gb)
	}
	cashAssertSplit(t, neg["board"].(map[string]any))
	// Paying an expense from Unassigned instead.
	moved := c.Do(t, http.MethodPut, "/cash-drawer/transactions/"+neg["transaction_id"].(string)+"/envelope",
		map[string]any{"envelope": map[string]any{"mode": "unassigned"}}).Expect(t, http.StatusOK).Data()
	if money(cashEnvelope(moved["board"].(map[string]any), "Groceries"), "balance") != "20.00" || money(moved, "envelope_balance") != "270.00" {
		t.Fatalf("reassigned = %v", moved)
	}
	list := c.Do(t, http.MethodGet, "/cash-drawer/accounts/"+cash+"/envelope-transactions", nil).Expect(t, http.StatusOK).List()
	kinds := map[string]bool{}
	for _, x := range list {
		kinds[x.(map[string]any)["assignment"].(string)] = true
	}
	if !kinds["category"] || !kinds["chosen"] || !kinds["unassigned"] {
		t.Fatalf("envelope transactions = %v", list)
	}

	// Count one envelope: Groceries should hold 20 but has 15; the rest is unexplained in that envelope.
	ec := cashCount(t, c, cash, map[string]any{"envelope_id": g["id"], "lines": cashLines("note", "10", 1, "coin", "5", 1)})
	if money(ec, "expected") != "20.00" || money(ec, "difference") != "-5.00" || ec["envelope_name"] != "Groceries" {
		t.Fatalf("envelope count = %v", ec)
	}
	c.Do(t, http.MethodPost, "/cash-drawer/counts/"+ec["id"].(string)+"/resolve", map[string]any{"version": ec["version"], "remainder": "unexplained"},
		"Idempotency-Key", key()).Expect(t, http.StatusOK)
	b = cashBoard(t, c, cash)
	if money(cashEnvelope(b, "Groceries"), "balance") != "15.00" || money(b, "balance") != "285.00" {
		t.Fatalf("after envelope count = %v", b)
	}

	// Archive Rent (0): nothing moves; archive Groceries: its 15 return to Unassigned and past spending stays with it.
	g = cashEnvelope(b, "Groceries")
	c.Do(t, http.MethodPost, "/cash-drawer/envelopes/"+g["id"].(string)+"/archive?version=99", nil).Expect(t, http.StatusConflict)
	b = c.Do(t, http.MethodPost, "/cash-drawer/envelopes/"+g["id"].(string)+"/archive?version="+cashVersion(g["version"]), nil).Expect(t, http.StatusOK).Data()
	cashAssertSplit(t, b)
	if cashEnvelope(b, "Groceries") != nil || money(b, "unassigned") != "285.00" {
		t.Fatalf("after archive = %v", b)
	}
	all := c.Do(t, http.MethodGet, "/cash-drawer/accounts/"+cash+"/envelopes?include_archived=true", nil).Expect(t, http.StatusOK).Data()
	cashAssertSplit(t, all)
	if ge := cashEnvelope(all, "Groceries"); ge == nil || money(ge, "balance") != "0.00" || ge["status"] != "archived" {
		t.Fatalf("archived = %v", ge)
	}

	// Monthly reset: Rent returns its leftover and is filled to its target from Unassigned, once per month.
	rentNow := cashEnvelope(b, "Rent")
	upd := c.Do(t, http.MethodPatch, "/cash-drawer/envelopes/"+rentNow["id"].(string), map[string]any{"version": rentNow["version"],
		"monthly_target": "200", "reset_monthly": true, "reset_leftover": "return"}).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/cash-drawer/envelopes/"+rentNow["id"].(string), map[string]any{"version": rentNow["version"], "name": "x"}).
		Expect(t, http.StatusConflict)
	mv(nil, upd["id"], "30").Expect(t, http.StatusCreated)
	if err := s.WorkerSvcs.CashDrawer.EnvelopeResets(context.Background()); err != nil {
		t.Fatal(err)
	}
	if bal := money(cashEnvelope(cashBoard(t, c, cash), "Rent"), "balance"); bal != "30.00" {
		t.Fatalf("reset ran in the month it was turned on: %s", bal)
	}
	s.Env.ExecWorker(t, `update cash_envelopes set last_reset_period = '2000-01' where id = $1`, upd["id"])
	for i := 0; i < 2; i++ {
		if err := s.WorkerSvcs.CashDrawer.EnvelopeResets(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	b = cashBoard(t, c, cash)
	if money(cashEnvelope(b, "Rent"), "balance") != "200.00" || money(b, "unassigned") != "85.00" {
		t.Fatalf("after reset = %v", b)
	}
	// The database keeps moves inside one account and never from an envelope to itself.
	if _, err := s.Env.Worker.Pool.Exec(context.Background(), `insert into cash_envelope_moves (user_id, account_id, from_envelope_id, to_envelope_id,
		amount_minor, reason) select user_id, account_id, id, id, 100, 'move' from cash_envelopes where id = $1`, upd["id"]); err == nil {
		t.Fatal("a move from an envelope to itself was stored")
	}
}

func cashVersion(v any) string { return strconv.Itoa(int(v.(float64))) }

// ATM withdrawals and deposits are transfers; only the ATM fee is
// spending. Cash Drawer works on cash accounts only, and everything another
// person owns answers 404.
func TestCashDrawerATMNonCashAndIsolation(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "atm")
	c, _ := s.Login(t, addr)
	bank := createAccount(t, c, map[string]any{"name": "HDFC", "account_type": "bank", "currency": "INR", "opening_balance": "10000"})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "USD bank", "account_type": "bank", "currency": "USD", "opening_balance": "100"})["id"].(string)
	cash := createAccount(t, c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR"})["id"].(string)
	other := createAccount(t, c, map[string]any{"name": "Cash 2", "account_type": "cash", "currency": "INR"})["id"].(string)
	today := cashDay(0)
	before := cashTotals(t, c, today, today)

	k := key()
	w := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/atm-withdrawals", map[string]any{"bank_account_id": bank, "amount": "2000", "fee": "21"},
		"Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	if w["from_account_id"] != bank || w["to_account_id"] != cash || money(w, "fee") != "21.00" {
		t.Fatalf("withdrawal = %v", w)
	}
	again := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/atm-withdrawals", map[string]any{"bank_account_id": bank, "amount": "2000", "fee": "21"},
		"Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Data()["id"] != w["id"] || again.Headers.Get("Idempotent-Replayed") != "true" {
		t.Fatal("withdrawal replay created another transfer")
	}
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/deposits", map[string]any{"bank_account_id": bank, "amount": "500"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)
	if balance(t, c, cash) != "1500.00" || balance(t, c, bank) != "8479.00" {
		t.Fatalf("balances cash %s bank %s", balance(t, c, cash), balance(t, c, bank))
	}
	after := cashTotals(t, c, today, today)
	if minor(after["net_expense"])-minor(before["net_expense"]) != 2100 || minor(after["income"]) != minor(before["income"]) {
		t.Fatalf("spending changed by %d (want the 21.00 fee only)", minor(after["net_expense"])-minor(before["net_expense"]))
	}
	// A cash expense paid from an envelope, then moved to another one:
	// envelopes never change analytics, and the rollups equal the live
	// figures after the transfers, the fee and the envelope changes.
	food := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", map[string]any{"name": "Food", "color": "#336699"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelope-moves", map[string]any{"to_envelope_id": food["id"], "amount": "300"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)
	spent := createTx(t, c, map[string]any{"type": "expense", "account_id": cash, "amount": "50", "category_id": cashCategory(t, c, "food_dining")})
	c.Do(t, http.MethodPut, "/cash-drawer/transactions/"+spent["id"].(string)+"/envelope", map[string]any{"envelope": map[string]any{
		"mode": "envelope", "envelope_id": food["id"]}}).Expect(t, http.StatusOK)
	if b := cashBoard(t, c, cash); money(cashEnvelope(b, "Food"), "balance") != "250.00" {
		t.Fatalf("board = %v", b)
	}
	mid := cashTotals(t, c, today, today)
	if minor(mid["net_expense"])-minor(after["net_expense"]) != 5000 {
		t.Fatalf("the cash expense counted %d", minor(mid["net_expense"])-minor(after["net_expense"]))
	}
	s.RunJobs(t)
	if err := s.WorkerSvcs.Analytics.RollupUser(context.Background(), userID(t, s, addr)); err != nil {
		t.Fatal(err)
	}
	from := cashDay(85)
	r10RollupMatchesLive(t, s, c, userID(t, s, addr).String(), []string{"/analytics/cash-flow?from=" + from + "&to=" + today,
		"/analytics/cash-flow?from=" + from + "&to=" + today + "&account_id=" + cash,
		"/analytics/cash-flow?from=" + from + "&to=" + today + "&account_id=" + bank})
	mismatch := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/atm-withdrawals", map[string]any{"bank_account_id": usd, "amount": "10"},
		"Idempotency-Key", key()).Expect(t, http.StatusUnprocessableEntity)
	if code, _ := convDetail(t, mismatch); code != "atm_currency_mismatch" {
		t.Fatalf("currency mismatch = %s", mismatch.Raw)
	}
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/atm-withdrawals", map[string]any{"bank_account_id": other, "amount": "10"},
		"Idempotency-Key", key()).Expect(t, http.StatusUnprocessableEntity)

	// Non-cash accounts are refused.
	for _, r := range []*apitest.Response{
		c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+bank+"/counts", map[string]any{"lines": cashLines("note", "500", 1)}, "Idempotency-Key", key()),
		c.Do(t, http.MethodGet, "/cash-drawer/accounts/"+bank, nil),
		c.Do(t, http.MethodGet, "/cash-drawer/accounts/"+bank+"/envelopes", nil),
	} {
		r.Expect(t, http.StatusUnprocessableEntity)
		if code, _ := convDetail(t, r); code != "not_cash_account" {
			t.Fatalf("non-cash = %s", r.Raw)
		}
	}
	drawers := c.Do(t, http.MethodGet, "/cash-drawer", nil).Expect(t, http.StatusOK).List()
	if len(drawers) != 2 {
		t.Fatalf("drawers = %v", drawers)
	}

	// Another person sees nothing: 404 everywhere.
	count := cashCount(t, c, cash, map[string]any{"lines": cashLines("note", "500", 2)})
	env := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", map[string]any{"name": "Fees", "color": "#AA0000"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	txID := createTx(t, c, map[string]any{"type": "expense", "account_id": cash, "amount": "5"})["id"].(string)
	x, _ := s.Login(t, s.Register(t, "atmsnoop"))
	for _, r := range []*apitest.Response{
		x.Do(t, http.MethodGet, "/cash-drawer/accounts/"+cash, nil),
		x.Do(t, http.MethodGet, "/cash-drawer/accounts/"+cash+"/counts", nil),
		x.Do(t, http.MethodGet, "/cash-drawer/accounts/"+cash+"/envelopes", nil),
		x.Do(t, http.MethodGet, "/cash-drawer/accounts/"+cash+"/envelope-transactions", nil),
		x.Do(t, http.MethodGet, "/cash-drawer/counts/"+count["id"].(string), nil),
		x.Do(t, http.MethodPost, "/cash-drawer/counts/"+count["id"].(string)+"/resolve", map[string]any{"version": 1, "remainder": "leave"}, "Idempotency-Key", key()),
		x.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/counts", map[string]any{"lines": cashLines("note", "500", 1)}, "Idempotency-Key", key()),
		x.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", map[string]any{"name": "Mine", "color": "#000000"}, "Idempotency-Key", key()),
		x.Do(t, http.MethodPatch, "/cash-drawer/envelopes/"+env["id"].(string), map[string]any{"version": 1, "name": "Mine"}),
		x.Do(t, http.MethodPost, "/cash-drawer/envelopes/"+env["id"].(string)+"/archive?version=1", nil),
		x.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes/split", map[string]any{"balance": "0", "unassigned": "0",
			"envelopes": []map[string]any{{"envelope_id": env["id"], "amount": "0"}}}, "Idempotency-Key", key()),
		x.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelope-moves", map[string]any{"to_envelope_id": env["id"], "amount": "1"},
			"Idempotency-Key", key()),
		x.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/expenses", map[string]any{"amount": "1", "envelope": map[string]any{"mode": "unassigned"}},
			"Idempotency-Key", key()),
		x.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/deposits", map[string]any{"bank_account_id": bank, "amount": "1"}, "Idempotency-Key", key()),
		x.Do(t, http.MethodPut, "/cash-drawer/transactions/"+txID+"/envelope", map[string]any{"envelope": map[string]any{"mode": "unassigned"}}),
		x.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/atm-withdrawals", map[string]any{"bank_account_id": bank, "amount": "1"}, "Idempotency-Key", key()),
		x.Do(t, http.MethodPatch, "/cash-drawer/accounts/"+cash+"/settings", map[string]any{"version": 0, "reminder_frequency": "weekly"}),
		x.Do(t, http.MethodGet, "/cash-drawer/leak?account_id="+cash, nil),
	} {
		if r.Status != http.StatusNotFound {
			t.Fatalf("another user got %d: %s", r.Status, r.Raw)
		}
	}
	if l := x.Do(t, http.MethodGet, "/cash-drawer", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("another user's drawers = %v", l)
	}

	// Denominations: add an old note, hide a coin; unknown currencies start empty.
	saved := c.Do(t, http.MethodPut, "/cash-denominations/INR", map[string]any{"denominations": []map[string]any{
		{"kind": "note", "value": "2000"}, {"kind": "coin", "value": "10", "hidden": true}}}).Expect(t, http.StatusOK).Data()
	ds := saved["denominations"].([]any)
	first := ds[0].(map[string]any)
	if money(first, "value") != "2000.00" || first["custom"] != true || len(ds) != 12 {
		t.Fatalf("saved = %v", ds)
	}
	for _, d := range ds {
		if dm := d.(map[string]any); dm["kind"] == "coin" && money(dm, "value") == "10.00" && dm["hidden"] != true {
			t.Fatal("coin 10 not hidden")
		}
	}
	c.Do(t, http.MethodPut, "/cash-denominations/INR", map[string]any{"denominations": []map[string]any{
		{"kind": "note", "value": "2000"}, {"kind": "note", "value": "2000.00"}}}).Expect(t, http.StatusUnprocessableEntity)
	free := c.Do(t, http.MethodGet, "/cash-denominations?currency=CHF", nil).Expect(t, http.StatusOK).Data()
	if free["has_defaults"] != false || len(free["denominations"].([]any)) != 0 {
		t.Fatalf("unknown currency = %v", free)
	}
	if l := x.Do(t, http.MethodGet, "/cash-denominations?currency=INR", nil).Expect(t, http.StatusOK).Data()["denominations"].([]any); len(l) != 11 {
		t.Fatalf("another user's counter changed: %d", len(l))
	}

	// The dashboard widget is registered at the end, visible.
	ws := c.Do(t, http.MethodGet, "/dashboard/widgets", nil).Expect(t, http.StatusOK).List()
	found := false
	for _, w := range ws {
		if wm := w.(map[string]any); wm["key"] == "cash_drawer" && wm["visible"] == true {
			found = true
		}
	}
	if !found {
		t.Fatalf("cash_drawer widget missing: %v", ws)
	}
}

// Count reminders fire once per period after the last count (or after
// they were turned on), with safe text and an id-only deep link; settings
// are version checked.
func TestCashDrawerReminderJob(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cashremind"))
	cash := createAccount(t, c, map[string]any{"name": "Petty cash", "account_type": "cash", "currency": "INR", "opening_balance": "100"})["id"].(string)
	path := "/cash-drawer/accounts/" + cash + "/settings"
	d := c.Do(t, http.MethodPatch, path, map[string]any{"version": 0, "reminder_frequency": "weekly"}).Expect(t, http.StatusOK).Data()
	if d["reminder_frequency"] != "weekly" || d["settings_version"] != float64(1) || d["next_reminder_at"] == nil {
		t.Fatalf("settings = %v", d)
	}
	c.Do(t, http.MethodPatch, path, map[string]any{"version": 0, "reminder_frequency": "monthly"}).Expect(t, http.StatusConflict)
	run := func() {
		t.Helper()
		if err := s.WorkerSvcs.CashDrawer.Reminders(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if n := notificationsOf(t, c, "recurring", "cash_count_due"); n != 0 {
		t.Fatalf("reminded before a week: %d", n)
	}
	s.Env.ExecWorker(t, `update cash_drawer_settings set reminder_set_at = now() - interval '8 days' where account_id = $1`, cash)
	run()
	run()
	list := c.Do(t, http.MethodGet, "/notifications?category=recurring", nil).Expect(t, http.StatusOK).List()
	if len(list) != 1 {
		t.Fatalf("reminders = %v", list)
	}
	n := list[0].(map[string]any)
	if n["title"] != "Time to count your cash" || n["deep_link"] != "/accounts/"+cash+"/cash" || strings.Contains(n["body"].(string), "Petty") {
		t.Fatalf("reminder = %v", n)
	}
	// Counting moves the next reminder a week on.
	cashCount(t, c, cash, map[string]any{"lines": cashLines("note", "100", 1)})
	run()
	if got := notificationsOf(t, c, "recurring", "cash_count_due"); got != 1 {
		t.Fatalf("reminded right after a count: %d", got)
	}
	d = c.Do(t, http.MethodPatch, path, map[string]any{"version": 1, "reminder_frequency": "off"}).Expect(t, http.StatusOK).Data()
	if d["next_reminder_at"] != nil {
		t.Fatalf("off = %v", d)
	}
	s.Env.ExecWorker(t, `update cash_counts set counted_at = now() - interval '60 days' where account_id = $1`, cash)
	run()
	if got := notificationsOf(t, c, "recurring", "cash_count_due"); got != 1 {
		t.Fatalf("reminded while off: %d", got)
	}
}

// Every Cash Drawer record is in the data export as its own section and
// is deleted with the account.
func TestCashDrawerExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "cashexport")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	cash := createAccount(t, c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "500"})["id"].(string)
	count := cashCount(t, c, cash, map[string]any{"lines": cashLines("note", "200", 2)})
	c.Do(t, http.MethodPost, "/cash-drawer/counts/"+count["id"].(string)+"/resolve", map[string]any{"version": count["version"], "remainder": "unexplained"},
		"Idempotency-Key", key()).Expect(t, http.StatusOK)
	env := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", map[string]any{"name": "Milk", "color": "#FFFFFF"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelope-moves", map[string]any{"to_envelope_id": env["id"], "amount": "100"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/expenses", map[string]any{"amount": "10", "envelope": map[string]any{"mode": "envelope",
		"envelope_id": env["id"]}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPatch, "/cash-drawer/accounts/"+cash+"/settings", map[string]any{"version": 0, "reminder_frequency": "monthly"}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPut, "/cash-denominations/INR", map[string]any{"denominations": []map[string]any{{"kind": "note", "value": "2000"}}}).Expect(t, http.StatusOK)

	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
	resp, err := http.Get(strings.Replace(acc["url"].(string), s.Cfg.HTTP.PublicBaseURL, s.URL, 1))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(b)
	}
	for name, want := range map[string]string{"cash_counts.json": `"subtotal_minor": 40000`, "cash_envelopes.json": "Milk",
		"cash_envelope_moves.json": `"amount_minor": 10000`, "cash_envelope_assignments.json": env["id"].(string),
		"cash_drawer_settings.json": "monthly", "cash_denominations.json": "200000"} {
		if !strings.Contains(strings.ReplaceAll(files[name], `":`, `": `), want) && !strings.Contains(files[name], want) {
			t.Errorf("%s lacks %q: %.300s", name, want, files[name])
		}
	}
	if !strings.Contains(files["cash_counts.json"], "unexplained") {
		t.Errorf("cash_counts.json lacks the unexplained link: %.300s", files["cash_counts.json"])
	}
	// The unexplained adjustment is exported with its description code.
	var exported []map[string]any
	if err := json.Unmarshal([]byte(files["transactions.json"]), &exported); err != nil {
		t.Fatalf("transactions.json: %v", err)
	}
	coded := 0
	for _, x := range exported {
		if x["description_code"] == "cash_count_unexplained" {
			coded++
		}
	}
	if coded != 1 {
		t.Errorf("transactions.json has %d unexplained adjustments with their description code", coded)
	}

	// Deletion removes every Cash Drawer row.
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, table := range []string{"cash_counts", "cash_count_lines", "cash_count_transactions", "cash_envelopes", "cash_envelope_moves",
		"cash_envelope_assignments", "cash_drawer_settings", "cash_denomination_prefs"} {
		var n int
		if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select count(*) from `+table+` where user_id = $1`, uid).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s keeps %d rows after deletion (%v)", table, n, err)
		}
	}
}
