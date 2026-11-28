package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// cashField is the field of a validation error's first detail.
func cashField(t *testing.T, r *apitest.Response) string {
	t.Helper()
	e, _ := r.Body["error"].(map[string]any)
	ds, _ := e["details"].([]any)
	if len(ds) == 0 {
		t.Fatalf("no error details: %s", r.Raw)
	}
	f, _ := ds[0].(map[string]any)["field"].(string)
	return f
}

// A forgotten ATM withdrawal found at a count is a transfer from the bank
// account (through the ATM shortcut), never income: the balance then equals
// the count, the bank pays the amount and the fee, and only the fee is
// spending. Its inputs are checked item by item.
func TestCashDrawerResolveForgottenATMWithdrawal(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cashatmresolve"))
	cash := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "500",
		"opening_date": cashDay(10)})["id"].(string)
	bank := createAccount(t, c, map[string]any{"name": "HDFC", "account_type": "bank", "currency": "INR", "opening_balance": "10000",
		"opening_date": cashDay(10)})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "USD", "account_type": "bank", "currency": "USD", "opening_balance": "100"})["id"].(string)
	food := cashCategory(t, c, "food_dining")
	today := cashDay(0)
	before := cashTotals(t, c, cashDay(15), today)

	// ₹2,600 counted, ₹500 tracked: ₹2,000 from an ATM and ₹100 received.
	count := cashCount(t, c, cash, map[string]any{"lines": cashLines("note", "500", 5, "note", "100", 1)})
	if money(count, "difference") != "2100.00" || count["status"] != "open" {
		t.Fatalf("count = %v", count)
	}
	resolve := func(items []map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPost, "/cash-drawer/counts/"+count["id"].(string)+"/resolve", map[string]any{"version": count["version"],
			"remainder": "unexplained", "items": items}, "Idempotency-Key", key())
	}
	for _, tc := range []struct {
		item  map[string]any
		field string
		code  string
	}{
		{map[string]any{"type": "atm_withdrawal", "amount": "2000"}, "body.items[0].bank_account_id", ""},
		{map[string]any{"type": "atm_withdrawal", "amount": "2000", "bank_account_id": bank, "category_id": food}, "body.items[0].category_id", ""},
		{map[string]any{"type": "income", "amount": "100", "bank_account_id": bank}, "body.items[0].bank_account_id", ""},
		{map[string]any{"type": "income", "amount": "100", "fee": "5"}, "body.items[0].fee", ""},
		{map[string]any{"type": "atm_withdrawal", "amount": "2000", "bank_account_id": cash}, "body.items[0].bank_account_id", ""},
		{map[string]any{"type": "atm_withdrawal", "amount": "-5", "bank_account_id": bank}, "body.items[0].amount", ""},
		{map[string]any{"type": "atm_withdrawal", "amount": "10", "bank_account_id": usd}, "", "atm_currency_mismatch"},
	} {
		r := resolve([]map[string]any{tc.item}).Expect(t, http.StatusUnprocessableEntity)
		if tc.code != "" {
			if code, _ := convDetail(t, r); code != tc.code {
				t.Errorf("%v: code %s (%s)", tc.item, code, r.Raw)
			}
		} else if f := cashField(t, r); f != tc.field {
			t.Errorf("%v: field %q (%s)", tc.item, f, r.Raw)
		}
	}
	if balance(t, c, cash) != "500.00" || balance(t, c, bank) != "10000.00" {
		t.Fatal("a refused resolve changed balances")
	}

	done := resolve([]map[string]any{
		{"type": "atm_withdrawal", "amount": "2000", "fee": "21", "bank_account_id": bank, "note": "SBI ATM"},
		{"type": "income", "amount": "100"},
	}).Expect(t, http.StatusOK).Data()
	if done["status"] != "resolved" || done["resolution"] != "forgotten_items" {
		t.Fatalf("resolved = %v", done)
	}
	if balance(t, c, cash) != "2600.00" || balance(t, c, bank) != "7979.00" {
		t.Fatalf("balances cash %s bank %s", balance(t, c, cash), balance(t, c, bank))
	}
	var transfer map[string]any
	for _, x := range done["transactions"].([]any) {
		if xm := x.(map[string]any); xm["type"] == "transfer" {
			transfer = xm
		}
	}
	if transfer == nil || transfer["role"] != "forgotten" || transfer["direction"] != "inflow" || money(transfer, "amount") != "2000.00" ||
		transfer["transfer_id"] == nil || transfer["local_date"] != count["local_date"] {
		t.Fatalf("ATM leg = %v", done["transactions"])
	}
	tr := c.Do(t, http.MethodGet, "/transactions/transfers/"+transfer["transfer_id"].(string), nil).Expect(t, http.StatusOK).Data()
	if tr["from_account_id"] != bank || tr["to_account_id"] != cash || money(tr, "fee") != "21.00" {
		t.Fatalf("transfer = %v", tr)
	}
	// Not income: only the fee is spending and only ₹100 is income.
	after := cashTotals(t, c, cashDay(15), today)
	if minor(after["income"])-minor(before["income"]) != 10000 || minor(after["net_expense"])-minor(before["net_expense"]) != 2100 {
		t.Fatalf("income %v → %v, spending %v → %v", before["income"], after["income"], before["net_expense"], after["net_expense"])
	}
	// The detail shows it, and the count is no longer open.
	got := c.Do(t, http.MethodGet, "/cash-drawer/counts/"+count["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if got["status"] != "resolved" || len(got["transactions"].([]any)) != 2 {
		t.Fatalf("count detail = %v", got)
	}
}

