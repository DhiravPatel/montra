package cards

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// CardManageInput starts managing a credit-card account here.
type CardManageInput struct {
	AccountID     uuid.UUID `json:"account_id" doc:"One of your credit-card accounts"`
	StatementDay  *int16    `json:"statement_day,omitempty" minimum:"1" maximum:"31" doc:"Sets the account's statement day (required when it has none)"`
	PaymentDueDay *int16    `json:"payment_due_day,omitempty" minimum:"1" maximum:"31" doc:"Sets the account's due day (required when it has none)"`
	CreditLimit   string    `json:"credit_limit,omitempty" doc:"Sets the account's credit limit"`
	Last4         string    `json:"last4,omitempty" maxLength:"40" doc:"Only the last 4 digits (422 masked_only otherwise); never the full number"`
}

// CardSettingsInput changes a card's settings (send only what changes).
type CardSettingsInput struct {
	Version         int32   `json:"version" minimum:"1" doc:"The card's current version (409 VERSION_CONFLICT when stale)"`
	CreditLimit     *string `json:"credit_limit,omitempty" doc:"The account's credit limit (more than 0); empty string clears it"`
	StatementDay    *int16  `json:"statement_day,omitempty" minimum:"1" maximum:"31" doc:"The account's statement day (the month's last day when shorter)"`
	PaymentDueDay   *int16  `json:"payment_due_day,omitempty" minimum:"1" maximum:"31" doc:"The account's due day"`
	Last4           *string `json:"last4,omitempty" maxLength:"40" doc:"The last 4 digits only (422 masked_only otherwise); empty string clears it"`
	APR             *string `json:"apr,omitempty" maxLength:"12" doc:"Annual percentage rate in percent, up to 4 decimals (\"42\", \"3.5\"); empty string clears it"`
	MinDuePercent   *string `json:"min_due_percent,omitempty" maxLength:"8" doc:"Minimum-due rule: percent of the balance, up to 2 decimals; send with min_due_floor; empty string clears the rule"`
	MinDueFloor     *string `json:"min_due_floor,omitempty" maxLength:"24" doc:"Minimum-due rule: at least this much (the card's currency)"`
	RemindDue       *bool   `json:"remind_due,omitempty"`
	RemindStatement *bool   `json:"remind_statement,omitempty"`
	RemindOverdue   *bool   `json:"remind_overdue,omitempty"`
}

// CardVersion carries a card's version for an action.
type CardVersion struct {
	Version int32 `json:"version" minimum:"1" doc:"The card's current version (409 VERSION_CONFLICT when stale)"`
}

