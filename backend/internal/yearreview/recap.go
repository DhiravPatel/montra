package yearreview

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/domain/recap"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// How many categories and merchants a recap shows per currency.
const topN = 5

// YearReviewPeriod describes a recap period.
type YearReviewPeriod struct {
	Key           string `json:"key" doc:"2026 (calendar year), FY2026 (April 2026 to March 2027) or 2026-10 (a month)"`
	Kind          string `json:"kind" enum:"calendar_year,financial_year,month"`
	Year          int    `json:"year" doc:"The calendar year, the financial year's start year, or the month's year"`
	Month         *int   `json:"month,omitempty" doc:"Months only (1-12)"`
	Label         string `json:"label" doc:"English (\"2026\", \"FY 2026-27\", \"October 2026\"); localize from kind, year and month"`
	From          string `json:"from" doc:"First day (YYYY-MM-DD)"`
	To            string `json:"to" doc:"Last day (YYYY-MM-DD)"`
	AvailableFrom string `json:"available_from" doc:"The recap opens on this day: 1 December for a calendar year, 1 March for a financial year, the 1st of the next month for a month"`
	Complete      bool   `json:"complete" doc:"The period has ended; otherwise the figures are so far"`
}

func periodDTO(p recap.Period, today time.Time) YearReviewPeriod {
	from, to := p.Bounds()
	out := YearReviewPeriod{Key: p.Key(), Kind: p.Kind, Year: p.Year, Label: p.Label(), From: recap.DateString(from), To: recap.DateString(to),
		AvailableFrom: recap.DateString(p.AvailableFrom()), Complete: p.Complete(today)}
	if p.Kind == recap.KindMonth {
		m := int(p.Month)
		out.Month = &m
	}
	return out
}

// YearReviewMoney is money in, money out and the savings rate in one
// currency.
type YearReviewMoney struct {
	Currency         string         `json:"currency"`
	MoneyIn          apitypes.Money `json:"money_in" doc:"= /analytics/cash-flow totals[].income for the period"`
	MoneyOut         apitypes.Money `json:"money_out" doc:"= /analytics/cash-flow totals[].net_expense (refunds and reimbursements reduce it)"`
	Net              apitypes.Money `json:"net" doc:"= net_cash_flow: money in minus money out"`
	SavingsRateBP    *int64         `json:"savings_rate_bp,omitempty" doc:"= savings_rate_bp: net / money in, in basis points; omitted without income"`
	TransactionCount int64          `json:"transaction_count"`
}

// YearReviewRanked is one of the top categories or merchants.
type YearReviewRanked struct {
	Rank      int            `json:"rank" doc:"1-5 within its currency"`
	Currency  string         `json:"currency"`
	ID        *uuid.UUID     `json:"id,omitempty" doc:"Category or merchant ID (absent for uncategorized)"`
	Name      string         `json:"name"`
	SystemKey *string        `json:"system_key,omitempty" doc:"Categories: the starter category key, or uncategorized"`
	Color     *string        `json:"color,omitempty"`
	Amount    apitypes.Money `json:"amount" doc:"Net spending, as /analytics/categories or /analytics/merchants"`
	ShareBP   *int64         `json:"share_bp,omitempty" doc:"Categories: share of the currency's net spending in basis points"`
	Count     int64          `json:"count" doc:"Transactions counted"`
}

// YearReviewMonthAmount is one month's net spending.
type YearReviewMonthAmount struct {
	Month  string         `json:"month" doc:"YYYY-MM"`
	Amount apitypes.Money `json:"amount"`
}

// YearReviewMonths is the biggest and quietest month in one currency.
type YearReviewMonths struct {
	Currency           string                `json:"currency"`
	Biggest            YearReviewMonthAmount `json:"biggest"`
	Quietest           YearReviewMonthAmount `json:"quietest"`
	MonthsWithSpending int                   `json:"months_with_spending"`
}

// YearReviewNoSpend is the no-spend days and the longest streak.
type YearReviewNoSpend struct {
	Days          int    `json:"days" doc:"Days without an expense"`
	TrackedDays   int    `json:"tracked_days" doc:"Days counted: from counted_from to counted_to"`
	SpendDays     int    `json:"spend_days"`
	NoSpendBP     int64  `json:"no_spend_bp" doc:"days / tracked_days in basis points"`
	LongestStreak int    `json:"longest_streak" doc:"Consecutive no-spend days"`
	StreakFrom    string `json:"streak_from"`
	StreakTo      string `json:"streak_to"`
	CountedFrom   string `json:"counted_from" doc:"The period's first day, or your first recorded transaction when later"`
	CountedTo     string `json:"counted_to" doc:"The period's last day, or today while it is running"`
}

