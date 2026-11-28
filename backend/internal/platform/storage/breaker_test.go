package storage

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"montra/backend/internal/platform/breaker"
)

// testClock is a settable clock for breaker cool-downs.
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

// OPS-003: Appwrite calls go through the "storage.appwrite" breaker. After
// five consecutive outages it opens and calls fail fast with ErrUnavailable
// (wrapping the breaker's open error) without reaching Appwrite; after the
// cool-down one probe goes through, and a success closes the breaker.
// Missing objects and rejected requests never count against it.
func TestAppwriteCircuitBreaker(t *testing.T) {
	fake, a := newFake(t)
	if a.breaker == nil || a.breaker.Name() != "storage.appwrite" {
		t.Fatalf("adapter breaker = %v", a.breaker)
	}
	clock := &testClock{now: time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)}
	a.breaker = breaker.New("storage.appwrite", breaker.Options{IsFailure: storageFailure, Now: clock.Now})
	a.retries = 0 // one HTTP request per call
	ctx := context.Background()
	open := func() error { _, err := a.Open(ctx, AreaPrivate, NewKey()); return err }

	// Not found and auth rejections are answers, not outages.
	for i := 0; i < 8; i++ {
		if err := open(); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing object: %v", err)
		}
	}
	fake.mu.Lock()
	fake.badKey = true
	fake.mu.Unlock()
	for i := 0; i < 8; i++ {
		if err := open(); err == nil || errors.Is(err, ErrUnavailable) {
			t.Fatalf("auth rejection: %v", err)
		}
	}
	if s := a.breaker.State(); s != breaker.Closed {
		t.Fatalf("rejections opened the breaker: %s", s)
	}
	fake.mu.Lock()
	fake.badKey = false
	fake.failNext = 1000
	fake.mu.Unlock()

	reqs := func() int {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return 1000 - fake.failNext
	}
	for i := 1; i <= breaker.DefaultThreshold; i++ {
		err := open()
		if !errors.Is(err, ErrUnavailable) || breaker.IsOpen(err) {
			t.Fatalf("outage %d: %v", i, err)
		}
	}
	if got := reqs(); got != breaker.DefaultThreshold {
		t.Fatalf("Appwrite saw %d requests, want %d", got, breaker.DefaultThreshold)
	}
	if s := a.breaker.State(); s != breaker.Open {
		t.Fatalf("after %d outages the breaker is %s", breaker.DefaultThreshold, s)
	}
	for i := 0; i < 3; i++ {
		err := open()
		var oe *breaker.OpenError
		if !errors.Is(err, ErrUnavailable) || !errors.As(err, &oe) || oe.JobErrorCode() != breaker.ErrorCode || oe.RetryAfter <= 0 {
			t.Fatalf("open breaker: %v", err)
		}
	}
	if got := reqs(); got != breaker.DefaultThreshold {
		t.Fatalf("an open breaker let %d requests through", got-breaker.DefaultThreshold)
	}
	// Writes and deletes fail fast too.
	if err := a.Delete(ctx, AreaPrivate, NewKey()); !breaker.IsOpen(err) || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("delete while open: %v", err)
	}
	if got := reqs(); got != breaker.DefaultThreshold {
		t.Fatal("delete reached Appwrite while the breaker was open")
	}

	// Cool-down over, Appwrite still down: the single probe fails and the
	// breaker opens again.
	clock.Advance(breaker.DefaultCooldown)
	if err := open(); !errors.Is(err, ErrUnavailable) || breaker.IsOpen(err) {
		t.Fatalf("probe: %v", err)
	}
	if got := reqs(); got != breaker.DefaultThreshold+1 {
		t.Fatalf("probe requests = %d", got-breaker.DefaultThreshold)
	}
	if err := open(); !breaker.IsOpen(err) {
		t.Fatalf("a failed probe must reopen the breaker: %v", err)
	}

	// Appwrite recovers: the next probe succeeds and closes the breaker.
	fake.mu.Lock()
	fake.failNext = 0
	fake.mu.Unlock()
	clock.Advance(breaker.DefaultCooldown)
	if err := open(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("recovered probe: %v", err)
	}
	if s := a.breaker.State(); s != breaker.Closed {
		t.Fatalf("after a good probe the breaker is %s", s)
	}
	key := NewKey()
	if err := a.Put(ctx, AreaExports, key, writeTemp(t, "{}"), "application/json"); err != nil {
		t.Fatalf("put after recovery: %v", err)
	}
}
