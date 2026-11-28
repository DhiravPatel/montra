package forecast

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/cashflow"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

func itoa(n int) string { return strconv.Itoa(n) }

// Notes of a forecast (English; clients localize by code).
var noteText = map[string]string{
	"only_scheduled_counted": "Only scheduled and planned items are counted; everyday spending is not predicted.",
	"currencies_separate":    "Currencies and accounts stay separate; amounts in different currencies are never added together.",
	"pending_included":       "Today's balances are your tracked balances, pending transactions included.",
	"pending_excluded":       "Today's balances leave your pending transactions out, so they differ from your tracked balances.",
	"estimates_labelled":     "A varying amount uses the last amount paid and is labelled an estimate; with no history it is listed as amount unknown and left out.",
	"overdue_counts_today":   "An overdue item that is still unpaid counts today.",
}

const safeFormula = "Safe to spend = today's balances of your spending accounts − scheduled and planned outflows from them before the next income − their buffers"

// options select one computation. The zero value is the saved forecast.
type options struct {
	horizon        int   // 0: the saved horizon
	includePending *bool // nil: the saved choice
	off            map[string]bool
	add            []CashForecastWhatIfItem
	whatIf         bool
}

// computed is a forecast with the engine's result and inputs.
type computed struct {
	dto      *CashForecast
	res      *cashflow.Result
	accounts []account
	settings settings
	today    time.Time
}

// itemKey is the stable identity of a source item.
func itemKey(it SourceItem) string {
	k := it.Kind + ":" + it.ID.String()
	if it.Occurrence != "" {
		k += ":" + it.Occurrence
	}
	return k
}

// weekOf is the first day of d's week for a week starting on ws.
func weekOf(d time.Time, ws time.Weekday) time.Time {
	return d.AddDate(0, 0, -((int(d.Weekday()) - int(ws) + 7) % 7))
}

// meta is a source item prepared for the engine.
type meta struct {
	SourceItem
	key           string
	account       *account // resolved paying or receiving account (nil: none or inactive)
	accountSource string
	to            *account
}