// YearReviewSubscriptions is what subscriptions cost and how many were
// cancelled.
type YearReviewSubscriptions struct {
	Cost          []apitypes.Money `json:"cost" doc:"Per currency: payments linked to your subscriptions dated in the period"`
	Payments      int              `json:"payments"`
	Subscriptions int              `json:"subscriptions" doc:"Subscriptions with a payment in the period"`
	Cancelled     int              `json:"cancelled" doc:"Subscriptions with a cancellation date in the period"`
}

// YearReviewCount is a count.
type YearReviewCount struct {
	Count int `json:"count"`
}

// YearReviewKept is Think Twice Kept.
type YearReviewKept struct {
	Kept  []apitypes.Money `json:"kept" doc:"Per currency"`
	Items int              `json:"items" doc:"Items skipped"`
}

// YearReviewGroups is group activity.
type YearReviewGroups struct {
	ExpensesSplit int `json:"expenses_split"`
	SettleUps     int `json:"settle_ups"`
}

// YearReviewCash is the Cash Drawer unexplained leak.
type YearReviewCash struct {
	Unexplained []apitypes.Money `json:"unexplained" doc:"Per currency: missing cash net of extra cash found (positive only); = /analytics/cash-flow totals[].unexplained_cash"`
}

// YearReviewInterest is interest paid on loans or cards.
type YearReviewInterest struct {
	Paid  []apitypes.Money `json:"paid" doc:"Per currency"`
	Count int              `json:"count" doc:"Loans or cards with interest in the period"`
}

// YearReviewNetWorthChange is one currency's net-worth change.
type YearReviewNetWorthChange struct {
	Currency string         `json:"currency"`
	Start    apitypes.Money `json:"start"`
	End      apitypes.Money `json:"end"`
	Change   apitypes.Money `json:"change"`
	ChangeBP *int64         `json:"change_bp,omitempty" doc:"change / start in basis points; omitted unless start is above zero"`
}

// YearReviewNetWorth is the net-worth change over the period.
type YearReviewNetWorth struct {
	StartDate  string                     `json:"start_date" doc:"Your first daily snapshot in the period"`
	EndDate    string                     `json:"end_date" doc:"Today (live) while the period runs, otherwise the last snapshot in it"`
	EndLive    bool                       `json:"end_live"`
	Currencies []YearReviewNetWorthChange `json:"currencies" doc:"Never added together"`
}

// YearReviewRecovered is reimbursements recovered.
type YearReviewRecovered struct {
	Recovered []apitypes.Money `json:"recovered" doc:"Per currency"`
	Claims    int              `json:"claims"`
}

// YearReviewExplanation explains how one figure was counted.
type YearReviewExplanation struct {
	Figure  string `json:"figure" enum:"money_in,money_out,savings_rate,top_categories,top_merchants,biggest_month,quietest_month,no_spend_days,longest_streak,subscription_cost,subscriptions_cancelled,goals_reached,kept,group_expenses,settle_ups,unexplained_cash,loan_interest,card_interest,net_worth_change,reimbursements_recovered"`
	Section string `json:"section" enum:"money,top_categories,top_merchants,months,no_spend,subscriptions,goals,think_twice,groups,cash_drawer,loan_interest,card_interest,net_worth,reimbursements"`
	Rule    string `json:"rule" doc:"English; localize by figure"`
	Source  string `json:"source" doc:"Where the same figure is shown (an API path)"`
}

