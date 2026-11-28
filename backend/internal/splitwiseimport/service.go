// Package splitwiseimport implements Import from Splitwise (docs/
// WAVE3_FEATURES.md §7, docs/FEATURES.md §3.46, ADR-063): a group admin
// uploads a Splitwise group export (purpose splitwise_import, through the
// usual file pipeline and malware scan), maps each Splitwise name to a
// current member, checks the preview (every member's rebuilt balance must
// equal the file's Total balance row) and confirms. The rows are written by
// the groups package as ordinary exact-split expenses and confirmed
// settlements in one transaction, with one activity entry for the batch.
// The file hash and a fingerprint per row keep the same file, or the same
// rows, from being imported twice; undo removes the whole batch until any
// member changes one of its records.
package splitwiseimport

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/splitwise"
	"montra/backend/internal/files"
	"montra/backend/internal/groups"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// Purpose is the upload purpose of a Splitwise export.
const Purpose = "splitwise_import"

// Service implements Import from Splitwise.
type Service struct {
	DB     *database.DB
	Groups *groups.Service
	Files  *files.Service
}

func limits() splitwise.Limits {
	l := splitwise.DefaultLimits
	l.MaxRows = caps.SplitwiseImportRows
	return l
}

// SplitwiseCreateInput starts an import from an uploaded export.
type SplitwiseCreateInput struct {
	FileID uuid.UUID `json:"file_id" doc:"A ready file you uploaded with purpose splitwise_import (CSV, at most 10 MB)"`
}

// SplitwiseUpdateInput changes a draft's member mapping and rates (versioned).
type SplitwiseUpdateInput struct {
	Members map[string]string `json:"members,omitempty" doc:"Splitwise name (as in the file header) → the user ID of the current member it is; an empty string clears a mapping. Names not sent keep theirs"`
	Rates   map[string]string `json:"rates,omitempty" doc:"Currency → rate in group-currency units per unit (exact decimal, up to 12 places), entered once per currency other than the group's; an empty string clears it. The rate is kept and shown on every converted record"`
	Version int32             `json:"version" minimum:"1" doc:"Current version (409 VERSION_CONFLICT when stale)"`
}

// SplitwiseVersionInput confirms, undoes or discards a batch.
type SplitwiseVersionInput struct {
	Version int32 `json:"version" minimum:"1"`
}

// SplitwiseMemberMapDTO is one Splitwise name and the member it maps to.
type SplitwiseMemberMapDTO struct {
	Name      string     `json:"name" doc:"As written in the file header"`
	UserID    *uuid.UUID `json:"user_id,omitempty" doc:"The group member it maps to; absent while unmapped"`
	Suggested bool       `json:"suggested" doc:"Montra suggested this member because the display name is exactly the same (ignoring case and spaces)"`
}

// SplitwiseRateDTO is a currency of the file other than the group's.
type SplitwiseRateDTO struct {
	Currency string  `json:"currency"`
	Rate     *string `json:"rate,omitempty" doc:"Group-currency units per unit, as entered; absent until entered"`
}

// SplitwiseMemberCheckDTO compares one member's rebuilt balance with the file.
type SplitwiseMemberCheckDTO struct {
	Name       string         `json:"name"`
	UserID     *uuid.UUID     `json:"user_id,omitempty"`
	Imported   apitypes.Money `json:"imported" doc:"Σ of the member's nets over every usable row (rows imported before included)"`
	FileTotal  apitypes.Money `json:"file_total" doc:"The file's Total balance row"`
	Difference apitypes.Money `json:"difference" doc:"imported − file_total (zero when equal)"`
	Equal      bool           `json:"equal"`
}

// SplitwiseCurrencyCheckDTO is the comparison in one currency.
type SplitwiseCurrencyCheckDTO struct {
	Currency     string                    `json:"currency"`
	Equal        bool                      `json:"equal"`
	MissingTotal bool                      `json:"missing_total" doc:"Rows in this currency but no Total balance row for it"`
	Members      []SplitwiseMemberCheckDTO `json:"members"`
}

