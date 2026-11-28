package cashdrawer

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cashcount"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// CashEnvelopeChoice picks an envelope: the default (the envelope linked to
// the category, else Unassigned), Unassigned, or a chosen envelope. It is
// shared with the transaction create request (finance.TransactionInput).
type CashEnvelopeChoice = finance.CashEnvelopeChoice

// CashCoverChoice says where a shortfall comes from when the chosen envelope
// would go below zero.
type CashCoverChoice = finance.CashCoverChoice

// CashExpenseInput records a cash expense paid from an envelope.
type CashExpenseInput struct {
	Amount        string             `json:"amount" doc:"Positive decimal in the account currency"`
	CategoryID    *uuid.UUID         `json:"category_id,omitempty"`
	Description   string             `json:"description,omitempty" maxLength:"500"`
	LocalDate     string             `json:"local_date,omitempty" doc:"YYYY-MM-DD; defaults to today"`
	Envelope      CashEnvelopeChoice `json:"envelope,omitempty"`
	Cover         CashCoverChoice    `json:"cover,omitempty" doc:"Take the shortfall from another envelope (or Unassigned) first"`
	AllowNegative bool               `json:"allow_negative,omitempty" doc:"Let the envelope go below zero instead"`
}

// CashEnvelopeAssignInput moves a cash transaction to another envelope.
type CashEnvelopeAssignInput struct {
	Envelope      CashEnvelopeChoice `json:"envelope" doc:"unassigned or envelope (default is only for new expenses)"`
	Cover         CashCoverChoice    `json:"cover,omitempty"`
	AllowNegative bool               `json:"allow_negative,omitempty"`
}

// CashEnvelopeSpendDTO is the result of paying from an envelope.
type CashEnvelopeSpendDTO struct {
	TransactionID   uuid.UUID            `json:"transaction_id"`
	EnvelopeID      *uuid.UUID           `json:"envelope_id,omitempty" doc:"Absent: Unassigned"`
	EnvelopeName    *string              `json:"envelope_name,omitempty"`
	EnvelopeBalance apitypes.Money       `json:"envelope_balance" doc:"The envelope's (or Unassigned's) balance afterwards"`
	Covered         *apitypes.Money      `json:"covered,omitempty" doc:"Moved in first from the cover envelope"`
	Board           CashEnvelopeBoardDTO `json:"board"`
}

// CashEnvelopeTransactionDTO is a cash transaction and the envelope it is paid
// from or into.
type CashEnvelopeTransactionDTO struct {
	TransactionID   uuid.UUID      `json:"transaction_id"`
	Type            string         `json:"type" enum:"expense,income,transfer,refund,reimbursement,adjustment,opening_balance,group_expense,settlement,lending_transfer,kitty_transfer"`
	Direction       string         `json:"direction" enum:"inflow,outflow"`
	Amount          apitypes.Money `json:"amount"`
	LocalDate       string         `json:"local_date"`
	Description     *string        `json:"description,omitempty"`
	DescriptionCode *string        `json:"description_code,omitempty" enum:"atm_withdrawal,cash_deposit,atm_fee,cash_count_unexplained" doc:"As on a transaction: show its label in your language when there is no description"`
	CategoryID      *uuid.UUID     `json:"category_id,omitempty"`
	CategoryName    *string        `json:"category_name,omitempty"`
	EnvelopeID      *uuid.UUID     `json:"envelope_id,omitempty" doc:"Absent: Unassigned"`
	EnvelopeName    *string        `json:"envelope_name,omitempty"`
	Assignment      string         `json:"assignment" enum:"chosen,category,unassigned" doc:"chosen: picked for this transaction; category: the envelope linked to its category"`
	Version         int32          `json:"version"`
}

// resolveChoice turns a choice into an envelope (nil = Unassigned).
func resolveChoice(envs []envRow, c CashEnvelopeChoice, categoryID *uuid.UUID, field string) (*envRow, error) {
	switch c.Mode {
	case "unassigned":
		return nil, nil
	case "envelope":
		if c.EnvelopeID == nil {
			return nil, apperr.FieldError(field+".envelope_id", "Choose an envelope.")
		}
		e := findEnv(envs, *c.EnvelopeID)
		if e == nil {
			return nil, apperr.FieldError(field+".envelope_id", "Choose an envelope of this drawer.")
		}
		if e.Status != "active" {
			return nil, apperr.Rule("envelope_archived", "This envelope is archived.", nil)
		}
		return e, nil
	}
	if categoryID != nil {
		for i := range envs {
			if envs[i].Status == "active" && envs[i].CategoryID != nil && *envs[i].CategoryID == *categoryID {
				return &envs[i], nil
			}
		}
	}
	return nil, nil
}

