// Package hisaab implements Household Help and Daily Hisaab
// (docs/FEATURES.md §3.56): attendance and salary for a maid, cook or
// driver (leaves, advances, festival bonus and the month-end amount with
// the sum shown), and the same daily log for milk, newspaper, tiffin and
// water cans (quantity × rate, with skipped days).
//
// Only exceptions are stored (a working day with no mark is present, a
// delivery day is delivered at the usual quantity); every month is
// computed by internal/domain/hisaabcalc. Payments and advances can link
// one of the person's own transactions or record the expense now.
// Everything is private to its owner: anyone else gets 404.
package hisaab

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	calc "montra/backend/internal/domain/hisaabcalc"
	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/domain/textsafe"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// Service implements Household Help and Daily Hisaab.
type Service struct {
	DB      *database.DB
	Finance *finance.Service
	Now     func() time.Time // injectable clock (tests)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) userToday(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (time.Time, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return time.Time{}, err
	}
	loc := u.Loc
	if loc == nil {
		loc = time.UTC
	}
	n := s.now().In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC), nil
}

// Per-item history caps (the item count is caps.HisaabItems).
const (
	maxRates   = 120
	maxEntries = 5000
	// planAheadDays is how far ahead a day can be marked (planned leave, a
	// paused delivery).
	planAheadDays = 62
)

const itemsQ = `select count(*) from hisaab_items where user_id = $1`

// Roles per kind.
var (
	helperRoles = []string{"maid", "cook", "driver", "nanny", "cleaner", "gardener", "security", "elder_care", "other"}
	supplyRoles = []string{"milk", "newspaper", "tiffin", "water", "flowers", "laundry", "other"}
	units       = []string{"litre", "packet", "piece", "can", "meal", "kg", "other"}
)

