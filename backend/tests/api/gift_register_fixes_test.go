package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"montra/backend/internal/giftregister"
	"montra/backend/internal/testutil/apitest"
)

// Gift Register fixes (docs/DECISIONS.md ADR-057, migration 000053):
// co-editor invitations, voiding instead of deleting, linking an existing
// transaction, per-event rule overrides, the fair-use caps and gift photos
// with a location.

func grAudits(t *testing.T, s *apitest.Server, entity, action string) int {
	t.Helper()
	return workerCount(t, s, `select count(*) from audit_events where entity_id = $1 and action = $2`, entity, action)
}

// The owner invites one friend; nothing is shared until they accept. The
// invitee is told at invite time (no names) and answers from their inbox;
// the owner can cancel while it is pending and is told the answer. Removing
// the co-editor, and the co-editor leaving, end access in that request.
func TestGiftRegisterCoEditorInvitationFlow(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := lbNew(t, s, "grInvOwner"), lbNew(t, s, "grInvFriend"), lbNew(t, s, "grInvOther")
	lbFriends(t, a, b)
	lbFriends(t, a, c)
	fam := grFamily(t, a, map[string]any{"name": "Iyer family"})
	famPath := "/gift-register/families/" + fam["id"].(string)
	regID := fam["register_id"].(string)
	sees := func(u lbUser) bool {
		t.Helper()
		r := u.c.Do(t, http.MethodGet, famPath, nil)
		if r.Status != http.StatusOK && r.Status != http.StatusNotFound {
			t.Fatalf("%s: %d %s", u.name, r.Status, r.Raw)
		}
		return r.Status == http.StatusOK
	}
	inbox := func(u lbUser) []any {
		t.Helper()
		return u.c.Do(t, http.MethodGet, "/gift-register/invitations", nil).Expect(t, http.StatusOK).List()
	}

	// Invite: a pending invitation, nothing shared yet.
	reg := grGet(t, a, "/gift-register")
	v0 := reg["version"]
	reg = a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": v0, "user_id": b.id}).Expect(t, http.StatusOK).Data()
	inv, _ := reg["invitation"].(map[string]any)
	if inv == nil || inv["invitee"].(map[string]any)["user_id"] != b.id || reg["co_editor"] != nil {
		t.Fatalf("invited: %v", reg)
	}
	if sees(b) {
		t.Fatal("the invitee sees the register before accepting")
	}
	b.c.Do(t, http.MethodGet, "/gift-register?register_id="+regID, nil).Expect(t, http.StatusNotFound)
	// A retry (even with the old version) answers the same invitation.
	again := a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": v0, "user_id": b.id}).Expect(t, http.StatusOK).Data()
	if again["invitation"].(map[string]any)["id"] != inv["id"] {
		t.Fatalf("retry: %v", again["invitation"])
	}
	if r := a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": reg["version"], "user_id": c.id}); r.Status != http.StatusConflict ||
		lbDetailCode(r) != "co_editor_invitation_pending" {
		t.Fatalf("a second invitation: %d %s", r.Status, r.Raw)
	}
	if g := grGet(t, a, "/gift-register"); g["invitation"] == nil {
		t.Fatal("the owner sees the pending invitation")
	}

	// The inbox: only the invitee; nobody else can answer it.
	ib := inbox(b)
	if len(ib) != 1 || ib[0].(map[string]any)["owner"].(map[string]any)["user_id"] != a.id || ib[0].(map[string]any)["register_id"] != regID ||
		ib[0].(map[string]any)["status"] != "pending" {
		t.Fatalf("b's inbox: %v", ib)
	}
	if len(inbox(c)) != 0 {
		t.Fatal("someone else's inbox lists the invitation")
	}
	invPath := "/gift-register/invitations/" + inv["id"].(string)
	c.c.Do(t, http.MethodPost, invPath+"/accept", nil).Expect(t, http.StatusNotFound)
	c.c.Do(t, http.MethodPost, invPath+"/decline", nil).Expect(t, http.StatusNotFound)
	a.c.Do(t, http.MethodPost, invPath+"/accept", nil).Expect(t, http.StatusNotFound)

	// Told at invite time: no names, a link to the inbox.
	s.RunJobs(t)
	n := grNotes(t, b, "gift_register_co_editor_invited")
	if len(n) != 1 || n[0]["title"] != giftregister.TitleInvite || n[0]["deep_link"] != "/gifts/invitations" ||
		strings.Contains(fmt.Sprint(n[0]), "grInvOwner") || strings.Contains(fmt.Sprint(n[0]), "Iyer") {
		t.Fatalf("invite notice: %v", n)
	}

	// The owner cancels: the invitation is gone and cannot be accepted.
	a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/co-editor/invitation?version=%v", v0), nil).Expect(t, http.StatusConflict)
	reg = a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/co-editor/invitation?version=%v", reg["version"]), nil).Expect(t, http.StatusOK).Data()
	if reg["invitation"] != nil || len(inbox(b)) != 0 {
		t.Fatalf("after cancelling: %v", reg["invitation"])
	}
	if r := b.c.Do(t, http.MethodPost, invPath+"/accept", nil); r.Status != http.StatusConflict || lbDetailCode(r) != "invitation_not_pending" {
		t.Fatalf("accepting a cancelled invitation: %d %s", r.Status, r.Raw)
	}
	a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/co-editor/invitation?version=%v", reg["version"]), nil).Expect(t, http.StatusNotFound)
	if sees(b) || grAudits(t, s, regID, "co_editor_invitation_cancelled") != 1 {
		t.Fatal("cancelled")
	}

	// Declined: nothing shared, the owner is told without names.
	reg = a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": reg["version"], "user_id": b.id}).Expect(t, http.StatusOK).Data()
	invPath = "/gift-register/invitations/" + reg["invitation"].(map[string]any)["id"].(string)
	b.c.Do(t, http.MethodPost, invPath+"/decline", nil).Expect(t, http.StatusOK)
	if r := b.c.Do(t, http.MethodPost, invPath+"/decline", nil); r.Status != http.StatusConflict || lbDetailCode(r) != "invitation_not_pending" {
		t.Fatalf("declining twice: %d %s", r.Status, r.Raw)
	}
	b.c.Do(t, http.MethodPost, invPath+"/accept", nil).Expect(t, http.StatusConflict)
	s.RunJobs(t)
	if n := grNotes(t, a, "gift_register_invitation_declined"); len(n) != 1 || n[0]["title"] != giftregister.TitleInviteDecl ||
		strings.Contains(fmt.Sprint(n[0]), "grInvFriend") {
		t.Fatalf("declined notice: %v", n)
	}
	if sees(b) || grGet(t, a, "/gift-register")["invitation"] != nil {
		t.Fatal("declined")
	}

	// Accepted: access starts now; the owner is told.
	reg = grGet(t, a, "/gift-register")
	reg = a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": reg["version"], "user_id": b.id}).Expect(t, http.StatusOK).Data()
	invPath = "/gift-register/invitations/" + reg["invitation"].(map[string]any)["id"].(string)
	acc := b.c.Do(t, http.MethodPost, invPath+"/accept", nil).Expect(t, http.StatusOK).Data()
	if acc["id"] != regID || acc["role"] != "co_editor" || acc["invitation"] != nil {
		t.Fatalf("accepted: %v", acc)
	}
	if !sees(b) || len(inbox(b)) != 0 {
		t.Fatal("the co-editor sees the register once they accept")
	}
	b.c.Do(t, http.MethodPost, invPath+"/accept", nil).Expect(t, http.StatusConflict)
	s.RunJobs(t)
	if n := grNotes(t, a, "gift_register_invitation_accepted"); len(n) != 1 || n[0]["title"] != giftregister.TitleInviteAccept {
		t.Fatalf("accepted notice: %v", n)
	}
	reg = grGet(t, a, "/gift-register")
	if reg["co_editor"].(map[string]any)["user_id"] != b.id || reg["invitation"] != nil {
		t.Fatalf("owner after accept: %v", reg)
	}
	for _, act := range []string{"co_editor_invited", "co_editor_invitation_declined", "co_editor_invitation_accepted"} {
		if grAudits(t, s, regID, act) == 0 {
			t.Errorf("no %s audit record", act)
		}
	}
	// The co-editor's entry stays after removal, shown as a former editor's.
	bg := grPost(t, b, "/gift-register/gifts", map[string]any{"register_id": regID, "direction": "given", "family_id": fam["id"], "amount": "501"},
		http.StatusCreated).Data()
	a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": reg["version"], "user_id": c.id}).Expect(t, http.StatusConflict)

	// Removing ends access in that request.
	a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/co-editor?version=%v", reg["version"]), nil).Expect(t, http.StatusOK)
	if sees(b) {
		t.Fatal("a removed co-editor still sees the register")
	}
	if ag := grGet(t, a, "/gift-register/gifts/"+bg["id"].(string)); ag["added_by"].(map[string]any)["kind"] != "former_editor" {
		t.Fatalf("added by after removal: %v", ag["added_by"])
	}

	// Leaving ends access in that request too (no worker involved).
	grShare(t, a, b)
	b.c.Do(t, http.MethodPost, "/gift-register/registers/"+regID+"/leave", nil).Expect(t, http.StatusOK)
	if sees(b) || grGet(t, a, "/gift-register")["co_editor"] != nil {
		t.Fatal("left")
	}
	b.c.Do(t, http.MethodPost, "/gift-register/registers/"+regID+"/leave", nil).Expect(t, http.StatusNotFound)

	// A block hides a pending invitation and it cannot be accepted.
	reg = grGet(t, a, "/gift-register")
	reg = a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": reg["version"], "user_id": b.id}).Expect(t, http.StatusOK).Data()
	invPath = "/gift-register/invitations/" + reg["invitation"].(map[string]any)["id"].(string)
	s.Env.ExecWorker(t, `insert into user_blocks (blocker_id, blocked_id) values ($1,$2)`, a.id, b.id)
	if len(inbox(b)) != 0 {
		t.Fatal("a blocked owner's invitation is listed")
	}
	b.c.Do(t, http.MethodPost, invPath+"/accept", nil).Expect(t, http.StatusNotFound)
	if sees(b) {
		t.Fatal("accepted across a block")
	}
	// Not friends any more: refused.
	s.Env.ExecWorker(t, `delete from user_blocks where blocker_id = $1`, a.id)
	s.Env.ExecWorker(t, `delete from user_connections where (user_id = $1 and friend_id = $2) or (user_id = $2 and friend_id = $1)`, a.id, b.id)
	if r := b.c.Do(t, http.MethodPost, invPath+"/accept", nil); r.Status != http.StatusUnprocessableEntity || lbDetailCode(r) != "co_editor_must_be_friend" {
		t.Fatalf("accepting after unfriending: %d %s", r.Status, r.Raw)
	}
}

