package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/apitest"
)

// Money Map audit fixes (docs/PENDING_FEATURE.md §8, ADR-054): batched
// scans and review reminders, masking in every copy, the "two contacts
// must both ask" fallback, the export as a contact, and the remaining API
// coverage (live pulls, check-in channels, deny with 2FA, versions, limits,
// secrets on requests and edits, the recurring decision).

func mmResetClock(t *testing.T, s *apitest.Server) {
	t.Cleanup(func() { s.Svcs.MoneyMap.Now, s.WorkerSvcs.MoneyMap.Now = nil, nil })
}

func mmRules2(t *testing.T, u lbUser) map[string]any { return mmHome(t, u)["rules"].(map[string]any) }

func mmCount(t *testing.T, s *apitest.Server, q string, args ...any) int {
	t.Helper()
	ctx := context.Background()
	var n int
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q, args...).Scan(&n) }); err != nil {
		t.Fatal(err)
	}
	return n
}

func mmNoticeCount(t *testing.T, u lbUser, title string) int {
	t.Helper()
	n := 0
	for _, x := range mmNotices(t, u) {
		if x == title {
			n++
		}
	}
	return n
}

// mmExport runs the data export for u and returns its files by name.
func mmExport(t *testing.T, s *apitest.Server, u lbUser) map[string]string {
	t.Helper()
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
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(b)
	}
	return files
}

// Gap 4: the hourly scan reaches every map, batch after batch (a keyset
// cursor), not only the first batch. A batch of 2 with 5 maps due needs 3
// batches; a scan that stopped after one batch would leave 3 of them.
func TestMoneyMapScanBatches(t *testing.T) {
	s := apitest.New(t, nil)
	mmResetClock(t, s)
	s.WorkerSvcs.MoneyMap.ScanBatch = 2
	t0 := time.Now().UTC()
	mmClock(s, t0)
	var owners []lbUser
	for i := 0; i < 5; i++ {
		u := lbNew(t, s, "MapBatch"+string(rune('A'+i)))
		mmStart(t, u)
		mmRules(t, u, nil)
		owners = append(owners, u)
	}
	mmScan(t, s, t0.Add(31*24*time.Hour))
	for _, u := range owners {
		if st := mmState(t, u); st != "check_in_pending" {
			t.Fatalf("%s was not reached by the scan: %s", u.name, st)
		}
		mmHasNotice(t, u, "Are you okay? Tap to confirm it's you.")
	}
	// The next batches continue the same way (attempt 2 for everyone).
	mmScan(t, s, t0.Add(36*24*time.Hour+time.Hour))
	for _, u := range owners {
		if n := mmHome(t, u)["release"].(map[string]any)["check_ins_sent"].(float64); n != 2 {
			t.Fatalf("%s: check-ins %v", u.name, n)
		}
	}
}

// Gap 5: review reminders are selected in SQL (due and not yet reminded),
// in batches, so maps already reminded never fill a batch and stall the
// others; a second run sends nothing new.
func TestMoneyMapReviewRemindersBatched(t *testing.T) {
	s := apitest.New(t, nil)
	s.WorkerSvcs.MoneyMap.ReviewBatch = 2
	var reminded, due []lbUser
	for i := 0; i < 7; i++ {
		u := lbNew(t, s, "MapReview"+string(rune('A'+i)))
		mmStart(t, u)
		s.Env.ExecWorker(t, `update money_maps set last_reviewed_at = now() - interval '7 months' where user_id = $1`, u.id)
		if i < 3 {
			// Already reminded in this review period (before the fix these came back every day).
			s.Env.ExecWorker(t, `update money_maps set review_reminded_at = now() - interval '1 day' where user_id = $1`, u.id)
			reminded = append(reminded, u)
		} else {
			due = append(due, u)
		}
	}
	notReviewed := lbNew(t, s, "MapReviewFresh")
	mmStart(t, notReviewed)
	ctx := context.Background()
	for run := 0; run < 2; run++ {
		if err := s.WorkerSvcs.MoneyMap.ReviewReminders(ctx); err != nil {
			t.Fatal(err)
		}
		s.RunJobs(t)
	}
	for _, u := range due {
		if n := mmNoticeCount(t, u, "Review your Money Map."); n != 1 {
			t.Fatalf("%s: %d review reminders, want exactly 1", u.name, n)
		}
	}
	for _, u := range append(reminded, notReviewed) {
		if n := mmNoticeCount(t, u, "Review your Money Map."); n != 0 {
			t.Fatalf("%s: reminded again (%d)", u.name, n)
		}
	}
	if n := mmCount(t, s, `select count(*) from money_maps where last_reviewed_at < now() - interval '6 months'
		and (review_reminded_at is null or review_reminded_at < last_reviewed_at + interval '6 months')`); n != 0 {
		t.Fatalf("%d due maps left unreminded", n)
	}
	// Reviewing starts a new period: no reminder until six months later.
	u := due[0]
	u.c.Do(t, http.MethodPost, "/money-map/review", map[string]any{"version": mmVersion(t, u)}).Expect(t, http.StatusOK)
	if err := s.WorkerSvcs.MoneyMap.ReviewReminders(ctx); err != nil {
		t.Fatal(err)
	}
	s.RunJobs(t)
	if n := mmNoticeCount(t, u, "Review your Money Map."); n != 1 {
		t.Fatalf("reviewed map reminded again: %d", n)
	}
}

