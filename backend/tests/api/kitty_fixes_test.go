package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// Kitty fixes (migration 20261118000051_kitty_fixes.sql, ADR-056): a
// closing kitty never gets stuck, positions move while closing, foreign
// kitties convert at a disclosed rate, and the notices reach who the spec
// says.

// ktDelete deletes the users' accounts through the deletion job.
func ktDelete(t *testing.T, s *apitest.Server, users ...ktUser) {
	t.Helper()
	for _, u := range users {
		s.Env.ExecWorker(t, `insert into account_deletion_requests (user_id, status, scheduled_for) values ($1, 'scheduled', now() - interval '1 minute')`,
			uuid.MustParse(u.id))
	}
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'ktfix-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
}

func ktPerm(d map[string]any, name string) bool {
	v, _ := d["permissions"].(map[string]any)[name].(bool)
	return v
}

func ktSettlementFor(t *testing.T, d map[string]any, member string) map[string]any {
	t.Helper()
	for _, x := range d["settlements"].([]any) {
		st := x.(map[string]any)
		if st["payer"].(map[string]any)["user_id"] == member || st["payee"].(map[string]any)["user_id"] == member {
			if st["kind"] == "refund" && st["payee"].(map[string]any)["user_id"] == member ||
				st["kind"] == "top_up" && st["payer"].(map[string]any)["user_id"] == member {
				return st
			}
		}
	}
	t.Fatalf("no settlement for %s: %v", member, d["settlements"])
	return nil
}

func ktHistory(d map[string]any, kind string) []map[string]any {
	var out []map[string]any
	for _, x := range d["history"].([]any) {
		e := x.(map[string]any)
		if e["kind"] == kind {
			out = append(out, e)
		}
	}
	return out
}

func ktGroupNotices(t *testing.T, u ktUser) string {
	t.Helper()
	var out []string
	for _, n := range u.c.Do(t, http.MethodGet, "/notifications?category=group", nil).Expect(t, http.StatusOK).List() {
		out = append(out, n.(map[string]any)["title"].(string))
	}
	return strings.Join(out, " | ")
}

func ktLevel(t *testing.T, u ktUser, gid, level string) {
	t.Helper()
	u.c.Do(t, http.MethodPatch, "/groups/"+gid+"/members/"+u.id, map[string]any{"notification_level": level}).Expect(t, http.StatusOK)
}

