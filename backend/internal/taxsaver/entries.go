package taxsaver

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/taxcalc"
	"montra/backend/internal/files"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// PurposeProof is the file purpose of uploaded proofs (receipts,
// certificates, rent agreements): private, counted in the storage
// allowance, images that record a location refused.
const PurposeProof = "tax_proof"

// TaxEntryInput adds an entry (by hand, or from one of your transactions).
type TaxEntryInput struct {
	Category            string      `json:"category" enum:"investments_and_insurance,home_loan_principal,nps_additional,health_insurance_self_family,health_insurance_parents,preventive_health_checkup,education_loan_interest,home_loan_interest_self_occupied,savings_interest,donations,rent_paid"`
	Description         string      `json:"description,omitempty" maxLength:"200" doc:"What it is (\"LIC premium\"). From a transaction: defaults to its description or merchant. PAN, Aadhaar, card, account and policy numbers are refused (422 contains_secret)"`
	Amount              string      `json:"amount,omitempty" doc:"INR, as a decimal string. From a transaction: defaults to its amount and may not exceed it"`
	Date                string      `json:"date,omitempty" doc:"YYYY-MM-DD inside the financial year (422 date_outside_year). From a transaction: its date"`
	CheckupFor          string      `json:"checkup_for,omitempty" enum:"self_family,parents," doc:"Preventive health check-up only (required): who it was for"`
	DonationEligibility int         `json:"donation_eligibility,omitempty" enum:"0,50,100" doc:"Donations only (required): the eligibility you choose, 50 or 100 percent"`
	ReferenceLast4      string      `json:"reference_last4,omitempty" maxLength:"40" doc:"Only the last 4 letters or digits of a policy or receipt reference (422 masked_only)"`
	Notes               string      `json:"notes,omitempty" maxLength:"1000" doc:"PAN, Aadhaar, card, account and policy numbers are refused (422 contains_secret)"`
	TransactionID       *uuid.UUID  `json:"transaction_id,omitempty" doc:"One of your posted INR transactions dated in the year: money out (money in for savings interest). A transaction backs at most one live entry"`
	ProofFileIDs        []uuid.UUID `json:"proof_file_ids,omitempty" maxItems:"10" doc:"Your ready files of purpose tax_proof"`
}

// TaxEntryUpdate replaces an entry's details (the year and the transaction
// it came from do not change).
type TaxEntryUpdate struct {
	Version             int32  `json:"version" minimum:"1" doc:"The entry's current version (409 VERSION_CONFLICT when stale)"`
	Category            string `json:"category" enum:"investments_and_insurance,home_loan_principal,nps_additional,health_insurance_self_family,health_insurance_parents,preventive_health_checkup,education_loan_interest,home_loan_interest_self_occupied,savings_interest,donations,rent_paid"`
	Description         string `json:"description" maxLength:"200"`
	Amount              string `json:"amount"`
	Date                string `json:"date,omitempty" doc:"Ignored for an entry from a transaction (it keeps the transaction's date)"`
	CheckupFor          string `json:"checkup_for,omitempty" enum:"self_family,parents,"`
	DonationEligibility int    `json:"donation_eligibility,omitempty" enum:"0,50,100"`
	ReferenceLast4      string `json:"reference_last4,omitempty" maxLength:"40"`
	Notes               string `json:"notes,omitempty" maxLength:"1000"`
}

// TaxEntryVersion carries an entry's version for an action.
type TaxEntryVersion struct {
	Version int32 `json:"version" minimum:"1"`
}

// TaxProofAttach attaches a proof file to an entry.
type TaxProofAttach struct {
	Version int32     `json:"version" minimum:"1"`
	FileID  uuid.UUID `json:"file_id" doc:"Your ready file of purpose tax_proof"`
}

// TaxProof is a proof file attached to an entry (download it with POST
// /files/{id}/access).
type TaxProof struct {
	FileID      uuid.UUID `json:"file_id"`
	Name        *string   `json:"name,omitempty"`
	ContentType *string   `json:"content_type,omitempty"`
	SizeBytes   *int64    `json:"size_bytes,omitempty"`
	Status      string    `json:"status"`
	AttachedAt  time.Time `json:"attached_at"`
}

