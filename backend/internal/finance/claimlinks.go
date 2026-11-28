package finance

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/outbox"
)

// Reimbursement Claims links (ADR-060). The claims package owns claims,
// payers and marks; the ledger side lives here, like Lend & Borrow's
// lending links: the figures analytics read without a join
// (transactions.claim_reimbursed_minor on expenses, claim_settled_minor on
// incoming reimbursements), the reimbursement Montra records for a claim
// payment, linking or unlinking an existing incoming transaction, and the
// guards that keep a claimed expense or a claim payment from changing its
// money facts (a database trigger enforces the same on every path).

// reimbursableSelect is a transaction's reimbursable mark as JSON (null
// when not marked or not the caller's: the tables are owner-only).
const reimbursableSelect = `(select jsonb_build_object('payer_id', re.payer_id, 'payer_name', rp.name, 'status',
	   case when re.status = 'written_off' then 'written_off' when ci.id is null then 'unclaimed'
	        when c.status in ('paid','closed') then 'reimbursed' else 'in_claim' end, 'claim_id', ci.claim_id)
	   from reimbursable_expenses re join reimbursement_payers rp on rp.id = re.payer_id
	   left join reimbursement_claim_items ci on ci.transaction_id = re.transaction_id and ci.released_at is null
	   left join reimbursement_claims c on c.id = ci.claim_id
	   where re.transaction_id = t.id)`

// claimView turns the scanned claim columns into the DTO fields.
func claimView(raw []byte, reimbursed, settled int64, cur string) (*ReimbursableRef, *apitypes.Money, *apitypes.Money) {
	var ref *ReimbursableRef
	if len(raw) > 0 && string(raw) != "null" {
		var r ReimbursableRef
		if json.Unmarshal(raw, &r) == nil && r.PayerID != uuid.Nil {
			ref = &r
		}
	}
	var rm, sm *apitypes.Money
	if reimbursed > 0 {
		v := m(reimbursed, cur)
		rm = &v
	}
	if settled > 0 {
		v := m(settled, cur)
		sm = &v
	}
	return ref, rm, sm
}

// applyReimbursableFilter adds the reimbursable and payer conditions.
func applyReimbursableFilter(b *qb, f ListFilter) error {
	switch f.Reimbursable {
	case "true":
		b.add("exists (select 1 from reimbursable_expenses re where re.transaction_id = t.id)")
	case "false":
		b.add("not exists (select 1 from reimbursable_expenses re where re.transaction_id = t.id)")
	case "unclaimed":
		b.add(`exists (select 1 from reimbursable_expenses re where re.transaction_id = t.id and re.status = 'open')
			and not exists (select 1 from reimbursement_claim_items ci where ci.transaction_id = t.id and ci.released_at is null)`)
	}
	if f.ReimbursablePayerID != "" {
		id, err := uuid.Parse(f.ReimbursablePayerID)
		if err != nil {
			return apperr.FieldError("query.reimbursable_payer_id", "Invalid payer.")
		}
		b.add("exists (select 1 from reimbursable_expenses re where re.transaction_id = t.id and re.payer_id = " + b.arg(id) + ")")
	}
	return nil
}

// claimTie is how a transaction is tied to live reimbursement claims.
type claimTie struct{ item, payment bool }

func claimTieOf(ctx context.Context, tx pgx.Tx, id uuid.UUID) (claimTie, error) {
	var c claimTie
	err := tx.QueryRow(ctx, `select exists (select 1 from reimbursement_claim_items i where i.transaction_id = $1 and i.released_at is null),
		exists (select 1 from reimbursement_claim_payments p where p.transaction_id = $1 and p.removed_at is null)`, id).Scan(&c.item, &c.payment)
	return c, err
}

// refuseClaimLinked answers 422 claim_linked when the transaction is an
// expense in a live claim item or a claim payment.
func refuseClaimLinked(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	c, err := claimTieOf(ctx, tx, id)
	if err != nil {
		return err
	}
	switch {
	case c.payment:
		return apperr.Rule("claim_linked", "This payment is linked to a reimbursement claim. Remove it from the claim first.",
			map[string]string{"link": "payment"})
	case c.item:
		return apperr.Rule("claim_linked", "This expense is in a reimbursement claim. Remove it from the claim first.",
			map[string]string{"link": "item"})
	}
	return nil
}

