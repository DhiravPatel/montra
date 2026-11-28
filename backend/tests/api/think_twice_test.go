package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/apitest"
	"montra/backend/internal/thinktwice"
)

// Think Twice (docs/PENDING_FEATURE.md §4): the cooling-off wishlist.

func ttIST(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// ttCode returns error.code and details[0].code.
func ttCode(r *apitest.Response) (string, string) {
	e, _ := r.Body["error"].(map[string]any)
	code, _ := e["code"].(string)
	ds, _ := e["details"].([]any)
	if len(ds) == 0 {
		return code, ""
	}
	d, _ := ds[0].(map[string]any)["code"].(string)
	return code, d
}

func ttExpectCode(t *testing.T, r *apitest.Response, status int, detail string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("expected HTTP %d (%s), got %d: %s", status, detail, r.Status, r.Raw)
	}
	if _, d := ttCode(r); d != detail {
		t.Fatalf("expected detail %q, got %q: %s", detail, d, r.Raw)
	}
}

func ttCreate(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/think-twice/items", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func ttGet(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/think-twice/items/"+id, nil).Expect(t, http.StatusOK).Data()
}

func ttAct(t *testing.T, c *apitest.Client, id, action string, body map[string]any) map[string]any {
	t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	if _, ok := body["version"]; !ok {
		body["version"] = ttGet(t, c, id)["version"]
	}
	return c.Do(t, http.MethodPost, "/think-twice/items/"+id+"/"+action, body).Expect(t, http.StatusOK).Data()
}

func ttMap(v any) map[string]any { m, _ := v.(map[string]any); return m }

func ttCategories(t *testing.T, c *apitest.Client) map[string]string {
	t.Helper()
	cats := map[string]string{}
	for _, x := range c.Do(t, http.MethodGet, "/categories", nil).Expect(t, http.StatusOK).List() {
		m := x.(map[string]any)
		if k, ok := m["system_key"].(string); ok {
			cats[k] = m["id"].(string)
		}
	}
	return cats
}

func ttStats(t *testing.T, c *apitest.Client) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/think-twice/stats", nil).Expect(t, http.StatusOK).Data()
}

// ttKept returns all-time Kept per currency.
func ttKept(t *testing.T, c *apitest.Client) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, k := range ttStats(t, c)["kept"].([]any) {
		m := k.(map[string]any)
		out[m["currency"].(string)] = money(m, "all_time")
	}
	return out
}

func ttSetClock(s *apitest.Server, at time.Time) {
	f := func() time.Time { return at }
	s.Svcs.ThinkTwice.Now, s.WorkerSvcs.ThinkTwice.Now = f, f
}

func ttResetClock(s *apitest.Server) { s.Svcs.ThinkTwice.Now, s.WorkerSvcs.ThinkTwice.Now = nil, nil }

func ttScan(t *testing.T, s *apitest.Server) {
	t.Helper()
	if err := s.WorkerSvcs.ThinkTwice.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.RunJobs(t)
}

func ttNotifications(t *testing.T, c *apitest.Client, event string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, n := range c.Do(t, http.MethodGet, "/notifications", nil).Expect(t, http.StatusOK).List() {
		m := n.(map[string]any)
		if m["event_type"] == event {
			out = append(out, m)
		}
	}
	return out
}

