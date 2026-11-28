package loans

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// ---------------------------------------------------------------- revolving debts (cards)

// MinDueRule is a card's minimum due: a percentage of the balance (basis
// points: 500 = 5 %) with a floor, never more than the balance.
type MinDueRule struct {
	PercentBP  int64
	FloorMinor int64
}

// RevolvingDebt is a revolving balance (a credit card) the planner can include.
type RevolvingDebt struct {
	ID        uuid.UUID // the liability account (Credit Card Manager's card ID is its account ID): loans on it are subtracted
	Label     string
	Currency  string
	OwedMinor int64 // > 0 when money is owed
	// APRPPM and MinDue are the terms the source knows. nil: the person
	// enters them in the planner (saved with the planner's settings).
	APRPPM *int64
	MinDue *MinDueRule
	Source string // "account" today; "card_manager" once Credit Card Manager supplies cards
}

// RevolvingSource lists the revolving debts the debt-free planner can
// include. Credit Card Manager (Wave 3 feature 2) can plug in its own
// source in internal/app; until then AccountCards is used.
type RevolvingSource interface {
	RevolvingDebtsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]RevolvingDebt, error)
}

// AccountCards is the built-in source: the person's active credit-card
// liability accounts with money owed, without terms (the APR and minimum
// due are entered in the planner).
type AccountCards struct{}

