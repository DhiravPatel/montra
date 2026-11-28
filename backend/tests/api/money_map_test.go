package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/logging"
	"montra/backend/internal/testutil/apitest"
)

// Money Map & Trusted Contact (docs/PENDING_FEATURE.md §8, ADR-054). Every
// time-dependent step uses the injected service clock (never sleeps).

func mmClock(s *apitest.Server, at time.Time) {
	f := func() time.Time { return at }
	s.Svcs.MoneyMap.Now, s.WorkerSvcs.MoneyMap.Now = f, f
}

func mmScan(t *testing.T, s *apitest.Server, at time.Time) {
	t.Helper()
	mmClock(s, at)
	if err := s.WorkerSvcs.MoneyMap.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.RunJobs(t)
}

func mmHome(t *testing.T, u lbUser) map[string]any {
	t.Helper()
	return u.c.Do(t, http.MethodGet, "/money-map", nil).Expect(t, http.StatusOK).Data()
}

func mmVersion(t *testing.T, u lbUser) float64 { return mmHome(t, u)["version"].(float64) }

func mmState(t *testing.T, u lbUser) string {
	return mmHome(t, u)["release"].(map[string]any)["state"].(string)
}

func mmStart(t *testing.T, u lbUser) map[string]any {
	t.Helper()
	return u.c.Do(t, http.MethodPost, "/money-map/start", nil).Expect(t, http.StatusOK).Data()
}

