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

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/apitest"
)

// Cash-flow Forecast & Safe to Spend (docs/WAVE4_FEATURES.md §1, ADR-069):
// the balance on any day equals today's balance plus the counted items up
// to that day, to the paisa; every counted item appears once; overdue
// items count today; unknown amounts are excluded and counted; a what-if
// saves nothing; safe to spend matches R5; planned items are private,
// exported and deleted with the account.

func fcGet(t *testing.T, c *apitest.Client, query string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/forecast"+query, nil).Expect(t, http.StatusOK).Data()
}

func fcToday(t *testing.T, c *apitest.Client) time.Time {
	t.Helper()
	d, err := time.Parse(day, fcGet(t, c, "")["today"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func fcMinor(v any) int64 { return int64(ttMap(v)["amount_minor"].(float64)) }

func fcList(v any) []any { l, _ := v.([]any); return l }

func fcAccount(t *testing.T, f map[string]any, id string) map[string]any {
	t.Helper()
	for _, a := range fcList(f["accounts"]) {
		if ttMap(a)["account_id"] == id {
			return ttMap(a)
		}
	}
	t.Fatalf("account %s is not in the forecast", id)
	return nil
}

// fcItems indexes the counted items by source kind and label.
func fcItems(f map[string]any, kind, label string) []map[string]any {
	var out []map[string]any
	for _, x := range fcList(f["items"]) {
		if m := ttMap(x); m["source_kind"] == kind && (label == "" || m["label"] == label) {
			out = append(out, m)
		}
	}
	return out
}

func fcExcluded(f map[string]any, kind, reason string) []map[string]any {
	var out []map[string]any
	for _, x := range fcList(f["excluded"]) {
		if m := ttMap(x); m["source_kind"] == kind && m["reason"] == reason {
			out = append(out, m)
		}
	}
	return out
}

// fcCheckBalances proves the acceptance rule from the response alone: for
// every account and every day, balance = opening + the counted items dated
// on or before that day; every key is unique.
func fcCheckBalances(t *testing.T, f map[string]any) {
	t.Helper()
	type effect struct {
		date  string
		delta int64
	}
	effects := map[string][]effect{}
	keys := map[string]bool{}
	for _, x := range fcList(f["items"]) {
		m := ttMap(x)
		k := m["key"].(string)
		if keys[k] {
			t.Fatalf("item %s is counted twice", k)
		}
		keys[k] = true
		amt, date, acct := fcMinor(m["amount"]), m["date"].(string), m["account_id"].(string)
		switch m["direction"] {
		case "in":
			effects[acct] = append(effects[acct], effect{date, amt})
		case "out":
			effects[acct] = append(effects[acct], effect{date, -amt})
		case "transfer":
			effects[acct] = append(effects[acct], effect{date, -amt})
			to := m["to_account_id"].(string)
			effects[to] = append(effects[to], effect{date, amt})
		}
	}
	for _, x := range fcList(f["accounts"]) {
		a := ttMap(x)
		days := fcList(a["days"])
		if len(days) != int(f["horizon_days"].(float64))+1 {
			t.Fatalf("%v has %d days for a horizon of %v", a["name"], len(days), f["horizon_days"])
		}
		for _, dx := range days {
			d := ttMap(dx)
			want := fcMinor(a["opening"])
			for _, e := range effects[a["account_id"].(string)] {
				if e.date <= d["date"].(string) {
					want += e.delta
				}
			}
			if got := fcMinor(d["balance"]); got != want {
				t.Fatalf("%v on %v: balance %d, want opening + counted items = %d", a["name"], d["date"], got, want)
			}
		}
		if fcMinor(a["closing"]) != fcMinor(ttMap(days[len(days)-1])["balance"]) {
			t.Fatalf("%v: closing differs from the last day", a["name"])
		}
	}
}

func fcDayBalance(t *testing.T, a map[string]any, date time.Time) int64 {
	t.Helper()
	for _, dx := range fcList(a["days"]) {
		if d := ttMap(dx); d["date"] == date.Format(day) {
			return fcMinor(d["balance"])
		}
	}
	t.Fatalf("no day %s", date.Format(day))
	return 0
}

func fcSettings(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPut, "/forecast/settings", body).Expect(t, http.StatusOK).Data()
}

func fcPlanned(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/forecast/planned", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

// Every source feeds the forecast once, on the right account and day, and
// the daily balances add up to the paisa.
func TestForecastDailyBalancesFromEverySource(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "forecastall"))

	// No accounts: nothing to project, and it says so.
	empty := fcGet(t, c, "")
	if empty["has_accounts"] != false || len(fcList(empty["accounts"])) != 0 || len(fcList(empty["safe_to_spend"])) != 0 || empty["horizon_days"] != 30.0 {
		t.Fatalf("empty forecast = %v", empty)
	}
	today := fcToday(t, c)
	d := func(n int) string { return today.AddDate(0, 0, n).Format(day) }

	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "150000"})["id"].(string)
	savings := createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "200000"})["id"].(string)
	eur := createAccount(t, c, map[string]any{"name": "Euro", "account_type": "bank", "currency": "EUR", "opening_balance": "900"})["id"].(string)
	loanAcct := createAccount(t, c, map[string]any{"name": "Home loan", "account_type": "loan", "currency": "INR"})["id"].(string)

	// Bills: one upcoming, one overdue, one with a varying amount and no history.
	bill := func(name, amount string, start int, extra map[string]any) string {
		b := map[string]any{"name": name, "frequency": "monthly", "start_date": d(start), "timezone": "UTC", "payment_account_id": bank}
		if amount != "" {
			b["expected_amount"] = amount
		}
		for k, v := range extra {
			b[k] = v
		}
		return c.Do(t, http.MethodPost, "/bills", b, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
	}
	rent := bill("Rent", "20000", 4, nil)
	// A bill does not back-fill past dates, so its first occurrence (today) is
	// moved six days back and marked overdue, as recurring.generate does.
	power := bill("Power", "1800.50", 0, nil)
	s.Env.ExecWorker(t, `update recurring_occurrences set occurrence_date = occurrence_date - 6, due_at = due_at - interval '6 days', status = 'overdue'
		where rule_id = (select recurring_rule_id from bills where id = $1) and occurrence_date = $2`, power, d(0))
	water := bill("Water", "", 7, map[string]any{"currency": "INR"})
	noAcct := c.Do(t, http.MethodPost, "/bills", map[string]any{"name": "Gas", "expected_amount": "850", "frequency": "monthly", "start_date": d(9),
		"timezone": "UTC", "currency": "INR"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)

	rule := func(body map[string]any) string {
		body["timezone"] = "UTC"
		return c.Do(t, http.MethodPost, "/recurring-rules", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
	}
	salary := rule(map[string]any{"kind": "income", "name": "Salary", "frequency": "monthly", "start_date": d(12), "amount": "85000",
		"currency": "INR", "account_id": bank})
	sweep := rule(map[string]any{"kind": "transfer", "name": "Sweep", "frequency": "monthly", "start_date": d(13), "amount": "10000",
		"currency": "INR", "account_id": bank, "to_account_id": savings})
	// A rule that ends inside the horizon stops on its end date: days 2, 9 and 16 only.
	tuition := rule(map[string]any{"kind": "expense", "name": "Tuition", "frequency": "weekly", "start_date": d(2), "end_date": d(16),
		"amount": "1500", "currency": "INR", "account_id": bank})
	rule(map[string]any{"kind": "expense", "name": "Hosting", "frequency": "monthly", "start_date": d(3), "amount": "12.50", "currency": "EUR",
		"account_id": eur})

	sub := c.Do(t, http.MethodPost, "/subscriptions", map[string]any{"name": "Music", "amount": "119", "billing_frequency": "monthly",
		"start_date": d(-25), "next_renewal_date": d(5), "payment_account_id": bank}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)

	// A loan whose next EMI is within 30 days.
	first := time.Date(today.Year(), today.Month(), loanEMIDay, 0, 0, 0, 0, time.UTC)
	if !first.After(today) {
		first = first.AddDate(0, 1, 0)
	}
	loan := loanCreate(t, c, loanBody(loanAcct, first, nil))
	loanID := loan["id"].(string)

	// An FD maturing in 20 days and a SIP, both linked to the bank account.
	fd := invCreate(t, c, map[string]any{"holding_type": "fd", "label": "Short FD", "currency": "INR", "started_on": d(-10), "amount": "50000",
		"rate_percent": "6.5", "tenure_months": 0, "tenure_days": 30, "bank_maturity": "50267.12", "linked_account_id": bank})
	sipOn := today.AddDate(0, 0, 11)
	if sipOn.Day() > 28 {
		sipOn = sipOn.AddDate(0, 0, 4)
	}
	sip := invCreate(t, c, map[string]any{"holding_type": "mutual_fund", "label": "Index fund", "currency": "INR", "started_on": d(0),
		"linked_account_id": bank, "sip": map[string]any{"amount": "5000", "day": sipOn.Day(), "start": d(0)}})

	planned := fcPlanned(t, c, map[string]any{"label": "School fees", "direction": "expense", "amount": "40000", "planned_on": d(8), "account_id": bank})
	if planned["status"] != "open" || planned["state"] != "upcoming" || money(planned, "amount") != "40000.00" || planned["account_name"] != "Bank" {
		t.Fatalf("planned item = %v", planned)
	}

	f := fcGet(t, c, "")
	fcCheckBalances(t, f)
	if f["has_accounts"] != true || f["what_if"] != false || f["spending_source"] != "default" || f["to"] != d(30) {
		t.Fatalf("forecast header = %v %v %v %v", f["has_accounts"], f["what_if"], f["spending_source"], f["to"])
	}
	// Each source once, with its link and account.
	one := func(kind, label string) map[string]any {
		t.Helper()
		items := fcItems(f, kind, label)
		if len(items) != 1 {
			t.Fatalf("%s %q counted %d times: %v", kind, label, len(items), items)
		}
		return items[0]
	}
	if it := one("bill", "Rent"); it["source_id"] != rent || it["date"] != d(4) || it["direction"] != "out" || money(it, "amount") != "20000.00" ||
		it["link"] != "/planning/bills/"+rent || it["account_id"] != bank || it["account_source"] != "item" || it["amount_basis"] != "fixed" {
		t.Fatalf("rent = %v", it)
	}
	// A bill is generated by a recurring rule: it is one item, never also a recurring one.
	if n := len(fcItems(f, "recurring", "Rent")); n != 0 {
		t.Fatalf("the bill's rule is counted again as recurring (%d)", n)
	}
	// An overdue unpaid bill counts today. Its next monthly occurrence is inside the 30-day horizon only
	// when this month has at most 30 days.
	wantPower := 1
	if time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day() <= 30 {
		wantPower = 2
	}
	its := fcItems(f, "bill", "Power")
	if len(its) != wantPower || its[0]["source_id"] != power || its[0]["overdue"] != true || its[0]["date"] != d(0) || its[0]["due_on"] != d(-6) {
		t.Fatalf("overdue bill = %v", its)
	}
	if wantPower == 2 && (its[1]["overdue"] != false || its[0]["key"] == its[1]["key"]) {
		t.Fatalf("next power bill = %v", its)
	}
	if it := one("recurring", "Salary"); it["source_id"] != salary || it["direction"] != "in" || it["date"] != d(12) || it["link"] != "/planning/recurring/"+salary {
		t.Fatalf("salary = %v", it)
	}
	// A transfer rule moves money between two lines on the same day.
	if it := one("recurring", "Sweep"); it["source_id"] != sweep || it["direction"] != "transfer" || it["to_account_id"] != savings || it["to_account_name"] != "Savings" {
		t.Fatalf("sweep = %v", it)
	}
	if got := fcItems(f, "recurring", "Tuition"); len(got) != 3 || got[0]["date"] != d(2) || got[2]["date"] != d(16) || got[0]["source_id"] != tuition {
		t.Fatalf("a rule ending inside the horizon stops on its end date: %v", got)
	}
	if it := one("subscription", "Music"); it["source_id"] != sub || it["date"] != d(5) || it["link"] != "/subscriptions/"+sub {
		t.Fatalf("subscription = %v", it)
	}
	if it := one("deposit_maturity", "Short FD"); it["direction"] != "in" || it["date"] != d(20) || money(it, "amount") != "50267.12" ||
		it["source_id"] != invID(fd) || it["link"] != "/investments/holdings/"+invID(fd) {
		t.Fatalf("deposit maturity = %v", it)
	}
	if it := one("sip", "Index fund"); it["direction"] != "out" || it["date"] != sipOn.Format(day) || money(it, "amount") != "5000.00" || it["source_id"] != invID(sip) {
		t.Fatalf("sip = %v", it)
	}
	if it := one("planned", "School fees"); it["source_id"] != planned["id"] || it["date"] != d(8) || it["link"] != "/forecast/planned" {
		t.Fatalf("planned = %v", it)
	}
	// R2: a varying amount with no history is "amount unknown": listed, excluded and counted.
	if ex := fcExcluded(f, "bill", "amount_unknown"); len(ex) != 1 || ex[0]["source_id"] != water || ex[0]["amount"] != nil {
		t.Fatalf("amount unknown = %v", fcList(f["excluded"]))
	}
	// A bill and a loan EMI that name no account, with no default account yet.
	if ex := fcExcluded(f, "bill", "no_account"); len(ex) != 1 || ex[0]["source_id"] != noAcct {
		t.Fatalf("no account (bill) = %v", ex)
	}
	if ex := fcExcluded(f, "loan_emi", "no_account"); len(ex) != 1 || ex[0]["source_id"] != loanID || ex[0]["due_on"] != first.Format(day) {
		t.Fatalf("no account (EMI) = %v", ex)
	}
	counts := ttMap(f["excluded_counts"])
	if counts["amount_unknown"] != 1.0 || counts["no_account"] != 2.0 || counts["total"] != 3.0 || counts["switched_off"] != 0.0 {
		t.Fatalf("excluded counts = %v", counts)
	}
	// Bank, by hand: 150,000 − 1,800.50 (overdue) today; then tuition, rent, music.
	b := fcAccount(t, f, bank)
	if money(b, "opening") != "150000.00" || fcDayBalance(t, b, today) != 148_199_50 || fcDayBalance(t, b, today.AddDate(0, 0, 2)) != 146_699_50 ||
		fcDayBalance(t, b, today.AddDate(0, 0, 4)) != 126_699_50 || fcDayBalance(t, b, today.AddDate(0, 0, 5)) != 126_580_50 {
		t.Fatalf("bank days = %v", fcList(b["days"])[:6])
	}
	if sv := fcAccount(t, f, savings); fcDayBalance(t, sv, today.AddDate(0, 0, 12)) != 200_000_00 || fcDayBalance(t, sv, today.AddDate(0, 0, 13)) != 210_000_00 {
		t.Fatalf("savings around the sweep = %v", sv["closing"])
	}
	// Currencies stay separate (R3).
	curs := fcList(f["currencies"])
	if len(curs) != 2 || ttMap(curs[0])["currency"] != "EUR" || money(ttMap(curs[0]), "closing") != "887.50" || ttMap(curs[1])["currency"] != "INR" {
		t.Fatalf("currencies = %v", curs)
	}
	// The loan's line is shown, with no buffer and never low.
	if l := fcAccount(t, f, loanAcct); l["is_liability"] != true || l["buffer"] != nil || l["low_days"] != 0.0 {
		t.Fatalf("liability line = %v %v %v", l["is_liability"], l["buffer"], l["low_days"])
	}
	for _, code := range []string{"only_scheduled_counted", "pending_included", "currencies_separate"} {
		if !contains(anyStrings(f["note_codes"]), code) {
			t.Fatalf("note codes = %v", f["note_codes"])
		}
	}

	// A default account for items that name none: the EMI and the Gas bill are now counted from it.
	st := c.Do(t, http.MethodGet, "/forecast/settings", nil).Expect(t, http.StatusOK).Data()
	if st["version"] != 0.0 || st["horizon_days"] != 30.0 || st["include_pending"] != true || st["alert_low_balance"] != false || st["alert_planned_overdue"] != false || st["spending_source"] != "default" {
		t.Fatalf("default settings = %v", st)
	}
	st = fcSettings(t, c, map[string]any{"horizon_days": 30, "include_pending": true, "alert_low_balance": false, "alert_planned_overdue": false,
		"version": 0, "accounts": []map[string]any{{"account_id": bank, "spending": true, "buffer": "5000", "default_for_unassigned": true}}})
	if st["version"] != 1.0 || st["spending_source"] != "chosen" {
		t.Fatalf("saved settings = %v", st)
	}
	f = fcGet(t, c, "")
	fcCheckBalances(t, f)
	emi := one("loan_emi", "SBI Home Loan")
	if emi["account_id"] != bank || emi["account_source"] != "forecast_default" || emi["date"] != first.Format(day) || emi["link"] != "/loans/"+loanID ||
		fcMinor(emi["amount"]) != fcMinor(loan["emi"]) {
		t.Fatalf("EMI from the default account = %v (loan %v)", emi, loan["emi"])
	}
	if gas := one("bill", "Gas"); gas["account_source"] != "forecast_default" || f["default_account_note"] != "forecast_default" {
		t.Fatalf("gas = %v note %v", gas, f["default_account_note"])
	}
	// The EMI is not counted on the loan's own line; a closed loan has no EMI.
	s.Env.ExecWorker(t, `update loans set status = 'closed', closed_reason = 'repaid', closed_at = now() where id = $1`, loanID)
	f = fcGet(t, c, "")
	if n := len(fcItems(f, "loan_emi", "")) + len(fcExcluded(f, "loan_emi", "no_account")); n != 0 {
		t.Fatalf("an EMI of a closed loan is counted (%d)", n)
	}

	// Paying the varying bill once gives it a last amount: "estimate, last amount".
	c.Do(t, http.MethodPost, "/bills/"+water+"/mark-paid", map[string]any{"create_transaction": true, "amount": "2410.50"}, "Idempotency-Key", key()).
		Expect(t, http.StatusOK)
	f = fcGet(t, c, "?horizon_days=60")
	fcCheckBalances(t, f)
	if f["horizon_days"] != 60.0 || f["to"] != d(60) {
		t.Fatalf("horizon override = %v %v", f["horizon_days"], f["to"])
	}
	waters := fcItems(f, "bill", "Water")
	if len(waters) == 0 || waters[0]["amount_basis"] != "estimate_last_amount" || money(waters[0], "amount") != "2410.50" {
		t.Fatalf("estimate, last amount = %v", waters)
	}
	if len(fcExcluded(f, "bill", "amount_unknown")) != 0 {
		t.Fatalf("still unknown after a payment: %v", f["excluded"])
	}
	// The paid occurrence left the forecast; the payment is in the balance instead.
	if money(fcAccount(t, f, bank), "opening") != "147589.50" {
		t.Fatalf("opening after the payment = %v", fcAccount(t, f, bank)["opening"])
	}

	// Archiving an account drops it and its items.
	ev := c.Do(t, http.MethodGet, "/accounts/"+eur, nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPost, "/accounts/"+eur+"/archive", map[string]any{"version": ev["version"]}).Expect(t, http.StatusOK)
	f = fcGet(t, c, "")
	fcCheckBalances(t, f)
	if len(fcList(f["currencies"])) != 1 || len(fcItems(f, "recurring", "Hosting")) != 0 || len(fcExcluded(f, "recurring", "account_inactive")) != 1 {
		t.Fatalf("archived account: currencies %v excluded %v", f["currencies"], f["excluded"])
	}

	// Another person sees none of it.
	other, _ := s.Login(t, s.Register(t, "forecastsnoop"))
	if o := fcGet(t, other, ""); o["has_accounts"] != false || len(fcList(o["items"])) != 0 {
		t.Fatalf("forecast leaked: %v", o)
	}
}

// Card dues as recorded; a cycle with no statement is "amount unknown";
// a card EMI that is also a loan is counted once, in the card's due.
func TestForecastCardDuesAndCardEMIOnce(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "forecastcard"))
	cardsLoansClock(t, s) // 20 Aug 2026, IST
	at := time.Date(2026, time.August, 20, 9, 0, 0, 0, ttIST(t))
	s.Svcs.Forecast.Now = func() time.Time { return at }
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "500000",
		"opening_date": "2026-01-01"})["id"].(string)
	card := cardSetup(t, c, "Regalia", nil) // statement day 15, due day 5
	buy := cardSpend(t, c, card, "expense", "60000", "2026-08-10")
	cardSpend(t, c, card, "expense", "4499.50", "2026-08-11")
	c.Do(t, http.MethodPost, "/cards/"+card+"/statements", map[string]any{"statement_date": "2026-08-15", "statement_amount": "14499.50",
		"minimum_due": "725", "due_date": "2026-09-05"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	// The 60,000 purchase becomes a card EMI: a loan on the card account.
	cardEMIPost(t, c, card, map[string]any{"transaction_id": buy, "kind": "standard", "annual_rate": "15", "tenure_months": 12}).Expect(t, http.StatusCreated)

	f := fcGet(t, c, "?horizon_days=60")
	fcCheckBalances(t, f)
	if f["today"] != "2026-08-20" {
		t.Fatalf("today = %v", f["today"])
	}
	// No default account yet: the due is listed, not counted.
	if ex := fcExcluded(f, "card_due", "no_account"); len(ex) != 1 || money(ex[0], "amount") != "14499.50" {
		t.Fatalf("card due without a paying account = %v", f["excluded"])
	}
	fcSettings(t, c, map[string]any{"horizon_days": 60, "include_pending": true, "alert_low_balance": false, "alert_planned_overdue": false,
		"version": 0, "accounts": []map[string]any{{"account_id": bank, "spending": true, "default_for_unassigned": true}}})
	f = fcGet(t, c, "")
	fcCheckBalances(t, f)
	dues := fcItems(f, "card_due", "Regalia")
	if len(dues) != 1 || dues[0]["date"] != "2026-09-05" || dues[0]["direction"] != "transfer" || dues[0]["account_id"] != bank ||
		dues[0]["to_account_id"] != card || money(dues[0], "amount") != "14499.50" || dues[0]["link"] != "/cards/"+card {
		t.Fatalf("card due = %v", dues)
	}
	// The same amount leaves the bank and lands on the card's line that day.
	cardLine, bankLine := fcAccount(t, f, card), fcAccount(t, f, bank)
	before, _ := time.Parse(day, "2026-09-04")
	if fcDayBalance(t, cardLine, before.AddDate(0, 0, 1))-fcDayBalance(t, cardLine, before) != 14_499_50 ||
		fcDayBalance(t, bankLine, before)-fcDayBalance(t, bankLine, before.AddDate(0, 0, 1)) != 14_499_50 {
		t.Fatalf("the due must move the same amount between the two lines")
	}
	// The next cycle (statement 15 Sep, due 5 Oct) has no statement: amount unknown.
	if ex := fcExcluded(f, "card_due", "amount_unknown"); len(ex) != 1 || ex[0]["due_on"] != "2026-10-05" || ex[0]["amount"] != nil {
		t.Fatalf("a due with no statement recorded = %v", f["excluded"])
	}
	// The card EMI's installments are listed as billed to the card and not counted as their own outflow.
	if n := len(fcItems(f, "loan_emi", "")); n != 0 {
		t.Fatalf("a card EMI is counted again as a loan EMI (%d)", n)
	}
	billed := fcExcluded(f, "loan_emi", "billed_to_card")
	if len(billed) == 0 || ttMap(f["excluded_counts"])["billed_to_card"] != float64(len(billed)) {
		t.Fatalf("billed to card = %v", f["excluded"])
	}
	// Paying the minimum settles the due: it leaves the forecast.
	cardPay(t, c, bank, card, "14499.50", "2026-08-20")
	f = fcGet(t, c, "")
	fcCheckBalances(t, f)
	if n := len(fcItems(f, "card_due", "")); n != 0 {
		t.Fatalf("a paid due is still counted (%d)", n)
	}
}

// R5 worked example, R4 buffers and low days, R6 what-if, pending toggle.
func TestForecastSafeToSpendWhatIfAndLowDays(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "forecastsafe"))
	today := fcToday(t, c)
	d := func(n int) string { return today.AddDate(0, 0, n).Format(day) }
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	cash := createAccount(t, c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "2500"})["id"].(string)
	savings := createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "300000"})["id"].(string)
	card := createAccount(t, c, map[string]any{"name": "Card", "account_type": "credit_card", "currency": "INR"})["id"].(string)
	plan := func(label, dir, amount string, on int, acct string) map[string]any {
		return fcPlanned(t, c, map[string]any{"label": label, "direction": dir, "amount": amount, "planned_on": d(on), "account_id": acct})
	}
	plan("Rent", "expense", "20000", 4, bank)
	plan("Music", "expense", "119", 6, bank)
	plan("Savings fee", "expense", "999", 9, savings)  // not a spending account
	fees := plan("Fees", "expense", "15000", 20, bank) // after the next income
	plan("Bonus", "income", "85000", 10, bank)
	plan("EMI", "expense", "12000", 10, bank) // on income day: not counted

	// Settings: rules first.
	base := func(version int, accounts ...map[string]any) map[string]any {
		return map[string]any{"horizon_days": 30, "include_pending": true, "alert_low_balance": false, "alert_planned_overdue": false,
			"version": version, "accounts": accounts}
	}
	put := func(body map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPut, "/forecast/settings", body)
	}
	cardCode(t, put(base(0, map[string]any{"account_id": card, "spending": true})), http.StatusUnprocessableEntity, "liability_account_no_buffer")
	cardCode(t, put(base(0, map[string]any{"account_id": card, "buffer": "10"})), http.StatusUnprocessableEntity, "liability_account_no_buffer")
	cardCode(t, put(base(0, map[string]any{"account_id": bank, "default_for_unassigned": true}, map[string]any{"account_id": cash,
		"default_for_unassigned": true})), http.StatusUnprocessableEntity, "one_default_account_per_currency")
	put(base(0, map[string]any{"account_id": bank, "buffer": "-1"})).Expect(t, http.StatusUnprocessableEntity)
	put(base(0, map[string]any{"account_id": uuid.NewString(), "spending": true})).Expect(t, http.StatusUnprocessableEntity)
	bad := base(0)
	bad["horizon_days"] = 45
	put(bad).Expect(t, http.StatusUnprocessableEntity)
	if r := put(base(3, map[string]any{"account_id": bank, "spending": true})); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale version: %s", r.Raw)
	}
	st := fcSettings(t, c, base(0, map[string]any{"account_id": bank, "spending": true, "buffer": "5000"},
		map[string]any{"account_id": cash, "spending": true, "buffer": "500"}, map[string]any{"account_id": savings, "buffer": "100000"}))
	if st["version"] != 1.0 || len(fcList(st["accounts"])) != 4 {
		t.Fatalf("settings = %v", st)
	}
	if r := put(base(0, map[string]any{"account_id": bank, "spending": true})); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("second first-save: %s", r.Raw)
	}

	// 50,000 + 2,500 − (rent 20,000 + music 119) − buffers 5,500 = 26,881, up to the day before the bonus.
	f := fcGet(t, c, "")
	fcCheckBalances(t, f)
	safe := fcList(f["safe_to_spend"])
	if len(safe) != 1 {
		t.Fatalf("safe to spend = %v", safe)
	}
	sf := ttMap(safe[0])
	if money(sf, "balance") != "52500.00" || money(sf, "outflows") != "20119.00" || money(sf, "buffers") != "5500.00" || money(sf, "amount") != "26881.00" ||
		sf["short"] != false || sf["next_income_on"] != d(10) || sf["window_to"] != d(9) || sf["before"] != d(10) || sf["no_income_in_horizon"] != false ||
		sf["formula_code"] != "balance_minus_outflows_minus_buffers" {
		t.Fatalf("safe to spend = %v", sf)
	}
	if items := fcList(sf["items"]); len(items) != 2 || ttMap(items[0])["label"] != "Rent" || ttMap(items[1])["label"] != "Music" || len(fcList(sf["accounts"])) != 2 {
		t.Fatalf("counted items = %v accounts = %v", sf["items"], sf["accounts"])
	}
	// The dashboard offers the "Safe to spend" widget.
	hasWidget := false
	for _, x := range c.Do(t, http.MethodGet, "/dashboard/widgets", nil).Expect(t, http.StatusOK).List() {
		hasWidget = hasWidget || ttMap(x)["key"] == "safe_to_spend"
	}
	if !hasWidget {
		t.Fatal("the safe_to_spend dashboard widget is not offered")
	}
	w := c.Do(t, http.MethodGet, "/forecast/safe-to-spend", nil).Expect(t, http.StatusOK).Data()
	if money(ttMap(fcList(w["safe_to_spend"])[0]), "amount") != "26881.00" || w["low_days"] != f["low_days"] || w["has_accounts"] != true {
		t.Fatalf("widget = %v", w)
	}

	// R6: switching an item off changes exactly the days from its date on; a hypothetical item is added; nothing is saved.
	feesKey := "planned:" + fees["id"].(string)
	wi := c.Do(t, http.MethodPost, "/forecast/what-if", map[string]any{"off": []string{feesKey}, "add": []map[string]any{{"label": "New phone",
		"date": d(3), "direction": "out", "amount": "45000", "account_id": bank}}}).Expect(t, http.StatusOK).Data()
	fcCheckBalances(t, wi)
	if wi["what_if"] != true || len(fcExcluded(wi, "planned", "switched_off")) != 1 || len(fcItems(wi, "what_if", "New phone")) != 1 ||
		ttMap(wi["excluded_counts"])["switched_off"] != 1.0 || ttMap(wi["excluded_counts"])["total"] != 0.0 {
		t.Fatalf("what-if = %v / %v", wi["excluded"], wi["excluded_counts"])
	}
	off := c.Do(t, http.MethodPost, "/forecast/what-if", map[string]any{"off": []string{feesKey}}).Expect(t, http.StatusOK).Data()
	b0, b1 := fcAccount(t, f, bank), fcAccount(t, off, bank)
	for i := 0; i <= 30; i++ {
		on := today.AddDate(0, 0, i)
		want := fcDayBalance(t, b0, on)
		if i >= 20 {
			want += 15_000_00
		}
		if got := fcDayBalance(t, b1, on); got != want {
			t.Fatalf("day %d with the item off: %d, want %d", i, got, want)
		}
	}
	// 52,500 − (45,000 + 20,000 + 119) − 5,500 = −18,119: "Short by 18,119 before the bonus", never a negative allowance.
	ws := ttMap(fcList(wi["safe_to_spend"])[0])
	if ws["short"] != true || money(ws, "short_by") != "18119.00" || money(ws, "amount") != "0.00" || ws["before"] != d(10) {
		t.Fatalf("shortfall = %v", ws)
	}
	c.Do(t, http.MethodPost, "/forecast/what-if", map[string]any{"add": []map[string]any{{"label": "x", "date": d(31), "direction": "out",
		"amount": "1", "account_id": bank}}}).Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPost, "/forecast/what-if", map[string]any{"add": []map[string]any{{"label": "x", "date": d(1), "direction": "out",
		"amount": "1", "account_id": uuid.NewString()}}}).Expect(t, http.StatusUnprocessableEntity)
	again := fcGet(t, c, "")
	if len(fcList(again["items"])) != len(fcList(f["items"])) || money(ttMap(fcList(again["safe_to_spend"])[0]), "amount") != "26881.00" {
		t.Fatal("a what-if must save nothing")
	}
	if n := workerCount(t, s, `select count(*) from forecast_planned_items where user_id = (select user_id from financial_accounts where id = $1)`, bank); n != 6 {
		t.Fatalf("planned items after the what-if = %d", n)
	}

	// With no income in the horizon the window is the horizon, and the screen is told so.
	noIncome := c.Do(t, http.MethodPost, "/forecast/what-if", map[string]any{"off": []string{"planned:" + planItemID(t, c, "Bonus")}}).
		Expect(t, http.StatusOK).Data()
	ns := ttMap(fcList(noIncome["safe_to_spend"])[0])
	// 52,500 − (20,000 + 119 + 12,000 + 15,000) − 5,500 = −119.
	if ns["no_income_in_horizon"] != true || ns["next_income_on"] != nil || ns["window_to"] != d(30) || money(ns, "outflows") != "47119.00" ||
		ns["short"] != true || money(ns, "short_by") != "119.00" {
		t.Fatalf("no income in the horizon = %v", ns)
	}

	// R4: low days. Savings never dips under its buffer; the bank does after Fees on day 20?
	// 50,000 − 20,000 − 119 + 85,000 − 12,000 − 15,000 = 87,881: never low. A big planned expense makes it low.
	if f["low_days"] != 0.0 || f["first_low_on"] != nil {
		t.Fatalf("low days = %v %v", f["low_days"], f["first_low_on"])
	}
	plan("Deposit", "expense", "28000", 5, bank) // 50,000 − 20,000 − 28,000 = 2,000 < 5,000 from day 5 to day 9
	f = fcGet(t, c, "")
	fcCheckBalances(t, f)
	b := fcAccount(t, f, bank)
	stretches := fcList(b["low_stretches"])
	if f["low_days"] != 5.0 || f["first_low_on"] != d(5) || b["low_days"] != 5.0 || len(stretches) != 1 || ttMap(stretches[0])["from"] != d(5) ||
		ttMap(stretches[0])["to"] != d(9) || money(ttMap(stretches[0]), "lowest") != "1881.00" || ttMap(stretches[0])["lowest_on"] != d(6) ||
		money(ttMap(b["lowest"]), "balance") != "1881.00" || money(b, "buffer") != "5000.00" {
		t.Fatalf("low stretch = %v lowest %v", stretches, b["lowest"])
	}
	// The planning calendar shows the first low day.
	found := 0
	for _, x := range c.Do(t, http.MethodGet, "/calendar?from="+d(0)+"&to="+d(30), nil).Expect(t, http.StatusOK).List() {
		if m := ttMap(x); m["kind"] == "low_balance" {
			found++
			if m["date"] != d(5) || m["entity_type"] != "account" || m["entity_id"] != bank || m["title"] != "Bank" || m["amount"] != nil || m["status"] != "expected" {
				t.Fatalf("calendar row = %v", m)
			}
		}
	}
	if found != 1 {
		t.Fatalf("low_balance calendar rows = %d", found)
	}
	// The hook the Weekly Review and Health Check read.
	uid := uuid.MustParse(invUID(t, c))
	if err := s.Env.App.WithUserReadTx(context.Background(), uid, func(tx pgx.Tx) error {
		n, err := s.Svcs.Forecast.LowDaysInTx(context.Background(), tx, uid)
		if err != nil || n != 5 {
			t.Fatalf("LowDaysInTx = %d, %v", n, err)
		}
		sum, err := s.Svcs.Forecast.SummaryInTx(context.Background(), tx, uid)
		if err != nil || sum.LowAccounts != 1 || len(sum.Safe) != 1 || sum.Safe[0].AmountMinor != -1_119_00 || !sum.Safe[0].Short || sum.HorizonDays != 30 {
			t.Fatalf("SummaryInTx = %+v, %v", sum, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Pending transactions are part of the tracked balance; the toggle takes them out.
	createTx(t, c, map[string]any{"account_id": bank, "type": "expense", "amount": "700", "local_date": d(0), "status": "pending"})
	f = fcGet(t, c, "")
	fcCheckBalances(t, f)
	if money(fcAccount(t, f, bank), "opening") != "49300.00" || f["pending_count"] != 1.0 || money(fcAccount(t, f, bank), "pending_net") != "-700.00" ||
		f["include_pending"] != true || !contains(anyStrings(f["note_codes"]), "pending_included") {
		t.Fatalf("pending included: %v %v", fcAccount(t, f, bank)["opening"], f["pending_count"])
	}
	f = fcGet(t, c, "?include_pending=false")
	fcCheckBalances(t, f)
	if money(fcAccount(t, f, bank), "opening") != "50000.00" || f["include_pending"] != false || !contains(anyStrings(f["note_codes"]), "pending_excluded") {
		t.Fatalf("pending excluded: %v", fcAccount(t, f, bank)["opening"])
	}
}

func planItemID(t *testing.T, c *apitest.Client, label string) string {
	t.Helper()
	for _, x := range c.Do(t, http.MethodGet, "/forecast/planned?status=all", nil).Expect(t, http.StatusOK).List() {
		if ttMap(x)["label"] == label {
			return ttMap(x)["id"].(string)
		}
	}
	t.Fatalf("no planned item %q", label)
	return ""
}

// Planned items: idempotent create, validation, versioned edits, done with
// a linked transaction, reopen, remove, "did this happen?", the cap, and
// 404 for anyone else.
func TestForecastPlannedItemsLifecycleAndPrivacy(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "forecastplan"))
	other, _ := s.Login(t, s.Register(t, "forecastother"))
	today := fcToday(t, c)
	d := func(n int) string { return today.AddDate(0, 0, n).Format(day) }
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "90000"})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "Dollars", "account_type": "bank", "currency": "USD", "opening_balance": "100"})["id"].(string)
	theirs := createAccount(t, other, map[string]any{"name": "Theirs", "account_type": "bank", "currency": "INR"})["id"].(string)

	body := map[string]any{"label": "  School   fees ", "direction": "expense", "amount": "40000", "planned_on": d(8), "account_id": bank, "notes": "Term 2"}
	k := key()
	p := c.Do(t, http.MethodPost, "/forecast/planned", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	if r := c.Do(t, http.MethodPost, "/forecast/planned", body, "Idempotency-Key", k).Expect(t, http.StatusCreated); r.Headers.Get("Idempotent-Replayed") != "true" ||
		r.Data()["id"] != p["id"] {
		t.Fatalf("replay: %s", r.Raw)
	}
	id := p["id"].(string)
	if p["label"] != "School fees" || p["notes"] != "Term 2" || p["version"] != 1.0 || p["account_active"] != true {
		t.Fatalf("created = %v", p)
	}
	post := func(b map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPost, "/forecast/planned", b, "Idempotency-Key", key())
	}
	with := func(k string, v any) map[string]any {
		b := map[string]any{}
		for kk, vv := range body {
			b[kk] = vv
		}
		b[k] = v
		return b
	}
	gfField(t, post(with("label", "card 4111 1111 1111 1111")), "body.label")
	gfField(t, post(with("planned_on", d(-1))), "body.planned_on")
	gfField(t, post(with("planned_on", d(800))), "body.planned_on")
	gfField(t, post(with("amount", "0")), "body.amount")
	gfField(t, post(with("amount", "10.999")), "body.amount")
	gfField(t, post(with("account_id", theirs)), "body.account_id") // someone else's account
	gfField(t, post(with("label", "   ")), "body.label")
	post(with("direction", "transfer")).Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPost, "/forecast/planned", body).Expect(t, http.StatusUnprocessableEntity) // no Idempotency-Key

	// Another person: 404 on every operation, never 403.
	for _, r := range []*apitest.Response{
		other.Do(t, http.MethodGet, "/forecast/planned/"+id, nil),
		other.Do(t, http.MethodPatch, "/forecast/planned/"+id, map[string]any{"label": "x", "version": 1}),
		other.Do(t, http.MethodPost, "/forecast/planned/"+id+"/done", map[string]any{"version": 1}),
		other.Do(t, http.MethodPost, "/forecast/planned/"+id+"/reopen", map[string]any{"version": 1}),
		other.Do(t, http.MethodDelete, "/forecast/planned/"+id+"?version=1", nil),
		other.Do(t, http.MethodGet, "/forecast/planned/"+id+"/link-candidates", nil),
	} {
		if r.Status != http.StatusNotFound || r.ErrorCode() != "NOT_FOUND" {
			t.Fatalf("another person's planned item: %d %s", r.Status, r.Raw)
		}
	}
	if l := other.Do(t, http.MethodGet, "/forecast/planned?status=all", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("planned items leaked: %v", l)
	}

	// Versioned edits: only the fields sent change.
	patch := func(b map[string]any) *apitest.Response { return c.Do(t, http.MethodPatch, "/forecast/planned/"+id, b) }
	if r := patch(map[string]any{"label": "Fees", "version": 7}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale edit: %s", r.Raw)
	}
	p = patch(map[string]any{"label": "Fees", "amount": "41000.50", "notes": "", "version": 1}).Expect(t, http.StatusOK).Data()
	if p["label"] != "Fees" || money(p, "amount") != "41000.50" || p["notes"] != nil || p["planned_on"] != d(8) || p["version"] != 2.0 {
		t.Fatalf("patched = %v", p)
	}
	// Moving it to an account in another currency needs the amount again.
	r := patch(map[string]any{"account_id": usd, "version": 2})
	if d0, _ := convDetail(t, r); r.Status != http.StatusUnprocessableEntity || d0 != "amount_required_for_currency" {
		t.Fatalf("currency change without an amount: %s", r.Raw)
	}
	p = patch(map[string]any{"account_id": usd, "amount": "500", "version": 2}).Expect(t, http.StatusOK).Data()
	if ttMap(p["amount"])["currency"] != "USD" || p["account_name"] != "Dollars" {
		t.Fatalf("moved = %v", p)
	}
	patch(map[string]any{"account_id": bank, "amount": "41000.50", "version": 3}).Expect(t, http.StatusOK)

	// Done with the transaction that happened: it must match, and one transaction backs one item.
	income := createTx(t, c, map[string]any{"account_id": bank, "type": "income", "amount": "41000.50", "local_date": d(0)})["id"].(string)
	paid := createTx(t, c, map[string]any{"account_id": bank, "type": "expense", "amount": "41000.50", "local_date": d(0)})["id"].(string)
	createTx(t, c, map[string]any{"account_id": bank, "type": "expense", "amount": "39000", "local_date": d(0)})
	foreign := createTx(t, c, map[string]any{"account_id": usd, "type": "expense", "amount": "5", "local_date": d(0)})["id"].(string)
	cands := c.Do(t, http.MethodGet, "/forecast/planned/"+id+"/link-candidates", nil).Expect(t, http.StatusOK).List()
	if len(cands) != 2 || ttMap(cands[0])["transaction_id"] != paid || ttMap(cands[0])["same_amount"] != true || ttMap(cands[1])["same_amount"] != false {
		t.Fatalf("link candidates = %v", cands)
	}
	done := func(b map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPost, "/forecast/planned/"+id+"/done", b)
	}
	for tx, reason := range map[string]string{income: "direction", foreign: "currency"} {
		r := done(map[string]any{"transaction_id": tx, "version": 4})
		if d0, params := convDetail(t, r); r.Status != http.StatusUnprocessableEntity || d0 != "planned_transaction_mismatch" || params["reason"] != reason {
			t.Fatalf("mismatch (%s): %s", reason, r.Raw)
		}
	}
	gfField(t, done(map[string]any{"transaction_id": uuid.NewString(), "version": 4}), "body.transaction_id")
	p = done(map[string]any{"transaction_id": paid, "version": 4}).Expect(t, http.StatusOK).Data()
	if p["status"] != "done" || p["state"] != "done" || p["transaction_id"] != paid || p["done_at"] == nil || p["version"] != 5.0 {
		t.Fatalf("done = %v", p)
	}
	cardCode(t, done(map[string]any{"version": 5}), http.StatusConflict, "planned_item_done")
	cardCode(t, patch(map[string]any{"label": "x", "version": 5}), http.StatusConflict, "planned_item_done")
	// A done item has left the forecast and the open list.
	if n := len(fcItems(fcGet(t, c, ""), "planned", "")); n != 0 {
		t.Fatalf("a done item is still in the forecast (%d)", n)
	}
	if l := c.Do(t, http.MethodGet, "/forecast/planned", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("open list = %v", l)
	}
	if l := c.Do(t, http.MethodGet, "/forecast/planned?status=done", nil).Expect(t, http.StatusOK).List(); len(l) != 1 {
		t.Fatalf("done list = %v", l)
	}
	second := fcPlanned(t, c, map[string]any{"label": "Tyres", "direction": "expense", "amount": "9000", "planned_on": d(3), "account_id": bank})
	sid := second["id"].(string)
	cardCode(t, c.Do(t, http.MethodPost, "/forecast/planned/"+sid+"/done", map[string]any{"transaction_id": paid, "version": 1}), http.StatusConflict,
		"planned_transaction_already_linked")
	cardCode(t, c.Do(t, http.MethodPost, "/forecast/planned/"+sid+"/reopen", map[string]any{"version": 1}), http.StatusConflict, "planned_item_open")
	// Reopen: back in the forecast, link removed.
	p = c.Do(t, http.MethodPost, "/forecast/planned/"+id+"/reopen", map[string]any{"version": 5}).Expect(t, http.StatusOK).Data()
	if p["status"] != "open" || p["transaction_id"] != nil || p["done_at"] != nil {
		t.Fatalf("reopened = %v", p)
	}
	if n := len(fcItems(fcGet(t, c, ""), "planned", "")); n != 2 {
		t.Fatalf("planned items in the forecast = %d", n)
	}

	// A planned item whose date has passed stays listed ("did this happen?") and counts today.
	s.Svcs.Forecast.Now = func() time.Time { return time.Now().AddDate(0, 0, 5) }
	l := c.Do(t, http.MethodGet, "/forecast/planned", nil).Expect(t, http.StatusOK).List()
	if len(l) != 2 || ttMap(l[0])["label"] != "Tyres" || ttMap(l[0])["state"] != "past_due" || ttMap(l[1])["state"] != "upcoming" {
		t.Fatalf("past due list = %v", l)
	}
	f := fcGet(t, c, "")
	if it := fcItems(f, "planned", "Tyres"); len(it) != 1 || it[0]["overdue"] != true || it[0]["date"] != f["today"] || it[0]["due_on"] != d(3) {
		t.Fatalf("past-due planned item in the forecast = %v", it)
	}
	// Its stored past date may stay when other fields are edited.
	c.Do(t, http.MethodPatch, "/forecast/planned/"+sid, map[string]any{"label": "Tyres x4", "planned_on": d(3), "version": 1}).Expect(t, http.StatusOK)
	gfField(t, c.Do(t, http.MethodPatch, "/forecast/planned/"+sid, map[string]any{"planned_on": d(4), "version": 2}), "body.planned_on")
	s.Svcs.Forecast.Now = nil

	// Remove: gone from the lists and the forecast, 404 afterwards, kept as history.
	c.Do(t, http.MethodDelete, "/forecast/planned/"+sid+"?version=1", nil).Expect(t, http.StatusConflict)
	c.Do(t, http.MethodDelete, "/forecast/planned/"+sid+"?version=2", nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodGet, "/forecast/planned/"+sid, nil).Expect(t, http.StatusNotFound)
	c.Do(t, http.MethodDelete, "/forecast/planned/"+sid+"?version=3", nil).Expect(t, http.StatusNotFound)
	if n := workerCount(t, s, `select count(*) from forecast_planned_items where id = $1 and status = 'removed' and removed_at is not null`, sid); n != 1 {
		t.Fatal("a removed item must be kept as history")
	}
	if n := workerCount(t, s, `select count(*) from audit_events where entity_type = 'forecast_planned_item' and entity_id = $1`, sid); n != 3 {
		t.Fatalf("audit events for the removed item = %d", n)
	}

	// Fair-use cap: 200 open planned items.
	uid := invUID(t, c)
	s.Env.ExecWorker(t, `insert into forecast_planned_items (user_id, account_id, direction, label, amount_minor, currency, planned_on)
		select $1, $2, 'expense', 'Bulk ' || g, 100, 'INR', current_date + 40 from generate_series(1, 199) g`, uid, bank)
	r = post(with("label", "One too many"))
	if d0, params := convDetail(t, r); r.Status != http.StatusUnprocessableEntity || d0 != "record_limit_reached" || params["limit"] != "200" {
		t.Fatalf("cap: %s", r.Raw)
	}
	if lim := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); lim["max_open_planned_items"] != 200.0 {
		t.Fatalf("limits = %v", lim["max_open_planned_items"])
	}
}

