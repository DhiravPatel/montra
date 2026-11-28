package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// Weekly Review (docs/WAVE4_FEATURES.md §6, ADR-074): every task count
// equals the count of the screen and filter it links to; tasks appear and
// disappear exactly with their counts; "not this week" is kept per week;
// finishing is idempotent and once per week; finished reviews are
// immutable except the note; the streak follows the week boundaries,
// including a week-start change; the reminder is sent at most once a week
// with no counts; reviews are private, exported and deleted with the
// account.

// wrDo performs a request, honouring Retry-After on 429.
func wrDo(t *testing.T, c *apitest.Client, method, path string, body any, headers ...string) *apitest.Response {
	t.Helper()
	for i := 0; ; i++ {
		r := c.Do(t, method, path, body, headers...)
		if r.Status != http.StatusTooManyRequests || i >= 20 {
			return r
		}
		secs, _ := strconv.Atoi(r.Headers.Get("Retry-After"))
		time.Sleep(time.Duration(max(secs, 1)) * time.Second)
	}
}

func wrGet(t *testing.T, c *apitest.Client) map[string]any {
	t.Helper()
	return wrDo(t, c, http.MethodGet, "/weekly-review", nil).Expect(t, http.StatusOK).Data()
}

func wrWeekStart(r map[string]any) string { return ttMap(r["week"])["start"].(string) }

func wrTask(r map[string]any, code string) map[string]any {
	for _, x := range fcList(r["tasks"]) {
		if m := ttMap(x); m["code"] == code {
			return m
		}
	}
	return nil
}

func wrCount(v any) int { return int(v.(float64)) }

// wrPaged counts every item of a cursor-paged list.
func wrPaged(t *testing.T, c *apitest.Client, path string) int {
	t.Helper()
	n, cursor := 0, ""
	for page := 0; page < 50; page++ {
		p := path
		if cursor != "" {
			sep := "?"
			if strings.Contains(p, "?") {
				sep = "&"
			}
			p += sep + "cursor=" + url.QueryEscape(cursor)
		}
		r := wrDo(t, c, http.MethodGet, p, nil).Expect(t, http.StatusOK)
		n += len(r.List())
		meta := ttMap(r.Body["meta"])
		next, _ := meta["next_cursor"].(string)
		if next == "" {
			return n
		}
		cursor = next
	}
	t.Fatalf("%s: too many pages", path)
	return 0
}

// wrScreenCount is what the screen a task links to shows for its filter,
// read from the same API that screen uses.
func wrScreenCount(t *testing.T, c *apitest.Client, link string) int {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	with := func(path string, extra url.Values) string {
		v := url.Values{}
		for k, vs := range q {
			v[k] = vs
		}
		for k, vs := range extra {
			v[k] = vs
		}
		if len(v) == 0 {
			return path
		}
		return path + "?" + v.Encode()
	}
	list := func(path string) int {
		return len(wrDo(t, c, http.MethodGet, path, nil).Expect(t, http.StatusOK).List())
	}
	switch u.Path {
	case "/transactions":
		return wrPaged(t, c, with("/transactions", url.Values{"limit": {"200"}}))
	case "/transactions/transfer-suggestions":
		return wrPaged(t, c, with("/transactions/transfer-suggestions", url.Values{"limit": {"200"}}))
	case "/receipts":
		return wrPaged(t, c, with("/receipts", nil))
	case "/insights":
		return wrPaged(t, c, with("/insights", url.Values{"limit": {"200"}}))
	case "/planning/bills":
		return list(with("/bills", nil))
	case "/budgets":
		return list(with("/budgets", nil))
	case "/subscriptions":
		return list(with("/subscriptions", nil))
	case "/goals":
		return list(with("/goals", nil))
	case "/lend-borrow":
		return wrCount(wrDo(t, c, http.MethodGet, "/lend-borrow/summary", nil).Expect(t, http.StatusOK).Data()["waiting_for_me"])
	case "/claims":
		return wrPaged(t, c, "/claims?view=open&limit=100")
	case "/forecast/planned":
		n := 0
		for _, x := range wrDo(t, c, http.MethodGet, "/forecast/planned", nil).Expect(t, http.StatusOK).List() {
			if ttMap(x)["state"] == "past_due" {
				n++
			}
		}
		return n
	case "/forecast":
		return wrCount(wrDo(t, c, http.MethodGet, "/forecast", nil).Expect(t, http.StatusOK).Data()["low_days"])
	}
	t.Fatalf("no screen for link %s", link)
	return 0
}