// A cash expense created through POST /transactions picks its envelope:
// by default the category's envelope (else Unassigned), stored explicitly;
// it warns before an envelope goes below zero and can take the shortfall
// from another envelope or go negative. Everything else refuses
// cash_envelope, and nothing is saved by a refused request.
func TestCashDrawerTransactionCreateEnvelope(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cashtxenvelope"))
	cash := createAccount(t, c, map[string]any{"name": "Home cash", "account_type": "cash", "currency": "INR", "opening_balance": "1000",
		"opening_date": cashDay(5)})["id"].(string)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100"})["id"].(string)
	groceries := cashCategory(t, c, "groceries")
	newEnv := func(b map[string]any) map[string]any {
		return c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", b, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	}
	g := newEnv(map[string]any{"name": "Groceries", "color": "#2E7D32", "category_id": groceries})
	rent := newEnv(map[string]any{"name": "Rent", "color": "#1565C0"})
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes/split", map[string]any{"balance": "1000", "unassigned": "300",
		"envelopes": []map[string]any{{"envelope_id": g["id"], "amount": "200"}, {"envelope_id": rent["id"], "amount": "500"}}},
		"Idempotency-Key", key()).Expect(t, http.StatusOK)

	post := func(k string, body map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPost, "/transactions", body, "Idempotency-Key", k)
	}
	expense := func(amount string, env map[string]any) map[string]any {
		return map[string]any{"type": "expense", "account_id": cash, "amount": amount, "category_id": groceries, "cash_envelope": env}
	}
	// Default: the category's envelope, shown in the answer and stored as chosen.
	r := post(key(), expense("50", map[string]any{"envelope": map[string]any{"mode": "default"}})).Expect(t, http.StatusCreated).Data()
	ce := r["cash_envelope"].(map[string]any)
	if ce["envelope_id"] != g["id"] || ce["envelope_name"] != "Groceries" || money(ce, "envelope_balance") != "150.00" {
		t.Fatalf("default = %v", ce)
	}
	// Unassigned explicitly, even though the category has an envelope.
	r = post(key(), expense("100", map[string]any{"envelope": map[string]any{"mode": "unassigned"}})).Expect(t, http.StatusCreated).Data()
	if ce = r["cash_envelope"].(map[string]any); ce["envelope_id"] != nil || money(ce, "envelope_balance") != "200.00" {
		t.Fatalf("unassigned = %v", ce)
	}
	b := cashBoard(t, c, cash)
	if money(cashEnvelope(b, "Groceries"), "balance") != "150.00" || money(b, "unassigned") != "200.00" || money(b, "balance") != "850.00" {
		t.Fatalf("board = %v", b)
	}
	kinds := map[string]string{}
	for _, x := range c.Do(t, http.MethodGet, "/cash-drawer/accounts/"+cash+"/envelope-transactions", nil).Expect(t, http.StatusOK).List() {
		xm := x.(map[string]any)
		kinds[xm["transaction_id"].(string)] = xm["assignment"].(string)
	}
	if kinds[r["transaction"].(map[string]any)["id"].(string)] != "unassigned" {
		t.Fatalf("assignments = %v", kinds)
	}

	// Groceries holds 150: 400 from it warns, and nothing is saved.
	k := key()
	count := len(c.Do(t, http.MethodGet, "/transactions?account_id="+cash, nil).Expect(t, http.StatusOK).List())
	warn := post(k, expense("400", map[string]any{"envelope": map[string]any{"mode": "envelope", "envelope_id": g["id"]}})).
		Expect(t, http.StatusUnprocessableEntity)
	if code, p := convDetail(t, warn); code != "envelope_would_go_negative" || p["available"] != "150.00" || p["shortfall"] != "250.00" {
		t.Fatalf("warning = %s %v", code, p)
	}
	if n := len(c.Do(t, http.MethodGet, "/transactions?account_id="+cash, nil).Expect(t, http.StatusOK).List()); n != count || balance(t, c, cash) != "850.00" {
		t.Fatalf("a refused expense was saved (%d → %d)", count, n)
	}
	// Covering from itself or Unassigned-from-Unassigned is a field error.
	bad := post(key(), expense("400", map[string]any{"envelope": map[string]any{"mode": "envelope", "envelope_id": g["id"]},
		"cover": map[string]any{"mode": "envelope", "envelope_id": g["id"]}})).Expect(t, http.StatusUnprocessableEntity)
	if f := cashField(t, bad); f != "body.cash_envelope.cover.envelope_id" {
		t.Fatalf("self cover field = %s", f)
	}
	bad = post(key(), expense("900", map[string]any{"envelope": map[string]any{"mode": "unassigned"},
		"cover": map[string]any{"mode": "unassigned"}})).Expect(t, http.StatusUnprocessableEntity)
	if f := cashField(t, bad); f != "body.cash_envelope.cover.mode" {
		t.Fatalf("unassigned cover field = %s", f)
	}
	// The same key, now taking the shortfall from Rent.
	r = post(k, expense("400", map[string]any{"envelope": map[string]any{"mode": "envelope", "envelope_id": g["id"]},
		"cover": map[string]any{"mode": "envelope", "envelope_id": rent["id"]}})).Expect(t, http.StatusCreated).Data()
	if ce = r["cash_envelope"].(map[string]any); money(ce, "covered") != "250.00" || money(ce, "envelope_balance") != "0.00" {
		t.Fatalf("covered = %v", ce)
	}
	b = cashBoard(t, c, cash)
	if money(cashEnvelope(b, "Rent"), "balance") != "250.00" || money(b, "balance") != "450.00" {
		t.Fatalf("after cover = %v", b)
	}
	// Allowed to go negative.
	r = post(key(), expense("30", map[string]any{"envelope": map[string]any{"mode": "default"}, "allow_negative": true})).
		Expect(t, http.StatusCreated).Data()
	if ce = r["cash_envelope"].(map[string]any); money(ce, "envelope_balance") != "-30.00" {
		t.Fatalf("negative = %v", ce)
	}
	cashAssertSplit(t, cashBoard(t, c, cash))
	// A draft remembers the choice without the check.
	r = post(key(), map[string]any{"type": "expense", "account_id": cash, "amount": "5000", "status": "draft",
		"cash_envelope": map[string]any{"envelope": map[string]any{"mode": "envelope", "envelope_id": rent["id"]}}}).Expect(t, http.StatusCreated).Data()
	if ce = r["cash_envelope"].(map[string]any); ce["envelope_id"] != rent["id"] {
		t.Fatalf("draft = %v", ce)
	}

	// Refused: income, a bank account, another drawer's envelope, another person's account.
	for _, body := range []map[string]any{
		{"type": "income", "account_id": cash, "amount": "10", "cash_envelope": map[string]any{"envelope": map[string]any{"mode": "default"}}},
		{"type": "expense", "account_id": bank, "amount": "10", "cash_envelope": map[string]any{"envelope": map[string]any{"mode": "default"}}},
	} {
		if f := cashField(t, post(key(), body).Expect(t, http.StatusUnprocessableEntity)); f != "body.cash_envelope" {
			t.Errorf("%v: field %s", body, f)
		}
	}
	x, _ := s.Login(t, s.Register(t, "cashtxenvelopesnoop"))
	own := createAccount(t, x, map[string]any{"name": "Mine", "account_type": "cash", "currency": "INR", "opening_balance": "50"})["id"].(string)
	if f := cashField(t, x.Do(t, http.MethodPost, "/transactions", map[string]any{"type": "expense", "account_id": own, "amount": "1",
		"cash_envelope": map[string]any{"envelope": map[string]any{"mode": "envelope", "envelope_id": g["id"]}}}, "Idempotency-Key", key()).
		Expect(t, http.StatusUnprocessableEntity)); f != "body.cash_envelope.envelope.envelope_id" {
		t.Errorf("another drawer's envelope: %s", f)
	}
	// Another person's account is refused like any account not theirs (the
	// transactions convention: a field error that says nothing about it).
	if f := cashField(t, x.Do(t, http.MethodPost, "/transactions", map[string]any{"type": "expense", "account_id": cash, "amount": "1",
		"cash_envelope": map[string]any{"envelope": map[string]any{"mode": "default"}}}, "Idempotency-Key", key()).
		Expect(t, http.StatusUnprocessableEntity)); f != "body.account_id" {
		t.Errorf("another person's account: %s", f)
	}
	if money(cashEnvelope(cashBoard(t, c, cash), "Groceries"), "balance") != "-30.00" {
		t.Fatal("another person changed the envelopes")
	}
	// Without cash_envelope nothing changes: the category default applies.
	createTx(t, c, map[string]any{"type": "expense", "account_id": cash, "amount": "10", "category_id": groceries})
	if money(cashEnvelope(cashBoard(t, c, cash), "Groceries"), "balance") != "-40.00" {
		t.Fatal("plain create no longer follows the category envelope")
	}
}