// SplitwiseMemberChangeDTO is how much a member's group balance changes.
type SplitwiseMemberChangeDTO struct {
	Name   string         `json:"name"`
	UserID *uuid.UUID     `json:"user_id,omitempty"`
	Change apitypes.Money `json:"change" doc:"In the group currency (rows in other currencies converted at the rates entered); positive: they will be owed more"`
}

// SplitwiseSkippedRowDTO is a row that will not be imported.
type SplitwiseSkippedRowDTO struct {
	Line        int    `json:"line" doc:"Record number in the file (the header is 1)"`
	Description string `json:"description" doc:"As in the file"`
	Reason      string `json:"reason" enum:"zero_row,unknown_currency,invalid_date,invalid_amount,unbalanced,payment_shape,malformed_row,converted_too_small"`
}

// SplitwisePreviewDTO is what confirming would do.
type SplitwisePreviewDTO struct {
	GroupCurrency   string                      `json:"group_currency"`
	Expenses        int                         `json:"expenses" doc:"Rows that become an expense paid by one member for the full cost"`
	NetExpenses     int                         `json:"net_expenses" doc:"Rows that become a balance-preserving entry labelled \"imported (net)\" (several payers): the full cost goes in the notes"`
	Payments        int                         `json:"payments" doc:"Rows that become confirmed settlements"`
	AlreadyImported int                         `json:"already_imported" doc:"Rows of this file already imported into the group (skipped; they still count in the comparison)"`
	DateFrom        *string                     `json:"date_from,omitempty"`
	DateTo          *string                     `json:"date_to,omitempty"`
	Currencies      []string                    `json:"currencies" doc:"Currencies of the rows to import"`
	Checks          []SplitwiseCurrencyCheckDTO `json:"checks" doc:"Per currency, every member's rebuilt balance against the Total balance row; all must be equal to continue"`
	GroupChange     []SplitwiseMemberChangeDTO  `json:"group_change" doc:"Each member's change to their group balance once imported"`
	Skipped         []SplitwiseSkippedRowDTO    `json:"skipped" doc:"Rows that will not be imported, with a reason (at most 200 listed)"`
	SkippedCount    int                         `json:"skipped_count"`
	Balanced        bool                        `json:"balanced" doc:"Every check is equal"`
}

// SplitwiseBatchDTO is an import batch.
type SplitwiseBatchDTO struct {
	ID            uuid.UUID               `json:"id"`
	GroupID       uuid.UUID               `json:"group_id"`
	Status        string                  `json:"status" enum:"draft,imported,undone,discarded"`
	FileName      *string                 `json:"file_name,omitempty"`
	ParserVersion string                  `json:"parser_version"`
	CreatedBy     *uuid.UUID              `json:"created_by,omitempty"`
	CreatedAt     time.Time               `json:"created_at"`
	Members       []SplitwiseMemberMapDTO `json:"members" doc:"The file's members in header order"`
	Unmapped      []string                `json:"unmapped" doc:"Names not mapped yet; invite them to the group first if they are not members"`
	Rates         []SplitwiseRateDTO      `json:"rates" doc:"Currencies of the file other than the group's"`
	Preview       SplitwisePreviewDTO     `json:"preview" doc:"Live while a draft; frozen at import time afterwards"`
	DuplicateOf   *uuid.UUID              `json:"duplicate_of,omitempty" doc:"An imported batch of the same file in this group (nothing would be imported)"`
	Blockers      []string                `json:"blockers" enum:"not_admin,group_archived,already_imported,members_unmapped,rate_required,totals_mismatch,nothing_to_import" doc:"Why confirm would be refused now (empty: it may go ahead)"`
	ImportedCount int                     `json:"imported_count"`
	ImportedAt    *time.Time              `json:"imported_at,omitempty"`
	ImportedBy    *uuid.UUID              `json:"imported_by,omitempty"`
	UndoneAt      *time.Time              `json:"undone_at,omitempty"`
	UndoneBy      *uuid.UUID              `json:"undone_by,omitempty"`
	CanUndo       bool                    `json:"can_undo" doc:"An admin may undo it now: imported and no member changed any of its records"`
	UndoBlocked   *string                 `json:"undo_blocked,omitempty" enum:"expense_changed,settlement_changed,commented,disputed,personal_record" doc:"Why undo is no longer available (admins only)"`
	Version       int32                   `json:"version"`
}

