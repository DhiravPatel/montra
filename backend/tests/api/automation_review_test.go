package api_test

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"montra/backend/internal/platform/tracing"
	"montra/backend/internal/testutil/apitest"
)

// Automation Rules review (docs/WAVE3_FEATURES.md §5, ADR-058): the cost
// the rules add to creating transactions, by hand and in a large import.

// dbSpans counts database statements among the recorded spans.
func dbSpans(exp *tracetest.InMemoryExporter) int {
	n := 0
	for _, sp := range exp.GetSpans() {
		for _, p := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "WITH", "OTHER"} {
			if strings.HasPrefix(sp.Name, p) {
				n++
				break
			}
		}
	}
	return n
}

// autoBusyRules gives c ten enabled rules that read categories, merchants,
// tags and groups but match nothing in the statement, and one that tags
// every expense, so each new transaction pays the full planning cost.
func autoBusyRules(t *testing.T, c *apitest.Client) {
	t.Helper()
	food := cashCategory(t, c, "food_dining")
	tag := autoTag(t, c, "Seen")
	for i := 0; i < 10; i++ {
		autoRule(t, c, map[string]any{"name": fmt.Sprintf("Never %d", i), "conditions": []any{autoCond("description", "contains", "text",
			fmt.Sprintf("zz-no-such-shop-%d", i))}, "actions": []any{autoAct("set_category", "ref_id", food), autoAct("add_tags", "tag_ids", []string{tag})}})
	}
	autoRule(t, c, map[string]any{"name": "Tag expenses", "conditions": []any{autoCond("type", "is", "value", "expense")},
		"actions": []any{autoAct("add_tags", "tag_ids", []string{tag})}})
}

func statementCSV(rows int, prefix string) []byte {
	var b strings.Builder
	b.WriteString("Txn Date,Narration,Ref No,Withdrawal Amt,Deposit Amt,Closing Balance\n")
	bal := int64(10_000_000)
	start := time.Now().AddDate(0, 0, -60)
	for i := 0; i < rows; i++ {
		amt := int64(100 + i)
		bal -= amt
		fmt.Fprintf(&b, "%s,%s SHOP %d,,%d.00,,%d.00\n", ddmmyyyy(start.AddDate(0, 0, i%60)), prefix, i, amt, bal)
	}
	return []byte(b.String())
}

// importAll imports every row of a statement and returns how many
// database statements the confirm and its jobs ran.
func importAll(t *testing.T, s *apitest.Server, c *apitest.Client, exp *tracetest.InMemoryExporter, acct string, csv []byte) (int, time.Duration) {
	t.Helper()
	b := startImport(t, s, c, acct, csv)
	exp.Reset()
	began := time.Now()
	c.Do(t, http.MethodPost, "/imports/"+b["id"].(string)+"/confirm", map[string]any{"version": b["version"]}, "Idempotency-Key", key()).
		Expect(t, http.StatusAccepted)
	for i := 0; i < 50; i++ {
		s.RunJobs(t)
		if st := batch(t, c, b["id"].(string))["status"]; st != "processing" && st != "confirmed" {
			break
		}
	}
	took := time.Since(began)
	if got := batch(t, c, b["id"].(string)); got["imported_count"] != got["total_rows"] {
		t.Fatalf("import = %v of %v (%v)", got["imported_count"], got["total_rows"], got["status"])
	}
	return dbSpans(exp), took
}

func TestAutomationCreateAndImportCost(t *testing.T) {
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()), sdktrace.WithSpanProcessor(sdktrace.NewSimpleSpanProcessor(exp)))
	restore := tracing.Install(tp)
	defer restore()

	s := apitest.New(t, nil)
	plain, _ := s.Login(t, s.Register(t, "autocostplain"))
	busy, _ := s.Login(t, s.Register(t, "autocostbusy"))
	newAcct := func(c *apitest.Client) string {
		return createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR"})["id"].(string)
	}
	plainAcct, busyAcct := newAcct(plain), newAcct(busy)
	autoBusyRules(t, busy)

	create := func(c *apitest.Client, acct string) int {
		exp.Reset()
		createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "120", "description": "Corner shop"})
		return dbSpans(exp)
	}
	create(plain, plainAcct) // warm caches (user settings, statements)
	create(busy, busyAcct)
	base, withRules := create(plain, plainAcct), create(busy, busyAcct)
	t.Logf("POST /transactions: %d statements without rules, %d with 11 rules (one matches)", base, withRules)
	// Before the review: +10 (env read per create and a second
	// transaction.updated event); now the matched rule's own writes.
	if withRules-base > 9 {
		t.Errorf("rules add %d statements to a create, want at most 9", withRules-base)
	}

	const rows = 1000
	baseImp, baseTook := importAll(t, s, plain, exp, plainAcct, statementCSV(rows, "PLAIN"))
	busyImp, busyTook := importAll(t, s, busy, exp, busyAcct, statementCSV(rows, "BUSY"))
	perRow := float64(busyImp-baseImp) / rows
	t.Logf("import of %d rows: %d statements in %v without rules, %d in %v with 11 rules (%.1f extra per row)", rows, baseImp, baseTook,
		busyImp, busyTook, perRow)
	// Before the review: 14.2 extra per row (the rules' records read for
	// every row, and a transaction.updated event per changed row that
	// queued rollup, budget, reconciliation and Think Twice jobs again).
	if perRow > 8 {
		t.Errorf("rules add %.1f statements per imported row, want at most 8", perRow)
	}
}