// Rules (default tiers, category minimums, a disclosed exchange rate or the
// person's own choice), adding with idempotency, editing with versions and
// price history, lengthening and confirmed shortening, buy now anyway, the
// wait ending by the clock with one reminder, the calendar and search, and
// 404 for everyone else.
func TestThinkTwiceRulesWaitsAndOwnership(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { ttResetClock(s) })
	c, _ := s.Login(t, s.Register(t, "wisher"))
	other, _ := s.Login(t, s.Register(t, "snoop"))
	cats := ttCategories(t, c)
	shopping := cats["shopping"]

	st := c.Do(t, http.MethodGet, "/think-twice/settings", nil).Expect(t, http.StatusOK).Data()
	tiers := st["tiers"].([]any)
	if st["currency"] != "INR" || st["regret_check_days"] != float64(30) || len(tiers) != 4 {
		t.Fatalf("default settings = %v", st)
	}
	wantTiers := [][2]any{{"0.00", 24.0}, {"1000.00", 72.0}, {"10000.00", 168.0}, {"50000.00", 720.0}}
	for i, w := range wantTiers {
		tr := tiers[i].(map[string]any)
		if money(tr, "min_amount") != w[0] || tr["wait_hours"] != w[1] {
			t.Fatalf("tier %d = %v", i, tr)
		}
	}
	preview := func(q string) map[string]any {
		return c.Do(t, http.MethodGet, "/think-twice/wait-preview?"+q, nil).Expect(t, http.StatusOK).Data()
	}
	for price, want := range map[string]float64{"999.99": 24, "1000": 72, "9999.99": 72, "10000": 168, "49999.99": 168, "50000": 720} {
		if p := preview("price=" + price); p["rule_hours"] != want || p["decide_at"] == nil {
			t.Fatalf("preview %s = %v, want %v", price, p, want)
		}
	}
	// Category minimum: added only by the person.
	c.Do(t, http.MethodPut, "/think-twice/settings/category-waits/"+shopping, map[string]any{"min_wait_hours": 168}).Expect(t, http.StatusOK)
	p := preview("price=500&category_id=" + shopping)
	if p["rule_hours"] != 168.0 || ttMap(p["basis"])["category_raised"] != true || ttMap(p["basis"])["category_min_wait_hours"] != 168.0 {
		t.Fatalf("category override = %v", p)
	}
	other.Do(t, http.MethodPut, "/think-twice/settings/category-waits/"+shopping, map[string]any{"min_wait_hours": 24}).
		Expect(t, http.StatusUnprocessableEntity) // not their category

	// Tiers are validated and versioned.
	r := c.Do(t, http.MethodPut, "/think-twice/settings", map[string]any{"version": 1, "regret_check_days": 30,
		"tiers": []any{map[string]any{"min_amount": "0", "wait_hours": 48}}})
	if r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale settings version: %s", r.Raw)
	}
	ver := c.Do(t, http.MethodGet, "/think-twice/settings", nil).Expect(t, http.StatusOK).Data()["version"]
	ttExpectCode(t, c.Do(t, http.MethodPut, "/think-twice/settings", map[string]any{"version": ver, "regret_check_days": 30,
		"tiers": []any{map[string]any{"min_amount": "0", "wait_hours": 48}, map[string]any{"min_amount": "100", "wait_hours": 24}}}),
		http.StatusUnprocessableEntity, "tiers_wait_decreases")
	ttExpectCode(t, c.Do(t, http.MethodPut, "/think-twice/settings", map[string]any{"version": ver, "regret_check_days": 30,
		"tiers": []any{map[string]any{"min_amount": "5", "wait_hours": 48}}}), http.StatusUnprocessableEntity, "tiers_must_start_at_zero")

	// Another currency: no rate → the person picks; a manual rate → disclosed.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items", map[string]any{"name": "Headphones", "price": "20", "currency": "USD"},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "wait_required_no_rate")
	if p := preview("price=20&currency=USD"); p["rule_hours"] != nil || ttMap(p["basis"])["no_rate"] != true {
		t.Fatalf("no-rate preview = %v", p)
	}
	usd := ttCreate(t, c, map[string]any{"name": "Headphones", "price": "20", "currency": "USD", "wait_hours": 48})
	if w := ttMap(usd["wait"]); w["source"] != "chosen_no_rate" || w["hours"] != 48.0 || w["rule_hours"] != nil {
		t.Fatalf("no-rate item wait = %v", w)
	}
	c.Do(t, http.MethodPost, "/fx/rates", map[string]any{"base": "USD", "quote": "INR", "rate": "84"}).Expect(t, http.StatusCreated)
	p = preview("price=20&currency=USD")
	b := ttMap(p["basis"])
	if p["rule_hours"] != 72.0 || money(b, "compared_price") != "1680.00" || ttMap(b["rate"])["rate"] != "84" || ttMap(b["rate"])["source"] != "manual" {
		t.Fatalf("converted preview = %v", p)
	}

	// Add: rule wait, idempotent retries, https links only, shorter needs confirmation.
	body := map[string]any{"name": "Noise-cancelling headphones", "price": "12999", "category_id": shopping, "reason": "Long flights",
		"link_url": "https://shop.example.in/p/123", "merchant_name": "Example Shop"}
	k := key()
	item := c.Do(t, http.MethodPost, "/think-twice/items", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	id := item["id"].(string)
	again := c.Do(t, http.MethodPost, "/think-twice/items", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != id {
		t.Fatalf("replay = %s", again.Raw)
	}
	if r := c.Do(t, http.MethodPost, "/think-twice/items", map[string]any{"name": "Other", "price": "1"}, "Idempotency-Key", k); r.ErrorCode() != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("reused key = %s", r.Raw)
	}
	if item["status"] != "waiting" || ttMap(item["wait"])["hours"] != 168.0 || ttMap(item["wait"])["source"] != "rule" || item["version"] != 1.0 ||
		len(item["price_history"].([]any)) != 1 || money(item, "price_change") != "0.00" {
		t.Fatalf("created item = %v", item)
	}
	for _, link := range []string{"http://shop.example.in/x", "https://", "ftp://x.y/z", "https://user:pw@x.example/"} {
		r := c.Do(t, http.MethodPost, "/think-twice/items", map[string]any{"name": "x", "price": "10", "link_url": link}, "Idempotency-Key", key())
		if r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("link %q accepted: %s", link, r.Raw)
		}
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items", map[string]any{"name": "Socks", "price": "5000", "wait_hours": 1},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "shorter_wait_needs_confirmation")
	short := ttCreate(t, c, map[string]any{"name": "Socks", "price": "5000", "wait_hours": 1, "confirm_shorter_wait": true})
	if ttMap(short["wait"])["source"] != "shorter_than_rule" || ttMap(short["wait"])["rule_hours"] != 72.0 {
		t.Fatalf("confirmed shorter wait = %v", short["wait"])
	}

	// Price updates keep a dated history; stale versions are refused.
	c.Do(t, http.MethodPatch, "/think-twice/items/"+id, map[string]any{"version": 1, "price": "11999"}).Expect(t, http.StatusOK)
	if r := c.Do(t, http.MethodPatch, "/think-twice/items/"+id, map[string]any{"version": 1, "price": "1"}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale edit = %s", r.Raw)
	}
	item = ttGet(t, c, id)
	hist := item["price_history"].([]any)
	if len(hist) != 2 || money(hist[1].(map[string]any), "price") != "11999.00" || hist[1].(map[string]any)["source"] != "updated" ||
		money(item, "price_change") != "-1000.00" || money(item, "added_price") != "12999.00" {
		t.Fatalf("price history = %v", item)
	}

	// Lengthen freely; shortening below the rule needs confirmation.
	item = ttAct(t, c, id, "wait", map[string]any{"wait_hours": 400})
	if ttMap(item["wait"])["source"] != "longer_than_rule" {
		t.Fatalf("lengthened = %v", item["wait"])
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items/"+id+"/wait", map[string]any{"version": item["version"], "wait_hours": 2}),
		http.StatusUnprocessableEntity, "shorter_wait_needs_confirmation")
	item = ttAct(t, c, id, "wait", map[string]any{"wait_hours": 170})
	if ttMap(item["wait"])["source"] != "longer_than_rule" {
		t.Fatalf("still longer than the rule = %v", item["wait"])
	}

	// Everyone else gets 404, for every route.
	for _, rq := range []struct{ m, p string }{{http.MethodGet, ""}, {http.MethodGet, "/decision"}, {http.MethodGet, "/purchase-matches"},
		{http.MethodPatch, ""}, {http.MethodPost, "/buy"}, {http.MethodPost, "/skip"}, {http.MethodPost, "/wait"}, {http.MethodPost, "/reopen"},
		{http.MethodPost, "/review"}, {http.MethodPost, "/link"}, {http.MethodPost, "/buddy"}, {http.MethodDelete, "?version=1"}} {
		bodies := map[string]map[string]any{"/wait": {"wait_hours": 10}, "/review": {"answer": "meh"}, "/link": {"transaction_id": uuid.NewString()},
			"/buddy": {"buddy_user_id": uuid.NewString()}}
		body := map[string]any{"version": item["version"]}
		for k, v := range bodies[rq.p] {
			body[k] = v
		}
		if rq.m == http.MethodGet || rq.m == http.MethodDelete {
			body = nil
		}
		r := other.Do(t, rq.m, "/think-twice/items/"+id+rq.p, body)
		if r.Status != http.StatusNotFound {
			t.Fatalf("%s %s by another user = %d %s", rq.m, rq.p, r.Status, r.Raw)
		}
	}
	if l := other.Do(t, http.MethodGet, "/think-twice/items", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("another user's list = %v", l)
	}

	// Buy now anyway: confirmation, then impulse.
	gadget := ttCreate(t, c, map[string]any{"name": "Smart watch", "price": "2500"})
	gid := gadget["id"].(string)
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items/"+gid+"/buy", map[string]any{"version": 1}),
		http.StatusUnprocessableEntity, "impulse_needs_confirmation")
	bought := ttAct(t, c, gid, "buy", map[string]any{"confirm_impulse": true})
	if bought["status"] != "bought" || bought["impulse"] != true || money(bought, "decision_price") != "2500.00" || bought["regret_check_days"] != 30.0 {
		t.Fatalf("impulse buy = %v", bought)
	}
	if st := ttStats(t, c); st["impulse"] != 1.0 || st["bought"] != 1.0 {
		t.Fatalf("stats after impulse = %v", st)
	}

	// The calendar shows decision dates; search finds items.
	ist := ttIST(t)
	ends, _ := time.Parse(time.RFC3339, item["wait_ends_at"].(string))
	from, to := time.Now().In(ist).Format(day), ends.In(ist).AddDate(0, 0, 1).Format(day)
	found := false
	for _, x := range c.Do(t, http.MethodGet, "/calendar?from="+from+"&to="+to, nil).Expect(t, http.StatusOK).List() {
		m := x.(map[string]any)
		if m["kind"] == "think_twice_decision" && m["entity_id"] == id {
			found = m["date"] == ends.In(ist).Format(day) && m["status"] == "decision" && m["entity_type"] == "wishlist_item" && m["amount"] == nil
		}
	}
	if !found {
		t.Fatal("the decision date is not on the calendar")
	}
	hits := c.Do(t, http.MethodGet, "/search?q=noise&scope=wishlist_items", nil).Expect(t, http.StatusOK).Data()["wishlist_items"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["id"] != id || hits[0].(map[string]any)["kind"] != "waiting" {
		t.Fatalf("search = %v", hits)
	}
	if h := other.Do(t, http.MethodGet, "/search?q=noise", nil).Expect(t, http.StatusOK).Data()["wishlist_items"].([]any); len(h) != 0 {
		t.Fatalf("another user's search = %v", h)
	}

	// The wait ends by the clock: ready to decide right away, stored and
	// announced once by the scheduler with the safe text.
	later := time.Now().Add(171 * time.Hour)
	ttSetClock(s, later)
	if got := ttGet(t, c, id)["status"]; got != "ready_to_decide" {
		t.Fatalf("effective status = %v", got)
	}
	ttScan(t, s)
	ttScan(t, s)
	ready := ttNotifications(t, c, "think_twice_ready")
	if len(ready) != 3 { // the item, the short-wait socks and the no-rate headphones
		t.Fatalf("ready notifications = %d %v", len(ready), ready)
	}
	for _, n := range ready {
		if n["title"] != thinktwice.TitleReady || n["category"] != "think_twice" {
			t.Fatalf("ready notification = %v", n)
		}
	}
	if n := workerCount(t, s, `select count(*) from wishlist_items where id = $1 and status = 'ready_to_decide' and ready_notified_at is not null`,
		uuid.MustParse(id)); n != 1 {
		t.Fatal("the scheduler did not store ready_to_decide")
	}
	decide := c.Do(t, http.MethodGet, "/think-twice/items?tab=decide", nil).Expect(t, http.StatusOK).List()
	waiting := c.Do(t, http.MethodGet, "/think-twice/items?tab=waiting", nil).Expect(t, http.StatusOK).List()
	if len(decide) != 3 || len(waiting) != 0 {
		t.Fatalf("tabs: decide %d waiting %d", len(decide), len(waiting))
	}
	// Wait longer at the decision: back to waiting with a fresh reminder later.
	item = ttAct(t, c, id, "wait", map[string]any{"wait_hours": 24})
	if item["status"] != "waiting" {
		t.Fatalf("wait longer = %v", item["status"])
	}
	ttSetClock(s, later.Add(25*time.Hour))
	ttScan(t, s)
	if n := len(ttNotifications(t, c, "think_twice_ready")); n != 4 {
		t.Fatalf("a new wait gets a new reminder, got %d", n)
	}
	// Paging through a tab.
	page := c.Do(t, http.MethodGet, "/think-twice/items?tab=decide&limit=2", nil).Expect(t, http.StatusOK)
	next, _ := ttMap(page.Body["meta"])["next_cursor"].(string)
	rest := c.Do(t, http.MethodGet, "/think-twice/items?tab=decide&limit=2&cursor="+next, nil).Expect(t, http.StatusOK).List()
	if len(page.List()) != 2 || next == "" || len(rest) != 1 {
		t.Fatalf("paging: %d then %d (%q)", len(page.List()), len(rest), next)
	}
}