// History is kept: a gift is voided (with an optional reason), never
// deleted. A voided gift is listed, marked voided, but counts nowhere:
// totals, reciprocity, suggestions, seasons and envelope totals. It can be
// restored. Edits carry the version.
func TestGiftRegisterVoidRestoreAndEdit(t *testing.T) {
	s := apitest.New(t, nil)
	a := lbNew(t, s, "grVoid")
	today := grToday()
	fam := grFamily(t, a, map[string]any{"name": "Kapoor family", "relation": "relative"})
	famID := fam["id"].(string)
	ours := grEvent(t, a, map[string]any{"title": "Our puja", "event_type": "festival", "event_date": today.Format(day), "side": "ours"})
	envPath := "/gift-register/events/" + ours["id"].(string) + "/envelopes"
	e1 := grPost(t, a, envPath, map[string]any{"family_id": famID, "amount": "2101", "envelope_number": 1}, http.StatusCreated).Data()["gift"].(map[string]any)
	g2 := grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "received", "family_id": famID, "amount": "1101",
		"gift_date": today.Format(day)}, http.StatusCreated).Data()
	g2Path := "/gift-register/gifts/" + g2["id"].(string)

	// Edit with the version; a stale edit is refused.
	ed := a.c.Do(t, http.MethodPatch, g2Path, map[string]any{"version": g2["version"], "amount": "1201", "note": "corrected"}).Expect(t, http.StatusOK).Data()
	if grMinor(ed["amount"]) != 120100 || ed["note"] != "corrected" || ed["version"].(float64) != g2["version"].(float64)+1 {
		t.Fatalf("edited: %v", ed)
	}
	if r := a.c.Do(t, http.MethodPatch, g2Path, map[string]any{"version": g2["version"], "amount": "5"}); r.Status != http.StatusConflict ||
		!strings.Contains(string(r.Raw), "VERSION_CONFLICT") {
		t.Fatalf("stale edit: %d %s", r.Status, r.Raw)
	}
	// Both count in the reciprocity totals; the later one (g2) drives the
	// suggestion.
	received := func() (int, int64) {
		t.Helper()
		rec := grGet(t, a, "/gift-register/families/"+famID)["reciprocity"].(map[string]any)
		tot := rec["totals"].([]any)
		if len(tot) == 0 {
			return len(rec["received"].([]any)), 0
		}
		return len(rec["received"].([]any)), grMinor(tot[0].(map[string]any)["received"].(map[string]any)["cash"])
	}
	if n, sum := received(); n != 2 || sum != 330200 {
		t.Fatalf("before voiding: %d %d", n, sum)
	}
	lastGift := func() any {
		return grGet(t, a, "/gift-register/suggestion?family_id="+famID)["steps"].([]any)[0].(map[string]any)["gift_id"]
	}
	if lastGift() != g2["id"] {
		t.Fatal("the suggestion starts from the latest gift received")
	}

	// Void with a reason (stale version refused).
	a.c.Do(t, http.MethodPost, g2Path+"/void", map[string]any{"version": g2["version"]}).Expect(t, http.StatusConflict)
	vd := a.c.Do(t, http.MethodPost, g2Path+"/void", map[string]any{"version": ed["version"], "reason": "entered twice"}).Expect(t, http.StatusOK).Data()
	if vd["voided"] != true || vd["void_reason"] != "entered twice" || vd["voided_by"].(map[string]any)["kind"] != "you" || vd["voided_at"] == nil {
		t.Fatalf("voided: %v", vd)
	}
	if n, sum := received(); n != 1 || sum != 210100 {
		t.Fatalf("a voided gift still counts in the reciprocity: %d %d", n, sum)
	}
	if lastGift() != e1["id"] {
		t.Fatal("the suggestion uses a voided gift")
	}
	// Still in the history, marked voided; filters by status.
	all := a.c.Do(t, http.MethodGet, "/gift-register/gifts?family_id="+famID, nil).Expect(t, http.StatusOK).List()
	active := a.c.Do(t, http.MethodGet, "/gift-register/gifts?status=active&family_id="+famID, nil).Expect(t, http.StatusOK).List()
	voided := a.c.Do(t, http.MethodGet, "/gift-register/gifts?status=voided", nil).Expect(t, http.StatusOK).List()
	if len(all) != 2 || len(active) != 1 || len(voided) != 1 || voided[0].(map[string]any)["id"] != g2["id"] {
		t.Fatalf("lists: %d %d %d", len(all), len(active), len(voided))
	}
	if f := grGet(t, a, "/gift-register/families/"+famID); f["gift_count"].(float64) != 1 || f["can_delete"] != false {
		t.Fatalf("family counts: %v %v", f["gift_count"], f["can_delete"])
	}
	// A voided gift is restored before it is edited or voided again.
	if r := a.c.Do(t, http.MethodPatch, g2Path, map[string]any{"version": vd["version"], "note": "x"}); r.Status != http.StatusConflict ||
		lbDetailCode(r) != "gift_voided" {
		t.Fatalf("editing a voided gift: %d %s", r.Status, r.Raw)
	}
	if r := a.c.Do(t, http.MethodPost, g2Path+"/void", map[string]any{"version": vd["version"]}); lbDetailCode(r) != "gift_voided" {
		t.Fatalf("voiding twice: %s", r.Raw)
	}
	rs := a.c.Do(t, http.MethodPost, g2Path+"/restore", map[string]any{"version": vd["version"]}).Expect(t, http.StatusOK).Data()
	if rs["voided"] != false || rs["void_reason"] != nil || rs["voided_by"] != nil {
		t.Fatalf("restored: %v", rs)
	}
	if n, sum := received(); n != 2 || sum != 330200 {
		t.Fatalf("after restoring: %d %d", n, sum)
	}
	if r := a.c.Do(t, http.MethodPost, g2Path+"/restore", map[string]any{"version": rs["version"]}); lbDetailCode(r) != "gift_not_voided" {
		t.Fatalf("restoring a gift that counts: %s", r.Raw)
	}
	// DELETE voids too: nothing is deleted.
	dv := a.c.Do(t, http.MethodDelete, fmt.Sprintf("%s?version=%v", g2Path, rs["version"]), nil).Expect(t, http.StatusOK).Data()
	if dv["voided"] != true || workerCount(t, s, `select count(*) from gifts where id = $1`, g2["id"]) != 1 {
		t.Fatalf("delete voids: %v", dv["voided"])
	}
	for _, act := range []string{"voided", "restored", "updated"} {
		if grAudits(t, s, g2["id"].(string), act) == 0 {
			t.Errorf("no %s audit record", act)
		}
	}
	// A card with only voided gifts keeps its history.
	empty := grFamily(t, a, map[string]any{"name": "Typo family"})
	tg := grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "given", "family_id": empty["id"], "amount": "1"}, http.StatusCreated).Data()
	a.c.Do(t, http.MethodPost, "/gift-register/gifts/"+tg["id"].(string)+"/void", map[string]any{"version": tg["version"]}).Expect(t, http.StatusOK)
	ef := grGet(t, a, "/gift-register/families/"+empty["id"].(string))
	if r := a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/families/%s?version=%v", ef["id"], ef["version"]), nil); lbDetailCode(r) != "family_has_gifts" {
		t.Fatalf("deleting a card with a voided gift: %s", r.Raw)
	}

	// Envelopes: a voided entry leaves the totals and frees its number;
	// restoring it while the number is taken again is refused.
	es := grGet(t, a, envPath)
	if es["count"].(float64) != 1 {
		t.Fatalf("session: %v", es["count"])
	}
	a.c.Do(t, http.MethodPost, "/gift-register/gifts/"+e1["id"].(string)+"/void", map[string]any{"version": e1["version"]}).Expect(t, http.StatusOK)
	es = grGet(t, a, envPath)
	if es["count"].(float64) != 0 || len(es["totals"].([]any)) != 0 || len(es["entries"].([]any)) != 1 ||
		es["entries"].([]any)[0].(map[string]any)["voided"] != true || es["next_envelope_number"].(float64) != 1 {
		t.Fatalf("session after voiding: %v", es)
	}
	grPost(t, a, envPath, map[string]any{"family_id": famID, "amount": "2001", "envelope_number": 1}, http.StatusCreated)
	e1v := grGet(t, a, "/gift-register/gifts/"+e1["id"].(string))
	if r := a.c.Do(t, http.MethodPost, "/gift-register/gifts/"+e1["id"].(string)+"/restore", map[string]any{"version": e1v["version"]}); r.Status != http.StatusConflict ||
		lbDetailCode(r) != "envelope_number_taken" {
		t.Fatalf("restoring onto a taken envelope number: %d %s", r.Status, r.Raw)
	}
	fs := grPost(t, a, envPath+"/count", map[string]any{"counted": "2001"}, http.StatusOK).Data()
	if c := fs["counts"].([]any)[0].(map[string]any); c["status"] != "matched" || c["entries_count"].(float64) != 1 {
		t.Fatalf("count leaves voided entries out: %v", c)
	}

	// Seasons: a voided gift given stops counting.
	season := grPost(t, a, "/gift-register/seasons", map[string]any{"name": "Festive", "starts_on": today.AddDate(0, 0, -5).Format(day),
		"ends_on": today.AddDate(0, 1, 0).Format(day), "budgets": []map[string]any{{"currency": "INR", "amount": "10000"}}}, http.StatusCreated).Data()
	gv := grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "given", "family_id": famID, "amount": "5000", "gift_date": today.Format(day)},
		http.StatusCreated).Data()
	use := func() int64 {
		return grMinor(grGet(t, a, "/gift-register/seasons/"+season["id"].(string))["usage"].([]any)[0].(map[string]any)["given"])
	}
	if use() != 500000 {
		t.Fatalf("season given: %d", use())
	}
	a.c.Do(t, http.MethodPost, "/gift-register/gifts/"+gv["id"].(string)+"/void", map[string]any{"version": gv["version"]}).Expect(t, http.StatusOK)
	if use() != 0 {
		t.Fatalf("a voided gift still counts against the season: %d", use())
	}
}

