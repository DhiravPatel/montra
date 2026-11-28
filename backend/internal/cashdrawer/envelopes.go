package cashdrawer

import (
	"context"
	"errors"
	"strconv"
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

// CashEnvelopeDTO is one envelope with its balance.
type CashEnvelopeDTO struct {
	ID            uuid.UUID       `json:"id"`
	AccountID     uuid.UUID       `json:"account_id"`
	Name          string          `json:"name"`
	Color         string          `json:"color"`
	MonthlyTarget *apitypes.Money `json:"monthly_target,omitempty"`
	CategoryID    *uuid.UUID      `json:"category_id,omitempty" doc:"Expenses in this category are paid from the envelope unless another is chosen"`
	CategoryName  *string         `json:"category_name,omitempty"`
	ResetMonthly  bool            `json:"reset_monthly"`
	ResetLeftover string          `json:"reset_leftover" enum:"keep,return" doc:"At the monthly reset: keep the leftover (the target is added on top), or return it to Unassigned and fill to the target"`
	Status        string          `json:"status" enum:"active,archived"`
	Balance       apitypes.Money  `json:"balance" doc:"Moved in − moved out + transactions paid into it − expenses paid from it"`
	Negative      bool            `json:"negative" doc:"The envelope is below zero: take money from another envelope"`
	Position      int32           `json:"position"`
	Version       int32           `json:"version"`
	CreatedAt     time.Time       `json:"created_at"`
	ArchivedAt    *time.Time      `json:"archived_at,omitempty"`
}

// CashEnvelopeBoardDTO is a cash account split into envelopes. The envelopes'
// balances plus Unassigned always equal the account balance exactly.
type CashEnvelopeBoardDTO struct {
	AccountID  uuid.UUID         `json:"account_id"`
	Currency   string            `json:"currency"`
	Balance    apitypes.Money    `json:"balance" doc:"The account's tracked balance"`
	Unassigned apitypes.Money    `json:"unassigned" doc:"Balance minus every envelope (archived ones included); may be negative"`
	Envelopes  []CashEnvelopeDTO `json:"envelopes" doc:"Active envelopes by position, then archived ones when asked for"`
}

// envRow is an envelope with its computed balance.
type envRow struct {
	CashEnvelopeDTO
	balance int64
	target  *int64
	linked  *time.Time
	period  *string
}

// envelopeEffects computes every transaction's effect on the envelopes of
// account $1: an explicit assignment wins (null = Unassigned); otherwise an
// expense created after its category was linked to an active envelope is
// paid from it; everything else is Unassigned. Only posted and pending
// transactions still in the account count, like the ledger.
const envelopeEffects = `select case when a.transaction_id is not null then a.envelope_id
		when t.type = 'expense' then (select e.id from cash_envelopes e where e.account_id = t.account_id and e.status = 'active'
			and e.category_id = t.category_id and t.created_at >= e.category_linked_at)
		end as eid,
		case when t.direction = 'inflow' then t.amount_minor else -t.amount_minor end as amt, t.id as tid
	from transactions t left join cash_envelope_assignments a on a.transaction_id = t.id
	where t.account_id = $1 and t.deleted_at is null and t.status in ('posted','pending')`

const envelopeSelect = `with fx as (` + envelopeEffects + `),
	tx as (select eid, sum(amt)::bigint as s from fx where eid is not null group by eid),
	mv as (select eid, sum(a)::bigint as s from (
		select to_envelope_id as eid, amount_minor as a from cash_envelope_moves where account_id = $1 and to_envelope_id is not null
		union all
		select from_envelope_id, -amount_minor from cash_envelope_moves where account_id = $1 and from_envelope_id is not null) x group by eid)
	select e.id, e.account_id, e.name, e.color, e.monthly_target_minor, e.category_id, c.name, e.category_linked_at, e.reset_monthly,
		e.reset_leftover, e.last_reset_period, e.status, (coalesce(mv.s, 0) + coalesce(tx.s, 0))::bigint, e.position, e.version, e.created_at,
		e.archived_at
	from cash_envelopes e left join mv on mv.eid = e.id left join tx on tx.eid = e.id left join categories c on c.id = e.category_id
	where e.account_id = $1`

// loadEnvelopes returns every envelope of the account (archived ones too)
// with its balance: active ones by position, then archived ones.
func loadEnvelopes(ctx context.Context, tx pgx.Tx, accountID uuid.UUID, cur string) ([]envRow, error) {
	rows, err := tx.Query(ctx, envelopeSelect+` order by e.status, e.position, e.created_at, e.id`, accountID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (envRow, error) {
		var e envRow
		err := r.Scan(&e.ID, &e.AccountID, &e.Name, &e.Color, &e.target, &e.CategoryID, &e.CategoryName, &e.linked, &e.ResetMonthly,
			&e.ResetLeftover, &e.period, &e.Status, &e.balance, &e.Position, &e.Version, &e.CreatedAt, &e.ArchivedAt)
		e.Balance = m(e.balance, cur)
		e.MonthlyTarget = apitypes.MP(e.target, cur)
		e.Negative = e.balance < 0
		return e, err
	})
}

// board computes the account's envelope split.
func board(ctx context.Context, tx pgx.Tx, a *cashAccount, includeArchived bool) (*CashEnvelopeBoardDTO, []envRow, int64, error) {
	envs, err := loadEnvelopes(ctx, tx, a.ID, a.Currency)
	if err != nil {
		return nil, nil, 0, err
	}
	bal, err := balanceAt(ctx, tx, a.ID, nil)
	if err != nil {
		return nil, nil, 0, err
	}
	parts := make([]int64, len(envs))
	out := &CashEnvelopeBoardDTO{AccountID: a.ID, Currency: a.Currency, Balance: m(bal, a.Currency), Envelopes: []CashEnvelopeDTO{}}
	for i, e := range envs {
		parts[i] = e.balance
		if e.Status == "active" || includeArchived {
			out.Envelopes = append(out.Envelopes, e.CashEnvelopeDTO)
		}
	}
	u, err := cashcount.Unassigned(bal, parts)
	if err != nil {
		return nil, nil, 0, err
	}
	out.Unassigned = m(u, a.Currency)
	return out, envs, u, nil
}

func findEnv(envs []envRow, id uuid.UUID) *envRow {
	for i := range envs {
		if envs[i].ID == id {
			return &envs[i]
		}
	}
	return nil
}

// Envelopes returns a cash account's envelope board.
func (s *Service) Envelopes(ctx context.Context, accountID uuid.UUID, includeArchived bool) (*CashEnvelopeBoardDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *CashEnvelopeBoardDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		a, err := loadCashAccount(ctx, tx, uid, accountID, false)
		if err != nil {
			return err
		}
		out, _, _, err = board(ctx, tx, a, includeArchived)
		return err
	})
	return out, database.MapError(err)
}

