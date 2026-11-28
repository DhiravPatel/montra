package ownership

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/owned"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/idempotency"
)

// Coverage kinds.
const (
	CoverExtended  = "extended_warranty"
	CoverInsurance = "insurance"
)

// File purposes.
const (
	PurposePhoto     = "owned_item_photo"    // location data refused
	PurposeDocument  = "owned_item_document" // invoice, warranty card, job card (images without location data, or PDF)
	PurposeClaimPack = "claim_pack"          // generated; signed downloads only
	PurposeInventory = "inventory_export"    // generated; signed downloads only
)

// ---------------------------------------------------------------- coverages

// OwnedCoverage is an extended warranty or insurance.
type OwnedCoverage struct {
	ID                uuid.UUID       `json:"id"`
	Kind              string          `json:"kind" enum:"extended_warranty,insurance"`
	Provider          string          `json:"provider"`
	StartsOn          *string         `json:"starts_on,omitempty"`
	EndsOn            string          `json:"ends_on"`
	PolicyRefLabel    *string         `json:"policy_ref_label,omitempty" doc:"Last 4 characters only"`
	Cost              *apitypes.Money `json:"cost,omitempty" doc:"Counts in the cost of ownership"`
	CostTransactionID *uuid.UUID      `json:"cost_transaction_id,omitempty"`
	Active            bool            `json:"active" doc:"Covers today"`
	Version           int32           `json:"version"`
}

// OwnedCoverageInput adds an extended warranty or insurance.
type OwnedCoverageInput struct {
	Kind              string     `json:"kind" enum:"extended_warranty,insurance"`
	Provider          string     `json:"provider" minLength:"1" maxLength:"80"`
	StartsOn          string     `json:"starts_on,omitempty" doc:"YYYY-MM-DD; optional"`
	EndsOn            string     `json:"ends_on" doc:"YYYY-MM-DD: last covered day"`
	PolicyRefLabel    string     `json:"policy_ref_label,omitempty" maxLength:"40" doc:"Last 4 letters or digits only (422 masked_only otherwise)"`
	Cost              string     `json:"cost,omitempty" doc:"What it cost, in cost_currency (default: the item's currency)"`
	CostCurrency      string     `json:"cost_currency,omitempty" pattern:"^([A-Z]{3})?$"`
	CostTransactionID *uuid.UUID `json:"cost_transaction_id,omitempty" doc:"One of your expenses; its amount and currency become the cost"`
}

const coverageCols = `id, kind, provider, starts_on, ends_on, policy_ref_label, cost_minor, cost_currency, cost_transaction_id, version`

type coverageValues struct {
	kind, provider string
	starts         *time.Time
	ends           time.Time
	label          *string
	cost           *int64
	cur            *string
	costTx         *uuid.UUID
}

func (s *Service) coverageValues(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *itemRow, in OwnedCoverageInput, field string) (*coverageValues, error) {
	v := &coverageValues{kind: in.Kind}
	if in.Kind != CoverExtended && in.Kind != CoverInsurance {
		return nil, apperr.FieldError(field+".kind", "Choose extended_warranty or insurance.")
	}
	p, err := cleanText(field+".provider", in.Provider, 80)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, apperr.FieldError(field+".provider", "Name the provider.")
	}
	v.provider = *p
	if v.ends, err = parseDate(field+".ends_on", in.EndsOn); err != nil {
		return nil, err
	}
	if in.StartsOn != "" {
		st, err := parseDate(field+".starts_on", in.StartsOn)
		if err != nil {
			return nil, err
		}
		if st.After(v.ends) {
			return nil, apperr.FieldError(field+".starts_on", "The start must be on or before the end.")
		}
		v.starts = &st
	}
	if v.label, err = policyLabel(field+".policy_ref_label", in.PolicyRefLabel); err != nil {
		return nil, err
	}
	if in.CostTransactionID != nil {
		amt, cur, err := expenseAmount(ctx, tx, uid, *in.CostTransactionID, field+".cost_transaction_id")
		if err != nil {
			return nil, err
		}
		v.cost, v.cur, v.costTx = &amt, &cur, in.CostTransactionID
		return v, nil
	}
	if in.Cost != "" {
		cur := in.CostCurrency
		if cur == "" {
			cur = x.cur
		}
		if !currency.Valid(cur) {
			return nil, apperr.FieldError(field+".cost_currency", "Unsupported currency.")
		}
		amt, err := finance.ParseSignedAmount(field+".cost", in.Cost, cur)
		if err != nil {
			return nil, err
		}
		if amt < 0 {
			return nil, apperr.FieldError(field+".cost", "Amount cannot be negative.")
		}
		v.cost, v.cur = &amt, &cur
	}
	return v, nil
}

