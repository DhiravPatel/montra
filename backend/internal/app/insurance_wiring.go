package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/analytics"
	"montra/backend/internal/finance"
	"montra/backend/internal/insurance"
	"montra/backend/internal/moneymap"
	"montra/backend/internal/recurring"
)

// wireInsurance builds the Insurance Tracker (§3.50, ADR-070) and connects
// it to the features around it without them depending on each other. Every
// connection is guarded, so the wiring order never matters:
//
//   - Planning calendar: premium due dates (kind premium_due) and term end
//     dates (kind policy_ends), entity insurance_policy.
//   - Money Map: policies that have not ended are included automatically
//     in its Insurance section through Insurance.OpenPoliciesInTx: the
//     label, the kind and the insurer label only, never ref_last4, the
//     nominees, the agent or notes; masked in every copy like any pulled
//     record. Live until release; snapshots copy them.
//   - Dashboard: the widget key insurance ("Premiums coming up", GET
//     /insurance/summary).
//
// Search, the data export and account deletion read the insurance tables
// directly. Tax Saver is connected in the clients only: a paid premium
// offers "Add to Tax Saver", which opens Tax Saver's own add-entry form
// with the linked transaction (never automatic, Tax Saver's rules decide).
//
// Hooks for later features (wired where those features are built):
//
//	Insurance.UpcomingPremiumsInTx(ctx, tx, uid, from, to) — premium
//	  outflows for the cash-flow forecast (insurance_forecast_wiring.go).
//	Insurance.CoverOnRecordInTx(ctx, tx, uid) — active health and life
//	  cover for the Money Health Check.
func wireInsurance(s *Services, d Deps) {
	ins := &insurance.Service{DB: d.DB, Finance: s.Finance}
	s.Insurance = ins
	analytics.RegisterWidget("insurance")
	if s.MoneyMap != nil {
		s.MoneyMap.Sources.OpenPolicies = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]moneymap.Policy, error) {
			list, err := ins.OpenPoliciesInTx(ctx, tx, uid)
			if err != nil {
				return nil, err
			}
			out := make([]moneymap.Policy, 0, len(list))
			for _, x := range list {
				out = append(out, moneymap.Policy{ID: x.ID, Label: x.Label, Insurer: x.Insurer, PolicyKind: x.Kind, Status: x.Status})
			}
			return out, nil
		}
	}
	if s.Recurring != nil {
		s.Recurring.CalendarSources = append(s.Recurring.CalendarSources, func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]recurring.CalendarItem, error) {
			es, err := ins.CalendarInTx(ctx, tx, uid, from, to)
			if err != nil {
				return nil, err
			}
			out := make([]recurring.CalendarItem, 0, len(es))
			for _, e := range es {
				out = append(out, recurring.CalendarItem{Date: finance.LocalDateString(e.Date), Kind: e.Kind, Title: e.Title, Amount: e.Amount,
					Status: e.Status, EntityType: "insurance_policy", EntityID: e.EntityID})
			}
			return out, nil
		})
	}
}
