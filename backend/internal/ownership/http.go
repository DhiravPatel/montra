package ownership

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/files"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// IDPath binds {id}.
type IDPath struct {
	ID uuid.UUID `path:"id"`
}

// VersionQuery binds ?version= for deletes.
type VersionQuery struct {
	Version int32 `query:"version" required:"true" minimum:"1" doc:"The item's current version"`
}

// OwnedCoverageWrite adds or replaces a coverage.
type OwnedCoverageWrite struct {
	Version int32 `json:"version" doc:"The item's version"`
	OwnedCoverageInput
}

// OwnedDocumentWrite attaches a document.
type OwnedDocumentWrite struct {
	Version int32 `json:"version" doc:"The item's version"`
	OwnedDocumentInput
}

// OwnedScheduleWrite adds or replaces a schedule.
type OwnedScheduleWrite struct {
	Version int32 `json:"version" doc:"The item's version"`
	OwnedScheduleInput
}

func describe(op huma.Operation, description string) huma.Operation {
	op.Description = description
	return op
}

const own404 = " Your own items only: anyone else's answer 404. A stale version answers 409 VERSION_CONFLICT; an item whose life has ended answers 422 " +
	"DOMAIN_RULE_VIOLATION item_ended."

// Routes mounts the Things I Own endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Things I Own"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	export := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Export.Name) }
	ok := func(ctx context.Context, d *OwnedItemDetail, err error) (*httpx.Response[OwnedItemDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *d), nil
	}
	replay := func(ctx context.Context, d *OwnedItemDetail, replayed bool, err error) (*httpx.ReplayOutput[OwnedItemDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.Replay(ctx, *d, replayed), nil
	}

	httpx.Protected(api, describe(httpx.Op("owned-items-list", http.MethodGet, "/owned-items", "List your items", tag),
		"Newest first, a page at a time (meta.next_cursor). Filters: active (default), returnable (within the return window now), warranty_ending "+
			"(a warranty, extended warranty or insurance ends in the next 60 days), service_due (due now, or by date in the next 30 days), ended, all; "+
			"plus room, category (with subcategories), status and a name/model/serial search. Badges are computed today in your time zone."),
		func(ctx context.Context, in *ListFilter) (*httpx.Response[[]OwnedItem], error) {
			l, next, err := s.List(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.Page(ctx, l, next), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("owned-items-create", http.MethodPost, "/owned-items", "Track an item", tag),
		"By hand, from one of your expenses (transaction_id), from a receipt (receipt_id: its pages become the invoice) or from a bought Think "+
			"Twice item (wishlist_item_id). The source fills in name, price, date, seller, category and invoice; fields you send win. Several items "+
			"can share one transaction, each with its own price share; the shares cannot add up to more than the transaction (422 "+
			"price_share_exceeded). Card, account and policy numbers are refused (422 contains_secret); policy references keep the last 4 "+
			"characters only (422 masked_only). Photos must be owned_item_photo uploads (location data refused). At most 1,000 items (422 "+
			"record_limit_reached). Reminders follow from the dates."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body OwnedItemInput
		}) (*httpx.ReplayOutput[OwnedItemDetail], error) {
			d, replayed, err := s.Create(ctx, in.Key, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, describe(httpx.Op("owned-items-prefill", http.MethodGet, "/owned-items/prefill", "What a purchase fills in", tag),
		"Send one source: transaction_id (your expense: price = what is left after other items' shares), receipt_id (its pages are the invoice) "+
			"or wishlist_item_id (a bought Think Twice item not tracked yet). 422 when the source is not yours or not usable."),
		func(ctx context.Context, in *struct {
			TransactionID  uuid.UUID `query:"transaction_id"`
			ReceiptID      uuid.UUID `query:"receipt_id"`
			WishlistItemID uuid.UUID `query:"wishlist_item_id"`
		}) (*httpx.Response[OwnedItemPrefill], error) {
			opt := func(u uuid.UUID) *uuid.UUID {
				if u == uuid.Nil {
					return nil
				}
				return &u
			}
			p, err := s.Prefill(ctx, opt(in.TransactionID), opt(in.ReceiptID), opt(in.WishlistItemID))
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *p), nil
		})
	httpx.Protected(api, httpx.Op("owned-items-rooms", http.MethodGet, "/owned-items/rooms", "Rooms you used", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[[]string], error) {
			l, err := s.Rooms(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
	httpx.Protected(api, describe(httpx.Op("owned-items-summary", http.MethodGet, "/owned-items/summary", "Things I Own dashboard widget", tag),
		"Counts, coverage ending in the next 60 days and services due (dashboard widget ownership)."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[OwnershipSummary], error) {
			x, err := s.Summary(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("owned-items-inventory", http.MethodGet, "/owned-items/inventory", "Home inventory", tag),
		"Items still yours (owned, lent, in repair) grouped by room or category, with totals per currency. Values: the current value you "+
			"entered, else straight-line depreciation when on (estimated: true), else the purchase price; valuation=purchase uses purchase prices."),
		func(ctx context.Context, in *struct {
			GroupBy   string `query:"group_by" enum:"room,category," doc:"Default room"`
			Valuation string `query:"valuation" enum:"value,purchase," doc:"Default value"`
		}) (*httpx.Response[Inventory], error) {
			x, err := s.Inventory(ctx, in.GroupBy, in.Valuation)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Created(export(describe(httpx.Op("owned-items-inventory-export", http.MethodPost, "/owned-items/inventory/exports",
		"Export the home inventory (PDF or CSV)", tag),
		"With serial numbers (and photos as pages in a PDF when asked). The file is private and expires like other exports; download it with "+
			"the access operation (no public link)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			Body InventoryExportInput
		}) (*httpx.ReplayOutput[InventoryExport], error) {
			x, replayed, err := s.ExportInventory(ctx, in.Key, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *x, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("owned-items-inventory-export-access", http.MethodPost, "/owned-items/inventory/exports/{file_id}/access",
		"Download link for an inventory export", tag),
		"A short-lived signed link for you only (410 once expired; 404 for anyone else)."),
		func(ctx context.Context, in *struct {
			FileID uuid.UUID `path:"file_id"`
		}) (*httpx.Response[files.Access], error) {
			a, err := s.InventoryExportAccess(ctx, in.FileID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *a), nil
		})
	httpx.Protected(api, httpx.Op("owned-items-settings", http.MethodGet, "/owned-items/settings", "Things I Own settings", tag),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[OwnershipSettings], error) {
			x, err := s.Settings(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-settings-update", http.MethodPut, "/owned-items/settings",
		"Change the \"Track warranty?\" prompt", tag), "Threshold (default 5,000 in your base currency), on or off, and the categories it applies to.")),
		func(ctx context.Context, in *struct{ Body OwnershipSettingsInput }) (*httpx.Response[OwnershipSettings], error) {
			x, err := s.UpdateSettings(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("owned-items-track-prompt", http.MethodGet, "/owned-items/track-prompt",
		"Should this transaction show \"Track warranty?\"", tag),
		"show with the reason (Why am I seeing this): an expense at or above your threshold, in the same currency, in your chosen categories "+
			"(default: Electronics, Appliances, Furniture or Vehicles), not dismissed and not tracked yet. 404 for a transaction that is not yours."),
		func(ctx context.Context, in *struct {
			TransactionID uuid.UUID `query:"transaction_id" required:"true"`
		}) (*httpx.Response[TrackPrompt], error) {
			x, err := s.Prompt(ctx, in.TransactionID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-track-prompt-dismiss", http.MethodPost, "/owned-items/track-prompt/dismissals",
		"Dismiss \"Track warranty?\" for good", tag), "For this transaction; turn the prompt off everywhere in the settings.")),
		func(ctx context.Context, in *struct {
			Body struct {
				TransactionID uuid.UUID `json:"transaction_id"`
			}
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.DismissPrompt(ctx, in.Body.TransactionID); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})

	httpx.Protected(api, describe(httpx.Op("owned-items-get", http.MethodGet, "/owned-items/{id}", "Get an item with its life", tag),
		"Badges, coverages, documents, schedules, services, usage, claims, claim packs, the end of its life, cost of ownership (per currency, "+
			"itemized), cost per use (estimated uses flagged), the Check it now checklist, the Think Twice regret check and the Lend & Borrow loan. "+
			"Your own items only (404 otherwise)."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.Get(ctx, in.ID)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-update", http.MethodPatch, "/owned-items/{id}", "Edit an item", tag),
		"Only the fields sent change; clear lists optional fields to remove. parent_item_id links the item as an accessory of another of "+
			"your items (one level: neither an accessory nor an item with accessories can take part, so no cycle can form); clear "+
			"parent_item_id unlinks it."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body OwnedItemPatch
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.Update(ctx, in.ID, in.Body)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-repair", http.MethodPost, "/owned-items/{id}/repair", "Mark it in repair", tag),
		"From owned. A lent item answers 422 item_on_loan."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body OwnedVersionInput
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.SendToRepair(ctx, in.ID, in.Body.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-back", http.MethodPost, "/owned-items/{id}/back", "Back from repair", tag),
		"From in_repair."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body OwnedVersionInput
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.BackFromRepair(ctx, in.ID, in.Body.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-end", http.MethodPost, "/owned-items/{id}/end",
		"End the item's life (sold, given away, discarded, lost, stolen)", tag),
		"Sold: sale price (the cost of ownership becomes net), buyer label, and optionally an income transaction you link or create (category "+
			"\"Sale of personal items\"). Lost, stolen or discarded: notes and an insurance claim link. Reminders stop; history is kept. A lent "+
			"item ends through Lend & Borrow (422 item_on_loan). Idempotent per key."+own404)),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body OwnedEndInput
		}) (*httpx.ReplayOutput[OwnedItemDetail], error) {
			d, replayed, err := s.End(ctx, in.Key, in.ID, in.Body)
			return replay(ctx, d, replayed, err)
		})

	// Coverage.
	httpx.Protected(api, write(describe(httpx.Op("owned-items-coverage-add", http.MethodPost, "/owned-items/{id}/coverages",
		"Add an extended warranty or insurance", tag), "Policy references keep the last 4 characters only (422 masked_only)."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body OwnedCoverageWrite
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.AddCoverage(ctx, in.ID, in.Body.Version, in.Body.OwnedCoverageInput)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-coverage-update", http.MethodPut, "/owned-items/{id}/coverages/{coverage_id}",
		"Replace a coverage's terms", tag), own404[1:])),
		func(ctx context.Context, in *struct {
			IDPath
			CoverageID uuid.UUID `path:"coverage_id"`
			Body       OwnedCoverageWrite
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.UpdateCoverage(ctx, in.ID, in.CoverageID, in.Body.Version, in.Body.OwnedCoverageInput)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-coverage-remove", http.MethodDelete, "/owned-items/{id}/coverages/{coverage_id}",
		"Remove a coverage", tag), "Kept for history; it no longer counts or reminds."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			CoverageID uuid.UUID `path:"coverage_id"`
			VersionQuery
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.RemoveCoverage(ctx, in.ID, in.CoverageID, in.Version)
			return ok(ctx, d, err)
		})

	// Documents.
	httpx.Protected(api, write(describe(httpx.Op("owned-items-document-add", http.MethodPost, "/owned-items/{id}/documents",
		"Attach a photo or document", tag),
		"Upload first (POST /files/upload-intents) with purpose owned_item_photo (photos; location data refused) or owned_item_document "+
			"(invoice, warranty card, job card: images or PDF); receipt pages can be attached too. Files count toward your storage allowance."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body OwnedDocumentWrite
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.AddDocument(ctx, in.ID, in.Body.Version, in.Body.OwnedDocumentInput)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-document-remove", http.MethodDelete, "/owned-items/{id}/documents/{file_id}",
		"Detach a photo or document", tag), "The file stays in your files until you delete it."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			FileID uuid.UUID `path:"file_id"`
			VersionQuery
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.RemoveDocument(ctx, in.ID, in.FileID, in.Version)
			return ok(ctx, d, err)
		})

	// Schedules and services.
	httpx.Protected(api, write(describe(httpx.Op("owned-items-schedule-add", http.MethodPost, "/owned-items/{id}/schedules", "Add a service schedule", tag),
		"Every N months, every N km or hours (needs the item's usage unit: 422 usage_unit_required), or both: whichever comes first."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body OwnedScheduleWrite
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.AddSchedule(ctx, in.ID, in.Body.Version, in.Body.OwnedScheduleInput)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-schedule-update", http.MethodPut, "/owned-items/{id}/schedules/{schedule_id}",
		"Change a service schedule", tag), own404[1:])),
		func(ctx context.Context, in *struct {
			IDPath
			ScheduleID uuid.UUID `path:"schedule_id"`
			Body       OwnedScheduleWrite
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.UpdateSchedule(ctx, in.ID, in.ScheduleID, in.Body.Version, in.Body.OwnedScheduleInput)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-schedule-remove", http.MethodDelete, "/owned-items/{id}/schedules/{schedule_id}",
		"Stop a service schedule", tag), own404[1:])),
		func(ctx context.Context, in *struct {
			IDPath
			ScheduleID uuid.UUID `path:"schedule_id"`
			VersionQuery
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.RemoveSchedule(ctx, in.ID, in.ScheduleID, in.Version)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-service-add", http.MethodPost, "/owned-items/{id}/services", "Log a service or repair", tag),
		"Cost typed, from a linked expense, or recorded as a new expense (create_expense). With schedule_id the next due date and reading move "+
			"forward. Idempotent per key."+own404)),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body OwnedServiceInput
		}) (*httpx.ReplayOutput[OwnedItemDetail], error) {
			d, replayed, err := s.AddService(ctx, in.Key, in.ID, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-service-void", http.MethodPost, "/owned-items/{id}/services/{service_id}/void",
		"Void a service entry", tag), "Kept for history; it counts nowhere. A linked expense is left as it is."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			ServiceID uuid.UUID `path:"service_id"`
			Body      OwnedVersionInput
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.VoidService(ctx, in.ID, in.ServiceID, in.Body.Version)
			return ok(ctx, d, err)
		})

	// Usage.
	httpx.Protected(api, write(describe(httpx.Op("owned-items-reading-add", http.MethodPost, "/owned-items/{id}/readings", "Log a reading", tag),
		"Odometer km or hours (the item's usage unit; 422 usage_unit_required). Idempotent per key. Your own items only (404 otherwise).")),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body OwnedReadingInput
		}) (*httpx.ReplayOutput[OwnedItemDetail], error) {
			d, replayed, err := s.AddReading(ctx, in.Key, in.ID, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-check-in", http.MethodPost, "/owned-items/{id}/check-ins", "Used it", tag),
		"A check-in for cost per use. Idempotent per key. Your own items only (404 otherwise).")),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body OwnedCheckInInput
		}) (*httpx.ReplayOutput[OwnedItemDetail], error) {
			d, replayed, err := s.CheckIn(ctx, in.Key, in.ID, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-usage-remove", http.MethodDelete, "/owned-items/{id}/usage/{usage_id}",
		"Remove a reading or check-in logged by mistake", tag), "Readings added by another feature stay."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			UsageID uuid.UUID `path:"usage_id"`
			VersionQuery
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.DeleteUsage(ctx, in.ID, in.UsageID, in.Version)
			return ok(ctx, d, err)
		})

	// Claims.
	httpx.Protected(api, write(describe(httpx.Op("owned-items-claim-open", http.MethodPost, "/owned-items/{id}/claims", "Log a claim", tag),
		"Opened date, reference label and the issue."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body OwnedClaimInput
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.OpenClaim(ctx, in.ID, in.Body)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-claim-update", http.MethodPatch, "/owned-items/{id}/claims/{claim_id}", "Update a claim", tag),
		"Status (open, approved, rejected, repaired), reference, issue and outcome; version is the claim's. Your own items only (404 otherwise).")),
		func(ctx context.Context, in *struct {
			IDPath
			ClaimID uuid.UUID `path:"claim_id"`
			Body    OwnedClaimPatch
		}) (*httpx.Response[OwnedItemDetail], error) {
			d, err := s.UpdateClaim(ctx, in.ID, in.ClaimID, in.Body)
			return ok(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("owned-items-claim-replace", http.MethodPost, "/owned-items/{id}/claims/{claim_id}/replacement",
		"The claim replaced the item", tag),
		"Creates the new item record with the warranty (and extended warranties) carried over and links it; the replaced item ends as discarded "+
			"(history kept). Answers the new item. Idempotent per key. Your own items only (404 otherwise).")),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			ClaimID uuid.UUID `path:"claim_id"`
			Body    OwnedReplacementInput
		}) (*httpx.ReplayOutput[OwnedItemDetail], error) {
			d, replayed, err := s.Replace(ctx, in.Key, in.ID, in.ClaimID, in.Body)
			return replay(ctx, d, replayed, err)
		})
	httpx.Protected(api, httpx.Created(export(describe(httpx.Op("owned-items-claim-pack-create", http.MethodPost, "/owned-items/{id}/claim-packs",
		"Create a claim pack (PDF)", tag),
		"Only the parts you tick: invoice, warranty card, photos (pictures become pages; PDFs are attached inside), serial number, service "+
			"history and the issue description. The item's name, model, purchase date, seller and warranty dates head every pack. A ticked part "+
			"with nothing in it answers 422 claim_part_empty. Private: there is no public link; download with the access operation. Idempotent per "+
			"key. Your own items only (404 otherwise)."))),
		func(ctx context.Context, in *struct {
			httpx.IdemHeader
			IDPath
			Body OwnedClaimPackInput
		}) (*httpx.ReplayOutput[OwnedClaimPack], error) {
			p, replayed, err := s.CreateClaimPack(ctx, in.Key, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *p, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("owned-items-claim-pack-access", http.MethodPost, "/owned-items/{id}/claim-packs/{pack_id}/access",
		"Download link for a claim pack", tag),
		"A short-lived signed link for you only, to download or share through your device's share sheet (410 once expired; 404 for anyone else)."),
		func(ctx context.Context, in *struct {
			IDPath
			PackID uuid.UUID `path:"pack_id"`
		}) (*httpx.Response[files.Access], error) {
			a, err := s.ClaimPackAccess(ctx, in.ID, in.PackID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *a), nil
		})
}