// expenseAmount reads one of the caller's expenses that is not voided:
// its amount (your share of a group expense) and currency.
func expenseAmount(ctx context.Context, tx pgx.Tx, uid, txID uuid.UUID, field string) (int64, string, error) {
	var typ, status, cur string
	var amount int64
	err := tx.QueryRow(ctx, `select type, status, case when type = 'group_expense' then coalesce(personal_share_minor, amount_minor) else amount_minor end,
		currency from transactions where id = $1 and user_id = $2 and deleted_at is null`, txID, uid).Scan(&typ, &status, &amount, &cur)
	if database.IsNoRows(err) || (err == nil && ((typ != "expense" && typ != "group_expense") || status == "voided")) {
		return 0, "", apperr.FieldError(field, "Choose one of your expenses.")
	}
	return amount, cur, err
}

func (s *Service) insertCoverage(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *itemRow, v *coverageValues) (uuid.UUID, error) {
	id := uuid.New()
	_, err := tx.Exec(ctx, `insert into owned_item_coverages (id, item_id, user_id, kind, provider, starts_on, ends_on, policy_ref_label, cost_minor,
		cost_currency, cost_transaction_id) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, id, x.ID, uid, v.kind, v.provider, v.starts, v.ends,
		v.label, v.cost, v.cur, v.costTx)
	return id, err
}

// AddCoverage adds an extended warranty or insurance to an item.
func (s *Service) AddCoverage(ctx context.Context, id uuid.UUID, version int32, in OwnedCoverageInput) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "coverage_added", func(tx pgx.Tx, uid uuid.UUID, x *itemRow) (map[string]any, error) {
		v, err := s.coverageValues(ctx, tx, uid, x, in, "body")
		if err != nil {
			return nil, err
		}
		cid, err := s.insertCoverage(ctx, tx, uid, x, v)
		return map[string]any{"coverage_id": cid, "kind": v.kind}, err
	})
}

// UpdateCoverage replaces a coverage's terms.
func (s *Service) UpdateCoverage(ctx context.Context, id, coverageID uuid.UUID, version int32, in OwnedCoverageInput) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "coverage_updated", func(tx pgx.Tx, uid uuid.UUID, x *itemRow) (map[string]any, error) {
		v, err := s.coverageValues(ctx, tx, uid, x, in, "body")
		if err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `update owned_item_coverages set kind = $3, provider = $4, starts_on = $5, ends_on = $6, policy_ref_label = $7,
			cost_minor = $8, cost_currency = $9, cost_transaction_id = $10, version = version + 1
			where id = $1 and item_id = $2 and removed_at is null`, coverageID, x.ID, v.kind, v.provider, v.starts, v.ends, v.label, v.cost, v.cur, v.costTx)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, apperr.NotFound("coverage")
		}
		return map[string]any{"coverage_id": coverageID}, nil
	})
}

// RemoveCoverage removes a coverage (kept for history, counted nowhere).
func (s *Service) RemoveCoverage(ctx context.Context, id, coverageID uuid.UUID, version int32) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "coverage_removed", func(tx pgx.Tx, _ uuid.UUID, x *itemRow) (map[string]any, error) {
		tag, err := tx.Exec(ctx, `update owned_item_coverages set removed_at = $3, version = version + 1 where id = $1 and item_id = $2 and removed_at is null`,
			coverageID, x.ID, s.now())
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, apperr.NotFound("coverage")
		}
		return map[string]any{"coverage_id": coverageID}, nil
	})
}

// ---------------------------------------------------------------- documents

// OwnedDocument is a file attached to an item.
type OwnedDocument struct {
	FileID      uuid.UUID  `json:"file_id" doc:"Read with GET /files/{id}/access (short-lived signed link)"`
	Kind        string     `json:"kind" enum:"invoice,warranty_card,photo,job_card,other"`
	ServiceID   *uuid.UUID `json:"service_id,omitempty" doc:"A job card of this service or repair"`
	Filename    *string    `json:"filename,omitempty"`
	ContentType *string    `json:"content_type,omitempty"`
	SizeBytes   *int64     `json:"size_bytes,omitempty"`
	Status      string     `json:"status" doc:"File status (ready when it can be read)"`
	CreatedAt   time.Time  `json:"created_at"`
}

// OwnedDocumentInput attaches an uploaded file.
type OwnedDocumentInput struct {
	FileID    uuid.UUID  `json:"file_id" doc:"A file you uploaded with purpose owned_item_photo (photos) or owned_item_document, or a page of one of your receipts"`
	Kind      string     `json:"kind" enum:"invoice,warranty_card,photo,job_card,other"`
	ServiceID *uuid.UUID `json:"service_id,omitempty" doc:"Job card: the service or repair it belongs to"`
}

// checkDocument checks that a file may be attached as kind: photos are
// owned_item_photo files (location data refused at upload); other
// documents are owned_item_document files or receipt pages.
func checkDocument(ctx context.Context, tx pgx.Tx, uid, file uuid.UUID, kind, field string) error {
	var purpose, status string
	err := tx.QueryRow(ctx, `select purpose, status from files where id = $1 and owner_user_id = $2`, file, uid).Scan(&purpose, &status)
	if database.IsNoRows(err) {
		return apperr.FieldError(field, "Upload the file first.")
	}
	if err != nil {
		return err
	}
	ok := purpose == PurposeDocument || purpose == "receipt"
	if kind == "photo" {
		ok = purpose == PurposePhoto
	} else if purpose == PurposePhoto {
		ok = true // a photo of the warranty card is fine too
	}
	if !ok {
		if kind == "photo" {
			return apperr.FieldError(field, "Upload photos with purpose owned_item_photo.")
		}
		return apperr.FieldError(field, "Upload documents with purpose owned_item_document.")
	}
	if status != "ready" {
		if err := filescan.Gate(ctx, tx, file); err != nil {
			return err
		}
		return apperr.FieldError(field, "The file is not ready yet.")
	}
	return nil
}

func attachDocument(ctx context.Context, tx pgx.Tx, uid, itemID uuid.UUID, in OwnedDocumentInput, field string) error {
	switch in.Kind {
	case "invoice", "warranty_card", "photo", "job_card", "other":
	default:
		return apperr.FieldError(field+".kind", "Choose invoice, warranty_card, photo, job_card or other.")
	}
	if err := checkDocument(ctx, tx, uid, in.FileID, in.Kind, field+".file_id"); err != nil {
		return err
	}
	if in.ServiceID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from owned_item_services where id = $1 and item_id = $2)`, *in.ServiceID, itemID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return apperr.FieldError(field+".service_id", "Choose a service of this item.")
		}
	}
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from owned_item_documents where item_id = $1`, itemID).Scan(&n); err != nil {
		return err
	}
	if n >= MaxDocuments {
		return apperr.Rule("too_many_documents", "An item can keep up to 60 documents and photos.", map[string]string{"limit": "60"})
	}
	tag, err := tx.Exec(ctx, `insert into owned_item_documents (item_id, file_id, user_id, kind, service_id, position) values ($1,$2,$3,$4,$5,$6)
		on conflict (item_id, file_id) do nothing`, itemID, in.FileID, uid, in.Kind, in.ServiceID, min(n, 200))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ConflictCode("document_already_attached", "This file is already attached to the item.", nil)
	}
	return nil
}

// MaxDocuments bounds the files on one item.
const MaxDocuments = 60

// AddDocument attaches a file to an item.
func (s *Service) AddDocument(ctx context.Context, id uuid.UUID, version int32, in OwnedDocumentInput) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "document_added", func(tx pgx.Tx, uid uuid.UUID, x *itemRow) (map[string]any, error) {
		return map[string]any{"kind": in.Kind}, attachDocument(ctx, tx, uid, x.ID, in, "body")
	})
}

// RemoveDocument detaches a file (the file itself stays in your files
// until you delete it; storage is freed when it is deleted).
func (s *Service) RemoveDocument(ctx context.Context, id, fileID uuid.UUID, version int32) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "document_removed", func(tx pgx.Tx, _ uuid.UUID, x *itemRow) (map[string]any, error) {
		tag, err := tx.Exec(ctx, `delete from owned_item_documents where item_id = $1 and file_id = $2`, x.ID, fileID)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, apperr.NotFound("document")
		}
		return nil, nil
	})
}

// ---------------------------------------------------------------- schedules

type scheduleRow struct {
	id          uuid.UUID
	label       string
	everyMonths *int16
	everyUsage  *int64
	anchorOn    time.Time
	anchorRead  *int64
	nextOn      *time.Time
	nextReading *int64
	version     int32
	createdAt   time.Time
}

const scheduleCols = `s.id, s.label, s.every_months, s.every_usage, s.anchor_on, s.anchor_reading, s.next_due_on, s.next_due_reading, s.version, s.created_at`

func scanSchedule(r pgx.Row, itemID *uuid.UUID) (*scheduleRow, error) {
	var x scheduleRow
	dest := []any{&x.id, &x.label, &x.everyMonths, &x.everyUsage, &x.anchorOn, &x.anchorRead, &x.nextOn, &x.nextReading, &x.version, &x.createdAt}
	if itemID != nil {
		dest = append([]any{itemID}, dest...)
	}
	if err := r.Scan(dest...); err != nil {
		return nil, err
	}
	x.anchorOn = owned.Day(x.anchorOn)
	if x.nextOn != nil {
		d := owned.Day(*x.nextOn)
		x.nextOn = &d
	}
	return &x, nil
}

func (x scheduleRow) domain() owned.Schedule {
	s := owned.Schedule{AnchorOn: x.anchorOn, AnchorReading: x.anchorRead}
	if x.everyMonths != nil {
		s.EveryMonths = int(*x.everyMonths)
	}
	if x.everyUsage != nil {
		s.EveryUsage = *x.everyUsage
	}
	return s
}

// OwnedSchedule is a service schedule.
type OwnedSchedule struct {
	ID             uuid.UUID `json:"id"`
	Label          string    `json:"label" doc:"e.g. AC service"`
	EveryMonths    *int16    `json:"every_months,omitempty"`
	EveryUsage     *int64    `json:"every_usage,omitempty" doc:"Every N km or hours (the item's usage unit)"`
	LastServiceOn  string    `json:"last_service_on" doc:"The last service (or the day the schedule started)"`
	LastReading    *int64    `json:"last_reading,omitempty"`
	NextDueOn      *string   `json:"next_due_on,omitempty" doc:"By time"`
	NextDueReading *int64    `json:"next_due_reading,omitempty" doc:"By usage (once a reading is known)"`
	Due            bool      `json:"due" doc:"Due now: whichever rule comes first"`
	DueBy          *string   `json:"due_by,omitempty" enum:"time,usage"`
	Version        int32     `json:"version"`
}

func (x scheduleRow) dto(today time.Time, latest *int64) OwnedSchedule {
	o := OwnedSchedule{ID: x.id, Label: x.label, EveryMonths: x.everyMonths, EveryUsage: x.everyUsage, LastServiceOn: dateStr(x.anchorOn),
		LastReading: x.anchorRead, NextDueOn: dateStrP(x.nextOn), NextDueReading: x.nextReading, Version: x.version}
	if due, by := owned.Due(x.domain(), today, latest); due {
		o.Due, o.DueBy = true, &by
	}
	return o
}

// OwnedScheduleInput sets a service schedule.
type OwnedScheduleInput struct {
	Label         string `json:"label" minLength:"1" maxLength:"80"`
	EveryMonths   int    `json:"every_months,omitempty" minimum:"0" maximum:"120" doc:"By time"`
	EveryUsage    int64  `json:"every_usage,omitempty" minimum:"0" maximum:"10000000" doc:"By usage (km or hours); with every_months, whichever comes first"`
	LastServiceOn string `json:"last_service_on,omitempty" doc:"YYYY-MM-DD; default the purchase date"`
	LastReading   *int64 `json:"last_reading,omitempty" minimum:"0" doc:"Reading at the last service; default the latest reading"`
}

func (s *Service) scheduleValues(x *itemRow, in OwnedScheduleInput) (label string, sch owned.Schedule, err error) {
	l, err := cleanText("body.label", in.Label, 80)
	if err != nil {
		return "", sch, err
	}
	if l == nil {
		return "", sch, apperr.FieldError("body.label", "Name the schedule.")
	}
	if in.EveryMonths <= 0 && in.EveryUsage <= 0 {
		return "", sch, apperr.FieldError("body.every_months", "Choose every N months, every N km or hours, or both.")
	}
	if in.EveryUsage > 0 && x.usageUnit == nil {
		return "", sch, apperr.Rule("usage_unit_required", "Set how this item's usage is measured (km or hours) first.", nil)
	}
	sch = owned.Schedule{EveryMonths: in.EveryMonths, EveryUsage: in.EveryUsage, AnchorOn: x.purchased, AnchorReading: x.latestReading}
	if in.LastServiceOn != "" {
		if sch.AnchorOn, err = parseDate("body.last_service_on", in.LastServiceOn); err != nil {
			return "", sch, err
		}
	}
	if in.LastReading != nil {
		sch.AnchorReading = in.LastReading
	}
	return *l, sch, nil
}

func nullable16(n int) *int16 {
	if n <= 0 {
		return nil
	}
	v := int16(n)
	return &v
}

func nullable64(n int64) *int64 {
	if n <= 0 {
		return nil
	}
	return &n
}

// AddSchedule adds a service schedule.
func (s *Service) AddSchedule(ctx context.Context, id uuid.UUID, version int32, in OwnedScheduleInput) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "schedule_added", func(tx pgx.Tx, uid uuid.UUID, x *itemRow) (map[string]any, error) {
		label, sch, err := s.scheduleValues(x, in)
		if err != nil {
			return nil, err
		}
		on, reading, err := owned.NextDue(sch)
		if err != nil {
			return nil, apperr.FieldError("body.every_months", "Choose every N months, every N km or hours, or both.")
		}
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from owned_item_service_schedules where item_id = $1 and removed_at is null`, x.ID).Scan(&n); err != nil {
			return nil, err
		}
		if n >= 10 {
			return nil, apperr.Rule("too_many_schedules", "An item can have up to 10 service schedules.", map[string]string{"limit": "10"})
		}
		sid := uuid.New()
		_, err = tx.Exec(ctx, `insert into owned_item_service_schedules (id, item_id, user_id, label, every_months, every_usage, anchor_on, anchor_reading,
			next_due_on, next_due_reading) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, sid, x.ID, uid, label, nullable16(in.EveryMonths),
			nullable64(in.EveryUsage), sch.AnchorOn, sch.AnchorReading, on, reading)
		return map[string]any{"schedule_id": sid}, err
	})
}

// UpdateSchedule changes a schedule's rule (the next due date and reading
// are recalculated from the last service).
func (s *Service) UpdateSchedule(ctx context.Context, id, scheduleID uuid.UUID, version int32, in OwnedScheduleInput) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "schedule_updated", func(tx pgx.Tx, _ uuid.UUID, x *itemRow) (map[string]any, error) {
		var cur *scheduleRow
		for i := range x.schedules {
			if x.schedules[i].id == scheduleID {
				cur = &x.schedules[i]
			}
		}
		if cur == nil {
			return nil, apperr.NotFound("schedule")
		}
		if in.LastServiceOn == "" {
			in.LastServiceOn = dateStr(cur.anchorOn)
		}
		if in.LastReading == nil {
			in.LastReading = cur.anchorRead
		}
		label, sch, err := s.scheduleValues(x, in)
		if err != nil {
			return nil, err
		}
		on, reading, err := owned.NextDue(sch)
		if err != nil {
			return nil, apperr.FieldError("body.every_months", "Choose every N months, every N km or hours, or both.")
		}
		_, err = tx.Exec(ctx, `update owned_item_service_schedules set label = $2, every_months = $3, every_usage = $4, anchor_on = $5, anchor_reading = $6,
			next_due_on = $7, next_due_reading = $8, version = version + 1 where id = $1`, scheduleID, label, nullable16(in.EveryMonths),
			nullable64(in.EveryUsage), sch.AnchorOn, sch.AnchorReading, on, reading)
		return map[string]any{"schedule_id": scheduleID}, err
	})
}

// RemoveSchedule stops a schedule (its past services stay).
func (s *Service) RemoveSchedule(ctx context.Context, id, scheduleID uuid.UUID, version int32) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "schedule_removed", func(tx pgx.Tx, _ uuid.UUID, x *itemRow) (map[string]any, error) {
		tag, err := tx.Exec(ctx, `update owned_item_service_schedules set removed_at = $3, version = version + 1
			where id = $1 and item_id = $2 and removed_at is null`, scheduleID, x.ID, s.now())
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, apperr.NotFound("schedule")
		}
		return map[string]any{"schedule_id": scheduleID}, nil
	})
}

// ---------------------------------------------------------------- services

// OwnedService is a service, repair, part replacement or cleaning.
type OwnedService struct {
	ID            uuid.UUID       `json:"id"`
	ScheduleID    *uuid.UUID      `json:"schedule_id,omitempty"`
	ServicedOn    string          `json:"serviced_on"`
	Kind          string          `json:"kind" enum:"scheduled_service,repair,part_replacement,cleaning"`
	Provider      *string         `json:"provider,omitempty"`
	Cost          *apitypes.Money `json:"cost,omitempty"`
	TransactionID *uuid.UUID      `json:"transaction_id,omitempty"`
	UnderWarranty bool            `json:"under_warranty"`
	Reading       *int64          `json:"reading,omitempty"`
	Notes         *string         `json:"notes,omitempty"`
	Voided        bool            `json:"voided" doc:"Voided entries count nowhere (kept for history)"`
	CreatedAt     time.Time       `json:"created_at"`
}

// OwnedServiceInput logs a service or repair.
type OwnedServiceInput struct {
	Version       int32      `json:"version" doc:"The item's version"`
	ScheduleID    *uuid.UUID `json:"schedule_id,omitempty" doc:"The schedule it fulfils: its next due date moves forward"`
	ServicedOn    string     `json:"serviced_on,omitempty" doc:"YYYY-MM-DD; default today"`
	Kind          string     `json:"kind" enum:"scheduled_service,repair,part_replacement,cleaning"`
	Provider      string     `json:"provider,omitempty" maxLength:"80"`
	Cost          string     `json:"cost,omitempty" doc:"In cost_currency (default the item's currency)"`
	CostCurrency  string     `json:"cost_currency,omitempty" pattern:"^([A-Z]{3})?$"`
	TransactionID *uuid.UUID `json:"transaction_id,omitempty" doc:"Link one of your expenses: its amount is the cost"`
	CreateExpense *struct {
		AccountID uuid.UUID `json:"account_id" doc:"One of your accounts in the cost currency"`
	} `json:"create_expense,omitempty" doc:"Record the cost as a new expense in this account"`
	UnderWarranty bool                 `json:"under_warranty,omitempty"`
	Reading       *int64               `json:"reading,omitempty" minimum:"0" doc:"Odometer or hours at the service (also recorded as a reading)"`
	Notes         string               `json:"notes,omitempty" maxLength:"1000"`
	Documents     []OwnedDocumentInput `json:"documents,omitempty" maxItems:"10" doc:"Job card and other papers"`
}

// AddService logs a service or repair (idempotent per key). With a
// schedule, its next due date (and reading) move forward.
func (s *Service) AddService(ctx context.Context, key string, id uuid.UUID, in OwnedServiceInput) (*OwnedItemDetail, bool, error) {
	return s.idem(ctx, key, "owned_items.service", struct {
		ID uuid.UUID
		In OwnedServiceInput
	}{id, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		x, err := s.lock(ctx, tx, uid, id, in.Version)
		if err != nil {
			return uuid.Nil, err
		}
		if owned.Terminal(x.Status) {
			return uuid.Nil, errEnded(x.Status)
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return uuid.Nil, err
		}
		today := s.today(u.Loc)
		on := today
		if in.ServicedOn != "" {
			if on, err = parseDate("body.serviced_on", in.ServicedOn); err != nil {
				return uuid.Nil, err
			}
			if on.After(today) {
				return uuid.Nil, apperr.FieldError("body.serviced_on", "The date cannot be in the future.")
			}
		}
		switch in.Kind {
		case "scheduled_service", "repair", "part_replacement", "cleaning":
		default:
			return uuid.Nil, apperr.FieldError("body.kind", "Choose scheduled_service, repair, part_replacement or cleaning.")
		}
		provider, err := cleanText("body.provider", in.Provider, 80)
		if err != nil {
			return uuid.Nil, err
		}
		notes, err := cleanText("body.notes", in.Notes, 1000)
		if err != nil {
			return uuid.Nil, err
		}
		var sch *scheduleRow
		if in.ScheduleID != nil {
			for i := range x.schedules {
				if x.schedules[i].id == *in.ScheduleID {
					sch = &x.schedules[i]
				}
			}
			if sch == nil {
				return uuid.Nil, apperr.FieldError("body.schedule_id", "Choose a schedule of this item.")
			}
		}
		var cost *int64
		var cur *string
		txID := in.TransactionID
		switch {
		case in.TransactionID != nil && in.CreateExpense != nil:
			return uuid.Nil, apperr.FieldError("body.create_expense", "Link an expense or create one, not both.")
		case in.TransactionID != nil:
			amt, c, err := expenseAmount(ctx, tx, uid, *in.TransactionID, "body.transaction_id")
			if err != nil {
				return uuid.Nil, err
			}
			cost, cur = &amt, &c
		case in.Cost != "":
			c := in.CostCurrency
			if c == "" {
				c = x.cur
			}
			if !currency.Valid(c) {
				return uuid.Nil, apperr.FieldError("body.cost_currency", "Unsupported currency.")
			}
			amt, err := finance.ParseSignedAmount("body.cost", in.Cost, c)
			if err != nil {
				return uuid.Nil, err
			}
			if amt < 0 {
				return uuid.Nil, apperr.FieldError("body.cost", "Amount cannot be negative.")
			}
			cost, cur = &amt, &c
			if in.CreateExpense != nil {
				if amt == 0 {
					return uuid.Nil, apperr.FieldError("body.cost", "A free service has no expense to record.")
				}
				desc := "Service: " + x.Name
				if in.Kind == "repair" {
					desc = "Repair: " + x.Name
				}
				name := ""
				if provider != nil {
					name = *provider
				}
				tid, err := s.Finance.CreateInTx(ctx, tx, uid, finance.TransactionInput{Type: "expense", AccountID: in.CreateExpense.AccountID,
					Amount: money.Format(amt, c), Currency: c, LocalDate: dateStr(on), CategoryID: x.CategoryID, MerchantName: name,
					Description: clip(desc, 500)}, "manual", nil)
				if err != nil {
					return uuid.Nil, err
				}
				txID = &tid
			}
		case in.CreateExpense != nil:
			return uuid.Nil, apperr.FieldError("body.cost", "Enter the cost to record it as an expense.")
		}
		sid := uuid.New()
		if _, err := tx.Exec(ctx, `insert into owned_item_services (id, item_id, user_id, schedule_id, serviced_on, kind, provider, cost_minor, cost_currency,
			transaction_id, under_warranty, reading, notes) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, sid, x.ID, uid, in.ScheduleID, on,
			in.Kind, provider, cost, cur, txID, in.UnderWarranty, in.Reading, notes); err != nil {
			return uuid.Nil, err
		}
		if in.Reading != nil {
			if err := s.insertReading(ctx, tx, uid, x, on, *in.Reading, "manual", nil); err != nil {
				return uuid.Nil, err
			}
		}
		if sch != nil {
			reading := in.Reading
			if reading == nil {
				reading = x.latestReading
			}
			next := owned.Advance(sch.domain(), on, reading)
			nOn, nRead, err := owned.NextDue(next)
			if err != nil {
				return uuid.Nil, err
			}
			if _, err := tx.Exec(ctx, `update owned_item_service_schedules set anchor_on = $2, anchor_reading = $3, next_due_on = $4, next_due_reading = $5,
				version = version + 1 where id = $1`, sch.id, next.AnchorOn, next.AnchorReading, nOn, nRead); err != nil {
				return uuid.Nil, err
			}
		}
		for i, d := range in.Documents {
			d.ServiceID = &sid
			if d.Kind == "" {
				d.Kind = "job_card"
			}
			if err := attachDocument(ctx, tx, uid, x.ID, d, "body.documents["+itoa(i)+"]"); err != nil {
				return uuid.Nil, err
			}
		}
		if err := bump(ctx, tx, x.ID); err != nil {
			return uuid.Nil, err
		}
		return x.ID, s.audit(ctx, tx, uid, x.ID, "service_logged", map[string]any{"service_id": sid, "kind": in.Kind})
	})
}

