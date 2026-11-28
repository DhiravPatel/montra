package thinktwice

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/budgetcalc"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/wishlist"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/recurring"
)

// WishlistBudgetFigures are a budget's (or allocation's) figures for the period.
type WishlistBudgetFigures struct {
	Limit     apitypes.Money `json:"limit"`
	Spent     apitypes.Money `json:"spent"`
	Remaining apitypes.Money `json:"remaining"`
	Overspent apitypes.Money `json:"overspent"`
	PercentBP int64          `json:"percent_bp"`
	Pace      string         `json:"pace" enum:"under_pace,on_track,ahead_of_pace,over_budget"`
}

// WishlistBudgetCheck is the related category budget, now and after the purchase.
type WishlistBudgetCheck struct {
	Status         string                 `json:"status" enum:"ok,no_category,no_budget,different_currency" doc:"no_category: the item has no category; no_budget: no active budget limits it; different_currency: the budget is in another currency, so the purchase is not added to it"`
	BudgetID       *uuid.UUID             `json:"budget_id,omitempty"`
	BudgetName     *string                `json:"budget_name,omitempty"`
	AllocationID   *uuid.UUID             `json:"allocation_id,omitempty" doc:"The budget's allocation for this category (or its parent)"`
	AllocationName *string                `json:"allocation_name,omitempty"`
	PeriodStart    *string                `json:"period_start,omitempty"`
	PeriodEnd      *string                `json:"period_end,omitempty"`
	Now            *WishlistBudgetFigures `json:"now,omitempty" doc:"The allocation's figures exactly as GET /budgets/{id} shows them (remaining, spent, limit); pace uses the same calculation"`
	BudgetPaceNow  *string                `json:"budget_pace_now,omitempty" enum:"under_pace,on_track,ahead_of_pace,over_budget" doc:"The whole budget's pace, as on the Budgets screen"`
	After          *WishlistBudgetFigures `json:"after,omitempty" doc:"The allocation after adding the item's price (same calculation); omitted for another currency"`
}

// WishlistUpcomingItem is a bill, recurring payment or renewal due before the next
// income.
type WishlistUpcomingItem struct {
	Date       string          `json:"date"`
	Kind       string          `json:"kind" enum:"recurring,bill,subscription_renewal,trial_end"`
	Title      string          `json:"title"`
	Amount     *apitypes.Money `json:"amount,omitempty"`
	Status     string          `json:"status"`
	EntityType string          `json:"entity_type"`
	EntityID   uuid.UUID       `json:"entity_id"`
}

// WishlistBeforeIncome lists what is due before the next recurring income, taken
// from GET /calendar so the figures match the Calendar exactly.
type WishlistBeforeIncome struct {
	Status         string                 `json:"status" enum:"ok,no_recurring_income" doc:"no_recurring_income: no recurring income is scheduled in the next 93 days"`
	From           string                 `json:"from" doc:"Today (your local date)"`
	NextIncomeDate *string                `json:"next_income_date,omitempty"`
	NextIncomeName *string                `json:"next_income_name,omitempty"`
	Through        *string                `json:"through,omitempty" doc:"The day before the next income: the last date counted"`
	Items          []WishlistUpcomingItem `json:"items" doc:"Calendar items from today through the day before the next income: bills, recurring expenses, subscription renewals and trial charges that are not yet paid, posted or skipped"`
	Totals         []apitypes.Money       `json:"totals" doc:"Sum of items per currency (never added across currencies)"`
	WithoutAmount  int                    `json:"without_amount" doc:"Items with a variable or unknown amount (not in totals)"`
}

// WishlistHistory is the person's regret record in the item's category.
type WishlistHistory struct {
	CategoryID   uuid.UUID `json:"category_id"`
	CategoryName string    `json:"category_name"`
	Reviews      int       `json:"reviews"`
	WorthIt      int       `json:"worth_it"`
	Meh          int       `json:"meh"`
	Regret       int       `json:"regret"`
	RegretRateBP int64     `json:"regret_rate_bp"`
}

