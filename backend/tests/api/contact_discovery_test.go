package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/apitest"
)

// Privacy-preserving contact discovery (FRND-003): two-sided consent,
// hashed matching by email and phone, blocks, withdrawal, no leakage of
// other people's hashes, caps and rate limits, counts-only audit, export,
// deletion and the RLS boundary on user_contact_hashes.

// cdKey is a test pepper (base64 of 32 bytes).
var cdKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

const cdVersion = "2026-11-16"

// cdPerson is a signed-in account whose email the test knows.
type cdPerson struct {
	c     *apitest.Client
	id    string
	email string
}

func cdNew(t *testing.T, s *apitest.Server, name string, profile map[string]any) cdPerson {
	t.Helper()
	addr := s.Register(t, name)
	c, _ := s.Login(t, addr)
	body := map[string]any{"username": strings.ToLower(name) + "_" + uuid.NewString()[:6], "discoverable_by_username": false}
	for k, v := range profile {
		body[k] = v
	}
	c.Do(t, http.MethodPatch, "/me", body).Expect(t, http.StatusOK)
	id := c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()["account"].(map[string]any)["id"].(string)
	return cdPerson{c: c, id: id, email: addr}
}

// cdHash is what a client sends: SHA-256 (hex) of the normalized identifier.
func cdHash(normalized string) string {
	h := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(h[:])
}

func cdConsent(t *testing.T, p cdPerson) {
	t.Helper()
	p.c.Do(t, http.MethodPost, "/me/consents", map[string]any{"consent_type": "contacts_discovery", "version": cdVersion}).Expect(t, http.StatusCreated)
}

func cdStatus(t *testing.T, p cdPerson) map[string]any {
	t.Helper()
	return p.c.Do(t, http.MethodGet, "/social/contacts/discovery", nil).Expect(t, http.StatusOK).Data()
}

func cdMatch(t *testing.T, p cdPerson, hashes ...string) *apitest.Response {
	t.Helper()
	return p.c.Do(t, http.MethodPost, "/social/contacts/match", map[string]any{"hashes": hashes})
}

// cdHashRows counts rows of user_contact_hashes visible to `as`, optionally
// for one user id (RLS: a person sees only their own rows).
func cdHashRows(t *testing.T, s *apitest.Server, as string, of string) int {
	t.Helper()
	ctx := context.Background()
	var n int
	err := s.Env.App.WithUserTx(ctx, uuid.MustParse(as), func(tx pgx.Tx) error {
		if of == "" {
			return tx.QueryRow(ctx, `select count(*) from user_contact_hashes`).Scan(&n)
		}
		return tx.QueryRow(ctx, `select count(*) from user_contact_hashes where user_id = $1`, uuid.MustParse(of)).Scan(&n)
	})
	if err != nil {
		t.Fatalf("count hashes: %v", err)
	}
	return n
}

func cdWorkerCount(t *testing.T, s *apitest.Server, sql string, args ...any) int {
	t.Helper()
	ctx := context.Background()
	var n int
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error { return tx.QueryRow(ctx, sql, args...).Scan(&n) }); err != nil {
		t.Fatalf("worker count: %v", err)
	}
	return n
}