// VoidService voids a service entry (kept for history, counted nowhere;
// a linked expense is left as it is).
func (s *Service) VoidService(ctx context.Context, id, serviceID uuid.UUID, version int32) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "service_voided", func(tx pgx.Tx, _ uuid.UUID, x *itemRow) (map[string]any, error) {
		tag, err := tx.Exec(ctx, `update owned_item_services set voided_at = $3 where id = $1 and item_id = $2 and voided_at is null`, serviceID, x.ID, s.now())
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, apperr.NotFound("service")
		}
		return map[string]any{"service_id": serviceID}, nil
	})
}

// ---------------------------------------------------------------- usage

// OwnedUsageEntry is a reading or a check-in.
type OwnedUsageEntry struct {
	ID         uuid.UUID `json:"id"`
	Kind       string    `json:"kind" enum:"reading,check_in"`
	RecordedOn string    `json:"recorded_on"`
	Reading    *int64    `json:"reading,omitempty"`
	Source     string    `json:"source" enum:"manual,price_book" doc:"price_book: added by My Price Book fuel entries"`
	CreatedAt  time.Time `json:"created_at"`
}

// OwnedReadingInput logs a reading.
type OwnedReadingInput struct {
	Reading    int64  `json:"reading" minimum:"0" maximum:"100000000000" doc:"Odometer km or hours"`
	RecordedOn string `json:"recorded_on,omitempty" doc:"YYYY-MM-DD; default today"`
}

