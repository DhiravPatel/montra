package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/storage"
	"montra/backend/internal/testutil/apitest"
)

// Round 10 production jobs (JOB-001): image previews (files.preview),
// analytics daily rollups (analytics.rollup) and search indexing
// (search.index), end to end through the API, the outbox and the worker.

// r10JPEG is an opaque w×h gradient JPEG.
func r10JPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(x * 255 / w), G: uint8(y * 255 / h), B: 90, A: 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// r10Upload uploads and completes a file, returning its id.
func r10Upload(t *testing.T, c *apitest.Client, purpose, name, ctype string, body []byte) string {
	t.Helper()
	intent := c.Do(t, http.MethodPost, "/files/upload-intent", map[string]any{"purpose": purpose, "filename": name,
		"content_type": ctype, "size_bytes": len(body)}).Expect(t, http.StatusCreated).Data()
	putContent(t, c, intent, body).Expect(t, http.StatusOK)
	id := intent["file"].(map[string]any)["id"].(string)
	if st := c.Do(t, http.MethodPost, "/files/"+id+"/complete", nil).Expect(t, http.StatusOK).Data()["status"]; st != "ready" {
		t.Fatalf("complete status = %v", st)
	}
	return id
}

// r10Get fetches a signed link on the test server (the API signs links
// with its configured public base URL; the signature covers the path).
func r10Get(t *testing.T, s *apitest.Server, rawURL string) (*http.Response, []byte) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.URL + u.Path + "?" + u.RawQuery) //nolint:noctx // test helper
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func r10VariantKeys(t *testing.T, s *apitest.Server, fileID string) []string {
	t.Helper()
	var keys []string
	err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `select object_key from file_variants where file_id = $1 order by variant`, fileID)
		if err != nil {
			return err
		}
		keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func r10Enqueue(t *testing.T, s *apitest.Server, spec jobs.Spec) {
	t.Helper()
	if err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		_, _, err := jobs.Enqueue(context.Background(), tx, spec)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// Upload → (scan skipped) → ready → files.preview renders thumb and
// preview → /access?variant= links to them under the same authorization;
// before the job the link falls back to the original with a note; variants
// count towards the allowance, are never made for non-images, and go away
// with the file.
func TestPreviewJobRendersVariantsThroughUploadAndAccess(t *testing.T) {
	s := apitest.New(t, nil) // no clamd: scan_status skipped, the job still runs
	c, _ := s.Login(t, s.Register(t, "r10preview"))
	other, _ := s.Login(t, s.Register(t, "r10previewother"))
	otherID := userIDOf(t, other)
	ctx := context.Background()

	id := r10Upload(t, c, "receipt", "photo.jpg", "image/jpeg", r10JPEG(t, 600, 400))
	pending := c.Do(t, http.MethodGet, "/files/"+id+"/access?variant=thumb", nil).Expect(t, http.StatusOK).Data()
	if pending["variant"] != "original" || pending["note"] != "variant_pending" || !strings.Contains(pending["url"].(string), "/content?") {
		t.Fatalf("before the job: %v", pending)
	}
	c.Do(t, http.MethodGet, "/files/"+id+"/access?variant=huge", nil).Expect(t, http.StatusUnprocessableEntity)
	usedBefore := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()["storage_used_bytes"].(float64)

	s.RunJobs(t)
	keys := r10VariantKeys(t, s, id)
	if len(keys) != 2 {
		var row string
		_ = s.Env.Worker.Pool.QueryRow(ctx, `select row(status, scan_status, detected_mime, purpose, size_bytes)::text from files where id = $1`, id).Scan(&row)
		t.Fatalf("variants after the job: %v (file %s)", keys, row)
	}
	thumb := c.Do(t, http.MethodGet, "/files/"+id+"/access?variant=thumb", nil).Expect(t, http.StatusOK).Data()
	if thumb["variant"] != "thumb" || thumb["note"] != nil || thumb["width"] != 256.0 || thumb["height"] != 171.0 ||
		thumb["content_type"] != "image/jpeg" || thumb["filename"] != "photo-thumb.jpg" || !strings.Contains(thumb["url"].(string), "/variants/thumb?") {
		t.Fatalf("thumb access: %v", thumb)
	}
	resp, body := r10Get(t, s, thumb["url"].(string))
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "inline") ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), "photo-thumb.jpg") || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("thumb download: %d %v", resp.StatusCode, resp.Header)
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil || img.Bounds().Dx() != 256 || img.Bounds().Dy() != 171 {
		t.Fatalf("thumb bytes: %v %v", err, img)
	}
	if bytes.Contains(body, []byte("Exif")) {
		t.Fatal("thumb carries metadata")
	}
	preview := c.Do(t, http.MethodGet, "/files/"+id+"/access?variant=preview", nil).Expect(t, http.StatusOK).Data()
	if preview["variant"] != "preview" || preview["width"] != 600.0 || preview["height"] != 400.0 {
		t.Fatalf("preview is upscaled or missing: %v", preview)
	}
	original := c.Do(t, http.MethodGet, "/files/"+id+"/access", nil).Expect(t, http.StatusOK).Data()
	if original["variant"] != "original" || original["note"] != nil || original["width"] != nil {
		t.Fatalf("original access: %v", original)
	}
	if usedAfter := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()["storage_used_bytes"].(float64); usedAfter <= usedBefore {
		t.Fatalf("variants not counted in the allowance: %v → %v", usedBefore, usedAfter)
	}

	// Authorization is the file's: another user gets nothing, with or
	// without a signature; a signature for one path opens no other.
	other.Do(t, http.MethodGet, "/files/"+id+"/access?variant=thumb", nil).Expect(t, http.StatusNotFound)
	forged := s.Svcs.Auth.Signer.SignURL(s.URL, "/api/v1/files/"+id+"/variants/thumb", otherID, time.Minute, time.Now())
	if resp, _ := r10Get(t, s, forged); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("other user's signed variant link: %d", resp.StatusCode)
	}
	if resp, _ := r10Get(t, s, strings.Replace(thumb["url"].(string), "/variants/thumb?", "/variants/preview?", 1)); resp.StatusCode != http.StatusGone {
		t.Fatalf("thumb signature accepted for preview: %d", resp.StatusCode)
	}

	// Idempotent: a second run leaves the stored variants alone.
	r10Enqueue(t, s, jobs.Spec{Type: "files.preview", Payload: map[string]string{"file_id": id}, DedupeKey: "r10-rerun:" + id})
	s.RunJobs(t)
	if again := r10VariantKeys(t, s, id); !reflect.DeepEqual(again, keys) {
		t.Fatalf("re-run replaced the variants: %v → %v", keys, again)
	}

	// Not an image for previews: the link serves the original and says why.
	csv := r10Upload(t, c, "statement_import", "bank.csv", "text/csv", []byte("date,amount,description\n2026-01-05,-12.50,Coffee\n"))
	s.RunJobs(t)
	if a := c.Do(t, http.MethodGet, "/files/"+csv+"/access?variant=thumb", nil).Expect(t, http.StatusOK).Data(); a["variant"] != "original" || a["note"] != "variant_unavailable" {
		t.Fatalf("csv access: %v", a)
	}
	if n := len(r10VariantKeys(t, s, csv)); n != 0 {
		t.Fatalf("variants for a CSV: %d", n)
	}

	// Deleting the file deletes its variants: rows and objects.
	c.Do(t, http.MethodDelete, "/files/"+id, nil).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if n := len(r10VariantKeys(t, s, id)); n != 0 {
		t.Fatalf("variant rows survive deletion: %d", n)
	}
	for _, k := range keys {
		if _, err := s.WorkerSvcs.Store.Open(ctx, storage.AreaPrivate, k); !errors.Is(err, storage.ErrNotFound) {
			t.Fatalf("variant object %s survives deletion: %v", k, err)
		}
	}
	if resp, _ := r10Get(t, s, thumb["url"].(string)); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted variant still served: %d", resp.StatusCode)
	}
}