// coverShortfall checks whether spending amount from target leaves it below
// zero; it then takes the shortfall from the cover source, or refuses with
// envelope_would_go_negative unless allowNegative. coverField names the
// cover in field errors (body.cover, body.cash_envelope.cover).
func coverShortfall(ctx context.Context, tx pgx.Tx, uid uuid.UUID, a *cashAccount, envs []envRow, unassigned int64, target *envRow,
	amount int64, cover CashCoverChoice, allowNegative bool, coverField string) (int64, error) {
	available, targetKey := unassigned, "unassigned"
	var targetID *uuid.UUID
	if target != nil {
		available, targetKey, targetID = target.balance, target.ID.String(), &target.ID
	}
	short := cashcount.Shortfall(available, amount)
	if short == 0 {
		return 0, nil
	}
	if cover.Mode == "" || cover.Mode == "none" {
		if allowNegative {
			return 0, nil
		}
		shown := available
		if shown < 0 {
			shown = 0
		}
		return 0, apperr.Rule("envelope_would_go_negative", "This envelope does not hold enough. Take the rest from another envelope, or let it go below zero.",
			map[string]string{"envelope": targetKey, "available": money.Format(shown, a.Currency), "shortfall": money.Format(short, a.Currency),
				"currency": a.Currency})
	}
	var from *uuid.UUID
	switch cover.Mode {
	case "envelope":
		if cover.EnvelopeID == nil {
			return 0, apperr.FieldError(coverField+".envelope_id", "Choose the envelope to take the money from.")
		}
		e := findEnv(envs, *cover.EnvelopeID)
		if e == nil {
			return 0, apperr.FieldError(coverField+".envelope_id", "Choose an envelope of this drawer.")
		}
		if targetID != nil && e.ID == *targetID {
			return 0, apperr.FieldError(coverField+".envelope_id", "Take the money from another envelope.")
		}
		from = cover.EnvelopeID
	case "unassigned":
		if targetID == nil {
			return 0, apperr.FieldError(coverField+".mode", "The expense is paid from Unassigned: take the money from an envelope.")
		}
	}
	if err := moveBetween(ctx, tx, uid, a, envs, unassigned, from, targetID, short, "cover", ""); err != nil {
		return 0, err
	}
	return short, nil
}

// coverWithout is coverShortfall for a transaction already counted in the
// envelopes (a new or reassigned outflow txID of amount): it is first
// taken out of the envelope (or Unassigned) it counts in now, then target
// is checked.
func coverWithout(ctx context.Context, tx pgx.Tx, uid uuid.UUID, a *cashAccount, txID uuid.UUID, amount int64, target *envRow,
	cover CashCoverChoice, allowNegative bool, coverField string) (int64, error) {
	var current *uuid.UUID
	counted := true
	if err := tx.QueryRow(ctx, `select eid from (`+envelopeEffects+`) fx where fx.tid = $2`, a.ID, txID).Scan(&current); err != nil {
		if !database.IsNoRows(err) {
			return 0, err
		}
		counted = false // not in the envelopes (yet): nothing to take out
	}
	_, envs, unassigned, err := board(ctx, tx, a, false)
	if err != nil {
		return 0, err
	}
	if counted {
		if current == nil {
			unassigned += amount
		} else if e := findEnv(envs, *current); e != nil {
			e.balance += amount
		}
	}
	t := target
	if t != nil {
		t = findEnv(envs, t.ID)
	}
	return coverShortfall(ctx, tx, uid, a, envs, unassigned, t, amount, cover, allowNegative, coverField)
}

func (s *Service) spendResult(ctx context.Context, tx pgx.Tx, a *cashAccount, txID uuid.UUID, target *envRow, covered int64) (CashEnvelopeSpendDTO, error) {
	b, envs, unassigned, err := board(ctx, tx, a, false)
	if err != nil {
		return CashEnvelopeSpendDTO{}, err
	}
	out := CashEnvelopeSpendDTO{TransactionID: txID, EnvelopeBalance: m(unassigned, a.Currency), Board: *b}
	if target != nil {
		e := findEnv(envs, target.ID)
		out.EnvelopeID, out.EnvelopeName, out.EnvelopeBalance = &e.ID, &e.Name, e.Balance
	}
	if covered > 0 {
		c := m(covered, a.Currency)
		out.Covered = &c
	}
	return out, nil
}

