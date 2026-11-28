package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/giftregister"
	"montra/backend/internal/testutil/apitest"
)

// Shagun & Gift Register (docs/PENDING_FEATURE.md §3, FEATURES.md §3.37).

func grKey() string { return "gr-" + uuid.NewString() }

func grToday() time.Time {
	n := time.Now().In(time.FixedZone("IST", 5*3600+1800))
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func grPost(t *testing.T, u lbUser, path string, body map[string]any, status int) *apitest.Response {
	t.Helper()
	return u.c.Do(t, http.MethodPost, path, body, "Idempotency-Key", grKey()).Expect(t, status)
}

func grGet(t *testing.T, u lbUser, path string) map[string]any {
	t.Helper()
	return u.c.Do(t, http.MethodGet, path, nil).Expect(t, http.StatusOK).Data()
}

func grFamily(t *testing.T, u lbUser, body map[string]any) map[string]any {
	t.Helper()
	return grPost(t, u, "/gift-register/families", body, http.StatusCreated).Data()
}

func grEvent(t *testing.T, u lbUser, body map[string]any) map[string]any {
	t.Helper()
	return grPost(t, u, "/gift-register/events", body, http.StatusCreated).Data()
}

// grPaced posts one envelope like a client does: a 429 (the write rate
// limit, far above human typing speed) is retried with the same key after
// a short wait.
func grPaced(t *testing.T, u lbUser, path string, body map[string]any) map[string]any {
	t.Helper()
	k := grKey()
	for i := 0; i < 40; i++ {
		r := u.c.Do(t, http.MethodPost, path, body, "Idempotency-Key", k)
		if r.Status != http.StatusTooManyRequests {
			return r.Expect(t, http.StatusCreated).Data()
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatal("still rate limited")
	return nil
}

func grMinor(m any) int64 { return int64(m.(map[string]any)["amount_minor"].(float64)) }

func grNotes(t *testing.T, u lbUser, event string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, n := range u.c.Do(t, http.MethodGet, "/notifications", nil).Expect(t, http.StatusOK).List() {
		m := n.(map[string]any)
		if m["event_type"] == event {
			out = append(out, m)
		}
	}
	return out
}

// grShare invites b to co-edit a's register and b accepts (§3.4 E);
// returns a's register afterwards.
func grShare(t *testing.T, a, b lbUser) map[string]any {
	t.Helper()
	reg := grGet(t, a, "/gift-register")
	reg = a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": reg["version"], "user_id": b.id}).Expect(t, http.StatusOK).Data()
	inv := reg["invitation"].(map[string]any)
	b.c.Do(t, http.MethodPost, "/gift-register/invitations/"+inv["id"].(string)+"/accept", nil).Expect(t, http.StatusOK)
	return grGet(t, a, "/gift-register")
}

// forbiddenWords: the reciprocity view never frames history as a debt.
var forbiddenWords = regexp.MustCompile(`(?i)\b(owe|owes|owing|due|debt|debts)\b`)

// Regression: a brand-new user's very first Gift Register write creates the
// register under RLS (an INSERT … ON CONFLICT used to fail the read
// policy's check of the row being inserted with 403).
func TestGiftRegisterFirstWriteCreatesTheRegister(t *testing.T) {
	s := apitest.New(t, nil)
	a := lbNew(t, s, "grFirst")
	f := grFamily(t, a, map[string]any{"name": "Mehta family"})
	if f["name"] != "Mehta family" || f["can_delete"] != true {
		t.Fatalf("family: %v", f)
	}
	regs := a.c.Do(t, http.MethodGet, "/gift-register/registers", nil).Expect(t, http.StatusOK).List()
	if len(regs) != 1 || regs[0].(map[string]any)["role"] != "owner" || regs[0].(map[string]any)["id"] != f["register_id"] {
		t.Fatalf("registers: %v", regs)
	}
	// The spec's relation table is offered to an INR register.
	g := grGet(t, a, "/gift-register")
	if len(g["relation_amounts"].([]any)) != 4 || g["rule"].(map[string]any)["shagun_rounding"] != true {
		t.Fatalf("defaults: %v", g)
	}
	// A second user's first read (GET) creates theirs too.
	b := lbNew(t, s, "grFirstRead")
	if r := grGet(t, b, "/gift-register"); r["role"] != "owner" || r["id"] == g["id"] {
		t.Fatalf("second register: %v", r)
	}
}

// Families, events, gifts, the reciprocity card (a record, never a debt),
// suggestions with their working, Mark given with a payment, idempotency,
// versions, the calendar, Upcoming, search, archive versus delete, export
// and the fair-use limits.
func TestGiftRegisterReciprocitySuggestionAndMarkGiven(t *testing.T) {
	s := apitest.New(t, nil)
	a := lbNew(t, s, "grOwner")
	today := grToday()
	bank := createAccount(t, a.c, map[string]any{"name": "Gift Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"opening_date": today.AddDate(-6, 0, 0).Format(day)})["id"].(string)

	// Idempotent create.
	key := grKey()
	body := map[string]any{"name": "Sharma family", "relation": "relative", "city": "Jaipur",
		"members": []map[string]any{{"name": "Neha"}, {"name": "Ravi", "note": "son"}}}
	r := a.c.Do(t, http.MethodPost, "/gift-register/families", body, "Idempotency-Key", key).Expect(t, http.StatusCreated)
	fam := r.Data()
	again := a.c.Do(t, http.MethodPost, "/gift-register/families", body, "Idempotency-Key", key).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != fam["id"] {
		t.Fatal("a retry must replay the first card")
	}
	if n := workerCount(t, s, `select count(*) from gift_families where register_id = $1`, fam["register_id"]); n != 1 {
		t.Fatalf("retry duplicated the card: %d", n)
	}
	famID := fam["id"].(string)

	// History: they gave ₹2,101 at our wedding and ₹1,101 at our
	// housewarming; we gave ₹1,001 at Ravi's mundan.
	wedding := grEvent(t, a, map[string]any{"title": "Our wedding", "event_type": "wedding", "event_date": "2021-02-14", "side": "ours"})
	hw := grEvent(t, a, map[string]any{"title": "Housewarming", "event_type": "housewarming", "event_date": "2023-08-20", "side": "ours"})
	mundan := grEvent(t, a, map[string]any{"title": "Ravi's mundan", "event_type": "naming_ceremony", "event_date": "2022-05-01", "side": "theirs",
		"host_family_id": famID})
	grPost(t, a, "/gift-register/events/"+wedding["id"].(string)+"/envelopes", map[string]any{"family_id": famID, "amount": "2101"}, http.StatusCreated)
	grPost(t, a, "/gift-register/events/"+hw["id"].(string)+"/envelopes", map[string]any{"family_name": "sharma FAMILY", "amount": "1101"}, http.StatusCreated)
	given := grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "given", "family_id": famID, "event_id": mundan["id"], "amount": "1001"},
		http.StatusCreated).Data()
	if given["gift_date"] != "2022-05-01" || given["added_by"].(map[string]any)["kind"] != "you" || given["estimated"] != false {
		t.Fatalf("gift: %v", given)
	}
	// An item is always an estimate.
	item := grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "received", "family_id": famID, "kind": "item", "item_name": "Silver lamp",
		"amount": "3500", "gift_date": "2024-01-13"}, http.StatusCreated).Data()
	if item["estimated"] != true || item["kind"] != "item" {
		t.Fatalf("item: %v", item)
	}
	grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "received", "family_id": famID, "kind": "item", "amount": "10"},
		http.StatusUnprocessableEntity)

	// Rule: last received + 10 %, shagun rounding.
	reg := grGet(t, a, "/gift-register")
	a.c.Do(t, http.MethodPatch, "/gift-register", map[string]any{"version": reg["version"], "rule": map[string]any{"kind": "last_plus_percent",
		"percent": 10, "shagun_rounding": true}}).Expect(t, http.StatusOK)
	a.c.Do(t, http.MethodPatch, "/gift-register", map[string]any{"version": reg["version"], "rule": map[string]any{"kind": "average", "percent": 0,
		"shagun_rounding": true}}).Expect(t, http.StatusConflict)

	soon := today.AddDate(0, 0, 10).Format(day) // within the dashboard's 14-day Upcoming window
	ev := grEvent(t, a, map[string]any{"title": "Neha's wedding", "event_type": "wedding", "event_date": soon, "side": "theirs",
		"host_family_id": famID, "planned_amount": "2000"})
	evID := ev["id"].(string)
	raw := a.c.Do(t, http.MethodGet, "/gift-register/events/"+evID, nil).Expect(t, http.StatusOK)
	d := raw.Data()
	if forbiddenWords.Match(raw.Raw) {
		t.Fatalf("the event page uses owe/due/debt: %s", forbiddenWords.Find(raw.Raw))
	}
	rec := d["reciprocity"].(map[string]any)
	if rec["notice"] != "This is a record, not money owed." || len(rec["received"].([]any)) != 3 || len(rec["given"].([]any)) != 1 {
		t.Fatalf("reciprocity: %v", rec)
	}
	tot := rec["totals"].([]any)[0].(map[string]any)
	if grMinor(tot["received"].(map[string]any)["cash"]) != 320200 || grMinor(tot["received"].(map[string]any)["items_estimated"]) != 350000 ||
		grMinor(tot["given"].(map[string]any)["cash"]) != 100100 {
		t.Fatalf("totals: %v", tot)
	}
	// Last cash received: ₹1,101 (Aug 2023) + 10 % = ₹1,211.10 → ₹1,201.
	sg := d["suggestion"].(map[string]any)
	if sg["available"] != true || grMinor(sg["amount"]) != 120100 || sg["rule_source"] != "register" {
		t.Fatalf("suggestion: %v", sg)
	}
	var codes []string
	for _, st := range sg["steps"].([]any) {
		m := st.(map[string]any)
		codes = append(codes, m["code"].(string))
		if m["text"] == "" {
			t.Fatalf("a step without its working: %v", m)
		}
	}
	if strings.Join(codes, ",") != "last_received,percent_added,shagun_rounding,result" {
		t.Fatalf("steps: %v", codes)
	}
	if d["planned"] == nil || grMinor(d["planned"]) != 200000 || d["quiet"] != false {
		t.Fatalf("planned: %v", d["planned"])
	}
	// Try other rules: the average (₹1,601) and the relation table (₹2,101).
	sv := grGet(t, a, "/gift-register/suggestion?family_id="+famID+"&rule=average")
	if grMinor(sv["amount"]) != 160100 || sv["rule_source"] != "request" {
		t.Fatalf("average: %v", sv)
	}
	sv = grGet(t, a, "/gift-register/suggestion?family_id="+famID+"&rule=relation_table")
	if grMinor(sv["amount"]) != 210100 || sv["basis"] != "relation_table" {
		t.Fatalf("relation: %v", sv)
	}
	// No history in USD: falls back to the relation table, which has no USD
	// amount, so there is no suggestion.
	sv = grGet(t, a, "/gift-register/suggestion?family_id="+famID+"&currency=USD")
	if sv["available"] != false || sv["reason_code"] != "no_history_no_relation" {
		t.Fatalf("USD: %v", sv)
	}

	// Condolence: quiet, suggestions off by default.
	cond := grEvent(t, a, map[string]any{"title": "Prayer meeting", "event_type": "condolence", "event_date": soon, "side": "theirs", "host_family_id": famID})
	if cond["quiet"] != true || cond["suggestions_enabled"] != false || cond["suggestion"].(map[string]any)["reason_code"] != "suggestions_off" {
		t.Fatalf("condolence: %v %v", cond["quiet"], cond["suggestion"])
	}
	grPost(t, a, "/gift-register/events", map[string]any{"title": "Ours", "event_type": "birthday", "event_date": soon, "side": "ours",
		"planned_amount": "100"}, http.StatusUnprocessableEntity)

	// Calendar, Upcoming and search.
	cal := a.c.Do(t, http.MethodGet, "/calendar?from="+today.Format(day)+"&to="+today.AddDate(0, 0, 30).Format(day), nil).Expect(t, http.StatusOK).List()
	found := false
	for _, x := range cal {
		m := x.(map[string]any)
		if m["kind"] == "gift_event" && m["entity_id"] == evID && grMinor(m["amount"]) == 200000 && m["status"] == "scheduled" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the event is not on the calendar: %v", cal)
	}
	plan := grGet(t, a, "/dashboard/planning")
	upcomingHas := false
	for _, x := range plan["upcoming"].([]any) {
		if x.(map[string]any)["entity_id"] == evID {
			upcomingHas = true
		}
	}
	if !upcomingHas {
		t.Fatalf("not in Upcoming: %v", plan["upcoming"])
	}
	up := grGet(t, a, "/gift-register/upcoming?days=30&limit=5")
	if up["count"].(float64) != 2 || grMinor(up["planned"].([]any)[0]) != 200000 {
		t.Fatalf("upcoming: %v", up)
	}
	widgets := a.c.Do(t, http.MethodGet, "/dashboard/widgets", nil).Expect(t, http.StatusOK).List()
	if widgets[len(widgets)-1].(map[string]any)["key"] == nil || !strings.Contains(fmt.Sprint(widgets), "gift_events") {
		t.Fatalf("no gift_events widget: %v", widgets)
	}
	sr := grGet(t, a, "/search?q=Sharma")
	if len(sr["gift_families"].([]any)) != 1 || sr["gift_families"].([]any)[0].(map[string]any)["kind"] != "relative" {
		t.Fatalf("search families: %v", sr["gift_families"])
	}
	if sr = grGet(t, a, "/search?q=Neha&scope=gift_events"); len(sr["gift_events"].([]any)) != 1 {
		t.Fatalf("search events: %v", sr["gift_events"])
	}
	if sr = grGet(t, a, "/search?q=Neha&scope=gift_families"); len(sr["gift_families"].([]any)) != 1 {
		t.Fatalf("a member's name finds the card: %v", sr["gift_families"])
	}

	// Mark given: pre-filled with the planned amount, paid from the bank.
	d = grGet(t, a, "/gift-register/events/"+evID)
	a.c.Do(t, http.MethodPost, "/gift-register/events/"+evID+"/mark-given", map[string]any{"version": d["version"].(float64) + 5},
		"Idempotency-Key", grKey()).Expect(t, http.StatusConflict)
	mkey := grKey()
	mb := map[string]any{"version": d["version"], "payment": map[string]any{"account_id": bank}}
	md := a.c.Do(t, http.MethodPost, "/gift-register/events/"+evID+"/mark-given", mb, "Idempotency-Key", mkey).Expect(t, http.StatusOK).Data()
	again = a.c.Do(t, http.MethodPost, "/gift-register/events/"+evID+"/mark-given", mb, "Idempotency-Key", mkey).Expect(t, http.StatusOK)
	if again.Headers.Get("Idempotent-Replayed") != "true" {
		t.Fatal("mark given must replay")
	}
	if md["given_count"].(float64) != 1 || len(md["gifts"].([]any)) != 1 {
		t.Fatalf("marked: %v", md["given_count"])
	}
	mg := md["gifts"].([]any)[0].(map[string]any)
	if grMinor(mg["amount"]) != 200000 || mg["source"] != "mark_given" || mg["linked_transaction_id"] == nil {
		t.Fatalf("marked gift: %v", mg)
	}
	tx := grGet(t, a, "/transactions/"+mg["linked_transaction_id"].(string))
	if tx["type"] != "expense" || grMinor(tx["amount"]) != 200000 || !strings.Contains(fmt.Sprint(tx["category"]), "Gifts given") {
		t.Fatalf("payment: %v", tx)
	}
	if n := workerCount(t, s, `select count(*) from gifts where event_id = $1`, evID); n != 1 {
		t.Fatalf("mark given duplicated: %d", n)
	}
	// The calendar shows it as done.
	cal = a.c.Do(t, http.MethodGet, "/calendar?from="+today.Format(day)+"&to="+today.AddDate(0, 0, 30).Format(day), nil).Expect(t, http.StatusOK).List()
	for _, x := range cal {
		if m := x.(map[string]any); m["entity_id"] == evID && (m["status"] != "paid" || m["amount"] != nil) {
			t.Fatalf("after mark given: %v", m)
		}
	}

	// Versions on edits, archive versus delete.
	fd := grGet(t, a, "/gift-register/families/"+famID)
	a.c.Do(t, http.MethodPatch, "/gift-register/families/"+famID, map[string]any{"version": fd["version"].(float64) + 1, "city": "Udaipur"}).
		Expect(t, http.StatusConflict)
	fd = a.c.Do(t, http.MethodPatch, "/gift-register/families/"+famID, map[string]any{"version": fd["version"], "city": "Udaipur"}).
		Expect(t, http.StatusOK).Data()
	if r := a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/families/%s?version=%v", famID, fd["version"]), nil); r.Status != http.StatusConflict ||
		lbDetailCode(r) != "family_has_gifts" {
		t.Fatalf("delete with gifts: %d %s", r.Status, r.Raw)
	}
	if r := a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/events/%s?version=%v", evID, md["version"]), nil); r.Status != http.StatusConflict ||
		lbDetailCode(r) != "event_has_gifts" {
		t.Fatalf("delete event with gifts: %d %s", r.Status, r.Raw)
	}
	ar := grPost(t, a, "/gift-register/families/"+famID+"/archive", map[string]any{"version": fd["version"]}, http.StatusOK).Data()
	if ar["status"] != "archived" || len(ar["reciprocity"].(map[string]any)["received"].([]any)) != 3 {
		t.Fatalf("archive keeps history: %v", ar["status"])
	}
	if l := a.c.Do(t, http.MethodGet, "/gift-register/families", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("archived cards are left out: %v", l)
	}
	empty := grFamily(t, a, map[string]any{"name": "Typo family"})
	a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/families/%s?version=%v", empty["id"], empty["version"]), nil).Expect(t, http.StatusOK)
	a.c.Do(t, http.MethodGet, "/gift-register/families/"+empty["id"].(string), nil).Expect(t, http.StatusNotFound)

	// Export: CSV and PDF of the register and of one event.
	csv := a.c.Do(t, http.MethodGet, "/gift-register/export?format=csv", nil).Expect(t, http.StatusOK)
	if !strings.Contains(csv.Headers.Get("Content-Type"), "text/csv") || !bytes.Contains(csv.Raw, []byte("Sharma family")) ||
		!bytes.Contains(csv.Raw, []byte("estimated")) || !bytes.Contains(csv.Raw, []byte("Silver lamp")) ||
		!strings.Contains(csv.Headers.Get("Content-Disposition"), "gift-register-") {
		t.Fatalf("csv: %s %s", csv.Headers, csv.Raw)
	}
	pdf := a.c.Do(t, http.MethodGet, "/gift-register/export?format=pdf&event_id="+wedding["id"].(string), nil).Expect(t, http.StatusOK)
	if pdf.Headers.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(pdf.Raw, []byte("%PDF")) ||
		!strings.Contains(pdf.Headers.Get("Content-Disposition"), "our-wedding-gifts-") {
		t.Fatalf("pdf: %s", pdf.Headers)
	}

	lim := grGet(t, a, "/limits")
	if lim["max_gifts"].(float64) != 5000 || lim["max_gift_families"].(float64) != 2000 {
		t.Fatalf("limits: %v", lim)
	}
	if g := grGet(t, a, "/gift-register"); g["max_gifts"].(float64) != 5000 || g["gift_count"].(float64) != 5 {
		t.Fatalf("register counts: %v", g)
	}
}

