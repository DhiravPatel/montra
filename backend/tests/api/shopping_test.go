package api_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// Shopping Lists (docs/WAVE4_FEATURES.md §4, ADR-072): estimates from the
// Price Book by its own unit rules, exact totals, sharing with friends and
// a group with access that ends at once, ticks that never lose each other,
// a purchase recorded once, price points at the prices entered, caps,
// notifications, privacy (404) and the data lifecycle.

func shToday(t *testing.T) time.Time {
	t.Helper()
	n := time.Now().In(ttIST(t))
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// shDo performs a request, waiting out the rate limiter (Retry-After).
func shDo(t *testing.T, c *apitest.Client, method, path string, body any, headers ...string) *apitest.Response {
	t.Helper()
	for i := 0; ; i++ {
		r := c.Do(t, method, path, body, headers...)
		if r.Status != http.StatusTooManyRequests || i > 50 {
			return r
		}
		secs, _ := strconv.Atoi(r.Headers.Get("Retry-After"))
		if secs < 1 {
			secs = 1
		}
		time.Sleep(time.Duration(secs) * time.Second)
	}
}

func shCreate(t *testing.T, u lbUser, body map[string]any) map[string]any {
	t.Helper()
	return shDo(t, u.c, http.MethodPost, "/shopping/lists", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func shID(d map[string]any) string { return ttMap(d["list"])["id"].(string) }

func shVersion(d map[string]any) float64 { return ttMap(d["list"])["version"].(float64) }

func shGet(t *testing.T, u lbUser, id string) map[string]any {
	t.Helper()
	return shDo(t, u.c, http.MethodGet, "/shopping/lists/"+id, nil).Expect(t, http.StatusOK).Data()
}

func shAdd(t *testing.T, u lbUser, id string, body map[string]any) map[string]any {
	t.Helper()
	return shDo(t, u.c, http.MethodPost, "/shopping/lists/"+id+"/items", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

// shItem finds an item by name.
func shItem(t *testing.T, d map[string]any, name string) map[string]any {
	t.Helper()
	for _, x := range d["items"].([]any) {
		if m := ttMap(x); m["name"] == name {
			return m
		}
	}
	t.Fatalf("no item %q in %v", name, d["items"])
	return nil
}

func shTick(t *testing.T, u lbUser, listID, itemID string, ticked bool) *apitest.Response {
	t.Helper()
	return shDo(t, u.c, http.MethodPost, "/shopping/lists/"+listID+"/items/"+itemID+"/tick", map[string]any{"ticked": ticked})
}

func shEstimate(x map[string]any) string {
	e := ttMap(x["estimate"])
	if e == nil {
		return ""
	}
	return money(e, "amount")
}

func shReason(x map[string]any) string {
	r, _ := x["no_estimate_reason"].(string)
	return r
}

// shNotFound asserts 404 NOT_FOUND: the list must not be disclosed.
func shNotFound(t *testing.T, r *apitest.Response, what string) {
	t.Helper()
	if r.Status != http.StatusNotFound || r.ErrorCode() != "NOT_FOUND" {
		t.Fatalf("%s: expected 404 NOT_FOUND, got %d %s", what, r.Status, r.Raw)
	}
}

// shAllNotFound checks every route of a list for someone who cannot open it.
func shAllNotFound(t *testing.T, u lbUser, listID, itemID string, who string) {
	t.Helper()
	base := "/shopping/lists/" + listID
	v := map[string]any{"version": 1}
	for _, r := range []struct {
		method, path string
		body         any
		idem         bool
	}{
		{http.MethodGet, base, nil, false},
		{http.MethodPatch, base, map[string]any{"version": 1, "name": "Mine now"}, false},
		{http.MethodDelete, base, nil, false},
		{http.MethodPost, base + "/start", v, false},
		{http.MethodPost, base + "/reopen", v, false},
		{http.MethodPost, base + "/archive", v, false},
		{http.MethodPost, base + "/restore", v, false},
		{http.MethodPost, base + "/finish", map[string]any{}, false},
		{http.MethodPost, base + "/items", map[string]any{"name": "Sneaked in"}, true},
		{http.MethodPatch, base + "/items/" + itemID, map[string]any{"version": 1, "name": "Changed"}, false},
		{http.MethodDelete, base + "/items/" + itemID + "?version=1", nil, false},
		{http.MethodPost, base + "/items/" + itemID + "/tick", map[string]any{"ticked": true}, false},
		{http.MethodPut, base + "/members/" + u.id, nil, false},
		{http.MethodDelete, base + "/members/" + u.id, nil, false},
		{http.MethodDelete, base + "/group", nil, false},
	} {
		var h []string
		if r.idem {
			h = []string{"Idempotency-Key", key()}
		}
		shNotFound(t, shDo(t, u.c, r.method, r.path, r.body, h...), who+" "+r.method+" "+r.path)
	}
	// Copying it is refused without saying it exists.
	if r := shDo(t, u.c, http.MethodPost, "/shopping/lists", map[string]any{"from_list_id": listID}, "Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity ||
		r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("%s copy: %d %s", who, r.Status, r.Raw)
	}
	for _, x := range shDo(t, u.c, http.MethodGet, "/shopping/lists?status=all", nil).Expect(t, http.StatusOK).List() {
		if ttMap(x)["id"] == listID {
			t.Fatalf("%s sees the list in the overview", who)
		}
	}
}

// Estimates follow the rule (the product's last price paid, per unit ×
// quantity by the Price Book's unit and pack rules, dated), a typed
// estimate overrides it, currencies never mix, totals are exact and say
// how many items have no estimate, and a newer price shows at once. A list
// never changes a balance (R1).
func TestShoppingEstimatesAndTotals(t *testing.T) {
	s := apitest.New(t, nil)
	o := lbNew(t, s, "shopest")
	today := shToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	acct := createAccount(t, o.c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	txBefore := workerCount(t, s, `select count(*) from transactions where user_id = $1`, o.id)

	milk := pbProduct(t, o.c, map[string]any{"name": "Milk", "unit": "L", "default_pack_size": "1"})["id"].(string)
	rice := pbProduct(t, o.c, map[string]any{"name": "Rice", "unit": "kg", "default_pack_size": "5"})["id"].(string)
	dal := pbProduct(t, o.c, map[string]any{"name": "Dal", "unit": "kg", "default_pack_size": "1"})["id"].(string)
	coffee := pbProduct(t, o.c, map[string]any{"name": "Coffee", "unit": "g", "default_pack_size": "200"})["id"].(string)
	soap := pbProduct(t, o.c, map[string]any{"name": "Soap", "unit": "piece", "default_pack_size": "1"})["id"].(string)
	pbPrice(t, o.c, milk, map[string]any{"paid": "60", "observed_on": d(-30)})
	pbPrice(t, o.c, milk, map[string]any{"paid": "66", "observed_on": d(-10)})
	// A price check (seen, not bought) is never the last price paid.
	pbPrice(t, o.c, milk, map[string]any{"kind": "seen", "paid": "10", "observed_on": d(-1)})
	pbPrice(t, o.c, rice, map[string]any{"paid": "400", "observed_on": d(-5)})                    // one 5 kg pack: ₹80 per kg
	pbPrice(t, o.c, dal, map[string]any{"paid": "100", "pack_size": "3", "observed_on": d(-3)})   // ₹33.333… per kg
	pbPrice(t, o.c, coffee, map[string]any{"paid": "5", "currency": "USD", "observed_on": d(-2)}) // only in another currency

	l := shCreate(t, o, map[string]any{"name": "Weekly shop", "store": "Fresh Mart", "planned_on": d(2)})
	id := shID(l)
	if lm := ttMap(l["list"]); lm["currency"] != "INR" || lm["status"] != "open" || lm["role"] != "owner" || lm["shared"] != false ||
		l["max_items"] != 200.0 || ttMap(lm["owner"])["kind"] != "you" {
		t.Fatalf("new list = %v", l)
	}
	shAdd(t, o, id, map[string]any{"name": "Milk", "quantity": "2", "unit": "L", "product_id": milk})
	shAdd(t, o, id, map[string]any{"name": "Milk small", "quantity": "500", "unit": "ml", "product_id": milk})
	shAdd(t, o, id, map[string]any{"name": "Rice bag", "quantity": "1", "unit": "pack", "product_id": rice})
	shAdd(t, o, id, map[string]any{"name": "Rice loose", "quantity": "0.75", "product_id": rice})
	shAdd(t, o, id, map[string]any{"name": "Dal", "quantity": "2", "unit": "kg", "product_id": dal})
	shAdd(t, o, id, map[string]any{"name": "Milk by weight", "quantity": "1", "unit": "kg", "product_id": milk})
	shAdd(t, o, id, map[string]any{"name": "Coffee", "quantity": "200", "unit": "g", "product_id": coffee})
	shAdd(t, o, id, map[string]any{"name": "Soap", "quantity": "3", "product_id": soap})
	shAdd(t, o, id, map[string]any{"name": "Bread", "estimate": "45.50"})
	got := shAdd(t, o, id, map[string]any{"name": "Flowers", "note": "if they look fresh"})

	want := map[string]string{"Milk": "132.00", "Milk small": "33.00", "Rice bag": "400.00", "Rice loose": "60.00", "Dal": "66.67", "Bread": "45.50"}
	for name, amount := range want {
		if e := shEstimate(shItem(t, got, name)); e != amount {
			t.Errorf("%s estimate = %q, want %s", name, e, amount)
		}
	}
	for name, reason := range map[string]string{"Milk by weight": "unit_mismatch", "Coffee": "other_currency", "Soap": "no_price", "Flowers": "not_linked"} {
		if x := shItem(t, got, name); x["estimate"] != nil || shReason(x) != reason {
			t.Errorf("%s: estimate %v reason %q, want none and %s", name, x["estimate"], shReason(x), reason)
		}
	}
	// The label, the date and the figures used are returned with it.
	e := ttMap(shItem(t, got, "Milk")["estimate"])
	if e["source"] != "last_price" || e["label_code"] != "estimate_last_price" || e["price_date"] != d(-10) || money(e, "per_unit") != "66.00" ||
		e["units"] != "2" || e["unit"] != "L" || e["exact_decimal"] != "132.000000" {
		t.Fatalf("milk estimate = %v", e)
	}
	e = ttMap(shItem(t, got, "Dal")["estimate"])
	if e["per_unit_decimal"] != "33.333333" || e["exact_decimal"] != "66.666667" || money(e, "per_unit") != "33.33" || e["units"] != "2" {
		t.Fatalf("dal estimate (rounding shown) = %v", e)
	}
	if e = ttMap(shItem(t, got, "Milk small")["estimate"]); e["units"] != "0.5" || e["unit"] != "L" {
		t.Fatalf("ml → L conversion = %v", e)
	}
	if e = ttMap(shItem(t, got, "Rice bag")["estimate"]); e["units"] != "5" || money(e, "per_unit") != "80.00" {
		t.Fatalf("a pack is the size last bought = %v", e)
	}
	if e = ttMap(shItem(t, got, "Bread")["estimate"]); e["source"] != "typed" || e["label_code"] != "estimate_typed" || e["price_date"] != nil {
		t.Fatalf("typed estimate = %v", e)
	}
	if p := ttMap(shItem(t, got, "Milk")["product"]); p["mine"] != true || p["id"] != milk || p["name"] != "Milk" || p["unit"] != "L" {
		t.Fatalf("own product link = %v", p)
	}
	// Totals are exact integer sums and say how many items they leave out.
	tot := ttMap(ttMap(got["list"])["totals"])
	if money(tot, "estimated") != "737.17" || tot["item_count"] != 10.0 || tot["items_without_estimate"] != 4.0 || tot["ticked_count"] != 0.0 ||
		money(tot, "ticked") != "0.00" || money(tot, "remaining") != "737.17" || tot["remaining_without_estimate"] != 4.0 {
		t.Fatalf("totals = %v", tot)
	}

	// A typed estimate overrides the last price; clearing it brings it back.
	mi := shItem(t, got, "Milk")
	got = shDo(t, o.c, http.MethodPatch, "/shopping/lists/"+id+"/items/"+mi["id"].(string),
		map[string]any{"version": mi["version"], "estimate": "150"}).Expect(t, http.StatusOK).Data()
	mi = shItem(t, got, "Milk")
	if shEstimate(mi) != "150.00" || ttMap(mi["estimate"])["source"] != "typed" || money(ttMap(mi["last_price"]), "amount") != "132.00" ||
		ttMap(mi["last_price"])["price_date"] != d(-10) || money(ttMap(ttMap(got["list"])["totals"]), "estimated") != "755.17" {
		t.Fatalf("typed override = %v", mi)
	}
	got = shDo(t, o.c, http.MethodPatch, "/shopping/lists/"+id+"/items/"+mi["id"].(string),
		map[string]any{"version": mi["version"], "clear": []string{"estimate"}}).Expect(t, http.StatusOK).Data()
	if mi = shItem(t, got, "Milk"); shEstimate(mi) != "132.00" || ttMap(mi["estimate"])["source"] != "last_price" {
		t.Fatalf("after clearing the typed estimate = %v", mi)
	}
	// The estimate follows the quantity and the unit.
	got = shDo(t, o.c, http.MethodPatch, "/shopping/lists/"+id+"/items/"+mi["id"].(string),
		map[string]any{"version": mi["version"], "quantity": "3"}).Expect(t, http.StatusOK).Data()
	if mi = shItem(t, got, "Milk"); shEstimate(mi) != "198.00" || mi["quantity"] != "3" {
		t.Fatalf("after a quantity change = %v", mi)
	}
	bw := shItem(t, got, "Milk by weight")
	got = shDo(t, o.c, http.MethodPatch, "/shopping/lists/"+id+"/items/"+bw["id"].(string),
		map[string]any{"version": bw["version"], "unit": "L"}).Expect(t, http.StatusOK).Data()
	if bw = shItem(t, got, "Milk by weight"); shEstimate(bw) != "66.00" || bw["no_estimate_reason"] != nil {
		t.Fatalf("after fixing the unit = %v", bw)
	}

	// A newer price paid updates the estimate, with its date, on the next read.
	pbPrice(t, o.c, milk, map[string]any{"paid": "70", "observed_on": d(0)})
	pbPrice(t, o.c, soap, map[string]any{"paid": "90", "quantity": "3", "observed_on": d(0)}) // ₹30 a piece
	got = shGet(t, o, id)
	if mi = shItem(t, got, "Milk"); shEstimate(mi) != "210.00" || ttMap(mi["estimate"])["price_date"] != d(0) {
		t.Fatalf("after a newer price = %v", mi)
	}
	if x := shItem(t, got, "Soap"); shEstimate(x) != "90.00" || x["no_estimate_reason"] != nil {
		t.Fatalf("soap after its first price = %v", x)
	}
	// 210 + 35 + 400 + 60 + 66.67 + 70 + 90 + 45.50, with Coffee and Flowers left out.
	tot = ttMap(ttMap(got["list"])["totals"])
	if money(tot, "estimated") != "977.17" || tot["items_without_estimate"] != 2.0 {
		t.Fatalf("totals after newer prices = %v", tot)
	}
	// The overview shows the same totals.
	var seen bool
	for _, x := range shDo(t, o.c, http.MethodGet, "/shopping/lists", nil).Expect(t, http.StatusOK).List() {
		if m := ttMap(x); m["id"] == id {
			seen = true
			if tt := ttMap(m["totals"]); money(tt, "estimated") != "977.17" || tt["item_count"] != 10.0 {
				t.Fatalf("overview totals = %v", tt)
			}
		}
	}
	if !seen {
		t.Fatal("the list is missing from the overview")
	}

	// Validation: someone else's or an unknown product, a bad quantity, a
	// secret in a note, an archived product.
	other := lbNew(t, s, "shopother")
	theirs := pbProduct(t, other.c, map[string]any{"name": "Tea", "unit": "g", "default_pack_size": "250"})["id"].(string)
	for _, body := range []map[string]any{
		{"name": "Tea", "product_id": theirs},
		{"name": "Zero", "quantity": "0"},
		{"name": "Card", "note": "card 4111 1111 1111 1111"},
		{"name": "Free", "estimate": "0"},
	} {
		if r := shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/items", body, "Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("%v: %d %s", body, r.Status, r.Raw)
		}
	}
	// Suggestions: matching Price Book products and items from earlier lists.
	sg := shDo(t, o.c, http.MethodGet, "/shopping/suggestions?q=mil", nil).Expect(t, http.StatusOK).Data()
	if ps := sg["products"].([]any); len(ps) != 1 || ttMap(ps[0])["id"] != milk || ttMap(ps[0])["unit"] != "L" {
		t.Fatalf("product suggestions = %v", sg["products"])
	}
	if its := sg["items"].([]any); len(its) != 3 || gfFind(its, "name", "Milk")["product_id"] != milk || gfFind(its, "name", "Milk")["quantity"] != "3" {
		t.Fatalf("item suggestions = %v", sg["items"])
	}
	if sg2 := shDo(t, other.c, http.MethodGet, "/shopping/suggestions?q=mil", nil).Expect(t, http.StatusOK).Data(); len(sg2["products"].([]any)) != 0 ||
		len(sg2["items"].([]any)) != 0 {
		t.Fatalf("someone else's suggestions = %v", sg2)
	}

	// R1: nothing here changed a balance or recorded a transaction.
	if b := balance(t, o.c, acct); b != "5000.00" {
		t.Fatalf("balance = %s", b)
	}
	if n := workerCount(t, s, `select count(*) from transactions where user_id = $1`, o.id); n != txBefore {
		t.Fatalf("%d transactions were recorded by a list", n-txBefore)
	}
}

func shGroup(t *testing.T, owner lbUser, others ...lbUser) string {
	t.Helper()
	gid := owner.c.Do(t, http.MethodPost, "/groups", map[string]any{"name": "Flat 4B", "group_type": "household", "base_currency": "INR"}).
		Expect(t, http.StatusCreated).Data()["id"].(string)
	for _, o := range others {
		inv := owner.c.Do(t, http.MethodPost, "/groups/"+gid+"/invitations", map[string]any{"kind": "link"}).Expect(t, http.StatusCreated).Data()
		o.c.Do(t, http.MethodPost, "/group-invitations/accept", map[string]any{"token": inv["token"]}).Expect(t, http.StatusOK)
	}
	return gid
}

// Sharing: the owner, friends added one by one and the group's current
// members open a list; everyone else gets 404 on every route. Someone who
// is removed, leaves, is unfriended, is blocked or leaves the group loses
// access in that moment, and their past ticks keep the name label (R3).
func TestShoppingSharingAndAccess(t *testing.T) {
	s := apitest.New(t, nil)
	o := lbNew(t, s, "shopowner")
	f := lbNew(t, s, "shopfriend")
	f2 := lbNew(t, s, "shopblocked")
	f3 := lbNew(t, s, "shopleaver")
	g := lbNew(t, s, "shopgroup")
	x := lbNew(t, s, "shopstranger")
	lbFriends(t, o, f)
	lbFriends(t, o, f2)
	lbFriends(t, o, f3)

	l := shCreate(t, o, map[string]any{"name": "Party"})
	id := shID(l)
	l = shAdd(t, o, id, map[string]any{"name": "Chips"})
	shAdd(t, o, id, map[string]any{"name": "Juice"})
	shAdd(t, o, id, map[string]any{"name": "Cake"})
	l = shAdd(t, o, id, map[string]any{"name": "Candles"})
	chips, juice, cake, candles := shItem(t, l, "Chips")["id"].(string), shItem(t, l, "Juice")["id"].(string), shItem(t, l, "Cake")["id"].(string),
		shItem(t, l, "Candles")["id"].(string)

	// Nobody but the owner can open it yet: 404 everywhere, friends included.
	shAllNotFound(t, x, id, chips, "stranger")
	shAllNotFound(t, f, id, chips, "friend before sharing")

	// Only friends can be added.
	ttExpectCode(t, shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+x.id, nil), http.StatusUnprocessableEntity, "member_must_be_friend")
	ttExpectCode(t, shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+o.id, nil), http.StatusUnprocessableEntity, "member_must_be_friend")
	for _, m := range []lbUser{f, f2, f3} {
		shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+m.id, nil).Expect(t, http.StatusOK)
	}
	// Adding again changes nothing.
	l = shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK).Data()
	if ps := l["people"].([]any); len(ps) != 4 || ttMap(ps[0])["role"] != "owner" || ttMap(ps[0])["is_you"] != true ||
		gfFind(ps, "user_id", f.id)["role"] != "friend" || gfFind(ps, "user_id", f.id)["name"] != f.name || ttMap(l["list"])["shared"] != true {
		t.Fatalf("people = %v", l["people"])
	}

	// A member opens it, sees who is on it, adds and ticks; the owner's
	// settings stay the owner's.
	fl := shGet(t, f, id)
	if lm := ttMap(fl["list"]); lm["role"] != "member" || ttMap(lm["owner"])["name"] != o.name || ttMap(lm["owner"])["kind"] != "member" ||
		len(fl["people"].([]any)) != 4 || gfFind(fl["people"].([]any), "user_id", f2.id)["name"] != f2.name {
		t.Fatalf("member view = %v", fl)
	}
	can := ttMap(fl["can"])
	if can["edit_items"] != true || can["edit_list"] != false || can["manage_members"] != false || can["leave"] != true || can["finish"] != true {
		t.Fatalf("member permissions = %v", can)
	}
	shAdd(t, f, id, map[string]any{"name": "Balloons"})
	tick := shTick(t, f, id, chips, true).Expect(t, http.StatusOK).Data()
	if ti := ttMap(tick["item"]); ti["ticked"] != true || ttMap(ti["ticked_by"])["kind"] != "you" || tick["list_status"] != "shopping" ||
		ttMap(tick["totals"])["ticked_count"] != 1.0 {
		t.Fatalf("member tick = %v", tick)
	}
	shTick(t, f2, id, juice, true).Expect(t, http.StatusOK)
	shTick(t, f3, id, cake, true).Expect(t, http.StatusOK)
	lv := shVersion(shGet(t, f, id))
	for _, r := range []*apitest.Response{
		shDo(t, f.c, http.MethodPatch, "/shopping/lists/"+id, map[string]any{"version": lv, "name": "Hijacked"}),
		shDo(t, f.c, http.MethodPost, "/shopping/lists/"+id+"/archive", map[string]any{"version": lv}),
		shDo(t, f.c, http.MethodDelete, "/shopping/lists/"+id, nil),
		shDo(t, f.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+x.id, nil),
		shDo(t, f.c, http.MethodDelete, "/shopping/lists/"+id+"/members/"+f2.id, nil),
		shDo(t, f.c, http.MethodDelete, "/shopping/lists/"+id+"/group", nil),
	} {
		ttExpectCode(t, r, http.StatusUnprocessableEntity, "list_owner_only")
	}
	ttExpectCode(t, shDo(t, o.c, http.MethodDelete, "/shopping/lists/"+id+"/members/"+o.id, nil), http.StatusUnprocessableEntity, "owner_cannot_leave")
	if tb := ttMap(shItem(t, shGet(t, o, id), "Chips")["ticked_by"]); tb["kind"] != "member" || tb["name"] != f.name || tb["user_id"] != f.id {
		t.Fatalf("the owner sees who ticked = %v", tb)
	}
	// The list is in the member's overview and their "shared with me".
	if ov := gfFind(shDo(t, f.c, http.MethodGet, "/shopping/lists", nil).Expect(t, http.StatusOK).List(), "id", id); ov == nil || ov["role"] != "member" ||
		ov["people_count"] != 4.0 {
		t.Fatalf("member overview = %v", ov)
	}

	// Removed by the owner: access ends in that request.
	shDo(t, o.c, http.MethodDelete, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK)
	shAllNotFound(t, f, id, chips, "removed member")
	// Their tick keeps the name label.
	if tb := ttMap(shItem(t, shGet(t, o, id), "Chips")["ticked_by"]); tb["kind"] != "former_member" || tb["name"] != f.name {
		t.Fatalf("a removed member's tick = %v", tb)
	}
	// Blocked: gone at once, and unblocking does not bring the share back.
	f2.c.Do(t, http.MethodPost, "/users/"+o.id+"/block", nil).Expect(t, http.StatusOK)
	shAllNotFound(t, f2, id, chips, "member who blocked the owner")
	if tb := ttMap(shItem(t, shGet(t, o, id), "Juice")["ticked_by"]); tb["kind"] != "former_member" || tb["name"] != f2.name {
		t.Fatalf("a blocked member's tick = %v", tb)
	}
	f2.c.Do(t, http.MethodDelete, "/users/"+o.id+"/block", nil).Expect(t, http.StatusOK)
	shNotFound(t, shDo(t, f2.c, http.MethodGet, "/shopping/lists/"+id, nil), "after unblocking")
	// A member leaves by themselves.
	shDo(t, f3.c, http.MethodDelete, "/shopping/lists/"+id+"/members/"+f3.id, nil).Expect(t, http.StatusOK)
	shAllNotFound(t, f3, id, chips, "member who left")
	// Unfriended: gone at once, and becoming friends again does not bring it back.
	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK)
	shGet(t, f, id)
	f.c.Do(t, http.MethodDelete, "/connections/"+o.id, nil).Expect(t, http.StatusOK)
	shAllNotFound(t, f, id, chips, "unfriended member")
	lbFriends(t, o, f)
	shNotFound(t, shDo(t, f.c, http.MethodGet, "/shopping/lists/"+id, nil), "after becoming friends again")
	if ps := shGet(t, o, id)["people"].([]any); len(ps) != 1 {
		t.Fatalf("people after everyone left = %v", ps)
	}

	// A group: its current members have access for as long as they are members.
	gid := shGroup(t, o, g)
	elsewhere := shGroup(t, x)
	if r := shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/group", map[string]any{"group_id": elsewhere}); r.Status != http.StatusUnprocessableEntity ||
		r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("sharing with a group the owner is not in: %d %s", r.Status, r.Raw)
	}
	l = shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/group", map[string]any{"group_id": gid}).Expect(t, http.StatusOK).Data()
	if gr := ttMap(ttMap(l["list"])["group"]); gr["id"] != gid || gr["name"] != "Flat 4B" || gfFind(l["people"].([]any), "user_id", g.id)["role"] != "group" {
		t.Fatalf("group share = %v", l)
	}
	gl := shGet(t, g, id)
	if ttMap(gl["list"])["role"] != "member" || ttMap(gl["can"])["leave"] != false {
		t.Fatalf("group member view = %v", gl)
	}
	shTick(t, g, id, candles, true).Expect(t, http.StatusOK)
	shAllNotFound(t, x, id, chips, "stranger to a group list")
	// Leaving the group ends the access at once.
	g.c.Do(t, http.MethodDelete, "/groups/"+gid+"/members/"+g.id, nil).Expect(t, http.StatusOK)
	shAllNotFound(t, g, id, chips, "member who left the group")
	if tb := ttMap(shItem(t, shGet(t, o, id), "Candles")["ticked_by"]); tb["kind"] != "former_member" || tb["name"] != g.name {
		t.Fatalf("a former group member's tick = %v", tb)
	}
	l = shDo(t, o.c, http.MethodDelete, "/shopping/lists/"+id+"/group", nil).Expect(t, http.StatusOK).Data()
	if ttMap(l["list"])["group"] != nil || ttMap(l["list"])["shared"] != false {
		t.Fatalf("after unsharing = %v", l["list"])
	}
}