func TestContactDiscoveryConsentMatchingBlocksAndWithdrawal(t *testing.T) {
	s := apitest.New(t, map[string]string{"SOCIAL_CONTACT_DISCOVERY_ENABLED": "true", "SOCIAL_CONTACT_HASH_KEY": cdKey})
	asha := cdNew(t, s, "cdasha", nil)
	ben := cdNew(t, s, "cdben", map[string]any{"discoverable_by_username": true})
	chitra := cdNew(t, s, "cdchitra", nil)
	dev := cdNew(t, s, "cddev", nil)
	eshan := cdNew(t, s, "cdeshan", nil)

	// Nothing without the consent: the state says so and matching is refused.
	st := cdStatus(t, asha)
	if st["available"] != true || st["consented"] != false || st["consent_version"] != cdVersion || len(st["findable_by"].([]any)) != 0 ||
		st["max_hashes"] != float64(500) || st["daily_limit"] != float64(5) || st["remaining_today"] != float64(5) {
		t.Fatalf("state before consent = %v", st)
	}
	if r := cdMatch(t, asha, cdHash(ben.email)); r.Status != http.StatusForbidden || r.ErrorCode() != "CONSENT_REQUIRED" {
		t.Fatalf("match without consent: %d %s", r.Status, r.Raw)
	}
	if cdHashRows(t, s, asha.id, "") != 0 {
		t.Fatal("hashes stored without consent")
	}

	// The old wording ("recorded only") is not enough: the current version is required.
	r := asha.c.Do(t, http.MethodPost, "/me/consents", map[string]any{"consent_type": "contacts_discovery", "version": "2026-11-01"})
	if r.Status != http.StatusUnprocessableEntity || detail(t, r)["code"] != "consent_version_outdated" {
		t.Fatalf("old consent version accepted: %d %s", r.Status, r.Raw)
	}
	cdConsent(t, asha)
	st = cdStatus(t, asha)
	if st["consented"] != true || !equalStrings(strList(st["findable_by"]), []string{"email"}) || st["phone_number"] != nil {
		t.Fatalf("state after consent = %v", st)
	}

	// A phone number is optional, normalized to E.164 (India by default) and makes a second hash.
	gfField(t, asha.c.Do(t, http.MethodPatch, "/me", map[string]any{"phone_number": "call me"}), "body.phone_number")
	gfField(t, asha.c.Do(t, http.MethodPatch, "/me", map[string]any{"phone_number": "12345"}), "body.phone_number")
	p := asha.c.Do(t, http.MethodPatch, "/me", map[string]any{"phone_number": "098765 43211"}).Expect(t, http.StatusOK).Data()
	if p["phone_number"] != "+919876543211" {
		t.Fatalf("phone_number = %v", p["phone_number"])
	}
	st = cdStatus(t, asha)
	if !equalStrings(strList(st["findable_by"]), []string{"email", "phone"}) || st["phone_number"] != "+919876543211" {
		t.Fatalf("state with phone = %v", st)
	}
	if cdHashRows(t, s, asha.id, "") != 2 {
		t.Fatal("expected an email and a phone hash")
	}

	// Others: ben (email), chitra (phone), dev never consented, eshan consented but blocked asha.
	cdConsent(t, ben)
	cdConsent(t, chitra)
	chitra.c.Do(t, http.MethodPatch, "/me", map[string]any{"phone_number": "+91 98765 43210"}).Expect(t, http.StatusOK)
	cdConsent(t, eshan)
	eshan.c.Do(t, http.MethodPost, "/users/"+asha.id+"/block", nil).Expect(t, http.StatusOK)

	found := cdMatch(t, asha, cdHash(ben.email), cdHash("+919876543210"), cdHash(dev.email), cdHash(eshan.email), cdHash(asha.email),
		cdHash("nobody@example.com"), strings.ToUpper(cdHash(ben.email))).Expect(t, http.StatusOK).List()
	if len(found) != 2 {
		t.Fatalf("matches = %v", found)
	}
	byID := map[string]map[string]any{}
	for _, x := range found {
		m := x.(map[string]any)
		byID[m["user_id"].(string)] = m
	}
	if b := byID[ben.id]; b == nil || b["matched_by"] != "email" || b["connection"] != "none" || b["display_name"] != "Test cdben" || b["username"] == nil {
		t.Fatalf("ben = %v", byID[ben.id])
	}
	if c := byID[chitra.id]; c == nil || c["matched_by"] != "phone" || c["username"] != nil {
		t.Fatalf("chitra = %v (username is shown only with username discovery on)", byID[chitra.id])
	}
	for _, x := range found {
		if _, leaked := x.(map[string]any)["hash"]; leaked {
			t.Fatal("a match carries a hash")
		}
	}
	// The matched people are not told; they have no notification about it.
	for _, n := range ben.c.Do(t, http.MethodGet, "/notifications", nil).Expect(t, http.StatusOK).List() {
		if strings.Contains(strings.ToLower(n.(map[string]any)["event_type"].(string)), "contact") {
			t.Fatalf("matched person was notified: %v", n)
		}
	}

	// The connection state follows the standard flow: a request changes it.
	asha.c.Do(t, http.MethodPost, "/friend-requests", map[string]any{"user_id": ben.id}).Expect(t, http.StatusCreated)
	again := cdMatch(t, asha, cdHash(ben.email)).Expect(t, http.StatusOK).List()
	if len(again) != 1 || again[0].(map[string]any)["connection"] != "request_sent" {
		t.Fatalf("after request = %v", again)
	}

	// Only counts are audited: never a hash or who matched.
	ctx := context.Background()
	var changes []string
	if err := s.Env.App.WithUserTx(ctx, uuid.MustParse(asha.id), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select changes::text from audit_events where entity_type = 'contact_match' and action = 'matched' order by created_at`)
		if err != nil {
			return err
		}
		changes, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	first := strings.ReplaceAll(changes[0], " ", "")
	if len(changes) != 2 || !strings.Contains(first, `"sent":6`) || !strings.Contains(first, `"matched":2`) ||
		strings.Contains(first, ben.id) || strings.Contains(first, cdHash(ben.email)) {
		t.Fatalf("audit = %v", changes)
	}

	// Validation: hashes must be 64 hex characters; at most 500 per call.
	gfField(t, cdMatch(t, asha, "not-a-hash"), "body.hashes[0]")
	gfField(t, cdMatch(t, asha, cdHash("x")[:63]+"g"), "body.hashes[0]")
	gfField(t, cdMatch(t, asha), "body.hashes")
	many := make([]string, 501)
	for i := range many {
		many[i] = cdHash(uuid.NewString())
	}
	if r := cdMatch(t, asha, many...); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("501 hashes: %d %s", r.Status, r.Raw)
	}
	if r := cdMatch(t, asha, many[:500]...); r.Status != http.StatusOK || len(r.List()) != 0 {
		t.Fatalf("500 hashes: %d %s", r.Status, r.Raw)
	}

	// Rate limit: 5 match requests per 24 hours (3 used so far).
	if cdStatus(t, asha)["remaining_today"] != float64(2) {
		t.Fatalf("remaining = %v", cdStatus(t, asha)["remaining_today"])
	}
	cdMatch(t, asha, cdHash(ben.email)).Expect(t, http.StatusOK)
	cdMatch(t, asha, cdHash(ben.email)).Expect(t, http.StatusOK)
	if r := cdMatch(t, asha, cdHash(ben.email)); r.Status != http.StatusTooManyRequests || r.ErrorCode() != "RATE_LIMITED" || r.Headers.Get("Retry-After") == "" {
		t.Fatalf("6th match: %d %s %v", r.Status, r.Raw, r.Headers)
	}
	if cdStatus(t, asha)["remaining_today"] != float64(0) {
		t.Fatal("remaining_today should be 0")
	}
	// The limit is per person: ben still can match (asha's phone, consent both ways).
	bf := cdMatch(t, ben, cdHash("+919876543211")).Expect(t, http.StatusOK).List()
	if len(bf) != 1 || bf[0].(map[string]any)["user_id"] != asha.id || bf[0].(map[string]any)["matched_by"] != "phone" ||
		bf[0].(map[string]any)["connection"] != "request_received" {
		t.Fatalf("ben finds asha = %v", bf)
	}

	// Withdrawal removes the hashes at once: ben is no longer findable and can no longer search.
	ben.c.Do(t, http.MethodDelete, "/me/consents/contacts_discovery", nil).Expect(t, http.StatusOK)
	if cdHashRows(t, s, ben.id, "") != 0 {
		t.Fatal("ben's hashes survived withdrawal")
	}
	if r := cdMatch(t, ben, cdHash("+919876543211")); r.Status != http.StatusForbidden || r.ErrorCode() != "CONSENT_REQUIRED" {
		t.Fatalf("withdrawn person matching: %d", r.Status)
	}
	if len(cdMatch(t, chitra, cdHash(ben.email), cdHash(asha.email)).Expect(t, http.StatusOK).List()) != 1 {
		t.Fatal("withdrawn person still matched (or asha did not)")
	}
	// Removing the phone number removes its hash; the email hash stays.
	asha.c.Do(t, http.MethodPatch, "/me", map[string]any{"phone_number": ""}).Expect(t, http.StatusOK)
	if got := strList(cdStatus(t, asha)["findable_by"]); !equalStrings(got, []string{"email"}) {
		t.Fatalf("findable_by after removing phone = %v", got)
	}

	// RLS: a person sees and can change only their own rows; nobody else's hash is readable or writable.
	if cdHashRows(t, s, asha.id, chitra.id) != 0 || cdHashRows(t, s, asha.id, "") != 1 || cdHashRows(t, s, dev.id, "") != 0 {
		t.Fatal("user_contact_hashes rows of other people are visible to the API role")
	}
	err := s.Env.App.WithUserTx(ctx, uuid.MustParse(asha.id), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into user_contact_hashes (user_id, kind, hash) values ($1, 'email', $2)`, uuid.MustParse(dev.id), bytes.Repeat([]byte{1}, 32))
		return err
	})
	if err == nil {
		t.Fatal("inserting a hash for another user succeeded")
	}
	var deleted int64
	_ = s.Env.App.WithUserTx(ctx, uuid.MustParse(asha.id), func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `delete from user_contact_hashes where user_id = $1`, uuid.MustParse(chitra.id))
		deleted = tag.RowsAffected()
		return err
	})
	if deleted != 0 || cdWorkerCount(t, s, `select count(*) from user_contact_hashes where user_id = $1`, uuid.MustParse(chitra.id)) != 2 {
		t.Fatal("another user's hashes could be deleted through the API role")
	}
	// The match function is the only read path, and it needs the caller's own consent.
	err = s.Env.App.WithUserTx(ctx, uuid.MustParse(dev.id), func(tx pgx.Tx) error {
		var n int
		return tx.QueryRow(ctx, `select count(*) from montra.match_contact_hashes($1, $2)`, [][]byte{bytes.Repeat([]byte{1}, 32)}, cdVersion).Scan(&n)
	})
	if err == nil {
		t.Fatal("match_contact_hashes ran for a user without consent")
	}
}