// SplitwiseBatchSummaryDTO is a batch in the import history.
type SplitwiseBatchSummaryDTO struct {
	ID            uuid.UUID  `json:"id"`
	Status        string     `json:"status" enum:"draft,imported,undone,discarded"`
	FileName      *string    `json:"file_name,omitempty"`
	CreatedBy     *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	Expenses      int        `json:"expenses"`
	Payments      int        `json:"payments"`
	Skipped       int        `json:"skipped"`
	ImportedCount int        `json:"imported_count"`
	ImportedAt    *time.Time `json:"imported_at,omitempty"`
	UndoneAt      *time.Time `json:"undone_at,omitempty"`
	CanUndo       bool       `json:"can_undo"`
	UndoBlocked   *string    `json:"undo_blocked,omitempty" enum:"expense_changed,settlement_changed,commented,disputed,personal_record"`
	Version       int32      `json:"version"`
}

type batchRow struct {
	id, groupID           uuid.UUID
	createdBy, fileID     *uuid.UUID
	fileName              *string
	sha, parser, status   string
	parsed                []byte
	memberMap, rates, sum []byte
	expenses, payments    int
	skipped, imported     int
	importedBy, undoneBy  *uuid.UUID
	importedAt, undoneAt  *time.Time
	version               int32
	createdAt             time.Time
}

const batchCols = `id, group_id, created_by, file_id, file_name, file_sha256, parser_version, status, parsed, member_map, rates, summary,
	expense_count, payment_count, skipped_count, imported_count, imported_by, imported_at, undone_by, undone_at, version, created_at`

func scanBatch(r pgx.Row) (*batchRow, error) {
	var b batchRow
	err := r.Scan(&b.id, &b.groupID, &b.createdBy, &b.fileID, &b.fileName, &b.sha, &b.parser, &b.status, &b.parsed, &b.memberMap, &b.rates,
		&b.sum, &b.expenses, &b.payments, &b.skipped, &b.imported, &b.importedBy, &b.importedAt, &b.undoneBy, &b.undoneAt, &b.version, &b.createdAt)
	return &b, err
}

func loadBatch(ctx context.Context, tx pgx.Tx, groupID, id uuid.UUID, lock bool) (*batchRow, error) {
	q := `select ` + batchCols + ` from splitwise_import_batches where id = $1 and group_id = $2`
	if lock {
		q += ` for update`
	}
	b, err := scanBatch(tx.QueryRow(ctx, q, id, groupID))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("splitwise import")
	}
	return b, err
}

// draft is a draft batch decoded for planning.
type draft struct {
	file    *splitwise.File
	mapping map[string]uuid.UUID
	rates   map[string]string
}

func decodeDraft(b *batchRow) (*draft, error) {
	d := &draft{file: &splitwise.File{}, mapping: map[string]uuid.UUID{}, rates: map[string]string{}}
	if err := json.Unmarshal(b.parsed, d.file); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b.memberMap, &d.mapping); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b.rates, &d.rates); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *draft) ratValues() map[string]*big.Rat {
	out := map[string]*big.Rat{}
	for c, r := range d.rates {
		if v, err := money.ParseRate(r); err == nil {
			out[c] = v
		}
	}
	return out
}

