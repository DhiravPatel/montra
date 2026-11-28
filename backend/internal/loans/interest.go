package loans

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/finance"
)

// LoanInterest is one loan's interest paid on installments due in a date
// range (Year in Review, ADR-065).
type LoanInterest struct {
	LoanID       uuid.UUID
	LoanType     string
	Currency     string
	InterestPaid int64 // minor units
}

// InterestPaidInTx returns, for every loan of uid (archived ones included:
// their history counts), the interest paid on installments due from from
// to to (inclusive calendar dates), with the rule of
// LoanFinancialYear.InterestPaid: the part of each installment's interest
// covered by linked payments (interest first) or paid before tracking. For
// a financial year's bounds it equals FinancialYearInTx's interest_paid.
// Loans with nothing paid in the range are left out.
func (s *Service) InterestPaidInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]LoanInterest, error) {
	rows, err := tx.Query(ctx, `select `+loanCols+loanFrom+` where l.user_id = $1 order by l.created_at`, uid)
	if err != nil {
		return nil, err
	}
	var ls []*loanRow
	for rows.Next() {
		l, err := scanLoan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		ls = append(ls, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []LoanInterest{}
	if len(ls) == 0 {
		return out, nil
	}
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	to = time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	for _, l := range ls {
		v, err := newView(ctx, tx, l, s.today(u.Loc))
		if err != nil {
			return nil, err
		}
		var paid int64
		for _, r := range v.rows {
			due := time.Date(r.Due.Year(), r.Due.Month(), r.Due.Day(), 0, 0, 0, 0, time.UTC)
			if due.Before(from) || due.After(to) || r.Kind == loancalc.RowForeclosure || r.Kind == loancalc.RowMoratoriumCapitalize || !payable(r) {
				continue
			}
			amt := v.paid(r.N)
			if v.status(r) == InstPaid {
				amt = r.Installment
			}
			i, _ := loancalc.Allocate(amt, r.Interest, r.Principal)
			paid += i
		}
		if paid > 0 {
			out = append(out, LoanInterest{LoanID: l.ID, LoanType: l.LoanType, Currency: l.Currency, InterestPaid: paid})
		}
	}
	return out, nil
}
