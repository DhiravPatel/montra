package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
)

// JobRollup maintains analytics_daily (JOB-001 "analytics rollups"): per
// (user, account, currency, day) sums of posted transactions, recomputed
// from the ledger for every affected day, never incremented. It runs hourly
// for everyone (payload empty), on demand per user after their writes
// settle (payload user_id, debounced through CoalesceQueued), and for one
// day a transaction was moved away from (payload user_id and day).
const JobRollup = "analytics.rollup"

// Series sources (CashFlowReport.SeriesSource, DashboardSummary.TrendSource).
const (
	SourceLive   = "live"
	SourceRollup = "rollup"
)

// rollupMinDays is the window length above which series read the rollups:
// up to 62 days the per-row scan is cheap and the live query stays.
const rollupMinDays = 62

// rollupDebounce lets a burst of writes settle into one recompute.
const rollupDebounce = 30 * time.Second

// rollupMargin covers writers whose transaction started before a sweep's
// clock reading and committed after it (updated_at is their start time).
const rollupMargin = "5 minutes"

// rollupEvents are the ledger events after which a user's rollups are
// recomputed (the same events the budget evaluator follows).
var rollupEvents = []string{"transaction.created", "transaction.updated", "transaction.voided", "transaction.restored",
	"transfer.created", "transactions.bulk_updated", "group_expense.created", "group_expense.updated", "group_expense.deleted"}

type rollupPayload struct {
	UserID *uuid.UUID `json:"user_id,omitempty"`
	Day    string     `json:"day,omitempty"`
}

// RegisterJobs registers the rollup handler (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobRollup, s.rollupJob, jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(2))
}

// OutboxRoutes maps ledger events to rollup jobs: one debounced sweep per
// user (changes that arrive while it is queued share it), plus an immediate
// recompute of the day a transaction was moved away from, coalesced per
// user and day.
func OutboxRoutes(relay *outbox.Relay) {
	for _, ev := range rollupEvents {
		relay.On(ev, RollupSpecs)
	}
}

// RollupSpecs is the outbox route (exported for tests).
func RollupSpecs(e outbox.Stored) []jobs.Spec {
	if e.UserID == nil {
		return nil
	}
	uid := *e.UserID
	specs := []jobs.Spec{{Type: JobRollup, UserID: &uid, Payload: rollupPayload{UserID: &uid}, RunAfter: time.Now().Add(rollupDebounce),
		CoalesceQueued: true, Priority: 150}}
	if e.Type == "transaction.updated" {
		var p struct {
			LocalDate    string `json:"local_date"`
			PreviousDate string `json:"previous_local_date"`
		}
		if json.Unmarshal(e.Payload, &p) == nil && p.PreviousDate != "" && p.PreviousDate != p.LocalDate {
			specs = append(specs, jobs.Spec{Type: JobRollup, UserID: &uid, Payload: rollupPayload{UserID: &uid, Day: p.PreviousDate},
				CoalesceQueued: true, Priority: 150})
		}
	}
	return specs
}

func (s *Service) rollupJob(ctx context.Context, j jobs.Job) error {
	var p rollupPayload
	if err := j.Decode(&p); err != nil {
		return err
	}
	switch {
	case p.UserID == nil:
		return s.RollupSweep(ctx)
	case p.Day != "":
		if _, err := time.Parse("2006-01-02", p.Day); err != nil {
			return jobs.Permanent(fmt.Errorf("rollup day: %w", err))
		}
		return s.RollupDays(ctx, *p.UserID, []string{p.Day})
	}
	return s.RollupUser(ctx, *p.UserID)
}

