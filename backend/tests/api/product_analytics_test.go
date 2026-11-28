package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"montra/backend/internal/app"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/productanalytics"
	"montra/backend/internal/testutil/apitest"
)

// Product analytics (PA-001): consent-gated, aggregate-only daily counters
// with no user reference, a closed event allowlist, a per-person daily cap,
// small-count suppression in the admin-only staff view and retention.

// paVersion returns a unique app version per call, so each test reads only
// its own counters from the shared table.
var paVersionSeq = 0

func paVersion() string {
	paVersionSeq++
	return fmt.Sprintf("%d.%d.%d", 7, time.Now().Nanosecond()%900+1, paVersionSeq)
}

func paBatch(version string, events ...map[string]any) map[string]any {
	list := make([]any, len(events))
	for i, e := range events {
		list[i] = e
	}
	return map[string]any{"app_version": version, "events": list}
}

func screen(route string) map[string]any {
	return map[string]any{"name": "screen_view", "route": route}
}

func repeatEvent(e map[string]any, n int) []map[string]any {
	out := make([]map[string]any, n)
	for i := range out {
		out[i] = e
	}
	return out
}

// paCount is the stored counter for (event, dimension, version), summed over
// client kinds; paTotal sums every counter of a version.
func paCount(t *testing.T, s *apitest.Server, version, event, dim string) int {
	t.Helper()
	return workerCount(t, s, `select coalesce(sum(event_count), 0)::int from product_analytics_daily
		where app_version = $1 and event = $2 and dimension = $3`, version, event, dim)
}

func paTotal(t *testing.T, s *apitest.Server, version string) int {
	t.Helper()
	return workerCount(t, s, `select coalesce(sum(event_count), 0)::int from product_analytics_daily where app_version = $1`, version)
}

func analyticsConsentVersion(t *testing.T, c *apitest.Client) string {
	t.Helper()
	for _, x := range c.Do(t, http.MethodGet, "/legal", nil).Expect(t, http.StatusOK).Data()["consents"].([]any) {
		m := x.(map[string]any)
		if m["type"] == "product_analytics" {
			return m["version"].(string)
		}
	}
	t.Fatal("GET /legal does not list product_analytics")
	return ""
}

func optedIn(t *testing.T, c *apitest.Client) bool {
	t.Helper()
	prefs := c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()["preferences"].(map[string]any)
	return prefs["analytics_opt_in"].(bool)
}

func activeAnalyticsConsent(t *testing.T, c *apitest.Client) bool {
	t.Helper()
	for _, x := range c.Do(t, http.MethodGet, "/me/consents", nil).Expect(t, http.StatusOK).List() {
		if x.(map[string]any)["consent_type"] == "product_analytics" {
			return true
		}
	}
	return false
}

func firstDetailCode(r *apitest.Response) string {
	if e, ok := r.Body["error"].(map[string]any); ok {
		if d, ok := e["details"].([]any); ok && len(d) > 0 {
			c, _ := d[0].(map[string]any)["code"].(string)
			return c
		}
	}
	return ""
}

