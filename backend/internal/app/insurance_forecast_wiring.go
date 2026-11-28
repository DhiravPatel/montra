package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/cashflow"
	"montra/backend/internal/forecast"
)

// wireInsuranceForecast feeds unpaid insurance premiums into the cash-flow
// forecast (W4 §1 sources, FCST-016) through Forecast.ExtraSources, so
// neither package imports the other. It runs after both features are
// built and does nothing when either is missing.
//
// A premium counts on its due date from the account its latest premium
// was paid from; a policy never paid yet names no account, so the
// forecast's default account for that currency is used (or the item is
// excluded with reason no_account). A premium already past due counts
// today only while it is in grace: past the grace days the policy is
// lapsed as recorded and nothing is expected on it.
func wireInsuranceForecast(s *Services) {
	if s.Forecast == nil || s.Insurance == nil {
		return
	}
	ins := s.Insurance
	s.Forecast.ExtraSources = append(s.Forecast.ExtraSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r forecast.Range) ([]forecast.SourceItem, error) {
		// Look back a year so premiums still in grace are found; the hook
		// leaves out lapsed and ended policies.
		ps, err := ins.UpcomingPremiumsInTx(ctx, tx, uid, r.Today.AddDate(-1, 0, 0), r.To)
		if err != nil {
			return nil, err
		}
		out := make([]forecast.SourceItem, 0, len(ps))
		for _, p := range ps {
			if p.Date.Before(r.Today) && !p.InGrace {
				continue
			}
			amount := p.AmountMinor
			out = append(out, forecast.SourceItem{Kind: forecast.KindInsurancePremium, ID: p.PolicyID, Occurrence: forecastDate(p.Date),
				Date: p.Date, Label: p.Label, Direction: cashflow.Out, AmountMinor: &amount, AmountBasis: forecast.BasisFixed,
				Currency: p.Currency, AccountID: p.AccountID, Link: "/insurance/policies/" + p.PolicyID.String()})
		}
		return out, nil
	})
}