// plannedItems lists the caller's open planned items up to to as source
// items. One past its date is still open ("did this happen?") and counts
// today until it is marked done or removed.
func plannedItems(ctx context.Context, tx pgx.Tx, uid uuid.UUID, to time.Time) ([]SourceItem, error) {
	rows, err := tx.Query(ctx, `select id, label, direction, amount_minor, currency, planned_on, account_id from forecast_planned_items
		where user_id = $1 and status = 'open' and planned_on <= $2 order by planned_on, created_at, id limit 1000`, uid, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SourceItem{}
	for rows.Next() {
		it := SourceItem{Kind: KindPlanned, Direction: cashflow.Out, AmountBasis: BasisFixed, Link: "/forecast/planned"}
		var dir string
		var amount int64
		var acct uuid.UUID
		if err := rows.Scan(&it.ID, &it.Label, &dir, &amount, &it.Currency, &it.Date, &acct); err != nil {
			return nil, err
		}
		if dir == DirectionIncome {
			it.Direction = cashflow.In
		}
		it.AmountMinor, it.AccountID, it.Date = &amount, &acct, cashflow.Day(it.Date)
		out = append(out, it)
	}
	return out, rows.Err()
}

// whatIfItems validates the hypothetical items of a what-if.
func whatIfItems(add []CashForecastWhatIfItem, accounts map[uuid.UUID]*account, today, end time.Time) ([]SourceItem, error) {
	if len(add) > maxWhatIfAdd {
		return nil, apperr.FieldError("body.add", "Add at most "+itoa(maxWhatIfAdd)+" hypothetical items.")
	}
	out := make([]SourceItem, 0, len(add))
	for i, x := range add {
		field := "body.add[" + itoa(i) + "]"
		label, err := cleanText(field+".label", x.Label, 1, 80)
		if err != nil {
			return nil, err
		}
		a, ok := accounts[x.AccountID]
		if !ok {
			return nil, apperr.FieldError(field+".account_id", "Choose one of your active accounts.")
		}
		d, err := parseDate(field+".date", x.Date)
		if err != nil {
			return nil, err
		}
		if d.Before(today) || d.After(end) {
			return nil, apperr.FieldError(field+".date", "Choose a date from today to the last day of the forecast.")
		}
		dir := cashflow.Out
		switch x.Direction {
		case cashflow.In:
			dir = cashflow.In
		case cashflow.Out:
		default:
			return nil, apperr.FieldError(field+".direction", "Choose money in or money out.")
		}
		amount, err := finance.ParseAmount(field+".amount", x.Amount, a.Currency)
		if err != nil {
			return nil, err
		}
		id := a.ID
		out = append(out, SourceItem{Kind: KindWhatIf, Occurrence: itoa(i + 1), Date: d, Label: *label, Direction: dir, AmountMinor: &amount,
			AmountBasis: BasisFixed, Currency: a.Currency, AccountID: &id})
	}
	return out, nil
}

// compute builds the caller's forecast inside tx (their RLS transaction).
func (s *Service) compute(ctx context.Context, tx pgx.Tx, uid uuid.UUID, o options) (*computed, error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	st, err := loadSettings(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	horizon, pending := st.Horizon, st.IncludePending
	if o.horizon != 0 {
		if !validHorizon(o.horizon) {
			return nil, apperr.FieldError("horizon_days", "Choose 30, 60 or 90 days.")
		}
		horizon = o.horizon
	}
	if o.includePending != nil {
		pending = *o.includePending
	}
	today := s.today(u.Loc)
	end := today.AddDate(0, 0, horizon)
	accounts, err := loadAccounts(ctx, tx, uid, st.Version > 0)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]*account, len(accounts))
	// The default account per currency for items that name none: the
	// forecast setting, else the profile's default account.
	type def struct {
		a      *account
		source string
	}
	defaults := map[string]def{}
	for i := range accounts {
		a := &accounts[i]
		byID[a.ID] = a
		if a.Default {
			defaults[a.Currency] = def{a, "forecast_default"}
		}
	}
	var profile *uuid.UUID
	if err := tx.QueryRow(ctx, `select default_account_id from user_preferences where user_id = $1`, uid).Scan(&profile); err != nil {
		return nil, err
	}
	if profile != nil {
		if a, ok := byID[*profile]; ok && !a.Liability {
			if _, set := defaults[a.Currency]; !set {
				defaults[a.Currency] = def{a, "profile_default"}
			}
		}
	}

	// Items: planned, then each source in wiring order, then what-if.
	items, err := plannedItems(ctx, tx, uid, end)
	if err != nil {
		return nil, err
	}
	r := Range{Today: today, To: end}
	for _, group := range [][]Source{s.Sources, s.ExtraSources} {
		for _, src := range group {
			if src == nil {
				continue
			}
			list, err := src(ctx, tx, uid, r)
			if err != nil {
				return nil, err
			}
			items = append(items, list...)
		}
	}
	extra, err := whatIfItems(o.add, byID, today, end)
	if err != nil {
		return nil, err
	}
	items = append(items, extra...)

	in := cashflow.Input{Today: today, Horizon: horizon, Accounts: make([]cashflow.Account, 0, len(accounts))}
	pendingCount := 0
	for _, a := range accounts {
		// The tracked balance includes pending transactions; the toggle
		// takes them out.
		opening := a.Ledger
		if !pending {
			opening -= a.PendingNet
		}
		pendingCount += a.PendingCount
		in.Accounts = append(in.Accounts, cashflow.Account{ID: a.ID.String(), Currency: a.Currency, Opening: opening, Buffer: a.Buffer,
			Liability: a.Liability, Spending: a.Spending})
	}
	metas := make([]meta, 0, len(items))
	excluded := []CashForecastExcludedItem{}
	seen := map[string]bool{}
	usedDefault := ""
	for _, it := range items {
		m := meta{SourceItem: it, key: itemKey(it), accountSource: "item"}
		m.Date = cashflow.Day(m.Date)
		if seen[m.key] || m.Date.After(end) {
			continue // counted once; nothing beyond the last day
		}
		seen[m.key] = true
		if m.AmountBasis == "" {
			m.AmountBasis = BasisFixed
		}
		ci := cashflow.Item{Key: m.key, Date: m.Date, Direction: m.Direction, Currency: m.Currency, Off: o.off[m.key]}
		if m.AmountMinor != nil {
			ci.Amount, ci.Known = *m.AmountMinor, true
		}
		if m.ToAccountID != nil {
			ci.ToAccount = m.ToAccountID.String()
			m.to = byID[*m.ToAccountID]
			// An item with no amount may carry no currency (a card due with
			// no statement): it is the receiving account's.
			if m.Currency == "" && m.to != nil {
				m.Currency, ci.Currency = m.to.Currency, m.to.Currency
			}
		}
		switch {
		case m.AccountID != nil:
			ci.Account = m.AccountID.String()
			m.account = byID[*m.AccountID]
		default:
			if d, ok := defaults[m.Currency]; ok {
				ci.Account, m.account, m.accountSource = d.a.ID.String(), d.a, d.source
			}
		}
		if m.NotCounted != "" {
			excluded = append(excluded, excludedDTO(m, m.NotCounted))
			continue
		}
		in.Items = append(in.Items, ci)
		metas = append(metas, m)
	}
	res, err := cashflow.Project(in)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	cur := map[string]string{}
	for _, a := range accounts {
		cur[a.ID.String()] = a.Currency
	}
	dto := &CashForecast{Today: dateStr(today), To: dateStr(end), HorizonDays: horizon, IncludePending: pending, PendingCount: pendingCount,
		WhatIf: o.whatIf, HasAccounts: len(accounts) > 0, SpendingSource: spendingSource(st.Version), LowDays: res.LowDays,
		FirstLowOn: dateStrP(res.FirstLowOn), GeneratedAt: s.now().UTC(), SettingsVersion: st.Version,
		Accounts: make([]CashForecastAccount, 0, len(accounts)), Currencies: make([]CashForecastCurrency, 0, len(res.Currencies)),
		Items: make([]CashForecastItem, 0, len(res.Counted)), SafeToSpend: make([]SafeToSpend, 0, len(res.Safe))}

	moves := map[string]int{}
	for _, c := range res.Counted {
		m := metas[c.Index]
		for _, e := range c.Effects {
			moves[e.Account]++
		}
		item := CashForecastItem{Key: m.key, SourceKind: m.Kind, Occurrence: m.Occurrence, Label: m.Label, Date: dateStr(c.Date),
			DueOn: dateStr(m.Date), Overdue: c.Overdue, WeekOf: dateStr(weekOf(c.Date, u.WeekStart)), Direction: m.Direction,
			Amount: money(*m.AmountMinor, m.Currency), AmountBasis: m.AmountBasis, AccountID: m.account.ID, AccountName: m.account.Name,
			AccountSource: m.accountSource, Link: m.Link}
		if m.Kind != KindWhatIf {
			item.SourceID = ptr(m.ID)
		}
		if m.to != nil {
			item.ToAccountID, item.ToAccountName = ptr(m.to.ID), ptr(m.to.Name)
		}
		if m.accountSource != "item" && (usedDefault == "" || m.accountSource == "forecast_default") {
			usedDefault = m.accountSource
		}
		dto.Items = append(dto.Items, item)
	}
	if usedDefault != "" {
		dto.DefaultAccountNote = &usedDefault
	}
	for _, e := range res.Excluded {
		switch e.Reason {
		case cashflow.ReasonAmountUnknown, cashflow.ReasonNoAccount, cashflow.ReasonAccountInactive, cashflow.ReasonCurrencyMismatch,
			cashflow.ReasonSwitchedOff:
			excluded = append(excluded, excludedDTO(metas[e.Index], e.Reason))
		}
	}
	sort.SliceStable(excluded, func(i, j int) bool { return excluded[i].DueOn < excluded[j].DueOn })
	dto.Excluded = excluded
	for _, e := range excluded {
		c := &dto.ExcludedCounts
		switch e.Reason {
		case cashflow.ReasonAmountUnknown:
			c.AmountUnknown++
		case cashflow.ReasonNoAccount:
			c.NoAccount++
		case cashflow.ReasonAccountInactive:
			c.AccountInactive++
		case cashflow.ReasonCurrencyMismatch:
			c.CurrencyMismatch++
		case ReasonBilledToCard:
			c.BilledToCard++
		case cashflow.ReasonSwitchedOff:
			c.SwitchedOff++
			continue
		}
		c.Total++
	}

	days := func(ps []cashflow.DayPoint, currency string) []CashForecastDay {
		out := make([]CashForecastDay, len(ps))
		for i, p := range ps {
			out[i] = CashForecastDay{Date: dateStr(p.Date), Balance: money(p.Balance, currency), Change: money(p.Change, currency), Low: p.Low}
		}
		return out
	}
	for i, sr := range res.Accounts {
		a := accounts[i]
		fa := CashForecastAccount{AccountID: a.ID, Name: a.Name, AccountType: a.Type, IsLiability: a.Liability, Currency: a.Currency,
			Spending: a.Spending, Opening: money(sr.Opening, a.Currency), PendingNet: money(a.PendingNet, a.Currency),
			Closing: money(sr.Closing, a.Currency), Lowest: CashForecastPoint{Date: dateStr(sr.Lowest.Date), Balance: money(sr.Lowest.Balance, a.Currency)},
			LowDays: sr.LowDays, LowStretches: make([]CashForecastLowStretch, 0, len(sr.Stretches)), Days: days(sr.Days, a.Currency),
			CountedItems: moves[sr.Account], DefaultAccount: defaults[a.Currency].a == &accounts[i]}
		if !a.Liability {
			fa.Buffer = ptr(money(a.Buffer, a.Currency))
		}
		for _, x := range sr.Stretches {
			fa.LowStretches = append(fa.LowStretches, CashForecastLowStretch{From: dateStr(x.From), To: dateStr(x.To), Days: x.Days,
				Lowest: money(x.Lowest, a.Currency), LowestOn: dateStr(x.LowestOn)})
		}
		dto.Accounts = append(dto.Accounts, fa)
	}
	for _, cs := range res.Currencies {
		n := 0
		for _, a := range accounts {
			if !a.Liability && a.Currency == cs.Currency {
				n++
			}
		}
		dto.Currencies = append(dto.Currencies, CashForecastCurrency{Currency: cs.Currency, Opening: money(cs.Days[0].Balance-cs.Days[0].Change, cs.Currency),
			Closing: money(cs.Days[len(cs.Days)-1].Balance, cs.Currency),
			Lowest:  CashForecastPoint{Date: dateStr(cs.Lowest.Date), Balance: money(cs.Lowest.Balance, cs.Currency)},
			Days:    days(cs.Days, cs.Currency), Accounts: n})
	}
	safeItem := func(idx int, amount int64, currency string) SafeToSpendItem {
		c := res.Counted[idx]
		m := metas[c.Index]
		return SafeToSpendItem{Key: m.key, SourceKind: m.Kind, Label: m.Label, Date: dateStr(c.Date), Amount: money(amount, currency), Link: m.Link}
	}
	for _, sf := range res.Safe {
		x := SafeToSpend{Currency: sf.Currency, Amount: money(max(sf.Amount, 0), sf.Currency), Short: sf.Short, Before: dateStr(sf.Before),
			Balance: money(sf.Balance, sf.Currency), Outflows: money(sf.Outflows, sf.Currency), Buffers: money(sf.Buffers, sf.Currency),
			WindowFrom: dateStr(sf.WindowFrom), WindowTo: dateStr(sf.WindowTo), NextIncomeOn: dateStrP(sf.NextIncomeOn),
			NoIncomeInHorizon: sf.NoIncomeInHorizon, Accounts: []SafeToSpendAccount{}, Items: make([]SafeToSpendItem, 0, len(sf.Items)),
			IncomeNotCounted: make([]SafeToSpendItem, 0, len(sf.IncomeNotCounted)), Formula: safeFormula,
			FormulaCode: "balance_minus_outflows_minus_buffers"}
		if sf.Short {
			x.ShortBy = ptr(money(sf.ShortBy, sf.Currency))
		}
		for i, a := range accounts {
			if a.Spending && !a.Liability && a.Currency == sf.Currency {
				x.Accounts = append(x.Accounts, SafeToSpendAccount{AccountID: a.ID, Name: a.Name, Balance: money(in.Accounts[i].Opening, a.Currency),
					Buffer: money(a.Buffer, a.Currency)})
			}
		}
		for _, it := range sf.Items {
			x.Items = append(x.Items, safeItem(it.Counted, it.Amount, sf.Currency))
		}
		for _, idx := range sf.IncomeNotCounted {
			var net int64
			for _, e := range res.Counted[idx].Effects {
				if cur[e.Account] == sf.Currency && isSpending(accounts, e.Account) {
					net += e.Delta
				}
			}
			x.IncomeNotCounted = append(x.IncomeNotCounted, safeItem(idx, net, sf.Currency))
		}
		dto.SafeToSpend = append(dto.SafeToSpend, x)
	}
	codes := []string{"only_scheduled_counted", "currencies_separate", "pending_excluded", "estimates_labelled", "overdue_counts_today"}
	if pending {
		codes[2] = "pending_included"
	}
	dto.NoteCodes = codes
	for _, c := range codes {
		dto.Notes = append(dto.Notes, noteText[c])
	}
	return &computed{dto: dto, res: res, accounts: accounts, settings: st, today: today}, nil
}