// Gap 6: records pulled from Montra are not checked for secrets where they
// are saved, so every preview, snapshot and PDF masks matching text (a
// number keeps its last 4) and the owner's preview says so.
func TestMoneyMapMasksPulledRecords(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "MapMask"), lbNew(t, s, "MapMaskC")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	const full = "30012345678901"
	acct := createAccount(t, owner.c, map[string]any{"name": "SBI " + full, "account_type": "savings", "currency": "INR",
		"opening_balance": "0", "institution_label": "SBI"})["id"].(string)
	mmEntry(t, owner, map[string]any{"section": "accounts", "source_type": "account", "source_id": acct, "fields": map[string]any{"nominee": "Asha"}})
	mmEntry(t, owner, map[string]any{"section": "people", "fields": map[string]any{"role": "ca", "label": "Ravi", "phone": "+91 98765 43210"}})
	// The owner's own section shows their record as it is.
	sec := owner.c.Do(t, http.MethodGet, "/money-map/sections/accounts", nil).Expect(t, http.StatusOK).Data()
	if sec["entries"].([]any)[0].(map[string]any)["live"].(map[string]any)["name"] != "SBI "+full {
		t.Fatal("the owner's own view is not masked")
	}
	cid := mmAddContact(t, owner, contact, "accounts", "people")["id"].(string)
	mmAccept(t, contact, cid)
	check := func(what string, doc map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(doc)
		if strings.Contains(string(raw), full) || !strings.Contains(string(raw), "SBI ••••8901") {
			t.Fatalf("%s is not masked: %s", what, raw)
		}
		if !strings.Contains(string(raw), "+91 98765 43210") {
			t.Fatalf("%s masked a phone number: %s", what, raw)
		}
		if doc["masked"] != true {
			t.Fatalf("%s: masked = %v", what, doc["masked"])
		}
		for _, x := range doc["sections"].([]any) {
			m := x.(map[string]any)
			if want := m["key"] == "accounts"; m["masked"] != want {
				t.Fatalf("%s: section %s masked = %v", what, m["key"], m["masked"])
			}
		}
	}
	check("preview", owner.c.Do(t, http.MethodGet, "/money-map/contacts/"+cid+"/preview", nil).Expect(t, http.StatusOK).Data())
	snap := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	check("snapshot", contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data())
	pr := contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusOK)
	text := pdfText(t, pr.Raw)
	if strings.Contains(strings.ReplaceAll(text, " ", ""), full) || !strings.Contains(text, "8901") {
		t.Fatalf("pdf is not masked: %q", text)
	}
	// A copy whose sections hold nothing secret says nothing was masked.
	cv := mmHome(t, owner)["contacts"].([]any)[0].(map[string]any)["version"]
	owner.c.Do(t, http.MethodPatch, "/money-map/contacts/"+cid, map[string]any{"version": cv, "sections": []string{"people"}}).Expect(t, http.StatusOK)
	if p := owner.c.Do(t, http.MethodGet, "/money-map/contacts/"+cid+"/preview", nil).Expect(t, http.StatusOK).Data(); p["masked"] != false {
		t.Fatalf("nothing to mask: %v", p["masked"])
	}
}

