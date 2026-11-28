package investments

import (
	"context"
	"math/big"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/invcalc"
	moneyfmt "montra/backend/internal/domain/money"
	"montra/backend/internal/fx"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
)

// PortfolioTypeShare is one holding type's slice of a currency's value.
type PortfolioTypeShare struct {
	HoldingType  string         `json:"holding_type" enum:"fd,rd,ppf,epf,nps,mutual_fund,stock,gold,real_estate,other"`
	Value        apitypes.Money `json:"value"`
	Count        int            `json:"count"`
	BasisPoints  int64          `json:"share_basis_points" doc:"The shares of one currency add up to exactly 10000 (largest remainder)"`
	SharePercent string         `json:"share_percent" doc:"e.g. \"62.50\""`
}

// PortfolioCurrency is the portfolio in one currency (never added to
// another currency silently).
type PortfolioCurrency struct {
	Currency     string               `json:"currency"`
	Value        apitypes.Money       `json:"value" doc:"Active holdings' values today (recorded, or at cost when none is recorded)"`
	NetInvested  apitypes.Money       `json:"net_invested"`
	Gain         apitypes.Money       `json:"gain" doc:"value − net invested"`
	XIRR         InvestmentXIRR       `json:"xirr" doc:"From the active holdings that have a recorded value"`
	HoldingCount int                  `json:"holding_count"`
	ByType       []PortfolioTypeShare `json:"by_type" doc:"Allocation by type"`
}

// PortfolioCurrencyShare is one currency's total (allocation by currency).
type PortfolioCurrencyShare struct {
	Currency     string         `json:"currency"`
	Value        apitypes.Money `json:"value"`
	HoldingCount int            `json:"holding_count"`
}

// PortfolioStale is a value older than 90 days.
type PortfolioStale struct {
	HoldingID   uuid.UUID      `json:"holding_id"`
	Label       string         `json:"label"`
	HoldingType string         `json:"holding_type" enum:"fd,rd,ppf,epf,nps,mutual_fund,stock,gold,real_estate,other"`
	AsOf        string         `json:"as_of"`
	DaysOld     int            `json:"days_old"`
	Value       apitypes.Money `json:"value"`
}

// PortfolioMaturity is an upcoming (or due) maturity.
type PortfolioMaturity struct {
	HoldingID   uuid.UUID       `json:"holding_id"`
	Label       string          `json:"label"`
	HoldingType string          `json:"holding_type" enum:"fd,rd,ppf,epf,nps,mutual_fund,stock,gold,real_estate,other"`
	Date        string          `json:"date"`
	DaysLeft    int             `json:"days_left"`
	Value       *apitypes.Money `json:"value,omitempty"`
	Basis       string          `json:"basis" enum:"terms,bank,none"`
}

// ConvertedShare is one currency's converted value and share.
type ConvertedShare struct {
	Currency     string         `json:"currency"`
	Value        apitypes.Money `json:"value" doc:"In the display currency"`
	BasisPoints  int64          `json:"share_basis_points"`
	SharePercent string         `json:"share_percent"`
}

// ConvertedTotal is a total in one display currency, with the rates used
// disclosed. Currencies without a rate are listed and left out.
type ConvertedTotal struct {
	Currency         string            `json:"currency"`
	Total            apitypes.Money    `json:"total"`
	Rates            []fx.Rate         `json:"rates" doc:"Rates used (source and time disclosed)"`
	Unconverted      []string          `json:"unconverted" doc:"Currencies left out because no rate was available"`
	RatePolicyCode   string            `json:"rate_policy_code" enum:"latest_on_or_before" doc:"The latest rate on or before the end of params.date; your manual rates first, then provider rates, then the inverse pair"`
	RatePolicyParams map[string]string `json:"rate_policy_params"`
	ByCurrency       []ConvertedShare  `json:"by_currency,omitempty" doc:"Portfolio: allocation by currency in the display currency"`
}

// Portfolio is the overview.
type Portfolio struct {
	AsOf       string                   `json:"as_of" doc:"Today in your time zone"`
	Currencies []PortfolioCurrency      `json:"currencies"`
	ByCurrency []PortfolioCurrencyShare `json:"by_currency" doc:"Allocation by currency (each in its own currency; see converted for shares)"`
	Converted  *ConvertedTotal          `json:"converted,omitempty" doc:"Only with display_currency"`
	Stale      []PortfolioStale         `json:"stale" doc:"Values older than 90 days, oldest first"`
	Maturities []PortfolioMaturity      `json:"maturities" doc:"Due, or within the next 90 days, soonest first"`
	Holdings   []HoldingDTO             `json:"holdings" doc:"Active holdings"`
	Ended      int                      `json:"ended_count"`
	Archived   int                      `json:"archived_count"`
	Limit      int                      `json:"limit" doc:"Fair use: holdings that are not archived"`
	Used       int                      `json:"used"`
	NotAdvice  string                   `json:"not_advice"`
}

// PortfolioInput asks for the overview.
type PortfolioInput struct {
	DisplayCurrency string `query:"display_currency" doc:"Optional: also show a converted total with the rates used"`
}

func pct(bp int64) string { return big.NewRat(bp, 100).FloatString(2) }

