package filescan_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/breaker"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/filescan/clamdtest"
)

func TestClamdCleanAndEICAR(t *testing.T) {
	srv := clamdtest.Start(t)
	c := filescan.NewClamd(srv.Addr, 5*time.Second)

	v, err := c.Scan(context.Background(), strings.NewReader("date,amount\n2026-11-01,10.00\n"))
	if err != nil || v.Infected {
		t.Fatalf("clean file: verdict %+v, err %v", v, err)
	}
	v, err = c.Scan(context.Background(), strings.NewReader(clamdtest.EICAR))
	if err != nil || !v.Infected || v.Signature != "Eicar-Test-Signature" {
		t.Fatalf("EICAR: verdict %+v, err %v", v, err)
	}
	// Larger than one 64 KiB chunk, with the signature in a later chunk.
	big := append(bytes.Repeat([]byte("a"), 200<<10), clamdtest.EICAR...)
	if v, err = c.Scan(context.Background(), bytes.NewReader(big)); err != nil || !v.Infected {
		t.Fatalf("multi-chunk EICAR: verdict %+v, err %v", v, err)
	}
	if srv.Scans() != 3 {
		t.Fatalf("scans = %d, want 3", srv.Scans())
	}
}

func TestClamdSizeLimitIsRejectedNotRetried(t *testing.T) {
	srv := clamdtest.Start(t)
	srv.MaxStream = 1 << 10
	c := filescan.NewClamd(srv.Addr, 5*time.Second)
	_, err := c.Scan(context.Background(), bytes.NewReader(bytes.Repeat([]byte("x"), 300<<10)))
	if !errors.Is(err, filescan.ErrRejected) || errors.Is(err, filescan.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrRejected", err)
	}
	if c.Breaker().State() != breaker.Closed {
		t.Fatalf("a rejected file must not count against the breaker")
	}
}

// Connection refused is retryable (ErrUnavailable); once clamd is back the
// same client scans again.
func TestClamdConnectionRefusedIsRetryable(t *testing.T) {
	srv := clamdtest.Start(t)
	srv.Stop()
	c := filescan.NewClamd(srv.Addr, 2*time.Second)
	_, err := c.Scan(context.Background(), strings.NewReader("hello"))
	if !errors.Is(err, filescan.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	var opErr *net.OpError
	if !errors.As(err, &opErr) {
		t.Fatalf("err = %v, want the dial error wrapped", err)
	}
	srv.Restart(t)
	if v, err := c.Scan(context.Background(), strings.NewReader("hello")); err != nil || v.Infected {
		t.Fatalf("after restart: verdict %+v, err %v", v, err)
	}
}

// Repeated failures open the breaker: calls then fail fast with the
// retryable provider_circuit_open code and a minimum retry delay.
func TestClamdBreakerOpensAfterFailures(t *testing.T) {
	srv := clamdtest.Start(t)
	srv.Stop()
	c := filescan.NewClamd(srv.Addr, time.Second)
	for i := 0; i < breaker.DefaultThreshold; i++ {
		if _, err := c.Scan(context.Background(), strings.NewReader("x")); !errors.Is(err, filescan.ErrUnavailable) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	_, err := c.Scan(context.Background(), strings.NewReader("x"))
	var open *breaker.OpenError
	if !errors.As(err, &open) || open.JobErrorCode() != breaker.ErrorCode || open.MinRetryDelay() <= 0 {
		t.Fatalf("err = %v, want an open breaker", err)
	}
}

func TestParseReply(t *testing.T) {
	for reply, want := range map[string]string{
		"stream: OK\x00":                          "clean",
		"stream: Eicar-Test-Signature FOUND\x00":  "infected:Eicar-Test-Signature",
		"1: stream: Win.Test.EICAR_HDB-1 FOUND":   "infected:Win.Test.EICAR_HDB-1",
		"stream: Bad <sig>&name FOUND":            "infected:Bad__sig__name",
		"INSTREAM size limit exceeded. ERROR\x00": "rejected",
		"Can't allocate memory ERROR":             "unavailable",
		"":                                        "unavailable",
	} {
		v, err := filescan.ParseReply(reply)
		got := "clean"
		switch {
		case errors.Is(err, filescan.ErrRejected):
			got = "rejected"
		case errors.Is(err, filescan.ErrUnavailable):
			got = "unavailable"
		case v.Infected:
			got = "infected:" + v.Signature
		}
		if got != want {
			t.Errorf("ParseReply(%q) = %s, want %s", reply, got, want)
		}
	}
}

func TestCheckCodes(t *testing.T) {
	id := uuid.New()
	for _, tc := range []struct{ status, scan, code string }{
		{"ready", "clean", ""},
		{"ready", "skipped", ""},
		{"ready", "not_scanned", ""}, // generated exports
		{"uploaded", "skipped", ""},  // scanning off
		{"uploaded", "not_scanned", "file_scan_pending"},
		{"processing", "not_scanned", "file_scan_pending"},
		{"processing", "error", "file_scan_failed"},
		{"quarantined", "infected", "file_infected"},
	} {
		err := filescan.Check(id, tc.status, tc.scan)
		if tc.code == "" {
			if err != nil {
				t.Errorf("%s/%s: unexpected %v", tc.status, tc.scan, err)
			}
			continue
		}
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Status != http.StatusConflict || !apperr.HasDetail(err, tc.code) || ae.Details[0].Params["file_id"] != id.String() {
			t.Errorf("%s/%s: got %v, want 409 %s", tc.status, tc.scan, err, tc.code)
		}
		if tc.code == "file_scan_pending" && ae.RetryAfter != filescan.RetryAfter {
			t.Errorf("file_scan_pending must carry Retry-After")
		}
	}
}