// Link an existing transaction to a gift (§3.4 A.2): your own, of the
// matching type and currency, not linked to another gift that counts; and
// the per-event rule override (§3.5), with its working.
func TestGiftRegisterLinkTransactionAndRuleOverride(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "grLink"), lbNew(t, s, "grLinkOther")
	today := grToday()
	open := today.AddDate(0, -1, 0).Format(day)
	bank := createAccount(t, a.c, map[string]any{"name": "Link Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000", "opening_date": open})["id"].(string)
	usd := createAccount(t, a.c, map[string]any{"name": "Link USD", "account_type": "bank", "currency": "USD", "opening_balance": "500", "opening_date": open})["id"].(string)
	exp := createTx(t, a.c, map[string]any{"type": "expense", "account_id": bank, "amount": "1101"})["id"].(string)
	exp2 := createTx(t, a.c, map[string]any{"type": "expense", "account_id": bank, "amount": "2101"})["id"].(string)
	inc := createTx(t, a.c, map[string]any{"type": "income", "account_id": bank, "amount": "501"})["id"].(string)
	usdExp := createTx(t, a.c, map[string]any{"type": "expense", "account_id": usd, "amount": "11"})["id"].(string)
	bBank := createAccount(t, b.c, map[string]any{"name": "Other Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100", "opening_date": open})["id"].(string)
	bExp := createTx(t, b.c, map[string]any{"type": "expense", "account_id": bBank, "amount": "10"})["id"].(string)
	fam := grFamily(t, a, map[string]any{"name": "Shah family", "relation": "relative"})
	famID := fam["id"].(string)
	gift := func(body map[string]any) *apitest.Response {
		t.Helper()
		body["family_id"] = famID
		return a.c.Do(t, http.MethodPost, "/gift-register/gifts", body, "Idempotency-Key", grKey())
	}

	g := gift(map[string]any{"direction": "given", "amount": "1101", "link_transaction_id": exp}).Expect(t, http.StatusCreated).Data()
	if g["linked_transaction_id"] != exp {
		t.Fatalf("linked: %v", g)
	}
	for _, bad := range []struct {
		body   map[string]any
		status int
		code   string
	}{
		{map[string]any{"direction": "received", "amount": "1101", "link_transaction_id": exp2}, http.StatusUnprocessableEntity, "gift_transaction_type"},
		{map[string]any{"direction": "given", "amount": "1101", "link_transaction_id": exp}, http.StatusConflict, "transaction_already_linked"},
		{map[string]any{"direction": "given", "amount": "11", "link_transaction_id": usdExp}, http.StatusUnprocessableEntity, "gift_currency_mismatch"},
		{map[string]any{"direction": "given", "amount": "10", "link_transaction_id": bExp}, http.StatusUnprocessableEntity, ""},
		{map[string]any{"direction": "given", "amount": "10", "link_transaction_id": exp2, "payment": map[string]any{"account_id": bank}}, http.StatusUnprocessableEntity, ""},
	} {
		r := gift(bad.body)
		if r.Status != bad.status || (bad.code != "" && lbDetailCode(r) != bad.code) {
			t.Fatalf("%v: %d %s", bad.body, r.Status, r.Raw)
		}
	}
	// An income links to a gift received; a later edit links or unlinks.
	rg := gift(map[string]any{"direction": "received", "amount": "501"}).Expect(t, http.StatusCreated).Data()
	rg = a.c.Do(t, http.MethodPatch, "/gift-register/gifts/"+rg["id"].(string), map[string]any{"version": rg["version"], "link_transaction_id": inc}).
		Expect(t, http.StatusOK).Data()
	if rg["linked_transaction_id"] != inc {
		t.Fatalf("linked by edit: %v", rg)
	}
	rg = a.c.Do(t, http.MethodPatch, "/gift-register/gifts/"+rg["id"].(string), map[string]any{"version": rg["version"], "clear": []string{"link_transaction_id"}}).
		Expect(t, http.StatusOK).Data()
	if rg["linked_transaction_id"] != nil {
		t.Fatalf("unlinked: %v", rg)
	}
	// Mark given links an existing payment too.
	ev := grEvent(t, a, map[string]any{"title": "Shah wedding", "event_type": "wedding", "event_date": today.AddDate(0, 0, 5).Format(day), "side": "theirs",
		"host_family_id": famID, "planned_amount": "2101"})
	md := a.c.Do(t, http.MethodPost, "/gift-register/events/"+ev["id"].(string)+"/mark-given", map[string]any{"version": ev["version"],
		"link_transaction_id": exp2}, "Idempotency-Key", grKey()).Expect(t, http.StatusOK).Data()
	if md["gifts"].([]any)[0].(map[string]any)["linked_transaction_id"] != exp2 {
		t.Fatalf("mark given with a link: %v", md["gifts"])
	}
	// Voiding a gift frees its transaction; restoring it while the
	// transaction belongs to another gift is refused.
	a.c.Do(t, http.MethodPost, "/gift-register/gifts/"+g["id"].(string)+"/void", map[string]any{"version": g["version"]}).Expect(t, http.StatusOK)
	gift(map[string]any{"direction": "given", "amount": "1101", "link_transaction_id": exp}).Expect(t, http.StatusCreated)
	gv := grGet(t, a, "/gift-register/gifts/"+g["id"].(string))
	if r := a.c.Do(t, http.MethodPost, "/gift-register/gifts/"+g["id"].(string)+"/restore", map[string]any{"version": gv["version"]}); lbDetailCode(r) != "transaction_already_linked" {
		t.Fatalf("restore onto a reused transaction: %s", r.Raw)
	}

	// Rule override on one event: last received + 20 %, no rounding.
	grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "received", "family_id": famID, "amount": "2101",
		"gift_date": today.Format(day)}, http.StatusCreated)
	ov := grEvent(t, a, map[string]any{"title": "Shah housewarming", "event_type": "housewarming", "event_date": today.AddDate(0, 0, 9).Format(day),
		"side": "theirs", "host_family_id": famID, "rule_override": map[string]any{"kind": "last_plus_percent", "percent": 20, "shagun_rounding": false}})
	sg := ov["suggestion"].(map[string]any)
	ro := ov["rule_override"].(map[string]any)
	if ro["kind"] != "last_plus_percent" || ro["percent"].(float64) != 20 || sg["rule_source"] != "event" || grMinor(sg["amount"]) != 252120 ||
		sg["rounded"] != false {
		t.Fatalf("override: %v %v", ro, sg)
	}
	if reg := grGet(t, a, "/gift-register"); reg["rule"].(map[string]any)["kind"] != "match_last" {
		t.Fatalf("the register rule is unchanged: %v", reg["rule"])
	}
	ov = a.c.Do(t, http.MethodPatch, "/gift-register/events/"+ov["id"].(string), map[string]any{"version": ov["version"],
		"rule_override": map[string]any{"kind": "relation_table", "percent": 0, "shagun_rounding": true}}).Expect(t, http.StatusOK).Data()
	if sg = ov["suggestion"].(map[string]any); sg["basis"] != "relation_table" || grMinor(sg["amount"]) != 210100 || sg["rule_source"] != "event" {
		t.Fatalf("override edited: %v", sg)
	}
	a.c.Do(t, http.MethodPatch, "/gift-register/events/"+ov["id"].(string), map[string]any{"version": ov["version"],
		"rule_override": map[string]any{"kind": "last_plus_percent", "percent": 150, "shagun_rounding": true}}).Expect(t, http.StatusUnprocessableEntity)
	ov = a.c.Do(t, http.MethodPatch, "/gift-register/events/"+ov["id"].(string), map[string]any{"version": ov["version"], "clear": []string{"rule_override"}}).
		Expect(t, http.StatusOK).Data()
	if ov["rule_override"] != nil || ov["suggestion"].(map[string]any)["rule_source"] != "register" {
		t.Fatalf("override cleared: %v %v", ov["rule_override"], ov["suggestion"])
	}
}