// TaxEntry is one tracked amount.
type TaxEntry struct {
	ID                  uuid.UUID      `json:"id"`
	StartYear           int            `json:"start_year"`
	FY                  string         `json:"fy"`
	Category            string         `json:"category" enum:"investments_and_insurance,home_loan_principal,nps_additional,health_insurance_self_family,health_insurance_parents,preventive_health_checkup,education_loan_interest,home_loan_interest_self_occupied,savings_interest,donations,rent_paid"`
	Description         string         `json:"description"`
	Amount              apitypes.Money `json:"amount"`
	Date                string         `json:"date"`
	CheckupFor          *string        `json:"checkup_for,omitempty" enum:"self_family,parents"`
	DonationEligibility *int           `json:"donation_eligibility,omitempty" enum:"50,100"`
	ReferenceLast4      *string        `json:"reference_last4,omitempty" doc:"At most the last 4 letters or digits"`
	Notes               *string        `json:"notes,omitempty"`
	Source              string         `json:"source" enum:"manual,transaction"`
	TransactionID       *uuid.UUID     `json:"transaction_id,omitempty"`
	Proofs              []TaxProof     `json:"proofs"`
	Removed             bool           `json:"removed"`
	RemovedAt           *time.Time     `json:"removed_at,omitempty"`
	Version             int32          `json:"version"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
}

// TaxEntryDetail is an entry with its year's limits information.
type TaxEntryDetail struct {
	TaxEntry
	Limits     TaxLimitsInfo `json:"limits"`
	YearLocked bool          `json:"year_locked"`
}

// TaxEntryList is a year's entries.
type TaxEntryList struct {
	Limits  TaxLimitsInfo `json:"limits"`
	Locked  bool          `json:"locked"`
	Entries []TaxEntry    `json:"entries" doc:"Newest date first (at most 2,000)"`
}

// TaxEntryFilter filters a year's entries.
type TaxEntryFilter struct {
	Year           int    `path:"year" minimum:"2000" maximum:"2100" doc:"The start year of the financial year (2025 = FY 2025-26)"`
	Category       string `query:"category" enum:"investments_and_insurance,home_loan_principal,nps_additional,health_insurance_self_family,health_insurance_parents,preventive_health_checkup,education_loan_interest,home_loan_interest_self_occupied,savings_interest,donations,rent_paid,"`
	IncludeRemoved bool   `query:"include_removed" doc:"Also list removed entries (kept as history)"`
}

// ---------------------------------------------------------------- rows

const entryCols = `e.id, e.fy_start, e.category, e.description, e.amount_minor, e.entry_date, e.checkup_for, e.donation_eligibility,
	e.reference_last4, e.notes, e.source, e.transaction_id, e.removed_at, e.version, e.created_at, e.updated_at`

func scanEntry(r pgx.Row) (*TaxEntry, error) {
	var e TaxEntry
	var fy int16
	var amount int64
	var d time.Time
	var elig *int16
	if err := r.Scan(&e.ID, &fy, &e.Category, &e.Description, &amount, &d, &e.CheckupFor, &elig, &e.ReferenceLast4, &e.Notes, &e.Source,
		&e.TransactionID, &e.RemovedAt, &e.Version, &e.CreatedAt, &e.UpdatedAt); err != nil {
		return nil, err
	}
	e.StartYear, e.FY, e.Amount, e.Date, e.Removed = int(fy), taxcalc.FYLabel(int(fy)), m(amount), dateStr(d), e.RemovedAt != nil
	if elig != nil {
		e.DonationEligibility = ptr(int(*elig))
	}
	e.Proofs = []TaxProof{}
	return &e, nil
}

// loadProofs fills the proofs of entries.
func loadProofs(ctx context.Context, tx pgx.Tx, es []*TaxEntry) error {
	if len(es) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(es))
	by := map[uuid.UUID]*TaxEntry{}
	for i, e := range es {
		ids[i], by[e.ID] = e.ID, e
	}
	rows, err := tx.Query(ctx, `select p.entry_id, f.id, f.original_filename, f.detected_mime, f.size_bytes, f.status, p.created_at
		from tax_saver_entry_proofs p join files f on f.id = p.file_id where p.entry_id = any($1) and f.status <> 'deleted'
		order by p.created_at, f.id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var eid uuid.UUID
		var p TaxProof
		if err := rows.Scan(&eid, &p.FileID, &p.Name, &p.ContentType, &p.SizeBytes, &p.Status, &p.AttachedAt); err != nil {
			return err
		}
		by[eid].Proofs = append(by[eid].Proofs, p)
	}
	return rows.Err()
}

