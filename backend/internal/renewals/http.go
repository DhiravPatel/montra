package renewals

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

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

func wrap(ctx context.Context) func(*RenewalDocument, error) (*httpx.Response[RenewalDocument], error) {
	return func(x *RenewalDocument, err error) (*httpx.Response[RenewalDocument], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *x), nil
	}
}

// Routes mounts the Renewals and Documents endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Renewals"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	const notFound = " Documents that are not yours answer 404."
	const versioned = " 409 VERSION_CONFLICT on a stale version."
	const labelsOnly = " Labels only: 422 masked_only for a document number in the label or holder (6 or more digits in a word, a " +
		"passport number) or a reference longer than 4 characters; contains_secret for card or account numbers, PINs or OTPs."

	httpx.Protected(api, describe(httpx.Op("renewals-list", http.MethodGet, "/renewals",
		"Your documents and their expiry dates, soonest first", tag),
		"state is computed on your own calendar: due_soon within remind_days_before of the expiry date, expired after it."),
		func(ctx context.Context, in *ListFilter) (*httpx.Response[[]RenewalDocument], error) {
			l, err := s.List(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("renewals-create", http.MethodPost, "/renewals",
		"Track a document's expiry date (idempotent)", tag),
		"Reminders come remind_days_before days ahead (default 30), 7 days ahead and on the expiry day. 300 documents per person, archived "+
			"ones included (422 record_limit_reached)."+labelsOnly))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body RenewalDocumentInput
		}) (*httpx.ReplayOutput[RenewalDocument], error) {
			x, replayed, err := s.Create(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("renewals-get", http.MethodGet, "/renewals/{id}", "One document", tag), "Your own document."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[RenewalDocument], error) {
			return wrap(ctx)(s.Get(ctx, in.ID))
		})
	httpx.Protected(api, write(describe(httpx.Op("renewals-update", http.MethodPatch, "/renewals/{id}", "Change a document (versioned)", tag),
		"Absent fields keep their value; \"\" clears an optional text or the issue date."+labelsOnly+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body RenewalDocumentPatch
		}) (*httpx.Response[RenewalDocument], error) {
			return wrap(ctx)(s.Update(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("renewals-renew", http.MethodPost, "/renewals/{id}/renew",
		"Record a renewal: the new expiry date (versioned)", tag),
		"The new date must be after the current one; the reminders start again for it. An archived document answers 422 "+
			"document_archived."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body RenewalRenewInput
		}) (*httpx.Response[RenewalDocument], error) {
			return wrap(ctx)(s.Renew(ctx, in.ID, in.Body))
		})
	httpx.Protected(api, write(describe(httpx.Op("renewals-archive", http.MethodPost, "/renewals/{id}/archive",
		"Archive a document you no longer hold (versioned)", tag), "No reminders and not on the calendar until restored."+versioned+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body RenewalVersionInput
		}) (*httpx.Response[RenewalDocument], error) {
			return wrap(ctx)(s.Archive(ctx, in.ID, in.Body.Version))
		})
	httpx.Protected(api, write(describe(httpx.Op("renewals-restore", http.MethodPost, "/renewals/{id}/restore",
		"Restore an archived document (versioned)", tag), versioned[1:]+notFound)),
		func(ctx context.Context, in *struct {
			IDPath
			Body RenewalVersionInput
		}) (*httpx.Response[RenewalDocument], error) {
			return wrap(ctx)(s.Restore(ctx, in.ID, in.Body.Version))
		})
	httpx.Protected(api, write(describe(httpx.Op("renewals-delete", http.MethodDelete, "/renewals/{id}",
		"Delete a document and its reminder history (versioned)", tag), versioned[1:]+notFound)),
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