// RefuseClaimLinkedInTx answers 422 claim_linked when one of the caller's
// transactions is an expense in a live reimbursement claim item or an
// incoming transaction paying a claim, for features outside finance that
// would otherwise share or re-purpose it (Automation Rules' group
// proposals).
func RefuseClaimLinkedInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	return refuseClaimLinked(ctx, tx, id)
}

// ClaimExpense is an expense as a claim item sees it.
type ClaimExpense struct {
	ID            uuid.UUID
	AmountMinor   int64
	RefundedMinor int64 // refunds and reimbursements linked to it
	Currency      string
	LocalDate     time.Time
	Status        string
	Type          string
}

// ClaimExpenseInTx loads one of the caller's transactions for a claim,
// locked (404 for anyone else's). The caller checks it is a posted
// expense.
func ClaimExpenseInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*ClaimExpense, error) {
	var e ClaimExpense
	err := tx.QueryRow(ctx, `select t.id, t.amount_minor, coalesce((select sum(r.amount_minor) from transactions r where r.original_transaction_id = t.id
			and r.deleted_at is null and r.type in ('refund','reimbursement')), 0)::bigint, t.currency, t.local_date, t.status, t.type
		from transactions t where t.id = $1 and t.user_id = $2 for update of t`, id, uid).
		Scan(&e.ID, &e.AmountMinor, &e.RefundedMinor, &e.Currency, &e.LocalDate, &e.Status, &e.Type)
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("transaction")
	}
	return &e, err
}

// SetClaimReimbursedInTx records how much of the caller's expense
// employers paid back through claims (its currency). The row's updated_at
// moves, so the analytics rollups recompute its day.
func SetClaimReimbursedInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, minor int64) error {
	tag, err := tx.Exec(ctx, `update transactions set claim_reimbursed_minor = $3 where id = $1 and user_id = $2 and claim_reimbursed_minor <> $3`,
		id, uid, minor)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	var d time.Time
	if err := tx.QueryRow(ctx, `select local_date from transactions where id = $1`, id).Scan(&d); err != nil {
		return err
	}
	return outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.updated", AggregateType: "transaction", AggregateID: id, UserID: &uid,
		Payload: map[string]any{"local_date": LocalDateString(d), "previous_local_date": LocalDateString(d), "reason": "claim_reimbursed"}})
}

// ClaimPaymentTx is an incoming transaction as a claim payment sees it.
type ClaimPaymentTx struct {
	ID          uuid.UUID
	AccountID   uuid.UUID
	AccountName string
	Type        string
	AmountMinor int64
	Currency    string
	LocalDate   time.Time
	Settled     int64 // already settling claims
	Description *string
	Source      string
}

// Unapplied is what of the transaction does not settle claims yet.
func (p ClaimPaymentTx) Unapplied() int64 { return p.AmountMinor - p.Settled }

// NewClaimPayment is a reimbursement Montra records for a claim payment.
type NewClaimPayment struct {
	AccountID   uuid.UUID
	AmountMinor int64 // the whole amount received
	Settled     int64 // the part applied to claims (the rest is other income)
	Currency    string
	LocalDate   time.Time
	Description string
}

