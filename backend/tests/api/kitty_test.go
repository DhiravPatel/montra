package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// Kitty — Group Pool (docs/PENDING_FEATURE.md §1, ADR-055).

type ktUser struct {
	c    *apitest.Client
	id   string
	name string
}

func ktNew(t *testing.T, s *apitest.Server, name string) ktUser {
	t.Helper()
	c, _ := s.Login(t, s.Register(t, name))
	me := c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()
	return ktUser{c: c, id: me["account"].(map[string]any)["id"].(string), name: "Test " + name}
}

func ktKey() string { return "kt-" + uuid.NewString() }

// ktGroup creates an INR group owned by owner with the others as members.
func ktGroup(t *testing.T, owner ktUser, others ...ktUser) string {
	t.Helper()
	gid := owner.c.Do(t, http.MethodPost, "/groups", map[string]any{"name": "Goa Trip", "group_type": "trip", "base_currency": "INR"}).
		Expect(t, http.StatusCreated).Data()["id"].(string)
	for _, o := range others {
		inv := owner.c.Do(t, http.MethodPost, "/groups/"+gid+"/invitations", map[string]any{"kind": "link"}).Expect(t, http.StatusCreated).Data()
		o.c.Do(t, http.MethodPost, "/group-invitations/accept", map[string]any{"token": inv["token"]}).Expect(t, http.StatusOK)
	}
	return gid
}

func ktM(v any) int64 { return int64(v.(map[string]any)["amount_minor"].(float64)) }

func ktGet(t *testing.T, u ktUser, id string) map[string]any {
	t.Helper()
	d := u.c.Do(t, http.MethodGet, "/kitties/"+id, nil).Expect(t, http.StatusOK).Data()
	ktCheck(t, d)
	return d
}

func ktV(d map[string]any) float64 { return d["version"].(float64) }

func ktPost(t *testing.T, u ktUser, path string, body map[string]any, status int) *apitest.Response {
	t.Helper()
	return u.c.Do(t, http.MethodPost, path, body).Expect(t, status)
}

func ktIdem(t *testing.T, u ktUser, path string, body map[string]any, status int) *apitest.Response {
	t.Helper()
	return u.c.Do(t, http.MethodPost, path, body, "Idempotency-Key", ktKey()).Expect(t, status)
}

func ktCode(r *apitest.Response) string {
	e, _ := r.Body["error"].(map[string]any)
	ds, _ := e["details"].([]any)
	if len(ds) == 0 {
		return ""
	}
	c, _ := ds[0].(map[string]any)["code"].(string)
	return c
}

func ktParam(r *apitest.Response, k string) string {
	e, _ := r.Body["error"].(map[string]any)
	ds, _ := e["details"].([]any)
	if len(ds) == 0 {
		return ""
	}
	p, _ := ds[0].(map[string]any)["params"].(map[string]any)
	v, _ := p[k].(string)
	return v
}

// ktCheck asserts the acceptance criteria on every read:
//   - cash on hand = confirmed contributions − kitty expenses + advances −
//     confirmed refunds + top-ups ± discrepancies ± carry, exactly;
//   - Σ positions + Σ advances = cash on hand;
//   - each net = position + advances (and, where shown, position =
//     contributed − shares + adjustments);
//   - a frozen close plan sums to zero and every line expands.
func ktCheck(t *testing.T, d map[string]any) {
	t.Helper()
	cash := ktM(d["cash_on_hand"])
	c := d["cash"].(map[string]any)
	parts := ktM(c["contributions"]) - ktM(c["expenses"]) + ktM(c["advances"]) - ktM(c["refunds"]) + ktM(c["top_ups"]) + ktM(c["discrepancies"]) + ktM(c["carry"])
	if parts != cash || ktM(c["total"]) != cash {
		t.Fatalf("cash on hand %d, breakdown %d (total %d): %v", cash, parts, ktM(c["total"]), c)
	}
	var pos, adv int64
	for _, x := range d["members"].([]any) {
		m := x.(map[string]any)
		pos += ktM(m["position"])
		adv += ktM(m["advances"])
		if ktM(m["net"]) != ktM(m["position"])+ktM(m["advances"]) {
			t.Fatalf("net != position + advances: %v", m)
		}
		if m["contributed"] != nil && ktM(m["position"]) != ktM(m["contributed"])-ktM(m["shares"])+ktM(m["adjustments"]) {
			t.Fatalf("position does not expand: %v", m)
		}
	}
	if pos+adv != cash {
		t.Fatalf("Σ positions %d + Σ advances %d != cash on hand %d", pos, adv, cash)
	}
	if p, ok := d["close_plan"].(map[string]any); ok && p != nil {
		ktPlanCheck(t, p)
	}
}

func ktPlanCheck(t *testing.T, p map[string]any) {
	t.Helper()
	if ktM(p["sum"]) != 0 {
		t.Fatalf("plan does not sum to zero: %v", p["sum"])
	}
	var sum, ent int64
	for _, x := range p["lines"].([]any) {
		l := x.(map[string]any)
		sum += ktM(l["settle"])
		ent += ktM(l["entitlement"])
		if ktM(l["entitlement"]) != ktM(l["net"])+ktM(l["rule_adjustment"])-ktM(l["treat_share"]) {
			t.Fatalf("entitlement does not expand: %v", l)
		}
		if l["contributed"] != nil && ktM(l["position"]) != ktM(l["contributed"])-ktM(l["shares"])+ktM(l["adjustments"]) {
			t.Fatalf("plan position does not expand: %v", l)
		}
	}
	if sum != 0 || ent != ktM(p["cash_on_hand"])-ktM(p["treat"]) {
		t.Fatalf("plan: Σ settle %d, Σ entitlements %d, cash %d, treat %d", sum, ent, ktM(p["cash_on_hand"]), ktM(p["treat"]))
	}
}

func ktMember(t *testing.T, d map[string]any, uid string) map[string]any {
	t.Helper()
	for _, x := range d["members"].([]any) {
		m := x.(map[string]any)
		if m["person"].(map[string]any)["user_id"] == uid {
			return m
		}
	}
	t.Fatalf("member %s missing", uid)
	return nil
}