// YearReviewRecap is a recap.
type YearReviewRecap struct {
	Period            YearReviewPeriod         `json:"period"`
	Timezone          string                   `json:"timezone" doc:"Days are counted in this time zone"`
	GeneratedAt       time.Time                `json:"generated_at"`
	ReimbursementView string                   `json:"reimbursement_view" enum:"net,gross" doc:"The view of spending Analytics used (your setting)"`
	Sections          []string                 `json:"sections" enum:"money,top_categories,top_merchants,months,no_spend,subscriptions,goals,think_twice,groups,cash_drawer,loan_interest,card_interest,net_worth,reimbursements" doc:"The sections with data, in story order; every other section is hidden (its field is absent or empty)"`
	Money             []YearReviewMoney        `json:"money" doc:"Per currency, alphabetical; never added together"`
	TopCategories     []YearReviewRanked       `json:"top_categories" doc:"Up to 5 per currency, largest first (subcategories rolled up)"`
	TopMerchants      []YearReviewRanked       `json:"top_merchants" doc:"Up to 5 per currency, largest first"`
	Months            []YearReviewMonths       `json:"months" doc:"Years only; per currency with at least two months of spending"`
	NoSpend           *YearReviewNoSpend       `json:"no_spend,omitempty"`
	Subscriptions     *YearReviewSubscriptions `json:"subscriptions,omitempty"`
	Goals             *YearReviewCount         `json:"goals,omitempty" doc:"Goals reached"`
	ThinkTwice        *YearReviewKept          `json:"think_twice,omitempty"`
	Groups            *YearReviewGroups        `json:"groups,omitempty"`
	CashDrawer        *YearReviewCash          `json:"cash_drawer,omitempty"`
	LoanInterest      *YearReviewInterest      `json:"loan_interest,omitempty"`
	CardInterest      *YearReviewInterest      `json:"card_interest,omitempty"`
	NetWorth          *YearReviewNetWorth      `json:"net_worth,omitempty"`
	Reimbursements    *YearReviewRecovered     `json:"reimbursements,omitempty"`
	HowWeCounted      []YearReviewExplanation  `json:"how_we_counted" doc:"One rule per figure shown"`
}

// errNotAvailable answers a period whose recap has not opened yet.
func errNotAvailable(p recap.Period) error {
	return apperr.Rule("recap_not_available", "This recap is not available yet.", map[string]string{"available_from": recap.DateString(p.AvailableFrom())})
}

// parsePeriod reads a period key (422 on a bad one).
func parsePeriod(key string) (recap.Period, error) {
	p, err := recap.Parse(key)
	if err != nil {
		return p, apperr.FieldError("path.period", "Use 2026 (calendar year), FY2026 (April 2026 to March 2027) or 2026-10 (a month).")
	}
	return p, nil
}

// Recap computes the caller's recap of a period.
func (s *Service) Recap(ctx context.Context, key string) (*YearReviewRecap, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	p, err := parsePeriod(key)
	if err != nil {
		return nil, err
	}
	from, to := p.Bounds()
	out := &YearReviewRecap{GeneratedAt: s.now().UTC(), Sections: []string{}, Money: []YearReviewMoney{}, TopCategories: []YearReviewRanked{},
		TopMerchants: []YearReviewRanked{}, Months: []YearReviewMonths{}, HowWeCounted: []YearReviewExplanation{}}
	has := map[string]bool{}
	var today time.Time
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today = recap.Today(s.now(), u.Loc)
		if !p.Available(today) {
			return errNotAvailable(p)
		}
		out.Period, out.Timezone = periodDTO(p, today), u.Timezone
		return s.fromSources(ctx, tx, uid, u.Timezone, from, to, out, has)
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	if err := s.fromLedger(ctx, p, from, to, today, out, has); err != nil {
		return nil, err
	}
	out.Sections = recap.Visible(has)
	out.HowWeCounted = explain(out)
	return out, nil
}