// r10Series fetches a series endpoint and returns the source and series.
// The test reads series many dozens of times; a short pause keeps it under
// the default read rate limit (600/min, burst 60).
func r10Series(t *testing.T, c *apitest.Client, path string) (string, any) {
	t.Helper()
	time.Sleep(60 * time.Millisecond)
	d := c.Do(t, http.MethodGet, path, nil).Expect(t, http.StatusOK).Data()
	if strings.HasPrefix(path, "/dashboard/summary") {
		return d["trend_source"].(string), d["trend"]
	}
	return d["series_source"].(string), d["series"]
}

// r10RollupMatchesLive asserts every path answers from the rollups and that
// the live query (forced by dropping the user's watermark) gives the same
// series; it then restores the rollups.
func r10RollupMatchesLive(t *testing.T, s *apitest.Server, c *apitest.Client, uid string, paths []string) {
	t.Helper()
	rolled := map[string]any{}
	for _, p := range paths {
		src, series := r10Series(t, c, p)
		if src != "rollup" {
			t.Fatalf("%s answered from %s, want rollup", p, src)
		}
		rolled[p] = series
	}
	s.Env.ExecWorker(t, `delete from analytics_rollup_state where user_id = $1`, uid)
	for _, p := range paths {
		src, live := r10Series(t, c, p)
		if src != "live" {
			t.Fatalf("%s answered from %s without a watermark", p, src)
		}
		if !reflect.DeepEqual(live, rolled[p]) {
			l, _ := json.Marshal(live)
			r, _ := json.Marshal(rolled[p])
			t.Fatalf("%s differs\nlive:   %s\nrollup: %s", p, l, r)
		}
	}
	if err := s.WorkerSvcs.Analytics.RollupUser(context.Background(), uuid.MustParse(uid)); err != nil {
		t.Fatal(err)
	}
}

