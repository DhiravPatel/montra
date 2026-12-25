package finance

// Split transactions (docs/FEATURES.md §3.57): one expense or income divided
// across several categories. The lines live in transaction_splits; the
// transaction's own category_id is the largest line's category (the
// primary category), so one-category readers (rules, display, single-row
// checks) keep working, while category totals expand the lines through
// SQLCategoryLines.

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/outbox"
)

// Split line limits (also enforced by the database at commit).
const (
	MinSplitLines = 2
	MaxSplitLines = 20
)

// SplitLineDTO is one line of a split transaction.
type SplitLineDTO struct {
	ID       uuid.UUID      `json:"id"`
	Category CategoryRef    `json:"category"`
	Amount   apitypes.Money `json:"amount"`
	Note     *string        `json:"note,omitempty"`
}

// SplitLineInput is one line to save.
type SplitLineInput struct {
	CategoryID uuid.UUID `json:"category_id"`
	Amount     string    `json:"amount" doc:"Decimal in the transaction currency, e.g. 700.00"`
	Note       string    `json:"note,omitempty" maxLength:"200"`
}

// SplitInput replaces a transaction's split lines.
type SplitInput struct {
	Version int32            `json:"version" minimum:"1" doc:"Current version of the transaction (optimistic concurrency)"`
	Lines   []SplitLineInput `json:"lines" minItems:"2" maxItems:"20" doc:"2 to 20 lines, each in a different category; the amounts must add up to the transaction amount exactly"`
}

// splittable reports whether a transaction of this type may be split.
func splittable(typ string) bool { return typ == ledger.TypeExpense || typ == ledger.TypeIncome }

// errTransactionSplit answers an edit that would break a split.
func errTransactionSplit() error {
	return apperr.Rule("transaction_split", "This transaction is split across categories. Change or remove the split first.", nil)
}

// SetSplits divides one of the caller's expenses or income across
// categories, replacing any lines it already has.
func (s *Service) SetSplits(ctx context.Context, id uuid.UUID, in SplitInput) (*TransactionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *TransactionDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		t, err := lockTx(ctx, tx, id, uid)
		if err != nil {
			return err
		}
		if t.Version != in.Version {
			return apperr.VersionConflict()
		}
		if t.Status == ledger.StatusVoided {
			return apperr.Rule("transaction_voided", "Restore this transaction before editing it.", nil)
		}
		if !splittable(t.Type) {
			return apperr.Rule("split_not_allowed", "Only expenses and income can be split across categories.", nil)
		}
		lines, err := parseSplitLines(ctx, tx, uid, t, in.Lines)
		if err != nil {
			return err
		}
		primary := lines[0]
		for _, l := range lines[1:] {
			if l.amount > primary.amount {
				primary = l
			}
		}
		if _, err := tx.Exec(ctx, `delete from transaction_splits where transaction_id = $1`, id); err != nil {
			return err
		}
		for i, l := range lines {
			if _, err := tx.Exec(ctx, `insert into transaction_splits (transaction_id, user_id, category_id, amount_minor, note, position)
				values ($1, $2, $3, $4, $5, $6)`, id, uid, l.categoryID, l.amount, l.note, i); err != nil {
				return err
			}
		}
		nv := t.Version + 1
		if _, err := tx.Exec(ctx, `update transactions set is_split = true, category_id = $2, version = $3 where id = $1`,
			id, primary.categoryID, nv); err != nil {
			return err
		}
		d := diff{}
		d.add("category_id", deref(t.CategoryID), primary.categoryID)
		d.add("split_lines", t.splitLines, len(lines))
		return s.afterSplitChange(ctx, tx, uid, t, nv, d, &out)
	})
	return out, database.MapError(err)
}

// ClearSplits removes a transaction's split lines. The transaction keeps
// the primary category (the largest line's), which can then be changed
// like any other.
func (s *Service) ClearSplits(ctx context.Context, id uuid.UUID, version int32) (*TransactionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *TransactionDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		t, err := lockTx(ctx, tx, id, uid)
		if err != nil {
			return err
		}
		if t.Version != version {
			return apperr.VersionConflict()
		}
		if !t.IsSplit {
			return apperr.Rule("not_split", "This transaction is not split.", nil)
		}
		if t.Status == ledger.StatusVoided {
			return apperr.Rule("transaction_voided", "Restore this transaction before editing it.", nil)
		}
		if _, err := tx.Exec(ctx, `delete from transaction_splits where transaction_id = $1`, id); err != nil {
			return err
		}
		nv := t.Version + 1
		if _, err := tx.Exec(ctx, `update transactions set is_split = false, version = $2 where id = $1`, id, nv); err != nil {
			return err
		}
		d := diff{}
		d.add("split_lines", t.splitLines, 0)
		return s.afterSplitChange(ctx, tx, uid, t, nv, d, &out)
	})
	return out, database.MapError(err)
}