// OwnedCheckInInput logs a "Used it" check-in.
type OwnedCheckInInput struct {
	RecordedOn string `json:"recorded_on,omitempty" doc:"YYYY-MM-DD; default today"`
}

// UsageReading is a reading added by another feature (My Price Book fuel
// entries). SourceRef makes it idempotent: adding the same reference
// again adds nothing.
type UsageReading struct {
	ItemID     uuid.UUID
	Reading    int64
	RecordedOn time.Time
	Source     string // "price_book"
	SourceRef  uuid.UUID
}

// ErrUsageUnit refuses readings on an item whose usage unit is not set.
func errUsageUnit() error {
	return apperr.Rule("usage_unit_required", "Set how this item's usage is measured (km or hours) first.", nil)
}

func (s *Service) insertReading(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *itemRow, on time.Time, reading int64, source string, ref *uuid.UUID) error {
	if x.usageUnit == nil {
		return errUsageUnit()
	}
	if reading < 0 || reading > 100000000000 {
		return apperr.FieldError("body.reading", "Enter a reading between 0 and 100,000,000,000.")
	}
	_, err := tx.Exec(ctx, `insert into owned_item_usage (item_id, user_id, kind, recorded_on, reading, source, source_ref)
		values ($1,$2,'reading',$3,$4,$5,$6) on conflict (item_id, source, source_ref) where source_ref is not null do nothing`,
		x.ID, uid, on, reading, source, ref)
	return err
}

