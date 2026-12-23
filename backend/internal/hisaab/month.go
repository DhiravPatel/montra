package hisaab

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	calc "montra/backend/internal/domain/hisaabcalc"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// HisaabDay is one day of a month.
type HisaabDay struct {
	Date      string  `json:"date"`
	InRange   bool    `json:"in_range" doc:"Between the start date and the last day"`
	Scheduled bool    `json:"scheduled" doc:"A working or delivery day within the dates"`
	Status    string  `json:"status" enum:"present,absent,half_day,paid_leave,delivered,skipped,off,none" doc:"none: outside the dates; off: not a working or delivery day"`
	Marked    bool    `json:"marked" doc:"Set by you; otherwise the usual for the day"`
	Quantity  *string `json:"quantity,omitempty" doc:"Supplies: the quantity delivered"`
	Future    bool    `json:"future"`
}

// HisaabLine is one row of the month's sum.
type HisaabLine struct {
	Code        string         `json:"code" enum:"salary,extra_days,absence_deduction,day_pay,supply"`
	Quantity    string         `json:"quantity" doc:"Days (halves as .5) or the quantity of the supply"`
	Rate        apitypes.Money `json:"rate" doc:"Monthly salary, day rate or price per unit"`
	WorkingDays *int           `json:"working_days,omitempty" doc:"salary, extra_days, absence_deduction: the month's working days the salary is divided by"`
	Amount      apitypes.Money `json:"amount"`
	Subtract    bool           `json:"subtract" doc:"Taken away from the total"`
}

// HisaabMonth is a month statement: every day, the sum line by line, the
// money entries and the balance.
type HisaabMonth struct {
	ItemID             uuid.UUID      `json:"item_id"`
	Month              string         `json:"month" doc:"YYYY-MM"`
	Currency           string         `json:"currency"`
	Kind               string         `json:"kind" enum:"helper,supply"`
	PayBasis           string         `json:"pay_basis" enum:"monthly,per_day,per_unit"`
	WorkingDays        int            `json:"working_days" doc:"Working or delivery days in the whole month"`
	ScheduledDays      int            `json:"scheduled_days" doc:"Helpers: working days within the dates"`
	WorkedDays         string         `json:"worked_days" doc:"Helpers: days worked (paid leave not included; halves as .5)"`
	AbsentDays         int            `json:"absent_days"`
	HalfDays           int            `json:"half_days"`
	PaidLeaveDays      int            `json:"paid_leave_days"`
	ExtraDays          string         `json:"extra_days" doc:"Monthly helpers: days worked on an off day"`
	UnpaidDays         string         `json:"unpaid_days" doc:"Monthly helpers with deductions: absences beyond the paid leaves"`
	PaidLeavesPerMonth int            `json:"paid_leaves_per_month"`
	DeductAbsences     bool           `json:"deduct_absences"`
	DeliveredDays      int            `json:"delivered_days"`
	SkippedDays        int            `json:"skipped_days"`
	TotalQuantity      string         `json:"total_quantity"`
	Days               []HisaabDay    `json:"days"`
	Lines              []HisaabLine   `json:"lines"`
	Earned             apitypes.Money `json:"earned" doc:"The sum of the lines"`
	Bonuses            apitypes.Money `json:"bonuses"`
	Deductions         apitypes.Money `json:"deductions"`
	Due                apitypes.Money `json:"due" doc:"earned + bonuses − deductions"`
	Paid               apitypes.Money `json:"paid"`
	AdvanceRecovered   apitypes.Money `json:"advance_recovered" doc:"Advance adjusted against this month"`
	Balance            apitypes.Money `json:"balance" doc:"due − paid − advance_recovered; negative when you paid more"`
	BalanceState       string         `json:"balance_state" enum:"to_pay,settled,overpaid"`
	Projected          bool           `json:"projected" doc:"The month is not over: days ahead count as usual"`
	Entries            []HisaabEntry  `json:"entries" doc:"Money entries for this month, by date"`
	AdvanceOutstanding apitypes.Money `json:"advance_outstanding" doc:"All advances given minus all recovered, as of now"`
}

// HisaabMonthPath binds {id} and {month}.
type HisaabMonthPath struct {
	ID    uuid.UUID `path:"id"`
	Month string    `path:"month" doc:"YYYY-MM"`
}

// HisaabDayPath binds {id} and {date}.
type HisaabDayPath struct {
	ID   uuid.UUID `path:"id"`
	Date string    `path:"date" doc:"YYYY-MM-DD"`
}