// "Mark reimbursable" reaches Reimbursement Claims: a rule marks a new
// expense for a payer (source rule), a mark the person chose by hand is
// kept, income is passed over, and undo removes exactly the rule's mark.
func TestAutomationMarksReimbursableForClaims(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "autoclaims"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000",
		"opening_date": time.Now().AddDate(0, -1, 0).Format(day)})["id"].(string)
	list := c.Do(t, http.MethodGet, "/automation/rules", nil).Expect(t, http.StatusOK).Data()
	for _, a := range list["unavailable_actions"].([]any) {
		if a == "mark_reimbursable" {
			t.Fatal("mark_reimbursable must be available once Reimbursement Claims is wired in")
		}
	}
	rule := autoRule(t, c, map[string]any{"name": "Client meals", "match_mode": "any", "conditions": []any{
		autoCond("description", "contains", "text", "client"), autoCond("description", "starts_with", "text", "acme")},
		"actions": []any{autoAct("mark_reimbursable", "text", "Acme Corp")}})
	if rule["actions"].([]any)[0].(map[string]any)["available"] != true {
		t.Fatalf("action = %v", rule["actions"])
	}
	reimbursables := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, x := range c.Do(t, http.MethodGet, "/claims/reimbursables", nil).Expect(t, http.StatusOK).List() {
			m := x.(map[string]any)
			out[m["transaction_id"].(string)] = m
		}
		return out
	}
	lunch := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "1450", "description": "Client lunch"})["id"].(string)
	got := reimbursables()[lunch]
	if got == nil || got["payer_name"] != "Acme Corp" || got["source"] != "rule" || got["status"] != "unclaimed" {
		t.Fatalf("the rule must mark the expense for a claim: %v", reimbursables())
	}
	h := autoHistory(t, c, lunch)
	if len(h) != 1 || h[0]["changes"].([]any)[0].(map[string]any)["field"] != "reimbursable" {
		t.Fatalf("history = %v", h)
	}
	// Income is not an expense: nothing is marked and nothing fails.
	inc := createTx(t, c, map[string]any{"type": "income", "account_id": acct, "amount": "900", "description": "Acme refund of client fee"})["id"].(string)
	if reimbursables()[inc] != nil {
		t.Fatal("income must never be marked reimbursable")
	}
	// A payer chosen by hand is kept by an apply-to-past run.
	taxi := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "300", "description": "Taxi"})["id"].(string)
	c.Do(t, http.MethodPost, "/claims/reimbursables", map[string]any{"transaction_ids": []string{taxi}, "payer_name": "Globex"}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPatch, "/transactions/"+taxi, map[string]any{"version": autoTx(t, c, taxi)["version"], "description": "Taxi to client"}).
		Expect(t, http.StatusOK)
	run := autoRun(t, s, c, rule, cashDay(5), cashDay(0))
	if run["status"] != "completed" {
		t.Fatalf("run = %v", run)
	}
	if m := reimbursables()[taxi]; m == nil || m["payer_name"] != "Globex" {
		t.Fatalf("a payer chosen by hand must be kept: %v", m)
	}
	// Undo removes the rule's mark and only that.
	c.Do(t, http.MethodPost, "/automation/transactions/"+lunch+"/undo", map[string]any{}).Expect(t, http.StatusOK)
	after := reimbursables()
	if after[lunch] != nil || after[taxi] == nil {
		t.Fatalf("after undo = %v", after)
	}
	// The rule's mark is a real claims mark: the expense goes into a claim
	// for its payer, and an undo then leaves it (the claim owns it now).
	dinner := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "2200", "description": "Client dinner"})["id"].(string)
	m := reimbursables()[dinner]
	if m == nil || m["payer_name"] != "Acme Corp" {
		t.Fatalf("dinner = %v", m)
	}
	cl := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Client meals", "payer_id": m["payer_id"], "currency": "INR",
		"items": []any{map[string]any{"transaction_id": dinner}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	if items := cl["items"].([]any); len(items) != 1 || items[0].(map[string]any)["transaction_id"] != dinner {
		t.Fatalf("claim = %v", cl)
	}
	u := c.Do(t, http.MethodPost, "/automation/transactions/"+dinner+"/undo", map[string]any{}).Expect(t, http.StatusOK).Data()
	if u["undone"] != float64(0) || u["skipped"] != float64(1) {
		t.Fatalf("undo of a claimed mark = %v", u)
	}
	ch := u["history"].([]any)[0].(map[string]any)["changes"].([]any)[0].(map[string]any)
	inClaim := false
	for _, x := range c.Do(t, http.MethodGet, "/claims/reimbursables?status=in_claim", nil).Expect(t, http.StatusOK).List() {
		inClaim = inClaim || x.(map[string]any)["transaction_id"] == dinner
	}
	if ch["undo_skipped_reason"] != "unavailable" || !inClaim {
		t.Fatalf("claimed mark after undo = %v (in claim %v)", ch, inClaim)
	}
}

