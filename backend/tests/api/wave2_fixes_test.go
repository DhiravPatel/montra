package api_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/search"
	"montra/backend/internal/testutil/apitest"
)

// Wave 2 fixes across the six features built from docs/PENDING_FEATURE.md
// (migration 20261118000050_wave2_fixes.sql).

// Every section search offers can be remembered as a recent search: the
// search_history scope constraint lists them all.
func TestSearchSavesEverySection(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "savescopes"))
	scopes := append([]string{"all"}, search.Scopes...)
	// History keeps only the newest searches, and there are more sections
	// than that: each one must be the newest right after it is saved.
	saved := map[string]bool{}
	for _, scope := range scopes {
		r := c.Do(t, http.MethodGet, "/search?q=lamp&save=true&scope="+scope, nil)
		if r.Status != http.StatusOK {
			t.Fatalf("saving a search in %s: %d %s", scope, r.Status, r.Raw)
		}
		recent := c.Do(t, http.MethodGet, "/search/recent", nil).Expect(t, http.StatusOK).List()
		if len(recent) == 0 || recent[0].(map[string]any)["scope"] != scope {
			t.Fatalf("%s was not remembered: %v", scope, recent)
		}
		saved[scope] = true
	}
	for _, scope := range []string{"wishlist_items", "ious", "gift_families", "gift_events", "owned_items"} {
		if !saved[scope] {
			t.Fatalf("new section %s missing from search.Scopes or history", scope)
		}
	}
}

// An item given away can be recorded as a gift given in the Gift Register:
// a family card (chosen or by name), the estimated value (the purchase
// price by default), linked both ways.
func TestThingsIOwnGivenAwayRecordsAGift(t *testing.T) {
	s := apitest.New(t, nil)
	a := lbNew(t, s, "ownGift")
	other := lbNew(t, s, "ownGiftOther")
	end := func(id string, body map[string]any) *apitest.Response {
		t.Helper()
		return ownDo(t, a.c, http.MethodPost, id, "/end", body, "Idempotency-Key", key())
	}

	// Only a given-away item becomes a gift, and it needs a family.
	kettle := ownCreate(t, a.c, map[string]any{"name": "Electric kettle", "price": "2400"})["id"].(string)
	end(kettle, map[string]any{"kind": "discarded", "record_gift": map[string]any{"family_name": "Sharma"}}).Expect(t, http.StatusUnprocessableEntity)
	end(kettle, map[string]any{"kind": "given_away", "record_gift": map[string]any{}}).Expect(t, http.StatusUnprocessableEntity)
	end(kettle, map[string]any{"kind": "given_away", "record_gift": map[string]any{"family_name": "Sharma", "estimated_value": "0"}}).
		Expect(t, http.StatusUnprocessableEntity)
	ttExpectCode(t, end(kettle, map[string]any{"kind": "given_away", "record_gift": map[string]any{"family_name": "Sharma",
		"note": "card 4111 1111 1111 1111"}}), http.StatusUnprocessableEntity, "contains_secret")
	// Another person's family card is not offered (404 for them, a field error here).
	theirs := grFamily(t, other, map[string]any{"name": "Kapoor"})["id"].(string)
	end(kettle, map[string]any{"kind": "given_away", "record_gift": map[string]any{"family_id": theirs}}).Expect(t, http.StatusUnprocessableEntity)
	if d := ownGet(t, a.c, kettle); d["status"] != "owned" {
		t.Fatalf("a refused end of life changed the item: %v", d["status"])
	}

	// By name: a new card; the estimate defaults to the purchase price.
	d := end(kettle, map[string]any{"kind": "given_away", "notes": "Moved out", "record_gift": map[string]any{"family_name": "Sharma",
		"note": "For their new flat"}}).Expect(t, http.StatusOK).Data()
	disp := d["disposal"].(map[string]any)
	giftID, _ := disp["gift_id"].(string)
	if d["status"] != "given_away" || giftID == "" {
		t.Fatalf("given away: %v", d)
	}
	g := grGet(t, a, "/gift-register/gifts/"+giftID)
	if g["direction"] != "given" || g["kind"] != "item" || g["estimated"] != true || grMinor(g["amount"]) != 240000 || g["item_name"] != "Electric kettle" ||
		g["source"] != "things_i_own" || g["owned_item_id"] != kettle || g["note"] != "For their new flat" ||
		g["family"].(map[string]any)["name"] != "Sharma" {
		t.Fatalf("the recorded gift: %v", g)
	}

	// A chosen card and a typed estimate.
	fam := grFamily(t, a, map[string]any{"name": "Iyer"})["id"].(string)
	chair := ownCreate(t, a.c, map[string]any{"name": "Rocking chair", "price": "9000"})["id"].(string)
	d = end(chair, map[string]any{"kind": "given_away", "record_gift": map[string]any{"family_id": fam, "estimated_value": "4500"}}).
		Expect(t, http.StatusOK).Data()
	g2 := grGet(t, a, "/gift-register/gifts/"+d["disposal"].(map[string]any)["gift_id"].(string))
	if grMinor(g2["amount"]) != 450000 || g2["family"].(map[string]any)["id"] != fam || g2["owned_item_id"] != chair {
		t.Fatalf("chosen family and estimate: %v", g2)
	}
	if fs := a.c.Do(t, http.MethodGet, "/gift-register/families?q=sharma", nil).Expect(t, http.StatusOK).List(); len(fs) != 1 {
		t.Fatalf("the family typed by name is a card: %v", fs)
	}

	// Without record_gift nothing is recorded.
	lamp := ownCreate(t, a.c, map[string]any{"name": "Desk lamp", "price": "1500"})["id"].(string)
	d = end(lamp, map[string]any{"kind": "given_away"}).Expect(t, http.StatusOK).Data()
	if d["disposal"].(map[string]any)["gift_id"] != nil {
		t.Fatalf("a gift was recorded without asking: %v", d["disposal"])
	}

	// Deleting the gift voids it (history is kept, ADR-057): the item's end
	// of life and both links stay.
	a.c.Do(t, http.MethodDelete, "/gift-register/gifts/"+giftID+"?version="+itoa(g["version"]), nil).Expect(t, http.StatusOK)
	d = ownGet(t, a.c, kettle)
	if d["status"] != "given_away" || d["disposal"].(map[string]any)["gift_id"] != giftID {
		t.Fatalf("after voiding the gift: %v", d["disposal"])
	}
	// The other person sees neither record.
	other.c.Do(t, http.MethodGet, "/owned-items/"+chair, nil).Expect(t, http.StatusNotFound)
	other.c.Do(t, http.MethodGet, "/gift-register/gifts/"+g2["id"].(string), nil).Expect(t, http.StatusNotFound)
}