// Manage starts managing a credit-card account (idempotent with
// Idempotency-Key). An archived card is restored; a managed one is
// returned as it is.
func (s *Service) Manage(ctx context.Context, key string, in CardManageInput) (*CardDetail, bool, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, false, err
	}
	l4, err := last4("body.last4", in.Last4)
	if err != nil {
		return nil, false, err
	}
	var out CardDetail
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cards.manage", in, func() (CardDetail, error) {
			var typ, status, cur string
			var sd, dd *int16
			err := tx.QueryRow(ctx, `select account_type, status, currency, statement_day, payment_due_day from financial_accounts
				where id = $1 and user_id = $2 for update`, in.AccountID, uid).Scan(&typ, &status, &cur, &sd, &dd)
			if database.IsNoRows(err) {
				return CardDetail{}, apperr.NotFound("account")
			}
			if err != nil {
				return CardDetail{}, err
			}
			if typ != "credit_card" {
				return CardDetail{}, apperr.Rule("card_account_not_credit_card", "Only credit-card accounts can be managed as cards.", nil)
			}
			if status != "active" {
				return CardDetail{}, apperr.Rule("card_account_inactive", "This account is archived or closed. Restore it first.", nil)
			}
			if in.StatementDay != nil {
				sd = in.StatementDay
			}
			if in.PaymentDueDay != nil {
				dd = in.PaymentDueDay
			}
			if sd == nil || dd == nil {
				return CardDetail{}, apperr.Rule("card_cycle_days_missing", "Enter the card's statement day and payment due day.", nil)
			}
			var limit *int64
			if strings.TrimSpace(in.CreditLimit) != "" {
				v, err := parseLimit("body.credit_limit", in.CreditLimit, cur)
				if err != nil {
					return CardDetail{}, err
				}
				limit = &v
			}
			var archived *bool
			if err := tx.QueryRow(ctx, `select archived_at is not null from credit_cards where account_id = $1`, in.AccountID).Scan(&archived); err != nil && !database.IsNoRows(err) {
				return CardDetail{}, err
			}
			if archived == nil || *archived {
				if err := checkCap(ctx, tx, uid); err != nil {
					return CardDetail{}, err
				}
			}
			if _, err := tx.Exec(ctx, `update financial_accounts set statement_day = $2, payment_due_day = $3,
				credit_limit_minor = coalesce($4, credit_limit_minor), masked_number = coalesce($5, masked_number), version = version + 1
				where id = $1`, in.AccountID, sd, dd, limit, l4); err != nil {
				return CardDetail{}, err
			}
			switch {
			case archived == nil:
				if _, err := tx.Exec(ctx, `insert into credit_cards (account_id, user_id) values ($1, $2)`, in.AccountID, uid); err != nil {
					return CardDetail{}, err
				}
				err = s.audit(ctx, tx, uid, "credit_card", in.AccountID, "created", map[string]any{"currency": cur})
			case *archived:
				if _, err := tx.Exec(ctx, `update credit_cards set archived_at = null, version = version + 1 where account_id = $1`, in.AccountID); err != nil {
					return CardDetail{}, err
				}
				err = s.audit(ctx, tx, uid, "credit_card", in.AccountID, "unarchived", nil)
			}
			if err != nil {
				return CardDetail{}, err
			}
			d, err := s.detail(ctx, tx, uid, in.AccountID)
			if err != nil {
				return CardDetail{}, err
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

// change runs fn on a locked card after checking its version, bumps the
// version and returns the detail.
func (s *Service) change(ctx context.Context, id uuid.UUID, version int32, fn func(tx pgx.Tx, uid uuid.UUID, c *cardRow) error) (*CardDetail, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, err
	}
	var d *CardDetail
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := loadCard(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if c.version != version {
			return apperr.VersionConflict()
		}
		if err := fn(tx, uid, c); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update credit_cards set version = version + 1 where account_id = $1`, id); err != nil {
			return err
		}
		d, err = s.detail(ctx, tx, uid, id)
		return err
	})
	return d, database.MapError(err)
}

// UpdateSettings changes a card's settings. The credit limit, statement
// day, due day and last 4 digits live on the account and are changed there.
func (s *Service) UpdateSettings(ctx context.Context, id uuid.UUID, in CardSettingsInput) (*CardDetail, error) {
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, c *cardRow) error {
		if c.archivedAt != nil {
			return apperr.Rule("card_archived", "This card is archived. Restore it first.", nil)
		}
		changes := map[string]any{}
		// Account fields.
		limit, setLimit := c.limit, false
		if in.CreditLimit != nil {
			setLimit = true
			limit = nil
			if strings.TrimSpace(*in.CreditLimit) != "" {
				v, err := parseLimit("body.credit_limit", *in.CreditLimit, c.currency)
				if err != nil {
					return err
				}
				limit = &v
			}
			changes["credit_limit"] = true
		}
		sd, dd := c.statementDay, c.dueDay
		if in.StatementDay != nil {
			sd = in.StatementDay
			changes["statement_day"] = *sd
		}
		if in.PaymentDueDay != nil {
			dd = in.PaymentDueDay
			changes["payment_due_day"] = *dd
		}
		l4, setL4 := c.last4, false
		if in.Last4 != nil {
			v, err := last4("body.last4", *in.Last4)
			if err != nil {
				return err
			}
			l4, setL4 = v, true
			changes["last4"] = true
		}
		if setLimit || setL4 || in.StatementDay != nil || in.PaymentDueDay != nil {
			if _, err := tx.Exec(ctx, `update financial_accounts set credit_limit_minor = $2, statement_day = $3, payment_due_day = $4,
				masked_number = $5, version = version + 1 where id = $1`, c.id, limit, sd, dd, l4); err != nil {
				return err
			}
		}
		// Card fields.
		apr := c.apr
		if in.APR != nil {
			apr = nil
			if strings.TrimSpace(*in.APR) != "" {
				v, err := parsePercent("body.apr", *in.APR, 4, 999999)
				if err != nil {
					return err
				}
				apr = ptr(int32(v))
			}
			changes["apr"] = true
		}
		pct, floor := c.minPct, c.minFloor
		if in.MinDuePercent != nil || in.MinDueFloor != nil {
			p, f := "", ""
			if in.MinDuePercent != nil {
				p = strings.TrimSpace(*in.MinDuePercent)
			}
			if in.MinDueFloor != nil {
				f = strings.TrimSpace(*in.MinDueFloor)
			}
			switch {
			case p == "" && f == "":
				pct, floor = nil, nil
			case p == "" || f == "":
				return apperr.Rule("card_min_due_rule_incomplete", "Enter both the minimum-due percent and its floor, or clear both.", nil)
			default:
				v, err := parsePercent("body.min_due_percent", p, 2, 10000)
				if err != nil {
					return err
				}
				fl, err := parseNonNeg("body.min_due_floor", f, c.currency)
				if err != nil {
					return err
				}
				pct, floor = ptr(int32(v)), &fl
			}
			changes["min_due_rule"] = true
		}
		rd, rs, ro := c.remindDue, c.remindStmt, c.remindOver
		if in.RemindDue != nil {
			rd = *in.RemindDue
		}
		if in.RemindStatement != nil {
			rs = *in.RemindStatement
		}
		if in.RemindOverdue != nil {
			ro = *in.RemindOverdue
		}
		if _, err := tx.Exec(ctx, `update credit_cards set apr_ppm = $2, min_due_percent_bp = $3, min_due_floor_minor = $4,
			remind_due = $5, remind_statement = $6, remind_overdue = $7 where account_id = $1`, c.id, apr, pct, floor, rd, rs, ro); err != nil {
			return err
		}
		changes["reminders"] = map[string]bool{"due": rd, "statement": rs, "overdue": ro}
		return s.audit(ctx, tx, uid, "credit_card", c.id, "updated", changes)
	})
}

// Archive stops managing a card: out of the overview, reminders, the
// calendar and the planner. Statements, fee tags and EMIs are kept.
func (s *Service) Archive(ctx context.Context, id uuid.UUID, version int32) (*CardDetail, error) {
	return s.change(ctx, id, version, func(tx pgx.Tx, uid uuid.UUID, c *cardRow) error {
		if c.archivedAt != nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `update credit_cards set archived_at = now() where account_id = $1`, c.id); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "credit_card", c.id, "archived", nil)
	})
}

// Unarchive manages an archived card again (it counts toward the 30).
func (s *Service) Unarchive(ctx context.Context, id uuid.UUID, version int32) (*CardDetail, error) {
	return s.change(ctx, id, version, func(tx pgx.Tx, uid uuid.UUID, c *cardRow) error {
		if c.archivedAt == nil {
			return nil
		}
		if err := checkCap(ctx, tx, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update credit_cards set archived_at = null where account_id = $1`, c.id); err != nil {
			return err
		}
		return s.audit(ctx, tx, uid, "credit_card", c.id, "unarchived", nil)
	})
}