// Apply-to-past runs and their undo are one at a time per person, even
// when the requests race.
func TestAutomationRunsAndUndoAreSerialized(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "autoserial"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR"})["id"].(string)
	tag := autoTag(t, c, "Seen")
	for i := 0; i < 3; i++ {
		createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "50", "local_date": cashDay(i), "description": "Kiosk"})
	}
	var runs []map[string]any
	for i := 0; i < 2; i++ {
		r := autoRule(t, c, map[string]any{"name": fmt.Sprintf("Kiosk %d", i), "conditions": []any{autoCond("description", "equals", "text", "kiosk")},
			"actions": []any{autoAct("add_tags", "tag_ids", []string{tag})}})
		runs = append(runs, autoRun(t, s, c, r, cashDay(10), cashDay(0)))
	}
	results := make(chan int, 2)
	for _, r := range runs {
		go func(r map[string]any) {
			results <- c.Do(t, http.MethodPost, "/automation/runs/"+r["id"].(string)+"/undo", map[string]any{"version": r["version"]}).Status
		}(r)
	}
	got := []int{<-results, <-results}
	sort.Ints(got)
	if got[0] != http.StatusAccepted || got[1] != http.StatusConflict {
		t.Fatalf("two undos at once = %v, want one accepted and one run_in_progress", got)
	}
	s.RunJobs(t)
}

