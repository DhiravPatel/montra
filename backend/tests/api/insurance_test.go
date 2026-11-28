package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/insurance"
	"montra/backend/internal/testutil/apitest"
)

// Insurance Tracker (docs/WAVE4_FEATURES.md §2, ADR-070): premium due
// dates and the active → in grace → lapsed transitions (R2), paying by
// linking a transaction (at most one premium per transaction; voiding it
// un-pays), renewals that keep history (R3), cover on record against the
// person's own targets (R4), the claims log (R5), premiums per year with
// their formula (R6), reminders sent once, privacy (404), file ownership
// and the data lifecycle.

func insCreate(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/insurance/policies", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func insPolicy(d map[string]any) map[string]any { return ttMap(d["policy"]) }

func insID(d map[string]any) string { return insPolicy(d)["id"].(string) }

func insVersion(d map[string]any) float64 { return insPolicy(d)["version"].(float64) }

func insGet(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/insurance/policies/"+id, nil).Expect(t, http.StatusOK).Data()
}

func insPay(t *testing.T, c *apitest.Client, id, due, txID string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": due, "transaction_id": txID},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func insExpense(t *testing.T, c *apitest.Client, acct any, amount, date string) string {
	t.Helper()
	return createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": amount, "local_date": date})["id"].(string)
}

// insAddMonths adds calendar months keeping the day and clamping to the
// month's last day, independently of the server.
func insAddMonths(d time.Time, n int) time.Time {
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	dd := d.Day()
	if dd > last {
		dd = last
	}
	return time.Date(first.Year(), first.Month(), dd, 0, 0, 0, 0, time.UTC)
}

func insStr(v any) string { s, _ := v.(string); return s }

// insDue finds a schedule row by its due date.
func insDue(t *testing.T, d map[string]any, due string) map[string]any {
	t.Helper()
	for _, x := range d["schedule"].([]any) {
		if r := ttMap(x); r["due_on"] == due {
			return r
		}
	}
	t.Fatalf("no schedule row for %s in %v", due, d["schedule"])
	return nil
}

// R2: due today is active; past due is in grace until the grace days
// pass; then lapsed. Paying advances the next due date, a transaction
// pays at most one premium, and voiding the linked transaction un-pays.
func TestInsurancePremiumStatusPayAndVoid(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "inspremium"))
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "500000"})["id"]

	base := func(label, firstDue string, grace int) map[string]any {
		return map[string]any{"kind": "term_life", "label": label, "insurer_label": "Acme Life", "currency": "INR", "start_on": d(-400),
			"cover": "10000000", "premium": "12000", "frequency": "yearly", "first_due_on": firstDue, "grace_days": grace}
	}
	for _, tc := range []struct {
		label, due string
		grace      int
		status     string
		state      string
	}{
		{"Due later", d(20), 30, "active", "upcoming"},
		{"Due today", d(0), 30, "active", "due"},
		{"Past due", d(-1), 30, "in_grace", "in_grace"},
		{"Last grace day", d(-30), 30, "in_grace", "in_grace"},
		{"Grace over", d(-31), 30, "lapsed", "overdue"},
		{"No grace", d(-1), 0, "lapsed", "overdue"},
	} {
		p := insCreate(t, c, base(tc.label, tc.due, tc.grace))
		pol := insPolicy(p)
		if pol["status"] != tc.status || pol["next_due_on"] != tc.due || insDue(t, p, tc.due)["state"] != tc.state {
			t.Fatalf("%s: status %v next %v row %v", tc.label, pol["status"], pol["next_due_on"], insDue(t, p, tc.due))
		}
		if (tc.status == "in_grace") != (pol["grace_ends_on"] != nil) || (tc.status == "lapsed") != (pol["lapsed_on"] != nil) {
			t.Fatalf("%s: grace_ends_on %v lapsed_on %v", tc.label, pol["grace_ends_on"], pol["lapsed_on"])
		}
	}
	if p := insCreate(t, c, base("Grace window", d(-10), 30)); insPolicy(p)["grace_ends_on"] != d(20) {
		t.Fatalf("grace ends %v, want %s", insPolicy(p)["grace_ends_on"], d(20))
	}
	if p := insCreate(t, c, base("Lapsed day", d(-40), 30)); insPolicy(p)["lapsed_on"] != d(-9) {
		t.Fatalf("lapsed on %v, want %s", insPolicy(p)["lapsed_on"], d(-9))
	}

	// A monthly policy three premiums behind: paying each advances the next
	// due date and the status follows.
	first := today.AddDate(0, 0, -70)
	due0, due1, due2, due3 := first.Format(day), insAddMonths(first, 1).Format(day), insAddMonths(first, 2).Format(day), insAddMonths(first, 3).Format(day)
	m := insCreate(t, c, map[string]any{"kind": "health", "label": "Family floater", "currency": "INR", "start_on": due0, "cover": "500000",
		"premium": "1500", "frequency": "monthly", "grace_days": 15})
	id := insID(m)
	if pol := insPolicy(m); pol["status"] != "lapsed" || pol["next_due_on"] != due0 || money(pol, "premium_per_year") != "18000.00" {
		t.Fatalf("monthly policy %v", pol)
	}
	tx0, tx1, tx2 := insExpense(t, c, acct, "1500", due0), insExpense(t, c, acct, "1500", due1), insExpense(t, c, acct, "1620.50", due2)
	// Candidates: posted expenses near the due date, exact amounts first.
	cands := c.Do(t, http.MethodGet, "/insurance/policies/"+id+"/premium-candidates?due_on="+due0, nil).Expect(t, http.StatusOK).List()
	if len(cands) < 2 || ttMap(cands[0])["transaction_id"] != tx0 || ttMap(cands[0])["exact_amount"] != true {
		t.Fatalf("candidates %v", cands)
	}
	k := key()
	payBody := map[string]any{"due_on": due0, "transaction_id": tx0}
	a := c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", payBody, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	b := c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", payBody, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if b.Headers.Get("Idempotent-Replayed") != "true" || len(b.Data()["payments"].([]any)) != 1 {
		t.Fatalf("replayed pay: %s", b.Raw)
	}
	if pol := insPolicy(a.Data()); pol["next_due_on"] != due1 || pol["status"] != "lapsed" {
		t.Fatalf("after paying the first: %v", pol)
	}
	// A linked transaction is no longer offered.
	for _, x := range c.Do(t, http.MethodGet, "/insurance/policies/"+id+"/premium-candidates?due_on="+due0, nil).Expect(t, http.StatusOK).List() {
		if ttMap(x)["transaction_id"] == tx0 {
			t.Fatal("a linked transaction is still a candidate")
		}
	}
	// A transaction pays at most one premium: not another due date of this
	// policy, not a premium of another policy.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": due1, "transaction_id": tx0},
		"Idempotency-Key", key()), http.StatusConflict, "transaction_already_linked")
	other := insCreate(t, c, base("Other policy", d(5), 30))
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+insID(other)+"/premiums", map[string]any{"due_on": d(5), "transaction_id": tx0},
		"Idempotency-Key", key()), http.StatusConflict, "transaction_already_linked")
	// A premium is paid once.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": due0, "transaction_id": tx1},
		"Idempotency-Key", key()), http.StatusConflict, "premium_already_paid")
	// Only a due date of the schedule can be paid.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": first.AddDate(0, 0, 3).Format(day),
		"transaction_id": tx1}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "not_a_due_date")
	// Only the caller's posted expense in the policy's currency.
	income := createTx(t, c, map[string]any{"type": "income", "account_id": acct, "amount": "1500", "local_date": due1})["id"].(string)
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": due1, "transaction_id": income},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "transaction_mismatch")
	usd := createAccount(t, c, map[string]any{"name": "USD", "account_type": "bank", "currency": "USD", "opening_balance": "1000"})["id"]
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": due1,
		"transaction_id": insExpense(t, c, usd, "15", due1)}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "transaction_mismatch")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": due1}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "")

	p := insPay(t, c, id, due1, tx1)
	if pol := insPolicy(p); pol["next_due_on"] != due2 || pol["status"] != "in_grace" {
		t.Fatalf("after paying the second: %v", pol)
	}
	// The amount paid is the transaction's own amount.
	p = insPay(t, c, id, due2, tx2)
	if pol := insPolicy(p); pol["next_due_on"] != due3 || pol["status"] != "active" || pol["days_to_next_due"].(float64) <= 0 {
		t.Fatalf("after paying the third: %v", pol)
	}
	row := insDue(t, p, due2)
	if row["state"] != "paid" || money(row, "amount") != "1620.50" || ttMap(ttMap(row["payment"])["transaction"])["id"] != tx2 {
		t.Fatalf("paid row %v", row)
	}
	// An INR health premium that counts offers the Tax Saver (never added automatically).
	hint := ttMap(ttMap(row["payment"])["tax_saver"])
	if hint["category"] != "health_insurance_self_family" || hint["year"] == nil {
		t.Fatalf("tax saver hint %v", row["payment"])
	}
	if n := workerCount(t, s, `select count(*) from tax_saver_entries where user_id = $1`, invUID(t, c)); n != 0 {
		t.Fatalf("a premium was added to the Tax Saver automatically (%d)", n)
	}

	// Voiding the linked transaction un-pays the premium; restoring it pays it again.
	c.Do(t, http.MethodDelete, "/transactions/"+tx1, nil).Expect(t, http.StatusOK)
	p = insGet(t, c, id)
	if pol := insPolicy(p); pol["next_due_on"] != due1 || pol["status"] != "lapsed" {
		t.Fatalf("after voiding the transaction: %v", pol)
	}
	if row := insDue(t, p, due1); row["state"] != "overdue" || row["payment"] != nil {
		t.Fatalf("un-paid row %v", row)
	}
	voided := 0
	for _, x := range p["payments"].([]any) {
		if pp := ttMap(x); pp["due_on"] == due1 && pp["counts"] == false && pp["removed"] == false && pp["tax_saver"] == nil {
			voided++
		}
	}
	if voided != 1 {
		t.Fatalf("the voided payment is not kept as history: %v", p["payments"])
	}
	c.Do(t, http.MethodPost, "/transactions/"+tx1+"/restore", nil).Expect(t, http.StatusOK)
	if pol := insPolicy(insGet(t, c, id)); pol["next_due_on"] != due3 || pol["status"] != "active" {
		t.Fatalf("after restoring the transaction: %v", pol)
	}
	// While voided, another transaction can pay that premium (the stale payment steps aside).
	c.Do(t, http.MethodDelete, "/transactions/"+tx1, nil).Expect(t, http.StatusOK)
	tx1b := insExpense(t, c, acct, "1500", due1)
	if pol := insPolicy(insPay(t, c, id, due1, tx1b)); pol["next_due_on"] != due3 || pol["status"] != "active" {
		t.Fatalf("after paying again: %v", pol)
	}

	// Taking a payment back keeps it as history and frees its transaction.
	var payID string
	for _, x := range insGet(t, c, id)["payments"].([]any) {
		if pp := ttMap(x); pp["due_on"] == due2 && pp["counts"] == true {
			payID = pp["id"].(string)
		}
	}
	p = c.Do(t, http.MethodDelete, "/insurance/policies/"+id+"/premiums/"+payID, nil).Expect(t, http.StatusOK).Data()
	if pol := insPolicy(p); pol["next_due_on"] != due2 || pol["status"] != "in_grace" {
		t.Fatalf("after removing a payment: %v", pol)
	}
	ttExpectCode(t, c.Do(t, http.MethodDelete, "/insurance/policies/"+id+"/premiums/"+payID, nil), http.StatusConflict, "already_removed")
	if tr := c.Do(t, http.MethodGet, "/transactions/"+tx2, nil).Expect(t, http.StatusOK).Data(); tr["status"] != "posted" {
		t.Fatalf("removing a payment changed its transaction: %v", tr["status"])
	}

	// Record the expense from the due row: a new transaction is created and linked.
	before := balance(t, c, acct.(string))
	p = c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": due2, "expense": map[string]any{"account_id": acct,
		"paid_on": d(0)}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	row = insDue(t, p, due2)
	pay := ttMap(row["payment"])
	if row["state"] != "paid" || pay["source"] != "recorded" || money(pay, "amount") != "1500.00" || insPolicy(p)["status"] != "active" {
		t.Fatalf("recorded expense row %v", row)
	}
	newTx := ttMap(pay["transaction"])["id"].(string)
	if tr := c.Do(t, http.MethodGet, "/transactions/"+newTx, nil).Expect(t, http.StatusOK).Data(); tr["type"] != "expense" || money(tr, "amount") != "1500.00" {
		t.Fatalf("recorded transaction %v", tr)
	}
	if after := balance(t, c, acct.(string)); after == before {
		t.Fatalf("recording the expense did not post it (%s)", after)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": due3, "expense": map[string]any{
		"account_id": usd}}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "account_not_eligible")

	// A policy without a premium has no schedule and stays active.
	free := insCreate(t, c, map[string]any{"kind": "health", "label": "Employer cover", "currency": "INR", "start_on": d(-100), "cover": "300000"})
	if pol := insPolicy(free); pol["status"] != "active" || pol["next_due_on"] != nil || len(free["schedule"].([]any)) != 0 {
		t.Fatalf("policy without a premium %v", pol)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+insID(free)+"/premiums", map[string]any{"due_on": d(0), "transaction_id": tx0},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "no_premium_schedule")
}

