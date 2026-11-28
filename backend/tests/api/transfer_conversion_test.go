package api_test

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// convDetail is error.details[0] of a coded error.
func convDetail(t *testing.T, r *apitest.Response) (string, map[string]any) {
	t.Helper()
	e, _ := r.Body["error"].(map[string]any)
	ds, _ := e["details"].([]any)
	if len(ds) == 0 {
		t.Fatalf("no error details: %s", r.Raw)
	}
	d := ds[0].(map[string]any)
	p, _ := d["params"].(map[string]any)
	code, _ := d["code"].(string)
	return code, p
}

func convTotals(t *testing.T, c *apitest.Client, from, to string) map[string]any {
	t.Helper()
	cf := c.Do(t, http.MethodGet, "/analytics/cash-flow?from="+from+"&to="+to+"&currency=INR", nil).Expect(t, http.StatusOK).Data()
	return cf["totals"].([]any)[0].(map[string]any)
}

func convSuggestions(t *testing.T, c *apitest.Client, query string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, x := range c.Do(t, http.MethodGet, "/transactions/transfer-suggestions"+query, nil).Expect(t, http.StatusOK).List() {
		out = append(out, x.(map[string]any))
	}
	return out
}

func convGetTx(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/transactions/"+id, nil).Expect(t, http.StatusOK).Data()
}

func convBody(from, to map[string]any) map[string]any {
	return map[string]any{"from_transaction_id": from["id"], "from_version": from["version"], "to_transaction_id": to["id"], "to_version": to["version"]}
}

// withoutVolatile drops the fields a conversion and its undo legitimately
// change (version and timestamps); everything else must be restored.
func withoutVolatile(tx map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range tx {
		if k != "version" && k != "updated_at" {
			out[k] = v
		}
	}
	return out
}