// loadEntry reads one of the caller's entries (404 for anyone else's).
func loadEntry(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*TaxEntry, error) {
	q := `select ` + entryCols + ` from tax_saver_entries e where e.id = $1 and e.user_id = $2`
	if lock {
		q += ` for update`
	}
	e, err := scanEntry(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("tax saver entry")
	}
	return e, err
}

// lockEntry loads an entry for a change: version, not removed, year not
// locked (unless proofsOnly: proofs may be attached to a locked year).
func lockEntry(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, version int32, proofsOnly bool) (*TaxEntry, error) {
	e, err := loadEntry(ctx, tx, uid, id, true)
	if err != nil {
		return nil, err
	}
	if e.Version != version {
		return nil, apperr.VersionConflict()
	}
	if e.Removed {
		return nil, apperr.Rule("entry_removed", "This entry was removed. It is kept as history and cannot change.", nil)
	}
	if !proofsOnly {
		y, err := loadYear(ctx, tx, uid, e.StartYear, true)
		if err != nil {
			return nil, err
		}
		if y.LockedAt != nil {
			return nil, errLocked()
		}
	}
	return e, nil
}

func (s *Service) entryDetail(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*TaxEntryDetail, error) {
	e, err := loadEntry(ctx, tx, uid, id, false)
	if err != nil {
		return nil, err
	}
	if err := loadProofs(ctx, tx, []*TaxEntry{e}); err != nil {
		return nil, err
	}
	t, err := table(e.StartYear)
	if err != nil {
		return nil, err
	}
	y, err := loadYear(ctx, tx, uid, e.StartYear, false)
	if err != nil {
		return nil, err
	}
	return &TaxEntryDetail{TaxEntry: *e, Limits: limitsInfo(t), YearLocked: y.LockedAt != nil}, nil
}

// ---------------------------------------------------------------- validation

type entryValues struct {
	category, description, source string
	amount                        int64
	date                          time.Time
	checkupFor, ref, notes        *string
	eligibility                   *int16
	txID                          *uuid.UUID
}

type txRow struct {
	amount                                 int64
	currency, direction, status, typ, desc string
	merchant                               *string
	date                                   time.Time
	deleted                                bool
}

// fromTransaction reads one of the caller's transactions for an entry.
func fromTransaction(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*txRow, error) {
	var t txRow
	var desc *string
	err := tx.QueryRow(ctx, `select t.amount_minor, t.currency, t.direction, t.status, t.type, t.local_date, t.deleted_at is not null,
		t.description, m.name from transactions t left join merchants m on m.id = t.merchant_id where t.id = $1 and t.user_id = $2`, id, uid).
		Scan(&t.amount, &t.currency, &t.direction, &t.status, &t.typ, &t.date, &t.deleted, &desc, &t.merchant)
	if database.IsNoRows(err) {
		return nil, apperr.FieldError("body.transaction_id", "Choose one of your transactions.")
	}
	if err != nil {
		return nil, err
	}
	if desc != nil {
		t.desc = *desc
	}
	t.date = day(t.date)
	return &t, nil
}

func errTxNotUsable(reason string) error {
	return apperr.Rule("transaction_not_usable", "This transaction cannot back a Tax Saver entry.", map[string]string{"reason": reason})
}

