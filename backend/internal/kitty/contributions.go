package kitty

import (
	"context"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	dl "montra/backend/internal/domain/ledger"
	mon "montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// KittyContributionInput reports (or, for the holder, records) money put in.
type KittyContributionInput struct {
	ContributorUserID *uuid.UUID `json:"contributor_user_id,omitempty" doc:"Holder only: record money you received from this member (confirmed at once; they are notified)"`
	Amount            string     `json:"amount,omitempty" doc:"In the kitty currency. Part payments and more than the pledge are fine. May be left out for a payment in another currency (then original_amount × fx_rate, half away from zero)"`
	OriginalAmount    string     `json:"original_amount,omitempty" doc:"Amount actually paid in another currency (with original_currency and fx_rate)"`
	OriginalCurrency  string     `json:"original_currency,omitempty" pattern:"^[A-Z]{3}$"`
	FXRate            string     `json:"fx_rate,omitempty" doc:"Kitty-currency units per original unit (exact decimal, disclosed with the contribution)"`
	Method            string     `json:"method,omitempty" enum:"cash,upi,bank_transfer,other" doc:"A label only; Montra never moves money. Default cash"`
	PaidOn            string     `json:"paid_on,omitempty" doc:"YYYY-MM-DD, default today in the group time zone"`
	AccountID         *uuid.UUID `json:"account_id,omitempty" doc:"Record it in one of your accounts as a kitty_transfer (never income or spending): your outflow, or your inflow when you are the holder recording a member's payment. The account must be in the currency paid"`
}

// KittyContributionAction confirms, disputes or voids a contribution.
type KittyContributionAction struct {
	Version   int32      `json:"version"`
	Note      string     `json:"note,omitempty" maxLength:"500" doc:"dispute: what both of you will see"`
	Reason    string     `json:"reason,omitempty" maxLength:"500" doc:"void: required for a confirmed contribution; visible in the history"`
	AccountID *uuid.UUID `json:"account_id,omitempty" doc:"confirm: record the money received in one of your accounts as a kitty_transfer inflow"`
}

type contribRow struct {
	ID          uuid.UUID
	Contributor uuid.UUID
	Amount      int64
	OrigAmount  *int64
	OrigCur     *string
	PaidOn      time.Time
	Status      string
	Version     int32
}

func loadContribution(ctx context.Context, tx pgx.Tx, k *kittyRow, id uuid.UUID) (*contribRow, error) {
	var c contribRow
	err := tx.QueryRow(ctx, `select id, contributor_user_id, amount_minor, original_amount_minor, original_currency, paid_on, status, version
		from kitty_contributions where id = $1 and kitty_id = $2 for update`, id, k.ID).Scan(&c.ID, &c.Contributor, &c.Amount, &c.OrigAmount, &c.OrigCur,
		&c.PaidOn, &c.Status, &c.Version)
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("contribution")
	}
	return &c, err
}

// paidAmount is what moved between accounts: the original amount in its
// currency, or the kitty amount.
func (c *contribRow) paidAmount(kittyCur string) (int64, string) {
	if c.OrigAmount != nil && c.OrigCur != nil {
		return *c.OrigAmount, *c.OrigCur
	}
	return c.Amount, kittyCur
}

