package insurance

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/inscalc"
	moneyfmt "montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// InsurancePremiumExpenseInput records the premium as a new expense from
// the due row.
type InsurancePremiumExpenseInput struct {
	AccountID   uuid.UUID  `json:"account_id" doc:"One of your accounts in the policy's currency that is not closed"`
	PaidOn      string     `json:"paid_on,omitempty" doc:"YYYY-MM-DD (default today)"`
	Amount      string     `json:"amount,omitempty" doc:"Default: the premium"`
	CategoryID  *uuid.UUID `json:"category_id,omitempty"`
	Description string     `json:"description,omitempty" maxLength:"200" doc:"Default \"Insurance premium\""`
}

// InsurancePremiumPayInput pays one premium (idempotent): give the
// transaction that paid it, or expense to record one now.
type InsurancePremiumPayInput struct {
	DueOn         string                        `json:"due_on" doc:"YYYY-MM-DD: a due date of the current term (422 not_a_due_date otherwise)"`
	TransactionID *uuid.UUID                    `json:"transaction_id,omitempty" doc:"Your posted expense in the policy's currency. A transaction pays at most one premium (409 transaction_already_linked). Linking never changes the transaction"`
	Expense       *InsurancePremiumExpenseInput `json:"expense,omitempty" doc:"Record the expense now, prefilled from the due row, and link it"`
}

// errTxMismatch is the 422 for a transaction that cannot pay a premium.
func errTxMismatch(reason string) error {
	return apperr.Rule("transaction_mismatch", "This transaction cannot pay the premium (it must be your posted expense in the policy's currency).",
		map[string]string{"reason": reason, "field": "body.transaction_id"})
}

func errAlreadyLinked() error {
	return apperr.ConflictCode("transaction_already_linked", "This transaction already pays another premium.", nil)
}

// premiumTx is the transaction about to pay a premium.
type premiumTx struct {
	ID     uuid.UUID
	Amount int64
	Date   time.Time
}

