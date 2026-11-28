package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/analytics"
	"montra/backend/internal/domain/cashflow"
	"montra/backend/internal/finance"
	"montra/backend/internal/forecast"
	"montra/backend/internal/recurring"
	"montra/backend/internal/subscriptions"
)

// wireForecast builds the Cash-flow Forecast & Safe to Spend (§3.49,
// ADR-069) and connects it to the features it reads, without it depending
// on any of them: each one's scheduled items arrive through a
// forecast.Source that adapts that feature's own reader, inside the
// caller's RLS transaction.
//
//   - bills and recurring rules: recurring.ForecastInTx (a bill and its
//     schedule are one item, with the bill's ID; overdue occurrences count
//     today; a rule that ends inside the horizon stops on its end date);
//   - subscription renewals: subscriptions.ForecastInTx;
//   - loan EMIs: loans.CalendarInTx for open loans only (a closed loan has
//     no EMI). A loan that sits on a credit card account is billed on that
//     card: its EMIs are listed as billed_to_card and counted once, in the
//     card's due;
//   - credit card dues: cards.CalendarInTx (what is left of the recorded
//     statement; a cycle with no statement recorded is "amount unknown").
//     A due is a transfer from the paying account to the card's line;
//   - SIP and RD installments and deposit maturities:
//     investments.ForecastInTx.
//
// Loans and cards do not record which account pays them, so their items
// name none and the person's default account for that currency is used
// (forecast settings, else the profile's default account).
//
// Extension point: features wired later (the Insurance Tracker's premiums)
// append a forecast.Source to s.Forecast.ExtraSources. It is nil-guarded
// and append-only, so wiring order does not matter.
//
// Outgoing hooks: the planning calendar shows the first day of each low
// stretch (kind low_balance, entity account). The Weekly Review and the
// Money Health Check read s.Forecast.LowDaysInTx / SummaryInTx.
func wireForecast(s *Services, d Deps) {
	fc := &forecast.Service{DB: d.DB}
	// The worker computes each person's forecast as that person: the
	// RLS-enforcing pool (the API's own pool is already the app role).
	if d.AppDB != nil {
		fc.ReadDB = d.AppDB
	} else if !d.Worker {
		fc.ReadDB = d.DB
	}
	fc.Sources = []forecast.Source{forecastRecurring(s), forecastSubscriptions, forecastLoans(s), forecastCards(s), forecastInvestments(s)}
	s.Forecast = fc
	analytics.RegisterWidget("safe_to_spend")
	s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
		es, err := fc.CalendarInTx(ctx, tx, uid, from, to)
		if err != nil {
			return nil, err
		}
		out := make([]recurring.CalendarItem, 0, len(es))
		for _, e := range es {
			out = append(out, recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: "low_balance", Title: e.AccountName,
				Status: "expected", EntityType: "account", EntityID: e.AccountID})
		}
		return out, nil
	})
}

func forecastDate(t time.Time) string { return finance.LocalDateString(t) }

// forecastRecurring adapts bills and recurring rules.
func forecastRecurring(s *Services) forecast.Source {
	return func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r forecast.Range) ([]forecast.SourceItem, error) {
		if s.Recurring == nil {
			return nil, nil
		}
		es, err := s.Recurring.ForecastInTx(ctx, tx, uid, r.Today, r.To)
		if err != nil {
			return nil, err
		}
		out := make([]forecast.SourceItem, 0, len(es))
		for _, e := range es {
			it := forecast.SourceItem{Kind: forecast.KindRecurring, ID: e.RuleID, Occurrence: forecastDate(e.ScheduledOn), Date: e.Date, Label: e.Name,
				Direction: cashflow.Out, AmountMinor: e.AmountMinor, Currency: e.Currency, AccountID: e.AccountID,
				Link: "/planning/recurring/" + e.RuleID.String()}
			if e.BillID != nil {
				it.Kind, it.ID, it.Link = forecast.KindBill, *e.BillID, "/planning/bills/"+e.BillID.String()
			}
			switch e.Kind {
			case "income":
				it.Direction = cashflow.In
			case "transfer":
				it.Direction, it.ToAccountID = cashflow.Transfer, e.ToAccountID
			}
			switch e.AmountSource {
			case recurring.ForecastAmountLastPaid:
				it.AmountBasis = forecast.BasisEstimateLast
			case recurring.ForecastAmountExpected:
				it.AmountBasis = forecast.BasisEstimateExpected
			default:
				it.AmountBasis = forecast.BasisFixed
			}
			out = append(out, it)
		}
		return out, nil
	}
}