// Envelope counting at our own event: fast keyboard-style entry (100
// envelopes), cards created on the fly, items with a value, duplicate
// envelope numbers, finishing with a difference against the denomination
// count, and a deposit split across two accounts.
func TestGiftRegisterEnvelopeCountingAndDeposit(t *testing.T) {
	s := apitest.New(t, nil)
	a := lbNew(t, s, "grHost")
	today := grToday()
	start := today.AddDate(0, -1, 0).Format(day)
	bank := createAccount(t, a.c, map[string]any{"name": "Host Bank", "account_type": "bank", "currency": "INR", "opening_balance": "0", "opening_date": start})["id"].(string)
	cash := createAccount(t, a.c, map[string]any{"name": "Host Cash", "account_type": "cash", "currency": "INR", "opening_balance": "0", "opening_date": start})["id"].(string)
	ev := grEvent(t, a, map[string]any{"title": "Our reception", "event_type": "wedding", "event_date": today.Format(day), "side": "ours"})
	id := ev["id"].(string)
	path := "/gift-register/events/" + id + "/envelopes"

	// 100 envelopes, keyboard style: a typed name (cards created on the
	// fly, the same name reused), an amount, an envelope number.
	began := time.Now()
	var want int64
	for i := 1; i <= 100; i++ {
		amt := []int64{501, 1101, 2101, 251}[i%4]
		want += amt * 100
		res := grPaced(t, a, path, map[string]any{"family_name": fmt.Sprintf("Family %d", (i-1)%40+1), "amount": fmt.Sprint(amt), "envelope_number": i})
		if int(res["count"].(float64)) != i || int(res["next_envelope_number"].(float64)) != i+1 {
			t.Fatalf("running count at %d: %v", i, res)
		}
		if created := res["family_created"].(bool); created != (i <= 40) {
			t.Fatalf("envelope %d: family_created %v", i, created)
		}
		if i == 100 && grMinor(res["totals"].([]any)[0].(map[string]any)["cash"]) != want {
			t.Fatalf("running total: %v want %d", res["totals"], want)
		}
	}
	if el := time.Since(began); el > 3*time.Minute {
		t.Fatalf("100 envelopes took %s", el)
	}
	time.Sleep(10 * time.Second) // let the write rate limit refill for the checks below
	if n := workerCount(t, s, `select count(*) from gift_families f join gift_events e on e.register_id = f.register_id where e.id = $1`, id); n != 40 {
		t.Fatalf("cards created on the fly: %d", n)
	}
	r := a.c.Do(t, http.MethodPost, path, map[string]any{"family_name": "Family 1", "amount": "10", "envelope_number": 7}, "Idempotency-Key", grKey())
	if r.Status != http.StatusConflict || lbDetailCode(r) != "envelope_number_taken" {
		t.Fatalf("duplicate envelope number: %d %s", r.Status, r.Raw)
	}
	// An item with its estimated value.
	it := grPost(t, a, path, map[string]any{"family_name": "Family 2", "amount": "4000", "kind": "item", "item_name": "Dinner set"}, http.StatusCreated).Data()
	if it["gift"].(map[string]any)["estimated"] != true || int(it["count"].(float64)) != 101 {
		t.Fatalf("item: %v", it)
	}
	// Our event cannot be marked given, and their event cannot count envelopes.
	theirs := grEvent(t, a, map[string]any{"title": "Their party", "event_type": "birthday", "event_date": today.Format(day), "side": "theirs"})
	grPost(t, a, "/gift-register/events/"+theirs["id"].(string)+"/envelopes", map[string]any{"family_name": "X", "amount": "1"}, http.StatusUnprocessableEntity)

	// Deposit before counting: refused.
	r = a.c.Do(t, http.MethodPost, path+"/deposit", map[string]any{"splits": []map[string]any{{"account_id": bank, "amount": "1"}}}, "Idempotency-Key", grKey())
	if r.Status != http.StatusUnprocessableEntity || lbDetailCode(r) != "count_first" {
		t.Fatalf("deposit first: %d %s", r.Status, r.Raw)
	}
	// Finish: the denominations add up to ₹500 less than the entries.
	counted := want - 50000
	lines := []map[string]any{{"kind": "note", "value": "500", "quantity": counted / 50000}, {"kind": "note", "value": "1", "quantity": 0}}
	rest := counted % 50000
	if rest != 0 {
		lines = append(lines, map[string]any{"kind": "coin", "value": "1", "quantity": rest / 100})
	}
	fs := grPost(t, a, path+"/count", map[string]any{"lines": lines}, http.StatusOK).Data()
	c := fs["counts"].([]any)[0].(map[string]any)
	if grMinor(c["entries"]) != want || grMinor(c["counted"]) != counted || grMinor(c["difference"]) != -50000 || c["status"] != "difference" ||
		int(c["entries_count"].(float64)) != 100 || len(c["lines"].([]any)) < 1 {
		t.Fatalf("count: %v", c)
	}
	if len(fs["entries"].([]any)) != 101 {
		t.Fatal("finish lists every entry to check")
	}
	// Recount with the typed total: matched. A recount needs the saved
	// count's version (two people counting at once: no last write wins).
	if r := a.c.Do(t, http.MethodPost, path+"/count", map[string]any{"counted": "1"}, "Idempotency-Key", grKey()); r.Status != http.StatusConflict ||
		!strings.Contains(string(r.Raw), "VERSION_CONFLICT") {
		t.Fatalf("recount without the version: %d %s", r.Status, r.Raw)
	}
	stale := grPost(t, a, path+"/count", map[string]any{"counted": "1", "version": c["version"]}, http.StatusOK).Data()["counts"].([]any)[0].(map[string]any)
	if r := a.c.Do(t, http.MethodPost, path+"/count", map[string]any{"counted": "2", "version": c["version"]}, "Idempotency-Key", grKey()); r.Status != http.StatusConflict {
		t.Fatalf("stale recount: %d %s", r.Status, r.Raw)
	}
	fs = grPost(t, a, path+"/count", map[string]any{"counted": fmt.Sprintf("%d", want/100), "version": stale["version"]}, http.StatusOK).Data()
	if c = fs["counts"].([]any)[0].(map[string]any); c["status"] != "matched" || grMinor(c["difference"]) != 0 {
		t.Fatalf("recount: %v", c)
	}
	// Deposit split across two accounts: must add up.
	half := want / 2
	r = a.c.Do(t, http.MethodPost, path+"/deposit", map[string]any{"splits": []map[string]any{{"account_id": bank, "amount": "1"}}}, "Idempotency-Key", grKey())
	if r.Status != http.StatusUnprocessableEntity || lbDetailCode(r) != "deposit_total_mismatch" {
		t.Fatalf("mismatch: %d %s", r.Status, r.Raw)
	}
	dkey := grKey()
	db := map[string]any{"splits": []map[string]any{{"account_id": bank, "amount": fmt.Sprintf("%d.%02d", half/100, half%100)},
		{"account_id": cash, "amount": fmt.Sprintf("%d.%02d", (want-half)/100, (want-half)%100)}}}
	dep := a.c.Do(t, http.MethodPost, path+"/deposit", db, "Idempotency-Key", dkey).Expect(t, http.StatusOK).Data()
	a.c.Do(t, http.MethodPost, path+"/deposit", db, "Idempotency-Key", dkey).Expect(t, http.StatusOK)
	c = dep["counts"].([]any)[0].(map[string]any)
	if c["deposited"] != true || len(c["deposit"].([]any)) != 2 || c["deposit"].([]any)[0].(map[string]any)["transaction_id"] == nil {
		t.Fatalf("deposit: %v", c)
	}
	if got := lbBalance(t, a, bank) + lbBalance(t, a, cash); got != want {
		t.Fatalf("deposited %d, want %d", got, want)
	}
	txs := a.c.Do(t, http.MethodGet, "/transactions?account_id="+cash, nil).Expect(t, http.StatusOK).List()
	if len(txs) != 1 || txs[0].(map[string]any)["type"] != "income" || !strings.Contains(fmt.Sprint(txs[0]), "Gifts received") {
		t.Fatalf("deposit transaction: %v", txs)
	}
	r = a.c.Do(t, http.MethodPost, path+"/deposit", db, "Idempotency-Key", grKey())
	if r.Status != http.StatusConflict || lbDetailCode(r) != "count_deposited" {
		t.Fatalf("second deposit: %d %s", r.Status, r.Raw)
	}
	r = a.c.Do(t, http.MethodPost, path, map[string]any{"family_name": "Late", "amount": "11"}, "Idempotency-Key", grKey())
	if r.Status != http.StatusConflict || lbDetailCode(r) != "count_deposited" {
		t.Fatalf("entry after deposit: %d %s", r.Status, r.Raw)
	}
	// Other currencies stay separate.
	usd := grPost(t, a, path, map[string]any{"family_name": "Family 3", "amount": "20", "currency": "USD"}, http.StatusCreated).Data()
	if len(usd["totals"].([]any)) != 2 {
		t.Fatalf("per currency: %v", usd["totals"])
	}
}

