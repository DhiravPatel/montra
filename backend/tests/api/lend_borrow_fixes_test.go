package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// Lend & Borrow audit fixes (docs/PENDING_FEATURE.md §2, ADR-052,
// migration 000052): who confirms a shared item loan, changes to a
// confirmed item loan, linking existing transactions, a declined loan's
// transfer, deletion during a group move, reminders across a block, the
// exact 7-day reminder boundary, exact per-step remaining amounts, fair-use
// caps for both people, budgets, and kitty position → group → IOU.

func lbParam(r *apitest.Response, k string) string {
	e, _ := r.Body["error"].(map[string]any)
	ds, _ := e["details"].([]any)
	if len(ds) == 0 {
		return ""
	}
	p, _ := ds[0].(map[string]any)["params"].(map[string]any)
	v, _ := p[k].(string)
	return v
}

func lbActions(d map[string]any) map[string]any { return d["actions"].(map[string]any) }

func lbItem(t *testing.T, u lbUser, id string) map[string]any {
	t.Helper()
	return u.c.Do(t, http.MethodGet, "/lend-borrow/items/"+id, nil).Expect(t, http.StatusOK).Data()
}

func lbItemAct(t *testing.T, u lbUser, id, action string, body map[string]any, status int) *apitest.Response {
	t.Helper()
	return u.c.Do(t, http.MethodPost, "/lend-borrow/items/"+id+"/"+action, body).Expect(t, status)
}

func lbTimelineKinds(d map[string]any) []string {
	var out []string
	for _, e := range d["timeline"].([]any) {
		out = append(out, e.(map[string]any)["kind"].(string))
	}
	return out
}

func lbHas(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func lbAudits(t *testing.T, s *apitest.Server, entityType, id, action string) int {
	t.Helper()
	return workerCount(t, s, `select count(*) from audit_events where entity_type = $1 and entity_id = $2 and action = $3`, entityType, id, action)
}

func lbTxType(t *testing.T, u lbUser, id string) string {
	t.Helper()
	d := u.c.Do(t, http.MethodGet, "/transactions/"+id, nil).Expect(t, http.StatusOK).Data()
	if tx, ok := d["transaction"].(map[string]any); ok {
		d = tx
	}
	return d["type"].(string)
}

// Gap 8 and Gap 27: the person who did not record a shared item loan
// confirms it (for "I borrowed something", the lender confirms they lent
// it); before that the recorder edits directly, after it the name, photo,
// condition note and due-back date change only by an accepted proposal.
func TestLendBorrowSharedBorrowedItemAndProposals(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := lbNew(t, s, "lbItLender"), lbNew(t, s, "lbItBorrower"), lbNew(t, s, "lbItStranger")
	lbFriends(t, a, b)
	ist := time.Now().In(time.FixedZone("IST", 5*3600+1800))

	// B records "I borrowed A's ladder".
	it := b.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "borrowed", "counterpart_user_id": a.id, "item_name": "Ladder",
		"condition": "good", "due_back_on": ist.AddDate(0, 0, 7).Format(day), "note": "borrower secret"}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusCreated).Data()
	iid := it["id"].(string)
	if it["acknowledgement"] != "pending" || it["my_role"] != "borrower" || lbActions(it)["acknowledge"] != false || lbActions(it)["edit"] != true ||
		lbActions(it)["propose_change"] != false {
		t.Fatalf("recorder's view: %v %v", it["acknowledgement"], it["actions"])
	}
	// The recorder never confirms their own record.
	lbItemAct(t, b, iid, "acknowledge", map[string]any{"version": it["version"], "accept": true}, http.StatusForbidden)
	ai := lbItem(t, a, iid)
	if ai["my_role"] != "lender" || lbActions(ai)["acknowledge"] != true || lbActions(ai)["edit"] != false || lbActions(ai)["mark_returned"] != true {
		t.Fatalf("lender's view: %v", ai["actions"])
	}
	// Until A confirms, the recorder edits directly; A cannot.
	it = b.c.Do(t, http.MethodPatch, "/lend-borrow/items/"+iid, map[string]any{"version": it["version"], "item_name": "Aluminium ladder"}).
		Expect(t, http.StatusOK).Data()
	a.c.Do(t, http.MethodPatch, "/lend-borrow/items/"+iid, map[string]any{"version": it["version"], "item_name": "Mine"}).Expect(t, http.StatusForbidden)
	av := lbItemAct(t, a, iid, "acknowledge", map[string]any{"version": it["version"], "accept": true}, http.StatusOK).Data()
	if av["acknowledgement"] != "confirmed" || av["item_name"] != "Aluminium ladder" || lbActions(av)["propose_change"] != true || lbActions(av)["edit"] != false {
		t.Fatalf("after the lender confirmed: %v %v", av["acknowledgement"], av["actions"])
	}
	var ackRole any
	for _, e := range av["timeline"].([]any) {
		if ev := e.(map[string]any); ev["kind"] == "acknowledged" {
			ackRole = ev["params"].(map[string]any)["role"]
		}
	}
	if ackRole != "lender" {
		t.Fatalf("acknowledged by %v, want the lender", ackRole)
	}
	if bi := lbItem(t, b, iid); bi["acknowledgement"] != "confirmed" || lbActions(bi)["acknowledge"] != false {
		t.Fatalf("borrower after confirmation: %v", bi["actions"])
	}

	// Confirmed: no direct edits by anyone.
	for _, u := range []lbUser{a, b} {
		r := u.c.Do(t, http.MethodPatch, "/lend-borrow/items/"+iid, map[string]any{"version": av["version"], "due_back_on": ist.AddDate(0, 0, 30).Format(day)}).
			Expect(t, http.StatusUnprocessableEntity)
		if lbDetailCode(r) != "terms_need_acceptance" {
			t.Fatalf("%s edited a confirmed loan: %s", u.name, lbDetailCode(r))
		}
	}
	// A proposes a later due-back date; B accepts.
	due := ist.AddDate(0, 0, 21).Format(day)
	av = lbItemAct(t, a, iid, "proposals", map[string]any{"version": av["version"], "due_back_on": due, "message": "Keep it longer?"}, http.StatusOK).Data()
	p := av["proposals"].([]any)[0].(map[string]any)
	if p["status"] != "pending" || p["proposed_by_me"] != true || p["changes"].(map[string]any)["due_back_on"] != due || av["due_back_on"] == due ||
		lbActions(av)["propose_change"] != false {
		t.Fatalf("a proposal must not change the loan: %v / %v", p, av["due_back_on"])
	}
	if r := lbItemAct(t, b, iid, "proposals", map[string]any{"version": av["version"], "item_name": "x"}, http.StatusConflict); lbDetailCode(r) != "proposal_pending" {
		t.Fatalf("second proposal: %s", lbDetailCode(r))
	}
	pid := p["id"].(string)
	lbItemAct(t, a, iid, "proposals/"+pid+"/accept", map[string]any{"version": av["version"]}, http.StatusForbidden) // the proposer cannot accept
	c.c.Do(t, http.MethodPost, "/lend-borrow/items/"+iid+"/proposals/"+pid+"/accept", map[string]any{"version": av["version"]}).Expect(t, http.StatusNotFound)
	bv := lbItemAct(t, b, iid, "proposals/"+pid+"/accept", map[string]any{"version": av["version"]}, http.StatusOK).Data()
	if bv["due_back_on"] != due || bv["proposals"].([]any)[0].(map[string]any)["status"] != "accepted" {
		t.Fatalf("accepted proposal not applied: %v", bv["due_back_on"])
	}

	// B proposes a photo: A may look at it only while it waits; nobody else ever.
	photo := uploadFile(t, b.c, "item_loan_photo", "ladder.png", "image/png", mediaPNG(t, 3, 3))
	if accessStatus(t, a.c, photo) != http.StatusNotFound {
		t.Fatal("an unproposed photo is readable by the other person")
	}
	bv = lbItemAct(t, b, iid, "proposals", map[string]any{"version": bv["version"], "photo_file_id": photo, "item_name": "Ladder (6 ft)"}, http.StatusOK).Data()
	if accessStatus(t, a.c, photo) != http.StatusOK || accessStatus(t, c.c, photo) != http.StatusNotFound {
		t.Fatal("a proposed photo must be readable by both people only")
	}
	pid = bv["proposals"].([]any)[0].(map[string]any)["id"].(string)
	lbItemAct(t, a, iid, "proposals/"+pid+"/withdraw", map[string]any{"version": bv["version"]}, http.StatusForbidden) // only the proposer withdraws
	bv = lbItemAct(t, b, iid, "proposals/"+pid+"/withdraw", map[string]any{"version": bv["version"]}, http.StatusOK).Data()
	if bv["item_name"] != "Aluminium ladder" || bv["photo_file_id"] != nil || accessStatus(t, a.c, photo) != http.StatusNotFound {
		t.Fatalf("a withdrawn proposal changed the loan or kept the photo readable: %v %v", bv["item_name"], bv["photo_file_id"])
	}
	// Rejected: nothing changes.
	bv = lbItemAct(t, b, iid, "proposals", map[string]any{"version": bv["version"], "condition_note": "Was already bent"}, http.StatusOK).Data()
	pid = bv["proposals"].([]any)[0].(map[string]any)["id"].(string)
	av = lbItemAct(t, a, iid, "proposals/"+pid+"/reject", map[string]any{"version": bv["version"]}, http.StatusOK).Data()
	if av["condition_lent_note"] != nil {
		t.Fatalf("a rejected proposal changed the note: %v", av["condition_lent_note"])
	}
	// Private notes stay free to edit and private.
	b.c.Do(t, http.MethodPut, "/lend-borrow/items/"+iid+"/note", map[string]any{"body": "still mine"}).Expect(t, http.StatusOK)
	if raw := string(a.c.Do(t, http.MethodGet, "/lend-borrow/items/"+iid, nil).Expect(t, http.StatusOK).Raw); strings.Contains(raw, "still mine") ||
		strings.Contains(raw, "borrower secret") {
		t.Fatal("the borrower's private note leaked")
	}
	// A pending proposal closes with the loan.
	av = lbItemAct(t, a, iid, "proposals", map[string]any{"version": av["version"], "item_name": "Tall ladder"}, http.StatusOK).Data()
	ret := lbItemAct(t, a, iid, "return", map[string]any{"version": av["version"], "condition": "fair"}, http.StatusOK).Data()
	if ret["status"] != "returned" || ret["proposals"].([]any)[0].(map[string]any)["status"] != "withdrawn" || lbActions(ret)["propose_change"] != false {
		t.Fatalf("returned with a pending proposal: %v %v", ret["status"], ret["proposals"])
	}
	kinds := lbTimelineKinds(ret)
	for _, k := range []string{"acknowledged", "details_edited", "change_proposed", "change_accepted", "change_withdrawn", "change_rejected", "returned"} {
		if !lbHas(kinds, k) {
			t.Errorf("item timeline misses %s: %v", k, kinds)
		}
	}
	for _, action := range []string{"created", "accepted", "rejected", "withdrawn"} {
		if n := workerCount(t, s, `select count(*) from audit_events where entity_type = 'item_loan_change_proposal' and action = $1`, action); n == 0 {
			t.Errorf("no audit record for an item proposal %s", action)
		}
	}
	// Safe notifications: never the item's name.
	s.RunJobs(t)
	lbHasNotice(t, b, "A loan you share was updated.")
	for _, u := range []lbUser{a, b} {
		for _, n := range lbNotices(t, u) {
			if strings.Contains(strings.ToLower(n), "ladder") {
				t.Fatalf("a notification names the item: %s", n)
			}
		}
	}

	// A private record is edited directly and takes no proposals.
	pr := a.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "lent", "counterpart_name": "Amit", "item_name": "Book",
		"condition": "good"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	if r := lbItemAct(t, a, pr["id"].(string), "proposals", map[string]any{"version": pr["version"], "item_name": "x"}, http.StatusUnprocessableEntity); lbDetailCode(r) != "item_loan_not_shared" {
		t.Fatalf("proposal on a private record: %s", lbDetailCode(r))
	}
	a.c.Do(t, http.MethodPatch, "/lend-borrow/items/"+pr["id"].(string), map[string]any{"version": pr["version"], "item_name": "Novel"}).Expect(t, http.StatusOK)
	// A shared one still waiting for the other person: edit it directly instead.
	sh := a.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "lent", "counterpart_user_id": b.id, "item_name": "Tent",
		"condition": "good"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	if r := lbItemAct(t, a, sh["id"].(string), "proposals", map[string]any{"version": sh["version"], "item_name": "x"}, http.StatusUnprocessableEntity); lbDetailCode(r) != "edit_pending_directly" {
		t.Fatalf("proposal before confirmation: %s", lbDetailCode(r))
	}
	// The summary counts what waits for each person.
	if w := b.c.Do(t, http.MethodGet, "/lend-borrow/summary", nil).Expect(t, http.StatusOK).Data()["waiting_for_me"].(float64); w != 1 {
		t.Fatalf("B waits for %v answers, want 1 (the tent)", w)
	}
}

