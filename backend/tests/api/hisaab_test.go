package api_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// hisaabClock pins "now" to Tuesday 22 Dec 2026, 09:00 in India.
func hisaabClock(s *apitest.Server) {
	at := time.Date(2026, time.December, 22, 9, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	s.Svcs.Hisaab.Now = func() time.Time { return at }
}

func hisaabCreate(t *testing.T, c *apitest.Client, body map[string]any) *apitest.Response {
	t.Helper()
	return c.Do(t, http.MethodPost, "/hisaab", body, "Idempotency-Key", key())
}

func hisaabEntry(t *testing.T, c *apitest.Client, id string, body map[string]any) *apitest.Response {
	t.Helper()
	return c.Do(t, http.MethodPost, "/hisaab/"+id+"/entries", body, "Idempotency-Key", key())
}

func hisaabDay(t *testing.T, c *apitest.Client, id, date string, body map[string]any) *apitest.Response {
	t.Helper()
	return c.Do(t, http.MethodPut, "/hisaab/"+id+"/days/"+date, body)
}

// hisaabLinesAddUp checks that the earned amount is the sum of the lines.
func hisaabLinesAddUp(t *testing.T, m map[string]any) {
	t.Helper()
	var total int64
	for _, x := range m["lines"].([]any) {
		l := x.(map[string]any)
		a := int64(l["amount"].(map[string]any)["amount_minor"].(float64))
		if l["subtract"] == true {
			a = -a
		}
		total += a
	}
	if got := int64(m["earned"].(map[string]any)["amount_minor"].(float64)); got != total {
		t.Fatalf("earned %d is not the sum of the lines %d: %v", got, total, m["lines"])
	}
}

func hisaabDayOf(m map[string]any, date string) map[string]any {
	for _, x := range m["days"].([]any) {
		if d := x.(map[string]any); d["date"] == date {
			return d
		}
	}
	return nil
}

func TestHisaabHelperMonthMoneyAndPrivacy(t *testing.T) {
	s := apitest.New(t, nil)
	hisaabClock(s)
	owner := newPerson(t, s, "household", nil)
	c := owner.c

	// Validation.
	hisaabCreate(t, c, map[string]any{"kind": "supply", "role": "milk", "label": "Milk", "currency": "INR", "rate": "60"}).
		Expect(t, http.StatusUnprocessableEntity)
	hisaabCreate(t, c, map[string]any{"kind": "helper", "role": "milk", "label": "Asha", "currency": "INR", "rate": "6000"}).
		Expect(t, http.StatusUnprocessableEntity)
	ttExpectCode(t, hisaabCreate(t, c, map[string]any{"kind": "helper", "role": "cook", "label": "Card 4111 1111 1111 1111", "currency": "INR",
		"rate": "6000"}), http.StatusUnprocessableEntity, "contains_secret")
	hisaabCreate(t, c, map[string]any{"kind": "helper", "role": "driver", "label": "Raju", "currency": "INR", "rate": "500",
		"pay_basis": "per_day", "deduct_absences": true}).Expect(t, http.StatusUnprocessableEntity)
	hisaabCreate(t, c, map[string]any{"kind": "helper", "role": "cook", "label": "Asha", "currency": "INR", "rate": "6000",
		"start_on": "2026-12-10", "end_on": "2026-12-01"}).Expect(t, http.StatusUnprocessableEntity)

	// Create (idempotent): a cook paid ₹6,000 a month, Monday to Saturday, one paid leave, absences beyond it deducted.
	k := key()
	body := map[string]any{"kind": "helper", "role": "cook", "label": "Sunita (cook)", "currency": "INR", "rate": "6000",
		"start_on": "2026-12-01", "paid_leaves_per_month": 1, "deduct_absences": true}
	cook := c.Do(t, http.MethodPost, "/hisaab", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	if again := c.Do(t, http.MethodPost, "/hisaab", body, "Idempotency-Key", k).Data(); again["id"] != cook["id"] {
		t.Fatalf("replay made a second item")
	}
	id := cook["id"].(string)
	tm := cook["this_month"].(map[string]any)
	if cook["pay_basis"] != "monthly" || len(cook["work_days"].([]any)) != 6 || money(cook, "current_rate") != "6000.00" ||
		tm["month"] != "2026-12" || money(tm, "due") != "6000.00" || tm["balance_state"] != "to_pay" || tm["projected"] != true {
		t.Fatalf("created = %v", cook)
	}
	if today := cook["today"].(map[string]any); today["date"] != "2026-12-22" || today["status"] != "present" || today["marked"] != false {
		t.Fatalf("today = %v", today)
	}

	// Days: absences, a half day, an extra Sunday; marks that do not fit are refused.
	hisaabDay(t, c, id, "2026-12-02", map[string]any{"status": "absent"}).Expect(t, http.StatusOK)
	hisaabDay(t, c, id, "2026-12-03", map[string]any{"status": "half_day"}).Expect(t, http.StatusOK)
	hisaabDay(t, c, id, "2026-12-04", map[string]any{"status": "absent"}).Expect(t, http.StatusOK)
	ttExpectCode(t, hisaabDay(t, c, id, "2026-12-06", map[string]any{"status": "absent"}), http.StatusUnprocessableEntity, "status_not_allowed")
	ttExpectCode(t, hisaabDay(t, c, id, "2026-12-07", map[string]any{"status": "delivered"}), http.StatusUnprocessableEntity, "status_not_allowed")
	ttExpectCode(t, hisaabDay(t, c, id, "2026-11-30", map[string]any{"status": "absent"}), http.StatusUnprocessableEntity, "outside_dates")
	ttExpectCode(t, hisaabDay(t, c, id, "2027-03-01", map[string]any{"status": "absent"}), http.StatusUnprocessableEntity, "too_far_ahead")
	hisaabDay(t, c, id, "2026-12-05", map[string]any{"status": "absent"}).Expect(t, http.StatusOK)
	if d := hisaabDayOf(hisaabDay(t, c, id, "2026-12-05", map[string]any{"status": "usual"}).Expect(t, http.StatusOK).Data(), "2026-12-05"); d["marked"] != false ||
		d["status"] != "present" {
		t.Fatalf("back to usual = %v", d)
	}
	m := hisaabDay(t, c, id, "2026-12-06", map[string]any{"status": "present"}).Expect(t, http.StatusOK).Data()
	// 27 working days; 2.5 days missed, 1 paid leave: 1.5 unpaid = 6000 × 1.5 / 27 = 333.33; the Sunday adds 6000 / 27 = 222.22.
	if m["working_days"] != 27.0 || m["absent_days"] != 2.0 || m["half_days"] != 1.0 || m["unpaid_days"] != "1.5" || m["extra_days"] != "1" ||
		money(m, "earned") != "5888.89" {
		t.Fatalf("month = %v", m)
	}
	hisaabLinesAddUp(t, m)
	if d := hisaabDayOf(m, "2026-12-06"); d["status"] != "present" || d["scheduled"] != false || d["marked"] != true {
		t.Fatalf("extra Sunday = %v", d)
	}

	// A raise from the 21st: each day uses its own rate.
	c.Do(t, http.MethodPost, "/hisaab/"+id+"/rates", map[string]any{"effective_from": "2026-12-21", "amount": "8100", "version": 9}).
		Expect(t, http.StatusConflict)
	raised := c.Do(t, http.MethodPost, "/hisaab/"+id+"/rates", map[string]any{"effective_from": "2026-12-21", "amount": "8100", "version": 1}).
		Expect(t, http.StatusOK).Data()
	if len(raised["rates"].([]any)) != 2 || money(raised, "current_rate") != "8100.00" || raised["version"] != 2.0 {
		t.Fatalf("raised = %v", raised)
	}
	m = c.Do(t, http.MethodGet, "/hisaab/"+id+"/months/2026-12", nil).Expect(t, http.StatusOK).Data()
	// 17 days at 6000 (3777.78) + 10 days at 8100 (3000.00) − 333.33 + 222.22.
	if money(m, "earned") != "6666.67" || len(m["lines"].([]any)) != 4 {
		t.Fatalf("raised month = %v", m["lines"])
	}
	hisaabLinesAddUp(t, m)
	c.Do(t, http.MethodGet, "/hisaab/"+id+"/months/2027-02", nil).Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodGet, "/hisaab/"+id+"/months/december", nil).Expect(t, http.StatusUnprocessableEntity)

	// Money: an advance recorded as an expense, a festival bonus, a payment linking the person's own transaction.
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	adv := hisaabEntry(t, c, id, map[string]any{"kind": "advance", "amount": "2000", "on_date": "2026-12-05",
		"expense": map[string]any{"account_id": acct}}).Expect(t, http.StatusCreated).Data()
	if adv["transaction_id"] == nil || adv["month"] != "2026-12" {
		t.Fatalf("advance = %v", adv)
	}
	advTx := c.Do(t, http.MethodGet, "/transactions/"+adv["transaction_id"].(string), nil).Expect(t, http.StatusOK).Data()
	if advTx["description"] != "Advance: Sunita (cook)" || advTx["local_date"] != "2026-12-05" {
		t.Fatalf("advance transaction = %v", advTx)
	}
	hisaabEntry(t, c, id, map[string]any{"kind": "bonus", "amount": "1000", "month": "2026-12", "note": "Festival bonus"}).Expect(t, http.StatusCreated)
	hisaabEntry(t, c, id, map[string]any{"kind": "bonus", "amount": "1000", "transaction_id": adv["transaction_id"]}).
		Expect(t, http.StatusUnprocessableEntity)
	hisaabEntry(t, c, id, map[string]any{"kind": "payment", "amount": "100", "on_date": "2026-12-30"}).Expect(t, http.StatusUnprocessableEntity)
	ttExpectCode(t, hisaabEntry(t, c, id, map[string]any{"kind": "payment", "amount": "5000", "advance_recovered": "2500", "month": "2026-12"}),
		http.StatusUnprocessableEntity, "advance_exceeds_outstanding")
	paid := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "5000", "local_date": "2026-12-21", "description": "UPI Sunita"})
	cands := c.Do(t, http.MethodGet, "/hisaab/"+id+"/payment-candidates?on=2026-12-22&amount=5000", nil).Expect(t, http.StatusOK).List()
	if len(cands) < 1 || cands[0].(map[string]any)["transaction_id"] != paid["id"] || cands[0].(map[string]any)["exact_amount"] != true {
		t.Fatalf("candidates = %v", cands)
	}
	ttExpectCode(t, hisaabEntry(t, c, id, map[string]any{"kind": "payment", "amount": "4000", "transaction_id": paid["id"]}),
		http.StatusUnprocessableEntity, "transaction_mismatch")
	pay := hisaabEntry(t, c, id, map[string]any{"kind": "payment", "month": "2026-12", "advance_recovered": "1500", "transaction_id": paid["id"]}).
		Expect(t, http.StatusCreated).Data()
	if money(pay, "amount") != "5000.00" || pay["on_date"] != "2026-12-21" {
		t.Fatalf("payment = %v", pay)
	}
	ttExpectCode(t, hisaabEntry(t, c, id, map[string]any{"kind": "payment", "month": "2026-12", "transaction_id": paid["id"]}),
		http.StatusConflict, "transaction_already_linked")
	m = c.Do(t, http.MethodGet, "/hisaab/"+id+"/months/2026-12", nil).Expect(t, http.StatusOK).Data()
	if money(m, "due") != "7666.67" || money(m, "paid") != "5000.00" || money(m, "advance_recovered") != "1500.00" ||
		money(m, "balance") != "1166.67" || m["balance_state"] != "to_pay" || money(m, "advance_outstanding") != "500.00" ||
		len(m["entries"].([]any)) != 3 {
		t.Fatalf("month with money = %v", m)
	}

	// An advance that a payment recovered stays until the payment goes.
	ttExpectCode(t, c.Do(t, http.MethodDelete, "/hisaab/"+id+"/entries/"+adv["id"].(string), nil), http.StatusUnprocessableEntity, "advance_in_use")
	page := c.Do(t, http.MethodGet, "/hisaab/"+id+"/entries?limit=2", nil).Expect(t, http.StatusOK)
	if len(page.List()) != 2 || page.Body["meta"].(map[string]any)["has_more"] != true {
		t.Fatalf("entries page = %v", page.Body)
	}
	if l := c.Do(t, http.MethodGet, "/hisaab/"+id+"/entries?kind=advance", nil).Expect(t, http.StatusOK).List(); len(l) != 1 {
		t.Fatalf("advances = %v", l)
	}

	// Private to its owner.
	stranger := newPerson(t, s, "stranger", nil)
	stranger.c.Do(t, http.MethodGet, "/hisaab/"+id, nil).Expect(t, http.StatusNotFound)
	stranger.c.Do(t, http.MethodGet, "/hisaab/"+id+"/months/2026-12", nil).Expect(t, http.StatusNotFound)
	hisaabDay(t, stranger.c, id, "2026-12-08", map[string]any{"status": "absent"}).Expect(t, http.StatusNotFound)
	hisaabEntry(t, stranger.c, id, map[string]any{"kind": "bonus", "amount": "1"}).Expect(t, http.StatusNotFound)
	theirs := hisaabCreate(t, stranger.c, map[string]any{"kind": "helper", "role": "maid", "label": "Mine", "currency": "INR", "rate": "100",
		"start_on": "2026-12-01"}).Expect(t, http.StatusCreated).Data()["id"].(string)
	hisaabEntry(t, stranger.c, theirs, map[string]any{"kind": "payment", "transaction_id": paid["id"]}).Expect(t, http.StatusUnprocessableEntity)
	if l := stranger.c.Do(t, http.MethodGet, "/hisaab", nil).Expect(t, http.StatusOK).List(); len(l) != 1 || l[0].(map[string]any)["label"] != "Mine" {
		t.Fatalf("a stranger sees %v", l)
	}

	// Update and archive: an archived item is read-only until restored.
	u := c.Do(t, http.MethodPatch, "/hisaab/"+id, map[string]any{"label": "Sunita", "work_days": []int{1, 2, 3, 4, 5}, "version": 2}).
		Expect(t, http.StatusOK).Data()
	if u["label"] != "Sunita" || len(u["work_days"].([]any)) != 5 {
		t.Fatalf("updated = %v", u)
	}
	c.Do(t, http.MethodPost, "/hisaab/"+id+"/archive", map[string]any{"version": 3}).Expect(t, http.StatusOK)
	ttExpectCode(t, hisaabDay(t, c, id, "2026-12-08", map[string]any{"status": "absent"}), http.StatusUnprocessableEntity, "item_archived")
	if l := c.Do(t, http.MethodGet, "/hisaab", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("archived item still listed")
	}
	c.Do(t, http.MethodGet, "/hisaab/"+id+"/months/2026-12", nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/hisaab/"+id+"/restore", map[string]any{"version": 4}).Expect(t, http.StatusOK)

	// Delete (versioned): the linked transactions stay.
	c.Do(t, http.MethodDelete, "/hisaab/"+id+"?version=1", nil).Expect(t, http.StatusConflict)
	c.Do(t, http.MethodDelete, "/hisaab/"+id+"?version=5", nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodGet, "/hisaab/"+id, nil).Expect(t, http.StatusNotFound)
	c.Do(t, http.MethodGet, "/transactions/"+paid["id"].(string), nil).Expect(t, http.StatusOK)
}

