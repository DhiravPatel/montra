package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/testutil/apitest"
)

// heRaw sends raw bytes (not JSON-marshalled) to the full router; path is
// relative to the server root, so routes outside /api/v1 can be hit too.
func heRaw(t *testing.T, c *apitest.Client, method, path, ctype string, body []byte, headers ...string) *apitest.Response {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, c.S.URL+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	req.Header.Set("X-Montra-Client", c.Kind)
	req.Header.Set("X-Forwarded-For", c.IP)
	if c.Bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.Bearer)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	out := &apitest.Response{Status: resp.StatusCode, Raw: raw, Headers: resp.Header}
	_ = json.Unmarshal(raw, &out.Body)
	return out
}

// heLeaks are fragments of internal detail that must never reach a client:
// PostgreSQL and driver messages, constraint and relation names, Go runtime
// and decoder output, source paths and stack traces (spec §6, API-008).
var heLeaks = []string{
	"pq:", "ERROR:", "SQLSTATE", "pgx", "pgconn", "pgerror", "violates", "duplicate key", "constraint",
	"_fkey", "_pkey", "_check", "_key\"", "relation \"", "syntax error at", "column \"",
	"goroutine", ".go:", "/Users/", "/home/", "runtime error", "panic", "stack",
	"Go struct", "Go value", "json: ", "uuid.UUID", "int64", "time.Time", "montra/backend",
	"financial_accounts", "user_id", "set_config", "montra.user_id",
}

// heSafe asserts the response is the documented error envelope
// {"error":{code,message,details,request_id}} with the request id from the
// X-Request-ID header, a known code, and nothing internal in the body.
func heSafe(t *testing.T, name string, r *apitest.Response, status int, code string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("%s: want HTTP %d, got %d: %s", name, status, r.Status, r.Raw)
	}
	if ct := r.Headers.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("%s: content type %q, body %s", name, ct, r.Raw)
	}
	if len(r.Body) != 1 {
		t.Fatalf("%s: body must hold only the error object: %s", name, r.Raw)
	}
	e, ok := r.Body["error"].(map[string]any)
	if !ok {
		t.Fatalf("%s: no error object: %s", name, r.Raw)
	}
	for k := range e {
		if !slices.Contains([]string{"code", "message", "details", "request_id"}, k) {
			t.Fatalf("%s: unexpected error field %q: %s", name, k, r.Raw)
		}
	}
	got, _ := e["code"].(string)
	if code != "" && got != code {
		t.Fatalf("%s: want code %s, got %s", name, code, r.Raw)
	}
	if !slices.Contains(apperr.Codes(), apperr.Code(got)) {
		t.Fatalf("%s: code %q is not in the documented list", name, got)
	}
	if msg, _ := e["message"].(string); strings.TrimSpace(msg) == "" {
		t.Fatalf("%s: empty message: %s", name, r.Raw)
	}
	if _, ok := e["details"].([]any); !ok {
		t.Fatalf("%s: details must be a list: %s", name, r.Raw)
	}
	rid, _ := e["request_id"].(string)
	if _, err := uuid.Parse(rid); err != nil || rid != r.Headers.Get("X-Request-ID") {
		t.Fatalf("%s: request_id %q does not match X-Request-ID %q", name, rid, r.Headers.Get("X-Request-ID"))
	}
	for _, leak := range heLeaks {
		if strings.Contains(string(r.Raw), leak) {
			t.Fatalf("%s: error body contains %q: %s", name, leak, r.Raw)
		}
	}
}