// Rollups (internal/analytics/rollups.go) stay equal to the live ledger
// when rules change categories: on new transactions (whose change rides on
// the transaction.created event), through an apply-to-past run and its
// undo.
func TestAutomationKeepsRollupsEqualToLive(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "autorollup"))
	uid := userIDOf(t, c)
	c.Do(t, http.MethodPatch, "/me/preferences", map[string]any{"week_start": 0}).Expect(t, http.StatusOK)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000",
		"opening_date": "2025-12-01"})["id"].(string)
	food, groceries := cashCategory(t, c, "food_dining"), cashCategory(t, c, "groceries")
	inc := createTx(t, c, map[string]any{"type": "income", "account_id": bank, "amount": "50000", "local_date": "2026-01-02", "description": "Salary"})
	exp := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "640", "local_date": "2026-01-05", "description": "Swiggy order",
		"category_id": groceries})
	for m := 1; m <= 10; m++ {
		r9Clone(t, s, inc["id"].(string), fmt.Sprintf("2026-%02d-02", m), int64(4000000+m*10000))
		r9Clone(t, s, exp["id"].(string), fmt.Sprintf("2026-%02d-12", m), int64(60000+m*1500))
		r9Clone(t, s, exp["id"].(string), fmt.Sprintf("2026-%02d-25", m), int64(20000+m*700))
	}
	long := "from=2026-01-01&to=2026-10-31"
	paths := []string{"/analytics/cash-flow?" + long, "/analytics/cash-flow?" + long + "&granularity=month", "/analytics/expenses?" + long,
		"/analytics/income?" + long, "/dashboard/summary?" + long}
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, c, uid, paths)

	rule := autoRule(t, c, map[string]any{"name": "Swiggy is food", "overwrite_manual": true,
		"conditions": []any{autoCond("description", "contains", "text", "swiggy")}, "actions": []any{autoAct("set_category", "ref_id", food)}})
	live := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": "410", "local_date": "2026-06-14", "description": "Swiggy lunch"})
	if autoCategoryOf(autoTx(t, c, live["id"].(string))) != food {
		t.Fatal("the rule must recategorize the new expense")
	}
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, c, uid, paths)

	run := autoRun(t, s, c, rule, "2026-01-01", "2026-10-31")
	if run["status"] != "completed" || run["changed"].(float64) < 20 {
		t.Fatalf("run = %v", run)
	}
	s.RunJobs(t)
	r10RollupMatchesLive(t, s, c, uid, paths)
	if n := workerCount(t, s, `select count(*) from transactions where user_id = $1 and description = 'Swiggy order' and category_id = $2`, uid, food); n < 20 {
		t.Fatalf("recategorized = %d", n)
	}

	c.Do(t, http.MethodPost, "/automation/runs/"+run["id"].(string)+"/undo", map[string]any{"version": run["version"]}).Expect(t, http.StatusAccepted)
	s.RunJobs(t)
	undone := c.Do(t, http.MethodGet, "/automation/runs/"+run["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if undone["undo_status"] != "completed" || undone["undone"] != run["changed"] {
		t.Fatalf("undo = %v (run changed %v)", undone, run["changed"])
	}
	if n := workerCount(t, s, `select count(*) from transactions where user_id = $1 and description = 'Swiggy order' and category_id = $2`, uid, food); n != 0 {
		t.Fatalf("still recategorized after undo = %d", n)
	}
	r10RollupMatchesLive(t, s, c, uid, paths)
}

// Apply-to-past progress and cancel: a queued run cancels at once; a
// running one stops after its current batch and can still be undone; a
// full run reports every transaction it read, in batches.
func TestAutomationRunProgressAndCancel(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "autocancel")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR"})["id"].(string)
	s.Env.ExecWorker(t, `insert into transactions (user_id, account_id, type, direction, amount_minor, currency, occurred_at, local_date, timezone, description)
		select $1, $2, 'expense', 'outflow', 100 + g, 'INR', now(), current_date - (g % 20), 'Asia/Kolkata', 'Kiosk' from generate_series(1, 450) g`, uid, acct)
	tag := autoTag(t, c, "Kiosk")
	rule := autoRule(t, c, map[string]any{"name": "Kiosk", "conditions": []any{autoCond("description", "equals", "text", "kiosk")},
		"actions": []any{autoAct("add_tags", "tag_ids", []string{tag})}})
	start := func() map[string]any {
		return c.Do(t, http.MethodPost, "/automation/rules/"+rule["id"].(string)+"/runs", map[string]any{"from": cashDay(30), "to": cashDay(0),
			"version": rule["version"]}, "Idempotency-Key", key()).Expect(t, http.StatusAccepted).Data()
	}
	get := func(id string) map[string]any {
		return c.Do(t, http.MethodGet, "/automation/runs/"+id, nil).Expect(t, http.StatusOK).Data()
	}
	// Queued: cancelled at once, nothing read.
	q := start()
	if q["total"] != float64(450) || q["status"] != "queued" {
		t.Fatalf("queued run = %v", q)
	}
	busy := c.Do(t, http.MethodPost, "/automation/rules/"+rule["id"].(string)+"/runs", map[string]any{"from": cashDay(30), "to": cashDay(0), "version": rule["version"]},
		"Idempotency-Key", key())
	if busy.Status != http.StatusConflict || !strings.Contains(string(busy.Raw), "run_in_progress") {
		t.Fatalf("second run while one is queued = %s", busy.Raw)
	}
	cq := c.Do(t, http.MethodPost, "/automation/runs/"+q["id"].(string)+"/cancel", map[string]any{"version": q["version"]}).Expect(t, http.StatusOK).Data()
	if cq["status"] != "cancelled" {
		t.Fatalf("cancelled queued run = %v", cq)
	}
	s.RunJobs(t)
	if g := get(q["id"].(string)); g["status"] != "cancelled" || g["processed"] != float64(0) {
		t.Fatalf("a cancelled queued run must not run: %v", g)
	}
	// Running: the cancel is recorded and the job stops at the next batch
	// boundary (it checks before each batch of 200).
	r := start()
	s.Env.ExecWorker(t, `update automation_runs set status = 'running', started_at = now() where id = $1`, r["id"])
	r = get(r["id"].(string))
	cr := c.Do(t, http.MethodPost, "/automation/runs/"+r["id"].(string)+"/cancel", map[string]any{"version": r["version"]}).Expect(t, http.StatusOK).Data()
	if cr["status"] != "running" {
		t.Fatalf("a running run finishes its batch first: %v", cr)
	}
	s.RunJobs(t)
	g := get(r["id"].(string))
	if g["status"] != "cancelled" || g["processed"] != float64(0) {
		t.Fatalf("cancelled running run = %v", g)
	}
	c.Do(t, http.MethodPost, "/automation/runs/"+r["id"].(string)+"/undo", map[string]any{"version": g["version"]}).Expect(t, http.StatusAccepted)
	s.RunJobs(t)
	if u := get(r["id"].(string)); u["undo_status"] != "completed" {
		t.Fatalf("undo of a cancelled run = %v", u)
	}
	// A full run reads all 450 in batches of 200 and changes each once.
	done := autoRun(t, s, c, rule, cashDay(30), cashDay(0))
	if done["status"] != "completed" || done["processed"] != float64(450) || done["matched"] != float64(450) || done["changed"] != float64(450) {
		t.Fatalf("full run = %v", done)
	}
}

