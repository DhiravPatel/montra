package healthcheck

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

func one[T any](ctx context.Context) func(*T, error) (*httpx.Response[T], error) {
	return func(x *T, err error) (*httpx.Response[T], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

// Routes mounts the Money Health Check endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Health check"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const rules = "No hidden score: headline.good of headline.shown measures are in the good band. Each measure carries its figure (ratios in " +
		"basis points, the Cushion in months with two decimals), its band (good, watch, attention, not_enough_data with a reason naming the " +
		"missing input, or hidden), the thresholds in use, its formula, its inputs with links and the period it covers. Higher-is-better " +
		"figures are rounded down and lower-is-better ones up, so the band of the figure shown is the band of the exact value. Only your " +
		"base currency is counted; other currencies are listed in not_included and never converted. The bands are common rules of thumb, " +
		"not advice."

	httpx.Protected(api, describe(httpx.Op("health-check-get", http.MethodGet, "/health-check",
		"Your money health check: every measure with its figure, band, thresholds, formula and inputs", tag),
		rules+" Opening it means a snapshot is saved for you on the 1st of each month from next month on."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[HealthCheck], error) {
			return one[HealthCheck](ctx)(s.Get(ctx))
		})
	httpx.Protected(api, describe(httpx.Op("health-check-summary", http.MethodGet, "/health-check/summary",
		"The health check headline for the dashboard widget", tag), "x of y measures in the good band, and which are in the attention band."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[HealthCheckSummary], error) {
			return one[HealthCheckSummary](ctx)(s.Summary(ctx))
		})
	httpx.Protected(api, describe(httpx.Op("health-check-measure-history", http.MethodGet, "/health-check/measures/{key}/history",
		"One measure today and in every saved snapshot", tag), "Oldest first; at most the newest 200 snapshots. An unknown key answers 404."),
		func(ctx context.Context, in *struct {
			Key string `path:"key" enum:"cushion,savings_rate,debt_load,card_utilization,budgets_kept,bills_on_time,cover_on_record,records_up_to_date"`
		}) (*httpx.Response[HealthMeasureHistory], error) {
			return one[HealthMeasureHistory](ctx)(s.History(ctx, in.Key))
		})

	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("health-check-snapshots-create", http.MethodPost, "/health-check/snapshots",
		"Save a snapshot of your health check now (idempotent; at most once a day)", tag),
		"Stores the figures, bands and thresholds of every measure, never the records behind them. Snapshots never change. 409 CONFLICT "+
			"health_snapshot_saved_today when you already saved one today (params.next_on)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
		}) (*httpx.ReplayOutput[HealthSnapshot], error) {
			x, replayed, err := s.CreateSnapshot(ctx, in.Key)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("health-check-snapshots-list", http.MethodGet, "/health-check/snapshots", "Your saved snapshots", tag),
		"Newest first (monthly ones saved for you on the 1st and the ones you saved); at most 200."),
		func(ctx context.Context, in *struct {
			Limit int `query:"limit" minimum:"1" maximum:"200" default:"60"`
		}) (*httpx.Response[[]HealthSnapshotListItem], error) {
			l, err := s.ListSnapshots(ctx, in.Limit)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("health-check-snapshots-get", http.MethodGet, "/health-check/snapshots/{id}", "One saved snapshot", tag),
		"A snapshot that is not yours answers 404."),
		func(ctx context.Context, in *struct {
			ID uuid.UUID `path:"id"`
		}) (*httpx.Response[HealthSnapshot], error) {
			return one[HealthSnapshot](ctx)(s.GetSnapshot(ctx, in.ID))
		})

	httpx.Protected(api, httpx.Op("health-check-settings-get", http.MethodGet, "/health-check/settings",
		"Health check settings with your active accounts and spending categories", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[HealthCheckSettings], error) {
			return one[HealthCheckSettings](ctx)(s.GetSettings(ctx))
		})
	httpx.Protected(api, write(describe(httpx.Op("health-check-settings-update", http.MethodPut, "/health-check/settings",
		"Save the health check settings (versioned)", tag),
		"Thresholds (a measure left out returns to the rule of thumb), liquid accounts (liquid_source default: your active cash, bank, savings "+
			"and wallet accounts), essential categories, hidden measures and the monthly notice (off by default). Lists replace the stored "+
			"ones. Changing a threshold changes only the band. 422 threshold_out_of_range, threshold_order, cover_required_invalid; "+
			"liability_not_liquid for a card or loan; 409 VERSION_CONFLICT on a stale version.")),
		func(ctx context.Context, in *struct{ Body HealthCheckSettingsInput }) (*httpx.Response[HealthCheckSettings], error) {
			return one[HealthCheckSettings](ctx)(s.SaveSettings(ctx, in.Body))
		})
}
