package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// Money Health Check (docs/WAVE4_FEATURES.md §5, ADR-073): each measure
// equals its formula on a worked example to the stated rounding; "not
// enough data" appears exactly when an input is missing; changing a
// threshold changes only the band; another person's records are never
// counted; snapshots are at most one a day, immutable, exported and
// deleted with the account; the monthly snapshot is saved once for people
// who opened the health check, with the optional notice.

func hcGet(t *testing.T, c *apitest.Client) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/health-check", nil).Expect(t, http.StatusOK).Data()
}

func hcMeasure(t *testing.T, h map[string]any, key string) map[string]any {
	t.Helper()
	for _, x := range fcList(h["measures"]) {
		if m := ttMap(x); m["key"] == key {
			return m
		}
	}
	t.Fatalf("no measure %s", key)
	return nil
}

// hcInput returns a measure's input by label code.
func hcInput(t *testing.T, m map[string]any, label string) map[string]any {
	t.Helper()
	for _, x := range fcList(m["inputs"]) {
		if in := ttMap(x); in["label_code"] == label {
			return in
		}
	}
	t.Fatalf("%s has no input %s: %v", m["key"], label, m["inputs"])
	return nil
}

func hcBand(t *testing.T, m map[string]any, band, reason string) {
	t.Helper()
	got, _ := m["reason"].(string)
	if m["band"] != band || got != reason {
		t.Fatalf("%s: band %v reason %v, want %s %q (%v)", m["key"], m["band"], m["reason"], band, reason, m)
	}
}

func hcSettings(t *testing.T, c *apitest.Client) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/health-check/settings", nil).Expect(t, http.StatusOK).Data()
}

// hcDo sends a request and waits out a rate limit (honouring Retry-After).
func hcDo(t *testing.T, c *apitest.Client, method, path string, body any, headers ...string) *apitest.Response {
	t.Helper()
	for i := 0; ; i++ {
		r := c.Do(t, method, path, body, headers...)
		if r.Status != http.StatusTooManyRequests || i == 30 {
			return r
		}
		secs, _ := strconv.Atoi(r.Headers.Get("Retry-After"))
		time.Sleep(time.Duration(max(secs, 1)) * time.Second)
	}
}

func hcSave(t *testing.T, c *apitest.Client, body map[string]any, status int) *apitest.Response {
	t.Helper()
	return hcDo(t, c, http.MethodPut, "/health-check/settings", body).Expect(t, status)
}

func hcBP(m map[string]any) int64 { return int64(m["value_bp"].(float64)) }