// Fair use: 500 open item loans per person; the counterpart's open-IOU cap
// is checked when they confirm.
func TestLendBorrowOpenItemLoanCapAndConfirmCap(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, n := lbNew(t, s, "lbCapA"), lbNew(t, s, "lbCapB"), lbNew(t, s, "lbCapN")
	lbFriends(t, a, b)
	s.Env.ExecWorker(t, `insert into item_loans (owner_user_id, counterpart_name, direction, visibility, status, item_name, condition_lent, lent_on, timezone)
		select $1, 'Filler', 'lent', 'private', 'lent', 'Thing ' || g, 'good', current_date, 'Asia/Kolkata' from generate_series(1, 500) g`, n.id)
	body := map[string]any{"direction": "lent", "counterpart_name": "One more", "item_name": "Pen", "condition": "good"}
	r := n.c.Do(t, http.MethodPost, "/lend-borrow/items", body, "Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "record_limit_reached" || lbParam(r, "resource") != "item_loans" || lbParam(r, "limit") != "500" {
		t.Fatalf("item cap: %s %v", lbDetailCode(r), r.Body)
	}
	// A returned item no longer counts.
	s.Env.ExecWorker(t, `update item_loans set status = 'returned', returned_on = current_date where id = (select id from item_loans where owner_user_id = $1 limit 1)`, n.id)
	n.c.Do(t, http.MethodPost, "/lend-borrow/items", body, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated)

	// B already has 500 open IOUs: A may send one, B may not confirm it.
	s.Env.ExecWorker(t, `insert into ious (owner_user_id, counterpart_name, direction, visibility, status, currency, principal_minor, given_on, timezone)
		select $1, 'Filler', 'lent', 'private', 'open', 'INR', 100, current_date, 'Asia/Kolkata' from generate_series(1, 500)`, b.id)
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "10", "currency": "INR"})
	r = lbAct(t, b, d["id"].(string), "confirm", map[string]any{"version": lbVersion(d)}, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "record_limit_reached" || lbParam(r, "resource") != "ious" {
		t.Fatalf("counterpart cap on confirm: %s", lbDetailCode(r))
	}
	if lbGet(t, a, d["id"].(string))["status"] != "pending_confirmation" {
		t.Fatal("a refused confirmation changed the loan")
	}
	s.Env.ExecWorker(t, `update ious set status = 'declined' where id = (select id from ious where owner_user_id = $1 and counterpart_name = 'Filler' limit 1)`, b.id)
	if lbAct(t, b, d["id"].(string), "confirm", map[string]any{"version": lbVersion(d)}, http.StatusOK).Data()["status"] != "open" {
		t.Fatal("confirmation with room left")
	}
}