// RevolvingDebtsInTx implements RevolvingSource.
func (AccountCards) RevolvingDebtsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]RevolvingDebt, error) {
	rows, err := tx.Query(ctx, `select a.id, a.name, a.currency,
		-coalesce((select sum(e.amount_minor) from account_ledger_entries e where e.account_id = a.id), 0)::bigint
		from financial_accounts a where a.user_id = $1 and a.account_type = 'credit_card' and a.status = 'active' order by a.display_order, a.created_at`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RevolvingDebt{}
	for rows.Next() {
		var d RevolvingDebt
		if err := rows.Scan(&d.ID, &d.Label, &d.Currency, &d.OwedMinor); err != nil {
			return nil, err
		}
		if d.OwedMinor > 0 {
			d.Source = "account"
			out = append(out, d)
		}
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- DTOs

// LoanCardTermsInput is a card's APR and minimum-due rule, entered in the planner.
type LoanCardTermsInput struct {
	AccountID     uuid.UUID `json:"account_id"`
	APR           string    `json:"apr" doc:"Annual percentage rate, like 42"`
	MinDuePercent string    `json:"min_due_percent" doc:"Minimum due as a percent of the balance, like 5"`
	MinDueFloor   string    `json:"min_due_floor,omitempty" doc:"At least this much each month (in the card's currency)"`
}

// LoanPlannerInput runs (or saves) the debt-free planner.
type LoanPlannerInput struct {
	Currency     string               `json:"currency,omitempty" doc:"The plan's currency (debts in other currencies are listed as excluded); default your base currency"`
	Strategy     string               `json:"strategy" enum:"avalanche,snowball,custom" doc:"avalanche: highest rate first; snowball: smallest balance first; custom: your order"`
	ExtraMonthly string               `json:"extra_monthly,omitempty" doc:"Paid each month on top of the minimums"`
	CustomOrder  []uuid.UUID          `json:"custom_order,omitempty" maxItems:"200" doc:"Custom: debt IDs in the order to pay them off"`
	Excluded     []uuid.UUID          `json:"excluded,omitempty" maxItems:"200" doc:"Debts left out of the plan"`
	Cards        []LoanCardTermsInput `json:"cards,omitempty" maxItems:"100"`
}

// LoanCardTerms are a card's saved terms.
type LoanCardTerms struct {
	AccountID     uuid.UUID       `json:"account_id"`
	APR           string          `json:"apr"`
	MinDuePercent string          `json:"min_due_percent"`
	MinDueFloor   *apitypes.Money `json:"min_due_floor,omitempty"`
}

// LoanPlannerPreset is the planner's saved settings.
type LoanPlannerPreset struct {
	Currency     *string         `json:"currency,omitempty"`
	Strategy     string          `json:"strategy" enum:"avalanche,snowball,custom"`
	ExtraMonthly *apitypes.Money `json:"extra_monthly,omitempty" doc:"In the preset currency"`
	CustomOrder  []uuid.UUID     `json:"custom_order"`
	Excluded     []uuid.UUID     `json:"excluded"`
	Cards        []LoanCardTerms `json:"cards"`
	Saved        bool            `json:"saved" doc:"False until you save settings (these are the defaults)"`
}

// LoanPlannerDebt is a debt the planner can include.
type LoanPlannerDebt struct {
	ID         uuid.UUID       `json:"id" doc:"A loan ID or a card's account ID"`
	Kind       string          `json:"kind" enum:"loan,card"`
	Label      string          `json:"label"`
	Currency   string          `json:"currency"`
	Balance    apitypes.Money  `json:"balance" doc:"A loan: what its schedule says is owed today; a card: what its account owes less in_loans (its revolving balance)"`
	InLoans    *apitypes.Money `json:"in_loans,omitempty" doc:"A card: what the schedules of the open loans on its account (card EMIs) say is owed today. The card's account still holds those purchases, but each loan is planned on its own, so it is left out of the card's balance (never counted twice)"`
	AnnualRate *string         `json:"annual_rate,omitempty" doc:"A loan's current rate or a card's APR (absent until a card's terms are entered)"`
	MinPayment *apitypes.Money `json:"min_payment,omitempty" doc:"A loan: its current EMI"`
	NeedsTerms bool            `json:"needs_terms" doc:"A card without an APR and minimum-due rule yet"`
	Source     string          `json:"source" enum:"loan,account,card_manager"`
}

// LoanPlannerSetup is what the planner page starts from.
type LoanPlannerSetup struct {
	Preset     LoanPlannerPreset `json:"preset"`
	Debts      []LoanPlannerDebt `json:"debts"`
	Currencies []string          `json:"currencies" doc:"Currencies with debts"`
}

// LoanPlannerStrategy is one strategy's outcome.
type LoanPlannerStrategy struct {
	Strategy      string          `json:"strategy" enum:"avalanche,snowball,custom,minimum" doc:"minimum: minimum payments only (the baseline)"`
	Finished      bool            `json:"finished" doc:"False when the plan does not finish within 600 months"`
	Months        int             `json:"months"`
	DebtFreeOn    *string         `json:"debt_free_on,omitempty" doc:"YYYY-MM of the last payment"`
	TotalInterest apitypes.Money  `json:"total_interest" doc:"Σ the monthly interest rows"`
	TotalPaid     apitypes.Money  `json:"total_paid"`
	MonthlyBudget apitypes.Money  `json:"monthly_budget" doc:"Paid every month (0 for minimum: each month's minimums)"`
	InterestSaved *apitypes.Money `json:"interest_saved,omitempty" doc:"Versus minimum payments only (when both finish)"`
}

// LoanPlannerDebtRow is a debt in the chosen plan.
type LoanPlannerDebtRow struct {
	ID          uuid.UUID      `json:"id"`
	Kind        string         `json:"kind" enum:"loan,card"`
	Label       string         `json:"label"`
	Balance     apitypes.Money `json:"balance"`
	AnnualRate  string         `json:"annual_rate"`
	MinPayment  apitypes.Money `json:"min_payment" doc:"The first month's minimum"`
	PayoffMonth *int           `json:"payoff_month,omitempty"`
	PayoffOn    *string        `json:"payoff_on,omitempty" doc:"YYYY-MM"`
	Interest    apitypes.Money `json:"interest" doc:"Σ this debt's monthly interest"`
}

// LoanPlannerMonth is one month of the chosen plan. The *_minor arrays
// line up with plan.debts (minor units of the plan's currency).
type LoanPlannerMonth struct {
	N             int            `json:"n"`
	Month         string         `json:"month" doc:"YYYY-MM"`
	Opening       apitypes.Money `json:"opening"`
	Interest      apitypes.Money `json:"interest"`
	Payment       apitypes.Money `json:"payment"`
	Closing       apitypes.Money `json:"closing"`
	InterestMinor []int64        `json:"interest_minor"`
	PaymentMinor  []int64        `json:"payment_minor"`
	BalanceMinor  []int64        `json:"balance_minor" doc:"Each debt's closing balance (the chart's series)"`
}

// LoanPlannerPlan is the month-by-month plan of the chosen strategy.
type LoanPlannerPlan struct {
	Strategy      string               `json:"strategy" enum:"avalanche,snowball,custom"`
	Order         []uuid.UUID          `json:"order" doc:"Where the extra money goes, first to last"`
	Debts         []LoanPlannerDebtRow `json:"debts"`
	MonthlyBudget apitypes.Money       `json:"monthly_budget"`
	Finished      bool                 `json:"finished"`
	Diverging     bool                 `json:"diverging" doc:"A balance keeps growing: its payments never cover its interest"`
	Months        int                  `json:"months"`
	DebtFreeOn    *string              `json:"debt_free_on,omitempty"`
	TotalInterest apitypes.Money       `json:"total_interest" doc:"Exactly Σ months[].interest"`
	TotalPaid     apitypes.Money       `json:"total_paid"`
	Rows          []LoanPlannerMonth   `json:"months_detail"`
}

// LoanPlannerExcluded is a debt left out, with the reason.
type LoanPlannerExcluded struct {
	ID       uuid.UUID `json:"id"`
	Kind     string    `json:"kind" enum:"loan,card"`
	Label    string    `json:"label"`
	Currency string    `json:"currency"`
	Reason   string    `json:"reason" enum:"other_currency,card_terms_missing,excluded,nothing_owed"`
}

// LoanPlannerResult is a planner run.
type LoanPlannerResult struct {
	Currency     string                `json:"currency"`
	StartMonth   string                `json:"start_month" doc:"YYYY-MM of month 1 (next month)"`
	Comparison   []LoanPlannerStrategy `json:"comparison" doc:"Every strategy side by side, the minimum-only baseline last"`
	Plan         LoanPlannerPlan       `json:"plan" doc:"The chosen strategy month by month"`
	Excluded     []LoanPlannerExcluded `json:"excluded"`
	Explanations []LoanExplanation     `json:"explanations"`
	Assumptions  []string              `json:"assumptions" enum:"rates_fixed,loan_minimum_is_current_emi,card_minimum_rule_as_entered,moratoriums_ignored,interest_monthly_on_opening_balance" doc:"What the plan assumes (it is an estimate)"`
}

// ---------------------------------------------------------------- setup and presets

type cardTerms struct {
	AccountID     uuid.UUID `json:"account_id"`
	APRPPM        int64     `json:"apr_ppm"`
	MinPercentBP  int64     `json:"min_percent_bp"`
	MinFloorMinor int64     `json:"min_floor_minor"`
}

type presetRow struct {
	currency *string
	strategy string
	extra    int64
	order    []uuid.UUID
	excluded []uuid.UUID
	cards    []cardTerms
	saved    bool
}

func loadPreset(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (*presetRow, error) {
	p := &presetRow{strategy: loancalc.StrategyAvalanche, order: []uuid.UUID{}, excluded: []uuid.UUID{}, cards: []cardTerms{}}
	var raw []byte
	err := tx.QueryRow(ctx, `select currency, strategy, extra_minor, custom_order, excluded, card_terms from loan_planner_presets where user_id = $1`, uid).
		Scan(&p.currency, &p.strategy, &p.extra, &p.order, &p.excluded, &raw)
	if database.IsNoRows(err) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	p.saved = true
	if err := json.Unmarshal(raw, &p.cards); err != nil {
		p.cards = []cardTerms{}
	}
	return p, nil
}

// debtSource is a debt before it enters a plan.
type debtSource struct {
	LoanPlannerDebt
	ratePPM *int64
	min     *loancalc.MinRule
	owed    int64
}

// plannerDebts lists the loans and cards the planner can include (any currency).
func (s *Service) plannerDebts(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cards []cardTerms) ([]debtSource, error) {
	views, err := s.views(ctx, tx, uid, `select `+loanCols+loanFrom+` where l.user_id = $1 and l.status = 'active' and l.archived_at is null
		order by l.created_at`, uid)
	if err != nil {
		return nil, err
	}
	out := []debtSource{}
	// What the planned loans on each liability account still owe: a card's
	// account balance includes the purchases turned into card EMIs, which
	// banks move out of the revolving balance and bill as installments.
	onAccount := map[uuid.UUID]int64{}
	for _, v := range views {
		cur := v.current()
		owed := v.outstanding()
		onAccount[v.l.AccountID] += owed
		d := debtSource{LoanPlannerDebt: LoanPlannerDebt{ID: v.l.ID, Kind: "loan", Label: v.l.LenderLabel, Currency: v.l.Currency,
			Balance: v.l.money(owed), AnnualRate: ptr(loancalc.FormatRatePPM(cur.RatePPM)), MinPayment: ptr(v.l.money(cur.EMI)), Source: "loan"},
			ratePPM: ptr(cur.RatePPM), min: &loancalc.MinRule{Fixed: cur.EMI}, owed: owed}
		out = append(out, d)
	}
	revolving, err := s.revolving().RevolvingDebtsInTx(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	saved := map[uuid.UUID]cardTerms{}
	for _, c := range cards {
		saved[c.AccountID] = c
	}
	for _, r := range revolving {
		owed := r.OwedMinor
		var inLoans *apitypes.Money
		if n := onAccount[r.ID]; n > 0 {
			inLoans = ptr(m(n, r.Currency))
			owed -= n
		}
		if owed <= 0 {
			continue // nothing revolving: the loans on the card cover what it owes
		}
		d := debtSource{LoanPlannerDebt: LoanPlannerDebt{ID: r.ID, Kind: "card", Label: r.Label, Currency: r.Currency, Balance: m(owed, r.Currency),
			InLoans: inLoans, Source: r.Source}, owed: owed}
		switch t, ok := saved[r.ID]; {
		case r.APRPPM != nil && r.MinDue != nil:
			d.ratePPM, d.min = r.APRPPM, &loancalc.MinRule{PercentBP: r.MinDue.PercentBP, Floor: r.MinDue.FloorMinor}
		case ok:
			d.ratePPM, d.min = ptr(t.APRPPM), &loancalc.MinRule{PercentBP: t.MinPercentBP, Floor: t.MinFloorMinor}
		}
		if d.ratePPM != nil {
			d.AnnualRate = ptr(loancalc.FormatRatePPM(*d.ratePPM))
		} else {
			d.NeedsTerms = true
		}
		out = append(out, d)
	}
	return out, nil
}

func presetDTO(p *presetRow) LoanPlannerPreset {
	out := LoanPlannerPreset{Currency: p.currency, Strategy: p.strategy, CustomOrder: p.order, Excluded: p.excluded, Cards: []LoanCardTerms{}, Saved: p.saved}
	if p.currency != nil {
		out.ExtraMonthly = ptr(m(p.extra, *p.currency))
	}
	for _, c := range p.cards {
		t := LoanCardTerms{AccountID: c.AccountID, APR: loancalc.FormatRatePPM(c.APRPPM), MinDuePercent: bpPercent(c.MinPercentBP)}
		if p.currency != nil && c.MinFloorMinor > 0 {
			t.MinDueFloor = ptr(m(c.MinFloorMinor, *p.currency))
		}
		out.Cards = append(out.Cards, t)
	}
	return out
}

// bpPercent renders basis points as a percent: 500 → "5", 250 → "2.5".
func bpPercent(bp int64) string { return loancalc.FormatRatePPM(bp * 100) }

// PlannerSetup returns the saved settings and the debts the planner can include.
func (s *Service) PlannerSetup(ctx context.Context) (*LoanPlannerSetup, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *LoanPlannerSetup
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := loadPreset(ctx, tx, uid)
		if err != nil {
			return err
		}
		debts, err := s.plannerDebts(ctx, tx, uid, p.cards)
		if err != nil {
			return err
		}
		out = &LoanPlannerSetup{Preset: presetDTO(p), Debts: []LoanPlannerDebt{}, Currencies: []string{}}
		seen := map[string]bool{}
		for _, d := range debts {
			out.Debts = append(out.Debts, d.LoanPlannerDebt)
			if !seen[d.Currency] {
				seen[d.Currency] = true
				out.Currencies = append(out.Currencies, d.Currency)
			}
		}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// plannerValues validates planner input against the caller's debts.
func plannerValues(ctx context.Context, tx pgx.Tx, uid uuid.UUID, in LoanPlannerInput) (*presetRow, error) {
	p := &presetRow{strategy: in.Strategy, order: in.CustomOrder, excluded: in.Excluded, cards: []cardTerms{}}
	if p.order == nil {
		p.order = []uuid.UUID{}
	}
	if p.excluded == nil {
		p.excluded = []uuid.UUID{}
	}
	switch p.strategy {
	case loancalc.StrategyAvalanche, loancalc.StrategySnowball, loancalc.StrategyCustom:
	default:
		return nil, apperr.FieldError("body.strategy", "Choose avalanche, snowball or custom.")
	}
	cur := strings.ToUpper(strings.TrimSpace(in.Currency))
	if cur == "" {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		cur = u.BaseCurrency
	}
	if !currency.Valid(cur) {
		return nil, apperr.FieldError("body.currency", "Choose a supported currency.")
	}
	p.currency = &cur
	if strings.TrimSpace(in.ExtraMonthly) != "" {
		x, err := parseOptAmount("body.extra_monthly", in.ExtraMonthly, cur)
		if err != nil {
			return nil, err
		}
		p.extra = *x
	}
	seen := map[uuid.UUID]bool{}
	for i, c := range in.Cards {
		field := "body.cards[" + itoa(i) + "]"
		if seen[c.AccountID] {
			return nil, apperr.FieldError(field+".account_id", "Each card once.")
		}
		seen[c.AccountID] = true
		var cardCur string
		var owner uuid.UUID
		err := tx.QueryRow(ctx, `select user_id, currency from financial_accounts where id = $1 and account_type = 'credit_card'`, c.AccountID).Scan(&owner, &cardCur)
		if database.IsNoRows(err) || (err == nil && owner != uid) {
			return nil, apperr.FieldError(field+".account_id", "Choose one of your credit card accounts.")
		}
		if err != nil {
			return nil, err
		}
		apr, err := parseRate(field+".apr", c.APR)
		if err != nil {
			return nil, err
		}
		pctPPM, ok := loancalc.ParseRatePercent(strings.TrimSpace(c.MinDuePercent))
		if !ok || pctPPM == 0 || pctPPM%100 != 0 {
			return nil, apperr.FieldError(field+".min_due_percent", "Enter the minimum due as a percent of the balance, like 5 (up to 2 decimals).")
		}
		t := cardTerms{AccountID: c.AccountID, APRPPM: apr, MinPercentBP: pctPPM / 100}
		if strings.TrimSpace(c.MinDueFloor) != "" {
			f, err := parseOptAmount(field+".min_due_floor", c.MinDueFloor, cardCur)
			if err != nil {
				return nil, err
			}
			t.MinFloorMinor = *f
		}
		p.cards = append(p.cards, t)
	}
	return p, nil
}

// SavePreset saves the planner's settings (last write wins).
func (s *Service) SavePreset(ctx context.Context, in LoanPlannerInput) (*LoanPlannerSetup, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := plannerValues(ctx, tx, uid, in)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(p.cards)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into loan_planner_presets (user_id, currency, strategy, extra_minor, custom_order, excluded, card_terms)
			values ($1,$2,$3,$4,$5,$6,$7) on conflict (user_id) do update set currency = excluded.currency, strategy = excluded.strategy,
			extra_minor = excluded.extra_minor, custom_order = excluded.custom_order, excluded = excluded.excluded, card_terms = excluded.card_terms,
			version = loan_planner_presets.version + 1`, uid, p.currency, p.strategy, p.extra, p.order, p.excluded, raw)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return s.PlannerSetup(ctx)
}

// ---------------------------------------------------------------- simulation

// Simulate runs the debt-free planner (nothing is saved): every strategy
// side by side plus the chosen one month by month, in one currency.
func (s *Service) Simulate(ctx context.Context, in LoanPlannerInput) (*LoanPlannerResult, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *LoanPlannerResult
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := plannerValues(ctx, tx, uid, in)
		if err != nil {
			return err
		}
		saved, err := loadPreset(ctx, tx, uid)
		if err != nil {
			return err
		}
		// Cards entered now win over saved terms.
		terms := p.cards
		for _, c := range saved.cards {
			found := false
			for _, t := range terms {
				found = found || t.AccountID == c.AccountID
			}
			if !found {
				terms = append(terms, c)
			}
		}
		debts, err := s.plannerDebts(ctx, tx, uid, terms)
		if err != nil {
			return err
		}
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		out, err = simulate(p, debts, s.today(u.Loc))
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

func monthLabel(start time.Time, n int) string {
	return time.Date(start.Year(), start.Month()+time.Month(n-1), 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
}

func simulate(p *presetRow, debts []debtSource, today time.Time) (*LoanPlannerResult, error) {
	cur := *p.currency
	start := time.Date(today.Year(), today.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	out := &LoanPlannerResult{Currency: cur, StartMonth: start.Format("2006-01"), Comparison: []LoanPlannerStrategy{}, Excluded: []LoanPlannerExcluded{},
		Assumptions: []string{"rates_fixed", "loan_minimum_is_current_emi", "card_minimum_rule_as_entered", "moratoriums_ignored",
			"interest_monthly_on_opening_balance"}}
	excluded := map[uuid.UUID]bool{}
	for _, id := range p.excluded {
		excluded[id] = true
	}
	var debtsIn []loancalc.Debt
	var used []debtSource
	for _, d := range debts {
		reason := ""
		switch {
		case d.Currency != cur:
			reason = "other_currency"
		case excluded[d.ID]:
			reason = "excluded"
		case d.owed <= 0:
			reason = "nothing_owed"
		case d.ratePPM == nil || d.min == nil:
			reason = "card_terms_missing"
		}
		if reason != "" {
			out.Excluded = append(out.Excluded, LoanPlannerExcluded{ID: d.ID, Kind: d.Kind, Label: d.Label, Currency: d.Currency, Reason: reason})
			continue
		}
		debtsIn = append(debtsIn, loancalc.Debt{ID: d.ID.String(), Balance: d.owed, RatePPM: *d.ratePPM, Min: *d.min})
		used = append(used, d)
	}
	order := make([]string, len(p.order))
	for i, id := range p.order {
		order[i] = id.String()
	}
	plans := map[string]*loancalc.Plan{}
	for _, st := range []string{loancalc.StrategyAvalanche, loancalc.StrategySnowball, loancalc.StrategyCustom, loancalc.StrategyMinimum} {
		if st == loancalc.StrategyCustom && p.strategy != loancalc.StrategyCustom {
			continue
		}
		plan, err := loancalc.Simulate(loancalc.PlanInput{Debts: debtsIn, Strategy: st, Order: order, Extra: p.extra})
		if err != nil {
			return nil, ruleError(err)
		}
		plans[st] = plan
	}
	base := plans[loancalc.StrategyMinimum]
	for _, st := range []string{loancalc.StrategyAvalanche, loancalc.StrategySnowball, loancalc.StrategyCustom, loancalc.StrategyMinimum} {
		plan := plans[st]
		if plan == nil {
			continue
		}
		row := LoanPlannerStrategy{Strategy: st, Finished: plan.Finished, Months: plan.Months, TotalInterest: m(plan.TotalInterest, cur),
			TotalPaid: m(plan.TotalPaid, cur), MonthlyBudget: m(plan.Budget, cur)}
		if plan.Finished && plan.Months > 0 {
			row.DebtFreeOn = ptr(monthLabel(start, plan.Months))
		}
		if st != loancalc.StrategyMinimum && plan.Finished && base.Finished {
			row.InterestSaved = ptr(m(base.TotalInterest-plan.TotalInterest, cur))
		}
		out.Comparison = append(out.Comparison, row)
	}
	chosen := plans[p.strategy]
	pl := LoanPlannerPlan{Strategy: p.strategy, Order: []uuid.UUID{}, Debts: []LoanPlannerDebtRow{}, MonthlyBudget: m(chosen.Budget, cur),
		Finished: chosen.Finished, Diverging: chosen.Diverging, Months: chosen.Months, TotalInterest: m(chosen.TotalInterest, cur),
		TotalPaid: m(chosen.TotalPaid, cur), Rows: []LoanPlannerMonth{}}
	if chosen.Finished && chosen.Months > 0 {
		pl.DebtFreeOn = ptr(monthLabel(start, chosen.Months))
	}
	for _, id := range chosen.Order {
		u, _ := uuid.Parse(id)
		pl.Order = append(pl.Order, u)
	}
	for i, d := range used {
		row := LoanPlannerDebtRow{ID: d.ID, Kind: d.Kind, Label: d.Label, Balance: m(d.owed, cur), AnnualRate: loancalc.FormatRatePPM(*d.ratePPM),
			MinPayment: m(d.min.Due(d.owed+loancalc.Interest(d.owed, *d.ratePPM)), cur), Interest: m(chosen.DebtInterest[i], cur)}
		if pm := chosen.PayoffMonth[i]; pm > 0 {
			row.PayoffMonth, row.PayoffOn = ptr(pm), ptr(monthLabel(start, pm))
		}
		pl.Debts = append(pl.Debts, row)
	}
	for _, r := range chosen.Rows {
		pl.Rows = append(pl.Rows, LoanPlannerMonth{N: r.N, Month: monthLabel(start, r.N), Opening: m(r.Opening, cur), Interest: m(r.Interest, cur),
			Payment: m(r.Payment, cur), Closing: m(r.Closing, cur), InterestMinor: r.DebtInterest, PaymentMinor: r.DebtPayment, BalanceMinor: r.DebtClosing})
	}
	out.Plan = pl
	est := ptr("planner_assumptions")
	out.Explanations = []LoanExplanation{
		{Figure: "planner_budget", Formula: "budget = Σ first-month minimums + extra; what a cleared debt frees rolls over to the next in the order",
			Inputs: []LoanExplainInput{in("extra", "extra", major(p.extra, cur))}, Result: major(chosen.Budget, cur), Rounding: "none", Estimate: est},
		{Figure: "planner_total_interest", Formula: "Σ monthly interest rows; each = round(balance × APR ÷ 12 ÷ 100), half away from zero",
			Inputs: []LoanExplainInput{in("months", "months", itoa(chosen.Months)), in("monthly_interest_rows", "rows", itoa(len(chosen.Rows)))},
			Result: major(chosen.TotalInterest, cur), Rounding: "half_away_from_zero", Estimate: est},
		{Figure: "debt_free_date", Formula: "the month of the last payment (month 1 = next month; at most 600 months)",
			Inputs: []LoanExplainInput{in("months", "months", itoa(chosen.Months))}, Result: derefOr(pl.DebtFreeOn, "—"), Rounding: "none", Estimate: est},
	}
	return out, nil
}

func derefOr(s *string, def string) string {
	if s == nil {
		return def
	}
	return *s
}