func TestHealthCheckWorkedExampleEveryMeasure(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "healthall", nil)
	c := owner.c

	// Nothing recorded: every measure says which input is missing, the cover is "none".
	empty := hcGet(t, c)
	if empty["base_currency"] != "INR" || ttMap(empty["headline"])["good"] != 0.0 || ttMap(empty["headline"])["shown"] != 8.0 {
		t.Fatalf("empty health check = %v", empty)
	}
	hcBand(t, hcMeasure(t, empty, "cushion"), "not_enough_data", "essential_categories_not_chosen")
	if hcMeasure(t, empty, "cushion")["link"] != "/health/settings" {
		t.Fatal("the cushion without essential categories links to the settings")
	}
	hcBand(t, hcMeasure(t, empty, "savings_rate"), "not_enough_data", "months_not_recorded")
	hcBand(t, hcMeasure(t, empty, "debt_load"), "not_enough_data", "months_not_recorded")
	hcBand(t, hcMeasure(t, empty, "card_utilization"), "not_enough_data", "no_cards")
	hcBand(t, hcMeasure(t, empty, "budgets_kept"), "not_enough_data", "no_closed_budget_periods")
	hcBand(t, hcMeasure(t, empty, "bills_on_time"), "not_enough_data", "no_bills_due")
	hcBand(t, hcMeasure(t, empty, "records_up_to_date"), "not_enough_data", "no_transactions")
	if cv := hcMeasure(t, empty, "cover_on_record"); cv["band"] != "attention" || cv["value_count"] != 0.0 || cv["value_of"] != 2.0 {
		t.Fatalf("no cover = %v", cv)
	}
	for _, x := range fcList(empty["measures"]) {
		m := ttMap(x)
		if m["formula"] == "" || m["formula_code"] != m["key"].(string)+"_v1" || ttMap(m["thresholds"])["is_default"] != true {
			t.Fatalf("measure %v lacks its formula or thresholds", m)
		}
	}

	// The three full months before this one.
	period := ttMap(hcMeasure(t, empty, "savings_rate")["period"])
	if period["code"] != "last_3_full_months" {
		t.Fatalf("period = %v", period)
	}
	from, err := time.Parse(day, period["from"].(string))
	if err != nil || from.Day() != 1 {
		t.Fatalf("from = %v", period["from"])
	}
	today, _ := time.Parse(day, empty["as_of"].(string))
	on := func(month, dayOf int) string { return from.AddDate(0, month, dayOf-1).Format(day) } // month 0 = the oldest
	opened := from.AddDate(0, 0, -5).Format(day)

	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"opening_date": opened})["id"].(string)
	cash := createAccount(t, c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "20000",
		"opening_date": opened})["id"].(string)
	savings := createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_date": opened})["id"].(string)
	wallet := createAccount(t, c, map[string]any{"name": "Euro wallet", "account_type": "digital_wallet", "currency": "EUR", "opening_balance": "300",
		"opening_date": opened})["id"].(string)
	card := cardSetup(t, c, "Regalia", map[string]any{"opening_date": opened}) // limit 1,00,000; statement day 15, due day 5
	loanAcct := createAccount(t, c, map[string]any{"name": "Home loan", "account_type": "loan", "currency": "INR", "opening_date": opened})["id"].(string)

	salary, rent, groceries, fun, food := categoryKey(t, c, "salary"), categoryKey(t, c, "housing_rent"), categoryKey(t, c, "groceries"),
		categoryKey(t, c, "entertainment"), categoryKey(t, c, "food_dining")
	tx := func(typ, acct, amount, date, cat string) string {
		body := map[string]any{"type": typ, "account_id": acct, "amount": amount, "local_date": date}
		if cat != "" {
			body["category_id"] = cat
		}
		return createTx(t, c, body)["id"].(string)
	}
	rents := map[int]string{}
	var purchase string
	for m := 0; m < 3; m++ {
		tx("income", bank, "100000", on(m, 3), salary)
		rents[m] = tx("expense", bank, "30000", on(m, 4), rent)
		tx("expense", bank, "10000.50", on(m, 5), groceries)
		if m < 2 {
			tx("expense", bank, "20000", on(m, 6), fun)
		} else {
			purchase = tx("expense", card, "20000", on(m, 6), fun)
		}
	}
	tx("expense", bank, "15000", on(1, 8), fun) // the middle month is over its budget
	c.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": bank, "to_account_id": savings, "amount": "5000",
		"local_date": on(1, 9)}, "Idempotency-Key", key()).Expect(t, http.StatusCreated) // a transfer is never income or spending
	tx("income", wallet, "50", on(2, 10), salary) // another currency: listed, never added
	// Today: one categorized and one uncategorized expense (not in the 3 full months).
	tx("expense", cash, "100", today.Format(day), food)
	tx("expense", cash, "50", today.Format(day), "")

	// A loan with an EMI of ₹15,000, and a card EMI on the card (billed on the card's statement: counted once, in its minimum due).
	first := time.Date(today.Year(), today.Month(), loanEMIDay, 0, 0, 0, 0, time.UTC)
	if !first.After(today) {
		first = first.AddDate(0, 1, 0)
	}
	loan := loanCreate(t, c, map[string]any{"lender_label": "SBI Home Loan", "loan_type": "home", "account_id": loanAcct, "principal": "300000",
		"annual_rate": "10.5", "start_on": first.AddDate(0, -1, 5).Format(day), "emi_day": loanEMIDay, "first_due_on": first.Format(day), "emi": "15000"})
	loanID := loan["id"].(string)
	emi := c.Do(t, http.MethodPost, "/cards/"+card+"/emis", map[string]any{"transaction_id": purchase, "kind": "standard", "annual_rate": "15",
		"tenure_months": 12}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	cardLoan := ttMap(fcList(emi["emis"])[0])["loan_id"].(string)
	// The card's latest statement: minimum due ₹1,000.
	stmt := time.Date(today.Year(), today.Month(), 15, 0, 0, 0, 0, time.UTC)
	if !stmt.Before(today) {
		stmt = stmt.AddDate(0, -1, 0)
	}
	c.Do(t, http.MethodPost, "/cards/"+card+"/statements", map[string]any{"statement_date": stmt.Format(day), "statement_amount": "20000",
		"minimum_due": "1000", "due_date": time.Date(stmt.Year(), stmt.Month()+1, 5, 0, 0, 0, 0, time.UTC).Format(day)},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)

	// A monthly budget of ₹70,000 since the oldest month: kept, over, kept.
	budget := c.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Everything", "budget_type": "total", "period": "monthly", "currency": "INR",
		"limit": "70000", "alert_forecast": false}).Expect(t, http.StatusCreated).Data()["id"].(string)
	s.Env.ExecWorker(t, `update budgets set starts_on = $2 where id = $1`, budget, from.Format(day))

	// A bill: paid on its due date, paid two days late, unpaid, skipped (never due) and paid with no linked payment (date unknown).
	bill := c.Do(t, http.MethodPost, "/bills", map[string]any{"name": "Power", "expected_amount": "1000", "frequency": "monthly",
		"start_date": today.AddDate(0, 0, 1).Format(day), "timezone": "UTC", "payment_account_id": bank}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()["id"].(string)
	occ := func(date, status string, txID any) {
		s.Env.ExecWorker(t, `insert into recurring_occurrences (rule_id, user_id, occurrence_date, due_at, status, transaction_id)
			select recurring_rule_id, user_id, $2::date, $2::date, $3, $4 from bills where id = $1`, bill, date, status, txID)
	}
	occ(on(0, 4), "paid", rents[0])
	occ(on(1, 2), "paid", rents[1])
	occ(on(2, 6), "overdue", nil)
	occ(on(2, 20), "skipped", nil)
	occ(on(2, 21), "paid", nil)

	// Health cover only.
	insCreate(t, c, map[string]any{"kind": "health", "label": "Family floater", "currency": "INR", "start_on": today.AddDate(0, 0, -100).Format(day),
		"cover": "300000"})

	// Essential spending is rent and groceries.
	st := hcSettings(t, c)
	if st["version"] != 0.0 || st["liquid_source"] != "default" || st["notify_monthly"] != false {
		t.Fatalf("default settings = %v", st)
	}
	liquid := map[string]bool{}
	for _, x := range fcList(st["accounts"]) {
		a := ttMap(x)
		liquid[a["name"].(string)] = a["liquid"].(bool)
	}
	if !liquid["Bank"] || !liquid["Cash"] || !liquid["Savings"] || !liquid["Euro wallet"] || liquid["Regalia"] || liquid["Home loan"] {
		t.Fatalf("default liquid accounts = %v", liquid)
	}
	hcSave(t, c, map[string]any{"thresholds": map[string]any{}, "liquid_source": "default", "liquid_account_ids": []string{},
		"essential_category_ids": []string{rent, groceries}, "hidden_measures": []string{}, "notify_monthly": true, "version": 0}, http.StatusOK)

	h := hcGet(t, c)
	if h["reimbursement_view"] != "net" || h["liquid_source"] != "default" || h["settings_version"] != 1.0 {
		t.Fatalf("header = %v", h)
	}

	// Cushion: (₹1,69,998.50 bank + ₹19,850 cash + ₹5,000 savings) ÷ (₹1,20,001.50 essential ÷ 3) = 4.8711… → 4.87 months, watch.
	cu := hcMeasure(t, h, "cushion")
	hcBand(t, cu, "watch", "")
	if cu["value_months"] != "4.87" || cu["rounding"] != "down" || money(hcInput(t, cu, "liquid_balance"), "amount") != "194848.50" ||
		money(hcInput(t, cu, "essential_spending"), "amount") != "120001.50" || hcInput(t, cu, "months_recorded")["count"] != 3.0 {
		t.Fatalf("cushion = %v", cu)
	}
	if ni := fcList(cu["not_included"]); len(ni) != 1 || ni[0] != "EUR" || len(fcList(cu["parts"])) != 3 {
		t.Fatalf("cushion parts / not included = %v %v", cu["parts"], cu["not_included"])
	}
	if th := ttMap(cu["thresholds"]); th["good_months"] != "6.00" || th["attention_months"] != "3.00" || th["unit"] != "months" {
		t.Fatalf("cushion thresholds = %v", th)
	}
	// Savings rate: (₹3,00,000 − ₹1,95,001.50) ÷ ₹3,00,000 = 34.9995 % → 34.99 %, good. Transfers are not spending; EUR is listed.
	sr := hcMeasure(t, h, "savings_rate")
	hcBand(t, sr, "good", "")
	if hcBP(sr) != 3499 || money(hcInput(t, sr, "income"), "amount") != "300000.00" || money(hcInput(t, sr, "spending"), "amount") != "195001.50" {
		t.Fatalf("savings rate = %v", sr)
	}
	if ni := fcList(sr["not_included"]); len(ni) != 1 || ni[0] != "EUR" {
		t.Fatalf("savings not included = %v", sr["not_included"])
	}
	// Debt load: (₹15,000 EMI + ₹1,000 minimum due) ÷ (₹3,00,000 ÷ 3) = 16.00 %, good. The card EMI is not counted again.
	dl := hcMeasure(t, h, "debt_load")
	hcBand(t, dl, "good", "")
	if hcBP(dl) != 1600 || dl["rounding"] != "up" || money(hcInput(t, dl, "monthly_emis"), "amount") != "15000.00" ||
		money(hcInput(t, dl, "card_minimum_dues"), "amount") != "1000.00" {
		t.Fatalf("debt load = %v", dl)
	}
	notes := map[string]string{}
	for _, x := range fcList(dl["parts"]) {
		p := ttMap(x)
		n, _ := p["note_code"].(string)
		notes[p["id"].(string)] = n
	}
	if notes[loanID] != "" || notes[cardLoan] != "billed_to_card" || notes[card] != "" {
		t.Fatalf("debt parts = %v", dl["parts"])
	}
	// Card utilization: ₹20,000 ÷ ₹1,00,000 = 20.00 %, good.
	cuz := hcMeasure(t, h, "card_utilization")
	hcBand(t, cuz, "good", "")
	if hcBP(cuz) != 2000 || money(hcInput(t, cuz, "cards_outstanding"), "amount") != "20000.00" || money(hcInput(t, cuz, "cards_limits"), "amount") != "100000.00" {
		t.Fatalf("card utilization = %v", cuz)
	}
	// Budgets kept: 2 of 3 closed periods = 66.66 %, watch.
	bk := hcMeasure(t, h, "budgets_kept")
	hcBand(t, bk, "watch", "")
	if hcBP(bk) != 6666 || hcInput(t, bk, "budget_periods_kept")["count"] != 2.0 || hcInput(t, bk, "budget_periods")["count"] != 3.0 {
		t.Fatalf("budgets kept = %v", bk)
	}
	// Bills on time: 1 of 3 due (the skipped one was never due; the one without a payment date is left out) = 33.33 %, attention.
	bo := hcMeasure(t, h, "bills_on_time")
	hcBand(t, bo, "attention", "")
	if hcBP(bo) != 3333 || hcInput(t, bo, "bills_due")["count"] != 3.0 || hcInput(t, bo, "bills_payment_date_unknown")["count"] != 1.0 {
		t.Fatalf("bills on time = %v", bo)
	}
	// Cover on record: health only, 1 of 2, watch.
	cv := hcMeasure(t, h, "cover_on_record")
	if cv["band"] != "watch" || cv["value_count"] != 1.0 || cv["value_of"] != 2.0 || hcInput(t, cv, "life_cover_recorded")["count"] != 0.0 {
		t.Fatalf("cover = %v", cv)
	}
	// Records up to date: a transaction today; 1 uncategorized of the last 30 days' transactions (rounded up), watch.
	ru := hcMeasure(t, h, "records_up_to_date")
	total := int64(hcInput(t, ru, "transactions_30_days")["count"].(float64))
	if ru["value_days"] != 0.0 || hcInput(t, ru, "uncategorized_30_days")["count"] != 1.0 || total < 2 ||
		int64(ru["uncategorized_bp"].(float64)) != (10000+total-1)/total || ru["band"] != "watch" {
		t.Fatalf("records = %v", ru)
	}
	if hl := ttMap(h["headline"]); hl["good"] != 3.0 || hl["shown"] != 8.0 || hl["watch"] != 4.0 || hl["attention"] != 1.0 {
		t.Fatalf("headline = %v", hl)
	}
	if sum := c.Do(t, http.MethodGet, "/health-check/summary", nil).Expect(t, http.StatusOK).Data(); ttMap(sum["headline"])["good"] != 3.0 ||
		len(fcList(sum["attention"])) != 1 || fcList(sum["attention"])[0] != "bills_on_time" {
		t.Fatalf("summary = %v", sum)
	}

	// Changing thresholds changes only the band; hiding a measure takes it out of the headline.
	v := ttMap(hcSave(t, c, map[string]any{"thresholds": map[string]any{
		"cushion":         map[string]any{"good_months": "4.5", "attention_months": "3"},
		"cover_on_record": map[string]any{"required": []string{"health"}},
		"bills_on_time":   map[string]any{"good_bp": 3000, "attention_bp": 2000},
	}, "liquid_source": "default", "liquid_account_ids": []string{}, "essential_category_ids": []string{rent, groceries},
		"hidden_measures": []string{"records_up_to_date"}, "notify_monthly": true, "version": 1}, http.StatusOK).Data())
	if th := ttMap(ttMap(v["thresholds"])["cushion"]); th["good_months"] != "4.50" || th["is_default"] != false {
		t.Fatalf("saved thresholds = %v", th)
	}
	h2 := hcGet(t, c)
	cu2, bo2 := hcMeasure(t, h2, "cushion"), hcMeasure(t, h2, "bills_on_time")
	if cu2["value_months"] != "4.87" || cu2["band"] != "good" || hcBP(bo2) != 3333 || bo2["band"] != "good" ||
		hcMeasure(t, h2, "cover_on_record")["band"] != "good" || hcMeasure(t, h2, "records_up_to_date")["band"] != "hidden" {
		t.Fatalf("after thresholds: cushion %v / bills %v", cu2, bo2)
	}
	if hl := ttMap(h2["headline"]); hl["good"] != 6.0 || hl["shown"] != 7.0 {
		t.Fatalf("headline after thresholds = %v", hl)
	}
	// Liquid accounts chosen: the bank alone → ₹1,69,998.50 ÷ ₹40,000.50 = 4.2499… → 4.24 months.
	hcSave(t, c, map[string]any{"thresholds": map[string]any{}, "liquid_source": "chosen", "liquid_account_ids": []string{bank},
		"essential_category_ids": []string{rent, groceries}, "hidden_measures": []string{}, "notify_monthly": true, "version": 2}, http.StatusOK)
	cu3 := hcMeasure(t, hcGet(t, c), "cushion")
	if cu3["value_months"] != "4.24" || cu3["band"] != "watch" || len(fcList(cu3["not_included"])) != 0 {
		t.Fatalf("bank-only cushion = %v", cu3)
	}
	// No liquid account chosen is missing data, not a zero.
	hcSave(t, c, map[string]any{"thresholds": map[string]any{}, "liquid_source": "chosen", "liquid_account_ids": []string{},
		"essential_category_ids": []string{rent, groceries}, "hidden_measures": []string{}, "notify_monthly": true, "version": 3}, http.StatusOK)
	hcBand(t, hcMeasure(t, hcGet(t, c), "cushion"), "not_enough_data", "no_liquid_accounts")

	// Refusals.
	base := func(extra map[string]any) map[string]any {
		b := map[string]any{"thresholds": map[string]any{}, "liquid_source": "default", "liquid_account_ids": []string{}, "essential_category_ids": []string{},
			"hidden_measures": []string{}, "notify_monthly": false, "version": 4}
		for k, x := range extra {
			b[k] = x
		}
		return b
	}
	cardCode(t, hcSave(t, c, base(map[string]any{"thresholds": map[string]any{"cushion": map[string]any{"good_months": "2", "attention_months": "3"}}}),
		http.StatusUnprocessableEntity), http.StatusUnprocessableEntity, "threshold_order")
	cardCode(t, hcSave(t, c, base(map[string]any{"thresholds": map[string]any{"debt_load": map[string]any{"good_bp": 4000, "attention_bp": 3000}}}),
		http.StatusUnprocessableEntity), http.StatusUnprocessableEntity, "threshold_order")
	cardCode(t, hcSave(t, c, base(map[string]any{"thresholds": map[string]any{"cushion": map[string]any{"good_months": "6.255", "attention_months": "3"}}}),
		http.StatusUnprocessableEntity), http.StatusUnprocessableEntity, "threshold_out_of_range")
	cardCode(t, hcSave(t, c, base(map[string]any{"liquid_source": "chosen", "liquid_account_ids": []string{card}}), http.StatusUnprocessableEntity),
		http.StatusUnprocessableEntity, "liability_not_liquid")
	hcSave(t, c, base(map[string]any{"liquid_source": "default", "liquid_account_ids": []string{bank}}), http.StatusUnprocessableEntity)
	hcSave(t, c, base(map[string]any{"hidden_measures": []string{"score"}}), http.StatusUnprocessableEntity)
	hcSave(t, c, base(map[string]any{"version": 1}), http.StatusConflict)

	// Another person's records are never counted, and their choices cannot point at mine.
	other := newPerson(t, s, "healthother", nil)
	oc := other.c
	oBank := createAccount(t, oc, map[string]any{"name": "Other bank", "account_type": "bank", "currency": "INR", "opening_balance": "999999",
		"opening_date": opened})["id"].(string)
	oCard := cardSetup(t, oc, "Other card", map[string]any{"opening_date": opened})
	for m := 0; m < 3; m++ {
		createTx(t, oc, map[string]any{"type": "income", "account_id": oBank, "amount": "50000", "local_date": on(m, 3)})
	}
	createTx(t, oc, map[string]any{"type": "expense", "account_id": oCard, "amount": "500", "local_date": on(2, 4)})
	hcSave(t, oc, map[string]any{"thresholds": map[string]any{}, "liquid_source": "chosen", "liquid_account_ids": []string{bank},
		"essential_category_ids": []string{}, "hidden_measures": []string{}, "notify_monthly": false, "version": 0}, http.StatusUnprocessableEntity)
	hcSave(t, oc, map[string]any{"thresholds": map[string]any{}, "liquid_source": "default", "liquid_account_ids": []string{},
		"essential_category_ids": []string{rent}, "hidden_measures": []string{}, "notify_monthly": false, "version": 0}, http.StatusUnprocessableEntity)
	oh := hcGet(t, oc)
	// A card that owes money with no statement recorded: the minimum due is missing, so the debt load says so.
	hcBand(t, hcMeasure(t, oh, "debt_load"), "not_enough_data", "card_statement_missing")
	if hcMeasure(t, oh, "debt_load")["link"] != "/cards" {
		t.Fatal("the missing statement links to the cards")
	}
	// (₹1,50,000 − ₹500) ÷ ₹1,50,000 = 99.666… % → 99.66 %.
	if os := hcMeasure(t, oh, "savings_rate"); hcBP(os) != 9966 || money(hcInput(t, os, "income"), "amount") != "150000.00" {
		t.Fatalf("other savings = %v", os)
	}
	if ou := hcMeasure(t, oh, "card_utilization"); hcBP(ou) != 50 {
		t.Fatalf("other utilization = %v", ou)
	}
	mine := hcMeasure(t, hcGet(t, c), "savings_rate")
	if hcBP(mine) != 3499 || money(hcInput(t, mine, "income"), "amount") != "300000.00" {
		t.Fatalf("someone else's records were counted: %v", mine)
	}
}