// AddReading logs a reading (idempotent per key).
func (s *Service) AddReading(ctx context.Context, key string, id uuid.UUID, in OwnedReadingInput) (*OwnedItemDetail, bool, error) {
	return s.idem(ctx, key, "owned_items.reading", struct {
		ID uuid.UUID
		In OwnedReadingInput
	}{id, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		x, err := s.load(ctx, tx, uid, id, true)
		if err != nil {
			return uuid.Nil, err
		}
		if owned.Terminal(x.Status) {
			return uuid.Nil, errEnded(x.Status)
		}
		on, err := s.usageDate(ctx, tx, uid, x, in.RecordedOn)
		if err != nil {
			return uuid.Nil, err
		}
		if err := s.insertReading(ctx, tx, uid, x, on, in.Reading, "manual", nil); err != nil {
			return uuid.Nil, err
		}
		return x.ID, bump(ctx, tx, x.ID)
	})
}

// CheckIn logs a "Used it" check-in (idempotent per key).
func (s *Service) CheckIn(ctx context.Context, key string, id uuid.UUID, in OwnedCheckInInput) (*OwnedItemDetail, bool, error) {
	return s.idem(ctx, key, "owned_items.check_in", struct {
		ID uuid.UUID
		In OwnedCheckInInput
	}{id, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		x, err := s.load(ctx, tx, uid, id, true)
		if err != nil {
			return uuid.Nil, err
		}
		if owned.Terminal(x.Status) {
			return uuid.Nil, errEnded(x.Status)
		}
		on, err := s.usageDate(ctx, tx, uid, x, in.RecordedOn)
		if err != nil {
			return uuid.Nil, err
		}
		if _, err := tx.Exec(ctx, `insert into owned_item_usage (item_id, user_id, kind, recorded_on) values ($1,$2,'check_in',$3)`, x.ID, uid, on); err != nil {
			return uuid.Nil, err
		}
		return x.ID, bump(ctx, tx, x.ID)
	})
}

