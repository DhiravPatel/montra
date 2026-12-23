package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// renewalsClock pins "now" to 22 Dec 2026, 09:00 in India for the API and
// the worker.
func renewalsClock(t *testing.T, s *apitest.Server, at time.Time) {
	t.Helper()
	s.Svcs.Renewals.Now = func() time.Time { return at }
	s.WorkerSvcs.Renewals.Now = func() time.Time { return at }
}

func renewalsToday(t *testing.T) time.Time {
	return time.Date(2026, time.December, 22, 9, 0, 0, 0, ttIST(t))
}

func renewalCreate(t *testing.T, c *apitest.Client, body map[string]any) *apitest.Response {
	t.Helper()
	return c.Do(t, http.MethodPost, "/renewals", body, "Idempotency-Key", key())
}

func renewalNotifications(t *testing.T, c *apitest.Client) []string {
	t.Helper()
	out := []string{}
	for _, x := range c.Do(t, http.MethodGet, "/notifications?category=renewals", nil).Expect(t, http.StatusOK).List() {
		out = append(out, x.(map[string]any)["title"].(string))
	}
	return out
}

func TestRenewalDocumentLifecycle(t *testing.T) {
	s := apitest.New(t, nil)
	renewalsClock(t, s, renewalsToday(t))
	owner := newPerson(t, s, "renewer", nil)
	c := owner.c

	// Labels only: never a document number.
	ttExpectCode(t, renewalCreate(t, c, map[string]any{"kind": "passport", "label": "K1234567", "expires_on": "2027-01-10"}),
		http.StatusUnprocessableEntity, "masked_only")
	ttExpectCode(t, renewalCreate(t, c, map[string]any{"kind": "passport", "label": "Passport", "ref_last4": "K1234567", "expires_on": "2027-01-10"}),
		http.StatusUnprocessableEntity, "masked_only")
	renewalCreate(t, c, map[string]any{"kind": "passport", "label": "Passport", "issued_on": "2027-02-01", "expires_on": "2027-01-10"}).
		Expect(t, http.StatusUnprocessableEntity)
	renewalCreate(t, c, map[string]any{"kind": "passport", "label": "Passport", "expires_on": "2027-01-10", "remind_days_before": 45}).
		Expect(t, http.StatusUnprocessableEntity)

	// Create (idempotent).
	k := key()
	body := map[string]any{"kind": "passport", "label": "Asha's passport", "holder_label": "Asha", "ref_last4": "z567",
		"issued_on": "2017-01-11", "expires_on": "2027-01-10", "renewal_note": "Passport Seva Kendra, Pune; book the slot online"}
	d := c.Do(t, http.MethodPost, "/renewals", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	again := c.Do(t, http.MethodPost, "/renewals", body, "Idempotency-Key", k).Data()
	if again["id"] != d["id"] {
		t.Fatalf("replay made a second document: %v vs %v", again["id"], d["id"])
	}
	id := d["id"].(string)
	if d["ref_last4"] != "Z567" || d["state"] != "due_soon" || d["days_left"] != 19.0 || d["remind_days_before"] != 30.0 || d["reminders_on"] != true {
		t.Fatalf("created = %v", d)
	}
	puc := renewalCreate(t, c, map[string]any{"kind": "puc", "label": "Car PUC", "expires_on": "2026-12-20", "reminders_on": false}).
		Expect(t, http.StatusCreated).Data()
	gym := renewalCreate(t, c, map[string]any{"kind": "membership", "label": "Gym 2026 2027", "expires_on": "2027-06-30", "remind_days_before": 7}).
		Expect(t, http.StatusCreated).Data()
	if puc["state"] != "expired" || puc["days_left"] != -2.0 || gym["state"] != "valid" {
		t.Fatalf("states: puc %v, gym %v", puc["state"], gym["state"])
	}

	// Listed soonest first; private to its owner.
	list := c.Do(t, http.MethodGet, "/renewals", nil).Expect(t, http.StatusOK).List()
	if len(list) != 3 || list[0].(map[string]any)["label"] != "Car PUC" || list[2].(map[string]any)["label"] != "Gym 2026 2027" {
		t.Fatalf("list = %v", list)
	}
	stranger := newPerson(t, s, "stranger", nil)
	stranger.c.Do(t, http.MethodGet, "/renewals/"+id, nil).Expect(t, http.StatusNotFound)
	if l := stranger.c.Do(t, http.MethodGet, "/renewals", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("a stranger sees %d documents", len(l))
	}

	// On the planning calendar.
	cal := c.Do(t, http.MethodGet, "/calendar?from=2026-12-15&to=2027-01-31", nil).Expect(t, http.StatusOK).List()
	var seen []string
	for _, x := range cal {
		m := x.(map[string]any)
		if m["kind"] == "document_expires" {
			if m["entity_type"] != "renewal_document" || m["amount"] != nil {
				t.Fatalf("calendar item = %v", m)
			}
			seen = append(seen, m["title"].(string)+":"+m["status"].(string))
		}
	}
	if strings.Join(seen, ",") != "Car PUC:overdue,Asha's passport:expected" {
		t.Fatalf("calendar documents = %v", seen)
	}

	// Reminders: once per window, never naming the document; none when they are off.
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := s.WorkerSvcs.Renewals.Reminders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := renewalNotifications(t, c); strings.Join(got, "|") != "A document expires in 19 days." {
		t.Fatalf("notifications = %v", got)
	}
	renewalsClock(t, s, renewalsToday(t).AddDate(0, 0, 14)) // 5 Jan 2027: 5 days left
	if err := s.WorkerSvcs.Renewals.Reminders(ctx); err != nil {
		t.Fatal(err)
	}
	if got := renewalNotifications(t, c); len(got) != 2 || !strings.Contains(strings.Join(got, "|"), "A document expires in 5 days.") {
		t.Fatalf("notifications after a fortnight = %v", got)
	}
	renewalsClock(t, s, renewalsToday(t))

	// Renew: a later date, the reminders start again; versions are checked.
	c.Do(t, http.MethodPost, "/renewals/"+id+"/renew", map[string]any{"expires_on": "2027-01-01", "version": 1}).Expect(t, http.StatusUnprocessableEntity)
	c.Do(t, http.MethodPost, "/renewals/"+id+"/renew", map[string]any{"expires_on": "2037-01-10", "version": 9}).Expect(t, http.StatusConflict)
	r := c.Do(t, http.MethodPost, "/renewals/"+id+"/renew", map[string]any{"expires_on": "2037-01-10", "issued_on": "2026-12-20", "version": 1}).
		Expect(t, http.StatusOK).Data()
	if r["expires_on"] != "2037-01-10" || r["issued_on"] != "2026-12-20" || r["last_renewed_on"] != "2026-12-22" || r["state"] != "valid" ||
		r["version"] != 2.0 {
		t.Fatalf("renewed = %v", r)
	}

	// Update: change and clear fields; a number in the holder is refused.
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/renewals/"+id, map[string]any{"holder_label": "DL MH1220110012345", "version": 2}),
		http.StatusUnprocessableEntity, "masked_only")
	u := c.Do(t, http.MethodPatch, "/renewals/"+id, map[string]any{"holder_label": "", "remind_days_before": 90, "notes": "Keep in the blue folder",
		"version": 2}).Expect(t, http.StatusOK).Data()
	if _, ok := u["holder_label"]; ok || u["remind_days_before"] != 90.0 || u["notes"] != "Keep in the blue folder" {
		t.Fatalf("updated = %v", u)
	}

	// Search by label, never by number.
	if hs := c.Do(t, http.MethodGet, "/search?q=asha&scope=documents", nil).Expect(t, http.StatusOK).Data()["documents"].([]any); len(hs) != 1 {
		t.Fatalf("search hits = %v", hs)
	}
	if hs := c.Do(t, http.MethodGet, "/search?q=Z567&scope=documents", nil).Expect(t, http.StatusOK).Data()["documents"].([]any); len(hs) != 0 {
		t.Fatalf("search by number found %v", hs)
	}

	// Archive: out of the list, the calendar and the reminders; cannot be renewed until restored.
	pucID := puc["id"].(string)
	c.Do(t, http.MethodPost, "/renewals/"+pucID+"/archive", map[string]any{"version": 1}).Expect(t, http.StatusOK)
	if l := c.Do(t, http.MethodGet, "/renewals", nil).Expect(t, http.StatusOK).List(); len(l) != 2 {
		t.Fatalf("after archive the list has %d", len(l))
	}
	if l := c.Do(t, http.MethodGet, "/renewals?show=archived", nil).Expect(t, http.StatusOK).List(); len(l) != 1 ||
		l[0].(map[string]any)["state"] != "archived" {
		t.Fatalf("archived list = %v", l)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/renewals/"+pucID+"/renew", map[string]any{"expires_on": "2027-06-20", "version": 2}),
		http.StatusUnprocessableEntity, "document_archived")
	c.Do(t, http.MethodPost, "/renewals/"+pucID+"/restore", map[string]any{"version": 2}).Expect(t, http.StatusOK)

	// Delete (versioned).
	c.Do(t, http.MethodDelete, "/renewals/"+pucID+"?version=1", nil).Expect(t, http.StatusConflict)
	c.Do(t, http.MethodDelete, "/renewals/"+pucID+"?version=3", nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodGet, "/renewals/"+pucID, nil).Expect(t, http.StatusNotFound)
}

func TestRenewalDocumentCapExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	renewalsClock(t, s, renewalsToday(t))
	owner := newPerson(t, s, "keeper", nil)
	c := owner.c

	// Fair use: 300 documents, archived ones included.
	s.Env.ExecWorker(t, `insert into renewal_documents (user_id, kind, label, expires_on, archived_at)
		select $1, 'other', 'Old ' || g, date '2027-01-01', now() from generate_series(1, 299) g`, owner.id)
	renewalCreate(t, c, map[string]any{"kind": "visa", "label": "Export visa", "ref_last4": "77", "expires_on": "2027-01-05"}).
		Expect(t, http.StatusCreated)
	ttExpectCode(t, renewalCreate(t, c, map[string]any{"kind": "visa", "label": "One too many", "expires_on": "2027-01-05"}),
		http.StatusUnprocessableEntity, "record_limit_reached")
	if lim := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); lim["max_renewal_documents"] != 300.0 {
		t.Fatalf("limits = %v", lim["max_renewal_documents"])
	}
	if err := s.WorkerSvcs.Renewals.Reminders(context.Background()); err != nil {
		t.Fatal(err)
	}

	// The data export carries the documents and the reminder markers.
	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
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
	for name, want := range map[string]string{"renewal_documents.json": "Export visa", "renewal_reminders.json": "expires_soon"} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.200q (want %q)", name, got, want)
		}
	}

	// Account deletion removes them.
	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, owner.id)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"renewal_documents", "renewal_reminders"} {
		if n := workerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, owner.id); n != 0 {
			t.Fatalf("%d rows left in %s after deletion", n, tbl)
		}
	}
}
