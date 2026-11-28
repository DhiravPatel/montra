package api_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// Quick Add (docs/WAVE4_FEATURES.md §3, ADR-071): a one-tap transaction is
// an ordinary transaction (equal to a hand-made one field for field, with
// the rules, automation, duplicate hints and budgets of one), a double tap
// records once, Undo is the void and restores the budget, a template whose
// references went away needs fixing, pins are versioned and limited to 8
// under competing edits, suggestions follow the stated rule exactly, and
// everything is private (404), capped, exported and deleted.

// qaDo performs a request and honours Retry-After on 429 (the write policy
// allows a burst of 40).
func qaDo(t *testing.T, c *apitest.Client, method, path string, body any, headers ...string) *apitest.Response {
	t.Helper()
	for i := 0; ; i++ {
		r := c.Do(t, method, path, body, headers...)
		if r.Status != http.StatusTooManyRequests || i >= 20 {
			return r
		}
		secs, err := strconv.Atoi(r.Headers.Get("Retry-After"))
		if err != nil || secs < 1 {
			secs = 1
		}
		time.Sleep(time.Duration(secs) * time.Second)
	}
}

func qaToday(t *testing.T) time.Time {
	t.Helper()
	n := time.Now().In(ttIST(t))
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func qaAccount(t *testing.T, c *apitest.Client, name, cur string) string {
	t.Helper()
	return qaDo(t, c, http.MethodPost, "/accounts", map[string]any{"name": name, "account_type": "bank", "currency": cur, "opening_balance": "100000",
		"opening_date": qaToday(t).AddDate(0, 0, -120).Format(day)}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
}

func qaCreate(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	return qaDo(t, c, http.MethodPost, "/quick-add/templates", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func qaGet(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/quick-add/templates/"+id, nil).Expect(t, http.StatusOK).Data()
}

func qaUse(t *testing.T, c *apitest.Client, id string, body map[string]any) *apitest.Response {
	t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	return qaDo(t, c, http.MethodPost, "/quick-add/templates/"+id+"/use", body, "Idempotency-Key", key())
}

func qaList(t *testing.T, c *apitest.Client, query string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/quick-add/templates"+query, nil).Expect(t, http.StatusOK).Data()
}

func qaFavourites(t *testing.T, c *apitest.Client) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/quick-add/favourites", nil).Expect(t, http.StatusOK).Data()
}

// qaProblems lists a template's problems as "field:code".
func qaProblems(tpl map[string]any) []string {
	out := []string{}
	for _, p := range tpl["problems"].([]any) {
		out = append(out, ttMap(p)["field"].(string)+":"+ttMap(p)["code"].(string))
	}
	return out
}

func qaBudgetSpent(t *testing.T, s *apitest.Server, c *apitest.Client, id string) string {
	t.Helper()
	s.RunJobs(t)
	return money(ttMap(c.Do(t, http.MethodGet, "/budgets/"+id, nil).Expect(t, http.StatusOK).Data()["progress"]), "spent")
}

// qaComparable strips what two separately created transactions can never
// share: their identity and their instants.
func qaComparable(tx map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range tx {
		switch k {
		case "id", "occurred_at", "posted_at", "created_at", "updated_at":
		default:
			out[k] = v
		}
	}
	return out
}

// W4 §3 R1 and acceptance: one tap creates exactly one transaction equal
// to creating it by hand with the same fields; it runs category rules and
// Automation Rules, gets duplicate hints and counts in budgets; a double
// tap records once; Undo voids it and the budget returns to its figure.
func TestQuickAddOneTapEqualsHandMade(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "quicktap"))
	acct := qaAccount(t, c, "Bank", "INR")
	food := cashCategory(t, c, "food_dining")
	pm := c.Do(t, http.MethodPost, "/payment-methods", map[string]any{"kind": "upi", "label": "GPay"}).Expect(t, http.StatusCreated).Data()["id"].(string)
	daily, auto := autoTag(t, c, "Daily"), autoTag(t, c, "Automated")
	// An Automation Rule that must run on both: description contains "chai" → add a tag.
	autoRule(t, c, map[string]any{"name": "Tag chai", "conditions": []any{autoCond("description", "contains", "text", "chai")},
		"actions": []any{autoAct("add_tags", "tag_ids", []string{auto})}})
	budget := c.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Monthly", "budget_type": "total", "period": "monthly",
		"currency": "INR", "limit": "50000", "alert_forecast": false}).Expect(t, http.StatusCreated).Data()["id"].(string)

	tpl := qaCreate(t, c, map[string]any{"name": "Morning chai", "type": "expense", "account_id": acct, "category_id": food,
		"merchant_name": "Chai Point", "payment_method_id": pm, "tag_ids": []string{daily}, "description": "Morning chai",
		"notes": "Counter near the office", "amount": "45.50"})
	if tpl["state"] != "ready" || tpl["one_tap"] != true || money(tpl, "amount") != "45.50" || tpl["currency"] != "INR" ||
		len(tpl["needs_input"].([]any)) != 0 || tpl["usage_count"] != 0.0 || tpl["pinned"] != false {
		t.Fatalf("template = %v", tpl)
	}
	merchant := ttMap(tpl["merchant"])["id"].(string)
	id := tpl["id"].(string)

	// The hand-made transaction, with the same fields.
	hand := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "45.50", "category_id": food, "merchant_id": merchant,
		"payment_method_id": pm, "tag_ids": []string{daily}, "description": "Morning chai", "notes": "Counter near the office"})
	before := qaBudgetSpent(t, s, c, budget)
	if before != "45.50" || balance(t, c, acct) != "99954.50" {
		t.Fatalf("before the tap: spent %s balance %s", before, balance(t, c, acct))
	}

	k := key()
	first := c.Do(t, http.MethodPost, "/quick-add/templates/"+id+"/use", map[string]any{}, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	res := first.Data()
	tapped := ttMap(res["transaction"])
	if !reflect.DeepEqual(qaComparable(tapped), qaComparable(hand)) {
		t.Fatalf("one tap differs from hand-made:\n tap  %v\n hand %v", qaComparable(tapped), qaComparable(hand))
	}
	if tapped["source"] != "manual" || tapped["local_date"] != qaToday(t).Format(day) || len(autoTagIDs(tapped)) != 2 || res["transfer"] != nil {
		t.Fatalf("tapped = %v", tapped)
	}
	// Stored and read back, it is still equal (the automation tag included).
	if got, want := qaComparable(autoTx(t, c, tapped["id"].(string))), qaComparable(autoTx(t, c, hand["id"].(string))); !reflect.DeepEqual(got, want) {
		t.Fatalf("read back differs:\n tap  %v\n hand %v", got, want)
	}
	// Automation history and the transaction's own history are the same shape.
	if h := autoHistory(t, c, tapped["id"].(string)); len(h) != 1 || h[0]["rule_name"] != "Tag chai" || h[0]["trigger"] != "created" {
		t.Fatalf("automation history of the tap = %v", h)
	}
	actions := func(txID string) []string {
		return ids(c.Do(t, http.MethodGet, "/transactions/"+txID+"/audit", nil).Expect(t, http.StatusOK).List(), "action")
	}
	if got, want := actions(tapped["id"].(string)), actions(hand["id"].(string)); !reflect.DeepEqual(got, want) || len(got) == 0 {
		t.Fatalf("audit of the tap %v, of the hand-made %v", got, want)
	}
	// Duplicate hints behave as for a hand-made one: it names the earlier transaction.
	dups := res["possible_duplicates"].([]any)
	if len(dups) != 1 || ttMap(dups[0])["transaction_id"] != hand["id"] {
		t.Fatalf("possible_duplicates = %v", dups)
	}
	if after := ttMap(res["template"]); after["usage_count"] != 1.0 || after["last_used_at"] == nil || after["version"] != tpl["version"] {
		t.Fatalf("template after use = %v", after)
	}

	// A double tap (same key) records once.
	again := c.Do(t, http.MethodPost, "/quick-add/templates/"+id+"/use", map[string]any{}, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || ttMap(again.Data()["transaction"])["id"] != tapped["id"] {
		t.Fatalf("replay = %v %s", again.Headers, again.Raw)
	}
	if n := len(c.Do(t, http.MethodGet, "/transactions?type=expense", nil).Expect(t, http.StatusOK).List()); n != 2 {
		t.Fatalf("%d expenses after a double tap, want 2 (hand-made + one tap)", n)
	}
	if qaGet(t, c, id)["usage_count"] != 1.0 {
		t.Fatal("a replay counted a second use")
	}
	// The same key for a different request is refused.
	if r := c.Do(t, http.MethodPost, "/quick-add/templates/"+id+"/use", map[string]any{"amount": "1"}, "Idempotency-Key", k); r.ErrorCode() != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("key reused with another body: %s", r.Raw)
	}

	// It counts in the budget and the balance; Undo (the void) restores both.
	if got := qaBudgetSpent(t, s, c, budget); got != "91.00" || balance(t, c, acct) != "99909.00" {
		t.Fatalf("after the tap: spent %s balance %s", got, balance(t, c, acct))
	}
	c.Do(t, http.MethodDelete, "/transactions/"+tapped["id"].(string), nil).Expect(t, http.StatusOK)
	if got := qaBudgetSpent(t, s, c, budget); got != before || balance(t, c, acct) != "99954.50" {
		t.Fatalf("after Undo: spent %s (want %s) balance %s", got, before, balance(t, c, acct))
	}
	if autoTx(t, c, tapped["id"].(string))["status"] != "voided" {
		t.Fatal("Undo must void the transaction")
	}

	// A category rule runs on a one-tap add exactly as on a hand-made one.
	c.Do(t, http.MethodPost, "/category-rules", map[string]any{"name": "Tea", "match_field": "description", "match_type": "contains",
		"pattern": "tea stall", "set_category_id": food}).Expect(t, http.StatusCreated)
	bare := qaCreate(t, c, map[string]any{"name": "Tea", "type": "expense", "account_id": acct, "description": "Tea stall", "amount": "20"})
	if got := ttMap(qaUse(t, c, bare["id"].(string), nil).Expect(t, http.StatusCreated).Data()["transaction"]); autoCategoryOf(got) != food {
		t.Fatalf("category rule did not run on the tap: %v", got["category"])
	}
}