// Donate/treat: any member declines (back to rule selection), the holder or
// an admin changes the rule while it waits; each choice is a new round.
func TestKittyDonateDeclineAndRuleChange(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := ktNew(t, s, "ktDecA"), ktNew(t, s, "ktDecB"), ktNew(t, s, "ktDecC")
	gid := ktGroup(t, a, b, c)
	d := ktIdem(t, a, "/groups/"+gid+"/kitties", map[string]any{"name": "Farewell", "pledge_method": "equal", "pledge_per_person": "1000",
		"start": true}, http.StatusCreated).Data()
	kid := d["id"].(string)
	for _, who := range []ktUser{a, b, c} {
		d = ktIdem(t, a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": who.id}, http.StatusCreated).Data()
	}
	d = ktPost(t, a, "/kitties/"+kid+"/close", map[string]any{"version": ktV(d), "rule": "donate", "treat_description": "Farewell dinner"},
		http.StatusOK).Data()
	ktCheck(t, d)
	if d["state"] != "closing" || d["close_round"].(float64) != 1 || !ktPerm(d, "can_change_close_rule") || ktPerm(d, "can_close") {
		t.Fatalf("donate pending: %v %v %v", d["state"], d["close_round"], d["permissions"])
	}
	bd := ktGet(t, b, kid)
	if !ktPerm(bd, "can_decline_treat") || !ktPerm(bd, "can_approve_treat") || ktPerm(bd, "can_change_close_rule") {
		t.Fatalf("member permissions while the treat waits: %v", bd["permissions"])
	}
	ktPost(t, b, "/kitties/"+kid+"/close", map[string]any{"version": ktV(bd), "rule": "return_by_usage"}, http.StatusForbidden)
	// The frozen treat stays the plan; another rule can still be previewed.
	if p := ktGet(t, a, kid)["close_plan"].(map[string]any); p["frozen"] != true || p["rule"] != "donate" {
		t.Fatalf("frozen treat plan: %v", p)
	}
	if p := a.c.Do(t, http.MethodGet, "/kitties/"+kid+"/close-plan?rule=return_by_usage", nil).Expect(t, http.StatusOK).Data(); p["frozen"] != false ||
		p["rule"] != "return_by_usage" {
		t.Fatalf("preview while the treat waits: %v %v", p["frozen"], p["rule"])
	}
	// A member can't move a position while everyone answers the treat.
	if r := ktPost(t, b, "/kitties/"+kid+"/move-position", map[string]any{"version": ktV(bd)}, http.StatusUnprocessableEntity); ktCode(r) != "kitty_treat_pending" {
		t.Fatalf("move while the treat waits: %s", ktCode(r))
	}

	// A approves, then changes the rule: a new round, the approvals start over.
	d = ktPost(t, a, "/kitties/"+kid+"/approve-treat", map[string]any{"version": ktV(d)}, http.StatusOK).Data()
	if len(d["treat_approvals"].([]any)) != 1 || ktPerm(d, "can_decline_treat") {
		t.Fatalf("after A approved: %v %v", d["treat_approvals"], d["permissions"])
	}
	d = ktPost(t, a, "/kitties/"+kid+"/close", map[string]any{"version": ktV(d), "rule": "donate", "treat_description": "Team lunch"},
		http.StatusOK).Data()
	if d["close_round"].(float64) != 2 || len(d["treat_approvals"].([]any)) != 0 || d["treat_description"] != "Team lunch" ||
		len(ktHistory(d, "close_rule_changed")) != 1 {
		t.Fatalf("rule changed: %v %v %v", d["close_round"], d["treat_approvals"], d["treat_description"])
	}

	// B declines: back to rule selection; the kitty stays closing.
	bd = ktGet(t, b, kid)
	bd = ktPost(t, b, "/kitties/"+kid+"/decline-treat", map[string]any{"version": ktV(bd)}, http.StatusOK).Data()
	ktCheck(t, bd)
	if bd["state"] != "closing" || bd["close_awaiting_rule"] != true || bd["close_plan"] != nil || bd["treat_description"] != nil ||
		ktPerm(bd, "can_approve_treat") || ktPerm(bd, "can_decline_treat") || len(ktHistory(bd, "treat_declined")) != 1 {
		t.Fatalf("after the decline: %v %v %v", bd["state"], bd["close_awaiting_rule"], bd["permissions"])
	}
	ktPost(t, b, "/kitties/"+kid+"/decline-treat", map[string]any{"version": ktV(bd)}, http.StatusConflict)
	// An ordinary handover waits for the kitty to be open (only a deleted
	// holder's replacement happens while closing).
	if r := ktIdem(t, a, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": c.id}, http.StatusConflict); ktCode(r) != "kitty_state" {
		t.Fatalf("handover while closing: %s", ktCode(r))
	}
	ktIdem(t, c, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1"}, http.StatusConflict)
	ktExpense(t, a, gid, map[string]any{"description": "Late", "amount": "1", "participants": ktParts(a.id), "payer_kitty_id": kid}, http.StatusConflict)
	s.RunJobs(t)
	ktHasNotice(t, a, "Farewell needs a close rule.")
	ktHasNotice(t, c, "The treat for Farewell was declined.")
	for _, u := range []ktUser{a, b, c} {
		for _, n := range ktNotices(t, u) {
			if strings.ContainsAny(n, "₹0123456789") || strings.Contains(n, "lunch") {
				t.Fatalf("unsafe notification text: %s", n)
			}
		}
	}

	// The holder chooses by usage: refunds to B and C, then it closes.
	d = ktGet(t, a, kid)
	if !ktPerm(d, "can_close") {
		t.Fatalf("the holder may choose the rule again: %v", d["permissions"])
	}
	d = ktPost(t, a, "/kitties/"+kid+"/close", map[string]any{"version": ktV(d), "rule": "return_by_usage"}, http.StatusOK).Data()
	ktCheck(t, d)
	if d["close_round"].(float64) != 3 || d["close_awaiting_rule"] != false || len(d["settlements"].([]any)) != 2 {
		t.Fatalf("new plan: %v %v", d["close_round"], d["settlements"])
	}
	for _, u := range []ktUser{b, c} {
		ud := ktGet(t, u, kid)
		st := ktSettlementFor(t, ud, u.id)
		ud = ktPost(t, u, "/kitties/"+kid+"/settlements/"+st["id"].(string)+"/confirm", map[string]any{"version": st["version"]}, http.StatusOK).Data()
		ktCheck(t, ud)
	}
	if ktGet(t, a, kid)["state"] != "closed" {
		t.Fatal("not closed after the refunds")
	}
}

// Gap 9 and gap 25: positions move into group balances while closing (also
// from a kitty in another currency, at a rate the member confirms); donate
// works in another currency; roll-over keeps its holder and currency
// limits; a repeating kitty closed by hand rolls into its next period.
func TestKittyMoveWhileClosingAndForeignKitty(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := ktNew(t, s, "ktMovA"), ktNew(t, s, "ktMovB")
	gid := ktGroup(t, a, b)
	mk := func(body map[string]any) map[string]any {
		body["start"] = true
		return ktIdem(t, a, "/groups/"+gid+"/kitties", body, http.StatusCreated).Data()
	}

	// Closing by usage: B is owed a refund and moves it instead; the kitty closes.
	k := mk(map[string]any{"name": "Trip", "pledge_method": "equal", "pledge_per_person": "1000"})
	kid := k["id"].(string)
	ktIdem(t, a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": b.id}, http.StatusCreated)
	ktIdem(t, a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "500"}, http.StatusCreated)
	ktExpense(t, a, gid, map[string]any{"description": "Fuel", "amount": "600", "participants": ktParts(a.id, b.id), "payer_kitty_id": kid}, http.StatusCreated)
	d := ktGet(t, a, kid)
	ktPost(t, a, "/kitties/"+kid+"/close", map[string]any{"version": ktV(d)}, http.StatusOK)
	bd := ktGet(t, b, kid)
	if !ktPerm(bd, "can_move_position") || ktPerm(bd, "move_needs_rate") {
		t.Fatalf("move offered while closing: %v", bd["permissions"])
	}
	bd = ktPost(t, b, "/kitties/"+kid+"/move-position", map[string]any{"version": ktV(bd)}, http.StatusOK).Data()
	ktCheck(t, bd)
	if bd["state"] != "closed" || ktSettlementFor(t, bd, b.id)["status"] != "moved_to_group" {
		t.Fatalf("moved while closing: %v %v", bd["state"], bd["settlements"])
	}
	bal := b.c.Do(t, http.MethodGet, "/groups/"+gid+"/balances", nil).Expect(t, http.StatusOK).Data()
	if ktM(bal["my_net"]) != 70000 {
		t.Fatalf("group balance after the move: %v", bal["my_net"])
	}

	// A USD kitty in an INR group: the move converts at B's rate.
	u := mk(map[string]any{"name": "Dollars", "currency": "USD", "pledge_method": "equal", "pledge_per_person": "100"})
	uid := u["id"].(string)
	if u["group_currency"] != "INR" {
		t.Fatalf("group currency: %v", u["group_currency"])
	}
	ktIdem(t, a, "/kitties/"+uid+"/contributions", map[string]any{"amount": "100", "contributor_user_id": b.id}, http.StatusCreated)
	bd = ktGet(t, b, uid)
	if !ktPerm(bd, "can_move_position") || !ktPerm(bd, "move_needs_rate") {
		t.Fatalf("foreign move: %v", bd["permissions"])
	}
	r := ktPost(t, b, "/kitties/"+uid+"/move-position", map[string]any{"version": ktV(bd)}, http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_fx_rate_required" || ktParam(r, "group_currency") != "INR" {
		t.Fatalf("move without a rate: %s %v", ktCode(r), r.Body)
	}
	bd = ktPost(t, b, "/kitties/"+uid+"/move-position", map[string]any{"version": ktV(bd), "fx_rate": "83.5"}, http.StatusOK).Data()
	ktCheck(t, bd)
	moved := ktHistory(bd, "position_moved")
	if ktM(bd["my_net"]) != 0 || len(moved) != 1 || moved[0]["params"].(map[string]any)["fx_rate"] != "83.5" ||
		moved[0]["params"].(map[string]any)["group_amount_minor"].(float64) != 835000 {
		t.Fatalf("foreign move: %v %v", bd["my_net"], moved)
	}
	bal = b.c.Do(t, http.MethodGet, "/groups/"+gid+"/balances", nil).Expect(t, http.StatusOK).Data()
	if ktM(bal["my_net"]) != 70000+835000 {
		t.Fatalf("group balance after the foreign move: %v", bal["my_net"])
	}

	// Donate from a USD kitty: the treat is a group expense in INR at the disclosed rate.
	tr := mk(map[string]any{"name": "Treat", "currency": "USD", "pledge_method": "equal", "pledge_per_person": "10", "close_rule": "donate"})
	tid := tr["id"].(string)
	for _, who := range []string{a.id, b.id} {
		tr = ktIdem(t, a, "/kitties/"+tid+"/contributions", map[string]any{"amount": "10", "contributor_user_id": who}, http.StatusCreated).Data()
	}
	r = ktPost(t, a, "/kitties/"+tid+"/close", map[string]any{"version": ktV(tr), "rule": "donate", "treat_description": "Pizza"},
		http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_fx_rate_required" {
		t.Fatalf("donate without a rate: %s", ktCode(r))
	}
	tr = ktPost(t, a, "/kitties/"+tid+"/close", map[string]any{"version": ktV(tr), "rule": "donate", "treat_description": "Pizza", "fx_rate": "83"},
		http.StatusOK).Data()
	fx := tr["treat_fx"].(map[string]any)
	if fx["rate"] != "83" || ktM(fx["group_amount"]) != 166000 || fx["group_amount"].(map[string]any)["currency"] != "INR" {
		t.Fatalf("treat rate: %v", fx)
	}
	ktPost(t, a, "/kitties/"+tid+"/approve-treat", map[string]any{"version": ktV(tr)}, http.StatusOK)
	bt := ktGet(t, b, tid)
	bt = ktPost(t, b, "/kitties/"+tid+"/approve-treat", map[string]any{"version": ktV(bt)}, http.StatusOK).Data()
	ktCheck(t, bt)
	if bt["state"] != "closed" || ktM(bt["cash_on_hand"]) != 0 || len(bt["expenses"].([]any)) != 1 {
		t.Fatalf("foreign treat: %v %v %v", bt["state"], bt["cash_on_hand"], bt["expenses"])
	}
	x := bt["expenses"].([]any)[0].(map[string]any)
	if ktM(x["amount"]) != 2000 || ktM(x["group_amount"]) != 166000 {
		t.Fatalf("treat expense amounts: %v", x)
	}

	// Roll-over keeps the leftover where it is: same holder, same currency.
	src := mk(map[string]any{"name": "Snacks", "pledge_method": "equal", "pledge_per_person": "100"})
	ktIdem(t, a, "/kitties/"+src["id"].(string)+"/contributions", map[string]any{"amount": "100", "contributor_user_id": b.id}, http.StatusCreated)
	other := ktIdem(t, a, "/groups/"+gid+"/kitties", map[string]any{"name": "B holds", "holder_user_id": b.id, "pledge_method": "equal",
		"pledge_per_person": "1", "start": true}, http.StatusCreated).Data()
	ob := ktGet(t, b, other["id"].(string))
	ktPost(t, b, "/kitties/"+other["id"].(string)+"/accept-holding", map[string]any{"version": ktV(ob)}, http.StatusOK)
	usd := mk(map[string]any{"name": "USD pot", "currency": "USD", "pledge_method": "equal", "pledge_per_person": "1"})
	sd := ktGet(t, a, src["id"].(string))
	r = ktPost(t, a, "/kitties/"+src["id"].(string)+"/close", map[string]any{"version": ktV(sd), "rule": "roll_over",
		"rollover_target_kitty_id": other["id"]}, http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_rollover_holder" {
		t.Fatalf("roll over to another holder: %s", ktCode(r))
	}
	r = ktPost(t, a, "/kitties/"+src["id"].(string)+"/close", map[string]any{"version": ktV(sd), "rule": "roll_over",
		"rollover_target_kitty_id": usd["id"]}, http.StatusUnprocessableEntity)
	if ktCode(r) != "kitty_rollover_currency" {
		t.Fatalf("roll over to another currency: %s", ktCode(r))
	}

	// A repeating kitty closed by hand rolls into its next period.
	m := mk(map[string]any{"name": "House", "pledge_method": "equal", "pledge_per_person": "500", "repeat": "monthly"})
	mid := m["id"].(string)
	m = ktIdem(t, a, "/kitties/"+mid+"/contributions", map[string]any{"amount": "500", "contributor_user_id": b.id}, http.StatusCreated).Data()
	m = ktPost(t, a, "/kitties/"+mid+"/close", map[string]any{"version": ktV(m), "rule": "roll_over"}, http.StatusOK).Data()
	if m["state"] != "closed" || m["next_kitty_id"] == nil || len(ktHistory(m, "period_closed")) != 1 {
		t.Fatalf("manual roll-over: %v %v", m["state"], m["next_kitty_id"])
	}
	next := ktGet(t, b, m["next_kitty_id"].(string))
	if next["state"] != "collecting" || next["period_number"].(float64) != 2 || ktM(next["my_net"]) != 50000 || ktM(next["cash"].(map[string]any)["carry"]) != 50000 {
		t.Fatalf("next period: %v %v %v", next["state"], next["period_number"], next["my_net"])
	}
}

// Gap 22 and 23: the holder and admins get the low-balance alert at any
// notification level; editing or deleting a kitty expense notifies every
// kitty member at their own level, not only its participants.
func TestKittyLowBalanceLevelsAndExpenseNotices(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := ktNew(t, s, "ktLowA"), ktNew(t, s, "ktLowB"), ktNew(t, s, "ktLowC")
	gid := ktGroup(t, a, b, c)
	d := ktIdem(t, a, "/groups/"+gid+"/kitties", map[string]any{"name": "Snacks", "holder_user_id": b.id, "pledge_method": "equal",
		"pledge_per_person": "1000", "alert_level": "500", "start": true}, http.StatusCreated).Data()
	kid := d["id"].(string)
	bd := ktGet(t, b, kid)
	ktPost(t, b, "/kitties/"+kid+"/accept-holding", map[string]any{"version": ktV(bd)}, http.StatusOK)
	for _, who := range []string{a.id, b.id} {
		ktIdem(t, b, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": who}, http.StatusCreated)
	}
	ktLevel(t, a, gid, "important") // the group owner, an admin
	ktLevel(t, b, gid, "none")      // the holder
	s.RunJobs(t)
	exp := ktExpense(t, b, gid, map[string]any{"description": "Chips", "amount": "1600", "participants": ktParts(a.id, b.id), "payer_kitty_id": kid},
		http.StatusCreated).Data()
	s.RunJobs(t)
	ktHasNotice(t, a, "Snacks is running low.")
	ktHasNotice(t, b, "Snacks is running low.")

	// C is in the kitty but not in the expense: an edit and a deletion reach them.
	full := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/expenses/"+exp["id"].(string), nil).Expect(t, http.StatusOK).Data()
	b.c.Do(t, http.MethodPatch, "/groups/"+gid+"/expenses/"+exp["id"].(string), map[string]any{"description": "Chips", "amount": "1000",
		"participants": ktParts(a.id, b.id), "payer_kitty_id": kid, "version": full["version"]}).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if n := ktGroupNotices(t, c); !strings.Contains(n, "An expense in Goa Trip was edited") {
		t.Fatalf("C was not told about the edit: %s", n)
	}
	b.c.Do(t, http.MethodDelete, "/groups/"+gid+"/expenses/"+exp["id"].(string), nil).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if n := ktGroupNotices(t, c); !strings.Contains(n, "An expense in Goa Trip was deleted") {
		t.Fatalf("C was not told about the deletion: %s", n)
	}
	// A chose "important": an edit is not important, so it doesn't reach them.
	if n := ktGroupNotices(t, a); strings.Contains(n, "was edited") || strings.Contains(n, "was deleted") {
		t.Fatalf("a member at level important got an ordinary notice: %s", n)
	}
	d = ktGet(t, a, kid)
	if ktM(d["cash_on_hand"]) != 200000 || len(ktHistory(d, "expense_deleted")) != 1 || d["expenses"].([]any)[0].(map[string]any)["status"] != "deleted" {
		t.Fatalf("after deleting the kitty expense: %v %v", d["cash_on_hand"], d["expenses"])
	}
}

// Gap 42: declining to hold, start spending, a member added late, a
// successful void and the missed-expense / missed-contribution count reasons.
func TestKittyHoldingVoidCountReasons(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := ktNew(t, s, "ktHoldA"), ktNew(t, s, "ktHoldB"), ktNew(t, s, "ktHoldC")
	gid := ktGroup(t, a, b, c)
	d := ktIdem(t, a, "/groups/"+gid+"/kitties", map[string]any{"name": "Office", "holder_user_id": b.id, "pledge_method": "custom",
		"members": []map[string]any{{"user_id": a.id, "amount": "500"}, {"user_id": b.id, "amount": "500"}}, "start": true}, http.StatusCreated).Data()
	kid := d["id"].(string)
	bd := ktGet(t, b, kid)
	bd = ktPost(t, b, "/kitties/"+kid+"/decline-holding", map[string]any{"version": ktV(bd)}, http.StatusOK).Data()
	if bd["state"] != "draft" || bd["holder_declined"] != true || bd["start_requested"] != false {
		t.Fatalf("declined: %v %v", bd["state"], bd["holder_declined"])
	}
	d = ktGet(t, a, kid)
	d = u2(t, a, http.MethodPatch, "/kitties/"+kid, map[string]any{"version": ktV(d), "holder_user_id": a.id})
	d = ktPost(t, a, "/kitties/"+kid+"/start", map[string]any{"version": ktV(d)}, http.StatusOK).Data()
	if d["state"] != "collecting" || d["holder"].(map[string]any)["user_id"] != a.id {
		t.Fatalf("restarted with A holding: %v", d["state"])
	}
	ktPost(t, b, "/kitties/"+kid+"/start-spending", map[string]any{"version": ktV(d)}, http.StatusForbidden)
	d = ktPost(t, a, "/kitties/"+kid+"/start-spending", map[string]any{"version": ktV(d)}, http.StatusOK).Data()
	if d["state"] != "active" {
		t.Fatalf("start spending: %v", d["state"])
	}
	// C joins late with a pledge.
	d = ktPost(t, a, "/kitties/"+kid+"/members", map[string]any{"version": ktV(d), "user_id": c.id, "pledge": "300"}, http.StatusOK).Data()
	if ktMember(t, d, c.id)["in_kitty"] != true || ktM(ktMember(t, d, c.id)["pledged"]) != 30000 || d["member_count"].(float64) != 3 {
		t.Fatalf("late member: %v", ktMember(t, d, c.id))
	}
	ktPost(t, a, "/kitties/"+kid+"/members", map[string]any{"version": ktV(d), "user_id": c.id}, http.StatusUnprocessableEntity)

	// A void that keeps cash at or above zero goes through and stays in the history.
	ktIdem(t, a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "500", "contributor_user_id": b.id}, http.StatusCreated)
	d = ktIdem(t, a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "500", "contributor_user_id": b.id}, http.StatusCreated).Data()
	cc := ktContribution(t, d, "confirmed", b.id)
	ktPost(t, b, "/kitties/"+kid+"/contributions/"+cc["id"].(string)+"/void", map[string]any{"version": cc["version"], "reason": "Twice"},
		http.StatusForbidden)
	d = ktPost(t, a, "/kitties/"+kid+"/contributions/"+cc["id"].(string)+"/void", map[string]any{"version": cc["version"], "reason": "Recorded twice"},
		http.StatusOK).Data()
	ktCheck(t, d)
	v := ktContribution(t, d, "voided", b.id)
	if v["void_reason"] != "Recorded twice" || ktM(d["cash_on_hand"]) != 50000 || len(ktHistory(d, "contribution_voided")) != 1 {
		t.Fatalf("void: %v %v", v, d["cash_on_hand"])
	}

	// Count reasons: a missed expense or contribution changes nothing until it is added.
	for _, x := range []struct{ counted, reason string }{{"400", "missed_expense"}, {"650", "missed_contribution"}} {
		d = ktIdem(t, a, "/kitties/"+kid+"/cash-counts", map[string]any{"counted": x.counted, "reason": x.reason}, http.StatusCreated).Data()
		ktCheck(t, d)
		cnt := d["cash_counts"].([]any)[0].(map[string]any)
		if cnt["outcome"] != x.reason || ktM(d["cash_on_hand"]) != 50000 || len(d["discrepancies"].([]any)) != 0 {
			t.Fatalf("count %s: %v %v %v", x.reason, cnt, d["cash_on_hand"], d["discrepancies"])
		}
	}
	r := ktIdem(t, a, "/kitties/"+kid+"/cash-counts", map[string]any{"counted": "400", "reason": "lost"}, http.StatusUnprocessableEntity)
	_ = r
}

// ADR-056: when someone deletes their account, the kitty settlements only
// they could confirm are resolved by Montra (a reported payment is
// confirmed, anything else waived), audited and announced; the rest stays
// with the person still here, and the kitty closes.
func TestKittySettlementsWithDeletedCounterparty(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c, dd := ktNew(t, s, "ktDelA"), ktNew(t, s, "ktDelB"), ktNew(t, s, "ktDelC"), ktNew(t, s, "ktDelD")
	gid := ktGroup(t, a, b, c, dd)
	k := ktIdem(t, a, "/groups/"+gid+"/kitties", map[string]any{"name": "Pool", "pledge_method": "equal", "pledge_per_person": "1000", "start": true},
		http.StatusCreated).Data()
	kid := k["id"].(string)
	for _, who := range []string{a.id, b.id, dd.id} {
		ktIdem(t, a, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": who}, http.StatusCreated)
	}
	ktExpense(t, a, gid, map[string]any{"description": "Food", "amount": "1500", "participants": ktParts(a.id, b.id, c.id), "payer_kitty_id": kid},
		http.StatusCreated)
	d := ktGet(t, a, kid)
	d = ktPost(t, a, "/kitties/"+kid+"/close", map[string]any{"version": ktV(d)}, http.StatusOK).Data()
	if len(d["settlements"].([]any)) != 3 {
		t.Fatalf("settlements: %v", d["settlements"])
	}
	// A reports D's refund paid; B's refund and C's top-up are untouched.
	st := ktSettlementFor(t, d, dd.id)
	ktPost(t, a, "/kitties/"+kid+"/settlements/"+st["id"].(string)+"/report", map[string]any{"version": st["version"], "method": "cash"},
		http.StatusOK)
	ktDelete(t, s, b, dd)

	d = ktGet(t, a, kid)
	ktCheck(t, d)
	sb, sd, sc := ktSettlementFor(t, d, b.id), ktSettlementFor(t, d, dd.id), ktSettlementFor(t, d, c.id)
	if sb["status"] != "waived" || sb["resolution"] != "counterparty_deleted" || sb["payee"].(map[string]any)["deleted"] != true {
		t.Fatalf("B's refund after B deleted their account: %v", sb)
	}
	if sd["status"] != "confirmed" || sd["resolution"] != "counterparty_deleted" {
		t.Fatalf("D's reported refund after D deleted their account: %v", sd)
	}
	if sc["status"] != "proposed" || sc["resolution"] != nil {
		t.Fatalf("C's top-up stays with the people still here: %v", sc)
	}
	if res := ktHistory(d, "settlement_resolved"); len(res) != 2 || res[0]["actor"] != nil {
		t.Fatalf("resolutions in the history: %v", res)
	}
	if d["state"] != "closing" {
		t.Fatalf("still closing while C's top-up is open: %v", d["state"])
	}
	s.RunJobs(t)
	ktHasNotice(t, a, "A settle-up in Pool was resolved.")
	// The person still here finishes it: C reports, A confirms, the kitty closes.
	cd := ktGet(t, c, kid)
	sc = ktSettlementFor(t, cd, c.id)
	cd = ktPost(t, c, "/kitties/"+kid+"/settlements/"+sc["id"].(string)+"/report", map[string]any{"version": sc["version"]}, http.StatusOK).Data()
	sc = ktSettlementFor(t, cd, c.id)
	d = ktPost(t, a, "/kitties/"+kid+"/settlements/"+sc["id"].(string)+"/confirm", map[string]any{"version": sc["version"]}, http.StatusOK).Data()
	ktCheck(t, d)
	if d["state"] != "closed" {
		t.Fatalf("closed: %v", d["state"])
	}
	// Every resolution is audited as a system action.
	var n int
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select count(*) from audit_events where entity_type = 'kitty_settlement'
		and action = 'resolved_counterparty_deleted' and actor_kind = 'system' and group_id = $1`, uuid.MustParse(gid)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("audited resolutions: %d", n)
	}
}

// ADR-056: a group admin replaces a deleted holder while the kitty is
// closing. A treat waiting for approvals goes back to rule selection (the
// cash went with the deleted holder); once settlements exist, they stay
// with the deleted holder and the new holder takes over with nothing
// expected. Either way the kitty closes.
func TestKittyHolderReplacementWhileClosing(t *testing.T) {
	s := apitest.New(t, nil)
	admin, holder, member := ktNew(t, s, "ktRcAdmin"), ktNew(t, s, "ktRcHolder"), ktNew(t, s, "ktRcMember")
	gid := ktGroup(t, admin, holder, member)
	// K1: a treat waiting for approvals.
	k1 := ktIdem(t, holder, "/groups/"+gid+"/kitties", map[string]any{"name": "Dinner fund", "pledge_method": "equal", "pledge_per_person": "1000",
		"start": true}, http.StatusCreated).Data()
	id1 := k1["id"].(string)
	for _, who := range []string{admin.id, holder.id, member.id} {
		k1 = ktIdem(t, holder, "/kitties/"+id1+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": who}, http.StatusCreated).Data()
	}
	ktPost(t, holder, "/kitties/"+id1+"/close", map[string]any{"version": ktV(k1), "rule": "donate", "treat_description": "Dinner"},
		http.StatusOK)
	// K2: closing with settlements (a refund to the admin, a top-up from the member).
	k2 := ktIdem(t, holder, "/groups/"+gid+"/kitties", map[string]any{"name": "Fuel fund", "pledge_method": "equal", "pledge_per_person": "500",
		"start": true}, http.StatusCreated).Data()
	id2 := k2["id"].(string)
	ktIdem(t, holder, "/kitties/"+id2+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": admin.id}, http.StatusCreated)
	ktExpense(t, holder, gid, map[string]any{"description": "Fuel", "amount": "1000", "participants": ktParts(admin.id, member.id), "payer_kitty_id": id2},
		http.StatusCreated)
	k2 = ktGet(t, holder, id2)
	k2 = ktPost(t, holder, "/kitties/"+id2+"/close", map[string]any{"version": ktV(k2)}, http.StatusOK).Data()
	if len(k2["settlements"].([]any)) != 2 {
		t.Fatalf("K2 settlements: %v", k2["settlements"])
	}

	ktDelete(t, s, holder)

	// K2: the member's top-up to the deleted holder lapsed (waived by Montra).
	s.RunJobs(t)
	m2 := ktGet(t, member, id2)
	if st := ktSettlementFor(t, m2, member.id); st["status"] != "waived" || st["resolution"] != "counterparty_deleted" {
		t.Fatalf("top-up to the deleted holder: %v", st)
	}
	ktHasNotice(t, member, "A settle-up in Fuel fund was resolved.")
	if ktPerm(m2, "can_move_position") {
		t.Fatal("a refund owed by a deleted holder can't become a group balance")
	}

	// K1: the treat waiting for answers went back to rule selection when the
	// holder deleted their account (the cash went with them): nobody can
	// approve it into a recorded treat, and no treat can be chosen again
	// until the holder is replaced.
	a1 := ktGet(t, admin, id1)
	ktCheck(t, a1)
	if a1["close_awaiting_rule"] != true || a1["close_plan"] != nil || ktPerm(a1, "can_approve_treat") || len(ktHistory(a1, "treat_cancelled")) != 1 {
		t.Fatalf("K1 treat after the holder deleted their account: %v %v %v", a1["close_awaiting_rule"], a1["close_plan"], a1["permissions"])
	}
	if r := ktPost(t, member, "/kitties/"+id1+"/approve-treat", map[string]any{"version": ktV(ktGet(t, member, id1))}, http.StatusConflict); ktCode(r) != "kitty_state" {
		t.Fatalf("approve after the treat was cancelled: %s", ktCode(r))
	}
	if r := ktPost(t, admin, "/kitties/"+id1+"/close", map[string]any{"version": ktV(a1), "rule": "donate", "treat_description": "Dinner"},
		http.StatusUnprocessableEntity); ktCode(r) != "kitty_holder_deleted" {
		t.Fatalf("donate with a deleted holder: %s", ktCode(r))
	}

	// K1: the admin replaces the holder while closing; the member accepts.
	if a1["state"] != "closing" || !ktPerm(a1, "can_replace_holder") {
		t.Fatalf("replacement offered while closing: %v %v", a1["state"], a1["permissions"])
	}
	ktIdem(t, member, "/kitties/"+id1+"/handovers", map[string]any{"to_user_id": member.id}, http.StatusForbidden)
	a1 = ktIdem(t, admin, "/kitties/"+id1+"/handovers", map[string]any{"to_user_id": member.id}, http.StatusCreated).Data()
	ho := a1["pending_handover"].(map[string]any)
	m1 := ktPost(t, member, "/kitties/"+id1+"/handovers/"+ho["id"].(string)+"/accept", map[string]any{"version": ho["version"]}, http.StatusOK).Data()
	ktCheck(t, m1)
	dis := m1["discrepancies"].([]any)
	if m1["holder"].(map[string]any)["user_id"] != member.id || ktM(m1["cash_on_hand"]) != 0 || len(dis) != 1 ||
		dis[0].(map[string]any)["treatment"] != "holder_absorbs" || m1["close_awaiting_rule"] != true || m1["close_plan"] != nil {
		t.Fatalf("K1 after the replacement: %v %v %v %v", m1["holder"], m1["cash_on_hand"], dis, m1["close_awaiting_rule"])
	}
	s.RunJobs(t)
	ktHasNotice(t, admin, "Dinner fund needs a close rule.")
	a1 = ktGet(t, admin, id1)
	a1 = ktPost(t, admin, "/kitties/"+id1+"/close", map[string]any{"version": ktV(a1), "rule": "return_by_usage"}, http.StatusOK).Data()
	ktCheck(t, a1)
	// The deleted holder's debt (a top-up to the new holder) and the admin's refund.
	m1 = ktGet(t, member, id1)
	for _, x := range m1["settlements"].([]any) {
		st := x.(map[string]any)
		if st["can_waive"] == true {
			ktCheck(t, ktPost(t, member, "/kitties/"+id1+"/settlements/"+st["id"].(string)+"/waive", map[string]any{"version": st["version"]},
				http.StatusOK).Data())
		}
	}
	a1 = ktGet(t, admin, id1)
	for _, x := range a1["settlements"].([]any) {
		st := x.(map[string]any)
		if st["can_waive"] == true {
			a1 = ktPost(t, admin, "/kitties/"+id1+"/settlements/"+st["id"].(string)+"/waive", map[string]any{"version": st["version"]}, http.StatusOK).Data()
		}
	}
	ktCheck(t, a1)
	if a1["state"] != "closed" {
		t.Fatalf("K1 closed: %v %v", a1["state"], a1["settlements"])
	}

	// K2: replaced while closing with settlements: nothing expected, no discrepancy.
	a2 := ktIdem(t, admin, "/kitties/"+id2+"/handovers", map[string]any{"to_user_id": admin.id}, http.StatusCreated).Data()
	ho = a2["pending_handover"].(map[string]any)
	a2 = ktPost(t, admin, "/kitties/"+id2+"/handovers/"+ho["id"].(string)+"/accept", map[string]any{"version": ho["version"]}, http.StatusOK).Data()
	ktCheck(t, a2)
	if len(a2["discrepancies"].([]any)) != 0 || a2["holder"].(map[string]any)["user_id"] != admin.id {
		t.Fatalf("K2 replacement: %v %v", a2["discrepancies"], a2["holder"])
	}
	st := ktSettlementFor(t, a2, admin.id)
	if st["payer"].(map[string]any)["user_id"] != holder.id || st["can_move"] != false {
		t.Fatalf("the refund stays with the deleted holder: %v", st)
	}
	a2 = ktPost(t, admin, "/kitties/"+id2+"/settlements/"+st["id"].(string)+"/confirm", map[string]any{"version": st["version"]}, http.StatusOK).Data()
	ktCheck(t, a2)
	if a2["state"] != "closed" {
		t.Fatalf("K2 closed: %v", a2["state"])
	}
}