// values validates an entry. tr is the transaction it comes from (nil: by
// hand); keepDate keeps the transaction's date on an edit.
func values(start int, category, description, amount, date, checkupFor string, eligibility int, ref, notes string, tr *txRow) (*entryValues, error) {
	if !taxcalc.IsCategory(category) {
		return nil, apperr.FieldError("body.category", "Choose a category.")
	}
	v := &entryValues{category: category, source: "manual"}
	var err error
	if v.ref, err = lastFour("body.reference_last4", ref); err != nil {
		return nil, err
	}
	if v.notes, err = cleanText("body.notes", notes, 1000); err != nil {
		return nil, err
	}
	desc, err := cleanText("body.description", description, 200)
	if err != nil {
		return nil, err
	}
	switch {
	case desc != nil:
		v.description = *desc
	case tr != nil:
		v.description = "From a transaction"
		for _, c := range []string{tr.desc, deref(tr.merchant)} {
			if d, err := cleanText("body.description", c, 200); err == nil && d != nil {
				v.description = *d
				break
			}
		}
	default:
		return nil, apperr.FieldError("body.description", "Say what this is.")
	}
	switch {
	case strings.TrimSpace(amount) != "":
		if v.amount, err = finance.ParseAmount("body.amount", amount, Currency); err != nil {
			return nil, err
		}
	case tr != nil:
		v.amount = tr.amount
	default:
		return nil, apperr.FieldError("body.amount", "Enter the amount.")
	}
	if tr != nil {
		v.source, v.date = "transaction", tr.date
		if v.amount > tr.amount {
			return nil, apperr.Rule("amount_exceeds_transaction", "The amount cannot be more than the transaction's.",
				map[string]string{"max": m(tr.amount).Amount})
		}
	} else {
		if strings.TrimSpace(date) == "" {
			return nil, apperr.FieldError("body.date", "Choose the date.")
		}
		d, err := finance.ParseDate("body.date", date, time.UTC)
		if err != nil {
			return nil, err
		}
		v.date = day(d)
	}
	if !taxcalc.InYear(start, v.date) {
		return nil, errOutsideYear(start)
	}
	switch {
	case category == taxcalc.PreventiveCheckup:
		if checkupFor != taxcalc.CheckupSelfFamily && checkupFor != taxcalc.CheckupParents {
			return nil, apperr.FieldError("body.checkup_for", "Say who the check-up was for: yourself and family, or parents.")
		}
		v.checkupFor = ptr(checkupFor)
	case checkupFor != "":
		return nil, apperr.FieldError("body.checkup_for", "Only a preventive health check-up says who it was for.")
	}
	switch {
	case category == taxcalc.Donations:
		if eligibility != 50 && eligibility != 100 {
			return nil, apperr.FieldError("body.donation_eligibility", "Choose 50 or 100 percent eligibility.")
		}
		v.eligibility = ptr(int16(eligibility))
	case eligibility != 0:
		return nil, apperr.FieldError("body.donation_eligibility", "Only a donation has an eligibility.")
	}
	return v, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// checkTransaction checks a transaction may back an entry of the category.
func checkTransaction(ctx context.Context, tx pgx.Tx, id uuid.UUID, category string, tr *txRow, self *uuid.UUID) error {
	switch {
	case tr.deleted || tr.status != "posted":
		return errTxNotUsable("status")
	case tr.currency != Currency:
		return apperr.Rule("currency_not_inr", "The Tax Saver tracks Indian rupees only.", map[string]string{"currency": tr.currency})
	case category == taxcalc.SavingsInterest && tr.direction != "inflow":
		return errTxNotUsable("direction")
	case category != taxcalc.SavingsInterest && tr.direction != "outflow":
		return errTxNotUsable("direction")
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from tax_saver_entries where transaction_id = $1 and removed_at is null
		and ($2::uuid is null or id <> $2))`, id, self).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return apperr.ConflictCode("transaction_already_used", "This transaction already backs another Tax Saver entry.", nil)
	}
	return nil
}

// attachProof checks a file and attaches it.
func attachProof(ctx context.Context, tx pgx.Tx, uid, entryID, fileID uuid.UUID) error {
	f, err := files.Get(ctx, tx, fileID)
	if err != nil || f.OwnerID != uid {
		return apperr.FieldError("body.file_id", "Choose one of your files.")
	}
	if f.Purpose != PurposeProof {
		return apperr.FieldError("body.file_id", "Upload proofs with the purpose tax_proof.")
	}
	if f.Status != "ready" {
		return apperr.Rule("proof_not_ready", "This file is not ready yet. Finish the upload, then attach it.", map[string]string{"status": f.Status})
	}
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from tax_saver_entry_proofs where entry_id = $1`, entryID).Scan(&n); err != nil {
		return err
	}
	if n >= maxProofsPerEntry {
		return apperr.Rule("record_limit_reached", "An entry can have up to 10 proofs.", map[string]string{"resource": "tax_saver_proofs", "limit": "10"})
	}
	tag, err := tx.Exec(ctx, `insert into tax_saver_entry_proofs (entry_id, user_id, file_id) values ($1,$2,$3) on conflict do nothing`,
		entryID, uid, fileID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ConflictCode("proof_already_attached", "This file is already attached to the entry.", nil)
	}
	return nil
}