// W4 §3 R2: a template that points at an archived account, a deleted
// category or a removed payment method needs fixing, cannot be used, still
// shows its valid parts, and is fixed by an edit. A template without an
// amount asks for it.
func TestQuickAddNeedsFixingAndAmountAtUse(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "quickfix"))
	acct, spare := qaAccount(t, c, "Bank", "INR"), qaAccount(t, c, "Spare", "INR")
	food := cashCategory(t, c, "food_dining")
	custom := c.Do(t, http.MethodPost, "/categories", map[string]any{"name": "Canteen", "kind": "expense"}).Expect(t, http.StatusCreated).Data()["id"].(string)
	pm := c.Do(t, http.MethodPost, "/payment-methods", map[string]any{"kind": "upi", "label": "GPay"}).Expect(t, http.StatusCreated).Data()["id"].(string)
	tag := autoTag(t, c, "Office")

	tpl := qaCreate(t, c, map[string]any{"name": "Lunch", "type": "expense", "account_id": acct, "category_id": custom,
		"merchant_name": "Canteen", "payment_method_id": pm, "tag_ids": []string{tag}})
	id := tpl["id"].(string)
	// No amount: the amount is asked at use time.
	if tpl["one_tap"] != false || !reflect.DeepEqual(tpl["needs_input"], []any{"amount"}) || tpl["amount"] != nil {
		t.Fatalf("amountless template = %v", tpl)
	}
	r := qaUse(t, c, id, nil)
	ttExpectCode(t, r, http.StatusUnprocessableEntity, "template_amount_required")
	used := ttMap(qaUse(t, c, id, map[string]any{"amount": "120"}).Expect(t, http.StatusCreated).Data()["transaction"])
	if money(used, "amount") != "120.00" || autoCategoryOf(used) != custom {
		t.Fatalf("use with an amount = %v", used)
	}
	// A template with its own amount refuses another one.
	fixed := qaCreate(t, c, map[string]any{"name": "Fixed", "type": "expense", "account_id": acct, "amount": "10"})
	if r := qaUse(t, c, fixed["id"].(string), map[string]any{"amount": "11"}); r.Status != http.StatusUnprocessableEntity || r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("amount override: %s", r.Raw)
	}

	// Remove the payment method (unused: deleted), the tag and the category, archive the account.
	c.Do(t, http.MethodDelete, "/payment-methods/"+pm, nil).Expect(t, http.StatusOK) // used by one transaction: archived
	got := qaGet(t, c, id)
	if got["state"] != "needs_fixing" || !reflect.DeepEqual(qaProblems(got), []string{"payment_method:payment_method_unavailable"}) ||
		got["payment_method"] != nil || got["category"] == nil || got["merchant"] == nil || len(got["tags"].([]any)) != 1 || got["one_tap"] != false {
		t.Fatalf("after removing the payment method = %v", got)
	}
	r = qaUse(t, c, id, map[string]any{"amount": "120"})
	ttExpectCode(t, r, http.StatusUnprocessableEntity, "template_needs_fixing")
	params := ttMap(ttMap(ttMap(r.Body["error"])["details"].([]any)[0])["params"])
	if params["problems"] != "payment_method_unavailable" || params["fields"] != "payment_method" {
		t.Fatalf("needs-fixing params = %v", params)
	}
	c.Do(t, http.MethodDelete, "/tags/"+tag, nil).Expect(t, http.StatusOK)
	// The category is used by a transaction: archive it. (An unused one can be deleted outright; both need fixing.)
	c.Do(t, http.MethodPost, "/categories/"+custom+"/archive", nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/accounts/"+acct+"/archive", nil).Expect(t, http.StatusOK)
	got = qaGet(t, c, id)
	want := []string{"account:account_inactive", "category:category_unavailable", "payment_method:payment_method_unavailable", "tags:tag_unavailable"}
	if !reflect.DeepEqual(qaProblems(got), want) || got["category"] != nil || len(got["tags"].([]any)) != 0 || got["merchant"] == nil ||
		ttMap(got["account"])["id"] != acct {
		t.Fatalf("problems = %v, template %v", qaProblems(got), got)
	}
	// The list and the favourites carry the same coded state.
	for _, x := range qaList(t, c, "")["templates"].([]any) {
		if m := ttMap(x); m["id"] == id && m["state"] != "needs_fixing" {
			t.Fatalf("list state = %v", m["state"])
		}
	}
	// A deleted (never used) category is also "unavailable".
	unused := c.Do(t, http.MethodPost, "/categories", map[string]any{"name": "Temp", "kind": "expense"}).Expect(t, http.StatusCreated).Data()["id"].(string)
	gone := qaCreate(t, c, map[string]any{"name": "Gone", "type": "expense", "account_id": spare, "category_id": unused, "amount": "5"})
	c.Do(t, http.MethodDelete, "/categories/"+unused, nil).Expect(t, http.StatusOK)
	if p := qaProblems(qaGet(t, c, gone["id"].(string))); !reflect.DeepEqual(p, []string{"category:category_unavailable"}) {
		t.Fatalf("deleted category problems = %v", p)
	}
	ttExpectCode(t, qaUse(t, c, gone["id"].(string), nil), http.StatusUnprocessableEntity, "template_needs_fixing")

	// An edit that leaves a broken reference is refused; a stale version too.
	if r := c.Do(t, http.MethodPatch, "/quick-add/templates/"+id, map[string]any{"version": got["version"], "name": "Lunch 2"}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("rename without fixing: %s", r.Raw)
	}
	fix := map[string]any{"version": got["version"], "account_id": spare, "category_id": food, "clear": []string{"payment_method_id"}, "tag_ids": []string{},
		"amount": "150"}
	if r := c.Do(t, http.MethodPatch, "/quick-add/templates/"+id, map[string]any{"version": 99, "account_id": spare}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale edit: %s", r.Raw)
	}
	fixedTpl := c.Do(t, http.MethodPatch, "/quick-add/templates/"+id, fix).Expect(t, http.StatusOK).Data()
	if fixedTpl["state"] != "ready" || fixedTpl["one_tap"] != true || len(fixedTpl["problems"].([]any)) != 0 ||
		fixedTpl["version"].(float64) != got["version"].(float64)+1 || ttMap(fixedTpl["account"])["id"] != spare {
		t.Fatalf("fixed = %v", fixedTpl)
	}
	if tx := ttMap(qaUse(t, c, id, nil).Expect(t, http.StatusCreated).Data()["transaction"]); tx["account_id"] != spare || money(tx, "amount") != "150.00" ||
		autoCategoryOf(tx) != food || tx["payment_method_id"] != nil {
		t.Fatalf("use after fixing = %v", tx)
	}
	// Sending and clearing the same field is refused; secrets never enter a template.
	if r := c.Do(t, http.MethodPatch, "/quick-add/templates/"+id, map[string]any{"version": fixedTpl["version"], "category_id": food,
		"clear": []string{"category_id"}}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("send and clear: %s", r.Raw)
	}
	bad := qaDo(t, c, http.MethodPost, "/quick-add/templates", map[string]any{"name": "Card", "type": "expense", "account_id": spare,
		"notes": "card 4111 1111 1111 1111 cvv 123"}, "Idempotency-Key", key())
	ttExpectCode(t, bad, http.StatusUnprocessableEntity, "contains_secret")
	// A category of the wrong kind, and transfer-only or expense-only fields, are refused.
	salary := cashCategory(t, c, "salary")
	for _, body := range []map[string]any{
		{"name": "X", "type": "expense", "account_id": spare, "category_id": salary},
		{"name": "X", "type": "expense", "account_id": spare, "to_account_id": acct},
		{"name": "X", "type": "transfer", "account_id": spare},
		{"name": "X", "type": "transfer", "account_id": spare, "to_account_id": spare},
		{"name": "   ", "type": "expense", "account_id": spare},
	} {
		if r := qaDo(t, c, http.MethodPost, "/quick-add/templates", body, "Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("accepted %v: %s", body, r.Raw)
		}
	}
	// A template cannot be created on an archived account.
	ttExpectCode(t, qaDo(t, c, http.MethodPost, "/quick-add/templates", map[string]any{"name": "Old", "type": "expense", "account_id": acct},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "account_inactive")
}

// Acceptance: reorder and pin limits hold under concurrent edits (versions).
func TestQuickAddPinsAreVersionedAndLimited(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "quickpins"))
	acct := qaAccount(t, c, "Bank", "INR")
	var all []string
	for i := 0; i < 10; i++ {
		all = append(all, qaCreate(t, c, map[string]any{"name": "T" + strconv.Itoa(i), "type": "expense", "account_id": acct, "amount": "10"})["id"].(string))
	}
	list := qaList(t, c, "")
	if list["pins_version"] != 1.0 || list["max_pins"] != 8.0 || list["max_templates"] != 100.0 || len(list["templates"].([]any)) != 10 {
		t.Fatalf("list = %v", list)
	}
	pinned := func() []string {
		t.Helper()
		f := qaFavourites(t, c)["favourites"].([]any)
		for i, x := range f {
			if ttMap(x)["pinned_position"] != float64(i+1) {
				t.Fatalf("favourite %d has position %v", i, ttMap(x)["pinned_position"])
			}
		}
		return ids(f, "id")
	}
	put := func(version any, order []string) *apitest.Response {
		return qaDo(t, c, http.MethodPut, "/quick-add/pins", map[string]any{"pins_version": version, "template_ids": order})
	}
	// More than 8 is refused; each template once.
	ttExpectCode(t, put(1, all[:9]), http.StatusUnprocessableEntity, "pin_limit_reached")
	if r := put(1, []string{all[0], all[0]}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate ids: %s", r.Raw)
	}
	v := put(1, all[:7]).Expect(t, http.StatusOK).Data()["pins_version"]
	if v != 2.0 || !reflect.DeepEqual(pinned(), all[:7]) {
		t.Fatalf("after the first set: version %v pins %v", v, pinned())
	}
	// A stale version is refused and changes nothing.
	if r := put(1, all[:2]); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale reorder: %s", r.Raw)
	}
	if r := qaDo(t, c, http.MethodPost, "/quick-add/templates/"+all[7]+"/pin", map[string]any{"pins_version": 1}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale pin: %s", r.Raw)
	}
	if !reflect.DeepEqual(pinned(), all[:7]) {
		t.Fatalf("a refused edit changed the pins: %v", pinned())
	}

	// Two competing pins with the same version, 7 already pinned: exactly one
	// wins, the other gets 409, and there are 8 favourites, not 9.
	race := func(calls ...func() *apitest.Response) (okN, conflictN int, winner int) {
		t.Helper()
		out := make([]*apitest.Response, len(calls))
		var wg sync.WaitGroup
		for i, call := range calls {
			wg.Add(1)
			go func() {
				defer wg.Done()
				out[i] = call()
			}()
		}
		wg.Wait()
		winner = -1
		for i, r := range out {
			switch {
			case r.Status == http.StatusOK:
				okN++
				winner = i
			case r.ErrorCode() == "VERSION_CONFLICT":
				conflictN++
			default:
				t.Fatalf("competing edit %d: %d %s", i, r.Status, r.Raw)
			}
		}
		return okN, conflictN, winner
	}
	okN, conflictN, _ := race(
		func() *apitest.Response {
			return c.Do(t, http.MethodPost, "/quick-add/templates/"+all[7]+"/pin", map[string]any{"pins_version": 2})
		},
		func() *apitest.Response {
			return c.Do(t, http.MethodPost, "/quick-add/templates/"+all[8]+"/pin", map[string]any{"pins_version": 2})
		},
		func() *apitest.Response {
			return c.Do(t, http.MethodPost, "/quick-add/templates/"+all[9]+"/pin", map[string]any{"pins_version": 2})
		})
	if okN != 1 || conflictN != 2 || len(pinned()) != 8 {
		t.Fatalf("competing pins: %d ok, %d conflicts, %d pinned", okN, conflictN, len(pinned()))
	}
	// Full: another pin, and a create with pin, are refused with the code.
	cur := pinned()
	var free string
	for _, id := range all {
		if !contains(cur, id) {
			free = id
			break
		}
	}
	ttExpectCode(t, qaDo(t, c, http.MethodPost, "/quick-add/templates/"+free+"/pin", map[string]any{"pins_version": 3}),
		http.StatusUnprocessableEntity, "pin_limit_reached")
	ttExpectCode(t, qaDo(t, c, http.MethodPost, "/quick-add/templates", map[string]any{"name": "Ninth", "type": "expense", "account_id": acct, "pin": true},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "pin_limit_reached")

	// Two competing reorders with the same version: exactly one wins and the
	// stored order is the winner's, complete and gap-free.
	rev := make([]string, len(cur))
	for i, id := range cur {
		rev[len(cur)-1-i] = id
	}
	rot := append(append([]string{}, cur[1:]...), cur[0])
	orders := [][]string{rev, rot}
	okN, conflictN, winner := race(
		func() *apitest.Response {
			return c.Do(t, http.MethodPut, "/quick-add/pins", map[string]any{"pins_version": 3, "template_ids": orders[0]})
		},
		func() *apitest.Response {
			return c.Do(t, http.MethodPut, "/quick-add/pins", map[string]any{"pins_version": 3, "template_ids": orders[1]})
		})
	if okN != 1 || conflictN != 1 || !reflect.DeepEqual(pinned(), orders[winner]) {
		t.Fatalf("competing reorders: %d ok, %d conflicts, order %v, winner %d", okN, conflictN, pinned(), winner)
	}
	if qaFavourites(t, c)["pins_version"] != 4.0 {
		t.Fatalf("pins_version = %v", qaFavourites(t, c)["pins_version"])
	}

	// Unpin closes the gap; deleting a favourite does too; both bump the version.
	cur = pinned()
	un := qaDo(t, c, http.MethodPost, "/quick-add/templates/"+cur[2]+"/unpin", map[string]any{"pins_version": 4}).Expect(t, http.StatusOK).Data()
	want := append(append([]string{}, cur[:2]...), cur[3:]...)
	if un["pins_version"] != 5.0 || !reflect.DeepEqual(pinned(), want) {
		t.Fatalf("after unpin: %v %v", un["pins_version"], pinned())
	}
	qaDo(t, c, http.MethodDelete, "/quick-add/templates/"+want[0], nil).Expect(t, http.StatusOK)
	if got := qaFavourites(t, c); got["pins_version"] != 6.0 || !reflect.DeepEqual(pinned(), want[1:]) {
		t.Fatalf("after deleting a favourite: %v %v", got["pins_version"], pinned())
	}
	// Create with pin appends and bumps; the default list sort is favourites first, in order.
	ninth := qaCreate(t, c, map[string]any{"name": "Appended", "type": "expense", "account_id": acct, "pin": true})
	if ninth["pinned_position"] != 7.0 || qaFavourites(t, c)["pins_version"] != 7.0 {
		t.Fatalf("create with pin = %v", ninth)
	}
	first7 := ids(qaList(t, c, "")["templates"].([]any)[:7], "id")
	if !reflect.DeepEqual(first7, pinned()) {
		t.Fatalf("default sort %v, favourites %v", first7, pinned())
	}
	// "Most used" sorts by the usage count.
	qaUse(t, c, free, nil).Expect(t, http.StatusCreated)
	qaUse(t, c, free, nil).Expect(t, http.StatusCreated)
	qaUse(t, c, ninth["id"].(string), map[string]any{"amount": "3"}).Expect(t, http.StatusCreated)
	if top := ids(qaList(t, c, "?sort=most_used")["templates"].([]any)[:2], "id"); top[0] != free || top[1] != ninth["id"] {
		t.Fatalf("most used = %v", top)
	}
}