var allReviewTasks = []string{"uncategorized_transactions", "old_pending_transactions", "receipts_to_review", "possible_transfers",
	"possible_duplicates", "bills_due", "budgets_near_limit", "subscriptions_renewing", "goals_behind", "ious_waiting", "claim_drafts",
	"planned_past_due", "forecast_low_days"}

// TestWeeklyReviewTaskCountsMatchLinkedScreens creates something to do for
// every task and proves each count equals what its linked screen's API
// returns with the same filter.
func TestWeeklyReviewTaskCountsMatchLinkedScreens(t *testing.T) {
	s := apitest.New(t, nil)
	a := lbNew(t, s, "reviewtasks")
	friend := lbNew(t, s, "reviewfriend")
	lbFriends(t, a, friend)
	c := a.c

	// Nothing recorded yet: no task at all (a feature you do not use adds none).
	empty := wrGet(t, c)
	if len(fcList(empty["tasks"])) != 0 || empty["open_tasks"] != 0.0 || empty["status"] != "open" {
		t.Fatalf("new person's review = %v", empty)
	}
	today, err := time.Parse(day, empty["today"].(string))
	if err != nil {
		t.Fatal(err)
	}
	d := func(n int) string { return today.AddDate(0, 0, n).Format(day) }
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)
	wallet := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR"})["id"].(string)
	groceries := categoryKey(t, c, "groceries")

	// Transactions: uncategorized ones (one is also an old pending one), a categorized one.
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "250", "local_date": d(0), "description": "Snacks"})
	createTx(t, c, map[string]any{"type": "income", "account_id": bank, "amount": "900", "local_date": d(0), "description": "Refund from friend"})
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "120", "local_date": d(-10), "status": "pending"})
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "75", "local_date": d(-3), "status": "pending", "category_id": groceries})
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "60", "local_date": d(0), "category_id": groceries})
	// A possible transfer: an expense and an income of the same amount between two accounts.
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "5000", "local_date": d(0), "description": "To wallet", "category_id": groceries})
	createTx(t, c, map[string]any{"type": "income", "account_id": wallet, "amount": "5000", "local_date": d(0), "description": "From bank", "category_id": categoryKey(t, c, "salary")})
	// A possible duplicate (insights).
	for i := 0; i < 2; i++ {
		createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "799", "local_date": d(-i), "merchant_name": "Cafe Uno", "category_id": groceries})
	}
	wrDo(t, c, http.MethodPost, "/ai/insights/generate", nil).Expect(t, http.StatusOK)
	// A receipt waiting for review.
	newReceipt(t, c, map[string]any{"file_ids": []string{receiptPage(t, c, 1)}})
	// Bills: one due in 3 days (counted), one in 20 days (not).
	for name, start := range map[string]string{"Power": d(3), "Water": d(20)} {
		wrDo(t, c, http.MethodPost, "/bills", map[string]any{"name": name, "expected_amount": "1000", "frequency": "monthly", "start_date": start,
			"timezone": "UTC", "currency": "INR"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	}
	// Budgets: one over its limit, one far from it.
	for name, limit := range map[string]string{"Tight": "1000", "Roomy": "10000000"} {
		wrDo(t, c, http.MethodPost, "/budgets", map[string]any{"name": name, "budget_type": "total", "period": "monthly", "currency": "INR", "limit": limit,
			"alert_forecast": false}).Expect(t, http.StatusCreated)
	}
	// Subscriptions: one renewing today (this week), one in 20 days.
	for name, next := range map[string]string{"Melodia": d(0), "Streamly": d(20)} {
		sgCreateSub(t, c, map[string]any{"name": name, "amount": "199", "billing_frequency": "monthly", "start_date": today.AddDate(0, -2, 0).Format(day),
			"next_renewal_date": next, "payment_account_id": bank})
	}
	// Goals: one with a target date and no pace (behind), one without a date.
	sgCreateGoal(t, c, map[string]any{"name": "Cabin trip", "goal_type": "travel", "target_amount": "100000", "target_date": d(60)})
	sgCreateGoal(t, c, map[string]any{"name": "Someday", "goal_type": "custom", "target_amount": "100"})
	// An IOU from a friend waiting for confirmation.
	lbCreate(t, friend, map[string]any{"direction": "lent", "counterpart_user_id": a.id, "amount": "500", "currency": "INR"})
	// A draft claim.
	e := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "340", "local_date": d(-1), "description": "Client lunch",
		"category_id": groceries})["id"].(string)
	wrDo(t, c, http.MethodPost, "/claims", map[string]any{"title": "Lunch", "payer_name": "Acme", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": e}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	// A planned item whose date has passed, and low days (a buffer above the balance).
	p := fcPlanned(t, c, map[string]any{"label": "Fees", "direction": "expense", "amount": "100", "planned_on": d(2), "account_id": bank})
	s.Env.ExecWorker(t, `update forecast_planned_items set planned_on = $2::date where id = $1`, p["id"], d(-2))
	fcSettings(t, c, map[string]any{"horizon_days": 30, "include_pending": true, "alert_low_balance": false, "alert_planned_overdue": false,
		"version": 0, "accounts": []map[string]any{{"account_id": bank, "spending": true, "buffer": "10000000"}}})

	r := wrGet(t, c)
	open := 0
	for _, code := range allReviewTasks {
		task := wrTask(r, code)
		if task == nil {
			t.Fatalf("task %s missing: %v", code, r["tasks"])
		}
		n := wrCount(task["count"])
		if n <= 0 || task["status"] != "open" {
			t.Fatalf("task %s = %v", code, task)
		}
		link := task["link"].(string)
		if !strings.HasPrefix(link, "/") || strings.Contains(link, "Cafe") || strings.Contains(link, "Snacks") {
			t.Fatalf("task %s link %q", code, link)
		}
		if got := wrScreenCount(t, c, link); got != n {
			t.Fatalf("task %s counts %d but its screen %s shows %d", code, n, link, got)
		}
		open++
	}
	if wrCount(r["open_tasks"]) != open || len(fcList(r["tasks"])) != len(allReviewTasks) {
		t.Fatalf("open_tasks = %v, tasks = %d", r["open_tasks"], len(fcList(r["tasks"])))
	}
	// The order is fixed.
	for i, x := range fcList(r["tasks"]) {
		if ttMap(x)["code"] != allReviewTasks[i] {
			t.Fatalf("task %d is %v, want %s", i, ttMap(x)["code"], allReviewTasks[i])
		}
	}
	// Exact counts where the data is known.
	for code, want := range map[string]int{"uncategorized_transactions": 3, "old_pending_transactions": 1, "receipts_to_review": 1, "possible_transfers": 1,
		"possible_duplicates": 1, "bills_due": 1, "budgets_near_limit": 1, "subscriptions_renewing": 1, "goals_behind": 1, "ious_waiting": 1,
		"claim_drafts": 1, "planned_past_due": 1} {
		if got := wrCount(wrTask(r, code)["count"]); got != want {
			t.Fatalf("%s = %d, want %d", code, got, want)
		}
	}
	if !strings.HasPrefix(wrTask(r, "subscriptions_renewing")["link"].(string), "/subscriptions?renews_from="+wrWeekStart(r)) {
		t.Fatalf("renewals link = %v", wrTask(r, "subscriptions_renewing")["link"])
	}
	// The dashboard summary agrees.
	sum := wrDo(t, c, http.MethodGet, "/weekly-review/summary", nil).Expect(t, http.StatusOK).Data()
	if wrCount(sum["open_tasks"]) != open || sum["status"] != "open" || wrWeekStart(sum) != wrWeekStart(r) {
		t.Fatalf("summary = %v", sum)
	}
	// Someone else's records never reach the review.
	other := lbNew(t, s, "reviewother")
	if l := fcList(wrGet(t, other.c)["tasks"]); len(l) != 0 {
		t.Fatalf("another person's review shows %v", l)
	}
}

// TestWeeklyReviewTasksTickAndSkip: a task appears with its count, ticks
// itself (done, count 0) when the count reaches zero, never appears when it
// had nothing to do all week, and "not this week" is kept for the week.
func TestWeeklyReviewTasksTickAndSkip(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "reviewtick"))
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	groceries := categoryKey(t, c, "groceries")
	week := wrWeekStart(wrGet(t, c))

	tx := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "40", "description": "Tea"})
	r := wrGet(t, c)
	task := wrTask(r, "uncategorized_transactions")
	if task == nil || task["count"] != 1.0 || task["status"] != "open" || len(fcList(r["tasks"])) != 1 || r["open_tasks"] != 1.0 {
		t.Fatalf("after one uncategorized expense: %v", r["tasks"])
	}
	// Categorize it: the task ticks itself and its screen agrees.
	wrDo(t, c, http.MethodPatch, "/transactions/"+tx["id"].(string), map[string]any{"category_id": groceries, "version": tx["version"]}).Expect(t, http.StatusOK)
	r = wrGet(t, c)
	task = wrTask(r, "uncategorized_transactions")
	if task == nil || task["count"] != 0.0 || task["status"] != "done" || r["open_tasks"] != 0.0 || r["done_tasks"] != 1.0 {
		t.Fatalf("after categorizing: %v", r["tasks"])
	}
	if n := wrScreenCount(t, c, task["link"].(string)); n != 0 {
		t.Fatalf("the transactions screen still shows %d", n)
	}
	// It comes back as soon as there is something to do again.
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "15", "description": "Bus"})
	r = wrGet(t, c)
	if task = wrTask(r, "uncategorized_transactions"); task["count"] != 1.0 || task["status"] != "open" {
		t.Fatalf("again: %v", task)
	}

	// "Not this week": still listed with its live count, not counted as open.
	skip := func(code, ws string) *apitest.Response {
		return wrDo(t, c, http.MethodPost, "/weekly-review/tasks/"+code+"/skip", map[string]any{"week_start": ws})
	}
	r = skip("uncategorized_transactions", week).Expect(t, http.StatusOK).Data()
	if task = wrTask(r, "uncategorized_transactions"); task["status"] != "skipped" || task["count"] != 1.0 || r["open_tasks"] != 0.0 || r["skipped_tasks"] != 1.0 {
		t.Fatalf("skipped: %v", r)
	}
	skip("uncategorized_transactions", week).Expect(t, http.StatusOK) // again: no change
	if sum := wrDo(t, c, http.MethodGet, "/weekly-review/summary", nil).Expect(t, http.StatusOK).Data(); sum["open_tasks"] != 0.0 {
		t.Fatalf("summary while skipped = %v", sum)
	}
	if wrTask(wrGet(t, c), "uncategorized_transactions")["status"] != "skipped" {
		t.Fatal("the skip is kept for the week")
	}
	// Nothing to do, an unknown task, another week.
	if r := skip("goals_behind", week); r.Status != http.StatusConflict || detail(t, r)["code"] != "task_nothing_to_do" {
		t.Fatalf("skip without anything to do: %s", r.Raw)
	}
	if r := skip("not_a_task", week); r.Status != http.StatusNotFound || r.ErrorCode() != "NOT_FOUND" {
		t.Fatalf("unknown task: %s", r.Raw)
	}
	stale := mustDate(t, week).AddDate(0, 0, -7).Format(day)
	if r := skip("uncategorized_transactions", stale); r.Status != http.StatusConflict || detail(t, r)["code"] != "review_week_changed" {
		t.Fatalf("stale week: %s", r.Raw)
	}
	r = wrDo(t, c, http.MethodPost, "/weekly-review/tasks/uncategorized_transactions/unskip", map[string]any{"week_start": week}).Expect(t, http.StatusOK).Data()
	if task = wrTask(r, "uncategorized_transactions"); task["status"] != "open" || r["open_tasks"] != 1.0 {
		t.Fatalf("unskipped: %v", r)
	}
	// Marks belong to the week: last week's skip does not carry over.
	s.Env.ExecWorker(t, `update weekly_review_task_marks set skipped_at = now() where week_start = $1::date`, week)
	s.Env.ExecWorker(t, `update weekly_review_task_marks set week_start = week_start - 7 where week_start = $1::date`, week)
	if task = wrTask(wrGet(t, c), "uncategorized_transactions"); task["status"] != "open" {
		t.Fatalf("a skip from last week carried over: %v", task)
	}
}

func mustDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(day, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// wrInsertFinished stores a finished review for the week starting on start
// (as an earlier week would have been finished).
func wrInsertFinished(t *testing.T, s *apitest.Server, uid string, start time.Time) {
	t.Helper()
	s.Env.ExecWorker(t, `insert into weekly_reviews (user_id, week_start, week_end, week_starts_on, timezone, finished_at)
		values ($1, $2::date, $2::date + 6, extract(dow from $2::date)::smallint, 'Asia/Kolkata', $2::date + 3)`, uid, start.Format(day))
}

// TestWeeklyReviewFinishStreakAndNotes: finishing is idempotent and once
// per week; the snapshot is kept; the streak counts weeks finished in a
// row, resets after a missed week, and survives a week-start change; the
// note is the only thing that changes (versioned).
func TestWeeklyReviewFinishStreakAndNotes(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "reviewfinish", nil)
	c := owner.c
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "40", "description": "Tea"})
	r := wrGet(t, c)
	week := wrWeekStart(r)
	ws := mustDate(t, week)
	if st := ttMap(r["streak"]); st["weeks"] != 0.0 || st["finished_this_week"] != false || st["longest"] != 0.0 {
		t.Fatalf("streak before finishing = %v", st)
	}

	finish := func(body map[string]any, k string) *apitest.Response {
		if k == "" {
			return wrDo(t, c, http.MethodPost, "/weekly-review/finish", body)
		}
		return wrDo(t, c, http.MethodPost, "/weekly-review/finish", body, "Idempotency-Key", k)
	}
	finish(map[string]any{"week_start": week}, "").Expect(t, http.StatusUnprocessableEntity) // Idempotency-Key required
	gfField(t, finish(map[string]any{"week_start": week, "note": "card 4111 1111 1111 1111"}, key()), "body.note")
	gfField(t, finish(map[string]any{"week_start": week, "note": strings.Repeat("a", 1001)}, key()), "body.note")
	if r := finish(map[string]any{"week_start": ws.AddDate(0, 0, -7).Format(day)}, key()); r.Status != http.StatusConflict ||
		detail(t, r)["code"] != "review_week_changed" {
		t.Fatalf("finishing last week: %s", r.Raw)
	}
	k := key()
	body := map[string]any{"week_start": week, "note": "  Sorted the receipts.  "}
	rec := finish(body, k).Expect(t, http.StatusCreated).Data()
	id := rec["id"].(string)
	if rec["note"] != "Sorted the receipts." || rec["version"] != 1.0 || ttMap(rec["week"])["start"] != week || ttMap(rec["counts_for_week"])["start"] != week ||
		rec["open_tasks"] != 1.0 || len(fcList(rec["tasks"])) != 1 || ttMap(fcList(rec["tasks"])[0])["code"] != "uncategorized_transactions" {
		t.Fatalf("finished = %v", rec)
	}
	if again := finish(body, k).Expect(t, http.StatusCreated); again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != id {
		t.Fatalf("replay = %s", again.Raw)
	}
	if r := finish(map[string]any{"week_start": week}, key()); r.Status != http.StatusConflict || detail(t, r)["code"] != "week_already_reviewed" {
		t.Fatalf("second finish: %s", r.Raw)
	}
	r = wrGet(t, c)
	if r["status"] != "finished" || ttMap(r["finished_review"])["id"] != id || ttMap(r["streak"])["weeks"] != 1.0 || ttMap(r["streak"])["finished_this_week"] != true {
		t.Fatalf("after finishing = %v %v", r["status"], r["streak"])
	}
	// The snapshot never changes, even when the live count does.
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "15", "description": "Bus"})
	got := wrDo(t, c, http.MethodGet, "/weekly-review/history/"+id, nil).Expect(t, http.StatusOK).Data()
	if ttMap(fcList(got["tasks"])[0])["count"] != 1.0 || got["numbers"] == nil {
		t.Fatalf("snapshot = %v", got)
	}

	// Earlier weeks finished in a row make a streak; a missed week resets it.
	wrInsertFinished(t, s, owner.id, ws.AddDate(0, 0, -7))
	wrInsertFinished(t, s, owner.id, ws.AddDate(0, 0, -14))
	wrInsertFinished(t, s, owner.id, ws.AddDate(0, 0, -28)) // -21 missed
	st := ttMap(wrGet(t, c)["streak"])
	if st["weeks"] != 3.0 || st["since"] != ws.AddDate(0, 0, -14).Format(day) || st["longest"] != 3.0 {
		t.Fatalf("streak = %v", st)
	}
	// History: newest week first, paged.
	if n := wrPaged(t, c, "/weekly-review/history?limit=2"); n != 4 {
		t.Fatalf("history lists %d", n)
	}
	first := wrDo(t, c, http.MethodGet, "/weekly-review/history?limit=2", nil).Expect(t, http.StatusOK).List()
	if ttMap(first[0])["id"] != id || ttMap(first[0])["has_note"] != true || ttMap(first[1])["week_start"] != ws.AddDate(0, 0, -7).Format(day) {
		t.Fatalf("history = %v", first)
	}

	// The note is versioned and the only part that changes.
	note := func(b map[string]any) *apitest.Response {
		return wrDo(t, c, http.MethodPatch, "/weekly-review/history/"+id, b)
	}
	if r := note(map[string]any{"note": "x", "version": 9}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale note: %s", r.Raw)
	}
	gfField(t, note(map[string]any{"note": "PIN 4321 otp 998877", "version": 1}), "body.note")
	upd := note(map[string]any{"note": "Line one\nLine two", "version": 1}).Expect(t, http.StatusOK).Data()
	if upd["note"] != "Line one\nLine two" || upd["version"] != 2.0 || upd["note_updated_at"] == nil || ttMap(upd["week"])["start"] != week {
		t.Fatalf("note = %v", upd)
	}
	if upd = note(map[string]any{"note": "", "version": 2}).Expect(t, http.StatusOK).Data(); upd["note"] != nil || upd["version"] != 3.0 {
		t.Fatalf("cleared note = %v", upd)
	}

	// A week-start change: the Monday weeks count for the Sunday weeks that
	// share at least four days with them, so the run continues.
	if ws.Weekday() != time.Monday {
		t.Fatalf("the default week start is Monday, got %v", ws.Weekday())
	}
	wrDo(t, c, http.MethodPatch, "/me/preferences", map[string]any{"week_start": 0}).Expect(t, http.StatusOK)
	r = wrGet(t, c)
	today := mustDate(t, r["today"].(string))
	sunday := mustDate(t, wrWeekStart(r))
	if sunday.Weekday() != time.Sunday || today.Before(sunday) || today.After(sunday.AddDate(0, 0, 6)) {
		t.Fatalf("Sunday week = %v (today %v)", wrWeekStart(r), today)
	}
	st = ttMap(r["streak"])
	// This Monday week counts for the Sunday week the day before it starts,
	// which is the current one unless today is the Sunday at its end.
	thisWeekCounts := today.Weekday() != time.Sunday
	if st["weeks"] != 3.0 || st["finished_this_week"] != thisWeekCounts {
		t.Fatalf("streak after the change = %v (today %v)", st, today.Weekday())
	}
	rec = wrDo(t, c, http.MethodGet, "/weekly-review/history/"+id, nil).Expect(t, http.StatusOK).Data()
	if ttMap(rec["week"])["start"] != week || ttMap(rec["week"])["week_starts_on"] != "monday" ||
		ttMap(rec["counts_for_week"])["start"] != ws.AddDate(0, 0, -1).Format(day) {
		t.Fatalf("record after the change = %v", rec)
	}
	fr := finish(map[string]any{"week_start": wrWeekStart(r)}, key())
	if thisWeekCounts {
		if fr.Status != http.StatusConflict || detail(t, fr)["code"] != "week_already_reviewed" {
			t.Fatalf("finishing the Sunday week already counted: %s", fr.Raw)
		}
	} else {
		fr.Expect(t, http.StatusCreated)
		if st = ttMap(wrGet(t, c)["streak"]); st["weeks"] != 4.0 || st["finished_this_week"] != true {
			t.Fatalf("streak after finishing the Sunday week = %v", st)
		}
	}
}