// checkCap refuses a new entry once the year has 2,000 live entries.
func checkCap(ctx context.Context, tx pgx.Tx, uid uuid.UUID, start int) error {
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from tax_saver_entries where user_id = $1 and fy_start = $2 and removed_at is null`, uid, start).
		Scan(&n); err != nil {
		return err
	}
	if n >= MaxEntriesPerYear {
		return apperr.Rule("record_limit_reached", "You can keep up to 2000 entries per financial year. Remove ones you no longer need.",
			map[string]string{"resource": "tax_saver_entries", "limit": itoa(MaxEntriesPerYear)})
	}
	return nil
}

// ---------------------------------------------------------------- endpoints

// ListEntries lists a year's entries.
func (s *Service) ListEntries(ctx context.Context, f TaxEntryFilter) (*TaxEntryList, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	t, err := table(f.Year)
	if err != nil {
		return nil, err
	}
	out := &TaxEntryList{Limits: limitsInfo(t), Entries: []TaxEntry{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		y, err := loadYear(ctx, tx, uid, f.Year, false)
		if err != nil {
			return err
		}
		out.Locked = y.LockedAt != nil
		q := `select ` + entryCols + ` from tax_saver_entries e where e.user_id = $1 and e.fy_start = $2
			and ($3 = '' or e.category = $3) and ($4 or e.removed_at is null)
			order by e.entry_date desc, e.created_at desc, e.id limit ` + itoa(maxEntriesListed)
		rows, err := tx.Query(ctx, q, uid, f.Year, f.Category, f.IncludeRemoved)
		if err != nil {
			return err
		}
		es, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*TaxEntry, error) { return scanEntry(r) })
		if err != nil {
			return err
		}
		if err := loadProofs(ctx, tx, es); err != nil {
			return err
		}
		for _, e := range es {
			out.Entries = append(out.Entries, *e)
		}
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// CreateEntry adds an entry (idempotent with Idempotency-Key).
func (s *Service) CreateEntry(ctx context.Context, key string, year int, in TaxEntryInput) (*TaxEntryDetail, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	if _, err := table(year); err != nil {
		return nil, false, err
	}
	if len(in.ProofFileIDs) > maxProofsPerEntry {
		return nil, false, apperr.FieldError("body.proof_file_ids", "Attach up to 10 proofs.")
	}
	var out TaxEntryDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "tax_saver.entries.create", struct {
			Year int
			In   TaxEntryInput
		}{year, in}, func() (TaxEntryDetail, error) {
			y, err := loadYear(ctx, tx, uid, year, true)
			if err != nil {
				return TaxEntryDetail{}, err
			}
			if y.LockedAt != nil {
				return TaxEntryDetail{}, errLocked()
			}
			var tr *txRow
			if in.TransactionID != nil {
				if tr, err = fromTransaction(ctx, tx, uid, *in.TransactionID); err != nil {
					return TaxEntryDetail{}, err
				}
			}
			v, err := values(year, in.Category, in.Description, in.Amount, in.Date, in.CheckupFor, in.DonationEligibility, in.ReferenceLast4,
				in.Notes, tr)
			if err != nil {
				return TaxEntryDetail{}, err
			}
			if tr != nil {
				if err := checkTransaction(ctx, tx, *in.TransactionID, v.category, tr, nil); err != nil {
					return TaxEntryDetail{}, err
				}
				v.txID = in.TransactionID
			}
			if err := checkCap(ctx, tx, uid, year); err != nil {
				return TaxEntryDetail{}, err
			}
			id := uuid.New()
			if _, err := tx.Exec(ctx, `insert into tax_saver_entries (id, user_id, fy_start, category, description, amount_minor, entry_date,
				checkup_for, donation_eligibility, reference_last4, notes, source, transaction_id) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
				id, uid, year, v.category, v.description, v.amount, v.date, v.checkupFor, v.eligibility, v.ref, v.notes, v.source, v.txID); err != nil {
				return TaxEntryDetail{}, err
			}
			seen := map[uuid.UUID]bool{}
			for _, f := range in.ProofFileIDs {
				if seen[f] {
					continue
				}
				seen[f] = true
				if err := attachProof(ctx, tx, uid, id, f); err != nil {
					return TaxEntryDetail{}, err
				}
			}
			if err := ensureSettings(ctx, tx, uid); err != nil {
				return TaxEntryDetail{}, err
			}
			if err := s.audit(ctx, tx, uid, "tax_saver_entry", &id, "created", map[string]any{"fy_start": year, "category": v.category,
				"source": v.source, "proofs": len(seen)}); err != nil {
				return TaxEntryDetail{}, err
			}
			d, err := s.entryDetail(ctx, tx, uid, id)
			if err != nil {
				return TaxEntryDetail{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, mapErr(err)
	}
	return &out, replayed, nil
}