// linkTx records the caller's own kitty_transfer and links it.
func (s *Service) linkTx(ctx context.Context, tx pgx.Tx, me uuid.UUID, k *kittyRow, account uuid.UUID, dir string, amount int64, cur string, on time.Time,
	contribution, settlement *uuid.UUID, role, field string) error {
	tid, err := s.Finance.CreateKittyLinkedInTx(ctx, tx, me, finance.KittyLink{AccountID: account, Direction: dir, AmountMinor: amount, Currency: cur,
		LocalDate: on, Description: "Kitty: " + k.Name}, field)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into kitty_transaction_links (user_id, kitty_id, contribution_id, settlement_id, transaction_id, role)
		values ($1,$2,$3,$4,$5,$6)`, me, k.ID, contribution, settlement, tid, role)
	return err
}

// Contribute reports or records a contribution (idempotent).
func (s *Service) Contribute(ctx context.Context, key string, id uuid.UUID, in KittyContributionInput) (*KittyDetailDTO, bool, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out KittyDetailDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "kitty.contribution.create", struct {
			Kitty uuid.UUID
			In    KittyContributionInput
		}{id, in}, func() (KittyDetailDTO, error) {
			if err := s.contribute(ctx, tx, me, id, in); err != nil {
				return KittyDetailDTO{}, err
			}
			d, err := s.detail(ctx, tx, me, id)
			if err != nil {
				return KittyDetailDTO{}, err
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

func (s *Service) contribute(ctx context.Context, tx pgx.Tx, me, id uuid.UUID, in KittyContributionInput) error {
	k, a, err := s.access(ctx, tx, me, id, true)
	if err != nil {
		return err
	}
	if err := requireGroupActive(a); err != nil {
		return err
	}
	if err := requireOpen(k); err != nil {
		return err
	}
	if !a.Member {
		return apperr.Forbidden()
	}
	contributor := me
	if in.ContributorUserID != nil && *in.ContributorUserID != me {
		if !a.Holder {
			return apperr.Forbidden()
		}
		contributor = *in.ContributorUserID
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from kitty_members m join group_members gm on gm.group_id = m.group_id and gm.user_id = m.user_id
			and gm.status = 'active' where m.kitty_id = $1 and m.user_id = $2)`, k.ID, contributor).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return apperr.FieldError("body.contributor_user_id", "Choose a member of this kitty.")
		}
	}
	amount, orig, origCur, rate, err := parseContribution(in, k.Currency)
	if err != nil {
		return err
	}
	method, err := oneOf("body.method", in.Method, "cash", "cash", "upi", "bank_transfer", "other")
	if err != nil {
		return err
	}
	today := s.today(a.Group.Timezone)
	paidOn := today
	if in.PaidOn != "" {
		d, err := finance.ParseDate("body.paid_on", in.PaidOn, time.UTC)
		if err != nil {
			return err
		}
		if d.After(today) {
			return apperr.FieldError("body.paid_on", "The payment date cannot be in the future.")
		}
		paidOn = d
	}
	status := "reported"
	var confirmedBy *uuid.UUID
	if a.Holder {
		status, confirmedBy = "confirmed", &me
	}
	cid := uuid.New()
	var src *string
	if rate != nil {
		m := "manual"
		src = &m
	}
	if _, err := tx.Exec(ctx, `insert into kitty_contributions (id, kitty_id, group_id, contributor_user_id, recorded_by, amount_minor,
		original_amount_minor, original_currency, fx_rate, fx_rate_source, method, paid_on, status, confirmed_by, confirmed_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9::numeric,$10,$11,$12,$13,$14,case when $13 = 'confirmed' then now() end)`, cid, k.ID, k.GroupID, contributor, me,
		amount, orig, origCur, rate, src, method, paidOn, status, confirmedBy); err != nil {
		return err
	}
	if in.AccountID != nil {
		c := contribRow{Amount: amount, OrigAmount: orig, OrigCur: origCur}
		amt, cur := c.paidAmount(k.Currency)
		dir, role := dl.Outflow, "contributor"
		if contributor != me {
			dir, role = dl.Inflow, "holder"
		}
		if err := s.linkTx(ctx, tx, me, k, *in.AccountID, dir, amt, cur, paidOn, &cid, nil, role, "body.account_id"); err != nil {
			return err
		}
	}
	kind := "contribution_reported"
	if status == "confirmed" {
		kind = "contribution_recorded"
	}
	if err := event(ctx, tx, k, &me, kind, &contributor, &cid, &amount, nil); err != nil {
		return err
	}
	if err := record(ctx, tx, &me, k, "kitty_contribution", cid, status, map[string]any{"amount_minor": amount}); err != nil {
		return err
	}
	if err := bump(ctx, tx, k.ID); err != nil {
		return err
	}
	if status == "reported" {
		return notify(ctx, tx, k, &me, NoticeContribWaiting, []uuid.UUID{k.Holder})
	}
	if err := notify(ctx, tx, k, &me, NoticeContribOK, []uuid.UUID{contributor}); err != nil {
		return err
	}
	return s.recheck(ctx, tx, k, &me)
}