// Acceptance: suggestions follow the stated rule: the same merchant,
// category and amount at least 3 times in the last 60 days, no matching
// template, not dismissed.
func TestQuickAddSuggestionRuleBoundaries(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "quickhint"))
	acct, other := qaAccount(t, c, "Bank", "INR"), qaAccount(t, c, "Wallet", "INR")
	food, transport := cashCategory(t, c, "food_dining"), cashCategory(t, c, "transport")
	today := qaToday(t)
	add := func(merchant, category, amount, account string, daysAgo int) map[string]any {
		t.Helper()
		return ttMap(qaDo(t, c, http.MethodPost, "/transactions", map[string]any{"type": "expense", "account_id": account, "amount": amount,
			"merchant_name": merchant, "category_id": category, "local_date": today.AddDate(0, 0, -daysAgo).Format(day)},
			"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["transaction"])
	}
	suggestions := func() []map[string]any {
		t.Helper()
		var out []map[string]any
		for _, x := range qaFavourites(t, c)["suggestions"].([]any) {
			out = append(out, ttMap(x))
		}
		return out
	}

	// Twice is not enough.
	add("Metro", transport, "40", acct, 1)
	add("Metro", transport, "40", acct, 2)
	if got := suggestions(); len(got) != 0 {
		t.Fatalf("2 times suggested: %v", got)
	}
	// A different amount, or a different category, is a different thing.
	add("Metro", transport, "45", acct, 3)
	add("Metro", food, "40", acct, 3)
	if got := suggestions(); len(got) != 0 {
		t.Fatalf("mixed amounts/categories suggested: %v", got)
	}
	// 61 days ago does not count.
	old := add("Metro", transport, "40", acct, 61)
	if got := suggestions(); len(got) != 0 {
		t.Fatalf("a 61-day-old transaction counted: %v", got)
	}
	// Exactly 60 days ago does: the third one.
	c.Do(t, http.MethodPatch, "/transactions/"+old["id"].(string), map[string]any{"version": old["version"],
		"local_date": today.AddDate(0, 0, -60).Format(day)}).Expect(t, http.StatusOK)
	got := suggestions()
	if len(got) != 1 || got[0]["times"] != 3.0 || got[0]["type"] != "expense" || ttMap(got[0]["merchant"])["name"] != "Metro" ||
		ttMap(got[0]["category"])["id"] != transport || money(got[0], "amount") != "40.00" || ttMap(got[0]["account"])["id"] != acct ||
		got[0]["last_date"] != today.AddDate(0, 0, -1).Format(day) || got[0]["window_days"] != 60.0 {
		t.Fatalf("suggestion = %v", got)
	}
	merchant := ttMap(got[0]["merchant"])["id"].(string)
	// A voided transaction does not count: back to 2.
	third := add("Metro", transport, "40", other, 0)
	c.Do(t, http.MethodDelete, "/transactions/"+old["id"].(string), nil).Expect(t, http.StatusOK)
	if got := suggestions(); len(got) != 1 || got[0]["times"] != 3.0 {
		t.Fatalf("after replacing the old one = %v", got)
	}
	c.Do(t, http.MethodDelete, "/transactions/"+third["id"].(string), nil).Expect(t, http.StatusOK)
	if got := suggestions(); len(got) != 0 {
		t.Fatalf("voided transactions counted: %v", got)
	}
	c.Do(t, http.MethodPost, "/transactions/"+third["id"].(string)+"/restore", nil).Expect(t, http.StatusOK)

	// A template with another amount does not match; one with this amount (or with none) does.
	tpl := qaCreate(t, c, map[string]any{"name": "Metro 45", "type": "expense", "account_id": acct, "category_id": transport,
		"merchant_id": merchant, "amount": "45"})
	if got := suggestions(); len(got) != 1 {
		t.Fatalf("a template with another amount hid the suggestion: %v", got)
	}
	patched := c.Do(t, http.MethodPatch, "/quick-add/templates/"+tpl["id"].(string), map[string]any{"version": tpl["version"], "amount": "40"}).
		Expect(t, http.StatusOK).Data()
	if got := suggestions(); len(got) != 0 {
		t.Fatalf("suggested although a template matches: %v", got)
	}
	c.Do(t, http.MethodPatch, "/quick-add/templates/"+tpl["id"].(string), map[string]any{"version": patched["version"], "clear": []string{"amount"}}).
		Expect(t, http.StatusOK)
	if got := suggestions(); len(got) != 0 {
		t.Fatalf("suggested although an amountless template covers it: %v", got)
	}
	qaDo(t, c, http.MethodDelete, "/quick-add/templates/"+tpl["id"].(string), nil).Expect(t, http.StatusOK)
	if got := suggestions(); len(got) != 1 {
		t.Fatalf("suggestion did not come back after the template was deleted: %v", got)
	}

	// Dismissing hides it for good, however often it is recorded again; another person's is untouched.
	dismiss := map[string]any{"type": "expense", "merchant_id": merchant, "category_id": transport, "amount": "40", "currency": "INR"}
	qaDo(t, c, http.MethodPost, "/quick-add/suggestions/dismissals", dismiss).Expect(t, http.StatusOK)
	qaDo(t, c, http.MethodPost, "/quick-add/suggestions/dismissals", dismiss).Expect(t, http.StatusOK) // repeating changes nothing
	add("Metro", transport, "40", acct, 0)
	add("Metro", transport, "40", acct, 0)
	if got := suggestions(); len(got) != 0 {
		t.Fatalf("a dismissed suggestion came back: %v", got)
	}
	// Deterministic order: more often first; at most 3.
	for _, m := range []struct {
		name string
		n    int
	}{{"Alpha", 3}, {"Bravo", 5}, {"Charlie", 4}, {"Delta", 3}} {
		for i := 0; i < m.n; i++ {
			add(m.name, food, "99", acct, i)
		}
	}
	names := []string{}
	for _, sg := range suggestions() {
		names = append(names, ttMap(sg["merchant"])["name"].(string))
	}
	if !reflect.DeepEqual(names, []string{"Bravo", "Charlie", "Alpha"}) {
		t.Fatalf("suggestion order = %v", names)
	}
	// Accepting one (saving a pinned template) removes it from the suggestions.
	bravo := suggestions()[0]
	saved := qaCreate(t, c, map[string]any{"name": "Bravo", "type": "expense", "account_id": ttMap(bravo["account"])["id"],
		"category_id": ttMap(bravo["category"])["id"], "merchant_id": ttMap(bravo["merchant"])["id"], "amount": "99", "pin": true})
	fav := qaFavourites(t, c)
	if saved["pinned_position"] != 1.0 || len(fav["favourites"].([]any)) != 1 || ttMap(ttMap(fav["suggestions"].([]any)[0])["merchant"])["name"] != "Charlie" {
		t.Fatalf("after accepting: %v", fav)
	}
}

// Transfers are templates too (two accounts); a cross-currency transfer
// needs the received amount at use time. A one-tap transfer equals a
// hand-made one.
func TestQuickAddTransferTemplates(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "quickmove"))
	bank, savings, usd := qaAccount(t, c, "Bank", "INR"), qaAccount(t, c, "Savings", "INR"), qaAccount(t, c, "Dollars", "USD")
	strip := func(tr map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range tr {
			switch k {
			case "id", "from_transaction_id", "to_transaction_id", "created_at":
			default:
				out[k] = v
			}
		}
		return out
	}

	hand := qaDo(t, c, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": bank, "to_account_id": savings, "amount": "5000",
		"description": "Monthly saving"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	// Saved from either side of the transfer: both accounts and the amount.
	tpl := qaDo(t, c, http.MethodPost, "/quick-add/templates/from-transaction", map[string]any{"transaction_id": hand["to_transaction_id"],
		"name": "To savings", "pin": true}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	if tpl["type"] != "transfer" || ttMap(tpl["account"])["id"] != bank || ttMap(tpl["to_account"])["id"] != savings || money(tpl, "amount") != "5000.00" ||
		tpl["description"] != "Monthly saving" || tpl["one_tap"] != true || tpl["pinned_position"] != 1.0 {
		t.Fatalf("transfer template = %v", tpl)
	}
	res := qaUse(t, c, tpl["id"].(string), nil).Expect(t, http.StatusCreated).Data()
	if res["transaction"] != nil || !reflect.DeepEqual(strip(ttMap(res["transfer"])), strip(hand)) {
		t.Fatalf("one-tap transfer differs:\n tap  %v\n hand %v", res["transfer"], hand)
	}
	if balance(t, c, bank) != "90000.00" || balance(t, c, savings) != "110000.00" {
		t.Fatalf("balances after two transfers: %s %s", balance(t, c, bank), balance(t, c, savings))
	}
	// Undo is the transfer's void: both sides return.
	c.Do(t, http.MethodDelete, "/transactions/transfers/"+ttMap(res["transfer"])["id"].(string), nil).Expect(t, http.StatusOK)
	if balance(t, c, bank) != "95000.00" || balance(t, c, savings) != "105000.00" {
		t.Fatalf("balances after Undo: %s %s", balance(t, c, bank), balance(t, c, savings))
	}

	// Cross-currency: the received amount is asked every time.
	fx := qaCreate(t, c, map[string]any{"name": "Buy dollars", "type": "transfer", "account_id": bank, "to_account_id": usd, "amount": "8300"})
	if fx["one_tap"] != false || !reflect.DeepEqual(fx["needs_input"], []any{"to_amount"}) || fx["state"] != "ready" {
		t.Fatalf("cross-currency template = %v", fx)
	}
	r := qaUse(t, c, fx["id"].(string), nil)
	ttExpectCode(t, r, http.StatusUnprocessableEntity, "template_amount_required")
	if p := ttMap(ttMap(ttMap(r.Body["error"])["details"].([]any)[0])["params"]); p["field"] != "to_amount" {
		t.Fatalf("params = %v", p)
	}
	tr := ttMap(qaUse(t, c, fx["id"].(string), map[string]any{"to_amount": "100"}).Expect(t, http.StatusCreated).Data()["transfer"])
	if money(tr, "from_amount") != "8300.00" || money(tr, "to_amount") != "100.00" || tr["fx_rate"] == nil {
		t.Fatalf("cross-currency transfer = %v", tr)
	}
	// Without a stored amount both are asked.
	both := qaCreate(t, c, map[string]any{"name": "Dollars", "type": "transfer", "account_id": bank, "to_account_id": usd})
	if !reflect.DeepEqual(both["needs_input"], []any{"amount", "to_amount"}) {
		t.Fatalf("needs_input = %v", both["needs_input"])
	}
	qaUse(t, c, both["id"].(string), map[string]any{"amount": "830", "to_amount": "10"}).Expect(t, http.StatusCreated)
	// A same-currency transfer has no received amount.
	if r := qaUse(t, c, tpl["id"].(string), map[string]any{"to_amount": "5000"}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("to_amount on a same-currency transfer: %s", r.Raw)
	}
	// An archived destination needs fixing.
	c.Do(t, http.MethodPost, "/accounts/"+usd+"/archive", nil).Expect(t, http.StatusOK)
	if p := qaProblems(qaGet(t, c, fx["id"].(string))); !reflect.DeepEqual(p, []string{"to_account:account_inactive"}) {
		t.Fatalf("problems = %v", p)
	}
	ttExpectCode(t, qaUse(t, c, fx["id"].(string), map[string]any{"to_amount": "100"}), http.StatusUnprocessableEntity, "template_needs_fixing")

	// Saving an expense as a template keeps its fields; other types are refused.
	food := cashCategory(t, c, "food_dining")
	exp := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "250", "category_id": food, "merchant_name": "Cafe",
		"description": "Coffee", "tag_names": []string{"Treat"}})
	saved := qaDo(t, c, http.MethodPost, "/quick-add/templates/from-transaction", map[string]any{"transaction_id": exp["id"], "name": "Coffee",
		"include_amount": false}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	if saved["type"] != "expense" || saved["amount"] != nil || ttMap(saved["category"])["id"] != food || ttMap(saved["merchant"])["name"] != "Cafe" ||
		saved["description"] != "Coffee" || len(saved["tags"].([]any)) != 1 || saved["state"] != "ready" {
		t.Fatalf("saved from an expense = %v", saved)
	}
	refund := qaDo(t, c, http.MethodPost, "/transactions/"+exp["id"].(string)+"/refunds", map[string]any{"type": "refund", "amount": "50",
		"account_id": bank}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	refundID, _ := refund["id"].(string)
	if refundID == "" {
		refundID = ttMap(refund["transaction"])["id"].(string)
	}
	ttExpectCode(t, qaDo(t, c, http.MethodPost, "/quick-add/templates/from-transaction", map[string]any{"transaction_id": refundID, "name": "Refund"},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "template_type_unsupported")
}

// Acceptance and R3/R4: another person's template answers 404 everywhere;
// 100 templates per person, visible on /limits; exported and deleted with
// the account.
func TestQuickAddPrivacyCapExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "quickowner")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	acct := qaAccount(t, c, "Bank", "INR")
	tpl := qaCreate(t, c, map[string]any{"name": "Private chai", "type": "expense", "account_id": acct, "amount": "30", "pin": true})
	id := tpl["id"].(string)
	tx := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "30", "merchant_name": "Stall"})

	other, _ := s.Login(t, s.Register(t, "quicknosy"))
	theirs := qaAccount(t, other, "Theirs", "INR")
	other.Do(t, http.MethodGet, "/quick-add/templates/"+id, nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPatch, "/quick-add/templates/"+id, map[string]any{"version": 1, "name": "Mine now"}).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodDelete, "/quick-add/templates/"+id, nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPost, "/quick-add/templates/"+id+"/use", map[string]any{}, "Idempotency-Key", key()).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPost, "/quick-add/templates/"+id+"/pin", map[string]any{"pins_version": 1}).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPost, "/quick-add/templates/"+id+"/unpin", map[string]any{"pins_version": 1}).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPut, "/quick-add/pins", map[string]any{"pins_version": 1, "template_ids": []string{id}}).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPost, "/quick-add/templates/from-transaction", map[string]any{"transaction_id": tx["id"], "name": "Copy"},
		"Idempotency-Key", key()).Expect(t, http.StatusNotFound)
	// A template cannot point at someone else's account, in either position.
	for _, body := range []map[string]any{
		{"name": "X", "type": "expense", "account_id": acct},
		{"name": "X", "type": "transfer", "account_id": theirs, "to_account_id": acct},
	} {
		if r := other.Do(t, http.MethodPost, "/quick-add/templates", body, "Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("template on a stranger's account: %s", r.Raw)
		}
	}
	if l := qaList(t, other, ""); len(l["templates"].([]any)) != 0 || len(qaFavourites(t, other)["favourites"].([]any)) != 0 {
		t.Fatalf("a stranger lists templates: %v", l)
	}
	if n := len(other.Do(t, http.MethodGet, "/transactions", nil).Expect(t, http.StatusOK).List()); n != 1 { // their opening balance only
		t.Fatalf("a stranger's refused use left %d transactions", n)
	}
	if qaGet(t, c, id)["usage_count"] != 0.0 || qaGet(t, c, id)["name"] != "Private chai" {
		t.Fatal("a stranger changed the template")
	}

	// Fair use: 100 templates, shown on /limits.
	if l := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); l["max_quick_add_templates"] != 100.0 || l["max_quick_add_pins"] != 8.0 {
		t.Fatalf("limits = %v %v", l["max_quick_add_templates"], l["max_quick_add_pins"])
	}
	s.Env.ExecWorker(t, `insert into quick_add_templates (user_id, name, type, account_id, currency)
		select $1, 'Filler ' || g, 'expense', $2, 'INR' from generate_series(1, 99) g`, uid, acct)
	ttExpectCode(t, qaDo(t, c, http.MethodPost, "/quick-add/templates", map[string]any{"name": "One too many", "type": "expense", "account_id": acct},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "record_limit_reached")
	ttExpectCode(t, qaDo(t, c, http.MethodPost, "/quick-add/templates/from-transaction", map[string]any{"transaction_id": tx["id"], "name": "Also too many"},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "record_limit_reached")
	// Deleting one frees a slot.
	filler := ids(qaList(t, c, "?sort=name")["templates"].([]any), "id")[0]
	qaDo(t, c, http.MethodDelete, "/quick-add/templates/"+filler, nil).Expect(t, http.StatusOK)
	qaCreate(t, c, map[string]any{"name": "Now it fits", "type": "expense", "account_id": acct})
	// A dismissed suggestion to export.
	qaDo(t, c, http.MethodPost, "/quick-add/suggestions/dismissals", map[string]any{"type": "expense",
		"merchant_id": ttMap(tx["merchant"])["id"], "category_id": cashCategory(t, c, "food_dining"), "amount": "30", "currency": "INR"}).
		Expect(t, http.StatusOK)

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
	for name, want := range map[string]string{"quick_add_templates.json": "Private chai", "quick_add_settings.json": "pins_version",
		"quick_add_suggestion_dismissals.json": "3000"} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.300q (want %q)", name, got, want)
		}
	}

	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"quick_add_templates", "quick_add_settings", "quick_add_suggestion_dismissals"} {
		if n := ownWorkerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, uid); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}