// afterSplitChange records the audit and change events of a split edit and
// loads the result.
func (s *Service) afterSplitChange(ctx context.Context, tx pgx.Tx, uid uuid.UUID, t *lockedTx, nv int32, d diff, out **TransactionDTO) error {
	if err := txAudit(ctx, tx, uid, t.ID, "user", "updated", nv, d); err != nil {
		return err
	}
	// Category totals changed: budgets, rollups and insights recompute.
	if err := outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.updated", AggregateType: "transaction", AggregateID: t.ID, UserID: &uid,
		Payload: map[string]any{"account_id": t.AccountID, "local_date": LocalDateString(t.LocalDate), "previous_local_date": LocalDateString(t.LocalDate)}}); err != nil {
		return err
	}
	r, err := getTx(ctx, tx, t.ID, uid)
	*out = r
	return err
}

type splitLine struct {
	categoryID uuid.UUID
	amount     int64
	note       *string
}

// parseSplitLines validates lines against the locked transaction: active
// categories of the right kind, each used once, positive amounts adding
// up to the transaction amount.
func parseSplitLines(ctx context.Context, tx pgx.Tx, uid uuid.UUID, t *lockedTx, in []SplitLineInput) ([]splitLine, error) {
	if len(in) < MinSplitLines || len(in) > MaxSplitLines {
		return nil, apperr.FieldCode("body.lines", "split_line_count", fmt.Sprintf("Split into %d to %d lines.", MinSplitLines, MaxSplitLines),
			map[string]string{"min": strconv.Itoa(MinSplitLines), "max": strconv.Itoa(MaxSplitLines)})
	}
	out := make([]splitLine, 0, len(in))
	seen := map[uuid.UUID]bool{}
	var total int64
	for i, l := range in {
		field := fmt.Sprintf("body.lines[%d]", i)
		if seen[l.CategoryID] {
			return nil, apperr.FieldCode(field+".category_id", "duplicate_category", "Each line needs a different category.", nil)
		}
		seen[l.CategoryID] = true
		if err := validateCategoryAt(ctx, tx, uid, l.CategoryID, t.Type, field+".category_id"); err != nil {
			return nil, err
		}
		amt, err := ParseAmount(field+".amount", l.Amount, t.Currency)
		if err != nil {
			return nil, err
		}
		total += amt // at most 20 × 10^15: no overflow
		var note *string
		if n := strings.Join(strings.Fields(l.Note), " "); n != "" {
			note = trimPtr(&n, 200)
		}
		out = append(out, splitLine{categoryID: l.CategoryID, amount: amt, note: note})
	}
	if total != t.Amount {
		return nil, apperr.FieldCode("body.lines", "split_total_mismatch", "The lines must add up to the transaction amount.", map[string]string{
			"total": money.Format(t.Amount, t.Currency), "lines_total": money.Format(total, t.Currency),
		})
	}
	return out, nil
}