// Opted in, a batch is counted per (day, event, dimension, client kind, app
// version) and later batches add to the same counters. Opted out (the
// default, after withdrawing through either the preference or the consent,
// or with a consent to the earlier wording) the same batch answers 204 and
// stores nothing. The preference and the consent are one setting.
func TestProductAnalyticsCountsOnlyWhileOptedIn(t *testing.T) {
	s := apitest.New(t, nil)
	p := newPerson(t, s, "pa_counts", nil)
	v := paVersion()
	batch := paBatch(v, screen("/budgets/:budgetId"), screen("/budgets/:budgetId"), screen("/budgets/:budgetId"),
		map[string]any{"name": "feature_used", "feature": "transaction_created"},
		map[string]any{"name": "onboarding_step", "step": "privacy", "outcome": "completed"},
		map[string]any{"name": "error_shown", "code": "NETWORK_ERROR"})

	// New accounts are opted out: 204, nothing stored.
	if optedIn(t, p.c) || activeAnalyticsConsent(t, p.c) {
		t.Fatal("a new account starts opted in")
	}
	r := p.c.Do(t, http.MethodPost, "/analytics/events", batch).Expect(t, http.StatusNoContent)
	if len(r.Raw) != 0 {
		t.Fatalf("204 carried a body: %s", r.Raw)
	}
	if n := paTotal(t, s, v); n != 0 {
		t.Fatalf("opted-out batch stored %d events", n)
	}

	// Opting in through the consent turns the preference on too.
	p.c.Do(t, http.MethodPost, "/me/consents", map[string]any{"consent_type": "product_analytics",
		"version": analyticsConsentVersion(t, p.c)}).Expect(t, http.StatusCreated)
	if !optedIn(t, p.c) {
		t.Fatal("granting the consent did not turn analytics_opt_in on")
	}
	p.c.Do(t, http.MethodPost, "/analytics/events", batch).Expect(t, http.StatusNoContent)
	for _, want := range []struct {
		event, dim string
		n          int
	}{
		{"screen_view", "/budgets/:budgetId", 3},
		{"feature_used", "transaction_created", 1},
		{"onboarding_step", "privacy:completed", 1},
		{"error_shown", "NETWORK_ERROR", 1},
	} {
		if got := paCount(t, s, v, want.event, want.dim); got != want.n {
			t.Fatalf("%s %s = %d, want %d", want.event, want.dim, got, want.n)
		}
	}
	// Counters are keyed by the session's client kind and today's UTC day.
	kind := workerString(t, s, `select string_agg(distinct client_kind || '|' || day::text, ',') from product_analytics_daily where app_version = $1`, v)
	if want := "android|" + time.Now().UTC().Format(time.DateOnly); kind != want {
		t.Fatalf("client kind/day = %q, want %q", kind, want)
	}

	// Aggregate correctness: another batch adds to the same counters, and a
	// web session counts separately under its own client kind.
	p.c.Do(t, http.MethodPost, "/analytics/events", paBatch(v, screen("/budgets/:budgetId"), screen("/budgets/:budgetId"))).
		Expect(t, http.StatusNoContent)
	if got := paCount(t, s, v, "screen_view", "/budgets/:budgetId"); got != 5 {
		t.Fatalf("after a second batch = %d, want 5", got)
	}
	web := s.NewClient("web")
	email := workerString(t, s, `select email from users where id = $1`, p.id)
	web.Do(t, http.MethodPost, "/auth/login", map[string]any{"email": email, "password": apitest.Password}).Expect(t, http.StatusOK)
	web.Do(t, http.MethodPost, "/analytics/events", paBatch(v, screen("/budgets/:budgetId"))).Expect(t, http.StatusNoContent)
	if n := workerCount(t, s, `select event_count::int from product_analytics_daily where app_version = $1 and client_kind = 'web'`, v); n != 1 {
		t.Fatalf("web counter = %d", n)
	}
	if got := paTotal(t, s, v); got != 9 {
		t.Fatalf("total = %d, want 9", got)
	}

	// Opting out through the preference withdraws the consent; nothing more is counted.
	p.c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"analytics_opt_in": false}).Expect(t, http.StatusOK)
	if optedIn(t, p.c) || activeAnalyticsConsent(t, p.c) {
		t.Fatal("turning analytics_opt_in off left the consent active")
	}
	p.c.Do(t, http.MethodPost, "/analytics/events", batch).Expect(t, http.StatusNoContent)
	if got := paTotal(t, s, v); got != 9 {
		t.Fatalf("opted-out batch was counted: total %d", got)
	}

	// Opting in through the preference grants the consent at its current version.
	p.c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"analytics_opt_in": true}).Expect(t, http.StatusOK)
	if !activeAnalyticsConsent(t, p.c) {
		t.Fatal("turning analytics_opt_in on did not grant the consent")
	}
	if got := workerString(t, s, `select version from user_consents where user_id = $1 and consent_type = 'product_analytics' and revoked_at is null`, p.id); got != analyticsConsentVersion(t, p.c) {
		t.Fatalf("granted version %q", got)
	}
	p.c.Do(t, http.MethodPost, "/analytics/events", paBatch(v, screen("/goals"))).Expect(t, http.StatusNoContent)
	if got := paCount(t, s, v, "screen_view", "/goals"); got != 1 {
		t.Fatalf("after opting in again = %d", got)
	}

	// Withdrawing the consent turns the preference off and stops counting.
	p.c.Do(t, http.MethodDelete, "/me/consents/product_analytics", nil).Expect(t, http.StatusOK)
	if optedIn(t, p.c) {
		t.Fatal("withdrawing the consent left analytics_opt_in on")
	}
	p.c.Do(t, http.MethodPost, "/analytics/events", paBatch(v, screen("/goals"))).Expect(t, http.StatusNoContent)
	if got := paCount(t, s, v, "screen_view", "/goals"); got != 1 {
		t.Fatalf("counted after withdrawal: %d", got)
	}

	// A consent to the earlier wording ("recorded only") does not count.
	s.Env.ExecWorker(t, `insert into user_consents (user_id, consent_type, version) values ($1, 'product_analytics', '2026-11-01')`, p.id)
	p.c.Do(t, http.MethodPost, "/analytics/events", paBatch(v, screen("/goals"))).Expect(t, http.StatusNoContent)
	if got := paCount(t, s, v, "screen_view", "/goals"); got != 1 {
		t.Fatalf("counted under an outdated consent: %d", got)
	}

	// Sessions are required.
	anon := s.NewClient("android")
	anon.Do(t, http.MethodPost, "/analytics/events", batch).Expect(t, http.StatusUnauthorized)
}

