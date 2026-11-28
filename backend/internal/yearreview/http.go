package yearreview

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// PeriodPath binds {period}.
type PeriodPath struct {
	Period string `path:"period" maxLength:"7" doc:"2026 (calendar year), FY2026 (April 2026 to March 2027) or 2026-10 (a month)"`
}

func describe(op huma.Operation, description string) huma.Operation {
	op.Description = description
	return op
}

// Routes mounts the Year in Review endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Year in Review"
	httpx.Protected(api, describe(httpx.Op("year-review-overview", http.MethodGet, "/year-in-review", "Recaps you can open and your settings", tag),
		"Calendar years (open from 1 December), financial years (April–March, open from 1 March) and the last 24 months (open on the 1st of "+
			"the next month) from your first recorded transaction, newest first; the recap to lead with; whether the dashboard card shows "+
			"(1 December–31 January, or all year when pinned); and your settings. Dates are in your time zone."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[YearReviewOverview], error) {
			x, err := s.Overview(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("year-review-recap", http.MethodGet, "/year-in-review/recaps/{period}", "A recap", tag),
		"Computed now from your own records; nothing is stored or estimated. Money in, money out, the savings rate, top categories and "+
			"merchants, the biggest and quietest month and unexplained cash are the /analytics endpoints' figures for the same dates and "+
			"currency (your reimbursement view); every other figure is the owning feature's own figure. Currencies are never added together. "+
			"sections lists the sections with data in story order: a section without data is hidden, never shown as zero. how_we_counted "+
			"explains each figure shown. A period that has not opened yet answers 422 recap_not_available (available_from); a malformed "+
			"period answers 422."),
		func(ctx context.Context, in *PeriodPath) (*httpx.Response[YearReviewRecap], error) {
			x, err := s.Recap(ctx, in.Period)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Rate(describe(httpx.Op("year-review-settings-update", http.MethodPut, "/year-in-review/settings",
		"Change your Year in Review settings", tag),
		"The yearly notification (on 1 January), the opt-in monthly notification (on the 1st) and whether the dashboard card stays all "+
			"year. Send the version you read (0 before the first save); a stale one answers 409 VERSION_CONFLICT."), ratelimit.Write.Name),
		func(ctx context.Context, in *struct {
			Body YearReviewSettingsInput
		}) (*httpx.Response[YearReviewSettings], error) {
			x, err := s.UpdateSettings(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
}
