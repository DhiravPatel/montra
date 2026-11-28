package healthcheck

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/healthcalc"
	"montra/backend/internal/domain/period"
	"montra/backend/internal/finance"
)

// Links: where each input lives (web paths; mobile resolves the same).
const (
	linkAccounts      = "/accounts"
	linkAnalytics     = "/analytics"
	linkTransactions  = "/transactions"
	linkUncategorized = "/transactions?uncategorized=true"
	linkLoans         = "/loans"
	linkCards         = "/cards"
	linkBudgets       = "/budgets"
	linkBills         = "/planning/bills"
	linkInsurance     = "/insurance"
	linkSettings      = "/health/settings"
)

// formulas are the English formula texts (clients localize by code).
var formulas = map[string]string{
	healthcalc.Cushion: "Balances of your liquid accounts today ÷ (essential spending over the last 3 full months ÷ 3), in months, " +
		"rounded down to 0.01.",
	healthcalc.SavingsRate: "(Income − spending) ÷ income over the last 3 full months, rounded down to 0.01 %.",
	healthcalc.DebtLoad: "(Monthly EMIs of open loans + the minimum due of each card's latest statement) ÷ (income over the last 3 full " +
		"months ÷ 3), rounded up to 0.01 %. A card EMI is counted once, in its card's minimum due.",
	healthcalc.CardUtilization: "Outstanding on cards that have a credit limit ÷ their limits, rounded up to 0.01 %.",
	healthcalc.BudgetsKept: "Budget periods that stayed within their limit ÷ budget periods, over the last 3 closed periods of each budget, " +
		"rounded down to 0.01 %.",
	healthcalc.BillsOnTime:   "Bills paid on or before their due date ÷ bills due, over the last 3 full months, rounded down to 0.01 %.",
	healthcalc.CoverOnRecord: "The kinds of cover you want on record (health, life) that have an active policy recorded in the Insurance Tracker.",
	healthcalc.RecordsUpToDate: "Days since your latest transaction, and the share of the last 30 days' income, expense and refund " +
		"transactions without a category, rounded up to 0.01 %.",
}

var measureLinks = map[string]string{
	healthcalc.Cushion: linkAccounts, healthcalc.SavingsRate: linkAnalytics, healthcalc.DebtLoad: linkLoans, healthcalc.CardUtilization: linkCards,
	healthcalc.BudgetsKept: linkBudgets, healthcalc.BillsOnTime: linkBills, healthcalc.CoverOnRecord: linkInsurance,
	healthcalc.RecordsUpToDate: linkTransactions,
}

// computation holds one person's inputs while their measures are built.
type computation struct {
	s     *Service
	ctx   context.Context
	tx    pgx.Tx
	uid   uuid.UUID
	user  finance.UserContext
	base  string
	today time.Time
	st    settings
	// months are the 3 full months before the current one (newest first),
	// from..to spanning them.
	months   [healthcalc.Months]period.Range
	from, to time.Time

	flowsDone      bool
	flowsOK        bool
	view           string
	monthsRecorded int
	income         int64
	spending       int64
	flowOther      map[string]bool

	cardsDone bool
	cards     []Card
	cardsErr  error
}

func (c *computation) measure(key string) HealthMeasure {
	m := HealthMeasure{Key: key, Thresholds: thresholdSet(key, c.st.th, !c.st.overridden[key]), FormulaCode: key + "_v1",
		Formula: formulas[key], Inputs: []HealthInput{}, NotIncluded: []string{}, Link: measureLinks[key], Rounding: "none"}
	switch healthcalc.Direction(key) {
	case healthcalc.LowerIsBetter:
		m.Rounding = "up"
	default:
		m.Rounding = "down"
	}
	switch key {
	case healthcalc.CoverOnRecord:
		m.Rounding = "none"
	case healthcalc.RecordsUpToDate:
		m.Rounding = "up"
	}
	return m
}

func (c *computation) monthsPeriod() HealthPeriod {
	return HealthPeriod{Code: "last_3_full_months", From: dateStr(c.from), To: dateStr(c.to)}
}

func (c *computation) todayPeriod() HealthPeriod {
	return HealthPeriod{Code: "today", From: dateStr(c.today), To: dateStr(c.today)}
}

func notEnough(m *HealthMeasure, reason string) {
	m.Band, m.Reason = healthcalc.NotEnoughData, ptr(reason)
}