// The decision screen's budget and bills figures equal the Budgets and
// Calendar endpoints exactly.
func TestThinkTwiceDecisionScreenMatchesBudgetsAndCalendar(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "decider"))
	cats := ttCategories(t, c)
	ist := ttIST(t)
	today := time.Now().In(ist)
	d := func(n int) string { return today.AddDate(0, 0, n).Format(day) }
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "200000",
		"opening_date": d(-60)})["id"].(string)
	budget := c.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Wants", "budget_type": "category", "period": "monthly", "currency": "INR",
		"limit": "30000", "allocations": []any{map[string]any{"category_id": cats["shopping"], "limit": "20000"},
			map[string]any{"category_id": cats["food_dining"], "limit": "10000"}}}).Expect(t, http.StatusCreated).Data()
	bid := budget["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "5000", "category_id": cats["shopping"], "local_date": d(0)})
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "700", "category_id": cats["food_dining"], "local_date": d(0)})

	// Income in 12 days; rent, a bill and a subscription before it; a gym
	// fee after it; a transfer rule that is not spending.
	c.Do(t, http.MethodPost, "/recurring-rules", map[string]any{"kind": "income", "name": "Salary", "frequency": "monthly", "start_date": d(12),
		"amount": "90000", "account_id": acct}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/recurring-rules", map[string]any{"kind": "expense", "name": "Rent", "frequency": "monthly", "start_date": d(3),
		"amount": "15000", "account_id": acct}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/recurring-rules", map[string]any{"kind": "expense", "name": "Gym", "frequency": "monthly", "start_date": d(20),
		"amount": "1500", "account_id": acct}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/bills", map[string]any{"name": "Electricity", "provider_name": "Power Co", "expected_amount": "2500",
		"frequency": "monthly", "start_date": d(5), "payment_account_id": acct}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	subStart := today.AddDate(0, -1, 7).Format(day)
	c.Do(t, http.MethodPost, "/subscriptions", map[string]any{"name": "StreamFlix", "amount": "649", "billing_frequency": "monthly",
		"start_date": subStart, "payment_account_id": acct}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)

	item := ttCreate(t, c, map[string]any{"name": "Camera", "price": "3000", "category_id": cats["shopping"]})
	dec := c.Do(t, http.MethodGet, "/think-twice/items/"+item["id"].(string)+"/decision", nil).Expect(t, http.StatusOK).Data()

	// Budget: the allocation's figures are the Budgets screen's own.
	bud := c.Do(t, http.MethodGet, "/budgets/"+bid, nil).Expect(t, http.StatusOK).Data()
	var alloc map[string]any
	for _, a := range bud["allocations"].([]any) {
		if a.(map[string]any)["category_id"] == cats["shopping"] {
			alloc = a.(map[string]any)
		}
	}
	bc := ttMap(dec["budget_check"])
	now, after := ttMap(bc["now"]), ttMap(bc["after"])
	if bc["status"] != "ok" || bc["budget_id"] != bid || bc["allocation_id"] != alloc["id"] {
		t.Fatalf("budget check = %v", bc)
	}
	for _, f := range []string{"limit", "spent", "remaining", "overspent"} {
		if money(now, f) != money(alloc, f) {
			t.Fatalf("decision %s = %s, Budgets screen = %s", f, money(now, f), money(alloc, f))
		}
	}
	if now["percent_bp"] != alloc["percent_bp"] || bc["budget_pace_now"] != ttMap(bud["progress"])["pace"] ||
		bc["period_start"] != ttMap(bud["progress"])["period_start"] {
		t.Fatalf("decision budget = %v, budgets = %v", bc, bud["progress"])
	}
	if money(now, "remaining") != "15000.00" || money(after, "spent") != "8000.00" || money(after, "remaining") != "12000.00" || after["pace"] == "" {
		t.Fatalf("after the purchase = %v", after)
	}
	// Overspending is shown, never clipped silently.
	big := ttCreate(t, c, map[string]any{"name": "Laptop", "price": "18000", "category_id": cats["shopping"]})
	bc2 := ttMap(c.Do(t, http.MethodGet, "/think-twice/items/"+big["id"].(string)+"/decision", nil).Expect(t, http.StatusOK).Data()["budget_check"])
	if a := ttMap(bc2["after"]); money(a, "overspent") != "3000.00" || money(a, "remaining") != "0.00" || a["pace"] != "over_budget" {
		t.Fatalf("overspend after = %v", a)
	}

	// Before next income: exactly the Calendar's items in the window.
	bi := ttMap(dec["before_income"])
	if bi["status"] != "ok" || bi["next_income_date"] != d(12) || bi["next_income_name"] != "Salary" || bi["through"] != d(11) || bi["from"] != d(0) {
		t.Fatalf("before income = %v", bi)
	}
	cal := c.Do(t, http.MethodGet, "/calendar?from="+d(0)+"&to="+d(11), nil).Expect(t, http.StatusOK).List()
	rules := map[string]string{}
	for _, r := range c.Do(t, http.MethodGet, "/recurring-rules", nil).Expect(t, http.StatusOK).List() {
		rules[r.(map[string]any)["id"].(string)] = r.(map[string]any)["kind"].(string)
	}
	var want []string
	var total int64
	for _, x := range cal {
		m := x.(map[string]any)
		st := m["status"]
		if st == "paid" || st == "posted" || st == "skipped" {
			continue
		}
		ok := m["kind"] == "bill" || m["kind"] == "subscription_renewal" || (m["kind"] == "trial_end" && m["amount"] != nil) ||
			(m["kind"] == "recurring" && rules[m["entity_id"].(string)] == "expense")
		if !ok {
			continue
		}
		want = append(want, m["date"].(string)+"|"+m["kind"].(string)+"|"+m["title"].(string)+"|"+money(m, "amount"))
		total += int64(ttMap(m["amount"])["amount_minor"].(float64))
	}
	var got []string
	for _, x := range bi["items"].([]any) {
		m := x.(map[string]any)
		got = append(got, m["date"].(string)+"|"+m["kind"].(string)+"|"+m["title"].(string)+"|"+money(m, "amount"))
	}
	sort.Strings(want)
	sort.Strings(got)
	if strings.Join(got, ";") != strings.Join(want, ";") || len(got) < 3 {
		t.Fatalf("before income items = %v, calendar = %v", got, want)
	}
	totals := bi["totals"].([]any)
	if len(totals) != 1 || int64(ttMap(totals[0])["amount_minor"].(float64)) != total || ttMap(totals[0])["currency"] != "INR" {
		t.Fatalf("totals = %v, want %d", totals, total)
	}
	for _, g := range got {
		if strings.Contains(g, "Gym") || strings.Contains(g, "Salary") {
			t.Fatalf("outside the window or income: %s", g)
		}
	}

	// No category, no budget, and another currency are explained.
	plain := ttCreate(t, c, map[string]any{"name": "Book", "price": "500"})
	if s := ttMap(c.Do(t, http.MethodGet, "/think-twice/items/"+plain["id"].(string)+"/decision", nil).Expect(t, http.StatusOK).
		Data()["budget_check"])["status"]; s != "no_category" {
		t.Fatalf("no category = %v", s)
	}
	travel := ttCreate(t, c, map[string]any{"name": "Bag", "price": "500", "category_id": cats["transport"]})
	if s := ttMap(c.Do(t, http.MethodGet, "/think-twice/items/"+travel["id"].(string)+"/decision", nil).Expect(t, http.StatusOK).
		Data()["budget_check"])["status"]; s != "no_budget" {
		t.Fatalf("no budget = %v", s)
	}
	usd := ttCreate(t, c, map[string]any{"name": "Lens", "price": "100", "currency": "USD", "wait_hours": 24, "category_id": cats["shopping"]})
	bc3 := ttMap(c.Do(t, http.MethodGet, "/think-twice/items/"+usd["id"].(string)+"/decision", nil).Expect(t, http.StatusOK).Data()["budget_check"])
	if bc3["status"] != "different_currency" || bc3["after"] != nil || money(ttMap(bc3["now"]), "remaining") != money(alloc, "remaining") {
		t.Fatalf("other currency = %v", bc3)
	}
}

