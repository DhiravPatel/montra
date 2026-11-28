package loans

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// Matching rule for EMI suggestions (spec §1.5 A): the same account or
// payee, an amount within ±1 % and a date within ±5 days.
const (
	matchAmountBP = 100 // ±1 %
	matchDays     = 5
)

// txFacts are what linking needs to know about a transaction.
type txFacts struct {
	ID          uuid.UUID
	AccountID   uuid.UUID
	Amount      int64
	Currency    string
	Applied     int64 // already applied to installments (active links)
	LocalDate   time.Time
	Type        string
	Direction   string
	Description *string
	Merchant    *string
	AccountName string
}

// eligibleTransaction reads one of the caller's own posted transactions in
// the loan's currency (it may be on any of their accounts).
func eligibleTransaction(ctx context.Context, tx pgx.Tx, uid uuid.UUID, l *loanRow, id uuid.UUID, field string) (*txFacts, error) {
	var t txFacts
	var status string
	var deleted bool
	var owner uuid.UUID
	err := tx.QueryRow(ctx, `select t.id, t.user_id, t.account_id, t.amount_minor, t.currency, t.local_date, t.type, t.direction, t.status,
		t.deleted_at is not null, t.description, m.name, a.name,
		coalesce((select sum(k.amount_minor) from loan_installment_links k where k.transaction_id = t.id and k.removed_at is null), 0)::bigint
		from transactions t join financial_accounts a on a.id = t.account_id left join merchants m on m.id = t.merchant_id where t.id = $1`, id).
		Scan(&t.ID, &owner, &t.AccountID, &t.Amount, &t.Currency, &t.LocalDate, &t.Type, &t.Direction, &status, &deleted, &t.Description, &t.Merchant,
			&t.AccountName, &t.Applied)
	if database.IsNoRows(err) || (err == nil && owner != uid) {
		return nil, apperr.FieldError(field, "Choose one of your transactions.")
	}
	if err != nil {
		return nil, err
	}
	if status != "posted" || deleted {
		return nil, apperr.Rule("transaction_not_eligible", "Choose a posted transaction (not voided or deleted).", map[string]string{"reason": "not_posted"})
	}
	if t.Currency != l.Currency {
		return nil, apperr.Rule("transaction_not_eligible", "Choose a transaction in the loan's currency.", map[string]string{"reason": "currency"})
	}
	if t.Type == "adjustment" || t.Type == "opening_balance" {
		return nil, apperr.Rule("transaction_not_eligible", "A balance adjustment is not a payment.", map[string]string{"reason": "adjustment"})
	}
	t.LocalDate = loancalc.Day(t.LocalDate)
	return &t, nil
}

// LoanCandidate is a transaction that could be an installment's payment.
type LoanCandidate struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	AccountID     uuid.UUID      `json:"account_id"`
	AccountName   string         `json:"account_name"`
	Amount        apitypes.Money `json:"amount" doc:"What is left of the transaction to apply"`
	LocalDate     string         `json:"local_date"`
	Description   *string        `json:"description,omitempty"`
	MerchantName  *string        `json:"merchant_name,omitempty"`
	DaysOff       int            `json:"days_off" doc:"Days from the due date (negative: before it)"`
	AmountOffBP   int64          `json:"amount_off_bp" doc:"|amount − due| ÷ due in basis points (100 = 1 %)"`
	Reasons       []string       `json:"reasons" enum:"same_account,same_payee" doc:"Why am I seeing this: paid into the loan's account, or the payee or description names the lender"`
}

// LoanSuggestion lists likely payments for one installment.
type LoanSuggestion struct {
	InstallmentNumber int             `json:"installment_number"`
	DueOn             string          `json:"due_on"`
	Amount            apitypes.Money  `json:"amount" doc:"The installment"`
	Remaining         apitypes.Money  `json:"remaining" doc:"What is still due on it"`
	Status            string          `json:"status" enum:"upcoming,due,partially_paid,overdue"`
	Candidates        []LoanCandidate `json:"candidates" doc:"Closest first, at most 3; each transaction is suggested for one installment only"`
}