func oneOf(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- types

// HisaabRate is a salary, day rate or price per unit in force from a date.
type HisaabRate struct {
	ID            uuid.UUID      `json:"id"`
	EffectiveFrom string         `json:"effective_from"`
	Amount        apitypes.Money `json:"amount"`
}

// HisaabToday is how today looks for an item (absent when today is outside
// its dates).
type HisaabToday struct {
	Date      string  `json:"date"`
	Scheduled bool    `json:"scheduled" doc:"A working or delivery day"`
	Status    string  `json:"status" enum:"present,absent,half_day,paid_leave,delivered,skipped,off"`
	Marked    bool    `json:"marked" doc:"Set by you; otherwise the usual for the day"`
	Quantity  *string `json:"quantity,omitempty"`
}

// HisaabMonthSummary is the current month in one line.
type HisaabMonthSummary struct {
	Month        string         `json:"month" doc:"YYYY-MM"`
	Due          apitypes.Money `json:"due" doc:"Earned (or cost) plus bonuses minus deductions, for the whole month"`
	Settled      apitypes.Money `json:"settled" doc:"Paid for the month plus the advance adjusted against it"`
	Balance      apitypes.Money `json:"balance" doc:"due − settled; negative when you paid more"`
	BalanceState string         `json:"balance_state" enum:"to_pay,settled,overpaid"`
	Projected    bool           `json:"projected" doc:"The month is not over: days ahead count as usual"`
}

// HisaabItem is one helper or daily supply.
type HisaabItem struct {
	ID                 uuid.UUID          `json:"id"`
	Kind               string             `json:"kind" enum:"helper,supply"`
	Role               string             `json:"role" enum:"maid,cook,driver,nanny,cleaner,gardener,security,elder_care,milk,newspaper,tiffin,water,flowers,laundry,other"`
	Label              string             `json:"label"`
	Currency           string             `json:"currency"`
	PayBasis           string             `json:"pay_basis" enum:"monthly,per_day,per_unit"`
	Unit               *string            `json:"unit,omitempty" enum:"litre,packet,piece,can,meal,kg,other"`
	DefaultQuantity    *string            `json:"default_quantity,omitempty" doc:"A supply's usual daily quantity"`
	WorkDays           []int              `json:"work_days" doc:"ISO weekdays (1 = Monday … 7 = Sunday)"`
	PaidLeavesPerMonth int                `json:"paid_leaves_per_month"`
	DeductAbsences     bool               `json:"deduct_absences"`
	StartOn            string             `json:"start_on"`
	EndOn              *string            `json:"end_on,omitempty"`
	Notes              *string            `json:"notes,omitempty"`
	Archived           bool               `json:"archived"`
	CurrentRate        apitypes.Money     `json:"current_rate" doc:"The rate in force today"`
	Rates              []HisaabRate       `json:"rates" doc:"Oldest first"`
	AdvanceOutstanding apitypes.Money     `json:"advance_outstanding" doc:"Advances given minus what payments recovered"`
	Today              *HisaabToday       `json:"today,omitempty"`
	ThisMonth          HisaabMonthSummary `json:"this_month"`
	Version            int32              `json:"version"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`
}

// HisaabItemInput adds a helper or a daily supply.
type HisaabItemInput struct {
	Kind               string  `json:"kind" enum:"helper,supply"`
	Role               string  `json:"role" enum:"maid,cook,driver,nanny,cleaner,gardener,security,elder_care,milk,newspaper,tiffin,water,flowers,laundry,other" doc:"helper: maid, cook, driver, nanny, cleaner, gardener, security, elder_care, other; supply: milk, newspaper, tiffin, water, flowers, laundry, other"`
	Label              string  `json:"label" minLength:"1" maxLength:"80" doc:"Your name for them, such as \"Sunita (cook)\" or \"Milk\""`
	Currency           string  `json:"currency" minLength:"3" maxLength:"3"`
	PayBasis           string  `json:"pay_basis,omitempty" enum:"monthly,per_day,per_unit," doc:"helper: monthly (default) or per_day; supply: per_unit. Cannot change later"`
	Rate               string  `json:"rate" doc:"Monthly salary, day rate, or price per unit"`
	Unit               string  `json:"unit,omitempty" enum:"litre,packet,piece,can,meal,kg,other," doc:"Supplies only (required)"`
	DefaultQuantity    string  `json:"default_quantity,omitempty" maxLength:"10" doc:"Supplies only (required): the usual daily quantity, up to 2 decimals, at most 1000"`
	WorkDays           []int   `json:"work_days,omitempty" maxItems:"7" doc:"ISO weekdays; default Monday to Saturday for a helper, every day for a supply"`
	PaidLeavesPerMonth *int    `json:"paid_leaves_per_month,omitempty" minimum:"0" maximum:"31" doc:"Monthly helpers: absences not deducted each month (default 0)"`
	DeductAbsences     *bool   `json:"deduct_absences,omitempty" doc:"Monthly helpers: deduct absences beyond the paid leaves (default false)"`
	StartOn            string  `json:"start_on,omitempty" doc:"YYYY-MM-DD (default today)"`
	EndOn              *string `json:"end_on,omitempty" doc:"YYYY-MM-DD: the last day that counts"`
	Notes              *string `json:"notes,omitempty" maxLength:"500"`
}

// HisaabItemPatch changes an item. Absent fields keep their value; "" clears
// end_on or notes. Kind, currency and pay basis never change.
type HisaabItemPatch struct {
	Role               *string `json:"role,omitempty" enum:"maid,cook,driver,nanny,cleaner,gardener,security,elder_care,milk,newspaper,tiffin,water,flowers,laundry,other"`
	Label              *string `json:"label,omitempty" maxLength:"80"`
	Unit               *string `json:"unit,omitempty" enum:"litre,packet,piece,can,meal,kg,other"`
	DefaultQuantity    *string `json:"default_quantity,omitempty" maxLength:"10"`
	WorkDays           []int   `json:"work_days,omitempty" maxItems:"7"`
	PaidLeavesPerMonth *int    `json:"paid_leaves_per_month,omitempty" minimum:"0" maximum:"31"`
	DeductAbsences     *bool   `json:"deduct_absences,omitempty"`
	StartOn            *string `json:"start_on,omitempty" format:"date"`
	EndOn              *string `json:"end_on,omitempty" doc:"YYYY-MM-DD, or \"\" to clear"`
	Notes              *string `json:"notes,omitempty" maxLength:"500"`
	Version            int32   `json:"version" minimum:"1"`
}

// HisaabRateInput sets the rate in force from a date (a raise, a new milk
// price). The same date replaces that rate.
type HisaabRateInput struct {
	EffectiveFrom string `json:"effective_from" format:"date"`
	Amount        string `json:"amount"`
	Version       int32  `json:"version" minimum:"1"`
}

// HisaabVersionInput carries the version for archive and restore.
type HisaabVersionInput struct {
	Version int32 `json:"version" minimum:"1"`
}

// HisaabListFilter chooses which items to list.
type HisaabListFilter struct {
	Show string `query:"show" enum:"current,archived,all," default:"current" doc:"current (default): not archived; archived; or all"`
}

// ---------------------------------------------------------------- text

const msgSecret = "Never store card or account numbers, PINs, OTPs or passwords here."

func cleanText(field, s string, maxRunes int) (*string, error) {
	out, err := textsafe.Clean(s, 0, maxRunes)
	if err != nil {
		code, params := textsafe.Problem(err, 0, maxRunes)
		if code == textsafe.CodeTooLong {
			return nil, apperr.FieldCode(field, code, "This is too long.", params)
		}
		return nil, apperr.FieldCode(field, code, "This text contains characters that are not allowed.", nil)
	}
	out = strings.Join(strings.Fields(out), " ")
	if out == "" {
		return nil, nil
	}
	if textsafe.Secret(out) || mm.Secret(out) {
		return nil, apperr.FieldCode(field, textsafe.CodeContainsSecret, msgSecret, nil)
	}
	return &out, nil
}

func optText(field string, s *string, maxRunes int) (*string, error) {
	if s == nil {
		return nil, nil
	}
	return cleanText(field, *s, maxRunes)
}

func requiredLabel(field, s string) (string, error) {
	out, err := cleanText(field, s, 80)
	if err != nil {
		return "", err
	}
	if out == nil {
		return "", apperr.FieldError(field, "Give them a name.")
	}
	return *out, nil
}

func parseDate(field, s string) (time.Time, error) {
	return finance.ParseDate(field, strings.TrimSpace(s), time.UTC)
}

func optDate(field string, s *string) (*time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	d, err := parseDate(field, *s)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func dateStr(t time.Time) string { return t.Format("2006-01-02") }

func optDateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := dateStr(*t)
	return &s
}

func amount(field, s, cur string) (int64, error) {
	v, err := finance.ParseAmount(field, strings.TrimSpace(s), cur)
	if err != nil {
		return 0, err
	}
	if v > calc.MaxAmountMinor {
		return 0, apperr.FieldCode(field, "too_large", "This amount is too large.", nil)
	}
	return v, nil
}

func qty(field, s string) (int64, error) {
	v, err := calc.ParseQty(s)
	if err != nil {
		return 0, apperr.FieldCode(field, "invalid_quantity", "Enter a quantity above 0 and up to 1000, with at most 2 decimals.", nil)
	}
	return v, nil
}

func workDays(field string, days []int) (int, error) {
	m, err := calc.MaskFromDays(days)
	if err != nil {
		return 0, apperr.FieldError(field, "Choose at least one day of the week.")
	}
	return m, nil
}

func checkRole(kind, role string) error {
	if (kind == calc.KindHelper && oneOf(helperRoles, role)) || (kind == calc.KindSupply && oneOf(supplyRoles, role)) {
		return nil
	}
	return apperr.FieldError("body.role", "Choose who or what this is.")
}

func checkDates(start time.Time, end *time.Time) error {
	if end != nil && end.Before(start) {
		return apperr.FieldError("body.end_on", "The last day must be on or after the start date.")
	}
	return nil
}

func money(minor int64, cur string) apitypes.Money { return apitypes.M(minor, cur) }

func limitReached(resource string, limit int, msg string) error {
	return apperr.Rule("record_limit_reached", msg, map[string]string{"resource": resource, "limit": itoaInt(limit)})
}

func itoaInt(n int) string {
	if n == 0 {
		return "0"
	}
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func errArchived() error {
	return apperr.Rule("item_archived", "Restore this first to change its days or money.", nil)
}

// ---------------------------------------------------------------- rows

type row struct {
	ID             uuid.UUID
	Kind           string
	Role           string
	Label          string
	Currency       string
	Basis          string
	Unit           *string
	DefaultQty     *int64
	WorkDays       int
	PaidLeaves     int
	DeductAbsences bool
	Start          time.Time
	End            *time.Time
	Notes          *string
	ArchivedAt     *time.Time
	Version        int32
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Rates          []rateRow
}

type rateRow struct {
	ID     uuid.UUID
	From   time.Time
	Amount int64
}

const cols = `id, kind, role, label, currency, pay_basis, unit, default_qty_centi, work_days, paid_leaves_per_month, deduct_absences,
	start_on, end_on, notes, archived_at, version, created_at, updated_at`

func scanRow(r pgx.Row) (row, error) {
	var x row
	var wd int16
	err := r.Scan(&x.ID, &x.Kind, &x.Role, &x.Label, &x.Currency, &x.Basis, &x.Unit, &x.DefaultQty, &wd, &x.PaidLeaves, &x.DeductAbsences,
		&x.Start, &x.End, &x.Notes, &x.ArchivedAt, &x.Version, &x.CreatedAt, &x.UpdatedAt)
	x.WorkDays = int(wd)
	return x, err
}

// calcItem is the item as the maths sees it.
func (x *row) calcItem() calc.Item {
	it := calc.Item{Kind: x.Kind, Basis: x.Basis, WorkDays: x.WorkDays, PaidLeaves: x.PaidLeaves, DeductAbsences: x.DeductAbsences,
		Start: x.Start, End: x.End}
	if x.DefaultQty != nil {
		it.DefaultQty = *x.DefaultQty
	}
	for _, r := range x.Rates {
		it.Rates = append(it.Rates, calc.Rate{From: r.From, Amount: r.Amount})
	}
	return it
}

func load(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (row, error) {
	q := `select ` + cols + ` from hisaab_items where id = $1 and user_id = $2`
	if lock {
		q += ` for update`
	}
	x, err := scanRow(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return x, apperr.NotFound("hisaab item")
	}
	if err != nil {
		return x, err
	}
	rates, err := loadRates(ctx, tx, uid, []uuid.UUID{id})
	x.Rates = rates[id]
	return x, err
}

func loadRates(ctx context.Context, tx pgx.Tx, uid uuid.UUID, ids []uuid.UUID) (map[uuid.UUID][]rateRow, error) {
	rows, err := tx.Query(ctx, `select item_id, id, effective_from, amount_minor from hisaab_rates
		where user_id = $1 and item_id = any($2) order by item_id, effective_from`, uid, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]rateRow{}
	for rows.Next() {
		var item uuid.UUID
		var r rateRow
		if err := rows.Scan(&item, &r.ID, &r.From, &r.Amount); err != nil {
			return nil, err
		}
		out[item] = append(out[item], r)
	}
	return out, rows.Err()
}

func record(ctx context.Context, tx pgx.Tx, uid uuid.UUID, entity string, id uuid.UUID, action string, changes map[string]any) error {
	return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: entity, EntityID: &id,
		Action: action, Changes: changes})
}

// ---------------------------------------------------------------- reads

// List returns the caller's items with today and this month, by label.
func (s *Service) List(ctx context.Context, f HisaabListFilter) ([]HisaabItem, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	where := ` and archived_at is null`
	switch f.Show {
	case "archived":
		where = ` and archived_at is not null`
	case "all":
		where = ``
	}
	out := []HisaabItem{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+cols+` from hisaab_items where user_id = $1`+where+` order by kind, lower(label), id`, uid)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) { return scanRow(r) })
		if err != nil {
			return err
		}
		out, err = s.dtos(ctx, tx, uid, list)
		return err
	})
	return out, database.MapError(err)
}