// The two alerts are off by default; turned on, the daily pass sends the
// low-balance notice at most once per account per low stretch and the
// planned-item notice once per item, with no amounts or names.
func TestForecastDailyAlertsOncePerStretchAndItem(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "forecastalert"))
	today := fcToday(t, c)
	d := func(n int) string { return today.AddDate(0, 0, n).Format(day) }
	bank := createAccount(t, c, map[string]any{"name": "Kotak Salary", "account_type": "bank", "currency": "INR", "opening_balance": "10000"})["id"].(string)
	wallet := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "digital_wallet", "currency": "INR", "opening_balance": "300"})["id"].(string)
	fcPlanned(t, c, map[string]any{"label": "Secret plan", "direction": "expense", "amount": "7000", "planned_on": d(3), "account_id": bank})
	fcPlanned(t, c, map[string]any{"label": "Far away", "direction": "expense", "amount": "200", "planned_on": d(25), "account_id": wallet})
	ctx := context.Background()
	run := func() {
		t.Helper()
		if _, err := s.WorkerSvcs.Forecast.Alerts(ctx); err != nil {
			t.Fatal(err)
		}
	}
	settings := func(version int, low, planned bool) {
		t.Helper()
		fcSettings(t, c, map[string]any{"horizon_days": 30, "include_pending": true, "alert_low_balance": low, "alert_planned_overdue": planned,
			"version": version, "accounts": []map[string]any{{"account_id": bank, "spending": true, "buffer": "5000"},
				{"account_id": wallet, "spending": true, "buffer": "150"}}})
	}
	// Off by default: the pass sends nothing, even with buffers saved.
	settings(0, false, false)
	run()
	if n := notificationsOf(t, c, "forecast", "low_balance"); n != 0 {
		t.Fatalf("alerts are opt-in: %d sent", n)
	}
	settings(1, true, true)
	run()
	run()
	// The bank dips under 5,000 in 3 days (one notice). The wallet's dip is 25 days away: not "the coming days" yet.
	if n := notificationsOf(t, c, "forecast", "low_balance"); n != 1 {
		t.Fatalf("low-balance notices = %d", n)
	}
	for _, x := range c.Do(t, http.MethodGet, "/notifications?category=forecast", nil).Expect(t, http.StatusOK).List() {
		n := ttMap(x)
		text := n["title"].(string) + " " + fmtAny(n["body"])
		if n["title"] != "A balance may run low in the coming days." || n["deep_link"] != "/forecast" || strings.Contains(text, "Kotak") ||
			strings.Contains(text, "Secret") || strings.Contains(text, "7000") {
			t.Fatalf("notification = %v", n)
		}
	}
	// Next days: the same stretch is not announced again, however often the pass runs.
	for i := 1; i <= 4; i++ {
		at := time.Now().AddDate(0, 0, i)
		s.WorkerSvcs.Forecast.Now = func() time.Time { return at }
		run()
		run()
	}
	if n := notificationsOf(t, c, "forecast", "low_balance"); n != 1 {
		t.Fatalf("the same low stretch was announced again: %d", n)
	}
	// By day 4 the planned item's date (day 3) has passed: one notice for it, once.
	if n := notificationsOf(t, c, "forecast", "planned_item_overdue"); n != 1 {
		t.Fatalf("planned-item notices = %d", n)
	}
	for _, x := range c.Do(t, http.MethodGet, "/notifications?category=forecast", nil).Expect(t, http.StatusOK).List() {
		if n := ttMap(x); n["event_type"] == "planned_item_overdue" && (n["title"] != "A planned item's date has passed." || n["deep_link"] != "/forecast/planned" ||
			strings.Contains(n["title"].(string)+fmtAny(n["body"]), "Secret")) {
			t.Fatalf("planned notification = %v", n)
		}
	}
	// Day 12: the wallet's dip (day 25) is now within the coming days: its own notice, once.
	at := time.Now().AddDate(0, 0, 12)
	s.WorkerSvcs.Forecast.Now = func() time.Time { return at }
	run()
	run()
	if n := notificationsOf(t, c, "forecast", "low_balance"); n != 2 {
		t.Fatalf("a second account's low stretch: %d notices", n)
	}
	if n := workerCount(t, s, `select count(*) from forecast_low_alerts where account_id in ($1, $2)`, bank, wallet); n != 2 {
		t.Fatalf("announced stretches = %d", n)
	}
	// Once per person per local day.
	if n := workerCount(t, s, `select count(*) from forecast_alert_runs`); n != 1 {
		t.Fatalf("run markers = %d", n)
	}
	s.WorkerSvcs.Forecast.Now = nil
}

