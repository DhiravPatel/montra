package groups

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
)

// Records imported from another app (Import from Splitwise, docs/
// WAVE3_FEATURES.md §7, ADR-063). An importer rebuilds each row as an
// exact-split group expense or a confirmed settlement and writes the batch
// here, in the caller's transaction, into the same tables as any other
// expense or settlement (payers, shares, a first revision), so balances,
// simplified debts, reports and personal links treat them like every other
// record. Writing a batch posts one activity entry ("Imported {n} records")
// instead of one per record, so members are not notified per row.

// Activity kinds of an import batch in the group feed.
const (
	ActivitySplitwiseImported = "splitwise_imported"
	ActivitySplitwiseUndone   = "splitwise_import_undone"
)

// ImportMark marks an expense or settlement imported from another app.
type ImportMark struct {
	Source  string    `json:"source" enum:"splitwise" doc:"The app it was imported from"`
	BatchID uuid.UUID `json:"batch_id" doc:"The import batch (GET /groups/{id}/splitwise-imports/{batchId})"`
	Net     bool      `json:"net" doc:"A balance-preserving entry, labelled \"imported (net)\": each payer paid their net for the row and the full cost is in the notes"`
}

// importOriginSQL reads an import mark as JSON (null when not imported);
// col is the record's id column.
func importOriginSQL(where string) string {
	return `(select jsonb_build_object('b', r.batch_id, 'k', r.kind) from splitwise_import_rows r where ` + where + ` limit 1)`
}

func scanImportOrigin(raw []byte) (*ImportMark, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var x struct {
		B uuid.UUID `json:"b"`
		K string    `json:"k"`
	}
	if err := json.Unmarshal(raw, &x); err != nil {
		return nil, err
	}
	return &ImportMark{Source: "splitwise", BatchID: x.B, Net: x.K == "net_expense"}, nil
}

// ImportedAlloc is a member and an amount in the group currency.
type ImportedAlloc struct {
	UserID uuid.UUID
	Amount int64
}

// ImportedExpense is an exact-split expense to import. Payers and Shares
// must each add up to Amount (group currency). A row in another currency
// keeps its original amount and the rate the importer entered.
type ImportedExpense struct {
	Description      string
	CategoryKey      string
	Notes            string
	Date             time.Time
	Amount           int64
	OriginalAmount   int64
	OriginalCurrency string
	FXRate           string
	Payers           []ImportedAlloc
	Shares           []ImportedAlloc
}

// ImportedSettlement is a payment to import as a confirmed settlement.
type ImportedSettlement struct {
	Payer, Payee uuid.UUID
	Amount       int64
	Date         time.Time
	Note         string
}

// ImportedRecord is one of an expense or a settlement, with the import row
// it came from (kept in splitwise_import_rows).
type ImportedRecord struct {
	RowNumber   int
	Fingerprint string
	Kind        string // expense | net_expense | payment
	Expense     *ImportedExpense
	Settlement  *ImportedSettlement
}

// ImportInfo is what an importer needs to know about the group.
type ImportInfo struct {
	ID       uuid.UUID
	Name     string
	Currency string
	Timezone string
	Active   bool
	Admin    bool
	Members  []GroupMemberDTO // current and former
}

// ImportInfoInTx returns the group as the caller (a member) sees it, or
// NotFound.
func (s *Service) ImportInfoInTx(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) (*ImportInfo, error) {
	role, g, err := requireMember(ctx, tx, groupID)
	if err != nil {
		return nil, err
	}
	ms, err := members(ctx, tx, groupID)
	if err != nil {
		return nil, err
	}
	return &ImportInfo{ID: g.ID, Name: g.Name, Currency: g.BaseCurrency, Timezone: g.Timezone, Active: g.Status == "active",
		Admin: role == "owner" || role == "admin", Members: ms}, nil
}

// importChunk bounds the statements queued per round trip.
const importChunk = 400

