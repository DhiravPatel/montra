package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/apitest"
)

// Money Map review fixes (docs/PENDING_FEATURE.md §8.2, §8.9, §8.11;
// ADR-054 amendment): ciphertext bound to its row, key rotation, and a
// contact who cannot tell an empty map from a full one on any endpoint.

func mmScalar(t *testing.T, s *apitest.Server, q string, args ...any) string {
	t.Helper()
	ctx := context.Background()
	var v *string
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q, args...).Scan(&v) }); err != nil {
		t.Fatal(err)
	}
	if v == nil {
		return ""
	}
	return *v
}

// Every ciphertext is bound to its own row (AES-GCM associated data
// "money_map:<kind>:<row id>"): one moved to another row, of the same
// owner or of someone else, never decrypts; put back, it does.
func TestMoneyMapCiphertextBoundToRow(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := lbNew(t, s, "MapAADA"), lbNew(t, s, "MapAADB")
	for _, u := range []lbUser{a, b} {
		mmStart(t, u)
		u.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, u), "letter": "Letter of " + u.name}).
			Expect(t, http.StatusOK)
	}
	e1 := mmEntry(t, a, map[string]any{"section": "accounts", "fields": map[string]any{"label": "First"}})["id"].(string)
	e2 := mmEntry(t, a, map[string]any{"section": "accounts", "fields": map[string]any{"label": "Second"}})["id"].(string)
	eb := mmEntry(t, b, map[string]any{"section": "accounts", "fields": map[string]any{"label": "Other"}})["id"].(string)
	a.c.Do(t, http.MethodGet, "/money-map/sections/accounts", nil).Expect(t, http.StatusOK)

	swap := func(tbl, col, keyCol, idCol, x, y string) {
		s.Env.ExecWorker(t, `update montra.`+tbl+` t set `+col+` = o.`+col+`, `+keyCol+` = o.`+keyCol+` from montra.`+tbl+` o
			where (t.`+idCol+` = $1 and o.`+idCol+` = $2) or (t.`+idCol+` = $2 and o.`+idCol+` = $1)`, x, y)
	}
	// Two entries of the same owner swap contents: neither opens.
	swap("money_map_entries", "content_ciphertext", "content_key_id", "id", e1, e2)
	if r := a.c.Do(t, http.MethodGet, "/money-map/sections/accounts", nil); r.Status != http.StatusInternalServerError {
		t.Fatalf("swapped entries decrypted: %d %s", r.Status, r.Raw)
	}
	swap("money_map_entries", "content_ciphertext", "content_key_id", "id", e1, e2)
	sec := a.c.Do(t, http.MethodGet, "/money-map/sections/accounts", nil).Expect(t, http.StatusOK).Data()
	if raw, _ := json.Marshal(sec); !strings.Contains(string(raw), "First") || !strings.Contains(string(raw), "Second") {
		t.Fatalf("restored: %s", raw)
	}
	// Another person's entry moved into this map does not open either.
	s.Env.ExecWorker(t, `update montra.money_map_entries t set content_ciphertext = o.content_ciphertext from montra.money_map_entries o
		where t.id = $1 and o.id = $2`, e1, eb)
	if r := a.c.Do(t, http.MethodGet, "/money-map/sections/accounts", nil); r.Status != http.StatusInternalServerError {
		t.Fatalf("another person's entry decrypted: %d", r.Status)
	}
	// Letters are bound to their owner: swapped between two maps, neither opens.
	swap("money_maps", "letter_ciphertext", "letter_key_id", "user_id", a.id, b.id)
	for _, u := range []lbUser{a, b} {
		if r := u.c.Do(t, http.MethodGet, "/money-map/letter", nil); r.Status != http.StatusInternalServerError {
			t.Fatalf("%s: a swapped letter decrypted: %d %s", u.name, r.Status, r.Raw)
		}
	}
	swap("money_maps", "letter_ciphertext", "letter_key_id", "user_id", a.id, b.id)
	if l := b.c.Do(t, http.MethodGet, "/money-map/letter", nil).Expect(t, http.StatusOK).Data()["letter"]; l != "Letter of "+b.name {
		t.Fatalf("letter restored: %v", l)
	}
	// An entry's ciphertext put in place of the letter does not open as the letter.
	s.Env.ExecWorker(t, `update montra.money_maps m set letter_ciphertext = e.content_ciphertext, letter_key_id = e.content_key_id
		from montra.money_map_entries e where m.user_id = $1 and e.id = $2`, b.id, eb)
	if r := b.c.Do(t, http.MethodGet, "/money-map/letter", nil); r.Status != http.StatusInternalServerError {
		t.Fatalf("an entry opened as a letter: %d", r.Status)
	}
}