// CreateExpense records a cash expense and the envelope it is paid from.
// When the envelope would go below zero the person is warned
// (envelope_would_go_negative) and can take the shortfall from another
// envelope first, or let it go negative.
func (s *Service) CreateExpense(ctx context.Context, accountID uuid.UUID, key string, in CashExpenseInput) (*CashEnvelopeSpendDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out CashEnvelopeSpendDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cash_drawer.expense:"+accountID.String(), in, func() (CashEnvelopeSpendDTO, error) {
			a, err := loadCashAccount(ctx, tx, uid, accountID, true)
			if err != nil {
				return CashEnvelopeSpendDTO{}, err
			}
			amount, err := finance.ParseAmount("body.amount", in.Amount, a.Currency)
			if err != nil {
				return CashEnvelopeSpendDTO{}, err
			}
			_, envs, unassigned, err := board(ctx, tx, a, false)
			if err != nil {
				return CashEnvelopeSpendDTO{}, err
			}
			target, err := resolveChoice(envs, in.Envelope, in.CategoryID, "body.envelope")
			if err != nil {
				return CashEnvelopeSpendDTO{}, err
			}
			covered, err := coverShortfall(ctx, tx, uid, a, envs, unassigned, target, amount, in.Cover, in.AllowNegative, "body.cover")
			if err != nil {
				return CashEnvelopeSpendDTO{}, err
			}
			var eid *uuid.UUID
			if target != nil {
				eid = &target.ID
			}
			// The envelope choice is recorded before Automation Rules run,
			// so they keep it (an assign_envelope rule skips: manual_value).
			txID, err := s.Finance.CreateInTxThen(ctx, tx, uid, finance.TransactionInput{Type: "expense", AccountID: a.ID, Amount: in.Amount,
				CategoryID: in.CategoryID, Description: strings.TrimSpace(in.Description), LocalDate: in.LocalDate}, "manual", nil,
				func(txID uuid.UUID) error {
					_, err := tx.Exec(ctx, `insert into cash_envelope_assignments (transaction_id, user_id, account_id, envelope_id) values ($1,$2,$3,$4)`,
						txID, uid, a.ID, eid)
					return err
				})
			if err != nil {
				return CashEnvelopeSpendDTO{}, err
			}
			return s.spendResult(ctx, tx, a, txID, target, covered)
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// AssignEnvelope moves a posted or pending cash transaction to another
// envelope (or Unassigned), with the same below-zero warning and cover.
func (s *Service) AssignEnvelope(ctx context.Context, txID uuid.UUID, in CashEnvelopeAssignInput) (*CashEnvelopeSpendDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if in.Envelope.Mode != "unassigned" && in.Envelope.Mode != "envelope" {
		return nil, apperr.FieldError("body.envelope.mode", "Choose unassigned or an envelope.")
	}
	var out CashEnvelopeSpendDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var accountID uuid.UUID
		var dir, status string
		var amount int64
		var deleted *time.Time
		if err := tx.QueryRow(ctx, `select account_id, direction, amount_minor, status, deleted_at from transactions where id = $1 and user_id = $2`,
			txID, uid).Scan(&accountID, &dir, &amount, &status, &deleted); err != nil {
			if database.IsNoRows(err) {
				return apperr.NotFound("transaction")
			}
			return err
		}
		a, err := loadCashAccount(ctx, tx, uid, accountID, true)
		if err != nil {
			return err
		}
		if deleted != nil || (status != "posted" && status != "pending") {
			return apperr.Rule("transaction_not_active", "Only posted or pending transactions are paid from an envelope.", nil)
		}
		envs, err := loadEnvelopes(ctx, tx, a.ID, a.Currency)
		if err != nil {
			return err
		}
		target, err := resolveChoice(envs, in.Envelope, nil, "body.envelope")
		if err != nil {
			return err
		}
		var current *uuid.UUID
		if err := tx.QueryRow(ctx, `select eid from (`+envelopeEffects+`) fx where fx.tid = $2`, a.ID, txID).Scan(&current); err != nil && !database.IsNoRows(err) {
			return err
		}
		same := (current == nil && target == nil) || (current != nil && target != nil && *current == target.ID)
		covered := int64(0)
		if !same && dir == "outflow" {
			// Take the transaction out of its current envelope first, then check the new one.
			if covered, err = coverWithout(ctx, tx, uid, a, txID, amount, target, in.Cover, in.AllowNegative, "body.cover"); err != nil {
				return err
			}
		}
		if !same {
			var eid *uuid.UUID
			if target != nil {
				eid = &target.ID
			}
			if _, err := tx.Exec(ctx, `insert into cash_envelope_assignments (transaction_id, user_id, account_id, envelope_id) values ($1,$2,$3,$4)
				on conflict (transaction_id) do update set account_id = excluded.account_id, envelope_id = excluded.envelope_id`,
				txID, uid, a.ID, eid); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "cash_drawer", EntityID: &a.ID, Action: "envelope_assigned",
				Changes: map[string]any{"transaction_id": txID, "from": current, "to": eid}}); err != nil {
				return err
			}
		}
		out, err = s.spendResult(ctx, tx, a, txID, target, covered)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// EnvelopeTransactions lists a cash account's latest posted and pending
