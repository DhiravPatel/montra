package api_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// Hardening tests for requirements that were built but untested:
// ACCT-005 (account presentation fields), ACCT-006 (include in overview),
// TXN-022 (consented location text) and CAT-005 (import category mapping).

// hfAccount returns one account from GET /accounts by id.
func hfAccount(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	for _, x := range c.Do(t, http.MethodGet, "/accounts", nil).Expect(t, http.StatusOK).List() {
		if a := x.(map[string]any); a["id"] == id {
			return a
		}
	}
	t.Fatalf("account %s not listed", id)
	return nil
}

// hfMoney returns totals[cur][field].amount, or "" when cur has no entry.
func hfMoney(t *testing.T, list any, cur, field string) string {
	t.Helper()
	l, _ := list.([]any)
	for _, x := range l {
		if m := x.(map[string]any); m["currency"] == cur {
			return money(m, field)
		}
	}
	return ""
}

// ACCT-005: currency, institution label, icon, color, notes and display
// order round-trip through create, get, list and patch; display order
// drives the list order; bad values are refused per field.
func TestHardeningAccountPresentationFieldsRoundTrip(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "hfacctfields"))
	a := createAccount(t, c, map[string]any{"name": "Travel Card", "account_type": "prepaid_card", "currency": "EUR",
		"institution_label": "  Wise  ", "icon": "flight", "color": "#12AB9f", "notes": " For trips abroad ", "display_order": 30,
		"opening_balance": "100.50"})
	id := a["id"].(string)
	want := map[string]any{"currency": "EUR", "institution_label": "Wise", "icon": "flight", "color": "#12AB9f",
		"notes": "For trips abroad", "display_order": float64(30), "include_in_overview": true}
	check := func(label string, got map[string]any, want map[string]any) {
		t.Helper()
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("%s: %s = %v, want %v (%v)", label, k, got[k], v, got)
			}
		}
	}
	check("create", a, want)
	if money(a, "balance") != "100.50" || a["balance"].(map[string]any)["currency"] != "EUR" {
		t.Fatalf("balance in the account currency: %v", a["balance"])
	}
	check("get", c.Do(t, http.MethodGet, "/accounts/"+id, nil).Expect(t, http.StatusOK).Data(), want)
	check("list", hfAccount(t, c, id), want)

	// Display order: lower first, then creation order; a patch reorders.
	b := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "display_order": 10})["id"].(string)
	d := createAccount(t, c, map[string]any{"name": "Default", "account_type": "cash", "currency": "INR"})["id"].(string)
	order := func() []string {
		return ids(c.Do(t, http.MethodGet, "/accounts", nil).Expect(t, http.StatusOK).List(), "id")
	}
	if got := order(); strings.Join(got, ",") != strings.Join([]string{d, b, id}, ",") {
		t.Fatalf("list order by display_order (0, 10, 30) = %v", got)
	}
	cur := c.Do(t, http.MethodGet, "/accounts/"+id, nil).Expect(t, http.StatusOK).Data()
	p := c.Do(t, http.MethodPatch, "/accounts/"+id, map[string]any{"version": cur["version"], "display_order": -5,
		"institution_label": "  Wise Europe ", "icon": "credit_card", "color": "#000000", "notes": " Updated  "}).Expect(t, http.StatusOK).Data()
	want = map[string]any{"currency": "EUR", "institution_label": "Wise Europe", "icon": "credit_card", "color": "#000000",
		"notes": "Updated", "display_order": float64(-5)}
	check("patch", p, want)
	check("get after patch", c.Do(t, http.MethodGet, "/accounts/"+id, nil).Expect(t, http.StatusOK).Data(), want)
	if got := order(); strings.Join(got, ",") != strings.Join([]string{id, d, b}, ",") {
		t.Fatalf("list order after moving the card first = %v", got)
	}
	// A patch that leaves fields out keeps them; empty label and notes clear.
	p = c.Do(t, http.MethodPatch, "/accounts/"+id, map[string]any{"version": p["version"], "name": "Travel"}).Expect(t, http.StatusOK).Data()
	check("partial patch keeps fields", p, want)
	p = c.Do(t, http.MethodPatch, "/accounts/"+id, map[string]any{"version": p["version"], "institution_label": "", "notes": ""}).
		Expect(t, http.StatusOK).Data()
	if _, ok := p["institution_label"]; ok {
		t.Fatalf("empty institution label must clear it: %v", p)
	}
	if _, ok := p["notes"]; ok {
		t.Fatalf("empty notes must clear them: %v", p)
	}

	// Currency: changeable before any transaction other than none exists;
	// locked once the account has transactions.
	e := createAccount(t, c, map[string]any{"name": "Empty", "account_type": "bank", "currency": "INR"})
	e = c.Do(t, http.MethodPatch, "/accounts/"+e["id"].(string), map[string]any{"version": e["version"], "currency": "USD"}).Expect(t, http.StatusOK).Data()
	if e["currency"] != "USD" || e["balance"].(map[string]any)["currency"] != "USD" {
		t.Fatalf("currency change before transactions: %v", e)
	}
	r := c.Do(t, http.MethodPatch, "/accounts/"+id, map[string]any{"version": p["version"], "currency": "USD"})
	gfCoded(t, r, http.StatusUnprocessableEntity, "DOMAIN_RULE_VIOLATION", "currency_locked")

	// Field validation, one field at a time.
	base := func(k string, v any) map[string]any {
		return map[string]any{"name": "X", "account_type": "cash", "currency": "INR", k: v}
	}
	for _, tc := range []struct {
		field string
		value any
	}{
		{"color", "red"}, {"color", "#12345"}, {"icon", strings.Repeat("i", 41)}, {"notes", strings.Repeat("n", 1001)},
		{"institution_label", strings.Repeat("l", 81)}, {"currency", "XYZ"}, {"currency", "inr"}, {"display_order", "first"},
	} {
		r := c.Do(t, http.MethodPost, "/accounts", base(tc.field, tc.value), "Idempotency-Key", key())
		gfField(t, r, "body."+tc.field)
	}
	r = c.Do(t, http.MethodPatch, "/accounts/"+id, map[string]any{"version": p["version"], "color": "blue"})
	gfField(t, r, "body.color")
}