// CashEnvelopeInput creates an envelope.
type CashEnvelopeInput struct {
	Name          string     `json:"name" minLength:"1" maxLength:"60"`
	Color         string     `json:"color" pattern:"^#[0-9A-Fa-f]{6}$"`
	MonthlyTarget string     `json:"monthly_target,omitempty" doc:"Optional positive decimal in the account currency"`
	CategoryID    *uuid.UUID `json:"category_id,omitempty" doc:"Expenses in this category default to this envelope"`
	ResetMonthly  bool       `json:"reset_monthly,omitempty"`
	ResetLeftover string     `json:"reset_leftover,omitempty" enum:"keep,return" default:"keep"`
}

// CashEnvelopePatch changes an envelope (optimistic version).
type CashEnvelopePatch struct {
	Version       int32      `json:"version" minimum:"1"`
	Name          *string    `json:"name,omitempty" minLength:"1" maxLength:"60"`
	Color         *string    `json:"color,omitempty" pattern:"^#[0-9A-Fa-f]{6}$"`
	MonthlyTarget *string    `json:"monthly_target,omitempty" doc:"Positive decimal; empty string clears it"`
	CategoryID    *uuid.UUID `json:"category_id,omitempty"`
	ClearCategory bool       `json:"clear_category,omitempty" doc:"Unlink the category (expenses already paid from the envelope stay there)"`
	ResetMonthly  *bool      `json:"reset_monthly,omitempty"`
	ResetLeftover *string    `json:"reset_leftover,omitempty" enum:"keep,return"`
	Position      *int32     `json:"position,omitempty" minimum:"0" maximum:"1000"`
}