func (s *Service) usageDate(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *itemRow, raw string) (time.Time, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return time.Time{}, err
	}
	today := s.today(u.Loc)
	if raw == "" {
		return today, nil
	}
	on, err := parseDate("body.recorded_on", raw)
	if err != nil {
		return on, err
	}
	if on.After(today) || on.Before(x.purchased) {
		return on, apperr.FieldError("body.recorded_on", "Choose a date between the purchase and today.")
	}
	return on, nil
}

// DeleteUsage removes a reading or check-in logged by mistake.
func (s *Service) DeleteUsage(ctx context.Context, id, usageID uuid.UUID, version int32) (*OwnedItemDetail, error) {
	return s.mutate(ctx, id, version, "usage_removed", func(tx pgx.Tx, _ uuid.UUID, x *itemRow) (map[string]any, error) {
		tag, err := tx.Exec(ctx, `delete from owned_item_usage where id = $1 and item_id = $2 and source = 'manual'`, usageID, x.ID)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, apperr.NotFound("usage entry")
		}
		return nil, nil
	})
}

// AddUsageReadingInTx adds a usage reading from another feature inside its
// transaction (My Price Book's fuel mode will call it for vehicles). The
// item must be the caller's, still in their life and measured in km or
// hours; a repeated SourceRef adds nothing (created false).
func (s *Service) AddUsageReadingInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in UsageReading) (created bool, err error) {
	if in.Source != "price_book" || in.SourceRef == uuid.Nil {
		return false, apperr.FieldError("source", "Readings from another feature need a source and its reference.")
	}
	x, err := s.load(ctx, tx, uid, in.ItemID, true)
	if err != nil {
		return false, err
	}
	if owned.Terminal(x.Status) {
		return false, errEnded(x.Status)
	}
	if x.usageUnit == nil {
		return false, errUsageUnit()
	}
	ref := in.SourceRef
	tag, err := tx.Exec(ctx, `insert into owned_item_usage (item_id, user_id, kind, recorded_on, reading, source, source_ref)
		values ($1,$2,'reading',$3,$4,$5,$6) on conflict (item_id, source, source_ref) where source_ref is not null do nothing`,
		x.ID, uid, owned.Day(in.RecordedOn), in.Reading, in.Source, ref)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	return true, bump(ctx, tx, x.ID)
}