// Portfolio returns the overview.
func (s *Service) Portfolio(ctx context.Context, in PortfolioInput) (*Portfolio, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if in.DisplayCurrency != "" && !currency.Valid(in.DisplayCurrency) {
		return nil, apperr.FieldError("query.display_currency", "Unsupported currency.")
	}
	out := &Portfolio{Currencies: []PortfolioCurrency{}, ByCurrency: []PortfolioCurrencyShare{}, Stale: []PortfolioStale{},
		Maturities: []PortfolioMaturity{}, Holdings: []HoldingDTO{}, Limit: caps.Holdings, NotAdvice: notAdvice}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		hs, today, b, err := s.loadAll(ctx, tx, uid, "", "")
		if err != nil {
			return err
		}
		out.AsOf = dateStr(today)
		if err := tx.QueryRow(ctx, `select count(*) filter (where archived_at is null and status <> 'active'), count(*) filter (where archived_at is not null),
			count(*) filter (where archived_at is null) from investment_holdings where user_id = $1`, uid).Scan(&out.Ended, &out.Archived, &out.Used); err != nil {
			return err
		}
		type acc struct {
			value, net int64
			count      int
			byType     map[string]int64
			typeCount  map[string]int
			flows      []InvestmentXIRRFlow
			without    int
		}
		per := map[string]*acc{}
		for _, h := range hs {
			d := b.toDTO(h, today)
			out.Holdings = append(out.Holdings, d)
			a := per[h.Currency]
			if a == nil {
				a = &acc{byType: map[string]int64{}, typeCount: map[string]int{}}
				per[h.Currency] = a
			}
			a.value += d.Value.Amount.AmountMinor
			a.net += d.NetInvested.AmountMinor
			a.count++
			a.byType[h.Type] += d.Value.Amount.AmountMinor
			a.typeCount[h.Type]++
			if fl, _, ok := b.xirrFlows(h, today); ok {
				a.flows = append(a.flows, fl...)
			} else {
				a.without++
			}
			if d.Value.Stale {
				out.Stale = append(out.Stale, PortfolioStale{HoldingID: h.ID, Label: h.Label, HoldingType: h.Type, AsOf: *d.Value.AsOf,
					DaysOld: *d.Value.DaysOld, Value: d.Value.Amount})
			}
			if m := d.Maturity; m != nil && m.DaysLeft <= 90 {
				out.Maturities = append(out.Maturities, PortfolioMaturity{HoldingID: h.ID, Label: h.Label, HoldingType: h.Type, Date: m.Date,
					DaysLeft: m.DaysLeft, Value: m.Value, Basis: m.Basis})
			}
		}
		curs := make([]string, 0, len(per))
		for c := range per {
			curs = append(curs, c)
		}
		sort.Strings(curs)
		for _, c := range curs {
			a := per[c]
			pc := PortfolioCurrency{Currency: c, Value: money(a.value, c), NetInvested: money(a.net, c), Gain: money(a.value-a.net, c),
				HoldingCount: a.count, ByType: []PortfolioTypeShare{}}
			pc.XIRR = solve(a.flows)
			pc.XIRR.WithoutValue = a.without
			if len(a.flows) == 0 {
				why := "no_value"
				pc.XIRR.Reason = &why
			}
			for _, sh := range invcalc.Allocate(a.byType) {
				pc.ByType = append(pc.ByType, PortfolioTypeShare{HoldingType: sh.Key, Value: money(sh.Value, c), Count: a.typeCount[sh.Key],
					BasisPoints: sh.BP, SharePercent: pct(sh.BP)})
			}
			out.Currencies = append(out.Currencies, pc)
			out.ByCurrency = append(out.ByCurrency, PortfolioCurrencyShare{Currency: c, Value: money(a.value, c), HoldingCount: a.count})
		}
		sort.SliceStable(out.Stale, func(i, j int) bool { return out.Stale[i].AsOf < out.Stale[j].AsOf })
		sort.SliceStable(out.Maturities, func(i, j int) bool { return out.Maturities[i].Date < out.Maturities[j].Date })
		if in.DisplayCurrency != "" {
			totals := map[string]int64{}
			for _, c := range curs {
				totals[c] = per[c].value
			}
			conv, err := convert(ctx, tx, uid, totals, in.DisplayCurrency, today)
			if err != nil {
				return err
			}
			out.Converted = conv
		}
		return nil
	})
	return out, database.MapError(err)
}

// convert expresses per-currency totals in display at the end of date,
// rounding each conversion half away from zero; the shares of the
// converted values add up to exactly 10000.
func convert(ctx context.Context, tx pgx.Tx, uid uuid.UUID, totals map[string]int64, display string, date time.Time) (*ConvertedTotal, error) {
	out := &ConvertedTotal{Currency: display, Rates: []fx.Rate{}, Unconverted: []string{}, RatePolicyCode: "latest_on_or_before",
		RatePolicyParams: map[string]string{"date": dateStr(date)}, ByCurrency: []ConvertedShare{}}
	curs := make([]string, 0, len(totals))
	for c := range totals {
		curs = append(curs, c)
	}
	sort.Strings(curs)
	var sum int64
	conv := map[string]int64{}
	for _, c := range curs {
		v := totals[c]
		if c != display {
			r, ok, err := fx.Lookup(ctx, tx, uid, c, display, fx.EndOfDay(date))
			if err != nil {
				return nil, err
			}
			if !ok {
				out.Unconverted = append(out.Unconverted, c)
				continue
			}
			out.Rates = append(out.Rates, *r)
			cv, err := moneyfmt.Convert(v, c, display, r.Value())
			if err != nil {
				return nil, err
			}
			v = cv.ToMinor
		}
		conv[c] = v
		sum += v
	}
	out.Total = money(sum, display)
	for _, sh := range invcalc.Allocate(conv) {
		out.ByCurrency = append(out.ByCurrency, ConvertedShare{Currency: sh.Key, Value: money(sh.Value, display), BasisPoints: sh.BP, SharePercent: pct(sh.BP)})
	}
	return out, nil
}
