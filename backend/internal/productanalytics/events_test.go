package productanalytics

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestRouteTemplateAcceptsTemplatesOnly(t *testing.T) {
	for _, ok := range []string{"/", "/dashboard", "/budgets/:budgetId", "/groups/:groupId/expenses/:expenseId/edit",
		"/settings/exchange-rates", "/help/guides/:guideId"} {
		if !RouteTemplate(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "dashboard", "/dashboard/", "/budgets/123", "/budgets/3f2a9c1e-0000-4000-8000-000000000000",
		"/people/a@b.co", "/search?q=x", "/a#b", "/a/b.c", "/Budgets", "/a b", "/trip2026", "/:id1", "//", "/a/b/c/d/e/f/g/h/i",
		"/abcdefghijklmnopqrstuvwxyzabcdefghij"} {
		if RouteTemplate(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestAggregateFoldsAndRefusesWholeBatch(t *testing.T) {
	keys, counts, err := aggregate(AnalyticsBatchInput{AppVersion: "1.2.3", Events: []AnalyticsEventInput{
		{Name: EventScreenView, Route: "/goals"}, {Name: EventFeatureUsed, Feature: "search_used"}, {Name: EventScreenView, Route: "/goals"},
		{Name: EventOnboardingStep, Step: "privacy", Outcome: "skipped"}, {Name: EventErrorShown, Code: "NETWORK_ERROR"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := []bucket{{EventScreenView, "/goals"}, {EventFeatureUsed, "search_used"}, {EventOnboardingStep, "privacy:skipped"}, {EventErrorShown, "NETWORK_ERROR"}}
	if !slices.Equal(keys, want) || !slices.Equal(counts, []int{2, 1, 1, 1}) {
		t.Fatalf("keys %v counts %v", keys, counts)
	}
	if _, _, err := aggregate(AnalyticsBatchInput{AppVersion: "1.2.3", Events: []AnalyticsEventInput{{Name: EventScreenView, Route: "/goals"},
		{Name: EventScreenView, Route: "/goals", Code: "TIMEOUT"}}}); err == nil {
		t.Fatal("a field of another event was accepted")
	}
	if _, _, err := aggregate(AnalyticsBatchInput{AppVersion: "1.0.0+4", Events: []AnalyticsEventInput{{Name: EventScreenView, Route: "/"}}}); err == nil {
		t.Fatal("a build number was accepted as the app version")
	}
}

func TestErrorCodesIncludeAPIAndClientCodes(t *testing.T) {
	codes := ErrorCodes()
	for _, c := range []string{"VALIDATION_ERROR", "MFA_CODE_INVALID", "NETWORK_ERROR", "COOKIES_BLOCKED"} {
		if !slices.Contains(codes, c) {
			t.Errorf("%s missing", c)
		}
	}
}

func TestQuotaCapsPerPersonPerDayInMemory(t *testing.T) {
	q := newQuota()
	a, b := uuid.New(), uuid.New()
	if got := q.take(a, "2026-11-13", 250, 300); got != 250 {
		t.Fatal(got)
	}
	if got := q.take(a, "2026-11-13", 100, 300); got != 50 {
		t.Fatalf("over the cap granted %d", got)
	}
	if got := q.take(a, "2026-11-13", 1, 300); got != 0 {
		t.Fatalf("after the cap granted %d", got)
	}
	if got := q.take(b, "2026-11-13", 10, 300); got != 10 {
		t.Fatalf("another person granted %d", got)
	}
	q.give(b, "2026-11-13", 10)
	if got := q.take(b, "2026-11-13", 300, 300); got != 300 {
		t.Fatalf("refund lost: %d", got)
	}
	// A new day starts over and forgets the previous one.
	if got := q.take(a, "2026-11-14", 300, 300); got != 300 {
		t.Fatalf("next day granted %d", got)
	}
	if len(q.used) != 1 {
		t.Fatalf("previous day kept: %d slots", len(q.used))
	}
	for k := range q.used {
		if slices.Equal(k[:16], a[:]) {
			t.Fatal("the quota stores the user ID")
		}
	}
}

func TestTruncateKeepsFirstEvents(t *testing.T) {
	keys := []bucket{{"a", "1"}, {"b", "2"}, {"c", "3"}}
	k, c := truncate(keys, []int{3, 4, 5}, 5)
	if len(k) != 2 || !slices.Equal(c, []int{3, 2}) {
		t.Fatalf("%v %v", k, c)
	}
}