// TestWeeklyReviewWeekInNumbers: spending and income against the week
// before per currency match the analytics cash flow for the same dates;
// the three largest categories and the largest transaction are shown.
func TestWeeklyReviewWeekInNumbers(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "reviewnumbers"))
	r0 := wrGet(t, c)
	ws := mustDate(t, wrWeekStart(r0))
	today := mustDate(t, r0["today"].(string))
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "Dollars", "account_type": "bank", "currency": "USD", "opening_balance": "1000"})["id"].(string)
	cat := func(k string) string { return categoryKey(t, c, k) }
	in := today.Format(day)
	prev := ws.AddDate(0, 0, -3).Format(day)
	for _, x := range []map[string]any{
		{"type": "expense", "account_id": bank, "amount": "1200", "local_date": in, "category_id": cat("groceries"), "description": "Big shop"},
		{"type": "expense", "account_id": bank, "amount": "300", "local_date": in, "category_id": cat("transport")},
		{"type": "expense", "account_id": bank, "amount": "200", "local_date": in, "category_id": cat("entertainment")},
		{"type": "expense", "account_id": bank, "amount": "100", "local_date": in, "category_id": cat("healthcare")},
		{"type": "income", "account_id": bank, "amount": "5000", "local_date": in, "category_id": cat("salary")},
		{"type": "expense", "account_id": bank, "amount": "900", "local_date": prev, "category_id": cat("groceries")},
		{"type": "expense", "account_id": usd, "amount": "12.50", "local_date": in, "category_id": cat("transport")},
	} {
		createTx(t, c, x)
	}
	n := ttMap(wrGet(t, c)["numbers"])
	if n["from"] != ws.Format(day) || n["previous_to"] != ws.AddDate(0, 0, -1).Format(day) || len(fcList(n["note_codes"])) != 4 {
		t.Fatalf("numbers window = %v", n)
	}
	cf := wrDo(t, c, http.MethodGet, "/analytics/cash-flow?from="+ws.Format(day)+"&to="+ws.AddDate(0, 0, 6).Format(day), nil).Expect(t, http.StatusOK).Data()
	byCur := func(list any) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range fcList(list) {
			out[ttMap(x)["currency"].(string)] = ttMap(x)
		}
		return out
	}
	cur, before := byCur(cf["totals"]), byCur(cf["previous_period"])
	cs := byCur(n["currencies"])
	if len(cs) != 2 {
		t.Fatalf("currencies = %v", n["currencies"])
	}
	for code, x := range cs {
		if fcMinor(x["spending"]) != fcMinor(cur[code]["net_expense"]) || fcMinor(x["income"]) != fcMinor(cur[code]["income"]) {
			t.Fatalf("%s this week %v vs cash flow %v", code, x, cur[code])
		}
		prevSpend := int64(0)
		if b, ok := before[code]; ok {
			prevSpend = fcMinor(b["net_expense"])
		}
		if fcMinor(x["previous_spending"]) != prevSpend || fcMinor(x["spending_change"]) != fcMinor(x["spending"])-prevSpend {
			t.Fatalf("%s week before %v vs %d", code, x, prevSpend)
		}
	}
	inr := cs["INR"]
	if fcMinor(inr["spending"]) != 180000 || fcMinor(inr["previous_spending"]) != 90000 || fcMinor(inr["income"]) != 500000 {
		t.Fatalf("INR = %v", inr)
	}
	tops := fcList(inr["top_categories"])
	if len(tops) != 3 || fcMinor(ttMap(tops[0])["amount"]) != 120000 || fcMinor(ttMap(tops[2])["amount"]) != 20000 ||
		!strings.HasPrefix(ttMap(tops[0])["link"].(string), "/transactions?") {
		t.Fatalf("top categories = %v", tops)
	}
	if l := ttMap(inr["largest_transaction"]); fcMinor(l["amount"]) != 120000 || l["description"] != "Big shop" ||
		!strings.HasPrefix(l["link"].(string), "/transactions/") {
		t.Fatalf("largest = %v", l)
	}
	if fcMinor(ttMap(cs["USD"]["largest_transaction"])["amount"]) != 1250 {
		t.Fatalf("USD = %v", cs["USD"])
	}
}

