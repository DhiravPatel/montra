package integrations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"montra/backend/internal/platform/breaker"
)

// httpAdapter is a sandbox provider whose calls go to a local test server:
// every method makes exactly one HTTP request. 401 means the user's consent
// expired; other non-2xx answers are provider failures.
type httpAdapter struct {
	base   string
	client *http.Client
}

func (h httpAdapter) Info() ProviderInfo { return ProviderInfo{ID: "sandbox_http"} }
func (h httpAdapter) AuthorizeURL(state, _ string) string {
	return h.base + "/authorize?state=" + state
}
func (h httpAdapter) VerifyWebhook(http.Header, []byte, time.Time) (*WebhookEvent, error) {
	return nil, ErrBadSignature
}

func (h httpAdapter) call(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base+path, nil)
	if err != nil {
		return err
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return ErrConsentExpired
	case resp.StatusCode >= 300:
		return fmt.Errorf("provider status %d", resp.StatusCode)
	}
	return nil
}

func (h httpAdapter) Exchange(ctx context.Context, _, _ string) (*Token, error) {
	if err := h.call(ctx, "/token"); err != nil {
		return nil, err
	}
	return &Token{Access: "a"}, nil
}

func (h httpAdapter) Refresh(ctx context.Context, _ *Token) (*Token, error) {
	if err := h.call(ctx, "/refresh"); err != nil {
		return nil, err
	}
	return &Token{Access: "b"}, nil
}

func (h httpAdapter) Revoke(ctx context.Context, _ *Token) error { return h.call(ctx, "/revoke") }