// foreignCurrencies are the file's currencies other than the group's.
func (d *draft) foreignCurrencies(groupCur string) []string {
	seen := map[string]bool{}
	for _, r := range d.file.Rows {
		if r.Skip == "" && r.Currency != groupCur {
			seen[r.Currency] = true
		}
	}
	for _, t := range d.file.Totals {
		if t.Currency != groupCur && !allZero(t.Nets) {
			seen[t.Currency] = true
		}
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

func allZero(v []int64) bool {
	for _, x := range v {
		if x != 0 {
			return false
		}
	}
	return true
}

func activeFingerprints(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `select fingerprint from splitwise_import_rows where group_id = $1 and active`, groupID)
	if err != nil {
		return nil, err
	}
	fps, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(fps))
	for _, f := range fps {
		out[f] = true
	}
	return out, nil
}

func duplicateOf(ctx context.Context, tx pgx.Tx, groupID uuid.UUID, sha string, self uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `select id from splitwise_import_batches where group_id = $1 and file_sha256 = $2 and status = 'imported' and id <> $3
		limit 1`, groupID, sha, self).Scan(&id)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// planned is a draft's plan with what blocks it.
type planned struct {
	d        *draft
	plan     splitwise.Plan
	dup      *uuid.UUID
	blockers []string
	unmapped []string
}

func (s *Service) planDraft(ctx context.Context, tx pgx.Tx, info *groups.ImportInfo, b *batchRow) (*planned, error) {
	d, err := decodeDraft(b)
	if err != nil {
		return nil, err
	}
	already, err := activeFingerprints(ctx, tx, info.ID)
	if err != nil {
		return nil, err
	}
	p := &planned{d: d, plan: splitwise.BuildPlan(d.file, info.Currency, d.ratValues(), already)}
	if p.dup, err = duplicateOf(ctx, tx, info.ID, b.sha, b.id); err != nil {
		return nil, err
	}
	active := map[uuid.UUID]bool{}
	for _, m := range info.Members {
		if m.Status == "active" {
			active[m.UserID] = true
		}
	}
	for _, n := range d.file.Members {
		if id, ok := d.mapping[n]; !ok || !active[id] {
			p.unmapped = append(p.unmapped, n)
		}
	}
	add := func(cond bool, code string) {
		if cond {
			p.blockers = append(p.blockers, code)
		}
	}
	add(!info.Admin, "not_admin")
	add(!info.Active, "group_archived")
	add(p.dup != nil, "already_imported")
	add(len(p.unmapped) > 0, "members_unmapped")
	add(len(p.plan.MissingRates) > 0, "rate_required")
	add(!p.plan.Balanced, "totals_mismatch")
	add(len(p.plan.Records) == 0, "nothing_to_import")
	return p, nil
}

func (p *planned) preview(groupCur string) SplitwisePreviewDTO {
	f, plan := p.d.file, p.plan
	uidOf := func(m int) *uuid.UUID {
		if id, ok := p.d.mapping[f.Members[m]]; ok {
			return &id
		}
		return nil
	}
	out := SplitwisePreviewDTO{GroupCurrency: groupCur, Expenses: plan.Expenses, NetExpenses: plan.NetExpenses, Payments: plan.Payments,
		AlreadyImported: len(plan.Already), Currencies: append([]string{}, plan.Currencies...), Balanced: plan.Balanced,
		Checks: []SplitwiseCurrencyCheckDTO{}, GroupChange: []SplitwiseMemberChangeDTO{}, Skipped: []SplitwiseSkippedRowDTO{}, SkippedCount: len(plan.Skipped)}
	if plan.DateFrom != "" {
		from, to := plan.DateFrom, plan.DateTo
		out.DateFrom, out.DateTo = &from, &to
	}
	for _, c := range plan.Checks {
		cd := SplitwiseCurrencyCheckDTO{Currency: c.Currency, Equal: c.Equal, MissingTotal: c.MissingTotal}
		for _, m := range c.Members {
			cd.Members = append(cd.Members, SplitwiseMemberCheckDTO{Name: f.Members[m.Member], UserID: uidOf(m.Member), Imported: apitypes.M(m.Imported, c.Currency),
				FileTotal: apitypes.M(m.FileTotal, c.Currency), Difference: apitypes.M(m.Imported-m.FileTotal, c.Currency), Equal: m.Equal})
		}
		out.Checks = append(out.Checks, cd)
	}
	for m, n := range plan.GroupNets {
		out.GroupChange = append(out.GroupChange, SplitwiseMemberChangeDTO{Name: f.Members[m], UserID: uidOf(m), Change: apitypes.M(n, groupCur)})
	}
	for i, sk := range plan.Skipped {
		if i == 200 {
			break
		}
		out.Skipped = append(out.Skipped, SplitwiseSkippedRowDTO{Line: sk.Line, Description: f.Rows[sk.Row].Description, Reason: sk.Reason})
	}
	return out
}

