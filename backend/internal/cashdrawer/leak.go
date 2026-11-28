package cashdrawer

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// CashLeakMonthDTO is one month of one cash account.
type CashLeakMonthDTO struct {
	Month        string         `json:"month" doc:"YYYY-MM (calendar month of the transaction dates)"`
	Unexplained  apitypes.Money `json:"unexplained" doc:"Net unexplained cash: count adjustments recorded as unexplained (missing cash positive, extra cash negative)"`
	CashSpending apitypes.Money `json:"cash_spending" doc:"Net spending recorded on the account (refunds reduce it); unexplained cash is not part of it"`
	ShareBP      *int64         `json:"unexplained_share_bp,omitempty" doc:"Unexplained ÷ (cash spending + unexplained), in basis points; only when cash went missing"`
}

// CashLeakAccountDTO is the cash leak of one cash account.
type CashLeakAccountDTO struct {
	AccountID    uuid.UUID          `json:"account_id"`
	AccountName  string             `json:"account_name"`
	Currency     string             `json:"currency"`
	Months       []CashLeakMonthDTO `json:"months" doc:"Oldest first, every month of the window"`
	Unexplained  apitypes.Money     `json:"unexplained" doc:"Window total"`
	CashSpending apitypes.Money     `json:"cash_spending" doc:"Window total"`
	ShareBP      *int64             `json:"unexplained_share_bp,omitempty"`
}

// CashLeakReport is the cash leak trend: unexplained cash per month per cash
// account. Accounts keep their own currency; nothing is added across
// currencies.
type CashLeakReport struct {
	From     string               `json:"from" doc:"First day of the first month"`
	To       string               `json:"to" doc:"Today"`
	Accounts []CashLeakAccountDTO `json:"accounts"`
}

func shareBP(unexplained, spending int64) *int64 {
	if unexplained <= 0 {
		return nil
	}
	whole, err := money.Add(spending, unexplained)
	if err != nil || whole <= 0 {
		return nil
	}
	bp := money.PercentBasisPoints(unexplained, whole)
	return &bp
}

// Leak returns the last months of cash leak (1–24, default 6) for every
// active cash account (and inactive ones with figures in the window), or
// one account.
func (s *Service) Leak(ctx context.Context, months int, accountID *uuid.UUID) (*CashLeakReport, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if months <= 0 || months > 24 {
		months = 6
	}
	var out CashLeakReport
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		if accountID != nil {
			if _, err := loadCashAccount(ctx, tx, uid, *accountID, false); err != nil {
				return err
			}
		}
		today, loc, err := localToday(ctx, tx, uid, s.now())
		if err != nil {
			return err
		}
		t, _ := time.ParseInLocation("2006-01-02", today, loc)
		from := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -(months - 1), 0).Format("2006-01-02")
		out = CashLeakReport{From: from, To: today, Accounts: []CashLeakAccountDTO{}}
		rows, err := tx.Query(ctx, `with months as (
				select generate_series(date_trunc('month', $2::date), date_trunc('month', $3::date), interval '1 month')::date as m),
			accts as (select id, name, currency, status from financial_accounts where user_id = $1 and account_type = 'cash'
				and ($4::uuid is null or id = $4)),
			v as (select t.account_id, date_trunc('month', t.local_date)::date as m,
				coalesce(sum(case when t.type = 'adjustment' and x.role = 'unexplained'
					then (case when t.direction = 'outflow' then t.amount_minor else -t.amount_minor end) else 0 end), 0)::bigint as unexplained,
				coalesce(sum(`+finance.SQLNetSpending("t")+`), 0)::bigint as spending
				from transactions t left join cash_count_transactions x on x.transaction_id = t.id
				where t.user_id = $1 and t.deleted_at is null and t.status = 'posted' and t.local_date between $2::date and $3::date
				  and t.account_id in (select id from accts)
				group by 1, 2)
			select a.id, a.name, a.currency, a.status, to_char(months.m, 'YYYY-MM'), coalesce(v.unexplained, 0), coalesce(v.spending, 0)
			from accts a cross join months left join v on v.account_id = a.id and v.m = months.m
			order by a.name, a.id, months.m`, uid, from, today, accountID)
		if err != nil {
			return err
		}
		defer rows.Close()
		var cur *CashLeakAccountDTO
		var status string
		var tu, ts int64
		flush := func() {
			if cur == nil {
				return
			}
			if status == "active" || tu != 0 || ts != 0 || accountID != nil {
				cur.Unexplained, cur.CashSpending, cur.ShareBP = m(tu, cur.Currency), m(ts, cur.Currency), shareBP(tu, ts)
				out.Accounts = append(out.Accounts, *cur)
			}
		}
		for rows.Next() {
			var id uuid.UUID
			var name, currency, st, month string
			var u, sp int64
			if err := rows.Scan(&id, &name, &currency, &st, &month, &u, &sp); err != nil {
				return err
			}
			if cur == nil || cur.AccountID != id {
				flush()
				cur = &CashLeakAccountDTO{AccountID: id, AccountName: name, Currency: currency, Months: []CashLeakMonthDTO{}}
				status, tu, ts = st, 0, 0
			}
			cur.Months = append(cur.Months, CashLeakMonthDTO{Month: month, Unexplained: m(u, currency), CashSpending: m(sp, currency), ShareBP: shareBP(u, sp)})
			tu += u
			ts += sp
		}
		if err := rows.Err(); err != nil {
			return err
		}
		flush()
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &out, nil
}