// Cash Drawer records its own envelope choice with the transaction it
// creates (a spend from an envelope): the rules run after it, see it as
// the person's choice and keep it, and the spend never fails because a
// rule chose an envelope first.
func TestAutomationKeepsCashDrawerSpendEnvelope(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "autocashspend"))
	cash := createAccount(t, c, map[string]any{"name": "Wallet", "account_type": "cash", "currency": "INR", "opening_balance": "2000"})["id"].(string)
	newEnv := func(name string) map[string]any {
		e := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelopes", map[string]any{"name": name, "color": "#FFFFFF"},
			"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
		c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/envelope-moves", map[string]any{"to_envelope_id": e["id"], "amount": "500"},
			"Idempotency-Key", key()).Expect(t, http.StatusCreated)
		return e
	}
	milk, house := newEnv("Milk"), newEnv("House")
	autoRule(t, c, map[string]any{"name": "Milk envelope", "conditions": []any{autoCond("description", "contains", "text", "milk")},
		"actions": []any{autoAct("assign_envelope", "ref_id", milk["id"])}})
	spent := c.Do(t, http.MethodPost, "/cash-drawer/accounts/"+cash+"/expenses", map[string]any{"amount": "40", "description": "Milk for guests",
		"envelope": map[string]any{"mode": "envelope", "envelope_id": house["id"]}}, "Idempotency-Key", key())
	if spent.Status != http.StatusCreated {
		t.Fatalf("a spend from an envelope must not fail because of a rule: %s", spent.Raw)
	}
	board := cashBoard(t, c, cash)
	if e := cashEnvelope(board, "House"); e["balance"].(map[string]any)["amount"] != "460.00" {
		t.Fatalf("the person's envelope must be kept: %v", board)
	}
	if e := cashEnvelope(board, "Milk"); e["balance"].(map[string]any)["amount"] != "500.00" {
		t.Fatalf("the rule must not move the spend: %v", board)
	}
	h := autoHistory(t, c, spent.Data()["transaction_id"].(string))
	if len(h) != 0 {
		t.Fatalf("the rule changed nothing, so it has no history: %v", h)
	}
	// A forgotten item recorded while resolving a count of one envelope
	// stays in that envelope.
	ec := cashCount(t, c, cash, map[string]any{"envelope_id": house["id"], "lines": cashLines("note", "200", 2)})
	res := c.Do(t, http.MethodPost, "/cash-drawer/counts/"+ec["id"].(string)+"/resolve", map[string]any{"version": ec["version"], "remainder": "unexplained",
		"items": []map[string]any{{"type": "expense", "amount": "30", "note": "Milk for tea"}}}, "Idempotency-Key", key())
	if res.Status != http.StatusOK {
		t.Fatalf("resolving a count with a forgotten item a rule matches must not fail: %s", res.Raw)
	}
	board = cashBoard(t, c, cash)
	if money(cashEnvelope(board, "House"), "balance") != "400.00" || money(cashEnvelope(board, "Milk"), "balance") != "500.00" {
		t.Fatalf("after the count = %v", board)
	}
}