// Two statements, one from each account, carry the two sides of a transfer.
// The pair is suggested with its reasons, converted (idempotently, version
// checked, audited), stops counting as income and spending in the live
// figures and the rollups while both balances stay exact, is listed and
// searchable as a transfer, survives re-importing either statement without
// duplicates, and undo restores both originals exactly. Other users get 404
// everywhere; dismissals persist.
func TestTransferConversionFromImportedStatements(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "convert"))
	today := time.Now()
	d := func(n int) time.Time { return today.AddDate(0, 0, -n) }
	bank := createAccount(t, c, map[string]any{"name": "HDFC Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000",
		"opening_date": d(60).Format(day)})["id"].(string)
	savings := createAccount(t, c, map[string]any{"name": "ICICI Savings", "account_type": "savings", "currency": "INR", "opening_balance": "5000",
		"opening_date": d(60).Format(day)})["id"].(string)
	wallet := createAccount(t, c, map[string]any{"name": "USD Wallet", "account_type": "cash", "currency": "USD", "opening_balance": "100"})["id"].(string)
	cash := createAccount(t, c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "0",
		"opening_date": d(60).Format(day)})["id"].(string)

	bankCSV := strings.Join([]string{
		"Statement for account XXXX1234,,,,",
		"Txn Date,Narration,Ref No,Withdrawal Amt,Deposit Amt,Closing Balance",
		ddmmyyyy(d(10)) + ",SALARY ACME LTD,NEFT77,,\"60,000.00\",\"1,60,000.00\"",
		ddmmyyyy(d(5)) + ",NEFT TRF TO ICICI SAVINGS,NEFT88,\"25,000.00\",,\"1,35,000.00\"",
		ddmmyyyy(d(4)) + ",COFFEE HOUSE,,120.00,,\"1,34,880.00\"",
	}, "\n") + "\n"
	savingsCSV := strings.Join([]string{
		"Statement for account XXXX9876,,,,",
		"Txn Date,Narration,Ref No,Withdrawal Amt,Deposit Amt,Closing Balance",
		ddmmyyyy(d(4)) + ",NEFT CR HDFC BANK,NEFT88,,\"25,000.00\",\"30,000.00\"",
	}, "\n") + "\n"
	importAll := func(acct, csv string, wantImported float64) {
		t.Helper()
		b := startImport(t, s, c, acct, []byte(csv))
		c.Do(t, http.MethodPost, "/imports/"+b["id"].(string)+"/confirm", map[string]any{"version": b["version"]}, "Idempotency-Key", key()).
			Expect(t, http.StatusAccepted)
		s.RunJobs(t)
		if b = batch(t, c, b["id"].(string)); b["status"] != "completed" || b["imported_count"] != wantImported {
			t.Fatalf("import = %v (imported %v)", b["status"], b["imported_count"])
		}
	}
	importAll(bank, bankCSV, 3)
	importAll(savings, savingsCSV, 1)
	// Decoys: another currency, outside the 3-day window, the same account.
	createTx(t, c, map[string]any{"type": "income", "account_id": wallet, "amount": "25000", "local_date": d(5).Format(day), "description": "USD in"})
	createTx(t, c, map[string]any{"type": "income", "account_id": cash, "amount": "25000", "local_date": d(9).Format(day), "description": "Cash in"})
	createTx(t, c, map[string]any{"type": "income", "account_id": bank, "amount": "25000", "local_date": d(5).Format(day), "description": "Bank in"})

	sugg := convSuggestions(t, c, "")
	if len(sugg) != 1 {
		t.Fatalf("suggestions = %v", sugg)
	}
	sg := sugg[0]
	from, to := sg["from"].(map[string]any), sg["to"].(map[string]any)
	if from["account_id"] != bank || to["account_id"] != savings || from["type"] != "expense" || to["type"] != "income" ||
		money(sg, "amount") != "25000.00" || sg["days_apart"] != float64(1) || from["source"] != "import" {
		t.Fatalf("suggestion = %v", sg)
	}
	codes := sg["reason_codes"].([]any)
	for _, want := range []string{"same_amount_and_currency", "one_day_apart", "transfer_wording", "counterpart_account_named", "both_imported"} {
		if !slices.Contains(codes, any(want)) {
			t.Fatalf("reason %s missing from %v", want, codes)
		}
	}
	if len(sg["reasons"].([]any)) != len(codes) || sg["confidence"] == "" {
		t.Fatalf("explanation = %v", sg)
	}
	if got := convSuggestions(t, c, "?account_id="+savings); len(got) != 1 {
		t.Fatalf("account filter = %v", got)
	}
	if got := convSuggestions(t, c, "?account_id="+wallet); len(got) != 0 {
		t.Fatalf("wallet filter = %v", got)
	}
	expID, incID := from["transaction_id"].(string), to["transaction_id"].(string)

	// The expense had a category: conversion clears it and undo restores it.
	var catID string
	for _, x := range c.Do(t, http.MethodGet, "/categories", nil).Expect(t, http.StatusOK).List() {
		if m := x.(map[string]any); m["kind"] == "expense" && catID == "" {
			catID = m["id"].(string)
		}
	}
	exp := convGetTx(t, c, expID)
	exp = c.Do(t, http.MethodPatch, "/transactions/"+expID, map[string]any{"version": exp["version"], "category_id": catID, "tag_names": []string{"moved"}}).
		Expect(t, http.StatusOK).Data()
	inc := convGetTx(t, c, incID)

	// Manual picker from either side lists the counterpart.
	cps := c.Do(t, http.MethodGet, "/transactions/"+incID+"/transfer-counterparts", nil).Expect(t, http.StatusOK).List()
	if len(cps) != 1 || cps[0].(map[string]any)["from"].(map[string]any)["transaction_id"] != expID {
		t.Fatalf("counterparts = %v", cps)
	}

	balBank, balSavings := balance(t, c, bank), balance(t, c, savings)
	win := [2]string{d(70).Format(day), today.Format(day)}
	before := convTotals(t, c, win[0], win[1])
	if money(before, "income") != "135000.00" || money(before, "gross_expense") != "25120.00" {
		t.Fatalf("before = %v", before)
	}
	uid := userIDOf(t, c)
	longPaths := []string{"/analytics/cash-flow?from=" + d(120).Format(day) + "&to=" + today.Format(day) + "&granularity=month",
		"/analytics/income?from=" + d(120).Format(day) + "&to=" + today.Format(day),
		"/analytics/expenses?from=" + d(120).Format(day) + "&to=" + today.Format(day)}
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, c, uid, longPaths)

	// Idempotency-Key is required.
	if r := c.Do(t, http.MethodPost, "/transactions/transfers/convert", convBody(exp, inc)); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("convert without a key: %s", r.Raw)
	}
	// Stale versions are refused.
	stale := convBody(exp, inc)
	stale["from_version"] = exp["version"].(float64) - 1
	if r := c.Do(t, http.MethodPost, "/transactions/transfers/convert", stale, "Idempotency-Key", key()); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale version: %s", r.Raw)
	}
	k := key()
	body := convBody(exp, inc)
	body["origin"] = "suggestion"
	conv := c.Do(t, http.MethodPost, "/transactions/transfers/convert", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	again := c.Do(t, http.MethodPost, "/transactions/transfers/convert", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != conv["id"] {
		t.Fatalf("replay = %s", again.Raw)
	}
	tr := conv["transfer"].(map[string]any)
	trID := tr["id"].(string)
	if conv["status"] != "active" || conv["origin"] != "suggestion" || tr["status"] != "posted" || tr["conversion_id"] != conv["id"] ||
		tr["from_transaction_id"] != expID || tr["to_transaction_id"] != incID || money(tr, "from_amount") != "25000.00" || tr["fee"] != nil {
		t.Fatalf("conversion = %v", conv)
	}
	if n := workerCount(t, s, `select count(*) from transfers where user_id = $1`, uuid.MustParse(uid)); n != 1 {
		t.Fatalf("transfers after a replayed convert = %d", n)
	}
	// The same pair cannot be converted twice.
	if r := c.Do(t, http.MethodPost, "/transactions/transfers/convert", convBody(convGetTx(t, c, expID), convGetTx(t, c, incID)),
		"Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("second conversion: %s", r.Raw)
	} else if code, p := convDetail(t, r); code != "transfer_pair_ineligible" || p["reason"] != "already_transfer" || p["side"] != "from" {
		t.Fatalf("second conversion: %s", r.Raw)
	}

	// Ledger exact, analytics no longer count the pair, the transfer is listed.
	if balance(t, c, bank) != balBank || balance(t, c, savings) != balSavings {
		t.Fatalf("balances moved: %s/%s → %s/%s", balBank, balSavings, balance(t, c, bank), balance(t, c, savings))
	}
	after := convTotals(t, c, win[0], win[1])
	if money(after, "income") != "110000.00" || money(after, "gross_expense") != "120.00" {
		t.Fatalf("after = %v", after)
	}
	legs := c.Do(t, http.MethodGet, "/transactions?type=transfer", nil).Expect(t, http.StatusOK).List()
	if len(legs) != 2 {
		t.Fatalf("transfer legs listed = %v", legs)
	}
	for _, x := range legs {
		l := x.(map[string]any)
		if l["transfer_id"] != trID || l["category"] != nil || l["source"] != "import" {
			t.Fatalf("leg = %v", l)
		}
	}
	if g := c.Do(t, http.MethodGet, "/transactions/transfers/"+trID, nil).Expect(t, http.StatusOK).Data(); g["conversion_id"] != conv["id"] {
		t.Fatalf("transfer = %v", g)
	}
	audit := c.Do(t, http.MethodGet, "/transactions/"+incID+"/audit", nil).Expect(t, http.StatusOK).List()
	if last := audit[len(audit)-1].(map[string]any); last["action"] != "converted_to_transfer" ||
		last["changes"].(map[string]any)["counterpart_transaction_id"] != expID {
		t.Fatalf("audit = %v", last)
	}
	// Search reads the classification live: both legs are found as transfers.
	hits := c.Do(t, http.MethodGet, "/search?q=NEFT&scope=transactions", nil).Expect(t, http.StatusOK).Data()["transactions"].([]any)
	found := 0
	for _, h := range hits {
		if hm := h.(map[string]any); hm["id"] == expID || hm["id"] == incID {
			found++
			if hm["type"] != "transfer" {
				t.Fatalf("search shows %v for a converted leg", hm["type"])
			}
		}
	}
	if found != 2 {
		t.Fatalf("search hits = %v", hits)
	}
	if got := convSuggestions(t, c, ""); len(got) != 0 {
		t.Fatalf("converted pair still suggested: %v", got)
	}
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, c, uid, longPaths)

	// Re-importing either statement creates nothing new.
	for _, re := range []struct{ acct, csv string }{{bank, bankCSV}, {savings, savingsCSV}} {
		b := startImport(t, s, c, re.acct, []byte(re.csv))
		if ready := importRows(t, c, b["id"].(string), "ready"); len(ready) != 0 {
			t.Fatalf("re-import has importable rows: %v", ready)
		}
		for _, r := range importRows(t, c, b["id"].(string), "duplicate") {
			if r["error_code"] != "already_imported" {
				t.Fatalf("re-import row = %v", r)
			}
		}
	}
	if n := workerCount(t, s, `select count(*) from transactions where user_id = $1 and source = 'import'`, uuid.MustParse(uid)); n != 4 {
		t.Fatalf("imported transactions after re-import = %d", n)
	}

	// Another user sees nothing and changes nothing.
	other, _ := s.Login(t, s.Register(t, "convsnoop"))
	otherAcct := createAccount(t, other, map[string]any{"name": "Mine", "account_type": "bank", "currency": "INR", "opening_balance": "10"})["id"].(string)
	mine := createTx(t, other, map[string]any{"type": "expense", "account_id": otherAcct, "amount": "1", "description": "x"})
	other.Do(t, http.MethodGet, "/transactions/"+expID+"/transfer-counterparts", nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPost, "/transactions/transfers/"+trID+"/undo-conversion", nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPost, "/transactions/transfers/convert", map[string]any{"from_transaction_id": mine["id"], "from_version": 1,
		"to_transaction_id": incID, "to_version": 1}, "Idempotency-Key", key()).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPost, "/transactions/transfer-suggestions/dismissals", map[string]any{"from_transaction_id": expID, "to_transaction_id": incID}).
		Expect(t, http.StatusNotFound)
	if got := convSuggestions(t, other, ""); len(got) != 0 {
		t.Fatalf("other user's suggestions = %v", got)
	}

	// Undo restores both originals exactly (and is idempotent).
	undone := c.Do(t, http.MethodPost, "/transactions/transfers/"+trID+"/undo-conversion", nil).Expect(t, http.StatusOK).Data()
	if undone["status"] != "undone" || undone["undone_at"] == nil || undone["transfer"].(map[string]any)["status"] != "unconverted" {
		t.Fatalf("undo = %v", undone)
	}
	if again := c.Do(t, http.MethodPost, "/transactions/transfers/"+trID+"/undo-conversion", nil).Expect(t, http.StatusOK).Data(); again["status"] != "undone" {
		t.Fatalf("second undo = %v", again)
	}
	for _, orig := range []map[string]any{exp, inc} {
		now := convGetTx(t, c, orig["id"].(string))
		if !reflect.DeepEqual(withoutVolatile(now), withoutVolatile(orig)) {
			t.Fatalf("not restored exactly:\nbefore %v\nafter  %v", orig, now)
		}
		if now["version"].(float64) != orig["version"].(float64)+2 {
			t.Fatalf("versions: %v → %v", orig["version"], now["version"])
		}
	}
	audit = c.Do(t, http.MethodGet, "/transactions/"+expID+"/audit", nil).Expect(t, http.StatusOK).List()
	if last := audit[len(audit)-1].(map[string]any); last["action"] != "conversion_undone" {
		t.Fatalf("undo audit = %v", last)
	}
	if n := workerCount(t, s, `select count(*) from audit_events where entity_type = 'transfer' and entity_id = $1 and action in ('converted','conversion_undone')`,
		uuid.MustParse(trID)); n != 2 {
		t.Fatalf("transfer audit events = %d", n)
	}
	if balance(t, c, bank) != balBank || balance(t, c, savings) != balSavings {
		t.Fatal("balances moved on undo")
	}
	if back := convTotals(t, c, win[0], win[1]); !reflect.DeepEqual(back, before) {
		t.Fatalf("analytics after undo = %v, want %v", back, before)
	}
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, c, uid, longPaths)
	if r := c.Do(t, http.MethodDelete, "/transactions/transfers/"+trID, nil); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("voiding an unconverted transfer: %s", r.Raw)
	} else if code, _ := convDetail(t, r); code != "transfer_unconverted" {
		t.Fatalf("voiding an unconverted transfer: %s", r.Raw)
	}

	// Dismissal is durable: the pair is back after undo until dismissed.
	if got := convSuggestions(t, c, ""); len(got) != 1 {
		t.Fatalf("suggestions after undo = %v", got)
	}
	dis := map[string]any{"from_transaction_id": expID, "to_transaction_id": incID}
	if r := c.Do(t, http.MethodPost, "/transactions/transfer-suggestions/dismissals", dis).Expect(t, http.StatusCreated).Data(); r["dismissed_at"] == nil {
		t.Fatalf("dismissal = %v", r)
	}
	c.Do(t, http.MethodPost, "/transactions/transfer-suggestions/dismissals", dis).Expect(t, http.StatusCreated)
	if got := convSuggestions(t, c, ""); len(got) != 0 {
		t.Fatalf("dismissed pair suggested: %v", got)
	}
	if got := convSuggestions(t, c, ""); len(got) != 0 {
		t.Fatalf("dismissal did not persist: %v", got)
	}
	// It can still be converted by hand: it is the best counterpart; the cash
	// income 4 days away is outside the suggestion window but within the
	// 7 days allowed by hand.
	cps = c.Do(t, http.MethodGet, "/transactions/"+expID+"/transfer-counterparts", nil).Expect(t, http.StatusOK).List()
	if len(cps) != 2 || cps[0].(map[string]any)["to"].(map[string]any)["transaction_id"] != incID ||
		cps[1].(map[string]any)["to"].(map[string]any)["account_id"] != cash {
		t.Fatalf("counterparts after dismissal = %v", cps)
	}
	if n := workerCount(t, s, `select count(*) from transfer_pair_dismissals where user_id = $1`, uuid.MustParse(uid)); n != 1 {
		t.Fatalf("dismissal rows = %d", n)
	}
}

