package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// Lend & Borrow (docs/PENDING_FEATURE.md §2, ADR-052).

type lbUser struct {
	c    *apitest.Client
	id   string
	name string
	addr string
}

func lbNew(t *testing.T, s *apitest.Server, name string) lbUser {
	t.Helper()
	addr := s.Register(t, name)
	c, _ := s.Login(t, addr)
	me := c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()
	return lbUser{c: c, id: me["account"].(map[string]any)["id"].(string), name: "Test " + name, addr: addr}
}

func lbFriends(t *testing.T, a, b lbUser) {
	t.Helper()
	fr := a.c.Do(t, http.MethodPost, "/friend-requests", map[string]any{"user_id": b.id}).Expect(t, http.StatusCreated).Data()
	b.c.Do(t, http.MethodPost, "/friend-requests/"+fr["id"].(string)+"/accept", nil).Expect(t, http.StatusOK)
}

func lbKey() string { return "lb-" + uuid.NewString() }

func lbCreate(t *testing.T, u lbUser, body map[string]any) map[string]any {
	t.Helper()
	return u.c.Do(t, http.MethodPost, "/lend-borrow/ious", body, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
}

func lbGet(t *testing.T, u lbUser, id string) map[string]any {
	t.Helper()
	return u.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+id, nil).Expect(t, http.StatusOK).Data()
}

func lbAct(t *testing.T, u lbUser, id, action string, body map[string]any, status int) *apitest.Response {
	t.Helper()
	return u.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/"+action, body).Expect(t, status)
}

func lbMinor(m any) int64 { return int64(m.(map[string]any)["amount_minor"].(float64)) }

func lbVersion(d map[string]any) float64 { return d["version"].(float64) }

func lbDetailCode(r *apitest.Response) string {
	e, _ := r.Body["error"].(map[string]any)
	ds, _ := e["details"].([]any)
	if len(ds) == 0 {
		return ""
	}
	c, _ := ds[0].(map[string]any)["code"].(string)
	return c
}

// lbCheckInvariant asserts remaining = principal + accrued interest −
// confirmed repayments − forgiven, and that every money entry of the
// timeline carries the remaining amount at that point. Steps (confirmed
// repayments and forgiven amounts) apply in date order, then in the order
// they were recorded; each goes to interest first; the principal left
// after a step is the principal minus everything that went to principal so
// far, a step that reached the principal cleared all interest due, interest
// accrued between two steps is never negative, and without interest each
// step lowers the remaining amount by exactly its amount. The timeline
// entry of each step shows that step's remaining amount.
func lbCheckInvariant(t *testing.T, d map[string]any) {
	t.Helper()
	c := d["calculation"].(map[string]any)
	principal := lbMinor(c["principal"])
	want := principal + lbMinor(c["accrued_interest"]) - lbMinor(c["repaid"]) - lbMinor(c["forgiven"])
	if got := lbMinor(c["remaining"]); got != want {
		t.Fatalf("remaining %d, want principal + interest − repaid − forgiven = %d", got, want)
	}
	if d["status"] == "open" && lbMinor(d["remaining"]) != want {
		t.Fatalf("summary remaining %d differs from calculation %d", lbMinor(d["remaining"]), want)
	}
	var repaid, forgiven int64
	for _, r := range d["repayments"].([]any) {
		rp := r.(map[string]any)
		if rp["status"] == "confirmed" {
			repaid += lbMinor(rp["amount"])
			if lbMinor(rp["to_interest"])+lbMinor(rp["to_principal"]) != lbMinor(rp["amount"]) {
				t.Fatalf("allocation does not add up: %v", rp)
			}
		}
	}
	for _, f := range d["forgiven"].([]any) {
		forgiven += lbMinor(f.(map[string]any)["amount"])
	}
	if repaid != lbMinor(c["repaid"]) || forgiven != lbMinor(c["forgiven"]) {
		t.Fatalf("lists disagree with the calculation: repaid %d/%d forgiven %d/%d", repaid, lbMinor(c["repaid"]), forgiven, lbMinor(c["forgiven"]))
	}

	type step struct {
		date                         string
		created                      time.Time
		id                           string
		amount, toInt, toPrin, after int64
	}
	var steps []step
	add := func(m map[string]any, dateKey string) {
		if m["remaining_after"] == nil || m["to_interest"] == nil || m["to_principal"] == nil {
			t.Fatalf("a counted step without its allocation: %v", m)
		}
		at, err := time.Parse(time.RFC3339Nano, m["created_at"].(string))
		if err != nil {
			t.Fatal(err)
		}
		steps = append(steps, step{date: m[dateKey].(string), created: at, id: m["id"].(string), amount: lbMinor(m["amount"]),
			toInt: lbMinor(m["to_interest"]), toPrin: lbMinor(m["to_principal"]), after: lbMinor(m["remaining_after"])})
	}
	for _, r := range d["repayments"].([]any) {
		if rp := r.(map[string]any); rp["status"] == "confirmed" {
			add(rp, "paid_on")
		}
	}
	for _, f := range d["forgiven"].([]any) {
		add(f.(map[string]any), "forgiven_on")
	}
	sort.Slice(steps, func(i, j int) bool {
		a, b := steps[i], steps[j]
		if a.date != b.date {
			return a.date < b.date
		}
		if !a.created.Equal(b.created) {
			return a.created.Before(b.created)
		}
		return a.id < b.id
	})
	noInterest := c["rate_bp"] == nil
	var prinPaid, intPaid int64
	prev, byID := principal, map[string]int64{}
	for _, st := range steps {
		if st.toInt+st.toPrin != st.amount || st.toInt < 0 || st.toPrin < 0 {
			t.Fatalf("step %s: interest %d + principal %d ≠ amount %d", st.id, st.toInt, st.toPrin, st.amount)
		}
		prinPaid += st.toPrin
		intPaid += st.toInt
		left := principal - prinPaid
		switch {
		case st.after < left:
			t.Fatalf("step %s leaves %d, less than the principal still owed %d", st.id, st.after, left)
		case st.toPrin > 0 && st.after != left:
			t.Fatalf("step %s reached the principal but leaves %d, want exactly the principal left %d (interest first)", st.id, st.after, left)
		case st.after-prev+st.amount < 0:
			t.Fatalf("step %s: negative interest between steps (%d → %d after paying %d)", st.id, prev, st.after, st.amount)
		case noInterest && (st.toInt != 0 || st.after != prev-st.amount):
			t.Fatalf("step %s without interest: %d − %d should leave %d, got %d", st.id, prev, st.amount, prev-st.amount, st.after)
		}
		prev, byID[st.id] = st.after, st.after
	}
	if lbMinor(c["principal_paid"]) != prinPaid || lbMinor(c["interest_paid"]) != intPaid || lbMinor(c["principal_remaining"]) != principal-prinPaid {
		t.Fatalf("calculation disagrees with the steps: principal paid %d/%d, interest paid %d/%d", lbMinor(c["principal_paid"]), prinPaid,
			lbMinor(c["interest_paid"]), intPaid)
	}
	if lbMinor(c["remaining"]) != lbMinor(c["principal_remaining"])+lbMinor(c["interest_outstanding"]) {
		t.Fatalf("remaining %d ≠ principal remaining + interest outstanding", lbMinor(c["remaining"]))
	}
	if noInterest && lbMinor(c["remaining"]) != prev {
		t.Fatalf("without interest the remaining amount %d must equal the last step's %d", lbMinor(c["remaining"]), prev)
	}
	for _, e := range d["timeline"].([]any) {
		ev := e.(map[string]any)
		k := ev["kind"]
		if k != "repayment_confirmed" && k != "forgiven" {
			continue
		}
		if ev["remaining_after"] == nil {
			t.Fatalf("money event without remaining_after: %v", ev)
		}
		v, ok := byID[fmt.Sprint(ev["related_id"])]
		if !ok || lbMinor(ev["remaining_after"]) != v {
			t.Fatalf("timeline %s shows %d remaining, the step says %d (found %v)", k, lbMinor(ev["remaining_after"]), v, ok)
		}
	}
}