// Key rotation: DATA_ENCRYPTION_KEYS gains a new primary key in front of
// the old one. Content written under the old key still opens; everything
// written afterwards (entries, the letter, request notes, copies) uses the
// new key; and with the old key gone the old content no longer opens, so
// the key ID really selects the key.
func TestMoneyMapKeyRotation(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "MapRotate"), lbNew(t, s, "MapRotateC")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	old := mmEntry(t, owner, map[string]any{"section": "investments", "fields": map[string]any{"type": "ppf", "label": "Old PPF"}})["id"].(string)
	owner.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, owner), "letter": "Old letter"}).Expect(t, http.StatusOK)
	cid := mmAddContact(t, owner, contact, "investments", "letter")["id"].(string)
	mmAccept(t, contact, cid)
	oldSnap := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	keyOf := func(q string, id string) string { t.Helper(); return mmScalar(t, s, q, id) }
	if k := keyOf(`select content_key_id from montra.money_map_entries where id = $1`, old); k != "t1" {
		t.Fatalf("before rotation: %s", k)
	}

	// The same database, served with a new primary key t2 in front of t1.
	oldKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{42}, 32))
	newKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	s2 := apitest.New(t, map[string]string{"DATA_ENCRYPTION_KEYS": "t2:" + newKey + ",t1:" + oldKey})
	oc, _ := s2.Login(t, owner.addr)
	cc, _ := s2.Login(t, contact.addr)
	sec := oc.Do(t, http.MethodGet, "/money-map/sections/investments", nil).Expect(t, http.StatusOK).Data()
	if raw, _ := json.Marshal(sec); !strings.Contains(string(raw), "Old PPF") {
		t.Fatalf("old entry after rotation: %s", raw)
	}
	if l := oc.Do(t, http.MethodGet, "/money-map/letter", nil).Expect(t, http.StatusOK).Data()["letter"]; l != "Old letter" {
		t.Fatalf("old letter after rotation: %v", l)
	}
	if raw, _ := json.Marshal(cc.Do(t, http.MethodGet, "/money-map/snapshots/"+oldSnap, nil).Expect(t, http.StatusOK).Data()); !strings.Contains(string(raw), "Old PPF") {
		t.Fatalf("old copy after rotation: %s", raw)
	}
	// New writes use the new primary key.
	fresh := oc.Do(t, http.MethodPost, "/money-map/entries", map[string]any{"section": "investments", "fields": map[string]any{"type": "fd", "label": "New FD"}},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
	v := oc.Do(t, http.MethodGet, "/money-map", nil).Expect(t, http.StatusOK).Data()["version"]
	oc.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": v, "letter": "New letter"}).Expect(t, http.StatusOK)
	newSnap := oc.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	for q, id := range map[string]string{
		`select content_key_id from montra.money_map_entries where id = $1`:   fresh,
		`select letter_key_id from montra.money_maps where user_id = $1`:      owner.id,
		`select content_key_id from montra.money_map_snapshots where id = $1`: newSnap,
	} {
		if k := keyOf(q, id); k != "t2" {
			t.Fatalf("new write not under the new key (%s): %s", q, k)
		}
	}
	if k := keyOf(`select content_key_id from montra.money_map_entries where id = $1`, old); k != "t1" {
		t.Fatalf("untouched rows keep their key: %s", k)
	}
	raw, _ := json.Marshal(cc.Do(t, http.MethodGet, "/money-map/snapshots/"+newSnap, nil).Expect(t, http.StatusOK).Data())
	if !strings.Contains(string(raw), "Old PPF") || !strings.Contains(string(raw), "New FD") || !strings.Contains(string(raw), "New letter") {
		t.Fatalf("a copy mixing old and new content: %s", raw)
	}

	// Without the old key the old content does not open (and the new does).
	s3 := apitest.New(t, map[string]string{"DATA_ENCRYPTION_KEYS": "t2:" + newKey})
	oc3, _ := s3.Login(t, owner.addr)
	if r := oc3.Do(t, http.MethodGet, "/money-map/sections/investments", nil); r.Status != http.StatusInternalServerError {
		t.Fatalf("old entries opened without the old key: %d", r.Status)
	}
	if l := oc3.Do(t, http.MethodGet, "/money-map/letter", nil).Expect(t, http.StatusOK).Data()["letter"]; l != "New letter" {
		t.Fatalf("new letter with the new key only: %v", l)
	}
}

