package taxsaver

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/files"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// YearPath binds {year}: the start year of a financial year.
type YearPath struct {
	Year int `path:"year" minimum:"2000" maximum:"2100" doc:"The start year of the financial year (2025 = FY 2025-26, April 2025 to March 2026)"`
}

// IDPath binds {id}.
type IDPath struct {
	ID uuid.UUID `path:"id"`
}

func describe(op huma.Operation, description string) huma.Operation {
	op.Description = description
	return op
}

const notAdvice = " A tracker, not tax advice: no tax, regime or HRA exemption is computed."

const yearRules = " Years without a limits table answer 422 tax_year_not_supported; every response carries the year's limits information " +
	"(FY, Act, disclaimer, table_status: show a \"pending review\" badge unless reviewed)."

const own404 = " Your own entries only: anyone else's answer 404. A stale version answers 409 VERSION_CONFLICT; a removed entry answers 422 " +
	"entry_removed."

// Routes mounts the Tax Saver endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Tax Saver"
	write := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Write.Name) }
	export := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Export.Name) }
	overview := func(ctx context.Context, d *TaxYearOverview, err error) (*httpx.Response[TaxYearOverview], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *d), nil
	}
	entry := func(ctx context.Context, d *TaxEntryDetail, err error) (*httpx.Response[TaxEntryDetail], error) {
		if err != nil {
			return nil, err
		}
		return httpx.OK(ctx, *d), nil
	}
	document := func(ctx context.Context, d *TaxDocument, replayed bool, err error) (*httpx.ReplayOutput[TaxDocument], error) {
		if err != nil {
			return nil, err
		}
		return httpx.Replay(ctx, *d, replayed), nil
	}

	httpx.Protected(api, describe(httpx.Op("tax-saver-years-list", http.MethodGet, "/tax-saver/years", "Financial years with limits", tag),
		"Every financial year Montra has a limits table for (newest first) with its Act, review status and disclaimer, whether it is locked "+
			"and how many entries it has; current_start_year is the year today is in (your time zone)."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[TaxYears], error) {
			x, err := s.ListYears(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("tax-saver-year-get", http.MethodGet, "/tax-saver/years/{year}", "A financial year's overview", tag),
		"Each category's total (Σ your entries + confirmed pulled amounts + amounts counted inside it) against the year's limit: counted "+
			"(capped at the limit), excess (shown separately) and remaining room (never negative), each with its formula. Pulled sources from "+
			"Loans (home-loan principal and interest, education-loan interest: the paid figures per financial year) and Investments (PPF, ELSS "+
			"and NPS contributions) count once you confirm them; they stay live until you lock the year."+yearRules+notAdvice),
		func(ctx context.Context, in *YearPath) (*httpx.Response[TaxYearOverview], error) {
			d, err := s.Overview(ctx, in.Year)
			return overview(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("tax-saver-year-update", http.MethodPatch, "/tax-saver/years/{year}",
		"Set the year's senior-citizen choices", tag),
		"self_senior picks the senior limits for health insurance for yourself and family and for savings interest; parents_senior for your "+
			"parents' health insurance. Version 0 before the first save; a locked year answers 422 tax_year_locked."+yearRules)),
		func(ctx context.Context, in *struct {
			YearPath
			Body TaxYearInput
		}) (*httpx.Response[TaxYearOverview], error) {
			d, err := s.UpdateYear(ctx, in.Year, in.Body)
			return overview(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("tax-saver-year-lock", http.MethodPost, "/tax-saver/years/{year}/lock", "Lock a financial year", tag),
		"Takes a snapshot of the pulled amounts (and their decisions); the year then shows the snapshot and its entries cannot change "+
			"(422 tax_year_locked) until it is unlocked. Proofs can still be attached."+yearRules)),
		func(ctx context.Context, in *struct {
			YearPath
			Body TaxYearVersion
		}) (*httpx.Response[TaxYearOverview], error) {
			d, err := s.Lock(ctx, in.Year, in.Body.Version)
			return overview(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("tax-saver-year-unlock", http.MethodPost, "/tax-saver/years/{year}/unlock", "Unlock a financial year", tag),
		"Drops the snapshot: the pulled amounts are live again. confirm must be true (422 unlock_not_confirmed); a year that is not locked "+
			"answers 422 tax_year_not_locked."+yearRules)),
		func(ctx context.Context, in *struct {
			YearPath
			Body TaxUnlockInput
		}) (*httpx.Response[TaxYearOverview], error) {
			d, err := s.Unlock(ctx, in.Year, in.Body)
			return overview(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("tax-saver-source-decide", http.MethodPut, "/tax-saver/years/{year}/sources/{kind}/{id}",
		"Confirm or ignore a pulled source", tag),
		"The first time a loan or holding appears, confirm it before its amounts count, or ignore it. The decision applies to every unlocked "+
			"year (a locked year keeps its snapshot). NPS may count in nps_additional (default) or investments_and_insurance. A source that is "+
			"not one of yours in this year answers 404; version 0 for the first decision."+yearRules)),
		func(ctx context.Context, in *struct {
			YearPath
			Kind string    `path:"kind" enum:"loan,investment"`
			ID   uuid.UUID `path:"id"`
			Body TaxSourceDecision
		}) (*httpx.Response[TaxYearOverview], error) {
			d, err := s.DecideSource(ctx, in.Year, in.Kind, in.ID, in.Body)
			return overview(ctx, d, err)
		})
	httpx.Protected(api, describe(httpx.Op("tax-saver-entries-list", http.MethodGet, "/tax-saver/years/{year}/entries", "A financial year's entries", tag),
		"Newest date first, with their proofs; filter by category. Removed entries are kept as history (include_removed)."+yearRules),
		func(ctx context.Context, in *TaxEntryFilter) (*httpx.Response[TaxEntryList], error) {
			x, err := s.ListEntries(ctx, *in)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, httpx.Created(write(describe(httpx.Op("tax-saver-entries-create", http.MethodPost, "/tax-saver/years/{year}/entries",
		"Add an entry", tag),
		"By hand (category, description, amount, date in the year) or from one of your transactions (transaction_id: posted, INR, money out — "+
			"money in for savings interest — dated in the year; amount defaults to and may not exceed it: 422 amount_exceeds_transaction, "+
			"transaction_not_usable, currency_not_inr; a transaction backs one live entry: 409 transaction_already_used). A preventive check-up "+
			"says who it was for; a donation its 50 or 100 percent eligibility. References keep at most 4 letters or digits (422 masked_only); "+
			"PAN, Aadhaar, card, account and policy numbers in text are refused (422 contains_secret). Proofs: your ready files of purpose "+
			"tax_proof. At most 2,000 live entries per year (422 record_limit_reached); a locked year answers 422 tax_year_locked."+yearRules))),
		func(ctx context.Context, in *struct {
			YearPath
			httpx.IdemHeader
			Body TaxEntryInput
		}) (*httpx.ReplayOutput[TaxEntryDetail], error) {
			d, replayed, err := s.CreateEntry(ctx, in.Key, in.Year, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.Replay(ctx, *d, replayed), nil
		})
	httpx.Protected(api, describe(httpx.Op("tax-saver-entries-get", http.MethodGet, "/tax-saver/entries/{id}", "Get an entry", tag),
		"With its proofs and its year's limits information. Your own entries only: anyone else's answer 404."),
		func(ctx context.Context, in *IDPath) (*httpx.Response[TaxEntryDetail], error) {
			d, err := s.GetEntry(ctx, in.ID)
			return entry(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("tax-saver-entries-update", http.MethodPatch, "/tax-saver/entries/{id}", "Change an entry", tag),
		"Replaces the details (send them all with the version). An entry from a transaction keeps its date and may not exceed its amount. A "+
			"locked year answers 422 tax_year_locked."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body TaxEntryUpdate
		}) (*httpx.Response[TaxEntryDetail], error) {
			d, err := s.UpdateEntry(ctx, in.ID, in.Body)
			return entry(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("tax-saver-entries-remove", http.MethodPost, "/tax-saver/entries/{id}/remove", "Remove an entry", tag),
		"It leaves the totals and is kept as history. A locked year answers 422 tax_year_locked."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body TaxEntryVersion
		}) (*httpx.Response[TaxEntryDetail], error) {
			d, err := s.RemoveEntry(ctx, in.ID, in.Body.Version)
			return entry(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("tax-saver-proofs-attach", http.MethodPost, "/tax-saver/entries/{id}/proofs", "Attach a proof", tag),
		"Upload it first (POST /files/upload-intents with purpose tax_proof: private, counted in your storage allowance; photos that record "+
			"where they were taken are refused), then attach it. At most 10 per entry; also allowed in a locked year."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			Body TaxProofAttach
		}) (*httpx.Response[TaxEntryDetail], error) {
			d, err := s.AttachProof(ctx, in.ID, in.Body)
			return entry(ctx, d, err)
		})
	httpx.Protected(api, write(describe(httpx.Op("tax-saver-proofs-detach", http.MethodDelete, "/tax-saver/entries/{id}/proofs/{file_id}",
		"Detach a proof", tag),
		"The file stays in your files."+own404)),
		func(ctx context.Context, in *struct {
			IDPath
			FileID  uuid.UUID `path:"file_id"`
			Version int32     `query:"version" required:"true" minimum:"1" doc:"The entry's current version"`
		}) (*httpx.Response[TaxEntryDetail], error) {
			d, err := s.DetachProof(ctx, in.ID, in.FileID, in.Version)
			return entry(ctx, d, err)
		})
	httpx.Protected(api, httpx.Created(export(describe(httpx.Op("tax-saver-rent-receipts-create", http.MethodPost,
		"/tax-saver/years/{year}/rent-receipts", "Generate rent receipts", tag),
		"A PDF with one receipt per month or per quarter in the range (inside the year): tenant name, landlord name, property address, rent "+
			"and period. The \"Landlord PAN\" line is printed blank for you to fill in by hand: Montra never asks for or stores a PAN (names "+
			"and the address refuse PAN, Aadhaar and account numbers: 422 contains_secret). Stored privately and expiring; download it with "+
			"POST /tax-saver/documents/{id}/access. There is no public link."+yearRules))),
		func(ctx context.Context, in *struct {
			YearPath
			httpx.IdemHeader
			Body TaxRentReceiptsInput
		}) (*httpx.ReplayOutput[TaxDocument], error) {
			d, replayed, err := s.RentReceipts(ctx, in.Key, in.Year, in.Body)
			return document(ctx, d, replayed, err)
		})
	httpx.Protected(api, httpx.Created(export(describe(httpx.Op("tax-saver-proof-pack-create", http.MethodPost,
		"/tax-saver/years/{year}/proof-pack", "Export a proof pack", tag),
		"For your employer's investment declaration: a PDF (limits information, each category against its limit, the entries, the pulled "+
			"sources and, with include_proofs, the proof files: pictures as pages, PDFs attached) and a CSV of the same tables. 422 "+
			"tax_year_empty with nothing to export; tax_pack_no_proofs; tax_pack_too_large over 40 MB of proofs. Stored privately and "+
			"expiring."+yearRules))),
		func(ctx context.Context, in *struct {
			YearPath
			httpx.IdemHeader
			Body TaxProofPackInput
		}) (*httpx.ReplayOutput[TaxDocument], error) {
			d, replayed, err := s.ProofPack(ctx, in.Key, in.Year, in.Body)
			return document(ctx, d, replayed, err)
		})
	httpx.Protected(api, describe(httpx.Op("tax-saver-documents-list", http.MethodGet, "/tax-saver/years/{year}/documents",
		"Generated rent receipts and proof packs", tag),
		"Newest first; expired ones are listed as expired."+yearRules),
		func(ctx context.Context, in *YearPath) (*httpx.Response[TaxDocumentList], error) {
			x, err := s.ListDocuments(ctx, in.Year)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("tax-saver-documents-access", http.MethodPost, "/tax-saver/documents/{id}/access",
		"Download a generated document", tag),
		"A short-lived signed link to the PDF or the CSV (proof packs). Yours only: anyone else's answer 404; 410 once expired."),
		func(ctx context.Context, in *struct {
			IDPath
			Body TaxDocumentAccessInput
		}) (*httpx.Response[files.Access], error) {
			a, err := s.DocumentAccess(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *a), nil
		})
	httpx.Protected(api, describe(httpx.Op("tax-saver-summary", http.MethodGet, "/tax-saver/summary", "Tax Saver dashboard widget", tag),
		"The current financial year's categories against their limits (dashboard widget tax_saver). show is true January–March (your time "+
			"zone) or when pinned; clients draw the widget only then."+notAdvice),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[TaxSaverSummary], error) {
			x, err := s.Summary(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, describe(httpx.Op("tax-saver-settings-get", http.MethodGet, "/tax-saver/settings", "Tax Saver settings", tag),
		"The December/January proofs reminder and whether the dashboard widget is pinned all year."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[TaxSaverSettings], error) {
			x, err := s.Settings(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
	httpx.Protected(api, write(describe(httpx.Op("tax-saver-settings-update", http.MethodPut, "/tax-saver/settings", "Change Tax Saver settings", tag),
		"Version 0 before the first save; 409 VERSION_CONFLICT when stale.")),
		func(ctx context.Context, in *struct{ Body TaxSaverSettingsInput }) (*httpx.Response[TaxSaverSettings], error) {
			x, err := s.UpdateSettings(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *x), nil
		})
}