func mmEntry(t *testing.T, u lbUser, body map[string]any) map[string]any {
	t.Helper()
	return u.c.Do(t, http.MethodPost, "/money-map/entries", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func mmRules(t *testing.T, u lbUser, body map[string]any) map[string]any {
	t.Helper()
	b := map[string]any{"version": mmVersion(t, u), "enabled": true, "inactivity_days": 30, "waiting_days": 7, "request_mode": "any_one",
		"notify_contacts": false, "consent_version": "2026-11-18"}
	for k, v := range body {
		b[k] = v
	}
	return u.c.Do(t, http.MethodPut, "/money-map/release-settings", b).Expect(t, http.StatusOK).Data()
}

func mmAddContact(t *testing.T, owner, contact lbUser, sections ...string) map[string]any {
	t.Helper()
	return owner.c.Do(t, http.MethodPost, "/money-map/contacts", map[string]any{"user_id": contact.id, "sections": sections},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func mmTrusted(t *testing.T, u lbUser) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, x := range u.c.Do(t, http.MethodGet, "/money-map/trusted", nil).Expect(t, http.StatusOK).List() {
		out = append(out, x.(map[string]any))
	}
	return out
}

func mmTrustedRaw(t *testing.T, u lbUser) string {
	t.Helper()
	r := u.c.Do(t, http.MethodGet, "/money-map/trusted", nil).Expect(t, http.StatusOK)
	b, _ := json.Marshal(r.Body["data"])
	return string(b)
}

func mmAccept(t *testing.T, u lbUser, contactID string) {
	t.Helper()
	for _, p := range mmTrusted(t, u) {
		if p["contact_id"] == contactID {
			u.c.Do(t, http.MethodPost, "/money-map/trusted/"+contactID+"/accept", map[string]any{"version": p["version"]}).Expect(t, http.StatusOK)
			return
		}
	}
	t.Fatalf("%s has no invitation %s", u.name, contactID)
}

func mmFor(t *testing.T, u lbUser, owner lbUser) map[string]any {
	t.Helper()
	for _, p := range mmTrusted(t, u) {
		if p["owner_user_id"] == owner.id {
			return p
		}
	}
	t.Fatalf("%s is not trusted by %s", u.name, owner.name)
	return nil
}

func mmRequest(t *testing.T, u lbUser, contactID, note string) *apitest.Response {
	t.Helper()
	return u.c.Do(t, http.MethodPost, "/money-map/trusted/"+contactID+"/request", map[string]any{"note": note}, "Idempotency-Key", key())
}

func mmCode(r *apitest.Response) (string, string) {
	if e, ok := r.Body["error"].(map[string]any); ok {
		if d, ok := e["details"].([]any); ok && len(d) > 0 {
			m := d[0].(map[string]any)
			c, _ := m["code"].(string)
			f, _ := m["field"].(string)
			return c, f
		}
	}
	return "", ""
}

func mmNotices(t *testing.T, u lbUser) []string {
	t.Helper()
	var out []string
	for _, n := range u.c.Do(t, http.MethodGet, "/notifications?category=money_map", nil).Expect(t, http.StatusOK).List() {
		out = append(out, n.(map[string]any)["title"].(string))
	}
	return out
}

func mmHasNotice(t *testing.T, u lbUser, title string) {
	t.Helper()
	for _, n := range mmNotices(t, u) {
		if n == title {
			return
		}
	}
	t.Fatalf("%s has no notification %q: %v", u.name, title, mmNotices(t, u))
}

func mmReauthAge(t *testing.T, s *apitest.Server, u lbUser) {
	s.Env.ExecWorker(t, `update user_sessions set last_reauth_at = now() - interval '1 hour' where user_id = $1`, u.id)
}

// mmToRequestable walks the map from t0 (rules saved, inactivity 30) to
// contact_may_request: three check-ins over the 14-day grace period.
func mmToRequestable(t *testing.T, s *apitest.Server, owner lbUser, t0 time.Time) time.Time {
	t.Helper()
	day := 24 * time.Hour
	mmScan(t, s, t0.Add(29*day))
	if st := mmState(t, owner); st != "active_owner" {
		t.Fatalf("before the inactivity period: %s", st)
	}
	start := t0.Add(31 * day)
	mmScan(t, s, start)
	if st := mmState(t, owner); st != "check_in_pending" {
		t.Fatalf("inactivity passed: %s", st)
	}
	mmScan(t, s, start.Add(5*day))
	mmScan(t, s, start.Add(10*day))
	if h := mmHome(t, owner); h["release"].(map[string]any)["check_ins_sent"].(float64) != 3 {
		t.Fatalf("three check-ins: %v", h["release"])
	}
	at := start.Add(14 * day)
	mmScan(t, s, at)
	if st := mmState(t, owner); st != "contact_may_request" {
		t.Fatalf("grace over: %s", st)
	}
	return at
}

// The full owner and contact journey: build, nominate, accept, the state
// machine with check-ins, request, waiting period, release, the snapshot
// and PDF with every view and download logged, revoke; plus the safe
// notifications.
func TestMoneyMapReleaseJourney(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact, other := lbNew(t, s, "MapOwner"), lbNew(t, s, "MapContact"), lbNew(t, s, "MapOther")
	lbFriends(t, owner, contact)
	lbFriends(t, owner, other)
	t.Cleanup(func() { mmClock(s, time.Time{}); s.Svcs.MoneyMap.Now, s.WorkerSvcs.MoneyMap.Now = nil, nil })
	t0 := time.Now().UTC()
	mmClock(s, t0)

	if h := mmHome(t, owner); h["started"] != false {
		t.Fatal("not started yet")
	}
	h := mmStart(t, owner)
	if h["started"] != true || !strings.Contains(h["disclaimer"].(string), "not a will") {
		t.Fatalf("start: %v", h)
	}
	acct := createAccount(t, owner.c, map[string]any{"name": "HDFC Salary", "account_type": "savings", "currency": "INR",
		"opening_balance": "100", "institution_label": "HDFC Bank", "masked_number": "4321"})["id"].(string)
	pulled := mmEntry(t, owner, map[string]any{"section": "accounts", "source_type": "account", "source_id": acct,
		"fields": map[string]any{"nominee": "Asha"}})
	if pulled["live"].(map[string]any)["name"] != "HDFC Salary" {
		t.Fatalf("pulled entry is live: %v", pulled)
	}
	mmEntry(t, owner, map[string]any{"section": "insurance", "fields": map[string]any{"type": "life", "institution": "LIC", "last4": "7788",
		"sum_assured": "50 lakh", "nominee": "Asha", "renewal_on": "2027-03-31", "location": "Blue file, top shelf"}})
	mmEntry(t, owner, map[string]any{"section": "people", "fields": map[string]any{"role": "ca", "label": "Ravi Mehta", "phone": "+91 98765 43210"}})
	owner.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, owner), "letter": "Everything is in the blue file."}).
		Expect(t, http.StatusOK)

	// A renamed account updates the map at once (live until release).
	acctV := owner.c.Do(t, http.MethodGet, "/accounts/"+acct, nil).Expect(t, http.StatusOK).Data()["version"]
	owner.c.Do(t, http.MethodPatch, "/accounts/"+acct, map[string]any{"name": "HDFC Salary Account", "version": acctV}).Expect(t, http.StatusOK)
	sec := owner.c.Do(t, http.MethodGet, "/money-map/sections/accounts", nil).Expect(t, http.StatusOK).Data()
	if sec["entries"].([]any)[0].(map[string]any)["live"].(map[string]any)["name"] != "HDFC Salary Account" {
		t.Fatalf("live pull: %v", sec)
	}
	// Completeness: sections filled / sections marked relevant.
	h = mmHome(t, owner)
	comp := h["completeness"].(map[string]any)
	if comp["filled"].(float64) != 4 || comp["relevant"].(float64) != 9 {
		t.Fatalf("completeness: %v", comp)
	}
	owner.c.Do(t, http.MethodPatch, "/money-map/sections/valuables", map[string]any{"version": h["version"], "relevant": false}).Expect(t, http.StatusOK)
	if c := mmHome(t, owner)["completeness"].(map[string]any); c["relevant"].(float64) != 8 || c["percent"].(float64) != 50 {
		t.Fatalf("not relevant: %v", c)
	}

	// Nominate: the contact is told by name and sees nothing else.
	cRow := mmAddContact(t, owner, contact, "accounts", "insurance", "letter")
	cid := cRow["id"].(string)
	s.RunJobs(t)
	mmHasNotice(t, contact, "Test MapOwner has named you as a trusted contact.")
	p := mmFor(t, contact, owner)
	if p["state"] != "nothing_visible" || p["status"] != "invited" || p["owner_name"] != "Test MapOwner" {
		t.Fatalf("invited: %v", p)
	}
	mmAccept(t, contact, cid)
	// Preview of exactly what this contact would see: their sections only.
	prev := owner.c.Do(t, http.MethodGet, "/money-map/contacts/"+cid+"/preview", nil).Expect(t, http.StatusOK).Data()
	keys := []string{}
	for _, x := range prev["sections"].([]any) {
		keys = append(keys, x.(map[string]any)["key"].(string))
	}
	if strings.Join(keys, ",") != "accounts,insurance,letter" {
		t.Fatalf("preview sections: %v", keys)
	}

	// Release rules: consent required on first save, then recorded.
	r := owner.c.Do(t, http.MethodPut, "/money-map/release-settings", map[string]any{"version": mmVersion(t, owner), "enabled": true,
		"inactivity_days": 30, "waiting_days": 7, "request_mode": "any_one", "notify_contacts": true})
	if c, f := mmCode(r); r.Status != http.StatusUnprocessableEntity || c != "consent_version_outdated" || f != "body.consent_version" {
		t.Fatalf("consent required: %d %s", r.Status, r.Raw)
	}
	h = mmRules(t, owner, map[string]any{"notify_contacts": true})
	if h["consent"].(map[string]any)["recorded"] != true || h["rules"].(map[string]any)["saved_at"] == nil {
		t.Fatalf("consent recorded: %v", h["consent"])
	}
	found := false
	for _, c := range owner.c.Do(t, http.MethodGet, "/me/consents", nil).Expect(t, http.StatusOK).List() {
		if c.(map[string]any)["consent_type"] == "money_map_release" && c.(map[string]any)["version"] == "2026-11-18" {
			found = true
		}
	}
	if !found {
		t.Fatal("money_map_release consent not in /me/consents")
	}
	if r := owner.c.Do(t, http.MethodPost, "/me/consents", map[string]any{"consent_type": "money_map_release", "version": "2026-11-18"}); r.Status != http.StatusBadRequest && r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("the consent is only recorded by saving the rules: %d", r.Status)
	}

	// Before release the contact cannot request.
	if r := mmRequest(t, contact, cid, ""); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("not requestable yet: %d %s", r.Status, r.Raw)
	}
	at := mmToRequestable(t, s, owner, t0)
	mmHasNotice(t, owner, "Are you okay? Tap to confirm it's you.")
	mmHasNotice(t, contact, "You can now request access to Test MapOwner's Money Map.")
	if p := mmFor(t, contact, owner); p["state"] != "can_request" || p["can_request"] != true {
		t.Fatalf("can request: %v", p)
	}
	// Request: urgent notification to the owner on every channel.
	r = mmRequest(t, contact, cid, "He's in hospital")
	r.Expect(t, http.StatusOK)
	s.RunJobs(t)
	if mmState(t, owner) != "waiting_period" {
		t.Fatal("waiting period after one request")
	}
	mmHasNotice(t, owner, "Someone requested access to your Money Map.")
	var prio string
	var channels []string
	ctx := context.Background()
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select n.priority, coalesce(array_agg(d.channel order by d.channel) filter (where d.channel is not null), '{}')
			from notifications n left join notification_deliveries d on d.notification_id = n.id
			where n.user_id = $1 and n.event_type = 'money_map_requested' group by n.id, n.priority`, owner.id).Scan(&prio, &channels)
	}); err != nil {
		t.Fatal(err)
	}
	if prio != "critical" || !strings.Contains(strings.Join(channels, ","), "email") {
		t.Fatalf("urgent request: %s %v", prio, channels)
	}
	reqs := mmHome(t, owner)["pending_requests"].([]any)
	if len(reqs) != 1 || reqs[0].(map[string]any)["note"] != "He's in hospital" {
		t.Fatalf("owner sees the request with its note: %v", reqs)
	}
	if p := mmFor(t, contact, owner); p["state"] != "waiting" {
		t.Fatalf("contact waiting: %v", p)
	}

	// Waiting period ends with no answer: released.
	day := 24 * time.Hour
	mmScan(t, s, at.Add(6*day))
	if mmState(t, owner) != "waiting_period" {
		t.Fatal("still waiting")
	}
	relAt := at.Add(7*day + time.Hour)
	mmScan(t, s, relAt)
	if mmState(t, owner) != "released" {
		t.Fatalf("released: %v", mmHome(t, owner)["release"])
	}
	mmHasNotice(t, contact, "Test MapOwner's Money Map is now available to you.")
	p = mmFor(t, contact, owner)
	if p["state"] != "released" || p["snapshot_id"] == nil {
		t.Fatalf("contact released: %v", p)
	}
	snap := p["snapshot_id"].(string)
	doc := contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data()
	if doc["owner_name"] != "Test MapOwner" || doc["kind"] != "release" || doc["snapshot_at"] == nil {
		t.Fatalf("snapshot: %v", doc)
	}
	raw, _ := json.Marshal(doc)
	if !strings.Contains(string(raw), "HDFC Salary Account") || !strings.Contains(string(raw), "LIC") || strings.Contains(string(raw), "Ravi Mehta") {
		t.Fatalf("snapshot must hold the permitted sections only: %s", raw)
	}
	// A record changed after release does not change the snapshot.
	acctV = owner.c.Do(t, http.MethodGet, "/accounts/"+acct, nil).Expect(t, http.StatusOK).Data()["version"]
	owner.c.Do(t, http.MethodPatch, "/accounts/"+acct, map[string]any{"name": "Renamed later", "version": acctV}).Expect(t, http.StatusOK)
	raw, _ = json.Marshal(contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data())
	if strings.Contains(string(raw), "Renamed later") {
		t.Fatal("the snapshot is taken at release")
	}
	// PDF: watermarked with the contact's name and the date, no public link.
	pr := contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusOK)
	if pr.Headers.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(pr.Raw, []byte("%PDF")) {
		t.Fatalf("pdf: %s", pr.Headers)
	}
	text := pdfText(t, pr.Raw)
	if !strings.Contains(text, "For Test MapContact") || !strings.Contains(text, "Snapshot as of") {
		t.Fatalf("watermark: %q", text)
	}
	// Strangers and the other friend get 404.
	other.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusNotFound)
	other.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusNotFound)
	other.c.Do(t, http.MethodGet, "/money-map/contacts/"+cid+"/preview", nil).Expect(t, http.StatusNotFound)
	other.c.Do(t, http.MethodPost, "/money-map/trusted/"+cid+"/accept", map[string]any{"version": 1}).Expect(t, http.StatusNotFound)

	// Every view and download is in the owner's access log.
	log := owner.c.Do(t, http.MethodGet, "/money-map/access-log", nil).Expect(t, http.StatusOK).List()
	counts := map[string]int{}
	for _, e := range log {
		counts[e.(map[string]any)["action"].(string)]++
	}
	if counts["viewed"] != 2 || counts["downloaded"] != 1 || counts["requested"] != 1 || counts["released"] != 1 || counts["check_in_sent"] != 3 ||
		counts["accepted"] != 1 || counts["nominated"] != 1 {
		t.Fatalf("access log: %v", counts)
	}
	// Signing in later does not undo a release; the owner revokes: access ends at once.
	if c, _ := s.Login(t, owner.addr); c == nil {
		t.Fatal("login")
	}
	if mmState(t, owner) != "released" {
		t.Fatal("sign-in leaves a released map released")
	}
	owner.c.Do(t, http.MethodPost, "/money-map/revoke", map[string]any{"version": mmVersion(t, owner)}).Expect(t, http.StatusOK)
	contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusNotFound)
	contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusNotFound)
	s.RunJobs(t)
	mmHasNotice(t, contact, "Access to Test MapOwner's Money Map was withdrawn.")
	if mmState(t, owner) != "active_owner" || mmFor(t, contact, owner)["state"] != "nothing_visible" {
		t.Fatal("revoked: back to active_owner")
	}
	var wiped bool
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select content_ciphertext is null from money_map_snapshots where id = $1`, snap).Scan(&wiped)
	}); err != nil || !wiped {
		t.Fatalf("revoked content wiped: %v %v", wiped, err)
	}

	// Removing a contact tells them.
	mmReauthAge(t, s, owner)
	cv := mmHome(t, owner)["contacts"].([]any)[0].(map[string]any)["version"]
	r = owner.c.Do(t, http.MethodDelete, "/money-map/contacts/"+cid+"?version="+mmNum(cv), nil)
	if r.Status != http.StatusUnauthorized || r.ErrorCode() != "REAUTH_REQUIRED" {
		t.Fatalf("remove needs re-auth: %d %s", r.Status, r.Raw)
	}
	owner.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	owner.c.Do(t, http.MethodDelete, "/money-map/contacts/"+cid+"?version="+mmNum(cv), nil).Expect(t, http.StatusOK)
	s.RunJobs(t)
	mmHasNotice(t, contact, "You're no longer a trusted contact for Test MapOwner.")
	if len(mmTrusted(t, contact)) != 0 {
		t.Fatal("removed contact sees nothing")
	}
}