func parseTarget(field, v, cur string) (*int64, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	t, err := finance.ParseAmount(field, v, cur)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func checkCategory(ctx context.Context, tx pgx.Tx, uid uuid.UUID, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	var kind string
	err := tx.QueryRow(ctx, `select kind from categories where id = $1 and user_id = $2 and status = 'active'`, *id, uid).Scan(&kind)
	if database.IsNoRows(err) {
		return apperr.FieldError("body.category_id", "Choose one of your active categories.")
	}
	if err != nil {
		return err
	}
	if kind == "income" {
		return apperr.FieldError("body.category_id", "Choose an expense category.")
	}
	return nil
}

func envelopeWriteError(err error) error {
	switch {
	case database.IsUniqueViolation(err, "cash_envelopes_name_key"):
		return apperr.ConflictCode("envelope_name_taken", "You already have an envelope with this name in this drawer.", nil)
	case database.IsUniqueViolation(err, "cash_envelopes_category_key"):
		return apperr.ConflictCode("envelope_category_taken", "Another envelope in this drawer is already linked to this category.", nil)
	}
	return err
}

// currentPeriod is the person's current month (YYYY-MM of its start, by
// their month start day): the key of monthly resets.
func currentPeriod(ctx context.Context, tx pgx.Tx, uid uuid.UUID, now time.Time) (string, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return "", err
	}
	return monthKey(now, u.Loc, u.MonthStartDay), nil
}

// monthKey is the YYYY-MM of the month (starting on monthStart, 1–28)
// containing now in loc.
func monthKey(now time.Time, loc *time.Location, monthStart int) string {
	l := now.In(loc)
	if monthStart < 1 {
		monthStart = 1
	}
	if l.Day() < monthStart {
		l = time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -1, 0)
	}
	return l.Format("2006-01")
}