// Get returns one item.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*HisaabItem, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *HisaabItem
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = s.getInTx(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

func (s *Service) getInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*HisaabItem, error) {
	x, err := scanRow(tx.QueryRow(ctx, `select `+cols+` from hisaab_items where id = $1 and user_id = $2`, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("hisaab item")
	}
	if err != nil {
		return nil, err
	}
	l, err := s.dtos(ctx, tx, uid, []row{x})
	if err != nil {
		return nil, err
	}
	return &l[0], nil
}

// ---------------------------------------------------------------- writes

// Create adds a helper or supply with its first rate (idempotent; fair-use
// cap caps.HisaabItems).
func (s *Service) Create(ctx context.Context, key string, in HisaabItemInput) (*HisaabItem, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out HisaabItem
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "hisaab.item.create", in, func() (HisaabItem, error) {
			x, rate, err := s.validateCreate(ctx, tx, uid, in)
			if err != nil {
				return HisaabItem{}, err
			}
			// Serializes creates for the person so the cap holds under concurrency.
			if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('hisaab_items:' || $1::text, 0))`, uid); err != nil {
				return HisaabItem{}, err
			}
			if err := caps.Check(ctx, tx, uid, "hisaab_items", itemsQ, caps.HisaabItems); err != nil {
				return HisaabItem{}, err
			}
			saved, err := scanRow(tx.QueryRow(ctx, `insert into hisaab_items (user_id, kind, role, label, currency, pay_basis, unit,
				default_qty_centi, work_days, paid_leaves_per_month, deduct_absences, start_on, end_on, notes)
				values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) returning `+cols,
				uid, x.Kind, x.Role, x.Label, x.Currency, x.Basis, x.Unit, x.DefaultQty, x.WorkDays, x.PaidLeaves, x.DeductAbsences,
				x.Start, x.End, x.Notes))
			if err != nil {
				return HisaabItem{}, err
			}
			if _, err := tx.Exec(ctx, `insert into hisaab_rates (item_id, user_id, effective_from, amount_minor) values ($1,$2,$3,$4)`,
				saved.ID, uid, saved.Start, rate); err != nil {
				return HisaabItem{}, err
			}
			if err := record(ctx, tx, uid, "hisaab_item", saved.ID, "created", map[string]any{"kind": x.Kind, "role": x.Role}); err != nil {
				return HisaabItem{}, err
			}
			got, err := s.getInTx(ctx, tx, uid, saved.ID)
			if err != nil {
				return HisaabItem{}, err
			}
			return *got, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func (s *Service) validateCreate(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in HisaabItemInput) (row, int64, error) {
	var x row
	x.Kind = in.Kind
	if x.Kind != calc.KindHelper && x.Kind != calc.KindSupply {
		return x, 0, apperr.FieldError("body.kind", "Choose a helper or a daily supply.")
	}
	x.Role = in.Role
	if err := checkRole(x.Kind, x.Role); err != nil {
		return x, 0, err
	}
	var err error
	if x.Label, err = requiredLabel("body.label", in.Label); err != nil {
		return x, 0, err
	}
	x.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if _, err := finance.ParseAmount("body.currency", "1", x.Currency); err != nil {
		return x, 0, apperr.FieldError("body.currency", "Unsupported currency.")
	}
	rate, err := amount("body.rate", in.Rate, x.Currency)
	if err != nil {
		return x, 0, err
	}
	def := 0b0111111 // Monday to Saturday
	if x.Kind == calc.KindSupply {
		def = 0b1111111
		x.Basis = calc.BasisPerUnit
		if in.PayBasis != "" && in.PayBasis != calc.BasisPerUnit {
			return x, 0, apperr.FieldError("body.pay_basis", "A daily supply is paid per unit.")
		}
		if !oneOf(units, in.Unit) {
			return x, 0, apperr.FieldError("body.unit", "Choose a unit.")
		}
		u := in.Unit
		x.Unit = &u
		q, err := qty("body.default_quantity", in.DefaultQuantity)
		if err != nil {
			return x, 0, err
		}
		x.DefaultQty = &q
	} else {
		x.Basis = calc.BasisMonthly
		switch in.PayBasis {
		case "", calc.BasisMonthly:
		case calc.BasisPerDay:
			x.Basis = calc.BasisPerDay
		default:
			return x, 0, apperr.FieldError("body.pay_basis", "A helper is paid monthly or per day.")
		}
		if in.Unit != "" || in.DefaultQuantity != "" {
			return x, 0, apperr.FieldError("body.unit", "Units and quantities are for daily supplies only.")
		}
	}
	x.WorkDays = def
	if len(in.WorkDays) > 0 {
		if x.WorkDays, err = workDays("body.work_days", in.WorkDays); err != nil {
			return x, 0, err
		}
	}
	if in.PaidLeavesPerMonth != nil {
		x.PaidLeaves = *in.PaidLeavesPerMonth
	}
	x.DeductAbsences = in.DeductAbsences != nil && *in.DeductAbsences
	if (x.PaidLeaves > 0 || x.DeductAbsences) && x.Basis != calc.BasisMonthly {
		return x, 0, apperr.FieldError("body.deduct_absences", "Paid leaves and deductions apply to a monthly salary only.")
	}
	if strings.TrimSpace(in.StartOn) == "" {
		if x.Start, err = s.userToday(ctx, tx, uid); err != nil {
			return x, 0, err
		}
	} else if x.Start, err = parseDate("body.start_on", in.StartOn); err != nil {
		return x, 0, err
	}
	if x.End, err = optDate("body.end_on", in.EndOn); err != nil {
		return x, 0, err
	}
	if err := checkDates(x.Start, x.End); err != nil {
		return x, 0, err
	}
	if x.Notes, err = optText("body.notes", in.Notes, 500); err != nil {
		return x, 0, err
	}
	return x, rate, nil
}

// mutate loads the item for update, checks its version, applies fn and
// saves it.
func (s *Service) mutate(ctx context.Context, id uuid.UUID, version int32, fn func(tx pgx.Tx, uid uuid.UUID, x *row) (string, map[string]any, error)) (
	*HisaabItem, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *HisaabItem
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := load(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if x.Version != version {
			return apperr.VersionConflict()
		}
		action, changes, err := fn(tx, uid, &x)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update hisaab_items set role = $3, label = $4, unit = $5, default_qty_centi = $6, work_days = $7,
			paid_leaves_per_month = $8, deduct_absences = $9, start_on = $10, end_on = $11, notes = $12, archived_at = $13,
			version = version + 1 where id = $1 and user_id = $2`,
			id, uid, x.Role, x.Label, x.Unit, x.DefaultQty, x.WorkDays, x.PaidLeaves, x.DeductAbsences, x.Start, x.End, x.Notes,
			x.ArchivedAt); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, "hisaab_item", id, action, changes); err != nil {
			return err
		}
		out, err = s.getInTx(ctx, tx, uid, id)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// Update changes an item's details (versioned). Past months are computed
