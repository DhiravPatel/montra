package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/cards"
	"montra/backend/internal/testutil/apitest"
)

// Credit Card Manager (docs/WAVE3_FEATURES.md §2, ADR-061). The card's
// statement day is 15 and its due day 5, and the API's clock is fixed
// (in the user's time zone, Asia/Kolkata), so every boundary is exact.

func cardClock(t *testing.T, s *apitest.Server, y int, m time.Month, d int) {
	t.Helper()
	at := time.Date(y, m, d, 9, 0, 0, 0, ttIST(t))
	s.Svcs.Cards.Now = func() time.Time { return at }
}

func cardGet(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/cards/"+id, nil).Expect(t, http.StatusOK).Data()
}

func cardSetup(t *testing.T, c *apitest.Client, name string, extra map[string]any) string {
	t.Helper()
	body := map[string]any{"name": name, "account_type": "credit_card", "currency": "INR", "opening_date": "2026-01-01",
		"statement_day": 15, "payment_due_day": 5, "credit_limit": "100000"}
	for k, v := range extra {
		body[k] = v
	}
	id := createAccount(t, c, body)["id"].(string)
	c.Do(t, http.MethodPost, "/cards", map[string]any{"account_id": id}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	return id
}

func cardPay(t *testing.T, c *apitest.Client, from, card, amount, date string) {
	t.Helper()
	c.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": from, "to_account_id": card, "amount": amount,
		"local_date": date}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
}

func cardSpend(t *testing.T, c *apitest.Client, card, typ, amount, date string) string {
	t.Helper()
	return createTx(t, c, map[string]any{"type": typ, "account_id": card, "amount": amount, "local_date": date})["id"].(string)
}

func cardLast(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return cardGet(t, c, id)["last_statement"].(map[string]any)
}

func cardCode(t *testing.T, r *apitest.Response, status int, code string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("expected HTTP %d (%s), got %d: %s", status, code, r.Status, r.Raw)
	}
	if code == "" {
		return
	}
	if strings.ToUpper(code) == code {
		if r.ErrorCode() != code {
			t.Fatalf("expected %q, got %q: %s", code, r.ErrorCode(), r.Raw)
		}
		return
	}
	if got, _ := convDetail(t, r); got != code {
		t.Fatalf("expected %q, got %q / %q: %s", code, got, r.ErrorCode(), r.Raw)
	}
}