// toDTO renders a batch for a member of its group.
func (s *Service) toDTO(ctx context.Context, tx pgx.Tx, info *groups.ImportInfo, b *batchRow) (*SplitwiseBatchDTO, error) {
	out := &SplitwiseBatchDTO{ID: b.id, GroupID: b.groupID, Status: b.status, FileName: b.fileName, ParserVersion: b.parser, CreatedBy: b.createdBy,
		CreatedAt: b.createdAt, Members: []SplitwiseMemberMapDTO{}, Unmapped: []string{}, Rates: []SplitwiseRateDTO{}, Blockers: []string{},
		ImportedCount: b.imported, ImportedAt: b.importedAt, ImportedBy: b.importedBy, UndoneAt: b.undoneAt, UndoneBy: b.undoneBy, Version: b.version}
	if b.status == "draft" {
		p, err := s.planDraft(ctx, tx, info, b)
		if err != nil {
			return nil, err
		}
		cands := suggestions(info, p.d.file.Members)
		for _, n := range p.d.file.Members {
			m := SplitwiseMemberMapDTO{Name: n}
			if id, ok := p.d.mapping[n]; ok {
				m.UserID = &id
				m.Suggested = cands[n] == id.String()
			}
			out.Members = append(out.Members, m)
		}
		out.Unmapped = append(out.Unmapped, p.unmapped...)
		for _, c := range p.d.foreignCurrencies(info.Currency) {
			rd := SplitwiseRateDTO{Currency: c}
			if r, ok := p.d.rates[c]; ok {
				rd.Rate = &r
			}
			out.Rates = append(out.Rates, rd)
		}
		out.Preview, out.DuplicateOf, out.Blockers = p.preview(info.Currency), p.dup, append(out.Blockers, p.blockers...)
		return out, nil
	}
	var frozen struct {
		Preview SplitwisePreviewDTO     `json:"preview"`
		Members []SplitwiseMemberMapDTO `json:"members"`
		Rates   []SplitwiseRateDTO      `json:"rates"`
	}
	if len(b.sum) > 2 {
		if err := json.Unmarshal(b.sum, &frozen); err != nil {
			return nil, err
		}
	}
	out.Preview = frozen.Preview
	if frozen.Members != nil {
		out.Members = frozen.Members
	}
	if frozen.Rates != nil {
		out.Rates = frozen.Rates
	}
	nilSlices(&out.Preview)
	if b.status == "imported" && info.Admin {
		reason, err := groups.ImportChangeInTx(ctx, tx, b.id)
		if err != nil {
			return nil, err
		}
		out.CanUndo = reason == "" && info.Active
		if reason != "" {
			out.UndoBlocked = &reason
		}
	}
	return out, nil
}