// CreateEnvelope adds an envelope to a cash account (it starts empty).
func (s *Service) CreateEnvelope(ctx context.Context, accountID uuid.UUID, key string, in CashEnvelopeInput) (*CashEnvelopeDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, false, apperr.FieldError("body.name", "Name is required.")
	}
	leftover := in.ResetLeftover
	if leftover == "" {
		leftover = cashcount.LeftoverKeep
	}
	var out CashEnvelopeDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cash_envelope.create:"+accountID.String(), in, func() (CashEnvelopeDTO, error) {
			a, err := loadCashAccount(ctx, tx, uid, accountID, true)
			if err != nil {
				return CashEnvelopeDTO{}, err
			}
			target, err := parseTarget("body.monthly_target", in.MonthlyTarget, a.Currency)
			if err != nil {
				return CashEnvelopeDTO{}, err
			}
			if err := checkCategory(ctx, tx, uid, in.CategoryID); err != nil {
				return CashEnvelopeDTO{}, err
			}
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from cash_envelopes where account_id = $1 and status = 'active'`, a.ID).Scan(&n); err != nil {
				return CashEnvelopeDTO{}, err
			}
			if n >= maxEnvelopes {
				return CashEnvelopeDTO{}, apperr.Rule("envelope_limit", "A drawer can hold at most "+strconv.Itoa(maxEnvelopes)+" envelopes.",
					map[string]string{"max": strconv.Itoa(maxEnvelopes)})
			}
			period, err := currentPeriod(ctx, tx, uid, s.now())
			if err != nil {
				return CashEnvelopeDTO{}, err
			}
			id := uuid.New()
			if _, err := tx.Exec(ctx, `insert into cash_envelopes (id, user_id, account_id, name, color, monthly_target_minor, category_id,
				category_linked_at, reset_monthly, reset_leftover, last_reset_period, position)
				values ($1,$2,$3,$4,$5,$6,$7,case when $7::uuid is not null then now() end,$8,$9,$10,$11)`,
				id, uid, a.ID, name, in.Color, target, in.CategoryID, in.ResetMonthly, leftover, period, n); err != nil {
				return CashEnvelopeDTO{}, envelopeWriteError(err)
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "cash_envelope", EntityID: &id, Action: "created",
				Changes: map[string]any{"account_id": a.ID}}); err != nil {
				return CashEnvelopeDTO{}, err
			}
			return envelopeOf(ctx, tx, a, id)
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// maxEnvelopes bounds the active envelopes of one drawer (fair use).
const maxEnvelopes = 30

func envelopeOf(ctx context.Context, tx pgx.Tx, a *cashAccount, id uuid.UUID) (CashEnvelopeDTO, error) {
	envs, err := loadEnvelopes(ctx, tx, a.ID, a.Currency)
	if err != nil {
		return CashEnvelopeDTO{}, err
	}
	if e := findEnv(envs, id); e != nil {
		return e.CashEnvelopeDTO, nil
	}
	return CashEnvelopeDTO{}, apperr.NotFound("envelope")
}

// lockEnvelope finds one of the caller's envelopes and locks its account.
func lockEnvelope(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*cashAccount, *envRow, []envRow, error) {
	var accountID uuid.UUID
	if err := tx.QueryRow(ctx, `select account_id from cash_envelopes where id = $1 and user_id = $2`, id, uid).Scan(&accountID); err != nil {
		if database.IsNoRows(err) {
			return nil, nil, nil, apperr.NotFound("envelope")
		}
		return nil, nil, nil, err
	}
	a, err := loadCashAccount(ctx, tx, uid, accountID, true)
	if err != nil {
		return nil, nil, nil, err
	}
	envs, err := loadEnvelopes(ctx, tx, a.ID, a.Currency)
	if err != nil {
		return nil, nil, nil, err
	}
	e := findEnv(envs, id)
	if e == nil {
		return nil, nil, nil, apperr.NotFound("envelope")
	}
	return a, e, envs, nil
}

// freezeCategoryDefaults records, as explicit assignments, the expenses
// currently paid from an envelope through its category link, so unlinking
// or archiving never moves past spending to Unassigned.
func freezeCategoryDefaults(ctx context.Context, tx pgx.Tx, uid uuid.UUID, e *envRow) error {
	if e.CategoryID == nil || e.linked == nil {
		return nil
	}
	_, err := tx.Exec(ctx, `insert into cash_envelope_assignments (transaction_id, user_id, account_id, envelope_id)
		select t.id, $1, t.account_id, $2 from transactions t
		where t.account_id = $3 and t.type = 'expense' and t.category_id = $4 and t.created_at >= $5
		  and not exists (select 1 from cash_envelope_assignments a where a.transaction_id = t.id)
		on conflict (transaction_id) do nothing`, uid, e.ID, e.AccountID, *e.CategoryID, *e.linked)
	return err
}

// UpdateEnvelope changes an envelope's name, colour, target, category link,
// reset settings or position.
func (s *Service) UpdateEnvelope(ctx context.Context, id uuid.UUID, p CashEnvelopePatch) (*CashEnvelopeDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out CashEnvelopeDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		a, e, _, err := lockEnvelope(ctx, tx, uid, id)
		if err != nil {
			return err
		}
		if e.Version != p.Version {
			return apperr.VersionConflict()
		}
		if e.Status != "active" {
			return apperr.Rule("envelope_archived", "This envelope is archived.", nil)
		}
		name := e.Name
		if p.Name != nil {
			if name = strings.TrimSpace(*p.Name); name == "" {
				return apperr.FieldError("body.name", "Name is required.")
			}
		}
		target := e.target
		if p.MonthlyTarget != nil {
			if target, err = parseTarget("body.monthly_target", *p.MonthlyTarget, a.Currency); err != nil {
				return err
			}
		}
		cat, linked := e.CategoryID, e.linked
		changeCat := p.ClearCategory || (p.CategoryID != nil && (e.CategoryID == nil || *p.CategoryID != *e.CategoryID))
		if changeCat {
			if err := freezeCategoryDefaults(ctx, tx, uid, e); err != nil {
				return err
			}
			cat, linked = nil, nil
			if !p.ClearCategory {
				if err := checkCategory(ctx, tx, uid, p.CategoryID); err != nil {
					return err
				}
				now := s.now()
				cat, linked = p.CategoryID, &now
			}
		}
		color, reset, leftover, pos := e.Color, e.ResetMonthly, e.ResetLeftover, e.Position
		if p.Color != nil {
			color = *p.Color
		}
		if p.ResetLeftover != nil {
			leftover = *p.ResetLeftover
		}
		if p.Position != nil {
			pos = *p.Position
		}
		period := e.period
		if p.ResetMonthly != nil {
			if *p.ResetMonthly && !reset { // the first reset is next month
				k, err := currentPeriod(ctx, tx, uid, s.now())
				if err != nil {
					return err
				}
				period = &k
			}
			reset = *p.ResetMonthly
		}
		if _, err := tx.Exec(ctx, `update cash_envelopes set name = $2, color = $3, monthly_target_minor = $4, category_id = $5,
			category_linked_at = $6, reset_monthly = $7, reset_leftover = $8, position = $9, last_reset_period = $10, version = version + 1
			where id = $1`, id, name, color, target, cat, linked, reset, leftover, pos, period); err != nil {
			return envelopeWriteError(err)
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "cash_envelope", EntityID: &id, Action: "updated",
			Changes: map[string]any{"category_changed": changeCat}}); err != nil {
			return err
		}
		out, err = envelopeOf(ctx, tx, a, id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}

// ArchiveEnvelope archives an envelope: whatever it holds returns to
// Unassigned (a move, not a transaction) and its category link ends.
func (s *Service) ArchiveEnvelope(ctx context.Context, id uuid.UUID, version int32) (*CashEnvelopeBoardDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *CashEnvelopeBoardDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		a, e, _, err := lockEnvelope(ctx, tx, uid, id)
		if err != nil {
			return err
		}
		if e.Version != version {
			return apperr.VersionConflict()
		}
		if e.Status != "active" {
			return apperr.Rule("envelope_archived", "This envelope is already archived.", nil)
		}
		if err := freezeCategoryDefaults(ctx, tx, uid, e); err != nil {
			return err
		}
		// What the envelope holds (or owes) goes back to Unassigned.
		if e.balance != 0 {
			from, to := &e.ID, (*uuid.UUID)(nil)
			amt := e.balance
			if amt < 0 {
				from, to, amt = nil, &e.ID, -amt
			}
			if err := insertMove(ctx, tx, uid, a.ID, from, to, amt, "archive", nil, nil); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `update cash_envelopes set status = 'archived', archived_at = now(), version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "cash_envelope", EntityID: &id, Action: "archived",
			Changes: map[string]any{"returned_minor": e.balance}}); err != nil {
			return err
		}
		out, _, _, err = board(ctx, tx, a, false)
		return err
	})
	return out, database.MapError(err)
}