// GetEntry returns one of the caller's entries.
func (s *Service) GetEntry(ctx context.Context, id uuid.UUID) (*TaxEntryDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *TaxEntryDetail
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.entryDetail(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// entryChange runs a versioned change and returns the entry's detail.
func (s *Service) entryChange(ctx context.Context, id uuid.UUID, fn func(tx pgx.Tx, uid uuid.UUID) error) (*TaxEntryDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *TaxEntryDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := fn(tx, uid); err != nil {
			return err
		}
		out, err = s.entryDetail(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return out, nil
}

// UpdateEntry replaces an entry's details (refused in a locked year).
func (s *Service) UpdateEntry(ctx context.Context, id uuid.UUID, in TaxEntryUpdate) (*TaxEntryDetail, error) {
	return s.entryChange(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		e, err := lockEntry(ctx, tx, uid, id, in.Version, false)
		if err != nil {
			return err
		}
		var tr *txRow
		if e.TransactionID != nil {
			if tr, err = fromTransaction(ctx, tx, uid, *e.TransactionID); err != nil {
				return err
			}
		}
		v, err := values(e.StartYear, in.Category, in.Description, in.Amount, in.Date, in.CheckupFor, in.DonationEligibility, in.ReferenceLast4,
			in.Notes, tr)
		if err != nil {
			return err
		}
		if tr != nil && in.Category != e.Category {
			if err := checkTransaction(ctx, tx, *e.TransactionID, v.category, tr, &e.ID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update tax_saver_entries set category = $2, description = $3, amount_minor = $4, entry_date = $5, checkup_for = $6,
			donation_eligibility = $7, reference_last4 = $8, notes = $9, version = version + 1 where id = $1`,
			id, v.category, v.description, v.amount, v.date, v.checkupFor, v.eligibility, v.ref, v.notes); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "tax_saver_entry", &id, "updated", map[string]any{"category": v.category, "amount_changed": v.amount != e.Amount.AmountMinor})
	})
}

// RemoveEntry removes an entry from the totals; it is kept as history.
func (s *Service) RemoveEntry(ctx context.Context, id uuid.UUID, version int32) (*TaxEntryDetail, error) {
	return s.entryChange(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		if _, err := lockEntry(ctx, tx, uid, id, version, false); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update tax_saver_entries set removed_at = now(), version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "tax_saver_entry", &id, "removed", nil)
	})
}

// AttachProof attaches a proof file (allowed in a locked year: proofs do not
// change any amount).
func (s *Service) AttachProof(ctx context.Context, id uuid.UUID, in TaxProofAttach) (*TaxEntryDetail, error) {
	return s.entryChange(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		if _, err := lockEntry(ctx, tx, uid, id, in.Version, true); err != nil {
			return err
		}
		if err := attachProof(ctx, tx, uid, id, in.FileID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update tax_saver_entries set version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "tax_saver_entry", &id, "proof_attached", map[string]any{"file_id": in.FileID})
	})
}

// DetachProof detaches a proof file (the file itself stays in your files).
func (s *Service) DetachProof(ctx context.Context, id, fileID uuid.UUID, version int32) (*TaxEntryDetail, error) {
	return s.entryChange(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		if _, err := lockEntry(ctx, tx, uid, id, version, true); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `delete from tax_saver_entry_proofs where entry_id = $1 and file_id = $2 and user_id = $3`, id, fileID, uid)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFound("tax saver proof")
		}
		if _, err := tx.Exec(ctx, `update tax_saver_entries set version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "tax_saver_entry", &id, "proof_detached", map[string]any{"file_id": fileID})
	})
}