// Gap 29: an existing transaction (an imported bank transfer) can stand
// for either side of the money given and of a repayment instead of a new
// lending transfer: it is re-typed (balance unchanged, out of income and
// spending live and in the rollups), never linked twice, and budgets stop
// counting it.
func TestLendBorrowLinkExistingTransactionsAndBudgets(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbLinkA"), lbNew(t, s, "lbLinkB")
	lbFriends(t, a, b)
	ist := time.Now().In(time.FixedZone("IST", 5*3600+1800))
	// Over 62 days, so cash flow answers from the daily rollups once they are current.
	start := ist.AddDate(0, 0, -100).Format(day)
	from, to := ist.AddDate(0, 0, -95).Format(day), ist.Format(day)
	sent := ist.AddDate(0, 0, -3).Format(day)
	aBank := createAccount(t, a.c, map[string]any{"name": "A Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000", "opening_date": start})["id"].(string)
	bBank := createAccount(t, b.c, map[string]any{"name": "B Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000", "opening_date": start})["id"].(string)
	cats := map[string]string{}
	for _, x := range a.c.Do(t, http.MethodGet, "/categories", nil).Expect(t, http.StatusOK).List() {
		m := x.(map[string]any)
		if k, ok := m["system_key"].(string); ok {
			cats[k] = m["id"].(string)
		}
	}
	// What the statements imported: A's outgoing transfer (categorized, so a budget counts it), B's incoming one.
	aOut := createTx(t, a.c, map[string]any{"account_id": aBank, "type": "expense", "amount": "10000", "local_date": sent, "description": "NEFT to B",
		"category_id": cats["groceries"]})["id"].(string)
	createTx(t, a.c, map[string]any{"account_id": aBank, "type": "expense", "amount": "500", "local_date": sent, "category_id": cats["groceries"]})
	bIn := createTx(t, b.c, map[string]any{"account_id": bBank, "type": "income", "amount": "10000", "local_date": sent, "description": "NEFT from A"})["id"].(string)
	monthStart := time.Date(ist.Year(), ist.Month(), 1, 0, 0, 0, 0, time.UTC)
	bud := a.c.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Food", "budget_type": "category", "period": "monthly", "currency": "INR",
		"limit": "20000", "starts_on": monthStart.AddDate(0, -2, 0).Format(day),
		"allocations": []any{map[string]any{"category_id": cats["groceries"], "limit": "20000"}}}).Expect(t, http.StatusCreated).Data()["id"].(string)
	spent := func() (string, int) {
		s.RunJobs(t)
		got := a.c.Do(t, http.MethodGet, "/budgets/"+bud, nil).Expect(t, http.StatusOK).Data()
		txs := a.c.Do(t, http.MethodGet, "/budgets/"+bud+"/transactions", nil).Expect(t, http.StatusOK).List()
		return money(got["progress"].(map[string]any), "spent"), len(txs)
	}
	inMonth := ist.AddDate(0, 0, -3).Month() == ist.Month()
	if sp, n := spent(); inMonth && (sp != "10500.00" || n != 2) {
		t.Fatalf("budget before linking: %s / %d", sp, n)
	}
	baseA, baseB := lbCashFlow(t, a, from, to), lbCashFlow(t, b, from, to)
	balA, balB := lbBalance(t, a, aBank), lbBalance(t, b, bBank)

	// A records the loan and links the imported transfer: nothing new is recorded.
	r := a.c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "10000", "currency": "INR",
		"given_on": sent, "account_id": aBank, "transaction_id": aOut}, "Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("account and transaction together: %s", r.ErrorCode())
	}
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "10000", "currency": "INR", "given_on": sent,
		"transaction_id": aOut})
	id := d["id"].(string)
	if d["my_transaction_id"] != aOut || lbTxType(t, a, aOut) != "lending_transfer" {
		t.Fatalf("linked principal: %v", d["my_transaction_id"])
	}
	if got := lbBalance(t, a, aBank); got != balA {
		t.Fatalf("linking changed A's balance: %d → %d", balA, got)
	}
	if got := lbCashFlow(t, a, from, to); got["INR:expense"] != baseA["INR:expense"]-1000000 || got["INR:income"] != baseA["INR:income"] {
		t.Fatalf("the linked transfer still counts as spending: %v vs %v", got, baseA)
	}
	if sp, n := spent(); inMonth && (sp != "500.00" || n != 1) {
		t.Fatalf("the budget still counts the linked transfer: %s / %d", sp, n)
	}
	lbAct(t, a, id, "link-account", map[string]any{"account_id": aBank}, http.StatusConflict) // already linked
	// One transaction never stands for two loans.
	r = a.c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_name": "Rohan", "amount": "10000", "currency": "INR",
		"transaction_id": aOut}, "Idempotency-Key", lbKey()).Expect(t, http.StatusConflict)
	if lbDetailCode(r) != "transaction_already_linked" {
		t.Fatalf("double link: %s", lbDetailCode(r))
	}
	if n := workerCount(t, s, `select count(*) from ious where owner_user_id = $1`, a.id); n != 1 {
		t.Fatalf("a refused link left a record behind: %d", n)
	}
	// Wrong amount, wrong direction.
	small := createTx(t, a.c, map[string]any{"account_id": aBank, "type": "expense", "amount": "999", "local_date": sent})["id"].(string)
	r = a.c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_name": "Rohan", "amount": "1000", "currency": "INR",
		"transaction_id": small}, "Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "lending_link_amount_mismatch" || lbParam(r, "currency") != "INR" {
		t.Fatalf("amount mismatch: %s", lbDetailCode(r))
	}
	r = b.c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_name": "Zoya", "amount": "10000", "currency": "INR",
		"transaction_id": bIn}, "Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "lending_link_ineligible" || lbParam(r, "reason") != "wrong_direction" {
		t.Fatalf("an income for money lent: %s %s", lbDetailCode(r), lbParam(r, "reason"))
	}
	// Someone else's transaction is not yours to link.
	r = b.c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_name": "Zoya", "amount": "999", "currency": "INR",
		"transaction_id": small}, "Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("another person's transaction: %s", r.ErrorCode())
	}
	// A transaction another feature already uses (here a reimbursable expense) is neither suggested nor linked:
	// re-typing it would change that feature's figures.
	claimed := createTx(t, a.c, map[string]any{"account_id": aBank, "type": "expense", "amount": "777", "local_date": sent})["id"].(string)
	a.c.Do(t, http.MethodPost, "/claims/reimbursables", map[string]any{"transaction_ids": []string{claimed}, "payer_name": "Acme"}).Expect(t, http.StatusOK)
	r = a.c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_name": "Rohan", "amount": "777", "currency": "INR",
		"given_on": sent, "transaction_id": claimed}, "Idempotency-Key", lbKey()).Expect(t, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "lending_link_ineligible" || lbParam(r, "reason") != "linked_elsewhere" || lbTxType(t, a, claimed) != "expense" {
		t.Fatalf("a reimbursable expense was linked: %s %s", lbDetailCode(r), lbParam(r, "reason"))
	}
	ro := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_name": "Rohan", "amount": "777", "currency": "INR", "given_on": sent})
	if l := a.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+ro["id"].(string)+"/link-candidates", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("a reimbursable expense is suggested: %v", l)
	}

	// B sees their imported income as a candidate and confirms with it.
	cands := b.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+id+"/link-candidates", nil).Expect(t, http.StatusOK).List()
	if len(cands) != 1 || cands[0].(map[string]any)["transaction_id"] != bIn || cands[0].(map[string]any)["type"] != "income" {
		t.Fatalf("B's candidates: %v", cands)
	}
	bd := lbAct(t, b, id, "confirm", map[string]any{"version": lbVersion(d), "transaction_id": bIn}, http.StatusOK).Data()
	if bd["my_transaction_id"] != bIn || lbTxType(t, b, bIn) != "lending_transfer" || lbBalance(t, b, bBank) != balB {
		t.Fatalf("B's linked principal: %v", bd["my_transaction_id"])
	}
	if got := lbCashFlow(t, b, from, to); got["INR:income"] != baseB["INR:income"]-1000000 {
		t.Fatalf("the linked transfer still counts as B's income: %v vs %v", got, baseB)
	}
	if l := b.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+id+"/link-candidates", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("a linked transaction is still offered: %v", l)
	}

	// A repayment: B links the outgoing transfer when reporting it, A the incoming one when confirming.
	bOut := createTx(t, b.c, map[string]any{"account_id": bBank, "type": "expense", "amount": "4000", "description": "NEFT to A"})["id"].(string)
	aIn := createTx(t, a.c, map[string]any{"account_id": aBank, "type": "income", "amount": "4000", "description": "NEFT from B"})["id"].(string)
	bd = b.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": "4000", "transaction_id": bOut}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusCreated).Data()
	rep := bd["repayments"].([]any)[0].(map[string]any)
	if rep["status"] != "reported" || rep["my_transaction_id"] != bOut || lbTxType(t, b, bOut) != "lending_transfer" {
		t.Fatalf("B's repayment link: %v", rep)
	}
	cands = a.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+id+"/link-candidates?repayment_id="+rep["id"].(string), nil).Expect(t, http.StatusOK).List()
	if len(cands) != 1 || cands[0].(map[string]any)["transaction_id"] != aIn {
		t.Fatalf("A's repayment candidates: %v", cands)
	}
	a.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+id+"/link-candidates?repayment_id="+uuid.NewString(), nil).Expect(t, http.StatusNotFound)
	ad := a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments/"+rep["id"].(string)+"/confirm",
		map[string]any{"version": rep["version"], "transaction_id": aIn}).Expect(t, http.StatusOK).Data()
	if lbMinor(ad["remaining"]) != 600000 || ad["repayments"].([]any)[0].(map[string]any)["my_transaction_id"] != aIn || lbTxType(t, a, aIn) != "lending_transfer" {
		t.Fatalf("A's confirmed repayment: %v", ad["repayments"])
	}
	lbCheckInvariant(t, ad)
	r = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments/"+rep["id"].(string)+"/link-account", map[string]any{"transaction_id": aIn}).
		Expect(t, http.StatusConflict)
	if lbDetailCode(r) != "account_already_linked" {
		t.Fatalf("relinking a repayment: %s", lbDetailCode(r))
	}
	r = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/link-account", map[string]any{}).Expect(t, http.StatusUnprocessableEntity)
	if r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("link with nothing: %s", r.ErrorCode())
	}

	// History: the transaction says what happened; the loan records who linked what.
	linked := false
	for _, e := range a.c.Do(t, http.MethodGet, "/transactions/"+aOut+"/audit", nil).Expect(t, http.StatusOK).List() {
		ev := e.(map[string]any)
		if ev["action"] == "linked_to_loan" {
			linked = true
			if ty := ev["changes"].(map[string]any)["type"].(map[string]any); ty["from"] != "expense" || ty["to"] != "lending_transfer" {
				t.Fatalf("linked_to_loan changes: %v", ev["changes"])
			}
		}
	}
	if !linked {
		t.Fatal("the transaction's history misses linked_to_loan")
	}
	if lbAudits(t, s, "iou", id, "account_linked") != 2 || lbAudits(t, s, "iou_repayment", rep["id"].(string), "account_linked") != 2 {
		t.Fatalf("account links are not audited")
	}
	// Linking never moved a balance (only the new 4,000 transfers and A's 999 and 777 expenses did); the rollups match live figures.
	if lbBalance(t, a, aBank) != balA-99900-77700+400000 || lbBalance(t, b, bBank) != balB-400000 {
		t.Fatalf("balances: %d %d", lbBalance(t, a, aBank), lbBalance(t, b, bBank))
	}
	s.RunJobs(t)
	for _, u := range []lbUser{a, b} {
		if err := s.WorkerSvcs.Analytics.RollupUser(context.Background(), uuid.MustParse(u.id)); err != nil {
			t.Fatal(err)
		}
		r10RollupMatchesLive(t, s, u.c, u.id, []string{"/analytics/cash-flow?from=" + from + "&to=" + to})
	}
}