// Anything outside the allowlist is refused with a coded 422 and nothing of
// the batch is stored, even for an opted-in person: unknown names, feature
// keys, steps and codes; fields that do not belong to the event or do not
// exist; and PII-shaped route values (IDs, digits, emails, query strings).
func TestProductAnalyticsRefusesAnythingOutsideTheAllowlist(t *testing.T) {
	s := apitest.New(t, nil)
	p := newPerson(t, s, "pa_refuse", nil)
	p.c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"analytics_opt_in": true}).Expect(t, http.StatusOK)
	v := paVersion()
	ok := screen("/transactions")
	cases := []struct {
		name  string
		body  map[string]any
		field string
		code  string
	}{
		{"unknown event", paBatch(v, ok, map[string]any{"name": "purchase_completed"}), "body.events[1].name", "invalid_choice"},
		{"unknown feature", paBatch(v, map[string]any{"name": "feature_used", "feature": "crypto_trading"}), "body.events[0].feature", "invalid_choice"},
		{"unknown step", paBatch(v, map[string]any{"name": "onboarding_step", "step": "bank_link", "outcome": "completed"}), "body.events[0].step", "invalid_choice"},
		{"unknown outcome", paBatch(v, map[string]any{"name": "onboarding_step", "step": "privacy", "outcome": "abandoned"}), "body.events[0].outcome", "invalid_choice"},
		{"error message instead of code", paBatch(v, map[string]any{"name": "error_shown", "code": "Card 4111 declined"}), "body.events[0].code", "invalid_choice"},
		{"amount field", paBatch(v, map[string]any{"name": "feature_used", "feature": "transaction_created", "amount": "1200.00"}), "body.events[0].amount", "unexpected_property"},
		{"user id field", paBatch(v, map[string]any{"name": "screen_view", "route": "/dashboard", "user_id": p.id}), "body.events[0].user_id", "unexpected_property"},
		{"timestamp field", paBatch(v, map[string]any{"name": "screen_view", "route": "/dashboard", "at": time.Now().Format(time.RFC3339)}), "body.events[0].at", "unexpected_property"},
		{"field of another event", paBatch(v, map[string]any{"name": "screen_view", "route": "/dashboard", "feature": "search_used"}), "body.events[0].feature", "unexpected_property"},
		{"missing route", paBatch(v, map[string]any{"name": "screen_view"}), "body.events[0].route", "required"},
		{"missing outcome", paBatch(v, map[string]any{"name": "onboarding_step", "step": "privacy"}), "body.events[0].outcome", "required"},
		{"numeric id in route", paBatch(v, screen("/budgets/12345")), "body.events[0].route", "route_not_template"},
		{"uuid in route", paBatch(v, screen("/budgets/"+p.id)), "body.events[0].route", "route_not_template"},
		{"email in route", paBatch(v, screen("/people/alice@example.com")), "body.events[0].route", "route_not_template"},
		{"query string", paBatch(v, screen("/search?q=rent")), "body.events[0].route", "route_not_template"},
		{"fragment", paBatch(v, screen("/transactions#salary")), "body.events[0].route", "route_not_template"},
		{"digits in a word", paBatch(v, screen("/groups/trip2026")), "body.events[0].route", "route_not_template"},
		{"full url", paBatch(v, screen("https://montra.example/dashboard")), "body.events[0].route", "route_not_template"},
		{"spaces", paBatch(v, screen("/merchants/big bazaar")), "body.events[0].route", "route_not_template"},
		{"long free-text word", paBatch(v, screen("/"+strings.Repeat("a", 40))), "body.events[0].route", "route_not_template"},
		{"build number", paBatch("1.0.0+1", ok), "body.app_version", "invalid_format"},
		{"free-text version", paBatch("my phone", ok), "body.app_version", ""},
		{"too many events", paBatch(v, repeatEvent(ok, 51)...), "body.events", "too_many"},
		{"empty batch", map[string]any{"app_version": v, "events": []any{}}, "body.events", "too_few"},
		{"unknown top-level field", map[string]any{"app_version": v, "events": []any{ok}, "device_id": "abc"}, "body.device_id", "unexpected_property"},
	}
	for _, c := range cases {
		r := p.c.Do(t, http.MethodPost, "/analytics/events", c.body)
		if r.Status != http.StatusUnprocessableEntity || r.ErrorCode() != "VALIDATION_ERROR" {
			t.Fatalf("%s: %d %s", c.name, r.Status, r.Raw)
		}
		if f := firstDetailField(r); f != c.field {
			t.Fatalf("%s: field %q, want %q (%s)", c.name, f, c.field, r.Raw)
		}
		if c.code != "" && firstDetailCode(r) != c.code {
			t.Fatalf("%s: code %q, want %q (%s)", c.name, firstDetailCode(r), c.code, r.Raw)
		}
	}
	if n := paTotal(t, s, v); n != 0 {
		t.Fatalf("refused batches stored %d events", n)
	}
	// Route templates from the routers are accepted.
	p.c.Do(t, http.MethodPost, "/analytics/events", paBatch(v, screen("/"), screen("/groups/:groupId/expenses/:expenseId/edit"),
		screen("/settings/exchange-rates"))).Expect(t, http.StatusNoContent)
	if n := paTotal(t, s, v); n != 3 {
		t.Fatalf("valid templates counted %d", n)
	}
}