// parseContribution works out the kitty amount, converting a payment in
// another currency at the disclosed rate exactly like group expenses.
func parseContribution(in KittyContributionInput, cur string) (int64, *int64, *string, *string, error) {
	if in.OriginalCurrency == "" && in.OriginalAmount == "" {
		if in.FXRate != "" {
			return 0, nil, nil, nil, apperr.FieldError("body.original_currency", "Give the original currency, amount and the rate you used.")
		}
		a, err := finance.ParseAmount("body.amount", in.Amount, cur)
		return a, nil, nil, nil, err
	}
	if !currency.Valid(in.OriginalCurrency) || in.OriginalCurrency == cur {
		return 0, nil, nil, nil, apperr.FieldError("body.original_currency", "Give the currency you paid in (not "+cur+"), the amount and the rate you used.")
	}
	oa, err := finance.ParseAmount("body.original_amount", in.OriginalAmount, in.OriginalCurrency)
	if err != nil {
		return 0, nil, nil, nil, err
	}
	var rate *big.Rat
	if rate, err = mon.ParseRate(in.FXRate); err != nil || rate.Sign() <= 0 {
		return 0, nil, nil, nil, apperr.FieldError("body.fx_rate", "Enter the rate you used (kitty-currency units per original unit).")
	}
	conv, err := mon.Convert(oa, in.OriginalCurrency, cur, rate)
	if err != nil {
		return 0, nil, nil, nil, apperr.FieldError("body.original_amount", "The converted amount is out of range.")
	}
	if conv.ToMinor <= 0 {
		return 0, nil, nil, nil, apperr.FieldCode("body.original_amount", "converted_too_small",
			"The converted amount is less than the smallest unit of "+cur+".", map[string]string{"currency": cur})
	}
	if in.Amount != "" {
		a, err := finance.ParseAmount("body.amount", in.Amount, cur)
		if err != nil {
			return 0, nil, nil, nil, err
		}
		if a != conv.ToMinor {
			return 0, nil, nil, nil, apperr.FieldError("body.fx_rate", "Original amount × rate is "+apitypes.M(conv.ToMinor, cur).Amount+" "+cur+
				", not the amount sent; leave the amount out to use it.")
		}
	}
	r := mon.FormatRate(rate)
	oc := in.OriginalCurrency
	return conv.ToMinor, &oa, &oc, &r, nil
}

// recheck re-evaluates the low-balance alert after cash changed.
func (s *Service) recheck(ctx context.Context, tx pgx.Tx, k *kittyRow, by *uuid.UUID) error {
	if k.AlertLevel == nil && k.LowAlertedAt == nil {
		return nil
	}
	l, err := loadLedger(ctx, tx, k, nil)
	if err != nil {
		return err
	}
	return checkLowBalance(ctx, tx, k, l.cash, by)
}