// transactions with the envelope each one is paid from or into.
func (s *Service) EnvelopeTransactions(ctx context.Context, accountID uuid.UUID, limit int) ([]CashEnvelopeTransactionDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	out := []CashEnvelopeTransactionDTO{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		a, err := loadCashAccount(ctx, tx, uid, accountID, false)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `with fx as (`+envelopeEffects+`)
			select t.id, t.type, t.direction, t.amount_minor, t.local_date, t.description, t.category_id, c.name, fx.eid, e.name,
				case when asg.transaction_id is not null then (case when asg.envelope_id is null then 'unassigned' else 'chosen' end)
				     when fx.eid is not null then 'category' else 'unassigned' end, t.version, t.description_code
			from fx join transactions t on t.id = fx.tid left join cash_envelopes e on e.id = fx.eid
			left join categories c on c.id = t.category_id left join cash_envelope_assignments asg on asg.transaction_id = t.id
			order by t.local_date desc, t.created_at desc, t.id limit $2`, a.ID, limit)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (CashEnvelopeTransactionDTO, error) {
			var x CashEnvelopeTransactionDTO
			var amt int64
			var d time.Time
			err := r.Scan(&x.TransactionID, &x.Type, &x.Direction, &amt, &d, &x.Description, &x.CategoryID, &x.CategoryName, &x.EnvelopeID,
				&x.EnvelopeName, &x.Assignment, &x.Version, &x.DescriptionCode)
			x.Amount, x.LocalDate = m(amt, a.Currency), d.Format("2006-01-02")
			return x, err
		})
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// PayNewExpenseInTx records the envelope a cash expense created through
// POST /transactions (with cash_envelope) is paid from, inside the
// create's transaction (finance.Service.CashEnvelope): the chosen envelope,
// Unassigned, or by default the envelope linked to its category. As for a
// Cash Drawer expense, an envelope that would go below zero is refused
// (envelope_would_go_negative) unless cover takes the shortfall from
// another envelope first or allow_negative lets it go negative. The choice
// is stored explicitly, so the expense never moves silently later. A draft
// only remembers the choice (it is checked once it counts).
func (s *Service) PayNewExpenseInTx(ctx context.Context, tx pgx.Tx, uid, txID uuid.UUID, in finance.TransactionInput) (*finance.TransactionCashEnvelopeDTO, error) {
	const field = "body.cash_envelope"
	ce := in.CashEnvelope
	if ce == nil {
		return nil, nil
	}
	if in.Type != "expense" {
		return nil, apperr.FieldError(field, "Envelopes apply to cash expenses only.")
	}
	a, err := loadCashAccount(ctx, tx, uid, in.AccountID, true)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && (ae.Code == apperr.CodeNotFound || ruleCode(ae) == "not_cash_account") {
			return nil, apperr.FieldError(field, "Envelopes apply to expenses on your own cash accounts only.")
		}
		return nil, err
	}
	var status string
	var amount int64
	if err := tx.QueryRow(ctx, `select status, amount_minor from transactions where id = $1 and user_id = $2`, txID, uid).Scan(&status, &amount); err != nil {
		return nil, err
	}
	envs, err := loadEnvelopes(ctx, tx, a.ID, a.Currency)
	if err != nil {
		return nil, err
	}
	target, err := resolveChoice(envs, ce.Envelope, in.CategoryID, field+".envelope")
	if err != nil {
		return nil, err
	}
	covered := int64(0)
	if status == "posted" || status == "pending" {
		if covered, err = coverWithout(ctx, tx, uid, a, txID, amount, target, ce.Cover, ce.AllowNegative, field+".cover"); err != nil {
			return nil, err
		}
	}
	var eid *uuid.UUID
	if target != nil {
		eid = &target.ID
	}
	if _, err := tx.Exec(ctx, `insert into cash_envelope_assignments (transaction_id, user_id, account_id, envelope_id) values ($1,$2,$3,$4)
		on conflict (transaction_id) do update set account_id = excluded.account_id, envelope_id = excluded.envelope_id`,
		txID, uid, a.ID, eid); err != nil {
		return nil, err
	}
	r, err := s.spendResult(ctx, tx, a, txID, target, covered)
	if err != nil {
		return nil, err
	}
	return &finance.TransactionCashEnvelopeDTO{EnvelopeID: r.EnvelopeID, EnvelopeName: r.EnvelopeName, EnvelopeBalance: r.EnvelopeBalance,
		Covered: r.Covered}, nil
}

// ruleCode is the code of a DOMAIN_RULE_VIOLATION's first coded detail.
func ruleCode(e *apperr.Error) string {
	if e.Code != apperr.CodeDomainRule {
		return ""
	}
	for _, d := range e.Details {
		if d.Code != "" {
			return d.Code
		}
	}
	return ""
}
