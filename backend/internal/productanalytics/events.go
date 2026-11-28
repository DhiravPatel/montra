package productanalytics

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"montra/backend/internal/platform/apperr"
)

// Event names (the closed allowlist; the contract publishes it as an enum).
const (
	EventScreenView     = "screen_view"     // dimension: a route template
	EventFeatureUsed    = "feature_used"    // dimension: a feature key
	EventOnboardingStep = "onboarding_step" // dimension: step:outcome
	EventErrorShown     = "error_shown"     // dimension: an error code
)

// EventNames lists every accepted event name.
var EventNames = []string{EventScreenView, EventFeatureUsed, EventOnboardingStep, EventErrorShown}

// FeatureKeys are the features clients may report as used. Clients derive
// them from successful API operations (a fixed map of method and contract
// path to key), never from what the person typed.
var FeatureKeys = []string{
	"account_created",
	"transaction_created",
	"transfer_created",
	"budget_created",
	"goal_created",
	"bill_created",
	"recurring_created",
	"subscription_created",
	"receipt_uploaded",
	"import_started",
	"reconciliation_started",
	"report_requested",
	"data_export_requested",
	"search_used",
	"saved_filter_created",
	"dashboard_layout_saved",
	"group_created",
	"group_expense_created",
	"settlement_recorded",
	"friend_request_sent",
	"community_post_created",
	"challenge_joined",
	"support_request_sent",
	"insight_feedback_sent",
}

// OnboardingSteps are the onboarding pages clients report (the region page
// covers the API's country, currency and timezone steps).
var OnboardingSteps = []string{"welcome", "privacy", "region", "income", "goals", "accounts", "categories", "notifications"}

// OnboardingOutcomes say how a step ended.
var OnboardingOutcomes = []string{"completed", "skipped"}

// ClientErrorCodes are the client-side error codes (no response from the
// API) that error_shown may carry besides the API's own codes.
var ClientErrorCodes = []string{"NETWORK_ERROR", "UNKNOWN_ERROR", "COOKIES_BLOCKED"}

// ErrorCodes lists every code error_shown accepts: the API's closed error
// code list plus ClientErrorCodes.
func ErrorCodes() []string {
	out := make([]string, 0, 40)
	for _, c := range apperr.Codes() {
		out = append(out, string(c))
	}
	return append(out, ClientErrorCodes...)
}

// MaxBatch is the most events one request may carry.
const MaxBatch = 50

