package notifications

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"montra/backend/internal/platform/breaker"
)

// offsetClock is real time shifted by a settable offset, so tests can skip
// a breaker's cool-down. Push breakers are process-wide (breaker.Named), so
// TestMain creates the ones these tests use with this clock before any
// test can create them with the real one.
type offsetClock struct {
	mu     sync.Mutex
	offset time.Duration
}

func (c *offsetClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.offset)
}
func (c *offsetClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.offset += d
	c.mu.Unlock()
}

var pushClock = &offsetClock{}

// testPushHost is a Web Push host only these tests use (the httptest TLS
// certificate is valid for it), so its breaker is not shared with other
// tests.
const testPushHost = "example.com"

func TestMain(m *testing.M) {
	for _, name := range []string{"fcm", "webpush:" + testPushHost} {
		breaker.Named(name, breaker.Options{IsFailure: pushFailure, Now: pushClock.Now})
	}
	os.Exit(m.Run())
}

func resetPushBreaker(t *testing.T, name string) *breaker.Breaker {
	t.Helper()
	b := breaker.Named(name, breaker.Options{})
	b.Reset()
	t.Cleanup(b.Reset)
	return b
}

// OPS-003: Web Push sends go through one breaker per push service host.
// Temporary unavailability (5xx, 429, network errors) opens it after five
// in a row; then sends fail fast with ErrPushRetry wrapping the open error
// (the delivery job retries after the cool-down) and the push service gets
// no request. Gone endpoints and rejected messages concern one
// subscription and never count. After the cool-down one probe goes
// through; a success closes the breaker.
func TestWebPushCircuitBreaker(t *testing.T) {
	b := resetPushBreaker(t, "webpush:"+testPushHost)
	var hits atomic.Int32
	var code atomic.Int32
	code.Store(http.StatusCreated)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(int(code.Load()))
	}))
	defer srv.Close()
	// Requests for https://example.com:<port> go to the local server.
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	tr.TLSClientConfig = &tls.Config{RootCAs: srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs, ServerName: testPushHost,
		MinVersion: tls.VersionTLS12}
	pub, priv, _ := vapidKeys(t)
	wp, err := NewWebPush(pub, priv, "mailto:ops@montra.example", []string{testPushHost})
	if err != nil {
		t.Fatal(err)
	}
	wp.SetHTTPClient(&http.Client{Transport: tr, Timeout: 5 * time.Second})
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	sub := WebPushSubscription{Endpoint: "https://" + testPushHost + ":" + port + "/push/abc"}
	sub.Keys.P256dh, sub.Keys.Auth = enc.EncodeToString(ua.PublicKey().Bytes()), enc.EncodeToString(make([]byte, 16))
	ctx := context.Background()
	send := func() error { return wp.Send(ctx, sub, []byte(`{"title":"t"}`), 60, "normal") }

	if err := send(); err != nil {
		t.Fatalf("send: %v", err)
	}
	// Per-subscription answers never open the breaker.
	for _, c := range []int{http.StatusGone, http.StatusNotFound, http.StatusBadRequest, http.StatusRequestEntityTooLarge} {
		code.Store(int32(c))
		for i := 0; i < breaker.DefaultThreshold; i++ {
			if err := send(); err == nil || errors.Is(err, ErrPushRetry) {
				t.Fatalf("status %d: %v", c, err)
			}
		}
	}
	if st := b.State(); st != breaker.Closed {
		t.Fatalf("per-subscription failures opened the breaker: %s", st)
	}

	code.Store(http.StatusServiceUnavailable)
	for i := 0; i < breaker.DefaultThreshold; i++ {
		if err := send(); !errors.Is(err, ErrPushRetry) || breaker.IsOpen(err) {
			t.Fatalf("503 #%d: %v", i+1, err)
		}
	}
	if st := b.State(); st != breaker.Open {
		t.Fatalf("after %d unavailable answers the breaker is %s", breaker.DefaultThreshold, st)
	}
	before := hits.Load()
	for i := 0; i < 3; i++ {
		err := send()
		var oe *breaker.OpenError
		if !errors.Is(err, ErrPushRetry) || !errors.As(err, &oe) || oe.JobErrorCode() != breaker.ErrorCode || oe.MinRetryDelay() <= 0 {
			t.Fatalf("open breaker: %v", err)
		}
	}
	if hits.Load() != before {
		t.Fatalf("an open breaker let %d pushes through", hits.Load()-before)
	}
	// A different push service is not affected.
	if st := breaker.Named("webpush:fcm.googleapis.com", breaker.Options{}).State(); st != breaker.Closed {
		t.Fatalf("another host's breaker is %s", st)
	}

	// Cool-down over, still failing: one probe, which reopens it.
	pushClock.Advance(breaker.DefaultCooldown)
	if err := send(); !errors.Is(err, ErrPushRetry) || breaker.IsOpen(err) {
		t.Fatalf("probe: %v", err)
	}
	if err := send(); !breaker.IsOpen(err) {
		t.Fatalf("a failed probe must reopen the breaker: %v", err)
	}
	if hits.Load() != before+1 {
		t.Fatalf("probe requests = %d", hits.Load()-before)
	}
	// The service recovers: the probe succeeds and closes the breaker.
	code.Store(http.StatusCreated)
	pushClock.Advance(breaker.DefaultCooldown)
	if err := send(); err != nil {
		t.Fatalf("recovered probe: %v", err)
	}
	if st := b.State(); st != breaker.Closed {
		t.Fatalf("after a good probe the breaker is %s", st)
	}
}

