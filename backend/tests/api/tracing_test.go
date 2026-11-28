package api_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"montra/backend/internal/platform/tracing"
	"montra/backend/internal/testutil/apitest"
)

// Real API flows with tracing on (OPS-004): registration and sign-in carry
// an email and password in the body, an authenticated request carries the
// email and a token in its query string, and a download carries a signed
// token. No exported span (server, database, job or outbox) contains any
// of them.
func TestTracingRedactsRealRequests(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithSpanProcessor(sdktrace.NewSimpleSpanProcessor(tracing.Redacting(exp))))
	restore := tracing.Install(tp)
	defer restore()

	s := apitest.New(t, nil)
	addr := s.Register(t, "tracer")
	c, refresh := s.Login(t, addr)
	const queryToken = "qtok_9a8b7c6d5e4f3a2b1c0d"
	c.Do(t, http.MethodGet, "/transactions?search="+url.QueryEscape(addr)+"&token="+queryToken, nil)
	sig := "sig_" + strings.Repeat("Zx9", 12)
	resp, err := http.Get(s.URL + "/api/v1/files/" + uuid.NewString() + "/content?exp=1&sub=" + url.QueryEscape(addr) + "&sig=" + sig) //nolint:noctx // test
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	fid := uploadForScan(t, c, "receipt", "r2.png", "image/png", pngBytes(t))
	c.Do(t, http.MethodPost, "/files/"+fid+"/complete", nil).Expect(t, http.StatusOK) // emits file.ready
	s.RunJobs(t)

	spans := exp.GetSpans()
	kinds := map[string]bool{}
	for _, sp := range spans {
		switch {
		case strings.HasPrefix(sp.Name, "job "):
			kinds["job"] = true
		case sp.Name == "outbox.relay":
			kinds["outbox"] = true
		case strings.HasPrefix(sp.Name, "POST /api/v1/auth/login"):
			kinds["server"] = true
		case strings.HasPrefix(sp.Name, "SELECT ") || strings.HasPrefix(sp.Name, "INSERT ") || strings.HasPrefix(sp.Name, "UPDATE "):
			kinds["db"] = true
		}
		txt := spanText(sp)
		for _, secret := range []string{addr, url.QueryEscape(addr), apitest.Password, c.Bearer, refresh, queryToken, sig} {
			if strings.Contains(txt, secret) {
				t.Errorf("span %q carries a secret value: %s", sp.Name, txt)
			}
		}
		for _, a := range sp.Attributes {
			if !tracing.AllowedAttributes[a.Key] {
				t.Errorf("span %q has non-allowlisted attribute %s", sp.Name, a.Key)
			}
		}
	}
	for _, k := range []string{"job", "outbox", "server", "db"} {
		if !kinds[k] {
			t.Errorf("no %s span among %d spans", k, len(spans))
		}
	}
}

func spanText(s tracetest.SpanStub) string {
	var b strings.Builder
	b.WriteString(s.Name + "|" + s.Status.Description + "|")
	for _, a := range s.Attributes {
		b.WriteString(string(a.Key) + "=" + a.Value.String() + "|")
	}
	for _, e := range s.Events {
		b.WriteString(e.Name + "|")
	}
	return b.String()
}