// Gap 30: the creator of a loan the other person declined decides what
// happens to the lending transfer they recorded while it waited.
func TestLendBorrowDeclinedLoanTransfer(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := lbNew(t, s, "lbDecA"), lbNew(t, s, "lbDecB"), lbNew(t, s, "lbDecC")
	lbFriends(t, a, b)
	ist := time.Now().In(time.FixedZone("IST", 5*3600+1800))
	from, to := ist.AddDate(0, 0, -5).Format(day), ist.Format(day)
	bank := createAccount(t, a.c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000",
		"opening_date": ist.AddDate(0, 0, -30).Format(day)})["id"].(string)
	base := lbCashFlow(t, a, from, to)
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "1000", "currency": "INR", "account_id": bank})
	id := d["id"].(string)
	if lbBalance(t, a, bank) != 400000 {
		t.Fatal("the lending transfer must lower the balance at once")
	}
	if w := lbGet(t, a, id)["warnings"]; strings.Contains(fmt.Sprint(w), "declined_transfer_open") {
		t.Fatalf("warned before any answer: %v", w)
	}
	lbAct(t, b, id, "decline", map[string]any{"version": lbVersion(d), "reason": "Never got it"}, http.StatusOK)
	ad := lbGet(t, a, id)
	if !strings.Contains(fmt.Sprint(ad["warnings"]), "declined_transfer_open") || lbActions(ad)["resolve_declined_transfer"] != true ||
		!lbHas(func() []string {
			var w []string
			for _, x := range ad["waiting_for_me"].([]any) {
				w = append(w, x.(string))
			}
			return w
		}(), "resolve_transfer") {
		t.Fatalf("the creator is not warned: %v %v %v", ad["warnings"], ad["actions"], ad["waiting_for_me"])
	}
	if sum := a.c.Do(t, http.MethodGet, "/lend-borrow/summary", nil).Expect(t, http.StatusOK).Data(); sum["waiting_for_me"].(float64) != 1 || len(sum["totals"].([]any)) != 0 {
		t.Fatalf("summary after the decline: %v", sum)
	}
	if rec, _ := a.c.Do(t, http.MethodGet, "/analytics/accounts", nil).Expect(t, http.StatusOK).Data()["recorded"].([]any); len(rec) != 0 {
		t.Fatalf("a declined loan counts as owed to me: %v", rec)
	}
	bd := lbGet(t, b, id)
	if lbActions(bd)["resolve_declined_transfer"] != false || strings.Contains(fmt.Sprint(bd["warnings"]), "declined_transfer_open") {
		t.Fatal("the other person is asked about the creator's transfer")
	}
	lbAct(t, b, id, "declined-transfer", map[string]any{"version": lbVersion(ad), "action": "void"}, http.StatusForbidden)
	lbAct(t, c, id, "declined-transfer", map[string]any{"version": lbVersion(ad), "action": "void"}, http.StatusNotFound)
	lbAct(t, a, id, "declined-transfer", map[string]any{"version": lbVersion(ad), "action": "maybe"}, http.StatusUnprocessableEntity)
	lbAct(t, a, id, "declined-transfer", map[string]any{"version": lbVersion(ad) - 1, "action": "keep"}, http.StatusConflict)

	// Keep: the money did move; it stays a lending transfer, never spending.
	ad = lbAct(t, a, id, "declined-transfer", map[string]any{"version": lbVersion(ad), "action": "keep"}, http.StatusOK).Data()
	if strings.Contains(fmt.Sprint(ad["warnings"]), "declined_transfer_open") || lbActions(ad)["resolve_declined_transfer"] != false ||
		!lbHas(lbTimelineKinds(ad), "declined_transfer_kept") {
		t.Fatalf("after keeping: %v %v", ad["warnings"], lbTimelineKinds(ad))
	}
	if lbBalance(t, a, bank) != 400000 || lbTxType(t, a, ad["my_transaction_id"].(string)) != "lending_transfer" {
		t.Fatal("keeping changed the transfer")
	}
	if got := lbCashFlow(t, a, from, to); got["INR:expense"] != base["INR:expense"] || got["INR:income"] != base["INR:income"] {
		t.Fatalf("a kept transfer counts as spending: %v vs %v", got, base)
	}
	if r := lbAct(t, a, id, "declined-transfer", map[string]any{"version": lbVersion(ad), "action": "void"}, http.StatusConflict); lbDetailCode(r) != "no_declined_transfer" {
		t.Fatalf("resolving twice: %s", lbDetailCode(r))
	}
	// What A did with A's own transfer is about A's account: B's timeline never shows it.
	if bk := lbTimelineKinds(lbGet(t, b, id)); lbHas(bk, "declined_transfer_kept") || !lbHas(bk, "declined") {
		t.Fatalf("B's timeline: %v", bk)
	}

	// Void: the money never moved; the balance goes back.
	d2 := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "700", "currency": "INR", "account_id": bank})
	if lbBalance(t, a, bank) != 330000 {
		t.Fatal("second transfer")
	}
	if r := lbAct(t, a, d2["id"].(string), "declined-transfer", map[string]any{"version": lbVersion(d2), "action": "void"}, http.StatusConflict); lbDetailCode(r) != "iou_not_declined" {
		t.Fatalf("resolving a loan that waits: %s", lbDetailCode(r))
	}
	lbAct(t, b, d2["id"].(string), "decline", map[string]any{"version": lbVersion(d2)}, http.StatusOK)
	ad2 := lbGet(t, a, d2["id"].(string))
	ad2 = lbAct(t, a, d2["id"].(string), "declined-transfer", map[string]any{"version": lbVersion(ad2), "action": "void"}, http.StatusOK).Data()
	if lbBalance(t, a, bank) != 400000 || !lbHas(lbTimelineKinds(ad2), "declined_transfer_voided") || strings.Contains(fmt.Sprint(ad2["warnings"]), "declined_transfer_open") {
		t.Fatalf("after voiding: balance %d, %v", lbBalance(t, a, bank), ad2["warnings"])
	}
	for _, k := range []string{"declined_transfer_kept", "declined_transfer_voided"} {
		if n := workerCount(t, s, `select count(*) from audit_events where entity_type = 'iou' and action = $1 and actor_user_id = $2`, k, a.id); n != 1 {
			t.Fatalf("audit %s: %d", k, n)
		}
	}
	if sum := a.c.Do(t, http.MethodGet, "/lend-borrow/summary", nil).Expect(t, http.StatusOK).Data(); sum["waiting_for_me"].(float64) != 0 {
		t.Fatalf("still waiting after resolving: %v", sum["waiting_for_me"])
	}
}

