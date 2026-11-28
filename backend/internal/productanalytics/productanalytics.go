// Package productanalytics is Montra's first-party, privacy-minimal product
// analytics (PA-001, spec §16): consent-gated, aggregate-only daily counters
// of a closed set of events, with no third party, no personal data and no
// sensitive fields.
//
//   - Clients send small batches to POST /analytics/events only while the
//     person has opted in (the product_analytics consent, mirrored by the
//     analytics_opt_in preference: one setting).
//   - The server validates every event against the allowlists (events.go),
//     checks the opt-in again in the database and, when it holds, adds the
//     batch to today's counters keyed by (UTC day, event, dimension, client
//     kind, app version). The counters table has no user column: the session
//     is used for the opt-in check only. Opted-out batches are dropped with
//     the same 204 answer, so the response never reveals the setting.
//   - Batches are rate limited per person, and a per-person daily cap (kept
//     in this process's memory only, never stored) stops one person from
//     skewing the counts.
//   - Platform admins read daily counts through GET /admin/product-analytics,
//     where buckets under 10 events are suppressed.
//   - The hourly retention job deletes counters older than RetentionDays.
package productanalytics

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/ratelimit"
	"montra/backend/internal/users"
)

// ConsentType is the consent that gates collection.
const ConsentType = "product_analytics"

// DailyCap is the most events counted per person per UTC day; the rest of
// the day's events are dropped (still answered 204).
const DailyCap = 300

// RetentionDays is how long daily counters are kept.
const RetentionDays = 400

// RetentionSQL deletes counters older than $1 days (run by the worker role
// in the hourly retention job).
const RetentionSQL = `delete from product_analytics_daily where day < (now() at time zone 'utc')::date - $1::int`

// SuppressionThreshold is the smallest bucket the staff view shows. It is
// enforced in montra.admin_product_analytics; this constant documents it.
const SuppressionThreshold = 10

// batchPolicy limits batches per person: a burst of 20, then one every 3 s.
var batchPolicy = ratelimit.Policy{Name: "product_analytics", Every: 3 * time.Second, Burst: 20}

// Service implements product analytics.
type Service struct {
	DB *database.DB

	once    sync.Once
	limiter *ratelimit.Limiter
	quota   *quota
}

func (s *Service) init() {
	s.once.Do(func() {
		s.limiter = ratelimit.New()
		s.quota = newQuota()
	})
}

// quota counts events per person for the current UTC day, in memory only.
// Keys are HMACs of the user ID under a random per-process key, so even the
// process memory holds no user ID; the whole map is dropped when the day
// changes (and on restart).
type quota struct {
	mu   sync.Mutex
	key  []byte
	day  string
	used map[[32]byte]int
}

func newQuota() *quota {
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	return &quota{key: k, used: map[[32]byte]int{}}
}

func (q *quota) slot(uid uuid.UUID) [32]byte {
	m := hmac.New(sha256.New, q.key)
	m.Write(uid[:])
	var out [32]byte
	copy(out[:], m.Sum(nil))
	return out
}

// take reserves up to n events of today's allowance and returns how many
// were granted.
func (q *quota) take(uid uuid.UUID, day string, n, limit int) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.day != day {
		q.day, q.used = day, map[[32]byte]int{}
	}
	k := q.slot(uid)
	left := limit - q.used[k]
	if left <= 0 {
		return 0
	}
	if n > left {
		n = left
	}
	q.used[k] += n
	return n
}

// give returns n events reserved by take (nothing was counted).
func (q *quota) give(uid uuid.UUID, day string, n int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.day != day {
		return
	}
	k := q.slot(uid)
	if q.used[k] -= n; q.used[k] <= 0 {
		delete(q.used, k)
	}
}

func clientKind(k string) string {
	switch k {
	case "web", "android", "ios":
		return k
	}
	return "unknown"
}

// truncate keeps the first n events of the aggregated buckets.
func truncate(keys []bucket, counts []int, n int) ([]bucket, []int) {
	for i, c := range counts {
		if n <= 0 {
			return keys[:i], counts[:i]
		}
		if c > n {
			counts[i] = n
		}
		n -= counts[i]
	}
	return keys, counts
}