func lbCashFlow(t *testing.T, u lbUser, from, to string) map[string]int64 {
	t.Helper()
	cf := u.c.Do(t, http.MethodGet, "/analytics/cash-flow?from="+from+"&to="+to, nil).Expect(t, http.StatusOK).Data()
	out := map[string]int64{}
	for _, x := range cf["totals"].([]any) {
		tot := x.(map[string]any)
		cur := tot["currency"].(string)
		out[cur+":income"] = lbMinor(tot["income"])
		out[cur+":expense"] = lbMinor(tot["net_expense"])
	}
	return out
}

func lbBalance(t *testing.T, u lbUser, account string) int64 {
	t.Helper()
	return lbMinor(u.c.Do(t, http.MethodGet, "/accounts/"+account, nil).Expect(t, http.StatusOK).Data()["balance"])
}

func lbNotices(t *testing.T, u lbUser) []string {
	t.Helper()
	var out []string
	for _, n := range u.c.Do(t, http.MethodGet, "/notifications?category=lend_borrow", nil).Expect(t, http.StatusOK).List() {
		m := n.(map[string]any)
		out = append(out, m["title"].(string)+" | "+m["body"].(string))
	}
	return out
}

func lbHasNotice(t *testing.T, u lbUser, title string) {
	t.Helper()
	for _, n := range lbNotices(t, u) {
		if strings.HasPrefix(n, title+" |") {
			return
		}
	}
	t.Fatalf("%s has no notification %q: %v", u.name, title, lbNotices(t, u))
}