// One person counts at most DailyCap events a day (the rest are dropped with
// the same 204), and bursts of batches are rate limited.
func TestProductAnalyticsDailyCapAndRateLimit(t *testing.T) {
	s := apitest.New(t, nil)
	p := newPerson(t, s, "pa_cap", nil)
	p.c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"analytics_opt_in": true}).Expect(t, http.StatusOK)
	v := paVersion()
	full := paBatch(v, repeatEvent(map[string]any{"name": "feature_used", "feature": "search_used"}, 50)...)
	for i := 0; i < 7; i++ {
		p.c.Do(t, http.MethodPost, "/analytics/events", full).Expect(t, http.StatusNoContent)
	}
	if got := paCount(t, s, v, "feature_used", "search_used"); got != productanalytics.DailyCap {
		t.Fatalf("350 events from one person counted %d, want the cap %d", got, productanalytics.DailyCap)
	}
	// Another person is not affected by the first one's cap.
	q := newPerson(t, s, "pa_cap_other", nil)
	q.c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"analytics_opt_in": true}).Expect(t, http.StatusOK)
	q.c.Do(t, http.MethodPost, "/analytics/events", paBatch(v, map[string]any{"name": "feature_used", "feature": "search_used"})).
		Expect(t, http.StatusNoContent)
	if got := paCount(t, s, v, "feature_used", "search_used"); got != productanalytics.DailyCap+1 {
		t.Fatalf("second person's event: %d", got)
	}

	// Rate limit: the per-person burst is 20 batches.
	limited := 0
	for i := 0; i < 30; i++ {
		r := q.c.Do(t, http.MethodPost, "/analytics/events", paBatch(v, screen("/dashboard")))
		if r.Status == http.StatusTooManyRequests {
			if r.ErrorCode() != "RATE_LIMITED" || r.Headers.Get("Retry-After") == "" {
				t.Fatalf("429 without code or Retry-After: %s", r.Raw)
			}
			limited++
		} else if r.Status != http.StatusNoContent {
			t.Fatalf("batch %d: %d %s", i, r.Status, r.Raw)
		}
	}
	if limited == 0 {
		t.Fatal("30 batches in a burst were never rate limited")
	}
}