// RemoveUsageReadingInTx removes a reading another feature added (My Price
// Book removes a fuel fill-up's odometer reading when the fill-up is
// deleted or its reading corrected). Only that feature's own reading with
// that reference goes; removing one that is not there does nothing.
func (s *Service) RemoveUsageReadingInTx(ctx context.Context, tx pgx.Tx, uid, itemID uuid.UUID, source string, ref uuid.UUID) error {
	if source != "price_book" || ref == uuid.Nil {
		return apperr.FieldError("source", "Readings from another feature need a source and its reference.")
	}
	tag, err := tx.Exec(ctx, `delete from owned_item_usage where item_id = $1 and user_id = $2 and source = $3 and source_ref = $4`,
		itemID, uid, source, ref)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return bump(ctx, tx, itemID)
}

// AddUsageReading is AddUsageReadingInTx in its own transaction, as the
// caller.
func (s *Service) AddUsageReading(ctx context.Context, in UsageReading) (bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return false, err
	}
	var created bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		created, err = s.AddUsageReadingInTx(ctx, tx, uid, in)
		return err
	})
	return created, database.MapError(err)
}

// ---------------------------------------------------------------- helpers

// mutate runs a versioned change on one of the caller's items (refused
// once the item's life has ended) and returns the fresh detail.
func (s *Service) mutate(ctx context.Context, id uuid.UUID, version int32, action string,
	fn func(tx pgx.Tx, uid uuid.UUID, x *itemRow) (map[string]any, error)) (*OwnedItemDetail, error) {
	return s.mutateLocked(ctx, id, version, action, false, fn)
}