// Gap 7: when the other person deletes their account while a move of the
// group balance waits for them, the move is withdrawn (declined) and the
// group balance stays as it was: the debt is never counted twice.
func TestLendBorrowDeletionDuringGroupMove(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbDelMoveA"), lbNew(t, s, "lbDelMoveB")
	lbFriends(t, a, b)
	g := uuid.New()
	s.Env.ExecWorker(t, `insert into groups (id, created_by, name, group_type, base_currency, timezone) values ($1,$2,'Flat','roommates','INR','Asia/Kolkata')`, g, b.id)
	s.Env.ExecWorker(t, `insert into group_members (group_id, user_id, role) values ($1,$2,'owner'),($1,$3,'member')`, g, b.id, a.id)
	exp := uuid.New()
	s.Env.ExecWorker(t, `insert into group_expenses (id, group_id, created_by, description, amount_minor, currency, expense_date, split_method, split_input)
		values ($1,$2,$3,'Rent',300000,'INR',current_date,'equal','{}')`, exp, g, a.id)
	s.Env.ExecWorker(t, `insert into group_expense_payers (expense_id, group_id, user_id, amount_minor) values ($1,$2,$3,300000)`, exp, g, a.id)
	s.Env.ExecWorker(t, `insert into group_expense_shares (expense_id, group_id, user_id, share_minor, position) values ($1,$2,$3,150000,1),($1,$2,$4,150000,2)`,
		exp, g, a.id, b.id)
	netB := func() int64 {
		return lbMinor(b.c.Do(t, http.MethodGet, "/groups/"+g.String()+"/balances", nil).Expect(t, http.StatusOK).Data()["my_net"])
	}
	if netB() != -150000 {
		t.Fatalf("setup: B's net %d", netB())
	}
	// B (who owes) asks to move the balance; A has not answered.
	mv := b.c.Do(t, http.MethodPost, "/lend-borrow/group-conversions", map[string]any{"group_id": g, "other_user_id": a.id}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusCreated).Data()
	id := mv["id"].(string)
	// A manual loan waiting for A, and a confirmed one with a promise date (calendar).
	manual := lbCreate(t, b, map[string]any{"direction": "borrowed", "counterpart_user_id": a.id, "amount": "100", "currency": "INR"})
	ist := time.Now().In(time.FixedZone("IST", 5*3600+1800))
	open := lbCreate(t, b, map[string]any{"direction": "borrowed", "counterpart_user_id": a.id, "amount": "50", "currency": "INR",
		"promise_date": ist.AddDate(0, 0, 5).Format(day)})
	lbAct(t, a, open["id"].(string), "confirm", map[string]any{"version": lbVersion(open)}, http.StatusOK)

	aID := uuid.MustParse(a.id)
	s.Env.ExecWorker(t, `insert into account_deletion_requests (user_id, status, scheduled_for) values ($1, 'scheduled', now() - interval '1 minute')`, aID)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'lb-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)

	d := lbGet(t, b, id)
	if d["status"] != "declined" || d["visibility"] != "private" || d["person"].(map[string]any)["party_kind"] != "deleted" || lbMinor(d["remaining"]) != 0 ||
		d["group_settlement_id"] != nil || !lbHas(lbTimelineKinds(d), "conversion_cancelled") {
		t.Fatalf("the pending move after the deletion: %v %v %v", d["status"], d["visibility"], lbTimelineKinds(d))
	}
	if netB() != -150000 {
		t.Fatalf("the group balance changed: %d", netB())
	}
	if n := workerCount(t, s, `select count(*) from settlements where group_id = $1`, g); n != 0 {
		t.Fatalf("a settlement was recorded for a move nobody confirmed: %d", n)
	}
	// Only the confirmed loan counts: the debt is in the group once and in Lend & Borrow never twice.
	sum := b.c.Do(t, http.MethodGet, "/lend-borrow/summary", nil).Expect(t, http.StatusOK).Data()
	if tot := sum["totals"].([]any); len(tot) != 1 || lbMinor(tot[0].(map[string]any)["i_owe"]) != 5000+10000 {
		t.Fatalf("B's totals: %v", sum["totals"])
	}
	if m := lbGet(t, b, manual["id"].(string)); m["status"] != "open" || m["visibility"] != "private" {
		t.Fatalf("a manual loan waiting for the deleted person stays the creator's private record: %v %v", m["status"], m["visibility"])
	}
	// The calendar names nobody in English: the client translates party_kind.
	cal := b.c.Do(t, http.MethodGet, "/calendar?from="+ist.Format(day)+"&to="+ist.AddDate(0, 0, 10).Format(day), nil).Expect(t, http.StatusOK)
	found := false
	for _, x := range cal.List() {
		e := x.(map[string]any)
		if e["kind"] == "iou_promise" && e["entity_id"] == open["id"] {
			found = true
			if e["party_kind"] != "deleted" || e["title"] != "" {
				t.Fatalf("calendar entry after the deletion: %v", e)
			}
		}
	}
	if !found || strings.Contains(string(cal.Raw), "Deleted member") {
		t.Fatalf("calendar: found=%v raw has English text=%v", found, strings.Contains(string(cal.Raw), "Deleted member"))
	}
}

