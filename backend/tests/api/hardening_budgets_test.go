package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/notifications"
	"montra/backend/internal/testutil/apitest"
)

// Hardening tests for BUD-007 (alert dismiss, snooze, quiet hours and
// dedupe) and BUD-009 (edits apply from the current period onward).

// hbClock pins the budget (and finance) clocks of the API and the worker.
func hbClock(t *testing.T, s *apitest.Server, at time.Time) {
	t.Helper()
	now := func() time.Time { return at }
	s.Svcs.Budgets.Now, s.WorkerSvcs.Budgets.Now = now, now
	s.Svcs.Finance.Now, s.WorkerSvcs.Finance.Now = now, now
	t.Cleanup(func() {
		s.Svcs.Budgets.Now, s.WorkerSvcs.Budgets.Now = nil, nil
		s.Svcs.Finance.Now, s.WorkerSvcs.Finance.Now = nil, nil
	})
}

// hbAlerts lists alerts as "threshold:status" keyed by threshold.
func hbAlerts(t *testing.T, c *apitest.Client, query string) map[float64]map[string]any {
	t.Helper()
	out := map[float64]map[string]any{}
	for _, x := range c.Do(t, http.MethodGet, "/budget-alerts"+query, nil).Expect(t, http.StatusOK).List() {
		a := x.(map[string]any)
		out[a["threshold"].(float64)] = a
	}
	return out
}

func hbBudgetNotifications(t *testing.T, c *apitest.Client) []string {
	t.Helper()
	var out []string
	for _, x := range c.Do(t, http.MethodGet, "/notifications?category=budget", nil).Expect(t, http.StatusOK).List() {
		out = append(out, x.(map[string]any)["title"].(string))
	}
	return out
}

func hbPlanningAlerts(t *testing.T, c *apitest.Client) (ids []string, count float64) {
	t.Helper()
	d := c.Do(t, http.MethodGet, "/dashboard/planning", nil).Expect(t, http.StatusOK).Data()
	for _, x := range d["alerts"].([]any) {
		ids = append(ids, x.(map[string]any)["id"].(string))
	}
	return ids, d["alert_count"].(float64)
}

