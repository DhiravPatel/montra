package giftregister

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// IDPath binds {id}.
type IDPath struct {
	ID uuid.UUID `path:"id"`
}

// RegisterQuery picks a register (default: your own).
type RegisterQuery struct {
	RegisterID string `query:"register_id" format:"uuid" doc:"A register you own or co-edit (default: your own)"`
}

func (q RegisterQuery) id() (*uuid.UUID, error) {
	if q.RegisterID == "" {
		return nil, nil
	}
	id, err := uuid.Parse(q.RegisterID)
	if err != nil {
		return nil, apperr.FieldError("query.register_id", "Invalid register.")
	}
	return &id, nil
}

// VersionInput carries the current version of a record.
type VersionInput struct {
	Version int32 `json:"version"`
}

// FileOutput is a CSV or PDF download.
type FileOutput struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

func describe(op huma.Operation, d string) huma.Operation {
	op.Description = d
	return op
}

const notFound = " Anything outside a register you own or co-edit answers 404."
const stale = " A stale version answers 409 VERSION_CONFLICT."

// Routes mounts the Gift Register endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Gift Register"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	social := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Social.Name) }

	// Registers and settings.
	httpx.Protected(api, describe(httpx.Op("gift-register-registers", http.MethodGet, "/gift-register/registers",
		"Registers you can open", tag), "Your own register (created on first use) and the one you co-edit, if any."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]GiftRegisterSummary], error) {
			l, err := s.Registers(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("gift-register-get", http.MethodGet, "/gift-register", "Register settings", tag),
		"The suggestion rule, shagun rounding, relation amounts, default currency, co-editor and counts against the fair-use caps (5,000 gifts, "+
			"2,000 family cards)."+notFound),
		func(ctx context.Context, in *RegisterQuery) (*httpx.Response[GiftRegister], error) {
			id, err := in.id()
			if err != nil {
				return nil, err
			}
			x, err := s.Get(ctx, id)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-register-update", http.MethodPatch, "/gift-register", "Change register settings", tag),
		"Owner or co-editor. relation_amounts replaces the whole table."+notFound+stale)),
		func(ctx context.Context, in *struct{ Body GiftRegisterPatch }) (*httpx.Response[GiftRegister], error) {
			x, err := s.Update(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, social(describe(httpx.Op("gift-register-co-editor-set", http.MethodPut, "/gift-register/co-editor",
		"Invite one friend as co-editor", tag),
		"Owner only, on your own register. Creates a pending invitation (register.invitation): the friend sees nothing of the register "+
			"until they accept, and gets a notification without names. Must be a friend (422 co_editor_must_be_friend); one co-editor at "+
			"most (409 co_editor_exists) and one pending invitation (409 co_editor_invitation_pending: cancel it first). Inviting the "+
			"person already invited, or already the co-editor, answers the register unchanged, so a retry is safe."+stale)),
		func(ctx context.Context, in *struct{ Body GiftCoEditorInput }) (*httpx.Response[GiftRegister], error) {
			x, err := s.InviteCoEditor(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-register-invitation-cancel", http.MethodDelete, "/gift-register/co-editor/invitation",
		"Cancel the pending co-editor invitation", tag),
		"Owner only. 404 when nothing is pending (it may have been answered meanwhile)."+stale)),
		func(ctx context.Context, in *struct {
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[GiftRegister], error) {
			x, err := s.CancelInvitation(ctx, in.Version)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-register-co-editor-remove", http.MethodDelete, "/gift-register/co-editor",
		"Remove the co-editor", tag),
		"Owner only. Their access ends at once (in this request); their past entries stay, shown as added by a former editor."+stale)),
		func(ctx context.Context, in *struct {
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[GiftRegister], error) {
			x, err := s.RemoveCoEditor(ctx, in.Version)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-register-leave", http.MethodPost, "/gift-register/registers/{id}/leave",
		"Stop co-editing someone's register", tag),
		"The co-editor leaves; their access ends at once (in this request) and their own season alerts go. The owner gets 422 "+
			"owner_cannot_leave."+notFound)),
		func(ctx context.Context, in *IDPath) (*httpx.Response[httpx.Empty], error) {
			if err := s.Leave(ctx, in.ID); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, describe(httpx.Op("gift-register-invitations-mine", http.MethodGet, "/gift-register/invitations",
		"Co-editor invitations addressed to you", tag),
		"Pending invitations to co-edit someone's gift register (the inbox), newest first. Invitations between people who blocked each "+
			"other are left out."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]GiftInvitation], error) {
			l, err := s.Invitations(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, social(describe(httpx.Op("gift-register-invitation-accept", http.MethodPost, "/gift-register/invitations/{id}/accept",
		"Accept a co-editor invitation", tag),
		"You become the register's co-editor and see and edit all of it; the owner is notified without names. 409 invitation_not_pending "+
			"when it was answered or withdrawn; 422 co_editor_must_be_friend when you are no longer friends. Invitations addressed to "+
			"someone else answer 404.")),
		func(ctx context.Context, in *IDPath) (*httpx.Response[GiftRegister], error) {
			x, err := s.AcceptInvitation(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-register-invitation-decline", http.MethodPost, "/gift-register/invitations/{id}/decline",
		"Decline a co-editor invitation", tag),
		"Nothing of the register was shared; the owner is notified without names. 409 invitation_not_pending when it was answered or "+
			"withdrawn. Invitations addressed to someone else answer 404.")),
		func(ctx context.Context, in *IDPath) (*httpx.Response[httpx.Empty], error) {
			if err := s.DeclineInvitation(ctx, in.ID); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})

	// Families.
	httpx.Protected(api, describe(httpx.Op("gift-families-list", http.MethodGet, "/gift-register/families", "Family and person cards", tag),
		"Your private address book (never matched to Montra users), by name. q matches the name, city or a member's name. A page at a "+
			"time (meta.next_cursor)."+notFound),
		func(ctx context.Context, in *struct {
			RegisterQuery
			Q      string `query:"q" maxLength:"100"`
			Status string `query:"status" enum:"active,archived,all," doc:"Default active"`
			Cursor string `query:"cursor" maxLength:"512"`
			Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
		}) (*httpx.Response[[]GiftFamily], error) {
			id, err := in.id()
			if err != nil {
				return nil, err
			}
			l, next, err := s.ListFamilies(ctx, id, in.Q, in.Status, in.Cursor, in.Limit)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("gift-families-create", http.MethodPost, "/gift-register/families",
		"Add a family or person card (idempotent)", tag),
		"Private: never matched to Montra users and never contacted. 422 record_limit_reached at 2,000 cards."+notFound))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body GiftFamilyInput
		}) (*httpx.ReplayOutput[GiftFamilyDetail], error) {
			d, replayed, err := s.CreateFamily(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("gift-families-get", http.MethodGet, "/gift-register/families/{id}",
		"A family card with its reciprocity history", tag),
		"Every gift both ways, totals per currency and the events they host. A record, not money owed."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[GiftFamilyDetail], error) {
			d, err := s.GetFamily(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-families-update", http.MethodPatch, "/gift-register/families/{id}", "Edit a card", tag),
		"Only the fields sent change; clear lists fields to remove."+notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Body GiftFamilyPatch
		}) (*httpx.Response[GiftFamilyDetail], error) {
			d, err := s.UpdateFamily(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-families-delete", http.MethodDelete, "/gift-register/families/{id}",
		"Delete a card without gifts", tag),
		"Only a card with no gifts can be deleted (409 family_has_gifts: archive it instead)."+notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.DeleteFamily(ctx, in.ID, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	for _, a := range []struct {
		id, path, summary string
		archived          bool
	}{{"gift-families-archive", "/gift-register/families/{id}/archive", "Archive a card (history kept)", true},
		{"gift-families-unarchive", "/gift-register/families/{id}/unarchive", "Restore an archived card", false}} {
		archived := a.archived
		httpx.Protected(api, write(describe(httpx.Op(a.id, http.MethodPost, a.path, a.summary, tag), "Archived cards keep their history."+notFound+stale)),
			func(ctx context.Context, in *struct {
				IDPath
				Body VersionInput
			}) (*httpx.Response[GiftFamilyDetail], error) {
				d, err := s.SetFamilyArchived(ctx, in.ID, in.Body.Version, archived)
				if err != nil {
					return nil, err
				}
				return httpx.OK(ctx, *d), nil
			})
	}

	// Events.
	httpx.Protected(api, describe(httpx.Op("gift-events-list", http.MethodGet, "/gift-register/events", "Events", tag),
		"upcoming (default: today onwards, soonest first), past or all (newest first). A page at a time (meta.next_cursor)."+notFound),
		func(ctx context.Context, in *struct {
			RegisterQuery
			Tab    string `query:"tab" enum:"upcoming,past,all," doc:"Default upcoming"`
			Side   string `query:"side" enum:"ours,theirs,"`
			Cursor string `query:"cursor" maxLength:"512"`
			Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
		}) (*httpx.Response[[]GiftEvent], error) {
			id, err := in.id()
			if err != nil {
				return nil, err
			}
			l, next, err := s.ListEvents(ctx, id, in.Tab, in.Side, in.Cursor, in.Limit)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("gift-events-create", http.MethodPost, "/gift-register/events",
		"Add an event (idempotent)", tag),
		"ours: you are the host (count envelopes). theirs: another family's event, with an optional host family (picked, or typed to create "+
			"the card on the fly) and planned amount. Condolence events have suggestions off by default."+notFound))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body GiftEventInput
		}) (*httpx.ReplayOutput[GiftEventDetail], error) {
			d, replayed, err := s.CreateEvent(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("gift-events-get", http.MethodGet, "/gift-register/events/{id}", "An event page", tag),
		"Their events: the reciprocity card with the host family (a record, not money owed) and the suggested amount with every step of "+
			"its working. Our events: the envelope counts. Both: the gifts at the event and totals per currency."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[GiftEventDetail], error) {
			d, err := s.GetEvent(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-events-update", http.MethodPatch, "/gift-register/events/{id}", "Edit an event", tag),
		"Only the fields sent change; the side is fixed."+notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Body GiftEventPatch
		}) (*httpx.Response[GiftEventDetail], error) {
			d, err := s.UpdateEvent(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-events-delete", http.MethodDelete, "/gift-register/events/{id}", "Delete an event without gifts", tag),
		"409 event_has_gifts when gifts are recorded at it."+notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.DeleteEvent(ctx, in.ID, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-events-mark-given", http.MethodPost, "/gift-register/events/{id}/mark-given",
		"Mark given (pre-filled with the planned amount; idempotent)", tag),
		"Their events: records the gift given to the host family (or family_id). amount defaults to the planned amount. Optionally link "+
			"a transaction or record the payment (category \"Gifts given\")."+notFound+stale)),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body GiftMarkGivenInput
		}) (*httpx.ReplayOutput[GiftEventDetail], error) {
			d, replayed, err := s.MarkGiven(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})

	// Envelope counting.
	httpx.Protected(api, describe(httpx.Op("gift-envelopes-get", http.MethodGet, "/gift-register/events/{id}/envelopes", "Envelope counting mode", tag),
		"Our events: every entry, running totals and count per currency, the next envelope number and the saved cash counts."+notFound),
		func(ctx context.Context, in *IDPath) (*httpx.Response[GiftEnvelopeSession], error) {
			d, err := s.EnvelopeSession(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("gift-envelopes-add", http.MethodPost, "/gift-register/events/{id}/envelopes",
		"Enter one envelope (idempotent)", tag),
		"Fast entry: a family picked from autocomplete or a typed name (a new card is created on the fly), the amount and an optional "+
			"envelope number (409 envelope_number_taken). An item is entered with kind item, its estimated value and an optional photo. "+
			"Returns the running totals."+notFound))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body GiftEnvelopeInput
		}) (*httpx.ReplayOutput[GiftEnvelopeEntryResult], error) {
			d, replayed, err := s.AddEnvelope(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-envelopes-count", http.MethodPost, "/gift-register/events/{id}/envelopes/count",
		"Finish: compare the entries with the cash counted (idempotent)", tag),
		"Enter the counted total, or the denominations from the denomination counter (exact sum). Saves entries, counted and difference "+
			"(counted − entries) for the currency. A recount sends the saved count's version and replaces it until it is deposited "+
			"(409 count_deposited)."+notFound+stale)),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body GiftCountInput
		}) (*httpx.ReplayOutput[GiftEnvelopeSession], error) {
			d, replayed, err := s.FinishCount(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-envelopes-deposit", http.MethodPost, "/gift-register/events/{id}/envelopes/deposit",
		"Deposit the counted cash (idempotent)", tag),
		"Records income in the category \"Gifts received\" into one of your accounts or split across accounts; the splits add up to the "+
			"cash counted (422 deposit_total_mismatch, 422 count_first). Once per currency (409 count_deposited)."+notFound)),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body GiftDepositInput
		}) (*httpx.ReplayOutput[GiftEnvelopeSession], error) {
			d, replayed, err := s.Deposit(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})

	// Gifts.
	httpx.Protected(api, describe(httpx.Op("gifts-list", http.MethodGet, "/gift-register/gifts", "Gifts", tag),
		"Newest first, filtered by family, event, direction or status (voided gifts are kept in the history). A page at a time "+
			"(meta.next_cursor)."+notFound),
		func(ctx context.Context, in *struct {
			RegisterQuery
			FamilyID  string `query:"family_id" format:"uuid"`
			EventID   string `query:"event_id" format:"uuid"`
			Direction string `query:"direction" enum:"given,received,"`
			Status    string `query:"status" enum:"all,active,voided," doc:"Default all: voided gifts are listed too, marked voided"`
			Cursor    string `query:"cursor" maxLength:"512"`
			Limit     int    `query:"limit" minimum:"1" maximum:"200" default:"50"`
		}) (*httpx.Response[[]Gift], error) {
			id, err := in.id()
			if err != nil {
				return nil, err
			}
			q := GiftListQuery{RegisterID: id, Direction: in.Direction, Status: in.Status, Cursor: in.Cursor, Limit: in.Limit}
			if in.FamilyID != "" {
				f, err := uuid.Parse(in.FamilyID)
				if err != nil {
					return nil, apperr.FieldError("query.family_id", "Invalid family.")
				}
				q.FamilyID = &f
			}
			if in.EventID != "" {
				e, err := uuid.Parse(in.EventID)
				if err != nil {
					return nil, apperr.FieldError("query.event_id", "Invalid event.")
				}
				q.EventID = &e
			}
			l, next, err := s.ListGifts(ctx, q)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("gifts-create", http.MethodPost, "/gift-register/gifts", "Record a gift (idempotent)", tag),
		"Given or received, cash or an item (its value is labelled estimated), one currency per gift. Pick or type the family. Optionally "+
			"link one of your transactions or record a new one (category \"Gifts given\" or \"Gifts received\"). Photos are gift_photo "+
			"uploads (location metadata refused). 422 record_limit_reached at 5,000 gifts."+notFound))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body GiftInput
		}) (*httpx.ReplayOutput[Gift], error) {
			d, replayed, err := s.CreateGift(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("gifts-get", http.MethodGet, "/gift-register/gifts/{id}", "A gift", tag), notFound[1:]),
		func(ctx context.Context, in *IDPath) (*httpx.Response[Gift], error) {
			d, err := s.GetGift(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gifts-update", http.MethodPatch, "/gift-register/gifts/{id}", "Edit a gift", tag),
		"Only the fields sent change. A linked transaction is edited in your transactions, never here. A voided gift is restored first "+
			"(409 gift_voided)."+notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Body GiftPatch
		}) (*httpx.Response[Gift], error) {
			d, err := s.UpdateGift(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gifts-void", http.MethodPost, "/gift-register/gifts/{id}/void", "Void a gift entered by mistake", tag),
		"History is kept: the gift stays in every list, marked voided, with the optional reason, but counts nowhere (totals, reciprocity, "+
			"suggestions, seasons, envelope totals). A linked transaction stays in your transactions. Restorable. Audited. 409 gift_voided "+
			"when it is already voided."+notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Body GiftVoidInput
		}) (*httpx.Response[Gift], error) {
			d, err := s.VoidGift(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gifts-restore", http.MethodPost, "/gift-register/gifts/{id}/restore", "Restore a voided gift", tag),
		"It counts again. 409 gift_not_voided; 409 envelope_number_taken when its envelope number was entered again meanwhile; 409 "+
			"transaction_already_linked when its transaction now belongs to another gift. Audited."+notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Body VersionInput
		}) (*httpx.Response[Gift], error) {
			d, err := s.RestoreGift(ctx, in.ID, in.Body.Version)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gifts-delete", http.MethodDelete, "/gift-register/gifts/{id}", "Void a gift (kept in the history)", tag),
		"Same as POST /gift-register/gifts/{id}/void without a reason: nothing is deleted (history is kept). Prefer the void endpoint."+
			notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[Gift], error) {
			d, err := s.VoidGift(ctx, in.ID, GiftVoidInput{Version: in.Version})
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})

	// Seasons.
	httpx.Protected(api, describe(httpx.Op("gift-seasons-list", http.MethodGet, "/gift-register/seasons", "Gifting seasons", tag),
		"Each with its budget per currency, given and planned use, and your 80 % / 100 % alerts (budget alerts: they also appear in GET "+
			"/budget-alerts and are snoozed or dismissed there)."+notFound),
		func(ctx context.Context, in *RegisterQuery) (*httpx.Response[[]GiftSeason], error) {
			id, err := in.id()
			if err != nil {
				return nil, err
			}
			l, err := s.ListSeasons(ctx, id)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("gift-seasons-create", http.MethodPost, "/gift-register/seasons",
		"Add a season with a budget (idempotent)", tag),
		"A date range (at most two years) and one budget per currency. Planned amounts and gifts given dated in it count against it. At "+
			"80 % and 100 % a budget alert is raised for the owner and the co-editor (GET /budget-alerts, the dashboard alerts card) and "+
			"the owner is notified (no names or amounts)."+notFound))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body GiftSeasonInput
		}) (*httpx.ReplayOutput[GiftSeason], error) {
			d, replayed, err := s.CreateSeason(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("gift-seasons-get", http.MethodGet, "/gift-register/seasons/{id}", "A season", tag), notFound[1:]),
		func(ctx context.Context, in *IDPath) (*httpx.Response[GiftSeason], error) {
			d, err := s.GetSeason(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-seasons-update", http.MethodPatch, "/gift-register/seasons/{id}", "Edit a season", tag),
		"budgets replaces the budgets. Alerts no longer reached are cleared."+notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Body GiftSeasonPatch
		}) (*httpx.Response[GiftSeason], error) {
			d, err := s.UpdateSeason(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("gift-seasons-delete", http.MethodDelete, "/gift-register/seasons/{id}", "Delete a season", tag),
		"Gifts and events stay."+notFound+stale)),
		func(ctx context.Context, in *struct {
			IDPath
			Version int32 `query:"version" required:"true" minimum:"1"`
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.DeleteSeason(ctx, in.ID, in.Version); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})

	// Suggestion, upcoming and export.
	httpx.Protected(api, describe(httpx.Op("gift-register-suggestion", http.MethodGet, "/gift-register/suggestion",
		"Suggested amount for a family, with its working", tag),
		"The register's rule (or rule to try): what they last gave, + percent %, the relation table or the average of what they gave; then "+
			"optional shagun rounding. Only cash gifts they gave in the currency count; with none it falls back to the relation table, else "+
			"no suggestion (reason_code). Every step is listed."+notFound),
		func(ctx context.Context, in *SuggestionQuery) (*httpx.Response[GiftSuggestion], error) {
			d, err := s.Suggest(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, describe(httpx.Op("gift-register-upcoming", http.MethodGet, "/gift-register/upcoming",
		"Upcoming gift events (dashboard)", tag),
		"Events from today through days ahead in your register and the one you co-edit, with planned amounts per currency (the gift_events "+
			"dashboard widget)."),
		func(ctx context.Context, in *struct {
			Days  int `query:"days" minimum:"1" maximum:"366" default:"30"`
			Limit int `query:"limit" minimum:"1" maximum:"50" default:"5"`
		}) (*httpx.Response[GiftUpcoming], error) {
			d, err := s.Upcoming(ctx, in.Days, in.Limit)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	export := describe(httpx.Op("gift-register-export", http.MethodGet, "/gift-register/export", "Export the register or one event", tag),
		"CSV (UTF-8 with a byte order mark; cells that could start a formula are prefixed with ') or PDF: every gift with its family, "+
			"event, amount and currency (items marked estimated), totals per currency and, for our events, the envelope count. A PDF holds "+
			"up to 5,000 rows (422 pdf_too_large)."+notFound)
	export = httpx.Rate(export, ratelimit.Export.Name)
	export.Responses = map[string]*huma.Response{"200": {Description: "The export file", Content: map[string]*huma.MediaType{
		"text/csv":        {Schema: &huma.Schema{Type: huma.TypeString}},
		"application/pdf": {Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"}}}}}
	httpx.Protected(api, export,
		func(ctx context.Context, in *struct {
			RegisterQuery
			EventID string `query:"event_id" format:"uuid" doc:"Export one event"`
			Format  string `query:"format" enum:"csv,pdf" required:"true"`
		}) (*FileOutput, error) {
			id, err := in.id()
			if err != nil {
				return nil, err
			}
			var ev *uuid.UUID
			if in.EventID != "" {
				e, err := uuid.Parse(in.EventID)
				if err != nil {
					return nil, apperr.FieldError("query.event_id", "Invalid event.")
				}
				ev = &e
			}
			b, name, ctype, err := s.Export(ctx, id, ev, in.Format)
			if err != nil {
				return nil, err
			}
			return &FileOutput{ContentType: ctype, ContentDisposition: `attachment; filename="` + name + `"`, Body: b}, nil
		})
}