// Fair use (§3.6): 5,000 gifts and 2,000 family cards per register; the
// next one is refused. Gift photos with a location are refused at upload.
func TestGiftRegisterFairUseCapsAndPhotoLocation(t *testing.T) {
	s := apitest.New(t, nil)
	a := lbNew(t, s, "grCaps")
	fam := grFamily(t, a, map[string]any{"name": "Seed family"})
	regID := fam["register_id"].(string)
	s.Env.ExecWorker(t, `insert into gift_families (register_id, name) select $1, 'Card ' || i from generate_series(1, 1998) i`, regID)
	grFamily(t, a, map[string]any{"name": "Card 2000"})
	if r := grPost(t, a, "/gift-register/families", map[string]any{"name": "Card 2001"}, http.StatusUnprocessableEntity); lbDetailCode(r) != "record_limit_reached" {
		t.Fatalf("the 2,001st card: %s", r.Raw)
	}
	// A typed name that would create a card on the fly is refused too.
	if r := grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "given", "family_name": "Brand new family", "amount": "1"},
		http.StatusUnprocessableEntity); lbDetailCode(r) != "record_limit_reached" {
		t.Fatalf("a card on the fly past the cap: %s", r.Raw)
	}
	s.Env.ExecWorker(t, `insert into gifts (register_id, family_id, direction, kind, amount_minor, currency, gift_date)
		select $1, $2, 'given', 'cash', 100, 'INR', current_date from generate_series(1, 4999)`, regID, fam["id"])
	grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "given", "family_id": fam["id"], "amount": "1"}, http.StatusCreated)
	if r := grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "given", "family_id": fam["id"], "amount": "1"},
		http.StatusUnprocessableEntity); lbDetailCode(r) != "record_limit_reached" {
		t.Fatalf("the 5,001st gift: %s", r.Raw)
	}
	if g := grGet(t, a, "/gift-register"); g["gift_count"].(float64) != 5000 || g["family_count"].(float64) != 2000 {
		t.Fatalf("counts: %v %v", g["gift_count"], g["family_count"])
	}

	// Photos: location metadata is refused; a clean photo is attached.
	b := lbNew(t, s, "grPhoto")
	gps := intentFor(t, b.c, "gift_photo", "geo.jpg", gpsJPEG(t))
	if r := putContent(t, b.c, gps, gpsJPEG(t)); r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Raw), "location_metadata") {
		t.Fatalf("location photo: %d %s", r.Status, r.Raw)
	}
	geoID := gps["file"].(map[string]any)["id"]
	if r := b.c.Do(t, http.MethodPost, "/gift-register/gifts", map[string]any{"direction": "received", "family_name": "Photo family", "kind": "item",
		"item_name": "Lamp", "amount": "900", "photo_file_id": geoID}, "Idempotency-Key", grKey()); r.Status < 400 || r.Status >= 500 {
		t.Fatalf("a refused photo on a gift: %d %s", r.Status, r.Raw)
	}
	photo := uploadFile(t, b.c, "gift_photo", "lamp.png", "image/png", mediaPNG(t, 20, 10))
	pg := grPost(t, b, "/gift-register/gifts", map[string]any{"direction": "received", "family_name": "Photo family", "kind": "item", "item_name": "Lamp",
		"amount": "900", "photo_file_id": photo}, http.StatusCreated).Data()
	if pg["photo_file_id"] != photo || pg["estimated"] != true {
		t.Fatalf("photo gift: %v", pg)
	}
}