// A shared loan from first record to settlement: confirmations, proposals,
// repayments (reported and confirmed, interest first), reminders and mute,
// forgiveness, idempotency and versions, safe notifications, private
// notes, account links that change balances but never income or spending
// (live and in the rollups), net worth and 404 for everyone else.
func TestLendBorrowSharedLoanLifecycle(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := lbNew(t, s, "lbLender"), lbNew(t, s, "lbBorrower"), lbNew(t, s, "lbStranger")
	lbFriends(t, a, b)
	today := time.Now().In(time.FixedZone("IST", 5*3600+1800))
	start := today.AddDate(0, 0, -100).Format(day)
	from, to := today.AddDate(0, 0, -95).Format(day), today.Format(day)
	aBank := createAccount(t, a.c, map[string]any{"name": "A Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000", "opening_date": start})["id"].(string)
	bBank := createAccount(t, b.c, map[string]any{"name": "B Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000", "opening_date": start})["id"].(string)
	createTx(t, a.c, map[string]any{"account_id": aBank, "type": "expense", "amount": "250", "local_date": today.AddDate(0, 0, -20).Format(day), "description": "Groceries"})
	createTx(t, b.c, map[string]any{"account_id": bBank, "type": "income", "amount": "900", "local_date": today.AddDate(0, 0, -20).Format(day), "description": "Pay"})
	baseA, baseB := lbCashFlow(t, a, from, to), lbCashFlow(t, b, from, to)

	// A lends ₹10,000 from the bank, sent for B's confirmation.
	key := lbKey()
	body := map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "10000", "currency": "INR",
		"given_on": today.AddDate(0, 0, -10).Format(day), "promise_date": today.AddDate(0, 0, 30).Format(day),
		"shared_terms": "Back by Diwali", "note": "secret lender note", "account_id": aBank}
	r := a.c.Do(t, http.MethodPost, "/lend-borrow/ious", body, "Idempotency-Key", key).Expect(t, http.StatusCreated)
	d := r.Data()
	id := d["id"].(string)
	if d["status"] != "pending_confirmation" || d["visibility"] != "shared" || d["my_role"] != "lender" || d["my_note"] != "secret lender note" {
		t.Fatalf("created: %v", d)
	}
	again := a.c.Do(t, http.MethodPost, "/lend-borrow/ious", body, "Idempotency-Key", key).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != id {
		t.Fatal("a retry with the same key must replay the first IOU")
	}
	if n := workerCount(t, s, `select count(*) from ious where owner_user_id = $1`, a.id); n != 1 {
		t.Fatalf("retry duplicated the IOU: %d", n)
	}
	if got := lbBalance(t, a, aBank); got != 5000000-25000-1000000 {
		t.Fatalf("lending transfer must lower A's balance, got %d", got)
	}
	if got := lbCashFlow(t, a, from, to); got["INR:income"] != baseA["INR:income"] || got["INR:expense"] != baseA["INR:expense"] {
		t.Fatalf("lending changed A's income or spending: %v vs %v", got, baseA)
	}
	txs := a.c.Do(t, http.MethodGet, "/transactions?account_id="+aBank, nil).Expect(t, http.StatusOK).List()
	var lendTx map[string]any
	for _, x := range txs {
		if x.(map[string]any)["type"] == "lending_transfer" {
			lendTx = x.(map[string]any)
		}
	}
	if lendTx == nil || lendTx["direction"] != "outflow" || lendTx["category"] != nil {
		t.Fatalf("no uncategorized outflow lending_transfer: %v", txs)
	}

	// Strangers see nothing (404 everywhere, empty lists).
	c.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+id, nil).Expect(t, http.StatusNotFound)
	lbAct(t, c, id, "confirm", map[string]any{"version": lbVersion(d)}, http.StatusNotFound)
	c.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "1"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusNotFound)
	c.c.Do(t, http.MethodPut, "/lend-borrow/ious/"+id+"/note", map[string]any{"body": "x"}).Expect(t, http.StatusNotFound)
	if l := c.c.Do(t, http.MethodGet, "/lend-borrow/ious?tab=all", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("stranger lists %d IOUs", len(l))
	}

	// B is notified with safe text and sees the shared terms, never A's note.
	s.RunJobs(t)
	lbHasNotice(t, b, a.name+" recorded a loan with you.")
	br := b.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+id, nil).Expect(t, http.StatusOK)
	if strings.Contains(string(br.Raw), "secret lender note") {
		t.Fatal("the lender's private note leaked to the borrower")
	}
	bd := br.Data()
	if bd["my_role"] != "borrower" || bd["shared_terms"] != "Back by Diwali" || bd["my_note"] != nil || bd["actions"].(map[string]any)["confirm"] != true ||
		bd["person"].(map[string]any)["name"] != a.name || bd["person"].(map[string]any)["party_kind"] != "named" || bd["my_transaction_id"] != nil {
		t.Fatalf("borrower view: %v", bd)
	}
	b.c.Do(t, http.MethodPut, "/lend-borrow/ious/"+id+"/note", map[string]any{"body": "borrower private"}).Expect(t, http.StatusOK)
	if strings.Contains(string(a.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+id, nil).Raw), "borrower private") {
		t.Fatal("the borrower's private note leaked to the lender")
	}
	lbAct(t, a, id, "confirm", map[string]any{"version": lbVersion(bd)}, http.StatusForbidden) // the creator cannot confirm
	lbAct(t, b, id, "confirm", map[string]any{"version": lbVersion(bd) - 1}, http.StatusConflict)

	// B confirms and records the money received: balance up, never income.
	d = lbAct(t, b, id, "confirm", map[string]any{"version": lbVersion(bd), "account_id": bBank}, http.StatusOK).Data()
	if d["status"] != "open" || d["my_transaction_id"] == nil {
		t.Fatalf("confirmed: %v", d)
	}
	if got := lbBalance(t, b, bBank); got != 100000+90000+1000000 {
		t.Fatalf("borrowing transfer must raise B's balance, got %d", got)
	}
	if got := lbCashFlow(t, b, from, to); got["INR:income"] != baseB["INR:income"] || got["INR:expense"] != baseB["INR:expense"] {
		t.Fatalf("borrowing changed B's income or spending: %v vs %v", got, baseB)
	}
	lbCheckInvariant(t, d)

	// Confirmed terms change only with the other person's acceptance.
	ad := lbGet(t, a, id)
	r = a.c.Do(t, http.MethodPatch, "/lend-borrow/ious/"+id, map[string]any{"version": lbVersion(ad), "amount": "12000"}).Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "terms_need_acceptance" {
		t.Fatalf("code %s", lbDetailCode(r))
	}
	b.c.Do(t, http.MethodPatch, "/lend-borrow/ious/"+id, map[string]any{"version": lbVersion(ad), "amount": "1"}).Expect(t, http.StatusForbidden)
	ad = lbAct(t, a, id, "proposals", map[string]any{"version": lbVersion(ad), "amount": "12000", "interest_rate_bp": 1200, "message": "Add interest?"},
		http.StatusOK).Data()
	if lbMinor(ad["principal"]) != 1000000 || ad["interest_rate_bp"] != nil {
		t.Fatalf("a proposal must not change the loan: %v", ad)
	}
	r = lbAct(t, a, id, "proposals", map[string]any{"version": lbVersion(ad), "amount": "13000"}, http.StatusConflict)
	if lbDetailCode(r) != "proposal_pending" {
		t.Fatalf("second proposal: %s", lbDetailCode(r))
	}
	prop := ad["proposals"].([]any)[0].(map[string]any)
	pid := prop["id"].(string)
	lbAct(t, a, id, "proposals/"+pid+"/accept", map[string]any{"version": lbVersion(ad)}, http.StatusForbidden) // the proposer cannot accept
	bd = lbAct(t, b, id, "proposals/"+pid+"/reject", map[string]any{"version": lbVersion(ad)}, http.StatusOK).Data()
	if lbMinor(bd["principal"]) != 1000000 || bd["interest_rate_bp"] != nil {
		t.Fatalf("a rejected proposal changed the loan: %v", bd)
	}
	bd = lbAct(t, b, id, "proposals", map[string]any{"version": lbVersion(bd), "promise_date": today.AddDate(0, 0, 40).Format(day)}, http.StatusOK).Data()
	pid = bd["proposals"].([]any)[0].(map[string]any)["id"].(string)
	ad = lbAct(t, a, id, "proposals/"+pid+"/accept", map[string]any{"version": lbVersion(bd)}, http.StatusOK).Data()
	if ad["promise_date"] != today.AddDate(0, 0, 40).Format(day) {
		t.Fatalf("accepted proposal not applied: %v", ad["promise_date"])
	}
	s.RunJobs(t)
	lbHasNotice(t, a, "A loan you share was updated.")

	// B reports ₹3,000 (not counted until A confirms), A confirms it.
	bd = b.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "3000", "method_label": "UPI", "account_id": bBank},
		"Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	rep := bd["repayments"].([]any)[0].(map[string]any)
	if rep["status"] != "reported" || lbMinor(bd["remaining"]) != 1000000 {
		t.Fatalf("reported repayment must not count yet: %v / %v", rep, bd["remaining"])
	}
	s.RunJobs(t)
	lbHasNotice(t, a, "A repayment is waiting for your confirmation.")
	b.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments/"+rep["id"].(string)+"/confirm", map[string]any{"version": rep["version"]}).
		Expect(t, http.StatusForbidden)
	ad = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments/"+rep["id"].(string)+"/confirm",
		map[string]any{"version": rep["version"], "account_id": aBank}).Expect(t, http.StatusOK).Data()
	if lbMinor(ad["remaining"]) != 700000 {
		t.Fatalf("remaining after ₹3,000: %d", lbMinor(ad["remaining"]))
	}
	lbCheckInvariant(t, ad)

	// A records ₹2,000: confirmed at once; idempotent.
	k2 := lbKey()
	ad = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "2000"}, "Idempotency-Key", k2).Expect(t, http.StatusCreated).Data()
	rr := a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "2000"}, "Idempotency-Key", k2).Expect(t, http.StatusCreated)
	if rr.Headers.Get("Idempotent-Replayed") != "true" || lbMinor(ad["remaining"]) != 500000 {
		t.Fatalf("lender repayment: replayed=%q remaining=%d", rr.Headers.Get("Idempotent-Replayed"), lbMinor(ad["remaining"]))
	}
	if n := workerCount(t, s, `select count(*) from iou_repayments where iou_id = $1`, id); n != 2 {
		t.Fatalf("repayments: %d", n)
	}
	r = b.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "5000.01"}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "repayment_exceeds_remaining" {
		t.Fatalf("over-repayment: %s", lbDetailCode(r))
	}
	s.RunJobs(t)
	lbHasNotice(t, b, "A loan you share was updated.")

	// Reminders: one per 7 days, stop when muted (the lender is told it is muted, not why).
	ad = lbAct(t, a, id, "reminders", nil, http.StatusOK).Data()
	if ad["actions"].(map[string]any)["send_reminder"] != false || ad["next_reminder_at"] == nil {
		t.Fatalf("after a reminder: %v", ad["actions"])
	}
	r = lbAct(t, a, id, "reminders", nil, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "reminder_too_soon" {
		t.Fatalf("second reminder: %s", lbDetailCode(r))
	}
	lbAct(t, b, id, "reminders", nil, http.StatusForbidden)
	s.RunJobs(t)
	lbHasNotice(t, b, a.name+" sent a reminder about a loan you share.")
	s.Env.ExecWorker(t, `with old as (delete from iou_reminders where iou_id = $1 returning *)
		insert into iou_reminders (iou_id, sender_id, recipient_id, delivered, sent_at) select iou_id, sender_id, recipient_id, delivered, sent_at - interval '8 days' from old`, id)
	b.c.Do(t, http.MethodPut, "/lend-borrow/ious/"+id+"/reminder-mute", map[string]any{"muted": true}).Expect(t, http.StatusOK)
	a.c.Do(t, http.MethodPut, "/lend-borrow/ious/"+id+"/reminder-mute", map[string]any{"muted": true}).Expect(t, http.StatusForbidden)
	ad = lbGet(t, a, id)
	if ad["reminders_muted"] != true || ad["actions"].(map[string]any)["send_reminder"] != false {
		t.Fatalf("lender must see reminders muted: %v", ad["reminders_muted"])
	}
	r = lbAct(t, a, id, "reminders", nil, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "reminders_muted" {
		t.Fatalf("muted reminder: %s", lbDetailCode(r))
	}
	before := len(lbNotices(t, b))
	s.RunJobs(t)
	if len(lbNotices(t, b)) != before {
		t.Fatal("a muted reminder reached the borrower")
	}
	b.c.Do(t, http.MethodPut, "/lend-borrow/ious/"+id+"/reminder-mute", map[string]any{"muted": false}).Expect(t, http.StatusOK)
	lbAct(t, a, id, "reminders", nil, http.StatusOK)
	if n := workerCount(t, s, `select count(*) from iou_reminders where iou_id = $1`, id); n != 2 {
		t.Fatalf("reminder log: %d", n)
	}

	// Forgive part: recorded as a gift given; the borrower cannot forgive.
	ad = lbGet(t, a, id)
	lbAct(t, b, id, "forgive", map[string]any{"version": lbVersion(ad), "amount": "100"}, http.StatusForbidden)
	ad = lbAct(t, a, id, "forgive", map[string]any{"version": lbVersion(ad), "amount": "1000"}, http.StatusOK).Data()
	f := ad["forgiven"].([]any)[0].(map[string]any)
	if lbMinor(ad["remaining"]) != 400000 || f["counts_as_gift_given"] != true || f["whole"] != false {
		t.Fatalf("partial forgiveness: %v %v", ad["remaining"], f)
	}
	lbCheckInvariant(t, ad)
	s.RunJobs(t)
	lbHasNotice(t, b, a.name+" updated a loan you share.")

	// Net worth: owed to A is an asset, B's debt a liability (recorded, not guaranteed).
	acc := a.c.Do(t, http.MethodGet, "/analytics/accounts", nil).Expect(t, http.StatusOK).Data()
	rec := acc["recorded"].([]any)
	if len(rec) != 1 || lbMinor(rec[0].(map[string]any)["owed_to_me"]) != 400000 || acc["recorded_label_code"] != "recorded_not_guaranteed" {
		t.Fatalf("A recorded positions: %v", acc)
	}
	bacc := b.c.Do(t, http.MethodGet, "/analytics/accounts", nil).Expect(t, http.StatusOK).Data()["recorded"].([]any)[0].(map[string]any)
	if lbMinor(bacc["i_owe"]) != 400000 || lbMinor(bacc["owed_to_me"]) != 0 {
		t.Fatalf("B recorded positions: %v", bacc)
	}
	sum := a.c.Do(t, http.MethodGet, "/lend-borrow/summary", nil).Expect(t, http.StatusOK).Data()
	if lbMinor(sum["totals"].([]any)[0].(map[string]any)["owed_to_me"]) != 400000 || sum["next_promise"] == nil {
		t.Fatalf("summary: %v", sum)
	}

	// The rest settles it: both see settled; B is told.
	ad = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "4000"}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusCreated).Data()
	if ad["status"] != "settled" || ad["closed_on"] != today.Format(day) || lbMinor(ad["calculation"].(map[string]any)["remaining"]) != 0 {
		t.Fatalf("settled: %v %v", ad["status"], ad["closed_on"])
	}
	lbCheckInvariant(t, ad)
	if lbGet(t, b, id)["status"] != "settled" {
		t.Fatal("the borrower does not see it settled")
	}
	s.RunJobs(t)
	lbHasNotice(t, b, "A loan you share is settled.")
	c.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "1"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusNotFound)
	r = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "1"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusConflict)
	if lbDetailCode(r) != "iou_not_open" {
		t.Fatalf("repayment on a settled loan: %s", lbDetailCode(r))
	}

	// Balances moved exactly; income and spending never did, live or in the rollups.
	if got := lbBalance(t, a, aBank); got != 5000000-25000-1000000+300000 {
		t.Fatalf("A balance %d", got)
	}
	if got := lbBalance(t, b, bBank); got != 100000+90000+1000000-300000 {
		t.Fatalf("B balance %d", got)
	}
	for _, p := range []struct {
		u    lbUser
		base map[string]int64
	}{{a, baseA}, {b, baseB}} {
		if got := lbCashFlow(t, p.u, from, to); got["INR:income"] != p.base["INR:income"] || got["INR:expense"] != p.base["INR:expense"] {
			t.Fatalf("%s income or spending changed: %v vs %v", p.u.name, got, p.base)
		}
		dash := p.u.c.Do(t, http.MethodGet, "/analytics/expenses?from="+from+"&to="+to, nil).Expect(t, http.StatusOK)
		if strings.Contains(string(dash.Raw), "lending_transfer") {
			t.Fatalf("%s spending lists a lending transfer", p.u.name)
		}
	}
	s.RunJobs(t)
	for _, u := range []lbUser{a, b} {
		if err := s.WorkerSvcs.Analytics.RollupUser(context.Background(), uuid.MustParse(u.id)); err != nil {
			t.Fatal(err)
		}
		r10RollupMatchesLive(t, s, u.c, u.id, []string{"/analytics/cash-flow?from=" + from + "&to=" + to})
	}

	// The timeline shows the remaining amount at every money step.
	tl := lbGet(t, b, id)["timeline"].([]any)
	var kinds []string
	var last int64 = -1
	for _, e := range tl {
		ev := e.(map[string]any)
		kinds = append(kinds, ev["kind"].(string))
		if ev["remaining_after"] != nil {
			v := lbMinor(ev["remaining_after"])
			if last >= 0 && v > last {
				t.Fatalf("remaining went up in the timeline: %v", tl)
			}
			last = v
		}
	}
	for _, k := range []string{"created", "sent", "confirmed", "change_proposed", "change_rejected", "change_accepted", "repayment_reported",
		"repayment_confirmed", "reminder_sent", "reminders_muted", "reminders_unmuted", "forgiven", "settled"} {
		if !strings.Contains(","+strings.Join(kinds, ",")+",", ","+k+",") {
			t.Errorf("timeline misses %s: %v", k, kinds)
		}
	}
	if last != 0 {
		t.Fatalf("timeline ends at %d", last)
	}
}