var mmTimeRe = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]+"`)

// mmNorm replaces what legitimately differs between two people (IDs,
// names, times, request IDs) so the rest of two responses can be compared
// byte for byte.
func mmNorm(r *apitest.Response, repl map[string]string) string {
	body := map[string]any{}
	for k, v := range r.Body {
		body[k] = v
	}
	if e, ok := body["error"].(map[string]any); ok {
		c := map[string]any{}
		for k, v := range e {
			if k != "request_id" {
				c[k] = v
			}
		}
		body["error"] = c
	}
	delete(body, "meta")
	b, _ := json.Marshal(body)
	out := mmTimeRe.ReplaceAllString(string(b), `"<time>"`)
	for from, to := range repl {
		out = strings.ReplaceAll(out, from, to)
	}
	return r.Headers.Get("Content-Type") + " " + http.StatusText(r.Status) + " " + r.Headers.Get("Idempotent-Replayed") + " " + out
}

// Before release a contact cannot tell an empty map from a full one: two
// people, one with nothing in their map and one with every section filled
// (typed and pulled entries, a letter, sections marked not relevant), go
// through the same steps, and every contact-facing endpoint answers both
// contacts with the same status, error code, counts and body (once IDs,
// names and times are set aside) at every state: invited, accepted,
// can_request, waiting. The contact-facing endpoints never read entries,
// the letter or any content before release (only the owner's own screens
// and the release job do), so nothing about their timing depends on it.
func TestMoneyMapContactCannotTellEmptyFromFullEverywhere(t *testing.T) {
	s := apitest.New(t, nil)
	mmResetClock(t, s)
	emptyO, fullO := lbNew(t, s, "MapEqEmpty"), lbNew(t, s, "MapEqFulll")
	emptyC, fullC := lbNew(t, s, "MapEqEmptyC"), lbNew(t, s, "MapEqFulllC")
	lbFriends(t, emptyO, emptyC)
	lbFriends(t, fullO, fullC)
	t0 := time.Now().UTC()
	mmClock(s, t0)
	mmStart(t, emptyO)
	mmStart(t, fullO)
	acct := createAccount(t, fullO.c, map[string]any{"name": "HDFC Salary", "account_type": "savings", "currency": "INR",
		"opening_balance": "100", "institution_label": "HDFC Bank"})["id"].(string)
	mmEntry(t, fullO, map[string]any{"section": "accounts", "source_type": "account", "source_id": acct, "fields": map[string]any{"nominee": "Asha"}})
	for _, e := range []map[string]any{
		{"section": "accounts", "fields": map[string]any{"label": "PPF at SBI", "last4": "4321"}},
		{"section": "insurance", "fields": map[string]any{"type": "life", "institution": "LIC", "sum_assured": "50 lakh"}},
		{"section": "investments", "fields": map[string]any{"type": "mutual_funds", "institution": "Zerodha"}},
		{"section": "liabilities", "fields": map[string]any{"type": "home_loan", "institution": "HDFC"}},
		{"section": "owed_to_me", "fields": map[string]any{"label": "Deposit with landlord"}},
		{"section": "recurring", "fields": map[string]any{"label": "Rent", "decision": "continue"}},
		{"section": "valuables", "fields": map[string]any{"type": "locker", "institution": "SBI", "branch": "MG Road"}},
		{"section": "people", "fields": map[string]any{"role": "ca", "label": "Ravi", "email": "ravi@example.com"}},
	} {
		mmEntry(t, fullO, e)
	}
	fullO.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, fullO), "letter": "Everything is in the blue file."}).
		Expect(t, http.StatusOK)
	all := []string{"accounts", "insurance", "investments", "liabilities", "owed_to_me", "recurring", "valuables", "people", "letter"}
	ce := mmAddContact(t, emptyO, emptyC, all...)["id"].(string)
	cf := mmAddContact(t, fullO, fullC, all...)["id"].(string)
	repl := map[string]string{emptyO.id: "<owner>", fullO.id: "<owner>", ce: "<contact>", cf: "<contact>", emptyO.name: "<name>", fullO.name: "<name>"}
	random := uuid.NewString()

	same := func(step string, e, f *apitest.Response) {
		t.Helper()
		if a, b := mmNorm(e, repl), mmNorm(f, repl); a != b {
			t.Fatalf("%s: the contact can tell the maps apart:\nempty: %s\nfull:  %s", step, a, b)
		}
	}
	both := func(step, method, path string, body any, idem bool) {
		t.Helper()
		var hdr []string
		if idem {
			hdr = []string{"Idempotency-Key", key()}
		}
		pe := strings.ReplaceAll(path, "{c}", ce)
		pf := strings.ReplaceAll(path, "{c}", cf)
		re := emptyC.c.Do(t, method, pe, body, hdr...)
		if idem {
			hdr = []string{"Idempotency-Key", key()}
		}
		rf := fullC.c.Do(t, method, pf, body, hdr...)
		same(step+" "+method+" "+path, re, rf)
	}
	probe := func(step string) {
		t.Helper()
		both(step, http.MethodGet, "/money-map/trusted", nil, false)
		both(step, http.MethodGet, "/money-map/snapshots/{c}", nil, false)
		both(step, http.MethodGet, "/money-map/snapshots/{c}/pdf", nil, false)
		both(step, http.MethodGet, "/money-map/snapshots/"+random, nil, false)
		// The owner's own endpoints answer the contact as they answer anyone.
		both(step, http.MethodGet, "/money-map/contacts/{c}/preview", nil, false)
		both(step, http.MethodGet, "/money-map/sections/accounts", nil, false)
	}

	s.RunJobs(t)
	probe("invited")
	both("invited", http.MethodPost, "/money-map/trusted/{c}/request", map[string]any{"note": ""}, true)
	both("invited", http.MethodPost, "/money-map/trusted/{c}/accept", map[string]any{"version": 1}, false)
	probe("accepted")
	both("accepted", http.MethodPost, "/money-map/trusted/{c}/accept", map[string]any{"version": 2}, false)
	both("accepted", http.MethodPost, "/money-map/trusted/{c}/request", map[string]any{"note": ""}, true)

	// Both maps through the release rules and the check-ins, on the same clock.
	for _, o := range []lbUser{emptyO, fullO} {
		mmRules(t, o, nil)
	}
	mmScan(t, s, t0.Add(31*24*time.Hour))
	probe("check-ins under way")
	if p := mmFor(t, fullC, fullO); p["state"] != "nothing_visible" || p["status"] != "accepted" {
		t.Fatalf("check-ins under way: %v", p)
	}
	at := t0.Add(31 * 24 * time.Hour)
	for _, d := range []int{5, 10, 14} {
		mmScan(t, s, at.Add(time.Duration(d)*24*time.Hour))
	}
	for _, o := range []lbUser{emptyO, fullO} {
		if st := mmState(t, o); st != "contact_may_request" {
			t.Fatalf("%s: %s", o.name, st)
		}
	}
	probe("can request")
	if p := mmFor(t, fullC, fullO); p["state"] != "can_request" || p["can_request"] != true {
		t.Fatalf("can request: %v", p)
	}
	both("can request", http.MethodPost, "/money-map/trusted/{c}/request", map[string]any{"note": "He's in hospital"}, true)
	probe("waiting")
	if p := mmFor(t, emptyC, emptyO); p["state"] != "waiting" || p["requested"] != true {
		t.Fatalf("waiting: %v", p)
	}
	both("waiting", http.MethodPost, "/money-map/trusted/{c}/request", map[string]any{"note": ""}, true)
	both("waiting", http.MethodPost, "/money-map/trusted/{c}/decline", map[string]any{"version": 2}, false)
	probe("waiting, after the refusals")
}