// When a kitty's holder deletes their account, a group admin (only) asks
// another member to take over; they accept as with any handover, and the
// cash on hand becomes a discrepancy attributed to the deleted holder
// under the kitty's rule.
func TestKittyHolderReplacementAfterAccountDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	admin, holder, member := ktNew(t, s, "ktRepAdmin"), ktNew(t, s, "ktRepHolder"), ktNew(t, s, "ktRepMember")
	gid := ktGroup(t, admin, holder, member)
	d := ktIdem(t, holder, "/groups/"+gid+"/kitties", map[string]any{"name": "Trek", "pledge_method": "equal", "pledge_per_person": "1000",
		"unexplained_treatment": "holder_absorbs", "start": true}, http.StatusCreated).Data()
	kid := d["id"].(string)
	for _, who := range []string{admin.id, holder.id, member.id} {
		d = ktIdem(t, holder, "/kitties/"+kid+"/contributions", map[string]any{"amount": "1000", "contributor_user_id": who}, http.StatusCreated).Data()
	}
	ktCheck(t, d)
	if ktM(d["cash_on_hand"]) != 300000 {
		t.Fatalf("cash on hand: %v", d["cash_on_hand"])
	}
	// While the holder is here, nobody else may replace them.
	if p := ktGet(t, admin, kid)["permissions"].(map[string]any); p["can_replace_holder"] != false {
		t.Fatalf("replacement offered while the holder is active: %v", p)
	}
	ktIdem(t, admin, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": member.id}, http.StatusForbidden)

	// The holder deletes their account.
	hid := uuid.MustParse(holder.id)
	s.Env.ExecWorker(t, `insert into account_deletion_requests (user_id, status, scheduled_for) values ($1, 'scheduled', now() - interval '1 minute')`, hid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'kt-rep-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)

	ad := ktGet(t, admin, kid)
	if h := ad["holder"].(map[string]any); h["deleted"] != true || ad["permissions"].(map[string]any)["can_replace_holder"] != true {
		t.Fatalf("after the holder's deletion: %v %v", h, ad["permissions"])
	}
	// A plain member may not replace the holder.
	md := ktGet(t, member, kid)
	if md["permissions"].(map[string]any)["can_replace_holder"] != false {
		t.Fatalf("a plain member is offered the replacement: %v", md["permissions"])
	}
	ktIdem(t, member, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": member.id}, http.StatusForbidden)
	ktIdem(t, admin, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": holder.id}, http.StatusUnprocessableEntity)

	// The admin asks the member; the admin may cancel and ask again.
	d = ktIdem(t, admin, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": member.id}, http.StatusCreated).Data()
	ho := d["pending_handover"].(map[string]any)
	if ho["replacement"] != true || ho["from"].(map[string]any)["user_id"] != holder.id || ho["requested_by"].(map[string]any)["user_id"] != admin.id ||
		d["permissions"].(map[string]any)["can_cancel_handover"] != true {
		t.Fatalf("replacement request: %v %v", ho, d["permissions"])
	}
	if ktGet(t, member, kid)["permissions"].(map[string]any)["can_cancel_handover"] != false {
		t.Fatal("the new holder may cancel a replacement")
	}
	ktIdem(t, admin, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": admin.id}, http.StatusConflict)
	ktPost(t, member, "/kitties/"+kid+"/handovers/"+ho["id"].(string)+"/cancel", map[string]any{"version": ho["version"]}, http.StatusForbidden)
	d = ktPost(t, admin, "/kitties/"+kid+"/handovers/"+ho["id"].(string)+"/cancel", map[string]any{"version": ho["version"]}, http.StatusOK).Data()
	if d["pending_handover"] != nil {
		t.Fatalf("cancelled replacement still pending: %v", d["pending_handover"])
	}
	d = ktIdem(t, admin, "/kitties/"+kid+"/handovers", map[string]any{"to_user_id": member.id}, http.StatusCreated).Data()
	ho = d["pending_handover"].(map[string]any)
	s.RunJobs(t)
	ktHasNotice(t, member, "You've been asked to hold a kitty in Goa Trip.")

	// Only the new holder accepts; nothing can be received from a deleted holder.
	ktPost(t, admin, "/kitties/"+kid+"/handovers/"+ho["id"].(string)+"/accept", map[string]any{"version": ho["version"]}, http.StatusForbidden)
	ktPost(t, member, "/kitties/"+kid+"/handovers/"+ho["id"].(string)+"/accept", map[string]any{"version": ho["version"], "received": "3000"},
		http.StatusUnprocessableEntity)
	d = ktPost(t, member, "/kitties/"+kid+"/handovers/"+ho["id"].(string)+"/accept", map[string]any{"version": ho["version"]}, http.StatusOK).Data()
	ktCheck(t, d)
	if d["holder"].(map[string]any)["user_id"] != member.id || d["my_role"] != "holder" || ktM(d["cash_on_hand"]) != 0 {
		t.Fatalf("after the replacement: %v %v %v", d["holder"], d["my_role"], d["cash_on_hand"])
	}
	dis := d["discrepancies"].([]any)
	if len(dis) != 1 {
		t.Fatalf("discrepancies: %v", dis)
	}
	x := dis[0].(map[string]any)
	if x["source"] != "handover" || ktM(x["amount"]) != -300000 || x["treatment"] != "holder_absorbs" ||
		x["attributed_to"].(map[string]any)["user_id"] != holder.id || x["attributed_to"].(map[string]any)["deleted"] != true {
		t.Fatalf("the cash on hand is attributed to the deleted holder: %v", x)
	}
	// Holder absorbs: the deleted holder's position carries the shortfall;
	// the others keep their contributions.
	if ktM(ktMember(t, d, holder.id)["net"]) != -200000 || ktM(ktMember(t, d, admin.id)["net"]) != 100000 ||
		ktM(ktMember(t, d, member.id)["net"]) != 100000 {
		t.Fatalf("positions after the replacement: %v", d["members"])
	}
	var replaced bool
	for _, e := range d["history"].([]any) {
		ev := e.(map[string]any)
		if ev["kind"] == "holder_replaced" {
			replaced = true
		}
	}
	if !replaced || len(d["holders"].([]any)) != 2 {
		t.Fatalf("history and holders: %v %v", d["history"], d["holders"])
	}
	// Now an ordinary kitty: no further replacement is offered.
	if p := ktGet(t, admin, kid)["permissions"].(map[string]any); p["can_replace_holder"] != false {
		t.Fatalf("replacement still offered: %v", p)
	}
}

// The Think Twice end-wait hook exists only when the server runs with
// TEST_HOOKS_ENABLED (development and test only), and only for the
// caller's own waiting items.
func TestThinkTwiceEndWaitTestHook(t *testing.T) {
	off := apitest.New(t, nil)
	c0, _ := off.Login(t, off.Register(t, "hookoff"))
	item := ttCreate(t, c0, map[string]any{"name": "Desk lamp", "price": "4500"})
	c0.Do(t, http.MethodPost, "/test-hooks/think-twice/items/"+item["id"].(string)+"/end-wait", nil).Expect(t, http.StatusNotFound)

	s := apitest.New(t, map[string]string{"TEST_HOOKS_ENABLED": "true"})
	c, _ := s.Login(t, s.Register(t, "hookon"))
	other, _ := s.Login(t, s.Register(t, "hookother"))
	item = ttCreate(t, c, map[string]any{"name": "Desk lamp", "price": "4500"})
	id := item["id"].(string)
	if item["status"] != "waiting" {
		t.Fatalf("new item: %v", item["status"])
	}
	other.Do(t, http.MethodPost, "/test-hooks/think-twice/items/"+id+"/end-wait", nil).Expect(t, http.StatusNotFound)
	d := c.Do(t, http.MethodPost, "/test-hooks/think-twice/items/"+id+"/end-wait", nil).Expect(t, http.StatusOK).Data()
	if d["status"] != "ready_to_decide" {
		t.Fatalf("after ending the wait: %v", d["status"])
	}
	if l := c.Do(t, http.MethodGet, "/think-twice/items?tab=decide", nil).Expect(t, http.StatusOK).List(); len(l) != 1 {
		t.Fatalf("decide tab: %v", l)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/test-hooks/think-twice/items/"+id+"/end-wait", nil), http.StatusUnprocessableEntity,
		"invalid_status_transition")
}
