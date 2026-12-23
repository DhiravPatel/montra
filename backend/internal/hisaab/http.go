package hisaab

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// IDPath binds {id}.
type IDPath struct {
	ID uuid.UUID `path:"id"`
}

// HisaabRatePath binds {id} and {rate_id}.
type HisaabRatePath struct {
	ID     uuid.UUID `path:"id"`
	RateID uuid.UUID `path:"rate_id"`
}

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

// Routes mounts the Household Help and Daily Hisaab endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Hisaab"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const notFound = " Items that are not yours answer 404."
	const versioned = " 409 VERSION_CONFLICT on a stale version."
	const archived = " An archived item answers 422 item_archived."

	httpx.Protected(api, describe(httpx.Op("hisaab-list", http.MethodGet, "/hisaab", "Your helpers and daily supplies", tag),
		"Helpers first, then supplies, by name; each with today and this month's due, settled and balance (days ahead count as usual)."),
		func(ctx context.Context, in *HisaabListFilter) (*httpx.Response[[]HisaabItem], error) {
			l, err := s.List(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("hisaab-create", http.MethodPost, "/hisaab",
		"Add a helper or a daily supply (idempotent)", tag),
		"rate is the monthly salary, day rate or price per unit, in force from start_on. 50 items per person, archived ones included "+
			"(422 record_limit_reached). Text with card or account numbers, PINs or OTPs answers 422 contains_secret."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body HisaabItemInput
		}) (*httpx.ReplayOutput[HisaabItem], error) {
			x, replayed, err := s.Create(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("hisaab-get", http.MethodGet, "/hisaab/{id}", "One helper or supply", tag), "Your own item."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[HisaabItem], error) {
			return one[HisaabItem](ctx)(s.Get(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("hisaab-update", http.MethodPatch, "/hisaab/{id}", "Change a helper or supply (versioned)", tag),
		"Absent fields keep their value; \"\" clears end_on or notes. Kind, currency and pay basis never change. Months are computed "+
			"again with the new settings."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body HisaabItemPatch
		}) (*httpx.Response[HisaabItem], error) {
			return one[HisaabItem](ctx)(s.Update(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("hisaab-rate-set", http.MethodPost, "/hisaab/{id}/rates",
		"Set the rate from a date: a raise or a new price (versioned)", tag),
		"Each day uses the latest rate starting on or before it; the same date replaces that rate. 120 rates per item."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body HisaabRateInput
		}) (*httpx.Response[HisaabItem], error) {
			return one[HisaabItem](ctx)(s.SetRate(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("hisaab-rate-delete", http.MethodDelete, "/hisaab/{id}/rates/{rate_id}",
		"Remove a rate (versioned on the item)", tag), "The last rate stays (422 last_rate)."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			HisaabRatePath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[HisaabItem], error) {
			return one[HisaabItem](ctx)(s.DeleteRate(ctx, in.ID, in.RateID, in.Version))
		})
	httpx.Protected(api, describe(httpx.Op("hisaab-month", http.MethodGet, "/hisaab/{id}/months/{month}",
		"A month: every day, the sum line by line, the money and the balance", tag),
		"A working day with no mark is present; a delivery day is delivered at the usual quantity. A monthly salary is divided by the "+
			"month's working days; each line is rounded once and the total is the sum of the lines. Months from a year before the start "+
			"date to next month (422 month_out_of_range)."+notFound),
		func(ctx context.Context, in *HisaabMonthPath) (*httpx.Response[HisaabMonth], error) {
			return one[HisaabMonth](ctx)(s.Month(ctx, in.ID, in.Month))
		})
	httpx.Protected(api, write(describe(httpx.Op("hisaab-day-set", http.MethodPut, "/hisaab/{id}/days/{date}",
		"Mark a day, or put it back to usual; returns its month", tag),
		"Within the item's dates (422 outside_dates) and up to 62 days ahead (422 too_far_ahead). A mark that does not fit the day "+
			"answers 422 status_not_allowed. Setting the same mark again changes nothing."+archived+notFound)),
		func(ctx context.Context, in *struct {
			HisaabDayPath
			Body HisaabDayInput
		}) (*httpx.Response[HisaabMonth], error) {
			return one[HisaabMonth](ctx)(s.SetDay(ctx, in.HisaabDayPath, in.Body))
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("hisaab-entry-add", http.MethodPost, "/hisaab/{id}/entries",
		"Add an advance, bonus, deduction or payment (idempotent)", tag),
		"A payment or an advance can link your posted expense (409 transaction_already_linked; 422 transaction_mismatch) or record "+
			"the expense now. A payment may recover part of the outstanding advance (422 advance_exceeds_outstanding). 5000 entries "+
			"per item."+archived+notFound))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body HisaabEntryInput
		}) (*httpx.ReplayOutput[HisaabEntry], error) {
			x, replayed, err := s.AddEntry(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("hisaab-entries", http.MethodGet, "/hisaab/{id}/entries", "An item's money entries, newest first", tag),
		"Pages with a cursor: pass meta.next_cursor as cursor while meta.has_more is true."+notFound),
		func(ctx context.Context, in *HisaabEntriesInput) (*httpx.Response[[]HisaabEntry], error) {
			l, next, err := s.Entries(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("hisaab-entry-delete", http.MethodDelete, "/hisaab/{id}/entries/{entry_id}",
		"Remove a money entry", tag), "An advance that payments recovered answers 422 advance_in_use. A linked transaction is not touched."+
		archived+notFound)),
		func(ctx context.Context, in *HisaabEntryPath) (*httpx.Response[httpx.Empty], error) {
			if err := s.DeleteEntry(ctx, *in); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, describe(httpx.Op("hisaab-candidates", http.MethodGet, "/hisaab/{id}/payment-candidates",
		"Transactions that could be a payment or an advance", tag),
		"Your posted expenses in the item's currency within 15 days of on that no entry links: exact amounts first (at most 20)."+notFound),
		func(ctx context.Context, in *HisaabCandidatesInput) (*httpx.Response[[]HisaabCandidate], error) {
			l, err := s.Candidates(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("hisaab-archive", http.MethodPost, "/hisaab/{id}/archive",
		"Archive a helper or supply no longer in use (versioned)", tag), "Its months stay readable; days and money cannot change until "+
		"restored."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body HisaabVersionInput
		}) (*httpx.Response[HisaabItem], error) {
			return one[HisaabItem](ctx)(s.Archive(ctx, in.ID, in.Body.Version))
		})
	httpx.Protected(api, write(describe(httpx.Op("hisaab-restore", http.MethodPost, "/hisaab/{id}/restore",
		"Restore an archived helper or supply (versioned)", tag), versioned[1:]+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body HisaabVersionInput
		}) (*httpx.Response[HisaabItem], error) {
			return one[HisaabItem](ctx)(s.Restore(ctx, in.ID, in.Body.Version))
		})
	httpx.Protected(api, write(describe(httpx.Op("hisaab-delete", http.MethodDelete, "/hisaab/{id}",
		"Delete a helper or supply with its days, rates and money (versioned)", tag),
		"Linked transactions are not touched."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.Delete(ctx, in.ID, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
}