func insertMove(ctx context.Context, tx pgx.Tx, uid, accountID uuid.UUID, from, to *uuid.UUID, amount int64, reason string, period, note *string) error {
	_, err := tx.Exec(ctx, `insert into cash_envelope_moves (user_id, account_id, from_envelope_id, to_envelope_id, amount_minor, reason, reset_period, note)
		values ($1,$2,$3,$4,$5,$6,$7,$8)`, uid, accountID, from, to, amount, reason, period, note)
	return err
}

// CashSplitShare is one envelope's share in a split.
type CashSplitShare struct {
	EnvelopeID uuid.UUID `json:"envelope_id"`
	Amount     string    `json:"amount" doc:"Zero or positive decimal in the account currency"`
}

// CashSplitInput sets how the drawer's cash is split ("fill envelopes"): every
// active envelope's amount and Unassigned. They must add up exactly to the
// balance the screen showed, which must still be the account balance.
type CashSplitInput struct {
	Balance    string           `json:"balance" doc:"The account balance the split was made from (signed decimal)"`
	Envelopes  []CashSplitShare `json:"envelopes" maxItems:"30" doc:"Every active envelope exactly once"`
	Unassigned string           `json:"unassigned" doc:"What stays unassigned (signed decimal)"`
}

// Split moves money between Unassigned and envelopes so each envelope holds
// the amount asked for. A split that does not add up to the balance is
// refused (envelope_sum_mismatch), and so is one made from a balance that
// has since changed (409 envelope_balance_changed).
func (s *Service) Split(ctx context.Context, accountID uuid.UUID, key string, in CashSplitInput) (*CashEnvelopeBoardDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out CashEnvelopeBoardDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cash_envelope.split:"+accountID.String(), in, func() (CashEnvelopeBoardDTO, error) {
			a, err := loadCashAccount(ctx, tx, uid, accountID, true)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			seen, err := finance.ParseSignedAmount("body.balance", in.Balance, a.Currency)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			unassigned, err := finance.ParseSignedAmount("body.unassigned", in.Unassigned, a.Currency)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			_, envs, _, err := board(ctx, tx, a, false)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			bal, err := balanceAt(ctx, tx, a.ID, nil)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			if bal != seen {
				return CashEnvelopeBoardDTO{}, apperr.ConflictCode("envelope_balance_changed",
					"The drawer's balance changed since you opened this screen. Reload and split again.",
					map[string]string{"balance": money.Format(bal, a.Currency), "currency": a.Currency})
			}
			current, target := map[string]int64{}, map[string]int64{}
			shares := make([]int64, 0, len(in.Envelopes))
			active := map[uuid.UUID]bool{}
			for _, e := range envs {
				current[e.ID.String()] = e.balance
				if e.Status == "active" {
					active[e.ID] = true
				} else if e.balance != 0 { // an archived envelope keeps its part
					shares = append(shares, e.balance)
				}
			}
			for i, sh := range in.Envelopes {
				field := "body.envelopes[" + strconv.Itoa(i) + "]"
				if !active[sh.EnvelopeID] {
					return CashEnvelopeBoardDTO{}, apperr.FieldError(field+".envelope_id", "Choose an active envelope of this drawer.")
				}
				if _, dup := target[sh.EnvelopeID.String()]; dup {
					return CashEnvelopeBoardDTO{}, apperr.FieldError(field+".envelope_id", "Each envelope can appear once.")
				}
				v, err := finance.ParseSignedAmount(field+".amount", sh.Amount, a.Currency)
				if err != nil {
					return CashEnvelopeBoardDTO{}, err
				}
				if v < 0 {
					return CashEnvelopeBoardDTO{}, apperr.FieldError(field+".amount", "An envelope cannot be filled with a negative amount.")
				}
				target[sh.EnvelopeID.String()] = v
				shares = append(shares, v)
			}
			if len(target) != len(active) {
				return CashEnvelopeBoardDTO{}, apperr.FieldError("body.envelopes", "List every active envelope of this drawer.")
			}
			if err := cashcount.CheckSplit(bal, shares, unassigned); err != nil {
				if errors.Is(err, cashcount.ErrSumMismatch) {
					sum, _ := money.Sum(append(shares, unassigned)...)
					return CashEnvelopeBoardDTO{}, apperr.Rule("envelope_sum_mismatch", "The envelopes and Unassigned must add up exactly to the balance.",
						map[string]string{"balance": money.Format(bal, a.Currency), "total": money.Format(sum, a.Currency), "currency": a.Currency})
				}
				return CashEnvelopeBoardDTO{}, apperr.FieldError("body.envelopes", "An envelope cannot be filled with a negative amount.")
			}
			moves, err := cashcount.PlanFill(current, target)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			for _, mv := range moves {
				from, to := envPtr(mv.From), envPtr(mv.To)
				if err := insertMove(ctx, tx, uid, a.ID, from, to, mv.AmountMinor, "fill", nil, nil); err != nil {
					return CashEnvelopeBoardDTO{}, err
				}
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "cash_drawer", EntityID: &a.ID, Action: "envelopes_split",
				Changes: map[string]any{"moves": len(moves)}}); err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			b, _, _, err := board(ctx, tx, a, false)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			return *b, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func envPtr(id string) *uuid.UUID {
	if id == "" {
		return nil
	}
	u := uuid.MustParse(id)
	return &u
}