func mmNum(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// No field accepts a password, PIN, OTP, CVV, net-banking ID, full
// account, card or policy number, Aadhaar or PAN; references keep the last
// 4 characters only.
func TestMoneyMapRefusesSecrets(t *testing.T) {
	s := apitest.New(t, nil)
	u := lbNew(t, s, "MapSecrets")
	mmStart(t, u)
	cases := []struct {
		section, field, value, code string
	}{
		{"accounts", "label", "Savings a/c 50100123456789", "contains_secret"},
		{"accounts", "note", "4111 1111 1111 1111", "contains_secret"},
		{"accounts", "institution", "net banking id: ravi_1234", "contains_secret"},
		{"accounts", "branch", "login id = ravi.k", "contains_secret"},
		{"accounts", "last4", "50100123456789", "contains_secret"},
		{"accounts", "last4", "12345", "masked_only"},
		{"insurance", "label", "Policy number 123456789", "contains_secret"},
		{"insurance", "nominee", "Aadhaar 2345 6789 0124", "contains_secret"},
		{"insurance", "location", "PAN ABCPE1234F in the file", "contains_secret"},
		{"investments", "note", "OTP: 556677", "contains_secret"},
		{"investments", "label", "password: hunter22", "contains_secret"},
		{"liabilities", "note", "CVV 123", "contains_secret"},
		{"valuables", "note", "locker PIN is 4321", "contains_secret"},
		{"people", "phone", "234567890124", "contains_secret"},
		{"people", "note", "my upi pin is 9876", "contains_secret"},
		// 9 or more digits (gap 31): a policy number after a name, a phone number without + in free text.
		{"insurance", "label", "LIC 123456789", "contains_secret"},
		{"people", "note", "Call 9876543210", "contains_secret"},
		{"people", "phone", "022-2345 6789", "invalid_phone"},
	}
	for _, c := range cases {
		fields := map[string]any{c.field: c.value}
		switch c.section {
		case "insurance", "investments", "liabilities", "valuables":
			fields["type"] = map[string]string{"insurance": "life", "investments": "ppf", "liabilities": "home_loan", "valuables": "locker"}[c.section]
		case "people":
			fields["role"], fields["label"] = "ca", "Ravi"
			if c.field != "phone" {
				fields["email"] = "ravi@example.com"
			}
		case "accounts":
			if c.field != "label" {
				fields["label"] = "Savings"
			}
		}
		r := u.c.Do(t, http.MethodPost, "/money-map/entries", map[string]any{"section": c.section, "fields": fields}, "Idempotency-Key", key())
		code, field := mmCode(r)
		if r.Status != http.StatusUnprocessableEntity || code != c.code || field != "body.fields."+c.field {
			t.Errorf("%s.%s=%q: %d %s %s", c.section, c.field, c.value, r.Status, code, field)
		}
	}
	r := u.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, u), "letter": "My Aadhaar is 4987 6543 2102"})
	if code, field := mmCode(r); code != "contains_secret" || field != "body.letter" {
		t.Errorf("letter: %s %s", code, field)
	}
	// Ordinary labels and last 4 pass.
	mmEntry(t, u, map[string]any{"section": "accounts", "fields": map[string]any{"label": "Savings", "institution": "SBI", "last4": "4321",
		"note": "Call +91 98765 43210 if the card is lost"}})
	// The pull of a record that is not yours answers 404.
	u.c.Do(t, http.MethodPost, "/money-map/entries", map[string]any{"section": "accounts", "source_type": "account", "source_id": uuid.NewString(),
		"fields": map[string]any{}}, "Idempotency-Key", key()).Expect(t, http.StatusNotFound)
}

