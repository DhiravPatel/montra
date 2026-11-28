package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/observability"
)

// hardeningRouter builds the production router (all middleware, health,
// the versioned API) around db, plus test-only operations that panic, fail
// with a raw database error or wait for the request deadline.
func hardeningRouter(t *testing.T, db *database.DB, extra map[string]string) http.Handler {
	t.Helper()
	vals := map[string]string{
		"APP_ENV": "test", "DATABASE_URL": "postgres://unused/none", "DATA_ENCRYPTION_KEYS": "t1:KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio=",
		"URL_SIGNING_KEY": "KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio=", "EMAIL_PROVIDER": "dev_mailbox", "STORAGE_PROVIDER": "local_disk",
		"STORAGE_LOCAL_DIR": t.TempDir(), "AUTH_COOKIE_SECURE": "false",
	}
	for k, v := range extra {
		vals[k] = v
	}
	cfg, err := config.LoadFrom(func(k string) (string, bool) { v, ok := vals[k]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	d := Deps{Cfg: cfg, DB: db, Metrics: observability.New("montra-hardening")}
	svcs, err := NewServices(d)
	if err != nil {
		t.Fatal(err)
	}
	h, api := NewRouter(d, svcs)
	type out = httpx.Response[httpx.Empty]
	httpx.Public(api, httpx.Op("test-panic", http.MethodGet, "/test/panic", "panics"), func(context.Context, *struct{}) (*out, error) {
		panic("boom: select secret from users")
	})
	httpx.Public(api, httpx.Op("test-db-error", http.MethodGet, "/test/db-error", "raw database error"),
		func(context.Context, *struct {
			Code string `query:"code"`
		}) (*out, error) {
			return nil, &pgconn.PgError{Severity: "ERROR", Code: "23505", Message: "duplicate key value violates unique constraint \"users_email_key\"",
				Detail: "Key (email)=(secret@example.com) already exists.", TableName: "users", ConstraintName: "users_email_key"}
		})
	httpx.Public(api, httpx.Op("test-mapped-db-error", http.MethodGet, "/test/mapped-db-error", "mapped database error"),
		func(context.Context, *struct{}) (*out, error) {
			return nil, database.MapError(fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23503",
				Message: "insert or update on table \"transactions\" violates foreign key constraint \"transactions_account_id_fkey\""}))
		})
	httpx.Public(api, httpx.Op("test-slow", http.MethodGet, "/test/slow", "waits for the deadline"),
		func(ctx context.Context, _ *struct{}) (*out, error) {
			select {
			case <-ctx.Done():
				return nil, database.MapError(ctx.Err())
			case <-time.After(5 * time.Second):
				return httpx.Done(ctx), nil
			}
		})
	return h
}

func hardeningGet(t *testing.T, h http.Handler, method, path string, body io.Reader) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	var m map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	return rec, m
}

// hardeningEnvelope asserts the generic error envelope with the response's
// request id and no internal detail.
func hardeningEnvelope(t *testing.T, name string, rec *httptest.ResponseRecorder, body map[string]any, status int, code string) {
	t.Helper()
	e, _ := body["error"].(map[string]any)
	if rec.Code != status || e == nil || e["code"] != code {
		t.Fatalf("%s: want %d %s, got %d %s", name, status, code, rec.Code, rec.Body)
	}
	if rid, _ := e["request_id"].(string); rid == "" || rid != rec.Header().Get("X-Request-ID") {
		t.Fatalf("%s: request_id %q vs X-Request-ID %q", name, rid, rec.Header().Get("X-Request-ID"))
	}
	for _, leak := range []string{"pq:", "ERROR:", "SQLSTATE", "duplicate key", "constraint", "_fkey", "_key", "users", "transactions", "secret",
		"goroutine", ".go:", "panic", "boom"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Fatalf("%s: body leaks %q: %s", name, leak, rec.Body)
		}
	}
}