// Gap 28: promise-date reminders are reminders to oneself: muting the
// lender's reminders does not stop them, a block between the two people
// does (shared history is read-only).
func TestLendBorrowPromiseRemindersAcrossBlockAndMute(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := lbNew(t, s, "lbPrA"), lbNew(t, s, "lbPrB"), lbNew(t, s, "lbPrC")
	lbFriends(t, a, b)
	lbFriends(t, a, c)
	ist := time.Now().In(time.FixedZone("IST", 5*3600+1800))
	promise := ist.AddDate(0, 0, 3).Format(day)
	mk := func(u lbUser, body map[string]any) string {
		body["promise_date"], body["currency"], body["amount"] = promise, "INR", "100"
		return lbCreate(t, u, body)["id"].(string)
	}
	blocked := mk(a, map[string]any{"direction": "lent", "counterpart_user_id": b.id})
	muted := mk(a, map[string]any{"direction": "lent", "counterpart_user_id": c.id})
	private := mk(a, map[string]any{"direction": "lent", "counterpart_name": "Rohan"})
	lbAct(t, b, blocked, "confirm", map[string]any{"version": lbVersion(lbGet(t, b, blocked))}, http.StatusOK)
	lbAct(t, c, muted, "confirm", map[string]any{"version": lbVersion(lbGet(t, c, muted))}, http.StatusOK)
	c.c.Do(t, http.MethodPut, "/lend-borrow/ious/"+muted+"/reminder-mute", map[string]any{"muted": true}).Expect(t, http.StatusOK)
	b.c.Do(t, http.MethodPost, "/users/"+a.id+"/block", nil).Expect(t, http.StatusOK)

	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('lend_borrow.promise_reminders', 'lb-test-' || gen_random_uuid())`)
	s.RunJobs(t)
	count := func(u lbUser, iou string) int {
		return workerCount(t, s, `select count(*) from notifications where user_id = $1 and entity_id = $2 and event_type like 'promise_date_%'`, u.id, iou)
	}
	if count(a, private) != 1 || count(a, muted) != 1 {
		t.Fatalf("the job did not remind A: private %d muted %d", count(a, private), count(a, muted))
	}
	if count(c, muted) != 1 {
		t.Fatal("muting the lender's reminders must not stop the borrower's own promise-date reminder")
	}
	if count(a, blocked) != 0 || count(b, blocked) != 0 {
		t.Fatalf("a promise reminder crossed a block: A %d B %d", count(a, blocked), count(b, blocked))
	}
	// Unblocked: the shared record is live again and reminds both.
	b.c.Do(t, http.MethodDelete, "/users/"+a.id+"/block", nil).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('lend_borrow.promise_reminders', 'lb-test-' || gen_random_uuid())`)
	s.RunJobs(t)
	if count(a, blocked) != 1 || count(b, blocked) != 1 {
		t.Fatalf("after unblocking: A %d B %d", count(a, blocked), count(b, blocked))
	}
}

// The 7-day reminder gap at its exact boundary (clock injection), audit
// records for reminders, mute and proposals, and Send re-checking the
// friendship.
func TestLendBorrowReminderBoundaryAuditsAndSend(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbBoundA"), lbNew(t, s, "lbBoundB")
	lbFriends(t, a, b)
	base := time.Now().UTC().Truncate(time.Second)
	at := func(t0 time.Time) { s.Svcs.LendBorrow.Now = func() time.Time { return t0 } }
	t.Cleanup(func() { s.Svcs.LendBorrow.Now = nil })
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "100", "currency": "INR"})
	id := d["id"].(string)
	lbAct(t, b, id, "confirm", map[string]any{"version": lbVersion(d)}, http.StatusOK)

	at(base)
	lbAct(t, a, id, "reminders", nil, http.StatusOK)
	next := base.Add(7 * 24 * time.Hour)
	at(next.Add(-time.Second))
	ad := lbGet(t, a, id)
	if lbActions(ad)["send_reminder"] != false || ad["next_reminder_at"] == nil {
		t.Fatalf("one second early: %v %v", ad["actions"], ad["next_reminder_at"])
	}
	if got, _ := time.Parse(time.RFC3339, ad["next_reminder_at"].(string)); !got.Equal(next) {
		t.Fatalf("next_reminder_at %v, want %v", ad["next_reminder_at"], next)
	}
	r := lbAct(t, a, id, "reminders", nil, http.StatusUnprocessableEntity)
	if lbDetailCode(r) != "reminder_too_soon" || lbParam(r, "next_allowed_at") != next.Format(time.RFC3339) {
		t.Fatalf("7 days − 1 s: %s %s", lbDetailCode(r), lbParam(r, "next_allowed_at"))
	}
	at(next)
	if ad = lbGet(t, a, id); lbActions(ad)["send_reminder"] != true || ad["next_reminder_at"] != nil {
		t.Fatalf("exactly 7 days: %v", ad["actions"])
	}
	lbAct(t, a, id, "reminders", nil, http.StatusOK)
	if n := workerCount(t, s, `select count(*) from iou_reminders where iou_id = $1`, id); n != 2 {
		t.Fatalf("reminder log: %d", n)
	}
	s.Svcs.LendBorrow.Now = nil

	// Audits: reminders, mute and unmute, proposals rejected and withdrawn.
	b.c.Do(t, http.MethodPut, "/lend-borrow/ious/"+id+"/reminder-mute", map[string]any{"muted": true}).Expect(t, http.StatusOK)
	b.c.Do(t, http.MethodPut, "/lend-borrow/ious/"+id+"/reminder-mute", map[string]any{"muted": false}).Expect(t, http.StatusOK)
	ad = lbAct(t, a, id, "proposals", map[string]any{"version": lbVersion(lbGet(t, a, id)), "amount": "120"}, http.StatusOK).Data()
	p1 := ad["proposals"].([]any)[0].(map[string]any)["id"].(string)
	ad = lbAct(t, a, id, "proposals/"+p1+"/withdraw", map[string]any{"version": lbVersion(ad)}, http.StatusOK).Data()
	bd := lbAct(t, b, id, "proposals", map[string]any{"version": lbVersion(ad), "amount": "80"}, http.StatusOK).Data()
	p2 := bd["proposals"].([]any)[0].(map[string]any)["id"].(string)
	lbAct(t, a, id, "proposals/"+p2+"/reject", map[string]any{"version": lbVersion(bd)}, http.StatusOK)
	for _, c := range []struct{ entity, id, action string }{{"iou", id, "reminder_sent"}, {"iou", id, "reminders_muted"}, {"iou", id, "reminders_unmuted"},
		{"iou_change_proposal", p1, "withdrawn"}, {"iou_change_proposal", p2, "rejected"}} {
		want := 1
		if c.action == "reminder_sent" {
			want = 2
		}
		if n := lbAudits(t, s, c.entity, c.id, c.action); n != want {
			t.Errorf("audit %s %s: %d, want %d", c.entity, c.action, n, want)
		}
	}

	// Send re-checks the friendship: a draft to someone no longer a friend answers 404.
	dr := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "5", "currency": "INR", "send": false})
	a.c.Do(t, http.MethodDelete, "/connections/"+b.id, nil).Expect(t, http.StatusOK)
	r = lbAct(t, a, dr["id"].(string), "send", map[string]any{"version": lbVersion(dr)}, http.StatusNotFound)
	if r.ErrorCode() != "NOT_FOUND" {
		t.Fatalf("send to a former friend: %s", r.ErrorCode())
	}
	if lbGet(t, a, dr["id"].(string))["status"] != "draft" {
		t.Fatal("a refused send changed the draft")
	}
	b.c.Do(t, http.MethodGet, "/lend-borrow/ious/"+dr["id"].(string), nil).Expect(t, http.StatusNotFound)
}