// LoanSuggestions are the match suggestions for a loan's past and current EMIs.
type LoanSuggestions struct {
	Rule        string           `json:"rule" doc:"The fixed matching rule (English; localize by rule_code)"`
	RuleCode    string           `json:"rule_code" enum:"same_account_or_payee_1pct_5days"`
	Suggestions []LoanSuggestion `json:"suggestions"`
}

// Suggestions matches transactions to installments due up to 5 days from
// now that are not covered yet: paid into the loan's account (or naming
// the lender as payee or in the description), within ±1 % of the amount
// and ±5 days of the due date, and not already applied in full elsewhere.
func (s *Service) Suggestions(ctx context.Context, id uuid.UUID) (*LoanSuggestions, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := &LoanSuggestions{Rule: "Same account or payee, amount within ±1 %, date within ±5 days of the due date.",
		RuleCode: "same_account_or_payee_1pct_5days", Suggestions: []LoanSuggestion{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		l, err := load(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		v, err := newView(ctx, tx, l, s.today(u.Loc))
		if err != nil {
			return err
		}
		out.Suggestions, err = suggest(ctx, tx, uid, v)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

func suggest(ctx context.Context, tx pgx.Tx, uid uuid.UUID, v *view) ([]LoanSuggestion, error) {
	l := v.l
	var open []loancalc.Row
	for _, r := range v.rows {
		if !payable(r) || r.Due.After(v.today.AddDate(0, 0, matchDays)) {
			continue
		}
		switch v.status(r) {
		case InstOverdue, InstDue, InstPartial, InstUpcoming:
			open = append(open, r)
		}
	}
	if len(open) == 0 {
		return []LoanSuggestion{}, nil
	}
	from, to := open[0].Due.AddDate(0, 0, -matchDays), open[len(open)-1].Due.AddDate(0, 0, matchDays)
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(l.LenderLabel)) + "%"
	rows, err := tx.Query(ctx, `select t.id, t.account_id, a.name, t.amount_minor, t.local_date, t.type, t.direction, t.description, m.name,
		t.account_id = $2 and t.direction = 'inflow',
		t.direction = 'outflow' and (m.name ilike $6 escape '\' or t.description ilike $6 escape '\'),
		coalesce((select sum(k.amount_minor) from loan_installment_links k where k.transaction_id = t.id and k.removed_at is null), 0)::bigint
		from transactions t join financial_accounts a on a.id = t.account_id left join merchants m on m.id = t.merchant_id
		where t.user_id = $1 and t.status = 'posted' and t.deleted_at is null and t.currency = $3 and t.local_date between $4 and $5
		  and t.type not in ('adjustment','opening_balance')
		  and ((t.account_id = $2 and t.direction = 'inflow')
		    or (t.direction = 'outflow' and (m.name ilike $6 escape '\' or t.description ilike $6 escape '\')
		        and not (t.transfer_id is not null and exists (select 1 from transactions o where o.transfer_id = t.transfer_id and o.id <> t.id
		          and o.account_id = $2))))
		order by t.local_date, t.id limit 2000`, uid, l.AccountID, l.Currency, from, to, pattern)
	if err != nil {
		return nil, err
	}
	type cand struct {
		LoanCandidate
		left int64
		date time.Time
	}
	var cands []cand
	for rows.Next() {
		var c cand
		var amount, applied int64
		var typ, dir string
		var sameAcct, samePayee bool
		if err := rows.Scan(&c.TransactionID, &c.AccountID, &c.AccountName, &amount, &c.date, &typ, &dir, &c.Description, &c.MerchantName,
			&sameAcct, &samePayee, &applied); err != nil {
			rows.Close()
			return nil, err
		}
		c.left, c.date = amount-applied, loancalc.Day(c.date)
		if c.left <= 0 {
			continue
		}
		c.Reasons = []string{}
		if sameAcct {
			c.Reasons = append(c.Reasons, "same_account")
		}
		if samePayee {
			c.Reasons = append(c.Reasons, "same_payee")
		}
		c.Amount, c.LocalDate = l.money(c.left), dateStr(c.date)
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	used := map[uuid.UUID]bool{}
	out := []LoanSuggestion{}
	for _, r := range open {
		remaining := r.Installment - v.paid(r.N)
		var picks []cand
		for _, c := range cands {
			if used[c.TransactionID] {
				continue
			}
			days := int(c.date.Sub(r.Due).Hours() / 24)
			if days < -matchDays || days > matchDays {
				continue
			}
			off, ok := within(c.left, r.Installment)
			if !ok {
				if off2, ok2 := within(c.left, remaining); ok2 && remaining != r.Installment {
					off, ok = off2, true
				}
			}
			if !ok {
				continue
			}
			c.DaysOff, c.AmountOffBP = days, off
			picks = append(picks, c)
		}
		sort.SliceStable(picks, func(i, j int) bool {
			ai, aj := abs(picks[i].DaysOff), abs(picks[j].DaysOff)
			if ai != aj {
				return ai < aj
			}
			return picks[i].AmountOffBP < picks[j].AmountOffBP
		})
		if len(picks) > 3 {
			picks = picks[:3]
		}
		if len(picks) == 0 {
			continue
		}
		used[picks[0].TransactionID] = true
		sg := LoanSuggestion{InstallmentNumber: r.N, DueOn: dateStr(r.Due), Amount: l.money(r.Installment), Remaining: l.money(remaining),
			Status: v.status(r)}
		for _, p := range picks {
			sg.Candidates = append(sg.Candidates, p.LoanCandidate)
		}
		out = append(out, sg)
	}
	return out, nil
}

// within reports whether amount is within ±1 % of due, with the
// difference in basis points.
func within(amount, due int64) (int64, bool) {
	if due <= 0 {
		return 0, false
	}
	diff := amount - due
	if diff < 0 {
		diff = -diff
	}
	// |diff| ≤ 1 % of due  ⇔  10,000·|diff| ≤ 100·due (exact; no division).
	if diff*10_000 > matchAmountBP*due {
		return 0, false
	}
	return diff * 10_000 / due, true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// LoanLinkInput links a transaction to an installment.
type LoanLinkInput struct {
	InstallmentNumber int       `json:"installment_number" minimum:"1" maximum:"600"`
	TransactionID     uuid.UUID `json:"transaction_id"`
	Amount            string    `json:"amount,omitempty" doc:"The part of the transaction to apply (default: what is left of the installment, at most what is left of the transaction). Partial payments are allowed"`
	Source            string    `json:"source,omitempty" enum:"suggestion,manual," doc:"Default manual"`
}

// LoanLinksCreate links transactions to installments ("This is EMI #14").
type LoanLinksCreate struct {
	Version int32           `json:"version" minimum:"1" doc:"The loan's version"`
	Links   []LoanLinkInput `json:"links" minItems:"1" maxItems:"120"`
}

// Link links transactions to installments (idempotent; version required).
// A link is a record only: no balance changes. An installment covered in
// full is paid; the loan closes when every installment is paid.
func (s *Service) Link(ctx context.Context, id uuid.UUID, key string, in LoanLinksCreate) (*LoanDetail, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out LoanDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "loans.links.create", struct {
			ID uuid.UUID
			In LoanLinksCreate
		}{id, in}, func() (LoanDetail, error) {
			l, err := lockLoan(ctx, tx, uid, id, in.Version)
			if err != nil {
				return LoanDetail{}, err
			}
			u, err := finance.LoadUser(ctx, tx, uid)
			if err != nil {
				return LoanDetail{}, err
			}
			v, err := newView(ctx, tx, l, s.today(u.Loc))
			if err != nil {
				return LoanDetail{}, err
			}
			byN := map[int]loancalc.Row{}
			for _, r := range v.rows {
				byN[r.N] = r
			}
			applied := map[int]int64{}
			txLeft := map[uuid.UUID]int64{}
			var numbers []int
			for i, k := range in.Links {
				field := "body.links[" + itoa(i) + "]"
				r, ok := byN[k.InstallmentNumber]
				if !ok || !payable(r) {
					return LoanDetail{}, apperr.Rule("installment_not_payable", "This installment does not ask for a payment (a skipped month or not in the schedule).",
						map[string]string{"installment": itoa(k.InstallmentNumber)})
				}
				t, err := eligibleTransaction(ctx, tx, uid, l, k.TransactionID, field+".transaction_id")
				if err != nil {
					return LoanDetail{}, err
				}
				left, seen := txLeft[t.ID]
				if !seen {
					left = t.Amount - t.Applied
				}
				due := r.Installment - v.paid(r.N) - applied[r.N]
				var amount int64
				if strings.TrimSpace(k.Amount) != "" {
					if amount, err = parseAmount(field+".amount", k.Amount, l.Currency); err != nil {
						return LoanDetail{}, err
					}
				} else {
					if due <= 0 {
						return LoanDetail{}, apperr.Rule("installment_already_covered", "This installment is already paid in full.",
							map[string]string{"installment": itoa(r.N)})
					}
					amount = min(due, left)
				}
				if amount > left || amount <= 0 {
					return LoanDetail{}, apperr.Rule("link_exceeds_transaction", "More than what is left of this transaction would be applied.",
						map[string]string{"transaction_left": itoa64(left)})
				}
				source := k.Source
				if source == "" {
					source = "manual"
				}
				tag, err := tx.Exec(ctx, `insert into loan_installment_links (loan_id, user_id, installment_number, transaction_id, amount_minor, source)
					values ($1,$2,$3,$4,$5,$6) on conflict (loan_id, installment_number, transaction_id) where removed_at is null do nothing`,
					l.ID, uid, r.N, t.ID, amount, source)
				if err != nil {
					return LoanDetail{}, err
				}
				if tag.RowsAffected() == 0 {
					return LoanDetail{}, apperr.ConflictCode("installment_link_exists", "This transaction is already linked to this installment.",
						map[string]string{"installment": itoa(r.N)})
				}
				txLeft[t.ID] = left - amount
				applied[r.N] += amount
				numbers = append(numbers, r.N)
			}
			if err := bump(ctx, tx, l.ID); err != nil {
				return LoanDetail{}, err
			}
			if err := history(ctx, tx, uid, l.ID, "links_added", nil, map[string]any{"installments": numbers}); err != nil {
				return LoanDetail{}, err
			}
			if err := s.audit(ctx, tx, uid, l.ID, "links_added", map[string]any{"installments": numbers}); err != nil {
				return LoanDetail{}, err
			}
			if err := s.settle(ctx, tx, uid, l.ID); err != nil {
				return LoanDetail{}, err
			}
			d, err := s.detail(ctx, tx, uid, l.ID)
			if err != nil {
				return LoanDetail{}, err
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

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }

// Unlink removes a link (kept as history; version required).
func (s *Service) Unlink(ctx context.Context, id, linkID uuid.UUID, version int32) (*LoanDetail, error) {
	return s.change(ctx, id, func(tx pgx.Tx, uid uuid.UUID) error {
		l, err := lockLoan(ctx, tx, uid, id, version)
		if err != nil {
			return err
		}
		var n int16
		err = tx.QueryRow(ctx, `update loan_installment_links set removed_at = now() where id = $1 and loan_id = $2 and removed_at is null
			returning installment_number`, linkID, l.ID).Scan(&n)
		if database.IsNoRows(err) {
			return apperr.NotFound("loan link")
		}
		if err != nil {
			return err
		}
		if err := bump(ctx, tx, l.ID); err != nil {
			return err
		}
		if err := history(ctx, tx, uid, l.ID, "link_removed", nil, map[string]any{"installment": int(n)}); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, uid, l.ID, "link_removed", map[string]any{"installment": int(n), "link_id": linkID}); err != nil {
			return err
		}
		return s.settle(ctx, tx, uid, l.ID)
	})
}