// TestWeeklyReviewReminderOncePerWeekWithoutCounts: off by default; on the
// chosen weekday at or after the chosen time it is sent once for the week,
// never for a finished week, with no counts or names.
func TestWeeklyReviewReminderOncePerWeekWithoutCounts(t *testing.T) {
	s := apitest.New(t, nil)
	ctx := context.Background()
	ist, _ := time.LoadLocation("Asia/Kolkata")
	wd := strings.ToLower(time.Now().In(ist).Weekday().String())
	other := strings.ToLower(time.Now().In(ist).AddDate(0, 0, 2).Weekday().String())

	on, _ := s.Login(t, s.Register(t, "remindon"))
	off, _ := s.Login(t, s.Register(t, "remindoff"))
	done, _ := s.Login(t, s.Register(t, "reminddone"))
	later, _ := s.Login(t, s.Register(t, "remindlater"))

	st := wrDo(t, on, http.MethodGet, "/weekly-review/settings", nil).Expect(t, http.StatusOK).Data()
	if st["reminder_enabled"] != false || st["version"] != 0.0 || st["reminder_time"] != "18:00" || st["timezone"] != "Asia/Kolkata" {
		t.Fatalf("default settings = %v", st)
	}
	save := func(c *apitest.Client, b map[string]any) *apitest.Response {
		return wrDo(t, c, http.MethodPut, "/weekly-review/settings", b)
	}
	gfField(t, save(on, map[string]any{"reminder_enabled": true, "reminder_weekday": wd, "reminder_time": "09:10", "version": 0}), "body.reminder_time")
	gfField(t, save(on, map[string]any{"reminder_enabled": true, "reminder_weekday": wd, "reminder_time": "24:00", "version": 0}), "body.reminder_time")
	st = save(on, map[string]any{"reminder_enabled": true, "reminder_weekday": wd, "reminder_time": "00:00", "version": 0}).Expect(t, http.StatusOK).Data()
	if st["version"] != 1.0 || st["reminder_weekday"] != wd {
		t.Fatalf("saved = %v", st)
	}
	if r := save(on, map[string]any{"reminder_enabled": true, "reminder_weekday": wd, "reminder_time": "00:00", "version": 0}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale settings: %s", r.Raw)
	}
	save(done, map[string]any{"reminder_enabled": true, "reminder_weekday": wd, "reminder_time": "00:00", "version": 0}).Expect(t, http.StatusOK)
	save(later, map[string]any{"reminder_enabled": true, "reminder_weekday": other, "reminder_time": "00:00", "version": 0}).Expect(t, http.StatusOK)
	wrDo(t, done, http.MethodPost, "/weekly-review/finish", map[string]any{"week_start": wrWeekStart(wrGet(t, done))}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated)

	sent, err := s.WorkerSvcs.WeeklyReview.Reminders(ctx)
	if err != nil || sent != 1 {
		t.Fatalf("first run sent %d (%v)", sent, err)
	}
	if sent, err = s.WorkerSvcs.WeeklyReview.Reminders(ctx); err != nil || sent != 0 {
		t.Fatalf("second run sent %d (%v)", sent, err)
	}
	for c, want := range map[*apitest.Client]int{on: 1, off: 0, done: 0, later: 0} {
		if n := notificationsOf(t, c, "weekly_review", "review_ready"); n != want {
			t.Fatalf("reminders = %d, want %d", n, want)
		}
	}
	list := wrDo(t, on, http.MethodGet, "/notifications?category=weekly_review", nil).Expect(t, http.StatusOK).List()
	nt := ttMap(list[0])
	digits := regexp.MustCompile(`[0-9]`)
	if nt["title"] != "Your weekly review is ready" || digits.MatchString(nt["title"].(string)+nt["body"].(string)) || nt["deep_link"] != "/review" {
		t.Fatalf("notification = %v", nt)
	}
	// Turning the category off is a notification preference like any other.
	prefs := wrDo(t, on, http.MethodGet, "/notifications/preferences", nil)
	if prefs.Status == http.StatusOK && !strings.Contains(string(prefs.Raw), "weekly_review") {
		t.Fatalf("notification preferences do not list weekly_review: %s", prefs.Raw)
	}
}