func TestHisaabDailySupply(t *testing.T) {
	s := apitest.New(t, nil)
	hisaabClock(s)
	c := newPerson(t, s, "milk", nil).c

	ttExpectCode(t, hisaabCreate(t, c, map[string]any{"kind": "supply", "role": "milk", "label": "Milk", "currency": "INR", "rate": "60",
		"unit": "litre", "default_quantity": "1.234"}), http.StatusUnprocessableEntity, "invalid_quantity")
	milk := hisaabCreate(t, c, map[string]any{"kind": "supply", "role": "milk", "label": "Milk (Gokul)", "currency": "INR", "rate": "60",
		"unit": "litre", "default_quantity": "1.5", "start_on": "2026-12-01"}).Expect(t, http.StatusCreated).Data()
	id := milk["id"].(string)
	if milk["pay_basis"] != "per_unit" || milk["default_quantity"] != "1.5" || len(milk["work_days"].([]any)) != 7 {
		t.Fatalf("milk = %v", milk)
	}

	hisaabDay(t, c, id, "2026-12-03", map[string]any{"status": "skipped"}).Expect(t, http.StatusOK)
	hisaabDay(t, c, id, "2026-12-20", map[string]any{"status": "delivered", "quantity": "2.5"}).Expect(t, http.StatusOK)
	ttExpectCode(t, hisaabDay(t, c, id, "2026-12-21", map[string]any{"status": "absent"}), http.StatusUnprocessableEntity, "status_not_allowed")
	hisaabDay(t, c, id, "2026-12-21", map[string]any{"status": "skipped", "quantity": "1"}).Expect(t, http.StatusUnprocessableEntity)
	m := hisaabDay(t, c, id, "2026-12-22", map[string]any{"status": "delivered", "quantity": "1.5"}).Expect(t, http.StatusOK).Data()
	if d := hisaabDayOf(m, "2026-12-22"); d["marked"] != false || d["quantity"] != "1.5" {
		t.Fatalf("the usual quantity is not stored: %v", d)
	}
	// 29 days × 1.5 L + 2.5 L = 46 L × ₹60.
	if m["delivered_days"] != 30.0 || m["skipped_days"] != 1.0 || m["total_quantity"] != "46" || money(m, "earned") != "2760.00" {
		t.Fatalf("milk month = %v", m)
	}
	hisaabLinesAddUp(t, m)

	// A new price from the 16th; the last rate cannot go.
	item := c.Do(t, http.MethodPost, "/hisaab/"+id+"/rates", map[string]any{"effective_from": "2026-12-16", "amount": "64", "version": 1}).
		Expect(t, http.StatusOK).Data()
	m = c.Do(t, http.MethodGet, "/hisaab/"+id+"/months/2026-12", nil).Expect(t, http.StatusOK).Data()
	// 1–15: 14 days × 1.5 = 21 L × 60 = 1260; 16–31: 15 × 1.5 + 2.5 = 25 L × 64 = 1600.
	if money(m, "earned") != "2860.00" || len(m["lines"].([]any)) != 2 {
		t.Fatalf("new price month = %v", m["lines"])
	}
	rates := item["rates"].([]any)
	newRate := rates[1].(map[string]any)["id"].(string)
	item = c.Do(t, http.MethodDelete, "/hisaab/"+id+"/rates/"+newRate+"?version=2", nil).Expect(t, http.StatusOK).Data()
	first := item["rates"].([]any)[0].(map[string]any)["id"].(string)
	ttExpectCode(t, c.Do(t, http.MethodDelete, "/hisaab/"+id+"/rates/"+first+"?version=3", nil), http.StatusUnprocessableEntity, "last_rate")

	// Paying the milkman for the month settles it.
	hisaabEntry(t, c, id, map[string]any{"kind": "payment", "amount": "2760", "month": "2026-12"}).Expect(t, http.StatusCreated)
	l := c.Do(t, http.MethodGet, "/hisaab", nil).Expect(t, http.StatusOK).List()
	if tm := l[0].(map[string]any)["this_month"].(map[string]any); money(tm, "balance") != "0.00" || tm["balance_state"] != "settled" {
		t.Fatalf("this month = %v", tm)
	}
}

func TestHisaabCapExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	hisaabClock(s)
	owner := newPerson(t, s, "keeper", nil)
	c := owner.c

	// Fair use: 50 items, archived ones included.
	s.Env.ExecWorker(t, `insert into hisaab_items (user_id, kind, role, label, currency, pay_basis, work_days, start_on, archived_at)
		select $1, 'helper', 'other', 'Old ' || g, 'INR', 'monthly', 63, date '2026-01-01', now() from generate_series(1, 49) g`, owner.id)
	item := hisaabCreate(t, c, map[string]any{"kind": "helper", "role": "driver", "label": "Export driver", "currency": "INR", "rate": "15000",
		"start_on": "2026-12-01"}).Expect(t, http.StatusCreated).Data()
	ttExpectCode(t, hisaabCreate(t, c, map[string]any{"kind": "helper", "role": "maid", "label": "One too many", "currency": "INR", "rate": "1"}),
		http.StatusUnprocessableEntity, "record_limit_reached")
	if lim := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); lim["max_hisaab_items"] != 50.0 {
		t.Fatalf("limits = %v", lim["max_hisaab_items"])
	}
	id := item["id"].(string)
	hisaabDay(t, c, id, "2026-12-02", map[string]any{"status": "absent"}).Expect(t, http.StatusOK)
	hisaabEntry(t, c, id, map[string]any{"kind": "bonus", "amount": "500", "note": "Export bonus"}).Expect(t, http.StatusCreated)

	// The data export carries the items, rates, days and money.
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
	for name, want := range map[string]string{"hisaab_items.json": "Export driver", "hisaab_rates.json": "1500000",
		"hisaab_days.json": "absent", "hisaab_entries.json": "Export bonus"} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.200q (want %q)", name, got, want)
		}
	}

	// Account deletion removes them.
	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, owner.id)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"hisaab_items", "hisaab_rates", "hisaab_days", "hisaab_entries"} {
		if n := workerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, owner.id); n != 0 {
			t.Fatalf("%d rows left in %s after deletion", n, tbl)
		}
	}
}