// Review fixes (wave 2): a person's own links behind a gift (their
// transaction, Lend & Borrow forgiveness or owned item) reach nobody else,
// in the API or in the owner's export; an entry cannot be restored or moved
// into cash already counted and deposited; a linked gift keeps the
// transaction's currency.
func TestGiftRegisterReviewLinksAndDeposit(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "grRevOwner"), lbNew(t, s, "grRevCo")
	lbFriends(t, a, b)
	grShare(t, a, b)
	today := grToday()
	open := today.AddDate(0, -1, 0).Format(day)

	// The owner forgives part of a loan: the gift is in the shared register,
	// the forgiveness link is the owner's alone.
	iou := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_name": "Ravi Kumar", "amount": "1000", "currency": "INR"})
	fd := lbAct(t, a, iou["id"].(string), "forgive", map[string]any{"version": lbVersion(lbGet(t, a, iou["id"].(string))), "amount": "300"}, http.StatusOK).Data()
	f := fd["forgiven"].([]any)[0].(map[string]any)
	gid := f["gift_record_id"].(string)
	if g := grGet(t, a, "/gift-register/gifts/"+gid); g["iou_forgiveness_id"] != f["id"] {
		t.Fatalf("the owner's own link: %v", g["iou_forgiveness_id"])
	}
	if g := grGet(t, b, "/gift-register/gifts/"+gid); g["iou_forgiveness_id"] != nil || g["owned_item_id"] != nil {
		t.Fatalf("the co-editor sees the owner's forgiveness link: %v", g)
	}
	for _, x := range b.c.Do(t, http.MethodGet, "/gift-register/gifts", nil).Expect(t, http.StatusOK).List() {
		if x.(map[string]any)["iou_forgiveness_id"] != nil {
			t.Fatal("the co-editor's gift list carries the owner's forgiveness link")
		}
	}

	// The co-editor links their own expense: the owner's export leaves it out.
	bBank := createAccount(t, b.c, map[string]any{"name": "Co Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000", "opening_date": open})["id"].(string)
	bExp := createTx(t, b.c, map[string]any{"type": "expense", "account_id": bBank, "amount": "1101"})["id"].(string)
	fam := grFamily(t, a, map[string]any{"name": "Mehta family", "relation": "friend"})
	bg := b.c.Do(t, http.MethodPost, "/gift-register/gifts", map[string]any{"register_id": fam["register_id"], "direction": "given", "family_id": fam["id"],
		"amount": "1101", "link_transaction_id": bExp}, "Idempotency-Key", grKey()).Expect(t, http.StatusCreated).Data()
	if bg["linked_transaction_id"] != bExp {
		t.Fatalf("the co-editor's link: %v", bg["linked_transaction_id"])
	}
	if g := grGet(t, a, "/gift-register/gifts/"+bg["id"].(string)); g["linked_transaction_id"] != nil {
		t.Fatalf("the owner sees the co-editor's transaction: %v", g["linked_transaction_id"])
	}
	files := lbExport(t, s, a)
	gifts, ok := files["gifts.json"]
	if !ok || !strings.Contains(gifts, bg["id"].(string)) || !strings.Contains(gifts, f["id"].(string)) {
		t.Fatal("the owner's export misses the register's gifts or their own forgiveness link")
	}
	if strings.Contains(gifts, bExp) {
		t.Fatal("the owner's export carries the co-editor's transaction")
	}

	// Changing a linked gift's currency away from its transaction's: refused.
	ag := grGet(t, b, "/gift-register/gifts/"+bg["id"].(string))
	if r := b.c.Do(t, http.MethodPatch, "/gift-register/gifts/"+bg["id"].(string), map[string]any{"version": ag["version"], "amount": "13",
		"currency": "USD"}); r.Status != http.StatusUnprocessableEntity || lbDetailCode(r) != "gift_currency_mismatch" {
		t.Fatalf("currency away from the link: %d %s", r.Status, r.Raw)
	}

	// Deposited cash: a voided entry is not restored into it, and no entry
	// moves into it; other entries are still corrected.
	bank := createAccount(t, a.c, map[string]any{"name": "Rev Bank", "account_type": "bank", "currency": "INR", "opening_balance": "0", "opening_date": open})["id"].(string)
	ours := grEvent(t, a, map[string]any{"title": "Our griha pravesh", "event_type": "housewarming", "event_date": today.Format(day), "side": "ours"})
	envPath := "/gift-register/events/" + ours["id"].(string) + "/envelopes"
	e1 := grPost(t, a, envPath, map[string]any{"family_id": fam["id"], "amount": "501", "envelope_number": 1}, http.StatusCreated).Data()["gift"].(map[string]any)
	e2 := grPost(t, a, envPath, map[string]any{"family_name": "Joshi family", "amount": "1101", "envelope_number": 2}, http.StatusCreated).Data()["gift"].(map[string]any)
	e2 = a.c.Do(t, http.MethodPost, "/gift-register/gifts/"+e2["id"].(string)+"/void", map[string]any{"version": e2["version"]}).Expect(t, http.StatusOK).Data()
	grPost(t, a, envPath+"/count", map[string]any{"counted": "501"}, http.StatusOK)
	a.c.Do(t, http.MethodPost, envPath+"/deposit", map[string]any{"splits": []map[string]any{{"account_id": bank, "amount": "501"}}},
		"Idempotency-Key", grKey()).Expect(t, http.StatusOK)
	if r := a.c.Do(t, http.MethodPost, "/gift-register/gifts/"+e2["id"].(string)+"/restore", map[string]any{"version": e2["version"]}); r.Status != http.StatusConflict ||
		lbDetailCode(r) != "count_deposited" {
		t.Fatalf("restoring into deposited cash: %d %s", r.Status, r.Raw)
	}
	loose := grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "received", "family_id": fam["id"], "amount": "251"}, http.StatusCreated).Data()
	if r := a.c.Do(t, http.MethodPatch, "/gift-register/gifts/"+loose["id"].(string), map[string]any{"version": loose["version"],
		"event_id": ours["id"]}); r.Status != http.StatusConflict || lbDetailCode(r) != "count_deposited" {
		t.Fatalf("moving an entry into deposited cash: %d %s", r.Status, r.Raw)
	}
	a.c.Do(t, http.MethodPatch, "/gift-register/gifts/"+e1["id"].(string), map[string]any{"version": e1["version"], "note": "from both"}).
		Expect(t, http.StatusOK)
	// In another currency the event still takes entries.
	a.c.Do(t, http.MethodPatch, "/gift-register/gifts/"+loose["id"].(string), map[string]any{"version": loose["version"],
		"event_id": ours["id"], "amount": "5", "currency": "USD"}).Expect(t, http.StatusOK)
}