func nilSlices(p *SplitwisePreviewDTO) {
	if p.Currencies == nil {
		p.Currencies = []string{}
	}
	if p.Checks == nil {
		p.Checks = []SplitwiseCurrencyCheckDTO{}
	}
	if p.GroupChange == nil {
		p.GroupChange = []SplitwiseMemberChangeDTO{}
	}
	if p.Skipped == nil {
		p.Skipped = []SplitwiseSkippedRowDTO{}
	}
}

// suggestions maps Splitwise names to the current member with exactly the
// same display name (domain/splitwise.SuggestMapping).
func suggestions(info *groups.ImportInfo, names []string) map[string]string {
	var cands []splitwise.Candidate
	for _, m := range info.Members {
		if m.Status == "active" {
			cands = append(cands, splitwise.Candidate{ID: m.UserID.String(), DisplayName: m.DisplayName})
		}
	}
	return splitwise.SuggestMapping(names, cands)
}

func requireAdmin(info *groups.ImportInfo) error {
	if !info.Admin {
		return apperr.Forbidden()
	}
	return nil
}

func requireActive(info *groups.ImportInfo) error {
	if !info.Active {
		return apperr.ConflictCode("group_archived", "This group is archived; restore it to make changes.", nil)
	}
	return nil
}

func notDraft() error {
	return apperr.ConflictCode("splitwise_import_not_draft", "This import was already confirmed or discarded.", nil)
}