// ImportRecordsInTx writes an import batch (the caller is an admin of the
// active group; every person is an active member) and returns each
// record's expense or settlement ID in order. It posts one activity entry
// and one audit event for the whole batch.
func (s *Service) ImportRecordsInTx(ctx context.Context, tx pgx.Tx, uid, groupID, batchID uuid.UUID, recs []ImportedRecord) ([]uuid.UUID, error) {
	g, err := requireAdmin(ctx, tx, groupID)
	if err != nil {
		return nil, err
	}
	if err := requireActive(g); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select user_id from group_members where group_id = $1 and status = 'active'`, g.ID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	active := map[uuid.UUID]bool{}
	for _, id := range ids {
		active[id] = true
	}
	out := make([]uuid.UUID, len(recs))
	b := &pgx.Batch{}
	flush := func(force bool) error {
		if b.Len() == 0 || (!force && b.Len() < importChunk) {
			return nil
		}
		err := tx.SendBatch(ctx, b).Close()
		b = &pgx.Batch{}
		return err
	}
	var expenses, payments int
	for i, r := range recs {
		id := uuid.New()
		out[i] = id
		switch {
		case r.Expense != nil:
			if err := checkImportedExpense(active, r.Expense); err != nil {
				return nil, fmt.Errorf("import row %d: %w", r.RowNumber, err)
			}
			queueImportedExpense(b, uid, g, id, r.Expense)
			b.Queue(`insert into splitwise_import_rows (batch_id, group_id, row_number, fingerprint, kind, expense_id) values ($1,$2,$3,$4,$5,$6)`,
				batchID, g.ID, r.RowNumber, r.Fingerprint, r.Kind, id)
			expenses++
		case r.Settlement != nil:
			st := r.Settlement
			if st.Payer == st.Payee || !active[st.Payer] || !active[st.Payee] || st.Amount <= 0 || st.Amount > money.MaxMinor {
				return nil, fmt.Errorf("import row %d: %w", r.RowNumber, apperr.Internal(nil))
			}
			b.Queue(`insert into settlements (id, group_id, payer_user_id, payee_user_id, amount_minor, currency, method, status,
				proposed_by, confirmed_by, confirmed_at, note, settled_on) values ($1,$2,$3,$4,$5,$6,'other','confirmed',$7,$7,now(),$8,$9)`,
				id, g.ID, st.Payer, st.Payee, st.Amount, g.BaseCurrency, uid, trim(st.Note, 500), st.Date)
			b.Queue(`insert into splitwise_import_rows (batch_id, group_id, row_number, fingerprint, kind, settlement_id) values ($1,$2,$3,$4,'payment',$5)`,
				batchID, g.ID, r.RowNumber, r.Fingerprint, id)
			payments++
		default:
			return nil, apperr.Internal(nil)
		}
		if err := flush(false); err != nil {
			return nil, err
		}
	}
	if err := flush(true); err != nil {
		return nil, err
	}
	bid := batchID
	if err := activity(ctx, tx, g.ID, &uid, "splitwise_imported", "splitwise_import", &bid,
		map[string]any{"count": len(recs), "expenses": expenses, "payments": payments}); err != nil {
		return nil, err
	}
	gid := g.ID
	return out, audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, GroupID: &gid, EntityType: "splitwise_import", EntityID: &bid,
		Action: "imported", Changes: map[string]any{"expenses": expenses, "payments": payments}})
}

func checkImportedExpense(active map[uuid.UUID]bool, e *ImportedExpense) error {
	if e.Amount <= 0 || e.Amount > money.MaxMinor || len(e.Payers) == 0 || len(e.Shares) == 0 {
		return apperr.Internal(nil)
	}
	for _, list := range [][]ImportedAlloc{e.Payers, e.Shares} {
		var sum int64
		seen := map[uuid.UUID]bool{}
		for _, a := range list {
			if !active[a.UserID] || seen[a.UserID] || a.Amount <= 0 {
				return apperr.Internal(nil)
			}
			seen[a.UserID] = true
			sum += a.Amount
		}
		if sum != e.Amount {
			return apperr.Internal(nil)
		}
	}
	return nil
}

// queueImportedExpense queues the rows CreateExpense writes for an exact
// split (expense, payers, shares, first revision), with the same split
// input and revision snapshot shapes.
func queueImportedExpense(b *pgx.Batch, uid uuid.UUID, g *GroupDTO, id uuid.UUID, e *ImportedExpense) {
	type part struct {
		UserID uuid.UUID `json:"user_id"`
		Value  string    `json:"value,omitempty"`
	}
	type payer struct {
		UserID uuid.UUID `json:"user_id"`
		Amount string    `json:"amount,omitempty"`
	}
	parts, payers := make([]part, len(e.Shares)), make([]payer, len(e.Payers))
	shares, partIDs := make([]int64, len(e.Shares)), make([]uuid.UUID, len(e.Shares))
	for i, s := range e.Shares {
		parts[i], shares[i], partIDs[i] = part{s.UserID, money.Format(s.Amount, g.BaseCurrency)}, s.Amount, s.UserID
	}
	for i, p := range e.Payers {
		payers[i] = payer{p.UserID, money.Format(p.Amount, g.BaseCurrency)}
	}
	// The same split_input CreateExpense stores for an exact split.
	raw, _ := json.Marshal(map[string]any{"method": "exact", "participants": parts, "items": nil, "payers": payers})
	var origAmt *int64
	var origCur, rate, source *string
	if e.OriginalCurrency != "" {
		manual := "manual"
		origAmt, origCur, rate, source = &e.OriginalAmount, &e.OriginalCurrency, &e.FXRate, &manual
	}
	desc := e.Description
	b.Queue(`insert into group_expenses (id, group_id, created_by, description, category_key, amount_minor, currency, original_amount_minor,
		original_currency, fx_rate, fx_rate_source, fx_rate_at, expense_date, split_method, split_input, notes)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::numeric,$11,case when $10::text is null then null else now() end,$12,'exact',$13,$14)`,
		id, g.ID, uid, desc, trim(e.CategoryKey, 40), e.Amount, g.BaseCurrency, origAmt, origCur, rate, source, e.Date, raw, trim(e.Notes, 2000))
	for _, p := range e.Payers {
		b.Queue(`insert into group_expense_payers (expense_id, group_id, user_id, amount_minor) values ($1,$2,$3,$4)`, id, g.ID, p.UserID, p.Amount)
	}
	for i, s := range e.Shares {
		v := parts[i].Value
		b.Queue(`insert into group_expense_shares (expense_id, group_id, user_id, share_minor, input_value, position) values ($1,$2,$3,$4,$5,$6)`,
			id, g.ID, s.UserID, s.Amount, v, i+1)
	}
	snapshot, _ := json.Marshal(map[string]any{"amount_minor": e.Amount, "currency": g.BaseCurrency, "date": finance.LocalDateString(e.Date),
		"description": desc, "input": json.RawMessage(raw), "shares": shares, "participants": partIDs})
	b.Queue(`insert into group_expense_revisions (expense_id, group_id, version, editor_id, snapshot) values ($1,$2,1,$3,$4)`, id, g.ID, uid, snapshot)
}

// ImportChangeInTx reports whether a member changed a record of the batch
// since it was imported (ADR-063): "" when nothing changed, otherwise the
// first reason (expense_changed, settlement_changed, commented, disputed,
// personal_record). The caller must be an admin of the group.
func ImportChangeInTx(ctx context.Context, tx pgx.Tx, batchID uuid.UUID) (string, error) {
	var reason *string
	if err := tx.QueryRow(ctx, `select montra.splitwise_batch_change($1)`, batchID).Scan(&reason); err != nil {
		return "", err
	}
	if reason == nil {
		return "", apperr.NotFound("splitwise import")
	}
	return *reason, nil
}

// UndoImportInTx removes every record of an import batch (expenses are
// deleted and settlements voided, history kept) once ImportChangeInTx said
// nothing changed, frees the rows' fingerprints and posts one activity
// entry. The records are locked first, so an edit racing the undo either
// lands before (and the undo is refused) or waits and finds them deleted.
func (s *Service) UndoImportInTx(ctx context.Context, tx pgx.Tx, uid, groupID, batchID uuid.UUID) (int, error) {
	g, err := requireAdmin(ctx, tx, groupID)
	if err != nil {
		return 0, err
	}
	if err := requireActive(g); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `select 1 from group_expenses e join splitwise_import_rows r on r.expense_id = e.id
		where r.batch_id = $1 and r.group_id = $2 and r.active order by e.id for update of e`, batchID, groupID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `select 1 from settlements st join splitwise_import_rows r on r.settlement_id = st.id
		where r.batch_id = $1 and r.group_id = $2 and r.active order by st.id for update of st`, batchID, groupID); err != nil {
		return 0, err
	}
	reason, err := ImportChangeInTx(ctx, tx, batchID)
	if err != nil {
		return 0, err
	}
	if reason != "" {
		return 0, errImportChanged(reason)
	}
	tag, err := tx.Exec(ctx, `update group_expenses e set status = 'deleted', deleted_at = now(), version = e.version + 1
		from splitwise_import_rows r where r.expense_id = e.id and r.batch_id = $1 and r.group_id = $2 and r.active`, batchID, groupID)
	if err != nil {
		return 0, err
	}
	n := int(tag.RowsAffected())
	tag, err = tx.Exec(ctx, `update settlements st set status = 'voided', voided_by = $3, voided_at = now(), void_reason = 'Splitwise import undone',
		version = st.version + 1 from splitwise_import_rows r where r.settlement_id = st.id and r.batch_id = $1 and r.group_id = $2 and r.active`,
		batchID, groupID, uid)
	if err != nil {
		return 0, err
	}
	n += int(tag.RowsAffected())
	if _, err := tx.Exec(ctx, `update splitwise_import_rows set active = false where batch_id = $1 and group_id = $2 and active`, batchID, groupID); err != nil {
		return 0, err
	}
	bid := batchID
	if err := activity(ctx, tx, g.ID, &uid, "splitwise_import_undone", "splitwise_import", &bid, map[string]any{"count": n}); err != nil {
		return 0, err
	}
	gid := g.ID
	return n, audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, GroupID: &gid, EntityType: "splitwise_import", EntityID: &bid,
		Action: "undone", Changes: map[string]any{"records": n}})
}

func errImportChanged(reason string) error {
	return apperr.ConflictCode("splitwise_import_changed",
		"A member changed an imported record, so this import can no longer be undone. Edit or delete the records one by one instead.",
		map[string]string{"reason": reason})
}

// GroupBalanceNetsInTx returns each member's current net in the group
// (positive: owed), like GET /groups/{id}/balances.
func (s *Service) GroupBalanceNetsInTx(ctx context.Context, tx pgx.Tx, groupID uuid.UUID) (map[uuid.UUID]int64, error) {
	_, g, err := requireMember(ctx, tx, groupID)
	if err != nil {
		return nil, err
	}
	bal, err := s.balances(ctx, tx, g)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]int64{}
	for _, m := range bal.Balances {
		out[m.UserID] = m.Net.AmountMinor
	}
	return out, nil
}