func ktNotices(t *testing.T, u ktUser) []string {
	t.Helper()
	var out []string
	for _, n := range u.c.Do(t, http.MethodGet, "/notifications?category=kitty", nil).Expect(t, http.StatusOK).List() {
		m := n.(map[string]any)
		out = append(out, m["title"].(string)+" | "+m["body"].(string))
	}
	return out
}

func ktHasNotice(t *testing.T, u ktUser, title string) {
	t.Helper()
	for _, n := range ktNotices(t, u) {
		if strings.HasPrefix(n, title+" |") {
			return
		}
	}
	t.Fatalf("%s has no notification %q: %v", u.name, title, ktNotices(t, u))
}

func ktContribution(t *testing.T, d map[string]any, status, contributor string) map[string]any {
	t.Helper()
	for _, x := range d["contributions"].([]any) {
		c := x.(map[string]any)
		if c["status"] == status && c["contributor"].(map[string]any)["user_id"] == contributor {
			return c
		}
	}
	t.Fatalf("no %s contribution by %s in %v", status, contributor, d["contributions"])
	return nil
}

func ktExpense(t *testing.T, u ktUser, gid string, body map[string]any, status int) *apitest.Response {
	t.Helper()
	return u.c.Do(t, http.MethodPost, "/groups/"+gid+"/expenses", body, "Idempotency-Key", ktKey()).Expect(t, status)
}

func ktParts(ids ...string) []map[string]any {
	var out []map[string]any
	for _, id := range ids {
		out = append(out, map[string]any{"user_id": id})
	}
	return out
}

func ktCashFlow(t *testing.T, u ktUser, from, to string) (int64, int64) {
	t.Helper()
	cf := u.c.Do(t, http.MethodGet, "/analytics/cash-flow?from="+from+"&to="+to, nil).Expect(t, http.StatusOK).Data()
	var inc, exp int64 // every currency (only ever compared with itself or 0)
	for _, x := range cf["totals"].([]any) {
		tot := x.(map[string]any)
		inc += ktM(tot["income"])
		exp += ktM(tot["net_expense"])
	}
	return inc, exp
}