// Every ineligible state is refused with a coded reason, before anything
// changes.
func TestTransferConversionRefusesIneligiblePairs(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "convrules"))
	today := time.Now().Format(day)
	ago := func(n int) string { return time.Now().AddDate(0, 0, -n).Format(day) }
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000",
		"opening_date": ago(30)})["id"].(string)
	savings := createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "0",
		"opening_date": ago(30)})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "USD", "account_type": "cash", "currency": "USD", "opening_balance": "0"})["id"].(string)
	old := createAccount(t, c, map[string]any{"name": "Old", "account_type": "bank", "currency": "INR", "opening_balance": "0",
		"opening_date": ago(30)})["id"].(string)
	tx := func(typ, acct, amount, date string, extra ...string) map[string]any {
		b := map[string]any{"type": typ, "account_id": acct, "amount": amount, "local_date": date, "description": typ + " " + amount}
		for i := 0; i+1 < len(extra); i += 2 {
			b[extra[i]] = extra[i+1]
		}
		return createTx(t, c, b)
	}
	refuse := func(name string, from, to map[string]any, wantCode, wantReason string) {
		t.Helper()
		r := c.Do(t, http.MethodPost, "/transactions/transfers/convert", convBody(convGetTx(t, c, from["id"].(string)), convGetTx(t, c, to["id"].(string))),
			"Idempotency-Key", key())
		if r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %s", name, r.Raw)
		}
		code, p := convDetail(t, r)
		if code != wantCode || (wantReason != "" && p["reason"] != wantReason) {
			t.Fatalf("%s: got %s %v, want %s %s", name, code, p, wantCode, wantReason)
		}
	}
	in := tx("income", savings, "500", today)
	refuse("currency", tx("expense", usd, "500", today), in, "transfer_pair_currency_mismatch", "")
	refuse("amount", tx("expense", bank, "499.99", today), in, "transfer_pair_amount_mismatch", "")
	refuse("same account", tx("expense", savings, "500", today), in, "same_account", "")
	e := tx("expense", bank, "500", today)
	refuse("swapped", in, e, "transfer_pair_ineligible", "wrong_direction")
	refuse("dates", tx("expense", bank, "500", ago(8)), in, "transfer_pair_ineligible", "dates_too_far_apart")
	refuse("pending", tx("expense", bank, "500", today, "status", "pending"), in, "transfer_pair_ineligible", "not_posted")
	voided := tx("expense", bank, "500", today)
	c.Do(t, http.MethodDelete, "/transactions/"+voided["id"].(string), nil).Expect(t, http.StatusOK)
	refuse("voided", voided, in, "transfer_pair_ineligible", "voided")
	refunded := tx("expense", bank, "500", today)
	c.Do(t, http.MethodPost, "/transactions/"+refunded["id"].(string)+"/refunds", map[string]any{"amount": "10"}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated)
	refuse("refunded", refunded, in, "transfer_pair_ineligible", "has_linked_refunds")
	// A leg of a recorded transfer.
	rec := c.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": bank, "to_account_id": old, "amount": "500"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	refuse("transfer leg", map[string]any{"id": rec["from_transaction_id"]}, in, "transfer_pair_ineligible", "already_transfer")
	// An archived account.
	inOld := tx("income", old, "500", today)
	c.Do(t, http.MethodPost, "/accounts/"+old+"/archive", nil).Expect(t, http.StatusOK)
	refuse("archived", e, inOld, "transfer_pair_ineligible", "account_inactive")
	// The manual picker explains an ineligible transaction.
	r := c.Do(t, http.MethodGet, "/transactions/"+refunded["id"].(string)+"/transfer-counterparts", nil)
	if code, p := convDetail(t, r); r.Status != http.StatusUnprocessableEntity || code != "transfer_pair_ineligible" || p["reason"] != "has_linked_refunds" {
		t.Fatalf("counterparts of a refunded expense: %s", r.Raw)
	}
	// None of the refused pairs is suggested; the valid one is.
	sugg := convSuggestions(t, c, "")
	if len(sugg) != 1 || sugg[0]["from"].(map[string]any)["transaction_id"] != e["id"] || sugg[0]["to"].(map[string]any)["transaction_id"] != in["id"] {
		t.Fatalf("suggestions = %v", sugg)
	}
	// Undo only applies to converted transfers that are not deleted.
	if r := c.Do(t, http.MethodPost, "/transactions/transfers/"+rec["id"].(string)+"/undo-conversion", nil); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("undo of a recorded transfer: %s", r.Raw)
	} else if code, _ := convDetail(t, r); code != "transfer_not_converted" {
		t.Fatalf("undo of a recorded transfer: %s", r.Raw)
	}
	conv := c.Do(t, http.MethodPost, "/transactions/transfers/convert", convBody(convGetTx(t, c, e["id"].(string)), convGetTx(t, c, in["id"].(string))),
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	trID := conv["transfer_id"].(string)
	c.Do(t, http.MethodDelete, "/transactions/transfers/"+trID, nil).Expect(t, http.StatusOK)
	if r := c.Do(t, http.MethodPost, "/transactions/transfers/"+trID+"/undo-conversion", nil); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("undo of a deleted conversion: %s", r.Raw)
	} else if code, _ := convDetail(t, r); code != "transfer_voided" {
		t.Fatalf("undo of a deleted conversion: %s", r.Raw)
	}
	c.Do(t, http.MethodPost, "/transactions/transfers/"+trID+"/restore", nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/transactions/transfers/"+trID+"/undo-conversion", nil).Expect(t, http.StatusOK)
	if got := convGetTx(t, c, e["id"].(string)); got["type"] != "expense" || got["status"] != "posted" || got["transfer_id"] != nil {
		t.Fatalf("after restore and undo = %v", got)
	}
	c.Do(t, http.MethodGet, "/transactions/"+uuid.NewString()+"/transfer-counterparts", nil).Expect(t, http.StatusNotFound)
	c.Do(t, http.MethodPost, "/transactions/transfers/"+uuid.NewString()+"/undo-conversion", nil).Expect(t, http.StatusNotFound)
}