// checkPremiumTx validates a transaction for a premium: the caller's own
// posted expense in the policy's currency that pays no other premium.
func checkPremiumTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, cur string) (*premiumTx, error) {
	out := &premiumTx{ID: id}
	var tcur, dir, status, typ string
	var deleted bool
	err := tx.QueryRow(ctx, `select amount_minor, currency, direction, status, type, deleted_at is not null, local_date from transactions
		where id = $1 and user_id = $2`, id, uid).Scan(&out.Amount, &tcur, &dir, &status, &typ, &deleted, &out.Date)
	if database.IsNoRows(err) {
		return nil, apperr.FieldError("body.transaction_id", "Choose one of your transactions.")
	}
	if err != nil {
		return nil, err
	}
	switch {
	case deleted || status != "posted":
		return nil, errTxMismatch("status")
	case tcur != cur:
		return nil, errTxMismatch("currency")
	case typ != "expense" || dir != "outflow":
		return nil, errTxMismatch("direction")
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from insurance_premium_payments where transaction_id = $1 and removed_at is null)`, id).
		Scan(&taken); err != nil {
		return nil, err
	}
	if taken {
		return nil, errAlreadyLinked()
	}
	return out, nil
}

// PayPremium pays one premium of the current term by linking a
// transaction, or by recording the expense now (R2). Paying advances the
// next due date; the transaction itself is never changed.
func (s *Service) PayPremium(ctx context.Context, key string, id uuid.UUID, in InsurancePremiumPayInput) (*InsurancePolicyDetail, bool, error) {
	due, err := dateField("body.due_on", in.DueOn)
	if err != nil {
		return nil, false, err
	}
	if (in.TransactionID == nil) == (in.Expense == nil) {
		return nil, false, apperr.FieldError("body.transaction_id", "Choose the transaction that paid it, or record the expense now.")
	}
	var desc *string
	if in.Expense != nil {
		if desc, err = cleanText("body.expense.description", in.Expense.Description, 200); err != nil {
			return nil, false, err
		}
	}
	return idemDetail(ctx, s, key, "insurance.premiums.pay", struct {
		ID uuid.UUID
		In InsurancePremiumPayInput
	}{id, in}, func(tx pgx.Tx, uid uuid.UUID) (uuid.UUID, error) {
		p, err := loadPolicy(ctx, tx, uid, id, true)
		if err != nil {
			return uuid.Nil, err
		}
		if p.Status != StatusActive {
			return uuid.Nil, errPolicyEnded()
		}
		if !p.Term.hasPremium() {
			return uuid.Nil, apperr.Rule("no_premium_schedule", "This policy has no premium schedule. Add the premium and its frequency first.", nil)
		}
		if !inscalc.Scheduled(p.terms(), due) {
			return uuid.Nil, apperr.FieldCode("body.due_on", "not_a_due_date", "Choose one of the policy's premium dates.", nil)
		}
		// One live payment per due date. A payment whose transaction was
		// voided or deleted no longer pays: it steps aside (kept as history).
		pays, err := loadPayments(ctx, tx, uid, []uuid.UUID{id}, false)
		if err != nil {
			return uuid.Nil, err
		}
		if len(pays[id]) >= maxPayments {
			return uuid.Nil, limitReached("insurance_premium_payments", maxPayments, "A policy can keep up to 2000 premium payments.")
		}
		for i := range pays[id] {
			pp := &pays[id][i]
			if pp.RemovedAt != nil || pp.TermNo != p.CurrentTerm || !pp.DueOn.Equal(due) {
				continue
			}
			if pp.counts() {
				return uuid.Nil, apperr.ConflictCode("premium_already_paid", "This premium is already paid.", map[string]string{"due_on": dateStr(due)})
			}
			if _, err := tx.Exec(ctx, `update insurance_premium_payments set removed_at = now() where id = $1`, pp.ID); err != nil {
				return uuid.Nil, err
			}
		}
		source := "linked"
		var pt *premiumTx
		if in.TransactionID != nil {
			if pt, err = checkPremiumTx(ctx, tx, uid, *in.TransactionID, p.Currency); err != nil {
				return uuid.Nil, err
			}
		} else {
			source = "recorded"
			if pt, err = s.recordExpense(ctx, tx, uid, p, in.Expense, desc); err != nil {
				return uuid.Nil, err
			}
		}
		var pid uuid.UUID
		err = tx.QueryRow(ctx, `insert into insurance_premium_payments (policy_id, user_id, term_no, due_on, amount_minor, paid_on, transaction_id,
			source) values ($1,$2,$3,$4,$5,$6,$7,$8) returning id`, id, uid, p.CurrentTerm, due, pt.Amount, pt.Date, pt.ID, source).Scan(&pid)
		if database.IsUniqueViolation(err, "insurance_premium_payments_transaction_key") {
			return uuid.Nil, errAlreadyLinked()
		}
		if database.IsUniqueViolation(err, "insurance_premium_payments_due_key") {
			return uuid.Nil, apperr.ConflictCode("premium_already_paid", "This premium is already paid.", map[string]string{"due_on": dateStr(due)})
		}
		if err != nil {
			return uuid.Nil, err
		}
		if err := bump(ctx, tx, id); err != nil {
			return uuid.Nil, err
		}
		return id, record(ctx, tx, uid, "insurance_premium", pid, "paid", map[string]any{"policy_id": id, "due_on": dateStr(due), "source": source})
	})
}

// recordExpense creates the premium expense from the due row and returns
// it for linking.
func (s *Service) recordExpense(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p *policy, in *InsurancePremiumExpenseInput, desc *string) (
	*premiumTx, error) {
	if s.Finance == nil {
		return nil, apperr.Rule("expense_unavailable", "Recording the expense is not available right now. Link an existing transaction instead.", nil)
	}
	var acur, status string
	err := tx.QueryRow(ctx, `select currency, status from financial_accounts where id = $1 and user_id = $2`, in.AccountID, uid).Scan(&acur, &status)
	if database.IsNoRows(err) {
		return nil, apperr.FieldError("body.expense.account_id", "Choose one of your accounts.")
	}
	if err != nil {
		return nil, err
	}
	if status == "closed" || acur != p.Currency {
		return nil, apperr.Rule("account_not_eligible", "Choose an account in the policy's currency that is not closed.",
			map[string]string{"account_currency": acur})
	}
	today, err := s.userToday(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	date := today
	if in.PaidOn != "" {
		if date, err = dateField("body.expense.paid_on", in.PaidOn); err != nil {
			return nil, err
		}
		if date.After(today) {
			return nil, apperr.FieldError("body.expense.paid_on", "The payment date cannot be in the future.")
		}
	}
	amt := *p.Term.Premium
	if in.Amount != "" {
		if amt, err = amount("body.expense.amount", in.Amount, p.Currency); err != nil {
			return nil, err
		}
	}
	text := "Insurance premium"
	if desc != nil {
		text = *desc
	}
	txID, err := s.Finance.CreateInTx(ctx, tx, uid, finance.TransactionInput{Type: "expense", AccountID: in.AccountID,
		Amount: moneyfmt.Format(amt, p.Currency), LocalDate: dateStr(date), CategoryID: in.CategoryID, Description: text}, "manual", nil)
	if err != nil {
		return nil, err
	}
	return &premiumTx{ID: txID, Amount: amt, Date: date}, nil
}

// RemovePayment takes a premium payment back (it stays as history): the
// premium is unpaid again and its transaction is free to pay another one.
// The transaction itself is not touched.
func (s *Service) RemovePayment(ctx context.Context, id, paymentID uuid.UUID) (*InsurancePolicyDetail, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *InsurancePolicyDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := loadPolicy(ctx, tx, uid, id, true); err != nil {
			return err
		}
		var removed bool
		err := tx.QueryRow(ctx, `select removed_at is not null from insurance_premium_payments where id = $1 and policy_id = $2 and user_id = $3
			for update`, paymentID, id, uid).Scan(&removed)
		if database.IsNoRows(err) {
			return apperr.NotFound("premium payment")
		}
		if err != nil {
			return err
		}
		if removed {
			return apperr.ConflictCode("already_removed", "This payment was already removed.", nil)
		}
		if _, err := tx.Exec(ctx, `update insurance_premium_payments set removed_at = now() where id = $1`, paymentID); err != nil {
			return err
		}
		if err := bump(ctx, tx, id); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, "insurance_premium", paymentID, "removed", map[string]any{"policy_id": id}); err != nil {
			return err
		}
		out, err = s.detailInTx(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// InsurancePremiumCandidatesInput asks which transactions could pay a
// premium.
type InsurancePremiumCandidatesInput struct {
	ID    uuid.UUID `path:"id"`
	DueOn string    `query:"due_on" required:"true" doc:"YYYY-MM-DD: the premium's due date"`
}

// InsurancePremiumCandidate is a transaction that could pay a premium.
type InsurancePremiumCandidate struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	LocalDate     string         `json:"local_date"`
	Amount        apitypes.Money `json:"amount"`
	Description   *string        `json:"description,omitempty"`
	MerchantName  *string        `json:"merchant_name,omitempty"`
	AccountID     uuid.UUID      `json:"account_id"`
	AccountName   string         `json:"account_name"`
	ExactAmount   bool           `json:"exact_amount" doc:"The amount equals the premium"`
	DaysFromDue   int            `json:"days_from_due" doc:"Transaction date − due date"`
}

const candidateWindowDays = 45

// PremiumCandidates lists the caller's posted expenses in the policy's
// currency within 45 days of the due date that pay no premium yet: exact
// amounts first, then the closest dates (at most 20).
func (s *Service) PremiumCandidates(ctx context.Context, in InsurancePremiumCandidatesInput) ([]InsurancePremiumCandidate, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	due, err := dateField("query.due_on", in.DueOn)
	if err != nil {
		return nil, err
	}
	out := []InsurancePremiumCandidate{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := loadPolicy(ctx, tx, uid, in.ID, false)
		if err != nil {
			return err
		}
		var premium int64
		if p.Term.Premium != nil {
			premium = *p.Term.Premium
		}
		rows, err := tx.Query(ctx, `select t.id, t.local_date, t.amount_minor, t.description, m.name, t.account_id, a.name
			from transactions t join financial_accounts a on a.id = t.account_id left join merchants m on m.id = t.merchant_id
			where t.user_id = $1 and t.status = 'posted' and t.deleted_at is null and t.type = 'expense' and t.direction = 'outflow'
			and t.currency = $2 and t.local_date between $3::date - $5::int and $3::date + $5::int
			and not exists (select 1 from insurance_premium_payments pp where pp.transaction_id = t.id and pp.removed_at is null)
			order by (t.amount_minor = $4) desc, abs(t.local_date - $3::date), t.local_date desc, t.id limit 20`,
			uid, p.Currency, due, premium, candidateWindowDays)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c InsurancePremiumCandidate
			var d time.Time
			var amt int64
			if err := rows.Scan(&c.TransactionID, &d, &amt, &c.Description, &c.MerchantName, &c.AccountID, &c.AccountName); err != nil {
				return err
			}
			c.LocalDate, c.Amount, c.ExactAmount, c.DaysFromDue = dateStr(d), money(amt, p.Currency), amt == premium, inscalc.DaysBetween(due, d)
			out = append(out, c)
		}
		return rows.Err()
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].ExactAmount && !out[j].ExactAmount })
	return out, database.MapError(err)
}
