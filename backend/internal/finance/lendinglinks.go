package finance

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/transfer"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/outbox"
)

// LendingLink describes a person's own lending transfer (Lend & Borrow,
// ADR-052): money lent out of or borrowed into an account, or a repayment
// paid or received. It moves the account balance and is never income or
// spending (ledger.TypeLendingTransfer).
type LendingLink struct {
	AccountID   uuid.UUID
	Direction   string // outflow | inflow
	AmountMinor int64
	Currency    string // must be the account currency
	LocalDate   time.Time
	Description string
}

// CreateLendingLinkedInTx records the caller's lending transfer in one of
// their own active accounts and returns its ID. The account must be in
// l.Currency (one IOU never mixes currencies silently).
func (s *Service) CreateLendingLinkedInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, l LendingLink, field string) (uuid.UUID, error) {
	if l.Direction != ledger.Inflow && l.Direction != ledger.Outflow || l.AmountMinor <= 0 {
		return uuid.Nil, apperr.Internal(nil)
	}
	var acctCur, status string
	if err := tx.QueryRow(ctx, `select currency, status from financial_accounts where id = $1 and user_id = $2`, l.AccountID, uid).Scan(&acctCur, &status); err != nil {
		if database.IsNoRows(err) {
			return uuid.Nil, apperr.FieldError(field, "Choose one of your accounts.")
		}
		return uuid.Nil, err
	}
	if status != "active" {
		return uuid.Nil, apperr.Rule("account_inactive", "The account is not active.", nil)
	}
	if acctCur != l.Currency {
		return uuid.Nil, apperr.FieldError(field, "Choose an account in "+l.Currency+".")
	}
	u, err := LoadUser(ctx, tx, uid)
	if err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	desc := trimPtr(&l.Description, 500)
	occurred := time.Date(l.LocalDate.Year(), l.LocalDate.Month(), l.LocalDate.Day(), 12, 0, 0, 0, u.Loc)
	if _, err := tx.Exec(ctx, `insert into transactions (id, user_id, account_id, type, direction, status, amount_minor, currency,
		occurred_at, local_date, timezone, posted_at, description, source)
		values ($1,$2,$3,$4,$5,'posted',$6,$7,$8,$9,$10,now(),$11,'manual')`,
		id, uid, l.AccountID, ledger.TypeLendingTransfer, l.Direction, l.AmountMinor, acctCur, occurred, l.LocalDate, u.Timezone, desc); err != nil {
		return uuid.Nil, err
	}
	if err := postLedger(ctx, tx, uid, id, l.AccountID, 1, l.Direction, l.AmountMinor, acctCur, l.LocalDate); err != nil {
		return uuid.Nil, err
	}
	if err := txAudit(ctx, tx, uid, id, "user", "created", 1, map[string]any{"type": ledger.TypeLendingTransfer}); err != nil {
		return uuid.Nil, err
	}
	return id, outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.created", AggregateType: "transaction", AggregateID: id, UserID: &uid,
		Payload: map[string]any{"local_date": LocalDateString(l.LocalDate)}})
}

// LinkedTransactionVoided reports whether the caller's linked transaction
// no longer exists (voided or deleted); the IOU stays and warns.
func LinkedTransactionVoided(ctx context.Context, tx pgx.Tx, uid uuid.UUID, id *uuid.UUID) (bool, error) {
	if id == nil {
		return false, nil
	}
	var status string
	err := tx.QueryRow(ctx, `select status from transactions where id = $1 and user_id = $2`, *id, uid).Scan(&status)
	if database.IsNoRows(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return status == ledger.StatusVoided, nil
}

// LendingMatch is what an existing transaction must look like to stand for
// one side of a loan or a repayment: the caller's own posted expense (money
// out) or income (money in) of exactly one of the accepted amounts.
type LendingMatch struct {
	Direction string // outflow | inflow
	Amounts   []LendingAmount
}

// LendingAmount is an accepted amount and currency (a repayment in another
// currency accepts the IOU amount and the amount actually paid).
type LendingAmount struct {
	AmountMinor int64
	Currency    string
}

func (m LendingMatch) accepts(amount int64, cur string) bool {
	for _, a := range m.Amounts {
		if a.AmountMinor == amount && a.Currency == cur {
			return true
		}
	}
	return false
}

// LendingCandidate is one of the caller's transactions that can be linked.
type LendingCandidate struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	AccountID     uuid.UUID      `json:"account_id"`
	AccountName   string         `json:"account_name"`
	Type          string         `json:"type" enum:"expense,income" doc:"Becomes a lending_transfer when linked (never income or spending)"`
	Direction     string         `json:"direction" enum:"inflow,outflow"`
	Amount        apitypes.Money `json:"amount"`
	LocalDate     string         `json:"local_date"`
	Description   *string        `json:"description,omitempty"`
	MerchantName  *string        `json:"merchant_name,omitempty"`
	Source        string         `json:"source" enum:"manual,import,receipt,recurring,integration,correction,group,system"`
}