// fromLedger fills the Analytics sections: money, top categories and
// merchants, the biggest and quietest month, no-spend days and the Cash
// Drawer leak.
func (s *Service) fromLedger(ctx context.Context, p recap.Period, from, to, today time.Time, out *YearReviewRecap, has map[string]bool) error {
	if s.Ledger == nil {
		return nil
	}
	cf, err := s.Ledger.CashFlow(ctx, from, to)
	if err != nil {
		return err
	}
	out.ReimbursementView = cf.View
	cash := &YearReviewCash{Unexplained: []apitypes.Money{}}
	for _, t := range cf.Totals {
		if t.Count > 0 && (t.Income != 0 || t.NetExpense != 0) {
			out.Money = append(out.Money, YearReviewMoney{Currency: t.Currency, MoneyIn: apitypes.M(t.Income, t.Currency),
				MoneyOut: apitypes.M(t.NetExpense, t.Currency), Net: apitypes.M(t.NetCashFlow, t.Currency), SavingsRateBP: t.SavingsRateBP,
				TransactionCount: t.Count})
		}
		if t.Unexplained > 0 {
			cash.Unexplained = append(cash.Unexplained, apitypes.M(t.Unexplained, t.Currency))
		}
	}
	has[recap.SectionMoney] = len(out.Money) > 0
	if len(cash.Unexplained) > 0 {
		out.CashDrawer, has[recap.SectionCashDrawer] = cash, true
	}
	if p.Kind != recap.KindMonth {
		out.Months = monthsOf(cf.Months)
		has[recap.SectionMonths] = len(out.Months) > 0
	}

	cats, err := s.Ledger.TopCategories(ctx, from, to)
	if err != nil {
		return err
	}
	out.TopCategories = ranked(recap.TopN(cats, topN, func(r RankedFigure) string { return r.Currency }, func(r RankedFigure) int64 { return r.Minor }), true)
	has[recap.SectionCategories] = len(out.TopCategories) > 0
	mers, err := s.Ledger.TopMerchants(ctx, from, to, topN)
	if err != nil {
		return err
	}
	out.TopMerchants = ranked(recap.TopN(mers, topN, func(r RankedFigure) string { return r.Currency }, func(r RankedFigure) int64 { return r.Minor }), false)
	has[recap.SectionMerchants] = len(out.TopMerchants) > 0

	sd, err := s.Ledger.SpendDays(ctx, from, to)
	if err != nil {
		return err
	}
	if n, ok := recap.CountNoSpend(from, to, today, sd.FirstTracked, sd.Days); ok {
		out.NoSpend = &YearReviewNoSpend{Days: n.Days, TrackedDays: n.TrackedDays, SpendDays: n.SpendDays,
			NoSpendBP: money.PercentBasisPoints(int64(n.Days), int64(n.TrackedDays)), LongestStreak: n.LongestStreak,
			StreakFrom: recap.DateString(n.StreakFrom), StreakTo: recap.DateString(n.StreakTo), CountedFrom: recap.DateString(n.From),
			CountedTo: recap.DateString(n.To)}
		has[recap.SectionNoSpend] = true
	}
	return nil
}

// monthsOf picks the biggest and quietest month per currency.
func monthsOf(ms []MonthFigure) []YearReviewMonths {
	by := map[string][]recap.MonthAmount{}
	for _, m := range ms {
		by[m.Currency] = append(by[m.Currency], recap.MonthAmount{Month: m.Month, Minor: m.NetExpense})
	}
	curs := make([]string, 0, len(by))
	for c := range by {
		curs = append(curs, c)
	}
	sort.Strings(curs)
	out := []YearReviewMonths{}
	for _, c := range curs {
		b, q, ok := recap.BiggestQuietest(by[c])
		if !ok {
			continue
		}
		n := 0
		for _, m := range by[c] {
			if m.Minor > 0 {
				n++
			}
		}
		out = append(out, YearReviewMonths{Currency: c, MonthsWithSpending: n,
			Biggest:  YearReviewMonthAmount{Month: b.Month.Format("2006-01"), Amount: apitypes.M(b.Minor, c)},
			Quietest: YearReviewMonthAmount{Month: q.Month.Format("2006-01"), Amount: apitypes.M(q.Minor, c)}})
	}
	return out
}

func ranked(rs []RankedFigure, share bool) []YearReviewRanked {
	out := make([]YearReviewRanked, 0, len(rs))
	rank := map[string]int{}
	for _, r := range rs {
		rank[r.Currency]++
		x := YearReviewRanked{Rank: rank[r.Currency], Currency: r.Currency, ID: r.ID, Name: r.Name, SystemKey: r.SystemKey, Color: r.Color,
			Amount: apitypes.M(r.Minor, r.Currency), Count: r.Count}
		if share {
			bp := r.ShareBP
			x.ShareBP = &bp
		}
		out = append(out, x)
	}
	return out
}

// moneyList turns positive counted figures into money per currency.
func moneyList(fs []CountedFigure) ([]apitypes.Money, int, int) {
	out := []apitypes.Money{}
	n, extra := 0, 0
	by := map[string]int64{}
	for _, f := range fs {
		if f.Minor <= 0 {
			continue
		}
		by[f.Currency] += f.Minor
		n += f.Count
		extra += f.Extra
	}
	curs := make([]string, 0, len(by))
	for c := range by {
		curs = append(curs, c)
	}
	sort.Strings(curs)
	for _, c := range curs {
		out = append(out, apitypes.M(by[c], c))
	}
	return out, n, extra
}