// again with the new settings.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in HisaabItemPatch) (*HisaabItem, error) {
	return s.mutate(ctx, id, in.Version, func(_ pgx.Tx, _ uuid.UUID, x *row) (string, map[string]any, error) {
		changed := []string{}
		if in.Role != nil {
			if err := checkRole(x.Kind, *in.Role); err != nil {
				return "", nil, err
			}
			x.Role = *in.Role
			changed = append(changed, "role")
		}
		if in.Label != nil {
			l, err := requiredLabel("body.label", *in.Label)
			if err != nil {
				return "", nil, err
			}
			x.Label = l
			changed = append(changed, "label")
		}
		if in.Unit != nil || in.DefaultQuantity != nil {
			if x.Kind != calc.KindSupply {
				return "", nil, apperr.FieldError("body.unit", "Units and quantities are for daily supplies only.")
			}
			if in.Unit != nil {
				if !oneOf(units, *in.Unit) {
					return "", nil, apperr.FieldError("body.unit", "Choose a unit.")
				}
				u := *in.Unit
				x.Unit = &u
				changed = append(changed, "unit")
			}
			if in.DefaultQuantity != nil {
				q, err := qty("body.default_quantity", *in.DefaultQuantity)
				if err != nil {
					return "", nil, err
				}
				x.DefaultQty = &q
				changed = append(changed, "default_quantity")
			}
		}
		if len(in.WorkDays) > 0 {
			m, err := workDays("body.work_days", in.WorkDays)
			if err != nil {
				return "", nil, err
			}
			x.WorkDays = m
			changed = append(changed, "work_days")
		}
		if in.PaidLeavesPerMonth != nil {
			x.PaidLeaves = *in.PaidLeavesPerMonth
			changed = append(changed, "paid_leaves_per_month")
		}
		if in.DeductAbsences != nil {
			x.DeductAbsences = *in.DeductAbsences
			changed = append(changed, "deduct_absences")
		}
		if (x.PaidLeaves > 0 || x.DeductAbsences) && x.Basis != calc.BasisMonthly {
			return "", nil, apperr.FieldError("body.deduct_absences", "Paid leaves and deductions apply to a monthly salary only.")
		}
		if in.StartOn != nil {
			d, err := parseDate("body.start_on", *in.StartOn)
			if err != nil {
				return "", nil, err
			}
			x.Start = d
			changed = append(changed, "start_on")
		}
		if in.EndOn != nil {
			d, err := optDate("body.end_on", in.EndOn)
			if err != nil {
				return "", nil, err
			}
			x.End = d
			changed = append(changed, "end_on")
		}
		if err := checkDates(x.Start, x.End); err != nil {
			return "", nil, err
		}
		if in.Notes != nil {
			n, err := optText("body.notes", in.Notes, 500)
			if err != nil {
				return "", nil, err
			}
			x.Notes = n
			changed = append(changed, "notes")
		}
		return "updated", map[string]any{"fields": changed}, nil
	})
}