// BUD-007: one alert per threshold per period; dismiss hides an alert for
// good (until reactivated) without re-raising it; snooze hides it and
// holds the budget's new notifications until the snooze ends, after which
// the alert is active again and new thresholds notify again.
func TestHardeningBudgetAlertSnoozeDismissAndDedupe(t *testing.T) {
	s := apitest.New(t, nil)
	now := time.Now().UTC()
	// The 10th of this month at noon: snoozing and waking stay in one period.
	base := time.Date(now.Year(), now.Month(), 10, 12, 0, 0, 0, time.UTC)
	hbClock(t, s, base)
	c, _ := s.Login(t, s.Register(t, "hbsnooze"))
	other, _ := s.Login(t, s.Register(t, "hbsnoozeother"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000",
		"opening_date": base.AddDate(0, -1, 0).Format(day)})["id"].(string)
	bid := c.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Monthly", "budget_type": "total", "period": "monthly",
		"currency": "INR", "limit": "1000", "alert_thresholds": []int{50, 100, 150}, "alert_forecast": false}).Expect(t, http.StatusCreated).Data()["id"].(string)
	spend := func(amount string) {
		t.Helper()
		createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": amount, "local_date": base.Format(day)})
		s.RunJobs(t)
	}

	// 60%: the 50% alert, once, with one notification; more spend under the
	// next threshold raises nothing new.
	spend("600")
	al := hbAlerts(t, c, "")
	if len(al) != 1 || al[50] == nil || al[50]["status"] != "active" || al[50]["budget_id"] != bid {
		t.Fatalf("alerts at 60%% = %v", al)
	}
	if n := hbBudgetNotifications(t, c); len(n) != 1 {
		t.Fatalf("notifications at 60%% = %v", n)
	}
	spend("10")
	spend("20")
	if al := hbAlerts(t, c, ""); len(al) != 1 {
		t.Fatalf("threshold re-raised in the same period: %v", al)
	}
	if n := hbBudgetNotifications(t, c); len(n) != 1 {
		t.Fatalf("notification repeated: %v", n)
	}
	fifty := al[50]["id"].(string)

	// Snooze validation and ownership.
	patch := func(cl *apitest.Client, id string, body map[string]any) *apitest.Response {
		return cl.Do(t, http.MethodPatch, "/budget-alerts/"+id, body)
	}
	gfField(t, patch(c, fifty, map[string]any{"status": "snoozed"}), "body.snoozed_until")
	gfField(t, patch(c, fifty, map[string]any{"status": "snoozed", "snoozed_until": base.Add(-time.Minute)}), "body.snoozed_until")
	gfCodedNotFound(t, patch(other, fifty, map[string]any{"status": "dismissed"}))
	gfCodedNotFound(t, patch(c, uuid.NewString(), map[string]any{"status": "dismissed"}))

	// Snoozed for a day: hidden from the active list and the Home card.
	until := base.Add(24 * time.Hour)
	patch(c, fifty, map[string]any{"status": "snoozed", "snoozed_until": until}).Expect(t, http.StatusOK)
	if al := hbAlerts(t, c, "?status=active"); len(al) != 0 {
		t.Fatalf("snoozed alert still active: %v", al)
	}
	if al := hbAlerts(t, c, "?status=snoozed"); al[50] == nil || al[50]["id"] != fifty {
		t.Fatalf("snoozed list = %v", al)
	}
	if ids, n := hbPlanningAlerts(t, c); len(ids) != 0 || n != 0 {
		t.Fatalf("Home alerts while snoozed = %v (%v)", ids, n)
	}
	// While snoozed, a new threshold is recorded but not notified.
	spend("400") // 103%
	al = hbAlerts(t, c, "")
	if al[100] == nil || al[100]["status"] != "active" {
		t.Fatalf("100%% alert while snoozed = %v", al)
	}
	if n := hbBudgetNotifications(t, c); len(n) != 1 {
		t.Fatalf("snooze must hold the budget's notifications: %v", n)
	}

	// The snooze ends: the alert is active again, on Home too, and new
	// thresholds notify again.
	hbClock(t, s, until.Add(time.Hour))
	al = hbAlerts(t, c, "?status=active")
	if al[50] == nil || al[50]["id"] != fifty || al[50]["status"] != "active" {
		t.Fatalf("alert after the snooze ended = %v", al)
	}
	if al := hbAlerts(t, c, "?status=snoozed"); len(al) != 0 {
		t.Fatalf("expired snooze still listed as snoozed: %v", al)
	}
	if ids, _ := hbPlanningAlerts(t, c); !contains(ids, fifty) {
		t.Fatalf("Home alerts after the snooze ended = %v", ids)
	}
	spend("500") // 153%
	if n := hbBudgetNotifications(t, c); len(n) != 2 {
		t.Fatalf("notifications after the snooze ended = %v", n)
	}

	// Dismiss: gone from the active list and Home, never re-raised in the
	// period; reactivating brings it back.
	hundred := hbAlerts(t, c, "")[100]["id"].(string)
	patch(c, hundred, map[string]any{"status": "dismissed"}).Expect(t, http.StatusOK)
	if al := hbAlerts(t, c, "?status=active"); al[100] != nil {
		t.Fatalf("dismissed alert active: %v", al)
	}
	if ids, _ := hbPlanningAlerts(t, c); contains(ids, hundred) {
		t.Fatalf("dismissed alert on Home: %v", ids)
	}
	if al := hbAlerts(t, c, "?status=dismissed"); al[100] == nil || al[100]["id"] != hundred {
		t.Fatalf("dismissed list = %v", al)
	}
	spend("5")
	all := c.Do(t, http.MethodGet, "/budget-alerts", nil).Expect(t, http.StatusOK).List()
	if len(all) != 3 {
		t.Fatalf("one alert per threshold per period (50, 100, 150), got %d: %v", len(all), all)
	}
	if hbAlerts(t, c, "")[100]["status"] != "dismissed" {
		t.Fatal("spending re-raised a dismissed alert")
	}
	patch(c, hundred, map[string]any{"status": "active"}).Expect(t, http.StatusOK)
	if al := hbAlerts(t, c, "?status=active"); al[100] == nil {
		t.Fatalf("reactivated alert = %v", al)
	}
	if n := hbBudgetNotifications(t, c); len(n) != 2 {
		t.Fatalf("dismiss or reactivate sent a notification: %v", n)
	}
}