// A linked item's product stays its owner's: the others on the list see
// the estimate, never the product; its link goes when the linker loses
// access, and the last price stays as a plain estimate.
func TestShoppingLinkedProductsStayPrivate(t *testing.T) {
	s := apitest.New(t, nil)
	o := lbNew(t, s, "shoplinko")
	f := lbNew(t, s, "shoplinkf")
	lbFriends(t, o, f)
	today := shToday(t).Format(day)
	ghee := pbProduct(t, f.c, map[string]any{"name": "Ghee (my brand)", "unit": "kg", "default_pack_size": "1"})["id"].(string)
	pbPrice(t, f.c, ghee, map[string]any{"paid": "600", "observed_on": today})

	id := shID(shCreate(t, o, map[string]any{"name": "Festival"}))
	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK)
	fl := shAdd(t, f, id, map[string]any{"name": "Ghee", "quantity": "500", "unit": "g", "product_id": ghee})
	if x := shItem(t, fl, "Ghee"); shEstimate(x) != "300.00" || ttMap(x["product"])["name"] != "Ghee (my brand)" {
		t.Fatalf("linker's view = %v", x)
	}
	// The owner sees the estimate with its label and date, not the product.
	ol := shGet(t, o, id)
	x := shItem(t, ol, "Ghee")
	if p := ttMap(x["product"]); shEstimate(x) != "300.00" || p["mine"] != false || p["id"] != nil || p["name"] != nil ||
		ttMap(x["estimate"])["label_code"] != "estimate_last_price" || ttMap(x["estimate"])["price_date"] != today {
		t.Fatalf("the owner's view of a member's link = %v", x)
	}
	if strings.Contains(string(shDo(t, o.c, http.MethodGet, "/shopping/lists/"+id, nil).Raw), "my brand") || strings.Contains(string(shDo(t, o.c, http.MethodGet, "/shopping/lists/"+id, nil).Raw), ghee) {
		t.Fatal("the product's name or ID leaked to another member")
	}
	shNotFound(t, shDo(t, o.c, http.MethodGet, "/price-book/products/"+ghee, nil), "another person's product")
	// The owner cannot link the member's product, but can change the
	// quantity: the estimate follows from the stored per-unit price.
	if r := shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/items", map[string]any{"name": "More ghee", "product_id": ghee}, "Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("linking someone else's product: %d %s", r.Status, r.Raw)
	}
	ol = shDo(t, o.c, http.MethodPatch, "/shopping/lists/"+id+"/items/"+x["id"].(string), map[string]any{"version": x["version"], "quantity": "1", "unit": "kg"}).
		Expect(t, http.StatusOK).Data()
	if x = shItem(t, ol, "Ghee"); shEstimate(x) != "600.00" {
		t.Fatalf("after the owner changed the quantity = %v", x)
	}
	// The member leaves: the link goes, the last price stays as an estimate.
	shDo(t, f.c, http.MethodDelete, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK)
	ol = shGet(t, o, id)
	if x = shItem(t, ol, "Ghee"); x["product"] != nil || shEstimate(x) != "600.00" || ttMap(x["estimate"])["source"] != "typed" ||
		ttMap(x["added_by"])["kind"] != "former_member" || ttMap(x["added_by"])["name"] != f.name {
		t.Fatalf("after the linker left = %v", x)
	}
}