// Before release a contact cannot see any content and cannot even tell
// whether the map has entries: the responses are identical.
func TestMoneyMapContactCannotTellEmptyFromFull(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "MapBlind"), lbNew(t, s, "MapBlindC")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	cid := mmAddContact(t, owner, contact, "accounts", "people", "letter")["id"].(string)
	mmAccept(t, contact, cid)
	empty := mmTrustedRaw(t, contact)
	emptySnap := contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+cid, nil)
	emptyReq := mmRequest(t, contact, cid, "")

	for i := 0; i < 5; i++ {
		mmEntry(t, owner, map[string]any{"section": "accounts", "fields": map[string]any{"label": "Account " + string(rune('A'+i))}})
	}
	mmEntry(t, owner, map[string]any{"section": "people", "fields": map[string]any{"role": "lawyer", "label": "Neha", "email": "n@example.com"}})
	owner.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, owner), "letter": "Dear all"}).Expect(t, http.StatusOK)
	full := mmTrustedRaw(t, contact)
	if empty != full {
		t.Fatalf("the contact's view changed with the map's content:\n%s\n%s", empty, full)
	}
	fullSnap := contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+cid, nil)
	fullReq := mmRequest(t, contact, cid, "")
	if emptySnap.Status != fullSnap.Status || emptyReq.Status != fullReq.Status {
		t.Fatal("status codes differ")
	}
	strip := func(r *apitest.Response) string {
		e := r.Body["error"].(map[string]any)
		delete(e, "request_id")
		b, _ := json.Marshal(e)
		return string(b)
	}
	if strip(emptySnap) != strip(fullSnap) || strip(emptyReq) != strip(fullReq) {
		t.Fatalf("error bodies differ: %s / %s", strip(emptySnap), strip(fullSnap))
	}
}