// BUD-007 quiet hours: the in-app alert appears at once, while the email
// delivery is held until quiet hours end (rescheduled, not sent and not
// dropped); it is sent once quiet hours no longer apply.
func TestHardeningBudgetAlertQuietHours(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "hbquiet")
	c, _ := s.Login(t, addr)
	// Quiet hours around the current time in the user's zone (Asia/Kolkata).
	loc, _ := time.LoadLocation("Asia/Kolkata")
	local := time.Now().In(loc)
	start, end := local.Add(-time.Hour).Format("15:04"), local.Add(time.Hour).Format("15:04")
	c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"quiet_hours_enabled": true, "quiet_hours_start": start,
		"quiet_hours_end": end}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPatch, "/notifications/preferences", map[string]any{"items": []any{
		map[string]any{"category": "budget", "channel": "email", "enabled": true}}}).Expect(t, http.StatusOK)
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "10000"})["id"].(string)
	c.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Monthly", "budget_type": "total", "period": "monthly",
		"currency": "INR", "limit": "1000", "alert_thresholds": []int{50, 100}, "alert_forecast": false}).Expect(t, http.StatusCreated)
	before := len(s.Mail.Messages(addr))
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "1200"}) // 50% and 100% (high priority)

	// Run every job except notification deliveries that are not due yet
	// (RunJobs would release them early).
	ctx := context.Background()
	runDue := func() {
		t.Helper()
		for i := 0; i < 20; i++ {
			relayed, err := s.Relay.RelayOnce(ctx, 500)
			if err != nil {
				t.Fatal(err)
			}
			s.Env.ExecWorker(t, `update jobs set run_after = now() where status = 'queued' and run_after > now() and type <> $1`, notifications.JobDeliver)
			n, err := s.Worker.Drain(ctx, 50)
			if err != nil {
				t.Fatal(err)
			}
			if relayed == 0 && n == 0 {
				return
			}
		}
	}
	runDue()
	if n := hbBudgetNotifications(t, c); len(n) != 2 {
		t.Fatalf("in-app alerts are not held by quiet hours: %v", n)
	}
	if got := len(s.Mail.Messages(addr)) - before; got != 0 {
		t.Fatalf("%d budget emails sent inside quiet hours", got)
	}
	wantEnd, inside := notifications.QuietHoursEnd(time.Now(), "Asia/Kolkata", hhmm(t, start), hhmm(t, end))
	if !inside {
		t.Fatal("test window does not cover now")
	}
	type held struct {
		status         string
		scheduled, job time.Time
	}
	var rows []held
	uid := userID(t, s, addr)
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		r, err := tx.Query(ctx, `select d.status, d.scheduled_for, j.run_after from notification_deliveries d
			join notifications n on n.id = d.notification_id
			join jobs j on j.type = $2 and j.payload->>'delivery_id' = d.id::text and j.status = 'queued'
			where n.user_id = $1 and n.category = 'budget' and d.channel = 'email'`, uid, notifications.JobDeliver)
		if err != nil {
			return err
		}
		defer r.Close()
		for r.Next() {
			var h held
			if err := r.Scan(&h.status, &h.scheduled, &h.job); err != nil {
				return err
			}
			rows = append(rows, h)
		}
		return r.Err()
	}); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("held email deliveries with a queued retry = %v", rows)
	}
	for _, h := range rows {
		if h.status != "pending" || h.scheduled.Sub(wantEnd).Abs() > time.Minute || !h.job.Equal(h.scheduled) {
			t.Fatalf("held delivery = %+v, want pending until %v", h, wantEnd)
		}
	}

	// Quiet hours turned off: the held deliveries go out when run.
	c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"quiet_hours_enabled": false}).Expect(t, http.StatusOK)
	s.RunJobs(t)
	if got := len(s.Mail.Messages(addr)) - before; got != 2 {
		t.Fatalf("budget emails after quiet hours = %d, want 2", got)
	}
}

func hhmm(t *testing.T, v string) time.Duration {
	t.Helper()
	p, err := time.Parse("15:04", v)
	if err != nil {
		t.Fatal(err)
	}
	return time.Duration(p.Hour())*time.Hour + time.Duration(p.Minute())*time.Minute
}

