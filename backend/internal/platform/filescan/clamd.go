// Package filescan checks uploaded files for malware (JOB-001) and decides
// whether a file may be served or used while a scan is pending.
//
// The scanner speaks the ClamAV clamd protocol over TCP (INSTREAM) using
// only the standard library. Scanning is optional: with no clamd address
// configured, files are marked skipped exactly as before scanning existed.
package filescan

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"montra/backend/internal/platform/breaker"
	"montra/backend/internal/platform/tracing"
)

// Verdict is a scan result.
type Verdict struct {
	Infected bool
	// Signature is the malware name reported by the scanner (for example
	// "Eicar-Test-Signature"), restricted to a safe character set.
	Signature string
}

// Scanner checks content for malware.
type Scanner interface {
	Scan(ctx context.Context, r io.Reader) (Verdict, error)
	// Name labels metrics and audit records ("clamd").
	Name() string
}

// ErrUnavailable means the scanner could not be reached or failed
// transiently (connection refused, timeout, server error). Jobs retry it
// with backoff; it counts against the circuit breaker.
var ErrUnavailable = errors.New("file scanner unavailable")

// ErrRejected means the scanner refused this file (for example it exceeds
// clamd's StreamMaxLength). Retrying the same file cannot help.
var ErrRejected = errors.New("file scanner refused the file")

// ErrorCode is the job error code for an unreachable scanner (an open
// breaker reports breaker.ErrorCode instead).
const ErrorCode = "file_scan_unavailable"

// Clamd is a clamd INSTREAM client. It is safe for concurrent use (one TCP
// connection per scan).
type Clamd struct {
	addr    string
	timeout time.Duration
	chunk   int
	breaker *breaker.Breaker
	dialer  net.Dialer
}

// BreakerName names the clamd circuit breaker (metrics label).
const BreakerName = "filescan.clamd"

// NewClamd returns a client for addr (host:port). timeout bounds one scan
// (connect, upload and verdict).
func NewClamd(addr string, timeout time.Duration) *Clamd {
	if timeout <= 0 {
		timeout = time.Minute
	}
	return &Clamd{addr: addr, timeout: timeout, chunk: 64 << 10, dialer: net.Dialer{Timeout: 10 * time.Second},
		breaker: breaker.New(BreakerName, breaker.Options{IsFailure: func(err error) bool {
			return breaker.DefaultIsFailure(err) && errors.Is(err, ErrUnavailable)
		}})}
}

// Name implements Scanner.
func (c *Clamd) Name() string { return "clamd" }

// Breaker exposes the circuit breaker (tests, operator tooling).
func (c *Clamd) Breaker() *breaker.Breaker { return c.breaker }

// Scan streams r to clamd through the circuit breaker. An open breaker
// fails fast with *breaker.OpenError (retryable after its cool-down).
func (c *Clamd) Scan(ctx context.Context, r io.Reader) (Verdict, error) {
	ctx, end := tracing.StartClient(ctx, "clamd INSTREAM", c.addr)
	v, err := breaker.Call(ctx, c.breaker, func(ctx context.Context) (Verdict, error) { return c.scan(ctx, r) })
	if err == nil {
		res := "clean"
		if v.Infected {
			res = "infected"
		}
		tracing.SetAttributes(ctx, attribute.String("montra.scan.result", res))
	}
	end(err)
	return v, err
}

func unavailable(format string, err error) error {
	return fmt.Errorf("%w: "+format+": %w", ErrUnavailable, err)
}

func (c *Clamd) scan(ctx context.Context, r io.Reader) (Verdict, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	conn, err := c.dialer.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return Verdict{}, unavailable("connect", err)
	}
	defer func() { _ = conn.Close() }()
	if d, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(d)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	// "z" commands are NUL-terminated; replies end with NUL too.
	if _, err := io.WriteString(conn, "zINSTREAM\x00"); err != nil {
		return Verdict{}, unavailable("send command", err)
	}
	buf := make([]byte, 4+c.chunk)
	var sendErr error
	for {
		n, rerr := io.ReadFull(r, buf[4:])
		if n > 0 {
			binary.BigEndian.PutUint32(buf[:4], uint32(n)) //nolint:gosec // n ≤ chunk size (64 KiB)
			if _, err := conn.Write(buf[:4+n]); err != nil {
				// clamd closes the stream when a size limit is hit; its
				// reply (read below) says why.
				sendErr = err
				break
			}
		}
		if errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF) {
			break
		}
		if rerr != nil {
			return Verdict{}, fmt.Errorf("read file for scanning: %w", rerr)
		}
	}
	if sendErr == nil {
		if _, err := conn.Write([]byte{0, 0, 0, 0}); err != nil {
			sendErr = err
		}
	}
	reply, err := readReply(conn)
	if err != nil {
		if sendErr != nil {
			return Verdict{}, unavailable("send stream", sendErr)
		}
		return Verdict{}, unavailable("read reply", err)
	}
	return ParseReply(reply)
}

// readReply reads one NUL-terminated (or EOF-terminated) reply, at most
// 4 KiB.
func readReply(conn net.Conn) (string, error) {
	var b strings.Builder
	tmp := make([]byte, 512)
	for b.Len() < 4096 {
		n, err := conn.Read(tmp)
		if n > 0 {
			chunk := tmp[:n]
			if i := strings.IndexByte(string(chunk), 0); i >= 0 {
				b.Write(chunk[:i])
				return b.String(), nil
			}
			b.Write(chunk)
		}
		if errors.Is(err, io.EOF) {
			if b.Len() == 0 {
				return "", io.ErrUnexpectedEOF
			}
			return b.String(), nil
		}
		if err != nil {
			return "", err
		}
	}
	return b.String(), nil
}

var signatureRe = regexp.MustCompile(`[^A-Za-z0-9._:/-]`)

// ParseReply interprets a clamd INSTREAM reply:
//
//	stream: OK                       → clean
//	stream: <signature> FOUND        → infected
//	INSTREAM size limit exceeded. ERROR → ErrRejected (the file is too large for clamd)
//	<anything else> ERROR / unknown  → ErrUnavailable (retry)
func ParseReply(reply string) (Verdict, error) {
	r := strings.TrimSpace(strings.TrimRight(reply, "\x00"))
	// Session replies may carry an "<id>: " prefix before "stream:".
	if i := strings.Index(r, "stream:"); i >= 0 {
		r = strings.TrimSpace(r[i+len("stream:"):])
	}
	switch {
	case r == "OK":
		return Verdict{}, nil
	case strings.HasSuffix(r, " FOUND"):
		sig := strings.TrimSpace(strings.TrimSuffix(r, " FOUND"))
		sig = signatureRe.ReplaceAllString(sig, "_")
		if len(sig) > 100 {
			sig = sig[:100]
		}
		if sig == "" {
			sig = "unknown"
		}
		return Verdict{Infected: true, Signature: sig}, nil
	case strings.Contains(strings.ToLower(r), "size limit exceeded"):
		return Verdict{}, fmt.Errorf("%w: clamd stream size limit exceeded", ErrRejected)
	default:
		return Verdict{}, fmt.Errorf("%w: unexpected clamd reply", ErrUnavailable)
	}
}
