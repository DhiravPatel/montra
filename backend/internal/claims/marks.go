package claims

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// Mark sources (reimbursable_expenses.source).
const (
	SourceManual = "manual"
	SourceBulk   = "bulk"
	SourceRule   = "rule"
	SourceClaim  = "claim"
)

// Mark statuses as the API shows them.
const (
	MarkUnclaimed  = "unclaimed"
	MarkInClaim    = "in_claim"
	MarkReimbursed = "reimbursed"
	MarkWrittenOff = "written_off"
)

// ReimbursableMarkInput marks expenses reimbursable for a payer (all or
// nothing).
type ReimbursableMarkInput struct {
	TransactionIDs []uuid.UUID `json:"transaction_ids" minItems:"1" maxItems:"200"`
	PayerID        *uuid.UUID  `json:"payer_id,omitempty" doc:"One of your payer labels"`
	PayerName      string      `json:"payer_name,omitempty" maxLength:"80" doc:"Or a payer name: found case-insensitively, or created"`
}

// ReimbursableUnmarkInput removes reimbursable marks (all or nothing).
type ReimbursableUnmarkInput struct {
	TransactionIDs []uuid.UUID `json:"transaction_ids" minItems:"1" maxItems:"200"`
}

// ReimbursableMarkResult reports a bulk mark or unmark.
type ReimbursableMarkResult struct {
	Updated int            `json:"updated" doc:"Expenses whose mark changed"`
	Payer   *ClaimPayerDTO `json:"payer,omitempty" doc:"The payer they are marked for (marking only)"`
}

// errNotExpense refuses a transaction that is not a posted expense.
func errNotExpense(id uuid.UUID) error {
	return apperr.Rule("not_reimbursable", "Only your posted expenses can be marked reimbursable or claimed.",
		map[string]string{"transaction_id": id.String()})
}

// errInClaim refuses a change to an expense in a live claim item.
func errInClaim(id uuid.UUID) error {
	return apperr.Rule("expense_in_claim", "This expense is already in a claim. An expense can be in only one open claim.",
		map[string]string{"transaction_id": id.String()})
}

// markable loads one of the caller's expenses for marking: it must be a
// posted expense with something left to claim (404 for anyone else's).
func markable(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*finance.ClaimExpense, error) {
	e, err := finance.ClaimExpenseInTx(ctx, tx, uid, id)
	if err != nil {
		return nil, err
	}
	if e.Type != ledger.TypeExpense || e.Status != ledger.StatusPosted || e.AmountMinor-e.RefundedMinor <= 0 {
		return nil, errNotExpense(id)
	}
	return e, nil
}

// liveItemOf returns the claim of the expense's live claim item, if any.
func liveItemOf(ctx context.Context, tx pgx.Tx, txID uuid.UUID) (*uuid.UUID, error) {
	var claimID uuid.UUID
	err := tx.QueryRow(ctx, `select claim_id from reimbursement_claim_items where transaction_id = $1 and released_at is null`, txID).Scan(&claimID)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &claimID, nil
}

// markInTx marks one expense reimbursable for a payer: a new mark, a new
// payer for an unclaimed one, or a written-off one opened again. An expense
// in a live claim item keeps its claim's payer (expense_in_claim when
// another payer is asked for). It reports whether anything changed.
func (s *Service) markInTx(ctx context.Context, tx pgx.Tx, uid, txID, payerID uuid.UUID, source string, ruleID *uuid.UUID) (bool, error) {
	if _, err := markable(ctx, tx, uid, txID); err != nil {
		return false, err
	}
	var cur uuid.UUID
	var status string
	err := tx.QueryRow(ctx, `select payer_id, status from reimbursable_expenses where transaction_id = $1 for update`, txID).Scan(&cur, &status)
	switch {
	case database.IsNoRows(err):
		if _, err := tx.Exec(ctx, `insert into reimbursable_expenses (transaction_id, user_id, payer_id, source, rule_id) values ($1,$2,$3,$4,$5)`,
			txID, uid, payerID, source, ruleID); err != nil {
			return false, err
		}
		return true, s.audit(ctx, tx, uid, "reimbursable_expense", txID, "marked", map[string]any{"payer_id": payerID, "source": source})
	case err != nil:
		return false, err
	}
	if cur == payerID && status == "open" {
		return false, nil
	}
	claimID, err := liveItemOf(ctx, tx, txID)
	if err != nil {
		return false, err
	}
	if claimID != nil {
		return false, errInClaim(txID)
	}
	if _, err := tx.Exec(ctx, `update reimbursable_expenses set payer_id = $2, status = 'open', written_off_at = null, written_off_claim_id = null,
		source = $3, rule_id = $4, marked_at = now() where transaction_id = $1`, txID, payerID, source, ruleID); err != nil {
		return false, err
	}
	return true, s.audit(ctx, tx, uid, "reimbursable_expense", txID, "marked", map[string]any{"payer_id": payerID, "source": source,
		"previous_payer_id": cur, "previous_status": status})
}

