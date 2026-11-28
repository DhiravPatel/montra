package splitwiseimport

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/splitwise"
	"montra/backend/internal/groups"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// Confirm imports a draft (admins, versioned): every row becomes a group
// expense or a confirmed settlement in one transaction, or nothing does.
// It is refused while names are unmapped (422 splitwise_members_unmapped,
// params names: who to invite first), rates are missing (422
// splitwise_rate_required), the rebuilt balances differ from the Total
// balance row (422 splitwise_totals_mismatch), the file was imported
// already (409 splitwise_file_already_imported) or nothing is left to
// import (422 splitwise_nothing_to_import).
func (s *Service) Confirm(ctx context.Context, groupID, id uuid.UUID, in SplitwiseVersionInput) (*SplitwiseBatchDTO, error) {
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
		// One import into a group at a time: two batches of overlapping
		// exports must not both pass the fingerprint check.
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('splitwise_import:' || $1::text, 0))`, groupID); err != nil {
			return err
		}
		p, err := s.planDraft(ctx, tx, info, b)
		if err != nil {
			return err
		}
		switch {
		case p.dup != nil:
			return apperr.ConflictCode("splitwise_file_already_imported", "This file was already imported into the group; nothing new to import.",
				map[string]string{"batch_id": p.dup.String()})
		case len(p.unmapped) > 0:
			return apperr.Rule("splitwise_members_unmapped", "Map every Splitwise name to a group member first; invite anyone who isn't a member yet.",
				map[string]string{"names": strings.Join(p.unmapped, ", "), "count": strconv.Itoa(len(p.unmapped))})
		case len(p.plan.MissingRates) > 0:
			return apperr.Rule("splitwise_rate_required", "Enter a rate for each currency other than the group's.",
				map[string]string{"currencies": strings.Join(p.plan.MissingRates, ",")})
		case !p.plan.Balanced:
			return apperr.Rule("splitwise_totals_mismatch", "The rebuilt balances don't match the file's Total balance row, so nothing was imported.", nil)
		case len(p.plan.Records) == 0:
			return apperr.Rule("splitwise_nothing_to_import", "Every row of this file was already imported or skipped.", nil)
		}
		recs, err := p.records(info)
		if err != nil {
			return err
		}
		before, err := s.Groups.GroupBalanceNetsInTx(ctx, tx, groupID)
		if err != nil {
			return err
		}
		if _, err := s.Groups.ImportRecordsInTx(ctx, tx, uid, groupID, id, recs); err != nil {
			if database.IsUniqueViolation(err, "splitwise_import_rows_fingerprint_once") {
				return apperr.ConflictCode("splitwise_rows_already_imported", "Some of these rows were imported meanwhile; open the import again.", nil)
			}
			return err
		}
		// The acceptance check, in the same transaction: each member's group
		// balance moved by exactly their rebuilt net (the Total balance row
		// for a group-currency file), to the paisa, or nothing is kept.
		after, err := s.Groups.GroupBalanceNetsInTx(ctx, tx, groupID)
		if err != nil {
			return err
		}
		for m, want := range p.plan.GroupNets {
			member := p.d.mapping[p.d.file.Members[m]]
			if after[member]-before[member] != want {
				return apperr.Internal(nil)
			}
		}
		summary, err := json.Marshal(map[string]any{"preview": p.preview(info.Currency), "members": frozenMembers(p), "rates": frozenRates(p, info)})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update splitwise_import_batches set status = 'imported', parsed = null, summary = $2, expense_count = $3,
			payment_count = $4, skipped_count = $5, imported_count = $6, imported_by = $7, imported_at = now(), version = version + 1 where id = $1`,
			id, summary, p.plan.Expenses+p.plan.NetExpenses, p.plan.Payments, len(p.plan.Skipped), len(recs), uid); err != nil {
			if database.IsUniqueViolation(err, "splitwise_import_batches_file_once") {
				return apperr.ConflictCode("splitwise_file_already_imported", "This file was already imported into the group; nothing new to import.", nil)
			}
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

func frozenMembers(p *planned) []SplitwiseMemberMapDTO {
	out := []SplitwiseMemberMapDTO{}
	for _, n := range p.d.file.Members {
		m := SplitwiseMemberMapDTO{Name: n}
		if id, ok := p.d.mapping[n]; ok {
			m.UserID = &id
		}
		out = append(out, m)
	}
	return out
}

func frozenRates(p *planned, info *groups.ImportInfo) []SplitwiseRateDTO {
	out := []SplitwiseRateDTO{}
	for _, c := range p.d.foreignCurrencies(info.Currency) {
		rd := SplitwiseRateDTO{Currency: c}
		if r, ok := p.d.rates[c]; ok {
			rd.Rate = &r
		}
		out = append(out, rd)
	}
	return out
}

// records turns the plan into group records (members mapped to users).
func (p *planned) records(info *groups.ImportInfo) ([]groups.ImportedRecord, error) {
	f := p.d.file
	user := func(m int) uuid.UUID { return p.d.mapping[f.Members[m]] }
	allocs := func(in []splitwise.Alloc) []groups.ImportedAlloc {
		out := make([]groups.ImportedAlloc, len(in))
		for i, a := range in {
			out[i] = groups.ImportedAlloc{UserID: user(a.Member), Amount: a.Amount}
		}
		return out
	}
	out := make([]groups.ImportedRecord, 0, len(p.plan.Records))
	for _, r := range p.plan.Records {
		row := f.Rows[r.Row]
		date, err := time.Parse("2006-01-02", r.Date)
		if err != nil {
			return nil, err
		}
		rec := groups.ImportedRecord{RowNumber: row.Line, Fingerprint: row.Fingerprint, Kind: r.Kind}
		orig, _ := splitwise.Reconstruct(f, r.Row) // the row in its own currency (for the notes)
		if r.Kind == splitwise.RecordPayment {
			note := "Imported from Splitwise"
			if r.OriginalCurrency != "" {
				note += ": " + money.Format(r.OriginalAmount, r.OriginalCurrency) + " " + r.OriginalCurrency + " at " + r.Rate + " " +
					info.Currency + " per " + r.OriginalCurrency
			}
			rec.Settlement = &groups.ImportedSettlement{Payer: user(r.From), Payee: user(r.To), Amount: r.Amount, Date: date, Note: note}
		} else {
			e := &groups.ImportedExpense{Description: r.Description, CategoryKey: r.CategoryKey, Date: date, Amount: r.Amount,
				Payers: allocs(r.Payers), Shares: allocs(r.Shares), Notes: "Imported from Splitwise."}
			if r.OriginalCurrency != "" {
				e.OriginalAmount, e.OriginalCurrency, e.FXRate = r.OriginalAmount, r.OriginalCurrency, r.Rate
			}
			if r.Kind == splitwise.RecordNetExpense {
				e.Notes = "Imported (net) from Splitwise: each payer paid their net for this row. Full cost: " +
					money.Format(orig.Cost, orig.Currency) + " " + orig.Currency + "."
			}
			rec.Expense = e
		}
		out = append(out, rec)
	}
	return out, nil
}

// Undo removes an imported batch (admins, versioned) while no member has
// changed any of its records (409 splitwise_import_changed, params reason).
func (s *Service) Undo(ctx context.Context, groupID, id uuid.UUID, in SplitwiseVersionInput) (*SplitwiseBatchDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *SplitwiseBatchDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		info, err := s.Groups.ImportInfoInTx(ctx, tx, groupID)
		if err != nil {
			return err
		}
		if err := requireAdmin(info); err != nil {
			return err
		}
		b, err := loadBatch(ctx, tx, groupID, id, true)
		if err != nil {
			return err
		}
		if err := requireActive(info); err != nil {
			return err
		}
		if b.status != "imported" {
			return apperr.ConflictCode("splitwise_import_not_imported", "Only an imported batch can be undone.", nil)
		}
		if b.version != in.Version {
			return apperr.VersionConflict()
		}
		if _, err := s.Groups.UndoImportInTx(ctx, tx, uid, groupID, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update splitwise_import_batches set status = 'undone', undone_by = $2, undone_at = now(), version = version + 1
			where id = $1`, id, uid); err != nil {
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