// The staff view is for platform admins only, returns daily counts per
// event and dimension, hides every bucket under the threshold (reporting
// only how many were hidden) and never carries people's identifiers.
func TestProductAnalyticsStaffViewIsAdminOnlyAndSuppressesSmallCounts(t *testing.T) {
	s := apitest.New(t, nil)
	user := newPerson(t, s, "pa_member", nil)
	support := newPerson(t, s, "pa_support", nil)
	admin := newPerson(t, s, "pa_admin", nil)
	s.Env.ExecWorker(t, `update users set platform_role = 'support' where id = $1`, support.id)
	s.Env.ExecWorker(t, `update users set platform_role = 'admin' where id = $1`, admin.id)
	user.c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"analytics_opt_in": true}).Expect(t, http.StatusOK)
	v := paVersion()
	// A route word unique to this run keeps the buckets apart from other tests.
	tag := "/staff-view-" + strings.Map(func(r rune) rune { return 'a' + (r-'0')%26 }, strconv.Itoa(time.Now().Nanosecond()))
	big, small := tag+"-big", tag+"-small"
	user.c.Do(t, http.MethodPost, "/analytics/events", paBatch(v, append(repeatEvent(screen(big), 12), repeatEvent(screen(small), 3)...)...)).
		Expect(t, http.StatusNoContent)

	user.c.Do(t, http.MethodGet, "/admin/product-analytics", nil).Expect(t, http.StatusForbidden)
	support.c.Do(t, http.MethodGet, "/admin/product-analytics", nil).Expect(t, http.StatusForbidden)
	s.NewClient("android").Do(t, http.MethodGet, "/admin/product-analytics", nil).Expect(t, http.StatusUnauthorized)

	r := admin.c.Do(t, http.MethodGet, "/admin/product-analytics?days=7&event=screen_view", nil).Expect(t, http.StatusOK)
	d := r.Data()
	today := time.Now().UTC().Format(time.DateOnly)
	if d["threshold"].(float64) != productanalytics.SuppressionThreshold || d["window_days"].(float64) != 7 || d["to"] != today ||
		d["from"] != time.Now().UTC().AddDate(0, 0, -6).Format(time.DateOnly) {
		t.Fatalf("report header: %v", d)
	}
	if d["suppressed_buckets"].(float64) < 1 {
		t.Fatalf("the small bucket was not counted as suppressed: %v", d["suppressed_buckets"])
	}
	var dims []string
	for _, x := range d["rows"].([]any) {
		row := x.(map[string]any)
		if row["event"] != "screen_view" {
			t.Fatalf("event filter ignored: %v", row)
		}
		if row["count"].(float64) < productanalytics.SuppressionThreshold {
			t.Fatalf("bucket under the threshold shown: %v", row)
		}
		if _, split := row["client_kind"]; split {
			t.Fatalf("unsplit view carries client_kind: %v", row)
		}
		if row["dimension"] == big && (row["count"].(float64) != 12 || row["day"] != today) {
			t.Fatalf("big bucket: %v", row)
		}
		dims = append(dims, row["dimension"].(string))
	}
	if !slices.Contains(dims, big) || slices.Contains(dims, small) {
		t.Fatalf("visible dimensions %v: want %s shown and %s hidden", dims, big, small)
	}
	for _, leak := range []string{user.id, user.user, "@example.com"} {
		if strings.Contains(string(r.Raw), leak) {
			t.Fatalf("staff view contains %s", leak)
		}
	}

	// Split by client kind and app version.
	split := admin.c.Do(t, http.MethodGet, "/admin/product-analytics?days=1&split=true", nil).Expect(t, http.StatusOK).Data()
	found := false
	for _, x := range split["rows"].([]any) {
		row := x.(map[string]any)
		if row["dimension"] == big {
			found = row["client_kind"] == "android" && row["app_version"] == v && row["count"].(float64) == 12
		}
	}
	if !found {
		t.Fatalf("split view lacks %s by client and version: %v", big, split["rows"])
	}
	admin.c.Do(t, http.MethodGet, "/admin/product-analytics?days=401", nil).Expect(t, http.StatusUnprocessableEntity)
	admin.c.Do(t, http.MethodGet, "/admin/product-analytics?event=purchase", nil).Expect(t, http.StatusUnprocessableEntity)
}