// ActOnContribution confirms, disputes or voids a contribution.
func (s *Service) ActOnContribution(ctx context.Context, id, cid uuid.UUID, action string, in KittyContributionAction) (*KittyDetailDTO, error) {
	return s.mutate(ctx, id, func(tx pgx.Tx, me uuid.UUID, k *kittyRow, a actor) error {
		if err := requireGroupActive(a); err != nil {
			return err
		}
		c, err := loadContribution(ctx, tx, k, cid)
		if err != nil {
			return err
		}
		if c.Version != in.Version {
			return apperr.VersionConflict()
		}
		statusErr := func() error {
			return apperr.ConflictCode("kitty_contribution_state", "This contribution can't do that now.", map[string]string{"status": c.Status})
		}
		contributor := c.Contributor
		switch action {
		case "confirm":
			if !a.Holder {
				return apperr.Forbidden()
			}
			if err := requireOpen(k); err != nil {
				return err
			}
			if c.Status != "reported" && c.Status != "disputed" {
				return statusErr()
			}
			if _, err := tx.Exec(ctx, `update kitty_contributions set status = 'confirmed', confirmed_by = $2, confirmed_at = now(), version = version + 1
				where id = $1`, cid, me); err != nil {
				return err
			}
			if in.AccountID != nil {
				amt, cur := c.paidAmount(k.Currency)
				if err := s.linkTx(ctx, tx, me, k, *in.AccountID, dl.Inflow, amt, cur, c.PaidOn, &cid, nil, "holder", "body.account_id"); err != nil {
					return err
				}
			}
			if err := event(ctx, tx, k, &me, "contribution_confirmed", &contributor, &cid, &c.Amount, nil); err != nil {
				return err
			}
			if err := notify(ctx, tx, k, &me, NoticeContribOK, []uuid.UUID{contributor}); err != nil {
				return err
			}
		case "dispute":
			if !a.Holder {
				return apperr.Forbidden()
			}
			if err := requireOpen(k); err != nil {
				return err
			}
			if c.Status != "reported" {
				return statusErr()
			}
			note := strings.TrimSpace(in.Note)
			var np *string
			if note != "" {
				n, err := cleanName("body.note", note, 500)
				if err != nil {
					return err
				}
				np = &n
			}
			if _, err := tx.Exec(ctx, `update kitty_contributions set status = 'disputed', dispute_note = $3, disputed_by = $2, disputed_at = now(),
				version = version + 1 where id = $1`, cid, me, np); err != nil {
				return err
			}
			if err := event(ctx, tx, k, &me, "contribution_disputed", &contributor, &cid, &c.Amount, nil); err != nil {
				return err
			}
			if err := notify(ctx, tx, k, &me, NoticeContribDisputed, []uuid.UUID{contributor}); err != nil {
				return err
			}
		case "void":
			switch c.Status {
			case "confirmed":
				if !a.Holder {
					return apperr.Forbidden()
				}
				if err := requireOpen(k); err != nil {
					return err
				}
				if strings.TrimSpace(in.Reason) == "" {
					return apperr.FieldError("body.reason", "Say why this contribution is voided; everyone will see it.")
				}
				l, err := loadLedger(ctx, tx, k, nil)
				if err != nil {
					return err
				}
				if l.cash-c.Amount < 0 {
					return apperr.Rule("kitty_insufficient_funds", "The kitty doesn't have enough cash for this.", map[string]string{
						"available": money(l.cash, k.Currency).Amount, "shortfall": money(c.Amount-l.cash, k.Currency).Amount, "currency": k.Currency,
						"can_advance": "false"})
				}
			case "reported", "disputed":
				if !a.Holder && me != contributor {
					return apperr.Forbidden()
				}
			default:
				return statusErr()
			}
			reason := strings.TrimSpace(in.Reason)
			if reason == "" {
				reason = "Withdrawn"
			}
			r, err := cleanName("body.reason", reason, 500)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update kitty_contributions set status = 'voided', voided_by = $2, voided_at = now(), void_reason = $3,
				version = version + 1 where id = $1`, cid, me, r); err != nil {
				return err
			}
			if err := event(ctx, tx, k, &me, "contribution_voided", &contributor, &cid, &c.Amount, map[string]any{"reason": r, "was": c.Status}); err != nil {
				return err
			}
		default:
			return apperr.BadRequest("Unknown action.")
		}
		if err := record(ctx, tx, &me, k, "kitty_contribution", cid, action, nil); err != nil {
			return err
		}
		if err := bump(ctx, tx, k.ID); err != nil {
			return err
		}
		return s.recheck(ctx, tx, k, &me)
	})
}
