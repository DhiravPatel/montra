package tracing_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/logging"
	"montra/backend/internal/platform/tracing"
)

const (
	secretToken = "tok_Sup3rS3cretSignedValue_9f8e7d6c5b4a"
	secretEmail = "asha.private@example.com"
)

// install collects spans twice: as recorded by the instrumentation (raw)
// and as they would be exported (after the redaction filter).
func install(t *testing.T) (raw, exported *tracetest.InMemoryExporter) {
	t.Helper()
	raw, exported = tracetest.NewInMemoryExporter(), tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithSpanProcessor(sdktrace.NewSimpleSpanProcessor(raw)),
		sdktrace.WithSpanProcessor(sdktrace.NewSimpleSpanProcessor(tracing.Redacting(exported))))
	restore := tracing.Install(tp)
	t.Cleanup(restore)
	return raw, exported
}

// spanText flattens everything a span would carry to a collector.
func spanText(s tracetest.SpanStub) string {
	var b strings.Builder
	b.WriteString(s.Name + "|" + s.Status.Description + "|")
	for _, a := range s.Attributes {
		b.WriteString(string(a.Key) + "=" + a.Value.String() + "|")
	}
	for _, e := range s.Events {
		b.WriteString(e.Name + "|")
		for _, a := range e.Attributes {
			b.WriteString(string(a.Key) + "=" + a.Value.String() + "|")
		}
	}
	return b.String()
}

func attr(s tracetest.SpanStub, k string) (attribute.Value, bool) {
	for _, a := range s.Attributes {
		if string(a.Key) == k {
			return a.Value, true
		}
	}
	return attribute.Value{}, false
}