func isSpending(accounts []account, id string) bool {
	for _, a := range accounts {
		if a.ID.String() == id {
			return a.Spending && !a.Liability
		}
	}
	return false
}

func excludedDTO(m meta, reason string) CashForecastExcludedItem {
	e := CashForecastExcludedItem{Key: m.key, SourceKind: m.Kind, Occurrence: m.Occurrence, Label: m.Label, DueOn: dateStr(m.Date),
		Direction: m.Direction, Reason: reason, Link: m.Link}
	if m.Kind != KindWhatIf {
		e.SourceID = ptr(m.ID)
	}
	if m.AmountMinor != nil {
		e.Amount, e.AmountBasis = ptr(money(*m.AmountMinor, m.Currency)), m.AmountBasis
	}
	if m.account != nil {
		e.AccountID, e.AccountName = ptr(m.account.ID), ptr(m.account.Name)
	} else if m.AccountID != nil {
		e.AccountID = m.AccountID
	}
	return e
}

// Get returns the caller's forecast.
func (s *Service) Get(ctx context.Context, in CashForecastInput) (*CashForecast, error) {
	o := options{horizon: in.HorizonDays}
	switch strings.ToLower(in.IncludePending) {
	case "true":
		o.includePending = ptr(true)
	case "false":
		o.includePending = ptr(false)
	}
	return s.run(ctx, o)
}