// Reinstating a lapsed policy, recording how a policy ended and undoing
// it, a single premium, a policy with no end date and a frequency change
// that keeps paid history.
func TestInsuranceReinstateEndSinglePremiumAndFrequencyChange(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "inslife"))
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "900000"})["id"]

	// Lapsed quarterly policy with no end date: it never "ends".
	first := today.AddDate(0, 0, -200)
	q := insCreate(t, c, map[string]any{"kind": "savings_life", "label": "Whole life", "currency": "INR", "start_on": first.Format(day),
		"cover": "2500000", "premium": "9000", "frequency": "quarterly", "grace_days": 30})
	id := insID(q)
	pol := insPolicy(q)
	if pol["status"] != "lapsed" || pol["term_ended"] != false || pol["days_to_end"] != nil || ttMap(pol["term"])["end_on"] != nil ||
		ttMap(q["actions"])["reinstate"] != true || ttMap(q["actions"])["renew"] != false {
		t.Fatalf("whole life policy %v actions %v", pol, q["actions"])
	}
	// Reinstate: active again; the missed premiums stay payable and no longer lapse it.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/reinstate", map[string]any{"version": insVersion(q) + 5}),
		http.StatusConflict, "")
	r := c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/reinstate", map[string]any{"version": insVersion(q)}).Expect(t, http.StatusOK).Data()
	next := first
	for !next.After(today) {
		next = insAddMonths(next, 3)
	}
	// The next due date is computed from the first one, not chained.
	n := 0
	for insAddMonths(first, 3*n).Before(next) {
		n++
	}
	next = insAddMonths(first, 3*n)
	if pol := insPolicy(r); pol["status"] != "active" || pol["next_due_on"] != next.Format(day) || r["reinstated_on"] != d(0) {
		t.Fatalf("after reinstating: %v (want next %s)", pol, next.Format(day))
	}
	if row := insDue(t, r, first.Format(day)); row["state"] != "missed" {
		t.Fatalf("a premium missed before the reinstatement: %v", row)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/reinstate", map[string]any{"version": insVersion(r)}),
		http.StatusUnprocessableEntity, "invalid_status_transition")
	// A missed premium can still be paid.
	r = insPay(t, c, id, first.Format(day), insExpense(t, c, acct, "9000", d(0)))
	if row := insDue(t, r, first.Format(day)); row["state"] != "paid" {
		t.Fatalf("paying a missed premium: %v", row)
	}

	// Changing the frequency keeps paid history and rebuilds the dues from the next premium date.
	r = c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": insVersion(r), "frequency": "yearly"}).Expect(t, http.StatusOK).Data()
	pol = insPolicy(r)
	if ttMap(pol["term"])["frequency"] != "yearly" || ttMap(pol["term"])["first_due_on"] != next.Format(day) || pol["next_due_on"] != next.Format(day) ||
		money(pol, "premium_per_year") != "9000.00" {
		t.Fatalf("after changing the frequency: %v", pol)
	}
	if ps := r["payments"].([]any); len(ps) != 1 || ttMap(ps[0])["due_on"] != first.Format(day) || ttMap(ps[0])["counts"] != true {
		t.Fatalf("paid history after the change: %v", r["payments"])
	}
	sched := r["schedule"].([]any)
	if ttMap(sched[0])["due_on"] != next.Format(day) || ttMap(sched[1])["due_on"] != insAddMonths(next, 12).Format(day) {
		t.Fatalf("rebuilt schedule %v", sched)
	}
	// The next premium date can be set (it re-anchors the schedule) and must fall before the end date.
	r = c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": insVersion(r), "next_due_on": d(45)}).Expect(t, http.StatusOK).Data()
	if insPolicy(r)["next_due_on"] != d(45) {
		t.Fatalf("next due %v", insPolicy(r)["next_due_on"])
	}
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": insVersion(r), "end_on": d(30)}),
		http.StatusUnprocessableEntity, "premium_after_end")

	// Record that it matured: history stays, premiums are refused, the terms cannot change.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/end", map[string]any{"version": insVersion(r), "status": "matured",
		"date": d(1)}), http.StatusUnprocessableEntity, "")
	e := c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/end", map[string]any{"version": insVersion(r), "status": "matured", "date": d(0)}).
		Expect(t, http.StatusOK).Data()
	if pol := insPolicy(e); pol["status"] != "matured" || pol["ended_on"] != d(0) || pol["next_due_on"] != nil ||
		ttMap(e["actions"])["reopen"] != true || ttMap(e["actions"])["pay_premium"] != false {
		t.Fatalf("matured policy %v actions %v", pol, e["actions"])
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": d(45),
		"transaction_id": insExpense(t, c, acct, "9000", d(0))}, "Idempotency-Key", key()), http.StatusConflict, "policy_ended")
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": insVersion(e), "premium": "9500"}),
		http.StatusConflict, "policy_ended")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/end", map[string]any{"version": insVersion(e), "status": "closed",
		"date": d(0)}), http.StatusUnprocessableEntity, "invalid_status_transition")
	// Its label can still change, and the list keeps it under "ended".
	e = c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": insVersion(e), "label": "Whole life (matured)"}).
		Expect(t, http.StatusOK).Data()
	if l := c.Do(t, http.MethodGet, "/insurance/policies", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("an ended policy is listed as open: %v", l)
	}
	if l := c.Do(t, http.MethodGet, "/insurance/policies?status=ended", nil).Expect(t, http.StatusOK).List(); len(l) != 1 ||
		ttMap(l[0])["label"] != "Whole life (matured)" {
		t.Fatalf("ended list %v", l)
	}
	e = c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/reopen", map[string]any{"version": insVersion(e)}).Expect(t, http.StatusOK).Data()
	if pol := insPolicy(e); pol["status"] != "active" || pol["ended_on"] != nil {
		t.Fatalf("reopened policy %v", pol)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/reopen", map[string]any{"version": insVersion(e)}),
		http.StatusUnprocessableEntity, "invalid_status_transition")

	// A single premium has no schedule after it is paid.
	one := insCreate(t, c, map[string]any{"kind": "travel", "label": "Trip cover", "currency": "INR", "start_on": d(-3), "end_on": d(20),
		"cover": "5000000", "premium": "2400", "frequency": "once", "first_due_on": d(-3), "grace_days": 0})
	oid := insID(one)
	if pol := insPolicy(one); pol["status"] != "lapsed" || pol["premium_per_year"] != nil || len(one["schedule"].([]any)) != 1 {
		t.Fatalf("single premium unpaid %v", pol)
	}
	one = insPay(t, c, oid, d(-3), insExpense(t, c, acct, "2400", d(-3)))
	if pol := insPolicy(one); pol["status"] != "active" || pol["next_due_on"] != nil || len(one["schedule"].([]any)) != 1 ||
		ttMap(one["schedule"].([]any)[0])["state"] != "paid" {
		t.Fatalf("single premium paid %v schedule %v", pol, one["schedule"])
	}
	// With nothing waiting, a new frequency needs the next premium date.
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/insurance/policies/"+oid, map[string]any{"version": insVersion(one), "frequency": "monthly"}),
		http.StatusUnprocessableEntity, "next_due_required")
	// Removing the premium keeps the payment as history.
	one = c.Do(t, http.MethodPatch, "/insurance/policies/"+oid, map[string]any{"version": insVersion(one), "premium": ""}).Expect(t, http.StatusOK).Data()
	if len(one["schedule"].([]any)) != 0 || len(one["payments"].([]any)) != 1 || ttMap(insPolicy(one)["term"])["premium"] != nil {
		t.Fatalf("after removing the premium: %v", one)
	}
}