// Any owner sign-in or check-in answer cancels a pending release; the
// 24-hour rule; one request per cycle; the 30-day block after a denial
// (which needs re-authentication).
func TestMoneyMapCancelsAndRequestRules(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "MapCancel"), lbNew(t, s, "MapCancelC")
	lbFriends(t, owner, contact)
	t.Cleanup(func() { s.Svcs.MoneyMap.Now, s.WorkerSvcs.MoneyMap.Now = nil, nil })
	t0 := time.Now().UTC()
	mmClock(s, t0)
	mmStart(t, owner)
	cid := mmAddContact(t, owner, contact, "accounts")["id"].(string)
	mmAccept(t, contact, cid)
	mmRules(t, owner, nil)
	day := 24 * time.Hour

	// 1. Check-in answer during check_in_pending.
	mmScan(t, s, t0.Add(31*day))
	if mmState(t, owner) != "check_in_pending" {
		t.Fatal("check_in_pending")
	}
	owner.c.Do(t, http.MethodPost, "/money-map/check-in", nil).Expect(t, http.StatusOK)
	if mmState(t, owner) != "active_owner" {
		t.Fatal("check-in answer returns to active_owner")
	}

	// 2. Sign-in during the waiting period cancels the release.
	t1 := t0.Add(32 * day) // the check-in answer above (at t0+31d) restarts the count
	mmClock(s, t1)
	owner.c.Do(t, http.MethodPost, "/money-map/check-in", nil).Expect(t, http.StatusOK)
	at := mmToRequestable(t, s, owner, t1)
	mmRequest(t, contact, cid, "").Expect(t, http.StatusOK)
	if r := mmRequest(t, contact, cid, ""); r.Status != http.StatusConflict {
		t.Fatalf("one request per cycle: %d %s", r.Status, r.Raw)
	}
	if mmState(t, owner) != "waiting_period" {
		t.Fatal("waiting")
	}
	s.Login(t, owner.addr) // any sign-in
	if mmState(t, owner) != "active_owner" {
		t.Fatal("sign-in cancels a pending release")
	}
	s.RunJobs(t)
	mmHasNotice(t, contact, "Access to Test MapCancel's Money Map was not released.")
	mmScan(t, s, at.Add(8*day))
	if mmState(t, owner) == "released" {
		t.Fatal("cancelled release must not happen")
	}

	// 3. The 24-hour rule: a session used within 24 hours of the end of the
	// waiting period stops the release.
	t2 := at.Add(9 * day)
	mmClock(s, t2)
	owner.c.Do(t, http.MethodPost, "/money-map/check-in", nil).Expect(t, http.StatusOK)
	at = mmToRequestable(t, s, owner, t2)
	mmRequest(t, contact, cid, "").Expect(t, http.StatusOK)
	end := at.Add(7*day + time.Hour)
	s.Env.ExecWorker(t, `update user_sessions set last_seen_at = $2 where user_id = $1`, owner.id, end.Add(-2*time.Hour))
	mmScan(t, s, end)
	if mmState(t, owner) != "active_owner" {
		t.Fatalf("a session in the last 24 hours stops the release: %s", mmState(t, owner))
	}
	s.Env.ExecWorker(t, `update user_sessions set last_seen_at = now() where user_id = $1`, owner.id)

	// 4. Deny needs re-authentication; the denied contact is blocked for 30 days.
	t3 := end.Add(day)
	mmClock(s, t3)
	owner.c.Do(t, http.MethodPost, "/money-map/check-in", nil).Expect(t, http.StatusOK)
	at = mmToRequestable(t, s, owner, t3)
	mmRequest(t, contact, cid, "").Expect(t, http.StatusOK)
	req := mmHome(t, owner)["pending_requests"].([]any)[0].(map[string]any)["id"].(string)
	mmReauthAge(t, s, owner)
	if r := owner.c.Do(t, http.MethodPost, "/money-map/requests/"+req+"/deny", nil); r.ErrorCode() != "REAUTH_REQUIRED" {
		t.Fatalf("deny needs re-auth: %d %s", r.Status, r.Raw)
	}
	owner.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	owner.c.Do(t, http.MethodPost, "/money-map/requests/"+req+"/deny", nil).Expect(t, http.StatusOK)
	if mmState(t, owner) != "active_owner" {
		t.Fatal("deny returns to active_owner")
	}
	s.RunJobs(t)
	mmHasNotice(t, contact, "Access to Test MapCancel's Money Map was not released.")
	// The next cycle reaches contact_may_request within 30 days of the denial (the deny itself
	// was a session use before the simulated clock), but the denied contact is blocked.
	mmScan(t, s, at.Add(time.Hour))
	if mmState(t, owner) != "check_in_pending" {
		t.Fatalf("next cycle: %s", mmState(t, owner))
	}
	for _, d := range []int{5, 10, 14} {
		mmScan(t, s, at.Add(time.Duration(d)*day+time.Hour))
	}
	if mmState(t, owner) != "contact_may_request" {
		t.Fatalf("requestable again: %s", mmState(t, owner))
	}
	if r := mmRequest(t, contact, cid, ""); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("blocked for 30 days: %d %s", r.Status, r.Raw)
	} else if c, _ := mmCode(r); c != "request_blocked" {
		t.Fatalf("code: %s", c)
	}
	if p := mmFor(t, contact, owner); p["can_request"] != false || p["request_blocked_until"] == nil {
		t.Fatalf("blocked state: %v", p)
	}
	mmClock(s, at.Add(31*day))
	mmRequest(t, contact, cid, "").Expect(t, http.StatusOK)
}