// Optional simple interest: actual/365 on the remaining principal, rounded
// half away from zero with the difference shown, interest first, never
// compounded; a repayment in another currency keeps its amount and rate.
func TestLendBorrowInterestAndForeignRepayment(t *testing.T) {
	s := apitest.New(t, nil)
	a := lbNew(t, s, "lbInterest")
	given := time.Now().In(time.FixedZone("IST", 5*3600+1800)).AddDate(0, 0, -45)
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_name": "Rohan", "amount": "10000", "currency": "INR",
		"given_on": given.Format(day), "interest_rate_bp": 1200})
	id := d["id"].(string)
	if d["status"] != "open" || d["visibility"] != "private" {
		t.Fatalf("a typed name makes a private, open record: %v", d)
	}
	c := d["calculation"].(map[string]any)
	if c["accrued_interest_exact_minor"] != "14794.520548" || lbMinor(c["accrued_interest"]) != 14795 || c["rounding_difference_minor"] != "-0.479452" ||
		c["day_count"] != "actual_365" || c["compounding"] != false || lbMinor(c["remaining"]) != 1014795 {
		t.Fatalf("₹10,000 × 12 %% × 45/365: %v", c)
	}
	seg := c["segments"].([]any)[0].(map[string]any)
	if seg["days"].(float64) != 45 || seg["rate_bp"].(float64) != 1200 {
		t.Fatalf("segment: %v", seg)
	}
	lbCheckInvariant(t, d)
	// ₹100 repays interest only; ₹200 more pays the rest of the interest first.
	d = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "100"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	rp := d["repayments"].([]any)[0].(map[string]any)
	if rp["status"] != "confirmed" || lbMinor(rp["to_interest"]) != 10000 || lbMinor(rp["to_principal"]) != 0 || lbMinor(rp["remaining_after"]) != 1004795 {
		t.Fatalf("interest first: %v", rp)
	}
	lbCheckInvariant(t, d)
	d = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "200"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	rp = d["repayments"].([]any)[0].(map[string]any)
	if lbMinor(rp["to_interest"]) != 4795 || lbMinor(rp["to_principal"]) != 15205 || lbMinor(d["calculation"].(map[string]any)["principal_remaining"]) != 984795 ||
		lbMinor(rp["remaining_after"]) != 984795 {
		t.Fatalf("second repayment: %v", rp)
	}
	lbCheckInvariant(t, d)
	// Paid in dollars: the amount counted is in rupees, the original and rate are kept.
	d = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "830", "original_amount": "10",
		"original_currency": "USD"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	rp = d["repayments"].([]any)[0].(map[string]any)
	if rp["fx_rate"] != "83" || rp["fx_rate_source"] != "manual" || lbMinor(rp["original_amount"]) != 1000 || lbMinor(rp["amount"]) != 83000 {
		t.Fatalf("foreign repayment: %v", rp)
	}
	r := a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "5", "original_amount": "5", "original_currency": "INR"},
		"Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("same-currency original: %s", r.ErrorCode())
	}
	// Forgive everything that remains: closed as forgiven.
	d = lbAct(t, a, id, "forgive", map[string]any{"version": lbVersion(d)}, http.StatusOK).Data()
	if d["status"] != "forgiven" || lbMinor(d["calculation"].(map[string]any)["remaining"]) != 0 || d["forgiven"].([]any)[0].(map[string]any)["whole"] != true {
		t.Fatalf("forgive all: %v", d["status"])
	}
	lbCheckInvariant(t, d)
}