func TestHealthCheckSnapshotsOnceADayAndMonthly(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "healthsnap", nil)
	c := owner.c
	createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})
	h := hcGet(t, c)
	if sn := ttMap(h["snapshots"]); sn["saved_today"] != false || sn["count"] != 0.0 || sn["next_monthly_on"] == "" {
		t.Fatalf("snapshot status = %v", sn)
	}

	k := key()
	r := c.Do(t, http.MethodPost, "/health-check/snapshots", nil, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	snap := r.Data()
	if snap["kind"] != "manual" || snap["taken_on"] != h["as_of"] || len(fcList(snap["measures"])) != 8 {
		t.Fatalf("snapshot = %v", snap)
	}
	for _, x := range fcList(snap["measures"]) {
		if m := ttMap(x); m["parts"] != nil || m["thresholds"] == nil || m["band"] == nil {
			t.Fatalf("a snapshot keeps figures, bands and thresholds, never records: %v", m)
		}
	}
	// Same key: the same snapshot again. Another key the same day: refused.
	again := c.Do(t, http.MethodPost, "/health-check/snapshots", nil, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != snap["id"] {
		t.Fatalf("replay = %v %s", again.Headers, again.Raw)
	}
	refused := c.Do(t, http.MethodPost, "/health-check/snapshots", nil, "Idempotency-Key", key())
	cardCode(t, refused, http.StatusConflict, "health_snapshot_saved_today")
	if _, p := convDetail(t, refused); p["next_on"] == nil {
		t.Fatalf("next_on missing: %s", refused.Raw)
	}
	if n := workerCount(t, s, `select count(*) from health_check_snapshots where user_id = $1`, owner.id); n != 1 {
		t.Fatalf("%d snapshots", n)
	}
	if sn := ttMap(hcGet(t, c)["snapshots"]); sn["saved_today"] != true || sn["count"] != 1.0 || sn["last_snapshot_on"] != h["as_of"] {
		t.Fatalf("snapshot status after saving = %v", sn)
	}
	// Tomorrow it may be saved again.
	s.Svcs.HealthCheck.Now = func() time.Time { return time.Now().Add(24 * time.Hour) }
	tomorrow := c.Do(t, http.MethodPost, "/health-check/snapshots", nil, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	s.Svcs.HealthCheck.Now = nil
	if tomorrow["taken_on"] == h["as_of"] {
		t.Fatalf("tomorrow's snapshot = %v", tomorrow["taken_on"])
	}

	list := c.Do(t, http.MethodGet, "/health-check/snapshots", nil).Expect(t, http.StatusOK).List()
	if len(list) != 2 || ttMap(list[0])["taken_on"] != tomorrow["taken_on"] || ttMap(list[1])["taken_on"] != h["as_of"] {
		t.Fatalf("snapshots = %v", list)
	}
	got := c.Do(t, http.MethodGet, "/health-check/snapshots/"+snap["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if got["id"] != snap["id"] || got["kind"] != "manual" {
		t.Fatalf("snapshot get = %v", got)
	}
	hist := c.Do(t, http.MethodGet, "/health-check/measures/cover_on_record/history", nil).Expect(t, http.StatusOK).Data()
	if pts := fcList(hist["points"]); len(pts) != 2 || ttMap(pts[0])["band"] != "attention" || ttMap(pts[0])["value_of"] != 2.0 ||
		ttMap(ttMap(pts[0])["thresholds"])["required"] == nil || ttMap(hist["current"])["key"] != "cover_on_record" ||
		ttMap(pts[0])["taken_on"].(string) >= ttMap(pts[1])["taken_on"].(string) {
		t.Fatalf("history = %v", hist)
	}
	c.Do(t, http.MethodGet, "/health-check/measures/score/history", nil).Expect(t, http.StatusUnprocessableEntity)

	// Someone else's snapshot is not found.
	stranger := newPerson(t, s, "healthstranger", nil)
	stranger.c.Do(t, http.MethodGet, "/health-check/snapshots/"+snap["id"].(string), nil).Expect(t, http.StatusNotFound)
	if l := stranger.c.Do(t, http.MethodGet, "/health-check/snapshots", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("a stranger lists %d snapshots", len(l))
	}

	// Monthly: saved for people who opened the health check before this month began, once, with the optional notice.
	hc := s.WorkerSvcs.HealthCheck
	if n, err := hc.MonthlySnapshots(context.Background()); err != nil || n != 0 {
		t.Fatalf("opened this month: %d saved, %v", n, err)
	}
	s.Env.ExecWorker(t, `update health_check_activity set first_opened_at = now() - interval '40 days' where user_id = $1`, owner.id)
	hcSave(t, c, map[string]any{"thresholds": map[string]any{}, "liquid_source": "default", "liquid_account_ids": []string{},
		"essential_category_ids": []string{}, "hidden_measures": []string{}, "notify_monthly": true, "version": 0}, http.StatusOK)
	quiet := newPerson(t, s, "healthquiet", nil) // opened long ago, notice off
	hcGet(t, quiet.c)
	s.Env.ExecWorker(t, `update health_check_activity set first_opened_at = now() - interval '40 days' where user_id = $1`, quiet.id)
	never := newPerson(t, s, "healthnever", nil) // never opened: no snapshots
	if n, err := hc.MonthlySnapshots(context.Background()); err != nil || n != 2 {
		t.Fatalf("monthly: %d saved, %v", n, err)
	}
	if n, err := hc.MonthlySnapshots(context.Background()); err != nil || n != 0 {
		t.Fatalf("monthly again: %d saved, %v", n, err)
	}
	if n := workerCount(t, s, `select count(*) from health_check_snapshots where kind = 'monthly' and user_id = $1
		and period_month = date_trunc('month', taken_on)::date`, owner.id); n != 1 {
		t.Fatalf("%d monthly snapshots", n)
	}
	if n := workerCount(t, s, `select count(*) from health_check_snapshots where user_id = $1`, never.id); n != 0 {
		t.Fatalf("someone who never opened it got %d snapshots", n)
	}
	if n := notificationsOf(t, c, "health_check", "monthly_ready"); n != 1 {
		t.Fatalf("%d monthly notices", n)
	}
	if n := notificationsOf(t, quiet.c, "health_check", "monthly_ready"); n != 0 {
		t.Fatalf("the notice is off by default, yet %d were sent", n)
	}
	// The monthly snapshot is part of the history.
	if l := c.Do(t, http.MethodGet, "/health-check/snapshots", nil).Expect(t, http.StatusOK).List(); len(l) != 3 {
		t.Fatalf("snapshots after the monthly one = %d", len(l))
	}
}

func TestHealthCheckExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "healthexport", nil)
	c := owner.c
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	hcGet(t, c)
	hcSave(t, c, map[string]any{"thresholds": map[string]any{"savings_rate": map[string]any{"good_bp": 2500, "attention_bp": 1500}},
		"liquid_source": "chosen", "liquid_account_ids": []string{bank}, "essential_category_ids": []string{categoryKey(t, c, "groceries")},
		"hidden_measures": []string{"cover_on_record"}, "notify_monthly": true, "version": 0}, http.StatusOK)
	c.Do(t, http.MethodPost, "/health-check/snapshots", nil, "Idempotency-Key", key()).Expect(t, http.StatusCreated)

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
	for name, want := range map[string]string{"health_check_settings.json": "savings_rate", "health_check_liquid_accounts.json": bank,
		"health_check_essential_categories.json": "category_id", "health_check_activity.json": "first_opened_at",
		"health_check_snapshots.json": "cover_on_record"} {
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
	for _, tbl := range []string{"health_check_settings", "health_check_liquid_accounts", "health_check_essential_categories", "health_check_activity",
		"health_check_snapshots"} {
		if n := workerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, owner.id); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}