// Two-contact mode: the waiting period starts only once both have asked.
func TestMoneyMapTwoContactMode(t *testing.T) {
	s := apitest.New(t, nil)
	owner, a, b := lbNew(t, s, "MapTwo"), lbNew(t, s, "MapTwoA"), lbNew(t, s, "MapTwoB")
	lbFriends(t, owner, a)
	lbFriends(t, owner, b)
	t.Cleanup(func() { s.Svcs.MoneyMap.Now, s.WorkerSvcs.MoneyMap.Now = nil, nil })
	t0 := time.Now().UTC()
	mmClock(s, t0)
	mmStart(t, owner)
	ca := mmAddContact(t, owner, a, "accounts")["id"].(string)
	r := owner.c.Do(t, http.MethodPut, "/money-map/release-settings", map[string]any{"version": mmVersion(t, owner), "enabled": true,
		"inactivity_days": 30, "waiting_days": 3, "request_mode": "two_required", "notify_contacts": false, "consent_version": "2026-11-18"})
	if c, _ := mmCode(r); c != "two_contacts_needed" {
		t.Fatalf("two contacts needed: %s", r.Raw)
	}
	cb := mmAddContact(t, owner, b, "accounts")["id"].(string)
	mmAccept(t, a, ca)
	mmAccept(t, b, cb)
	mmRules(t, owner, map[string]any{"request_mode": "two_required", "waiting_days": 3})
	at := mmToRequestable(t, s, owner, t0)
	mmRequest(t, a, ca, "").Expect(t, http.StatusOK)
	if mmState(t, owner) != "contact_may_request" {
		t.Fatal("one of two asked: no waiting period yet")
	}
	if mmFor(t, a, owner)["state"] != "waiting" || mmFor(t, b, owner)["state"] != "can_request" {
		t.Fatal("contact states")
	}
	mmScan(t, s, at.Add(10*24*time.Hour))
	if mmState(t, owner) != "contact_may_request" {
		t.Fatal("never released on one request")
	}
	mmClock(s, at.Add(11*24*time.Hour))
	mmRequest(t, b, cb, "").Expect(t, http.StatusOK)
	h := mmHome(t, owner)
	if h["release"].(map[string]any)["state"] != "waiting_period" {
		t.Fatal("both asked: waiting period")
	}
	mmScan(t, s, at.Add(14*24*time.Hour+time.Hour))
	if mmState(t, owner) != "released" {
		t.Fatal("released after the 3-day waiting period")
	}
	if mmFor(t, a, owner)["snapshot_id"] == nil || mmFor(t, b, owner)["snapshot_id"] == nil {
		t.Fatal("both contacts get their copy")
	}
}