// BUD-009: PATCH /budgets/{id} applies from the current period onward
// (docs/FEATURES.md §3.7): the current and future periods use the new
// limit and allocations, a closed period keeps the limit it had (its
// snapshot is not rewritten) and the rollover it carries is unchanged.
func TestHardeningBudgetEditsApplyFromTheCurrentPeriod(t *testing.T) {
	s := apitest.New(t, nil)
	hbClock(t, s, time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC))
	c, _ := s.Login(t, s.Register(t, "hbedit"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"opening_date": "2026-09-01"})["id"].(string)
	groceries, dining := categoryID(t, c, "Groceries"), categoryID(t, c, "Food & dining")
	b := c.Do(t, http.MethodPost, "/budgets", map[string]any{"name": "Food", "budget_type": "category", "period": "monthly", "currency": "INR",
		"limit": "3000", "starts_on": "2026-10-01", "rollover_policy": "carry_unused", "alert_forecast": false, "alert_thresholds": []int{},
		"allocations": []any{map[string]any{"category_id": groceries, "limit": "2000"}, map[string]any{"category_id": dining, "limit": "1000"}}}).
		Expect(t, http.StatusCreated).Data()
	bid := b["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "500", "category_id": groceries, "local_date": "2026-10-10"})
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "800", "category_id": groceries, "local_date": "2026-11-05"})
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "200", "category_id": dining, "local_date": "2026-11-06"})

	limits := func(p map[string]any) string {
		return money(p, "base_limit") + "+" + money(p, "rollover_in") + "=" + money(p, "limit") + " spent " + money(p, "spent")
	}
	allocLimit := func(cat string) string {
		t.Helper()
		for _, x := range c.Do(t, http.MethodGet, "/budgets/"+bid, nil).Expect(t, http.StatusOK).Data()["allocations"].([]any) {
			if a := x.(map[string]any); a["category_id"] == cat {
				return money(a, "limit")
			}
		}
		t.Fatalf("no allocation for %s", cat)
		return ""
	}
	// Before the edit: October (closed) 3000, November carries October's
	// unused 2500.
	if got := limits(cvPeriod(t, c, bid, "2026-10-15")); got != "3000.00+0.00=3000.00 spent 500.00" {
		t.Fatalf("October before the edit: %s", got)
	}
	if got := limits(cvProgress(t, c, bid)); got != "3000.00+2500.00=5500.00 spent 1000.00" {
		t.Fatalf("November before the edit: %s", got)
	}
	// A stale version changes nothing.
	c.Do(t, http.MethodPatch, "/budgets/"+bid, map[string]any{"version": b["version"], "name": "Food and dining"}).Expect(t, http.StatusOK)
	stale := c.Do(t, http.MethodPatch, "/budgets/"+bid, map[string]any{"version": b["version"], "limit": "9999"})
	if stale.Status != http.StatusConflict || stale.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale version: %d %s", stale.Status, stale.Raw)
	}
	if got := limits(cvProgress(t, c, bid)); got != "3000.00+2500.00=5500.00 spent 1000.00" {
		t.Fatalf("a refused edit changed the budget: %s", got)
	}
	cur := c.Do(t, http.MethodGet, "/budgets/"+bid, nil).Expect(t, http.StatusOK).Data()
	e := c.Do(t, http.MethodPatch, "/budgets/"+bid, map[string]any{"version": cur["version"], "limit": "4000",
		"allocations": []any{map[string]any{"category_id": groceries, "limit": "3000"}, map[string]any{"category_id": dining, "limit": "1000"}}}).
		Expect(t, http.StatusOK).Data()
	if money(e, "limit") != "4000.00" {
		t.Fatalf("patched limit = %v", e["limit"])
	}

	// Current period: new limit and allocations, same carry-over.
	if got := limits(cvProgress(t, c, bid)); got != "4000.00+2500.00=6500.00 spent 1000.00" {
		t.Fatalf("November after the edit: %s", got)
	}
	if got := allocLimit(groceries); got != "3000.00" {
		t.Fatalf("groceries allocation after the edit = %s", got)
	}
	if got := cvAllocSpent(t, c, bid, groceries); got != "800.00" {
		t.Fatalf("groceries spent after the edit = %s", got)
	}
	// Closed period: keeps its limit, and reading it does not change the
	// carry-over into the current period.
	if got := limits(cvPeriod(t, c, bid, "2026-10-15")); got != "3000.00+0.00=3000.00 spent 500.00" {
		t.Fatalf("October after the edit (closed periods keep their limit): %s", got)
	}
	if got := limits(cvProgress(t, c, bid)); got != "4000.00+2500.00=6500.00 spent 1000.00" {
		t.Fatalf("November after reading October: %s", got)
	}
	ctx := context.Background()
	var snap int64
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select limit_minor from budget_period_snapshots where budget_id = $1 and period_start = '2026-10-01'`, bid).Scan(&snap)
	}); err != nil || snap != 300000 {
		t.Fatalf("October snapshot limit = %d (%v), want 300000", snap, err)
	}
	// Future period: the new limit, carrying November's unused 5500.
	if got := limits(cvPeriod(t, c, bid, "2026-12-15")); got != "4000.00+5500.00=9500.00 spent 0.00" {
		t.Fatalf("December after the edit: %s", got)
	}
}
