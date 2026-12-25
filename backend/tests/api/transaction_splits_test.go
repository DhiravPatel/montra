package api_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

func starterCategories(t *testing.T, c *apitest.Client) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, x := range c.Do(t, http.MethodGet, "/categories", nil).Expect(t, http.StatusOK).List() {
		if m := x.(map[string]any); m["system_key"] != nil {
			out[m["system_key"].(string)] = m["id"].(string)
		}
	}
	return out
}

func splitLines(lines ...string) []any {
	out := []any{}
	for i := 0; i+1 < len(lines); i += 2 {
		out = append(out, map[string]any{"category_id": lines[i], "amount": lines[i+1]})
	}
	return out
}

func txVersion(m map[string]any) int { return int(m["version"].(float64)) }

// categoryNet maps category id to net expense in /analytics/categories.
func categoryNet(t *testing.T, c *apitest.Client, query string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, x := range c.Do(t, http.MethodGet, "/analytics/categories"+query, nil).Expect(t, http.StatusOK).Data()["categories"].([]any) {
		m := x.(map[string]any)
		if id, ok := m["category_id"].(string); ok {
			out[id] = money(m, "net_expense")
		}
	}
	return out
}

func TestTransactionSplitsEndToEnd(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "splitter"))
	cats := starterCategories(t, c)
	groceries, shopping, health, salary := cats["groceries"], cats["shopping"], cats["healthcare"], cats["salary"]
	acct := createAccount(t, c, map[string]any{"name": "Card", "account_type": "debit_card", "currency": "INR"})["id"].(string)
	bill := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "3000", "category_id": groceries,
		"description": "Supermarket"})
	id := bill["id"].(string)
	path := "/transactions/" + id + "/splits"

	// Validation: totals, duplicates, kinds, counts and versions.
	v := txVersion(bill)
	ttExpectCode(t, c.Do(t, http.MethodPut, path, map[string]any{"version": v, "lines": splitLines(groceries, "2000", shopping, "900")}),
		http.StatusUnprocessableEntity, "split_total_mismatch")
	ttExpectCode(t, c.Do(t, http.MethodPut, path, map[string]any{"version": v, "lines": splitLines(groceries, "2000", groceries, "1000")}),
		http.StatusUnprocessableEntity, "duplicate_category")
	c.Do(t, http.MethodPut, path, map[string]any{"version": v, "lines": splitLines(groceries, "2000", salary, "1000")}).
		Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPut, path, map[string]any{"version": v, "lines": splitLines(groceries, "3000")}).Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPut, path, map[string]any{"version": v, "lines": splitLines(groceries, "3000", shopping, "0")}).
		Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPut, path, map[string]any{"version": v + 5, "lines": splitLines(groceries, "2000", shopping, "1000")}).
		Expect(t, http.StatusConflict)
	ttExpectCode(t, c.Do(t, http.MethodDelete, path+"?version="+strconv.Itoa(v), nil), http.StatusUnprocessableEntity, "not_split")

	// Split ₹3,000 into groceries ₹2,000, clothes ₹700 and medicine ₹300.
	lines := splitLines(groceries, "2000", shopping, "700", health, "300")
	lines[1].(map[string]any)["note"] = "  School   uniform "
	got := c.Do(t, http.MethodPut, path, map[string]any{"version": v, "lines": lines}).Expect(t, http.StatusOK).Data()
	if got["is_split"] != true || got["category"].(map[string]any)["id"] != groceries || txVersion(got) != v+1 {
		t.Fatalf("split transaction = %v", got)
	}
	sl := got["splits"].([]any)
	if len(sl) != 3 || money(sl[1].(map[string]any), "amount") != "700.00" || sl[1].(map[string]any)["note"] != "School uniform" ||
		sl[2].(map[string]any)["category"].(map[string]any)["id"] != health {
		t.Fatalf("split lines = %v", sl)
	}
	v = txVersion(got)

	// Edits that would break the split are refused; others work.
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/transactions/"+id, map[string]any{"version": v, "category_id": shopping}),
		http.StatusUnprocessableEntity, "transaction_split")
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/transactions/"+id, map[string]any{"version": v, "amount": "3500"}),
		http.StatusUnprocessableEntity, "transaction_split")
	got = c.Do(t, http.MethodPatch, "/transactions/"+id, map[string]any{"version": v, "description": "Big Bazaar", "amount": "3000.00",
		"category_id": groceries}).Expect(t, http.StatusOK).Data()
	if got["description"] != "Big Bazaar" || got["is_split"] != true {
		t.Fatalf("descriptive edit of a split transaction = %v", got)
	}
	c.Do(t, http.MethodPost, "/transactions/bulk-update", map[string]any{"transaction_ids": []string{id}, "category_id": shopping,
		"add_tag_ids": []string{}}).Expect(t, http.StatusOK)
	got = c.Do(t, http.MethodGet, "/transactions/"+id, nil).Expect(t, http.StatusOK).Data()
	if got["is_split"] != true || got["category"].(map[string]any)["id"] != groceries || len(got["splits"].([]any)) != 3 {
		t.Fatalf("bulk update collapsed the split: %v", got)
	}
	v = txVersion(got)

	// Lists: any line matches a category filter; is_split shows in lists.
	other := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "100", "category_id": shopping})
	list := c.Do(t, http.MethodGet, "/transactions?category_id="+health, nil).Expect(t, http.StatusOK).List()
	if len(list) != 1 || list[0].(map[string]any)["is_split"] != true {
		t.Fatalf("category filter on a split line = %v", list)
	}
	if n := len(c.Do(t, http.MethodGet, "/transactions?category_id="+shopping, nil).List()); n != 2 {
		t.Fatalf("shopping filter = %d, want the split and the plain expense", n)
	}

	// Category totals count each line in its own category.
	net := categoryNet(t, c, "")
	if net[groceries] != "2000.00" || net[shopping] != "800.00" || net[health] != "300.00" {
		t.Fatalf("category analytics = %v", net)
	}
	cf := c.Do(t, http.MethodGet, "/analytics/cash-flow?category_id="+health, nil).Expect(t, http.StatusOK).Data()
	tot := cf["totals"].([]any)[0].(map[string]any)
	if money(tot, "net_expense") != "300.00" || tot["transaction_count"].(float64) != 1 {
		t.Fatalf("cash flow for one split category = %v", tot)
	}
	cf = c.Do(t, http.MethodGet, "/analytics/cash-flow", nil).Expect(t, http.StatusOK).Data()
	tot = cf["totals"].([]any)[0].(map[string]any)
	if money(tot, "net_expense") != "3100.00" || tot["transaction_count"].(float64) != 2 {
		t.Fatalf("unfiltered cash flow = %v", tot)
	}

	// Budgets count only the lines in their categories.
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	b := c.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Clothes", "budget_type": "category", "period": "monthly", "currency": "INR",
		"limit": "1000", "starts_on": start, "allocations": []any{map[string]any{"category_id": shopping, "limit": "1000"}}}).
		Expect(t, http.StatusCreated).Data()
	bd := c.Do(t, http.MethodGet, "/budgets/"+b["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if p := bd["progress"].(map[string]any); money(p, "spent") != "800.00" {
		t.Fatalf("budget spent = %v", p)
	}
	if n := len(c.Do(t, http.MethodGet, "/budgets/"+b["id"].(string)+"/transactions", nil).Expect(t, http.StatusOK).List()); n != 2 {
		t.Fatalf("budget drill-down = %d", n)
	}

	// A category used only by a split line cannot be deleted.
	if r := c.Do(t, http.MethodDelete, "/categories/"+health, nil); r.Status != http.StatusConflict {
		t.Fatalf("deleting a category used by a split line: %d %s", r.Status, r.Raw)
	}

	// Duplicating copies the lines.
	dup := c.Do(t, http.MethodPost, "/transactions/"+id+"/duplicate", map[string]any{}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()["transaction"].(map[string]any)
	if dup["is_split"] != true || len(dup["splits"].([]any)) != 3 {
		t.Fatalf("duplicate = %v", dup)
	}

	// Splits are private.
	stranger, _ := s.Login(t, s.Register(t, "split-stranger"))
	stranger.Do(t, http.MethodPut, path, map[string]any{"version": v, "lines": splitLines(groceries, "2000", shopping, "1000")}).
		Expect(t, http.StatusNotFound)
	stranger.Do(t, http.MethodDelete, path+"?version="+strconv.Itoa(v), nil).Expect(t, http.StatusNotFound)

	// Only expenses and income split.
	refund := c.Do(t, http.MethodPost, "/transactions/"+other["id"].(string)+"/refunds", map[string]any{"amount": "50"}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()["transaction"].(map[string]any)
	ttExpectCode(t, c.Do(t, http.MethodPut, "/transactions/"+refund["id"].(string)+"/splits", map[string]any{"version": txVersion(refund),
		"lines": splitLines(groceries, "25", shopping, "25")}), http.StatusUnprocessableEntity, "split_not_allowed")

	// Removing the split keeps the largest line's category.
	got = c.Do(t, http.MethodDelete, path+"?version="+strconv.Itoa(v), nil).Expect(t, http.StatusOK).Data()
	if got["is_split"] == true || got["splits"] != nil || got["category"].(map[string]any)["id"] != groceries {
		t.Fatalf("cleared split = %v", got)
	}
	if net = categoryNet(t, c, ""); net[health] != "300.00" || net[groceries] != "5000.00" {
		// the duplicate is still split: groceries 3000 + 2000, healthcare 300 from the copy
		t.Fatalf("category analytics after clearing = %v", net)
	}
}