// RollupSweep recomputes every user whose transactions changed since their
// last sweep, and users who have never been swept, in bounded batches.
func (s *Service) RollupSweep(ctx context.Context) error {
	const batch, maxUsers = 200, 5000
	done := 0
	for done < maxUsers {
		var users []uuid.UUID
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select st.user_id from analytics_rollup_state st
				where exists (select 1 from transactions t where t.user_id = st.user_id and t.updated_at >= st.rolled_through - interval '`+rollupMargin+`')
				union all
				select u.id from users u where not exists (select 1 from analytics_rollup_state st where st.user_id = u.id)
				limit $1`, batch)
			if err != nil {
				return err
			}
			users, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			return err
		})
		if err != nil {
			return err
		}
		if len(users) == 0 {
			return nil
		}
		for _, uid := range users {
			if err := s.RollupUser(ctx, uid); err != nil {
				return err
			}
		}
		done += len(users)
		if len(users) < batch {
			return nil
		}
	}
	slog.WarnContext(ctx, "analytics rollup sweep stopped at its batch limit; the next run continues", slog.Int("users", done))
	return nil
}

// RollupUser recomputes the days of a user's transactions that changed
// since the last sweep (all days the first time), including the days
// transactions were moved away from, and advances the user's watermark.
func (s *Service) RollupUser(ctx context.Context, uid uuid.UUID) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		var mark time.Time
		var since *time.Time
		if err := tx.QueryRow(ctx, `select now(), (select rolled_through - interval '`+rollupMargin+`' from analytics_rollup_state where user_id = $1)`, uid).
			Scan(&mark, &since); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select distinct d::text from (
				select local_date as d from transactions where user_id = $1 and ($2::timestamptz is null or updated_at >= $2)
				union all
				select (changes->'local_date'->>'from')::date from transaction_audit_events
				where user_id = $1 and changes ? 'local_date' and $2::timestamptz is not null and created_at >= $2) x
			where d is not null`, uid, since)
		if err != nil {
			return err
		}
		days, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if err := recomputeDays(ctx, tx, uid, days); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into analytics_rollup_state (user_id, rolled_through, updated_at) values ($1, $2, now())
			on conflict (user_id) do update set rolled_through = excluded.rolled_through, updated_at = now()`, uid, mark)
		return err
	})
}

// RollupDays recomputes the given days (YYYY-MM-DD) of one user without
// moving the watermark.
func (s *Service) RollupDays(ctx context.Context, uid uuid.UUID, days []string) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return recomputeDays(ctx, tx, uid, days) })
}

// recomputeDays replaces the rollup rows of the days from the ledger: the
// same classification SQL as the live queries, posted and not deleted.
// claim_reimbursed_minor keeps what employers paid back through claims
// apart, so both reimbursement views (ADR-060) read the same rows; counts
// use the type a transaction counts as (a claim payment is income for what
// does not settle claims).
func recomputeDays(ctx context.Context, tx pgx.Tx, uid uuid.UUID, days []string) error {
	if len(days) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `delete from analytics_daily where user_id = $1 and day = any($2::date[])`, uid, days); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into analytics_daily (user_id, account_id, currency, day, income_minor, expense_minor, refund_minor, tx_count, income_count,
			spend_count, unexplained_minor, claim_reimbursed_minor, updated_at)
		select t.user_id, t.account_id, t.currency, t.local_date, coalesce(sum(`+sqlIncome+`),0), coalesce(sum(`+sqlExpense+`),0), coalesce(sum(`+sqlRefund+`),0),
			count(*), count(*) filter (where `+sqlType+` = 'income'), count(*) filter (where `+sqlType+` = any($3::text[])), coalesce(sum(`+sqlUnexplained+`),0),
			coalesce(sum(`+sqlClaimReimbursed+`),0), now()
		from transactions t where t.user_id = $1 and t.deleted_at is null and t.status = 'posted' and t.local_date = any($2::date[])
		group by 1, 2, 3, 4`, uid, days, ExpenseTypes())
	return err
}

// rollupMode says which rollup columns answer a filter's type set: "" when
// the filter cannot be answered from rollups, otherwise all, income or
// expense.
func rollupMode(f Filter) string {
	if f.IncludePending || len(f.CategoryIDs) > 0 || len(f.MerchantIDs) > 0 || len(f.Tags) > 0 {
		return ""
	}
	switch {
	case len(f.Types) == 0:
		return "all"
	case sameSet(f.Types, IncomeTypes()):
		return "income"
	case sameSet(f.Types, ExpenseTypes()):
		return "expense"
	}
	return ""
}

func sameSet(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(slices.Compact(x), slices.Compact(y))
}