// Drafts, keeping private, suggestions accepted by the creator, declines,
// blocks (read-only history, no new shared records, no reminders), friends
// only, voided links and the fair-use cap.
func TestLendBorrowDraftsDeclinesBlocksAndLinks(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, n := lbNew(t, s, "lbDraftA"), lbNew(t, s, "lbDraftB"), lbNew(t, s, "lbNotFriend")
	lbFriends(t, a, b)
	r := a.c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_user_id": n.id, "amount": "5", "currency": "INR"},
		"Idempotency-Key", lbKey()).Expect(t, http.StatusNotFound)
	if r.ErrorCode() != "NOT_FOUND" {
		t.Fatalf("non-friend: %s", r.ErrorCode())
	}
	// A draft is private until sent.
	d := lbCreate(t, a, map[string]any{"direction": "borrowed", "counterpart_user_id": b.id, "amount": "500", "currency": "INR", "send": false})
	id := d["id"].(string)
	if d["status"] != "draft" || d["my_role"] != "borrower" {
		t.Fatalf("draft: %v", d)
	}
	b.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+id, nil).Expect(t, http.StatusNotFound)
	d = a.c.Do(t, http.MethodPatch, "/lend-borrow/ious/"+id, map[string]any{"version": lbVersion(d), "amount": "600"}).Expect(t, http.StatusOK).Data()
	lbAct(t, a, id, "send", map[string]any{"version": lbVersion(d)}, http.StatusOK)
	bd := lbGet(t, b, id)
	if bd["my_role"] != "lender" || lbMinor(bd["principal"]) != 60000 || bd["status"] != "pending_confirmation" {
		t.Fatalf("B's view of the sent draft: %v", bd)
	}
	// B (the lender here) suggests a different amount; A accepts and it opens.
	r = lbAct(t, a, id, "proposals", map[string]any{"version": lbVersion(bd), "amount": "700"}, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "edit_pending_directly" {
		t.Fatalf("creator proposing while pending: %s", lbDetailCode(r))
	}
	bd = lbAct(t, b, id, "proposals", map[string]any{"version": lbVersion(bd), "amount": "650"}, http.StatusOK).Data()
	pid := bd["proposals"].([]any)[0].(map[string]any)["id"].(string)
	d = lbAct(t, a, id, "proposals/"+pid+"/accept", map[string]any{"version": lbVersion(bd)}, http.StatusOK).Data()
	if d["status"] != "open" || lbMinor(d["principal"]) != 65000 {
		t.Fatalf("accepted suggestion must open the loan: %v %v", d["status"], d["principal"])
	}
	// Keep private: the friend never sees it.
	p := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "50", "currency": "INR", "send": false})
	p = lbAct(t, a, p["id"].(string), "keep-private", map[string]any{"version": lbVersion(p)}, http.StatusOK).Data()
	if p["visibility"] != "private" || p["status"] != "open" {
		t.Fatalf("kept private: %v", p)
	}
	b.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+p["id"].(string), nil).Expect(t, http.StatusNotFound)
	// Decline with a reason.
	x := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "70", "currency": "INR"})
	x = lbAct(t, b, x["id"].(string), "decline", map[string]any{"version": lbVersion(x), "reason": "Not me"}, http.StatusOK).Data()
	if xa := lbGet(t, a, x["id"].(string)); xa["status"] != "declined" || xa["decline_reason"] != "Not me" || lbMinor(xa["remaining"]) != 0 {
		t.Fatalf("declined: %v", xa)
	}

	// A voided linked transaction leaves the IOU with a warning.
	bank := createAccount(t, a.c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	d = lbAct(t, a, id, "link-account", map[string]any{"account_id": bank}, http.StatusOK).Data()
	if d["my_transaction_id"] == nil {
		t.Fatal("no linked transaction")
	}
	lbAct(t, a, id, "link-account", map[string]any{"account_id": bank}, http.StatusConflict)
	a.c.Do(t, http.MethodDelete, "/transactions/"+d["my_transaction_id"].(string), nil).Expect(t, http.StatusOK)
	d = lbGet(t, a, id)
	if d["status"] != "open" || !strings.Contains(fmt.Sprint(d["warnings"]), "linked_transaction_voided") || d["actions"].(map[string]any)["link_account"] != true {
		t.Fatalf("voided link: %v %v", d["warnings"], d["actions"])
	}

	// Blocks: shared history stays readable, nothing changes, no reminders, no new shared records.
	b.c.Do(t, http.MethodPost, "/users/"+a.id+"/block", nil).Expect(t, http.StatusOK)
	for _, u := range []lbUser{a, b} {
		v := lbGet(t, u, id)
		if v["read_only"] != true || v["actions"].(map[string]any)["record_repayment"] != false {
			t.Fatalf("%s: blocked history must be read-only: %v", u.name, v["actions"])
		}
	}
	r = b.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "1"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "iou_read_only" {
		t.Fatalf("repayment across a block: %s", lbDetailCode(r))
	}
	if r = lbAct(t, b, id, "reminders", nil, http.StatusUnprocessableEntity); lbDetailCode(r) != "iou_read_only" {
		t.Fatalf("reminder across a block: %s", lbDetailCode(r))
	}
	a.c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "5", "currency": "INR"},
		"Idempotency-Key", lbKey()).Expect(t, http.StatusNotFound)
	b.c.Do(t, http.MethodDelete, "/users/"+a.id+"/block", nil).Expect(t, http.StatusOK)

	// Fair use: 500 open IOUs.
	s.Env.ExecWorker(t, `insert into ious (owner_user_id, counterpart_name, direction, visibility, status, currency, principal_minor, given_on, timezone)
		select $1, 'Filler', 'lent', 'private', 'open', 'INR', 100, current_date, 'Asia/Kolkata' from generate_series(1, 500)`, n.id)
	r = n.c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_name": "One more", "amount": "5", "currency": "INR"},
		"Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "record_limit_reached" {
		t.Fatalf("cap: %s", lbDetailCode(r))
	}
	lim := n.c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()
	if lim["max_open_ious"].(float64) != 500 || lim["max_open_item_loans"].(float64) != 500 {
		t.Fatalf("limits: %v", lim)
	}
}

