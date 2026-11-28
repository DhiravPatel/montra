package tracing

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Transport traces outbound HTTP calls (email APIs, push services, FX,
// storage, AI, integrations) by host only: the span is "<METHOD> <host>"
// with the method, host, port and response status. Paths, query strings,
// headers and bodies are never recorded. Trace context is not sent to the
// third party (no traceparent header is added).
type Transport struct{ Base http.RoundTripper }

// RoundTrip implements http.RoundTripper.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	if !Enabled() {
		return base.RoundTrip(req)
	}
	ctx, end := StartClient(req.Context(), req.Method, req.URL.Host, attribute.String("http.request.method", req.Method))
	resp, err := base.RoundTrip(req.WithContext(ctx))
	span := trace.SpanFromContext(ctx)
	switch {
	case err != nil:
		end(err)
		return resp, err
	default:
		span.SetAttributes(attribute.Int("http.response.status_code", resp.StatusCode))
		if resp.StatusCode >= 500 {
			Fail(span, strconv.Itoa(resp.StatusCode))
		}
		end(nil)
	}
	return resp, nil
}

var wrapOnce sync.Once

// WrapDefaultTransport makes http.DefaultTransport traced, so every client
// that does not set its own Transport (the Appwrite, Anthropic, FCM, Web
// Push, FX and captcha clients) is covered. Clients capture the transport
// when they are built, so this runs before the services are constructed.
func WrapDefaultTransport() {
	wrapOnce.Do(func() {
		if _, ok := http.DefaultTransport.(*Transport); !ok {
			http.DefaultTransport = &Transport{Base: http.DefaultTransport}
		}
	})
}

// StartClient starts a client span named "<op> <host>" carrying the host
// (and port) only. hostport may be "host" or "host:port". The returned end
// function records a failure as a safe error type, never the message.
func StartClient(ctx context.Context, op, hostport string, attrs ...attribute.KeyValue) (context.Context, func(error)) {
	if !Enabled() {
		return ctx, func(error) {}
	}
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		host, port = hostport, ""
	}
	attrs = append(attrs, attribute.String("server.address", host))
	if p, err := strconv.Atoi(port); err == nil {
		attrs = append(attrs, attribute.Int("server.port", p))
	}
	ctx, span := Tracer().Start(ctx, op+" "+host, trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attrs...))
	return ctx, func(err error) {
		if err != nil {
			Fail(span, errorType(err))
		}
		span.End()
	}
}

// errorType classifies an error into a fixed vocabulary.
func errorType(err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	default:
		var c interface{ JobErrorCode() string }
		if errors.As(err, &c) {
			return c.JobErrorCode()
		}
		return "error"
	}
}