// Season budget: planned and given gifts in the range count against it,
// with the 80 % and 100 % alerts raised once as budget alerts (ADR-057):
// in GET /budget-alerts and the dashboard alerts card for the owner and the
// co-editor only, snoozed and dismissed like any budget alert, and
// notified to the owner only, without names or amounts.
func TestGiftRegisterSeasonBudgetAlerts(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := lbNew(t, s, "grSeasonOwner"), lbNew(t, s, "grSeasonCo"), lbNew(t, s, "grSeasonOther")
	lbFriends(t, a, b)
	lbFriends(t, a, c)
	grShare(t, a, b)
	today := grToday()
	season := grPost(t, a, "/gift-register/seasons", map[string]any{"name": "Wedding season", "starts_on": today.Format(day),
		"ends_on": today.AddDate(0, 3, 0).Format(day), "budgets": []map[string]any{{"currency": "INR", "amount": "10000"}}}, http.StatusCreated).Data()
	sid := season["id"].(string)
	ev := grEvent(t, a, map[string]any{"title": "Kapoor wedding", "event_type": "wedding", "event_date": today.AddDate(0, 0, 10).Format(day),
		"side": "theirs", "host_family_name": "Kapoor family", "planned_amount": "7000"})
	s.RunJobs(t)
	sd := grGet(t, a, "/gift-register/seasons/"+sid)
	u := sd["usage"].([]any)[0].(map[string]any)
	if grMinor(u["planned"]) != 700000 || u["percent_bp"].(float64) != 7000 || len(sd["alerts"].([]any)) != 0 || sd["current"] != true {
		t.Fatalf("70 %%: %v", sd)
	}
	// The co-editor marks it given at ₹8,500: the planned amount stops
	// counting, the given one counts.
	b.c.Do(t, http.MethodPost, "/gift-register/events/"+ev["id"].(string)+"/mark-given", map[string]any{"version": ev["version"], "amount": "8500"},
		"Idempotency-Key", grKey()).Expect(t, http.StatusOK)
	s.RunJobs(t)
	sd = grGet(t, a, "/gift-register/seasons/"+sid)
	u = sd["usage"].([]any)[0].(map[string]any)
	if grMinor(u["given"]) != 850000 || grMinor(u["planned"]) != 0 || len(sd["alerts"].([]any)) != 1 {
		t.Fatalf("85 %%: %v", sd)
	}
	n := grNotes(t, a, "gift_season_80")
	if len(n) != 1 || n[0]["title"] != giftregister.TitleSeason80 || strings.Contains(fmt.Sprint(n[0]), "Kapoor") || strings.Contains(fmt.Sprint(n[0]), "8500") {
		t.Fatalf("80 %% notification: %v", n)
	}
	grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "given", "family_name": "Kapoor family", "amount": "2000",
		"gift_date": today.AddDate(0, 0, 1).Format(day)}, http.StatusCreated)
	s.RunJobs(t)
	s.RunJobs(t)
	sd = grGet(t, a, "/gift-register/seasons/"+sid)
	if len(sd["alerts"].([]any)) != 2 || len(grNotes(t, a, "gift_season_100")) != 1 || len(grNotes(t, a, "gift_season_80")) != 1 {
		t.Fatalf("100 %%: %v", sd["alerts"])
	}
	if len(grNotes(t, b, "gift_season_80"))+len(grNotes(t, b, "gift_season_100")) != 0 {
		t.Fatal("the co-editor got the owner's season notifications")
	}
	// Both levels are budget alerts of the owner and of the co-editor, in
	// the alert list and on the dashboard; nobody else sees them.
	seasonAlerts := func(u lbUser, status string) []map[string]any {
		t.Helper()
		var out []map[string]any
		for _, x := range u.c.Do(t, http.MethodGet, "/budget-alerts?status="+status, nil).Expect(t, http.StatusOK).List() {
			if m := x.(map[string]any); m["source"] == "gift_season" && m["gift_season_id"] == sid {
				out = append(out, m)
			}
		}
		return out
	}
	for _, u := range []lbUser{a, b} {
		al := seasonAlerts(u, "")
		if len(al) != 2 || al[0]["budget_name"] != "Wedding season" || al[0]["currency"] != "INR" || al[0]["kind"] != "threshold" ||
			al[0]["budget_id"] != nil || al[0]["status"] != "active" {
			t.Fatalf("%s's season alerts: %v", u.name, al)
		}
		pl := grGet(t, u, "/dashboard/planning")
		if int(pl["alert_count"].(float64)) != 2 || !strings.Contains(fmt.Sprint(pl["alerts"]), sid) {
			t.Fatalf("%s's dashboard alerts: %v", u.name, pl["alerts"])
		}
	}
	if len(seasonAlerts(c, "")) != 0 {
		t.Fatal("a friend outside the register sees its season alerts")
	}
	// Snooze and dismiss work as for any budget alert (per person).
	bal := seasonAlerts(b, "")
	until := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	b.c.Do(t, http.MethodPatch, "/budget-alerts/"+bal[0]["id"].(string), map[string]any{"status": "snoozed", "snoozed_until": until}).Expect(t, http.StatusOK)
	b.c.Do(t, http.MethodPatch, "/budget-alerts/"+bal[1]["id"].(string), map[string]any{"status": "dismissed"}).Expect(t, http.StatusOK)
	if len(seasonAlerts(b, "active")) != 0 || len(seasonAlerts(b, "snoozed")) != 1 || len(seasonAlerts(b, "dismissed")) != 1 ||
		len(seasonAlerts(a, "active")) != 2 {
		t.Fatal("snooze and dismiss are per person")
	}
	if pl := grGet(t, b, "/dashboard/planning"); int(pl["alert_count"].(float64)) != 0 {
		t.Fatalf("a snoozed or dismissed alert left the dashboard: %v", pl["alerts"])
	}
	a.c.Do(t, http.MethodPatch, "/budget-alerts/"+bal[0]["id"].(string), map[string]any{"status": "dismissed"}).Expect(t, http.StatusNotFound)
	statuses := map[string]bool{}
	for _, x := range grGet(t, b, "/gift-register/seasons/"+sid)["alerts"].([]any) {
		statuses[x.(map[string]any)["status"].(string)] = true
	}
	if len(statuses) != 2 || !statuses["snoozed"] || !statuses["dismissed"] {
		t.Fatalf("the season page shows your own alert status: %v", statuses)
	}
	// Raising the budget clears the alerts it no longer reaches.
	sd = a.c.Do(t, http.MethodPatch, "/gift-register/seasons/"+sid, map[string]any{"version": sd["version"],
		"budgets": []map[string]any{{"currency": "INR", "amount": "100000"}}}).Expect(t, http.StatusOK).Data()
	if len(sd["alerts"].([]any)) != 0 || len(seasonAlerts(a, "")) != 0 {
		t.Fatalf("alerts after raising the budget: %v", sd["alerts"])
	}
	s.RunJobs(t)
	if len(seasonAlerts(b, "")) != 0 || workerCount(t, s, `select count(*) from budget_alerts where gift_season_id = $1`, sid) != 0 {
		t.Fatal("the worker clears the co-editor's stale alerts")
	}
	// Lowering it again raises them again; a removed co-editor stops seeing
	// them at once and the worker removes their rows.
	a.c.Do(t, http.MethodPatch, "/gift-register/seasons/"+sid, map[string]any{"version": sd["version"],
		"budgets": []map[string]any{{"currency": "INR", "amount": "10000"}}}).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if len(seasonAlerts(b, "")) != 2 || len(seasonAlerts(a, "")) != 2 {
		t.Fatal("raised again after the budget went back down")
	}
	reg := grGet(t, a, "/gift-register")
	a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/co-editor?version=%v", reg["version"]), nil).Expect(t, http.StatusOK)
	if len(seasonAlerts(b, "")) != 0 {
		t.Fatal("a removed co-editor still sees the season alerts")
	}
	if pl := grGet(t, b, "/dashboard/planning"); int(pl["alert_count"].(float64)) != 0 {
		t.Fatal("a removed co-editor still sees season alerts on the dashboard")
	}
	s.RunJobs(t)
	if n := workerCount(t, s, `select count(*) from budget_alerts where gift_season_id = $1 and user_id = $2`, sid, b.id); n != 0 {
		t.Fatalf("the removed co-editor's alert rows: %d", n)
	}
}