// The exact remaining amount after every step, through the API: steps
// apply in date order (not in the order they were recorded), a reported
// repayment counts only once confirmed, and the timeline and the lists
// agree with the calculation at each step.
func TestLendBorrowExactRemainingPerStep(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbStepA"), lbNew(t, s, "lbStepB")
	lbFriends(t, a, b)
	ist := time.Now().In(time.FixedZone("IST", 5*3600+1800))
	on := func(n int) string { return ist.AddDate(0, 0, -n).Format(day) }
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "10000", "currency": "INR", "given_on": on(20)})
	id := d["id"].(string)
	lbAct(t, b, id, "confirm", map[string]any{"version": lbVersion(d)}, http.StatusOK)
	pay := func(u lbUser, amount string, daysAgo int) map[string]any {
		return u.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments", map[string]any{"amount": amount, "paid_on": on(daysAgo)},
			"Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	}
	// Recorded out of date order.
	pay(a, "2500", 5)
	pay(a, "1000", 8)
	bd := pay(b, "3000", 2) // reported: not counted yet
	if lbMinor(bd["remaining"]) != 650000 {
		t.Fatalf("a reported repayment counted: %d", lbMinor(bd["remaining"]))
	}
	lbCheckInvariant(t, bd)
	var rid string
	for _, x := range bd["repayments"].([]any) {
		if rp := x.(map[string]any); rp["status"] == "reported" {
			rid = rp["id"].(string)
			a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+id+"/repayments/"+rid+"/confirm", map[string]any{"version": rp["version"]}).Expect(t, http.StatusOK)
		}
	}
	ad := lbGet(t, a, id)
	ad = lbAct(t, a, id, "forgive", map[string]any{"version": lbVersion(ad), "amount": "500"}, http.StatusOK).Data()
	lbCheckInvariant(t, ad)
	// Date order: 8 days ago 1,000 → 9,000; 5 days ago 2,500 → 6,500; 2 days ago 3,000 → 3,500; today 500 forgiven → 3,000.
	want := map[string]int64{"1000": 900000, "2500": 650000, "3000": 350000}
	for _, x := range ad["repayments"].([]any) {
		rp := x.(map[string]any)
		amt := fmt.Sprint(lbMinor(rp["amount"]) / 100)
		if lbMinor(rp["remaining_after"]) != want[amt] || lbMinor(rp["to_interest"]) != 0 || lbMinor(rp["to_principal"]) != lbMinor(rp["amount"]) {
			t.Fatalf("repayment of %s: %v", amt, rp)
		}
	}
	f := ad["forgiven"].([]any)[0].(map[string]any)
	if lbMinor(f["remaining_after"]) != 300000 || lbMinor(ad["remaining"]) != 300000 {
		t.Fatalf("after forgiving 500: %v / %d", f["remaining_after"], lbMinor(ad["remaining"]))
	}
	// Both people see the same figures at every step.
	bv := lbGet(t, b, id)
	lbCheckInvariant(t, bv)
	if lbMinor(bv["remaining"]) != 300000 || fmt.Sprint(bv["calculation"]) != fmt.Sprint(ad["calculation"]) {
		t.Fatalf("the borrower sees other figures: %v", bv["calculation"])
	}
	var steps []int64
	for _, e := range bv["timeline"].([]any) {
		if ev := e.(map[string]any); ev["kind"] == "repayment_confirmed" || ev["kind"] == "forgiven" {
			steps = append(steps, lbMinor(ev["remaining_after"]))
		}
	}
	// The timeline is in the order things happened (the 3,000 was confirmed after the other two).
	if fmt.Sprint(steps) != fmt.Sprint([]int64{650000, 900000, 350000, 300000}) {
		t.Fatalf("timeline steps: %v", steps)
	}
}

// Kitty position → group balance → IOU, end to end: the kitty position
// moved into group balances becomes a shared IOU for the same amount, the
// group balances to zero once, and repaying the IOU never touches the group.
func TestLendBorrowKittyPositionToGroupToIOU(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbKitA"), lbNew(t, s, "lbKitB")
	gid := a.c.Do(t, http.MethodPost, "/groups", map[string]any{"name": "Goa Trip", "group_type": "trip", "base_currency": "INR"}).
		Expect(t, http.StatusCreated).Data()["id"].(string)
	inv := a.c.Do(t, http.MethodPost, "/groups/"+gid+"/invitations", map[string]any{"kind": "link"}).Expect(t, http.StatusCreated).Data()
	b.c.Do(t, http.MethodPost, "/group-invitations/accept", map[string]any{"token": inv["token"]}).Expect(t, http.StatusOK)
	idem := func(u lbUser, path string, body map[string]any, status int) map[string]any {
		return u.c.Do(t, http.MethodPost, path, body, "Idempotency-Key", lbKey()).Expect(t, status).Data()
	}
	k := idem(a, "/groups/"+gid+"/kitties", map[string]any{"name": "Flat", "pledge_method": "equal", "pledge_total": "2000",
		"unexplained_treatment": "split_equally", "start": true}, http.StatusCreated)
	kid := k["id"].(string)
	for _, who := range []string{a.id, b.id} {
		idem(a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": who}, http.StatusCreated)
	}
	// A hands the kitty to B, who counts 1,900: A has a position in the kitty (how a shortfall is shared is the kitty's rule).
	ho := idem(a, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": b.id}, http.StatusCreated)["pending_handover"].(map[string]any)
	b.c.Do(t, http.MethodPost, "/kitties/"+kid+"/handovers/"+ho["id"].(string)+"/accept", map[string]any{"version": ho["version"], "received": "1900"}).
		Expect(t, http.StatusOK)
	kd := a.c.Do(t, http.MethodGet, "/kitties/"+kid, nil).Expect(t, http.StatusOK).Data()
	position := lbMinor(kd["my_net"])
	if position <= 0 {
		t.Fatalf("A has no position to move: %d", position)
	}
	a.c.Do(t, http.MethodPost, "/kitties/"+kid+"/move-position", map[string]any{"version": kd["version"]}).Expect(t, http.StatusOK)
	net := func(u lbUser) int64 {
		return lbMinor(u.c.Do(t, http.MethodGet, "/groups/"+gid+"/balances", nil).Expect(t, http.StatusOK).Data()["my_net"])
	}
	if net(a) != position || net(b) != -position {
		t.Fatalf("group balances after moving a position of %d: %d %d", position, net(a), net(b))
	}
	// B (who owes in the group) moves it to Lend & Borrow; A confirms.
	mv := idem(b, "/lend-borrow/group-conversions", map[string]any{"group_id": gid, "other_user_id": a.id}, http.StatusCreated)
	if lbMinor(mv["principal"]) != position || mv["origin"] != "group_conversion" || mv["my_role"] != "borrower" {
		t.Fatalf("IOU from the kitty position: %v", mv)
	}
	ad := lbAct(t, a, mv["id"].(string), "confirm", map[string]any{"version": lbVersion(mv)}, http.StatusOK).Data()
	if ad["status"] != "open" || lbMinor(ad["remaining"]) != position || ad["group_settlement_id"] == nil {
		t.Fatalf("confirmed: %v", ad)
	}
	if net(a) != 0 || net(b) != 0 {
		t.Fatalf("group balances after the IOU: %d %d", net(a), net(b))
	}
	st := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/settlements/"+ad["group_settlement_id"].(string), nil).Expect(t, http.StatusOK).Data()
	if st["converted_to_iou"] != true || st["payer_user_id"] != b.id || lbMinor(st["amount"]) != position {
		t.Fatalf("settlement: %v", st)
	}
	// Repaying the IOU changes the IOU only.
	bd := b.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+mv["id"].(string)+"/repayments", map[string]any{"amount": "450"}, "Idempotency-Key", lbKey()).
		Expect(t, http.StatusCreated).Data()
	rp := bd["repayments"].([]any)[0].(map[string]any)
	ad = a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+mv["id"].(string)+"/repayments/"+rp["id"].(string)+"/confirm", map[string]any{"version": rp["version"]}).
		Expect(t, http.StatusOK).Data()
	lbCheckInvariant(t, ad)
	if lbMinor(ad["remaining"]) != position-45000 || net(a) != 0 || net(b) != 0 {
		t.Fatalf("after a repayment: remaining %d, group %d %d", lbMinor(ad["remaining"]), net(a), net(b))
	}
	sum := a.c.Do(t, http.MethodGet, "/lend-borrow/summary", nil).Expect(t, http.StatusOK).Data()
	if lbMinor(sum["totals"].([]any)[0].(map[string]any)["owed_to_me"]) != position-45000 {
		t.Fatalf("A's summary: %v", sum["totals"])
	}
}

// Budgets never count lending transfers: neither one Montra records for a
// loan or a repayment, nor an expense linked to a loan afterwards (its
// spending leaves the budget and its drill-down); budget alerts follow.
func TestLendBorrowBudgetsExcludeLendingTransfers(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbBudA"), lbNew(t, s, "lbBudB")
	lbFriends(t, a, b)
	bank := createAccount(t, a.c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)
	bud := a.c.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Monthly", "budget_type": "total", "period": "monthly", "currency": "INR",
		"limit": "2000", "alert_forecast": false}).Expect(t, http.StatusCreated).Data()["id"].(string)
	read := func() (string, int) {
		s.RunJobs(t)
		p := a.c.Do(t, http.MethodGet, "/budgets/"+bud, nil).Expect(t, http.StatusOK).Data()["progress"].(map[string]any)
		return money(p, "spent"), len(a.c.Do(t, http.MethodGet, "/budgets/"+bud+"/transactions", nil).Expect(t, http.StatusOK).List())
	}
	createTx(t, a.c, map[string]any{"type": "expense", "account_id": bank, "amount": "300"})
	// A new lending transfer for money lent, and one for a repayment received.
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_name": "Rohan", "amount": "5000", "currency": "INR", "account_id": bank})
	a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+d["id"].(string)+"/repayments", map[string]any{"amount": "1000", "account_id": bank},
		"Idempotency-Key", lbKey()).Expect(t, http.StatusCreated)
	if sp, n := read(); sp != "300.00" || n != 1 {
		t.Fatalf("a lending transfer counted in the budget: spent %s, %d transactions", sp, n)
	}
	// An expense that was really money lent: counted until it is linked to the loan.
	paid := createTx(t, a.c, map[string]any{"type": "expense", "account_id": bank, "amount": "1700", "description": "UPI to Ravi"})["id"].(string)
	if sp, n := read(); sp != "2000.00" || n != 2 {
		t.Fatalf("before linking: spent %s, %d transactions", sp, n)
	}
	lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "1700", "currency": "INR", "transaction_id": paid})
	if sp, n := read(); sp != "300.00" || n != 1 {
		t.Fatalf("a linked expense still counts in the budget: spent %s, %d transactions", sp, n)
	}
	if lbBalance(t, a, bank) != 10000000-30000-500000+100000-170000 {
		t.Fatalf("balance: %d", lbBalance(t, a, bank))
	}
}