// Gap 11: "two contacts must both ask" never gets stuck. When fewer than
// two contacts remain (the owner removes one, one declines, or one leaves
// otherwise), who can ask switches to any one contact and the owner is
// told; a request already made then starts the waiting period.
func TestMoneyMapTwoContactsFallBackToAnyOne(t *testing.T) {
	s := apitest.New(t, nil)
	mmResetClock(t, s)
	const changed = "Who can ask for your Money Map changed."

	// 1. The owner removes one of two contacts.
	owner, a, b := lbNew(t, s, "MapFall"), lbNew(t, s, "MapFallA"), lbNew(t, s, "MapFallB")
	lbFriends(t, owner, a)
	lbFriends(t, owner, b)
	mmStart(t, owner)
	ca := mmAddContact(t, owner, a, "accounts")["id"].(string)
	cb := mmAddContact(t, owner, b, "accounts")["id"].(string)
	mmAccept(t, a, ca)
	mmAccept(t, b, cb)
	mmRules(t, owner, map[string]any{"request_mode": "two_required"})
	var bv any
	for _, c := range mmHome(t, owner)["contacts"].([]any) {
		if c.(map[string]any)["id"] == cb {
			bv = c.(map[string]any)["version"]
		}
	}
	owner.c.Do(t, http.MethodDelete, "/money-map/contacts/"+cb+"?version="+mmNum(bv), nil).Expect(t, http.StatusOK)
	if m := mmRules2(t, owner)["request_mode"]; m != "any_one" {
		t.Fatalf("after removal: %v", m)
	}
	s.RunJobs(t)
	mmHasNotice(t, owner, changed)
	if n := mmCount(t, s, `select count(*) from audit_events where user_id = $1 and action = 'request_mode_changed'`, owner.id); n != 1 {
		t.Fatalf("audited: %d", n)
	}

	// 2. A contact who leaves without the owner (account deleted, blocked):
	// the next scan falls back.
	cb2 := mmAddContact(t, owner, b, "accounts")["id"].(string)
	mmAccept(t, b, cb2)
	mmRules(t, owner, map[string]any{"request_mode": "two_required"})
	s.Env.ExecWorker(t, `update money_map_contacts set status = 'removed', removed_at = now() where id = $1`, cb2)
	mmScan(t, s, time.Now().UTC())
	if m := mmRules2(t, owner)["request_mode"]; m != "any_one" {
		t.Fatalf("after the scan: %v", m)
	}

	// 3. A contact declines while the other has already asked: the request
	// now suffices, the waiting period starts and the map is released.
	o2, a2, b2 := lbNew(t, s, "MapFall2"), lbNew(t, s, "MapFall2A"), lbNew(t, s, "MapFall2B")
	lbFriends(t, o2, a2)
	lbFriends(t, o2, b2)
	t0 := time.Now().UTC()
	mmClock(s, t0)
	mmStart(t, o2)
	mmEntry(t, o2, map[string]any{"section": "accounts", "fields": map[string]any{"label": "Savings"}})
	ca2 := mmAddContact(t, o2, a2, "accounts")["id"].(string)
	cb3 := mmAddContact(t, o2, b2, "accounts")["id"].(string) // stays invited
	mmAccept(t, a2, ca2)
	mmRules(t, o2, map[string]any{"request_mode": "two_required", "waiting_days": 3})
	at := mmToRequestable(t, s, o2, t0)
	mmRequest(t, a2, ca2, "").Expect(t, http.StatusOK)
	if mmState(t, o2) != "contact_may_request" {
		t.Fatal("one of two asked")
	}
	p := mmFor(t, b2, o2)
	b2.c.Do(t, http.MethodPost, "/money-map/trusted/"+cb3+"/decline", map[string]any{"version": p["version"]}).Expect(t, http.StatusOK)
	s.RunJobs(t)
	h := mmHome(t, o2)
	if h["rules"].(map[string]any)["request_mode"] != "any_one" || h["release"].(map[string]any)["state"] != "waiting_period" {
		t.Fatalf("after the decline: %v %v", h["rules"], h["release"])
	}
	mmHasNotice(t, o2, changed)
	mmScan(t, s, at.Add(3*24*time.Hour+time.Hour))
	if mmState(t, o2) != "released" || mmFor(t, a2, o2)["snapshot_id"] == nil {
		t.Fatalf("released to the remaining contact: %s", mmState(t, o2))
	}
}

