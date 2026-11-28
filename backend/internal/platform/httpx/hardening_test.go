package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/logging"
)

// internalFragments must never appear in a response body (API-008).
var internalFragments = []string{
	"pq:", "ERROR:", "SQLSTATE", "pgx", "pgconn", "duplicate key", "violates", "constraint", "_key", "_fkey",
	"relation", "users", "secret-cause", "goroutine", ".go:", "runtime error", "panic", "stack", "boom",
}

// decodeEnvelope asserts the standard error envelope and returns it.
func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder, status int, code apperr.Code) ErrorObject {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type = %q", ct)
	}
	var env struct {
		Error *ErrorObject `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Error == nil {
		t.Fatalf("not an error envelope: %s", rec.Body)
	}
	if env.Error.Code != string(code) || env.Error.Message == "" || env.Error.Details == nil {
		t.Fatalf("envelope = %+v", env.Error)
	}
	for _, f := range internalFragments {
		if strings.Contains(rec.Body.String(), f) {
			t.Fatalf("body leaks %q: %s", f, rec.Body)
		}
	}
	return *env.Error
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(logging.New(&buf, "debug", "json"))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

// BE-005: a panicking handler answers 500 in the generic envelope with the
// request id; the panic value and stack go to the log only.
func TestRecovererAnswersGenericEnvelopeWithRequestID(t *testing.T) {
	logs := captureLogs(t)
	for name, val := range map[string]any{
		"string":  "boom: select * from users where email = 'secret-cause'",
		"error":   fmt.Errorf("boom: %w", &pgconn.PgError{Code: "23505", Message: "duplicate key value violates unique constraint \"users_email_key\""}),
		"runtime": nil, // index out of range below
	} {
		h := RequestID(Recoverer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			if val == nil {
				var none []int
				_ = none[len(r.URL.Path)] // runtime error: index out of range
			}
			panic(val)
		})))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/accounts", strings.NewReader(`{}`)))
		e := decodeEnvelope(t, rec, http.StatusInternalServerError, apperr.CodeInternal)
		if e.Message != "An unexpected error occurred." {
			t.Fatalf("%s: message = %q", name, e.Message)
		}
		if _, err := uuid.Parse(e.RequestID); err != nil || e.RequestID != rec.Header().Get("X-Request-ID") {
			t.Fatalf("%s: request id %q vs header %q", name, e.RequestID, rec.Header().Get("X-Request-ID"))
		}
	}
	// A caller-supplied request id is echoed in both places.
	rid := uuid.NewString()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-Request-ID", rid)
	RequestID(Recoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))).ServeHTTP(rec, req)
	if e := decodeEnvelope(t, rec, 500, apperr.CodeInternal); e.RequestID != rid {
		t.Fatalf("request id = %q, want %q", e.RequestID, rid)
	}
	// The log has the panic and the stack, correlated by request id.
	if l := logs.String(); !strings.Contains(l, "panic recovered") || !strings.Contains(l, "goroutine") || !strings.Contains(l, rid) {
		t.Fatalf("log misses the panic, stack or request id: %.500s", l)
	}
}

// http.ErrAbortHandler is how handlers abort a response on purpose; the
// recoverer must let it through to net/http.
func TestRecovererRepanicsAbortHandler(t *testing.T) {
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler { //nolint:errorlint // identity check on the re-panicked value
			t.Fatalf("recovered %v, want http.ErrAbortHandler", rec)
		}
	}()
	Recoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	t.Fatal("ErrAbortHandler was swallowed")
}

// API-008: database failures reach clients as stable codes only. The SQL,
// constraint and table names stay in the cause (logged, never serialized).
func TestDatabaseErrorsNeverReachTheBody(t *testing.T) {
	_ = captureLogs(t)
	pg := func(code string) error {
		return fmt.Errorf("insert user: %w", &pgconn.PgError{Severity: "ERROR", Code: code,
			Message: "duplicate key value violates unique constraint \"users_email_key\"", Detail: "Key (email)=(secret-cause@example.com) already exists.",
			TableName: "users", ConstraintName: "users_email_key", File: "nbtinsert.c", Routine: "_bt_check_unique"})
	}
	cases := []struct {
		err    error
		status int
		code   apperr.Code
	}{
		{pg("23505"), 500, apperr.CodeInternal}, // unique violation not handled by the service
		{pg("23503"), 500, apperr.CodeInternal}, // foreign key
		{pg("23514"), 500, apperr.CodeInternal}, // check constraint
		{pg("42P01"), 500, apperr.CodeInternal}, // undefined table
		{pg("42601"), 500, apperr.CodeInternal}, // syntax error
		{pg(database.SQLStateInsufficientPriv), 403, apperr.CodeForbidden},
		{pg(database.SQLStateQueryCanceled), 504, apperr.CodeTimeout},
		{pg(database.SQLStateSerializationFailure), 409, apperr.CodeConflict},
		{pg(database.SQLStateDeadlock), 409, apperr.CodeConflict},
		{errors.New("pq: relation \"users\" does not exist (secret-cause)"), 500, apperr.CodeInternal},
		{fmt.Errorf("query: %w", context.DeadlineExceeded), 504, apperr.CodeTimeout},
	}
	for _, tc := range cases {
		mapped := database.MapError(tc.err)
		rec := httptest.NewRecorder()
		WriteError(rec, httptest.NewRequest(http.MethodGet, "/", nil), mapped)
		decodeEnvelope(t, rec, tc.status, tc.code)
		// Through Huma's error model (handler return values) as well.
		resp := BuildError(context.Background(), 500, "framework text", mapped)
		b, _ := json.Marshal(resp)
		if resp.Status() != tc.status {
			t.Fatalf("BuildError status = %d, want %d", resp.Status(), tc.status)
		}
		for _, f := range internalFragments {
			if strings.Contains(string(b), f) {
				t.Fatalf("BuildError body leaks %q: %s", f, b)
			}
		}
	}
	// Framework errors with internal text keep only the safe message.
	resp := BuildError(context.Background(), 500, "cannot read request body: pq: secret-cause", errors.New("goroutine 1 [running]: main.go:12"))
	b, _ := json.Marshal(resp)
	for _, f := range internalFragments {
		if strings.Contains(string(b), f) {
			t.Fatalf("framework 500 leaks %q: %s", f, b)
		}
	}
}

// BE-002: bodies over the limit are refused before the handler runs (by
// Content-Length) or cut off while reading (chunked bodies).
func TestBodyLimit(t *testing.T) {
	const max = 1024
	var called bool
	var readErr error
	var read int
	h := RequestID(BodyLimit(max)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		var n int64
		n, readErr = io.Copy(io.Discard, r.Body)
		read = int(n)
		w.WriteHeader(http.StatusNoContent)
	})))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(make([]byte, max+1))))
	e := decodeEnvelope(t, rec, http.StatusRequestEntityTooLarge, apperr.CodePayloadTooLarge)
	if called || e.RequestID == "" || e.RequestID != rec.Header().Get("X-Request-ID") {
		t.Fatalf("oversized declared body: handler called=%v, request id %q", called, e.RequestID)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(make([]byte, max))))
	if rec.Code != http.StatusNoContent || !called || readErr != nil || read != max {
		t.Fatalf("body at the limit: %d called=%v read=%d err=%v", rec.Code, called, read, readErr)
	}

	// Unknown length (chunked): the reader stops at the limit with a
	// MaxBytesError the handler can map.
	called = false
	req := httptest.NewRequest(http.MethodPost, "/", io.MultiReader(bytes.NewReader(make([]byte, 3*max))))
	req.ContentLength = -1
	h.ServeHTTP(httptest.NewRecorder(), req)
	var mbe *http.MaxBytesError
	if !called || !errors.As(readErr, &mbe) || mbe.Limit != max || read > max {
		t.Fatalf("chunked oversized body: called=%v read=%d err=%v", called, read, readErr)
	}
}

// BE-002: the request context carries the timeout (exempt prefixes are
// unbounded) and a handler waiting on it is released when it expires.
func TestTimeoutBoundsTheRequestContext(t *testing.T) {
	const d = 50 * time.Millisecond
	var deadline time.Time
	var hasDeadline bool
	var waitErr error
	h := Timeout(d, "/api/v1/files/")(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		deadline, hasDeadline = r.Context().Deadline()
		if r.URL.Query().Get("wait") != "" {
			select {
			case <-r.Context().Done():
				waitErr = r.Context().Err()
			case <-time.After(5 * time.Second):
				waitErr = errors.New("not cancelled")
			}
		}
	}))
	start := time.Now()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/accounts", nil))
	if !hasDeadline || deadline.Before(start) || deadline.After(start.Add(d+time.Second)) {
		t.Fatalf("deadline = %v (set %v), started %v", deadline, hasDeadline, start)
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/api/v1/files/abc/content", nil))
	if hasDeadline {
		t.Fatal("exempt upload route got a deadline")
	}
	start = time.Now()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/accounts?wait=1", nil))
	if !errors.Is(waitErr, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Fatalf("waiting handler: err=%v after %v", waitErr, time.Since(start))
	}
	// The mapped error is the documented 504 TIMEOUT envelope.
	rec := httptest.NewRecorder()
	WriteError(rec, httptest.NewRequest(http.MethodGet, "/", nil), database.MapError(waitErr))
	decodeEnvelope(t, rec, http.StatusGatewayTimeout, apperr.CodeTimeout)
}

// BE-002: when the client goes away the request context is cancelled, so
// database work started for it stops.
func TestClientDisconnectCancelsTheRequestContext(t *testing.T) {
	started := make(chan struct{})
	done := make(chan error, 1)
	srv := httptest.NewServer(Timeout(time.Minute)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
			done <- r.Context().Err()
		case <-time.After(10 * time.Second):
			done <- errors.New("not cancelled")
		}
	})))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	go func() {
		<-started
		cancel()
	}()
	resp, err := http.DefaultClient.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("request completed although the client cancelled it")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("handler context error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("handler never saw the cancellation")
	}
}
