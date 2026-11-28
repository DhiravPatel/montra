package moneymap

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// IDPath binds {id}.
type IDPath struct {
	ID uuid.UUID `path:"id"`
}

// SectionPath binds {section}.
type SectionPath struct {
	Section string `path:"section" enum:"accounts,insurance,investments,liabilities,owed_to_me,recurring,valuables,people,letter"`
}

// VersionQuery binds ?version= for deletes.
type VersionQuery struct {
	Version int32 `query:"version" required:"true" minimum:"1"`
}

// FileOutput streams a file (the watermarked PDF; no public link).
type FileOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	CacheControl       string `header:"Cache-Control"`
	Body               []byte
}

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

const (
	ownerOnly = " Your own Money Map only: anyone else gets 404."
	noSecrets = " Text that looks like a password, PIN, OTP, CVV, net-banking ID, full account, card or policy number, Aadhaar or PAN is refused " +
		"(422 contains_secret with the field); references keep the last 4 characters only (422 masked_only). Content is encrypted at rest."
	reauth = " Needs a recent re-authentication (401 REAUTH_REQUIRED: POST /auth/reauthenticate, with two-step verification when it is on)."
)

// Routes mounts the Money Map endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Money Map"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	home := func(ctx context.Context, h *MoneyMapHome, err error) (*httpx.Response[MoneyMapHome], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *h), nil
	}

	// ---------------------------------------------------------------- owner
	httpx.Protected(api, describe(httpx.Op("money-map-get", http.MethodGet, "/money-map", "Your Money Map home", tag),
		"Sections with completeness (filled / marked relevant), last review and the next review date, release rules, the money_map_release "+
			"consent, the release state, trusted contacts and pending requests. started is false until POST /money-map/start. Never includes content."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[MoneyMapHome], error) {
			h, err := s.Home(ctx)
			return home(ctx, h, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-start", http.MethodPost, "/money-map/start", "Start your Money Map", tag),
		"Creates your map (again: no change).")),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[MoneyMapHome], error) {
			h, err := s.Start(ctx)
			return home(ctx, h, err)
		})
	httpx.Protected(api, describe(httpx.Op("money-map-section-get", http.MethodGet, "/money-map/sections/{section}", "A section with its entries", tag),
		"Entries (pulled ones with their live record) and records included automatically (policies that have not ended in insurance; active holdings in investments; open IOUs; open loans in liabilities)."+ownerOnly),
		func(ctx context.Context, in *SectionPath) (*httpx.Response[MoneyMapSection], error) {
			x, err := s.Section(ctx, in.Section)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-section-update", http.MethodPatch, "/money-map/sections/{section}",
		"Mark a section relevant or not", tag), "Sections not relevant do not count in completeness and are left out of every copy.")),
		func(ctx context.Context, in *struct {
			SectionPath
			Body MoneyMapSectionUpdate
		}) (*httpx.Response[MoneyMapHome], error) {
			h, err := s.SetRelevant(ctx, in.Section, in.Body)
			return home(ctx, h, err)
		})
	httpx.Protected(api, httpx.Op("money-map-letter-get", http.MethodGet, "/money-map/letter", "Your letter to your trusted contacts", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[MoneyMapLetter], error) {
			x, err := s.Letter(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-letter-update", http.MethodPut, "/money-map/letter", "Write the letter", tag),
		"Empty removes it."+noSecrets)),
		func(ctx context.Context, in *struct{ Body MoneyMapLetterInput }) (*httpx.Response[MoneyMapHome], error) {
			h, err := s.SetLetter(ctx, in.Body)
			return home(ctx, h, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-review", http.MethodPost, "/money-map/review", "Mark the map reviewed", tag),
		"The next \"Review your Money Map.\" reminder comes six months later.")),
		func(ctx context.Context, in *struct{ Body MoneyMapVersionInput }) (*httpx.Response[MoneyMapHome], error) {
			h, err := s.Review(ctx, in.Body)
			return home(ctx, h, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-check-in", http.MethodPost, "/money-map/check-in", "I'm here", tag),
		"Answers a check-in and cancels a pending release (contacts who asked are told access was not released). Signing in does the same.")),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[MoneyMapHome], error) {
			h, err := s.CheckIn(ctx)
			return home(ctx, h, err)
		})
	httpx.Protected(api, describe(httpx.Op("money-map-sources", http.MethodGet, "/money-map/sources", "What a section can pull from Montra", tag),
		"accounts: your active accounts; liabilities: credit cards and loans; recurring: bills, subscriptions and recurring rules; valuables: "+
			"items in Things I Own. entry_id is set for records already in the section."),
		func(ctx context.Context, in *struct {
			Section string `query:"section" required:"true" enum:"accounts,liabilities,recurring,valuables"`
		}) (*httpx.Response[[]MoneyMapSourceOption], error) {
			l, err := s.SourcesFor(ctx, in.Section)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("money-map-entries-create", http.MethodPost, "/money-map/entries", "Add an entry", tag),
		"Typed fields, or a pulled record (source_type + source_id, yours only) that stays live until release. At most 500 entries (422 "+
			"record_limit_reached); a record already in the section answers 409 already_in_map."+noSecrets))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body MoneyMapEntryInput
		}) (*httpx.ReplayOutput[MoneyMapEntry], error) {
			e, replayed, err := s.CreateEntry(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *e, replayed), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-entries-update", http.MethodPatch, "/money-map/entries/{id}", "Edit an entry", tag),
		"Replaces its fields. A stale version answers 409 VERSION_CONFLICT."+noSecrets+ownerOnly)),
		func(ctx context.Context, in *struct {
			IDPath
			Body MoneyMapEntryPatch
		}) (*httpx.Response[MoneyMapEntry], error) {
			e, err := s.UpdateEntry(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *e), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-entries-delete", http.MethodDelete, "/money-map/entries/{id}", "Remove an entry", tag),
		"Its content is deleted for good."+ownerOnly)),
		func(ctx context.Context, in *struct {
			IDPath
			VersionQuery
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.DeleteEntry(ctx, in.ID, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, httpx.Reauth(write(describe(httpx.Op("money-map-release-settings-update", http.MethodPut, "/money-map/release-settings",
		"Set the release rules", tag),
		"Inactivity period, waiting period, who can ask and whether contacts are told when they can ask. The first save records the "+
			"money_map_release consent (send consent_version; 422 consent_version_outdated otherwise). two_required needs two contacts (422 "+
			"two_contacts_needed); if fewer than two remain later (removed, declined, account deleted or blocked), it switches to any_one and you "+
			"are told. Turning the rules off cancels a pending release."+reauth))),
		func(ctx context.Context, in *struct{ Body MoneyMapRulesInput }) (*httpx.Response[MoneyMapHome], error) {
			h, err := s.SaveRules(ctx, in.Body)
			return home(ctx, h, err)
		})
	httpx.Protected(api, httpx.Created(httpx.Reauth(write(describe(httpx.Op("money-map-contacts-create", http.MethodPost, "/money-map/contacts",
		"Name a trusted contact", tag),
		"A Montra friend (404 for anyone else), with the sections they may see. Up to 3 (422 contact_limit_reached). They are told \"{name} "+
			"has named you as a trusted contact.\" and see your name only, never content."+reauth)))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body MoneyMapContactInput
		}) (*httpx.ReplayOutput[MoneyMapContact], error) {
			c, replayed, err := s.AddContact(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *c, replayed), nil
		})
	httpx.Protected(api, httpx.Reauth(write(describe(httpx.Op("money-map-contacts-update", http.MethodPatch, "/money-map/contacts/{id}",
		"Change what a contact can see", tag), "A copy they already have is not changed; share again to refresh it."+reauth+ownerOnly))),
		func(ctx context.Context, in *struct {
			IDPath
			Body MoneyMapContactPatch
		}) (*httpx.Response[MoneyMapContact], error) {
			c, err := s.UpdateContact(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *c), nil
		})
	httpx.Protected(api, httpx.Reauth(write(describe(httpx.Op("money-map-contacts-remove", http.MethodDelete, "/money-map/contacts/{id}",
		"Remove a trusted contact", tag),
		"Any copy they had is revoked at once and they are told \"You're no longer a trusted contact for {name}.\" When two contacts must both "+
			"ask and fewer than two remain, who can ask switches to any one contact and you are told \"Who can ask for your Money Map changed.\""+
			reauth+ownerOnly))),
		func(ctx context.Context, in *struct {
			IDPath
			VersionQuery
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.RemoveContact(ctx, in.ID, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, describe(httpx.Op("money-map-contacts-preview", http.MethodGet, "/money-map/contacts/{id}/preview",
		"Preview what a contact would see", tag), "Exactly the copy they would get now: their sections, relevant ones only. Text that looks like "+
		"a full number, a password or an ID (usually the name of a record pulled from Montra) is masked here and in every copy, keeping a "+
		"number's last 4 characters (\"SBI ••••8901\"); masked tells you so."+ownerOnly),
		func(ctx context.Context, in *IDPath) (*httpx.Response[MoneyMapDocument], error) {
			d, err := s.Preview(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, httpx.Reauth(write(describe(httpx.Op("money-map-contacts-share", http.MethodPost, "/money-map/contacts/{id}/share",
		"Share now with a contact", tag),
		"A read-only copy of their sections, without a release; revocable. They must have accepted (422 contact_not_accepted). Copies they "+
			"download cannot be recalled."+reauth+ownerOnly))),
		func(ctx context.Context, in *IDPath) (*httpx.Response[MoneyMapContact], error) {
			c, err := s.Share(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *c), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-contacts-share-revoke", http.MethodDelete, "/money-map/contacts/{id}/share",
		"Stop sharing with a contact", tag), "Access ends at once (422 nothing_shared when nothing is shared now)."+ownerOnly)),
		func(ctx context.Context, in *IDPath) (*httpx.Response[MoneyMapContact], error) {
			c, err := s.Unshare(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *c), nil
		})
	httpx.Protected(api, httpx.Reauth(write(describe(httpx.Op("money-map-requests-deny", http.MethodPost, "/money-map/requests/{id}/deny",
		"Deny a request for access", tag),
		"Cancels the release; everyone who asked is told \"Access to {name}'s Money Map was not released.\" The denied contact cannot ask "+
			"again for 30 days. 409 request_answered when it was already answered."+reauth+ownerOnly))),
		func(ctx context.Context, in *IDPath) (*httpx.Response[MoneyMapHome], error) {
			h, err := s.Deny(ctx, in.ID)
			return home(ctx, h, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-revoke", http.MethodPost, "/money-map/revoke", "Revoke a release", tag),
		"Removes every contact's access at once and tells them access was withdrawn; the map returns to active_owner. Downloads already made "+
			"cannot be recalled. 422 not_released.")),
		func(ctx context.Context, in *struct{ Body MoneyMapVersionInput }) (*httpx.Response[MoneyMapHome], error) {
			h, err := s.RevokeRelease(ctx, in.Body)
			return home(ctx, h, err)
		})
	httpx.Protected(api, describe(httpx.Op("money-map-access-log", http.MethodGet, "/money-map/access-log", "Access log", tag),
		"Every view and download by a contact, requests, decisions, shares, revokes and check-ins, newest first."),
		func(ctx context.Context, in *struct {
			Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"100"`
			Before string `query:"before" format:"date-time" doc:"Older than this time (paging)"`
		}) (*httpx.Response[[]MoneyMapAccessEntry], error) {
			var before *time.Time
			if in.Before != "" {
				t, err := time.Parse(time.RFC3339Nano, in.Before)
				if err == nil {
					before = &t
				}
			}
			l, err := s.AccessLog(ctx, in.Limit, before)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})

	// ---------------------------------------------------------------- contact
	trusted := func(ctx context.Context, p *MoneyMapTrustedPerson, err error) (*httpx.Response[MoneyMapTrustedPerson], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *p), nil
	}
	httpx.Protected(api, describe(httpx.Op("money-map-trusted-list", http.MethodGet, "/money-map/trusted", "People who trust you", tag),
		"Each person's name and state (nothing_visible, can_request, waiting, released). Before release nothing depends on what their map "+
			"holds."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]MoneyMapTrustedPerson], error) {
			l, err := s.Trusted(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-trusted-accept", http.MethodPost, "/money-map/trusted/{id}/accept",
		"Accept being a trusted contact", tag), "From invited only (409 already_answered). Yours only: anyone else gets 404.")),
		func(ctx context.Context, in *struct {
			IDPath
			Body MoneyMapTrustedResponse
		}) (*httpx.Response[MoneyMapTrustedPerson], error) {
			p, err := s.Respond(ctx, in.ID, true, in.Body.Version)
			return trusted(ctx, p, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-trusted-decline", http.MethodPost, "/money-map/trusted/{id}/decline",
		"Decline being a trusted contact", tag), "From invited only (409 already_answered). Yours only: anyone else gets 404. If the person "+
		"required two contacts to ask and fewer than two remain, their rule switches to any one contact (they are told).")),
		func(ctx context.Context, in *struct {
			IDPath
			Body MoneyMapTrustedResponse
		}) (*httpx.Response[MoneyMapTrustedPerson], error) {
			p, err := s.Respond(ctx, in.ID, false, in.Body.Version)
			return trusted(ctx, p, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("money-map-trusted-request", http.MethodPost, "/money-map/trusted/{id}/request",
		"Request access", tag),
		"Only while contacts may request; once per cycle (409 already_requested); not within 30 days of a denial (422 request_blocked); "+
			"otherwise 422 not_requestable. The person is told on every channel and can deny during the waiting period."+noSecrets)),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body MoneyMapAccessRequest
		}) (*httpx.ReplayOutput[MoneyMapTrustedPerson], error) {
			p, replayed, err := s.Request(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *p, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("money-map-snapshot-get", http.MethodGet, "/money-map/snapshots/{id}", "Open a Money Map copy", tag),
		"A read-only copy released or shared with you: \"Snapshot as of {date}\". Every view is in the person's access log. Text that looks "+
			"like a full number, a password or an ID is masked. 404 once revoked, purged or for anyone else."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[MoneyMapDocument], error) {
			d, err := s.Snapshot(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	pdfOp := httpx.Rate(describe(httpx.Op("money-map-snapshot-pdf", http.MethodGet, "/money-map/snapshots/{id}/pdf", "Download a copy as PDF", tag),
		"Watermarked with your name and the date on every page, streamed in this response (no public link). Every download is in the person's "+
			"access log."), ratelimit.Export.Name)
	pdfOp.Responses = map[string]*huma.Response{"200": {Description: "The PDF", Content: map[string]*huma.MediaType{
		"application/pdf": {Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"}}}}}
	httpx.Protected(api, pdfOp, func(ctx context.Context, in *IDPath) (*FileOutput, error) {
		b, name, err := s.SnapshotPDF(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return &FileOutput{ContentType: "application/pdf", ContentDisposition: `attachment; filename="` + name + `"`, CacheControl: "no-store",
			Body: b}, nil
	})
}