// R3: health, motor, home and travel policies roll to a new term; earlier
// terms and their payments stay as history.
func TestInsuranceRenewKeepsHistory(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "insrenew"))
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "900000"})["id"]

	h := insCreate(t, c, map[string]any{"kind": "health", "label": "Health floater", "insurer_label": "Care", "currency": "INR", "start_on": d(-370),
		"end_on": d(-5), "cover": "500000", "premium": "18000", "frequency": "yearly", "grace_days": 30})
	id := insID(h)
	h = insPay(t, c, id, d(-370), insExpense(t, c, acct, "18000", d(-370)))
	pol := insPolicy(h)
	defaults := ttMap(h["renewal_defaults"])
	if pol["status"] != "active" || pol["term_ended"] != true || pol["next_due_on"] != nil || ttMap(h["actions"])["renew"] != true ||
		defaults["start_on"] != d(-4) || defaults["end_on"] != insAddMonths(today.AddDate(0, 0, -4), 12).AddDate(0, 0, -1).Format(day) {
		t.Fatalf("ended term %v defaults %v", pol, defaults)
	}
	// A term that has ended is not cover on record.
	ov := c.Do(t, http.MethodGet, "/insurance/overview", nil).Expect(t, http.StatusOK).Data()
	if cov := ttMap(ov["cover"].([]any)[0]); money(ttMap(cov["health"]), "total") != "0.00" || len(ov["ending_soon"].([]any)) != 1 {
		t.Fatalf("overview with an ended term %v", ov)
	}
	renew := map[string]any{"version": insVersion(h), "start_on": d(-4), "end_on": d(360), "cover": "750000", "premium": "21000",
		"frequency": "yearly", "first_due_on": d(-4)}
	bad := map[string]any{}
	for k, v := range renew {
		bad[k] = v
	}
	bad["start_on"] = d(-20)
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/renew", bad, "Idempotency-Key", key()), http.StatusUnprocessableEntity,
		"renewal_overlaps_term")
	bad["start_on"], bad["version"] = d(-4), insVersion(h)+3
	if r := c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/renew", bad, "Idempotency-Key", key()); r.Status != http.StatusConflict ||
		r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale renew: %d %s", r.Status, r.Raw)
	}
	k := key()
	a := c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/renew", renew, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	b := c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/renew", renew, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if b.Headers.Get("Idempotent-Replayed") != "true" || len(b.Data()["terms"].([]any)) != 2 {
		t.Fatalf("replayed renew: %s", b.Raw)
	}
	r := a.Data()
	pol = insPolicy(r)
	term := ttMap(pol["term"])
	if term["term_no"] != 2.0 || term["start_on"] != d(-4) || term["end_on"] != d(360) || money(term, "cover") != "750000.00" ||
		money(term, "premium") != "21000.00" || pol["term_ended"] != false || pol["next_due_on"] != d(-4) || pol["status"] != "in_grace" {
		t.Fatalf("renewed policy %v", pol)
	}
	terms := r["terms"].([]any)
	if len(terms) != 2 || ttMap(terms[0])["current"] != false || money(ttMap(terms[0]), "cover") != "500000.00" || ttMap(terms[0])["end_on"] != d(-5) ||
		ttMap(terms[1])["current"] != true {
		t.Fatalf("terms %v", terms)
	}
	// The earlier term's payment is history; the new term's schedule starts clean.
	if ps := r["payments"].([]any); len(ps) != 1 || ttMap(ps[0])["term_no"] != 1.0 || ttMap(ps[0])["counts"] != true {
		t.Fatalf("payments after renewing %v", ps)
	}
	if sched := r["schedule"].([]any); len(sched) != 1 || ttMap(sched[0])["due_on"] != d(-4) || ttMap(sched[0])["state"] != "in_grace" {
		t.Fatalf("new term schedule %v", sched)
	}
	// The new cover counts.
	ov = c.Do(t, http.MethodGet, "/insurance/overview", nil).Expect(t, http.StatusOK).Data()
	if cov := ttMap(ov["cover"].([]any)[0]); money(ttMap(cov["health"]), "total") != "750000.00" {
		t.Fatalf("cover after renewing %v", cov)
	}
	// Life policies are not renewed for a new term.
	life := insCreate(t, c, map[string]any{"kind": "term_life", "label": "Term plan", "currency": "INR", "start_on": d(-10), "end_on": d(3000)})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+insID(life)+"/renew", map[string]any{"version": insVersion(life), "start_on": d(3001),
		"end_on": d(3300)}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "renewal_not_supported")
	if ttMap(life["actions"])["renew"] != false || life["renewal_defaults"] != nil {
		t.Fatalf("a life policy offers a renewal: %v", life["actions"])
	}
}

