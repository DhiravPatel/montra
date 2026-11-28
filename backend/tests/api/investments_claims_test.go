package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// Outstanding reimbursement claims enter net worth as a recorded receivable
// through the real Reimbursement Claims wiring (no injected hook): exactly
// approved − paid of approved claims plus the claimed total of submitted
// ones, per currency, in the live breakdown and in the daily snapshot. A
// payment into a tracked account moves the amount from the claims part to
// the accounts part, so the total does not change; a fully paid claim adds
// nothing. Every snapshot equals the sum of its parts.
func TestNetWorthClaimsReceivableRealServices(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "nwclaims"))
	uid := invUID(t, c)
	today := istToday(t)
	d := func(n int) string { return today.AddDate(0, 0, -n).Format(day) }
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "USD", "account_type": "bank", "currency": "USD", "opening_balance": "1000"})["id"].(string)

	// Submitted (INR): 3,000 owed in full.
	e1 := rcExpense(t, c, bank, "3000", d(20), "", "Client lunch")
	submitted := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Lunch", "payer_name": "Acme", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": e1}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
	rcPost(t, c, submitted, "submit", nil, http.StatusOK)
	// Approved and partly paid (INR): 4,000 + 1,000 claimed, 4,000 + 600 approved, 1,600 paid → 3,000 owed.
	e2 := rcExpense(t, c, bank, "4000", d(15), "", "Flight")
	e3 := rcExpense(t, c, bank, "1000", d(15), "", "Taxi")
	approved := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Trip", "payer_name": "Beta", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": e2}, map[string]any{"transaction_id": e3}}}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()
	aid := approved["id"].(string)
	rcPost(t, c, aid, "submit", map[string]any{"submitted_on": d(14)}, http.StatusOK)
	items := approved["items"].([]any)
	rcPost(t, c, aid, "approve", map[string]any{"approved_on": d(10), "items": []any{
		map[string]any{"item_id": ttMap(items[0])["id"], "decision": "approved", "approved_amount": "4000"},
		map[string]any{"item_id": ttMap(items[1])["id"], "decision": "approved", "approved_amount": "600"}}}, http.StatusOK)
	rcPost(t, c, aid, "payments", map[string]any{"account_id": bank, "amount": "1600", "received_on": d(5)}, http.StatusCreated)
	// Submitted (USD): 50 owed, in its own currency.
	e4 := rcExpense(t, c, usd, "50", d(12), "", "Hotel")
	usdClaim := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Hotel", "payer_name": "Acme", "currency": "USD",
		"items": []any{map[string]any{"transaction_id": e4}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["id"].(string)
	rcPost(t, c, usdClaim, "submit", nil, http.StatusOK)

	parts := func(m map[string]any) int64 {
		return invMinor(m["accounts_assets"]) - invMinor(m["accounts_liabilities"]) + invMinor(m["holdings"]) + invMinor(m["recorded_owed_to_me"]) -
			invMinor(m["recorded_i_owe"]) + invMinor(m["claims_receivable"])
	}
	breakdown := func() map[string]map[string]any {
		bd := c.Do(t, http.MethodGet, "/net-worth/breakdown", nil).Expect(t, http.StatusOK).Data()
		out := map[string]map[string]any{}
		for _, x := range bd["currencies"].([]any) {
			m := ttMap(x)
			if parts(m) != invMinor(m["total"]) {
				t.Fatalf("%s: parts %d ≠ total %d", m["currency"], parts(m), invMinor(m["total"]))
			}
			out[m["currency"].(string)] = m
		}
		return out
	}
	snapshot := func() map[string]int64 {
		t.Helper()
		if _, err := s.WorkerSvcs.Investments.SnapshotUser(context.Background(), uuid.MustParse(uid)); err != nil {
			t.Fatal(err)
		}
		if n := workerCount(t, s, `select count(*) from net_worth_snapshots where user_id = $1 and total_minor <> accounts_assets_minor
			- accounts_liabilities_minor + holdings_minor + recorded_owed_to_me_minor - recorded_i_owe_minor + claims_receivable_minor`, uid); n != 0 {
			t.Fatalf("%d snapshot rows do not equal their parts", n)
		}
		out := map[string]int64{}
		for _, cur := range []string{"INR", "USD"} {
			out[cur] = int64(workerCount(t, s, `select coalesce(sum(claims_receivable_minor), 0)::int from net_worth_snapshots
				where user_id = $1 and currency = $2`, uid, cur))
		}
		return out
	}
	expect := func(inr, usdOwed int64) map[string]map[string]any {
		t.Helper()
		bd := breakdown()
		if got := invMinor(bd["INR"]["claims_receivable"]); got != inr {
			t.Fatalf("breakdown INR claims = %d, want %d", got, inr)
		}
		if got := invMinor(bd["USD"]["claims_receivable"]); got != usdOwed {
			t.Fatalf("breakdown USD claims = %d, want %d", got, usdOwed)
		}
		if snap := snapshot(); snap["INR"] != inr || snap["USD"] != usdOwed {
			t.Fatalf("snapshot claims = %v, want INR %d USD %d", snap, inr, usdOwed)
		}
		return bd
	}
	before := expect(600000, 5000)
	// The same figure as the Claims summary.
	sum := c.Do(t, http.MethodGet, "/claims/summary", nil).Expect(t, http.StatusOK).Data()
	for _, x := range sum["totals"].([]any) {
		m := ttMap(x)
		if want := map[string]int64{"INR": 600000, "USD": 5000}[m["currency"].(string)]; invMinor(m["total"]) != want {
			t.Fatalf("claims summary %v, want %d", m, want)
		}
	}

	// The rest of the approved claim is paid into the bank: it leaves the
	// claims part and appears in the account; the total is unchanged.
	rcPost(t, c, aid, "payments", map[string]any{"account_id": bank, "amount": "3000", "received_on": d(1)}, http.StatusCreated)
	if st := rcGet(t, c, aid)["status"]; st != "paid" {
		t.Fatalf("claim status = %v", st)
	}
	after := expect(300000, 5000)
	if invMinor(after["INR"]["total"]) != invMinor(before["INR"]["total"]) ||
		invMinor(after["INR"]["accounts_assets"]) != invMinor(before["INR"]["accounts_assets"])+300000 {
		t.Fatalf("paying a claim changed net worth: before %v after %v", before["INR"], after["INR"])
	}
	// One snapshot row per currency for today, re-taken in place.
	if n := workerCount(t, s, `select count(*) from net_worth_snapshots where user_id = $1`, uid); n != 2 {
		t.Fatalf("snapshot rows = %d", n)
	}
}