// BE-005 and API-008 through the real router: a handler panic, raw and
// mapped database errors, and an expired request deadline each answer in
// the documented envelope with a request id, never internal text.
func TestRouterPanicsAndDatabaseErrorsAreSafe(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	h := hardeningRouter(t, nil, map[string]string{"HTTP_REQUEST_TIMEOUT": "100ms"})

	rec, body := hardeningGet(t, h, http.MethodGet, "/api/v1/test/panic", nil)
	hardeningEnvelope(t, "panic", rec, body, http.StatusInternalServerError, "INTERNAL_ERROR")
	if !strings.Contains(logs.String(), "panic recovered") || !strings.Contains(logs.String(), "goroutine") {
		t.Fatalf("the panic and its stack must be logged: %.300s", logs.String())
	}
	// The process keeps serving after a panic.
	rec, _ = hardeningGet(t, h, http.MethodGet, "/health/live", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("live after panic = %d", rec.Code)
	}

	rec, body = hardeningGet(t, h, http.MethodGet, "/api/v1/test/db-error", nil)
	hardeningEnvelope(t, "raw db error", rec, body, http.StatusInternalServerError, "INTERNAL_ERROR")
	rec, body = hardeningGet(t, h, http.MethodGet, "/api/v1/test/mapped-db-error", nil)
	hardeningEnvelope(t, "mapped db error", rec, body, http.StatusInternalServerError, "INTERNAL_ERROR")

	start := time.Now()
	rec, body = hardeningGet(t, h, http.MethodGet, "/api/v1/test/slow", nil)
	hardeningEnvelope(t, "request timeout", rec, body, http.StatusGatewayTimeout, "TIMEOUT")
	if el := time.Since(start); el > 2*time.Second {
		t.Fatalf("request ran %v past its 100ms timeout", el)
	}

	// Wrong method on a known route: envelope plus the Allow header.
	rec, body = hardeningGet(t, h, http.MethodDelete, "/api/v1/test/panic", nil)
	hardeningEnvelope(t, "method not allowed", rec, body, http.StatusMethodNotAllowed, "BAD_REQUEST")
	if allow := rec.Header().Values("Allow"); !slices.Equal(allow, []string{http.MethodGet}) {
		t.Fatalf("Allow = %v", allow)
	}
}

// BE-002: the global body limit (largest upload + 1 MiB) answers 413 in the
// envelope before any handler; Huma's per-operation limit (1 MiB by
// default) does the same for ordinary JSON operations.
func TestRouterBodyLimits(t *testing.T) {
	h := hardeningRouter(t, nil, map[string]string{"STORAGE_MAX_UPLOAD_BYTES": "1024"})
	big := bytes.Repeat([]byte("x"), 1024+(1<<20)+1)
	rec, body := hardeningGet(t, h, http.MethodPost, "/api/v1/auth/login", bytes.NewReader(big))
	hardeningEnvelope(t, "global limit", rec, body, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE")

	h = hardeningRouter(t, nil, nil)
	op := []byte(`{"email":"` + strings.Repeat("a", 1<<20) + `@example.com","password":"x"}`)
	rec, body = hardeningGet(t, h, http.MethodPost, "/api/v1/auth/login", bytes.NewReader(op))
	hardeningEnvelope(t, "operation limit", rec, body, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE")
}

// BE-005: liveness never touches dependencies; readiness is 503 when the
// database is missing or unreachable and 200 when it answers.
func TestHealthLiveAndReady(t *testing.T) {
	check := func(name string, h http.Handler, status int, db string) {
		t.Helper()
		rec, body := hardeningGet(t, h, http.MethodGet, "/health/live", nil)
		if rec.Code != http.StatusOK || body["status"] != "ok" {
			t.Fatalf("%s: live = %d %s", name, rec.Code, rec.Body)
		}
		rec, body = hardeningGet(t, h, http.MethodGet, "/health/ready", nil)
		checks, _ := body["checks"].(map[string]any)
		wantLabel := "ok"
		if status != http.StatusOK {
			wantLabel = "unavailable"
		}
		if rec.Code != status || body["status"] != wantLabel || checks["database"] != db || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: ready = %d %s", name, rec.Code, rec.Body)
		}
		for _, leak := range []string{"postgres://", "password", "dial", "closed pool"} {
			if strings.Contains(rec.Body.String(), leak) {
				t.Fatalf("%s: readiness leaks %q: %s", name, leak, rec.Body)
			}
		}
	}
	check("no database", hardeningRouter(t, nil, nil), http.StatusServiceUnavailable, "not_configured")

	url := os.Getenv("TEST_DATABASE_APP_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_APP_URL not set (source backend/.env.local)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Open(ctx, database.Options{URL: url, AppName: "montra-test-health", MaxConns: 2})
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	h := hardeningRouter(t, db, nil)
	check("live database", h, http.StatusOK, "ok")
	db.Close()
	check("closed pool", h, http.StatusServiceUnavailable, "unavailable")
}