// The whole life of a kitty held by someone other than its creator:
// holder acceptance, reported and confirmed contributions (an unconfirmed
// one never changes cash), idempotency and versions, a kitty-paid expense
// left out of group balances, insufficient funds and the holder's advance,
// low balance, top-ups, a cash count with an unexplained difference, leave
// and archive guards, close by usage with settlements, safe notifications
// and 404 for everyone outside the group.
func TestKittyLifecycle(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c, outsider := ktNew(t, s, "ktOwner"), ktNew(t, s, "ktHolder"), ktNew(t, s, "ktMember"), ktNew(t, s, "ktOutsider")
	gid := ktGroup(t, a, b, c)

	// A: create with B as holder, equal 1,000 each, alert at 500, start now.
	create := map[string]any{"name": "Goa fund", "holder_user_id": b.id, "pledge_method": "equal", "pledge_per_person": "1000",
		"alert_level": "500", "start": true}
	key := ktKey()
	d := a.c.Do(t, http.MethodPost, "/groups/"+gid+"/kitties", create, "Idempotency-Key", key).Expect(t, http.StatusCreated).Data()
	kid := d["id"].(string)
	if d["state"] != "draft" || d["holder_accepted"] != false || d["start_requested"] != true || ktM(d["pledged"]) != 300000 {
		t.Fatalf("created: %v", d)
	}
	again := a.c.Do(t, http.MethodPost, "/groups/"+gid+"/kitties", create, "Idempotency-Key", key).Expect(t, http.StatusCreated)
	if again.Data()["id"] != kid {
		t.Fatal("an idempotent retry created another kitty")
	}
	// A draft is visible to its creator and holder only; non-members get 404.
	c.c.Do(t, http.MethodGet, "/kitties/"+kid, nil).Expect(t, http.StatusNotFound)
	outsider.c.Do(t, http.MethodGet, "/kitties/"+kid, nil).Expect(t, http.StatusNotFound)
	outsider.c.Do(t, http.MethodGet, "/groups/"+gid+"/kitties", nil).Expect(t, http.StatusNotFound)
	// Nobody becomes a holder without accepting: A can't start collecting.
	if r := ktPost(t, a, "/kitties/"+kid+"/accept-holding", map[string]any{"version": ktV(d)}, http.StatusForbidden); r == nil {
		t.Fatal()
	}
	if ktIdem(t, c, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1"}, http.StatusNotFound) == nil {
		t.Fatal()
	}
	s.RunJobs(t)
	ktHasNotice(t, b, "You've been asked to hold a kitty in Goa Trip.")
	bd := ktGet(t, b, kid)
	ktPost(t, b, "/kitties/"+kid+"/accept-holding", map[string]any{"version": ktV(bd) - 1}, http.StatusConflict)
	bd = ktPost(t, b, "/kitties/"+kid+"/accept-holding", map[string]any{"version": ktV(bd)}, http.StatusOK).Data()
	if bd["state"] != "collecting" || bd["holder_accepted"] != true || bd["my_role"] != "holder" {
		t.Fatalf("accepted: %v", bd)
	}
	s.RunJobs(t)
	ktHasNotice(t, c, "You've been added to a kitty in Goa Trip.")
	for _, u := range []ktUser{a, b, c} {
		for _, n := range ktNotices(t, u) {
			if strings.ContainsAny(n, "₹0123456789") || strings.Contains(n, "Goa fund") && !strings.Contains(n, "Goa fund is") {
				t.Fatalf("unsafe notification text: %s", n)
			}
		}
	}

	// C reports 1,000: it waits for the holder and changes nothing.
	ckey := ktKey()
	cbody := map[string]any{"amount": "1000", "method": "upi"}
	cd := c.c.Do(t, http.MethodPost, "/kitties/"+kid+"/contributions", cbody, "Idempotency-Key", ckey).Expect(t, http.StatusCreated).Data()
	ktCheck(t, cd)
	c.c.Do(t, http.MethodPost, "/kitties/"+kid+"/contributions", cbody, "Idempotency-Key", ckey).Expect(t, http.StatusCreated)
	if ktM(cd["cash_on_hand"]) != 0 || ktM(cd["my_pending"]) != 100000 || len(cd["contributions"].([]any)) != 1 {
		t.Fatalf("a reported contribution changed cash, or the retry duplicated it: %v", cd["cash_on_hand"])
	}
	s.RunJobs(t)
	ktHasNotice(t, b, "A contribution is waiting for your confirmation.")
	bd = ktGet(t, b, kid)
	if bd["to_confirm"].(float64) != 1 {
		t.Fatalf("to confirm: %v", bd["to_confirm"])
	}
	cc := ktContribution(t, bd, "reported", c.id)
	ktPost(t, c, "/kitties/"+kid+"/contributions/"+cc["id"].(string)+"/confirm", map[string]any{"version": cc["version"]}, http.StatusForbidden)
	bd = ktPost(t, b, "/kitties/"+kid+"/contributions/"+cc["id"].(string)+"/confirm", map[string]any{"version": cc["version"]}, http.StatusOK).Data()
	ktCheck(t, bd)
	if ktM(bd["cash_on_hand"]) != 100000 {
		t.Fatalf("confirmed cash: %v", bd["cash_on_hand"])
	}
	s.RunJobs(t)
	ktHasNotice(t, c, "Your kitty contribution was confirmed.")

	// A pays 1,000 from her account: a kitty transfer, never spending. B
	// first marks it not received, then confirms it.
	day := time.Now().Format("2006-01-02")
	from, to := time.Now().AddDate(0, 0, -100).Format("2006-01-02"), time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	acctA := createAccount(t, a.c, map[string]any{"name": "HDFC", "account_type": "bank", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	acctB := createAccount(t, b.c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "0"})["id"].(string)
	incA, expA := ktCashFlow(t, a, from, to)
	incB, expB := ktCashFlow(t, b, from, to)
	ad := ktIdem(t, a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000", "paid_on": day, "account_id": acctA}, http.StatusCreated).Data()
	ac := ktContribution(t, ad, "reported", a.id)
	if ac["my_transaction_id"] == nil || balance(t, a.c, acctA) != "4000.00" {
		t.Fatalf("A's linked transfer: %v balance %s", ac["my_transaction_id"], balance(t, a.c, acctA))
	}
	bd = ktGet(t, b, kid)
	ac = ktContribution(t, bd, "reported", a.id)
	if ac["my_transaction_id"] != nil {
		t.Fatal("the holder sees the contributor's personal transaction")
	}
	bd = ktPost(t, b, "/kitties/"+kid+"/contributions/"+ac["id"].(string)+"/dispute", map[string]any{"version": ac["version"], "note": "Not in my UPI yet"},
		http.StatusOK).Data()
	if ktM(bd["cash_on_hand"]) != 100000 {
		t.Fatal("a disputed contribution changed cash")
	}
	s.RunJobs(t)
	ktHasNotice(t, a, "Your kitty contribution was marked not received.")
	ac = ktContribution(t, bd, "disputed", a.id)
	bd = ktPost(t, b, "/kitties/"+kid+"/contributions/"+ac["id"].(string)+"/confirm", map[string]any{"version": ac["version"], "account_id": acctB},
		http.StatusOK).Data()
	if ktM(bd["cash_on_hand"]) != 200000 || balance(t, b.c, acctB) != "1000.00" {
		t.Fatalf("after confirming A: cash %v, B's wallet %s", bd["cash_on_hand"], balance(t, b.c, acctB))
	}
	// The holder records their own 1,000: confirmed at once.
	bd = ktIdem(t, b, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000"}, http.StatusCreated).Data()
	ktCheck(t, bd)
	if ktM(bd["cash_on_hand"]) != 300000 || bd["paid_count"].(float64) != 3 || bd["pledged_count"].(float64) != 3 || bd["not_yet_paid"] != nil {
		t.Fatalf("all paid: %v %v %v", bd["cash_on_hand"], bd["paid_count"], bd["not_yet_paid"])
	}
	// Money held for others is never income; a contribution is never spending.
	if i, e := ktCashFlow(t, a, from, to); i != incA || e != expA {
		t.Fatalf("A's income/spending changed: %d/%d → %d/%d", incA, expA, i, e)
	}
	if i, e := ktCashFlow(t, b, from, to); i != incB || e != expB {
		t.Fatalf("B's income/spending changed: %d/%d → %d/%d", incB, expB, i, e)
	}
	// Privacy: a plain member sees counts, not who has paid.
	cd = ktGet(t, c, kid)
	if cd["not_yet_paid"] != nil || ktMember(t, cd, a.id)["contributed"] != nil || ktMember(t, cd, c.id)["contributed"] == nil ||
		len(cd["contributions"].([]any)) != 1 {
		t.Fatalf("member view leaks payment details: %v", cd["members"])
	}
	for _, h := range cd["history"].([]any) {
		e := h.(map[string]any)
		if strings.HasPrefix(e["kind"].(string), "contribution_") && e["subject"].(map[string]any)["user_id"] != c.id {
			t.Fatalf("history leaks another member's contribution: %v", e)
		}
	}
	// Held for others (holder's personal view), once B picks the account.
	if bd = u2(t, b, http.MethodPut, "/kitties/"+kid+"/holder-account", map[string]any{"account_id": acctB}); bd["my_account_id"] != acctB {
		t.Fatalf("holder account: %v", bd["my_account_id"])
	}
	if u2(t, c, http.MethodGet, "/kitties/"+kid, nil)["my_account_id"] != nil {
		t.Fatal("a member sees the holder's account")
	}
	held := b.c.Do(t, http.MethodGet, "/kitties/held", nil).Expect(t, http.StatusOK).List()
	if len(held) != 1 || held[0].(map[string]any)["account_id"] != acctB || ktM(held[0].(map[string]any)["held_for_others"]) != 200000 {
		t.Fatalf("held for others: %v", held)
	}

	// A kitty-paid expense: 1,500 shared by all three. Group balances do not move.
	r := ktExpense(t, c, gid, map[string]any{"description": "Fuel", "amount": "1500", "participants": ktParts(a.id, b.id, c.id),
		"payer_kitty_id": kid, "payers": []map[string]any{{"user_id": c.id}}}, http.StatusUnprocessableEntity)
	_ = r
	exp := ktExpense(t, c, gid, map[string]any{"description": "Fuel", "amount": "1500", "participants": ktParts(a.id, b.id, c.id),
		"payer_kitty_id": kid}, http.StatusCreated).Data()
	if exp["paid_by_kitty"] == nil || len(exp["payers"].([]any)) != 0 || ktM(exp["paid_by_kitty"].(map[string]any)["amount"]) != 150000 {
		t.Fatalf("kitty expense: %v", exp)
	}
	bal := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/balances", nil).Expect(t, http.StatusOK).Data()
	for _, x := range bal["balances"].([]any) {
		if ktM(x.(map[string]any)["net"]) != 0 {
			t.Fatalf("a kitty expense moved group balances: %v", bal["balances"])
		}
	}
	cd = ktGet(t, c, kid)
	if cd["state"] != "active" || ktM(cd["cash_on_hand"]) != 150000 || ktM(cd["my_position"]) != 50000 {
		t.Fatalf("after the expense: %v %v %v", cd["state"], cd["cash_on_hand"], cd["my_position"])
	}
	// More than the cash on hand: refused for a member, an advance for the holder.
	r = ktExpense(t, c, gid, map[string]any{"description": "Hotel", "amount": "2100", "participants": ktParts(a.id, b.id, c.id), "payer_kitty_id": kid},
		http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_insufficient_funds" || ktParam(r, "can_advance") != "false" || ktParam(r, "available") != "1500.00" || ktParam(r, "shortfall") != "600.00" {
		t.Fatalf("member over the cash: %s %v", ktCode(r), r.Body)
	}
	r = ktExpense(t, b, gid, map[string]any{"description": "Hotel", "amount": "2100", "participants": ktParts(a.id, b.id, c.id), "payer_kitty_id": kid},
		http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_insufficient_funds" || ktParam(r, "can_advance") != "true" {
		t.Fatalf("holder over the cash: %v", r.Body)
	}
	ktExpense(t, c, gid, map[string]any{"description": "Hotel", "amount": "2100", "participants": ktParts(a.id, b.id, c.id), "payer_kitty_id": kid,
		"kitty_advance": true}, http.StatusUnprocessableEntity)
	ktExpense(t, outsider, gid, map[string]any{"description": "x", "amount": "1", "participants": ktParts(a.id), "payer_kitty_id": kid}, http.StatusNotFound)
	hotel := ktExpense(t, b, gid, map[string]any{"description": "Hotel", "amount": "2100", "participants": ktParts(a.id, b.id, c.id), "payer_kitty_id": kid,
		"kitty_advance": true}, http.StatusCreated).Data()
	if ktM(hotel["paid_by_kitty"].(map[string]any)["advance"]) != 60000 {
		t.Fatalf("advance: %v", hotel["paid_by_kitty"])
	}
	bd = ktGet(t, b, kid)
	if ktM(bd["cash_on_hand"]) != 0 || ktM(bd["my_advances"]) != 60000 || ktM(bd["cash"].(map[string]any)["advances"]) != 60000 {
		t.Fatalf("after the advance: %v %v", bd["cash_on_hand"], bd["my_advances"])
	}
	s.RunJobs(t)
	ktHasNotice(t, b, "Goa fund is running low.")
	ktHasNotice(t, a, "Goa fund is running low.") // the group owner is an admin
	// Voiding a confirmed contribution would make cash negative: refused.
	cc = ktContribution(t, bd, "confirmed", c.id)
	r = ktPost(t, b, "/kitties/"+kid+"/contributions/"+cc["id"].(string)+"/void", map[string]any{"version": cc["version"], "reason": "Duplicate"},
		http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_insufficient_funds" {
		t.Fatalf("void below zero: %s", ktCode(r))
	}
	// Editing a kitty expense recomputes everything (shares change, advance kept).
	fuel := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/expenses/"+exp["id"].(string), nil).Expect(t, http.StatusOK).Data()
	u := a.c.Do(t, http.MethodPatch, "/groups/"+gid+"/expenses/"+exp["id"].(string), map[string]any{"description": "Fuel", "amount": "1200",
		"participants": ktParts(a.id, b.id, c.id), "payer_kitty_id": kid, "version": fuel["version"]}).Expect(t, http.StatusOK).Data()
	if ktM(u["paid_by_kitty"].(map[string]any)["amount"]) != 120000 {
		t.Fatalf("edited: %v", u["paid_by_kitty"])
	}
	a.c.Do(t, http.MethodPatch, "/groups/"+gid+"/expenses/"+exp["id"].(string), map[string]any{"description": "Fuel", "amount": "1200",
		"participants": ktParts(a.id, b.id, c.id), "version": u["version"]}).Expect(t, http.StatusUnprocessableEntity)
	bd = ktGet(t, b, kid)
	if ktM(bd["cash_on_hand"]) != 30000 {
		t.Fatalf("cash after the edit: %v", bd["cash_on_hand"])
	}

	// Top-up: C (a member) previews and requests 3,000 split equally.
	pv := ktPost(t, c, "/kitties/"+kid+"/top-ups/preview", map[string]any{"amount": "3000"}, http.StatusOK).Data()
	if len(pv["shares"].([]any)) != 3 || ktM(pv["shares"].([]any)[0].(map[string]any)["amount"]) != 100000 {
		t.Fatalf("preview: %v", pv)
	}
	bd = ktIdem(t, b, "/kitties/"+kid+"/top-ups", map[string]any{"amount": "3000"}, http.StatusCreated).Data()
	if ktM(bd["pledged"]) != 600000 || bd["paid_count"].(float64) != 0 {
		t.Fatalf("after the top-up request: %v %v", bd["pledged"], bd["paid_count"])
	}
	s.RunJobs(t)
	ktHasNotice(t, c, "A top-up was requested for Goa fund.")
	for _, who := range []ktUser{a, b, c} {
		bd = ktIdem(t, b, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": who.id}, http.StatusCreated).Data()
	}
	ktCheck(t, bd)
	if ktM(bd["cash_on_hand"]) != 330000 {
		t.Fatalf("after top-ups: %v", bd["cash_on_hand"])
	}

	// Count the cash: matches; then 100 short, recorded as unexplained
	// (holder absorbs: a debt of the holder), visible to every member.
	bd = ktIdem(t, b, "/kitties/"+kid+"/cash-counts", map[string]any{"lines": []map[string]any{{"kind": "note", "value": "500", "quantity": 6},
		{"kind": "note", "value": "100", "quantity": 3}}}, http.StatusCreated).Data()
	if bd["cash_counts"].([]any)[0].(map[string]any)["outcome"] != "matches" {
		t.Fatalf("count: %v", bd["cash_counts"])
	}
	r = ktIdem(t, b, "/kitties/"+kid+"/cash-counts", map[string]any{"counted": "3200"}, http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_count_differs" || ktParam(r, "difference") != "-100.00" {
		t.Fatalf("count differs: %v", r.Body)
	}
	ktIdem(t, c, "/kitties/"+kid+"/cash-counts", map[string]any{"counted": "3300"}, http.StatusForbidden)
	bd = ktIdem(t, b, "/kitties/"+kid+"/cash-counts", map[string]any{"counted": "3200", "reason": "unexplained"}, http.StatusCreated).Data()
	if ktM(bd["cash_on_hand"]) != 320000 || ktM(ktMember(t, bd, b.id)["adjustments"]) != -10000 {
		t.Fatalf("after the discrepancy: %v %v", bd["cash_on_hand"], ktMember(t, bd, b.id))
	}
	cd = ktGet(t, c, kid)
	if len(cd["discrepancies"].([]any)) != 1 || ktM(cd["discrepancies"].([]any)[0].(map[string]any)["amount"]) != -10000 {
		t.Fatalf("the discrepancy is not visible to members: %v", cd["discrepancies"])
	}

	// Guards: C can't leave with an open position, B must hand over first,
	// the group can't be archived with an active kitty.
	r = c.c.Do(t, http.MethodDelete, "/groups/"+gid+"/members/"+c.id, nil).Expect(t, http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_position_open" {
		t.Fatalf("leave: %s", ktCode(r))
	}
	r = b.c.Do(t, http.MethodDelete, "/groups/"+gid+"/members/"+b.id, nil).Expect(t, http.StatusUnprocessableEntity)
	if ktCode(r) != "hand_over_first" {
		t.Fatalf("holder leave: %s", ktCode(r))
	}
	r = a.c.Do(t, http.MethodPost, "/groups/"+gid+"/archive", nil).Expect(t, http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_active" {
		t.Fatalf("archive: %s", ktCode(r))
	}

	// Every rule's plan sums to zero; remainders land on the holder.
	for _, rule := range []string{"return_by_usage", "return_equally", "return_by_contribution", "donate", "roll_over"} {
		p := c.c.Do(t, http.MethodGet, "/kitties/"+kid+"/close-plan?rule="+rule, nil).Expect(t, http.StatusOK).Data()
		ktPlanCheck(t, p)
		if p["frozen"] != false || p["rule"] != rule {
			t.Fatalf("preview %s: %v", rule, p)
		}
	}

	// Close by usage.
	ktPost(t, c, "/kitties/"+kid+"/close", map[string]any{"version": ktV(bd)}, http.StatusForbidden)
	bd = ktGet(t, b, kid)
	bd = ktPost(t, b, "/kitties/"+kid+"/close", map[string]any{"version": ktV(bd)}, http.StatusOK).Data()
	if bd["state"] != "closing" || bd["close_plan"] == nil || bd["close_plan"].(map[string]any)["frozen"] != true {
		t.Fatalf("closing: %v", bd["state"])
	}
	ktIdem(t, c, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1"}, http.StatusConflict)
	ktExpense(t, b, gid, map[string]any{"description": "Late", "amount": "1", "participants": ktParts(b.id), "payer_kitty_id": kid}, http.StatusConflict)
	s.RunJobs(t)
	ktHasNotice(t, c, "Goa fund is closing. Check your settle-up.")
	for _, x := range bd["settlements"].([]any) {
		st := x.(map[string]any)
		payer, payee := st["payer"].(map[string]any)["user_id"].(string), st["payee"].(map[string]any)["user_id"].(string)
		users := map[string]ktUser{a.id: a, b.id: b, c.id: c}
		d := ktPost(t, users[payer], "/kitties/"+kid+"/settlements/"+st["id"].(string)+"/report", map[string]any{"version": st["version"], "method": "upi"},
			http.StatusOK).Data()
		ktCheck(t, d)
		for _, y := range d["settlements"].([]any) {
			if y.(map[string]any)["id"] == st["id"] {
				st = y.(map[string]any)
			}
		}
		if ktM(d["cash_on_hand"]) != ktM(bd["cash_on_hand"]) {
			t.Fatal("a reported settlement changed cash before it was confirmed")
		}
		bd = ktPost(t, users[payee], "/kitties/"+kid+"/settlements/"+st["id"].(string)+"/confirm", map[string]any{"version": st["version"]},
			http.StatusOK).Data()
		ktCheck(t, bd)
	}
	bd = ktGet(t, b, kid)
	if bd["state"] != "closed" {
		t.Fatalf("not closed: %v", bd["state"])
	}
	for _, x := range bd["members"].([]any) {
		m := x.(map[string]any)
		if m["person"].(map[string]any)["user_id"] != b.id && ktM(m["net"]) != 0 {
			t.Fatalf("a member still has a position after closing: %v", m)
		}
	}
	if ktM(bd["cash_on_hand"]) != ktM(ktMember(t, bd, b.id)["net"]) {
		t.Fatal("after closing the holder keeps exactly their own net")
	}
	s.RunJobs(t)
	ktHasNotice(t, b, "Goa fund is closed.") // not the person whose confirmation closed it
	act := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/activity", nil).Expect(t, http.StatusOK).Data()
	if !strings.Contains(fmt.Sprint(act["events"]), "kitty_closed") || !strings.Contains(fmt.Sprint(act["events"]), "kitty_name:Goa fund") {
		t.Fatalf("no summary card in the group feed: %v", act["events"])
	}
	a.c.Do(t, http.MethodPost, "/groups/"+gid+"/archive", nil).Expect(t, http.StatusOK)
}

func u2(t *testing.T, u ktUser, method, path string, body map[string]any) map[string]any {
	t.Helper()
	return u.c.Do(t, method, path, body).Expect(t, http.StatusOK).Data()
}

// A handover with a shortfall (attributed to the outgoing holder, who
// absorbs it by default, spec §1.6 G3, even when the kitty splits
// unexplained count differences equally), then the chain "kitty position →
// group balances → IOU" through Lend & Borrow.
func TestKittyHandoverAndPositionToIOU(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := ktNew(t, s, "ktHandA"), ktNew(t, s, "ktHandB")
	gid := ktGroup(t, a, b)
	d := ktIdem(t, a, "/groups/"+gid+"/kitties", map[string]any{"name": "Flat", "pledge_method": "equal", "pledge_total": "2000",
		"unexplained_treatment": "split_equally", "start": true}, http.StatusCreated).Data()
	kid := d["id"].(string)
	if d["state"] != "collecting" || d["holder_accepted"] != true {
		t.Fatalf("self-held kitty starts at once: %v", d["state"])
	}
	for _, who := range []string{a.id, b.id} {
		d = ktIdem(t, a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": who}, http.StatusCreated).Data()
	}
	ktCheck(t, d)
	d = ktIdem(t, a, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": b.id}, http.StatusCreated).Data()
	ho := d["pending_handover"].(map[string]any)
	ktIdem(t, a, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": b.id}, http.StatusConflict)
	s.RunJobs(t)
	ktHasNotice(t, b, "You've been asked to hold a kitty in Goa Trip.")
	ktPost(t, a, "/kitties/"+kid+"/handovers/"+ho["id"].(string)+"/accept", map[string]any{"version": ho["version"], "received": "1900"}, http.StatusForbidden)
	d = ktPost(t, b, "/kitties/"+kid+"/handovers/"+ho["id"].(string)+"/accept", map[string]any{"version": ho["version"], "received": "1900"},
		http.StatusOK).Data()
	ktCheck(t, d)
	if d["holder"].(map[string]any)["user_id"] != b.id || ktM(d["cash_on_hand"]) != 190000 || len(d["holders"].([]any)) != 2 {
		t.Fatalf("after the handover: %v %v %v", d["holder"], d["cash_on_hand"], d["holders"])
	}
	dis := d["discrepancies"].([]any)[0].(map[string]any)
	if dis["source"] != "handover" || dis["attributed_to"].(map[string]any)["user_id"] != a.id || dis["treatment"] != "holder_absorbs" ||
		ktM(ktMember(t, d, a.id)["net"]) != 90000 || ktM(ktMember(t, d, b.id)["net"]) != 100000 {
		t.Fatalf("handover discrepancy: %v %v", dis, ktMember(t, d, a.id))
	}
	// A moves her whole position into group balances: B (holder) owes her 900.
	ad := ktGet(t, a, kid)
	ad = ktPost(t, a, "/kitties/"+kid+"/move-position", map[string]any{"version": ktV(ad)}, http.StatusOK).Data()
	ktCheck(t, ad)
	if ktM(ad["my_net"]) != 0 || ktM(ad["cash_on_hand"]) != 190000 {
		t.Fatalf("after the move: %v %v", ad["my_net"], ad["cash_on_hand"])
	}
	net := func(u ktUser) map[string]any {
		return u.c.Do(t, http.MethodGet, "/groups/"+gid+"/balances", nil).Expect(t, http.StatusOK).Data()
	}
	ba := net(a)
	if ktM(ba["my_net"]) != 90000 || len(ba["simplified"].([]any)) != 1 {
		t.Fatalf("group balances after the move: %v", ba)
	}
	for _, x := range ba["balances"].([]any) {
		m := x.(map[string]any)
		if m["user_id"] == a.id && (ktM(m["kitty_moved"]) != 90000 || ktM(m["settlements_sent"]) != 0) {
			t.Fatalf("kitty_moved: %v", m)
		}
	}
	g := a.c.Do(t, http.MethodGet, "/groups/"+gid, nil).Expect(t, http.StatusOK).Data()
	if ktM(g["my_net"]) != 90000 {
		t.Fatalf("group my_net differs from balances: %v", g["my_net"])
	}
	// … and into an IOU: B (who owes) moves it to Lend & Borrow, A confirms.
	iou := b.c.Do(t, http.MethodPost, "/lend-borrow/group-conversions", map[string]any{"group_id": gid, "other_user_id": a.id}, "Idempotency-Key", ktKey()).
		Expect(t, http.StatusCreated).Data()
	if ktM(iou["principal"]) != 90000 {
		t.Fatalf("IOU from the kitty position: %v", iou["principal"])
	}
	a.c.Do(t, http.MethodPost, "/lend-borrow/ious/"+iou["id"].(string)+"/confirm", map[string]any{"version": iou["version"]}).Expect(t, http.StatusOK)
	if ktM(net(a)["my_net"]) != 0 || ktM(net(b)["my_net"]) != 0 {
		t.Fatal("group balances after the IOU")
	}
	// Position zero and balances settled: A may leave now.
	a2 := ktGet(t, b, kid)
	ktPost(t, b, "/kitties/"+kid+"/handovers/"+ho["id"].(string)+"/cancel", map[string]any{"version": ho["version"]}, http.StatusConflict)
	_ = a2
	r := a.c.Do(t, http.MethodDelete, "/groups/"+gid+"/members/"+a.id, nil)
	if r.Status != http.StatusUnprocessableEntity || ktCode(r) != "transfer_ownership_first" {
		t.Fatalf("A (owner) leaving after the move: %d %s", r.Status, ktCode(r))
	}
}

// Monthly periods close on their own (carry over, or return through a
// close plan), roll over into another kitty, donate/treat with every
// member's approval, cancel only when nothing was used.
func TestKittyPeriodsRolloverDonateCancel(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := ktNew(t, s, "ktRepA"), ktNew(t, s, "ktRepB")
	gid := ktGroup(t, a, b)
	mk := func(body map[string]any) map[string]any {
		body["start"] = true
		return ktIdem(t, a, "/groups/"+gid+"/kitties", body, http.StatusCreated).Data()
	}
	// Carry over.
	k1 := mk(map[string]any{"name": "House", "pledge_method": "equal", "pledge_per_person": "3000", "repeat": "monthly"})
	id1 := k1["id"].(string)
	if k1["period_start"] == nil || k1["period_number"].(float64) != 1 {
		t.Fatalf("monthly: %v", k1)
	}
	ktIdem(t, a, "/kitties/"+id1+"/contributions", map[string]any{"amount": "3000", "contributor_user_id": b.id}, http.StatusCreated)
	ktIdem(t, a, "/kitties/"+id1+"/contributions", map[string]any{"amount": "3000"}, http.StatusCreated)
	ktExpense(t, a, gid, map[string]any{"description": "Groceries", "amount": "1000", "participants": ktParts(a.id, b.id), "payer_kitty_id": id1}, http.StatusCreated)
	ktIdem(t, b, "/kitties/"+id1+"/contributions", map[string]any{"amount": "100"}, http.StatusCreated) // reported, moves on
	s.Env.ExecWorker(t, `update kitties set period_start = current_date - 30, period_end = current_date - 1 where id = $1`, id1)
	if err := s.WorkerSvcs.Kitty.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	k1 = ktGet(t, a, id1)
	if k1["state"] != "closed" || ktM(k1["cash_on_hand"]) != 0 || k1["next_kitty_id"] == nil {
		t.Fatalf("period closed: %v %v %v", k1["state"], k1["cash_on_hand"], k1["next_kitty_id"])
	}
	k2 := ktGet(t, a, k1["next_kitty_id"].(string))
	if k2["state"] != "collecting" || ktM(k2["cash_on_hand"]) != 500000 || ktM(k2["cash"].(map[string]any)["carry"]) != 500000 ||
		ktM(k2["pledged"]) != 600000 || k2["period_number"].(float64) != 2 || k2["to_confirm"].(float64) != 1 {
		t.Fatalf("next period: %v", k2)
	}
	if ktM(ktMember(t, k2, b.id)["net"]) != 250000 {
		t.Fatalf("B's carried position: %v", ktMember(t, k2, b.id))
	}
	if err := s.WorkerSvcs.Kitty.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if ktGet(t, a, k2["id"].(string))["state"] != "collecting" {
		t.Fatal("a sweep closed a period that has not ended")
	}

	// Return: the period closes through a by-usage plan.
	k3 := mk(map[string]any{"name": "Office", "pledge_method": "equal", "pledge_per_person": "500", "repeat": "monthly", "repeat_leftover": "return"})
	id3 := k3["id"].(string)
	ktIdem(t, a, "/kitties/"+id3+"/contributions", map[string]any{"amount": "500", "contributor_user_id": b.id}, http.StatusCreated)
	s.Env.ExecWorker(t, `update kitties set period_start = current_date - 30, period_end = current_date - 1 where id = $1`, id3)
	if err := s.WorkerSvcs.Kitty.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	k3 = ktGet(t, b, id3)
	if k3["state"] != "closing" || len(k3["settlements"].([]any)) != 1 || k3["next_kitty_id"] == nil {
		t.Fatalf("return period: %v %v", k3["state"], k3["settlements"])
	}
	st := k3["settlements"].([]any)[0].(map[string]any)
	if st["kind"] != "refund" || ktM(st["amount"]) != 50000 || st["can_waive"] != true {
		t.Fatalf("refund: %v", st)
	}
	k3 = ktPost(t, b, "/kitties/"+id3+"/settlements/"+st["id"].(string)+"/waive", map[string]any{"version": st["version"]}, http.StatusOK).Data()
	if k3["state"] != "closed" || ktM(ktMember(t, k3, a.id)["net"]) != 50000 {
		t.Fatalf("waived: %v %v", k3["state"], ktMember(t, k3, a.id))
	}

	// Roll over into another kitty with the same holder.
	src := mk(map[string]any{"name": "Snacks", "pledge_method": "equal", "pledge_per_person": "100"})
	dst := mk(map[string]any{"name": "Party", "pledge_method": "equal", "pledge_per_person": "100"})
	ktIdem(t, a, "/kitties/"+src["id"].(string)+"/contributions", map[string]any{"amount": "700", "contributor_user_id": b.id}, http.StatusCreated)
	sd := ktGet(t, a, src["id"].(string))
	r := ktPost(t, a, "/kitties/"+src["id"].(string)+"/close", map[string]any{"version": ktV(sd), "rule": "roll_over"}, http.StatusUnprocessableEntity)
	_ = r
	sd = ktPost(t, a, "/kitties/"+src["id"].(string)+"/close", map[string]any{"version": ktV(sd), "rule": "roll_over",
		"rollover_target_kitty_id": dst["id"]}, http.StatusOK).Data()
	if sd["state"] != "closed" || ktM(sd["cash_on_hand"]) != 0 || ktM(ktGet(t, b, dst["id"].(string))["my_net"]) != 70000 {
		t.Fatalf("rolled over: %v", sd["state"])
	}

	// Donate / treat: every member approves before the treat is recorded.
	tr := mk(map[string]any{"name": "Farewell", "pledge_method": "equal", "pledge_per_person": "1001"})
	tid := tr["id"].(string)
	ktIdem(t, a, "/kitties/"+tid+"/contributions", map[string]any{"amount": "1001", "contributor_user_id": b.id}, http.StatusCreated)
	ktIdem(t, a, "/kitties/"+tid+"/contributions", map[string]any{"amount": "1"}, http.StatusCreated)
	td := ktGet(t, a, tid)
	td = ktPost(t, a, "/kitties/"+tid+"/close", map[string]any{"version": ktV(td), "rule": "donate", "treat_description": "Farewell dinner"},
		http.StatusOK).Data()
	if td["state"] != "closing" || len(td["settlements"].([]any)) != 0 || ktM(td["close_plan"].(map[string]any)["treat"]) != 100200 {
		t.Fatalf("donate: %v %v", td["state"], td["close_plan"])
	}
	td = ktPost(t, a, "/kitties/"+tid+"/approve-treat", map[string]any{"version": ktV(td)}, http.StatusOK).Data()
	if len(td["treat_approvals"].([]any)) != 1 || ktM(td["cash"].(map[string]any)["expenses"]) != 0 {
		t.Fatal("the treat was recorded before everyone approved")
	}
	bt := ktGet(t, b, tid)
	bt = ktPost(t, b, "/kitties/"+tid+"/approve-treat", map[string]any{"version": ktV(bt)}, http.StatusOK).Data()
	if ktM(bt["cash"].(map[string]any)["expenses"]) != 100200 || len(bt["expenses"].([]any)) != 1 {
		t.Fatalf("treat: %v", bt["cash"])
	}
	// B put in 1,001 and shares 501 of the treat: the holder refunds 500.
	sts := bt["settlements"].([]any)
	if len(sts) != 1 || ktM(sts[0].(map[string]any)["amount"]) != 50000 || sts[0].(map[string]any)["kind"] != "refund" {
		t.Fatalf("after the treat: %v", sts)
	}

	// Cancel: only when nothing was confirmed or spent.
	cx := mk(map[string]any{"name": "Unused", "pledge_method": "equal", "pledge_per_person": "1"})
	cx = ktPost(t, a, "/kitties/"+cx["id"].(string)+"/cancel", map[string]any{"version": ktV(cx)}, http.StatusOK).Data()
	if cx["state"] != "cancelled" {
		t.Fatal(cx["state"])
	}
	dd := ktGet(t, a, dst["id"].(string))
	r = ktPost(t, a, "/kitties/"+dst["id"].(string)+"/cancel", map[string]any{"version": ktV(dd)}, http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_in_use" {
		t.Fatalf("cancel in use: %s", ktCode(r))
	}
	mine := b.c.Do(t, http.MethodGet, "/kitties", nil).Expect(t, http.StatusOK).List()
	if len(mine) < 2 {
		t.Fatalf("my kitties: %d", len(mine))
	}
}

// Contributions and the holder's records never count as income or
// spending, live and in the daily rollups; a contribution paid in another
// currency keeps its disclosed rate.
func TestKittyRollupsAndForeignContribution(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := ktNew(t, s, "ktRollA"), ktNew(t, s, "ktRollB")
	gid := ktGroup(t, a, b)
	k := ktIdem(t, a, "/groups/"+gid+"/kitties", map[string]any{"name": "Trip", "pledge_method": "equal", "pledge_per_person": "1000", "start": true},
		http.StatusCreated).Data()
	kid := k["id"].(string)
	usd := createAccount(t, b.c, map[string]any{"name": "USD card", "account_type": "bank", "currency": "USD", "opening_balance": "100"})["id"].(string)
	// The money moved in USD, so each side records it in a USD account.
	inr := createAccount(t, a.c, map[string]any{"name": "Dollars", "account_type": "cash", "currency": "USD", "opening_balance": "0"})["id"].(string)
	d := ktIdem(t, b, "/kitties/"+kid+"/contributions", map[string]any{"original_amount": "12", "original_currency": "USD", "fx_rate": "83.25",
		"account_id": usd}, http.StatusCreated).Data()
	c := ktContribution(t, d, "reported", b.id)
	if ktM(c["amount"]) != 99900 || c["fx_rate"] != "83.25" || ktM(c["original_amount"]) != 1200 {
		t.Fatalf("foreign contribution: %v", c)
	}
	ktIdem(t, b, "/kitties/"+kid+"/contributions", map[string]any{"original_amount": "12", "original_currency": "USD", "fx_rate": "83.25", "amount": "1000"},
		http.StatusUnprocessableEntity)
	ad := ktGet(t, a, kid)
	c = ktContribution(t, ad, "reported", b.id)
	ktPost(t, a, "/kitties/"+kid+"/contributions/"+c["id"].(string)+"/confirm", map[string]any{"version": c["version"], "account_id": inr}, http.StatusOK)
	from, to := time.Now().AddDate(0, 0, -100).Format("2006-01-02"), time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	for _, u := range []ktUser{a, b} {
		inc, exp := ktCashFlow(t, u, from, to)
		if inc != 0 || exp != 0 {
			t.Fatalf("%s: kitty money counted as income %d / spending %d", u.name, inc, exp)
		}
	}
	s.RunJobs(t)
	long := "/analytics/cash-flow?from=" + from + "&to=" + to
	for _, u := range []ktUser{a, b} {
		if err := s.WorkerSvcs.Analytics.RollupUser(context.Background(), uuid.MustParse(u.id)); err != nil {
			t.Fatal(err)
		}
		r10RollupMatchesLive(t, s, u.c, u.id, []string{long})
	}
	txs := a.c.Do(t, http.MethodGet, "/transactions?account_id="+inr, nil).Expect(t, http.StatusOK).List()
	if len(txs) != 1 || txs[0].(map[string]any)["type"] != "kitty_transfer" || txs[0].(map[string]any)["direction"] != "inflow" {
		t.Fatalf("holder's record: %v", txs)
	}
}

// Export includes the kitty records; account deletion keeps the shared
// history for the other members with "Deleted member".
func TestKittyExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := ktNew(t, s, "ktExpA"), ktNew(t, s, "ktExpB")
	gid := ktGroup(t, a, b)
	k := ktIdem(t, a, "/groups/"+gid+"/kitties", map[string]any{"name": "Exportable", "pledge_method": "equal", "pledge_per_person": "10", "start": true},
		http.StatusCreated).Data()
	kid := k["id"].(string)
	ktIdem(t, a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "10", "contributor_user_id": b.id}, http.StatusCreated)
	ktIdem(t, b, "/kitties/"+kid+"/contributions", map[string]any{"amount": "5"}, http.StatusCreated) // reported

	ageReauth(s, t)
	b.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := b.c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := b.c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := b.c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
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
	for _, sec := range []string{"kitties", "kitty_pledges", "kitty_contributions", "kitty_settlements", "kitty_position_moves", "kitty_entries",
		"kitty_holder_accounts", "kitty_close_approvals"} {
		if _, ok := files[sec+".json"]; !ok {
			t.Errorf("export misses %s", sec)
		}
	}
	var cs []map[string]any
	_ = json.Unmarshal([]byte(files["kitty_contributions.json"]), &cs)
	if len(cs) != 2 || !strings.Contains(files["kitties.json"], "Exportable") {
		t.Fatalf("export content: %d contributions", len(cs))
	}

	bID := uuid.MustParse(b.id)
	s.Env.ExecWorker(t, `insert into account_deletion_requests (user_id, status, scheduled_for) values ($1, 'scheduled', now() - interval '1 minute')`, bID)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'kt-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	d := ktGet(t, a, kid)
	m := ktMember(t, d, b.id)
	if m["person"].(map[string]any)["name"] != "Deleted member" || ktM(m["contributed"]) != 1000 || ktM(d["cash_on_hand"]) != 1000 {
		t.Fatalf("after deletion: %v cash %v", m, d["cash_on_hand"])
	}
	if c := ktContribution(t, d, "voided", b.id); c["void_reason"] != "Account deleted" {
		t.Fatalf("pending contribution after deletion: %v", c)
	}
}