// WishlistDecision is the decision screen.
type WishlistDecision struct {
	Item                 WishlistItem         `json:"item"`
	PriceNow             apitypes.Money       `json:"price_now"`
	PriceAdded           apitypes.Money       `json:"price_added"`
	PriceChange          apitypes.Money       `json:"price_change" doc:"Negative: cheaper than when added"`
	WishlistBudgetCheck  WishlistBudgetCheck  `json:"budget_check"`
	WishlistBeforeIncome WishlistBeforeIncome `json:"before_income"`
	WishlistHistory      *WishlistHistory     `json:"history,omitempty" doc:"Shown once the category has 3 or more regret-check answers"`
	Notes                []string             `json:"notes" doc:"How the figures are calculated (English; localize by note_codes)"`
	NoteCodes            []string             `json:"note_codes" enum:"budget_same_as_budgets_screen,bills_same_as_calendar,currencies_separate"`
}

// incomeLookahead is how far the next recurring income is looked for (the
// Calendar's maximum range).
const incomeLookahead = 92

// Decision returns the decision screen for an item that is waiting or
// ready to decide. Budget figures come from the Budgets service and the
// bills from the Calendar, so they always equal those screens.
func (s *Service) Decision(ctx context.Context, id uuid.UUID) (*WishlistDecision, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var x *itemRow
	var u finance.UserContext
	var hist *WishlistHistory
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if x, err = s.load(ctx, tx, uid, id, false); err != nil {
			return err
		}
		if u, err = finance.LoadUser(ctx, tx, uid); err != nil {
			return err
		}
		if x.CategoryID != nil {
			hist, err = categoryHistory(ctx, tx, uid, *x.CategoryID)
		}
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	out := &WishlistDecision{Item: x.WishlistItem, PriceNow: x.Price, PriceAdded: x.AddedPrice, PriceChange: x.PriceChange,
		Notes: []string{
			"Budget figures are the same as on the Budgets screen.",
			"Bills and renewals are the same as on the Calendar.",
			"Amounts in different currencies are shown separately and never added together.",
		},
		NoteCodes: []string{"budget_same_as_budgets_screen", "bills_same_as_calendar", "currencies_separate"}}
	if hist != nil && hist.Reviews >= wishlist.HistoryMinReviews {
		out.WishlistHistory = hist
	}
	if out.WishlistBudgetCheck, err = s.budgetCheck(ctx, x); err != nil {
		return nil, err
	}
	if out.WishlistBeforeIncome, err = s.beforeIncome(ctx, uid, localDate(s.now(), u.Loc)); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) budgetCheck(ctx context.Context, x *itemRow) (WishlistBudgetCheck, error) {
	if x.CategoryID == nil {
		return WishlistBudgetCheck{Status: "no_category"}, nil
	}
	b, a, err := s.Budgets.CategoryBudget(ctx, *x.CategoryID)
	if err != nil {
		return WishlistBudgetCheck{}, err
	}
	if b == nil || a == nil || b.Progress == nil {
		return WishlistBudgetCheck{Status: "no_budget"}, nil
	}
	p := b.Progress
	out := WishlistBudgetCheck{Status: "ok", BudgetID: &b.ID, BudgetName: &b.Name, AllocationID: &a.ID, AllocationName: a.Label,
		PeriodStart: &p.PeriodStart, PeriodEnd: &p.PeriodEnd, BudgetPaceNow: &p.Pace}
	now := budgetcalc.Compute(a.Limit.AmountMinor, a.Spent.AmountMinor, p.ElapsedDays, p.TotalDays)
	// Remaining, spent and limit are the Budgets screen's own values.
	out.Now = &WishlistBudgetFigures{Limit: a.Limit, Spent: a.Spent, Remaining: a.Remaining, Overspent: a.Overspent, PercentBP: a.PercentBP, Pace: now.Pace}
	if b.Currency != x.cur {
		out.Status = "different_currency"
		return out, nil
	}
	spent, err := money.Add(a.Spent.AmountMinor, x.price)
	if err != nil {
		return out, nil
	}
	after := budgetcalc.Compute(a.Limit.AmountMinor, spent, p.ElapsedDays, p.TotalDays)
	out.After = &WishlistBudgetFigures{Limit: a.Limit, Spent: apitypes.M(spent, b.Currency), Remaining: apitypes.M(after.RemainingMinor, b.Currency),
		Overspent: apitypes.M(after.OverspentMinor, b.Currency), PercentBP: after.PercentBP, Pace: after.Pace}
	return out, nil
}