// OPS-003: FCM sends (token exchange included) go through the "fcm"
// breaker with the same rules: 5xx, 429 and failed token exchanges count;
// unregistered tokens and rejected messages do not.
func TestFCMCircuitBreaker(t *testing.T) {
	b := resetPushBreaker(t, "fcm")
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	var tokenHits, sendHits atomic.Int32
	var tokenCode, sendCode atomic.Int32
	tokenCode.Store(http.StatusOK)
	sendCode.Store(http.StatusOK)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			tokenHits.Add(1)
			if c := int(tokenCode.Load()); c != http.StatusOK {
				w.WriteHeader(c)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"at-1","expires_in":3600}`)
		default:
			sendHits.Add(1)
			c := int(sendCode.Load())
			w.WriteHeader(c)
			if c == http.StatusNotFound {
				_, _ = io.WriteString(w, `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`)
			}
		}
	}))
	defer srv.Close()
	file := filepath.Join(t.TempDir(), "sa.json")
	sa, _ := json.Marshal(map[string]string{"client_email": "push@proj-b.iam.gserviceaccount.com", "token_uri": srv.URL + "/token",
		"project_id": "proj-b", "private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})
	if err := os.WriteFile(file, sa, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := NewFCM("", file, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	send := func() error { return f.Send(ctx, FCMMessage{Token: "device-token", Title: "Title", Body: "Body"}) }
	total := func() int32 { return tokenHits.Load() + sendHits.Load() }

	if err := send(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []int{http.StatusNotFound, http.StatusBadRequest, http.StatusForbidden} {
		sendCode.Store(int32(c))
		for i := 0; i < breaker.DefaultThreshold; i++ {
			if err := send(); err == nil || errors.Is(err, ErrPushRetry) {
				t.Fatalf("status %d: %v", c, err)
			}
		}
	}
	if st := b.State(); st != breaker.Closed {
		t.Fatalf("per-token failures opened the breaker: %s", st)
	}

	// Mixed outages: send 5xx, 429, and failed token exchanges (after a 401
	// drops the cached token) all count, consecutively.
	sendCode.Store(http.StatusInternalServerError)
	_ = send()
	sendCode.Store(http.StatusTooManyRequests)
	_ = send()
	sendCode.Store(http.StatusUnauthorized) // clears the cached token
	_ = send()
	tokenCode.Store(http.StatusServiceUnavailable)
	_ = send()
	if st := b.State(); st != breaker.Closed {
		t.Fatalf("four failures opened the breaker: %s", st)
	}
	if err := send(); !errors.Is(err, ErrPushRetry) || breaker.IsOpen(err) {
		t.Fatalf("fifth failure: %v", err)
	}
	if st := b.State(); st != breaker.Open {
		t.Fatalf("after five consecutive failures the breaker is %s", st)
	}
	before := total()
	for i := 0; i < 3; i++ {
		if err := send(); !errors.Is(err, ErrPushRetry) || !breaker.IsOpen(err) {
			t.Fatalf("open breaker: %v", err)
		}
	}
	if total() != before {
		t.Fatalf("an open breaker let %d requests reach FCM", total()-before)
	}

	// Recovery: after the cool-down the probe exchanges a token, sends, and
	// closes the breaker.
	tokenCode.Store(http.StatusOK)
	sendCode.Store(http.StatusOK)
	pushClock.Advance(breaker.DefaultCooldown)
	if err := send(); err != nil {
		t.Fatalf("recovered probe: %v", err)
	}
	if st := b.State(); st != breaker.Closed || total() != before+2 {
		t.Fatalf("after a good probe: state %s, requests %d", st, total()-before)
	}
}