// R4 and R6: cover on record per currency against the person's own
// targets, and premiums per year with their parts.
func TestInsuranceCoverTargetsAndPremiumsPerYear(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "inscover"))
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	mk := func(kind, label, cur, cover, premium, freq, firstDue string, grace int) string {
		body := map[string]any{"kind": kind, "label": label, "currency": cur, "start_on": d(-300)}
		if cover != "" {
			body["cover"] = cover
		}
		if premium != "" {
			body["premium"], body["frequency"], body["first_due_on"], body["grace_days"] = premium, freq, firstDue, grace
		}
		return insID(insCreate(t, c, body))
	}
	term := mk("term_life", "Term plan", "INR", "10000000", "1000", "monthly", d(5), 15)
	mk("savings_life", "Endowment", "INR", "500000", "6000", "quarterly", d(-5), 30) // in grace: counts
	mk("term_life", "Old term", "INR", "2500000", "9000", "yearly", d(-90), 30)      // lapsed: does not count
	mk("health", "Floater", "INR", "1000000", "20000", "yearly", d(40), 30)
	mk("health", "Employer cover", "INR", "", "", "", "", 0)               // no cover amount: adds nothing
	mk("motor", "Car", "INR", "600000", "15000", "half_yearly", d(10), 30) // neither life nor health
	mk("travel", "Trip", "INR", "200000", "900", "once", d(3), 5)          // single premium
	mk("term_life", "US term", "USD", "250000", "40", "monthly", d(8), 30) // another currency, never added
	closed := mk("health", "Closed health", "INR", "400000", "5000", "yearly", d(60), 30)
	c.Do(t, http.MethodPost, "/insurance/policies/"+closed+"/end", map[string]any{"version": 1, "status": "closed", "date": d(0)}).Expect(t, http.StatusOK)

	find := func(list any, cur string) map[string]any {
		for _, x := range list.([]any) {
			if m := ttMap(x); m["currency"] == cur {
				return m
			}
		}
		t.Fatalf("no %s in %v", cur, list)
		return nil
	}
	ov := c.Do(t, http.MethodGet, "/insurance/overview", nil).Expect(t, http.StatusOK).Data()
	inr, usd := find(ov["cover"], "INR"), find(ov["cover"], "USD")
	life, health := ttMap(inr["life"]), ttMap(inr["health"])
	if money(life, "total") != "10500000.00" || len(life["parts"].([]any)) != 2 || life["target_state"] != "none" || life["target"] != nil ||
		life["shortfall"] != nil {
		t.Fatalf("INR life cover %v", life)
	}
	if money(health, "total") != "1000000.00" || len(health["parts"].([]any)) != 1 || health["target_state"] != "none" {
		t.Fatalf("INR health cover %v", health)
	}
	if money(ttMap(usd["life"]), "total") != "250000.00" || money(ttMap(usd["health"]), "total") != "0.00" {
		t.Fatalf("USD cover %v", usd)
	}
	if cnt := ttMap(ov["counts"]); cnt["active"] != 6.0 || cnt["in_grace"] != 1.0 || cnt["lapsed"] != 1.0 || cnt["ended"] != 1.0 {
		t.Fatalf("counts %v", cnt)
	}
	if !strings.Contains(inr["life_formula"].(string), "term life and savings-linked life") {
		t.Fatalf("life formula %v", inr["life_formula"])
	}

	// The person's own targets: below by X, met, and none.
	target := func(kind, cur, amount string) map[string]any {
		return c.Do(t, http.MethodPut, "/insurance/cover-targets", map[string]any{"cover_kind": kind, "currency": cur, "target": amount}).
			Expect(t, http.StatusOK).Data()
	}
	ov = target("life", "INR", "20000000")
	life = ttMap(find(ov["cover"], "INR")["life"])
	if life["target_state"] != "below" || money(life, "target") != "20000000.00" || money(life, "shortfall") != "9500000.00" {
		t.Fatalf("life below target %v", life)
	}
	ov = target("health", "INR", "1000000")
	if h := ttMap(find(ov["cover"], "INR")["health"]); h["target_state"] != "met" || h["shortfall"] != nil {
		t.Fatalf("health target met %v", h)
	}
	if l := ttMap(find(ov["cover"], "USD")["life"]); l["target_state"] != "none" {
		t.Fatalf("USD life without a target %v", l)
	}
	// A target in a currency with no policy shows the whole shortfall.
	ov = target("health", "EUR", "50000")
	if h := ttMap(find(ov["cover"], "EUR")["health"]); h["target_state"] != "below" || money(h, "shortfall") != "50000.00" {
		t.Fatalf("EUR health target %v", h)
	}
	ov = target("life", "INR", "")
	if l := ttMap(find(ov["cover"], "INR")["life"]); l["target_state"] != "none" || l["target"] != nil {
		t.Fatalf("after removing the target %v", l)
	}
	ttExpectCode(t, c.Do(t, http.MethodPut, "/insurance/cover-targets", map[string]any{"cover_kind": "life", "currency": "INR", "target": "-5"}),
		http.StatusUnprocessableEntity, "")

	// Premiums per year: Σ premium × premiums per year over policies in force.
	py := find(ov["premiums_per_year"], "INR")
	// 1000×12 + 6000×4 + 20000×1 + 15000×2 = 86000; the lapsed, single-premium and closed policies are left out.
	if money(py, "total") != "86000.00" || len(py["parts"].([]any)) != 4 || py["single_premiums"] != 1.0 {
		t.Fatalf("INR premiums per year %v", py)
	}
	var sum int64
	for _, x := range py["parts"].([]any) {
		part := ttMap(x)
		if invMinor(part["per_year"]) != invMinor(part["premium"])*int64(part["times_per_year"].(float64)) {
			t.Fatalf("part %v", part)
		}
		sum += invMinor(part["per_year"])
		if part["policy_id"] == term && (part["times_per_year"] != 12.0 || money(part, "per_year") != "12000.00") {
			t.Fatalf("monthly part %v", part)
		}
	}
	if sum != invMinor(py["total"]) || !strings.Contains(py["formula"].(string), "premium × premiums per year") {
		t.Fatalf("total %v is not the sum of its parts (%d)", py["total"], sum)
	}
	if u := find(ov["premiums_per_year"], "USD"); money(u, "total") != "480.00" {
		t.Fatalf("USD premiums per year %v", u)
	}

	// Premiums coming up: soonest first, the one in grace leading.
	up := ov["upcoming"].([]any)
	if len(up) < 5 || ttMap(up[0])["label"] != "Old term" || ttMap(up[0])["state"] != "overdue" || ttMap(up[1])["state"] != "in_grace" {
		t.Fatalf("upcoming %v", up)
	}
	sm := c.Do(t, http.MethodGet, "/insurance/summary", nil).Expect(t, http.StatusOK).Data()
	if sm["has_policies"] != true || len(sm["upcoming"].([]any)) != 5 || sm["more"].(float64) < 1 {
		t.Fatalf("summary %v", sm)
	}
}