// Cycle totals equal their listed transactions and never count payments;
// a recorded statement's difference is shown with the transactions on
// each side; statuses follow the rules at every boundary; statements are
// versioned with history; interest-free days; utilization.
func TestCardCycleTotalsStatementsAndStatus(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cards"))
	bank := createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "500000",
		"opening_date": "2026-01-01"})["id"].(string)
	cardClock(t, s, 2026, time.August, 20)

	// The account exists before it is managed; managing it is idempotent.
	acct := createAccount(t, c, map[string]any{"name": "Regalia", "account_type": "credit_card", "currency": "INR", "opening_date": "2026-01-01",
		"credit_limit": "100000", "masked_number": "4321"})["id"].(string)
	ov := c.Do(t, http.MethodGet, "/cards", nil).Expect(t, http.StatusOK).Data()
	if len(ov["available_accounts"].([]any)) != 1 || len(ov["cards"].([]any)) != 0 || ov["emi_available"] != true || ov["max_cards"].(float64) != 30 {
		t.Fatalf("overview %v", ov)
	}
	cardCode(t, c.Do(t, http.MethodPost, "/cards", map[string]any{"account_id": acct}, "Idempotency-Key", key()), http.StatusUnprocessableEntity,
		"card_cycle_days_missing")
	cardCode(t, c.Do(t, http.MethodPost, "/cards", map[string]any{"account_id": bank, "statement_day": 15, "payment_due_day": 5},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "card_account_not_credit_card")
	cardCode(t, c.Do(t, http.MethodPost, "/cards", map[string]any{"account_id": acct, "statement_day": 15, "payment_due_day": 5,
		"last4": "4111111111111111"}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "")
	k := key()
	body := map[string]any{"account_id": acct, "statement_day": 15, "payment_due_day": 5}
	first := c.Do(t, http.MethodPost, "/cards", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	again := c.Do(t, http.MethodPost, "/cards", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || first["id"] != acct || first["last4"] != "4321" {
		t.Fatalf("manage %v", first)
	}
	// Today 20 Aug: the open cycle is 16 Aug-15 Sep (due 5 Oct); spending
	// today is interest-free for 46 days.
	if f := first["interest_free"].(map[string]any); f["pay_by"] != "2026-10-05" || f["days"].(float64) != 46 {
		t.Fatalf("interest free %v", f)
	}

	// The closed cycle 16 Jul-15 Aug: spends on both boundary days, a
	// refund, and a payment (never spend). Outside it: 15 Jul and 16 Aug.
	cardSpend(t, c, acct, "expense", "12000", "2026-07-16")
	cardSpend(t, c, acct, "expense", "3000.50", "2026-08-15")
	refund := cardSpend(t, c, acct, "refund", "1500", "2026-08-01")
	cardSpend(t, c, acct, "expense", "999", "2026-07-15")
	late := cardSpend(t, c, acct, "expense", "700", "2026-08-16")
	cardPay(t, c, bank, acct, "5000", "2026-08-01")

	d := cardGet(t, c, acct)
	last := d["last_statement"].(map[string]any)
	if last["statement_date"] != "2026-08-15" || last["cycle_start"] != "2026-07-16" || last["status"] != "not_recorded" ||
		last["estimated"] != true || money(last, "estimate_amount") != "13500.50" || last["minimum_due"] != nil || last["due_date"] != "2026-09-05" {
		t.Fatalf("estimate %v", last)
	}
	mt := last["montra"].(map[string]any)
	if money(mt, "spends") != "15000.50" || money(mt, "credits") != "1500.00" || money(mt, "total") != "13500.50" ||
		money(mt, "payments") != "5000.00" || mt["count"].(float64) != 3 {
		t.Fatalf("montra totals %v", mt)
	}
	cur := d["current_cycle"].(map[string]any)
	if cur["start"] != "2026-08-16" || cur["end"] != "2026-09-15" || money(cur["unbilled"].(map[string]any), "total") != "700.00" {
		t.Fatalf("current cycle %v", cur)
	}

	// The cycle total equals the sum of its listed transactions; payments
	// are listed apart and count 0.
	cmp := c.Do(t, http.MethodGet, "/cards/"+acct+"/cycles/2026-08-15", nil).Expect(t, http.StatusOK).Data()
	var sum int64
	for _, x := range cmp["in_cycle"].([]any) {
		tx := x.(map[string]any)
		if tx["kind"] == "payment" {
			t.Fatalf("payment listed as spend: %v", tx)
		}
		sum += minorOf(tx, "counted")
	}
	if sum != 1350050 || len(cmp["in_cycle"].([]any)) != 3 {
		t.Fatalf("Σ listed %d (%d listed)", sum, len(cmp["in_cycle"].([]any)))
	}
	pays := cmp["payments"].([]any)
	if len(pays) != 1 || pays[0].(map[string]any)["kind"] != "payment" || minorOf(pays[0].(map[string]any), "counted") != 0 {
		t.Fatalf("payments %v", pays)
	}
	if !strings.Contains(strings.Join(anyStrings(cmp["explanation"]), ","), "not_recorded") {
		t.Fatalf("explanation %v", cmp["explanation"])
	}
	cardCode(t, c.Do(t, http.MethodGet, "/cards/"+acct+"/cycles/2026-08-14", nil), http.StatusUnprocessableEntity, "card_not_statement_date")

	// Recording the statement: rules first, then idempotent, then unique.
	stmt := func(date, amount, min, due string) map[string]any {
		return map[string]any{"statement_date": date, "statement_amount": amount, "minimum_due": min, "due_date": due}
	}
	post := func(b map[string]any) *apitest.Response {
		return c.Do(t, http.MethodPost, "/cards/"+acct+"/statements", b, "Idempotency-Key", key())
	}
	cardCode(t, post(stmt("2026-08-14", "1", "1", "2026-09-05")), http.StatusUnprocessableEntity, "card_not_statement_date")
	cardCode(t, post(stmt("2026-09-15", "1", "1", "2026-10-05")), http.StatusUnprocessableEntity, "card_statement_in_future")
	cardCode(t, post(stmt("2026-08-15", "100", "101", "2026-09-05")), http.StatusUnprocessableEntity, "card_minimum_above_amount")
	cardCode(t, post(stmt("2026-08-15", "100", "10", "2026-08-15")), http.StatusUnprocessableEntity, "card_due_date_invalid")
	// The bank also billed the 15 Jul purchase: 999 more than Montra.
	sk := key()
	rec := stmt("2026-08-15", "14499.50", "725", "2026-09-05")
	rec["reward_points"] = 120
	c.Do(t, http.MethodPost, "/cards/"+acct+"/statements", rec, "Idempotency-Key", sk).Expect(t, http.StatusCreated)
	if r := c.Do(t, http.MethodPost, "/cards/"+acct+"/statements", rec, "Idempotency-Key", sk).Expect(t, http.StatusCreated); r.Headers.Get("Idempotent-Replayed") != "true" {
		t.Fatal("statement replay")
	}
	cardCode(t, post(rec), http.StatusConflict, "card_statement_exists")

	last = cardLast(t, c, acct)
	if last["recorded"] != true || last["estimated"] != false || money(last, "difference") != "999.00" || last["status"] != "unpaid" ||
		money(last, "minimum_due") != "725.00" || last["reward_points"].(float64) != 120 {
		t.Fatalf("recorded %v", last)
	}
	// The difference is shown with the transactions on each side.
	cmp = c.Do(t, http.MethodGet, "/cards/"+acct+"/cycles/2026-08-15", nil).Expect(t, http.StatusOK).Data()
	before, after := cmp["before_start"].([]any), cmp["after_end"].([]any)
	if len(before) != 1 || before[0].(map[string]any)["local_date"] != "2026-07-15" || before[0].(map[string]any)["explains_difference"] != true {
		t.Fatalf("before start %v", before)
	}
	if len(after) != 1 || after[0].(map[string]any)["id"] != late || after[0].(map[string]any)["explains_difference"] != false {
		t.Fatalf("after end %v", after)
	}
	if ex := strings.Join(anyStrings(cmp["explanation"]), ","); ex != "difference_shown,boundary_transaction_matches" {
		t.Fatalf("explanation %s", ex)
	}

	// Status boundaries (payments after 15 Aug through the 5 Sep due date).
	// The 1 Aug payment was before the statement: unpaid.
	cardPay(t, c, bank, acct, "500", "2026-08-18")
	if st := cardLast(t, c, acct)["status"]; st != "partially_paid" {
		t.Fatalf("500 paid: %v", st)
	}
	cardClock(t, s, 2026, time.September, 5) // the due date itself is not past it
	if st := cardLast(t, c, acct)["status"]; st != "partially_paid" {
		t.Fatalf("on the due date: %v", st)
	}
	cardClock(t, s, 2026, time.September, 6)
	if st := cardLast(t, c, acct)["status"]; st != "overdue" {
		t.Fatalf("the day after: %v", st)
	}
	cardPay(t, c, bank, acct, "225", "2026-09-05") // exactly the minimum by the due date
	if st := cardLast(t, c, acct)["status"]; st != "minimum_paid" {
		t.Fatalf("minimum paid: %v", st)
	}
	cardPay(t, c, bank, acct, "20000", "2026-09-06") // late: shown apart, status stays; nothing remains
	last = cardLast(t, c, acct)
	if last["status"] != "minimum_paid" || money(last, "paid_after_due") != "20000.00" || money(last, "paid_on_time") != "725.00" ||
		money(last, "remaining") != "0.00" {
		t.Fatalf("late payment %v", last)
	}

	// Versioned edits keep history; a stale version is 409.
	sid := last["statement_id"].(string)
	ver := last["version"]
	c.Do(t, http.MethodPatch, "/cards/"+acct+"/statements/"+sid, map[string]any{"version": ver, "minimum_due": "726"}).Expect(t, http.StatusOK)
	cardCode(t, c.Do(t, http.MethodPatch, "/cards/"+acct+"/statements/"+sid, map[string]any{"version": ver, "minimum_due": "1"}),
		http.StatusConflict, "VERSION_CONFLICT")
	// 725 on time < 726 after the due date, but the late 20,000 reaches the
	// minimum: paid late, not overdue forever.
	if st := cardLast(t, c, acct)["status"]; st != "paid_late" {
		t.Fatalf("one short of the minimum, then paid late: %v", st)
	}
	last = cardLast(t, c, acct)
	c.Do(t, http.MethodPatch, "/cards/"+acct+"/statements/"+sid, map[string]any{"version": last["version"], "statement_amount": "725",
		"minimum_due": "100"}).Expect(t, http.StatusOK)
	if st := cardLast(t, c, acct)["status"]; st != "paid_in_full" { // exactly the statement amount
		t.Fatalf("paid in full: %v", st)
	}
	h := c.Do(t, http.MethodGet, "/cards/"+acct+"/statements/"+sid+"/history", nil).Expect(t, http.StatusOK).Data()
	revs := h["revisions"].([]any)
	if len(revs) != 3 || revs[0].(map[string]any)["change"] != "edited" || revs[2].(map[string]any)["change"] != "recorded" ||
		money(revs[2].(map[string]any), "statement_amount") != "14499.50" {
		t.Fatalf("history %v", revs)
	}
	// Voiding keeps history and brings the estimate back.
	last = cardLast(t, c, acct)
	c.Do(t, http.MethodPost, "/cards/"+acct+"/statements/"+sid+"/void", map[string]any{"version": last["version"]}).Expect(t, http.StatusOK)
	d = cardGet(t, c, acct)
	if d["last_statement"].(map[string]any)["status"] != "not_recorded" || len(d["voided_statements"].([]any)) != 1 {
		t.Fatalf("after void %v", d["last_statement"])
	}
	h = c.Do(t, http.MethodGet, "/cards/"+acct+"/statements/"+sid+"/history", nil).Expect(t, http.StatusOK).Data()
	if h["voided"] != true || len(h["revisions"].([]any)) != 4 {
		t.Fatalf("void history %v", h)
	}

	// Fees: a new late fee is an expense on the card; an existing charge
	// can be tagged once; a refund cannot.
	balBefore := minorOf(cardGet(t, c, acct), "balance")
	c.Do(t, http.MethodPost, "/cards/"+acct+"/fees", map[string]any{"kind": "late_fee", "amount": "500", "local_date": "2026-09-06"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/cards/"+acct+"/fees", map[string]any{"kind": "gst", "transaction_id": late}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated)
	cardCode(t, c.Do(t, http.MethodPost, "/cards/"+acct+"/fees", map[string]any{"kind": "gst", "transaction_id": late}, "Idempotency-Key", key()),
		http.StatusConflict, "card_fee_exists")
	cardCode(t, c.Do(t, http.MethodPost, "/cards/"+acct+"/fees", map[string]any{"kind": "other", "transaction_id": refund}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "card_fee_not_spend")
	cardCode(t, c.Do(t, http.MethodPost, "/cards/"+acct+"/fees", map[string]any{"kind": "other", "amount": "10",
		"description": "card 4111 1111 1111 1111"}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "")
	d = cardGet(t, c, acct)
	if got := minorOf(d, "balance"); got != balBefore-50000 {
		t.Fatalf("a new fee moved the balance by %d", got-balBefore)
	}
	fees := d["fees"].([]any)
	if len(fees) != 1 || fees[0].(map[string]any)["statement_date"] != "2026-09-15" || money(fees[0].(map[string]any), "total") != "1200.00" ||
		len(fees[0].(map[string]any)["by_kind"].([]any)) != 2 {
		t.Fatalf("fees %v", fees)
	}

	// Calendar kinds card_statement and card_due; search by label.
	cal := c.Do(t, http.MethodGet, "/calendar?from=2026-09-01&to=2026-10-31", nil).Expect(t, http.StatusOK).List()
	kinds := map[string]string{}
	for _, x := range cal {
		it := x.(map[string]any)
		if it["entity_type"] == "credit_card" {
			kinds[it["kind"].(string)+"@"+it["date"].(string)] = it["status"].(string)
		}
	}
	if kinds["card_due@2026-09-05"] != "expected" || kinds["card_statement@2026-09-15"] != "expected" || kinds["card_due@2026-10-05"] != "expected" {
		t.Fatalf("calendar %v", kinds)
	}
	sr := c.Do(t, http.MethodGet, "/search?q=Regal&scope=cards", nil).Expect(t, http.StatusOK).Data()
	if hits := sr["cards"].([]any); len(hits) != 1 || hits[0].(map[string]any)["id"] != acct || hits[0].(map[string]any)["last4"] != "4321" {
		t.Fatalf("search %v", sr["cards"])
	}
	sum2 := c.Do(t, http.MethodGet, "/cards/summary", nil).Expect(t, http.StatusOK).Data()
	if sum2["count"].(float64) != 1 || sum2["to_record"].(float64) != 1 {
		t.Fatalf("summary %v", sum2)
	}
}

func anyStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

// Utilization is outstanding ÷ limit, with the note strictly above 30 %.
func TestCardUtilizationNoteAboveThirtyPercent(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cardutil"))
	cardClock(t, s, 2026, time.August, 20)
	id := cardSetup(t, c, "Millennia", map[string]any{"opening_balance": "-30000"})
	u := cardGet(t, c, id)["utilization"].(map[string]any)
	if u["basis_points"].(float64) != 3000 || u["percent"] != "30" || u["above_note"] != false || money(u, "outstanding") != "30000.00" {
		t.Fatalf("exactly 30 %%: %v", u)
	}
	ver := cardGet(t, c, id)["version"]
	c.Do(t, http.MethodPatch, "/cards/"+id, map[string]any{"version": ver, "credit_limit": "99999.99"}).Expect(t, http.StatusOK)
	u = cardGet(t, c, id)["utilization"].(map[string]any)
	if u["basis_points"].(float64) != 3000 || u["above_note"] != true {
		t.Fatalf("just above 30 %%: %v", u)
	}
	d := cardGet(t, c, id)
	cardCode(t, c.Do(t, http.MethodPatch, "/cards/"+id, map[string]any{"version": d["version"], "credit_limit": "0"}), http.StatusUnprocessableEntity, "")
	cardCode(t, c.Do(t, http.MethodPatch, "/cards/"+id, map[string]any{"version": d["version"], "min_due_percent": "5"}), http.StatusUnprocessableEntity,
		"card_min_due_rule_incomplete")
	d = c.Do(t, http.MethodPatch, "/cards/"+id, map[string]any{"version": d["version"], "apr": "42", "min_due_percent": "5", "min_due_floor": "200",
		"remind_due": false}).Expect(t, http.StatusOK).Data()
	if d["apr"] != "42" || d["min_due_percent"] != "5" || money(d, "min_due_floor") != "200.00" || d["reminders"].(map[string]any)["due"] != false {
		t.Fatalf("settings %v", d)
	}
	// The planner source reads the same terms.
	var rc []cards.RevolvingCard
	uid := uuid.MustParse(userIDOf(t, c))
	if err := s.Env.App.WithUserReadTx(context.Background(), uid, func(tx pgx.Tx) error {
		var err error
		rc, err = cards.RevolvingCardsInTx(context.Background(), tx, uid)
		return err
	}); err != nil || len(rc) != 1 || rc[0].OwedMinor != 3000000 || *rc[0].APRPPM != 420000 || rc[0].MinDue.PercentBP != 500 || rc[0].MinDue.FloorMinor != 20000 {
		t.Fatalf("revolving %+v (%v)", rc, err)
	}
	cardCode(t, c.Do(t, http.MethodPatch, "/cards/"+id, map[string]any{"version": ver, "apr": "1"}), http.StatusConflict, "VERSION_CONFLICT")
}

// fakeEMI is the test's CardEMICreator: it records each call and creates
// a minimal loan row in the caller's transaction.
type fakeEMI struct {
	mu    sync.Mutex
	calls []cards.CardEMIRequest
}

func (f *fakeEMI) CreateCardEMIInTx(ctx context.Context, tx pgx.Tx, r cards.CardEMIRequest) (uuid.UUID, error) {
	f.mu.Lock()
	f.calls = append(f.calls, r)
	f.mu.Unlock()
	id := uuid.New()
	_, err := tx.Exec(ctx, `insert into loans (id, user_id, account_id, lender_label, loan_type, currency, principal_minor, annual_rate_ppm,
		start_on, first_due_on, emi_day, tenure_months) values ($1,$2,$3,$4,'no_cost_emi',$5,$6,$7,$8,$9,$10,$11)`,
		id, r.UserID, r.AccountID, r.Label, r.Currency, r.Principal, r.AnnualRatePPM, r.StartOn, r.FirstDueOn, r.EMIDay, r.TenureMonths)
	return id, err
}

// Without the hook: 503 FEATURE_NOT_CONFIGURED. With it: exactly one
// call and one linked loan per purchase, idempotent, and no balance moves.
func TestCardEMIHook(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cardemi"))
	cardClock(t, s, 2026, time.August, 20)
	id := cardSetup(t, c, "Amazon Pay", nil)
	buy := cardSpend(t, c, id, "expense", "60000", "2026-08-16")
	refund := cardSpend(t, c, id, "refund", "100", "2026-08-17")
	body := map[string]any{"transaction_id": buy, "kind": "no_cost", "tenure_months": 6}
	wired := s.Svcs.Cards.EMI
	t.Cleanup(func() { s.Svcs.Cards.EMI = wired })
	s.Svcs.Cards.EMI = nil
	cardCode(t, c.Do(t, http.MethodPost, "/cards/"+id+"/emis", body, "Idempotency-Key", key()), http.StatusServiceUnavailable, "FEATURE_NOT_CONFIGURED")
	if cardGet(t, c, id)["emi_available"] != false {
		t.Fatal("emi_available without the hook")
	}

	hook := &fakeEMI{}
	s.Svcs.Cards.EMI = hook
	balances := loanBalances(t, c)
	k := key()
	d := c.Do(t, http.MethodPost, "/cards/"+id+"/emis", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/cards/"+id+"/emis", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	cardCode(t, c.Do(t, http.MethodPost, "/cards/"+id+"/emis", body, "Idempotency-Key", key()), http.StatusConflict, "card_emi_exists")
	cardCode(t, c.Do(t, http.MethodPost, "/cards/"+id+"/emis", map[string]any{"transaction_id": refund, "kind": "no_cost", "tenure_months": 3},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "card_emi_not_purchase")
	other := cardSpend(t, c, id, "expense", "100", "2026-08-18")
	cardCode(t, c.Do(t, http.MethodPost, "/cards/"+id+"/emis", map[string]any{"transaction_id": other, "kind": "no_cost", "tenure_months": 3,
		"annual_rate": "14"}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "card_emi_rate_not_allowed")
	if len(hook.calls) != 1 {
		t.Fatalf("hook called %d times", len(hook.calls))
	}
	r := hook.calls[0]
	if r.Principal != 6000000 || r.Kind != cards.EMINoCost || r.TenureMonths != 6 || r.EMIDay != 5 || r.AnnualRatePPM != 0 ||
		r.StartOn.Format(day) != "2026-08-16" || r.FirstDueOn.Format(day) != "2026-10-05" || r.Label != "Amazon Pay" || r.TransactionID.String() != buy {
		t.Fatalf("request %+v", r)
	}
	emis := d["emis"].([]any)
	if len(emis) != 1 || emis[0].(map[string]any)["loan_id"] == nil || emis[0].(map[string]any)["transaction_id"] != buy {
		t.Fatalf("emis %v", emis)
	}
	if n := workerCount(t, s, `select count(*) from loans where account_id = $1`, id); n != 1 {
		t.Fatalf("%d loans", n)
	}
	after := loanBalances(t, c)
	for acct, b := range balances {
		if acct != id && after[acct] != b {
			t.Fatalf("balance of %s moved", acct)
		}
	}
	// The card moved only by the 100 spend added after the snapshot (-59,900 then).
	if after[id] != "-60000.00" {
		t.Fatalf("card balance %s", after[id])
	}
}

// Reminders: statement ready to record, due in 3 days and overdue, each
// once per cycle with the exact safe texts and an ID-only deep link.
func TestCardRemindersSentOnce(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cardremind"))
	cardClock(t, s, 2026, time.August, 17)
	id := cardSetup(t, c, "HDFC Infinia", nil)
	cardSpend(t, c, id, "expense", "1000", "2026-08-01")
	ist := ttIST(t)
	run := func(y int, m time.Month, d int) {
		t.Helper()
		at := time.Date(y, m, d, 9, 0, 0, 0, ist)
		s.WorkerSvcs.Cards.Now = func() time.Time { return at }
		for i := 0; i < 2; i++ {
			if err := s.WorkerSvcs.Cards.Reminders(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		s.RunJobs(t)
	}
	notes := func() map[string]int {
		out := map[string]int{}
		for _, n := range c.Do(t, http.MethodGet, "/notifications?limit=100", nil).Expect(t, http.StatusOK).List() {
			m := n.(map[string]any)
			ev, _ := m["event_type"].(string)
			if !strings.HasPrefix(ev, "card_") {
				continue
			}
			out[ev]++
			want := map[string]string{"card_due_soon": "A card payment is due in 3 days.", "card_statement_ready": "A card statement is ready to record.",
				"card_overdue": "A card payment is overdue."}[ev]
			text := m["title"].(string) + m["body"].(string)
			if m["title"] != want || m["category"] != "cards" || m["deep_link"] != "/cards/"+id || strings.Contains(text, "HDFC") || strings.Contains(text, "1000") {
				t.Fatalf("notification %v", m)
			}
		}
		return out
	}
	run(2026, time.August, 17)
	run(2026, time.August, 18)
	if n := notes(); n["card_statement_ready"] != 1 || n["card_due_soon"] != 0 {
		t.Fatalf("statement ready %v", n)
	}
	c.Do(t, http.MethodPost, "/cards/"+id+"/statements", map[string]any{"statement_date": "2026-08-15", "statement_amount": "1000",
		"minimum_due": "100", "due_date": "2026-09-05"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	run(2026, time.September, 2)
	run(2026, time.September, 2)
	if n := notes(); n["card_due_soon"] != 1 || n["card_overdue"] != 0 {
		t.Fatalf("due soon %v", n)
	}
	run(2026, time.September, 6)
	run(2026, time.September, 7)
	if n := notes(); n["card_overdue"] != 1 || n["card_statement_ready"] != 1 || n["card_due_soon"] != 1 {
		t.Fatalf("overdue %v", n)
	}
	if n := workerCount(t, s, `select count(*) from card_reminders where account_id = $1`, id); n != 3 {
		t.Fatalf("markers %d", n)
	}
}

// Fair use (30 cards), everyone else gets 404 on every route, the data
// export and account deletion.
func TestCardCapsPrivacyExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "cardcap")
	c, _ := s.Login(t, addr)
	other, _ := s.Login(t, s.Register(t, "cardsnoop"))
	uid := userID(t, s, addr)
	cardClock(t, s, 2026, time.August, 20)
	s.Env.ExecWorker(t, `with a as (insert into financial_accounts (user_id, name, account_type, currency, opening_date, statement_day,
		payment_due_day) select $1, 'Old card ' || g, 'credit_card', 'INR', '2026-01-01', 15, 5 from generate_series(1, 29) g returning id)
		insert into credit_cards (account_id, user_id) select id, $1 from a`, uid)
	id := cardSetup(t, c, "Thirtieth", nil)
	extra := createAccount(t, c, map[string]any{"name": "Thirty-first", "account_type": "credit_card", "currency": "INR",
		"statement_day": 15, "payment_due_day": 5})["id"].(string)
	cardCode(t, c.Do(t, http.MethodPost, "/cards", map[string]any{"account_id": extra}, "Idempotency-Key", key()), http.StatusUnprocessableEntity,
		"record_limit_reached")
	if l := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); l["max_cards"].(float64) != 30 {
		t.Fatalf("limits %v", l["max_cards"])
	}
	d := cardGet(t, c, id)
	c.Do(t, http.MethodPost, "/cards/"+id+"/archive", map[string]any{"version": d["version"]}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/cards", map[string]any{"account_id": extra}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	cardCode(t, c.Do(t, http.MethodPost, "/cards/"+id+"/unarchive", map[string]any{"version": cardGet(t, c, id)["version"]}),
		http.StatusUnprocessableEntity, "record_limit_reached")

	// Records for the export, then 404 for everyone else.
	buy := cardSpend(t, c, extra, "expense", "250", "2026-08-01")
	c.Do(t, http.MethodPost, "/cards/"+extra+"/statements", map[string]any{"statement_date": "2026-08-15", "statement_amount": "250",
		"minimum_due": "25", "due_date": "2026-09-05"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/cards/"+extra+"/fees", map[string]any{"kind": "annual_fee", "transaction_id": buy}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated)
	dx := cardGet(t, c, extra)
	sid := dx["last_statement"].(map[string]any)["statement_id"].(string)
	fid := dx["fees"].([]any)[0].(map[string]any)["fees"].([]any)[0].(map[string]any)["id"].(string)
	s.Svcs.Cards.EMI = &fakeEMI{}
	v := dx["version"]
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/cards/" + extra, nil},
		{http.MethodPatch, "/cards/" + extra, map[string]any{"version": v, "apr": "1"}},
		{http.MethodPost, "/cards/" + extra + "/archive", map[string]any{"version": v}},
		{http.MethodPost, "/cards/" + extra + "/unarchive", map[string]any{"version": v}},
		{http.MethodGet, "/cards/" + extra + "/cycles/2026-08-15", nil},
		{http.MethodPost, "/cards/" + extra + "/statements", map[string]any{"statement_date": "2026-07-15", "statement_amount": "1", "minimum_due": "1",
			"due_date": "2026-08-05"}},
		{http.MethodPatch, "/cards/" + extra + "/statements/" + sid, map[string]any{"version": 1, "minimum_due": "1"}},
		{http.MethodPost, "/cards/" + extra + "/statements/" + sid + "/void", map[string]any{"version": 1}},
		{http.MethodGet, "/cards/" + extra + "/statements/" + sid + "/history", nil},
		{http.MethodPost, "/cards/" + extra + "/fees", map[string]any{"kind": "other", "amount": "1"}},
		{http.MethodDelete, "/cards/" + extra + "/fees/" + fid + "?version=1", nil},
		{http.MethodPost, "/cards/" + extra + "/emis", map[string]any{"transaction_id": buy, "kind": "no_cost", "tenure_months": 3}},
		{http.MethodPost, "/cards", map[string]any{"account_id": extra}},
	} {
		if got := other.Do(t, r.method, r.path, r.body, "Idempotency-Key", key()); got.Status != http.StatusNotFound {
			t.Fatalf("%s %s by someone else: %d %s", r.method, r.path, got.Status, got.Raw)
		}
	}
	if ov := other.Do(t, http.MethodGet, "/cards", nil).Expect(t, http.StatusOK).Data(); len(ov["cards"].([]any)) != 0 || len(ov["available_accounts"].([]any)) != 0 {
		t.Fatalf("someone else's overview %v", ov)
	}
	if sr := other.Do(t, http.MethodGet, "/search?q=Thirty&scope=cards", nil).Expect(t, http.StatusOK).Data(); len(sr["cards"].([]any)) != 0 {
		t.Fatal("someone else found the card")
	}
	// Removing a fee tag keeps it as history.
	c.Do(t, http.MethodDelete, "/cards/"+extra+"/fees/"+fid+"?version="+itoaF(cardGet(t, c, extra)["version"]), nil).Expect(t, http.StatusOK)
	if len(cardGet(t, c, extra)["fees"].([]any)) != 0 || workerCount(t, s, `select count(*) from card_fees where id = $1 and removed_at is not null`, fid) != 1 {
		t.Fatal("fee tag not kept as history")
	}

	// The export carries every card record.
	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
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
	for name, want := range map[string]string{"credit_cards.json": extra, "card_statements.json": sid, "card_statement_revisions.json": "recorded",
		"card_fees.json": "annual_fee"} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.200q (want %q)", name, got, want)
		}
	}
	for _, name := range []string{"card_emis.json", "card_reminders.json"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("export has no %s", name)
		}
	}

	// Account deletion removes every card record.
	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"credit_cards", "card_statements", "card_statement_revisions", "card_fees", "card_emis", "card_reminders"} {
		if n := ownWorkerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, uid); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}

func itoaF(v any) string { return strconv.FormatInt(int64(v.(float64)), 10) }