// fromSources fills the sections other features own.
func (s *Service) fromSources(ctx context.Context, tx pgx.Tx, uid uuid.UUID, tz string, from, to time.Time, out *YearReviewRecap,
	has map[string]bool) error {
	src := s.Sources
	if src.Subscriptions != nil {
		costs, cancelled, err := src.Subscriptions(ctx, tx, uid, from, to)
		if err != nil {
			return err
		}
		cost, payments, subs := moneyList(costs)
		if len(cost) > 0 || cancelled > 0 {
			out.Subscriptions = &YearReviewSubscriptions{Cost: cost, Payments: payments, Subscriptions: subs, Cancelled: cancelled}
			has[recap.SectionSubscriptions] = true
		}
	}
	if src.GoalsReached != nil {
		n, err := src.GoalsReached(ctx, tx, uid, tz, from, to)
		if err != nil {
			return err
		}
		if n > 0 {
			out.Goals, has[recap.SectionGoals] = &YearReviewCount{Count: n}, true
		}
	}
	if src.Kept != nil {
		ks, err := src.Kept(ctx, tx, uid, from, to)
		if err != nil {
			return err
		}
		if kept, items, _ := moneyList(ks); len(kept) > 0 {
			out.ThinkTwice, has[recap.SectionThinkTwice] = &YearReviewKept{Kept: kept, Items: items}, true
		}
	}
	if src.Groups != nil {
		g, err := src.Groups(ctx, tx, uid, from, to)
		if err != nil {
			return err
		}
		if g.ExpensesSplit > 0 || g.SettleUps > 0 {
			out.Groups, has[recap.SectionGroups] = &YearReviewGroups{ExpensesSplit: g.ExpensesSplit, SettleUps: g.SettleUps}, true
		}
	}
	if src.LoanInterest != nil {
		ls, err := src.LoanInterest(ctx, tx, uid, from, to)
		if err != nil {
			return err
		}
		if paid, n, _ := moneyList(ls); len(paid) > 0 {
			out.LoanInterest, has[recap.SectionLoanInterest] = &YearReviewInterest{Paid: paid, Count: n}, true
		}
	}
	if s.CardInterest != nil {
		cs, err := s.CardInterest.CardInterestInTx(ctx, tx, uid, from, to)
		if err != nil {
			return err
		}
		fs := make([]CountedFigure, 0, len(cs))
		for _, c := range cs {
			fs = append(fs, CountedFigure{Currency: c.Currency, Minor: c.InterestMinor, Count: 1})
		}
		if paid, n, _ := moneyList(fs); len(paid) > 0 {
			out.CardInterest, has[recap.SectionCardInterest] = &YearReviewInterest{Paid: paid, Count: n}, true
		}
	}
	if src.NetWorth != nil {
		start, end, err := src.NetWorth(ctx, tx, uid, from, to)
		if err != nil {
			return err
		}
		if nw := netWorthChange(start, end); nw != nil {
			out.NetWorth, has[recap.SectionNetWorth] = nw, true
		}
	}
	if src.Recovered != nil {
		rs, err := src.Recovered(ctx, tx, uid, from, to)
		if err != nil {
			return err
		}
		if rec, n, _ := moneyList(rs); len(rec) > 0 {
			out.Reimbursements, has[recap.SectionReimbursements] = &YearReviewRecovered{Recovered: rec, Claims: n}, true
		}
	}
	return nil
}

// netWorthChange is end − start per currency (a currency missing at one
// point counts zero there); currencies that did not change are left out.
func netWorthChange(start, end *NetWorthPoint) *YearReviewNetWorth {
	if start == nil || end == nil || !end.Date.After(start.Date) {
		return nil
	}
	curs := map[string]bool{}
	for c := range start.Totals {
		curs[c] = true
	}
	for c := range end.Totals {
		curs[c] = true
	}
	list := make([]string, 0, len(curs))
	for c := range curs {
		list = append(list, c)
	}
	sort.Strings(list)
	out := &YearReviewNetWorth{StartDate: recap.DateString(start.Date), EndDate: recap.DateString(end.Date), EndLive: end.Live,
		Currencies: []YearReviewNetWorthChange{}}
	for _, c := range list {
		a, b := start.Totals[c], end.Totals[c]
		if a == b {
			continue
		}
		x := YearReviewNetWorthChange{Currency: c, Start: apitypes.M(a, c), End: apitypes.M(b, c), Change: apitypes.M(b-a, c)}
		if a > 0 {
			bp := money.PercentBasisPoints(b-a, a)
			x.ChangeBP = &bp
		}
		out.Currencies = append(out.Currencies, x)
	}
	if len(out.Currencies) == 0 {
		return nil
	}
	return out
}