// Manual share and revoke; re-authentication on sensitive actions;
// idempotency and versions.
func TestMoneyMapShareNowAndSafety(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact, stranger := lbNew(t, s, "MapShare"), lbNew(t, s, "MapShareC"), lbNew(t, s, "MapStranger")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	// The review date is on the planning calendar six months after the start.
	due := time.Now().AddDate(0, 6, 0)
	from, to := due.AddDate(0, 0, -10).Format("2006-01-02"), due.AddDate(0, 0, 10).Format("2006-01-02")
	review := false
	for _, x := range owner.c.Do(t, http.MethodGet, "/calendar?from="+from+"&to="+to, nil).Expect(t, http.StatusOK).List() {
		if m := x.(map[string]any); m["kind"] == "money_map_review" && m["entity_type"] == "money_map" {
			review = true
		}
	}
	if !review {
		t.Fatal("money_map_review on the calendar")
	}
	// Only friends can be named (404 otherwise, never a hint).
	owner.c.Do(t, http.MethodPost, "/money-map/contacts", map[string]any{"user_id": stranger.id, "sections": []string{"accounts"}},
		"Idempotency-Key", key()).Expect(t, http.StatusNotFound)
	mmReauthAge(t, s, owner)
	for _, op := range []struct{ method, path string }{
		{http.MethodPost, "/money-map/contacts"}, {http.MethodPut, "/money-map/release-settings"},
	} {
		r := owner.c.Do(t, op.method, op.path, map[string]any{}, "Idempotency-Key", key())
		if r.Status != http.StatusUnauthorized || r.ErrorCode() != "REAUTH_REQUIRED" {
			t.Fatalf("%s %s needs re-auth: %d %s", op.method, op.path, r.Status, r.Raw)
		}
	}
	owner.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	k := key()
	body := map[string]any{"user_id": contact.id, "sections": []string{"accounts", "letter"}}
	first := owner.c.Do(t, http.MethodPost, "/money-map/contacts", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	again := owner.c.Do(t, http.MethodPost, "/money-map/contacts", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != first.Data()["id"] {
		t.Fatal("idempotent nomination")
	}
	if len(mmHome(t, owner)["contacts"].([]any)) != 1 {
		t.Fatal("one contact")
	}
	cid := first.Data()["id"].(string)
	// Versions: a stale change answers 409.
	e := mmEntry(t, owner, map[string]any{"section": "accounts", "fields": map[string]any{"label": "Savings"}})
	owner.c.Do(t, http.MethodPatch, "/money-map/entries/"+e["id"].(string), map[string]any{"version": e["version"],
		"fields": map[string]any{"label": "Savings at SBI"}}).Expect(t, http.StatusOK)
	owner.c.Do(t, http.MethodPatch, "/money-map/entries/"+e["id"].(string), map[string]any{"version": e["version"],
		"fields": map[string]any{"label": "x"}}).Expect(t, http.StatusConflict)
	stranger.c.Do(t, http.MethodPatch, "/money-map/entries/"+e["id"].(string), map[string]any{"version": 2,
		"fields": map[string]any{"label": "x"}}).Expect(t, http.StatusNotFound)
	stranger.c.Do(t, http.MethodGet, "/money-map/sections/accounts", nil).Expect(t, http.StatusUnprocessableEntity) // no map of their own
	// Share now: needs acceptance, then the contact can open it; revoking ends access at once.
	if r := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("not accepted yet: %d", r.Status)
	}
	mmAccept(t, contact, cid)
	sh := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()
	snap := sh["share"].(map[string]any)["snapshot_id"].(string)
	s.RunJobs(t)
	mmHasNotice(t, contact, "Test MapShare's Money Map is now available to you.")
	if d := contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data(); d["kind"] != "manual" {
		t.Fatalf("shared now: %v", d)
	}
	stranger.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusNotFound)
	owner.c.Do(t, http.MethodDelete, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK)
	contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusNotFound)
	s.RunJobs(t)
	mmHasNotice(t, contact, "Access to Test MapShare's Money Map was withdrawn.")
}