// forecastSubscriptions adapts subscription renewals.
func forecastSubscriptions(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r forecast.Range) ([]forecast.SourceItem, error) {
	rs, err := subscriptions.ForecastInTx(ctx, tx, uid, r.Today, r.To)
	if err != nil {
		return nil, err
	}
	out := make([]forecast.SourceItem, 0, len(rs))
	for _, x := range rs {
		amount := x.AmountMinor
		out = append(out, forecast.SourceItem{Kind: forecast.KindSubscription, ID: x.SubscriptionID, Occurrence: forecastDate(x.Date), Date: x.Date,
			Label: x.Name, Direction: cashflow.Out, AmountMinor: &amount, AmountBasis: forecast.BasisFixed, Currency: x.Currency,
			AccountID: x.AccountID, Link: "/subscriptions/" + x.SubscriptionID.String()})
	}
	return out, nil
}

// forecastLoans adapts loan EMIs: what is still due of each installment of
// an open loan, from a year back (overdue ones count today) to the horizon.
func forecastLoans(s *Services) forecast.Source {
	return func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r forecast.Range) ([]forecast.SourceItem, error) {
		if s.Loans == nil {
			return nil, nil
		}
		open, err := s.Loans.OpenLoansInTx(ctx, tx, uid)
		if err != nil || len(open) == 0 {
			return nil, err
		}
		account := make(map[uuid.UUID]uuid.UUID, len(open))
		for _, l := range open {
			account[l.ID] = l.AccountID
		}
		cards, err := forecast.CardAccountsInTx(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		es, err := s.Loans.CalendarInTx(ctx, tx, uid, r.Today.AddDate(-1, 0, 0), r.To)
		if err != nil {
			return nil, err
		}
		out := make([]forecast.SourceItem, 0, len(es))
		for _, e := range es {
			acct, isOpen := account[e.LoanID]
			if !isOpen || e.Amount.AmountMinor <= 0 {
				continue // a closed loan has no EMI to pay
			}
			switch e.Status {
			case "overdue":
			case "scheduled":
				if e.Date.Before(r.Today) {
					continue
				}
			default: // paid, or skipped in a moratorium
				continue
			}
			amount := e.Amount.AmountMinor
			it := forecast.SourceItem{Kind: forecast.KindLoanEMI, ID: e.LoanID, Occurrence: forecastDate(e.Date), Date: e.Date, Label: e.Title,
				Direction: cashflow.Out, AmountMinor: &amount, AmountBasis: forecast.BasisFixed, Currency: e.Currency,
				Link: "/loans/" + e.LoanID.String()}
			if cards[acct] {
				it.NotCounted = forecast.ReasonBilledToCard
			}
			out = append(out, it)
		}
		return out, nil
	}
}

// forecastCards adapts credit card dues: a transfer from the paying account
// to the card's line.
func forecastCards(s *Services) forecast.Source {
	return func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r forecast.Range) ([]forecast.SourceItem, error) {
		if s.Cards == nil {
			return nil, nil
		}
		es, err := s.Cards.CalendarInTx(ctx, tx, uid, r.Today.AddDate(0, 0, -93), r.To)
		if err != nil {
			return nil, err
		}
		out := make([]forecast.SourceItem, 0, len(es))
		for _, e := range es {
			if e.Kind != "card_due" {
				continue
			}
			card := e.CardID
			it := forecast.SourceItem{Kind: forecast.KindCardDue, ID: e.CardID, Occurrence: forecastDate(e.Date), Date: e.Date, Label: e.Title,
				Direction: cashflow.Transfer, AmountBasis: forecast.BasisFixed, ToAccountID: &card, Link: "/cards/" + e.CardID.String()}
			switch e.Status {
			case "overdue":
			case "scheduled", "expected":
				if e.Date.Before(r.Today) {
					continue
				}
			default: // paid
				continue
			}
			// expected: no statement recorded for that cycle, so the amount is unknown.
			if e.Status != "expected" && e.Amount != nil {
				if e.Amount.AmountMinor <= 0 {
					continue
				}
				amount := e.Amount.AmountMinor
				it.AmountMinor, it.Currency = &amount, e.Amount.Currency
			}
			out = append(out, it)
		}
		return out, nil
	}
}

// forecastInvestments adapts SIP and RD installments and deposit maturities.
func forecastInvestments(s *Services) forecast.Source {
	return func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r forecast.Range) ([]forecast.SourceItem, error) {
		if s.Investments == nil {
			return nil, nil
		}
		es, err := s.Investments.ForecastInTx(ctx, tx, uid, r.Today, r.To)
		if err != nil {
			return nil, err
		}
		out := make([]forecast.SourceItem, 0, len(es))
		for _, e := range es {
			it := forecast.SourceItem{Kind: forecast.KindSIP, ID: e.HoldingID, Occurrence: forecastDate(e.Date), Date: e.Date, Label: e.Label,
				Direction: cashflow.Out, AmountMinor: e.AmountMinor, AmountBasis: forecast.BasisFixed, Currency: e.Currency, AccountID: e.AccountID,
				Link: "/investments/holdings/" + e.HoldingID.String()}
			if e.Kind == "deposit_maturity" {
				it.Kind, it.Direction = forecast.KindDepositMaturity, cashflow.In
			}
			out = append(out, it)
		}
		return out, nil
	}
}