// rollupSource decides where a series comes from: the rollups when the
// window is longer than rollupMinDays, the filter is answerable from them
// and nothing of the user's changed after the last sweep; the live ledger
// otherwise (so a stale rollup is never served).
func (s *Service) rollupSource(ctx context.Context, tx pgx.Tx, sc *scope) (string, error) {
	if sc.r.Days() <= rollupMinDays || rollupMode(sc.f) == "" {
		return SourceLive, nil
	}
	var fresh bool
	err := tx.QueryRow(ctx, `select exists (select 1 from analytics_rollup_state st where st.user_id = $1
		and not exists (select 1 from transactions t where t.user_id = $1 and t.updated_at > st.rolled_through))`, sc.uid).Scan(&fresh)
	if err != nil || !fresh {
		return SourceLive, err
	}
	return SourceRollup, nil
}

// rollupSeries is series() read from analytics_daily: identical buckets,
// week start, zero filling and currency set.
func (s *Service) rollupSeries(ctx context.Context, tx pgx.Tx, sc *scope, granularity string) ([]SeriesPoint, error) {
	inc, exp, unx, present := "d.income_minor", "d.expense_minor - d.refund_minor", "d.unexplained_minor", "d.tx_count > 0"
	if sc.net {
		exp = "d.expense_minor - d.refund_minor - d.claim_reimbursed_minor"
	}
	switch rollupMode(sc.f) {
	case "income":
		exp, unx, present = "0", "0", "d.income_count > 0"
	case "expense": // adjustments are not of the spending types
		inc, unx, present = "0", "0", "d.spend_count > 0"
	}
	args := []any{sc.uid, sc.window.From, sc.window.To}
	where := []string{"d.user_id = $1", "d.day between $2::date and $3::date", present}
	if sc.f.OverviewOnly {
		where = append(where, "a.include_in_overview")
	}
	if len(sc.f.AccountIDs) > 0 {
		args = append(args, sc.f.AccountIDs)
		where = append(where, fmt.Sprintf("d.account_id = any($%d)", len(args)))
	}
	if sc.f.Currency != "" {
		args = append(args, sc.f.Currency)
		where = append(where, fmt.Sprintf("d.currency = $%d", len(args)))
	}
	ws := sc.u.WeekStart
	rows, err := tx.Query(ctx, `with v as (
			select `+bucketExpr(granularity, "d.day", ws)+` as bucket, d.currency, coalesce(sum(`+inc+`),0)::bigint as inc, coalesce(sum(`+exp+`),0)::bigint as exp,
				coalesce(sum(`+unx+`),0)::bigint as unx
			from analytics_daily d join financial_accounts a on a.id = d.account_id where `+strings.Join(where, " and ")+` group by 1, 2),
		b as (select generate_series(`+bucketExpr(granularity, "$2", ws)+`, `+bucketExpr(granularity, "$3", ws)+`, interval '1 `+granularity+`')::date as bucket),
		c as (select distinct currency from v)
		select to_char(b.bucket, 'YYYY-MM-DD'), c.currency, coalesce(v.inc, 0), coalesce(v.exp, 0), coalesce(v.unx, 0)
		from b cross join c left join v on v.bucket = b.bucket and v.currency = c.currency
		order by 1, 2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SeriesPoint{}
	for rows.Next() {
		var b, cur string
		var inc, exp, unx int64
		if err := rows.Scan(&b, &cur, &inc, &exp, &unx); err != nil {
			return nil, err
		}
		out = append(out, SeriesPoint{Bucket: b, Currency: cur, Income: apitypes.M(inc, cur), NetExpense: apitypes.M(exp, cur), Net: apitypes.M(inc-exp, cur),
			UnexplainedCash: unexplainedMoney(unx, cur)})
	}
	return out, rows.Err()
}

// RollupState reports a user's rollup watermark (nil when never swept);
// tests and operators use it.
func (s *Service) RollupState(ctx context.Context, uid uuid.UUID) (*time.Time, error) {
	var t *time.Time
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select rolled_through from analytics_rollup_state where user_id = $1`, uid).Scan(&t)
		if database.IsNoRows(err) {
			return nil
		}
		return err
	})
	return t, err
}