func apply(m *HealthMeasure, r healthcalc.Result) {
	m.Band = r.Band
	if r.Band == healthcalc.NotEnoughData {
		m.Reason = ptr(r.Reason)
	}
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (c *computation) count(label string, n int64, link string) HealthInput {
	return HealthInput{LabelCode: label, Count: ptr(n), Link: link}
}

func (c *computation) amount(label string, minor int64, link string) HealthInput {
	return HealthInput{LabelCode: label, Amount: money(minor, c.base), Link: link}
}

// loadFlows reads income, spending and how many of the 3 months have any
// counted transaction in the base currency, one window per month.
func (c *computation) loadFlows() error {
	if c.flowsDone {
		return nil
	}
	c.flowsDone, c.flowOther = true, map[string]bool{}
	if c.s.Sources.CashFlow == nil {
		return nil
	}
	c.flowsOK = true
	for _, r := range c.months {
		flows, view, err := c.s.Sources.CashFlow(c.ctx, c.tx, c.uid, r.Start, r.End, nil)
		if err != nil {
			return err
		}
		c.view = view
		for _, f := range flows {
			if f.Currency != c.base {
				if f.Counted > 0 || f.Income != 0 || f.Spending != 0 {
					c.flowOther[f.Currency] = true
				}
				continue
			}
			if f.Counted > 0 {
				c.monthsRecorded++
			}
			c.income += f.Income
			c.spending += f.Spending
		}
	}
	return nil
}

func (c *computation) loadCards() ([]Card, error) {
	if !c.cardsDone {
		c.cardsDone = true
		if c.s.Sources.Cards != nil {
			c.cards, c.cardsErr = c.s.Sources.Cards(c.ctx, c.tx, c.uid)
		}
	}
	return c.cards, c.cardsErr
}

func (c *computation) cushion() (HealthMeasure, error) {
	m := c.measure(healthcalc.Cushion)
	m.Period = c.monthsPeriod()
	if err := c.loadFlows(); err != nil {
		return m, err
	}
	accounts, err := c.s.accounts(c.ctx, c.tx, c.uid)
	if err != nil {
		return m, err
	}
	other := map[string]bool{}
	in := healthcalc.CushionInput{EssentialChosen: len(c.st.essential) > 0, MonthsRecorded: c.monthsRecorded}
	for _, a := range accounts {
		if !c.st.isLiquid(a) {
			continue
		}
		if a.Currency != c.base {
			other[a.Currency] = true
			continue
		}
		in.LiquidAccounts++
		in.Liquid += a.Balance
		m.Parts = append(m.Parts, HealthPart{Kind: "account", ID: a.ID.String(), Label: a.Name, Amount: money(a.Balance, a.Currency),
			Link: linkAccounts + "/" + a.ID.String()})
	}
	if in.EssentialChosen && c.s.Sources.CashFlow != nil {
		flows, _, err := c.s.Sources.CashFlow(c.ctx, c.tx, c.uid, c.from, c.to, c.st.essential)
		if err != nil {
			return m, err
		}
		for _, f := range flows {
			if f.Currency == c.base {
				in.Essential += f.Spending
			} else if f.Counted > 0 || f.Spending != 0 {
				other[f.Currency] = true
			}
		}
	}
	m.Inputs = append(m.Inputs, c.amount("liquid_balance", in.Liquid, linkAccounts))
	if in.EssentialChosen {
		m.Inputs = append(m.Inputs, c.amount("essential_spending", in.Essential, linkAnalytics))
	}
	m.Inputs = append(m.Inputs, c.count("months_counted", healthcalc.Months, linkAnalytics), c.count("months_recorded", int64(c.monthsRecorded), linkTransactions))
	m.NotIncluded = sortedKeys(other)
	if c.s.Sources.CashFlow == nil {
		notEnough(&m, healthcalc.ReasonSourceUnavailable)
		return m, nil
	}
	r := healthcalc.CushionMonths(in, c.st.th.Cushion)
	apply(&m, r)
	switch {
	case r.Band != healthcalc.NotEnoughData:
		m.ValueMonths = ptr(healthcalc.MonthsString(r.Value))
	case r.Reason == healthcalc.ReasonEssentialNotChosen:
		m.Link = linkSettings
	}
	return m, nil
}

func (c *computation) savingsRate() (HealthMeasure, error) {
	m := c.measure(healthcalc.SavingsRate)
	m.Period = c.monthsPeriod()
	if err := c.loadFlows(); err != nil {
		return m, err
	}
	if !c.flowsOK {
		notEnough(&m, healthcalc.ReasonSourceUnavailable)
		return m, nil
	}
	m.Inputs = append(m.Inputs, c.amount("income", c.income, linkAnalytics), c.amount("spending", c.spending, linkAnalytics),
		c.count("months_recorded", int64(c.monthsRecorded), linkTransactions))
	m.NotIncluded = sortedKeys(c.flowOther)
	r := healthcalc.SavingsRateBP(c.income, c.spending, c.monthsRecorded, c.st.th.SavingsRate)
	apply(&m, r)
	if r.Band != healthcalc.NotEnoughData {
		m.ValueBP = ptr(r.Value)
	}
	return m, nil
}

func (c *computation) debtLoad() (HealthMeasure, error) {
	m := c.measure(healthcalc.DebtLoad)
	m.Period = c.monthsPeriod()
	if err := c.loadFlows(); err != nil {
		return m, err
	}
	if !c.flowsOK || c.s.Sources.Loans == nil || c.s.Sources.Cards == nil {
		notEnough(&m, healthcalc.ReasonSourceUnavailable)
		return m, nil
	}
	other := map[string]bool{}
	for k := range c.flowOther {
		other[k] = true
	}
	in := healthcalc.DebtLoadInput{Income: c.income, MonthsRecorded: c.monthsRecorded}
	loans, err := c.s.Sources.Loans(c.ctx, c.tx, c.uid)
	if err != nil {
		return m, err
	}
	for _, l := range loans {
		if l.Currency != c.base {
			other[l.Currency] = true
			continue
		}
		p := HealthPart{Kind: "loan", ID: l.ID.String(), Label: l.Label, Amount: money(l.EMI, l.Currency), Link: linkLoans + "/" + l.ID.String()}
		switch {
		case l.OnCard:
			p.NoteCode = ptr("billed_to_card")
		case l.Paused:
			p.NoteCode = ptr("moratorium")
		default:
			in.MonthlyEMIs += l.EMI
		}
		m.Parts = append(m.Parts, p)
	}
	cards, err := c.loadCards()
	if err != nil {
		return m, err
	}
	for _, cd := range cards {
		if cd.Currency != c.base {
			if cd.Outstanding > 0 {
				other[cd.Currency] = true
			}
			continue
		}
		if cd.Outstanding <= 0 {
			continue // nothing owed: no minimum due
		}
		p := HealthPart{Kind: "card", ID: cd.ID.String(), Label: cd.Name, Link: linkCards + "/" + cd.ID.String()}
		if cd.MinimumDue == nil {
			in.StatementMissing = true
			p.NoteCode = ptr("statement_not_recorded")
		} else {
			in.CardMinimumDues += *cd.MinimumDue
			p.Amount = money(*cd.MinimumDue, cd.Currency)
		}
		m.Parts = append(m.Parts, p)
	}
	m.Inputs = append(m.Inputs, c.amount("monthly_emis", in.MonthlyEMIs, linkLoans), c.amount("card_minimum_dues", in.CardMinimumDues, linkCards),
		c.amount("income", c.income, linkAnalytics), c.count("months_counted", healthcalc.Months, linkAnalytics),
		c.count("months_recorded", int64(c.monthsRecorded), linkTransactions))
	m.NotIncluded = sortedKeys(other)
	r := healthcalc.DebtLoadBP(in, c.st.th.DebtLoad)
	apply(&m, r)
	if r.Band != healthcalc.NotEnoughData {
		m.ValueBP = ptr(r.Value)
	} else if r.Reason == healthcalc.ReasonCardStatementMissing {
		m.Link = linkCards
	}
	return m, nil
}

func (c *computation) cardUtilization() (HealthMeasure, error) {
	m := c.measure(healthcalc.CardUtilization)
	m.Period = c.todayPeriod()
	if c.s.Sources.Cards == nil {
		notEnough(&m, healthcalc.ReasonSourceUnavailable)
		return m, nil
	}
	cards, err := c.loadCards()
	if err != nil {
		return m, err
	}
	other := map[string]bool{}
	var n int
	var outstanding, limits, without int64
	for _, cd := range cards {
		if cd.Currency != c.base {
			other[cd.Currency] = true
			continue
		}
		n++
		p := HealthPart{Kind: "card", ID: cd.ID.String(), Label: cd.Name, Amount: money(cd.Outstanding, cd.Currency), Link: linkCards + "/" + cd.ID.String()}
		if cd.Limit == nil || *cd.Limit <= 0 {
			without++
			p.NoteCode = ptr("no_limit_recorded")
		} else {
			outstanding += cd.Outstanding
			limits += *cd.Limit
			p.Limit = money(*cd.Limit, cd.Currency)
		}
		m.Parts = append(m.Parts, p)
	}
	m.Inputs = append(m.Inputs, c.amount("cards_outstanding", outstanding, linkCards), c.amount("cards_limits", limits, linkCards),
		c.count("cards_without_limit", without, linkCards))
	m.NotIncluded = sortedKeys(other)
	r := healthcalc.CardUtilizationBP(n, outstanding, limits, c.st.th.CardUtilization)
	apply(&m, r)
	if r.Band != healthcalc.NotEnoughData {
		m.ValueBP = ptr(r.Value)
	}
	return m, nil
}

func (c *computation) budgetsKept() (HealthMeasure, error) {
	m := c.measure(healthcalc.BudgetsKept)
	m.Period = HealthPeriod{Code: "last_3_closed_periods", From: dateStr(c.today), To: dateStr(c.today)}
	if c.s.Sources.Budgets == nil {
		notEnough(&m, healthcalc.ReasonSourceUnavailable)
		return m, nil
	}
	periods, err := c.s.Sources.Budgets(c.ctx, c.tx, c.uid, healthcalc.Months)
	if err != nil {
		return m, err
	}
	other := map[string]bool{}
	var kept, total int64
	var from, to *time.Time
	for _, p := range periods {
		if p.Currency != c.base {
			other[p.Currency] = true
			continue
		}
		total++
		if p.Spent <= p.Limit {
			kept++
		}
		if from == nil || p.Start.Before(*from) {
			from = ptr(p.Start)
		}
		if to == nil || p.End.After(*to) {
			to = ptr(p.End)
		}
	}
	if from != nil {
		m.Period.From, m.Period.To = dateStr(*from), dateStr(*to)
	}
	m.Inputs = append(m.Inputs, c.count("budget_periods_kept", kept, linkBudgets), c.count("budget_periods", total, linkBudgets))
	m.NotIncluded = sortedKeys(other)
	r := healthcalc.BudgetsKeptBP(kept, total, c.st.th.BudgetsKept)
	apply(&m, r)
	if r.Band != healthcalc.NotEnoughData {
		m.ValueBP = ptr(r.Value)
	}
	return m, nil
}

func (c *computation) billsOnTime() (HealthMeasure, error) {
	m := c.measure(healthcalc.BillsOnTime)
	m.Period = c.monthsPeriod()
	if c.s.Sources.Bills == nil {
		notEnough(&m, healthcalc.ReasonSourceUnavailable)
		return m, nil
	}
	dues, err := c.s.Sources.Bills(c.ctx, c.tx, c.uid, c.from, c.to)
	if err != nil {
		return m, err
	}
	other := map[string]bool{}
	var onTime, due, unknown int64
	for _, d := range dues {
		if d.Currency != c.base {
			other[d.Currency] = true
			continue
		}
		if d.Paid && d.PaidOn == nil {
			unknown++ // paid, but the payment is no longer linked: left out of both
			continue
		}
		due++
		if d.Paid && !d.PaidOn.After(d.DueOn) {
			onTime++
		}
	}
	m.Inputs = append(m.Inputs, c.count("bills_paid_on_time", onTime, linkBills), c.count("bills_due", due, linkBills))
	if unknown > 0 {
		m.Inputs = append(m.Inputs, c.count("bills_payment_date_unknown", unknown, linkBills))
	}
	m.NotIncluded = sortedKeys(other)
	r := healthcalc.BillsOnTimeBP(onTime, due, c.st.th.BillsOnTime)
	apply(&m, r)
	if r.Band != healthcalc.NotEnoughData {
		m.ValueBP = ptr(r.Value)
	}
	return m, nil
}

func (c *computation) coverOnRecord() (HealthMeasure, error) {
	m := c.measure(healthcalc.CoverOnRecord)
	m.Period = c.todayPeriod()
	if c.s.Sources.Cover == nil {
		notEnough(&m, healthcalc.ReasonSourceUnavailable)
		return m, nil
	}
	cv, err := c.s.Sources.Cover(c.ctx, c.tx, c.uid)
	if err != nil {
		return m, err
	}
	if cv == nil {
		cv = &Cover{}
	}
	b := func(v bool) int64 {
		if v {
			return 1
		}
		return 0
	}
	m.Inputs = append(m.Inputs, c.count("health_cover_recorded", b(cv.HasHealth), linkInsurance), c.count("life_cover_recorded", b(cv.HasLife), linkInsurance))
	r := healthcalc.CoverRecorded(cv.HasHealth, cv.HasLife, c.st.th.CoverRequired)
	apply(&m, r)
	m.ValueCount, m.ValueOf = ptr(r.Value), ptr(r.Of)
	return m, nil
}

func (c *computation) recordsUpToDate() (HealthMeasure, error) {
	m := c.measure(healthcalc.RecordsUpToDate)
	from := c.today.AddDate(0, 0, -29)
	m.Period = HealthPeriod{Code: "last_30_days", From: dateStr(from), To: dateStr(c.today)}
	if c.s.Sources.Activity == nil {
		notEnough(&m, healthcalc.ReasonSourceUnavailable)
		return m, nil
	}
	a, err := c.s.Sources.Activity(c.ctx, c.tx, c.uid, from, c.today)
	if err != nil {
		return m, err
	}
	in := healthcalc.RecordsInput{HasTransactions: a.LastOn != nil, Categorizable: a.Categorizable, Uncategorized: a.Uncategorized}
	if a.LastOn != nil {
		in.DaysSinceLast = int(c.today.Sub(*a.LastOn).Hours() / 24)
		m.Inputs = append(m.Inputs, c.count("days_since_last_transaction", int64(in.DaysSinceLast), linkTransactions),
			HealthInput{LabelCode: "last_transaction_on", Date: ptr(dateStr(*a.LastOn)), Link: linkTransactions})
	}
	m.Inputs = append(m.Inputs, c.count("transactions_30_days", a.Categorizable, linkTransactions),
		c.count("uncategorized_30_days", a.Uncategorized, linkUncategorized))
	r := healthcalc.RecordsUpToDateBand(in, c.st.th.Records)
	apply(&m, r)
	if r.Band != healthcalc.NotEnoughData {
		m.ValueDays, m.UncategorizedBP = ptr(r.Value), ptr(r.Second)
	}
	return m, nil
}

// result is one person's computed health check.
type result struct {
	dto  HealthCheck
	st   settings
	user finance.UserContext
}

// compute builds every measure for uid inside tx (their RLS transaction)
// with their saved settings. It saves nothing of its own.
func (s *Service) compute(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*result, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	st, err := loadSettings(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	c := &computation{s: s, ctx: ctx, tx: tx, uid: uid, user: u, base: u.BaseCurrency, today: localDay(s.now(), u.Loc), st: st, view: "net"}
	msd := u.MonthStartDay
	if msd < 1 || msd > 28 {
		msd = 1
	}
	cur := period.MonthContaining(c.today, msd)
	for i := range c.months {
		cur = period.MonthContaining(cur.Start.AddDate(0, 0, -1), msd)
		c.months[i] = cur
	}
	c.from, c.to = c.months[len(c.months)-1].Start, c.months[0].End
	builders := map[string]func() (HealthMeasure, error){
		healthcalc.Cushion: c.cushion, healthcalc.SavingsRate: c.savingsRate, healthcalc.DebtLoad: c.debtLoad,
		healthcalc.CardUtilization: c.cardUtilization, healthcalc.BudgetsKept: c.budgetsKept, healthcalc.BillsOnTime: c.billsOnTime,
		healthcalc.CoverOnRecord: c.coverOnRecord, healthcalc.RecordsUpToDate: c.recordsUpToDate,
	}
	out := HealthCheck{AsOf: dateStr(c.today), BaseCurrency: c.base, Measures: make([]HealthMeasure, 0, len(healthcalc.Keys)),
		LiquidSource: liquidSource(st.liquidChosen), SettingsVersion: st.version,
		NoteCodes: []string{"rules_of_thumb", "not_advice", "base_currency_only"}}
	bands := make([]string, 0, len(healthcalc.Keys))
	for _, k := range healthcalc.Keys {
		var m HealthMeasure
		if st.hidden[k] {
			m = c.measure(k)
			m.Band, m.Period = healthcalc.Hidden, c.todayPeriod()
		} else if m, err = builders[k](); err != nil {
			return nil, err
		}
		out.Measures = append(out.Measures, m)
		bands = append(bands, m.Band)
	}
	if err := c.loadFlows(); err != nil {
		return nil, err
	}
	out.ReimbursementView = c.view
	out.Headline = headline(healthcalc.Count(bands))
	return &result{dto: out, st: st, user: u}, nil
}

func headline(h healthcalc.Headline) HealthHeadline {
	return HealthHeadline{Good: h.Good, Shown: h.Shown, Watch: h.Watch, Attention: h.Attention, NotEnoughData: h.NotEnoughData}
}