// lbExport runs a data export for u and returns its files by name.
func lbExport(t *testing.T, s *apitest.Server, u lbUser) map[string]string {
	t.Helper()
	ageReauth(s, t)
	u.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := u.c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := u.c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := u.c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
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
	return files
}

// The other person's own links never reach you, in the API or in your data
// export: their Gift Register record of an amount they forgave, their
// Things I Own item behind a thing they lent you, and what they did with
// their own transfer of a loan you declined. Item proposals are exported to
// both people.
func TestLendBorrowOtherPersonsLinksStayPrivate(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbPrivLinksA"), lbNew(t, s, "lbPrivLinksB")
	lbFriends(t, a, b)
	ist := time.Now().In(time.FixedZone("IST", 5*3600+1800))
	bank := createAccount(t, b.c, map[string]any{"name": "B Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000",
		"opening_date": ist.AddDate(0, 0, -30).Format(day)})["id"].(string)

	// B lent A some money, A confirmed, B forgave part of it (recorded on B's Gift Register).
	l := lbCreate(t, b, map[string]any{"direction": "lent", "counterpart_user_id": a.id, "amount": "50", "currency": "INR"})
	lid := l["id"].(string)
	lbAct(t, a, lid, "confirm", map[string]any{"version": lbVersion(l)}, http.StatusOK)
	fv := lbAct(t, b, lid, "forgive", map[string]any{"version": lbVersion(lbGet(t, b, lid)), "amount": "10"}, http.StatusOK).Data()
	gift, _ := fv["forgiven"].([]any)[0].(map[string]any)["gift_record_id"].(string)
	if gift == "" {
		t.Fatal("B's forgiveness is not on B's Gift Register")
	}
	if f := lbGet(t, a, lid)["forgiven"].([]any)[0].(map[string]any); f["gift_record_id"] != nil || f["counts_as_gift_given"] != true {
		t.Fatalf("A sees B's Gift Register record: %v", f)
	}

	// B lent A a drill from B's Things I Own; A confirmed it and proposed a later due-back date.
	owned := uuid.New()
	s.Env.ExecWorker(t, `insert into owned_items (id, user_id, name, currency, purchase_price_minor, purchased_on, source)
		values ($1,$2,'Drill','INR',500000,current_date,'manual')`, owned, b.id)
	it := b.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "lent", "counterpart_user_id": a.id, "item_name": "Drill",
		"condition": "good", "owned_item_id": owned}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	iid := it["id"].(string)
	if it["owned_item_id"] != owned.String() {
		t.Fatalf("B's link to Things I Own: %v", it["owned_item_id"])
	}
	ai := lbItemAct(t, a, iid, "acknowledge", map[string]any{"version": it["version"], "accept": true}, http.StatusOK).Data()
	if ai["owned_item_id"] != nil {
		t.Fatalf("A sees B's owned item: %v", ai["owned_item_id"])
	}
	lbItemAct(t, a, iid, "proposals", map[string]any{"version": ai["version"], "due_back_on": ist.AddDate(0, 0, 9).Format(day)}, http.StatusOK)

	// B recorded a loan to A out of B's bank account; A declined; B kept the transfer.
	d := lbCreate(t, b, map[string]any{"direction": "lent", "counterpart_user_id": a.id, "amount": "20", "currency": "INR", "account_id": bank})
	did := d["id"].(string)
	lbAct(t, a, did, "decline", map[string]any{"version": lbVersion(d)}, http.StatusOK)
	bd := lbAct(t, b, did, "declined-transfer", map[string]any{"version": lbVersion(lbGet(t, b, did)), "action": "keep"}, http.StatusOK).Data()
	if !lbHas(lbTimelineKinds(bd), "declined_transfer_kept") || lbHas(lbTimelineKinds(lbGet(t, a, did)), "declined_transfer_kept") {
		t.Fatal("only B sees what B did with B's transfer")
	}

	files := lbExport(t, s, a)
	for _, sec := range []string{"lend_borrow_ious", "lend_borrow_forgiven", "lend_borrow_item_loans", "lend_borrow_events", "lend_borrow_item_change_proposals"} {
		if _, ok := files[sec+".json"]; !ok {
			t.Fatalf("A's export misses %s", sec)
		}
	}
	if !strings.Contains(files["lend_borrow_item_change_proposals.json"], iid) || !strings.Contains(files["lend_borrow_item_loans.json"], "Drill") {
		t.Fatal("A's export misses the shared item loan or its proposal")
	}
	for _, leak := range []string{gift, owned.String(), "declined_transfer_kept"} {
		for name, body := range files {
			if strings.HasPrefix(name, "lend_borrow_") && strings.Contains(body, leak) {
				t.Fatalf("A's export (%s) has B's own link %s", name, leak)
			}
		}
	}
	// B's own export keeps all of it.
	mine := lbExport(t, s, b)
	if !strings.Contains(mine["lend_borrow_forgiven.json"], gift) || !strings.Contains(mine["lend_borrow_item_loans.json"], owned.String()) ||
		!strings.Contains(mine["lend_borrow_events.json"], "declined_transfer_kept") || !strings.Contains(mine["lend_borrow_ious.json"], "declined_transfer_kept_at") {
		t.Fatal("B's export misses B's own links")
	}
}

// Between people who blocked each other shared records are read-only
// history, so nothing on them counts as waiting for an answer; unblocking
// brings the questions back.
func TestLendBorrowNothingWaitsAcrossABlock(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "lbWaitBlockA"), lbNew(t, s, "lbWaitBlockB")
	lbFriends(t, a, b)
	d := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_user_id": b.id, "amount": "100", "currency": "INR"})
	it := a.c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "lent", "counterpart_user_id": b.id, "item_name": "Tent",
		"condition": "good"}, "Idempotency-Key", lbKey()).Expect(t, http.StatusCreated).Data()
	waiting := func() float64 {
		return b.c.Do(t, http.MethodGet, "/lend-borrow/summary", nil).Expect(t, http.StatusOK).Data()["waiting_for_me"].(float64)
	}
	if w := waiting(); w != 2 {
		t.Fatalf("before the block B waits for %v answers, want 2", w)
	}
	b.c.Do(t, http.MethodPost, "/users/"+a.id+"/block", nil).Expect(t, http.StatusOK)
	bd := lbGet(t, b, d["id"].(string))
	if w := waiting(); w != 0 || len(bd["waiting_for_me"].([]any)) != 0 || bd["read_only"] != true {
		t.Fatalf("after the block: summary %v, loan %v (read_only %v)", w, bd["waiting_for_me"], bd["read_only"])
	}
	if bi := lbItem(t, b, it["id"].(string)); lbActions(bi)["acknowledge"] != false {
		t.Fatalf("a read-only item asks for confirmation: %v", bi["actions"])
	}
	b.c.Do(t, http.MethodDelete, "/users/"+a.id+"/block", nil).Expect(t, http.StatusOK)
	if w := waiting(); w != 2 {
		t.Fatalf("after unblocking B waits for %v answers, want 2", w)
	}
}