// Planned items and settings are in the data export and are removed with
// the account.
func TestForecastExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "forecastexport", nil)
	c := owner.c
	today := fcToday(t, c)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	fcPlanned(t, c, map[string]any{"label": "Export bonus", "direction": "income", "amount": "1234.56", "planned_on": today.AddDate(0, 0, 9).Format(day),
		"account_id": bank})
	fcPlanned(t, c, map[string]any{"label": "Big bill", "direction": "expense", "amount": "5000", "planned_on": today.AddDate(0, 0, 2).Format(day),
		"account_id": bank})
	fcSettings(t, c, map[string]any{"horizon_days": 60, "include_pending": true, "alert_low_balance": true, "alert_planned_overdue": false,
		"version": 0, "accounts": []map[string]any{{"account_id": bank, "spending": true, "buffer": "250"}}})
	if _, err := s.WorkerSvcs.Forecast.Alerts(context.Background()); err != nil {
		t.Fatal(err)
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
	for name, want := range map[string]string{"forecast_planned_items.json": "Export bonus", "forecast_settings.json": "horizon_days",
		"forecast_account_settings.json": "buffer_minor", "forecast_low_alerts.json": "stretch_start", "forecast_alert_runs.json": "run_date"} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.200q (want %q)", name, got, want)
		}
	}
	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, owner.id)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"forecast_planned_items", "forecast_settings", "forecast_account_settings", "forecast_low_alerts", "forecast_alert_runs"} {
		if n := workerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, owner.id); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}