// ACCT-006: an account with include_in_overview=false is left out of the
// dashboard balances and cash flow and of overview_only analytics, but its
// own views (account, list, transactions, unfiltered analytics) still
// count it. Turning it back on restores the totals.
func TestHardeningAccountIncludeInOverview(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "hfoverview"))
	main := createAccount(t, c, map[string]any{"name": "Main", "account_type": "bank", "currency": "INR", "opening_balance": "10000"})["id"].(string)
	biz := createAccount(t, c, map[string]any{"name": "Business", "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"include_in_overview": false})
	bizID := biz["id"].(string)
	if biz["include_in_overview"] != false {
		t.Fatalf("include_in_overview not stored: %v", biz)
	}
	createTx(t, c, map[string]any{"type": "expense", "account_id": main, "amount": "1000", "description": "Groceries"})
	bizTx := createTx(t, c, map[string]any{"type": "expense", "account_id": bizID, "amount": "7000", "description": "Office rent"})
	createTx(t, c, map[string]any{"type": "income", "account_id": bizID, "amount": "20000", "description": "Client payment"})

	dash := c.Do(t, http.MethodGet, "/dashboard/summary", nil).Expect(t, http.StatusOK).Data()
	if got := hfMoney(t, dash["balances"], "INR", "assets"); got != "9000.00" {
		t.Fatalf("dashboard balance must leave the excluded account out: %s (%v)", got, dash["balances"])
	}
	// Recent activity on the dashboard follows the overview too.
	for _, x := range dash["recent_transactions"].([]any) {
		if x.(map[string]any)["account_id"] == bizID {
			t.Fatalf("recent activity lists the excluded account: %v", x)
		}
	}
	if n := dash["balances"].([]any)[0].(map[string]any)["account_count"]; n != float64(1) {
		t.Fatalf("dashboard account_count = %v", n)
	}
	if got := hfMoney(t, dash["cash_flow"], "INR", "net_expense"); got != "1000.00" {
		t.Fatalf("dashboard spending must leave the excluded account out: %s", got)
	}
	if got := hfMoney(t, dash["cash_flow"], "INR", "income"); got != "0.00" && got != "" {
		t.Fatalf("dashboard income must leave the excluded account out: %s", got)
	}
	for _, x := range dash["top_merchants"].([]any) {
		if strings.Contains(strings.ToLower(x.(map[string]any)["name"].(string)), "office") {
			t.Fatalf("excluded account's spending in dashboard merchants: %v", x)
		}
	}
	ov := c.Do(t, http.MethodGet, "/analytics/accounts?overview_only=true", nil).Expect(t, http.StatusOK).Data()
	if got := hfMoney(t, ov["totals"], "INR", "net_worth"); got != "9000.00" {
		t.Fatalf("overview-only net worth = %s", got)
	}
	cf := c.Do(t, http.MethodGet, "/analytics/cash-flow?overview_only=true", nil).Expect(t, http.StatusOK).Data()
	if got := hfMoney(t, cf["totals"], "INR", "net_expense"); got != "1000.00" {
		t.Fatalf("overview-only cash flow = %s", got)
	}

	// Its own views still count it.
	if bal := balance(t, c, bizID); bal != "63000.00" {
		t.Fatalf("excluded account's own balance = %s", bal)
	}
	if a := hfAccount(t, c, bizID); money(a, "balance") != "63000.00" {
		t.Fatalf("excluded account in the list = %v", a)
	}
	all := c.Do(t, http.MethodGet, "/analytics/accounts", nil).Expect(t, http.StatusOK).Data()
	if got := hfMoney(t, all["totals"], "INR", "net_worth"); got != "72000.00" {
		t.Fatalf("net worth over all accounts = %s", got)
	}
	cfAll := c.Do(t, http.MethodGet, "/analytics/cash-flow", nil).Expect(t, http.StatusOK).Data()
	if got := hfMoney(t, cfAll["totals"], "INR", "net_expense"); got != "8000.00" {
		t.Fatalf("cash flow over all accounts = %s", got)
	}
	cfAcct := c.Do(t, http.MethodGet, "/analytics/cash-flow?account_ids="+bizID, nil).Expect(t, http.StatusOK).Data()
	if got := hfMoney(t, cfAcct["totals"], "INR", "income"); got != "20000.00" {
		t.Fatalf("the excluded account's own cash flow = %s", got)
	}
	list := c.Do(t, http.MethodGet, "/transactions?account_id="+bizID, nil).Expect(t, http.StatusOK).List()
	if !contains(ids(list, "id"), bizTx["id"].(string)) {
		t.Fatalf("the excluded account's transactions are still listed: %v", ids(list, "id"))
	}

	// Turning it back on restores the overview totals.
	cur := c.Do(t, http.MethodGet, "/accounts/"+bizID, nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/accounts/"+bizID, map[string]any{"version": cur["version"], "include_in_overview": true}).Expect(t, http.StatusOK)
	dash = c.Do(t, http.MethodGet, "/dashboard/summary", nil).Expect(t, http.StatusOK).Data()
	if got := hfMoney(t, dash["balances"], "INR", "assets"); got != "72000.00" {
		t.Fatalf("dashboard balance after including the account = %s", got)
	}
	if got := hfMoney(t, dash["cash_flow"], "INR", "net_expense"); got != "8000.00" {
		t.Fatalf("dashboard spending after including the account = %s", got)
	}
}

// TXN-022: location_text needs the location consent on create and edit
// (403 CONSENT_REQUIRED without it), is at most 200 characters, and after
// the consent is revoked existing text stays (docs/PRIVACY.md: "location
// can no longer be saved") while new text is refused and clearing works.
func TestHardeningTransactionLocationNeedsConsent(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "hflocation"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	body := func(loc string) map[string]any {
		return map[string]any{"type": "expense", "account_id": acct, "amount": "120", "description": "Coffee", "location_text": loc}
	}
	consentRefused := func(r *apitest.Response) {
		t.Helper()
		if r.Status != http.StatusForbidden || r.ErrorCode() != "CONSENT_REQUIRED" {
			t.Fatalf("want 403 CONSENT_REQUIRED, got %d %s", r.Status, r.Raw)
		}
	}
	// Without consent: refused, nothing saved; blank text is not a location.
	consentRefused(c.Do(t, http.MethodPost, "/transactions", body("Blue Tokai, Indiranagar"), "Idempotency-Key", key()))
	if n := len(c.Do(t, http.MethodGet, "/transactions?account_id="+acct, nil).Expect(t, http.StatusOK).List()); n != 1 {
		t.Fatalf("a refused transaction was saved (%d transactions besides the opening balance)", n-1)
	}
	plain := createTx(t, c, body("   "))
	if _, ok := plain["location_text"]; ok {
		t.Fatalf("blank location saved: %v", plain)
	}
	consentRefused(c.Do(t, http.MethodPatch, "/transactions/"+plain["id"].(string),
		map[string]any{"version": plain["version"], "location_text": "Somewhere"}))

	// With consent: saved trimmed; max 200 characters.
	c.Do(t, http.MethodPost, "/me/consents", map[string]any{"consent_type": "location", "version": "2026-11-01"}).Expect(t, http.StatusCreated)
	tx := createTx(t, c, body("  Blue Tokai, Indiranagar  "))
	if tx["location_text"] != "Blue Tokai, Indiranagar" {
		t.Fatalf("location_text = %v", tx["location_text"])
	}
	max := strings.Repeat("é", 200)
	if got := createTx(t, c, body(max))["location_text"]; got != max {
		t.Fatalf("200-character location not kept: %v", got)
	}
	gfField(t, c.Do(t, http.MethodPost, "/transactions", body(strings.Repeat("a", 201)), "Idempotency-Key", key()), "body.location_text")
	edited := c.Do(t, http.MethodPatch, "/transactions/"+plain["id"].(string),
		map[string]any{"version": plain["version"], "location_text": "Third Wave, Koramangala"}).Expect(t, http.StatusOK).Data()
	if edited["location_text"] != "Third Wave, Koramangala" {
		t.Fatalf("edit with consent: %v", edited["location_text"])
	}
	gfField(t, c.Do(t, http.MethodPatch, "/transactions/"+plain["id"].(string),
		map[string]any{"version": edited["version"], "location_text": strings.Repeat("a", 201)}), "body.location_text")

	// Revoked: existing text stays readable, new text is refused, clearing
	// is allowed (it saves no location).
	c.Do(t, http.MethodDelete, "/me/consents/location", nil).Expect(t, http.StatusOK)
	got := c.Do(t, http.MethodGet, "/transactions/"+tx["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if got["location_text"] != "Blue Tokai, Indiranagar" {
		t.Fatalf("existing location after revoking: %v", got["location_text"])
	}
	consentRefused(c.Do(t, http.MethodPost, "/transactions", body("New place"), "Idempotency-Key", key()))
	consentRefused(c.Do(t, http.MethodPatch, "/transactions/"+tx["id"].(string),
		map[string]any{"version": got["version"], "location_text": "Changed place"}))
	// An edit of other fields keeps the stored location without consent.
	got = c.Do(t, http.MethodPatch, "/transactions/"+tx["id"].(string),
		map[string]any{"version": got["version"], "description": "Flat white"}).Expect(t, http.StatusOK).Data()
	if got["location_text"] != "Blue Tokai, Indiranagar" {
		t.Fatalf("an unrelated edit dropped or refused the location: %v", got)
	}
	cleared := c.Do(t, http.MethodPatch, "/transactions/"+tx["id"].(string),
		map[string]any{"version": got["version"], "location_text": ""}).Expect(t, http.StatusOK).Data()
	if _, ok := cleared["location_text"]; ok {
		t.Fatalf("clearing the location without consent: %v", cleared)
	}
}

// CAT-005: a category chosen for an import row during review is carried
// by the imported transaction; unknown or foreign categories are refused
// on the row (422 body.category_id); a category that no longer fits at
// processing fails the row with invalid_category / error_field
// category_id, and correcting the category then retrying imports it.
func TestHardeningImportRowCategoryMapping(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "hfimportcat"))
	other, _ := s.Login(t, s.Register(t, "hfimportcatother"))
	today := time.Now()
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"opening_date": today.AddDate(0, -1, 0).Format(day)})["id"].(string)
	d := func(n int) string { return ddmmyyyy(today.AddDate(0, 0, -n)) }
	csv := strings.Join([]string{
		"Txn Date,Narration,Ref No,Withdrawal Amt,Deposit Amt,Closing Balance",
		d(6) + ",FRESH MART,,500.00,,49500.00",
		d(5) + ",SALARY ACME,,,30000.00,79500.00",
		d(4) + ",PET STORE,,800.00,,78700.00",
		d(3) + ",BOOK HOUSE,,300.00,,78400.00",
	}, "\n") + "\n"
	b := startImport(t, s, c, acct, []byte(csv))
	bid := b["id"].(string)
	if b["status"] != "preview_ready" {
		t.Fatalf("batch = %v", b)
	}
	rows := importRows(t, c, bid, "ready")
	row := func(desc string) string { return rowContaining(t, rows, desc)["id"].(string) }
	fresh, salary, pets, books := row("FRESH MART"), row("SALARY"), row("PET STORE"), row("BOOK HOUSE")
	patch := func(rid string, body map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPatch, "/imports/"+bid+"/rows/"+rid, body)
	}

	groceries := categoryID(t, c, "Groceries")
	r := patch(fresh, map[string]any{"category_id": groceries}).Expect(t, http.StatusOK).Data()
	if r["category_id"] != groceries || r["status"] != "ready" {
		t.Fatalf("row after choosing a category = %v", r)
	}
	// Unknown, another user's and archived categories are refused at review.
	gfField(t, patch(books, map[string]any{"category_id": uuid.NewString()}), "body.category_id")
	gfField(t, patch(books, map[string]any{"category_id": categoryID(t, other, "Groceries")}), "body.category_id")
	old := c.Do(t, http.MethodPost, "/categories", map[string]any{"name": "Old hobby", "kind": "expense"}).Expect(t, http.StatusCreated).Data()["id"].(string)
	c.Do(t, http.MethodPost, "/categories/"+old+"/archive", nil).Expect(t, http.StatusOK)
	gfField(t, patch(books, map[string]any{"category_id": old}), "body.category_id")
	if got := rowContaining(t, importRows(t, c, bid, "ready"), "BOOK HOUSE"); got["category_id"] != nil {
		t.Fatalf("a refused category was stored on the row: %v", got)
	}
	// Valid at review but no longer usable at processing: an expense
	// category on an inflow row, and a category archived after choosing it.
	patch(salary, map[string]any{"category_id": groceries}).Expect(t, http.StatusOK)
	petsCat := c.Do(t, http.MethodPost, "/categories", map[string]any{"name": "Pets", "kind": "expense"}).Expect(t, http.StatusCreated).Data()["id"].(string)
	patch(pets, map[string]any{"category_id": petsCat}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/categories/"+petsCat+"/archive", nil).Expect(t, http.StatusOK)

	b = batch(t, c, bid)
	c.Do(t, http.MethodPost, "/imports/"+bid+"/confirm", map[string]any{"version": b["version"]}, "Idempotency-Key", key()).Expect(t, http.StatusAccepted)
	s.RunJobs(t)
	b = batch(t, c, bid)
	if b["status"] != "completed_with_errors" || b["imported_count"] != float64(2) || b["failed_count"] != float64(2) {
		t.Fatalf("after processing: status %v imported %v failed %v", b["status"], b["imported_count"], b["failed_count"])
	}
	txCategory := func(rowID string) any {
		t.Helper()
		for _, x := range importRows(t, c, bid, "imported") {
			if x["id"] == rowID {
				tx := c.Do(t, http.MethodGet, "/transactions/"+x["transaction_id"].(string), nil).Expect(t, http.StatusOK).Data()
				if cat, ok := tx["category"].(map[string]any); ok {
					return cat["id"]
				}
				return nil
			}
		}
		t.Fatalf("row %s not imported", rowID)
		return nil
	}
	if got := txCategory(fresh); got != groceries {
		t.Fatalf("imported transaction category = %v, want the row's %s", got, groceries)
	}
	failed := importRows(t, c, bid, "failed")
	if len(failed) != 2 {
		t.Fatalf("failed rows = %v", failed)
	}
	for _, f := range failed {
		if f["error_code"] != "invalid_category" || f["error_field"] != "category_id" || f["error_message"] == nil {
			t.Fatalf("failed row = %v", f)
		}
	}
	if m := rowContaining(t, failed, "SALARY")["error_message"]; !strings.Contains(m.(string), "matches the transaction type") {
		t.Fatalf("kind mismatch message = %v", m)
	}
	if m := rowContaining(t, failed, "PET STORE")["error_message"]; !strings.Contains(m.(string), "archived") {
		t.Fatalf("archived category message = %v", m)
	}

	// Correct the field the row points at, then retry the failed rows.
	salaryCat := categoryID(t, c, "Salary")
	if r := patch(salary, map[string]any{"category_id": salaryCat}).Expect(t, http.StatusOK).Data(); r["category_id"] != salaryCat {
		t.Fatalf("corrected row = %v", r)
	}
	c.Do(t, http.MethodPost, "/categories/"+petsCat+"/restore", nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/imports/"+bid+"/retry-failed", nil).Expect(t, http.StatusOK)
	s.RunJobs(t)
	b = batch(t, c, bid)
	if b["status"] != "completed" || b["imported_count"] != float64(4) || b["failed_count"] != float64(0) {
		t.Fatalf("after retry: status %v imported %v failed %v", b["status"], b["imported_count"], b["failed_count"])
	}
	if got := txCategory(salary); got != salaryCat {
		t.Fatalf("corrected row's transaction category = %v", got)
	}
	if got := txCategory(pets); got != petsCat {
		t.Fatalf("restored category not used: %v", got)
	}
	if got := txCategory(books); got != nil && got == old {
		t.Fatalf("refused category reached the transaction")
	}
	// Imported rows are no longer editable.
	if r := patch(fresh, map[string]any{"category_id": salaryCat}); r.Status != http.StatusConflict {
		t.Fatalf("editing an imported row: %d %s", r.Status, r.Raw)
	}
}