// unmarkInTx removes one expense's mark (never while it is in a live claim
// item). It reports whether a mark was removed.
func (s *Service) unmarkInTx(ctx context.Context, tx pgx.Tx, uid, txID uuid.UUID) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from transactions where id = $1 and user_id = $2)`, txID, uid).Scan(&exists); err != nil {
		return false, err
	}
	if !exists {
		return false, apperr.NotFound("transaction")
	}
	claimID, err := liveItemOf(ctx, tx, txID)
	if err != nil {
		return false, err
	}
	if claimID != nil {
		return false, errInClaim(txID)
	}
	tag, err := tx.Exec(ctx, `delete from reimbursable_expenses where transaction_id = $1 and user_id = $2`, txID, uid)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	return true, s.audit(ctx, tx, uid, "reimbursable_expense", txID, "unmarked", nil)
}

// Mark marks expenses reimbursable for a payer, all or nothing.
func (s *Service) Mark(ctx context.Context, in ReimbursableMarkInput) (*ReimbursableMarkResult, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	ids := dedupe(in.TransactionIDs)
	if len(ids) > maxBulkMarks {
		return nil, apperr.FieldError("body.transaction_ids", "Choose up to 200 expenses at a time.")
	}
	source := SourceManual
	if len(ids) > 1 {
		source = SourceBulk
	}
	out := &ReimbursableMarkResult{}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		payerID, err := s.resolvePayer(ctx, tx, uid, in.PayerID, in.PayerName, "body.payer_name")
		if err != nil {
			return err
		}
		for _, id := range ids {
			changed, err := s.markInTx(ctx, tx, uid, id, payerID, source, nil)
			if err != nil {
				return err
			}
			if changed {
				out.Updated++
			}
		}
		p, err := loadPayer(ctx, tx, uid, payerID)
		out.Payer = &p
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// Unmark removes reimbursable marks, all or nothing.
func (s *Service) Unmark(ctx context.Context, in ReimbursableUnmarkInput) (*ReimbursableMarkResult, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &ReimbursableMarkResult{}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		for _, id := range dedupe(in.TransactionIDs) {
			changed, err := s.unmarkInTx(ctx, tx, uid, id)
			if err != nil {
				return err
			}
			if changed {
				out.Updated++
			}
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

func dedupe(ids []uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ---------------------------------------------------------------- Automation Rules

// ReimbursableInTx reports whether the caller's transaction is marked
// reimbursable and for which payer (Automation Rules: the
// mark_reimbursable action and its conditions; the app wires it).
func (s *Service) ReimbursableInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID) (bool, string, error) {
	var name string
	err := tx.QueryRow(ctx, `select p.name from reimbursable_expenses re join reimbursement_payers p on p.id = re.payer_id
		where re.transaction_id = $1 and re.user_id = $2 and re.status = 'open'`, transactionID, uid).Scan(&name)
	if database.IsNoRows(err) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return true, name, nil
}

// SetReimbursableInTx marks the caller's expense reimbursable for a payer
// label (found case-insensitively or created), or removes the mark
// (marked false: the undo of a mark a rule made), inside the caller's
// transaction (Automation Rules; the app wires it). It refuses what the
// API refuses: not a posted expense (not_reimbursable), already in a claim
// (expense_in_claim), the payer cap.
func (s *Service) SetReimbursableInTx(ctx context.Context, tx pgx.Tx, uid, transactionID uuid.UUID, marked bool, payer string) error {
	if !marked {
		_, err := s.unmarkInTx(ctx, tx, uid, transactionID)
		return err
	}
	payerID, err := s.resolvePayer(ctx, tx, uid, nil, payer, "payer")
	if err != nil {
		return err
	}
	_, err = s.markInTx(ctx, tx, uid, transactionID, payerID, SourceRule, nil)
	return err
}

// ---------------------------------------------------------------- listing

// ReimbursableExpenseDTO is an expense marked reimbursable.
type ReimbursableExpenseDTO struct {
	TransactionID uuid.UUID            `json:"transaction_id"`
	LocalDate     string               `json:"local_date"`
	Amount        apitypes.Money       `json:"amount" doc:"What can be claimed: the expense less refunds linked to it"`
	Description   *string              `json:"description,omitempty"`
	MerchantName  *string              `json:"merchant_name,omitempty"`
	Category      *finance.CategoryRef `json:"category,omitempty"`
	AccountName   string               `json:"account_name"`
	PayerID       uuid.UUID            `json:"payer_id"`
	PayerName     string               `json:"payer_name"`
	Status        string               `json:"status" enum:"unclaimed,in_claim,reimbursed,written_off"`
	ClaimID       *uuid.UUID           `json:"claim_id,omitempty"`
	HasReceipt    bool                 `json:"has_receipt" doc:"A receipt or attachment can go into a claim pack"`
	Source        string               `json:"source" enum:"manual,bulk,rule,claim" doc:"How it was marked"`
	MarkedAt      time.Time            `json:"marked_at"`
}

// ReimbursableListFilter selects marked expenses.
type ReimbursableListFilter struct {
	PayerID  string `query:"payer_id" doc:"One payer label"`
	Status   string `query:"status" enum:"unclaimed,in_claim,reimbursed,written_off,all," default:"unclaimed"`
	From     string `query:"from" doc:"YYYY-MM-DD (expense date)"`
	To       string `query:"to" doc:"YYYY-MM-DD"`
	Currency string `query:"currency" pattern:"^([A-Z]{3})?$"`
}

const reimbursableCols = `re.transaction_id, t.local_date, t.amount_minor - coalesce((select sum(r.amount_minor) from transactions r
		where r.original_transaction_id = t.id and r.deleted_at is null and r.type in ('refund','reimbursement')), 0), t.currency,
	t.description, mer.name, c.id, c.name, c.icon, c.color, c.parent_id, c.system_key, a.name, re.payer_id, p.name,
	case when re.status = 'written_off' then 'written_off' when ci.id is null then 'unclaimed'
	     when cl.status in ('paid','closed') then 'reimbursed' else 'in_claim' end,
	ci.claim_id, (t.receipt_id is not null or exists (select 1 from transaction_attachments ta where ta.transaction_id = t.id)),
	re.source, re.marked_at
	from reimbursable_expenses re join transactions t on t.id = re.transaction_id join financial_accounts a on a.id = t.account_id
	join reimbursement_payers p on p.id = re.payer_id
	left join merchants mer on mer.id = t.merchant_id left join categories c on c.id = t.category_id
	left join reimbursement_claim_items ci on ci.transaction_id = re.transaction_id and ci.released_at is null
	left join reimbursement_claims cl on cl.id = ci.claim_id`

func scanReimbursable(r pgx.Row) (ReimbursableExpenseDTO, error) {
	var x ReimbursableExpenseDTO
	var d time.Time
	var amt int64
	var cur string
	var catID, catParent *uuid.UUID
	var catName, catIcon, catColor, catKey *string
	err := r.Scan(&x.TransactionID, &d, &amt, &cur, &x.Description, &x.MerchantName, &catID, &catName, &catIcon, &catColor, &catParent, &catKey,
		&x.AccountName, &x.PayerID, &x.PayerName, &x.Status, &x.ClaimID, &x.HasReceipt, &x.Source, &x.MarkedAt)
	if err != nil {
		return x, err
	}
	x.LocalDate, x.Amount = dateStr(d), apitypes.M(amt, cur)
	if catID != nil && catName != nil {
		x.Category = &finance.CategoryRef{ID: *catID, Name: *catName, Icon: catIcon, Color: catColor, ParentID: catParent, SystemKey: catKey}
	}
	return x, nil
}

// Reimbursables lists the caller's marked expenses (posted, not deleted;
// newest first, at most 500): by default those not yet in a claim, the
// claim builder's choice.
func (s *Service) Reimbursables(ctx context.Context, f ReimbursableListFilter) ([]ReimbursableExpenseDTO, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	where := []string{"re.user_id = $1", "t.deleted_at is null", "t.status = 'posted'"}
	args := []any{uid}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, replaceArg(cond, len(args)))
	}
	if f.PayerID != "" {
		id, err := uuid.Parse(f.PayerID)
		if err != nil {
			return nil, apperr.FieldError("query.payer_id", "Invalid payer.")
		}
		add("re.payer_id = $?", id)
	}
	switch f.Status {
	case "", MarkUnclaimed:
		where = append(where, "re.status = 'open'", "ci.id is null")
	case MarkInClaim:
		where = append(where, "re.status = 'open'", "ci.id is not null", "cl.status in ('draft','submitted','approved')")
	case MarkReimbursed:
		where = append(where, "ci.id is not null", "cl.status in ('paid','closed')")
	case MarkWrittenOff:
		where = append(where, "re.status = 'written_off'")
	}
	if f.From != "" {
		d, err := parseDate("query.from", f.From)
		if err != nil {
			return nil, err
		}
		add("t.local_date >= $?::date", d)
	}
	if f.To != "" {
		d, err := parseDate("query.to", f.To)
		if err != nil {
			return nil, err
		}
		add("t.local_date <= $?::date", d)
	}
	if f.Currency != "" {
		add("t.currency = $?", f.Currency)
	}
	out := []ReimbursableExpenseDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		q := `select ` + reimbursableCols + ` where ` + joinAnd(where) + ` order by t.local_date desc, t.created_at desc, t.id limit ` + itoa(maxReimbursables)
		rows, err := tx.Query(ctx, q, args...)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ReimbursableExpenseDTO, error) { return scanReimbursable(r) })
		return err
	})
	if out == nil {
		out = []ReimbursableExpenseDTO{}
	}
	return out, database.MapError(err)
}
