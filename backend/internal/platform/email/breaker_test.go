package email

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"montra/backend/internal/platform/breaker"
	"montra/backend/internal/platform/config"
)

// fakeSMTP is a minimal SMTP server with STARTTLS on 127.0.0.1 (no
// external network). mode selects its behaviour for new connections:
// "ok" delivers, "down" answers 421 and hangs up, "reject_rcpt" refuses
// the recipient with 550.
type fakeSMTP struct {
	ln        net.Listener
	tlsConfig *tls.Config
	roots     *x509.CertPool
	mode      atomic.Value
	conns     atomic.Int32
	delivered atomic.Int32
	wg        sync.WaitGroup
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fake smtp"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, IsCA: true}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln, roots: roots,
		tlsConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}}
	f.mode.Store("ok")
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			f.conns.Add(1)
			f.wg.Add(1)
			go func() { defer f.wg.Done(); f.serve(c) }()
		}
	}()
	t.Cleanup(func() { _ = ln.Close(); f.wg.Wait() })
	return f
}

func (f *fakeSMTP) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

func (f *fakeSMTP) serve(c net.Conn) {
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	mode := f.mode.Load().(string)
	tp := textproto.NewConn(c)
	if mode == "down" {
		_ = tp.PrintfLine("421 4.3.2 Service not available")
		return
	}
	_ = tp.PrintfLine("220 fake.smtp ESMTP")
	tlsOn := false
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		switch verb {
		case "EHLO", "HELO":
			if tlsOn {
				_ = tp.PrintfLine("250 fake.smtp")
			} else {
				_ = tp.PrintfLine("250-fake.smtp")
				_ = tp.PrintfLine("250 STARTTLS")
			}
		case "STARTTLS":
			_ = tp.PrintfLine("220 2.0.0 Ready to start TLS")
			tc := tls.Server(c, f.tlsConfig)
			if tc.Handshake() != nil {
				return
			}
			c, tlsOn = tc, true
			tp = textproto.NewConn(tc)
		case "MAIL":
			_ = tp.PrintfLine("250 2.1.0 OK")
		case "RCPT":
			if mode == "reject_rcpt" {
				_ = tp.PrintfLine("550 5.1.1 No such user")
			} else {
				_ = tp.PrintfLine("250 2.1.5 OK")
			}
		case "DATA":
			_ = tp.PrintfLine("354 End data with <CR><LF>.<CR><LF>")
			if _, err := tp.ReadDotBytes(); err != nil {
				return
			}
			f.delivered.Add(1)
			_ = tp.PrintfLine("250 2.0.0 Queued")
		case "QUIT":
			_ = tp.PrintfLine("221 2.0.0 Bye")
			return
		default:
			_ = tp.PrintfLine("502 5.5.2 Command not recognized")
		}
	}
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

// OPS-003: SMTP delivery goes through the "smtp" breaker. Five failed
// sends in a row (server down) open it; then sends fail fast with the
// breaker's open error (the email job retries after the cool-down, code
// provider_circuit_open) and no connection is made. A refused recipient
// and a message that cannot be rendered say nothing about the server and
// never count. After the cool-down one probe connects; a delivery closes
// the breaker.
func TestSMTPCircuitBreaker(t *testing.T) {
	// The configured sender is wired with the breaker.
	s, err := New(config.EmailConfig{Provider: config.EmailSMTP, From: "Montra <no-reply@montra.example>", SMTPHost: "127.0.0.1", SMTPPort: 2525})
	if err != nil {
		t.Fatal(err)
	}
	if ss, ok := s.(*smtpSender); !ok || ss.breaker == nil || ss.breaker.Name() != "smtp" {
		t.Fatalf("smtp sender = %#v", s)
	}

	srv := newFakeSMTP(t)
	clock := &testClock{now: time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)}
	from, _ := mail.ParseAddress("Montra <no-reply@montra.example>")
	sender := &smtpSender{cfg: config.EmailConfig{SMTPHost: "127.0.0.1", SMTPPort: srv.port()}, from: from, rootCAs: srv.roots,
		breaker: breaker.New("smtp", breaker.Options{IsFailure: smtpFailure, Now: clock.Now})}
	ctx := context.Background()
	msg := Message{To: "someone@example.com", Subject: "Verify your email", Text: "Open Montra to continue.", Category: "verify"}

	if err := sender.Send(ctx, msg); err != nil {
		t.Fatalf("send: %v", err)
	}
	if srv.delivered.Load() != 1 {
		t.Fatal("message not delivered")
	}

	// Refused recipients and unrenderable messages: never count.
	srv.mode.Store("reject_rcpt")
	for i := 0; i < 2*breaker.DefaultThreshold; i++ {
		if err := sender.Send(ctx, msg); !errors.Is(err, errRecipient) {
			t.Fatalf("refused recipient: %v", err)
		}
	}
	bad := Message{To: "not an address", Subject: "x", Text: "x"}
	for i := 0; i < 2*breaker.DefaultThreshold; i++ {
		if err := sender.Send(ctx, bad); err == nil || breaker.IsOpen(err) {
			t.Fatalf("invalid recipient: %v", err)
		}
	}
	if st := sender.breaker.State(); st != breaker.Closed {
		t.Fatalf("per-message failures opened the breaker: %s", st)
	}

	// Server down: five failures open the breaker.
	srv.mode.Store("down")
	for i := 0; i < breaker.DefaultThreshold; i++ {
		if err := sender.Send(ctx, msg); err == nil || breaker.IsOpen(err) {
			t.Fatalf("down #%d: %v", i+1, err)
		}
	}
	if st := sender.breaker.State(); st != breaker.Open {
		t.Fatalf("after %d failures the breaker is %s", breaker.DefaultThreshold, st)
	}
	before := srv.conns.Load()
	for i := 0; i < 3; i++ {
		err := sender.Send(ctx, msg)
		var oe *breaker.OpenError
		if !errors.As(err, &oe) || oe.Name != "smtp" || oe.JobErrorCode() != breaker.ErrorCode || oe.MinRetryDelay() <= 0 {
			t.Fatalf("open breaker: %v", err)
		}
	}
	if srv.conns.Load() != before {
		t.Fatalf("an open breaker made %d SMTP connections", srv.conns.Load()-before)
	}

	// Cool-down over, still down: one probe connects and reopens it.
	clock.Advance(breaker.DefaultCooldown)
	if err := sender.Send(ctx, msg); err == nil || breaker.IsOpen(err) {
		t.Fatalf("probe: %v", err)
	}
	if err := sender.Send(ctx, msg); !breaker.IsOpen(err) {
		t.Fatalf("a failed probe must reopen the breaker: %v", err)
	}
	if srv.conns.Load() != before+1 {
		t.Fatalf("probe connections = %d", srv.conns.Load()-before)
	}

	// The server recovers: the probe delivers and closes the breaker.
	srv.mode.Store("ok")
	clock.Advance(breaker.DefaultCooldown)
	if err := sender.Send(ctx, msg); err != nil {
		t.Fatalf("recovered probe: %v", err)
	}
	if st := sender.breaker.State(); st != breaker.Closed || srv.delivered.Load() != 2 {
		t.Fatalf("after a good probe: state %s, delivered %d", st, srv.delivered.Load())
	}
}
