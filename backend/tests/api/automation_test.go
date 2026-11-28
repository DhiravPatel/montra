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

	"montra/backend/internal/testutil/apitest"
)

// Automation Rules (docs/WAVE3_FEATURES.md §5, ADR-058, docs/FEATURES.md
// §3.41).

func autoRule(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	if body["sources"] == nil {
		body["sources"] = []string{"manual", "import", "receipt", "recurring", "integration"}
	}
	return c.Do(t, http.MethodPost, "/automation/rules", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func autoTag(t *testing.T, c *apitest.Client, name string) string {
	t.Helper()
	return c.Do(t, http.MethodPost, "/tags", map[string]any{"name": name}).Expect(t, http.StatusCreated).Data()["id"].(string)
}

func autoTx(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/transactions/"+id, nil).Expect(t, http.StatusOK).Data()
}

func autoHistory(t *testing.T, c *apitest.Client, id string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, e := range c.Do(t, http.MethodGet, "/automation/transactions/"+id+"/history", nil).Expect(t, http.StatusOK).List() {
		out = append(out, e.(map[string]any))
	}
	return out
}

func autoCategoryOf(tx map[string]any) string {
	if c, ok := tx["category"].(map[string]any); ok {
		return c["id"].(string)
	}
	return ""
}

func autoTagIDs(tx map[string]any) []string {
	var out []string
	for _, x := range tx["tags"].([]any) {
		out = append(out, x.(map[string]any)["id"].(string))
	}
	sort.Strings(out)
	return out
}

func autoNotes(tx map[string]any) string {
	n, _ := tx["notes"].(string)
	return n
}

func autoCond(field, op string, kv ...any) map[string]any {
	m := map[string]any{"field": field, "operator": op}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func autoAct(kind string, kv ...any) map[string]any {
	m := map[string]any{"kind": kind}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

func autoRun(t *testing.T, s *apitest.Server, c *apitest.Client, rule map[string]any, from, to string) map[string]any {
	t.Helper()
	run := c.Do(t, http.MethodPost, "/automation/rules/"+rule["id"].(string)+"/runs", map[string]any{"from": from, "to": to,
		"version": rule["version"]}, "Idempotency-Key", key()).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	return c.Do(t, http.MethodGet, "/automation/runs/"+run["id"].(string), nil).Expect(t, http.StatusOK).Data()
}

func TestAutomationRulesCRUDValidationCapsAndIsolation(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "autocrud"))
	other, _ := s.Login(t, s.Register(t, "autosnoop"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR"})["id"].(string)
	food := cashCategory(t, c, "food_dining")
	tag := autoTag(t, c, "Delivery")

	body := map[string]any{"name": "Swiggy is food", "conditions": []any{autoCond("description", "contains", "text", "swiggy")},
		"actions": []any{autoAct("set_category", "ref_id", food), autoAct("add_tags", "tag_ids", []string{tag})}}
	k := key()
	first := c.Do(t, http.MethodPost, "/automation/rules", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	again := c.Do(t, http.MethodPost, "/automation/rules", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	r1 := first.Data()
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != r1["id"] {
		t.Fatal("a retried create must replay the rule")
	}
	if r1["match_mode"] != "all" || r1["enabled"] != true || r1["position"] != float64(0) || len(r1["sources"].([]any)) != 5 ||
		r1["overwrite_manual"] != false || r1["run_on_edit"] != false || r1["version"] != float64(1) {
		t.Fatalf("defaults = %v", r1)
	}
	acts := r1["actions"].([]any)
	if acts[0].(map[string]any)["ref_name"] != "Food & dining" || acts[1].(map[string]any)["tags"].([]any)[0].(map[string]any)["name"] != "Delivery" {
		t.Fatalf("names = %v", acts)
	}
	// Literal text: pattern characters are just text.
	r2 := autoRule(t, c, map[string]any{"name": "Amount band", "match_mode": "any", "conditions": []any{
		autoCond("amount", "between", "amount", "100", "amount_to", "500.50", "currency", "INR"),
		autoCond("description", "starts_with", "text", "^uber.*"), autoCond("account", "is", "ref_id", acct),
		autoCond("day_of_month", "between", "day", 1, "day_to", 5)},
		"actions": []any{autoAct("append_note", "text", "Checked"), autoAct("stop_processing")}})
	conds := r2["conditions"].([]any)
	if conds[0].(map[string]any)["amount_to"] != "500.50" || conds[1].(map[string]any)["text"] != "^uber.*" || conds[2].(map[string]any)["ref_name"] != "Bank" {
		t.Fatalf("conditions = %v", conds)
	}
	// Validation: every problem is reported at its field.
	bad := c.Do(t, http.MethodPost, "/automation/rules", map[string]any{"name": "Bad", "conditions": []any{
		autoCond("description", "is", "text", "x"), autoCond("day_of_week", "is", "day", 9),
		autoCond("amount", "between", "amount", "500", "amount_to", "100", "currency", "INR")},
		"actions": []any{autoAct("stop_processing"), autoAct("append_note", "text", "card 4111 1111 1111 1111")}}, "Idempotency-Key", key())
	if bad.Status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid rule = %s", bad.Raw)
	}
	fields := map[string]string{}
	for _, d := range bad.Body["error"].(map[string]any)["details"].([]any) {
		m := d.(map[string]any)
		fields[m["field"].(string)], _ = m["code"].(string)
	}
	for f, code := range map[string]string{"body.conditions[0].operator": "unsupported_operator", "body.conditions[1].day": "out_of_range",
		"body.conditions[2].amount_to": "range_order", "body.actions[0].kind": "stop_not_last", "body.actions[1].text": "contains_secret"} {
		if fields[f] != code {
			t.Errorf("%s: %q (all %v)", f, fields[f], fields)
		}
	}
	tooMany := []any{}
	for i := 0; i < 11; i++ {
		tooMany = append(tooMany, autoCond("type", "is", "value", "expense"))
	}
	if r := c.Do(t, http.MethodPost, "/automation/rules", map[string]any{"name": "Many", "conditions": tooMany, "actions": []any{autoAct("notify")}},
		"Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("11 conditions = %s", r.Raw)
	}
	// Someone else's records read as missing.
	otherCat := cashCategory(t, other, "groceries")
	if r := c.Do(t, http.MethodPost, "/automation/rules", map[string]any{"name": "Foreign", "conditions": []any{autoCond("type", "is", "value", "expense")},
		"actions": []any{autoAct("set_category", "ref_id", otherCat)}}, "Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity ||
		!strings.Contains(string(r.Raw), "not_found") {
		t.Fatalf("foreign category = %s", r.Raw)
	}

	// Edit (versioned), duplicate (off, right after the original), reorder.
	id1 := r1["id"].(string)
	upd := c.Do(t, http.MethodPatch, "/automation/rules/"+id1, map[string]any{"version": 1, "name": "Swiggy and Zomato", "match_mode": "any",
		"conditions": []any{autoCond("description", "contains", "text", "swiggy"), autoCond("description", "contains", "text", "zomato")}}).
		Expect(t, http.StatusOK).Data()
	if upd["version"] != float64(2) || upd["name"] != "Swiggy and Zomato" || len(upd["actions"].([]any)) != 2 {
		t.Fatalf("updated = %v", upd)
	}
	if r := c.Do(t, http.MethodPatch, "/automation/rules/"+id1, map[string]any{"version": 1, "enabled": false}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale edit = %s", r.Raw)
	}
	dup := c.Do(t, http.MethodPost, "/automation/rules/"+id1+"/duplicate", nil, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	if dup["enabled"] != false || dup["name"] != "Swiggy and Zomato (copy)" || dup["position"] != float64(1) {
		t.Fatalf("duplicate = %v", dup)
	}
	list := c.Do(t, http.MethodGet, "/automation/rules", nil).Expect(t, http.StatusOK).Data()
	order := ids(list["rules"].([]any), "id")
	if len(order) != 3 || order[0] != id1 || order[1] != dup["id"] || order[2] != r2["id"] || list["max_rules"] != float64(100) {
		t.Fatalf("order = %v (%v)", order, list["max_rules"])
	}
	if r := c.Do(t, http.MethodPost, "/automation/rules/reorder", map[string]any{"rule_ids": []string{order[2], order[0]}}); r.ErrorCode() != "CONFLICT" ||
		!strings.Contains(string(r.Raw), "rules_changed") {
		t.Fatalf("partial reorder = %s", r.Raw)
	}
	re := c.Do(t, http.MethodPost, "/automation/rules/reorder", map[string]any{"rule_ids": []string{order[2], order[0], order[1]}}).Expect(t, http.StatusOK).Data()
	if got := ids(re["rules"].([]any), "id"); got[0] != order[2] || got[1] != order[0] || got[2] != order[1] {
		t.Fatalf("reordered = %v", got)
	}
	c.Do(t, http.MethodDelete, "/automation/rules/"+dup["id"].(string)+"?version=1", nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodGet, "/automation/rules/"+dup["id"].(string), nil).Expect(t, http.StatusNotFound)

	// Another person's rules answer 404 everywhere.
	for _, r := range []*apitest.Response{
		other.Do(t, http.MethodGet, "/automation/rules/"+id1, nil),
		other.Do(t, http.MethodPatch, "/automation/rules/"+id1, map[string]any{"version": 2, "enabled": false}),
		other.Do(t, http.MethodDelete, "/automation/rules/"+id1+"?version=2", nil),
		other.Do(t, http.MethodPost, "/automation/rules/"+id1+"/duplicate", nil, "Idempotency-Key", key()),
		other.Do(t, http.MethodPost, "/automation/rules/"+id1+"/runs", map[string]any{"from": "2026-01-01", "to": "2026-01-02", "version": 2},
			"Idempotency-Key", key()),
		other.Do(t, http.MethodPost, "/automation/preview", map[string]any{"rule_id": id1}),
	} {
		if r.Status != http.StatusNotFound {
			t.Fatalf("other person's rule: %d %s", r.Status, r.Raw)
		}
	}
	if n := len(other.Do(t, http.MethodGet, "/automation/rules", nil).Expect(t, http.StatusOK).Data()["rules"].([]any)); n != 0 {
		t.Fatalf("other person sees %d rules", n)
	}

	// Fair use: 100 rules (disabled ones count), shown in /limits.
	lim := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()
	if lim["max_automation_rules"] != float64(100) || lim["max_automation_apply_transactions"] != float64(50000) {
		t.Fatalf("limits = %v", lim)
	}
	// 2 rules exist; 97 more are added directly, the 100th through the API.
	me := c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()["account"].(map[string]any)["id"].(string)
	s.Env.ExecWorker(t, `insert into automation_rules (user_id, name, enabled, position, conditions, actions, sources)
		select $1, 'Rule ' || g, false, 10 + g, '[{"field":"type","operator":"is","value":"income"}]', '[{"kind":"notify"}]', '{manual}'
		from generate_series(1, 97) g`, me)
	autoRule(t, c, map[string]any{"name": "The 100th", "enabled": false, "conditions": []any{autoCond("type", "is", "value", "income")},
		"actions": []any{autoAct("notify")}})
	capped := c.Do(t, http.MethodPost, "/automation/rules", map[string]any{"name": "One too many", "conditions": []any{autoCond("type", "is", "value", "income")},
		"actions": []any{autoAct("notify")}}, "Idempotency-Key", key())
	if capped.ErrorCode() != "DOMAIN_RULE_VIOLATION" || !strings.Contains(string(capped.Raw), "record_limit_reached") {
		t.Fatalf("101st rule = %s", capped.Raw)
	}
}

func TestAutomationRunsOnNewTransactionsInOrderWithoutLoops(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "autolive"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000",
		"opening_date": time.Now().AddDate(0, -1, 0).Format(day)})["id"].(string)
	food, groceries, transport := cashCategory(t, c, "food_dining"), cashCategory(t, c, "groceries"), cashCategory(t, c, "transport")
	weekend, coffee := autoTag(t, c, "Weekend"), autoTag(t, c, "Coffee")

	// Category rules run first: a category rule files COFFEE under Food;
	// an Automation Rule that looks for Food then tags it.
	c.Do(t, http.MethodPost, "/category-rules", map[string]any{"name": "Coffee", "match_field": "description", "match_type": "contains",
		"pattern": "coffee", "set_category_id": food}).Expect(t, http.StatusCreated)
	tagFood := autoRule(t, c, map[string]any{"name": "Tag food", "conditions": []any{autoCond("category", "is", "ref_id", food)},
		"actions": []any{autoAct("add_tags", "tag_ids", []string{coffee})}})
	tx1 := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "180", "description": "Blue Tokai COFFEE"})
	got := autoTx(t, c, tx1["id"].(string))
	if autoCategoryOf(got) != food || len(autoTagIDs(got)) != 1 || autoTagIDs(got)[0] != coffee {
		t.Fatalf("category rule then automation: %v / %v", got["category"], got["tags"])
	}
	h := autoHistory(t, c, tx1["id"].(string))
	if len(h) != 1 || h[0]["rule_name"] != "Tag food" || h[0]["trigger"] != "created" || h[0]["changes"].([]any)[0].(map[string]any)["field"] != "tag" {
		t.Fatalf("history = %v", h)
	}
	c.Do(t, http.MethodPatch, "/automation/rules/"+tagFood["id"].(string), map[string]any{"version": tagFood["version"], "enabled": false}).Expect(t, http.StatusOK)

	// Order: both rules match; the later one wins; stop processing ends it.
	a := autoRule(t, c, map[string]any{"name": "Uber is transport", "conditions": []any{autoCond("description", "contains", "text", "uber")},
		"actions": []any{autoAct("set_category", "ref_id", transport)}})
	b := autoRule(t, c, map[string]any{"name": "Uber eats is food", "conditions": []any{autoCond("description", "contains", "text", "uber eats")},
		"actions": []any{autoAct("set_category", "ref_id", food)}})
	tx2 := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "350", "description": "UBER EATS order"})
	if autoCategoryOf(autoTx(t, c, tx2["id"].(string))) != food {
		t.Fatal("the later rule's change must win")
	}
	if h := autoHistory(t, c, tx2["id"].(string)); len(h) != 2 || h[0]["rule_name"] != "Uber eats is food" || h[1]["rule_name"] != "Uber is transport" {
		t.Fatalf("history order = %v", h)
	}
	ruleIDs := func() []string {
		return ids(c.Do(t, http.MethodGet, "/automation/rules", nil).Expect(t, http.StatusOK).Data()["rules"].([]any), "id")
	}
	cur := ruleIDs() // tagFood, a, b
	c.Do(t, http.MethodPost, "/automation/rules/reorder", map[string]any{"rule_ids": []string{cur[0], cur[2], cur[1]}}).Expect(t, http.StatusOK)
	tx3 := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "360", "description": "Uber Eats dinner"})
	if autoCategoryOf(autoTx(t, c, tx3["id"].(string))) != transport {
		t.Fatal("after reordering, the transport rule runs last and wins")
	}
	bv := c.Do(t, http.MethodGet, "/automation/rules/"+b["id"].(string), nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/automation/rules/"+b["id"].(string), map[string]any{"version": bv["version"],
		"actions": []any{autoAct("set_category", "ref_id", food), autoAct("stop_processing")}}).Expect(t, http.StatusOK)
	tx4 := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "370", "description": "uber eats lunch"})
	if autoCategoryOf(autoTx(t, c, tx4["id"].(string))) != food || len(autoHistory(t, c, tx4["id"].(string))) != 1 {
		t.Fatal("stop processing must skip the remaining rules")
	}
	if h := autoHistory(t, c, tx4["id"].(string)); h[0]["stopped"] != true {
		t.Fatalf("stopped = %v", h[0])
	}

	// A category set by hand is kept unless the rule overwrites manual values.
	tx5 := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "90", "description": "uber ride", "category_id": groceries})
	if autoCategoryOf(autoTx(t, c, tx5["id"].(string))) != groceries {
		t.Fatal("a category chosen by hand must be kept")
	}
	av := c.Do(t, http.MethodGet, "/automation/rules/"+a["id"].(string), nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/automation/rules/"+a["id"].(string), map[string]any{"version": av["version"], "overwrite_manual": true}).Expect(t, http.StatusOK)
	tx6 := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "95", "description": "uber ride", "category_id": groceries})
	if autoCategoryOf(autoTx(t, c, tx6["id"].(string))) != transport {
		t.Fatal("overwrite_manual changes a category set by hand")
	}

	// No loops: a rule that also runs on edits changes the transaction once;
	// its own change never runs the rules again.
	note := autoRule(t, c, map[string]any{"name": "Weekend note", "run_on_edit": true,
		"conditions": []any{autoCond("description", "contains", "text", "brunch")},
		"actions":    []any{autoAct("append_note", "text", "Weekend treat"), autoAct("add_tags", "tag_ids", []string{weekend})}})
	tx7 := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "1200", "description": "Sunday brunch"})
	got = autoTx(t, c, tx7["id"].(string))
	if autoNotes(got) != "Weekend treat" || got["version"] != float64(2) {
		t.Fatalf("after create: notes %q version %v", autoNotes(got), got["version"])
	}
	edited := c.Do(t, http.MethodPatch, "/transactions/"+tx7["id"].(string), map[string]any{"version": got["version"], "description": "Sunday brunch with family"}).
		Expect(t, http.StatusOK).Data()
	if autoNotes(edited) != "Weekend treat" || edited["version"] != float64(3) {
		t.Fatalf("the edit runs the rule, which changes nothing more: notes %q version %v", autoNotes(edited), edited["version"])
	}
	var apps int
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select count(*) from automation_applications where transaction_id = $1`,
		tx7["id"]).Scan(&apps); err != nil || apps != 2 {
		t.Fatalf("applications = %d (%v), want one on create and one on the edit", apps, err)
	}
	st := c.Do(t, http.MethodGet, "/automation/rules/"+note["id"].(string), nil).Expect(t, http.StatusOK).Data()["stats"].(map[string]any)
	if st["matches_30d"] != float64(2) || st["last_matched_at"] == nil {
		t.Fatalf("stats = %v", st)
	}
	// A note edited by hand afterwards is left by undo; the tag goes.
	c.Do(t, http.MethodPatch, "/transactions/"+tx7["id"].(string), map[string]any{"version": edited["version"], "notes": "Weekend treat with Asha"}).
		Expect(t, http.StatusOK)
	undo := c.Do(t, http.MethodPost, "/automation/transactions/"+tx7["id"].(string)+"/undo", map[string]any{}).Expect(t, http.StatusOK).Data()
	got = autoTx(t, c, tx7["id"].(string))
	if undo["undone"] != float64(1) || undo["skipped"] != float64(1) || autoNotes(got) != "Weekend treat with Asha" || len(autoTagIDs(got)) != 0 {
		t.Fatalf("undo = %v; notes %q tags %v", undo, autoNotes(got), got["tags"])
	}
	for _, ch := range undo["history"].([]any)[len(undo["history"].([]any))-1].(map[string]any)["changes"].([]any) {
		m := ch.(map[string]any)
		if m["field"] == "notes" && m["undo_skipped_reason"] != "edited_by_hand" {
			t.Fatalf("notes change = %v", m)
		}
	}

	// Source filters: an imports-only rule never runs on manual entries.
	imp := autoRule(t, c, map[string]any{"name": "Imported groceries", "sources": []string{"import"},
		"conditions": []any{autoCond("description", "contains", "text", "bigbasket")}, "actions": []any{autoAct("set_category", "ref_id", groceries)}})
	rec := autoRule(t, c, map[string]any{"name": "Recurring gym", "sources": []string{"recurring"},
		"conditions": []any{autoCond("source", "is", "value", "recurring")}, "actions": []any{autoAct("add_tags", "tag_ids", []string{weekend})}})
	manual := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "800", "description": "BIGBASKET order"})
	if autoCategoryOf(autoTx(t, c, manual["id"].(string))) != "" {
		t.Fatal("an imports-only rule ran on a manual transaction")
	}
	today := time.Now()
	csv := strings.Join([]string{"Txn Date,Narration,Ref No,Withdrawal Amt,Deposit Amt,Closing Balance",
		ddmmyyyy(today.AddDate(0, 0, -2)) + ",BIGBASKET ORDER 991,,\"1,250.00\",,\"98,750.00\"",
		ddmmyyyy(today.AddDate(0, 0, -1)) + ",TEA STALL,,40.00,,\"98,710.00\""}, "\n") + "\n"
	bt := startImport(t, s, c, acct, []byte(csv))
	c.Do(t, http.MethodPost, "/imports/"+bt["id"].(string)+"/confirm", map[string]any{"version": bt["version"]}, "Idempotency-Key", key()).
		Expect(t, http.StatusAccepted)
	s.RunJobs(t)
	var importedCat string
	for _, r := range importRows(t, c, bt["id"].(string), "imported") {
		if strings.Contains(r["description"].(string), "BIGBASKET") {
			importedCat = autoCategoryOf(autoTx(t, c, r["transaction_id"].(string)))
		}
	}
	if importedCat != groceries {
		t.Fatalf("the imports rule must run on imported rows: %q", importedCat)
	}
	rr := c.Do(t, http.MethodPost, "/recurring-rules", map[string]any{"kind": "expense", "name": "Gym", "frequency": "daily",
		"start_date": utcToday().Format(day), "timezone": "UTC", "local_time": "00:00", "amount": "50", "account_id": acct, "auto_post": true,
		"description": "Gym day pass"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	generate(t, s, 1)
	var recTx string
	for _, o := range c.Do(t, http.MethodGet, "/recurring-rules/"+rr["id"].(string), nil).Expect(t, http.StatusOK).Data()["occurrences"].([]any) {
		if m := o.(map[string]any); m["status"] == "posted" {
			recTx = m["transaction_id"].(string)
		}
	}
	if recTx == "" || len(autoTagIDs(autoTx(t, c, recTx))) != 1 {
		t.Fatalf("the recurring rule must run on the posted occurrence (%q)", recTx)
	}
	if autoTx(t, c, recTx)["source"] != "recurring" || len(autoTagIDs(autoTx(t, c, manual["id"].(string)))) != 0 {
		t.Fatal("recurring-only rule ran on a manual transaction")
	}
	_ = imp
	_ = rec

	// Notify me: safe text, a link to the transaction only.
	autoRule(t, c, map[string]any{"name": "Big spends", "conditions": []any{autoCond("amount", "above", "amount", "9999", "currency", "INR")},
		"actions": []any{autoAct("notify")}})
	big := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "15000", "description": "Laptop"})
	var flagged map[string]any
	for _, n := range c.Do(t, http.MethodGet, "/notifications?category=automation", nil).Expect(t, http.StatusOK).List() {
		if m := n.(map[string]any); m["event_type"] == "automation_flagged" {
			flagged = m
		}
	}
	if flagged == nil || flagged["title"] != "A rule flagged a transaction for you." || flagged["deep_link"] != "/transactions/"+big["id"].(string) ||
		strings.Contains(fmt.Sprint(flagged), "Laptop") {
		t.Fatalf("notification = %v", flagged)
	}
}

// The preview shows exactly what applying changes; undoing the run
// restores every changed field exactly and leaves later manual edits.
func TestAutomationPreviewEqualsApplyAndUndoIsExact(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "autopast"))
	acct := createAccount(t, c, map[string]any{"name": "Card", "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"opening_date": time.Now().AddDate(0, -3, 0).Format(day)})["id"].(string)
	transport, food := cashCategory(t, c, "transport"), cashCategory(t, c, "food_dining")
	work := autoTag(t, c, "Work")
	d := func(n int) string { return cashDay(n) }
	var past []string
	for i, desc := range []string{"OLA ride airport", "Ola cabs", "Swiggy", "OLA RIDE office", "Rapido"} {
		body := map[string]any{"type": "expense", "account_id": acct, "amount": fmt.Sprintf("%d", 100+i*10), "description": desc, "local_date": d(10 + i)}
		if i == 1 {
			body["category_id"] = food // set by hand: kept
			body["notes"] = "Office trip"
		}
		past = append(past, createTx(t, c, body)["id"].(string))
	}
	// Created after the transactions, so nothing changed yet.
	rule := autoRule(t, c, map[string]any{"name": "Ola is work travel", "conditions": []any{autoCond("description", "contains", "text", "ola")},
		"actions": []any{autoAct("set_category", "ref_id", transport), autoAct("add_tags", "tag_ids", []string{work}),
			autoAct("append_note", "text", "Claimable"), autoAct("notify")}})
	for _, id := range past {
		if len(autoHistory(t, c, id)) != 0 {
			t.Fatal("rules run on new transactions only; past ones wait for apply")
		}
	}
	from, to := d(30), d(0)
	pv := c.Do(t, http.MethodPost, "/automation/preview", map[string]any{"rule_id": rule["id"], "from": from, "to": to}).Expect(t, http.StatusOK).Data()
	if pv["matched"] != float64(3) || pv["changed"] != float64(3) || pv["scanned"] != float64(5) || pv["truncated"] != false {
		t.Fatalf("preview counts = %v", pv)
	}
	// A draft previews the same.
	draft := c.Do(t, http.MethodPost, "/automation/preview", map[string]any{"from": from, "to": to, "rule": map[string]any{"name": "draft",
		"conditions": []any{autoCond("description", "contains", "text", "ola")}, "actions": []any{autoAct("set_category", "ref_id", transport),
			autoAct("add_tags", "tag_ids", []string{work}), autoAct("append_note", "text", "Claimable"), autoAct("notify")}}}).Expect(t, http.StatusOK).Data()
	if draft["changes"] != pv["changes"] || draft["matched"] != pv["matched"] {
		t.Fatalf("draft preview %v vs saved %v", draft["changes"], pv["changes"])
	}
	type change struct{ tx, field, from, to string }
	norm := func(m map[string]any) string {
		parts := []string{}
		for _, k := range []string{"id", "present", "text"} {
			if v, ok := m[k]; ok {
				parts = append(parts, fmt.Sprint(v))
			}
		}
		return strings.Join(parts, "|")
	}
	var want []change
	skips := map[string][]string{}
	for _, it := range pv["items"].([]any) {
		m := it.(map[string]any)
		txID := m["transaction"].(map[string]any)["id"].(string)
		for _, ch := range m["changes"].([]any) {
			x := ch.(map[string]any)
			field := x["field"].(string)
			if tid, ok := x["tag_id"].(string); ok {
				field += ":" + tid
			}
			want = append(want, change{txID, field, norm(x["from"].(map[string]any)), norm(x["to"].(map[string]any))})
		}
		for _, sk := range m["skipped"].([]any) {
			skips[txID] = append(skips[txID], sk.(map[string]any)["reason"].(string))
		}
	}
	if len(skips[past[1]]) != 2 || !strings.Contains(strings.Join(skips[past[1]], ","), "manual_value") ||
		!strings.Contains(strings.Join(skips[past[0]], ","), "not_for_past") {
		t.Fatalf("skips = %v", skips)
	}
	run := autoRun(t, s, c, rule, from, to)
	if run["status"] != "completed" || run["total"] != float64(5) || run["processed"] != float64(5) || run["matched"] != float64(3) ||
		run["changed"] != float64(3) {
		t.Fatalf("run = %v", run)
	}
	var have []change
	for _, id := range past {
		for _, e := range autoHistory(t, c, id) {
			if e["run_id"] != run["id"] {
				continue
			}
			for _, ch := range e["changes"].([]any) {
				x := ch.(map[string]any)
				field := x["field"].(string)
				if tid, ok := x["tag_id"].(string); ok {
					field += ":" + tid
				}
				have = append(have, change{id, field, norm(x["from"].(map[string]any)), norm(x["to"].(map[string]any))})
			}
		}
	}
	key := func(c change) string { return c.tx + c.field + c.from + c.to }
	sort.Slice(want, func(i, j int) bool { return key(want[i]) < key(want[j]) })
	sort.Slice(have, func(i, j int) bool { return key(have[i]) < key(have[j]) })
	if fmt.Sprint(want) != fmt.Sprint(have) || len(want) != 8 {
		t.Fatalf("preview != result\npreview %v\nresult  %v", want, have)
	}
	if n := notificationsOf(t, c, "automation", "automation_flagged"); n != 0 {
		t.Fatalf("past transactions must not notify (%d)", n)
	}
	if n := notificationsOf(t, c, "automation", "automation_run_finished"); n != 1 {
		t.Fatalf("run finished notifications = %d", n)
	}
	// A second run while... nothing changes: everything is already applied.
	before := map[string]map[string]any{}
	for _, id := range past {
		before[id] = autoTx(t, c, id)
	}
	// The person edits one changed transaction by hand after the run.
	edited := before[past[3]]
	c.Do(t, http.MethodPatch, "/transactions/"+past[3], map[string]any{"version": edited["version"], "category_id": food}).Expect(t, http.StatusOK)

	run = c.Do(t, http.MethodPost, "/automation/runs/"+run["id"].(string)+"/undo", map[string]any{"version": run["version"]}).Expect(t, http.StatusAccepted).Data()
	if run["undo_status"] != "queued" {
		t.Fatalf("undo = %v", run)
	}
	s.RunJobs(t)
	run = c.Do(t, http.MethodGet, "/automation/runs/"+run["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if run["undo_status"] != "completed" || run["undone"] != float64(7) || run["undo_skipped"] != float64(1) {
		t.Fatalf("undone run = %v", run)
	}
	for i, id := range past {
		got := autoTx(t, c, id)
		switch i {
		case 0: // restored exactly: no category, no tags, no notes
			if autoCategoryOf(got) != "" || len(autoTagIDs(got)) != 0 || autoNotes(got) != "" {
				t.Fatalf("not restored: %v %v %q", got["category"], got["tags"], autoNotes(got))
			}
		case 1: // the manual category and note are untouched
			if autoCategoryOf(got) != food || autoNotes(got) != "Office trip" || len(autoTagIDs(got)) != 0 {
				t.Fatalf("manual values = %v %q %v", got["category"], autoNotes(got), got["tags"])
			}
		case 3: // edited by hand after the run: the category stays, the rest goes
			if autoCategoryOf(got) != food || len(autoTagIDs(got)) != 0 || autoNotes(got) != "" {
				t.Fatalf("after undo = %v %v %q", got["category"], got["tags"], autoNotes(got))
			}
		}
	}
	if r := c.Do(t, http.MethodPost, "/automation/runs/"+run["id"].(string)+"/undo", map[string]any{"version": run["version"]}); !strings.Contains(string(r.Raw), "run_already_undone") {
		t.Fatalf("second undo = %s", r.Raw)
	}
	other, _ := s.Login(t, s.Register(t, "autopastsnoop"))
	other.Do(t, http.MethodGet, "/automation/runs/"+run["id"].(string), nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodGet, "/automation/transactions/"+past[0]+"/history", nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPost, "/automation/transactions/"+past[0]+"/undo", map[string]any{}).Expect(t, http.StatusNotFound)
	if r := c.Do(t, http.MethodPost, "/automation/preview", map[string]any{"rule_id": rule["id"], "to": cashDay(-3)}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("future range = %s", r.Raw)
	}
}

// Group proposals are pending suggestions; nothing is shared until the
// person confirms.
func TestAutomationGroupProposalsNeedConfirmation(t *testing.T) {
	s := apitest.New(t, nil)
	a := newPerson(t, s, "autoana", nil)
	b := newPerson(t, s, "autoben", nil)
	gid := createGroup(t, a.c, map[string]any{"name": "Goa trip", "group_type": "trip", "base_currency": "INR"})["id"].(string)
	joinByLink(t, a, b, gid)
	acct := createAccount(t, a.c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "20000"})["id"].(string)
	autoRule(t, a.c, map[string]any{"name": "Goa expenses", "conditions": []any{autoCond("description", "contains", "text", "goa")},
		"actions": []any{autoAct("propose_group", "ref_id", gid)}})
	expenses := func() int {
		return len(a.c.Do(t, http.MethodGet, "/groups/"+gid+"/expenses", nil).Expect(t, http.StatusOK).List())
	}
	tx := createTx(t, a.c, map[string]any{"type": "expense", "account_id": acct, "amount": "3000", "description": "Goa beach shack dinner"})
	tx2 := createTx(t, a.c, map[string]any{"type": "expense", "account_id": acct, "amount": "500", "description": "Goa scooter"})
	s.RunJobs(t)
	if n := expenses(); n != 0 {
		t.Fatalf("a rule created %d group expenses without confirmation", n)
	}
	inbox := a.c.Do(t, http.MethodGet, "/automation/suggestions", nil).Expect(t, http.StatusOK).List()
	if len(inbox) != 2 {
		t.Fatalf("inbox = %v", inbox)
	}
	if n := notificationsOf(t, a.c, "automation", "automation_suggestion"); n != 2 {
		t.Fatalf("suggestion notifications = %d", n)
	}
	var sug, sug2 map[string]any
	for _, x := range inbox {
		m := x.(map[string]any)
		switch m["transaction"].(map[string]any)["id"] {
		case tx["id"]:
			sug = m
		case tx2["id"]:
			sug2 = m
		}
	}
	if sug2 == nil || sug["status"] != "pending" || sug["group_name"] != "Goa trip" || sug["member_count"] != float64(2) || sug["converted"] != false {
		t.Fatalf("suggestion = %v", sug)
	}
	// Only the person sees their proposals.
	b.c.Do(t, http.MethodPost, "/automation/suggestions/"+sug["id"].(string)+"/confirm", map[string]any{"version": sug["version"]}).Expect(t, http.StatusNotFound)
	if n := len(b.c.Do(t, http.MethodGet, "/automation/suggestions", nil).Expect(t, http.StatusOK).List()); n != 0 {
		t.Fatalf("the other member sees %d proposals", n)
	}
	conf := a.c.Do(t, http.MethodPost, "/automation/suggestions/"+sug["id"].(string)+"/confirm", map[string]any{"version": sug["version"]}).
		Expect(t, http.StatusOK).Data()
	if conf["status"] != "confirmed" || conf["group_expense_id"] == nil {
		t.Fatalf("confirmed = %v", conf)
	}
	if r := a.c.Do(t, http.MethodPost, "/automation/suggestions/"+sug["id"].(string)+"/confirm", map[string]any{"version": conf["version"]}); !strings.Contains(string(r.Raw), "suggestion_not_pending") {
		t.Fatalf("second confirm = %s", r.Raw)
	}
	ge := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/expenses/"+conf["group_expense_id"].(string), nil).Expect(t, http.StatusOK).Data()
	if ge["description"] != "Goa beach shack dinner" || ge["split_method"] != "equal" || shareOf(ge, a.id) != "1500.00" || shareOf(ge, b.id) != "1500.00" ||
		ge["my_paid"].(map[string]any)["amount"] != "3000.00" {
		t.Fatalf("group expense = %v", ge)
	}
	if expenses() != 1 {
		t.Fatal("exactly one group expense after one confirmation")
	}
	// The person's own transaction does not change.
	if got := autoTx(t, a.c, tx["id"].(string)); got["type"] != "expense" || money(got, "amount") != "3000.00" {
		t.Fatalf("transaction changed: %v", got)
	}
	// Undo withdraws a pending proposal; a dismissed one is not proposed again.
	h := autoHistory(t, a.c, tx2["id"].(string))
	if len(h) != 1 || h[0]["proposals"].([]any)[0].(map[string]any)["status"] != "pending" {
		t.Fatalf("history = %v", h)
	}
	u := a.c.Do(t, http.MethodPost, "/automation/transactions/"+tx2["id"].(string)+"/undo", map[string]any{"application_id": h[0]["application_id"]}).
		Expect(t, http.StatusOK).Data()
	if u["undone"] != float64(1) || len(a.c.Do(t, http.MethodGet, "/automation/suggestions", nil).Expect(t, http.StatusOK).List()) != 0 {
		t.Fatalf("undo proposal = %v", u)
	}
	tx3 := createTx(t, a.c, map[string]any{"type": "expense", "account_id": acct, "amount": "200", "description": "Goa ferry"})
	inbox = a.c.Do(t, http.MethodGet, "/automation/suggestions", nil).Expect(t, http.StatusOK).List()
	if len(inbox) != 1 {
		t.Fatalf("inbox = %v", inbox)
	}
	s3 := inbox[0].(map[string]any)
	a.c.Do(t, http.MethodPost, "/automation/suggestions/"+s3["id"].(string)+"/dismiss", map[string]any{"version": s3["version"]}).Expect(t, http.StatusOK)
	got := autoTx(t, a.c, tx3["id"].(string))
	a.c.Do(t, http.MethodPatch, "/transactions/"+tx3["id"].(string), map[string]any{"version": got["version"], "notes": "ferry"}).Expect(t, http.StatusOK)
	if n := len(a.c.Do(t, http.MethodGet, "/automation/suggestions?status=all", nil).Expect(t, http.StatusOK).List()); n != 3 {
		t.Fatalf("all proposals = %d", n)
	}
	if expenses() != 1 {
		t.Fatal("dismissing or undoing never shares anything")
	}
}

// Cash Drawer envelopes through the hook, the reimbursable action without
// Reimbursement Claims, and undo of an envelope choice.
func TestAutomationEnvelopeAndUnavailableActions(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "autocash"))
	cash := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "2000"})["id"].(string)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "2000"})["id"].(string)
	env := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", map[string]any{"name": "Milk", "color": "#FFFFFF"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	list := c.Do(t, http.MethodGet, "/automation/rules", nil).Expect(t, http.StatusOK).Data()
	reimbOn := true
	for _, a := range list["unavailable_actions"].([]any) {
		if a == "mark_reimbursable" {
			reimbOn = false
		}
	}
	rule := autoRule(t, c, map[string]any{"name": "Milk from the milk envelope", "conditions": []any{autoCond("description", "contains", "text", "milk")},
		"actions": []any{autoAct("assign_envelope", "ref_id", env["id"]), autoAct("mark_reimbursable", "text", "Acme Corp")}})
	if acts := rule["actions"].([]any); acts[0].(map[string]any)["ref_name"] != "Milk" || acts[1].(map[string]any)["available"] != reimbOn {
		t.Fatalf("actions = %v", acts)
	}
	paid := createTx(t, c, map[string]any{"type": "expense", "account_id": cash, "amount": "60", "description": "Milk packet"})
	board := cashBoard(t, c, cash)
	if e := cashEnvelope(board, "Milk"); e == nil || e["balance"].(map[string]any)["amount"] != "-60.00" {
		t.Fatalf("envelope after rule = %v", board)
	}
	onBank := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "70", "description": "Milk powder"})
	h := autoHistory(t, c, onBank["id"].(string))
	if !reimbOn && len(h) != 0 {
		t.Fatalf("nothing changes on a bank account without reimbursements: %v", h)
	}
	pv := c.Do(t, http.MethodPost, "/automation/preview", map[string]any{"rule_id": rule["id"]}).Expect(t, http.StatusOK).Data()
	reasons := map[string]string{}
	for _, it := range pv["items"].([]any) {
		m := it.(map[string]any)
		for _, sk := range m["skipped"].([]any) {
			x := sk.(map[string]any)
			reasons[m["transaction"].(map[string]any)["id"].(string)+":"+x["action"].(string)] = x["reason"].(string)
		}
	}
	if reasons[onBank["id"].(string)+":assign_envelope"] != "not_cash_account" {
		t.Fatalf("preview reasons = %v", reasons)
	}
	if !reimbOn && reasons[paid["id"].(string)+":mark_reimbursable"] != "action_unavailable" {
		t.Fatalf("without Reimbursement Claims the action is unavailable: %v", reasons)
	}
	// Undo removes the rule's envelope choice (back to Unassigned).
	u := c.Do(t, http.MethodPost, "/automation/transactions/"+paid["id"].(string)+"/undo", map[string]any{}).Expect(t, http.StatusOK).Data()
	if u["undone"].(float64) < 1 {
		t.Fatalf("undo = %v", u)
	}
	board = cashBoard(t, c, cash)
	if e := cashEnvelope(board, "Milk"); e["balance"].(map[string]any)["amount"] != "0.00" {
		t.Fatalf("envelope after undo = %v", e)
	}
	// A choice made by hand is kept.
	paid2 := createTx(t, c, map[string]any{"type": "expense", "account_id": cash, "amount": "30", "description": "Milk again",
		"cash_envelope": map[string]any{"envelope": map[string]any{"mode": "unassigned"}}})
	for _, e := range autoHistory(t, c, paid2["id"].(string)) {
		for _, ch := range e["changes"].([]any) {
			if ch.(map[string]any)["field"] == "envelope" {
				t.Fatal("an envelope chosen by hand must be kept")
			}
		}
	}
}

func TestAutomationApplyRangeIsCapped(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "autocap")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR"})["id"].(string)
	s.Env.ExecWorker(t, `insert into transactions (user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone, description)
		select $1, $2, 'expense', 'outflow', 100, 'INR', now(), current_date - (g % 300), 'Asia/Kolkata', 'bulk' from generate_series(1, 50001) g`, uid, acct)
	rule := autoRule(t, c, map[string]any{"name": "Bulk", "conditions": []any{autoCond("description", "equals", "text", "bulk")},
		"actions": []any{autoAct("append_note", "text", "x")}})
	from := cashDay(400)
	for _, r := range []*apitest.Response{
		c.Do(t, http.MethodPost, "/automation/preview", map[string]any{"rule_id": rule["id"], "from": from}),
		c.Do(t, http.MethodPost, "/automation/rules/"+rule["id"].(string)+"/runs", map[string]any{"from": from, "to": cashDay(0), "version": rule["version"]},
			"Idempotency-Key", key()),
	} {
		if r.ErrorCode() != "DOMAIN_RULE_VIOLATION" || !strings.Contains(string(r.Raw), "apply_range_too_large") || !strings.Contains(string(r.Raw), "50001") {
			t.Fatalf("over the cap = %s", r.Raw)
		}
	}
}

func TestAutomationExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "autoexport")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	food := cashCategory(t, c, "food_dining")
	autoRule(t, c, map[string]any{"name": "Exported rule", "conditions": []any{autoCond("description", "contains", "text", "lunch")},
		"actions": []any{autoAct("set_category", "ref_id", food)}})
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "250", "description": "Team lunch", "notes": "by hand"})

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
	for name, want := range map[string]string{"automation_rules.json": "Exported rule", "automation_applications.json": food,
		"automation_manual_fields.json": "notes", "automation_runs.json": "", "automation_suggestions.json": ""} {
		if _, ok := files[name]; !ok || !strings.Contains(files[name], want) {
			t.Errorf("%s lacks %q: %.300s", name, want, files[name])
		}
	}
	if !strings.Contains(files["automation_rules.json"], "versions") {
		t.Errorf("rules export lacks versions: %.300s", files["automation_rules.json"])
	}

	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, table := range []string{"automation_rules", "automation_rule_versions", "automation_runs", "automation_applications", "automation_changes",
		"automation_suggestions", "automation_manual_fields"} {
		var n int
		if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select count(*) from `+table+` where user_id = $1`, uid).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s keeps %d rows after deletion (%v)", table, n, err)
		}
	}
}