// Archiving an envelope needs its current version: missing or stale is
// refused. A count reminder opens the drawer (id-only link), and the monthly
// reset is audited with the system as the actor.
func TestCashDrawerArchiveVersionAndResetAudit(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "cashfixesarchive")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	cash := createAccount(t, c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "300"})["id"].(string)
	e := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", map[string]any{"name": "Milk", "color": "#FFFFFF",
		"monthly_target": "100", "reset_monthly": true}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	id := e["id"].(string)
	c.Do(t, http.MethodPost, "/cash-drawer/envelopes/"+id+"/archive", nil).Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPost, "/cash-drawer/envelopes/"+id+"/archive?version=0", nil).Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPatch, "/cash-drawer/envelopes/"+id, map[string]any{"version": e["version"], "name": "Milk and bread"}).Expect(t, http.StatusOK)
	if got := c.Do(t, http.MethodPost, "/cash-drawer/envelopes/"+id+"/archive?version="+cashVersion(e["version"]), nil).
		Expect(t, http.StatusConflict).ErrorCode(); got != "VERSION_CONFLICT" {
		t.Fatalf("stale archive = %s", got)
	}

	// The monthly reset fills it from Unassigned and is audited.
	s.Env.ExecWorker(t, `update cash_envelopes set last_reset_period = '2000-01' where id = $1`, id)
	if err := s.WorkerSvcs.CashDrawer.EnvelopeResets(context.Background()); err != nil {
		t.Fatal(err)
	}
	if bal := money(cashEnvelope(cashBoard(t, c, cash), "Milk and bread"), "balance"); bal != "100.00" {
		t.Fatalf("reset fill = %s", bal)
	}
	var n int
	var actor string
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select count(*), min(actor_kind) from audit_events where user_id = $1
		and entity_type = 'cash_drawer' and action = 'envelopes_reset' and (changes->>'filled_minor')::bigint = 10000`, uid).Scan(&n, &actor); err != nil ||
		n != 1 || actor != "system" {
		t.Fatalf("reset audit = %d %s (%v)", n, actor, err)
	}
	// Run again: nothing moves twice, no second audit event.
	if err := s.WorkerSvcs.CashDrawer.EnvelopeResets(context.Background()); err != nil {
		t.Fatal(err)
	}
	if bal := money(cashEnvelope(cashBoard(t, c, cash), "Milk and bread"), "balance"); bal != "100.00" {
		t.Fatalf("second reset moved money: %s", bal)
	}
	fresh := cashEnvelope(cashBoard(t, c, cash), "Milk and bread")
	c.Do(t, http.MethodPost, "/cash-drawer/envelopes/"+id+"/archive?version="+cashVersion(fresh["version"]), nil).Expect(t, http.StatusOK)
}

// Generated reports carry unexplained cash as its own line in CSV, XLSX and
// PDF: a column of the totals, never a category row.
func TestCashDrawerUnexplainedCashInReports(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cashreport"))
	cash := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "1000",
		"opening_date": cashDay(5)})["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": cash, "amount": "100", "category_id": cashCategory(t, c, "food_dining")})
	// 900 tracked: count 870 → ₹30 unexplained.
	open := cashCount(t, c, cash, map[string]any{"lines": cashLines("note", "500", 1, "note", "200", 1, "note", "100", 1, "note", "50", 1,
		"note", "20", 1)})
	if money(open, "difference") != "-30.00" {
		t.Fatalf("count = %v", open)
	}
	c.Do(t, http.MethodPost, "/cash-drawer/counts/"+open["id"].(string)+"/resolve", map[string]any{"version": open["version"],
		"remainder": "unexplained"}, "Idempotency-Key", key()).Expect(t, http.StatusOK)

	csvRep := reportOf(t, s, c, map[string]any{"report_type": "cash_flow", "format": "csv"})
	text := string(download(t, s, c, csvRep["id"].(string)))
	if !strings.Contains(text, "Unexplained cash") || !strings.Contains(text, "30.00") || !strings.Contains(text, "never part of spending") {
		t.Fatalf("csv lacks the unexplained line:\n%s", text)
	}
	cat := reportOf(t, s, c, map[string]any{"report_type": "category", "format": "csv"})
	text = string(download(t, s, c, cat["id"].(string)))
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimPrefix(line, "\ufeff"), "Food") && strings.Contains(line, "30.00") {
			t.Fatalf("unexplained cash inside a category row: %q", line)
		}
	}
	if !strings.Contains(text, "Unexplained cash") {
		t.Fatalf("category csv lacks the unexplained section:\n%s", text)
	}
	xl := reportOf(t, s, c, map[string]any{"report_type": "cash_flow", "format": "xlsx"})
	raw := download(t, s, c, xl["id"].(string))
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "xl/worksheets/") {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			found = found || bytes.Contains(b, []byte("Unexplained cash"))
		}
	}
	if !found {
		t.Fatal("xlsx lacks the unexplained line")
	}
	pdf := reportOf(t, s, c, map[string]any{"report_type": "cash_flow", "format": "pdf"})
	if pb := download(t, s, c, pdf["id"].(string)); !strings.Contains(pdfText(t, pb), "Unexplained cash") {
		t.Fatal("pdf lacks the unexplained line")
	}
}

// Transactions Cash Drawer records for the person never store English
// text: an ATM withdrawal and a cash deposit (both legs), the ATM fee and a
// count's unexplained difference carry description_code, which clients
// show in the person's language; description holds only a note the person
// typed. Ordinary transfer fees keep their description.
func TestCashDrawerSystemTransactionsCarryDescriptionCodes(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cashdesccodes"))
	cash := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "500",
		"opening_date": cashDay(10)})["id"].(string)
	bank := createAccount(t, c, map[string]any{"name": "HDFC", "account_type": "bank", "currency": "INR", "opening_balance": "10000",
		"opening_date": cashDay(10)})["id"].(string)
	getTx := func(id any) map[string]any {
		return c.Do(t, http.MethodGet, "/transactions/"+id.(string), nil).Expect(t, http.StatusOK).Data()
	}
	check := func(what string, x map[string]any, code string, desc any) {
		t.Helper()
		var want any = code
		if code == "" {
			want = nil
		}
		if x["description_code"] != want || x["description"] != desc {
			t.Errorf("%s: description_code %v description %v, want %s %v", what, x["description_code"], x["description"], code, desc)
		}
	}

	w := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/atm-withdrawals", map[string]any{"bank_account_id": bank, "amount": "2000", "fee": "21"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	check("withdrawal transfer", w, "atm_withdrawal", nil)
	check("withdrawal bank leg", getTx(w["from_transaction_id"]), "atm_withdrawal", nil)
	check("withdrawal cash leg", getTx(w["to_transaction_id"]), "atm_withdrawal", nil)
	fee := getTx(w["fee_transaction_id"])
	check("ATM fee", fee, "atm_fee", nil)
	if fee["type"] != "expense" || money(fee, "amount") != "21.00" {
		t.Fatalf("fee = %v", fee)
	}
	noted := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/atm-withdrawals", map[string]any{"bank_account_id": bank, "amount": "100",
		"note": "SBI ATM"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	check("withdrawal with a note", getTx(noted["to_transaction_id"]), "atm_withdrawal", "SBI ATM")
	d := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/deposits", map[string]any{"bank_account_id": bank, "amount": "300"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	check("deposit transfer", d, "cash_deposit", nil)
	check("deposit cash leg", getTx(d["from_transaction_id"]), "cash_deposit", nil)
	check("deposit bank leg", getTx(d["to_transaction_id"]), "cash_deposit", nil)

	// The envelope list carries the code too.
	seen := false
	for _, x := range c.Do(t, http.MethodGet, "/cash-drawer/accounts/"+cash+"/envelope-transactions", nil).Expect(t, http.StatusOK).List() {
		if xm := x.(map[string]any); xm["transaction_id"] == w["to_transaction_id"] {
			check("envelope list", xm, "atm_withdrawal", nil)
			seen = true
		}
	}
	if !seen {
		t.Error("the ATM withdrawal is not in the envelope list")
	}

	// A count's unexplained difference and a forgotten ATM withdrawal.
	count := cashCount(t, c, cash, map[string]any{"lines": cashLines("note", "500", 5)}) // 2,500 counted, 2,300 tracked
	done := c.Do(t, http.MethodPost, "/cash-drawer/counts/"+count["id"].(string)+"/resolve", map[string]any{"version": count["version"],
		"remainder": "unexplained", "items": []map[string]any{{"type": "atm_withdrawal", "amount": "150", "bank_account_id": bank}}},
		"Idempotency-Key", key()).Expect(t, http.StatusOK).Data()
	if balance(t, c, cash) != "2500.00" {
		t.Fatalf("balance after resolution = %s", balance(t, c, cash))
	}
	for _, x := range done["transactions"].([]any) {
		xm := x.(map[string]any)
		switch xm["role"] {
		case "unexplained":
			check("count unexplained", xm, "cash_count_unexplained", nil)
			check("unexplained transaction", getTx(xm["transaction_id"]), "cash_count_unexplained", nil)
		case "forgotten":
			check("count ATM withdrawal", xm, "atm_withdrawal", nil)
		}
	}

	// An ordinary transfer is unchanged: no code, its fee keeps its text.
	other := c.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": bank, "to_account_id": cash, "amount": "10",
		"fee": "1"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	check("ordinary transfer", other, "", nil)
	check("ordinary fee", getTx(other["fee_transaction_id"]), "", "Transfer fee")
}

// The monthly reset returns every leftover to Unassigned before it fills
// any envelope (so the board order never decides who gets the money), is
// audited per account, and one account that fails is reported without
// holding back the others: it is retried by the next run.
func TestCashDrawerEnvelopeResetOrderingAndIsolation(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "cashresetorder")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	cash := createAccount(t, c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "100"})["id"].(string)
	envelope := func(c *apitest.Client, acct string, body map[string]any) string {
		t.Helper()
		return c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+acct+"/envelopes", body, "Idempotency-Key", key()).
			Expect(t, http.StatusCreated).Data()["id"].(string)
	}
	// Listed first: wants ₹100 a month and keeps its leftover. Listed
	// second: holds the ₹100 and gives its leftover back.
	rent := envelope(c, cash, map[string]any{"name": "Rent", "color": "#112233", "monthly_target": "100", "reset_monthly": true,
		"reset_leftover": "keep"})
	spare := envelope(c, cash, map[string]any{"name": "Spare", "color": "#445566", "reset_monthly": true, "reset_leftover": "return"})
	c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelope-moves", map[string]any{"to_envelope_id": spare, "amount": "100"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)

	// Another person's drawer that cannot be reset this run (its
	// preferences are gone): it fails alone.
	addr2 := s.Register(t, "cashresetbroken")
	c2, _ := s.Login(t, addr2)
	uid2 := userID(t, s, addr2)
	cash2 := createAccount(t, c2, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "50"})["id"].(string)
	broken := envelope(c2, cash2, map[string]any{"name": "Milk", "color": "#778899", "monthly_target": "50", "reset_monthly": true})
	s.Env.ExecWorker(t, `update cash_envelopes set last_reset_period = '2000-01' where id = any($1::uuid[])`, []string{rent, spare, broken})
	s.Env.ExecWorker(t, `delete from user_preferences where user_id = $1`, uid2)
	t.Cleanup(func() {
		s.Env.ExecWorker(t, `update cash_envelopes set reset_monthly = false where account_id = $1`, cash2)
	})

	err := s.WorkerSvcs.CashDrawer.EnvelopeResets(context.Background())
	if err == nil || !strings.Contains(err.Error(), "accounts failed") {
		t.Fatalf("a failing account is not reported: %v", err)
	}
	b := cashBoard(t, c, cash)
	if r, sp := money(cashEnvelope(b, "Rent"), "balance"), money(cashEnvelope(b, "Spare"), "balance"); r != "100.00" || sp != "0.00" ||
		money(b, "unassigned") != "0.00" {
		t.Fatalf("after the reset: rent %s spare %s unassigned %s", r, sp, money(b, "unassigned"))
	}
	var n int
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select count(*) from audit_events where user_id = $1 and entity_type = 'cash_drawer'
		and action = 'envelopes_reset' and (changes->>'returned_minor')::bigint = 10000 and (changes->>'filled_minor')::bigint = 10000
		and (changes->>'envelopes')::int = 2`, uid).Scan(&n); err != nil || n != 1 {
		t.Fatalf("reset audit = %d (%v)", n, err)
	}
	// The broken drawer moved nothing and stays due for the next run.
	var period string
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select coalesce(last_reset_period, '') from cash_envelopes where id = $1`, broken).
		Scan(&period); err != nil || period != "2000-01" {
		t.Fatalf("broken drawer period = %q (%v)", period, err)
	}
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select count(*) from audit_events where user_id = $1 and action = 'envelopes_reset'`,
		uid2).Scan(&n); err != nil || n != 0 {
		t.Fatalf("broken drawer audited %d (%v)", n, err)
	}
}