// Route templates: "/" or up to 8 segments, each a static word of lowercase
// letters and hyphens (at most 32 characters) or a parameter placeholder
// such as ":budgetId". Digits, dots, @, query strings and fragments are
// refused, so IDs, emails, amounts and search terms cannot be sent as a
// route.
var (
	staticSegment = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	paramSegment  = regexp.MustCompile(`^:[a-zA-Z]{1,40}$`)
	appVersionRe  = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,4}$`)
)

const (
	maxRouteLength    = 120
	maxRouteSegments  = 8
	maxStaticSegment  = 32
	codeNotTemplate   = "route_not_template"
	codeEventMismatch = "unexpected_property"
	codeRequired      = "required"
	codeInvalidVer    = "invalid_format"
)

// RouteTemplate reports whether r is a route template (see above).
func RouteTemplate(r string) bool {
	if r == "/" {
		return true
	}
	if len(r) > maxRouteLength || !strings.HasPrefix(r, "/") || strings.HasSuffix(r, "/") {
		return false
	}
	segs := strings.Split(r[1:], "/")
	if len(segs) > maxRouteSegments {
		return false
	}
	for _, s := range segs {
		switch {
		case paramSegment.MatchString(s):
		case len(s) <= maxStaticSegment && staticSegment.MatchString(s):
		default:
			return false
		}
	}
	return true
}

// AppVersion reports whether v is a plain MAJOR.MINOR.PATCH version.
func AppVersion(v string) bool { return appVersionRe.MatchString(v) }

// AnalyticsEventInput is one event as a client sends it. Exactly the field that
// belongs to the event name is set: route (screen_view), feature
// (feature_used), step and outcome (onboarding_step) or code (error_shown).
// There is no field for IDs, amounts, merchants, names, free text or
// timestamps, and unknown fields are refused.
type AnalyticsEventInput struct {
	Name    string `json:"name" doc:"Event name (closed allowlist)"`
	Route   string `json:"route,omitempty" maxLength:"120" doc:"screen_view only: the route template from the router definition, for example /budgets/:budgetId. Lowercase words, hyphens and :param placeholders; never IDs, digits, emails or query strings."`
	Feature string `json:"feature,omitempty" doc:"feature_used only: a feature key"`
	Step    string `json:"step,omitempty" doc:"onboarding_step only: the onboarding page"`
	Outcome string `json:"outcome,omitempty" doc:"onboarding_step only: completed or skipped"`
	Code    string `json:"code,omitempty" doc:"error_shown only: the error code shown (never its message)"`
}

// TransformSchema publishes the allowlists as enums from the Go lists, so
// the contract and the server cannot drift.
func (AnalyticsEventInput) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	set := func(prop string, values []string) {
		if p, ok := s.Properties[prop]; ok {
			p.Enum = nil
			for _, v := range values {
				p.Enum = append(p.Enum, v)
			}
		}
	}
	set("name", EventNames)
	set("feature", FeatureKeys)
	set("step", OnboardingSteps)
	set("outcome", OnboardingOutcomes)
	set("code", ErrorCodes())
	return s
}

// AnalyticsBatchInput is POST /analytics/events.
type AnalyticsBatchInput struct {
	AppVersion string                `json:"app_version" maxLength:"14" doc:"Client app version as MAJOR.MINOR.PATCH (no build number)"`
	Events     []AnalyticsEventInput `json:"events" minItems:"1" maxItems:"50"`
}

type bucket struct{ event, dimension string }

func fieldErr(field, code, msg string, params map[string]string) error {
	return apperr.FieldCode(field, code, msg, params)
}

// dimension validates one event and returns its counter dimension.
func dimension(i int, e AnalyticsEventInput) (string, error) {
	at := "body.events[" + strconv.Itoa(i) + "]."
	// fields lists which optional fields are set; each event allows exactly its own.
	set := map[string]bool{"route": e.Route != "", "feature": e.Feature != "", "step": e.Step != "", "outcome": e.Outcome != "", "code": e.Code != ""}
	var want []string
	switch e.Name {
	case EventScreenView:
		want = []string{"route"}
	case EventFeatureUsed:
		want = []string{"feature"}
	case EventOnboardingStep:
		want = []string{"step", "outcome"}
	case EventErrorShown:
		want = []string{"code"}
	default:
		return "", fieldErr(at+"name", "invalid_choice", "Unknown event name.", map[string]string{"allowed": strings.Join(EventNames, ",")})
	}
	for _, f := range []string{"route", "feature", "step", "outcome", "code"} {
		in := slices.Contains(want, f)
		if in && !set[f] {
			return "", fieldErr(at+f, codeRequired, e.Name+" needs "+f+".", map[string]string{"property": f})
		}
		if !in && set[f] {
			return "", fieldErr(at+f, codeEventMismatch, e.Name+" does not take "+f+".", nil)
		}
	}
	switch e.Name {
	case EventScreenView:
		if !RouteTemplate(e.Route) {
			return "", fieldErr(at+"route", codeNotTemplate,
				"Send the route template (for example /budgets/:budgetId), never IDs, digits, emails or query strings.", nil)
		}
		return e.Route, nil
	case EventFeatureUsed:
		if !slices.Contains(FeatureKeys, e.Feature) {
			return "", fieldErr(at+"feature", "invalid_choice", "Unknown feature key.", nil)
		}
		return e.Feature, nil
	case EventOnboardingStep:
		if !slices.Contains(OnboardingSteps, e.Step) {
			return "", fieldErr(at+"step", "invalid_choice", "Unknown onboarding step.", nil)
		}
		if !slices.Contains(OnboardingOutcomes, e.Outcome) {
			return "", fieldErr(at+"outcome", "invalid_choice", "Use completed or skipped.", nil)
		}
		return e.Step + ":" + e.Outcome, nil
	default: // EventErrorShown
		if !slices.Contains(ErrorCodes(), e.Code) {
			return "", fieldErr(at+"code", "invalid_choice", "Unknown error code.", nil)
		}
		return e.Code, nil
	}
}

// aggregate validates a batch and folds it into buckets (event, dimension)
// with counts, in first-seen order. Any invalid event refuses the whole
// batch.
func aggregate(in AnalyticsBatchInput) ([]bucket, []int, error) {
	if !AppVersion(in.AppVersion) {
		return nil, nil, fieldErr("body.app_version", codeInvalidVer, "Use MAJOR.MINOR.PATCH, for example 1.4.0.", nil)
	}
	if len(in.Events) == 0 || len(in.Events) > MaxBatch {
		return nil, nil, fieldErr("body.events", "too_many", "Send 1 to 50 events.", map[string]string{"max": strconv.Itoa(MaxBatch)})
	}
	idx := map[bucket]int{}
	var keys []bucket
	var counts []int
	for i, e := range in.Events {
		d, err := dimension(i, e)
		if err != nil {
			return nil, nil, err
		}
		k := bucket{e.Name, d}
		if j, ok := idx[k]; ok {
			counts[j]++
			continue
		}
		idx[k] = len(keys)
		keys = append(keys, k)
		counts = append(counts, 1)
	}
	return keys, counts, nil
}
