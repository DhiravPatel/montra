package tracing

import (
	"context"
	"regexp"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// AllowedAttributes are the only span attribute keys exported. Each holds a
// fixed vocabulary or an opaque identifier: route templates (never raw URLs
// or query strings), operation IDs, statement kinds and table names (never
// SQL text or parameters), host names (never paths), status and error codes,
// job types and outcomes. Adding a key is a review decision (docs/SECURITY.md).
var AllowedAttributes = map[attribute.Key]bool{
	// HTTP server and client
	"http.request.method":       true,
	"http.route":                true,
	"http.response.status_code": true,
	"server.address":            true,
	"server.port":               true,
	"montra.operation_id":       true,
	"montra.request_id":         true,
	"montra.client_kind":        true,
	"montra.error_code":         true,
	"error.type":                true,
	// Database (pgx)
	"db.system.name":          true,
	"db.operation.name":       true,
	"db.collection.name":      true,
	"db.response.status_code": true,
	// Jobs and the outbox relay
	"montra.job.type":         true,
	"montra.job.id":           true,
	"montra.job.attempt":      true,
	"montra.job.max_attempts": true,
	"montra.job.outcome":      true,
	"montra.job.error_code":   true,
	"montra.correlation_id":   true,
	"montra.outbox.events":    true,
	"montra.outbox.relayed":   true,
	"montra.outbox.failed":    true,
	// File scanning
	"montra.scan.result":  true,
	"montra.file.purpose": true,
}

// safeValueRe matches the plain values allowed in string attributes and
// status descriptions: identifiers, codes, route templates, host names.
// '@', '?', '=', '&', '%', quotes and whitespace runs are excluded, so an
// email address, query string or SQL fragment can never pass even under an
// allowed key.
var safeValueRe = regexp.MustCompile(`^[A-Za-z0-9_./{}:*\- ]{0,160}$`)

const redacted = "[redacted]"

func safeValue(s string) string {
	if safeValueRe.MatchString(s) {
		return s
	}
	return redacted
}

// Redact returns the exportable form of a span's attributes: allowlisted
// keys only, string values checked against the plain-value pattern.
func Redact(attrs []attribute.KeyValue) []attribute.KeyValue {
	out := make([]attribute.KeyValue, 0, len(attrs))
	for _, kv := range attrs {
		if !AllowedAttributes[kv.Key] {
			continue
		}
		switch kv.Value.Type() {
		case attribute.STRING:
			out = append(out, attribute.String(string(kv.Key), safeValue(kv.Value.AsString())))
		case attribute.INT64, attribute.BOOL, attribute.FLOAT64:
			out = append(out, kv)
		default: // slices are not used by Montra's instrumentation
		}
	}
	return out
}

// redactingExporter applies Redact to every span before export and drops
// events (exception messages may carry values) and link attributes.
type redactingExporter struct{ next sdktrace.SpanExporter }

// Redacting wraps an exporter with the export-time redaction filter.
func Redacting(next sdktrace.SpanExporter) sdktrace.SpanExporter {
	return redactingExporter{next: next}
}

func (r redactingExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	out := make([]sdktrace.ReadOnlySpan, 0, len(spans))
	for _, s := range spans {
		stub := tracetest.SpanStubFromReadOnlySpan(s)
		stub.Name = safeValue(stub.Name)
		stub.Attributes = Redact(stub.Attributes)
		stub.Events = nil
		stub.DroppedEvents = 0
		for i := range stub.Links {
			stub.Links[i].Attributes = nil
		}
		stub.Status.Description = safeValue(stub.Status.Description)
		out = append(out, stub.Snapshot())
	}
	return r.next.ExportSpans(ctx, out)
}

func (r redactingExporter) Shutdown(ctx context.Context) error { return r.next.Shutdown(ctx) }