// Gap 34 and the export read-back: the owner's export holds their map;
// a contact's export holds the requests they made (with their own note)
// and their views, never anything of the owner's map.
func TestMoneyMapExportBothSides(t *testing.T) {
	s := apitest.New(t, nil)
	mmResetClock(t, s)
	owner, contact := lbNew(t, s, "MapExport"), lbNew(t, s, "MapExportC")
	lbFriends(t, owner, contact)
	t0 := time.Now().UTC()
	mmClock(s, t0)
	mmStart(t, owner)
	mmEntry(t, owner, map[string]any{"section": "insurance", "fields": map[string]any{"type": "life", "label": "OWNERLABELZQ", "last4": "7788"}})
	owner.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, owner), "letter": "OWNERLETTERZQ"}).Expect(t, http.StatusOK)
	cid := mmAddContact(t, owner, contact, "insurance", "letter")["id"].(string)
	mmAccept(t, contact, cid)
	mmRules(t, owner, nil)
	at := mmToRequestable(t, s, owner, t0)
	mmRequest(t, contact, cid, "He's in hospital").Expect(t, http.StatusOK)
	mmScan(t, s, at.Add(8*24*time.Hour))
	snap := mmFor(t, contact, owner)["snapshot_id"].(string)
	contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK)
	mmClock(s, time.Now().UTC())

	records := func(files map[string]string) map[string][]map[string]any {
		t.Helper()
		var rows []map[string]any
		if err := json.Unmarshal([]byte(files["money_map.json"]), &rows); err != nil {
			t.Fatalf("money_map.json: %v %q", err, files["money_map.json"])
		}
		out := map[string][]map[string]any{}
		for _, r := range rows {
			k := r["record"].(string)
			out[k] = append(out[k], r)
		}
		return out
	}
	of := mmExport(t, s, owner)
	o := records(of)
	if len(o["map"]) != 1 || o["map"][0]["letter"] != "OWNERLETTERZQ" || len(o["entry"]) != 1 || len(o["contact"]) != 1 ||
		len(o["request"]) != 1 || len(o["copy"]) != 1 || len(o["access_log"]) == 0 {
		t.Fatalf("owner export: %s", of["money_map.json"])
	}
	if o["request"][0]["request"].(map[string]any)["note"] != "He's in hospital" || !strings.Contains(of["money_map.json"], "OWNERLABELZQ") {
		t.Fatalf("owner export content: %s", of["money_map.json"])
	}

	cf := mmExport(t, s, contact)
	c := records(cf)
	if len(c["request_as_contact"]) != 1 || len(c["trusted_by"]) != 1 {
		t.Fatalf("contact export: %s", cf["money_map.json"])
	}
	req := c["request_as_contact"][0]["request_as_contact"].(map[string]any)
	if req["note"] != "He's in hospital" || req["owner_user_id"] != owner.id || req["status"] != "released" {
		t.Fatalf("contact request: %v", req)
	}
	viewed := false
	for _, r := range c["access_as_contact"] {
		if r["access_as_contact"].(map[string]any)["action"] == "viewed" {
			viewed = true
		}
	}
	if !viewed {
		t.Fatalf("contact views: %s", cf["money_map.json"])
	}
	all := strings.Join(func() []string {
		var v []string
		for _, x := range cf {
			v = append(v, x)
		}
		return v
	}(), "\n")
	if strings.Contains(all, "OWNERLABELZQ") || strings.Contains(all, "OWNERLETTERZQ") || len(c["entry"]) != 0 || len(c["map"]) != 0 {
		t.Fatal("the contact's export holds the owner's content")
	}
}