// HisaabDayInput marks one day. "usual" removes the mark.
type HisaabDayInput struct {
	Status   string `json:"status" enum:"usual,present,absent,half_day,paid_leave,delivered,skipped" doc:"Helpers: present, absent, half_day, paid_leave (absent and paid_leave on working days only; present or half_day on an off day is an extra day). Supplies: delivered or skipped. usual: back to the default for the day"`
	Quantity string `json:"quantity,omitempty" maxLength:"10" doc:"Supplies, delivered: the quantity (default: the usual quantity)"`
}

// monthMoney is the money entries of an item for a month.
type monthMoney struct {
	bonus, deduction, paid, recovered int64
}

func balanceState(b int64) string {
	switch {
	case b > 0:
		return "to_pay"
	case b < 0:
		return "overpaid"
	}
	return "settled"
}

// loadMarks reads the stored marks of items within [from, to).
func loadMarks(ctx context.Context, tx pgx.Tx, uid uuid.UUID, ids []uuid.UUID, from, to time.Time) (map[uuid.UUID]map[time.Time]calc.Mark, error) {
	rows, err := tx.Query(ctx, `select item_id, day, status, coalesce(qty_centi, 0) from hisaab_days
		where user_id = $1 and item_id = any($2) and day >= $3 and day < $4`, uid, ids, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]map[time.Time]calc.Mark{}
	for rows.Next() {
		var id uuid.UUID
		var d time.Time
		var m calc.Mark
		if err := rows.Scan(&id, &d, &m.Status, &m.Qty); err != nil {
			return nil, err
		}
		if out[id] == nil {
			out[id] = map[time.Time]calc.Mark{}
		}
		out[id][d] = m
	}
	return out, rows.Err()
}

// loadMonthMoney sums the entries of items for a month.
func loadMonthMoney(ctx context.Context, tx pgx.Tx, uid uuid.UUID, ids []uuid.UUID, month time.Time) (map[uuid.UUID]monthMoney, error) {
	rows, err := tx.Query(ctx, `select item_id, kind, sum(amount_minor)::bigint, sum(advance_recovered_minor)::bigint from hisaab_entries
		where user_id = $1 and item_id = any($2) and month = $3 group by item_id, kind`, uid, ids, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]monthMoney{}
	for rows.Next() {
		var id uuid.UUID
		var kind string
		var amt, rec int64
		if err := rows.Scan(&id, &kind, &amt, &rec); err != nil {
			return nil, err
		}
		m := out[id]
		switch kind {
		case "bonus":
			m.bonus += amt
		case "deduction":
			m.deduction += amt
		case "payment":
			m.paid += amt
			m.recovered += rec
		}
		out[id] = m
	}
	return out, rows.Err()
}