// Two saves of the denomination preferences at once (adding an old note on
// one screen while hiding a coin on another) wait for each other on the
// per-person, per-currency lock: both succeed and the set is one of them,
// never a mix or a duplicate-key failure.
func TestCashDrawerDenominationPrefsLock(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "cashdenomlock")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	ctx := context.Background()
	conn, err := s.Env.Worker.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	const lockKey = `hashtextextended('cash_denomination_prefs:' || $1::text || ':INR', 0)`
	if _, err := conn.Exec(ctx, `select pg_advisory_lock(`+lockKey+`)`, uid); err != nil {
		t.Fatal(err)
	}
	locked := true
	defer func() {
		if locked {
			_, _ = conn.Exec(ctx, `select pg_advisory_unlock(`+lockKey+`)`, uid)
		}
	}()
	sets := [][]map[string]any{
		{{"kind": "note", "value": "2000"}, {"kind": "coin", "value": "1", "hidden": true}},
		{{"kind": "note", "value": "2000"}, {"kind": "note", "value": "5000"}},
	}
	out := make(chan *apitest.Response, len(sets))
	for _, set := range sets {
		go func(set []map[string]any) {
			out <- c.Do(t, http.MethodPut, "/cash-denominations/INR", map[string]any{"denominations": set})
		}(set)
	}
	waiting := 0
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if err := conn.QueryRow(ctx, `select count(*) from pg_locks where locktype = 'advisory' and not granted
			and ((classid::bigint << 32) | objid::bigint) = `+lockKey, uid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting == len(sets) {
			break
		}
	}
	if _, err := conn.Exec(ctx, `select pg_advisory_unlock(`+lockKey+`)`, uid); err != nil {
		t.Fatal(err)
	}
	locked = false
	r1, r2 := <-out, <-out
	if waiting != len(sets) {
		t.Fatalf("the saves did not wait for the lock (%d waiting): %d %d", waiting, r1.Status, r2.Status)
	}
	if r1.Status != http.StatusOK || r2.Status != http.StatusOK {
		t.Fatalf("saves = %d %s / %d %s", r1.Status, r1.Raw, r2.Status, r2.Raw)
	}
	// The stored preferences are exactly one of the two sets.
	var prefs []string
	rows, err := s.Env.Worker.Pool.Query(ctx, `select kind || ':' || value_minor || ':' || hidden from cash_denomination_prefs
		where user_id = $1 and currency = 'INR' order by 1`, uid)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		prefs = append(prefs, p)
	}
	rows.Close()
	got := strings.Join(prefs, ",")
	if got != "coin:100:true,note:200000:false" && got != "note:200000:false,note:500000:false" {
		t.Fatalf("preferences mixed: %s", got)
	}
}
