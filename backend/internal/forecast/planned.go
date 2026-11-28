package forecast

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cashflow"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
)

// Planned item directions and statuses.
const (
	DirectionIncome  = "income"
	DirectionExpense = "expense"

	StatusOpen    = "open"
	StatusDone    = "done"
	StatusRemoved = "removed"
)

// maxPlannedAheadDays is how far ahead a planned item may be dated.
const maxPlannedAheadDays = 730

// linkWindowDays is how far from the planned date a transaction may be to
// be suggested as the one that happened.
const linkWindowDays = 30

// PlannedItem is a one-off expected income or expense added by hand. It is
// not a transaction and never changes a balance.
type PlannedItem struct {
	ID            uuid.UUID      `json:"id"`
	Label         string         `json:"label"`
	Direction     string         `json:"direction" enum:"income,expense"`
	Amount        apitypes.Money `json:"amount"`
	PlannedOn     string         `json:"planned_on"`
	AccountID     uuid.UUID      `json:"account_id"`
	AccountName   string         `json:"account_name"`
	AccountActive bool           `json:"account_active" doc:"False when the account was archived or closed: the item is out of the forecast until you choose another account"`
	Notes         *string        `json:"notes,omitempty"`
	Status        string         `json:"status" enum:"open,done"`
	State         string         `json:"state" enum:"upcoming,due_today,past_due,done" doc:"past_due: its date has passed and it is still open (\"did this happen?\"); it counts today in the forecast until you mark it done or remove it"`
	TransactionID *uuid.UUID     `json:"transaction_id,omitempty" doc:"The transaction it was linked to when marked done"`
	DoneAt        *time.Time     `json:"done_at,omitempty"`
	Version       int32          `json:"version"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// PlannedItemInput creates a planned item.
type PlannedItemInput struct {
	Label     string    `json:"label" minLength:"1" maxLength:"80" doc:"For example \"bonus\" or \"school fees\". Never a card or account number"`
	Direction string    `json:"direction" enum:"income,expense"`
	Amount    string    `json:"amount" doc:"Decimal, greater than 0, in the account's currency"`
	PlannedOn string    `json:"planned_on" doc:"YYYY-MM-DD, from today to two years ahead"`
	AccountID uuid.UUID `json:"account_id" doc:"One of your active accounts"`
	Notes     string    `json:"notes,omitempty" maxLength:"500"`
}

// PlannedItemPatch edits an open planned item: only the fields sent change.
type PlannedItemPatch struct {
	Label     *string    `json:"label,omitempty" minLength:"1" maxLength:"80"`
	Direction *string    `json:"direction,omitempty" enum:"income,expense"`
	Amount    *string    `json:"amount,omitempty"`
	PlannedOn *string    `json:"planned_on,omitempty"`
	AccountID *uuid.UUID `json:"account_id,omitempty"`
	Notes     *string    `json:"notes,omitempty" maxLength:"500" doc:"\"\" clears the notes"`
	Version   int32      `json:"version" minimum:"1"`
}

// PlannedItemDoneInput marks a planned item done, optionally linking the
// transaction that happened.
type PlannedItemDoneInput struct {
	TransactionID *uuid.UUID `json:"transaction_id,omitempty" doc:"One of your transactions in the item's currency and direction"`
	Version       int32      `json:"version" minimum:"1"`
}

// PlannedItemVersionInput carries the version read.
type PlannedItemVersionInput struct {
	Version int32 `json:"version" minimum:"1"`
}

// PlannedItemListInput filters the list.
type PlannedItemListInput struct {
	Status string `query:"status" enum:"open,done,all," doc:"open (default), done, or all"`
}

// PlannedItemLinkCandidate is a transaction that could be the planned item
// that happened.
type PlannedItemLinkCandidate struct {
	TransactionID uuid.UUID      `json:"transaction_id"`
	LocalDate     string         `json:"local_date"`
	Amount        apitypes.Money `json:"amount"`
	AccountID     uuid.UUID      `json:"account_id"`
	AccountName   string         `json:"account_name"`
	Description   *string        `json:"description,omitempty"`
	MerchantName  *string        `json:"merchant_name,omitempty"`
	SameAmount    bool           `json:"same_amount"`
	SameAccount   bool           `json:"same_account"`
}

const plannedCols = `p.id, p.label, p.direction, p.amount_minor, p.currency, p.planned_on, p.account_id, a.name, a.status, p.notes, p.status,
	p.transaction_id, p.done_at, p.version, p.created_at, p.updated_at`

const plannedFrom = ` from forecast_planned_items p join financial_accounts a on a.id = p.account_id`

type plannedRow struct {
	PlannedItem
	currency string
	amount   int64
	on       time.Time
}

func scanPlanned(r pgx.Row, today time.Time) (*plannedRow, error) {
	var p plannedRow
	var accountStatus string
	if err := r.Scan(&p.ID, &p.Label, &p.Direction, &p.amount, &p.currency, &p.on, &p.AccountID, &p.AccountName, &accountStatus, &p.Notes,
		&p.Status, &p.TransactionID, &p.DoneAt, &p.Version, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	p.on = cashflow.Day(p.on)
	p.Amount, p.PlannedOn, p.AccountActive = money(p.amount, p.currency), dateStr(p.on), accountStatus == "active"
	switch {
	case p.Status == StatusDone:
		p.State = "done"
	case p.on.Before(today):
		p.State = "past_due"
	case p.on.Equal(today):
		p.State = "due_today"
	default:
		p.State = "upcoming"
	}
	return &p, nil
}

// loadPlanned reads one of uid's planned items that is not removed (404
// otherwise, also for another person's item).
func loadPlanned(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, today time.Time, lock bool) (*plannedRow, error) {
	q := `select ` + plannedCols + plannedFrom + ` where p.id = $1 and p.user_id = $2 and p.status <> 'removed'`
	if lock {
		q += ` for update of p`
	}
	p, err := scanPlanned(tx.QueryRow(ctx, q, id, uid), today)
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("planned item")
	}
	return p, err
}

func (s *Service) userToday(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (time.Time, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return time.Time{}, err
	}
	return s.today(u.Loc), nil
}

// ownAccount reads one of uid's active accounts for a planned item.
func ownAccount(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, field string) (currency string, err error) {
	var status string
	err = tx.QueryRow(ctx, `select currency, status from financial_accounts where id = $1 and user_id = $2`, id, uid).Scan(&currency, &status)
	if database.IsNoRows(err) || (err == nil && status != "active") {
		return "", apperr.FieldError(field, "Choose one of your active accounts.")
	}
	return currency, err
}

func plannedDate(field, s string, today time.Time) (time.Time, error) {
	d, err := parseDate(field, s)
	if err != nil {
		return d, err
	}
	if d.Before(today) || d.After(today.AddDate(0, 0, maxPlannedAheadDays)) {
		return d, apperr.FieldCode(field, "date_out_of_range", "Choose a date from today to two years ahead.",
			map[string]string{"min": dateStr(today), "max": dateStr(today.AddDate(0, 0, maxPlannedAheadDays))})
	}
	return d, nil
}

func direction(field, s string) (string, error) {
	if s != DirectionIncome && s != DirectionExpense {
		return "", apperr.FieldError(field, "Choose income or expense.")
	}
	return s, nil
}

// ListPlanned lists the caller's planned items: open ones by date (past
// dates first: "did this happen?"), done ones most recent first.
func (s *Service) ListPlanned(ctx context.Context, in PlannedItemListInput) ([]PlannedItem, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	status := in.Status
	if status == "" {
		status = StatusOpen
	}
	out := []PlannedItem{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select `+plannedCols+plannedFrom+` where p.user_id = $1 and p.status <> 'removed'
			and ($2 = 'all' or p.status = $2)
			order by p.status = 'done', case when p.status = 'done' then null else p.planned_on end, p.done_at desc nulls last, p.created_at, p.id
			limit 1000`, uid, status)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanPlanned(rows, today)
			if err != nil {
				return err
			}
			out = append(out, p.PlannedItem)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}