// Suggestions page with a cursor; every pair appears exactly once.
func TestTransferConversionSuggestionPaging(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "convpage"))
	ago := func(n int) string { return time.Now().AddDate(0, 0, -n).Format(day) }
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000",
		"opening_date": ago(30)})["id"].(string)
	savings := createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "0",
		"opening_date": ago(30)})["id"].(string)
	for k := 1; k <= 3; k++ {
		amt := fmt.Sprintf("%d00", k)
		createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": amt, "local_date": ago(k), "description": "Out"})
		createTx(t, c, map[string]any{"type": "income", "account_id": savings, "amount": amt, "local_date": ago(k), "description": "In"})
	}
	seen := map[string]bool{}
	cursor := ""
	for page := 0; page < 5; page++ {
		q := "/transactions/transfer-suggestions?limit=1"
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		r := c.Do(t, http.MethodGet, q, nil).Expect(t, http.StatusOK)
		for _, x := range r.List() {
			id := x.(map[string]any)["from"].(map[string]any)["transaction_id"].(string)
			if seen[id] {
				t.Fatalf("pair repeated across pages: %s", id)
			}
			seen[id] = true
		}
		meta := r.Body["meta"].(map[string]any)
		cursor, _ = meta["next_cursor"].(string)
		if cursor == "" {
			if meta["has_more"] != false {
				t.Fatalf("meta = %v", meta)
			}
			break
		}
	}
	if len(seen) != 3 {
		t.Fatalf("paged pairs = %d", len(seen))
	}
}