// loadSplits returns a transaction's lines in order (empty when not split).
func loadSplits(ctx context.Context, q pgx.Tx, id uuid.UUID, cur string) ([]SplitLineDTO, error) {
	rows, err := q.Query(ctx, `select s.id, s.amount_minor, s.note, c.id, c.name, c.icon, c.color, c.parent_id, c.system_key
		from transaction_splits s join categories c on c.id = s.category_id where s.transaction_id = $1 order by s.position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SplitLineDTO{}
	for rows.Next() {
		var l SplitLineDTO
		var amt int64
		if err := rows.Scan(&l.ID, &amt, &l.Note, &l.Category.ID, &l.Category.Name, &l.Category.Icon, &l.Category.Color,
			&l.Category.ParentID, &l.Category.SystemKey); err != nil {
			return nil, err
		}
		l.Amount = m(amt, cur)
		out = append(out, l)
	}
	return out, rows.Err()
}

// copySplits gives dst (a fresh copy of src with the same amount) src's
// lines, inside tx. It is a no-op when src is not split.
func copySplits(ctx context.Context, tx pgx.Tx, uid, src, dst uuid.UUID) error {
	tag, err := tx.Exec(ctx, `insert into transaction_splits (transaction_id, user_id, category_id, amount_minor, note, position)
		select $2, $3, s.category_id, s.amount_minor, s.note, s.position from transaction_splits s
		join categories c on c.id = s.category_id and c.status = 'active'
		where s.transaction_id = $1 and s.user_id = $3 order by s.position`, src, dst, uid)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	var n int
	var sum, amount int64
	if err := tx.QueryRow(ctx, `select count(*), coalesce(sum(s.amount_minor), 0), t.amount_minor from transaction_splits s
		join transactions t on t.id = s.transaction_id where s.transaction_id = $1 group by t.amount_minor`, dst).Scan(&n, &sum, &amount); err != nil {
		return err
	}
	if n < MinSplitLines || sum != amount {
		// A category was archived since: the copy stays a single-category record.
		_, err := tx.Exec(ctx, `delete from transaction_splits where transaction_id = $1`, dst)
		return err
	}
	_, err = tx.Exec(ctx, `update transactions set is_split = true, category_id = (select category_id from transaction_splits
		where transaction_id = $1 order by amount_minor desc, position limit 1) where id = $1`, dst)
	return err
}

// SQLCategoryLines is a FROM item standing in for "transactions" in
// category totals: a transaction that is not split appears once, as is; a
// split transaction appears once per line, with that line's category and
// amount (and its claim and foreign amounts in proportion). It has the
// columns of transactions (plus split_id) and RLS applies as for
// transactions. Use it as `from `+SQLCategoryLines+` t`. Counting rows
// counts lines, so count distinct t.id to count transactions.
const SQLCategoryLines = `(select x.id, x.user_id, x.account_id, x.group_id, x.type, x.direction, x.status, x.amount_minor, x.currency,
	x.original_amount_minor, x.original_currency, x.fx_rate, x.fx_rate_source, x.fx_rate_at, x.fx_fee_minor, x.occurred_at, x.local_date,
	x.timezone, x.posted_at, x.category_id, x.merchant_id, x.payment_method_id, x.description, x.notes, x.location_text,
	x.original_transaction_id, x.transfer_id, x.recurring_rule_id, x.recurring_occurrence_id, x.group_expense_id, x.settlement_id,
	x.personal_share_minor, x.source, x.import_row_id, x.receipt_id, x.external_id, x.source_fingerprint, x.reconciliation_state,
	x.is_correction, x.version, x.created_at, x.updated_at, x.deleted_at, x.claim_reimbursed_minor, x.claim_settled_minor,
	x.description_code, x.is_split, null::uuid as split_id
	from transactions x where not x.is_split
	union all
	select x.id, x.user_id, x.account_id, x.group_id, x.type, x.direction, x.status, s.amount_minor, x.currency,
	round(x.original_amount_minor::numeric * s.amount_minor / x.amount_minor)::bigint, x.original_currency, x.fx_rate, x.fx_rate_source,
	x.fx_rate_at, round(x.fx_fee_minor::numeric * s.amount_minor / x.amount_minor)::bigint, x.occurred_at, x.local_date,
	x.timezone, x.posted_at, s.category_id, x.merchant_id, x.payment_method_id, x.description, x.notes, x.location_text,
	x.original_transaction_id, x.transfer_id, x.recurring_rule_id, x.recurring_occurrence_id, x.group_expense_id, x.settlement_id,
	null::bigint, x.source, x.import_row_id, x.receipt_id, x.external_id, x.source_fingerprint, x.reconciliation_state,
	x.is_correction, x.version, x.created_at, x.updated_at, x.deleted_at,
	round(x.claim_reimbursed_minor::numeric * s.amount_minor / x.amount_minor)::bigint, x.claim_settled_minor,
	x.description_code, x.is_split, s.id
	from transactions x join transaction_splits s on s.transaction_id = x.id where x.is_split)`

// SQLCategoryMatch is a condition that transaction alias t has a category
// in ids (a parenthesized SQL set such as "(select unnest($1::uuid[]))"):
// directly, as a subcategory of one, or on any of its split lines. List
// filters use it, so a split transaction is listed once when any of its
// lines matches.
func SQLCategoryMatch(t, ids string) string {
	return `(` + t + `.category_id in ` + ids + ` or ` + t + `.category_id in (select id from categories where parent_id in ` + ids + `)
		or (` + t + `.is_split and exists (select 1 from transaction_splits sx join categories sc on sc.id = sx.category_id
		where sx.transaction_id = ` + t + `.id and (sx.category_id in ` + ids + ` or sc.parent_id in ` + ids + `))))`
}

// SQLCategorySet turns a uuid[] placeholder into a set for SQLCategoryMatch.
func SQLCategorySet(p string) string { return `(select unnest(` + p + `::uuid[]))` }
