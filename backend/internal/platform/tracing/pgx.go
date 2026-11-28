package tracing

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// PgxTracer creates a client span per query and batch (pgx.QueryTracer,
// pgx.BatchTracer). A span records the statement kind and the main table
// (db.operation.name, db.collection.name) and, on failure, the SQLSTATE.
// SQL text and arguments are never recorded. Queries outside a traced
// request or job (worker polling) get no span.
type PgxTracer struct{}

type pgSpanKey struct{}

func startDBSpan(ctx context.Context, sql string) context.Context {
	if !Enabled() || !trace.SpanContextFromContext(ctx).IsValid() {
		return ctx
	}
	op, table := SQLSummary(sql)
	name := op
	attrs := []attribute.KeyValue{attribute.String("db.system.name", "postgresql"), attribute.String("db.operation.name", op)}
	if table != "" {
		name += " " + table
		attrs = append(attrs, attribute.String("db.collection.name", table))
	}
	ctx, span := Tracer().Start(ctx, name, trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attrs...))
	return context.WithValue(ctx, pgSpanKey{}, span)
}

func endDBSpan(ctx context.Context, err error) {
	span, ok := ctx.Value(pgSpanKey{}).(trace.Span)
	if !ok {
		return
	}
	if err != nil {
		var pe *pgconn.PgError
		switch {
		case errors.As(err, &pe):
			span.SetAttributes(attribute.String("db.response.status_code", pe.Code))
			Fail(span, pe.Code)
		case errors.Is(err, context.Canceled):
			Fail(span, "canceled")
		case errors.Is(err, context.DeadlineExceeded):
			Fail(span, "timeout")
		default:
			Fail(span, "error")
		}
	}
	span.End()
}

// TraceQueryStart implements pgx.QueryTracer.
func (PgxTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return startDBSpan(ctx, data.SQL)
}

// TraceQueryEnd implements pgx.QueryTracer.
func (PgxTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	endDBSpan(ctx, data.Err)
}

// TraceBatchStart implements pgx.BatchTracer (one span per batch).
func (PgxTracer) TraceBatchStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceBatchStartData) context.Context {
	return startDBSpan(ctx, "BATCH")
}

// TraceBatchQuery implements pgx.BatchTracer.
func (PgxTracer) TraceBatchQuery(context.Context, *pgx.Conn, pgx.TraceBatchQueryData) {}

// TraceBatchEnd implements pgx.BatchTracer.
func (PgxTracer) TraceBatchEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceBatchEndData) {
	endDBSpan(ctx, data.Err)
}

var identRe = regexp.MustCompile(`^[a-z_][a-z0-9_]*(\.[a-z_][a-z0-9_]*)?$`)

type sqlToken struct {
	word  string
	depth int
}

// tokenize splits SQL into lower-cased words with their parenthesis depth,
// skipping comments, string literals and quoted identifiers (their content
// never reaches a span).
func tokenize(sql string) []sqlToken {
	var out []sqlToken
	depth := 0
	i := 0
	for i < len(sql) && len(out) < 400 {
		c := sql[i]
		switch {
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(sql) && sql[i+1] == '*':
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				return out
			}
			i += end + 4
		case c == '\'' || c == '"':
			end := strings.IndexByte(sql[i+1:], c)
			if end < 0 {
				return out
			}
			out = append(out, sqlToken{word: "?", depth: depth}) // a literal or quoted name, never read
			i += end + 2
		case c == '(':
			depth++
			i++
		case c == ')':
			depth--
			i++
		case c == '_' || c == '.' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9'):
			j := i
			for j < len(sql) {
				d := sql[j]
				if d == '_' || d == '.' || (d >= 'a' && d <= 'z') || (d >= 'A' && d <= 'Z') || (d >= '0' && d <= '9') {
					j++
					continue
				}
				break
			}
			out = append(out, sqlToken{word: strings.ToLower(sql[i:j]), depth: depth})
			i = j
		default:
			i++
		}
	}
	return out
}

var sqlVerbs = map[string]bool{"select": true, "insert": true, "update": true, "delete": true}

// SQLSummary returns the statement kind (SELECT, INSERT, …, upper case) and
// the main table name when it can be read safely ("" otherwise). It never
// returns literal values: string literals, comments and quoted identifiers
// are skipped and a table name must be a plain identifier.
func SQLSummary(sql string) (op, table string) {
	toks := tokenize(sql)
	if len(toks) == 0 {
		return "OTHER", ""
	}
	first := toks[0].word
	if !identRe.MatchString(first) || len(first) > 20 {
		return "OTHER", ""
	}
	start := 0
	if first == "with" {
		// The main statement is the first verb back at depth 0 after the
		// common table expressions.
		start = -1
		for i := 1; i < len(toks); i++ {
			if toks[i].depth == 0 && sqlVerbs[toks[i].word] {
				start = i
				break
			}
		}
		if start < 0 {
			return "WITH", ""
		}
	}
	verb := toks[start].word
	op = strings.ToUpper(verb)
	next := func(after string, from int, depth0 bool) string {
		for i := from; i+1 < len(toks); i++ {
			if toks[i].word == after && (!depth0 || toks[i].depth == toks[start].depth) {
				if w := toks[i+1].word; identRe.MatchString(w) && toks[i+1].depth == toks[i].depth && !sqlKeywords[w] {
					return w
				}
			}
		}
		return ""
	}
	switch verb {
	case "insert":
		table = next("into", start, true)
	case "update":
		if start+1 < len(toks) {
			if w := toks[start+1].word; identRe.MatchString(w) && w != "only" {
				table = w
			}
		}
	case "delete":
		table = next("from", start, true)
	case "select":
		if table = next("from", start, true); table == "" {
			table = next("from", start, false) // e.g. select exists (select 1 from files …)
		}
	}
	if sqlKeywords[table] {
		table = ""
	}
	return op, strings.TrimPrefix(table, "montra.")
}

var sqlKeywords = map[string]bool{"select": true, "lateral": true, "unnest": true, "only": true, "jsonb_to_recordset": true,
	"where": true, "generate_series": true}