// GetPlanned returns one planned item.
func (s *Service) GetPlanned(ctx context.Context, id uuid.UUID) (*PlannedItem, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *PlannedItem
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		p, err := loadPlanned(ctx, tx, uid, id, today, false)
		if err != nil {
			return err
		}
		out = &p.PlannedItem
		return nil
	})
	return out, database.MapError(err)
}

// CreatePlanned adds a planned item. A retry with the same Idempotency-Key
// returns the item created first.
func (s *Service) CreatePlanned(ctx context.Context, key string, in PlannedItemInput) (*PlannedItem, bool, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out PlannedItem
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "forecast.planned.create", in, func() (PlannedItem, error) {
			today, err := s.userToday(ctx, tx, uid)
			if err != nil {
				return PlannedItem{}, err
			}
			label, err := cleanText("body.label", in.Label, 1, 80)
			if err != nil {
				return PlannedItem{}, err
			}
			notes, err := cleanText("body.notes", in.Notes, 0, 500)
			if err != nil {
				return PlannedItem{}, err
			}
			dir, err := direction("body.direction", in.Direction)
			if err != nil {
				return PlannedItem{}, err
			}
			on, err := plannedDate("body.planned_on", in.PlannedOn, today)
			if err != nil {
				return PlannedItem{}, err
			}
			cur, err := ownAccount(ctx, tx, uid, in.AccountID, "body.account_id")
			if err != nil {
				return PlannedItem{}, err
			}
			amount, err := finance.ParseAmount("body.amount", in.Amount, cur)
			if err != nil {
				return PlannedItem{}, err
			}
			if err := checkPlannedCap(ctx, tx, uid); err != nil {
				return PlannedItem{}, err
			}
			id := uuid.New()
			if _, err := tx.Exec(ctx, `insert into forecast_planned_items (id, user_id, account_id, direction, label, amount_minor, currency, planned_on, notes)
				values ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, uid, in.AccountID, dir, *label, amount, cur, on, notes); err != nil {
				return PlannedItem{}, err
			}
			if err := record(ctx, tx, uid, "forecast_planned_item", id, "created", map[string]any{"direction": dir, "planned_on": dateStr(on)}); err != nil {
				return PlannedItem{}, err
			}
			p, err := loadPlanned(ctx, tx, uid, id, today, false)
			if err != nil {
				return PlannedItem{}, err
			}
			return p.PlannedItem, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// change runs fn on one of the caller's planned items under a row lock and
// the optimistic version, then returns the item as stored (nil when fn
// removed it).
func (s *Service) change(ctx context.Context, id uuid.UUID, version int32, fn func(tx pgx.Tx, uid uuid.UUID, p *plannedRow, today time.Time) error) (*PlannedItem, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *PlannedItem
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		p, err := loadPlanned(ctx, tx, uid, id, today, true)
		if err != nil {
			return err
		}
		if p.Version != version {
			return apperr.VersionConflict()
		}
		if err := fn(tx, uid, p, today); err != nil {
			return err
		}
		p, err = scanPlanned(tx.QueryRow(ctx, `select `+plannedCols+plannedFrom+` where p.id = $1 and p.user_id = $2 and p.status <> 'removed'`,
			id, uid), today)
		if database.IsNoRows(err) {
			return nil // removed
		}
		if err != nil {
			return err
		}
		out = &p.PlannedItem
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

func notOpen(p *plannedRow) error {
	if p.Status != StatusOpen {
		return apperr.ConflictCode("planned_item_done", "This planned item is marked done. Reopen it to change it.", nil)
	}
	return nil
}

// UpdatePlanned edits an open planned item (versioned).
func (s *Service) UpdatePlanned(ctx context.Context, id uuid.UUID, in PlannedItemPatch) (*PlannedItem, error) {
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, p *plannedRow, today time.Time) error {
		if err := notOpen(p); err != nil {
			return err
		}
		label, dir, on, account, cur, notes, amount := p.Label, p.Direction, p.on, p.AccountID, p.currency, p.Notes, p.amount
		changed := map[string]any{}
		if in.Label != nil {
			l, err := cleanText("body.label", *in.Label, 1, 80)
			if err != nil {
				return err
			}
			label, changed["label"] = *l, true
		}
		if in.Notes != nil {
			n, err := cleanText("body.notes", *in.Notes, 0, 500)
			if err != nil {
				return err
			}
			notes, changed["notes"] = n, true
		}
		if in.Direction != nil {
			d, err := direction("body.direction", *in.Direction)
			if err != nil {
				return err
			}
			dir, changed["direction"] = d, d
		}
		if in.PlannedOn != nil {
			d, err := parseDate("body.planned_on", *in.PlannedOn)
			if err != nil {
				return err
			}
			// The date already stored may stay in the past; a new one may not.
			if !d.Equal(p.on) {
				if d, err = plannedDate("body.planned_on", *in.PlannedOn, today); err != nil {
					return err
				}
			}
			on, changed["planned_on"] = d, dateStr(d)
		}
		if in.AccountID != nil && *in.AccountID != p.AccountID {
			c, err := ownAccount(ctx, tx, uid, *in.AccountID, "body.account_id")
			if err != nil {
				return err
			}
			if c != cur && in.Amount == nil {
				return apperr.FieldCode("body.amount", "amount_required_for_currency", "This account uses another currency. Enter the amount again.",
					map[string]string{"currency": c})
			}
			account, cur, changed["account"] = *in.AccountID, c, true
		}
		if in.Amount != nil {
			a, err := finance.ParseAmount("body.amount", *in.Amount, cur)
			if err != nil {
				return err
			}
			amount, changed["amount"] = a, true
		}
		if _, err := tx.Exec(ctx, `update forecast_planned_items set label = $2, direction = $3, planned_on = $4, account_id = $5, currency = $6,
			notes = $7, amount_minor = $8, version = version + 1 where id = $1`, p.ID, label, dir, on, account, cur, notes, amount); err != nil {
			return err
		}
		return record(ctx, tx, uid, "forecast_planned_item", p.ID, "updated", changed)
	})
}

// MarkDone marks a planned item done: it leaves the forecast. A linked
// transaction must be the caller's, in the item's currency and direction.
func (s *Service) MarkDone(ctx context.Context, id uuid.UUID, in PlannedItemDoneInput) (*PlannedItem, error) {
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, p *plannedRow, _ time.Time) error {
		if p.Status == StatusDone {
			return apperr.ConflictCode("planned_item_done", "This planned item is marked done. Reopen it to change it.", nil)
		}
		if in.TransactionID != nil {
			var cur, dir, status string
			var deleted *time.Time
			err := tx.QueryRow(ctx, `select currency, direction, status, deleted_at from transactions where id = $1 and user_id = $2`,
				*in.TransactionID, uid).Scan(&cur, &dir, &status, &deleted)
			if database.IsNoRows(err) || (err == nil && deleted != nil) {
				return apperr.FieldError("body.transaction_id", "Choose one of your transactions.")
			}
			if err != nil {
				return err
			}
			want := "outflow"
			if p.Direction == DirectionIncome {
				want = "inflow"
			}
			reason := ""
			switch {
			case status != "posted" && status != "pending":
				reason = "status"
			case cur != p.currency:
				reason = "currency"
			case dir != want:
				reason = "direction"
			}
			if reason != "" {
				return apperr.Rule("planned_transaction_mismatch", "This transaction does not match the planned item (currency, direction or status).",
					map[string]string{"reason": reason})
			}
		}
		_, err := tx.Exec(ctx, `update forecast_planned_items set status = 'done', done_at = now(), transaction_id = $2, version = version + 1
			where id = $1`, p.ID, in.TransactionID)
		if database.IsUniqueViolation(err, "forecast_planned_items_transaction_key") {
			return apperr.ConflictCode("planned_transaction_already_linked", "This transaction is already linked to another planned item.", nil)
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, uid, "forecast_planned_item", p.ID, "done", map[string]any{"linked": in.TransactionID != nil})
	})
}

// Reopen puts a done planned item back in the forecast (its link is
// removed). The fair-use cap on open items applies.
func (s *Service) Reopen(ctx context.Context, id uuid.UUID, in PlannedItemVersionInput) (*PlannedItem, error) {
	return s.change(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, p *plannedRow, _ time.Time) error {
		if p.Status != StatusDone {
			return apperr.ConflictCode("planned_item_open", "This planned item is already open.", nil)
		}
		if err := checkPlannedCap(ctx, tx, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update forecast_planned_items set status = 'open', done_at = null, transaction_id = null,
			version = version + 1 where id = $1`, p.ID); err != nil {
			return err
		}
		return record(ctx, tx, uid, "forecast_planned_item", p.ID, "reopened", nil)
	})
}

