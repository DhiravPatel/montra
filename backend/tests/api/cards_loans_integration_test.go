package api_test

import (
	"net/http"
	"testing"
	"time"

	"montra/backend/internal/testutil/apitest"
)

// Credit Card Manager ↔ Loans & EMI Planner (docs/WAVE3_FEATURES.md §2.2,
// §1.2 and §9; ADR-059, ADR-061), through the real wiring in internal/app:
// a card EMI creates exactly one Loans loan linked to the purchase and
// moves no balance; the card EMI endpoint refuses what Loans would refuse
// with its own codes; loan detail shows the purchase; the debt-free
// planner never counts a card EMI twice and lists managed and unmanaged
// cards once each; Year in Review reads the card finance charges.

func cardsLoansClock(t *testing.T, s *apitest.Server) {
	t.Helper()
	at := time.Date(2026, time.August, 20, 9, 0, 0, 0, ttIST(t))
	s.Svcs.Cards.Now = func() time.Time { return at }
	s.Svcs.Loans.Now = func() time.Time { return at }
}

func cardEMIPost(t *testing.T, c *apitest.Client, card string, body map[string]any) *apitest.Response {
	t.Helper()
	return c.Do(t, http.MethodPost, "/cards/"+card+"/emis", body, "Idempotency-Key", key())
}