// An expense in a reimbursement claim keeps its type (claim_linked), so it
// is never suggested as a transfer leg, never offered as a counterpart, and
// never takes the place of an eligible expense in a suggested pair.
func TestTransferConversionLeavesOutClaimedExpenses(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "convclaim"))
	today := istToday(t).Format(day)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	savings := createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "0"})["id"].(string)
	claimed := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "1234", "local_date": today,
		"description": "Transfer to savings"})
	c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Trip", "payer_name": "Acme", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": claimed["id"]}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	in := createTx(t, c, map[string]any{"type": "income", "account_id": savings, "amount": "1234", "local_date": today, "description": "From bank"})
	plain := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "1234", "local_date": today, "description": "Move"})

	sugg := convSuggestions(t, c, "")
	if len(sugg) != 1 || sugg[0]["from"].(map[string]any)["transaction_id"] != plain["id"] || sugg[0]["to"].(map[string]any)["transaction_id"] != in["id"] {
		t.Fatalf("suggestions = %v", sugg)
	}
	if got := convSuggestions(t, c, "?account_id="+bank); len(got) != 1 || got[0]["from"].(map[string]any)["transaction_id"] != plain["id"] {
		t.Fatalf("suggestions for the bank = %v", got)
	}
	// The income's counterparts are the unclaimed expense only.
	var from []any
	for _, x := range c.Do(t, http.MethodGet, "/transactions/"+in["id"].(string)+"/transfer-counterparts", nil).Expect(t, http.StatusOK).List() {
		from = append(from, x.(map[string]any)["from"].(map[string]any)["transaction_id"])
	}
	if len(from) != 1 || from[0] != plain["id"] {
		t.Fatalf("counterparts of the income = %v", from)
	}
	// The claimed expense itself explains why it cannot be converted.
	ttExpectCode(t, c.Do(t, http.MethodGet, "/transactions/"+claimed["id"].(string)+"/transfer-counterparts", nil),
		http.StatusUnprocessableEntity, "claim_linked")
	// The suggested pair converts.
	c.Do(t, http.MethodPost, "/transactions/transfers/convert", convBody(convGetTx(t, c, plain["id"].(string)), convGetTx(t, c, in["id"].(string))),
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)
	if got := convSuggestions(t, c, ""); len(got) != 0 {
		t.Fatalf("suggestions after converting = %v", got)
	}
}