// Live pulls of every kind (bills, subscriptions, recurring rules, items,
// IOUs), the Continue / Cancel / Decide later field, and that pulled
// records stay live until the copy.
func TestMoneyMapLivePullsAndDecision(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "MapPull"), lbNew(t, s, "MapPullC")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	acct := createAccount(t, owner.c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	start := time.Now().UTC().AddDate(0, 0, 5).Format("2006-01-02")
	bill := owner.c.Do(t, http.MethodPost, "/bills", map[string]any{"name": "Electricity", "provider_name": "PowerCo", "expected_amount": "1870",
		"frequency": "monthly", "start_date": start, "timezone": "UTC"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	sub := owner.c.Do(t, http.MethodPost, "/subscriptions", map[string]any{"name": "Netflix", "amount": "649.00", "billing_frequency": "monthly",
		"start_date": start, "payment_account_id": acct}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	rule := owner.c.Do(t, http.MethodPost, "/recurring-rules", map[string]any{"kind": "expense", "name": "Gym", "frequency": "monthly",
		"start_date": start, "timezone": "Asia/Kolkata", "local_time": "09:00", "amount": "499.00", "account_id": acct, "auto_post": false},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	item := ownCreate(t, owner.c, map[string]any{"name": "Gold necklace", "price": "90000", "purchased_on": "2025-01-10", "room": "Bedroom"})
	lbCreate(t, owner, map[string]any{"direction": "lent", "counterpart_name": "Rohan", "amount": "5000", "currency": "INR"})
	lbCreate(t, owner, map[string]any{"direction": "borrowed", "counterpart_name": "Meera", "amount": "2000", "currency": "INR"})

	// The pickers list what each section can pull.
	src := func(section string) map[string]bool {
		out := map[string]bool{}
		for _, x := range owner.c.Do(t, http.MethodGet, "/money-map/sources?section="+section, nil).Expect(t, http.StatusOK).List() {
			r := x.(map[string]any)["record"].(map[string]any)
			out[r["kind"].(string)+":"+r["name"].(string)] = true
		}
		return out
	}
	if r := src("recurring"); !r["bill:Electricity"] || !r["subscription:Netflix"] || !r["recurring_rule:Gym"] {
		t.Fatalf("recurring sources: %v", r)
	}
	if v := src("valuables"); !v["owned_item:Gold necklace"] {
		t.Fatalf("valuables sources: %v", v)
	}
	// Pull them; the decision defaults to decide_later and accepts continue and cancel.
	eb := mmEntry(t, owner, map[string]any{"section": "recurring", "source_type": "bill", "source_id": bill["id"], "fields": map[string]any{}})
	if eb["fields"].(map[string]any)["decision"] != "decide_later" || eb["live"].(map[string]any)["name"] != "Electricity" {
		t.Fatalf("bill pull: %v", eb)
	}
	es := mmEntry(t, owner, map[string]any{"section": "recurring", "source_type": "subscription", "source_id": sub["id"],
		"fields": map[string]any{"decision": "cancel", "note": "Cancel it"}})
	mmEntry(t, owner, map[string]any{"section": "recurring", "source_type": "recurring_rule", "source_id": rule["id"],
		"fields": map[string]any{"decision": "continue"}})
	mmEntry(t, owner, map[string]any{"section": "valuables", "source_type": "owned_item", "source_id": item["id"],
		"fields": map[string]any{"location": "Bank locker"}})
	if es["fields"].(map[string]any)["decision"] != "cancel" {
		t.Fatalf("decision: %v", es["fields"])
	}
	r := owner.c.Do(t, http.MethodPatch, "/money-map/entries/"+eb["id"].(string), map[string]any{"version": eb["version"],
		"fields": map[string]any{"decision": "maybe"}})
	if r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("an unknown decision is refused: %d %s", r.Status, r.Raw)
	}
	owner.c.Do(t, http.MethodPatch, "/money-map/entries/"+eb["id"].(string), map[string]any{"version": eb["version"],
		"fields": map[string]any{"decision": "continue"}}).Expect(t, http.StatusOK)
	// A record already in the section answers 409; the picker marks it.
	r = owner.c.Do(t, http.MethodPost, "/money-map/entries", map[string]any{"section": "recurring", "source_type": "bill", "source_id": bill["id"],
		"fields": map[string]any{}}, "Idempotency-Key", key())
	if code, _ := mmCode(r); r.Status != http.StatusConflict || code != "already_in_map" {
		t.Fatalf("already in map: %d %s", r.Status, r.Raw)
	}
	// Live: a renamed bill shows at once; IOUs are included automatically.
	bv := owner.c.Do(t, http.MethodGet, "/bills/"+bill["id"].(string), nil).Expect(t, http.StatusOK).Data()["version"]
	owner.c.Do(t, http.MethodPatch, "/bills/"+bill["id"].(string), map[string]any{"name": "Electricity (BESCOM)", "version": bv}).Expect(t, http.StatusOK)
	names := map[string]string{}
	for _, x := range owner.c.Do(t, http.MethodGet, "/money-map/sections/recurring", nil).Expect(t, http.StatusOK).Data()["entries"].([]any) {
		e := x.(map[string]any)
		names[e["source_type"].(string)] = e["live"].(map[string]any)["name"].(string) + "/" + e["fields"].(map[string]any)["decision"].(string)
	}
	if names["bill"] != "Electricity (BESCOM)/continue" || names["subscription"] != "Netflix/cancel" || names["recurring_rule"] != "Gym/continue" {
		t.Fatalf("live recurring: %v", names)
	}
	owed := owner.c.Do(t, http.MethodGet, "/money-map/sections/owed_to_me", nil).Expect(t, http.StatusOK).Data()["automatic"].([]any)
	owe := owner.c.Do(t, http.MethodGet, "/money-map/sections/liabilities", nil).Expect(t, http.StatusOK).Data()["automatic"].([]any)
	if len(owed) != 1 || owed[0].(map[string]any)["name"] != "Rohan" || len(owe) != 1 || owe[0].(map[string]any)["direction"] != "i_owe" {
		t.Fatalf("IOUs: %v / %v", owed, owe)
	}
	val := owner.c.Do(t, http.MethodGet, "/money-map/sections/valuables", nil).Expect(t, http.StatusOK).Data()["entries"].([]any)
	if len(val) != 1 || val[0].(map[string]any)["live"].(map[string]any)["name"] != "Gold necklace" {
		t.Fatalf("items: %v", val)
	}
	// The copy holds the decisions and the live records as they are now.
	cid := mmAddContact(t, owner, contact, "recurring", "valuables", "owed_to_me", "liabilities")["id"].(string)
	mmAccept(t, contact, cid)
	snap := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	raw, _ := json.Marshal(contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data())
	for _, want := range []string{"Electricity (BESCOM)", "Netflix", "Gym", "Gold necklace", "Rohan", "Meera", `"decision":"cancel"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("copy misses %s: %s", want, raw)
		}
	}
	text := pdfText(t, contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusOK).Raw)
	if !strings.Contains(text, "Decision") || !strings.Contains(text, "Netflix") {
		t.Fatalf("pdf decisions: %q", text)
	}
}

// Every check-in goes out by email, push and in-app.
func TestMoneyMapCheckInChannels(t *testing.T) {
	s := apitest.New(t, nil)
	mmResetClock(t, s)
	fakeFCM(t, s)
	_, ts, _ := webPushServer(t, s)
	owner := lbNew(t, s, "MapChannels")
	owner.c.Do(t, http.MethodPost, "/me/push-endpoints", map[string]any{"kind": "fcm", "token": "fcm-registration-token-money-map", "device_label": "Phone"}).
		Expect(t, http.StatusCreated)
	owner.c.Do(t, http.MethodPost, "/me/push-endpoints", webPushBody("Laptop", ts.URL+"/push/map")).Expect(t, http.StatusCreated)
	t0 := time.Now().UTC()
	mmClock(s, t0)
	mmStart(t, owner)
	mmRules(t, owner, nil)
	mmScan(t, s, t0.Add(31*24*time.Hour))
	ctx := context.Background()
	var channels []string
	var inApp bool
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select n.archived_at is null, coalesce(array_agg(d.channel order by d.channel) filter (where d.channel is not null), '{}')
			from notifications n left join notification_deliveries d on d.notification_id = n.id
			where n.user_id = $1 and n.event_type = 'money_map_check_in' group by n.id`, owner.id).Scan(&inApp, &channels)
	}); err != nil {
		t.Fatal(err)
	}
	if !inApp || strings.Join(channels, ",") != "email,push,web_push" {
		t.Fatalf("check-in channels: in-app %v, %v", inApp, channels)
	}
	mmHasNotice(t, owner, "Are you okay? Tap to confirm it's you.")
}

// Deny needs a recent re-authentication with two-step verification when it
// is on: a password alone is not enough.
func TestMoneyMapDenyWithTwoStep(t *testing.T) {
	s := apitest.New(t, nil)
	mmResetClock(t, s)
	owner, contact := lbNew(t, s, "MapDeny2fa"), lbNew(t, s, "MapDeny2faC")
	lbFriends(t, owner, contact)
	owner.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	setup := owner.c.Do(t, http.MethodPost, "/me/mfa/totp/setup", nil).Expect(t, http.StatusOK).Data()
	act := owner.c.Do(t, http.MethodPost, "/me/mfa/totp/activate", map[string]any{"code": totpCode(t, setup["secret"].(string), time.Now())}).
		Expect(t, http.StatusOK).Data()
	codes := act["recovery_codes"].([]any)
	t0 := time.Now().UTC()
	mmClock(s, t0)
	mmStart(t, owner)
	cid := mmAddContact(t, owner, contact, "accounts")["id"].(string)
	mmAccept(t, contact, cid)
	mmRules(t, owner, nil)
	mmToRequestable(t, s, owner, t0)
	mmRequest(t, contact, cid, "").Expect(t, http.StatusOK)
	req := mmHome(t, owner)["pending_requests"].([]any)[0].(map[string]any)["id"].(string)
	mmReauthAge(t, s, owner)
	if r := owner.c.Do(t, http.MethodPost, "/money-map/requests/"+req+"/deny", nil); r.ErrorCode() != "REAUTH_REQUIRED" {
		t.Fatalf("deny needs re-auth: %d %s", r.Status, r.Raw)
	}
	if r := owner.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}); r.ErrorCode() != "MFA_REQUIRED" {
		t.Fatalf("a password alone with 2FA on: %d %s", r.Status, r.Raw)
	}
	if r := owner.c.Do(t, http.MethodPost, "/money-map/requests/"+req+"/deny", nil); r.ErrorCode() != "REAUTH_REQUIRED" {
		t.Fatalf("still not re-authenticated: %d %s", r.Status, r.Raw)
	}
	owner.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password, "recovery_code": codes[0]}).
		Expect(t, http.StatusOK)
	owner.c.Do(t, http.MethodPost, "/money-map/requests/"+req+"/deny", nil).Expect(t, http.StatusOK)
	if mmState(t, owner) != "active_owner" {
		t.Fatal("denied")
	}
	s.RunJobs(t)
	mmHasNotice(t, contact, "Access to Test MapDeny2fa's Money Map was not released.")
}