// Two people ticking at once lose no tick: different items are separate
// rows, the same item converges on ticked with one name, ticks are
// idempotent and never change an item's version, and a stale edit is
// refused so the later editor reloads and re-applies.
func TestShoppingConcurrentTicksAndVersions(t *testing.T) {
	s := apitest.New(t, nil)
	o := lbNew(t, s, "shopracea")
	f := lbNew(t, s, "shopraceb")
	lbFriends(t, o, f)
	id := shID(shCreate(t, o, map[string]any{"name": "Big shop"}))
	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK)
	const n = 16
	var l map[string]any
	for i := 0; i < n; i++ {
		l = shAdd(t, o, id, map[string]any{"name": "Item " + strconv.Itoa(i), "estimate": "10"})
	}
	l = shAdd(t, o, id, map[string]any{"name": "Shared item", "estimate": "5"})
	shared := shItem(t, l, "Shared item")["id"].(string)
	ids := make([]string, n)
	for i := 0; i < n; i++ {
		ids[i] = shItem(t, l, "Item "+strconv.Itoa(i))["id"].(string)
	}

	// The owner ticks the even items while the friend ticks the odd ones,
	// and both tick the shared item, all at the same time.
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed []string
	start := make(chan struct{})
	run := func(u lbUser, item string) {
		defer wg.Done()
		<-start
		if r := shTick(t, u, id, item, true); r.Status != http.StatusOK {
			mu.Lock()
			failed = append(failed, u.name+" "+item+": "+strconv.Itoa(r.Status)+" "+string(r.Raw))
			mu.Unlock()
		}
	}
	for i, item := range ids {
		wg.Add(1)
		if i%2 == 0 {
			go run(o, item)
		} else {
			go run(f, item)
		}
	}
	wg.Add(2)
	go run(o, shared)
	go run(f, shared)
	close(start)
	wg.Wait()
	if len(failed) > 0 {
		t.Fatalf("ticks failed: %v", failed)
	}
	l = shGet(t, o, id)
	tot := ttMap(ttMap(l["list"])["totals"])
	if tot["ticked_count"] != float64(n+1) || money(tot, "ticked") != "165.00" || money(tot, "remaining") != "0.00" || ttMap(l["list"])["status"] != "shopping" {
		t.Fatalf("after concurrent ticks: %v (status %v)", tot, ttMap(l["list"])["status"])
	}
	for i := 0; i < n; i++ {
		x := shItem(t, l, "Item "+strconv.Itoa(i))
		who := o.id
		if i%2 == 1 {
			who = f.id
		}
		if x["ticked"] != true || ttMap(x["ticked_by"])["user_id"] != who || x["version"] != 1.0 {
			t.Fatalf("item %d = %v", i, x)
		}
	}
	// The shared item is ticked once, by one of the two.
	sx := shItem(t, l, "Shared item")
	by := ttMap(sx["ticked_by"])["user_id"]
	if sx["ticked"] != true || (by != o.id && by != f.id) {
		t.Fatalf("shared item = %v", sx)
	}
	// Ticking again is a no-op: the first tick keeps its name and time.
	again := shTick(t, f, id, shared, true).Expect(t, http.StatusOK).Data()
	if ai := ttMap(again["item"]); ttMap(ai["ticked_by"])["user_id"] != by || ai["ticked_at"] != sx["ticked_at"] || ai["version"] != 1.0 {
		t.Fatalf("a repeated tick changed the item: %v", ai)
	}
	// Untick and tick again, by the other person.
	un := shTick(t, o, id, shared, false).Expect(t, http.StatusOK).Data()
	if ui := ttMap(un["item"]); ui["ticked"] != false || ui["ticked_by"] != nil || ttMap(un["totals"])["ticked_count"] != float64(n) {
		t.Fatalf("untick = %v", un)
	}
	shTick(t, o, id, shared, false).Expect(t, http.StatusOK) // idempotent too
	shNotFound(t, shTick(t, o, id, id, true), "tick of an unknown item")

	// Versions: the same stale version from two editors: one wins, the
	// other reloads.
	x := shItem(t, l, "Item 0")
	path := "/shopping/lists/" + id + "/items/" + x["id"].(string)
	results := make([]*apitest.Response, 2)
	wg.Add(2)
	for i, u := range []lbUser{o, f} {
		go func(i int, u lbUser) {
			defer wg.Done()
			results[i] = shDo(t, u.c, http.MethodPatch, path, map[string]any{"version": x["version"], "note": "edit by " + u.name})
		}(i, u)
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, r := range results {
		switch {
		case r.Status == http.StatusOK:
			ok++
		case r.Status == http.StatusConflict && r.ErrorCode() == "VERSION_CONFLICT":
			conflict++
		default:
			t.Fatalf("concurrent edit: %d %s", r.Status, r.Raw)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("concurrent edits: %d saved, %d refused", ok, conflict)
	}
	// The later editor sees the newer state and re-applies. The tick
	// survived the edit.
	l = shGet(t, f, id)
	x = shItem(t, l, "Item 0")
	if x["version"] != 2.0 || x["ticked"] != true {
		t.Fatalf("after the winning edit = %v", x)
	}
	l = shDo(t, f.c, http.MethodPatch, path, map[string]any{"version": x["version"], "name": "Item zero"}).Expect(t, http.StatusOK).Data()
	if shItem(t, l, "Item zero")["version"] != 3.0 {
		t.Fatalf("re-applied edit = %v", shItem(t, l, "Item zero"))
	}
	if r := shDo(t, o.c, http.MethodDelete, path+"?version=1", nil); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale delete: %d %s", r.Status, r.Raw)
	}
	// The list's own version works the same way.
	lv := shVersion(l)
	shDo(t, o.c, http.MethodPatch, "/shopping/lists/"+id, map[string]any{"version": lv, "store": "Corner shop"}).Expect(t, http.StatusOK)
	if r := shDo(t, o.c, http.MethodPatch, "/shopping/lists/"+id, map[string]any{"version": lv, "name": "Stale"}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale list edit: %d %s", r.Status, r.Raw)
	}
	// An idempotent add replays instead of adding twice.
	k := key()
	body := map[string]any{"name": "Once only"}
	shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/items", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if r := shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/items", body, "Idempotency-Key", k).Expect(t, http.StatusCreated); r.Headers.Get("Idempotent-Replayed") != "true" {
		t.Fatal("the retried add was not a replay")
	}
	if c := ttMap(ttMap(shGet(t, o, id)["list"])["totals"])["item_count"]; c != float64(n+2) {
		t.Fatalf("items after a retried add = %v", c)
	}
}