// R5: the claims log, with documents that respect file ownership.
func TestInsuranceClaimsAndDocuments(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "insclaims", nil)
	other := newPerson(t, s, "insclaimsother", nil)
	c := owner.c
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"]
	p := insCreate(t, c, map[string]any{"kind": "health", "label": "Floater", "currency": "INR", "start_on": d(-200), "end_on": d(165),
		"cover": "500000"})
	id := insID(p)

	claimsPath := "/insurance/policies/" + id + "/claims"
	ttExpectCode(t, c.Do(t, http.MethodPost, claimsPath, map[string]any{"claim_date": d(1), "what_for": "Surgery", "claimed": "80000"},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "")
	ttExpectCode(t, c.Do(t, http.MethodPost, claimsPath, map[string]any{"claim_date": d(-9), "what_for": "Surgery", "claimed": "80000",
		"settled": "1000"}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "settled_amount_not_allowed")
	ttExpectCode(t, c.Do(t, http.MethodPost, claimsPath, map[string]any{"claim_date": d(-9), "what_for": "Policy 123456789012", "claimed": "80000"},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "contains_secret")
	p = c.Do(t, http.MethodPost, claimsPath, map[string]any{"claim_date": d(-9), "what_for": "Knee surgery", "claimed": "80000"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	claim := ttMap(p["claims"].([]any)[0])
	cid := claim["id"].(string)
	if claim["status"] != "filed" || money(claim, "claimed") != "80000.00" || claim["settled"] != nil || claim["what_for"] != "Knee surgery" {
		t.Fatalf("filed claim %v", claim)
	}
	patch := func(body map[string]any) *apitest.Response {
		cur := ttMap(insGet(t, c, id)["claims"].([]any)[0])
		if _, ok := body["version"]; !ok {
			body["version"] = cur["version"]
		}
		return c.Do(t, http.MethodPatch, "/insurance/claims/"+cid, body)
	}
	patch(map[string]any{"status": "in_review"}).Expect(t, http.StatusOK)
	ttExpectCode(t, patch(map[string]any{"status": "settled"}), http.StatusUnprocessableEntity, "settled_amount_required")
	ttExpectCode(t, patch(map[string]any{"status": "partly_settled", "settled": "80000"}), http.StatusUnprocessableEntity, "settled_not_partial")
	if r := patch(map[string]any{"status": "settled", "settled": "1", "version": 99}); r.Status != http.StatusConflict || r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale claim edit: %d %s", r.Status, r.Raw)
	}
	// A settled claim links to the income transaction that received the money.
	income := createTx(t, c, map[string]any{"type": "income", "account_id": acct, "amount": "65000", "local_date": d(-1)})["id"].(string)
	expense := insExpense(t, c, acct, "65000", d(-1))
	ttExpectCode(t, patch(map[string]any{"status": "in_review", "transaction_id": income}), http.StatusUnprocessableEntity, "claim_not_settled")
	ttExpectCode(t, patch(map[string]any{"status": "partly_settled", "settled": "65000", "transaction_id": expense}), http.StatusUnprocessableEntity,
		"claim_transaction_mismatch")
	theirs := createTx(t, other.c, map[string]any{"type": "income", "amount": "65000", "local_date": d(-1),
		"account_id": createAccount(t, other.c, map[string]any{"name": "Theirs", "account_type": "bank", "currency": "INR", "opening_balance": "1"})["id"]})["id"]
	ttExpectCode(t, patch(map[string]any{"status": "partly_settled", "settled": "65000", "transaction_id": theirs}), http.StatusUnprocessableEntity, "")
	p = patch(map[string]any{"status": "partly_settled", "settled": "65000", "transaction_id": income}).Expect(t, http.StatusOK).Data()
	claim = ttMap(p["claims"].([]any)[0])
	if claim["status"] != "partly_settled" || money(claim, "settled") != "65000.00" || ttMap(claim["transaction"])["id"] != income {
		t.Fatalf("settled claim %v", claim)
	}
	// One claim per transaction.
	ttExpectCode(t, c.Do(t, http.MethodPost, claimsPath, map[string]any{"claim_date": d(-3), "what_for": "Medicines", "claimed": "9000",
		"status": "settled", "settled": "9000", "transaction_id": income}, "Idempotency-Key", key()), http.StatusConflict, "claim_transaction_linked")

	// Documents: only the caller's own ready files of the insurance purpose.
	doc := uploadFile(t, c, "insurance_document", "policy.png", "image/png", pngBytes(t))
	bill := uploadFile(t, c, "insurance_document", "bill.png", "image/png", pngBytes(t))
	receipt := uploadFile(t, c, "receipt", "receipt.png", "image/png", pngBytes(t))
	foreign := uploadFile(t, other.c, "insurance_document", "theirs.png", "image/png", pngBytes(t))
	docs := "/insurance/policies/" + id + "/documents"
	ttExpectCode(t, c.Do(t, http.MethodPost, docs, map[string]any{"file_id": foreign}), http.StatusUnprocessableEntity, "")
	ttExpectCode(t, c.Do(t, http.MethodPost, docs, map[string]any{"file_id": receipt}), http.StatusUnprocessableEntity, "wrong_file_purpose")
	ttExpectCode(t, c.Do(t, http.MethodPost, docs, map[string]any{"file_id": uuid.NewString()}), http.StatusUnprocessableEntity, "")
	p = c.Do(t, http.MethodPost, docs, map[string]any{"file_id": doc}).Expect(t, http.StatusCreated).Data()
	if ds := p["documents"].([]any); len(ds) != 1 || ttMap(ds[0])["file_id"] != doc || ttMap(ds[0])["name"] != "policy.png" || ttMap(ds[0])["status"] != "ready" {
		t.Fatalf("policy documents %v", p["documents"])
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, docs, map[string]any{"file_id": doc}), http.StatusConflict, "document_already_attached")
	// The stranger cannot read the owner's file, nor attach to the owner's policy or claim.
	if r := other.c.Do(t, http.MethodGet, "/files/"+doc+"/access", nil); r.Status != http.StatusNotFound {
		t.Fatalf("a stranger reached the document: %d", r.Status)
	}
	for _, r := range []*apitest.Response{
		other.c.Do(t, http.MethodPost, docs, map[string]any{"file_id": foreign}),
		other.c.Do(t, http.MethodDelete, docs+"/"+doc, nil),
		other.c.Do(t, http.MethodPost, claimsPath, map[string]any{"claim_date": d(-1), "what_for": "x", "claimed": "1"}, "Idempotency-Key", key()),
		other.c.Do(t, http.MethodPatch, "/insurance/claims/"+cid, map[string]any{"version": 1, "what_for": "x"}),
		other.c.Do(t, http.MethodDelete, "/insurance/claims/"+cid+"?version=1", nil),
		other.c.Do(t, http.MethodPost, "/insurance/claims/"+cid+"/documents", map[string]any{"file_id": foreign}),
		other.c.Do(t, http.MethodDelete, "/insurance/claims/"+cid+"/documents/"+bill, nil),
	} {
		if r.Status != http.StatusNotFound {
			t.Fatalf("other user got %d: %s", r.Status, r.Raw)
		}
	}
	p = c.Do(t, http.MethodPost, "/insurance/claims/"+cid+"/documents", map[string]any{"file_id": bill}).Expect(t, http.StatusCreated).Data()
	if ds := ttMap(p["claims"].([]any)[0])["documents"].([]any); len(ds) != 1 || ttMap(ds[0])["file_id"] != bill {
		t.Fatalf("claim documents %v", p["claims"])
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/claims/"+cid+"/documents", map[string]any{"file_id": foreign}), http.StatusUnprocessableEntity, "")
	p = c.Do(t, http.MethodDelete, "/insurance/claims/"+cid+"/documents/"+bill, nil).Expect(t, http.StatusOK).Data()
	if ds := ttMap(p["claims"].([]any)[0])["documents"].([]any); len(ds) != 0 {
		t.Fatalf("claim documents after detaching %v", ds)
	}
	// Detaching leaves the file in the person's files.
	p = c.Do(t, http.MethodDelete, docs+"/"+doc, nil).Expect(t, http.StatusOK).Data()
	if len(p["documents"].([]any)) != 0 {
		t.Fatalf("documents after detaching %v", p["documents"])
	}
	c.Do(t, http.MethodGet, "/files/"+doc+"/access", nil).Expect(t, http.StatusOK)
	if r := c.Do(t, http.MethodDelete, docs+"/"+doc, nil); r.Status != http.StatusNotFound {
		t.Fatalf("detaching twice: %d", r.Status)
	}
	// Deleting a claim leaves its transaction alone.
	ver := ttMap(p["claims"].([]any)[0])["version"].(float64)
	p = c.Do(t, http.MethodDelete, "/insurance/claims/"+cid+"?version="+ftoa(ver), nil).Expect(t, http.StatusOK).Data()
	if len(p["claims"].([]any)) != 0 {
		t.Fatalf("claims after deleting %v", p["claims"])
	}
	if tr := c.Do(t, http.MethodGet, "/transactions/"+income, nil).Expect(t, http.StatusOK).Data(); tr["status"] != "posted" {
		t.Fatalf("deleting a claim changed its transaction: %v", tr["status"])
	}
}

// ftoa prints a JSON number that holds a version as an integer.
func ftoa(v float64) string { return strconv.Itoa(int(v)) }

// ownItemID reads a Things I Own item's ID.
func ownItemID(d map[string]any) string { return d["id"].(string) }

// Labels only (never a policy number), 404 for anyone else, the cap,
// search, deleting a policy without touching its transactions, and the
// motor policy's vehicle.
func TestInsurancePrivacyValidationCapsAndSearch(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "insowner", nil)
	other := newPerson(t, s, "insother", nil)
	c := owner.c
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	base := func(extra map[string]any) map[string]any {
		b := map[string]any{"kind": "term_life", "label": "Term plan", "currency": "INR", "start_on": d(-30)}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	refuse := func(extra map[string]any, detail string) {
		t.Helper()
		ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies", base(extra), "Idempotency-Key", key()), http.StatusUnprocessableEntity, detail)
	}
	// Never a full policy number: only the last 4 characters, and labels stay labels.
	refuse(map[string]any{"ref_last4": "12345"}, "masked_only")
	refuse(map[string]any{"ref_last4": "POL-1"}, "masked_only")
	refuse(map[string]any{"label": "Policy 123456789012"}, "masked_only")
	refuse(map[string]any{"insurer_label": "LIC 9876 5432 1098"}, "masked_only")
	refuse(map[string]any{"nominees": []string{"Asha", "Policy 12345678"}}, "masked_only")
	refuse(map[string]any{"covered_people": []string{"Me 123456789"}}, "masked_only")
	refuse(map[string]any{"notes": "Policy number 4000123412341234"}, "contains_secret")
	refuse(map[string]any{"notes": "my pin is 4821"}, "contains_secret")
	refuse(map[string]any{"agent_phone": "12345"}, "invalid_phone")
	refuse(map[string]any{"agent_phone": "300123456789012"}, "invalid_phone")
	refuse(map[string]any{"top_up_note": "Super top-up"}, "") // health only
	refuse(map[string]any{"premium": "1000"}, "")             // frequency required
	refuse(map[string]any{"end_on": d(-31)}, "")              // before the start
	refuse(map[string]any{"end_on": d(100), "premium": "10", "frequency": "yearly", "first_due_on": d(100)}, "premium_after_end")
	refuse(map[string]any{"currency": "ZZZ"}, "")
	refuse(map[string]any{"kind": "pet"}, "invalid_choice")

	k := key()
	body := base(map[string]any{"label": "Acme term plan", "insurer_label": "Acme Life", "ref_last4": "A1b2", "covered_people": []string{"Me", "me", " Asha "},
		"nominees": []string{"Asha"}, "agent_label": "Ravi (agent)", "agent_phone": "1800 123 4567", "notes": "Sum insured 1,00,00,000",
		"end_on": d(5000), "cover": "10000000", "premium": "12000", "frequency": "yearly", "first_due_on": d(20)})
	a := c.Do(t, http.MethodPost, "/insurance/policies", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	b := c.Do(t, http.MethodPost, "/insurance/policies", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	id := insID(a.Data())
	if b.Headers.Get("Idempotent-Replayed") != "true" || insID(b.Data()) != id {
		t.Fatal("replay")
	}
	pol := insPolicy(a.Data())
	if pol["ref_last4"] != "A1b2" || len(pol["covered_people"].([]any)) != 2 || pol["covered_people"].([]any)[1] != "Asha" ||
		a.Data()["agent_phone"] != "1800 123 4567" || ttMap(pol["term"])["grace_days"] != 30.0 || a.Data()["disclaimer"] == "" {
		t.Fatalf("created policy %v", a.Data())
	}
	// The same rules on edits.
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": pol["version"], "ref_last4": "123456789"}),
		http.StatusUnprocessableEntity, "masked_only")
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": pol["version"], "agent_phone": "99"}),
		http.StatusUnprocessableEntity, "invalid_phone")
	if r := c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": pol["version"].(float64) + 7, "label": "x"}); r.Status != http.StatusConflict ||
		r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale edit: %d %s", r.Status, r.Raw)
	}
	up := c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": pol["version"], "nominees": []string{}, "agent_phone": "",
		"ref_last4": "9Z"}).Expect(t, http.StatusOK).Data()
	if len(insPolicy(up)["nominees"].([]any)) != 0 || up["agent_phone"] != nil || insPolicy(up)["ref_last4"] != "9Z" {
		t.Fatalf("edited policy %v", up)
	}

	// Someone else: 404 everywhere.
	for _, r := range []*apitest.Response{
		other.c.Do(t, http.MethodGet, "/insurance/policies/"+id, nil),
		other.c.Do(t, http.MethodPatch, "/insurance/policies/"+id, map[string]any{"version": 1, "label": "x"}),
		other.c.Do(t, http.MethodDelete, "/insurance/policies/"+id+"?version=1", nil),
		other.c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/reinstate", map[string]any{"version": 1}),
		other.c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/end", map[string]any{"version": 1, "status": "closed", "date": d(0)}),
		other.c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/reopen", map[string]any{"version": 1}),
		other.c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/renew", map[string]any{"version": 1, "start_on": d(1), "end_on": d(9)}, "Idempotency-Key", key()),
		other.c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": d(20), "transaction_id": uuid.NewString()},
			"Idempotency-Key", key()),
		other.c.Do(t, http.MethodDelete, "/insurance/policies/"+id+"/premiums/"+uuid.NewString(), nil),
		other.c.Do(t, http.MethodGet, "/insurance/policies/"+id+"/premium-candidates?due_on="+d(20), nil),
	} {
		if r.Status != http.StatusNotFound {
			t.Fatalf("other user got %d: %s", r.Status, r.Raw)
		}
	}
	if l := other.c.Do(t, http.MethodGet, "/insurance/policies?status=all", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("other user lists %v", l)
	}
	if ov := other.c.Do(t, http.MethodGet, "/insurance/overview", nil).Expect(t, http.StatusOK).Data(); len(ov["cover"].([]any)) != 0 ||
		len(ov["upcoming"].([]any)) != 0 {
		t.Fatalf("other user's overview %v", ov)
	}
	// Another user's transaction cannot pay the premium.
	oacct := createAccount(t, other.c, map[string]any{"name": "Theirs", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"]
	theirs := insExpense(t, other.c, oacct, "12000", d(0))
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": d(20), "transaction_id": theirs},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/premiums", map[string]any{"due_on": d(20), "expense": map[string]any{
		"account_id": oacct}}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "")

	// A motor policy links to the caller's own vehicle in Things I Own.
	car := c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "Family car", "currency": "INR", "price": "800000",
		"purchased_on": d(-400)}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	carID := ownItemID(car)
	theirCar := ownItemID(other.c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "Their car", "currency": "INR", "price": "1",
		"purchased_on": d(-400)}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data())
	motor := map[string]any{"kind": "motor", "label": "Car policy", "currency": "INR", "start_on": d(-30), "end_on": d(335)}
	motor["owned_item_id"] = theirCar
	ttExpectCode(t, c.Do(t, http.MethodPost, "/insurance/policies", motor, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "")
	motor["owned_item_id"] = carID
	m := insCreate(t, c, motor)
	if v := ttMap(insPolicy(m)["vehicle"]); v["id"] != carID || v["name"] != "Family car" {
		t.Fatalf("vehicle %v", insPolicy(m)["vehicle"])
	}
	refuse(map[string]any{"owned_item_id": carID}, "") // only a motor policy links to a vehicle

	// Search finds policies by label or insurer label, never by a number.
	sr := c.Do(t, http.MethodGet, "/search?q=acme&scope=policies", nil).Expect(t, http.StatusOK).Data()
	if hs := sr["policies"].([]any); len(hs) != 1 || ttMap(hs[0])["id"] != id || ttMap(hs[0])["kind"] != "term_life" {
		t.Fatalf("search = %v", sr["policies"])
	}
	if hs := c.Do(t, http.MethodGet, "/search?q=9Z&scope=policies", nil).Expect(t, http.StatusOK).Data()["policies"].([]any); len(hs) != 0 {
		t.Fatalf("search by reference found %v", hs)
	}
	if hs := other.c.Do(t, http.MethodGet, "/search?q=acme&scope=policies", nil).Expect(t, http.StatusOK).Data()["policies"].([]any); len(hs) != 0 {
		t.Fatalf("other user's search = %v", hs)
	}

	// Deleting a policy asks for the version and keeps linked transactions untouched.
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"]
	tx := insExpense(t, c, acct, "12000", d(0))
	paid := insPay(t, c, id, d(20), tx)
	if r := c.Do(t, http.MethodDelete, "/insurance/policies/"+id+"?version=1", nil); r.Status != http.StatusConflict || r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale delete: %d %s", r.Status, r.Raw)
	}
	c.Do(t, http.MethodDelete, "/insurance/policies/"+id+"?version="+ftoa(insVersion(paid)), nil).Expect(t, http.StatusOK)
	if r := c.Do(t, http.MethodGet, "/insurance/policies/"+id, nil); r.Status != http.StatusNotFound {
		t.Fatalf("deleted policy answers %d", r.Status)
	}
	if tr := c.Do(t, http.MethodGet, "/transactions/"+tx, nil).Expect(t, http.StatusOK).Data(); tr["status"] != "posted" || money(tr, "amount") != "12000.00" {
		t.Fatalf("deleting a policy changed its transaction: %v", tr)
	}
	if n := workerCount(t, s, `select count(*) from insurance_premium_payments where user_id = $1`, owner.id); n != 0 {
		t.Fatalf("payments of a deleted policy remain (%d)", n)
	}
	// The transaction is free to pay another premium.
	again := insCreate(t, c, base(map[string]any{"premium": "12000", "frequency": "yearly", "first_due_on": d(2)}))
	insPay(t, c, insID(again), d(2), tx)

	// Fair use: 200 policies.
	if l := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); l["max_policies"] != 200.0 {
		t.Fatalf("limits = %v", l["max_policies"])
	}
	n := workerCount(t, s, `select count(*) from insurance_policies where user_id = $1`, owner.id)
	s.Env.ExecWorker(t, `with p as (insert into insurance_policies (user_id, kind, label, currency)
		select $1, 'other', 'Bulk ' || g, 'INR' from generate_series(1, $2::int) g returning id, user_id)
		insert into insurance_policy_terms (policy_id, user_id, term_no, start_on) select id, user_id, 1, current_date from p`, owner.id, 200-n)
	refuse(map[string]any{"label": "One more"}, "record_limit_reached")
}