// Things: shared with a friend who confirms having it; returned (lender
// confirms), lost with compensation, given away; photos refuse location
// data and are readable by both people only.
func TestLendBorrowItemLoans(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := lbNew(t, s, "lbItemA"), lbNew(t, s, "lbItemB"), lbNew(t, s, "lbItemC")
	lbFriends(t, a, b)
	gps := gpsJPEG(t)
	expectDetail(t, putContent(t, a.c, intentFor(t, a.c, "item_loan_photo", "drill.jpg", gps), gps), http.StatusUnprocessableEntity, "location_metadata")
	photo := uploadFile(t, a.c, "item_loan_photo", "drill.png", "image/png", mediaPNG(t, 3, 3))
	due := time.Now().AddDate(0, 0, 14).Format(day)
	item := a.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "lent", "counterpart_user_id": b.id, "item_name": "Bosch drill",
		"photo_file_id": photo, "condition": "good", "condition_note": "Box included", "due_back_on": due, "note": "item secret"},
		"Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	iid := item["id"].(string)
	if item["acknowledgement"] != "pending" || item["status"] != "lent" {
		t.Fatalf("item: %v", item)
	}
	if accessStatus(t, b.c, photo) != http.StatusOK || accessStatus(t, c.c, photo) != http.StatusNotFound {
		t.Fatal("the photo must be readable by both people only")
	}
	c.c.Do(t, http.MethodGet, "/lend-borrow/items/"+iid, nil).Expect(t, http.StatusNotFound)
	s.RunJobs(t)
	for _, nt := range lbNotices(t, b) {
		if strings.Contains(nt, "Bosch") || strings.Contains(nt, "drill") {
			t.Fatalf("a notification names the item: %s", nt)
		}
	}
	lbHasNotice(t, b, a.name+" recorded a loan with you.")
	bi := b.c.Do(t, http.MethodGet, "/lend-borrow/items/"+iid, nil).Expect(t, http.StatusOK)
	if strings.Contains(string(bi.Raw), "item secret") || bi.Data()["my_role"] != "borrower" {
		t.Fatalf("borrower view: %s", bi.Raw)
	}
	b.c.Do(t, http.MethodPost, "/lend-borrow/items/"+iid+"/return", map[string]any{"version": item["version"], "condition": "good"}).Expect(t, http.StatusForbidden)
	bv := b.c.Do(t, http.MethodPost, "/lend-borrow/items/"+iid+"/acknowledge", map[string]any{"version": item["version"], "accept": true}).Expect(t, http.StatusOK).Data()
	if bv["acknowledgement"] != "confirmed" {
		t.Fatalf("acknowledged: %v", bv)
	}
	a.c.Do(t, http.MethodPost, "/lend-borrow/items/"+iid+"/return", map[string]any{"version": item["version"], "condition": "good"}).Expect(t, http.StatusConflict)
	ret := a.c.Do(t, http.MethodPost, "/lend-borrow/items/"+iid+"/return", map[string]any{"version": bv["version"], "condition": "fair",
		"condition_note": "Scratched"}).Expect(t, http.StatusOK).Data()
	if ret["status"] != "returned" || ret["condition_returned"] != "fair" {
		t.Fatalf("returned: %v", ret)
	}
	s.RunJobs(t)
	lbHasNotice(t, b, "A loan you share was updated.")

	// Lost: compensation becomes a shared IOU the borrower confirms.
	item2 := a.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "lent", "counterpart_user_id": b.id, "item_name": "Tent",
		"condition": "worn"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	closed := a.c.Do(t, http.MethodPost, "/lend-borrow/items/"+item2["id"].(string)+"/close", map[string]any{"version": item2["version"], "outcome": "lost",
		"note": "Lost on the trek", "compensation_amount": "1500", "compensation_currency": "INR"}).Expect(t, http.StatusOK).Data()
	if closed["status"] != "closed_with_note" || closed["compensation_iou_id"] == nil {
		t.Fatalf("closed: %v", closed)
	}
	comp := lbGet(t, b, closed["compensation_iou_id"].(string))
	if comp["origin"] != "item_compensation" || comp["status"] != "pending_confirmation" || comp["my_role"] != "borrower" || lbMinor(comp["principal"]) != 150000 {
		t.Fatalf("compensation IOU: %v", comp)
	}
	// Given away; a private item with someone off Montra.
	item3 := a.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "borrowed", "counterpart_name": "Amit", "item_name": "Ladder",
		"condition": "good"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	if item3["visibility"] != "private" || item3["acknowledgement"] != "not_needed" {
		t.Fatalf("private item: %v", item3)
	}
	given := a.c.Do(t, http.MethodPost, "/lend-borrow/items/"+item3["id"].(string)+"/give-away", map[string]any{"version": item3["version"]}).Expect(t, http.StatusOK).Data()
	if given["status"] != "given_away" {
		t.Fatalf("given away: %v", given)
	}
	if l := a.c.Do(t, http.MethodGet, "/lend-borrow/items?tab=closed", nil).Expect(t, http.StatusOK).List(); len(l) != 3 {
		t.Fatalf("closed items: %d", len(l))
	}
	// Person view: money and things with B.
	pv := a.c.Do(t, http.MethodGet, "/lend-borrow/person?user_id="+b.id, nil).Expect(t, http.StatusOK).Data()
	if len(pv["items"].([]any)) != 2 || len(pv["ious"].([]any)) != 1 || pv["person"].(map[string]any)["name"] != b.name ||
		pv["person"].(map[string]any)["party_kind"] != "named" {
		t.Fatalf("person view: %v", pv)
	}
	c.c.Do(t, http.MethodGet, "/lend-borrow/person?user_id="+b.id, nil).Expect(t, http.StatusNotFound)
}