// No field or letter takes a number or a labelled secret in disguise
// (digits of another script, no-break spaces, dots or underscores between
// groups, invisible characters, Hindi labels), and a pulled record whose
// name hides a number that way is masked in the preview and every copy.
func TestMoneyMapRefusesDisguisedSecrets(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "MapDisguise"), lbNew(t, s, "MapDisguiseC")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	for field, value := range map[string]string{
		"label":       "खाता ३००१२३४५६७८९०१",
		"institution": "SBI 3001\u00a02345\u00a06789",
		"branch":      "SBI 3001.2345.6789",
		"nominee":     "SBI 3001_2345_6789",
		"note":        "मेरा पिन 4321 है",
	} {
		fields := map[string]any{"label": "Savings", field: value}
		r := owner.c.Do(t, http.MethodPost, "/money-map/entries", map[string]any{"section": "accounts", "fields": fields}, "Idempotency-Key", key())
		if c, f := mmCode(r); r.Status != http.StatusUnprocessableEntity || c != "contains_secret" || f != "body.fields."+field {
			t.Errorf("%s=%q: %d %s", field, value, r.Status, r.Raw)
		}
	}
	for _, letter := range []string{"पासवर्ड: hunter22", "Card 4111,1111,1111,1111", "a/c 5010\u200b0123\u200b4567\u200b89"} {
		r := owner.c.Do(t, http.MethodPut, "/money-map/letter", map[string]any{"version": mmVersion(t, owner), "letter": letter})
		if c, f := mmCode(r); c != "contains_secret" || f != "body.letter" {
			t.Errorf("letter %q: %d %s", letter, r.Status, r.Raw)
		}
	}
	// Amounts written like amounts, in either script, stay allowed.
	mmEntry(t, owner, map[string]any{"section": "accounts", "fields": map[string]any{"label": "FD ₹ २,००,०००", "note": "₹1,00,00,000 or 50,000-60,000"}})

	acct := createAccount(t, owner.c, map[string]any{"name": "SBI ३००१२३४५६७८९०१", "account_type": "savings", "currency": "INR",
		"opening_balance": "0", "institution_label": "SBI"})["id"].(string)
	mmEntry(t, owner, map[string]any{"section": "accounts", "source_type": "account", "source_id": acct, "fields": map[string]any{}})
	cid := mmAddContact(t, owner, contact, "accounts")["id"].(string)
	mmAccept(t, contact, cid)
	check := func(what string, doc map[string]any) {
		t.Helper()
		raw, _ := json.Marshal(doc)
		if strings.Contains(string(raw), "३००१२३४५६७८९०१") || !strings.Contains(string(raw), "SBI ••••8901") || doc["masked"] != true {
			t.Fatalf("%s is not masked: %s", what, raw)
		}
	}
	check("preview", owner.c.Do(t, http.MethodGet, "/money-map/contacts/"+cid+"/preview", nil).Expect(t, http.StatusOK).Data())
	snap := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	check("snapshot", contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data())
	text := pdfText(t, contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusOK).Raw)
	if !strings.Contains(text, "8901") || strings.Contains(text, "३००१") {
		t.Fatalf("pdf is not masked: %q", text)
	}
}