// Create reads an uploaded export into a draft (admins; idempotent).
func (s *Service) Create(ctx context.Context, key string, groupID uuid.UUID, in SplitwiseCreateInput) (*SplitwiseBatchDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out SplitwiseBatchDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "splitwise_import.create", struct {
			Group uuid.UUID
			In    SplitwiseCreateInput
		}{groupID, in}, func() (SplitwiseBatchDTO, error) {
			x, err := s.create(ctx, tx, uid, groupID, in)
			if err != nil {
				return SplitwiseBatchDTO{}, err
			}
			return *x, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func (s *Service) create(ctx context.Context, tx pgx.Tx, uid, groupID uuid.UUID, in SplitwiseCreateInput) (*SplitwiseBatchDTO, error) {
	info, err := s.Groups.ImportInfoInTx(ctx, tx, groupID)
	if err != nil {
		return nil, err
	}
	if err := requireAdmin(info); err != nil {
		return nil, err
	}
	if err := requireActive(info); err != nil {
		return nil, err
	}
	if err := caps.Daily(ctx, tx, uid, "Splitwise imports",
		`select created_at from splitwise_import_batches where created_by = $1 and created_at > now() - interval '1 day'`, caps.SplitwiseUploadsPerDay); err != nil {
		return nil, err
	}
	f, err := files.Get(ctx, tx, in.FileID)
	if err != nil || f.OwnerID != uid || f.Purpose != Purpose {
		return nil, apperr.FieldError("body.file_id", "Upload the Splitwise export first (purpose splitwise_import).")
	}
	if err := filescan.Gate(ctx, tx, in.FileID); err != nil {
		return nil, err // still being checked, or blocked as malware
	}
	if f.Status != "ready" {
		return nil, apperr.Conflict("The upload is not complete yet.")
	}
	lim := limits()
	data, _, err := s.Files.ReadOwned(ctx, tx, in.FileID, uid, Purpose, int64(lim.MaxBytes))
	if err != nil {
		return nil, err
	}
	parsed, err := splitwise.Parse(data, lim)
	if err != nil {
		var pe *splitwise.Error
		if errors.As(err, &pe) {
			params := map[string]string{"reason": pe.Code}
			for k, v := range pe.Params {
				params[k] = v
			}
			return nil, apperr.Rule("splitwise_file_invalid", "This file can't be imported: "+pe.Message, params)
		}
		return nil, err
	}
	raw, err := json.Marshal(parsed)
	if err != nil {
		return nil, err
	}
	mapping := map[string]string{}
	for n, id := range suggestions(info, parsed.Members) {
		mapping[n] = id
	}
	mm, err := json.Marshal(mapping)
	if err != nil {
		return nil, err
	}
	id := uuid.New()
	plan := splitwise.BuildPlan(parsed, info.Currency, nil, nil)
	if _, err := tx.Exec(ctx, `insert into splitwise_import_batches (id, group_id, created_by, file_id, file_name, file_sha256, parser_version,
		parsed, member_map, expense_count, payment_count, skipped_count) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		id, groupID, uid, in.FileID, fileName(f.OriginalFilename), splitwise.FileHash(data), parsed.Version, raw, mm,
		plan.Expenses+plan.NetExpenses, plan.Payments, len(plan.Skipped)); err != nil {
		return nil, err
	}
	gid := groupID
	if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, GroupID: &gid, EntityType: "splitwise_import", EntityID: &id,
		Action: "created", Changes: map[string]any{"rows": len(parsed.Rows), "members": len(parsed.Members)}}); err != nil {
		return nil, err
	}
	b, err := loadBatch(ctx, tx, groupID, id, false)
	if err != nil {
		return nil, err
	}
	return s.toDTO(ctx, tx, info, b)
}

func fileName(n *string) *string {
	if n == nil {
		return nil
	}
	v := strings.TrimSpace(*n)
	if r := []rune(v); len(r) > 255 {
		v = string(r[:255])
	}
	return &v
}

// Get returns one batch (members of the group; others get 404).
func (s *Service) Get(ctx context.Context, groupID, id uuid.UUID) (*SplitwiseBatchDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *SplitwiseBatchDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		info, err := s.Groups.ImportInfoInTx(ctx, tx, groupID)
		if err != nil {
			return err
		}
		b, err := loadBatch(ctx, tx, groupID, id, false)
		if err != nil {
			return err
		}
		out, err = s.toDTO(ctx, tx, info, b)
		return err
	})
	return out, database.MapError(err)
}

// List returns the group's import history, newest first (members).
func (s *Service) List(ctx context.Context, groupID uuid.UUID) ([]SplitwiseBatchSummaryDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []SplitwiseBatchSummaryDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		info, err := s.Groups.ImportInfoInTx(ctx, tx, groupID)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select id, status, file_name, created_by, created_at, expense_count, payment_count, skipped_count, imported_count,
			imported_at, undone_at, version from splitwise_import_batches where group_id = $1 order by created_at desc, id desc limit 100`, groupID)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (SplitwiseBatchSummaryDTO, error) {
			var x SplitwiseBatchSummaryDTO
			err := r.Scan(&x.ID, &x.Status, &x.FileName, &x.CreatedBy, &x.CreatedAt, &x.Expenses, &x.Payments, &x.Skipped, &x.ImportedCount,
				&x.ImportedAt, &x.UndoneAt, &x.Version)
			return x, err
		})
		if err != nil {
			return err
		}
		for i := range list {
			if list[i].Status == "imported" && info.Admin {
				reason, err := groups.ImportChangeInTx(ctx, tx, list[i].ID)
				if err != nil {
					return err
				}
				list[i].CanUndo = reason == "" && info.Active
				if reason != "" {
					list[i].UndoBlocked = &reason
				}
			}
		}
		out = list
		return nil
	})
	return out, database.MapError(err)
}