// Kept changes only on skip and reopen, per currency; skipping never
// records a goal contribution (a planned one only when asked).
func TestThinkTwiceKeptSkipReopenAndPlannedGoal(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { ttResetClock(s) })
	keeperAddr := s.Register(t, "keeper")
	c, _ := s.Login(t, keeperAddr)
	goal := c.Do(t, http.MethodPost, "/goals", map[string]any{"name": "Trip", "goal_type": "travel", "target_amount": "50000"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	usdGoal := c.Do(t, http.MethodPost, "/goals", map[string]any{"name": "US trip", "goal_type": "travel", "target_amount": "500", "currency": "USD"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	inr := ttCreate(t, c, map[string]any{"name": "Shoes", "price": "2000"})
	usd := ttCreate(t, c, map[string]any{"name": "Game", "price": "30", "currency": "USD", "wait_hours": 24})
	keep := ttCreate(t, c, map[string]any{"name": "Lamp", "price": "999"})
	gone := ttCreate(t, c, map[string]any{"name": "Vase", "price": "1500"})
	if k := ttKept(t, c); len(k) != 0 {
		t.Fatalf("kept before any skip = %v", k)
	}
	// Skipping needs the wait to have ended.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items/"+inr["id"].(string)+"/skip", map[string]any{"version": 1}),
		http.StatusUnprocessableEntity, "invalid_status_transition")
	// Price updates while waiting change nothing in Kept.
	c.Do(t, http.MethodPatch, "/think-twice/items/"+inr["id"].(string), map[string]any{"version": 1, "price": "1800"}).Expect(t, http.StatusOK)
	ttSetClock(s, time.Now().Add(80*time.Hour))
	if k := ttKept(t, c); len(k) != 0 {
		t.Fatalf("kept after a price update = %v", k)
	}

	// A goal in another currency is refused and nothing changes.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items/"+inr["id"].(string)+"/skip",
		map[string]any{"version": ttGet(t, c, inr["id"].(string))["version"], "goal_id": usdGoal["id"]}), http.StatusUnprocessableEntity, "goal_currency_mismatch")
	if ttGet(t, c, inr["id"].(string))["status"] != "ready_to_decide" {
		t.Fatal("a refused skip changed the item")
	}
	sk := ttAct(t, c, inr["id"].(string), "skip", map[string]any{"goal_id": goal["id"]})
	if sk["status"] != "skipped" || money(sk, "kept") != "1800.00" || sk["planned_goal_id"] != goal["id"] || sk["planned_contribution_id"] == nil {
		t.Fatalf("skip = %v", sk)
	}
	contribs := c.Do(t, http.MethodGet, "/goals/"+goal["id"].(string)+"/contributions", nil).Expect(t, http.StatusOK).List()
	if len(contribs) != 1 || ttMap(contribs[0])["status"] != "planned" || money(ttMap(contribs[0]), "amount") != "1800.00" {
		t.Fatalf("goal contributions = %v", contribs)
	}
	g := c.Do(t, http.MethodGet, "/goals/"+goal["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if pr := ttMap(g["progress"]); money(pr, "saved") != "0.00" || money(pr, "planned") != "1800.00" {
		t.Fatalf("goal progress = %v", pr)
	}
	ttAct(t, c, usd["id"].(string), "skip", nil)
	if k := ttKept(t, c); len(k) != 2 || k["INR"] != "1800.00" || k["USD"] != "30.00" {
		t.Fatalf("kept per currency = %v", k)
	}
	stats := ttStats(t, c)
	for _, x := range stats["kept"].([]any) {
		m := x.(map[string]any)
		if money(m, "this_month") != money(m, "all_time") || money(m, "this_year") != money(m, "all_time") {
			t.Fatalf("kept periods = %v", m)
		}
	}
	if stats["kept_note_code"] != "kept_is_not_income_or_savings" || stats["skipped"] != 2.0 {
		t.Fatalf("stats = %v", stats)
	}
	// Buying and removing change nothing in Kept.
	ttAct(t, c, keep["id"].(string), "buy", nil)
	c.Do(t, http.MethodDelete, "/think-twice/items/"+gone["id"].(string)+"?version="+itoa(ttGet(t, c, gone["id"].(string))["version"]), nil).
		Expect(t, http.StatusOK)
	if k := ttKept(t, c); k["INR"] != "1800.00" || k["USD"] != "30.00" {
		t.Fatalf("kept after buy and remove = %v", k)
	}
	// Kept is never income: analytics are unchanged (no transactions exist).
	if n := workerCount(t, s, `select count(*) from transactions where user_id = $1`, userID(t, s, keeperAddr)); n != 0 {
		t.Fatalf("Think Twice created %d transactions", n)
	}
	// A skipped item cannot be removed (reopen first).
	ttExpectCode(t, c.Do(t, http.MethodDelete, "/think-twice/items/"+inr["id"].(string)+"?version="+itoa(ttGet(t, c, inr["id"].(string))["version"]), nil),
		http.StatusUnprocessableEntity, "invalid_status_transition")

	// Reopen: out of Kept, and the still-planned contribution is voided.
	ro := ttAct(t, c, inr["id"].(string), "reopen", nil)
	if ro["status"] != "ready_to_decide" || ro["kept"] != nil || ro["planned_contribution_id"] != nil {
		t.Fatalf("reopen = %v", ro)
	}
	if k := ttKept(t, c); len(k) != 1 || k["USD"] != "30.00" {
		t.Fatalf("kept after reopen = %v", k)
	}
	g = c.Do(t, http.MethodGet, "/goals/"+goal["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if money(ttMap(g["progress"]), "planned") != "0.00" {
		t.Fatalf("planned after reopen = %v", g["progress"])
	}
	// Skip again without a goal, then plan it (once).
	ttAct(t, c, inr["id"].(string), "skip", nil)
	pl := ttAct(t, c, inr["id"].(string), "plan", map[string]any{"goal_id": goal["id"]})
	if pl["planned_contribution_id"] == nil {
		t.Fatalf("plan = %v", pl)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items/"+inr["id"].(string)+"/plan", map[string]any{"version": pl["version"],
		"goal_id": goal["id"]}), http.StatusConflict, "already_planned")
	// Never a recorded or verified contribution.
	if n := workerCount(t, s, `select count(*) from goal_contributions where goal_id = $1 and status <> 'planned'`, uuid.MustParse(goal["id"].(string))); n != 0 {
		t.Fatalf("%d recorded contributions", n)
	}
	// The dashboard widget and its summary.
	sum := c.Do(t, http.MethodGet, "/think-twice/summary", nil).Expect(t, http.StatusOK).Data()
	if len(sum["kept_this_month"].([]any)) != 2 {
		t.Fatalf("summary = %v", sum)
	}
	found := false
	for _, w := range c.Do(t, http.MethodGet, "/dashboard/widgets", nil).Expect(t, http.StatusOK).List() {
		if w.(map[string]any)["key"] == "think_twice" {
			found = w.(map[string]any)["visible"] == true
		}
	}
	if !found {
		t.Fatal("think_twice widget missing")
	}
}

func itoa(v any) string {
	f, _ := v.(float64)
	return strconv.FormatInt(int64(f), 10)
}

// The buddy sees nothing beyond the shared item; their answer is visible
// only to the owner; strangers and other people get 404.
func TestThinkTwiceBuddySeesOnlyTheSharedItem(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "owner", nil)
	buddy := newPerson(t, s, "buddy", nil)
	stranger := newPerson(t, s, "stranger", nil)
	fr := owner.c.Do(t, http.MethodPost, "/friend-requests", map[string]any{"username": buddy.user}).Expect(t, http.StatusCreated).Data()
	buddy.c.Do(t, http.MethodPost, "/friend-requests/"+fr["id"].(string)+"/accept", nil).Expect(t, http.StatusOK)
	cats := ttCategories(t, owner.c)
	item := ttCreate(t, owner.c, map[string]any{"name": "Espresso machine", "price": "24999", "reason": "I drink a lot of coffee",
		"link_url": "https://shop.example.in/espresso", "category_id": cats["shopping"]})
	id := item["id"].(string)
	secret := ttCreate(t, owner.c, map[string]any{"name": "Secret thing", "price": "999"})

	ttExpectCode(t, owner.c.Do(t, http.MethodPost, "/think-twice/items/"+id+"/buddy", map[string]any{"version": 1, "buddy_user_id": stranger.id}),
		http.StatusUnprocessableEntity, "buddy_must_be_friend")
	asked := ttAct(t, owner.c, id, "buddy", map[string]any{"buddy_user_id": buddy.id})
	if b := ttMap(asked["buddy"]); b["status"] != "pending" || b["user_id"] != buddy.id || b["share_reason"] != false {
		t.Fatalf("asked = %v", asked["buddy"])
	}
	ttExpectCode(t, owner.c.Do(t, http.MethodPost, "/think-twice/items/"+id+"/buddy", map[string]any{"version": asked["version"],
		"buddy_user_id": buddy.id}), http.StatusConflict, "buddy_already_asked")
	s.RunJobs(t)
	n := ttNotifications(t, buddy.c, "think_twice_buddy_asked")
	if len(n) != 1 || n[0]["title"] != "Test owner wants your opinion on a purchase." || strings.Contains(n[0]["body"].(string), "Espresso") {
		t.Fatalf("buddy notification = %v", n)
	}
	reqs := buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests", nil).Expect(t, http.StatusOK).List()
	if len(reqs) != 1 {
		t.Fatalf("buddy requests = %v", reqs)
	}
	rq := reqs[0].(map[string]any)
	rid := rq["id"].(string)
	shared := ttMap(rq["item"])
	if shared["name"] != "Espresso machine" || money(shared, "price") != "24999.00" || shared["link_url"] != "https://shop.example.in/espresso" ||
		shared["reason"] != nil || rq["owner_display_name"] != "Test owner" {
		t.Fatalf("shared view = %v", rq)
	}
	for k := range shared {
		if k != "name" && k != "price" && k != "link_url" && k != "reason" {
			t.Fatalf("the buddy sees %s", k)
		}
	}
	for _, k := range []string{"category_id", "item_status", "impulse", "kept", "decision_price", "price_history", "wait_ends_at", "photo_file_id"} {
		if _, leaked := rq[k]; leaked {
			t.Fatalf("the buddy sees %s: %v", k, rq)
		}
	}
	// The buddy reaches nothing else of the owner's.
	for _, p := range []string{"/think-twice/items/" + id, "/think-twice/items/" + id + "/decision", "/think-twice/items/" + secret["id"].(string)} {
		buddy.c.Do(t, http.MethodGet, p, nil).Expect(t, http.StatusNotFound)
	}
	if l := buddy.c.Do(t, http.MethodGet, "/think-twice/items", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("buddy list = %v", l)
	}
	buddy.c.Do(t, http.MethodPost, "/think-twice/items/"+id+"/buy", map[string]any{"version": asked["version"], "confirm_impulse": true}).
		Expect(t, http.StatusNotFound)
	// Strangers and the owner cannot use the buddy endpoints for this request.
	for _, p := range []person{stranger, owner} {
		p.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+rid, nil).Expect(t, http.StatusNotFound)
		p.c.Do(t, http.MethodPost, "/think-twice/buddy-requests/"+rid+"/answer", map[string]any{"version": 1, "answer": "no"}).
			Expect(t, http.StatusNotFound)
	}
	// Sharing the why is the owner's choice: withdraw, ask again with it.
	asked = ttGet(t, owner.c, id)
	owner.c.Do(t, http.MethodDelete, "/think-twice/items/"+id+"/buddy?version="+itoa(asked["version"]), nil).Expect(t, http.StatusOK)
	buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+rid, nil).Expect(t, http.StatusNotFound)
	asked = ttAct(t, owner.c, id, "buddy", map[string]any{"buddy_user_id": buddy.id, "share_reason": true})
	rid = ttMap(asked["buddy"])["request_id"].(string)
	view := buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+rid, nil).Expect(t, http.StatusOK).Data()
	if ttMap(view["item"])["reason"] != "I drink a lot of coffee" {
		t.Fatalf("shared why = %v", view)
	}
	// The answer reaches the owner only, with a safe notification.
	ans := buddy.c.Do(t, http.MethodPost, "/think-twice/buddy-requests/"+rid+"/answer", map[string]any{"version": view["version"], "answer": "no",
		"comment": "You have one at work"}).Expect(t, http.StatusOK).Data()
	if ans["answer"] != "no" || ans["status"] != "answered" {
		t.Fatalf("answer = %v", ans)
	}
	if r := buddy.c.Do(t, http.MethodPost, "/think-twice/buddy-requests/"+rid+"/answer", map[string]any{"version": view["version"], "answer": "yes"}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale answer = %s", r.Raw)
	}
	s.RunJobs(t)
	on := ttNotifications(t, owner.c, "think_twice_buddy_answered")
	if len(on) != 1 || on[0]["title"] != "Test buddy answered your Think Twice question." {
		t.Fatalf("owner notification = %v", on)
	}
	ob := ttMap(ttGet(t, owner.c, id)["buddy"])
	if ob["answer"] != "no" || ob["comment"] != "You have one at work" || ob["display_name"] != "Test buddy" {
		t.Fatalf("owner's view of the answer = %v", ob)
	}
	dec := owner.c.Do(t, http.MethodGet, "/think-twice/items/"+id+"/decision", nil).Expect(t, http.StatusOK).Data()
	if ttMap(ttMap(dec["item"])["buddy"])["answer"] != "no" {
		t.Fatalf("decision screen buddy = %v", dec["item"])
	}
	// The owner's decision is not shown to the buddy.
	ttAct(t, owner.c, id, "buy", map[string]any{"confirm_impulse": true})
	after := buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+rid, nil).Expect(t, http.StatusOK).Data()
	if strings.Contains(string(buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+rid, nil).Raw), "bought") || after["status"] != "answered" {
		t.Fatalf("buddy sees the decision: %v", after)
	}
	// Removing an item withdraws its request; blocking hides it too.
	other := ttCreate(t, owner.c, map[string]any{"name": "Kettle", "price": "1200"})
	o := ttAct(t, owner.c, other["id"].(string), "buddy", map[string]any{"buddy_user_id": buddy.id})
	orid := ttMap(o["buddy"])["request_id"].(string)
	buddy.c.Do(t, http.MethodPost, "/think-twice/buddy-requests/"+orid+"/answer", map[string]any{"version": 1, "answer": "yes"}).Expect(t, http.StatusOK)
	owner.c.Do(t, http.MethodDelete, "/think-twice/items/"+other["id"].(string)+"?version="+itoa(o["version"]), nil).Expect(t, http.StatusOK)
	buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+orid, nil).Expect(t, http.StatusNotFound)
}