// Encryption at rest and logs: the owner's own database role sees only
// ciphertext; no log line, idempotency record or audit change holds map
// content.
func TestMoneyMapEncryptedAndNeverLogged(t *testing.T) {
	buf := &lockedBuffer{}
	prev := slog.Default()
	slog.SetDefault(logging.New(buf, "debug", "json"))
	t.Cleanup(func() { slog.SetDefault(prev) })
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "MapCipher"), lbNew(t, s, "MapCipherC")
	lbFriends(t, owner, contact)
	tag := strings.ToUpper(uuid.NewString()[:6])
	label, letter, note := "LEAKLABEL"+tag, "LEAKLETTER"+tag, "LEAKNOTE"+tag
	mmStart(t, owner)
	mmEntry(t, owner, map[string]any{"section": "investments", "fields": map[string]any{"type": "ppf", "label": label, "note": note}})
	owner.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, owner), "letter": letter}).Expect(t, http.StatusOK)
	// A refused secret is not logged either.
	owner.c.Do(t, http.MethodPost, "/money-map/entries", map[string]any{"section": "investments",
		"fields": map[string]any{"type": "ppf", "label": "LEAKREFUSED" + tag + " password: x1y2z3"}}, "Idempotency-Key", key()).
		Expect(t, http.StatusUnprocessableEntity)
	cid := mmAddContact(t, owner, contact, "investments", "letter")["id"].(string)
	mmAccept(t, contact, cid)
	snap := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	d := contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data()
	raw, _ := json.Marshal(d)
	if !strings.Contains(string(raw), label) || !strings.Contains(string(raw), letter) {
		t.Fatal("the contact sees the content")
	}
	contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusOK)
	s.RunJobs(t)

	// Raw rows read as the owner (RLS app role): ciphertext only.
	ctx := context.Background()
	oid := uuid.MustParse(owner.id)
	var dump strings.Builder
	if err := s.Env.App.WithUserReadTx(ctx, oid, func(tx pgx.Tx) error {
		for _, q := range []string{
			`select coalesce(string_agg(to_jsonb(m)::text || encode(coalesce(m.letter_ciphertext, ''), 'escape'), ''), '') from money_maps m`,
			`select coalesce(string_agg(to_jsonb(e)::text || encode(e.content_ciphertext, 'escape'), ''), '') from money_map_entries e`,
			`select coalesce(string_agg(to_jsonb(x)::text || encode(coalesce(x.content_ciphertext, ''), 'escape'), ''), '') from money_map_snapshots x`,
			`select coalesce(string_agg(to_jsonb(l)::text, ''), '') from money_map_access_log l`,
			`select coalesce(string_agg(to_jsonb(k)::text, ''), '') from idempotency_keys k`,
			`select coalesce(string_agg(to_jsonb(a)::text, ''), '') from audit_events a`,
			`select coalesce(string_agg(to_jsonb(n)::text, ''), '') from notifications n`,
		} {
			var v string
			if err := tx.QueryRow(ctx, q).Scan(&v); err != nil {
				return err
			}
			dump.WriteString(v)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(dump.String(), "money_map") && dump.Len() == 0 {
		t.Fatal("nothing read")
	}
	for _, secret := range []string{label, letter, note} {
		if strings.Contains(dump.String(), secret) {
			t.Fatalf("%s is stored in plaintext", secret)
		}
	}
	for _, secret := range []string{label, letter, note, "LEAKREFUSED" + tag} {
		if strings.Contains(buf.String(), secret) {
			t.Fatalf("map content %s reached the logs", secret)
		}
	}
	if !strings.Contains(buf.String(), "/money-map/entries") {
		t.Fatal("expected access log lines for the money map routes")
	}
}

// Account deletion: a released map's copies stay with its contacts for 90
// days, then the purge job removes them; a map that was not released is
// deleted with the account (a copy shared now goes too).
func TestMoneyMapDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	rel, kept, nrel, c := lbNew(t, s, "MapDelRel"), lbNew(t, s, "MapDelKept"), lbNew(t, s, "MapDelNot"), lbNew(t, s, "MapDelC")
	_ = kept
	lbFriends(t, rel, c)
	lbFriends(t, nrel, c)
	t.Cleanup(func() { s.Svcs.MoneyMap.Now, s.WorkerSvcs.MoneyMap.Now = nil, nil })
	t0 := time.Now().UTC()
	mmClock(s, t0)
	// Released map.
	mmStart(t, rel)
	mmEntry(t, rel, map[string]any{"section": "accounts", "fields": map[string]any{"label": "Savings"}})
	rcid := mmAddContact(t, rel, c, "accounts")["id"].(string)
	mmAccept(t, c, rcid)
	mmRules(t, rel, nil)
	at := mmToRequestable(t, s, rel, t0)
	mmRequest(t, c, rcid, "").Expect(t, http.StatusOK)
	mmScan(t, s, at.Add(8*24*time.Hour))
	if mmState(t, rel) != "released" {
		t.Fatal("released")
	}
	snap := mmFor(t, c, rel)["snapshot_id"].(string)
	// Not released map, shared now.
	mmClock(s, time.Now().UTC())
	mmStart(t, nrel)
	mmEntry(t, nrel, map[string]any{"section": "accounts", "fields": map[string]any{"label": "Current"}})
	ncid := mmAddContact(t, nrel, c, "accounts")["id"].(string)
	mmAccept(t, c, ncid)
	nsnap := nrel.c.Do(t, http.MethodPost, "/money-map/contacts/"+ncid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)

	for _, u := range []lbUser{rel, nrel} {
		u.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
		u.c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
		s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, u.id)
	}
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)

	// Released: still available to the contact, under the person's name.
	list := mmTrusted(t, c)
	if len(list) != 1 || list[0]["owner_name"] != "Test MapDelRel" || list[0]["snapshot_id"] != snap || list[0]["contact_id"] != nil {
		t.Fatalf("kept copy: %v", list)
	}
	c.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK)
	c.c.Do(t, http.MethodGet, "/money-map/snapshots/"+nsnap, nil).Expect(t, http.StatusNotFound)
	ctx := context.Background()
	count := func(q string, args ...any) int {
		var n int
		if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q, args...).Scan(&n) }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, u := range []lbUser{rel, nrel} {
		if n := count(`select (select count(*) from money_maps where user_id = $1) + (select count(*) from money_map_entries where user_id = $1)
			+ (select count(*) from money_map_contacts where owner_user_id = $1)`, u.id); n != 0 {
			t.Fatalf("%s: map not deleted (%d rows)", u.name, n)
		}
	}
	if n := count(`select count(*) from money_map_snapshots where owner_user_id = $1`, nrel.id); n != 0 {
		t.Fatal("a copy of a map that was not released goes with the account")
	}
	// 90 days later the purge job removes it.
	mmClock(s, time.Now().Add(89*24*time.Hour))
	if err := s.WorkerSvcs.MoneyMap.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	c.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK)
	mmClock(s, time.Now().Add(91*24*time.Hour))
	if err := s.WorkerSvcs.MoneyMap.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	c.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusNotFound)
	if n := count(`select count(*) from money_map_snapshots where owner_user_id = $1`, rel.id); n != 0 {
		t.Fatal("purged")
	}
	if len(mmTrusted(t, c)) != 0 {
		t.Fatal("nothing left")
	}
}