// Reminders: premium due in 30, 7 and 1 days, in grace, and policy ends
// in 30 days, each sent once with safe text; each kind can be turned off.
// The planning calendar shows premium_due and policy_ends.
func TestInsuranceRemindersOnceAndCalendar(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "insremind"))
	quiet, _ := s.Login(t, s.Register(t, "insquiet"))
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	mk := func(cl *apitest.Client, label string, firstDue int, end string) string {
		body := map[string]any{"kind": "health", "label": label, "insurer_label": "Secret Insurer", "currency": "INR", "start_on": d(-200),
			"cover": "500000", "premium": "17777", "frequency": "yearly", "first_due_on": d(firstDue), "grace_days": 30}
		if end != "" {
			body["end_on"] = end
		}
		return insID(insCreate(t, cl, body))
	}
	p30, p7, p1 := mk(c, "Due in thirty", 30, ""), mk(c, "Due in seven", 7, ""), mk(c, "Due tomorrow", 1, "")
	grace := mk(c, "In grace", -3, "")
	mk(c, "Due in twelve", 12, "") // no reminder today
	mk(c, "Lapsed", -60, "")       // lapsed: no reminder
	ends := insID(insCreate(t, c, map[string]any{"kind": "motor", "label": "Car policy", "currency": "INR", "start_on": d(-335), "end_on": d(30)}))
	// Someone who turned the premium reminders off.
	quiet.Do(t, http.MethodPut, "/insurance/settings", map[string]any{"remind_premium_due": false, "remind_in_grace": false, "remind_policy_ends": true,
		"version": 0}).Expect(t, http.StatusOK)
	mk(quiet, "Quiet seven", 7, d(30))
	mk(quiet, "Quiet grace", -3, "")

	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := s.WorkerSvcs.Insurance.Reminders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for kind, want := range map[string]int{"premium_due_30": 1, "premium_due_7": 1, "premium_due_1": 1, "premium_in_grace": 1, "policy_ends_30": 1} {
		if n := notificationsOf(t, c, "insurance", kind); n != want {
			t.Fatalf("%s sent %d times, want %d", kind, n, want)
		}
	}
	links := map[string]string{}
	for _, x := range c.Do(t, http.MethodGet, "/notifications?category=insurance", nil).Expect(t, http.StatusOK).List() {
		n := x.(map[string]any)
		text := insStr(n["title"]) + " " + insStr(n["body"])
		for _, leak := range []string{"Secret Insurer", "17777", "17,777", "Due in", "In grace", "Car policy"} {
			if strings.Contains(text, leak) {
				t.Fatalf("notification leaks %q: %s", leak, text)
			}
		}
		links[n["event_type"].(string)] = insStr(n["deep_link"])
	}
	for kind, id := range map[string]string{"premium_due_30": p30, "premium_due_7": p7, "premium_due_1": p1, "premium_in_grace": grace, "policy_ends_30": ends} {
		if links[kind] != "/insurance/policies/"+id {
			t.Fatalf("%s deep link %q", kind, links[kind])
		}
	}
	// Turned off: only the kind left on is sent.
	if n := notificationsOf(t, quiet, "insurance", "premium_due_7") + notificationsOf(t, quiet, "insurance", "premium_in_grace"); n != 0 {
		t.Fatalf("reminders that were turned off were sent (%d)", n)
	}
	if n := notificationsOf(t, quiet, "insurance", "policy_ends_30"); n != 1 {
		t.Fatalf("policy_ends_30 for the quiet person = %d", n)
	}
	st := quiet.Do(t, http.MethodGet, "/insurance/settings", nil).Expect(t, http.StatusOK).Data()
	if st["remind_premium_due"] != false || st["remind_policy_ends"] != true || st["version"] != 1.0 {
		t.Fatalf("settings %v", st)
	}
	if r := quiet.Do(t, http.MethodPut, "/insurance/settings", map[string]any{"remind_premium_due": true, "remind_in_grace": true,
		"remind_policy_ends": true, "version": 0}); r.Status != http.StatusConflict {
		t.Fatalf("stale settings save: %d", r.Status)
	}
	if st := c.Do(t, http.MethodGet, "/insurance/settings", nil).Expect(t, http.StatusOK).Data(); st["remind_premium_due"] != true || st["version"] != 0.0 {
		t.Fatalf("default settings %v", st)
	}
	// A paid premium is not reminded about: the next one is a year away.
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"]
	paidID := mk(c, "Paid ahead", 7, "")
	insPay(t, c, paidID, d(7), insExpense(t, c, acct, "17777", d(0)))
	if err := s.WorkerSvcs.Insurance.Reminders(ctx); err != nil {
		t.Fatal(err)
	}
	if n := notificationsOf(t, c, "insurance", "premium_due_7"); n != 1 {
		t.Fatalf("a paid premium was reminded about (%d)", n)
	}

	// Calendar: premium due dates and the term's end, entity insurance_policy.
	cal := c.Do(t, http.MethodGet, "/calendar?from="+d(-5)+"&to="+d(31), nil).Expect(t, http.StatusOK).List()
	seen := map[string]map[string]any{}
	for _, x := range cal {
		if e := x.(map[string]any); e["entity_type"] == "insurance_policy" {
			seen[e["kind"].(string)+":"+e["entity_id"].(string)] = e
		}
	}
	if e := seen["premium_due:"+p7]; e == nil || e["date"] != d(7) || e["status"] != "expected" || money(e, "amount") != "17777.00" || e["title"] != "Due in seven" {
		t.Fatalf("calendar premium_due %v", e)
	}
	if e := seen["premium_due:"+grace]; e == nil || e["status"] != "overdue" {
		t.Fatalf("calendar overdue premium %v", e)
	}
	if e := seen["premium_due:"+paidID]; e == nil || e["status"] != "paid" {
		t.Fatalf("calendar paid premium %v", e)
	}
	if e := seen["policy_ends:"+ends]; e == nil || e["date"] != d(30) {
		t.Fatalf("calendar policy_ends %v", e)
	}
	if _, ok := seen["policy_ends:"+p7]; ok {
		t.Fatal("a policy with no end date has an end on the calendar")
	}
}