// Remove removes a planned item (kept as history until the account is
// deleted; it answers 404 afterwards).
func (s *Service) Remove(ctx context.Context, id uuid.UUID, version int32) error {
	_, err := s.change(ctx, id, version, func(tx pgx.Tx, uid uuid.UUID, p *plannedRow, _ time.Time) error {
		if _, err := tx.Exec(ctx, `update forecast_planned_items set status = 'removed', removed_at = now(), transaction_id = null,
			version = version + 1 where id = $1`, p.ID); err != nil {
			return err
		}
		return record(ctx, tx, uid, "forecast_planned_item", p.ID, "removed", nil)
	})
	return err
}

// LinkCandidates lists the caller's transactions that could be the planned
// item that happened: posted or pending, in its currency and direction,
// within 30 days of its date and not linked to another planned item; the
// same amount first, then the same account, then the closest date (at most
// 20).
func (s *Service) LinkCandidates(ctx context.Context, id uuid.UUID) ([]PlannedItemLinkCandidate, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []PlannedItemLinkCandidate{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		p, err := loadPlanned(ctx, tx, uid, id, today, false)
		if err != nil {
			return err
		}
		dir := "outflow"
		if p.Direction == DirectionIncome {
			dir = "inflow"
		}
		rows, err := tx.Query(ctx, `select t.id, t.local_date, t.amount_minor, t.account_id, a.name, t.description, m.name,
			t.amount_minor = $5, t.account_id = $6
			from transactions t join financial_accounts a on a.id = t.account_id left join merchants m on m.id = t.merchant_id
			where t.user_id = $1 and t.status in ('posted','pending') and t.deleted_at is null and t.currency = $2 and t.direction = $3
			  and t.type in ('expense','income','refund','reimbursement','group_expense')
			  and t.local_date between $4::date - $7::int and $4::date + $7::int
			  and not exists (select 1 from forecast_planned_items o where o.transaction_id = t.id and o.id <> $8)
			order by (t.amount_minor = $5) desc, (t.account_id = $6) desc, abs(t.local_date - $4::date), t.local_date desc, t.id limit 20`,
			uid, p.currency, dir, p.on, p.amount, p.AccountID, linkWindowDays, p.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c PlannedItemLinkCandidate
			var amount int64
			var d time.Time
			if err := rows.Scan(&c.TransactionID, &d, &amount, &c.AccountID, &c.AccountName, &c.Description, &c.MerchantName, &c.SameAmount,
				&c.SameAccount); err != nil {
				return err
			}
			c.LocalDate, c.Amount = dateStr(d), money(amount, p.currency)
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}
