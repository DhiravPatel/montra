package recurring

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Amount sources of a ForecastEntry.
const (
	ForecastAmountFixed    = "fixed"     // the rule's or occurrence's own amount
	ForecastAmountLastPaid = "last_paid" // a variable amount: the last one paid ("estimate, last amount")
	ForecastAmountExpected = "expected"  // a variable amount never paid yet: the expected amount entered
	ForecastAmountUnknown  = "unknown"   // a variable amount with no history and no expected amount
)

// maxForecastEntries bounds one person's entries (rules are capped at 500
// and a daily rule adds at most 94 in the longest range).
const maxForecastEntries = 5000

// ForecastEntry is one occurrence of a personal recurring rule or bill
// that is still to be paid or received, as the Cash-flow Forecast reads it
// (docs/FEATURES.md §3.49). A bill and its schedule are one thing: an
// occurrence of a bill's rule is one entry with BillID set, never two.
type ForecastEntry struct {
	RuleID uuid.UUID
	BillID *uuid.UUID
	Kind   string // expense | income | transfer | bill
	Name   string
	// ScheduledOn is the occurrence's own date (its identity); Date is when
	// it is due now (the postponed date when it was moved).
	ScheduledOn time.Time
	Date        time.Time
	Overdue     bool
	// AmountMinor is nil when AmountSource is unknown.
	AmountMinor  *int64
	AmountSource string
	Currency     string // empty when the rule names none
	AccountID    *uuid.UUID
	ToAccountID  *uuid.UUID // transfer rules
}

// ForecastInTx lists uid's own unpaid occurrences due up to to (local
// dates at UTC midnight): materialized ones that are scheduled or overdue
// (every overdue one, however old) and, beyond each active rule's generated
// horizon, the dates its schedule gives, which stop at its end date or
// occurrence limit. Paused rules, archived or paused bills, shared group
// expenses and occurrences already posted, paid or skipped are left out.
// A variable amount uses the last amount paid, else the expected amount,
// else it is unknown.
func (s *Service) ForecastInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, today, to time.Time) ([]ForecastEntry, error) {
	today, to = dateOnly(today), dateOnly(to)
	// The last amount paid per rule (the linked transaction's amount when
	// there is one).
	lrows, err := tx.Query(ctx, `select distinct on (o.rule_id) o.rule_id, coalesce(t.amount_minor, o.amount_minor)
		from recurring_occurrences o left join transactions t on t.id = o.transaction_id and t.deleted_at is null
		where o.user_id = $1 and o.group_id is null and o.status in ('paid','posted') and coalesce(t.amount_minor, o.amount_minor) is not null
		order by o.rule_id, o.occurrence_date desc`, uid)
	if err != nil {
		return nil, err
	}
	lastPaid := map[uuid.UUID]int64{}
	for lrows.Next() {
		var id uuid.UUID
		var amt int64
		if err := lrows.Scan(&id, &amt); err != nil {
			lrows.Close()
			return nil, err
		}
		lastPaid[id] = amt
	}
	lrows.Close()
	if err := lrows.Err(); err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `select `+ruleCols+` from recurring_rules where user_id = $1 and group_id is null
		and kind in ('expense','income','transfer','bill') and status in ('active','ended')
		and not exists (select 1 from bills b where b.recurring_rule_id = recurring_rules.id and b.status <> 'active')
		order by created_at, id`, uid)
	if err != nil {
		return nil, err
	}
	rules := map[uuid.UUID]*ruleRow{}
	var order []*ruleRow
	for rows.Next() {
		x, err := scanRule(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		rules[x.ID] = x
		order = append(order, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := []ForecastEntry{}
	entry := func(x *ruleRow, scheduled, date time.Time, amount *int64) ForecastEntry {
		e := ForecastEntry{RuleID: x.ID, BillID: x.BillID, Kind: x.Kind, Name: x.Name, ScheduledOn: scheduled, Date: date,
			Overdue: date.Before(today), AccountID: x.AccountID, ToAccountID: x.ToAccountID, AmountSource: ForecastAmountFixed}
		if x.Currency != nil {
			e.Currency = *x.Currency
		}
		if amount == nil {
			amount = x.amount
		}
		if x.AmountIsVariable {
			if last, ok := lastPaid[x.ID]; ok {
				amount, e.AmountSource = &last, ForecastAmountLastPaid
			} else {
				e.AmountSource = ForecastAmountExpected
			}
		}
		if amount == nil {
			e.AmountSource = ForecastAmountUnknown
		} else {
			v := *amount
			e.AmountMinor = &v
		}
		return e
	}

	orows, err := tx.Query(ctx, `select o.rule_id, o.occurrence_date, coalesce(o.postponed_to, o.occurrence_date), o.amount_minor
		from recurring_occurrences o where o.user_id = $1 and o.group_id is null and o.status in ('scheduled','overdue')
		and o.transaction_id is null and coalesce(o.postponed_to, o.occurrence_date) <= $2
		order by coalesce(o.postponed_to, o.occurrence_date), o.rule_id limit $3`, uid, to, maxForecastEntries)
	if err != nil {
		return nil, err
	}
	for orows.Next() {
		var id uuid.UUID
		var scheduled, date time.Time
		var amount *int64
		if err := orows.Scan(&id, &scheduled, &date, &amount); err != nil {
			orows.Close()
			return nil, err
		}
		if x, ok := rules[id]; ok {
			out = append(out, entry(x, dateOnly(scheduled), dateOnly(date), amount))
		}
	}
	orows.Close()
	if err := orows.Err(); err != nil {
		return nil, err
	}

	// Beyond the generated horizon: the schedule's own dates.
	for _, x := range order {
		if x.Status != "active" || len(out) >= maxForecastEntries {
			continue
		}
		spec, err := x.spec()
		if err != nil {
			continue
		}
		start := today
		if x.generated != nil && !x.generated.Before(start) {
			start = x.generated.AddDate(0, 0, 1)
		}
		if start.After(to) {
			continue
		}
		for _, d := range spec.Between(start, to, 200) {
			out = append(out, entry(x, dateOnly(d), dateOnly(d), nil))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out, nil
}