// API-008: a broad set of failing requests (framework, middleware and
// service errors) all answer with the safe envelope.
func TestErrorBodiesNeverLeakInternals(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "errors"))
	anon := s.NewClient("android")
	const js = "application/json"

	acct := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "100"})
	aid := acct["id"].(string)
	tx := createTx(t, c, map[string]any{"account_id": aid, "type": "expense", "amount": "10", "currency": "INR", "occurred_at": "2026-11-10T10:00:00Z"})
	tid := tx["id"].(string)

	cases := []struct {
		name   string
		r      *apitest.Response
		status int
		code   string
	}{
		// Framework: body parsing and schema validation.
		{"malformed json", heRaw(t, c, http.MethodPost, "/api/v1/accounts", js, []byte(`{"name": "x",`), "Idempotency-Key", key()), 400, "VALIDATION_ERROR"},
		{"not json at all", heRaw(t, c, http.MethodPost, "/api/v1/accounts", js, []byte(`select * from users;`), "Idempotency-Key", key()), 400, "VALIDATION_ERROR"},
		{"wrong types", c.Do(t, http.MethodPost, "/accounts", map[string]any{"name": 12, "account_type": true, "currency": []int{1}, "opening_balance": 1.5},
			"Idempotency-Key", key()), 422, "VALIDATION_ERROR"},
		{"unknown property", c.Do(t, http.MethodPost, "/accounts", map[string]any{"name": "x", "account_type": "cash", "currency": "INR", "sql": "drop table"},
			"Idempotency-Key", key()), 422, "VALIDATION_ERROR"},
		{"bad uuid path", c.Do(t, http.MethodGet, "/accounts/not-a-uuid'--", nil), 422, "VALIDATION_ERROR"},
		{"bad query type", c.Do(t, http.MethodGet, "/transactions?limit=lots", nil), 422, "VALIDATION_ERROR"},
		{"bad cursor", c.Do(t, http.MethodGet, "/transactions?cursor=AAAA", nil), 422, "VALIDATION_ERROR"},
		{"repeated query", c.Do(t, http.MethodGet, "/transactions?type=expense&type=income", nil), 422, "VALIDATION_ERROR"},
		{"wrong content type", heRaw(t, c, http.MethodPost, "/api/v1/accounts", "text/xml", []byte(`<a/>`), "Idempotency-Key", key()), 415, ""},
		{"oversized body", heRaw(t, c, http.MethodPost, "/api/v1/accounts", js,
			[]byte(`{"name":"`+strings.Repeat("x", 2<<20)+`"}`), "Idempotency-Key", key()), 413, "PAYLOAD_TOO_LARGE"},
		{"missing idempotency key", c.Do(t, http.MethodPost, "/accounts", map[string]any{"name": "x", "account_type": "cash", "currency": "INR"}), 422, "VALIDATION_ERROR"},
		// Routing.
		{"unknown route", c.Do(t, http.MethodGet, "/no-such-thing", nil), 404, "NOT_FOUND"},
		{"unknown root route", heRaw(t, c, http.MethodGet, "/wp-admin/../etc/passwd", "", nil), 404, "NOT_FOUND"},
		{"wrong method", heRaw(t, c, http.MethodPut, "/api/v1/accounts", js, []byte(`{}`)), 405, "BAD_REQUEST"},
		// Auth.
		{"no session", anon.Do(t, http.MethodGet, "/accounts", nil), 401, "UNAUTHENTICATED"},
		{"garbage bearer", heRaw(t, anon, http.MethodGet, "/api/v1/accounts", "", nil, "Authorization", "Bearer ' or 1=1 --"), 401, "UNAUTHENTICATED"},
		// Service errors: unknown ids, constraints, conflicts and rules.
		{"unknown account", c.Do(t, http.MethodGet, "/accounts/"+uuid.NewString(), nil), 404, "NOT_FOUND"},
		{"unknown transaction", c.Do(t, http.MethodPatch, "/transactions/"+uuid.NewString(), map[string]any{"version": 1, "amount": "1"}), 404, "NOT_FOUND"},
		{"foreign key: account", c.Do(t, http.MethodPost, "/transactions", map[string]any{"account_id": uuid.NewString(), "type": "expense",
			"amount": "1", "currency": "INR", "occurred_at": "2026-11-10T10:00:00Z"}, "Idempotency-Key", key()), 422, "VALIDATION_ERROR"},
		{"foreign key: category", c.Do(t, http.MethodPost, "/transactions", map[string]any{"account_id": aid, "type": "expense",
			"amount": "1", "currency": "INR", "occurred_at": "2026-11-10T10:00:00Z", "category_id": uuid.NewString()}, "Idempotency-Key", key()), 422, ""},
		{"duplicate name", c.Do(t, http.MethodPost, "/categories", map[string]any{"name": "Groceries", "kind": "expense"}), 409, "CONFLICT"},
		{"version conflict", c.Do(t, http.MethodPatch, "/transactions/"+tid, map[string]any{"version": 99, "amount": "2"}), 409, "VERSION_CONFLICT"},
		{"domain rule", c.Do(t, http.MethodPost, "/transactions", map[string]any{"account_id": aid, "type": "expense",
			"amount": "-5", "currency": "INR", "occurred_at": "2026-11-10T10:00:00Z"}, "Idempotency-Key", key()), 422, ""},
	}
	// Idempotency: the same key with a different payload.
	k := key()
	createAccount := func(name string) *apitest.Response {
		return c.Do(t, http.MethodPost, "/accounts", map[string]any{"name": name, "account_type": "cash", "currency": "INR"}, "Idempotency-Key", k)
	}
	createAccount("First").Expect(t, http.StatusCreated)
	cases = append(cases, struct {
		name   string
		r      *apitest.Response
		status int
		code   string
	}{"idempotency key reuse", createAccount("Second"), 409, "IDEMPOTENCY_CONFLICT"})

	for _, tc := range cases {
		heSafe(t, tc.name, tc.r, tc.status, tc.code)
	}
	// 405 keeps the Allow header next to the envelope.
	for _, tc := range cases {
		if tc.name == "wrong method" {
			if allow := tc.r.Headers.Values("Allow"); !slices.Contains(allow, "GET") || !slices.Contains(allow, "POST") || slices.Contains(allow, "PUT") {
				t.Fatalf("405 Allow = %v", allow)
			}
		}
	}
}