func TestContactDiscoveryExportDeletionAndFeatureOff(t *testing.T) {
	s := apitest.New(t, map[string]string{"SOCIAL_CONTACT_DISCOVERY_ENABLED": "true", "SOCIAL_CONTACT_HASH_KEY": cdKey})
	leaver := cdNew(t, s, "cdleaver", nil)
	cdConsent(t, leaver)
	leaver.c.Do(t, http.MethodPatch, "/me", map[string]any{"phone_number": "98765 43212"}).Expect(t, http.StatusOK)
	if cdHashRows(t, s, leaver.id, "") != 2 {
		t.Fatal("expected two hashes")
	}

	// Export: the consent record, the phone number and which identifiers are stored (never the hashes themselves).
	leaver.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := leaver.c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := leaver.c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if done["status"] != "completed" {
		t.Fatalf("export = %v", done)
	}
	acc := leaver.c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
	resp, err := http.Get(strings.Replace(acc["url"].(string), s.Cfg.HTTP.PublicBaseURL, s.URL, 1))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("export is not a zip: %v", err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(b)
	}
	if !strings.Contains(files["consents.json"], "contacts_discovery") || !strings.Contains(files["profile.json"], "+919876543212") {
		t.Fatalf("export lacks the consent or phone number: %q %q", files["consents.json"], files["profile.json"])
	}
	cd := files["contact_discovery.json"]
	if !strings.Contains(cd, `"email"`) || !strings.Contains(cd, `"phone"`) || strings.Contains(cd, `"hash"`) {
		t.Fatalf("contact_discovery.json = %q", cd)
	}

	// Deletion purges the hashes (and the phone number).
	leaver.c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uuid.MustParse(leaver.id))
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	if n := cdWorkerCount(t, s, `select count(*) from user_contact_hashes where user_id = $1`, uuid.MustParse(leaver.id)); n != 0 {
		t.Fatalf("%d hashes survived deletion", n)
	}
	if n := cdWorkerCount(t, s, `select count(*) from profiles where user_id = $1 and phone_number is not null`, uuid.MustParse(leaver.id)); n != 0 {
		t.Fatal("phone number survived deletion")
	}

	// Feature off: the state says unavailable and matching answers 503; consent alone stores nothing.
	off := apitest.New(t, nil)
	p := cdNew(t, off, "cdoff", nil)
	cdConsent(t, p)
	st := cdStatus(t, p)
	if st["available"] != false || st["consented"] != true || len(st["findable_by"].([]any)) != 0 {
		t.Fatalf("state with feature off = %v", st)
	}
	if r := cdMatch(t, p, cdHash(p.email)); r.Status != http.StatusServiceUnavailable || r.ErrorCode() != "FEATURE_NOT_CONFIGURED" {
		t.Fatalf("match with feature off: %d %s", r.Status, r.Raw)
	}
	if cdHashRows(t, off, p.id, "") != 0 {
		t.Fatal("hashes stored while the feature is off")
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
