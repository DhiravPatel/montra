package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/taxcalc"
	"montra/backend/internal/taxsaver"
)

// wireTaxSaver builds the Tax Saver Tracker (India) (§3.47, ADR-064) and
// connects it to the features it pulls from without either depending on
// the other:
//   - Loans feeds home-loan principal and interest and education-loan
//     interest through loans.Service.FinancialYearInTx (the paid figures per
//     April–March year, the same numbers GET /loans/{id}/financial-years
//     shows).
//   - Investments & Net Worth feeds PPF, NPS and ELSS contributions through
//     investments.Service.ContributionsInTx (live invest and SIP flows dated
//     1 April–31 March, per holding). Investments has no ELSS marker on a
//     mutual fund, so every mutual fund with contributions is offered as a
//     possible ELSS source that counts only once the person confirms it
//     (hint confirm_only_if_elss); Montra never guesses.
//
// Search, the dashboard widget registry, the data export and deletion read
// the Tax Saver tables directly. Run it after Loans and Investments exist.
func wireTaxSaver(s *Services, d Deps) {
	ts := &taxsaver.Service{DB: d.DB, Files: s.Files, Store: s.Store, Cfg: d.Cfg}
	ln := s.Loans
	ts.Loans = func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, fyStart int) ([]taxsaver.LoanFigure, error) {
		ys, err := ln.FinancialYearInTx(ctx, tx, uid, fyStart)
		if err != nil {
			return nil, err
		}
		out := make([]taxsaver.LoanFigure, 0, len(ys))
		for _, y := range ys {
			out = append(out, taxsaver.LoanFigure{LoanID: y.LoanID, LoanType: y.LoanType, Label: y.LenderLabel, Currency: y.Currency,
				InterestPaid: y.InterestPaid.AmountMinor, PrincipalPaid: y.PrincipalPaid.AmountMinor})
		}
		return out, nil
	}
	inv := s.Investments
	ts.Contributions = taxsaver.ContributionFunc(func(ctx context.Context, tx pgx.Tx, uid uuid.UUID, fyStart int) ([]taxsaver.Contribution, error) {
		from, to := taxcalc.Bounds(fyStart)
		cs, err := inv.ContributionsInTx(ctx, tx, uid, from, to)
		if err != nil {
			return nil, err
		}
		out := make([]taxsaver.Contribution, 0, len(cs))
		for _, c := range cs {
			x := taxsaver.Contribution{SourceID: c.HoldingID, Label: c.Label, Currency: c.Currency, AmountMinor: c.AmountMinor}
			switch c.HoldingType {
			case "ppf":
				x.Kind = taxcalc.ContributionPPF
			case "nps":
				x.Kind = taxcalc.ContributionNPS
			case "mutual_fund":
				x.Kind, x.OnlyIfELSS = taxcalc.ContributionELSS, true
			default:
				continue
			}
			out = append(out, x)
		}
		return out, nil
	})
	s.TaxSaver = ts
}