// A request carrying a token and an email in its query string and body,
// which makes an outbound HTTP call and a database query, produces no span
// attribute (or name, status or event) containing either value, and the
// access log line carries the trace_id but not the values.
func TestSpansNeverCarryTokensOrEmails(t *testing.T) {
	raw, exported := install(t)
	var logs bytes.Buffer
	prevLog := slog.Default()
	slog.SetDefault(logging.New(&logs, "debug", "json"))
	t.Cleanup(func() { slog.SetDefault(prevLog) })

	// Outbound provider (e.g. an email API): the path and query carry the
	// values too; only the host may be recorded.
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) }))
	defer provider.Close()
	client := &http.Client{Transport: &tracing.Transport{Base: http.DefaultTransport}}

	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.AccessLog(nil))
	r.Route("/api/v1", func(sub chi.Router) {
		api := httpx.NewAPI(sub, false)
		httpx.Public(api, httpx.Op("things-create", http.MethodPost, "/things/{thingId}", "Create a thing", "Things"),
			func(ctx context.Context, in *struct {
				ThingID string `path:"thingId"`
				Token   string `query:"token"`
				Email   string `query:"email"`
				Body    struct {
					Email string `json:"email"`
					Token string `json:"token"`
				}
			}) (*httpx.Response[httpx.Empty], error) {
				u := provider.URL + "/v3/send/" + url.PathEscape(in.Body.Token) + "?to=" + url.QueryEscape(in.Body.Email)
				req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(in.Body.Email))
				resp, err := client.Do(req)
				if err != nil {
					return nil, err
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				// A query whose SQL text and arguments hold the values.
				pt := tracing.PgxTracer{}
				qctx := pt.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{
					SQL:  "select id from users where email = '" + in.Email + "' and token_hash = $1 -- " + in.Token,
					Args: []any{in.Body.Token, in.Body.Email}})
				pt.TraceQueryEnd(qctx, nil, pgx.TraceQueryEndData{Err: &pgconn.PgError{Code: "23505",
					Message: "duplicate key value " + in.Body.Email, Detail: "Key (email)=(" + in.Body.Email + ")"}})
				// Even an attribute a future change might add by mistake is dropped.
				tracing.SetAttributes(ctx, attribute.String("user.email", in.Body.Email), attribute.String("montra.error_code", in.Body.Token+"?x="+in.Body.Email))
				return httpx.Done(ctx), nil
			})
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	q := url.Values{"token": {secretToken}, "email": {secretEmail}}
	body := `{"email":"` + secretEmail + `","token":"` + secretToken + `"}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/things/"+secretToken+"?"+q.Encode(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		t.Fatalf("status %d", resp.StatusCode)
	}

	rawSpans, outSpans := raw.GetSpans(), exported.GetSpans()
	if len(outSpans) != 3 {
		t.Fatalf("exported %d spans, want server, outbound HTTP and database: %v", len(outSpans), names(outSpans))
	}
	for _, s := range outSpans {
		txt := spanText(s)
		for _, secret := range []string{secretToken, secretEmail, "asha.private", "example.com"} {
			if strings.Contains(txt, secret) {
				t.Errorf("exported span %q carries %q: %s", s.Name, secret, txt)
			}
		}
		for _, a := range s.Attributes {
			if !tracing.AllowedAttributes[a.Key] {
				t.Errorf("exported span %q has non-allowlisted attribute %s", s.Name, a.Key)
			}
		}
		if len(s.Events) > 0 {
			t.Errorf("exported span %q keeps events", s.Name)
		}
	}
	// The instrumentation itself records none of the values either; only
	// the deliberately planted attributes are present before the filter.
	for _, s := range rawSpans {
		txt := spanText(s)
		txt = strings.ReplaceAll(txt, "user.email="+secretEmail, "")
		txt = strings.ReplaceAll(txt, "montra.error_code="+secretToken+"?x="+secretEmail, "")
		if strings.Contains(txt, secretToken) || strings.Contains(txt, secretEmail) {
			t.Errorf("instrumentation recorded a value in span %q: %s", s.Name, txt)
		}
	}

	byName := map[string]tracetest.SpanStub{}
	for _, s := range outSpans {
		byName[s.Name] = s
	}
	server, ok := byName["POST /api/v1/things/{thingId}"]
	if !ok {
		t.Fatalf("server span not named after the route template: %v", names(outSpans))
	}
	if v, _ := attr(server, "montra.operation_id"); v.AsString() != "things-create" {
		t.Errorf("operation_id = %q", v.AsString())
	}
	if v, _ := attr(server, "http.route"); v.AsString() != "/api/v1/things/{thingId}" {
		t.Errorf("http.route = %q", v.AsString())
	}
	if v, _ := attr(server, "montra.error_code"); v.AsString() != "[redacted]" {
		t.Errorf("unsafe value under an allowed key must be redacted, got %q", v.AsString())
	}
	if got := server.SpanContext.TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Errorf("W3C traceparent not continued: trace %s", got)
	}
	host := strings.Split(strings.TrimPrefix(provider.URL, "http://"), ":")[0]
	if _, ok := byName["POST "+host]; !ok {
		t.Errorf("outbound span not named by host: %v", names(outSpans))
	}
	db, ok := byName["SELECT users"]
	if !ok {
		t.Fatalf("database span missing: %v", names(outSpans))
	}
	if v, _ := attr(db, "db.response.status_code"); v.AsString() != "23505" {
		t.Errorf("db status code = %q", v.AsString())
	}

	line := logs.String()
	if !strings.Contains(line, `"trace_id":"4bf92f3577b34da6a3ce929d0e0e4736"`) {
		t.Errorf("access log lacks trace_id: %s", line)
	}
	if strings.Contains(line, secretToken) || strings.Contains(line, secretEmail) {
		t.Errorf("access log carries a value: %s", line)
	}
}

func names(spans tracetest.SpanStubs) []string {
	out := make([]string, 0, len(spans))
	for _, s := range spans {
		out = append(out, s.Name)
	}
	return out
}

// With tracing off nothing is recorded and no trace_id is logged, even
// when the caller sends a traceparent.
func TestTracingOffIsInert(t *testing.T) {
	var logs bytes.Buffer
	prevLog := slog.Default()
	slog.SetDefault(logging.New(&logs, "debug", "json"))
	t.Cleanup(func() { slog.SetDefault(prevLog) })
	if tracing.Enabled() {
		t.Fatal("tracing must be off by default")
	}
	r := chi.NewRouter()
	r.Use(httpx.AccessLog(nil))
	r.Get("/x", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	r.ServeHTTP(httptest.NewRecorder(), req)
	if strings.Contains(logs.String(), "trace_id") {
		t.Fatalf("trace_id logged while tracing is off: %s", logs.String())
	}
}

func TestSQLSummary(t *testing.T) {
	for sql, want := range map[string]string{
		"select id from files where id = $1":                                                                               "SELECT files",
		"SELECT f.id FROM montra.files f JOIN users u ON u.id = f.owner":                                                   "SELECT files",
		"select exists (select 1 from files where id = $1 and status='ready')":                                             "SELECT files",
		"select set_config('montra.user_id', $1, true)":                                                                    "SELECT",
		"insert into audit_events (user_id) values ($1)":                                                                   "INSERT audit_events",
		"update files set status = 'ready' where id = $1":                                                                  "UPDATE files",
		"delete from transaction_attachments where file_id = $1":                                                           "DELETE transaction_attachments",
		"\n with picked as (select id from jobs for update skip locked)\nupdate jobs j set status = 'running' from picked": "UPDATE jobs",
		"-- comment with secret@example.com\nselect 1":                                                                     "SELECT",
		"select * from \"Weird Table\" where x = 'a@b.com'":                                                                "SELECT",
		"begin":                    "BEGIN",
		"'; drop table users; --":  "OTHER",
		"select 'from users' as x": "SELECT",
		"/* unterminated":          "OTHER",
		"select count(*) from (select 1 from ledger_entries) s": "SELECT ledger_entries",
	} {
		op, table := tracing.SQLSummary(sql)
		got := op
		if table != "" {
			got += " " + table
		}
		if got != want {
			t.Errorf("SQLSummary(%q) = %q, want %q", sql, got, want)
		}
	}
}

func TestRedactAllowlist(t *testing.T) {
	out := tracing.Redact([]attribute.KeyValue{
		attribute.String("http.route", "/api/v1/files/{fileId}/content"),
		attribute.String("url.full", "https://x/api?sig=abc"),
		attribute.String("server.address", "api.anthropic.com"),
		attribute.String("montra.request_id", "a@b.c"),
		attribute.Int("http.response.status_code", 200),
	})
	got := map[string]string{}
	for _, a := range out {
		got[string(a.Key)] = a.Value.String()
	}
	want := map[string]string{"http.route": "/api/v1/files/{fileId}/content", "server.address": "api.anthropic.com",
		"montra.request_id": "[redacted]", "http.response.status_code": "200"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

// Remote parents cannot force sampling: the configured ratio applies.
func TestSamplerIgnoresRemoteSampledFlag(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tp := tracing.NewProvider(exp, tracing.Options{ServiceName: "montra-test", Version: "t", SampleRatio: 0}, true)
	restore := tracing.Install(tp)
	defer restore()
	ctx := tracing.Extract(context.Background(), http.Header{"Traceparent": {"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"}})
	_, span := tracing.Tracer().Start(ctx, "x")
	span.End()
	if n := len(exp.GetSpans()); n != 0 {
		t.Fatalf("ratio 0 exported %d spans for a remote sampled parent", n)
	}
}