// Money Map lists policies that have not ended by label, kind and
// insurer label only: never the reference, the nominees, the agent or
// notes; a label that looks like a number is masked in every copy.
func TestInsurancePoliciesInMoneyMap(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "PolMap"), lbNew(t, s, "PolMapC")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	term := insID(insCreate(t, owner.c, map[string]any{"kind": "term_life", "label": "Term plan", "insurer_label": "Acme Life", "ref_last4": "4321",
		"currency": "INR", "start_on": d(-50), "cover": "10000000", "nominees": []string{"Nominee Asha"}, "agent_label": "Agent Ravi",
		"agent_phone": "+91 98765 43210", "notes": "Papers in the blue folder", "premium": "12000", "frequency": "yearly", "first_due_on": d(-45),
		"grace_days": 30}))
	health := insCreate(t, owner.c, map[string]any{"kind": "health", "label": "Floater", "ref_last4": "7788", "currency": "INR", "start_on": d(-50),
		"end_on": d(315)})
	healthID := insID(health)

	records := func(u lbUser) (map[string]map[string]any, string) {
		t.Helper()
		data := u.c.Do(t, http.MethodGet, "/money-map/sections/insurance", nil).Expect(t, http.StatusOK).Data()
		raw, _ := json.Marshal(data)
		out := map[string]map[string]any{}
		for _, x := range data["automatic"].([]any) {
			if r := x.(map[string]any); r["kind"] == "policy" {
				out[r["id"].(string)] = r
			}
		}
		return out, string(raw)
	}
	recs, raw := records(owner)
	if len(recs) != 2 {
		t.Fatalf("insurance automatic = %s", raw)
	}
	if r := recs[term]; r["name"] != "Term plan" || r["detail"] != "Acme Life" || r["policy_kind"] != "term_life" || r["status"] != "lapsed" ||
		r["available"] != true {
		t.Fatalf("term record %v", r)
	}
	if r := recs[healthID]; r["name"] != "Floater" || r["policy_kind"] != "health" || r["status"] != "active" || r["detail"] != nil {
		t.Fatalf("health record %v", r)
	}
	for _, leak := range []string{"4321", "7788", "Nominee Asha", "Agent Ravi", "98765", "blue folder", "12000", "10000000"} {
		if strings.Contains(raw, leak) {
			t.Fatalf("Money Map shows %q: %s", leak, raw)
		}
	}
	for _, x := range mmHome(t, owner)["sections"].([]any) {
		if sec := x.(map[string]any); sec["key"] == "insurance" && sec["automatic"].(float64) != 2 {
			t.Fatalf("insurance summary %v", sec)
		}
	}
	// Nobody else's map shows them.
	mmStart(t, contact)
	if got, _ := records(contact); len(got) != 0 {
		t.Fatalf("another person's Money Map shows policies: %v", got)
	}
	// A label saved by another path is masked in the contact's preview and copy.
	cid := mmAddContact(t, owner, contact, "insurance")["id"].(string)
	mmAccept(t, contact, cid)
	const full = "30012345678901"
	if err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `update insurance_policies set label = $2 where id = $1`, term, "Term "+full)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	doc := owner.c.Do(t, http.MethodGet, "/money-map/contacts/"+cid+"/preview", nil).Expect(t, http.StatusOK).Data()
	praw, _ := json.Marshal(doc)
	if strings.Contains(string(praw), full) || !strings.Contains(string(praw), "Term ••••8901") || doc["masked"] != true ||
		!strings.Contains(string(praw), `"source_type":"policy"`) || strings.Contains(string(praw), "4321") {
		t.Fatalf("preview %s", praw)
	}
	snap := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	got, _ := json.Marshal(contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data())
	if strings.Contains(string(got), full) || !strings.Contains(string(got), `"policy_kind":"term_life"`) || strings.Contains(string(got), "4321") ||
		strings.Contains(string(got), "Nominee Asha") {
		t.Fatalf("snapshot %s", got)
	}
	text := pdfText(t, contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusOK).Raw)
	if flat := strings.ReplaceAll(text, " ", ""); strings.Contains(flat, full) || strings.Contains(flat, "4321") || !strings.Contains(text, "Term life") ||
		!strings.Contains(text, "Acme Life") {
		t.Fatalf("pdf %q", text)
	}
	// An ended policy drops out of the live section.
	owner.c.Do(t, http.MethodPost, "/insurance/policies/"+healthID+"/end", map[string]any{"version": insVersion(health), "status": "closed",
		"date": d(0)}).Expect(t, http.StatusOK)
	if recs, raw := records(owner); len(recs) != 1 || recs[healthID] != nil {
		t.Fatalf("an ended policy is still in Money Map: %s", raw)
	}
}