// loadOutstanding is each item's advances minus what payments recovered.
func loadOutstanding(ctx context.Context, tx pgx.Tx, uid uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
	rows, err := tx.Query(ctx, `select item_id, (coalesce(sum(amount_minor) filter (where kind = 'advance'), 0)
		- coalesce(sum(advance_recovered_minor), 0))::bigint from hisaab_entries where user_id = $1 and item_id = any($2) group by item_id`, uid, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]int64{}
	for rows.Next() {
		var id uuid.UUID
		var v int64
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, rows.Err()
}

// dtos builds the list view of items: rates, today, this month and the
// advance outstanding, with one query per kind of data.
func (s *Service) dtos(ctx context.Context, tx pgx.Tx, uid uuid.UUID, list []row) ([]HisaabItem, error) {
	out := make([]HisaabItem, 0, len(list))
	if len(list) == 0 {
		return out, nil
	}
	today, err := s.userToday(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	month := calc.MonthStart(today)
	ids := make([]uuid.UUID, len(list))
	for i := range list {
		ids[i] = list[i].ID
	}
	rates, err := loadRates(ctx, tx, uid, ids)
	if err != nil {
		return nil, err
	}
	marks, err := loadMarks(ctx, tx, uid, ids, month, month.AddDate(0, 1, 0))
	if err != nil {
		return nil, err
	}
	sums, err := loadMonthMoney(ctx, tx, uid, ids, month)
	if err != nil {
		return nil, err
	}
	outstanding, err := loadOutstanding(ctx, tx, uid, ids)
	if err != nil {
		return nil, err
	}
	for i := range list {
		x := &list[i]
		x.Rates = rates[x.ID]
		it := x.calcItem()
		m := calc.Compute(it, month, marks[x.ID], today)
		mm := sums[x.ID]
		due := m.Earned + mm.bonus - mm.deduction
		settled := mm.paid + mm.recovered
		d := HisaabItem{ID: x.ID, Kind: x.Kind, Role: x.Role, Label: x.Label, Currency: x.Currency, PayBasis: x.Basis, Unit: x.Unit,
			WorkDays: calc.DaysFromMask(x.WorkDays), PaidLeavesPerMonth: x.PaidLeaves, DeductAbsences: x.DeductAbsences,
			StartOn: dateStr(x.Start), EndOn: optDateStr(x.End), Notes: x.Notes, Archived: x.ArchivedAt != nil,
			CurrentRate: money(calc.RateOn(it.Rates, today), x.Currency), Rates: []HisaabRate{},
			AdvanceOutstanding: money(outstanding[x.ID], x.Currency), Version: x.Version, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt,
			ThisMonth: HisaabMonthSummary{Month: calc.FormatMonth(month), Due: money(due, x.Currency), Settled: money(settled, x.Currency),
				Balance: money(due-settled, x.Currency), BalanceState: balanceState(due - settled), Projected: m.Projected}}
		if x.DefaultQty != nil {
			q := calc.FormatQty(*x.DefaultQty)
			d.DefaultQuantity = &q
		}
		for _, r := range x.Rates {
			d.Rates = append(d.Rates, HisaabRate{ID: r.ID, EffectiveFrom: dateStr(r.From), Amount: money(r.Amount, x.Currency)})
		}
		if day := m.Days[today.Day()-1]; day.InRange {
			d.Today = &HisaabToday{Date: dateStr(today), Scheduled: day.Scheduled, Status: day.Status, Marked: day.Marked, Quantity: qtyStr(day)}
		}
		out = append(out, d)
	}
	return out, nil
}

func qtyStr(d calc.Day) *string {
	if d.Status != calc.Delivered {
		return nil
	}
	q := calc.FormatQty(d.Qty)
	return &q
}

// checkMonth accepts months from the item's first month (or the first
// money entry's, for advances given before) to next month.
func checkMonth(field string, month, start, today time.Time) error {
	if month.Before(calc.MonthStart(start).AddDate(-1, 0, 0)) || month.After(calc.MonthStart(today).AddDate(0, 1, 0)) {
		return apperr.FieldCode(field, "month_out_of_range", "Choose a month from a year before the start date to next month.", nil)
	}
	return nil
}

// Month returns the statement of one month.
func (s *Service) Month(ctx context.Context, id uuid.UUID, monthStr string) (*HisaabMonth, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	month, err := calc.ParseMonth(monthStr)
	if err != nil {
		return nil, apperr.FieldError("path.month", "Use YYYY-MM.")
	}
	var out *HisaabMonth
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		x, err := load(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		if err := checkMonth("path.month", month, x.Start, today); err != nil {
			return err
		}
		out, err = monthInTx(ctx, tx, uid, &x, month, today)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

func monthInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, x *row, month, today time.Time) (*HisaabMonth, error) {
	ids := []uuid.UUID{x.ID}
	marks, err := loadMarks(ctx, tx, uid, ids, month, month.AddDate(0, 1, 0))
	if err != nil {
		return nil, err
	}
	sums, err := loadMonthMoney(ctx, tx, uid, ids, month)
	if err != nil {
		return nil, err
	}
	outstanding, err := loadOutstanding(ctx, tx, uid, ids)
	if err != nil {
		return nil, err
	}
	entries, err := listEntries(ctx, tx, uid, x, `and month = $3 order by on_date, created_at, id`, month)
	if err != nil {
		return nil, err
	}
	m := calc.Compute(x.calcItem(), month, marks[x.ID], today)
	cur := x.Currency
	mm := sums[x.ID]
	due := m.Earned + mm.bonus - mm.deduction
	bal := due - mm.paid - mm.recovered
	out := &HisaabMonth{ItemID: x.ID, Month: calc.FormatMonth(month), Currency: cur, Kind: x.Kind, PayBasis: x.Basis,
		WorkingDays: m.WorkingDays, ScheduledDays: m.Scheduled, WorkedDays: calc.FormatHalves(m.WorkedHalves), AbsentDays: m.AbsentDays,
		HalfDays: m.HalfDays, PaidLeaveDays: m.PaidLeaveDays, ExtraDays: calc.FormatHalves(m.ExtraHalves),
		UnpaidDays: calc.FormatHalves(m.UnpaidHalves), PaidLeavesPerMonth: x.PaidLeaves, DeductAbsences: x.DeductAbsences,
		DeliveredDays: m.Delivered, SkippedDays: m.Skipped, TotalQuantity: calc.FormatQty(m.TotalQty),
		Days: make([]HisaabDay, 0, len(m.Days)), Lines: []HisaabLine{},
		Earned: money(m.Earned, cur), Bonuses: money(mm.bonus, cur), Deductions: money(mm.deduction, cur), Due: money(due, cur),
		Paid: money(mm.paid, cur), AdvanceRecovered: money(mm.recovered, cur), Balance: money(bal, cur), BalanceState: balanceState(bal),
		Projected: m.Projected, Entries: entries, AdvanceOutstanding: money(outstanding[x.ID], cur)}
	for _, d := range m.Days {
		out.Days = append(out.Days, HisaabDay{Date: dateStr(d.Date), InRange: d.InRange, Scheduled: d.Scheduled, Status: d.Status,
			Marked: d.Marked, Quantity: qtyStr(d), Future: d.Future})
	}
	for _, l := range m.Lines {
		hl := HisaabLine{Code: l.Code, Rate: money(l.Rate, cur), Amount: money(l.Amount, cur), Subtract: l.Subtract}
		switch l.Code {
		case calc.LineSupply:
			hl.Quantity = calc.FormatQty(l.Units)
		case calc.LineDayPay:
			hl.Quantity = calc.FormatHalves(l.Units)
		default:
			hl.Quantity = calc.FormatHalves(l.Units)
			w := m.WorkingDays
			hl.WorkingDays = &w
		}
		out.Lines = append(out.Lines, hl)
	}
	return out, nil
}

// SetDay marks one day (or puts it back to usual) and returns that month.
// A mark equal to the usual for the day is not stored.
func (s *Service) SetDay(ctx context.Context, p HisaabDayPath, in HisaabDayInput) (*HisaabMonth, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	day, err := parseDate("path.date", p.Date)
	if err != nil {
		return nil, err
	}
	var out *HisaabMonth
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		// The item row is locked so marks never race an edit of its dates.
		x, err := load(ctx, tx, uid, p.ID, true)
		if err != nil {
			return err
		}
		if x.ArchivedAt != nil {
			return errArchived()
		}
		today, err := s.userToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		if day.Before(x.Start) || (x.End != nil && day.After(*x.End)) {
			return apperr.FieldCode("path.date", "outside_dates", "This day is outside the start date and the last day.", nil)
		}
		if day.After(today.AddDate(0, 0, planAheadDays)) {
			return apperr.FieldCode("path.date", "too_far_ahead", "You can mark days up to two months ahead.", nil)
		}
		it := x.calcItem()
		scheduled := calc.Scheduled(x.WorkDays, day)
		var q *int64
		store := in.Status != "usual"
		if store {
			if !calc.MarkAllowed(&it, in.Status, scheduled) {
				return apperr.FieldCode("body.status", "status_not_allowed", "This mark does not fit this day.", nil)
			}
			if in.Quantity != "" && in.Status != calc.Delivered {
				return apperr.FieldError("body.quantity", "Only a delivery has a quantity.")
			}
			if in.Status == calc.Delivered {
				v := *x.DefaultQty
				if in.Quantity != "" {
					if v, err = qty("body.quantity", in.Quantity); err != nil {
						return err
					}
				}
				q = &v
			}
			// The usual for the day is not stored.
			if scheduled && (in.Status == calc.Present || (in.Status == calc.Delivered && *q == *x.DefaultQty)) {
				store = false
			}
			if !scheduled && in.Status == calc.Skipped {
				store = false
			}
		}
		if store {
			if _, err := tx.Exec(ctx, `insert into hisaab_days (item_id, user_id, day, status, qty_centi) values ($1,$2,$3,$4,$5)
				on conflict (item_id, day) do update set status = excluded.status, qty_centi = excluded.qty_centi, updated_at = now()`,
				x.ID, uid, day, in.Status, q); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `delete from hisaab_days where item_id = $1 and user_id = $2 and day = $3`, x.ID, uid, day); err != nil {
			return err
		}
		out, err = monthInTx(ctx, tx, uid, &x, calc.MonthStart(day), today)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}
