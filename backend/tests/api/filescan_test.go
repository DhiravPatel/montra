package api_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"montra/backend/internal/platform/filescan/clamdtest"
	"montra/backend/internal/testutil/apitest"
)

// Upload malware scanning (JOB-001) through the API with a fake clamd that
// speaks the real protocol.

func uploadForScan(t *testing.T, c *apitest.Client, purpose, name, ctype string, body []byte) string {
	t.Helper()
	intent := c.Do(t, http.MethodPost, "/files/upload-intent", map[string]any{"purpose": purpose, "filename": name,
		"content_type": ctype, "size_bytes": len(body)}).Expect(t, http.StatusCreated).Data()
	up := putContent(t, c, intent, body).Expect(t, http.StatusOK).Data()
	if up["status"] != "uploaded" {
		t.Fatalf("upload status = %v", up["status"])
	}
	return intent["file"].(map[string]any)["id"].(string)
}

func expectDetail(t *testing.T, r *apitest.Response, status int, code string) {
	t.Helper()
	r.Expect(t, status)
	details, _ := r.Body["error"].(map[string]any)["details"].([]any)
	if len(details) == 0 || details[0].(map[string]any)["code"] != code {
		t.Fatalf("expected detail %s, got %s", code, r.Raw)
	}
}

// signedDownload fetches a signed download URL for subject (as /access would
// issue it), so the download path itself is checked even when /access
// refuses.
func signedDownload(t *testing.T, s *apitest.Server, fileID, subject string) (*http.Response, []byte) {
	t.Helper()
	signed := s.Svcs.Auth.Signer.SignURL(s.URL, "/api/v1/files/"+fileID+"/content", subject, time.Minute, time.Now())
	resp, err := http.Get(signed) //nolint:noctx // test helper
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func userIDOf(t *testing.T, c *apitest.Client) string {
	t.Helper()
	return c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()["account"].(map[string]any)["id"].(string)
}

func TestUploadScanningCleanAndInfected(t *testing.T) {
	clamd := clamdtest.Start(t)
	s := apitest.New(t, map[string]string{"FILE_SCAN_CLAMD_ADDR": clamd.Addr})
	c, _ := s.Login(t, s.Register(t, "scanclean"))
	other, _ := s.Login(t, s.Register(t, "scanother"))
	uid := userIDOf(t, c)
	ctx := context.Background()

	// Clean upload: processing until the scan job finds it clean.
	content := pngBytes(t)
	id := uploadForScan(t, c, "receipt", "receipt.png", "image/png", content)
	done := c.Do(t, http.MethodPost, "/files/"+id+"/complete", nil).Expect(t, http.StatusOK).Data()
	if done["status"] != "processing" {
		t.Fatalf("complete status = %v, want processing while scanning", done["status"])
	}
	c.Do(t, http.MethodPost, "/files/"+id+"/complete", nil).Expect(t, http.StatusOK) // idempotent
	pending := c.Do(t, http.MethodGet, "/files/"+id+"/access", nil)
	expectDetail(t, pending, http.StatusConflict, "file_scan_pending")
	if pending.Headers.Get("Retry-After") == "" {
		t.Fatal("file_scan_pending without Retry-After")
	}
	if resp, _ := signedDownload(t, s, id, uid); resp.StatusCode != http.StatusConflict {
		t.Fatalf("pending file downloadable: %d", resp.StatusCode)
	}
	// Downstream consumers refuse with the same code while the scan runs.
	expectDetail(t, c.Do(t, http.MethodPost, "/receipts", map[string]any{"file_ids": []string{id}}, "Idempotency-Key", key()),
		http.StatusConflict, "file_scan_pending")
	other.Do(t, http.MethodGet, "/files/"+id+"/access", nil).Expect(t, http.StatusNotFound) // RLS first

	s.RunJobs(t)
	if st := c.Do(t, http.MethodGet, "/files/"+id, nil).Expect(t, http.StatusOK).Data()["status"]; st != "ready" {
		t.Fatalf("status after clean scan = %v", st)
	}
	c.Do(t, http.MethodGet, "/files/"+id+"/access", nil).Expect(t, http.StatusOK)
	if resp, got := signedDownload(t, s, id, uid); resp.StatusCode != http.StatusOK || !bytes.Equal(got, content) {
		t.Fatalf("clean download: %d", resp.StatusCode)
	}
	var scanStatus string
	if err := s.Env.Worker.Pool.QueryRow(ctx, `select scan_status from files where id = $1`, id).Scan(&scanStatus); err != nil || scanStatus != "clean" {
		t.Fatalf("scan_status = %q (%v)", scanStatus, err)
	}
	var audited int
	_ = s.Env.Worker.Pool.QueryRow(ctx, `select count(*) from audit_events where entity_id = $1 and action = 'scanned'
		and actor_kind = 'system' and changes->>'result' = 'clean'`, id).Scan(&audited)
	if audited != 1 {
		t.Fatalf("clean scan audited %d times", audited)
	}
	c.Do(t, http.MethodPost, "/receipts", map[string]any{"file_ids": []string{id}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)

	// Infected upload (the EICAR test file as a CSV statement).
	bad := uploadForScan(t, c, "statement_import", "statement.csv", "text/csv", []byte(clamdtest.EICAR))
	c.Do(t, http.MethodPost, "/files/"+bad+"/complete", nil).Expect(t, http.StatusOK)
	acct := createAccount(t, c, map[string]any{"name": "Scan bank", "account_type": "bank", "currency": "INR", "opening_balance": "100"})["id"]
	expectDetail(t, c.Do(t, http.MethodPost, "/imports", map[string]any{"account_id": acct, "file_id": bad}, "Idempotency-Key", key()),
		http.StatusConflict, "file_scan_pending")
	s.RunJobs(t)
	meta := c.Do(t, http.MethodGet, "/files/"+bad, nil).Expect(t, http.StatusOK).Data()
	if meta["status"] != "quarantined" {
		t.Fatalf("infected file status = %v", meta["status"])
	}
	expectDetail(t, c.Do(t, http.MethodGet, "/files/"+bad+"/access", nil), http.StatusConflict, "file_infected")
	resp, body := signedDownload(t, s, bad, uid)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "file_infected") || strings.Contains(string(body), "EICAR") {
		t.Fatalf("infected download: %d %s", resp.StatusCode, body)
	}
	expectDetail(t, c.Do(t, http.MethodPost, "/imports", map[string]any{"account_id": acct, "file_id": bad}, "Idempotency-Key", key()),
		http.StatusConflict, "file_infected")
	expectDetail(t, c.Do(t, http.MethodPost, "/files/"+bad+"/complete", nil), http.StatusConflict, "file_infected")

	var action, sig string
	if err := s.Env.Worker.Pool.QueryRow(ctx, `select action, changes->>'signature' from audit_events where entity_id = $1 and actor_kind = 'system'`,
		bad).Scan(&action, &sig); err != nil || action != "quarantined" || sig != "Eicar-Test-Signature" {
		t.Fatalf("quarantine audit: %q %q %v", action, sig, err)
	}
	var sev, evUser string
	if err := s.Env.Worker.Pool.QueryRow(ctx, `select severity, user_id::text from security_events where event_type = 'file_malware_detected'
		and details->>'file_id' = $1`, bad).Scan(&sev, &evUser); err != nil || sev != "warning" || evUser != uid {
		t.Fatalf("security event: %q %q %v", sev, evUser, err)
	}
	// The owner can still delete it.
	c.Do(t, http.MethodDelete, "/files/"+bad, nil).Expect(t, http.StatusOK)
	if clamd.Scans() != 2 {
		t.Fatalf("clamd scans = %d, want 2", clamd.Scans())
	}
}

func TestUploadScanningRetriesWhileClamdIsDown(t *testing.T) {
	clamd := clamdtest.Start(t)
	clamd.Stop() // connection refused
	s := apitest.New(t, map[string]string{"FILE_SCAN_CLAMD_ADDR": clamd.Addr})
	c, _ := s.Login(t, s.Register(t, "scandown"))
	ctx := context.Background()

	id := uploadForScan(t, c, "transaction_attachment", "doc.png", "image/png", pngBytes(t))
	c.Do(t, http.MethodPost, "/files/"+id+"/complete", nil).Expect(t, http.StatusOK)
	if _, err := s.Worker.Drain(ctx, 1); err != nil {
		t.Fatal(err)
	}
	var status, code string
	var attempts int
	if err := s.Env.Worker.Pool.QueryRow(ctx, `select status, coalesce(last_error_code,''), attempts from jobs
		where type = 'files.scan' and payload->>'file_id' = $1`, id).Scan(&status, &code, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "queued" || code != "file_scan_unavailable" || attempts != 1 {
		t.Fatalf("scan job after refusal: %s %s %d (want queued for retry)", status, code, attempts)
	}
	expectDetail(t, c.Do(t, http.MethodGet, "/files/"+id+"/access", nil), http.StatusConflict, "file_scan_pending")

	// Retries exhausted: the file is marked error and consumers are told.
	s.Env.ExecWorker(t, `update jobs set attempts = max_attempts - 1, run_after = now() where type = 'files.scan' and payload->>'file_id' = $1`, id)
	if _, err := s.Worker.Drain(ctx, 1); err != nil {
		t.Fatal(err)
	}
	_ = s.Env.Worker.Pool.QueryRow(ctx, `select status from jobs where type = 'files.scan' and payload->>'file_id' = $1`, id).Scan(&status)
	if status != "dead" {
		t.Fatalf("job status = %s, want dead", status)
	}
	expectDetail(t, c.Do(t, http.MethodGet, "/files/"+id+"/access", nil), http.StatusConflict, "file_scan_failed")

	// clamd is back; an operator retry scans again and the file becomes ready.
	clamd.Restart(t)
	s.Env.ExecWorker(t, `update jobs set status = 'queued', run_after = now(), max_attempts = attempts + 1, finished_at = null
		where type = 'files.scan' and payload->>'file_id' = $1`, id)
	s.RunJobs(t)
	if st := c.Do(t, http.MethodGet, "/files/"+id, nil).Expect(t, http.StatusOK).Data()["status"]; st != "ready" {
		t.Fatalf("status after recovery = %v", st)
	}
	c.Do(t, http.MethodGet, "/files/"+id+"/access", nil).Expect(t, http.StatusOK)
}

// With scanning off (the default) uploads are skipped and ready at once.
func TestUploadScanningOffMarksSkipped(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "scanoff"))
	id := uploadForScan(t, c, "receipt", "r.png", "image/png", pngBytes(t))
	if st := c.Do(t, http.MethodPost, "/files/"+id+"/complete", nil).Expect(t, http.StatusOK).Data()["status"]; st != "ready" {
		t.Fatalf("status = %v", st)
	}
	var scan string
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select scan_status from files where id = $1`, id).Scan(&scan); err != nil || scan != "skipped" {
		t.Fatalf("scan_status = %q (%v)", scan, err)
	}
	c.Do(t, http.MethodGet, "/files/"+id+"/access", nil).Expect(t, http.StatusOK)
}

// The database refuses scan verdicts from the API role (migration 000035).
func TestScanVerdictsAreWorkerOnly(t *testing.T) {
	clamd := clamdtest.Start(t)
	s := apitest.New(t, map[string]string{"FILE_SCAN_CLAMD_ADDR": clamd.Addr})
	c, _ := s.Login(t, s.Register(t, "scanguard"))
	uid := userIDOf(t, c)
	id := uploadForScan(t, c, "receipt", "r.png", "image/png", pngBytes(t))
	c.Do(t, http.MethodPost, "/files/"+id+"/complete", nil).Expect(t, http.StatusOK)
	ctx := context.Background()
	for _, sql := range []string{
		`update files set scan_status = 'clean' where id = $1`,
		`update files set status = 'ready' where id = $1`,
	} {
		tx, err := s.Env.App.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `select set_config('montra.user_id', $1, true)`, uid); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, sql, id)
		_ = tx.Rollback(ctx)
		if err == nil || !strings.Contains(err.Error(), "42501") {
			t.Fatalf("%s: err = %v, want 42501", sql, err)
		}
	}
}