// Versions, the contact limit and secrets on a request note and on PATCH.
func TestMoneyMapVersionsLimitsAndSecrets(t *testing.T) {
	s := apitest.New(t, nil)
	mmResetClock(t, s)
	owner := lbNew(t, s, "MapLimits")
	var friends []lbUser
	for i := 0; i < 4; i++ {
		f := lbNew(t, s, "MapLimitsF"+string(rune('A'+i)))
		lbFriends(t, owner, f)
		friends = append(friends, f)
	}
	t0 := time.Now().UTC()
	mmClock(s, t0)
	mmStart(t, owner)
	// VERSION_CONFLICT on entries, the map and contacts.
	e := mmEntry(t, owner, map[string]any{"section": "accounts", "fields": map[string]any{"label": "Savings"}})
	owner.c.Do(t, http.MethodPatch, "/money-map/entries/"+e["id"].(string), map[string]any{"version": e["version"],
		"fields": map[string]any{"label": "Savings at SBI"}}).Expect(t, http.StatusOK)
	for _, r := range []*apitest.Response{
		owner.c.Do(t, http.MethodPatch, "/money-map/entries/"+e["id"].(string), map[string]any{"version": e["version"], "fields": map[string]any{"label": "x"}}),
		owner.c.Do(t, http.MethodDelete, "/money-map/entries/"+e["id"].(string)+"?version="+mmNum(e["version"]), nil),
		owner.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, owner) + 3, "letter": "x"}),
		owner.c.Do(t, http.MethodPatch, "/money-map/sections/people", map[string]any{"version": mmVersion(t, owner) + 5, "relevant": false}),
	} {
		if r.Status != http.StatusConflict || r.ErrorCode() != "VERSION_CONFLICT" {
			t.Fatalf("stale write: %d %s", r.Status, r.Raw)
		}
	}
	// Secrets on PATCH are refused on the field; the stored entry is unchanged.
	cur := owner.c.Do(t, http.MethodGet, "/money-map/sections/accounts", nil).Expect(t, http.StatusOK).Data()["entries"].([]any)[0].(map[string]any)
	for field, value := range map[string]string{"note": "LIC 123456789", "label": "Call 9876543210", "institution": "password: hunter22"} {
		r := owner.c.Do(t, http.MethodPatch, "/money-map/entries/"+e["id"].(string), map[string]any{"version": cur["version"],
			"fields": map[string]any{"label": "Savings", field: value}})
		if c, f := mmCode(r); r.Status != http.StatusUnprocessableEntity || c != "contains_secret" || f != "body.fields."+field {
			t.Fatalf("PATCH %s=%q: %d %s", field, value, r.Status, r.Raw)
		}
	}
	// A phone field takes + and the country code or 10 digits; 11 digits answer invalid_phone.
	r := owner.c.Do(t, http.MethodPost, "/money-map/entries", map[string]any{"section": "people", "fields": map[string]any{"role": "ca",
		"label": "Ravi", "phone": "022-2345 6789"}}, "Idempotency-Key", key())
	if c, f := mmCode(r); c != "invalid_phone" || f != "body.fields.phone" {
		t.Fatalf("11-digit phone: %s", r.Raw)
	}
	mmEntry(t, owner, map[string]any{"section": "people", "fields": map[string]any{"role": "ca", "label": "Ravi", "phone": "+91 22 2345 6789"}})
	mmEntry(t, owner, map[string]any{"section": "people", "fields": map[string]any{"role": "lawyer", "label": "Neha", "phone": "9876543210"}})
	// Three contacts at most: the fourth is refused.
	var cids []string
	for _, f := range friends[:3] {
		cids = append(cids, mmAddContact(t, owner, f, "accounts")["id"].(string))
	}
	r = owner.c.Do(t, http.MethodPost, "/money-map/contacts", map[string]any{"user_id": friends[3].id, "sections": []string{"accounts"}},
		"Idempotency-Key", key())
	if c, _ := mmCode(r); r.Status != http.StatusUnprocessableEntity || c != "contact_limit_reached" {
		t.Fatalf("fourth contact: %d %s", r.Status, r.Raw)
	}
	stale := mmHome(t, owner)["contacts"].([]any)[0].(map[string]any)
	owner.c.Do(t, http.MethodPatch, "/money-map/contacts/"+cids[0], map[string]any{"version": stale["version"], "sections": []string{"people"}}).
		Expect(t, http.StatusOK)
	if r := owner.c.Do(t, http.MethodPatch, "/money-map/contacts/"+cids[0], map[string]any{"version": stale["version"],
		"sections": []string{"letter"}}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale contact change: %d %s", r.Status, r.Raw)
	}
	// A secret in a request note is refused on the field, and nothing is recorded.
	mmAccept(t, friends[0], cids[0])
	mmRules(t, owner, nil)
	mmToRequestable(t, s, owner, t0)
	for _, note := range []string{"His a/c 50100123456789", "OTP: 556677", "Call 9876543210"} {
		r := mmRequest(t, friends[0], cids[0], note)
		if c, f := mmCode(r); r.Status != http.StatusUnprocessableEntity || c != "contains_secret" || f != "body.note" {
			t.Fatalf("note %q: %d %s", note, r.Status, r.Raw)
		}
	}
	if mmState(t, owner) != "contact_may_request" || len(mmHome(t, owner)["pending_requests"].([]any)) != 0 {
		t.Fatal("a refused request records nothing")
	}
	mmRequest(t, friends[0], cids[0], "Call +91 98765 43210").Expect(t, http.StatusOK)
}
