package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
	"montra/backend/internal/investments"
	"montra/backend/internal/moneymap"
	"montra/backend/internal/recurring"
)

// wireInvestments builds Investments & Net Worth and connects it to the
// features around it without them depending on each other (ADR-062): net
// worth reads account balances through the /analytics/accounts logic and
// Lend & Borrow positions through the analytics hook it already feeds;
// the planning calendar shows deposit maturities. Search, the data export
// and deletion read the investment tables directly.
//
// Outstanding reimbursement claims enter net worth through
// s.Investments.ClaimsReceivable (investments.ReceivablesFunc: per
// currency, minor units, inside the person's RLS transaction). It reads
// the analytics OwedByEmployers hook at call time, so it works whatever
// order the Reimbursement Claims wiring runs in, and adds nothing while
// that hook is unset.
//
// Money Map includes active holdings in its Investments section (W3 §9,
// ADR-054, ADR-062) through Investments.OpenHoldingsInTx: labels and
// figures only (the type, label, institution label, the latest value with
// its date or "at cost", a deposit's maturity date), never ref_last4 or
// any account or folio identifier, masked in every copy like any pulled
// record. Live until release; snapshots copy them.
func wireInvestments(s *Services, d Deps) {
	inv := &investments.Service{DB: d.DB, Finance: s.Finance}
	// The worker computes each person's net worth as that person: the
	// RLS-enforcing pool (the API's own pool is already the app role).
	if d.AppDB != nil {
		inv.ReadDB = d.AppDB
	} else if !d.Worker {
		inv.ReadDB = d.DB
	}
	an := s.Analytics
	inv.Accounts = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]investments.AccountTotal, error) {
		ts, err := an.BalancesInTx(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		out := make([]investments.AccountTotal, 0, len(ts))
		for _, t := range ts {
			out = append(out, investments.AccountTotal{Currency: t.Currency, AssetsMinor: t.Assets.AmountMinor, LiabilitiesMinor: t.Liabilities.AmountMinor})
		}
		return out, nil
	}
	inv.Recorded = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]investments.RecordedPosition, error) {
		if an.Recorded == nil {
			return nil, nil
		}
		ps, err := an.Recorded(ctx, tx, uid)
		if err != nil {
			return nil, err
		}
		out := make([]investments.RecordedPosition, 0, len(ps))
		for _, p := range ps {
			out = append(out, investments.RecordedPosition{Currency: p.Currency, OwedToMeMinor: p.OwedToMeMinor, IOweMinor: p.IOweMinor})
		}
		return out, nil
	}
	inv.ClaimsReceivable = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (map[string]int64, error) {
		if an.OwedByEmployers == nil {
			return nil, nil
		}
		return an.OwedByEmployers(ctx, tx, uid)
	}
	s.Investments = inv
	if s.MoneyMap != nil {
		s.MoneyMap.Sources.OpenHoldings = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]moneymap.Holding, error) {
			list, err := inv.OpenHoldingsInTx(ctx, tx, uid)
			if err != nil {
				return nil, err
			}
			out := make([]moneymap.Holding, 0, len(list))
			for _, x := range list {
				out = append(out, moneymap.Holding{ID: x.ID, Label: x.Label, Institution: x.Institution, HoldingType: x.Type,
					Value: apitypes.M(x.Value, x.Currency), AtCost: x.ValueSource == "cost", ValueAsOf: x.ValueAsOf, Stale: x.Stale,
					MaturesOn: x.MaturityDate})
			}
			return out, nil
		}
	}
	s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
		es, err := inv.CalendarInTx(ctx, tx, uid, from, to)
		if err != nil {
			return nil, err
		}
		out := make([]recurring.CalendarItem, 0, len(es))
		for _, e := range es {
			out = append(out, recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: "deposit_maturity", Title: e.Title, Amount: e.Amount,
				Status: e.Status, EntityType: "holding", EntityID: e.EntityID})
		}
		return out, nil
	})
}