// The hourly retention job deletes counters older than RetentionDays and
// keeps newer ones.
func TestProductAnalyticsRetention(t *testing.T) {
	s := apitest.New(t, nil)
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, s.Env.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(ctx) }()
	v := paVersion()
	days := productanalytics.RetentionDays
	if _, err := owner.Exec(ctx, `insert into montra.product_analytics_daily (day, event, dimension, client_kind, app_version, event_count) values
		((now() at time zone 'utc')::date - $2::int - 1, 'screen_view', '/expired', 'web', $1, 40),
		((now() at time zone 'utc')::date - $2::int + 1, 'screen_view', '/kept', 'web', $1, 40)`, v, days); err != nil {
		t.Fatal(err)
	}
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		_, _, err := jobs.Enqueue(ctx, tx, jobs.Spec{Type: app.JobRetentionCleanup, DedupeKey: "pa-retention:" + v})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s.RunJobs(t)
	if n := paCount(t, s, v, "screen_view", "/expired"); n != 0 {
		t.Fatalf("counter older than %d days kept", days)
	}
	if n := paCount(t, s, v, "screen_view", "/kept"); n != 40 {
		t.Fatalf("counter inside the retention period deleted: %d", n)
	}
}

// The counters table has no user reference, no personal or free-text column
// and nothing finer than a day; the API role can neither read nor write it
// directly, only add through the consent-checking definer function.
func TestProductAnalyticsCountersTableHasNoUserColumn(t *testing.T) {
	s := apitest.New(t, nil)
	ctx := context.Background()
	var cols []string
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select column_name || ':' || data_type from information_schema.columns
			where table_schema = 'montra' and table_name = 'product_analytics_daily' order by ordinal_position`)
		if err != nil {
			return err
		}
		cols, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{"day:date", "event:text", "dimension:text", "client_kind:text", "app_version:text", "event_count:bigint"}
	if !slices.Equal(cols, want) {
		t.Fatalf("columns %v, want exactly %v", cols, want)
	}
	for _, c := range cols {
		if strings.Contains(c, "user") || strings.Contains(c, "uuid") || strings.Contains(c, "timestamp") || strings.Contains(c, "inet") {
			t.Fatalf("personal or precise column %s", c)
		}
	}
	// No foreign key can point at a person either.
	if n := workerCount(t, s, `select count(*)::int from pg_constraint where conrelid = 'montra.product_analytics_daily'::regclass and contype = 'f'`); n != 0 {
		t.Fatalf("%d foreign keys on the counters table", n)
	}

	p := newPerson(t, s, "pa_direct", nil)
	p.c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"analytics_opt_in": true}).Expect(t, http.StatusOK)
	uid := userID(t, s, workerString(t, s, `select email from users where id = $1`, p.id))
	for _, q := range []string{
		`select count(*) from product_analytics_daily`,
		`insert into product_analytics_daily (day, event, dimension, client_kind, app_version, event_count) values (current_date, 'screen_view', '/x', 'web', '1.0.0', 1000)`,
		`delete from product_analytics_daily`,
	} {
		err := s.Env.App.WithUserTx(ctx, uid, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, q); return err })
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Fatalf("API role ran %q: %v", q, err)
		}
	}
}