// WhatIf returns the forecast with items switched off and hypothetical
// items added (R6). Nothing is saved.
func (s *Service) WhatIf(ctx context.Context, in CashForecastWhatIfInput) (*CashForecast, error) {
	if len(in.Off) > maxWhatIfOff {
		return nil, apperr.FieldError("body.off", "Switch off at most "+itoa(maxWhatIfOff)+" items.")
	}
	o := options{horizon: in.HorizonDays, includePending: in.IncludePending, off: make(map[string]bool, len(in.Off)), add: in.Add, whatIf: true}
	for _, k := range in.Off {
		o.off[k] = true
	}
	return s.run(ctx, o)
}

func (s *Service) run(ctx context.Context, o options) (*CashForecast, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *CashForecast
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := s.compute(ctx, tx, uid, o)
		if err != nil {
			return err
		}
		out = c.dto
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// SafeToSpendSummary returns the dashboard widget's figures.
func (s *Service) SafeToSpendSummary(ctx context.Context) (*SafeToSpendSummary, error) {
	f, err := s.run(ctx, options{})
	if err != nil {
		return nil, err
	}
	return &SafeToSpendSummary{Today: f.Today, To: f.To, HorizonDays: f.HorizonDays, HasAccounts: f.HasAccounts, SpendingSource: f.SpendingSource,
		SafeToSpend: f.SafeToSpend, LowDays: f.LowDays, FirstLowOn: f.FirstLowOn, ExcludedCount: f.ExcludedCounts.Total}, nil
}