// CashMoveInput moves money between two envelopes (an absent side is
// Unassigned).
type CashMoveInput struct {
	FromEnvelopeID *uuid.UUID `json:"from_envelope_id,omitempty" doc:"Omit to take from Unassigned"`
	ToEnvelopeID   *uuid.UUID `json:"to_envelope_id,omitempty" doc:"Omit to return to Unassigned"`
	Amount         string     `json:"amount" doc:"Positive decimal; never more than the source holds"`
	Note           string     `json:"note,omitempty" maxLength:"200"`
}

// Move moves money between envelopes of one drawer. It is not a
// transaction: the balance does not change.
func (s *Service) Move(ctx context.Context, accountID uuid.UUID, key string, in CashMoveInput) (*CashEnvelopeBoardDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out CashEnvelopeBoardDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "cash_envelope.move:"+accountID.String(), in, func() (CashEnvelopeBoardDTO, error) {
			a, err := loadCashAccount(ctx, tx, uid, accountID, true)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			amount, err := finance.ParseAmount("body.amount", in.Amount, a.Currency)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			_, envs, unassigned, err := board(ctx, tx, a, false)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			if err := moveBetween(ctx, tx, uid, a, envs, unassigned, in.FromEnvelopeID, in.ToEnvelopeID, amount, "move", in.Note); err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			b, _, _, err := board(ctx, tx, a, false)
			if err != nil {
				return CashEnvelopeBoardDTO{}, err
			}
			return *b, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// moveBetween validates and records one move (nil side = Unassigned).
func moveBetween(ctx context.Context, tx pgx.Tx, uid uuid.UUID, a *cashAccount, envs []envRow, unassigned int64, from, to *uuid.UUID,
	amount int64, reason, note string) error {
	side := func(id *uuid.UUID, field string) (string, int64, error) {
		if id == nil {
			return "", unassigned, nil
		}
		e := findEnv(envs, *id)
		if e == nil {
			return "", 0, apperr.FieldError(field, "Choose an envelope of this drawer.")
		}
		if e.Status != "active" {
			return "", 0, apperr.Rule("envelope_archived", "This envelope is archived.", nil)
		}
		return e.ID.String(), e.balance, nil
	}
	fromKey, available, err := side(from, "body.from_envelope_id")
	if err != nil {
		return err
	}
	toKey, _, err := side(to, "body.to_envelope_id")
	if err != nil {
		return err
	}
	if err := cashcount.CheckMove(fromKey, toKey, amount, available); err != nil {
		switch {
		case errors.Is(err, cashcount.ErrSameEnvelope):
			return apperr.FieldError("body.to_envelope_id", "Choose two different envelopes.")
		case errors.Is(err, cashcount.ErrInsufficient):
			if available < 0 {
				available = 0
			}
			return apperr.Rule("envelope_insufficient", "The envelope does not hold that much.",
				map[string]string{"available": money.Format(available, a.Currency), "currency": a.Currency})
		}
		return apperr.FieldError("body.amount", "Amount must be positive.")
	}
	var n *string
	if note = strings.TrimSpace(note); note != "" {
		n = &note
	}
	if err := insertMove(ctx, tx, uid, a.ID, from, to, amount, reason, nil, n); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "cash_drawer", EntityID: &a.ID, Action: "envelope_move",
		Changes: map[string]any{"from": from, "to": to, "amount_minor": amount, "reason": reason}})
}