// Record validates a batch and, when the caller has opted in, adds it to
// today's counters. Opted-out and over-cap batches are dropped silently.
func (s *Service) Record(ctx context.Context, in AnalyticsBatchInput) error {
	s.init()
	p, err := identity.Require(ctx)
	if err != nil {
		return err
	}
	keys, counts, err := aggregate(in)
	if err != nil {
		return err
	}
	if ok, retry := s.limiter.Allow(batchPolicy, p.UserID.String()); !ok {
		return apperr.RateLimited().WithRetryAfter(retry)
	}
	total := 0
	for _, c := range counts {
		total += c
	}
	day := time.Now().UTC().Format(time.DateOnly)
	granted := s.quota.take(p.UserID, day, total, DailyCap)
	if granted == 0 {
		return nil
	}
	keys, counts = truncate(keys, counts, granted)
	events := make([]string, len(keys))
	dims := make([]string, len(keys))
	for i, k := range keys {
		events[i], dims[i] = k.event, k.dimension
	}
	version, _ := users.CurrentConsentVersion(ConsentType)
	var counted int
	err = s.DB.WithUserTx(ctx, p.UserID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select montra.product_analytics_record($1, $2, $3, $4, $5, $6)`,
			version, clientKind(p.ClientKind), in.AppVersion, events, dims, counts).Scan(&counted)
	})
	if err != nil {
		s.quota.give(p.UserID, day, granted)
		return database.MapError(err)
	}
	if counted == 0 {
		s.quota.give(p.UserID, day, granted) // not opted in: nothing counted
	}
	return nil
}

// ProductAnalyticsRow is one visible bucket of the staff view.
type ProductAnalyticsRow struct {
	Day        string  `json:"day" doc:"UTC day (YYYY-MM-DD)"`
	Event      string  `json:"event" enum:"screen_view,feature_used,onboarding_step,error_shown"`
	Dimension  string  `json:"dimension" doc:"Route template, feature key, step:outcome or error code"`
	ClientKind *string `json:"client_kind,omitempty" enum:"web,android,ios,unknown" doc:"Only when split=true"`
	AppVersion *string `json:"app_version,omitempty" doc:"Only when split=true"`
	Count      int64   `json:"count" doc:"Events counted (at least threshold)"`
}

// ProductAnalyticsReport is the staff view of the daily counters.
type ProductAnalyticsReport struct {
	WindowDays        int                   `json:"window_days"`
	From              string                `json:"from" doc:"First UTC day (inclusive)"`
	To                string                `json:"to" doc:"Last UTC day (inclusive, today)"`
	Threshold         int                   `json:"threshold" doc:"Buckets with fewer events are hidden (small-count suppression)"`
	SuppressedBuckets int64                 `json:"suppressed_buckets" doc:"How many buckets were hidden (never their counts)"`
	Truncated         bool                  `json:"truncated" doc:"More than 5000 buckets matched; narrow the window or filter by event"`
	Rows              []ProductAnalyticsRow `json:"rows" doc:"Newest day first, then event, then largest count"`
}

// ProductAnalyticsQuery selects the staff view.
type ProductAnalyticsQuery struct {
	Days  int    `query:"days" minimum:"1" maximum:"400" default:"30" doc:"Window in UTC days ending today"`
	Event string `query:"event" enum:"screen_view,feature_used,onboarding_step,error_shown," doc:"Only this event"`
	Split bool   `query:"split" doc:"Also split by client kind and app version (smaller buckets, so more are suppressed)"`
}

// Report returns daily counts per event and dimension (platform admins).
func (s *Service) Report(ctx context.Context, q ProductAnalyticsQuery) (*ProductAnalyticsReport, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	days := q.Days
	if days < 1 || days > 400 {
		days = 30
	}
	to := time.Now().UTC().Truncate(24 * time.Hour)
	from := to.AddDate(0, 0, -(days - 1))
	var event *string
	if q.Event != "" {
		event = &q.Event
	}
	var raw []byte
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select montra.admin_product_analytics($1::date, $2::date, $3, $4)`,
			from.Format(time.DateOnly), to.Format(time.DateOnly), event, q.Split).Scan(&raw)
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	out := ProductAnalyticsReport{WindowDays: days, From: from.Format(time.DateOnly), To: to.Format(time.DateOnly)}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out.Rows == nil {
		out.Rows = []ProductAnalyticsRow{}
	}
	return &out, nil
}

// Routes mounts the endpoints.
func (s *Service) Routes(api huma.API) {
	record := httpx.MaxBody(httpx.Rate(httpx.Op("analytics-events-record", http.MethodPost, "/analytics/events",
		"Send product analytics events (only while opted in; aggregate counters, no personal data)", "Product analytics"), "write"), 16<<10)
	record.DefaultStatus = http.StatusNoContent
	record.Description = "Always 204 for a valid batch, whether or not it was counted (opted out, over the daily cap), " +
		"so the answer never reveals the setting. Invalid events refuse the whole batch with 422 VALIDATION_ERROR " +
		"(detail codes invalid_choice, required, unexpected_property, route_not_template, invalid_format)."
	httpx.Protected(api, record,
		func(ctx context.Context, in *struct{ Body AnalyticsBatchInput }) (*struct{}, error) {
			if err := s.Record(ctx, in.Body); err != nil {
				return nil, err
			}
			return nil, nil
		})
	httpx.Protected(api, httpx.Staff(httpx.Op("admin-product-analytics", http.MethodGet, "/admin/product-analytics",
		"Daily product analytics counts per event and dimension (admin; buckets under 10 are hidden)", "Admin"), "admin"),
		func(ctx context.Context, in *ProductAnalyticsQuery) (*httpx.Response[ProductAnalyticsReport], error) {
			r, err := s.Report(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *r), nil
		})
}