func TestCardEMICreatesOneLinkedLoan(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cardloan"))
	cardsLoansClock(t, s)
	createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "500000",
		"opening_date": "2026-01-01"})
	card := cardSetup(t, c, "Regalia", nil) // statement day 15, due day 5
	if cardGet(t, c, card)["emi_available"] != true {
		t.Fatal("card EMIs are wired: emi_available must be true")
	}
	buy := cardSpend(t, c, card, "expense", "60000", "2026-08-16") // billed 15 Sep, due 5 Oct
	cardSpend(t, c, card, "expense", "10000", "2026-08-17")

	// Refusals, each with its own code, before anything is created.
	r := cardEMIPost(t, c, card, map[string]any{"transaction_id": buy, "kind": "no_cost", "tenure_months": 61})
	cardCode(t, r, http.StatusUnprocessableEntity, "card_emi_tenure_too_long")
	if _, p := convDetail(t, r); p["max"] != "60" {
		t.Fatalf("tenure params %v", p)
	}
	for _, first := range []string{"2026-08-16", "2027-08-17"} { // not after the purchase; more than a year after it
		cardCode(t, cardEMIPost(t, c, card, map[string]any{"transaction_id": buy, "kind": "standard", "annual_rate": "15", "tenure_months": 12,
			"first_due_on": first}), http.StatusUnprocessableEntity, "card_emi_first_due_invalid")
	}
	if n := workerCount(t, s, `select count(*) from loans where account_id = $1`, card); n != 0 {
		t.Fatalf("%d loans after refusals", n)
	}

	// A standard EMI of 120 months is allowed; 12 here. No balance moves.
	balances := loanBalances(t, c)
	k := key()
	body := map[string]any{"transaction_id": buy, "kind": "standard", "annual_rate": "15", "tenure_months": 12, "processing_fee": "199"}
	d := c.Do(t, http.MethodPost, "/cards/"+card+"/emis", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/cards/"+card+"/emis", body, "Idempotency-Key", k).Expect(t, http.StatusCreated) // replay
	cardCode(t, cardEMIPost(t, c, card, body), http.StatusConflict, "card_emi_exists")
	if n := workerCount(t, s, `select count(*) from loans where account_id = $1`, card); n != 1 {
		t.Fatalf("%d loans for one card EMI", n)
	}
	after := loanBalances(t, c)
	for acct, b := range balances {
		if after[acct] != b {
			t.Fatalf("balance of %s moved: %s → %s", acct, b, after[acct])
		}
	}
	emis := d["emis"].([]any)
	loanID, _ := emis[0].(map[string]any)["loan_id"].(string)
	if len(emis) != 1 || loanID == "" {
		t.Fatalf("emis %v", emis)
	}

	// The loan: the card's account, the purchase as principal from the
	// purchase date, the first EMI on the due date of the statement that
	// includes it; detail links back to the purchase and does not compare
	// the card's balance with the schedule.
	l := loanGet(t, c, loanID)
	terms := l["terms"].(map[string]any)
	if l["lender_label"] != "Regalia" || l["loan_type"] != "consumer_durable" || l["account_id"] != card || l["annual_rate"] != "15" ||
		money(terms, "principal") != "60000.00" || terms["start_on"] != "2026-08-16" || terms["first_due_on"] != "2026-10-05" ||
		terms["emi_day"].(float64) != 5 || terms["tenure_months"].(float64) != 12 || money(terms, "processing_fee") != "199.00" {
		t.Fatalf("loan %v terms %v", l, terms)
	}
	cp, _ := l["card_purchase"].(map[string]any)
	if cp == nil || cp["card_id"] != card || cp["card_name"] != "Regalia" || cp["transaction_id"] != buy || cp["purchase_on"] != "2026-08-16" ||
		money(cp, "amount") != "60000.00" || cp["kind"] != "standard" {
		t.Fatalf("card purchase %v", l["card_purchase"])
	}
	if loanHas(l["warnings"], "account_differs") {
		t.Fatalf("a card EMI is not compared with the card's balance: %v", l["warnings"])
	}

	// A recorded statement's due date is the default first EMI date; a
	// no-cost EMI becomes a no_cost_emi loan.
	early := cardSpend(t, c, card, "expense", "9000", "2026-08-01") // in the cycle ending 15 Aug
	c.Do(t, http.MethodPost, "/cards/"+card+"/statements", map[string]any{"statement_date": "2026-08-15", "statement_amount": "9000",
		"minimum_due": "450", "due_date": "2026-09-03"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	d = cardEMIPost(t, c, card, map[string]any{"transaction_id": early, "kind": "no_cost", "tenure_months": 3, "gst": "12"}).
		Expect(t, http.StatusCreated).Data()
	var nc map[string]any
	for _, x := range d["emis"].([]any) {
		if e := x.(map[string]any); e["transaction_id"] == early {
			nc = loanGet(t, c, e["loan_id"].(string))
		}
	}
	if nc == nil || nc["loan_type"] != "no_cost_emi" || nc["terms"].(map[string]any)["first_due_on"] != "2026-09-03" ||
		nc["card_purchase"].(map[string]any)["kind"] != "no_cost" {
		t.Fatalf("no-cost card EMI loan %v", nc)
	}

	// A card name Loans would refuse as a lender label (it looks like a
	// card number) gets a plain label instead.
	odd := cardSetup(t, c, "Card 4111 1111 1111 1111", nil)
	buy2 := cardSpend(t, c, odd, "expense", "5000", "2026-08-18")
	d = cardEMIPost(t, c, odd, map[string]any{"transaction_id": buy2, "kind": "no_cost", "tenure_months": 6}).Expect(t, http.StatusCreated).Data()
	if l := loanGet(t, c, d["emis"].([]any)[0].(map[string]any)["loan_id"].(string)); l["lender_label"] != "Card EMI" {
		t.Fatalf("label %v", l["lender_label"])
	}

	// Loans' 50-active-loans cap answers the card EMI endpoint with its own code.
	uid := userIDOf(t, c)
	active := workerCount(t, s, `select count(*) from loans where user_id = $1 and status = 'active' and archived_at is null`, uid)
	s.Env.ExecWorker(t, `insert into loans (user_id, account_id, lender_label, loan_type, currency, principal_minor, annual_rate_ppm, start_on,
		first_due_on, emi_day, tenure_months) select $1, $2, 'Filler', 'personal', 'INR', 100000, 0, '2026-08-01', '2026-09-01', 1, 1
		from generate_series(1, $3)`, uid, card, 50-active)
	buy3 := cardSpend(t, c, card, "expense", "3000", "2026-08-19")
	r = cardEMIPost(t, c, card, map[string]any{"transaction_id": buy3, "kind": "no_cost", "tenure_months": 3})
	cardCode(t, r, http.StatusUnprocessableEntity, "card_emi_loan_limit")
	if _, p := convDetail(t, r); p["limit"] != "50" {
		t.Fatalf("limit params %v", p)
	}
	if n := workerCount(t, s, `select count(*) from card_emis where transaction_id = $1`, buy3); n != 0 {
		t.Fatal("a refused card EMI left a link")
	}
}

// The planner's total debt with a card that has one EMI: the card's
// balance less the EMI loan's outstanding, plus the loan, equals what the
// card's account owes. Managed and unmanaged cards are each listed once.
func TestCardEMIPlannerCountsOnce(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cardplan"))
	cardsLoansClock(t, s)
	card := cardSetup(t, c, "Regalia", nil)
	d := cardGet(t, c, card)
	c.Do(t, http.MethodPatch, "/cards/"+card, map[string]any{"version": d["version"], "apr": "42", "min_due_percent": "5",
		"min_due_floor": "200"}).Expect(t, http.StatusOK)
	buy := cardSpend(t, c, card, "expense", "60000", "2026-08-16")
	cardSpend(t, c, card, "expense", "15000", "2026-08-17")
	plain := createAccount(t, c, map[string]any{"name": "Plain card", "account_type": "credit_card", "currency": "INR",
		"opening_balance": "-5000", "opening_date": "2026-01-01"})["id"].(string)
	archived := cardSetup(t, c, "Old card", nil)
	cardSpend(t, c, archived, "expense", "700", "2026-08-10")
	c.Do(t, http.MethodPost, "/cards/"+archived+"/archive", map[string]any{"version": cardGet(t, c, archived)["version"]}).Expect(t, http.StatusOK)

	debts := func() map[string]map[string]any {
		t.Helper()
		out := map[string]map[string]any{}
		for _, x := range c.Do(t, http.MethodGet, "/loans/planner", nil).Expect(t, http.StatusOK).Data()["debts"].([]any) {
			m := x.(map[string]any)
			if out[m["id"].(string)] != nil {
				t.Fatalf("debt %s listed twice", m["id"])
			}
			out[m["id"].(string)] = m
		}
		return out
	}
	before := debts()
	if len(before) != 3 {
		t.Fatalf("debts %v", before)
	}
	if m := before[card]; m["source"] != "card_manager" || m["annual_rate"] != "42" || m["needs_terms"] != false || money(m, "balance") != "75000.00" ||
		m["in_loans"] != nil {
		t.Fatalf("managed card %v", m)
	}
	if m := before[plain]; m["source"] != "account" || m["needs_terms"] != true || money(m, "balance") != "5000.00" {
		t.Fatalf("unmanaged card %v", m)
	}
	if m := before[archived]; m["source"] != "account" || money(m, "balance") != "700.00" {
		t.Fatalf("archived (no longer managed) card %v", m)
	}

	d = cardEMIPost(t, c, card, map[string]any{"transaction_id": buy, "kind": "standard", "annual_rate": "15", "tenure_months": 12}).
		Expect(t, http.StatusCreated).Data()
	loanID := d["emis"].([]any)[0].(map[string]any)["loan_id"].(string)
	after := debts()
	if len(after) != 4 {
		t.Fatalf("debts with the EMI %v", after)
	}
	cd, ld := after[card], after[loanID]
	// No installment is due yet: the loan owes the whole purchase.
	if ld == nil || ld["kind"] != "loan" || money(ld, "balance") != "60000.00" {
		t.Fatalf("EMI loan %v", ld)
	}
	if money(cd, "balance") != "15000.00" || cd["in_loans"] == nil || money(cd, "in_loans") != "60000.00" {
		t.Fatalf("card with an EMI %v", cd)
	}
	var total int64
	for _, m := range after {
		total += minorOf(m, "balance")
	}
	if total != 7_500_000+500_000+70_000 { // what the three card accounts owe: nothing counted twice
		t.Fatalf("total debt %d", total)
	}
	res := c.Do(t, http.MethodPost, "/loans/planner/simulate", map[string]any{"currency": "INR", "strategy": "avalanche",
		"excluded": []string{plain, archived}}).Expect(t, http.StatusOK).Data()
	var planned int64
	for _, x := range res["plan"].(map[string]any)["debts"].([]any) {
		planned += minorOf(x.(map[string]any), "balance")
	}
	if planned != 7_500_000 {
		t.Fatalf("planned debt %d", planned)
	}
}

// Year in Review's card-interest section is the finance charges recorded
// as card fees (late fees and other fees are not interest).
func TestCardInterestInYearInReview(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "cardyir"))
	cardsLoansClock(t, s)
	card := cardSetup(t, c, "Regalia", nil)
	cardSpend(t, c, card, "expense", "1000", "2026-08-02")
	for _, f := range []map[string]any{
		{"kind": "finance_charge", "amount": "350.25", "local_date": "2026-08-15"},
		{"kind": "finance_charge", "amount": "100", "local_date": "2026-07-15"}, // another month
		{"kind": "late_fee", "amount": "500", "local_date": "2026-08-15"},
	} {
		c.Do(t, http.MethodPost, "/cards/"+card+"/fees", f, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	}
	r := yrRecap(t, c, "2026-08")
	ci, _ := r["card_interest"].(map[string]any)
	if !yrHas(r, "card_interest") || ci == nil || yrMoneyList(ci["paid"])["INR"] != 35025 || ci["count"].(float64) != 1 {
		t.Fatalf("card interest %v (sections %v)", r["card_interest"], r["sections"])
	}
	if r := yrRecap(t, c, "2026-06"); yrHas(r, "card_interest") {
		t.Fatal("card interest shown for a month without finance charges")
	}
}