// Recording the purchase: the expense is recorded once by the usual flow,
// finishing links it idempotently (a retry links nothing twice and adds no
// second price point), price points match the prices entered, one purchase
// finishes one list, and unticked items carry over to a new list.
func TestShoppingFinishRecordsThePurchaseOnce(t *testing.T) {
	s := apitest.New(t, nil)
	o := lbNew(t, s, "shopfinish")
	f := lbNew(t, s, "shopfinishf")
	lbFriends(t, o, f)
	today := shToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }
	acct := createAccount(t, o.c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "10000"})["id"].(string)
	usd := createAccount(t, o.c, map[string]any{"name": "Dollars", "account_type": "cash", "currency": "USD", "opening_balance": "100"})["id"].(string)
	milk := pbProduct(t, o.c, map[string]any{"name": "Milk", "unit": "L", "default_pack_size": "1"})["id"].(string)
	atta := pbProduct(t, o.c, map[string]any{"name": "Atta", "unit": "kg", "default_pack_size": "5"})["id"].(string)
	pbPrice(t, o.c, milk, map[string]any{"paid": "66", "observed_on": d(-7)})
	pbPrice(t, o.c, atta, map[string]any{"paid": "250", "observed_on": d(-7)})

	id := shID(shCreate(t, o, map[string]any{"name": "Saturday", "store": "Fresh Mart"}))
	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK)
	shAdd(t, o, id, map[string]any{"name": "Milk", "quantity": "2", "unit": "L", "product_id": milk})
	shAdd(t, o, id, map[string]any{"name": "Atta", "quantity": "1", "unit": "pack", "product_id": atta})
	shAdd(t, o, id, map[string]any{"name": "Bread", "estimate": "45"})
	l := shAdd(t, o, id, map[string]any{"name": "Eggs", "quantity": "12", "unit": "piece"})
	mi, ai, bi, ei := shItem(t, l, "Milk")["id"].(string), shItem(t, l, "Atta")["id"].(string), shItem(t, l, "Bread")["id"].(string), shItem(t, l, "Eggs")["id"].(string)
	shTick(t, o, id, mi, true).Expect(t, http.StatusOK)
	shTick(t, f, id, ai, true).Expect(t, http.StatusOK)
	shTick(t, o, id, bi, true).Expect(t, http.StatusOK)

	// Checks before anything is recorded.
	income := createTx(t, o.c, map[string]any{"type": "income", "account_id": acct, "amount": "10"})["id"].(string)
	foreign := createTx(t, o.c, map[string]any{"type": "expense", "account_id": usd, "amount": "5"})["id"].(string)
	theirs := createTx(t, f.c, map[string]any{"type": "expense", "amount": "440",
		"account_id": createAccount(t, f.c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "1000"})["id"]})["id"].(string)
	finish := func(u lbUser, list string, body map[string]any) *apitest.Response {
		return shDo(t, u.c, http.MethodPost, "/shopping/lists/"+list+"/finish", body)
	}
	ttExpectCode(t, finish(o, id, map[string]any{"transaction_id": income}), http.StatusUnprocessableEntity, "transaction_mismatch")
	ttExpectCode(t, finish(o, id, map[string]any{"transaction_id": foreign}), http.StatusUnprocessableEntity, "transaction_mismatch")
	if r := finish(o, id, map[string]any{"transaction_id": theirs}); r.Status != http.StatusUnprocessableEntity || r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("someone else's transaction: %d %s", r.Status, r.Raw)
	}
	ttExpectCode(t, finish(o, id, map[string]any{"group_expense_id": theirs}), http.StatusUnprocessableEntity, "list_not_group_shared")
	if r := finish(o, id, map[string]any{"prices": []any{map[string]any{"item_id": mi, "paid": "136"}}}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("prices without a purchase: %d %s", r.Status, r.Raw)
	}

	// The purchase is recorded with the usual add-expense endpoint, once,
	// then linked. The amount is the bill, not the estimate.
	txKey := key()
	txBody := map[string]any{"type": "expense", "account_id": acct, "amount": "441.50", "merchant_name": "Fresh Mart", "local_date": d(0)}
	tx := o.c.Do(t, http.MethodPost, "/transactions", txBody, "Idempotency-Key", txKey).Expect(t, http.StatusCreated).Data()["transaction"].(map[string]any)["id"].(string)
	// A price for an item that is not linked to the caller's own product is refused, and nothing is linked.
	bad := finish(o, id, map[string]any{"transaction_id": tx, "prices": []any{map[string]any{"item_id": bi, "paid": "40"}}})
	if bad.Status != http.StatusUnprocessableEntity || !strings.Contains(string(bad.Raw), "not_your_product") {
		t.Fatalf("price for an unlinked item: %d %s", bad.Status, bad.Raw)
	}
	if ttMap(shGet(t, o, id)["list"])["status"] != "shopping" {
		t.Fatal("a refused finish changed the list")
	}
	body := map[string]any{"transaction_id": tx, "prices": []any{map[string]any{"item_id": mi, "paid": "136"}, map[string]any{"item_id": ai, "paid": "262.50"}}}
	done := finish(o, id, body).Expect(t, http.StatusOK).Data()
	lm := ttMap(done["list"])
	pu := ttMap(lm["purchase"])
	if lm["status"] != "done" || lm["done_at"] == nil || pu["recorded"] != true || pu["transaction_id"] != tx || ttMap(pu["recorded_by"])["kind"] != "you" {
		t.Fatalf("done list = %v", lm)
	}
	if x := shItem(t, done, "Milk"); money(x, "paid") != "136.00" || x["price_point_id"] == nil {
		t.Fatalf("milk after finish = %v", x)
	}
	if c := ttMap(done["can"]); c["edit_items"] != false || c["finish"] != false || c["reopen"] != false || c["carry_over"] != true {
		t.Fatalf("permissions on a done list = %v", c)
	}
	// The price points match the entered prices, marked with their source.
	mp := pbGet(t, o.c, milk)
	pts := mp["points"].([]any)
	var point map[string]any
	for _, p := range pts {
		if ttMap(p)["source"] == "shopping_list" {
			point = ttMap(p)
		}
	}
	if len(pts) != 2 || point == nil || money(point, "paid") != "136.00" || point["observed_on"] != d(0) || point["kind"] != "bought" ||
		point["total_units"] != "2" || money(ttMap(point["per_unit"]), "rounded") != "68.00" || ttMap(point["store"])["name"] != "Fresh Mart" ||
		point["id"] != shItem(t, done, "Milk")["price_point_id"] {
		t.Fatalf("milk price point = %v (of %d)", point, len(pts))
	}
	pbCheckPerUnit(t, point)
	ap := pbGet(t, o.c, atta)["points"].([]any)
	point = nil
	for _, p := range ap {
		if ttMap(p)["source"] == "shopping_list" {
			point = ttMap(p)
		}
	}
	// One pack of the size last bought (5 kg) at ₹262.50: ₹52.50 per kg.
	if len(ap) != 2 || point == nil || money(point, "paid") != "262.50" || point["total_units"] != "5" || money(ttMap(point["per_unit"]), "rounded") != "52.50" {
		t.Fatalf("atta price point = %v", point)
	}

	// Retries: the same finish answers the same list and adds nothing; the
	// same add-expense key replays the same transaction.
	for i := 0; i < 2; i++ {
		again := finish(o, id, body).Expect(t, http.StatusOK).Data()
		if ttMap(ttMap(again["list"])["purchase"])["transaction_id"] != tx || shVersion(again) != shVersion(done) {
			t.Fatalf("retried finish = %v", again["list"])
		}
	}
	replayed := o.c.Do(t, http.MethodPost, "/transactions", txBody, "Idempotency-Key", txKey).Expect(t, http.StatusCreated)
	if replayed.Headers.Get("Idempotent-Replayed") != "true" || replayed.Data()["transaction"].(map[string]any)["id"] != tx {
		t.Fatalf("retried add-expense: %s", replayed.Raw)
	}
	if n := workerCount(t, s, `select count(*) from transactions where user_id = $1 and type = 'expense' and currency = 'INR'`, o.id); n != 1 {
		t.Fatalf("%d purchases recorded, want exactly 1", n)
	}
	if n := workerCount(t, s, `select count(*) from price_book_points where user_id = $1 and source = 'shopping_list'`, o.id); n != 2 {
		t.Fatalf("%d price points from the list, want 2", n)
	}
	if b := balance(t, o.c, acct); b != "9568.50" {
		t.Fatalf("balance after the one purchase = %s", b)
	}
	// Another purchase for a done list, and the same purchase for another list.
	tx2 := createTx(t, o.c, map[string]any{"type": "expense", "account_id": acct, "amount": "1"})["id"].(string)
	ttExpectCode(t, finish(o, id, map[string]any{"transaction_id": tx2}), http.StatusConflict, "purchase_already_recorded")
	ttExpectCode(t, finish(o, id, map[string]any{}), http.StatusConflict, "purchase_already_recorded")
	id2 := shID(shCreate(t, o, map[string]any{"name": "Another"}))
	ttExpectCode(t, finish(o, id2, map[string]any{"transaction_id": tx}), http.StatusConflict, "purchase_already_linked")
	if ttMap(shGet(t, o, id2)["list"])["status"] != "open" {
		t.Fatal("a refused link finished the other list")
	}
	// A done list is closed: no adds, edits or ticks; it cannot be reopened.
	ttExpectCode(t, shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/items", map[string]any{"name": "Late"}, "Idempotency-Key", key()), http.StatusConflict, "list_not_open")
	ttExpectCode(t, shTick(t, o, id, ei, true), http.StatusConflict, "list_not_open")
	ttExpectCode(t, shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/reopen", map[string]any{"version": shVersion(done)}), http.StatusConflict, "purchase_recorded")
	// The other member sees it done and who recorded it, never the transaction.
	fl := shGet(t, f, id)
	fp := ttMap(ttMap(fl["list"])["purchase"])
	if fp["recorded"] != true || fp["transaction_id"] != nil || ttMap(fp["recorded_by"])["name"] != o.name || shItem(t, fl, "Milk")["price_point_id"] != nil ||
		strings.Contains(string(shDo(t, f.c, http.MethodGet, "/shopping/lists/"+id, nil).Raw), tx) {
		t.Fatalf("member view of the purchase = %v", fp)
	}
	shNotFound(t, shDo(t, f.c, http.MethodGet, "/transactions/"+tx, nil), "the recorder's transaction")
	// The new price is the estimate of the next list.
	nxt := shAdd(t, o, id2, map[string]any{"name": "Milk", "quantity": "1", "unit": "L", "product_id": milk})
	if x := shItem(t, nxt, "Milk"); shEstimate(x) != "68.00" || ttMap(x["estimate"])["price_date"] != d(0) {
		t.Fatalf("next list's milk = %v", x)
	}

	// Unticked items carry over to a new list, once.
	carried := shCreate(t, o, map[string]any{"from_list_id": id, "from_mode": "carry_over"})
	if cl := ttMap(carried["list"]); cl["name"] != "Saturday" || cl["store"] != "Fresh Mart" || cl["source_list_id"] != id || cl["source_kind"] != "carry_over" ||
		cl["status"] != "open" || len(carried["items"].([]any)) != 1 || shItem(t, carried, "Eggs")["ticked"] != false || shItem(t, carried, "Eggs")["quantity"] != "12" {
		t.Fatalf("carried list = %v", carried)
	}
	if src := shGet(t, o, id); ttMap(src["list"])["carried_to_list_id"] != shID(carried) || ttMap(src["can"])["carry_over"] != false {
		t.Fatalf("source after carrying over = %v", src["list"])
	}
	ttExpectCode(t, shDo(t, o.c, http.MethodPost, "/shopping/lists", map[string]any{"from_list_id": id, "from_mode": "carry_over"}, "Idempotency-Key", key()),
		http.StatusConflict, "already_carried_over")
	ttExpectCode(t, shDo(t, o.c, http.MethodPost, "/shopping/lists", map[string]any{"from_list_id": id2, "from_mode": "carry_over"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "list_not_done")
	// Duplicate: every item, unticked, without prices paid; own links kept.
	dup := shCreate(t, o, map[string]any{"from_list_id": id, "name": "Next Saturday"})
	if len(dup["items"].([]any)) != 4 || shItem(t, dup, "Milk")["ticked"] != false || shItem(t, dup, "Milk")["paid"] != nil ||
		ttMap(shItem(t, dup, "Milk")["product"])["id"] != milk || shEstimate(shItem(t, dup, "Milk")) != "136.00" || ttMap(dup["list"])["shared"] != false {
		t.Fatalf("duplicate = %v", dup)
	}
	// The member duplicates it too: the owner's product links are not copied,
	// their last price stays as a plain estimate.
	fdup := shCreate(t, f, map[string]any{"from_list_id": id})
	if x := shItem(t, fdup, "Milk"); x["product"] != nil || shEstimate(x) != "132.00" || ttMap(x["estimate"])["source"] != "typed" || ttMap(fdup["list"])["role"] != "owner" {
		t.Fatalf("a member's duplicate = %v", x)
	}

	// Done without a purchase, and reopened.
	plain := finish(o, id2, map[string]any{}).Expect(t, http.StatusOK).Data()
	if p := ttMap(ttMap(plain["list"])["purchase"]); p["recorded"] != false || p["transaction_id"] != nil || ttMap(plain["can"])["reopen"] != true {
		t.Fatalf("done without a purchase = %v", plain["list"])
	}
	finish(o, id2, map[string]any{}).Expect(t, http.StatusOK)
	re := shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id2+"/reopen", map[string]any{"version": shVersion(plain)}).Expect(t, http.StatusOK).Data()
	if rl := ttMap(re["list"]); rl["status"] != "open" || rl["purchase"] != nil || rl["done_at"] != nil {
		t.Fatalf("reopened = %v", rl)
	}

	// A list shared with a group ends as a group expense.
	gid := shGroup(t, o, f)
	gl := shID(shCreate(t, o, map[string]any{"name": "Flat groceries"}))
	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+gl+"/group", map[string]any{"group_id": gid}).Expect(t, http.StatusOK)
	shAdd(t, f, gl, map[string]any{"name": "Detergent", "estimate": "300"})
	people := []any{map[string]any{"user_id": o.id}, map[string]any{"user_id": f.id}}
	ge := shDo(t, f.c, http.MethodPost, "/groups/"+gid+"/expenses", map[string]any{"description": "Flat groceries", "amount": "310", "split_method": "equal",
		"participants": people}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
	otherGroup := shGroup(t, o)
	foreignGE := shDo(t, o.c, http.MethodPost, "/groups/"+otherGroup+"/expenses", map[string]any{"description": "Elsewhere", "amount": "5", "split_method": "equal",
		"participants": []any{map[string]any{"user_id": o.id}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
	if r := finish(o, gl, map[string]any{"group_expense_id": foreignGE}); r.Status != http.StatusUnprocessableEntity || r.ErrorCode() != "VALIDATION_ERROR" {
		t.Fatalf("an expense of another group: %d %s", r.Status, r.Raw)
	}
	gd := finish(f, gl, map[string]any{"group_expense_id": ge}).Expect(t, http.StatusOK).Data()
	finish(f, gl, map[string]any{"group_expense_id": ge}).Expect(t, http.StatusOK)
	finish(o, gl, map[string]any{"group_expense_id": ge}).Expect(t, http.StatusOK) // the same purchase, from the other member
	if p := ttMap(ttMap(gd["list"])["purchase"]); p["group_expense_id"] != ge || p["group_id"] != gid || p["recorded"] != true {
		t.Fatalf("group purchase = %v", p)
	}
	if p := ttMap(ttMap(shGet(t, o, gl)["list"])["purchase"]); p["group_expense_id"] != ge || ttMap(p["recorded_by"])["name"] != f.name {
		t.Fatalf("the owner's view of the group purchase = %v", p)
	}
	if n := workerCount(t, s, `select count(*) from group_expenses where group_id = $1`, gid); n != 1 {
		t.Fatalf("%d group expenses, want exactly 1", n)
	}
}

// Fair-use caps (R2), the list's own lifecycle, usuals, the linked budget
// and /limits.
func TestShoppingCapsLifecycleAndBudget(t *testing.T) {
	s := apitest.New(t, nil)
	o := lbNew(t, s, "shopcaps")
	x := lbNew(t, s, "shopcapsx")
	acct := createAccount(t, o.c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)

	lim := shDo(t, o.c, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()
	if lim["max_open_shopping_lists"] != 50.0 || lim["max_shopping_list_items"] != 200.0 {
		t.Fatalf("limits = %v %v", lim["max_open_shopping_lists"], lim["max_shopping_list_items"])
	}

	// The linked budget: "left in <budget> this period", read from Budgets.
	b := shDo(t, o.c, http.MethodPost, "/budgets", map[string]any{"name": "Groceries", "budget_type": "total", "period": "monthly", "currency": "INR",
		"limit": "8000", "alert_forecast": false}).Expect(t, http.StatusCreated).Data()
	createTx(t, o.c, map[string]any{"type": "expense", "account_id": acct, "amount": "1500"})
	theirBudget := shDo(t, x.c, http.MethodPost, "/budgets", map[string]any{"name": "Theirs", "budget_type": "total", "period": "monthly", "currency": "INR",
		"limit": "100", "alert_forecast": false}).Expect(t, http.StatusCreated).Data()["id"]
	if r := shDo(t, o.c, http.MethodPost, "/shopping/lists", map[string]any{"name": "No", "budget_id": theirBudget}, "Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("someone else's budget: %d %s", r.Status, r.Raw)
	}
	l := shCreate(t, o, map[string]any{"name": "Monthly", "budget_id": b["id"], "is_usuals": true})
	id := shID(l)
	bl := ttMap(l["budget"])
	if bl == nil || bl["budget_id"] != b["id"] || bl["name"] != "Groceries" || money(bl, "remaining") != "6500.00" || bl["same_currency"] != true ||
		bl["period_start"] == nil || ttMap(l["list"])["budget_id"] != b["id"] {
		t.Fatalf("budget left = %v", l["budget"])
	}
	// Estimates never reach the budget: it is the same after adding items.
	l = shAdd(t, o, id, map[string]any{"name": "Rice", "estimate": "4000"})
	if money(ttMap(l["budget"]), "remaining") != "6500.00" {
		t.Fatalf("an estimate changed the budget: %v", l["budget"])
	}
	if got := shDo(t, o.c, http.MethodGet, "/budgets/"+b["id"].(string), nil).Expect(t, http.StatusOK).Data(); money(ttMap(got["progress"]), "spent") != "1500.00" {
		t.Fatalf("budget progress = %v", got["progress"])
	}
	l = shDo(t, o.c, http.MethodPatch, "/shopping/lists/"+id, map[string]any{"version": shVersion(l), "clear": []string{"budget_id"}}).Expect(t, http.StatusOK).Data()
	if l["budget"] != nil || ttMap(l["list"])["budget_id"] != nil {
		t.Fatalf("after unlinking the budget = %v", l["budget"])
	}
	// The currency is locked once the list has items.
	ttExpectCode(t, shDo(t, o.c, http.MethodPatch, "/shopping/lists/"+id, map[string]any{"version": shVersion(l), "currency": "USD"}), http.StatusUnprocessableEntity, "currency_locked")

	// Usuals: start a new list from it.
	if us := shDo(t, o.c, http.MethodGet, "/shopping/lists?usuals=true", nil).Expect(t, http.StatusOK).List(); len(us) != 1 || ttMap(us[0])["id"] != id {
		t.Fatalf("usuals = %v", us)
	}
	fromUsuals := shCreate(t, o, map[string]any{"from_list_id": id, "from_mode": "usuals", "name": "This week"})
	if fl := ttMap(fromUsuals["list"]); fl["is_usuals"] != false || fl["source_kind"] != "usuals" || shEstimate(shItem(t, fromUsuals, "Rice")) != "4000.00" {
		t.Fatalf("from usuals = %v", fromUsuals)
	}
	ttExpectCode(t, shDo(t, o.c, http.MethodPost, "/shopping/lists", map[string]any{"from_list_id": shID(fromUsuals), "from_mode": "usuals"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "not_a_usuals_list")

	// Lifecycle: start, reopen, archive, restore; transitions that do not apply.
	act := func(action string, v any) *apitest.Response {
		return shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/"+action, map[string]any{"version": v})
	}
	l = act("start", shVersion(l)).Expect(t, http.StatusOK).Data()
	if ttMap(l["list"])["status"] != "shopping" {
		t.Fatalf("started = %v", l["list"])
	}
	ttExpectCode(t, act("start", shVersion(l)), http.StatusUnprocessableEntity, "invalid_status_transition")
	if r := act("reopen", shVersion(l)-1); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale status change: %d %s", r.Status, r.Raw)
	}
	l = act("reopen", shVersion(l)).Expect(t, http.StatusOK).Data()
	ttExpectCode(t, act("restore", shVersion(l)), http.StatusUnprocessableEntity, "invalid_status_transition")
	l = act("archive", shVersion(l)).Expect(t, http.StatusOK).Data()
	if ttMap(l["list"])["status"] != "archived" || ttMap(l["can"])["edit_items"] != false {
		t.Fatalf("archived = %v", l["list"])
	}
	ttExpectCode(t, shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/items", map[string]any{"name": "Late"}, "Idempotency-Key", key()), http.StatusConflict, "list_not_open")
	if act := shDo(t, o.c, http.MethodGet, "/shopping/lists", nil).Expect(t, http.StatusOK).List(); gfFind(act, "id", id) != nil {
		t.Fatal("an archived list is among the active ones")
	}
	if arch := shDo(t, o.c, http.MethodGet, "/shopping/lists?status=archived", nil).Expect(t, http.StatusOK).List(); gfFind(arch, "id", id) == nil {
		t.Fatal("the archived list is missing from the archive")
	}
	l = act("restore", shVersion(l)).Expect(t, http.StatusOK).Data()
	if ttMap(l["list"])["status"] != "open" {
		t.Fatalf("restored = %v", l["list"])
	}

	// 200 items on a list.
	s.Env.ExecWorker(t, `insert into shopping_list_items (list_id, name) select $1, 'Filler ' || g from generate_series(1, 198) g`, id)
	shAdd(t, o, id, map[string]any{"name": "Item 200"})
	ttExpectCode(t, shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/items", map[string]any{"name": "Item 201"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "record_limit_reached")
	// A full list still copies.
	if c := shCreate(t, o, map[string]any{"from_list_id": id}); len(c["items"].([]any)) != 200 {
		t.Fatalf("copy of a full list has %d items", len(c["items"].([]any)))
	}
	// 50 open lists: done and archived ones do not count.
	have := workerCount(t, s, `select count(*) from shopping_lists where owner_user_id = $1 and status in ('open','shopping')`, o.id)
	s.Env.ExecWorker(t, `insert into shopping_lists (owner_user_id, name, currency) select $1, 'Bulk ' || g, 'INR' from generate_series(1, $2::int) g`, o.id, 50-have)
	ttExpectCode(t, shDo(t, o.c, http.MethodPost, "/shopping/lists", map[string]any{"name": "One too many"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "record_limit_reached")
	l = shDo(t, o.c, http.MethodPost, "/shopping/lists/"+id+"/finish", map[string]any{}).Expect(t, http.StatusOK).Data()
	one := shCreate(t, o, map[string]any{"name": "Fits again"})
	// Reopening the done list would make 51.
	ttExpectCode(t, act("reopen", shVersion(l)), http.StatusUnprocessableEntity, "record_limit_reached")

	// Delete: gone for everyone, and for good.
	shDo(t, o.c, http.MethodDelete, "/shopping/lists/"+shID(one), nil).Expect(t, http.StatusOK)
	shNotFound(t, shDo(t, o.c, http.MethodGet, "/shopping/lists/"+shID(one), nil), "a deleted list")
	if n := workerCount(t, s, `select count(*) from audit_events where entity_type = 'shopping_list' and entity_id = $1`, shID(one)); n != 2 {
		t.Fatalf("audit entries for the deleted list = %d", n)
	}
}

// Notifications (R4): "A shopping list was shared with you" once per list
// and person, and the optional "A shared list changed", batched to at most
// one per list and person in 30 minutes; safe text only; each can be
// turned off.
func TestShoppingNotifications(t *testing.T) {
	s := apitest.New(t, nil)
	o := lbNew(t, s, "shopnoto")
	f := lbNew(t, s, "shopnotf")
	g := lbNew(t, s, "shopnotg")
	q := lbNew(t, s, "shopnotq")
	lbFriends(t, o, f)
	lbFriends(t, o, q)
	notes := func(u lbUser, category string) []any {
		return shDo(t, u.c, http.MethodGet, "/notifications?category="+category, nil).Expect(t, http.StatusOK).List()
	}
	// q turned both kinds off.
	q.c.Do(t, http.MethodPatch, "/notifications/preferences", map[string]any{"items": []any{
		map[string]any{"category": "shopping", "channel": "in_app", "enabled": false},
		map[string]any{"category": "shopping_changes", "channel": "in_app", "enabled": false}}}).Expect(t, http.StatusOK)

	id := shID(shCreate(t, o, map[string]any{"name": "Secret Diwali gifts", "store": "Tanishq Jewellers"}))
	l := shAdd(t, o, id, map[string]any{"name": "Gold ring for Meera", "estimate": "45000"})
	ring := shItem(t, l, "Gold ring for Meera")["id"].(string)
	s.RunJobs(t)
	if len(notes(o, "shopping_changes")) != 0 || len(notes(f, "shopping")) != 0 {
		t.Fatal("a list nobody shares notified someone")
	}

	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK)
	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+q.id, nil).Expect(t, http.StatusOK)
	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK) // again: no second notification
	s.RunJobs(t)
	ns := notes(f, "shopping")
	if len(ns) != 1 {
		t.Fatalf("shared notifications = %v", ns)
	}
	n := ttMap(ns[0])
	if n["title"] != "A shopping list was shared with you." || n["deep_link"] != "/shopping/"+id || n["event_type"] != "shopping_list_shared" {
		t.Fatalf("shared notification = %v", n)
	}
	for _, secret := range []string{"Diwali", "Tanishq", "ring", "Meera", "45", o.name} {
		if strings.Contains(n["title"].(string)+n["body"].(string), secret) {
			t.Fatalf("the notification names %q: %v", secret, n)
		}
	}
	if len(notes(o, "shopping")) != 0 {
		t.Fatal("the owner was told about their own share")
	}
	// Turned off: recorded but archived at once, so nothing shows.
	if qs := notes(q, "shopping"); len(qs) != 0 {
		t.Fatalf("a muted category still shows: %v", qs)
	}

	// Changes: the others are told once, however many changes follow.
	for i := 0; i < 4; i++ {
		shAdd(t, o, id, map[string]any{"name": "Item " + strconv.Itoa(i)})
	}
	shTick(t, o, id, ring, true).Expect(t, http.StatusOK)
	s.RunJobs(t)
	shTick(t, o, id, ring, false).Expect(t, http.StatusOK)
	shAdd(t, o, id, map[string]any{"name": "One more"})
	s.RunJobs(t)
	cs := notes(f, "shopping_changes")
	if len(cs) != 1 || ttMap(cs[0])["title"] != "A shared shopping list changed." || ttMap(cs[0])["deep_link"] != "/shopping/"+id {
		t.Fatalf("changed notifications for the friend = %v", cs)
	}
	if strings.Contains(ttMap(cs[0])["body"].(string), "ring") || strings.Contains(ttMap(cs[0])["body"].(string), "Tanishq") {
		t.Fatalf("the change notification names an item or store: %v", cs[0])
	}
	if len(notes(o, "shopping_changes")) != 0 {
		t.Fatal("the person who changed the list was told about it")
	}
	if len(notes(q, "shopping_changes")) != 0 {
		t.Fatal("a muted category still shows")
	}
	// The friend's change tells the owner (once), not the friend again.
	shTick(t, f, id, ring, true).Expect(t, http.StatusOK)
	shTick(t, f, id, ring, false).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if len(notes(o, "shopping_changes")) != 1 || len(notes(f, "shopping_changes")) != 1 {
		t.Fatalf("after the friend's changes: owner %d, friend %d", len(notes(o, "shopping_changes")), len(notes(f, "shopping_changes")))
	}
	// 30 minutes later the next change notifies again.
	s.Env.ExecWorker(t, `update shopping_list_change_notices set notified_at = notified_at - interval '31 minutes' where list_id = $1`, id)
	shAdd(t, o, id, map[string]any{"name": "Much later"})
	s.RunJobs(t)
	if len(notes(f, "shopping_changes")) != 2 {
		t.Fatalf("after 30 minutes: %d", len(notes(f, "shopping_changes")))
	}

	// A group share tells its members.
	gid := shGroup(t, o, g)
	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/group", map[string]any{"group_id": gid}).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if len(notes(g, "shopping")) != 1 || len(notes(f, "shopping")) != 1 {
		t.Fatalf("after a group share: group member %d, friend %d", len(notes(g, "shopping")), len(notes(f, "shopping")))
	}
}

// The data lifecycle (R5): the owner's export holds their lists, a
// member's export holds the lists shared with them as "shared with me",
// and deleting the owner's account removes their lists for everyone while
// a deleted member disappears from other people's lists.
func TestShoppingExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	o := lbNew(t, s, "shopexpo")
	f := lbNew(t, s, "shopexpf")
	lbFriends(t, o, f)
	today := shToday(t).Format(day)
	tea := pbProduct(t, f.c, map[string]any{"name": "Tea", "unit": "g", "default_pack_size": "250"})["id"].(string)
	pbPrice(t, f.c, tea, map[string]any{"paid": "125", "observed_on": today})

	id := shID(shCreate(t, o, map[string]any{"name": "Owner list", "store": "Bazaar"}))
	shDo(t, o.c, http.MethodPut, "/shopping/lists/"+id+"/members/"+f.id, nil).Expect(t, http.StatusOK)
	shAdd(t, o, id, map[string]any{"name": "Owner item", "estimate": "20"})
	l := shAdd(t, f, id, map[string]any{"name": "Friend tea", "quantity": "250", "unit": "g", "product_id": tea})
	shTick(t, f, id, shItem(t, l, "Friend tea")["id"].(string), true).Expect(t, http.StatusOK)
	shTick(t, f, id, shItem(t, l, "Owner item")["id"].(string), true).Expect(t, http.StatusOK)
	fid := shID(shCreate(t, f, map[string]any{"name": "Friend list"}))
	shDo(t, f.c, http.MethodPut, "/shopping/lists/"+fid+"/members/"+o.id, nil).Expect(t, http.StatusOK)
	shAdd(t, f, fid, map[string]any{"name": "Friend private item"})
	fl := shAdd(t, o, fid, map[string]any{"name": "Owner added this"})
	shTick(t, o, fid, shItem(t, fl, "Friend private item")["id"].(string), true).Expect(t, http.StatusOK)

	export := func(u lbUser) map[string]string {
		t.Helper()
		ageReauth(s, t)
		u.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
		e := u.c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
		s.RunJobs(t)
		done := u.c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
		acc := u.c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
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
		return files
	}
	of := export(o)
	if own := of["shopping_lists.json"]; !strings.Contains(own, "Owner list") || !strings.Contains(own, "Owner item") || !strings.Contains(own, "Friend tea") ||
		!strings.Contains(own, f.id) || strings.Contains(own, "Friend list") || strings.Contains(own, tea) {
		t.Fatalf("owner's shopping_lists.json = %.600s", own)
	}
	if shared := of["shopping_lists_shared_with_me.json"]; !strings.Contains(shared, `"shared_with_me": true`) || !strings.Contains(shared, "Friend list") ||
		!strings.Contains(shared, "Friend private item") || strings.Contains(shared, "Owner list") {
		t.Fatalf("owner's shared_with_me = %.600s", shared)
	}
	ff := export(f)
	if shared := ff["shopping_lists_shared_with_me.json"]; !strings.Contains(shared, "Owner list") || !strings.Contains(shared, tea) || strings.Contains(shared, "Friend list") {
		t.Fatalf("member's shared_with_me = %.600s", shared)
	}
	if own := ff["shopping_lists.json"]; !strings.Contains(own, "Friend list") || strings.Contains(own, "Owner list") {
		t.Fatalf("member's shopping_lists.json = %.600s", own)
	}

	// The member deletes their account: they leave the owner's list; their
	// tick and item stay without a name, their Price Book link goes and the
	// last price stays as an estimate; their own list is gone for everyone.
	del := func(u lbUser) {
		t.Helper()
		ageReauth(s, t)
		u.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
		u.c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
		s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, u.id)
		s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
		s.RunJobs(t)
		s.RunJobs(t)
	}
	del(f)
	shNotFound(t, shDo(t, o.c, http.MethodGet, "/shopping/lists/"+fid, nil), "a deleted owner's list")
	ol := shGet(t, o, id)
	x := shItem(t, ol, "Friend tea")
	if len(ol["people"].([]any)) != 1 || x["product"] != nil || shEstimate(x) != "125.00" || x["ticked"] != true ||
		ttMap(x["ticked_by"])["kind"] != "deleted_member" || ttMap(x["ticked_by"])["name"] != "" || ttMap(x["ticked_by"])["user_id"] != nil {
		t.Fatalf("after the member's deletion = %v (people %v)", x, ol["people"])
	}
	if strings.Contains(string(shDo(t, o.c, http.MethodGet, "/shopping/lists/"+id, nil).Raw), f.name) {
		t.Fatal("the deleted member's name is still on the list")
	}
	for _, q := range []string{
		`select count(*) from shopping_lists where owner_user_id = $1`,
		`select count(*) from shopping_list_members where user_id = $1 or added_by = $1`,
		`select count(*) from shopping_list_items where ticked_by = $1 or added_by = $1 or product_owner_user_id = $1`,
		`select count(*) from shopping_list_change_notices where user_id = $1`,
	} {
		if n := workerCount(t, s, q, f.id); n != 0 {
			t.Fatalf("%q keeps %d rows after deletion", q, n)
		}
	}
	// The owner deletes their account: the list is gone, with everything on it.
	del(o)
	for _, q := range []string{
		`select count(*) from shopping_lists where id = $1`,
		`select count(*) from shopping_list_items where list_id = $1`,
		`select count(*) from shopping_list_members where list_id = $1`,
		`select count(*) from shopping_list_change_notices where list_id = $1`,
	} {
		if n := workerCount(t, s, q, id); n != 0 {
			t.Fatalf("%q keeps %d rows after the owner's deletion", q, n)
		}
	}
	if n := workerCount(t, s, `select count(*) from shopping_lists where owner_user_id = $1`, o.id); n != 0 {
		t.Fatalf("the owner keeps %d lists after deletion", n)
	}
}