func (h httpAdapter) Fetch(ctx context.Context, _ *Token, _ string) (*Batch, error) {
	if err := h.call(ctx, "/fetch"); err != nil {
		return nil, err
	}
	return &Batch{}, nil
}

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// OPS-003: a registered adapter is wrapped in its provider's breaker
// ("integrations.<id>"), shared by exchange, refresh, revoke and fetch.
// Consecutive provider failures open it; then every call fails fast with
// the open error (sync jobs retry with backoff, code provider_circuit_open)
// without reaching the provider. An expired consent is about one
// connection and never counts. After the cool-down one probe goes through
// and a success closes the breaker.
func TestAdapterCircuitBreaker(t *testing.T) {
	var hits atomic.Int32
	var status atomic.Int32
	status.Store(http.StatusOK)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(int(status.Load()))
	}))
	defer srv.Close()
	adapter := httpAdapter{base: srv.URL, client: srv.Client()}

	// Registration wraps the adapter once, with the provider's breaker.
	s := &Service{}
	s.Register(adapter)
	reg, ok := s.adapter("sandbox_http")
	g, isGuarded := reg.(guarded)
	if !ok || !isGuarded || g.b.Name() != "integrations.sandbox_http" {
		t.Fatalf("registered adapter = %#v", reg)
	}
	if again, _ := guard(reg).(guarded); again.b != g.b {
		t.Fatal("guarding a guarded adapter must keep its breaker")
	}

	clock := &testClock{now: time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)}
	a := guarded{Adapter: adapter, b: breaker.New("integrations.sandbox_http", breaker.Options{IsFailure: adapterFailure, Now: clock.Now})}
	ctx := context.Background()
	tok := &Token{Access: "t"}

	// Expired consent, any number of times, leaves the breaker closed.
	status.Store(http.StatusUnauthorized)
	for i := 0; i < 2*breaker.DefaultThreshold; i++ {
		if _, err := a.Fetch(ctx, tok, ""); !errors.Is(err, ErrConsentExpired) {
			t.Fatalf("consent expired: %v", err)
		}
	}
	if st := a.b.State(); st != breaker.Closed {
		t.Fatalf("expired consents opened the breaker: %s", st)
	}

	// A success in between resets the failure count.
	status.Store(http.StatusServiceUnavailable)
	for i := 0; i < breaker.DefaultThreshold-1; i++ {
		_, _ = a.Fetch(ctx, tok, "")
	}
	status.Store(http.StatusOK)
	if _, err := a.Refresh(ctx, tok); err != nil {
		t.Fatal(err)
	}
	status.Store(http.StatusServiceUnavailable)
	for i := 0; i < breaker.DefaultThreshold-1; i++ {
		_, _ = a.Fetch(ctx, tok, "")
	}
	if st := a.b.State(); st != breaker.Closed {
		t.Fatalf("non-consecutive failures opened the breaker: %s", st)
	}

	// The next failure is the fifth in a row: open. Every adapter call now
	// fails fast without a request.
	if err := a.Revoke(ctx, tok); err == nil || breaker.IsOpen(err) {
		t.Fatalf("fifth failure: %v", err)
	}
	if st := a.b.State(); st != breaker.Open {
		t.Fatalf("after %d consecutive failures the breaker is %s", breaker.DefaultThreshold, st)
	}
	before := hits.Load()
	calls := []func() error{
		func() error { _, err := a.Exchange(ctx, "code", "https://app/cb"); return err },
		func() error { _, err := a.Refresh(ctx, tok); return err },
		func() error { return a.Revoke(ctx, tok) },
		func() error { _, err := a.Fetch(ctx, tok, "c1"); return err },
	}
	for i, call := range calls {
		err := call()
		var oe *breaker.OpenError
		if !errors.As(err, &oe) || oe.Name != "integrations.sandbox_http" || oe.JobErrorCode() != breaker.ErrorCode ||
			oe.MinRetryDelay() <= 0 || oe.MinRetryDelay() > breaker.DefaultCooldown {
			t.Fatalf("call %d while open: %v", i, err)
		}
	}
	if hits.Load() != before {
		t.Fatalf("an open breaker let %d requests reach the provider", hits.Load()-before)
	}
	// The webhook path and authorize URL never call the provider and are
	// not guarded.
	if a.AuthorizeURL("s", "") == "" {
		t.Fatal("authorize URL")
	}

	// After the cool-down: one probe. A failed probe reopens at once.
	clock.Advance(breaker.DefaultCooldown)
	if _, err := a.Fetch(ctx, tok, ""); err == nil || breaker.IsOpen(err) {
		t.Fatalf("probe: %v", err)
	}
	if hits.Load() != before+1 {
		t.Fatalf("probe requests = %d", hits.Load()-before)
	}
	if _, err := a.Fetch(ctx, tok, ""); !breaker.IsOpen(err) {
		t.Fatalf("a failed probe must reopen the breaker: %v", err)
	}
	// The provider recovers: the probe succeeds and closes the breaker.
	status.Store(http.StatusOK)
	clock.Advance(breaker.DefaultCooldown)
	if _, err := a.Exchange(ctx, "code", "https://app/cb"); err != nil {
		t.Fatalf("recovered probe: %v", err)
	}
	if st := a.b.State(); st != breaker.Closed {
		t.Fatalf("after a good probe the breaker is %s", st)
	}
	if _, err := a.Fetch(ctx, tok, ""); err != nil {
		t.Fatal(err)
	}
	// A consent-expired answer to a half-open probe also shows the provider
	// answers: it closes the breaker instead of reopening it.
	status.Store(http.StatusServiceUnavailable)
	for i := 0; i < breaker.DefaultThreshold; i++ {
		_, _ = a.Fetch(ctx, tok, "")
	}
	clock.Advance(breaker.DefaultCooldown)
	status.Store(http.StatusUnauthorized)
	if _, err := a.Refresh(ctx, tok); !errors.Is(err, ErrConsentExpired) {
		t.Fatalf("consent-expired probe: %v", err)
	}
	if st := a.b.State(); st != breaker.Closed {
		t.Fatalf("after a consent-expired probe the breaker is %s", st)
	}
}