// SetRate adds the rate in force from a date, or replaces the one that
// starts that day (versioned on the item).
func (s *Service) SetRate(ctx context.Context, id uuid.UUID, in HisaabRateInput) (*HisaabItem, error) {
	return s.mutate(ctx, id, in.Version, func(tx pgx.Tx, uid uuid.UUID, x *row) (string, map[string]any, error) {
		from, err := parseDate("body.effective_from", in.EffectiveFrom)
		if err != nil {
			return "", nil, err
		}
		amt, err := amount("body.amount", in.Amount, x.Currency)
		if err != nil {
			return "", nil, err
		}
		exists := false
		for _, r := range x.Rates {
			exists = exists || r.From.Equal(from)
		}
		if !exists && len(x.Rates) >= maxRates {
			return "", nil, limitReached("hisaab_rates", maxRates, "An item can keep up to 120 rates.")
		}
		if _, err := tx.Exec(ctx, `insert into hisaab_rates (item_id, user_id, effective_from, amount_minor) values ($1,$2,$3,$4)
			on conflict (item_id, effective_from) do update set amount_minor = excluded.amount_minor`, id, uid, from, amt); err != nil {
			return "", nil, err
		}
		return "rate_set", map[string]any{"effective_from": dateStr(from)}, nil
	})
}