// mutateLocked is mutate; with links it first takes the caller's
// accessory-link lock (lockAccessoryLinks), before the item's row lock, so
// two concurrent links wait for each other instead of deadlocking on the
// rows each one locks and the other's foreign key needs.
func (s *Service) mutateLocked(ctx context.Context, id uuid.UUID, version int32, action string, links bool,
	fn func(tx pgx.Tx, uid uuid.UUID, x *itemRow) (map[string]any, error)) (*OwnedItemDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *OwnedItemDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if links {
			if err := lockAccessoryLinks(ctx, tx, uid); err != nil {
				return err
			}
		}
		x, err := s.lock(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		if owned.Terminal(x.Status) {
			return errEnded(x.Status)
		}
		changes, err := fn(tx, uid, x)
		if err != nil {
			return err
		}
		if err := bump(ctx, tx, x.ID); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, uid, x.ID, action, changes); err != nil {
			return err
		}
		out, err = s.detail(ctx, tx, uid, x.ID)
		return err
	})
	return out, database.MapError(err)
}

// idem runs an idempotent create-like action and returns the item detail.
func (s *Service) idem(ctx context.Context, key, op string, req any, fn func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error)) (*OwnedItemDetail, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out OwnedItemDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, op, req, func() (OwnedItemDetail, error) {
			id, err := fn(tx, uid)
			if err != nil {
				return OwnedItemDetail{}, err
			}
			d, err := s.detail(ctx, tx, uid, id)
			if err != nil {
				return OwnedItemDetail{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func (s *Service) audit(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "owned_item", EntityID: &id, Action: action, Changes: changes})
}

func itoa(n int) string { return strconv.Itoa(n) }

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