// Moving a pair's group balance: nothing changes until the other person
// accepts; then a confirmed settlement marked converted_to_iou balances the
// pair exactly and the debt continues as a shared IOU.
func TestLendBorrowGroupBalanceConversion(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbGroupA"), lbNew(t, s, "lbGroupB")
	g := uuid.New()
	s.Env.ExecWorker(t, `insert into groups (id, created_by, name, group_type, base_currency, timezone) values ($1,$2,'Flat','roommates','INR','Asia/Kolkata')`, g, a.id)
	s.Env.ExecWorker(t, `insert into group_members (group_id, user_id, role) values ($1,$2,'owner'),($1,$3,'member')`, g, a.id, b.id)
	exp := uuid.New()
	s.Env.ExecWorker(t, `insert into group_expenses (id, group_id, created_by, description, amount_minor, currency, expense_date, split_method, split_input)
		values ($1,$2,$3,'Rent',300000,'INR',current_date,'equal','{}')`, exp, g, a.id)
	s.Env.ExecWorker(t, `insert into group_expense_payers (expense_id, group_id, user_id, amount_minor) values ($1,$2,$3,300000)`, exp, g, a.id)
	s.Env.ExecWorker(t, `insert into group_expense_shares (expense_id, group_id, user_id, share_minor, position) values ($1,$2,$3,150000,1),($1,$2,$4,150000,2)`,
		exp, g, a.id, b.id)
	net := func(u lbUser) int64 {
		return lbMinor(u.c.Do(t, http.MethodGet, "/groups/"+g.String()+"/balances", nil).Expect(t, http.StatusOK).Data()["my_net"])
	}
	if net(a) != 150000 || net(b) != -150000 {
		t.Fatalf("setup nets: %d %d", net(a), net(b))
	}
	r := b.c.Do(t, http.MethodPost, "/lend-borrow/group-conversions", map[string]any{"group_id": g, "other_user_id": a.id, "amount": "2000"},
		"Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "amount_exceeds_group_balance" {
		t.Fatalf("too much: %s", lbDetailCode(r))
	}
	d := b.c.Do(t, http.MethodPost, "/lend-borrow/group-conversions", map[string]any{"group_id": g, "other_user_id": a.id}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusCreated).Data()
	id := d["id"].(string)
	if d["status"] != "pending_confirmation" || d["my_role"] != "borrower" || lbMinor(d["principal"]) != 150000 || d["origin"] != "group_conversion" {
		t.Fatalf("conversion request: %v", d)
	}
	r = b.c.Do(t, http.MethodPost, "/lend-borrow/group-conversions", map[string]any{"group_id": g, "other_user_id": a.id}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusConflict)
	if lbDetailCode(r) != "conversion_pending" {
		t.Fatalf("duplicate request: %s", lbDetailCode(r))
	}
	if net(a) != 150000 || net(b) != -150000 {
		t.Fatal("group balances changed before the other person accepted")
	}
	ad := lbGet(t, a, id)
	if ad["pending_conversion"] == nil {
		t.Fatalf("pending conversion not described: %v", ad)
	}
	ad = lbAct(t, a, id, "confirm", map[string]any{"version": lbVersion(ad)}, http.StatusOK).Data()
	if ad["status"] != "open" || ad["group_settlement_id"] == nil || ad["my_role"] != "lender" || lbMinor(ad["remaining"]) != 150000 {
		t.Fatalf("converted: %v", ad)
	}
	if net(a) != 0 || net(b) != 0 {
		t.Fatalf("group balances after conversion: %d %d", net(a), net(b))
	}
	st := a.c.Do(t, http.MethodGet, "/groups/"+g.String()+"/settlements/"+ad["group_settlement_id"].(string), nil).Expect(t, http.StatusOK).Data()
	if st["status"] != "confirmed" || st["converted_to_iou"] != true || st["iou_id"] != id || lbMinor(st["amount"]) != 150000 || st["payer_user_id"] != b.id {
		t.Fatalf("settlement: %v", st)
	}
	r = a.c.Do(t, http.MethodPost, "/groups/"+g.String()+"/settlements/"+st["id"].(string)+"/void", map[string]any{"version": st["version"], "reason": "x"}).
		Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "settlement_converted_to_iou" {
		t.Fatalf("voiding a converted settlement: %s", lbDetailCode(r))
	}
	r = b.c.Do(t, http.MethodPost, "/lend-borrow/group-conversions", map[string]any{"group_id": g, "other_user_id": a.id}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "no_balance_to_move" {
		t.Fatalf("nothing left: %s", lbDetailCode(r))
	}
}

// Calendar kinds, the search section, the dashboard widget and the
// self-reminders before and on the promise date.
func TestLendBorrowCalendarSearchWidgetAndReminders(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbCalA"), lbNew(t, s, "lbCalB")
	lbFriends(t, a, b)
	ist := time.Now().In(time.FixedZone("IST", 5*3600+1800))
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "100", "currency": "INR",
		"promise_date": ist.AddDate(0, 0, 3).Format(day)})
	id := d["id"].(string)
	lbAct(t, b, id, "confirm", map[string]any{"version": lbVersion(d)}, http.StatusOK)
	a.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "lent", "counterpart_name": "Priya", "item_name": "Book",
		"condition": "good", "due_back_on": ist.AddDate(0, 0, 5).Format(day)}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated)
	cal := a.c.Do(t, http.MethodGet, "/calendar?from="+ist.Format(day)+"&to="+ist.AddDate(0, 0, 10).Format(day), nil).Expect(t, http.StatusOK).List()
	kinds := map[string]bool{}
	for _, x := range cal {
		kinds[x.(map[string]any)["kind"].(string)] = true
	}
	if !kinds["iou_promise"] || !kinds["item_due_back"] {
		t.Fatalf("calendar kinds: %v", kinds)
	}
	if bc := b.c.Do(t, http.MethodGet, "/calendar?from="+ist.Format(day)+"&to="+ist.AddDate(0, 0, 10).Format(day), nil).Expect(t, http.StatusOK).List(); len(bc) != 1 {
		t.Fatalf("B sees the shared promise date only: %v", bc)
	}
	res := a.c.Do(t, http.MethodGet, "/search?q="+strings.Fields(b.name)[1][:6]+"&scope=ious", nil).Expect(t, http.StatusOK).Data()
	if hits := res["ious"].([]any); len(hits) != 1 || hits[0].(map[string]any)["id"] != id || hits[0].(map[string]any)["party_kind"] != "named" ||
		hits[0].(map[string]any)["name"] != b.name || hits[0].(map[string]any)["status"] != "open" {
		t.Fatalf("search by person: %v", res["ious"])
	}
	if bres := b.c.Do(t, http.MethodGet, "/search?q="+strings.Fields(a.name)[1][:6]+"&scope=ious", nil).Expect(t, http.StatusOK).Data(); len(bres["ious"].([]any)) != 1 {
		t.Fatalf("the counterpart finds the shared IOU by the owner's name: %v", bres["ious"])
	}
	if raw := string(a.c.Do(t, http.MethodGet, "/search?q=deleted&scope=ious", nil).Expect(t, http.StatusOK).Raw); strings.Contains(raw, "Deleted member") {
		t.Fatal("search returns English display text")
	}
	widgets := a.c.Do(t, http.MethodGet, "/dashboard/widgets", nil).Expect(t, http.StatusOK).List()
	found := false
	for _, w := range widgets {
		if w.(map[string]any)["key"] == "lend_borrow" && w.(map[string]any)["visible"] == true {
			found = true
		}
	}
	if !found {
		t.Fatal("lend_borrow widget missing")
	}
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('lend_borrow.promise_reminders', 'lb-test-' || gen_random_uuid())`)
	s.RunJobs(t)
	for _, u := range []lbUser{a, b} {
		lbHasNotice(t, u, "Your loan's promise date is coming up.")
	}
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('lend_borrow.promise_reminders', 'lb-test-' || gen_random_uuid())`)
	s.RunJobs(t)
	promise := 0
	for _, n := range lbNotices(t, a) {
		if strings.HasPrefix(n, "Your loan's promise date is coming up.") {
			promise++
		}
	}
	if promise != 1 {
		t.Fatalf("the reminder must be sent once, got %d", promise)
	}
}