// beforeIncome reads the Calendar from today: the first recurring income
// after today ends the window, and the bills, recurring expenses, renewals
// and trial charges due before it (not yet paid, posted or skipped) are
// listed and totalled per currency.
func (s *Service) beforeIncome(ctx context.Context, uid uuid.UUID, today time.Time) (WishlistBeforeIncome, error) {
	from := finance.LocalDateString(today)
	out := WishlistBeforeIncome{Status: "no_recurring_income", From: from, Items: []WishlistUpcomingItem{}, Totals: []apitypes.Money{}}
	cal, err := s.Recurring.Calendar(ctx, from, finance.LocalDateString(today.AddDate(0, 0, incomeLookahead)))
	if err != nil {
		return out, err
	}
	kinds, err := s.ruleKinds(ctx, uid, cal)
	if err != nil {
		return out, err
	}
	var next *recurring.CalendarItem
	for i := range cal {
		c := &cal[i]
		if c.Kind == "recurring" && kinds[c.EntityID] == "income" && c.Date > from && c.Status != "skipped" {
			next = c
			break
		}
	}
	if next == nil {
		return out, nil
	}
	through := finance.LocalDateString(mustDate(next.Date).AddDate(0, 0, -1))
	out.Status, out.NextIncomeDate, out.NextIncomeName, out.Through = "ok", &next.Date, &next.Title, &through
	totals := map[string]int64{}
	for _, c := range cal {
		if c.Date >= next.Date {
			break
		}
		if !dueBeforeIncome(c, kinds) {
			continue
		}
		out.Items = append(out.Items, WishlistUpcomingItem{Date: c.Date, Kind: c.Kind, Title: c.Title, Amount: c.Amount, Status: c.Status,
			EntityType: c.EntityType, EntityID: c.EntityID})
		if c.Amount == nil {
			out.WithoutAmount++
			continue
		}
		if sum, err := money.Add(totals[c.Amount.Currency], c.Amount.AmountMinor); err == nil {
			totals[c.Amount.Currency] = sum
		}
	}
	curs := make([]string, 0, len(totals))
	for c := range totals {
		curs = append(curs, c)
	}
	sort.Strings(curs)
	for _, c := range curs {
		out.Totals = append(out.Totals, apitypes.M(totals[c], c))
	}
	return out, nil
}

// dueBeforeIncome selects the Calendar items that are money going out and
// still due: bills, recurring expenses, subscription renewals and trial
// ends with a first charge; never income, transfers, shared group
// expenses, goal dates or wishlist decisions.
func dueBeforeIncome(c recurring.CalendarItem, kinds map[uuid.UUID]string) bool {
	switch c.Status {
	case "paid", "posted", "skipped":
		return false
	}
	switch c.Kind {
	case "bill", "subscription_renewal":
		return true
	case "trial_end":
		return c.Amount != nil
	case "recurring":
		return kinds[c.EntityID] == "expense"
	}
	return false
}

// ruleKinds returns the kind (expense, income, transfer) of the recurring
// rules behind the Calendar's recurring items.
func (s *Service) ruleKinds(ctx context.Context, uid uuid.UUID, cal []recurring.CalendarItem) (map[uuid.UUID]string, error) {
	var ids []uuid.UUID
	for _, c := range cal {
		if c.Kind == "recurring" {
			ids = append(ids, c.EntityID)
		}
	}
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	err := s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select id, kind from recurring_rules where id = any($1)`, ids)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			var k string
			if err := rows.Scan(&id, &k); err != nil {
				return err
			}
			out[id] = k
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}

func mustDate(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// categoryHistory counts the regret-check answers in a category.
func categoryHistory(ctx context.Context, tx pgx.Tx, uid, categoryID uuid.UUID) (*WishlistHistory, error) {
	h := &WishlistHistory{CategoryID: categoryID}
	err := tx.QueryRow(ctx, `select c.name,
		count(*) filter (where i.review_answer = 'worth_it')::int, count(*) filter (where i.review_answer = 'meh')::int,
		count(*) filter (where i.review_answer = 'regret')::int
		from categories c left join wishlist_items i on i.category_id = c.id and i.user_id = $1 and i.status = 'reviewed'
		where c.id = $2 and c.user_id = $1 group by c.name`, uid, categoryID).Scan(&h.CategoryName, &h.WorthIt, &h.Meh, &h.Regret)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r := wishlist.CategoryReviews{WorthIt: h.WorthIt, Meh: h.Meh, Regret: h.Regret}
	h.Reviews, h.RegretRateBP = r.Total(), r.RegretRateBP()
	return h, nil
}
