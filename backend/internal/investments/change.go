package investments

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/finance"
)

// NetWorthAt is net worth per currency on one date, as GET
// /net-worth/breakdown shows it (Total of each currency).
type NetWorthAt struct {
	Date   time.Time
	Live   bool
	Totals map[string]int64 // minor units per currency
}

// NetWorthChangeInTx returns the net worth at the start and at the end of
// a date range (Year in Review, ADR-065), from the same figures as GET
// /net-worth/breakdown: the start is the earliest daily snapshot taken in
// the range; the end is today computed live when the range reaches today,
// otherwise the latest snapshot in the range. Either is nil when there is
// no such point (no snapshot was taken, or the only point is the start).
func (s *Service) NetWorthChangeInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) (start, end *NetWorthAt, err error) {
	u, err := finance.LoadUser(ctx, tx, uid)
	if err != nil {
		return nil, nil, err
	}
	today := s.today(u.Loc)
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	to = time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	if from.After(today) {
		return nil, nil, nil
	}
	var first, last *time.Time
	if err := tx.QueryRow(ctx, `select min(snapshot_date), max(snapshot_date) from net_worth_snapshots
		where user_id = $1 and snapshot_date >= $2 and snapshot_date <= $3 and snapshot_date < $4`, uid, from, to, today).Scan(&first, &last); err != nil {
		return nil, nil, err
	}
	if first == nil {
		return nil, nil, nil
	}
	at := func(date time.Time, live bool) (*NetWorthAt, error) {
		var day *netWorthDay
		var err error
		if live {
			day, err = s.computeInTx(ctx, tx, uid, date)
		} else {
			day, err = loadSnapshot(ctx, tx, uid, date)
		}
		if err != nil {
			return nil, err
		}
		p, err := day.point(date, live)
		if err != nil {
			return nil, err
		}
		out := &NetWorthAt{Date: date, Live: live, Totals: map[string]int64{}}
		for _, c := range p.Currencies {
			out.Totals[c.Currency] = c.Total.AmountMinor
		}
		return out, nil
	}
	if start, err = at(*first, false); err != nil {
		return nil, nil, err
	}
	switch {
	case !to.Before(today):
		end, err = at(today, true)
	case last != nil && last.After(*first):
		end, err = at(*last, false)
	}
	if err != nil {
		return nil, nil, err
	}
	return start, end, nil
}