// Update changes a draft's mapping and rates (admins, versioned).
func (s *Service) Update(ctx context.Context, groupID, id uuid.UUID, in SplitwiseUpdateInput) (*SplitwiseBatchDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *SplitwiseBatchDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		info, b, err := s.lockDraft(ctx, tx, groupID, id, in.Version)
		if err != nil {
			return err
		}
		d, err := decodeDraft(b)
		if err != nil {
			return err
		}
		active := map[uuid.UUID]bool{}
		for _, m := range info.Members {
			if m.Status == "active" {
				active[m.UserID] = true
			}
		}
		names := map[string]bool{}
		for _, n := range d.file.Members {
			names[n] = true
		}
		for n, u := range in.Members {
			if !names[n] {
				return apperr.FieldCode("body.members", "splitwise_name_unknown", "\""+n+"\" is not a member column of this file.", map[string]string{"name": n})
			}
			if strings.TrimSpace(u) == "" {
				delete(d.mapping, n)
				continue
			}
			id, err := uuid.Parse(strings.TrimSpace(u))
			if err != nil || !active[id] {
				return apperr.FieldCode("body.members", "splitwise_member_not_active", "Map \""+n+"\" to a current member of the group (invite them first).",
					map[string]string{"name": n})
			}
			d.mapping[n] = id
		}
		used := map[uuid.UUID]string{}
		for n, u := range d.mapping {
			if other, dup := used[u]; dup {
				return apperr.FieldCode("body.members", "splitwise_member_twice", "\""+n+"\" and \""+other+"\" can't both be the same member.",
					map[string]string{"name": n, "other": other})
			}
			used[u] = n
		}
		foreign := map[string]bool{}
		for _, c := range d.foreignCurrencies(info.Currency) {
			foreign[c] = true
		}
		for c, r := range in.Rates {
			if !foreign[c] {
				return apperr.FieldCode("body.rates", "splitwise_rate_currency", c+" is not a currency of this file other than the group's.",
					map[string]string{"currency": c})
			}
			if strings.TrimSpace(r) == "" {
				delete(d.rates, c)
				continue
			}
			v, err := money.ParseRate(strings.TrimSpace(r))
			if err != nil {
				return apperr.FieldCode("body.rates", "splitwise_rate_invalid", "Enter a positive exact rate for "+c+".", map[string]string{"currency": c})
			}
			d.rates[c] = money.FormatRate(v)
		}
		mm, err := json.Marshal(d.mapping)
		if err != nil {
			return err
		}
		rr, err := json.Marshal(d.rates)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update splitwise_import_batches set member_map = $2, rates = $3, version = version + 1 where id = $1`,
			id, mm, rr); err != nil {
			return err
		}
		if b, err = loadBatch(ctx, tx, groupID, id, false); err != nil {
			return err
		}
		out, err = s.toDTO(ctx, tx, info, b)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) lockDraft(ctx context.Context, tx pgx.Tx, groupID, id uuid.UUID, version int32) (*groups.ImportInfo, *batchRow, error) {
	info, err := s.Groups.ImportInfoInTx(ctx, tx, groupID)
	if err != nil {
		return nil, nil, err
	}
	// Admins first: a FOR UPDATE read sees only rows the caller may update.
	if err := requireAdmin(info); err != nil {
		return nil, nil, err
	}
	b, err := loadBatch(ctx, tx, groupID, id, true)
	if err != nil {
		return nil, nil, err
	}
	if err := requireActive(info); err != nil {
		return nil, nil, err
	}
	if b.status != "draft" {
		return nil, nil, notDraft()
	}
	if b.version != version {
		return nil, nil, apperr.VersionConflict()
	}
	return info, b, nil
}

// Discard drops a draft (admins, versioned).
func (s *Service) Discard(ctx context.Context, groupID, id uuid.UUID, in SplitwiseVersionInput) (*SplitwiseBatchDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *SplitwiseBatchDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		info, _, err := s.lockDraft(ctx, tx, groupID, id, in.Version)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update splitwise_import_batches set status = 'discarded', parsed = null, version = version + 1 where id = $1`,
			id); err != nil {
			return err
		}
		gid := groupID
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, GroupID: &gid, EntityType: "splitwise_import", EntityID: &id,
			Action: "discarded"}); err != nil {
			return err
		}
		b, err := loadBatch(ctx, tx, groupID, id, false)
		if err != nil {
			return err
		}
		out, err = s.toDTO(ctx, tx, info, b)
		return err
	})
	return out, database.MapError(err)
}