// LendingLinkedElsewhere is the lending_link_ineligible reason for a
// transaction another feature already gives a meaning to.
const LendingLinkedElsewhere = "linked_elsewhere"

// lendingLinkedElsewhere (alias t) holds when another feature already gives
// the transaction a meaning: a loan EMI or loan event, a reimbursable
// expense, claim item or claim payment, a kitty, an investment flow, a
// gift, an owned item's purchase, cover, service or sale, or a cash
// envelope. Re-typing it to a lending transfer would silently change that
// feature's figures, so it is neither suggested nor linked (unlink it there
// first).
const lendingLinkedElsewhere = `(exists (select 1 from loan_installment_links k where k.transaction_id = t.id and k.removed_at is null)
	or exists (select 1 from loan_events e where e.transaction_id = t.id and e.voided_at is null)
	or exists (select 1 from reimbursable_expenses r where r.transaction_id = t.id)
	or exists (select 1 from reimbursement_claim_items r where r.transaction_id = t.id)
	or exists (select 1 from reimbursement_claim_payments r where r.transaction_id = t.id)
	or exists (select 1 from kitty_transaction_links k where k.transaction_id = t.id)
	or exists (select 1 from investment_flows f where f.transaction_id = t.id and f.voided_at is null)
	or exists (select 1 from gifts g where g.linked_transaction_id = t.id and g.voided_at is null)
	or exists (select 1 from owned_items o where o.transaction_id = t.id)
	or exists (select 1 from owned_item_coverages o where o.cost_transaction_id = t.id)
	or exists (select 1 from owned_item_services o where o.transaction_id = t.id and o.voided_at is null)
	or exists (select 1 from owned_item_disposals o where o.income_transaction_id = t.id)
	or exists (select 1 from cash_envelope_assignments c where c.transaction_id = t.id and c.envelope_id is not null))`

// lendingWindowDays bounds how far from the loan's or repayment's date a
// suggested transaction may be (linking by ID is not bounded).
const lendingWindowDays = 30

// LendingCandidatesInTx lists the caller's transactions that could be
// linked for m: posted expenses (outflow) or incomes (inflow) of an
// accepted amount, eligible like a transfer leg (not part of a transfer,
// group record, refunded, subscription, goal or recurring payment, active
// account) and not used by another feature, within 30 days of around, closest first (at most 20).
func LendingCandidatesInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, want LendingMatch, around time.Time) ([]LendingCandidate, error) {
	typ := ledger.TypeIncome
	if want.Direction == ledger.Outflow {
		typ = ledger.TypeExpense
	}
	out := []LendingCandidate{}
	for _, a := range want.Amounts {
		rows, err := loadConvRows(ctx, tx, `t.user_id = $1 and t.type = $2 and t.direction = $3 and t.status = 'posted' and t.amount_minor = $4
			and t.currency = $5 and t.local_date between $6::date - $7::int and $6::date + $7::int and not `+lendingLinkedElsewhere+`
			order by abs(t.local_date - $6::date), t.occurred_at desc limit 40`,
			uid, typ, want.Direction, a.AmountMinor, a.Currency, around, lendingWindowDays)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if transfer.Ineligibility(r.leg, want.Direction) != "" {
				continue
			}
			out = append(out, LendingCandidate{TransactionID: r.id, AccountID: r.account, AccountName: r.leg.AccountName, Type: r.leg.Type,
				Direction: r.leg.Direction, Amount: m(r.leg.AmountMinor, r.leg.Currency), LocalDate: LocalDateString(r.leg.Date),
				Description: r.description, MerchantName: r.merchant, Source: r.source})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return absDays(out[i].LocalDate, around) < absDays(out[j].LocalDate, around)
	})
	if len(out) > 20 {
		out = out[:20]
	}
	return out, nil
}