// Purchase matching (±10 %, category or merchant, 14 days), linking by hand
// or recording the expense, the regret check from the scheduler, regret
// history on the decision screen, stats and the Make waits longer offer
// that is applied only when tapped.
func TestThinkTwicePurchaseRegretAndStats(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { ttResetClock(s) })
	c, _ := s.Login(t, s.Register(t, "regretter"))
	cats := ttCategories(t, c)
	shopping := cats["shopping"]
	ist := ttIST(t)
	today := time.Now().In(ist).Format(day)
	acct := createAccount(t, c, map[string]any{"name": "Card", "account_type": "bank", "currency": "INR", "opening_balance": "500000"})["id"].(string)
	item := ttCreate(t, c, map[string]any{"name": "Running shoes", "price": "10000", "category_id": shopping, "merchant_name": "Stride",
		"link_url": "https://www.stridestore.in/p/9"})
	id := item["id"].(string)
	ttAct(t, c, id, "buy", map[string]any{"confirm_impulse": true})

	near := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "10900", "category_id": shopping, "local_date": today})
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "11200", "category_id": shopping, "local_date": today})          // > 10 %
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "10000", "category_id": cats["groceries"], "local_date": today}) // nothing in common
	byMerchant := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "9500", "category_id": cats["groceries"],
		"local_date": today, "description": "STRIDESTORE ONLINE"})
	matches := c.Do(t, http.MethodGet, "/think-twice/items/"+id+"/purchase-matches", nil).Expect(t, http.StatusOK).List()
	mids := map[string][]any{}
	for _, m := range matches {
		mids[m.(map[string]any)["transaction_id"].(string)] = m.(map[string]any)["reason_codes"].([]any)
	}
	if len(matches) != 2 || mids[near["id"].(string)] == nil || mids[byMerchant["id"].(string)] == nil {
		t.Fatalf("matches = %v", matches)
	}
	if rc := mids[byMerchant["id"].(string)]; len(rc) != 3 || rc[1] != "merchant_matches" {
		t.Fatalf("merchant match reasons = %v", rc)
	}
	linked := ttAct(t, c, id, "link", map[string]any{"transaction_id": near["id"]})
	if linked["linked_transaction_id"] != near["id"] {
		t.Fatalf("link = %v", linked)
	}
	if l := c.Do(t, http.MethodGet, "/think-twice/items/"+id+"/purchase-matches", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("matches once linked = %v", l)
	}
	second := ttCreate(t, c, map[string]any{"name": "Socks", "price": "10000", "category_id": shopping})
	ttAct(t, c, second["id"].(string), "buy", map[string]any{"confirm_impulse": true})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items/"+second["id"].(string)+"/link", map[string]any{
		"version": ttGet(t, c, second["id"].(string))["version"], "transaction_id": near["id"]}), http.StatusConflict, "transaction_already_linked")
	// Record the purchase instead: idempotent.
	k := key()
	pbody := map[string]any{"version": ttGet(t, c, second["id"].(string))["version"], "account_id": acct}
	rec := c.Do(t, http.MethodPost, "/think-twice/items/"+second["id"].(string)+"/purchase", pbody, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	again := c.Do(t, http.MethodPost, "/think-twice/items/"+second["id"].(string)+"/purchase", pbody, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["linked_transaction_id"] != rec["linked_transaction_id"] {
		t.Fatalf("purchase replay = %s", again.Raw)
	}
	tx := c.Do(t, http.MethodGet, "/transactions/"+rec["linked_transaction_id"].(string), nil).Expect(t, http.StatusOK).Data()
	if money(tx, "amount") != "10000.00" || ttMap(tx["category"])["id"] != shopping || tx["type"] != "expense" || tx["description"] != "Socks" {
		t.Fatalf("recorded purchase = %v", tx)
	}
	ttAct(t, c, second["id"].(string), "unlink", nil)

	// The regret check comes from the scheduler after 30 days, once.
	ttSetClock(s, time.Now().Add(29*24*time.Hour))
	ttScan(t, s)
	if n := ttNotifications(t, c, "think_twice_regret_check"); len(n) != 0 {
		t.Fatalf("regret check too early: %v", n)
	}
	ttSetClock(s, time.Now().Add(31*24*time.Hour))
	ttScan(t, s)
	ttScan(t, s)
	rn := ttNotifications(t, c, "think_twice_regret_check")
	if len(rn) != 2 || rn[0]["title"] != thinktwice.TitleRegret || !strings.HasPrefix(rn[0]["deep_link"].(string), "/think-twice/items/") {
		t.Fatalf("regret notifications = %v", rn)
	}
	ttResetClock(s)
	rv := ttAct(t, c, id, "review", map[string]any{"answer": "regret", "note": "Hurt my feet"})
	if rv["status"] != "reviewed" || ttMap(rv["review"])["answer"] != "regret" {
		t.Fatalf("review = %v", rv)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items/"+id+"/review", map[string]any{"version": rv["version"], "answer": "meh"}),
		http.StatusUnprocessableEntity, "invalid_status_transition")
	ttAct(t, c, second["id"].(string), "review", map[string]any{"answer": "worth_it"})

	// History on the decision screen from 3 reviews.
	probe := ttCreate(t, c, map[string]any{"name": "Jacket", "price": "4000", "category_id": shopping})
	if h := c.Do(t, http.MethodGet, "/think-twice/items/"+probe["id"].(string)+"/decision", nil).Expect(t, http.StatusOK).Data()["history"]; h != nil {
		t.Fatalf("history with 2 reviews = %v", h)
	}
	for i, a := range []string{"regret", "meh", "regret"} {
		x := ttCreate(t, c, map[string]any{"name": "Gadget " + string(rune('A'+i)), "price": "900", "category_id": shopping})
		ttAct(t, c, x["id"].(string), "buy", map[string]any{"confirm_impulse": true})
		ttAct(t, c, x["id"].(string), "review", map[string]any{"answer": a})
	}
	h := ttMap(c.Do(t, http.MethodGet, "/think-twice/items/"+probe["id"].(string)+"/decision", nil).Expect(t, http.StatusOK).Data()["history"])
	if h["reviews"] != 5.0 || h["regret"] != 3.0 || h["regret_rate_bp"] != 6000.0 {
		t.Fatalf("history = %v", h)
	}
	// Stats and the Make waits longer offer (applied only when tapped).
	st := ttStats(t, c)
	var shop map[string]any
	for _, x := range st["categories"].([]any) {
		if x.(map[string]any)["category_id"] == shopping {
			shop = x.(map[string]any)
		}
	}
	if shop["reviews"] != 5.0 || shop["regret_rate_bp"] != 6000.0 || shop["suggested_min_wait_hours"] != 336.0 ||
		shop["suggestion_rule_code"] != "five_reviews_longer_wait" {
		t.Fatalf("category stats = %v", shop)
	}
	if st["bought"] != 5.0 || st["impulse"] != 5.0 || st["average_wait_hours"] == nil {
		t.Fatalf("stats = %v", st)
	}
	if cw := c.Do(t, http.MethodGet, "/think-twice/settings", nil).Expect(t, http.StatusOK).Data()["category_waits"].([]any); len(cw) != 0 {
		t.Fatalf("an override was applied without a tap: %v", cw)
	}
	set := c.Do(t, http.MethodPut, "/think-twice/settings/category-waits/"+shopping, map[string]any{"min_wait_hours": 336, "source": "regret_suggestion"}).
		Expect(t, http.StatusOK).Data()
	if cw := set["category_waits"].([]any); len(cw) != 1 || ttMap(cw[0])["source"] != "regret_suggestion" || ttMap(cw[0])["min_wait_hours"] != 336.0 {
		t.Fatalf("applied suggestion = %v", cw)
	}
	if next := ttStats(t, c); ttMap(next["categories"].([]any)[0])["suggested_min_wait_hours"] != 672.0 {
		t.Fatalf("next suggestion = %v", next["categories"])
	}
	c.Do(t, http.MethodDelete, "/think-twice/settings/category-waits/"+shopping, nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodDelete, "/think-twice/settings/category-waits/"+shopping, nil).Expect(t, http.StatusNotFound)
}

// Fair use: 300 items waiting or ready to decide; the limit is published.
func TestThinkTwiceFairUseCap(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "hoarder"))
	if l := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); l["max_open_wishlist_items"] != 300.0 {
		t.Fatalf("limits = %v", l)
	}
	first := ttCreate(t, c, map[string]any{"name": "First", "price": "10"})
	var uid uuid.UUID
	ctx := context.Background()
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select user_id from wishlist_items where id = $1`, uuid.MustParse(first["id"].(string))).Scan(&uid)
	}); err != nil {
		t.Fatal(err)
	}
	s.Env.ExecWorker(t, `insert into wishlist_items (user_id, name, price_minor, added_price_minor, currency, wait_hours, wait_source, wait_ends_at)
		select $1, 'Filler ' || g, 100, 100, 'INR', 24, 'rule', now() + interval '1 day' from generate_series(1, 299) g`, uid)
	ttExpectCode(t, c.Do(t, http.MethodPost, "/think-twice/items", map[string]any{"name": "One too many", "price": "10"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "record_limit_reached")
	// Deciding frees a slot.
	ttAct(t, c, first["id"].(string), "buy", map[string]any{"confirm_impulse": true})
	ttCreate(t, c, map[string]any{"name": "Now it fits", "price": "10"})
}

// The data export carries every Think Twice record; account deletion
// removes the private records and closes the requests sent to the person.
func TestThinkTwiceExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "leaver", nil)
	buddy := newPerson(t, s, "pal", nil)
	fr := owner.c.Do(t, http.MethodPost, "/friend-requests", map[string]any{"username": buddy.user}).Expect(t, http.StatusCreated).Data()
	buddy.c.Do(t, http.MethodPost, "/friend-requests/"+fr["id"].(string)+"/accept", nil).Expect(t, http.StatusOK)
	item := ttCreate(t, owner.c, map[string]any{"name": "Drone", "price": "45000", "reason": "Photos"})
	ttAct(t, owner.c, item["id"].(string), "buddy", map[string]any{"buddy_user_id": buddy.id})
	// The leaver is also someone else's buddy.
	theirs := ttCreate(t, buddy.c, map[string]any{"name": "Guitar", "price": "8000"})
	tb := ttAct(t, buddy.c, theirs["id"].(string), "buddy", map[string]any{"buddy_user_id": owner.id})
	trid := ttMap(tb["buddy"])["request_id"].(string)
	ans := owner.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+trid, nil).Expect(t, http.StatusOK).Data()
	owner.c.Do(t, http.MethodPost, "/think-twice/buddy-requests/"+trid+"/answer", map[string]any{"version": ans["version"], "answer": "yes",
		"comment": "Go for it"}).Expect(t, http.StatusOK)
	pending := ttCreate(t, buddy.c, map[string]any{"name": "Amp", "price": "3000"})
	ttAct(t, buddy.c, pending["id"].(string), "buddy", map[string]any{"buddy_user_id": owner.id})
	shareURL := "/think-twice/items/" + theirs["id"].(string) + "/buddy/share-decision"
	buddy.c.Do(t, http.MethodPut, shareURL, map[string]any{"version": ttGet(t, buddy.c, theirs["id"].(string))["version"], "share_decision": true}).
		Expect(t, http.StatusOK)
	s.RunJobs(t)

	ageReauth(s, t)
	owner.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := owner.c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := owner.c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := owner.c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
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
	for name, want := range map[string]string{"wishlist_items.json": "Drone", "wishlist_price_history.json": "4500000",
		"wishlist_settings.json": "tiers", "wishlist_buddy_requests.json": buddy.id, "wishlist_buddy_answers.json": "Go for it",
		"wishlist_category_waits.json": "", "wishlist_purchase_matches.json": ""} {
		got, ok := files[name]
		if !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %q (want %q)", name, got, want)
		}
	}
	if strings.Contains(files["wishlist_buddy_answers.json"], "Guitar") {
		t.Fatal("the export carries someone else's item")
	}

	ageReauth(s, t)
	owner.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	owner.c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	uid := uuid.MustParse(owner.id)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for q, want := range map[string]int{
		`select count(*) from wishlist_items where user_id = $1`:                                                           0,
		`select count(*) from wishlist_price_points where user_id = $1`:                                                    0,
		`select count(*) from wishlist_settings where user_id = $1`:                                                        0,
		`select count(*) from wishlist_buddy_requests where owner_user_id = $1`:                                            0,
		`select count(*) from wishlist_buddy_requests where buddy_user_id = $1 and status = 'pending'`:                     0,
		`select count(*) from wishlist_buddy_requests where buddy_user_id = $1 and comment is not null`:                    0,
		`select count(*) from wishlist_buddy_requests where buddy_user_id = $1 and status = 'answered' and answer = 'yes'`: 1,
		`select count(*) from wishlist_buddy_requests where buddy_user_id = $1 and (not buddy_deleted or share_decision)`:  0,
		`select count(*) from wishlist_purchase_matches where user_id = $1`:                                                0,
	} {
		if n := workerCount(t, s, q, uid); n != want {
			t.Fatalf("%s = %d, want %d", q, n, want)
		}
	}
	// The other person keeps their item and the answer, from a deleted
	// member: party_kind deleted, no name.
	ob := ttMap(ttGet(t, buddy.c, theirs["id"].(string))["buddy"])
	if ob["answer"] != "yes" || ob["comment"] != nil || ob["party_kind"] != "deleted" || ob["display_name"] != nil {
		t.Fatalf("counterpart's view after deletion = %v", ob)
	}
	// Nobody is left to share the decision with: sharing reads false and
	// cannot be turned on again.
	if ob["share_decision"] != false || ob["shared_decision"] != nil {
		t.Fatalf("sharing with a deleted buddy = %v", ob)
	}
	ttExpectCode(t, buddy.c.Do(t, http.MethodPut, shareURL, map[string]any{"version": ttGet(t, buddy.c, theirs["id"].(string))["version"],
		"share_decision": true}), http.StatusUnprocessableEntity, "buddy_account_deleted")
}

// "Share my decision with {buddy}" (spec §4.6): off by default; the owner
// turns it on per request; the buddy then sees only waiting, bought or
// skipped and nothing else; turning it off hides it again. The buddy,
// strangers and stale versions cannot change it. The owner sees the buddy
// as party_kind named, montra_user once the name is hidden, never as
// display text from the server.
func TestThinkTwiceShareDecisionAndPartyKind(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { ttResetClock(s) })
	owner := newPerson(t, s, "decider", nil)
	buddy := newPerson(t, s, "confidant", nil)
	stranger := newPerson(t, s, "outsider", nil)
	fr := owner.c.Do(t, http.MethodPost, "/friend-requests", map[string]any{"username": buddy.user}).Expect(t, http.StatusCreated).Data()
	buddy.c.Do(t, http.MethodPost, "/friend-requests/"+fr["id"].(string)+"/accept", nil).Expect(t, http.StatusOK)
	item := ttCreate(t, owner.c, map[string]any{"name": "Camera", "price": "52000", "reason": "Travel photos"})
	id := item["id"].(string)
	shareURL := "/think-twice/items/" + id + "/buddy/share-decision"
	// Nobody asked yet: nothing to share.
	owner.c.Do(t, http.MethodPut, shareURL, map[string]any{"version": item["version"], "share_decision": true}).Expect(t, http.StatusNotFound)

	asked := ttAct(t, owner.c, id, "buddy", map[string]any{"buddy_user_id": buddy.id})
	b := ttMap(asked["buddy"])
	if b["share_decision"] != false || b["shared_decision"] != nil || b["party_kind"] != "named" || b["display_name"] != "Test confidant" {
		t.Fatalf("asked = %v", b)
	}
	rid := b["request_id"].(string)
	view := func() map[string]any {
		return buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+rid, nil).Expect(t, http.StatusOK).Data()
	}
	if v := view(); v["decision"] != nil || v["owner_party_kind"] != "named" || v["owner_display_name"] != "Test decider" {
		t.Fatalf("buddy view before sharing = %v", v)
	}
	share := func(on bool) *apitest.Response {
		return owner.c.Do(t, http.MethodPut, shareURL, map[string]any{"version": ttGet(t, owner.c, id)["version"], "share_decision": on})
	}
	// Only the owner, with the current version.
	for _, p := range []person{buddy, stranger} {
		p.c.Do(t, http.MethodPut, shareURL, map[string]any{"version": asked["version"], "share_decision": true}).Expect(t, http.StatusNotFound)
	}
	if r := owner.c.Do(t, http.MethodPut, shareURL, map[string]any{"version": 1, "share_decision": true}); r.Status != http.StatusConflict ||
		r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale share = %d %s", r.Status, r.Raw)
	}
	on := share(true).Expect(t, http.StatusOK).Data()
	if ob := ttMap(on["buddy"]); ob["share_decision"] != true || ob["shared_decision"] != "waiting" {
		t.Fatalf("shared = %v", ob)
	}
	if n := workerCount(t, s, `select count(*) from audit_events where entity_type = 'wishlist_buddy_request' and entity_id = $1
		and action = 'decision_shared'`, uuid.MustParse(rid)); n != 1 {
		t.Fatalf("decision_shared audit entries = %d", n)
	}
	v := view()
	if v["decision"] != "waiting" {
		t.Fatalf("buddy decision while waiting = %v", v)
	}
	// Only the decision: the request keeps its narrow shape.
	allowed := map[string]bool{"id": true, "owner_user_id": true, "owner_party_kind": true, "owner_display_name": true, "item": true,
		"decision": true, "status": true, "answer": true, "comment": true, "asked_at": true, "answered_at": true, "version": true}
	for k := range v {
		if !allowed[k] {
			t.Fatalf("the buddy sees %s: %v", k, v)
		}
	}
	for k := range ttMap(v["item"]) {
		if k != "name" && k != "price" && k != "link_url" && k != "reason" {
			t.Fatalf("the buddy sees item.%s", k)
		}
	}
	// Bought, then reviewed, shows as bought; nothing about the impulse flag
	// or the review.
	ttAct(t, owner.c, id, "buy", map[string]any{"confirm_impulse": true})
	if v := view(); v["decision"] != "bought" {
		t.Fatalf("buddy decision after buying = %v", v)
	}
	ttAct(t, owner.c, id, "review", map[string]any{"answer": "regret", "note": "Too heavy"})
	raw := string(buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+rid, nil).Expect(t, http.StatusOK).Raw)
	if !strings.Contains(raw, `"decision":"bought"`) || strings.Contains(raw, "regret") || strings.Contains(raw, "Too heavy") ||
		strings.Contains(raw, "impulse") || strings.Contains(raw, "reviewed") {
		t.Fatalf("buddy view after the review = %s", raw)
	}
	if l := buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests", nil).Expect(t, http.StatusOK).List(); len(l) != 1 ||
		ttMap(l[0])["decision"] != "bought" {
		t.Fatalf("buddy list = %v", l)
	}
	// Turning it off hides it again, in any status.
	off := share(false).Expect(t, http.StatusOK).Data()
	if ob := ttMap(off["buddy"]); ob["share_decision"] != false || ob["shared_decision"] != nil {
		t.Fatalf("unshared = %v", ob)
	}
	if v := view(); v["decision"] != nil {
		t.Fatalf("buddy still sees the decision: %v", v)
	}

	// Shared from the start, then skipped.
	lens := ttCreate(t, owner.c, map[string]any{"name": "Lens", "price": "900"})
	lid := lens["id"].(string)
	l := ttAct(t, owner.c, lid, "buddy", map[string]any{"buddy_user_id": buddy.id, "share_decision": true})
	lrid := ttMap(l["buddy"])["request_id"].(string)
	lv := func() map[string]any {
		return buddy.c.Do(t, http.MethodGet, "/think-twice/buddy-requests/"+lrid, nil).Expect(t, http.StatusOK).Data()
	}
	if lv()["decision"] != "waiting" {
		t.Fatalf("shared at ask time = %v", lv())
	}
	ttSetClock(s, time.Now().Add(25*time.Hour))
	if lv()["decision"] != "waiting" { // ready to decide is still "waiting" for the buddy
		t.Fatalf("ready to decide = %v", lv())
	}
	ttAct(t, owner.c, lid, "skip", nil)
	if lv()["decision"] != "skipped" {
		t.Fatalf("skipped = %v", lv())
	}
	ttResetClock(s)

	// Once they are no longer friends (and the buddy is not discoverable)
	// the buddy's name is hidden: party_kind montra_user, no display name.
	buddy.c.Do(t, http.MethodPatch, "/me", map[string]any{"discoverable_by_username": false}).Expect(t, http.StatusOK)
	owner.c.Do(t, http.MethodDelete, "/connections/"+buddy.id, nil).Expect(t, http.StatusOK)
	if ob := ttMap(ttGet(t, owner.c, id)["buddy"]); ob["party_kind"] != "montra_user" || ob["display_name"] != nil {
		t.Fatalf("hidden buddy = %v", ob)
	}
}

// Possible purchases are found by a job when expenses change or an item is
// bought or unlinked, never on read: the list badge and the widget count
// come from stored matches. The alert is safe text, sent once per match,
// and can be turned off; the badge shows either way. Recording a purchase
// is audited.
func TestThinkTwicePossiblePurchaseBadgeAndAlert(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "matcher"))
	other, _ := s.Login(t, s.Register(t, "nosy"))
	cats := ttCategories(t, c)
	shopping := cats["shopping"]
	today := time.Now().In(ttIST(t)).Format(day)
	acct := createAccount(t, c, map[string]any{"name": "Card", "account_type": "bank", "currency": "INR", "opening_balance": "500000"})["id"].(string)
	badges := func() map[string]float64 {
		out := map[string]float64{}
		for _, x := range c.Do(t, http.MethodGet, "/think-twice/items?tab=bought", nil).Expect(t, http.StatusOK).List() {
			m := x.(map[string]any)
			out[m["id"].(string)] = m["possible_purchases"].(float64)
		}
		return out
	}
	summary := func() float64 {
		return c.Do(t, http.MethodGet, "/think-twice/summary", nil).Expect(t, http.StatusOK).Data()["possible_purchases"].(float64)
	}
	alerts := func() []map[string]any { return ttNotifications(t, c, "think_twice_purchase_match") }

	// An expense recorded before the item is marked bought is found after
	// the buy (the buy asks for a run).
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "2050", "category_id": shopping, "local_date": today})
	kettle := ttCreate(t, c, map[string]any{"name": "Kettle", "price": "2000", "category_id": shopping})
	kid := kettle["id"].(string)
	ttAct(t, c, kid, "buy", map[string]any{"confirm_impulse": true})
	if badges()[kid] != 0 {
		t.Fatal("matched on read before the job ran")
	}
	s.RunJobs(t)
	if badges()[kid] != 1 || ttGet(t, c, kid)["possible_purchases"] != 1.0 || summary() != 1 {
		t.Fatalf("after the buy: badges %v, summary %v", badges(), summary())
	}
	if a := alerts(); len(a) != 1 || a[0]["title"] != thinktwice.TitlePossiblePurchase || a[0]["deep_link"] != "/think-twice/items/"+kid ||
		a[0]["entity_id"] != kid || strings.Contains(a[0]["body"].(string), "Kettle") {
		t.Fatalf("alert = %v", a)
	}

	// A new expense: the job runs (on transaction.created), not on read.
	blender := ttCreate(t, c, map[string]any{"name": "Blender", "price": "5000", "category_id": shopping})
	bid := blender["id"].(string)
	ttAct(t, c, bid, "buy", map[string]any{"confirm_impulse": true})
	s.RunJobs(t)
	exp := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "5200", "category_id": shopping, "local_date": today})
	if badges()[bid] != 0 {
		t.Fatal("matched on read before the job ran")
	}
	s.RunJobs(t)
	if badges()[bid] != 1 || summary() != 2 || len(alerts()) != 2 {
		t.Fatalf("after the expense: badges %v, summary %v, alerts %d", badges(), summary(), len(alerts()))
	}
	// More changes re-run the job; the same match never alerts twice.
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "100", "category_id": cats["groceries"], "local_date": today})
	createTx(t, c, map[string]any{"type": "income", "account_id": acct, "amount": "100", "local_date": today})
	s.RunJobs(t)
	if len(alerts()) != 2 || badges()[bid] != 1 {
		t.Fatalf("after unrelated changes: alerts %d, badges %v", len(alerts()), badges())
	}
	// Voiding the expense hides the badge at once; restoring brings it back.
	c.Do(t, http.MethodDelete, "/transactions/"+exp["id"].(string), nil).Expect(t, http.StatusOK)
	if badges()[bid] != 0 || summary() != 1 {
		t.Fatalf("after voiding: badges %v", badges())
	}
	c.Do(t, http.MethodPost, "/transactions/"+exp["id"].(string)+"/restore", nil).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if badges()[bid] != 1 || len(alerts()) != 2 {
		t.Fatalf("after restoring: badges %v, alerts %d", badges(), len(alerts()))
	}
	// Linking clears it; unlinking brings it back without a new alert.
	ttAct(t, c, bid, "link", map[string]any{"transaction_id": exp["id"]})
	if badges()[bid] != 0 || summary() != 1 {
		t.Fatalf("after linking: badges %v", badges())
	}
	ttAct(t, c, bid, "unlink", nil)
	s.RunJobs(t)
	if badges()[bid] != 1 || len(alerts()) != 2 {
		t.Fatalf("after unlinking: badges %v, alerts %d", badges(), len(alerts()))
	}
	// Recording the purchase links it and is audited.
	rec := c.Do(t, http.MethodPost, "/think-twice/items/"+kid+"/purchase", map[string]any{"version": ttGet(t, c, kid)["version"], "account_id": acct},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	if rec["possible_purchases"] != 0.0 {
		t.Fatalf("recorded purchase = %v", rec)
	}
	if n := workerCount(t, s, `select count(*) from audit_events where entity_type = 'wishlist_item' and entity_id = $1 and action = 'purchase_recorded'
		and changes->>'transaction_id' = $2`, uuid.MustParse(kid), rec["linked_transaction_id"]); n != 1 {
		t.Fatalf("purchase_recorded audit entries = %d", n)
	}

	// Opt out: the badge still shows, no alert.
	st := c.Do(t, http.MethodGet, "/think-twice/settings", nil).Expect(t, http.StatusOK).Data()
	if st["purchase_match_alerts"] != true {
		t.Fatalf("alerts default = %v", st)
	}
	tiers := []any{}
	for _, x := range st["tiers"].([]any) {
		tr := x.(map[string]any)
		tiers = append(tiers, map[string]any{"min_amount": money(tr, "min_amount"), "wait_hours": tr["wait_hours"]})
	}
	st = c.Do(t, http.MethodPut, "/think-twice/settings", map[string]any{"version": st["version"], "tiers": tiers, "regret_check_days": 30,
		"purchase_match_alerts": false}).Expect(t, http.StatusOK).Data()
	if st["purchase_match_alerts"] != false {
		t.Fatalf("alerts off = %v", st)
	}
	// Leaving it out keeps it.
	st = c.Do(t, http.MethodPut, "/think-twice/settings", map[string]any{"version": st["version"], "tiers": tiers, "regret_check_days": 30}).
		Expect(t, http.StatusOK).Data()
	if st["purchase_match_alerts"] != false {
		t.Fatalf("alerts after a save without the field = %v", st)
	}
	mixer := ttCreate(t, c, map[string]any{"name": "Mixer", "price": "7000", "category_id": shopping})
	mid := mixer["id"].(string)
	ttAct(t, c, mid, "buy", map[string]any{"confirm_impulse": true})
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "7000", "category_id": shopping, "local_date": today})
	s.RunJobs(t)
	if badges()[mid] != 1 || len(alerts()) != 2 {
		t.Fatalf("opted out: badges %v, alerts %d", badges(), len(alerts()))
	}
	// Someone else's items and matches stay invisible.
	other.Do(t, http.MethodGet, "/think-twice/items/"+mid, nil).Expect(t, http.StatusNotFound)
	if n := other.Do(t, http.MethodGet, "/think-twice/summary", nil).Expect(t, http.StatusOK).Data()["possible_purchases"]; n != 0.0 {
		t.Fatalf("stranger summary = %v", n)
	}
}

// Photos: a wishlist_photo must be ready and the caller's own; a photo that
// records where it was taken is refused at upload (location_metadata).
func TestThinkTwicePhotoUpload(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "snapper"))
	other, _ := s.Login(t, s.Register(t, "lurker"))
	gps := gpsJPEG(t)
	expectDetail(t, putContent(t, c, intentFor(t, c, "wishlist_photo", "geo.jpg", gps), gps), http.StatusUnprocessableEntity, "location_metadata")
	photo := uploadFile(t, c, "wishlist_photo", "watch.png", "image/png", mediaPNG(t, 12, 8))
	item := ttCreate(t, c, map[string]any{"name": "Watch", "price": "3000", "photo_file_id": photo})
	if item["photo_file_id"] != photo {
		t.Fatalf("item photo = %v", item["photo_file_id"])
	}
	// Someone else's photo, a file of another purpose and an unknown file are refused.
	theirs := uploadFile(t, other, "wishlist_photo", "theirs.png", "image/png", mediaPNG(t, 4, 4))
	doc := uploadFile(t, c, "owned_item_photo", "fridge.png", "image/png", mediaPNG(t, 4, 4))
	for _, f := range []string{theirs, doc, uuid.NewString()} {
		gfField(t, c.Do(t, http.MethodPost, "/think-twice/items", map[string]any{"name": "X", "price": "10", "photo_file_id": f},
			"Idempotency-Key", key()), "body.photo_file_id")
	}
	// Replacing and clearing the photo.
	next := uploadFile(t, c, "wishlist_photo", "watch2.png", "image/png", mediaPNG(t, 6, 6))
	up := c.Do(t, http.MethodPatch, "/think-twice/items/"+item["id"].(string), map[string]any{"version": item["version"], "photo_file_id": next}).
		Expect(t, http.StatusOK).Data()
	if up["photo_file_id"] != next {
		t.Fatalf("replaced photo = %v", up["photo_file_id"])
	}
	cl := c.Do(t, http.MethodPatch, "/think-twice/items/"+item["id"].(string), map[string]any{"version": up["version"], "clear": []string{"photo_file_id"}}).
		Expect(t, http.StatusOK).Data()
	if cl["photo_file_id"] != nil {
		t.Fatalf("cleared photo = %v", cl["photo_file_id"])
	}
}

// The matching job is bounded: one run watches at most the 100 newest
// bought items without a linked purchase, bought in the last 60 days. An
// item bought earlier is no longer watched and its stored match stops
// showing; each match found alerts once.
func TestThinkTwicePurchaseMatchingIsBounded(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "bulkbuyer")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	cats := ttCategories(t, c)
	shopping := uuid.MustParse(cats["shopping"])
	ist := ttIST(t)
	today := time.Now().In(ist)
	acct := createAccount(t, c, map[string]any{"name": "Card", "account_type": "bank", "currency": "INR", "opening_balance": "500000",
		"opening_date": today.AddDate(0, 0, -90).Format(day)})["id"].(string)
	// 101 items bought in the last two hours (bulk 1 newest, bulk 101
	// oldest) and one bought 61 days ago, all for ₹1,000 in Shopping.
	s.Env.ExecWorker(t, `insert into wishlist_items (user_id, name, price_minor, added_price_minor, currency, category_id, status, wait_hours,
		wait_source, wait_ends_at, decided_at, decision_price_minor, bought_at)
		select $1, 'Bulk ' || g, 100000, 100000, 'INR', $2, 'bought', 24, 'rule', now() - interval '1 day', now() - g * interval '1 minute',
		       100000, now() - g * interval '1 minute'
		from generate_series(1, 101) g`, uid, shopping)
	old := uuid.New()
	s.Env.ExecWorker(t, `insert into wishlist_items (id, user_id, name, price_minor, added_price_minor, currency, category_id, status, wait_hours,
		wait_source, wait_ends_at, decided_at, decision_price_minor, bought_at)
		values ($1, $2, 'Old', 100000, 100000, 'INR', $3, 'bought', 24, 'rule', now() - interval '62 days', now() - interval '61 days',
		        100000, now() - interval '61 days')`, old, uid, shopping)
	// An expense from back then, once stored as the old item's match.
	oldTx := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "1000", "category_id": cats["shopping"],
		"local_date": today.AddDate(0, 0, -60).Format(day)})["id"].(string)
	s.Env.ExecWorker(t, `insert into wishlist_purchase_matches (item_id, user_id, transaction_id, reason_codes) values ($1,$2,$3,'{same_category}')`,
		old, uid, uuid.MustParse(oldTx))
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "1000", "category_id": cats["shopping"], "local_date": today.Format(day)})
	s.RunJobs(t)

	if n := workerCount(t, s, `select count(distinct item_id) from wishlist_purchase_matches where user_id = $1 and still_matches and item_id <> $2`,
		uid, old); n != 100 {
		t.Fatalf("items matched in one run = %d, want 100", n)
	}
	if n := workerCount(t, s, `select count(*) from wishlist_purchase_matches m join wishlist_items i on i.id = m.item_id
		where i.user_id = $1 and i.name = 'Bulk 101'`, uid); n != 0 {
		t.Fatalf("the 101st item was matched (%d)", n)
	}
	if n := workerCount(t, s, `select count(*) from wishlist_purchase_matches where item_id = $1 and still_matches`, old); n != 0 {
		t.Fatal("an item bought more than 60 days ago still shows a possible purchase")
	}
	if ttGet(t, c, old.String())["possible_purchases"] != 0.0 {
		t.Fatal("the old item's badge still shows")
	}
	alerts := func() int {
		return workerCount(t, s, `select count(*) from notifications where user_id = $1 and event_type = 'think_twice_purchase_match'`, uid)
	}
	if n := alerts(); n != 100 {
		t.Fatalf("alerts = %d, want one per item matched", n)
	}
	// Another run finds the same matches: no new alert.
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "1", "category_id": cats["groceries"], "local_date": today.Format(day)})
	s.RunJobs(t)
	if n := alerts(); n != 100 {
		t.Fatalf("alerts after another run = %d", n)
	}
}