// TestForecastCountsInsurancePremiums: unpaid premiums of policies in force
// are counted once on their due dates from the account the latest premium
// was paid from (FCST-016, wired in insurance_forecast_wiring.go); a premium
// in grace is due today (here listed as no_account: never paid, no default); a lapsed policy and a paid premium add nothing;
// another person's policy never appears.
func TestForecastCountsInsurancePremiums(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "fcinsurance"))
	stranger, _ := s.Login(t, s.Register(t, "fcinsuranceother"))
	today := fcToday(t, c)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)

	// Monthly health premium, first one paid from Bank: the next two in the
	// horizon count from Bank.
	first := today.AddDate(0, 0, -20)
	health := insCreate(t, c, map[string]any{"kind": "health", "label": "Floater", "currency": "INR", "start_on": first.Format(day), "cover": "500000",
		"premium": "1500", "frequency": "monthly", "grace_days": 15})
	insPay(t, c, insID(health), first.Format(day), insExpense(t, c, acct, "1500", first.Format(day)))
	// A yearly premium five days overdue but in grace: counts today.
	grace := insCreate(t, c, map[string]any{"kind": "term_life", "label": "Term plan", "currency": "INR", "start_on": d(-370), "cover": "10000000",
		"premium": "12000", "frequency": "yearly", "first_due_on": d(-5), "grace_days": 30})
	// Lapsed: nothing is expected on it.
	insCreate(t, c, map[string]any{"kind": "savings_life", "label": "Lapsed plan", "currency": "INR", "start_on": d(-300), "cover": "900000",
		"premium": "7000", "frequency": "yearly", "first_due_on": d(-200), "grace_days": 30})
	insCreate(t, stranger, map[string]any{"kind": "health", "label": "Theirs", "currency": "INR", "start_on": d(-10), "cover": "1", "premium": "999",
		"frequency": "monthly", "first_due_on": d(3)})

	f := fcGet(t, c, "?horizon_days=60")
	fcCheckBalances(t, f)
	floater := fcItems(f, "insurance_premium", "Floater")
	if len(floater) < 2 {
		t.Fatalf("monthly premiums in a 60-day horizon: %v", floater)
	}
	for _, it := range floater {
		if it["account_id"] != acct || it["account_source"] != "item" || fcMinor(it["amount"]) != 150000 || it["direction"] != "out" ||
			it["link"] != "/insurance/policies/"+insID(health) || it["due_on"] == first.Format(day) {
			t.Fatalf("premium item %v", it)
		}
	}
	// Never paid, so it names no account; with no default account in INR it
	// is listed as excluded (no_account) instead of guessed. Overdue in
	// grace, it is dated today.
	if term := fcItems(f, "insurance_premium", "Term plan"); len(term) != 0 {
		t.Fatalf("a premium with no account is counted: %v", term)
	}
	term := fcExcluded(f, "insurance_premium", "no_account")
	if len(term) != 1 || term[0]["label"] != "Term plan" || term[0]["due_on"] != d(-5) || fcMinor(term[0]["amount"]) != 1200000 {
		t.Fatalf("premium in grace: %v (policy %s)", term, insID(grace))
	}
	if len(fcItems(f, "insurance_premium", "Lapsed plan")) != 0 || len(fcItems(f, "insurance_premium", "Theirs")) != 0 {
		t.Fatalf("a lapsed or another person's policy is counted: %v", fcItems(f, "insurance_premium", ""))
	}
	seen := map[string]bool{}
	for _, it := range fcItems(f, "insurance_premium", "") {
		if seen[it["key"].(string)] {
			t.Fatalf("premium counted twice: %v", it["key"])
		}
		seen[it["key"].(string)] = true
	}

	// Paying the in-grace premium removes it.
	insPay(t, c, insID(grace), d(-5), insExpense(t, c, acct, "12000", d(-1)))
	after := fcGet(t, c, "?horizon_days=60")
	if got := fcExcluded(after, "insurance_premium", "no_account"); len(got) != 0 {
		t.Fatalf("a paid premium is still listed: %v", got)
	}
	// The policy's next premium (a year on) is outside the horizon.
	if got := fcItems(after, "insurance_premium", "Term plan"); len(got) != 0 {
		t.Fatalf("a paid premium still counts: %v", got)
	}
}