// CreateClaimPaymentInTx records money received for a claim as a posted
// reimbursement (inflow) in one of the caller's active accounts in the
// claim currency. Its settled part is never income or spending; the rest
// is other income (ADR-060).
func (s *Service) CreateClaimPaymentInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p NewClaimPayment, field string) (uuid.UUID, error) {
	if p.AmountMinor <= 0 || p.Settled <= 0 || p.Settled > p.AmountMinor {
		return uuid.Nil, apperr.Internal(nil)
	}
	var acctCur, status string
	if err := tx.QueryRow(ctx, `select currency, status from financial_accounts where id = $1 and user_id = $2`, p.AccountID, uid).Scan(&acctCur, &status); err != nil {
		if database.IsNoRows(err) {
			return uuid.Nil, apperr.FieldError(field, "Choose one of your accounts.")
		}
		return uuid.Nil, err
	}
	if status != "active" {
		return uuid.Nil, apperr.Rule("account_inactive", "The account is not active.", nil)
	}
	if acctCur != p.Currency {
		return uuid.Nil, apperr.FieldError(field, "Choose an account in "+p.Currency+".")
	}
	u, err := LoadUser(ctx, tx, uid)
	if err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	desc := trimPtr(&p.Description, 500)
	occurred := time.Date(p.LocalDate.Year(), p.LocalDate.Month(), p.LocalDate.Day(), 12, 0, 0, 0, u.Loc)
	if _, err := tx.Exec(ctx, `insert into transactions (id, user_id, account_id, type, direction, status, amount_minor, currency,
		occurred_at, local_date, timezone, posted_at, description, source, claim_settled_minor)
		values ($1,$2,$3,'reimbursement','inflow','posted',$4,$5,$6,$7,$8,now(),$9,'manual',$10)`,
		id, uid, p.AccountID, p.AmountMinor, acctCur, occurred, p.LocalDate, u.Timezone, desc, p.Settled); err != nil {
		return uuid.Nil, err
	}
	if err := postLedger(ctx, tx, uid, id, p.AccountID, 1, ledger.Inflow, p.AmountMinor, acctCur, p.LocalDate); err != nil {
		return uuid.Nil, err
	}
	if err := txAudit(ctx, tx, uid, id, "user", "created", 1, map[string]any{"type": ledger.TypeReimbursement, "claim_payment": true}); err != nil {
		return uuid.Nil, err
	}
	return id, outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.created", AggregateType: "transaction", AggregateID: id, UserID: &uid,
		Payload: map[string]any{"local_date": LocalDateString(p.LocalDate)}})
}

// claimPaymentCols selects an incoming transaction for a claim payment.
const claimPaymentCols = `select t.id, t.account_id, a.name, t.type, t.amount_minor, t.currency, t.local_date, t.claim_settled_minor, t.description, t.source
	from transactions t join financial_accounts a on a.id = t.account_id`

func scanClaimPaymentTx(r pgx.Row) (ClaimPaymentTx, error) {
	var p ClaimPaymentTx
	err := r.Scan(&p.ID, &p.AccountID, &p.AccountName, &p.Type, &p.AmountMinor, &p.Currency, &p.LocalDate, &p.Settled, &p.Description, &p.Source)
	return p, err
}

// claimPaymentEligible is the condition an incoming transaction meets to
// be (part of) a claim payment: the caller's posted income, or a
// reimbursement already paying claims with something left; not part of a
// transfer or a group record, not refunded, not a subscription, goal or
// recurring payment; an active account.
const claimPaymentEligible = `t.user_id = $1 and t.deleted_at is null and t.status = 'posted' and t.direction = 'inflow'
	and (t.type = 'income' or (t.type = 'reimbursement' and t.claim_settled_minor > 0 and t.claim_settled_minor < t.amount_minor))
	and t.transfer_id is null and t.group_expense_id is null and t.settlement_id is null and t.recurring_rule_id is null
	and a.status = 'active'
	and not exists (select 1 from transactions r where r.original_transaction_id = t.id and r.deleted_at is null)
	and not exists (select 1 from subscription_payments sp where sp.transaction_id = t.id)
	and not exists (select 1 from goal_contributions gc where gc.transaction_id = t.id and gc.voided_at is null)
	and not exists (select 1 from recurring_occurrences ro where ro.transaction_id = t.id)`