// Export includes every Lend & Borrow section without the other person's
// notes; deleting the counterpart's account makes the IOU private for the
// one who stays, shown with "Deleted member".
func TestLendBorrowExportAndDeletedCounterpart(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbExportA"), lbNew(t, s, "lbExportB")
	lbFriends(t, a, b)
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "300", "currency": "INR", "note": "only mine"})
	id := d["id"].(string)
	bd := lbAct(t, b, id, "confirm", map[string]any{"version": lbVersion(d)}, http.StatusOK).Data()
	b.c.Do(t, http.MethodPut, "/lend-borrow/ious/"+id+"/note", map[string]any{"body": "borrower-only words"}).Expect(t, http.StatusOK)
	rep := b.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "100"}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusCreated).Data()["repayments"].([]any)[0].(map[string]any)
	a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments/"+rep["id"].(string)+"/confirm", map[string]any{"version": rep["version"]}).Expect(t, http.StatusOK)
	_ = bd
	a.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "lent", "counterpart_user_id": b.id, "item_name": "Camera", "condition": "good"},
		"Idempotency-Key", lbKey()).Expect(t, http.StatusCreated)
	lbCreate(t, b, map[string]any{"direction": "lent", "counterpart_name": "Zqprivatename", "amount": "9", "currency": "INR"}) // B's private record

	// Export.
	ageReauth(s, t)
	a.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := a.c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := a.c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := a.c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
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
		bb, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(bb)
	}
	for _, sec := range []string{"lend_borrow_ious", "lend_borrow_repayments", "lend_borrow_change_proposals", "lend_borrow_forgiven", "lend_borrow_reminders",
		"lend_borrow_item_loans", "lend_borrow_events", "lend_borrow_notes"} {
		if _, ok := files[sec+".json"]; !ok {
			t.Errorf("export misses %s", sec)
		}
	}
	var ious []map[string]any
	_ = json.Unmarshal([]byte(files["lend_borrow_ious.json"]), &ious)
	if len(ious) != 1 || !strings.Contains(files["lend_borrow_notes.json"], "only mine") || !strings.Contains(files["lend_borrow_item_loans.json"], "Camera") {
		t.Fatalf("export content: %d ious, notes %s", len(ious), files["lend_borrow_notes.json"])
	}
	all := strings.Join(func() []string {
		var v []string
		for _, x := range files {
			v = append(v, x)
		}
		return v
	}(), "\n")
	if strings.Contains(all, "borrower-only words") || strings.Contains(all, "Zqprivatename") {
		t.Fatal("the export leaks the other person's notes or private records")
	}

	// B deletes their account.
	bID := uuid.MustParse(b.id)
	s.Env.ExecWorker(t, `insert into account_deletion_requests (user_id, status, scheduled_for) values ($1, 'scheduled', now() - interval '1 minute')`, bID)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'lb-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	ad := lbGet(t, a, id)
	p := ad["person"].(map[string]any)
	if ad["visibility"] != "private" || p["party_kind"] != "deleted" || p["name"] != nil || p["deleted"] != true || p["user_id"] != nil ||
		!strings.Contains(fmt.Sprint(ad["warnings"]), "counterpart_deleted") {
		t.Fatalf("after the counterpart's deletion: %v %v", ad["visibility"], p)
	}
	if lbMinor(ad["remaining"]) != 20000 || len(ad["repayments"].([]any)) != 1 {
		t.Fatalf("the shared history must stay: %v", ad["remaining"])
	}
	for _, tl := range ad["timeline"].([]any) {
		ev := tl.(map[string]any)
		if ev["actor_is_me"] == false && (ev["actor_kind"] != "deleted" || ev["actor_name"] != nil) {
			t.Fatalf("the deleted person is still named: %v", ev)
		}
	}
	if n := workerCount(t, s, `select count(*) from ious where owner_user_id = $1 or counterpart_user_id = $1`, bID); n != 0 {
		t.Fatalf("records still reference the deleted user: %d", n)
	}
	if n := workerCount(t, s, `select count(*) from lend_borrow_notes where author_user_id = $1`, bID); n != 0 {
		t.Fatalf("the deleted user's notes remain: %d", n)
	}
	items := a.c.Do(t, http.MethodGet, "/lend-borrow/items", nil).Expect(t, http.StatusOK).List()
	if ip := items[0].(map[string]any)["person"].(map[string]any); len(items) != 1 || ip["party_kind"] != "deleted" || ip["name"] != nil {
		t.Fatalf("item after deletion: %v", items)
	}
	// The record can still be finished privately.
	a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "200"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated)
	if lbGet(t, a, id)["status"] != "settled" {
		t.Fatal("the private record could not be settled")
	}
}