// DeleteRate removes a rate; the last one stays (versioned on the item).
func (s *Service) DeleteRate(ctx context.Context, id, rateID uuid.UUID, version int32) (*HisaabItem, error) {
	return s.mutate(ctx, id, version, func(tx pgx.Tx, uid uuid.UUID, x *row) (string, map[string]any, error) {
		found := false
		for _, r := range x.Rates {
			found = found || r.ID == rateID
		}
		if !found {
			return "", nil, apperr.NotFound("rate")
		}
		if len(x.Rates) == 1 {
			return "", nil, apperr.Rule("last_rate", "Keep at least one rate. Change it instead.", nil)
		}
		if _, err := tx.Exec(ctx, `delete from hisaab_rates where id = $1 and item_id = $2 and user_id = $3`, rateID, id, uid); err != nil {
			return "", nil, err
		}
		return "rate_deleted", nil, nil
	})
}

// Archive hides an item no longer in use; Restore brings it back.
func (s *Service) Archive(ctx context.Context, id uuid.UUID, version int32) (*HisaabItem, error) {
	return s.mutate(ctx, id, version, func(_ pgx.Tx, _ uuid.UUID, x *row) (string, map[string]any, error) {
		if x.ArchivedAt == nil {
			n := s.now()
			x.ArchivedAt = &n
		}
		return "archived", nil, nil
	})
}

// Restore un-archives an item.
func (s *Service) Restore(ctx context.Context, id uuid.UUID, version int32) (*HisaabItem, error) {
	return s.mutate(ctx, id, version, func(_ pgx.Tx, _ uuid.UUID, x *row) (string, map[string]any, error) {
		x.ArchivedAt = nil
		return "restored", nil, nil
	})
}

// Delete removes an item with its rates, days and money entries
// (versioned). Linked transactions are not touched.
func (s *Service) Delete(ctx context.Context, id uuid.UUID, version int32) error {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := load(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if x.Version != version {
			return apperr.VersionConflict()
		}
		if _, err := tx.Exec(ctx, `delete from hisaab_items where id = $1 and user_id = $2`, id, uid); err != nil {
			return err
		}
		return record(ctx, tx, uid, "hisaab_item", id, "deleted", map[string]any{"kind": x.Kind})
	})
	return database.MapError(err)
}
