// Package tracing provides OpenTelemetry distributed tracing (OPS-004). It
// is off by default: until Setup (or Install in tests) enables it, every
// helper here is a cheap no-op and no span leaves the process.
//
// Spans are created only by Montra's own instrumentation (HTTP server in
// httpx, pgx queries, job execution, the outbox relay, outbound HTTP and
// SMTP, the clamd scanner), never by third-party auto-instrumentation, so
// the attribute set is fixed and reviewed. A second layer drops anything
// else at export time: only allowlisted attribute keys with plain values
// leave the process; events (error messages) and links are removed (see
// redact.go). No personal data, amounts, emails, tokens, SQL parameters or
// query strings are ever recorded.
package tracing

import (
	"context"
	"fmt"
	"net/http"
	"runtime/debug"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// InstrumentationName is the tracer (instrumentation scope) name.
const InstrumentationName = "montra/backend"

var enabled atomic.Bool

// Enabled reports whether tracing is on in this process.
func Enabled() bool { return enabled.Load() }

// Tracer returns the current global tracer (a no-op tracer while tracing is
// off). It is looked up per call so tests can swap the provider.
func Tracer() trace.Tracer { return otel.Tracer(InstrumentationName) }

// propagator handles W3C traceparent/tracestate only: baggage is not
// propagated (it could carry arbitrary client-supplied values).
var propagator = propagation.TraceContext{}

// Extract returns ctx with the remote span context from a W3C traceparent
// header, when tracing is on and the header is valid.
func Extract(ctx context.Context, h http.Header) context.Context {
	if !Enabled() {
		return ctx
	}
	return propagator.Extract(ctx, propagation.HeaderCarrier(h))
}

// Options describe the traced process (from the build: service name and
// version) and the sampling ratio for new traces.
type Options struct {
	ServiceName string
	Version     string
	Environment string
	SampleRatio float64
}

// Sampler keeps SampleRatio of traces. A remote parent's sampled flag is
// not trusted: callers on the internet could otherwise force every request
// to be traced. The trace ID is still continued, and the ratio decision is
// deterministic per trace ID, so services with the same ratio agree.
func Sampler(ratio float64) sdktrace.Sampler {
	r := sdktrace.TraceIDRatioBased(ratio)
	return sdktrace.ParentBased(r, sdktrace.WithRemoteParentSampled(r), sdktrace.WithRemoteParentNotSampled(r))
}

// NewProvider builds a tracer provider that exports through exp after the
// redaction filter. sync exports each span as it ends (tests); otherwise
// spans are batched.
func NewProvider(exp sdktrace.SpanExporter, o Options, sync bool) *sdktrace.TracerProvider {
	var proc sdktrace.SpanProcessor
	if sync {
		proc = sdktrace.NewSimpleSpanProcessor(Redacting(exp))
	} else {
		proc = sdktrace.NewBatchSpanProcessor(Redacting(exp), sdktrace.WithBatchTimeout(5*time.Second))
	}
	return sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(proc),
		sdktrace.WithSampler(Sampler(o.SampleRatio)),
		sdktrace.WithResource(buildResource(o)),
	)
}

func buildResource(o Options) *resource.Resource {
	attrs := []attribute.KeyValue{
		attribute.String("service.name", o.ServiceName),
		attribute.String("service.version", o.Version),
	}
	if o.Environment != "" {
		attrs = append(attrs, attribute.String("deployment.environment.name", o.Environment))
	}
	if rev := buildRevision(); rev != "" {
		attrs = append(attrs, attribute.String("vcs.ref.head.revision", rev))
	}
	return resource.NewSchemaless(attrs...)
}

// buildRevision is the VCS revision stamped into the binary by go build.
func buildRevision() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range bi.Settings {
		if s.Key == "vcs.revision" {
			return s.Value
		}
	}
	return ""
}

// Install makes p the global tracer provider, turns tracing on and returns
// a function restoring the previous state (tests and Setup).
func Install(p trace.TracerProvider) (restore func()) {
	prev := otel.GetTracerProvider()
	prevOn := enabled.Load()
	otel.SetTracerProvider(p)
	otel.SetTextMapPropagator(propagator)
	enabled.Store(true)
	return func() {
		enabled.Store(prevOn)
		otel.SetTracerProvider(prev)
	}
}

// Setup turns tracing on when enabled: spans go to the OTLP/HTTP exporter,
// which reads the standard OTEL_EXPORTER_OTLP_* environment variables
// (endpoint, headers, timeout, TLS). Outbound HTTP through
// http.DefaultTransport is traced from then on (it must run before clients
// are built). The returned shutdown flushes pending spans; call it on
// graceful shutdown. When disabled it does nothing.
func Setup(ctx context.Context, on bool, o Options) (shutdown func(context.Context) error, err error) {
	if !on {
		return func(context.Context) error { return nil }, nil
	}
	exp, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("tracing exporter: %w", err)
	}
	tp := NewProvider(exp, o, false)
	Install(tp)
	WrapDefaultTransport()
	return func(ctx context.Context) error {
		err := tp.Shutdown(ctx) // flushes the batch processor
		enabled.Store(false)
		otel.SetTracerProvider(noop.NewTracerProvider())
		return err
	}, nil
}

// Fail marks span as failed with a safe, stable code (never an error
// message, which may carry values).
func Fail(span trace.Span, code string) {
	span.SetStatus(codes.Error, safeValue(code))
	if code != "" {
		span.SetAttributes(attribute.String("error.type", safeValue(code)))
	}
}

// SetAttributes adds attributes to the span in ctx (no-op when none).
func SetAttributes(ctx context.Context, attrs ...attribute.KeyValue) {
	trace.SpanFromContext(ctx).SetAttributes(attrs...)
}