func absDays(d string, around time.Time) int {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return 1 << 30
	}
	n := int(t.Sub(time.Date(around.Year(), around.Month(), around.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
	if n < 0 {
		return -n
	}
	return n
}

// LinkExistingLendingInTx turns one of the caller's own transactions into
// their side of a loan or repayment instead of recording a new one (for
// example a bank transfer already imported from a statement). It must be a
// posted expense (money out) or income (money in) of an accepted amount,
// eligible like a transfer leg and not used by another feature; it is re-typed to lending_transfer
// (uncategorized) so it stays in the balance and leaves income and
// spending, exactly like a lending transfer Montra records (ADR-052). The
// balance does not change. A transaction that is already a lending
// transfer is refused (409 transaction_already_linked), so one transaction
// never stands for two loans or repayments.
func (s *Service) LinkExistingLendingInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, want LendingMatch, field string) error {
	t, err := lockTx(ctx, tx, id, uid)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == apperr.CodeNotFound {
			return apperr.FieldError(field, "Choose one of your transactions.")
		}
		return err
	}
	if t.Type == ledger.TypeLendingTransfer {
		return apperr.ConflictCode("transaction_already_linked", "This transaction is already recorded as money lent, borrowed or repaid.", nil)
	}
	rows, err := loadConvRows(ctx, tx, `t.id = $1 and t.user_id = $2`, id, uid)
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return apperr.FieldError(field, "Choose one of your transactions.")
	}
	r := rows[0]
	if reason := transfer.Ineligibility(r.leg, want.Direction); reason != "" {
		return apperr.Rule("lending_link_ineligible", "This transaction cannot be linked to the loan: "+lendingIneligible(reason, want.Direction),
			map[string]string{"reason": reason, "direction": want.Direction})
	}
	var elsewhere bool
	if err := tx.QueryRow(ctx, `select `+lendingLinkedElsewhere+` from transactions t where t.id = $1`, id).Scan(&elsewhere); err != nil {
		return err
	}
	if elsewhere {
		return apperr.Rule("lending_link_ineligible", "This transaction cannot be linked to the loan: "+lendingIneligible(LendingLinkedElsewhere, want.Direction),
			map[string]string{"reason": LendingLinkedElsewhere, "direction": want.Direction})
	}
	if !want.accepts(t.Amount, t.Currency) {
		params := map[string]string{"amount": money.Format(want.Amounts[0].AmountMinor, want.Amounts[0].Currency), "currency": want.Amounts[0].Currency}
		return apperr.Rule("lending_link_amount_mismatch", "The transaction must have exactly the loan's amount and currency.", params)
	}
	nv := t.Version + 1
	if _, err := tx.Exec(ctx, `update transactions set type = $2, category_id = null, version = $3 where id = $1`, id, ledger.TypeLendingTransfer, nv); err != nil {
		return err
	}
	changes := diff{}
	changes.add("type", t.Type, ledger.TypeLendingTransfer)
	changes.add("category_id", deref(t.CategoryID), nil)
	if err := txAudit(ctx, tx, uid, id, "user", "linked_to_loan", nv, changes); err != nil {
		return err
	}
	return emitLegUpdated(ctx, tx, uid, r)
}

// lendingIneligible explains a refused link (English; clients localize by
// params.reason).
func lendingIneligible(reason, dir string) string {
	switch reason {
	case transfer.IneligibleType, transfer.IneligibleDirection:
		if dir == ledger.Outflow {
			return "choose an expense (money that left your account)."
		}
		return "choose an income (money that arrived in your account)."
	case transfer.IneligibleVoided:
		return "it is deleted."
	case transfer.IneligibleNotPosted:
		return "it is still pending or a draft."
	case transfer.IneligibleAlreadyTransfer:
		return "it is part of a transfer."
	case transfer.IneligibleGroupLinked:
		return "it is linked to a group expense or settlement."
	case transfer.IneligibleHasRefunds:
		return "it has refunds or reimbursements linked to it."
	case transfer.IneligibleSubscriptionLinked:
		return "it is recorded as a subscription payment."
	case transfer.IneligibleGoalLinked:
		return "it is recorded as a goal contribution."
	case transfer.IneligibleRecurringLinked:
		return "it was generated by a recurring rule."
	case transfer.IneligibleAccountInactive:
		return "its account is archived or closed."
	case LendingLinkedElsewhere:
		return "another feature already uses it (a loan EMI, reimbursement, kitty, investment, gift, owned item or cash envelope); unlink it there first."
	}
	return "it is not eligible."
}