// TestWeeklyReviewPrivacyExportAndDeletion: another person's review answers
// 404 on every operation; reviews, notes, task marks and settings are in
// the data export and removed with the account.
func TestWeeklyReviewPrivacyExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "reviewexport", nil)
	c := owner.c
	stranger, _ := s.Login(t, s.Register(t, "reviewstranger"))
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "40", "description": "Tea"})
	week := wrWeekStart(wrGet(t, c))
	wrDo(t, c, http.MethodPost, "/weekly-review/tasks/uncategorized_transactions/skip", map[string]any{"week_start": week}).Expect(t, http.StatusOK)
	rec := wrDo(t, c, http.MethodPost, "/weekly-review/finish", map[string]any{"week_start": week, "note": "Export me please"}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()
	id := rec["id"].(string)
	wrDo(t, c, http.MethodPut, "/weekly-review/settings", map[string]any{"reminder_enabled": true, "reminder_weekday": "sunday", "reminder_time": "18:30",
		"version": 0}).Expect(t, http.StatusOK)

	for _, r := range []*apitest.Response{
		wrDo(t, stranger, http.MethodGet, "/weekly-review/history/"+id, nil),
		wrDo(t, stranger, http.MethodPatch, "/weekly-review/history/"+id, map[string]any{"note": "mine now", "version": 1}),
	} {
		if r.Status != http.StatusNotFound || r.ErrorCode() != "NOT_FOUND" {
			t.Fatalf("another person's review: %d %s", r.Status, r.Raw)
		}
	}
	if l := wrDo(t, stranger, http.MethodGet, "/weekly-review/history", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("reviews leaked: %v", l)
	}
	if r := wrGet(t, stranger); r["status"] != "open" || ttMap(r["streak"])["weeks"] != 0.0 || len(fcList(r["tasks"])) != 0 {
		t.Fatalf("the stranger's review = %v", r)
	}

	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := wrDo(t, c, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	doneExp := wrDo(t, c, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := wrDo(t, c, http.MethodGet, "/files/"+doneExp["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
	raw := ownDownload(t, s, acc["url"].(string))
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, zf := range zr.File {
		rc, _ := zf.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[zf.Name] = string(b)
	}
	for name, want := range map[string]string{"weekly_reviews.json": "Export me please", "weekly_review_task_marks.json": "uncategorized_transactions",
		"weekly_review_settings.json": "reminder_minute"} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.200q (want %q)", name, got, want)
		}
	}
	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, owner.id)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"weekly_reviews", "weekly_review_task_marks", "weekly_review_settings"} {
		if n := workerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, owner.id); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}