// ClaimPaymentCandidatesInTx lists the caller's incoming transactions in
// cur that could pay a claim, within 60 days of around (closest first, at
// most 20).
func ClaimPaymentCandidatesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cur string, around time.Time) ([]ClaimPaymentTx, error) {
	rows, err := tx.Query(ctx, claimPaymentCols+` where `+claimPaymentEligible+` and t.currency = $2
		and t.local_date between $3::date - 60 and $3::date + 60
		order by abs(t.local_date - $3::date), t.occurred_at desc, t.id limit 20`, uid, cur, around)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClaimPaymentTx, error) { return scanClaimPaymentTx(r) })
	if out == nil {
		out = []ClaimPaymentTx{}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return absDays(LocalDateString(out[i].LocalDate), around) < absDays(LocalDateString(out[j].LocalDate), around)
	})
	return out, err
}

// LoadClaimPaymentTxInTx locks one of the caller's transactions for a
// claim payment link; ok is false when it is not eligible.
func LoadClaimPaymentTxInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (p ClaimPaymentTx, ok bool, err error) {
	p, err = scanClaimPaymentTx(tx.QueryRow(ctx, claimPaymentCols+` where t.id = $2 and `+claimPaymentEligible+` for update of t`, uid, id))
	if database.IsNoRows(err) {
		var exists bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from transactions where id = $1 and user_id = $2)`, id, uid).Scan(&exists); err != nil {
			return p, false, err
		}
		if !exists {
			return p, false, apperr.NotFound("transaction")
		}
		return p, false, nil
	}
	return p, err == nil, err
}

// ApplyClaimPaymentInTx moves settled more of an incoming transaction onto
// claims. An income becomes a reimbursement (history linked_to_claim): its
// settled part leaves income, the rest stays other income. The balance
// never changes.
func ApplyClaimPaymentInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p ClaimPaymentTx, settled int64) error {
	if settled <= 0 || p.Settled+settled > p.AmountMinor {
		return apperr.Internal(nil)
	}
	var version int32
	if err := tx.QueryRow(ctx, `update transactions set type = 'reimbursement', claim_settled_minor = claim_settled_minor + $3, version = version + 1
		where id = $1 and user_id = $2 returning version`, p.ID, uid, settled).Scan(&version); err != nil {
		return err
	}
	changes := diff{}
	changes.add("type", p.Type, ledger.TypeReimbursement)
	changes.add("claim_settled_minor", p.Settled, p.Settled+settled)
	if err := txAudit(ctx, tx, uid, p.ID, "user", "linked_to_claim", version, changes); err != nil {
		return err
	}
	d := LocalDateString(p.LocalDate)
	return outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.updated", AggregateType: "transaction", AggregateID: p.ID, UserID: &uid,
		Payload: map[string]any{"account_id": p.AccountID, "local_date": d, "previous_local_date": d}})
}

// ReleaseClaimPaymentInTx takes settled off an incoming transaction when a
// claim payment is removed (call it after the payment is marked removed).
// When nothing settles claims any more it becomes an income again (money
// in that no claim explains; history unlinked_from_claim): void it if the
// money never arrived. The balance never changes.
func ReleaseClaimPaymentInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, settled int64) error {
	var cur, typ string
	var left int64
	var date time.Time
	var account uuid.UUID
	if err := tx.QueryRow(ctx, `select type, claim_settled_minor - $3, currency, local_date, account_id from transactions
		where id = $1 and user_id = $2 for update`, id, uid, settled).Scan(&typ, &left, &cur, &date, &account); err != nil {
		if database.IsNoRows(err) {
			return nil
		}
		return err
	}
	if left < 0 {
		left = 0
	}
	newType := typ
	if left == 0 {
		newType = ledger.TypeIncome
	}
	var version int32
	if err := tx.QueryRow(ctx, `update transactions set type = $3, claim_settled_minor = $4, version = version + 1 where id = $1 and user_id = $2
		returning version`, id, uid, newType, left).Scan(&version); err != nil {
		return err
	}
	changes := diff{}
	changes.add("type", typ, newType)
	changes.add("claim_settled_minor", left+settled, left)
	if err := txAudit(ctx, tx, uid, id, "user", "unlinked_from_claim", version, changes); err != nil {
		return err
	}
	d := LocalDateString(date)
	return outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.updated", AggregateType: "transaction", AggregateID: id, UserID: &uid,
		Payload: map[string]any{"account_id": account, "local_date": d, "previous_local_date": d}})
}