// Nobody outside the owner and the co-editor sees any part of the
// register; the co-editor (a friend, one at most) edits everything,
// entries show who added them, removal ends access at once and leaves
// their entries as added by a former editor; the owner-only reminder 3
// days ahead; export and account deletion.
func TestGiftRegisterCoEditorPrivacyRemindersAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { s.Svcs.GiftRegister.Now, s.WorkerSvcs.GiftRegister.Now = nil, nil })
	a, b, c := lbNew(t, s, "grRegOwner"), lbNew(t, s, "grRegCo"), lbNew(t, s, "grStranger")
	lbFriends(t, a, b)
	lbFriends(t, a, c)
	today := grToday()
	fam := grFamily(t, a, map[string]any{"name": "Iyer family", "notes": "private note"})
	ev := grEvent(t, a, map[string]any{"title": "Iyer housewarming", "event_type": "housewarming", "event_date": today.AddDate(0, 0, 3).Format(day),
		"side": "theirs", "host_family_id": fam["id"], "planned_amount": "1100"})
	gift := grPost(t, a, "/gift-register/gifts", map[string]any{"direction": "received", "family_id": fam["id"], "amount": "501"}, http.StatusCreated).Data()
	season := grPost(t, a, "/gift-register/seasons", map[string]any{"name": "Diwali", "starts_on": today.Format(day), "ends_on": today.AddDate(0, 1, 0).Format(day),
		"budgets": []map[string]any{}}, http.StatusCreated).Data()
	regID := fam["register_id"].(string)
	ours := grEvent(t, a, map[string]any{"title": "Our puja", "event_type": "festival", "event_date": today.Format(day), "side": "ours"})

	paths := []string{"/gift-register/families/" + fam["id"].(string), "/gift-register/events/" + ev["id"].(string), "/gift-register/gifts/" + gift["id"].(string),
		"/gift-register/seasons/" + season["id"].(string), "/gift-register?register_id=" + regID, "/gift-register/families?register_id=" + regID,
		"/gift-register/events?register_id=" + regID, "/gift-register/gifts?register_id=" + regID, "/gift-register/seasons?register_id=" + regID,
		"/gift-register/events/" + ours["id"].(string) + "/envelopes", "/gift-register/suggestion?family_id=" + fam["id"].(string),
		"/gift-register/export?format=csv&register_id=" + regID}
	hidden := func(u lbUser) {
		t.Helper()
		for _, p := range paths {
			if r := u.c.Do(t, http.MethodGet, p, nil); r.Status != http.StatusNotFound {
				t.Fatalf("%s sees %s: %d", u.name, p, r.Status)
			}
		}
		u.c.Do(t, http.MethodPatch, "/gift-register/families/"+fam["id"].(string), map[string]any{"version": 1, "name": "x"}).Expect(t, http.StatusNotFound)
		u.c.Do(t, http.MethodPost, "/gift-register/gifts", map[string]any{"register_id": regID, "direction": "given", "family_id": fam["id"], "amount": "1"},
			"Idempotency-Key", grKey()).Expect(t, http.StatusNotFound)
		if sr := grGet(t, u, "/search?q=Iyer"); len(sr["gift_families"].([]any))+len(sr["gift_events"].([]any)) != 0 {
			t.Fatalf("%s finds the register in search", u.name)
		}
		cal := u.c.Do(t, http.MethodGet, "/calendar", nil).Expect(t, http.StatusOK).List()
		if strings.Contains(fmt.Sprint(cal), ev["id"].(string)) {
			t.Fatalf("%s sees the event on the calendar", u.name)
		}
	}
	hidden(b)
	hidden(c)

	// One co-editor, a friend.
	reg := grGet(t, a, "/gift-register")
	if r := a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": reg["version"], "user_id": uuid.NewString()}); r.Status != http.StatusUnprocessableEntity ||
		lbDetailCode(r) != "co_editor_must_be_friend" {
		t.Fatalf("not a friend: %d %s", r.Status, r.Raw)
	}
	reg = grShare(t, a, b)
	if reg["co_editor"].(map[string]any)["user_id"] != b.id {
		t.Fatalf("co-editor: %v", reg["co_editor"])
	}
	if r := a.c.Do(t, http.MethodPut, "/gift-register/co-editor", map[string]any{"version": reg["version"], "user_id": c.id}); r.Status != http.StatusConflict ||
		lbDetailCode(r) != "co_editor_exists" {
		t.Fatalf("second co-editor: %d %s", r.Status, r.Raw)
	}
	regs := b.c.Do(t, http.MethodGet, "/gift-register/registers", nil).Expect(t, http.StatusOK).List()
	if len(regs) != 2 || regs[1].(map[string]any)["id"] != regID || regs[1].(map[string]any)["role"] != "co_editor" {
		t.Fatalf("b's registers: %v", regs)
	}
	for _, p := range paths {
		b.c.Do(t, http.MethodGet, p, nil).Expect(t, http.StatusOK)
	}
	hidden(c)
	// The co-editor edits: a gift and the rule; entries show who added them.
	bg := grPost(t, b, "/gift-register/gifts", map[string]any{"register_id": regID, "direction": "given", "family_id": fam["id"], "amount": "1101",
		"note": "from both of us"}, http.StatusCreated).Data()
	if bg["added_by"].(map[string]any)["kind"] != "you" {
		t.Fatalf("b sees: %v", bg["added_by"])
	}
	ag := grGet(t, a, "/gift-register/gifts/"+bg["id"].(string))
	if ab := ag["added_by"].(map[string]any); ab["kind"] != "co_editor" || ab["display_name"] != "Test grRegCo" {
		t.Fatalf("a sees: %v", ab)
	}
	if og := grGet(t, b, "/gift-register/gifts/"+gift["id"].(string)); og["added_by"].(map[string]any)["kind"] != "owner" {
		t.Fatalf("b sees the owner's entry as: %v", og["added_by"])
	}
	rb := grGet(t, b, "/gift-register?register_id="+regID)
	b.c.Do(t, http.MethodPatch, "/gift-register", map[string]any{"register_id": regID, "version": rb["version"], "rule": map[string]any{"kind": "average", "percent": 0,
		"shagun_rounding": false}}).
		Expect(t, http.StatusOK)
	b.c.Do(t, http.MethodDelete, "/gift-register/co-editor?version=1", nil).Expect(t, http.StatusNotFound) // b's own register has none

	// The owner-only reminder, 3 days ahead, once.
	s.WorkerSvcs.GiftRegister.Now = func() time.Time { return time.Now() }
	if err := s.WorkerSvcs.GiftRegister.Reminders(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.WorkerSvcs.GiftRegister.Reminders(context.Background()); err != nil {
		t.Fatal(err)
	}
	n := grNotes(t, a, "gift_event_soon")
	if len(n) != 1 || n[0]["title"] != giftregister.TitleEventSoon || strings.Contains(fmt.Sprint(n[0]), "Iyer") || strings.Contains(fmt.Sprint(n[0]), "1100") {
		t.Fatalf("reminder: %v", n)
	}
	if len(grNotes(t, b, "gift_event_soon")) != 0 {
		t.Fatal("the co-editor got the owner's reminder")
	}

	// Removing the co-editor ends access at once; their entry stays.
	reg = grGet(t, a, "/gift-register")
	a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/co-editor?version=%v", reg["version"]), nil).Expect(t, http.StatusOK)
	hidden(b)
	if ag = grGet(t, a, "/gift-register/gifts/"+bg["id"].(string)); ag["added_by"].(map[string]any)["kind"] != "former_editor" || ag["added_by"].(map[string]any)["user_id"] != nil {
		t.Fatalf("after removal: %v", ag["added_by"])
	}

	// Leaving: invited and accepted again, then the co-editor leaves; access
	// ends in that request (no worker involved).
	grShare(t, a, b)
	if r := a.c.Do(t, http.MethodPost, "/gift-register/registers/"+regID+"/leave", nil); lbDetailCode(r) != "owner_cannot_leave" {
		t.Fatalf("owner leave: %s", r.Raw)
	}
	b.c.Do(t, http.MethodPost, "/gift-register/registers/"+regID+"/leave", nil).Expect(t, http.StatusOK)
	hidden(b)
	if reg = grGet(t, a, "/gift-register"); reg["co_editor"] != nil {
		t.Fatalf("after leaving: %v", reg["co_editor"])
	}

	// Export: the owner's register, as its own sections.
	grPost(t, b, "/gift-register/families", map[string]any{"name": "Zqbfamily"}, http.StatusCreated)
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
	for _, sec := range []string{"gift_register", "gift_families", "gift_events", "gifts", "gift_envelope_counts", "gift_seasons",
		"gift_register_invitations"} {
		if _, ok := files[sec+".json"]; !ok {
			t.Errorf("export misses %s", sec)
		}
	}
	var gifts []map[string]any
	_ = json.Unmarshal([]byte(files["gifts.json"]), &gifts)
	if len(gifts) != 2 || !strings.Contains(files["gift_families.json"], "private note") || strings.Contains(strings.Join(func() []string {
		var v []string
		for _, x := range files {
			v = append(v, x)
		}
		return v
	}(), "\n"), "Zqbfamily") {
		t.Fatalf("export content: %d gifts", len(gifts))
	}

	// The co-editor deletes their account: their entry stays with the owner.
	grShare(t, a, b)
	del := func(u lbUser) {
		id := uuid.MustParse(u.id)
		s.Env.ExecWorker(t, `insert into account_deletion_requests (user_id, status, scheduled_for) values ($1, 'scheduled', now() - interval '1 minute')`, id)
		s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'gr-due-' || gen_random_uuid())`)
		s.RunJobs(t)
		s.RunJobs(t)
	}
	del(b)
	if n := workerCount(t, s, `select count(*) from gift_registers where owner_user_id = $1 or co_editor_user_id = $1`, b.id); n != 0 {
		t.Fatalf("the deleted co-editor still has registers: %d", n)
	}
	if ag = grGet(t, a, "/gift-register/gifts/"+bg["id"].(string)); ag["added_by"].(map[string]any)["kind"] != "former_editor" {
		t.Fatalf("after the co-editor's deletion: %v", ag["added_by"])
	}
	// The owner deletes theirs: every private record goes.
	del(a)
	for _, q := range []string{`select count(*) from gift_registers where id = $1`, `select count(*) from gift_families where register_id = $1`,
		`select count(*) from gift_events where register_id = $1`, `select count(*) from gifts where register_id = $1`,
		`select count(*) from gift_seasons where register_id = $1`} {
		if n := workerCount(t, s, q, regID); n != 0 {
			t.Fatalf("left after deletion (%s): %d", q, n)
		}
	}
}

// Lend & Borrow: forgiving records a gift given on the lender's register,
// linked both ways; it can be skipped.
func TestGiftRegisterLendBorrowForgivenessCreatesALinkedGift(t *testing.T) {
	s := apitest.New(t, nil)
	a := lbNew(t, s, "grLender")
	iou := lbCreate(t, a, map[string]any{"direction": "lent", "counterpart_name": "Ravi Kumar", "amount": "1000", "currency": "INR"})
	id := iou["id"].(string)
	d := lbAct(t, a, id, "forgive", map[string]any{"version": lbVersion(lbGet(t, a, id)), "amount": "300"}, http.StatusOK).Data()
	f := d["forgiven"].([]any)[0].(map[string]any)
	gid, ok := f["gift_record_id"].(string)
	if !ok {
		t.Fatalf("no gift recorded: %v", f)
	}
	g := grGet(t, a, "/gift-register/gifts/"+gid)
	if g["direction"] != "given" || g["source"] != "lend_borrow_forgiveness" || g["iou_forgiveness_id"] != f["id"] || grMinor(g["amount"]) != 30000 ||
		g["family"].(map[string]any)["name"] != "Ravi Kumar" {
		t.Fatalf("gift: %v", g)
	}
	if n := workerCount(t, s, `select count(*) from iou_forgivenesses where id = $1 and gift_record_id = $2`, f["id"], gid); n != 1 {
		t.Fatal("the forgiveness does not point at the gift")
	}
	// Skipped on request; the next recorded one reuses the card.
	d = lbAct(t, a, id, "forgive", map[string]any{"version": lbVersion(lbGet(t, a, id)), "amount": "100", "record_as_gift": false}, http.StatusOK).Data()
	if fr := d["forgiven"].([]any)[0].(map[string]any); fr["gift_record_id"] != nil {
		t.Fatalf("recorded although skipped: %v", fr)
	}
	d = lbAct(t, a, id, "forgive", map[string]any{"version": lbVersion(lbGet(t, a, id))}, http.StatusOK).Data()
	if d["status"] != "forgiven" {
		t.Fatalf("status: %v", d["status"])
	}
	fams := a.c.Do(t, http.MethodGet, "/gift-register/families", nil).Expect(t, http.StatusOK).List()
	if len(fams) != 1 || fams[0].(map[string]any)["gift_count"].(float64) != 2 {
		t.Fatalf("cards: %v", fams)
	}
	// Voiding the gift keeps it (history is kept) and both links; it just
	// stops counting.
	vg := a.c.Do(t, http.MethodDelete, fmt.Sprintf("/gift-register/gifts/%s?version=%v", gid, g["version"]), nil).Expect(t, http.StatusOK).Data()
	if vg["voided"] != true || vg["iou_forgiveness_id"] != f["id"] {
		t.Fatalf("voided: %v", vg)
	}
	if n := workerCount(t, s, `select count(*) from iou_forgivenesses where gift_record_id = $1`, gid); n != 1 {
		t.Fatal("voiding the gift dropped the forgiveness link")
	}
	if fams = a.c.Do(t, http.MethodGet, "/gift-register/families", nil).Expect(t, http.StatusOK).List(); fams[0].(map[string]any)["gift_count"].(float64) != 1 {
		t.Fatalf("a voided gift still counts on the card: %v", fams)
	}
}