// r10MerchantID reads a transaction's merchant id (the DTO nests the merchant).
func r10MerchantID(t *testing.T, s *apitest.Server, txID string) string {
	t.Helper()
	var id string
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select merchant_id::text from transactions where id = $1`, txID).Scan(&id); err != nil {
		t.Fatalf("merchant of %s: %v", txID, err)
	}
	return id
}

func r10Version(t *testing.T, c *apitest.Client, id string) float64 {
	t.Helper()
	return c.Do(t, http.MethodGet, "/transactions/"+id, nil).Expect(t, http.StatusOK).Data()["version"].(float64)
}

// Series over windows longer than 62 days come from the rollups once the
// ledger events have been processed, and are identical to the live query in
// day, week and month buckets (Sunday week start), with account, currency
// and overview filters and for the income and spending views; short windows
// and filters the rollups cannot answer stay live; edits, voids, restores
// and moved dates invalidate exactly; other users are never aggregated and
// the API role cannot write rollups.
func TestAnalyticsRollupsMatchLiveSeries(t *testing.T) {
	s := apitest.New(t, nil)
	a, _ := s.Login(t, s.Register(t, "r10rollup"))
	b, _ := s.Login(t, s.Register(t, "r10rollupb"))
	aID, bID := userIDOf(t, a), userIDOf(t, b)
	ctx := context.Background()
	a.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"week_start": 0}).Expect(t, http.StatusOK)

	bank := createAccount(t, a, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)
	savings := createAccount(t, a, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	wallet := createAccount(t, a, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "USD", "opening_balance": "500",
		"include_in_overview": false})["id"].(string)
	inc := createTx(t, a, map[string]any{"type": "income", "account_id": bank, "amount": "50000", "local_date": "2026-02-01", "description": "Salary"})
	exp := createTx(t, a, map[string]any{"type": "expense", "account_id": bank, "amount": "1200.50", "local_date": "2026-02-03",
		"merchant_name": "Grocer", "description": "Groceries"})
	a.Do(t, http.MethodPost, "/transactions/"+exp["id"].(string)+"/refunds", map[string]any{"amount": "200"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	usd := createTx(t, a, map[string]any{"type": "expense", "account_id": wallet, "amount": "20", "local_date": "2026-02-05", "description": "Coffee"})
	createTx(t, a, map[string]any{"type": "expense", "account_id": bank, "amount": "77", "local_date": "2026-02-06", "status": "pending", "description": "Pending"})
	a.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": bank, "to_account_id": savings, "amount": "2000", "local_date": "2026-02-07"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)
	voided := createTx(t, a, map[string]any{"type": "expense", "account_id": bank, "amount": "999", "local_date": "2026-02-08", "description": "Mistake"})
	a.Do(t, http.MethodDelete, "/transactions/"+voided["id"].(string), nil).Expect(t, http.StatusOK)
	// Ten months of history in SQL (no write rate limit, no events: the
	// sweep finds the rows by updated_at).
	for m := 1; m <= 10; m++ {
		r9Clone(t, s, inc["id"].(string), fmt.Sprintf("2026-%02d-02", m), int64(4000000+m*10000))
		r9Clone(t, s, exp["id"].(string), fmt.Sprintf("2026-%02d-11", m), int64(90000+m*1500))
		r9Clone(t, s, exp["id"].(string), fmt.Sprintf("2026-%02d-27", m), int64(30000+m*700))
		r9Clone(t, s, usd["id"].(string), fmt.Sprintf("2026-%02d-15", m), int64(1000+m*100))
	}
	// Another user with their own history in the same months.
	bAcct := createAccount(t, b, map[string]any{"name": "B bank", "account_type": "bank", "currency": "INR", "opening_balance": "100"})["id"].(string)
	bTx := createTx(t, b, map[string]any{"type": "expense", "account_id": bAcct, "amount": "333", "local_date": "2026-02-11", "description": "B spend"})
	for m := 1; m <= 10; m++ {
		r9Clone(t, s, bTx["id"].(string), fmt.Sprintf("2026-%02d-11", m), int64(33300+m))
	}

	long := "from=2026-01-01&to=2026-10-31"
	paths := []string{
		"/analytics/cash-flow?" + long, // 304 days: week buckets
		"/analytics/cash-flow?" + long + "&granularity=month",
		"/analytics/cash-flow?from=2025-12-01&to=2026-11-30&granularity=day", // 365 days, day buckets
		"/analytics/income?" + long,
		"/analytics/expenses?" + long,
		"/analytics/cash-flow?" + long + "&account_id=" + bank,
		"/analytics/cash-flow?" + long + "&currency=USD",
		"/analytics/cash-flow?" + long + "&overview_only=true",
		"/dashboard/summary?" + long,
	}
	before := map[string]any{}
	for _, p := range paths {
		src, series := r10Series(t, a, p)
		if src != "live" {
			t.Fatalf("%s answered from %s before any rollup", p, src)
		}
		before[p] = series
	}
	s.RunJobs(t) // the ledger events queued the user's sweep
	if n := workerCount(t, s, `select count(*) from analytics_rollup_state where user_id = $1`, aID); n != 1 {
		t.Fatalf("rollup state rows = %d", n)
	}
	for _, p := range paths {
		src, series := r10Series(t, a, p)
		if src != "rollup" {
			t.Fatalf("%s answered from %s after the rollup", p, src)
		}
		if !reflect.DeepEqual(series, before[p]) {
			l, _ := json.Marshal(before[p])
			r, _ := json.Marshal(series)
			t.Fatalf("%s differs\nlive:   %s\nrollup: %s", p, l, r)
		}
	}
	for _, p := range []string{
		"/analytics/cash-flow?from=2026-10-01&to=2026-10-31",     // 31 days
		"/analytics/cash-flow?from=2026-08-31&to=2026-10-31",     // exactly 62 days
		"/analytics/cash-flow?" + long + "&include_pending=true", // pending rows are not rolled up
		"/analytics/cash-flow?" + long + "&type=expense",         // a type set the rollups cannot answer
		"/analytics/cash-flow?" + long + "&merchant_id=" + r10MerchantID(t, s, exp["id"].(string)),
	} {
		if src, _ := r10Series(t, a, p); src != "live" {
			t.Fatalf("%s answered from %s, want live", p, src)
		}
	}
	if src, _ := r10Series(t, a, "/analytics/cash-flow?from=2026-08-30&to=2026-10-31"); src != "rollup" { // 63 days
		t.Fatalf("63-day window answered from %s", src)
	}

	// Other users' data is never aggregated into a user's rollups, and
	// rollups are owner-only reads that the API role cannot write.
	if n := workerCount(t, s, `select count(*) from analytics_daily d join financial_accounts fa on fa.id = d.account_id where d.user_id = $1 and fa.user_id <> $1`, aID); n != 0 {
		t.Fatalf("foreign accounts in rollups: %d", n)
	}
	if n := workerCount(t, s, `select count(*) from analytics_daily where user_id = $1`, bID); n == 0 {
		t.Fatal("the other user's rollups were not built")
	}
	r10RollupMatchesLive(t, s, b, bID, []string{"/analytics/cash-flow?" + long})
	err := s.Env.App.WithUserTx(ctx, uuid.MustParse(aID), func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from analytics_daily where user_id = $1`, bID).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			return fmt.Errorf("RLS leaked %d rows", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Env.App.WithUserTx(ctx, uuid.MustParse(aID), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into analytics_daily (user_id, account_id, currency, day) values ($1, $2, 'INR', '2026-01-01')`, aID, bank)
		return err
	}); err == nil {
		t.Fatal("the API role wrote a rollup")
	}

	// Invalidation: right after an edit the series is live (the rollup is
	// stale); after the jobs it is a rollup again and identical to live.
	expID := exp["id"].(string)
	a.Do(t, http.MethodPatch, "/transactions/"+expID, map[string]any{"version": r10Version(t, a, expID), "amount": "1500"}).Expect(t, http.StatusOK)
	if src, series := r10Series(t, a, paths[0]); src != "live" || reflect.DeepEqual(series, before[paths[0]]) {
		t.Fatalf("after an edit: source %s, series unchanged %v", src, reflect.DeepEqual(series, before[paths[0]]))
	}
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, a, aID, paths)
	// Later checks use the week, month and day series plus the dashboard.
	core := []string{paths[0], paths[1], paths[2], paths[8]}
	incID := inc["id"].(string)
	a.Do(t, http.MethodDelete, "/transactions/"+incID, nil).Expect(t, http.StatusOK) // void
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, a, aID, core)
	a.Do(t, http.MethodPost, "/transactions/"+incID+"/restore", nil).Expect(t, http.StatusOK)
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, a, aID, core)
	// Moving a transaction to another month leaves its old day correct too.
	a.Do(t, http.MethodPatch, "/transactions/"+expID, map[string]any{"version": r10Version(t, a, expID), "local_date": "2026-05-20"}).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if n := workerCount(t, s, `select count(*) from analytics_daily where user_id = $1 and day = '2026-02-03' and account_id = $2`, aID, bank); n != 0 {
		t.Fatalf("the day the transaction left still has a rollup row: %d", n)
	}
	r10RollupMatchesLive(t, s, a, aID, core)
	// The hourly sweep runs for everyone without complaint and keeps the
	// rollups fresh.
	r10Enqueue(t, s, jobs.Spec{Type: "analytics.rollup", DedupeKey: "r10-sweep:" + uuid.NewString()})
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, a, aID, core[:2])
}

// r10Found lists the descriptions the transactions section finds for q.
func r10Found(t *testing.T, c *apitest.Client, q string) []string {
	t.Helper()
	var out []string
	for _, h := range c.Do(t, http.MethodGet, "/search?scope=transactions&save=false&q="+q, nil).Expect(t, http.StatusOK).Data()["transactions"].([]any) {
		if d, ok := h.(map[string]any)["description"].(string); ok {
			out = append(out, d)
		}
	}
	return out
}

// The stored search document is filled on insert (description, notes and
// merchant name; word prefixes match), rebuilt by search.index after a
// merchant rename, and backfilled for rows without one, which the ILIKE
// fallback still finds meanwhile; the job records the index health.
func TestSearchIndexJobKeepsStoredDocuments(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "r10search"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	tx := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "350", "description": "Dinner with friends",
		"notes": "birthday", "merchant_name": "Blue Tokai"})
	id := tx["id"].(string)
	for _, q := range []string{"dinn", "friends", "tokai", "birth", "blue+dinner"} {
		if got := r10Found(t, c, q); len(got) != 1 || got[0] != "Dinner with friends" {
			t.Fatalf("q=%s found %v", q, got)
		}
	}
	for _, q := range []string{"%25%25", "inner", "lunch"} { // wildcards and mid-word fragments are not words
		if got := r10Found(t, c, q); len(got) != 0 {
			t.Fatalf("q=%s found %v", q, got)
		}
	}
	var doc string
	if err := s.Env.Worker.Pool.QueryRow(context.Background(), `select search_document::text from transactions where id = $1`, id).Scan(&doc); err != nil || !strings.Contains(doc, "'tokai'") {
		t.Fatalf("document after insert: %q %v", doc, err)
	}

	// A merchant rename is invisible to the row trigger; the job rebuilds.
	mID := r10MerchantID(t, s, id)
	c.Do(t, http.MethodPatch, "/merchants/"+mID, map[string]any{"name": "Third Wave Coffee"}).Expect(t, http.StatusOK)
	if got := r10Found(t, c, "tokai"); len(got) != 1 {
		t.Fatalf("document rebuilt without the job: %v", got)
	}
	runIndex := func() {
		r10Enqueue(t, s, jobs.Spec{Type: "search.index", DedupeKey: "r10-index:" + uuid.NewString()})
		s.RunJobs(t)
	}
	runIndex() // first run: sets the merchant watermark
	c.Do(t, http.MethodPatch, "/merchants/"+mID, map[string]any{"name": "Fourth Wave Coffee"}).Expect(t, http.StatusOK)
	runIndex()
	if got := r10Found(t, c, "tokai"); len(got) != 0 {
		var doc, state string
		_ = s.Env.Worker.Pool.QueryRow(context.Background(), `select search_document::text from transactions where id = $1`, id).Scan(&doc)
		_ = s.Env.Worker.Pool.QueryRow(context.Background(), `select row(merchants_through, pending, indexed_at)::text from search_index_state`).Scan(&state)
		var jobsSeen string
		_ = s.Env.Worker.Pool.QueryRow(context.Background(), `select string_agg(status || ':' || coalesce(last_error_code, '') || ':' || coalesce(last_error, ''), ' | ') from jobs where type = 'search.index'`).Scan(&jobsSeen)
		t.Fatalf("old merchant name still matches: %v (doc %s, state %s, jobs %s)", got, doc, state, jobsSeen)
	}
	if got := r10Found(t, c, "fourth"); len(got) != 1 {
		t.Fatalf("new merchant name not found: %v", got)
	}

	// Backfill: a row without a document still matches through the
	// fallback; the job fills it and reports nothing pending.
	s.Env.ExecWorker(t, `update transactions set search_document = null where id = $1`, id)
	if got := r10Found(t, c, "dinner"); len(got) != 1 {
		t.Fatalf("fallback match: %v", got)
	}
	if got := r10Found(t, c, "fourth"); len(got) != 1 {
		t.Fatalf("fallback merchant match: %v", got)
	}
	runIndex()
	if n := workerCount(t, s, `select count(*) from transactions where id = $1 and search_document is not null`, id); n != 1 {
		t.Fatal("backfill left the row without a document")
	}
	if n := workerCount(t, s, `select pending from search_index_state where id = 1`); n != 0 {
		t.Fatalf("pending after backfill = %d", n)
	}
	if got := r10Found(t, c, "dinn"); len(got) != 1 {
		t.Fatalf("prefix match after backfill: %v", got)
	}
}