// The hooks later features read: premium outflows for the cash-flow
// forecast and cover on record for the Money Health Check.
func TestInsuranceHooksForForecastAndHealthCheck(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "inshooks"))
	stranger, _ := s.Login(t, s.Register(t, "inshooksother"))
	uid := uuid.MustParse(invUID(t, c))
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)

	first := today.AddDate(0, 0, -40)
	monthly := insCreate(t, c, map[string]any{"kind": "health", "label": "Floater", "currency": "INR", "start_on": first.Format(day), "cover": "500000",
		"premium": "1500", "frequency": "monthly", "grace_days": 20})
	mid := insID(monthly)
	insPay(t, c, mid, first.Format(day), insExpense(t, c, acct, "1500", first.Format(day)))
	insCreate(t, c, map[string]any{"kind": "term_life", "label": "Term", "currency": "USD", "start_on": d(-10), "cover": "250000", "premium": "40",
		"frequency": "yearly", "first_due_on": d(15)})
	insCreate(t, c, map[string]any{"kind": "savings_life", "label": "Lapsed", "currency": "INR", "start_on": d(-300), "cover": "900000",
		"premium": "7000", "frequency": "yearly", "first_due_on": d(-200), "grace_days": 30})
	insCreate(t, c, map[string]any{"kind": "term_life", "label": "No cover amount", "currency": "INR", "start_on": d(-10)})
	insCreate(t, stranger, map[string]any{"kind": "health", "label": "Theirs", "currency": "INR", "start_on": d(-10), "cover": "1", "premium": "999",
		"frequency": "monthly", "first_due_on": d(3)})
	c.Do(t, http.MethodPut, "/insurance/cover-targets", map[string]any{"cover_kind": "health", "currency": "INR", "target": "700000"}).Expect(t, http.StatusOK)

	var flows []insurance.PremiumOutflow
	var cover *insurance.CoverOnRecord
	if err := s.Env.App.WithUserReadTx(context.Background(), uid, func(tx pgx.Tx) error {
		var err error
		if flows, err = s.Svcs.Insurance.UpcomingPremiumsInTx(context.Background(), tx, uid, today.AddDate(0, 0, -20), today.AddDate(0, 0, 60)); err != nil {
			return err
		}
		cover, err = s.Svcs.Insurance.CoverOnRecordInTx(context.Background(), tx, uid)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Monthly: the unpaid dues inside the range (the paid first one and the lapsed policy are left out), then the USD one.
	want := map[string]int64{}
	for n := 1; ; n++ {
		due := insAddMonths(first, n)
		if due.After(today.AddDate(0, 0, 60)) {
			break
		}
		want[due.Format(day)] = 150000
	}
	gotINR := 0
	sawUSD := false
	for i, f := range flows {
		if i > 0 && f.Date.Before(flows[i-1].Date) {
			t.Fatalf("outflows are not in date order: %v", flows)
		}
		switch f.Currency {
		case "INR":
			gotINR++
			if f.PolicyID.String() != mid || want[f.Date.Format(day)] != f.AmountMinor || f.AccountID == nil || f.AccountID.String() != acct {
				t.Fatalf("INR outflow %+v", f)
			}
			if f.InGrace != (f.Date.Before(today)) {
				t.Fatalf("in-grace flag %+v", f)
			}
		case "USD":
			sawUSD = true
			if f.AmountMinor != 4000 || f.Date.Format(day) != d(15) || f.AccountID != nil {
				t.Fatalf("USD outflow %+v", f)
			}
		}
	}
	if gotINR != len(want) || !sawUSD || len(flows) != len(want)+1 {
		t.Fatalf("outflows %+v (want %d INR and 1 USD)", flows, len(want))
	}
	if !cover.HasActiveHealth || !cover.HasActiveLife || cover.HealthMinor["INR"] != 50000000 || cover.LifeMinor["USD"] != 25000000 ||
		cover.LifeMinor["INR"] != 0 || cover.HealthTargetMinor["INR"] != 70000000 || len(cover.LifeTargetMinor) != 0 {
		t.Fatalf("cover on record %+v", cover)
	}
	// With the health policy closed, no health cover is on record.
	c.Do(t, http.MethodPost, "/insurance/policies/"+mid+"/end", map[string]any{"version": insVersion(insGet(t, c, mid)), "status": "closed",
		"date": d(0)}).Expect(t, http.StatusOK)
	if err := s.Env.App.WithUserReadTx(context.Background(), uid, func(tx pgx.Tx) error {
		var err error
		cover, err = s.Svcs.Insurance.CoverOnRecordInTx(context.Background(), tx, uid)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if cover.HasActiveHealth || cover.HealthMinor["INR"] != 0 || !cover.HasActiveLife {
		t.Fatalf("cover after closing the health policy %+v", cover)
	}
}

// Every insurance record is in the export and removed with the account.
func TestInsuranceExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "insexport", nil)
	c := owner.c
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"]
	p := insCreate(t, c, map[string]any{"kind": "health", "label": "Export floater", "currency": "INR", "start_on": d(-20), "end_on": d(30),
		"cover": "500000", "premium": "1500", "frequency": "yearly", "first_due_on": d(-3)})
	id := insID(p)
	insPay(t, c, id, d(-3), insExpense(t, c, acct, "1500", d(-3)))
	doc := uploadFile(t, c, "insurance_document", "policy.png", "image/png", pngBytes(t))
	c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/documents", map[string]any{"file_id": doc}).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/insurance/policies/"+id+"/claims", map[string]any{"claim_date": d(-1), "what_for": "Export claim", "claimed": "900",
		"document_file_ids": []string{uploadFile(t, c, "insurance_document", "bill.png", "image/png", pngBytes(t))}}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPut, "/insurance/cover-targets", map[string]any{"cover_kind": "health", "currency": "INR", "target": "700000"}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPut, "/insurance/settings", map[string]any{"remind_premium_due": true, "remind_in_grace": false, "remind_policy_ends": true,
		"version": 0}).Expect(t, http.StatusOK)
	if err := s.WorkerSvcs.Insurance.Reminders(context.Background()); err != nil {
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
	for name, want := range map[string]string{"insurance_policies.json": "Export floater", "insurance_policy_terms.json": "first_due_on",
		"insurance_premium_payments.json": "150000", "insurance_policy_documents.json": doc, "insurance_claims.json": "Export claim",
		"insurance_claim_documents.json": "claim_id", "insurance_cover_targets.json": "70000000", "insurance_settings.json": "remind_in_grace",
		"insurance_reminders.json": "policy_ends_30"} {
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
	for _, tbl := range []string{"insurance_policies", "insurance_policy_terms", "insurance_premium_payments", "insurance_policy_documents",
		"insurance_claims", "insurance_claim_documents", "insurance_cover_targets", "insurance_settings", "insurance_reminders"} {
		if n := workerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, owner.id); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}
