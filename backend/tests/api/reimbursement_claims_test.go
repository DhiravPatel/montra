package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/testutil/apitest"
)

// Reimbursement Claims (docs/WAVE3_FEATURES.md §4, ADR-060).

func rcMinor(m any) int64 { return int64(m.(map[string]any)["amount_minor"].(float64)) }

func rcCategory(t *testing.T, c *apitest.Client, key string) string {
	t.Helper()
	for _, x := range c.Do(t, http.MethodGet, "/categories", nil).Expect(t, http.StatusOK).List() {
		if m := x.(map[string]any); m["system_key"] == key {
			return m["id"].(string)
		}
	}
	t.Fatalf("no category %s", key)
	return ""
}

func rcExpense(t *testing.T, c *apitest.Client, acct, amount, date, cat, desc string) string {
	t.Helper()
	body := map[string]any{"type": "expense", "account_id": acct, "amount": amount, "local_date": date, "description": desc}
	if cat != "" {
		body["category_id"] = cat
	}
	return createTx(t, c, body)["id"].(string)
}

func rcGet(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/claims/"+id, nil).Expect(t, http.StatusOK).Data()
}

func rcPost(t *testing.T, c *apitest.Client, id, action string, body map[string]any, status int) *apitest.Response {
	t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	if _, ok := body["version"]; !ok {
		body["version"] = rcGet(t, c, id)["version"]
	}
	return c.Do(t, http.MethodPost, "/claims/"+id+"/"+action, body, "Idempotency-Key", key()).Expect(t, status)
}

func rcTotals(d map[string]any) map[string]int64 {
	out := map[string]int64{}
	for k, v := range d["totals"].(map[string]any) {
		out[k] = rcMinor(v)
	}
	return out
}

// rcCheckOutstanding asserts outstanding = approved − paid exactly, with
// rejected items never counted and items' shares adding up to paid.
func rcCheckOutstanding(t *testing.T, d map[string]any) {
	t.Helper()
	tot := rcTotals(d)
	var approved, rejected, shares int64
	for _, x := range d["items"].([]any) {
		it := x.(map[string]any)
		switch it["decision"] {
		case "approved":
			approved += rcMinor(it["approved_amount"])
		case "rejected":
			rejected += rcMinor(it["claim_amount"])
			if it["approved_amount"] != nil || rcMinor(it["reimbursed"]) != 0 {
				t.Fatalf("a rejected item counts: %v", it)
			}
		}
		shares += rcMinor(it["reimbursed"])
	}
	if tot["approved"] != approved || tot["rejected"] != rejected || shares != tot["paid"] {
		t.Fatalf("totals %v, items approved %d rejected %d shares %d", tot, approved, rejected, shares)
	}
	if st := d["status"]; (st == "approved" || st == "paid") && tot["outstanding"] != tot["approved"]-tot["paid"] {
		t.Fatalf("outstanding %d ≠ approved %d − paid %d", tot["outstanding"], tot["approved"], tot["paid"])
	}
}

// rcFlow returns net_expense, refunds, income and claims_reimbursed per
// currency from a cash-flow payload's totals.
func rcFlow(list []any) map[string][4]int64 {
	out := map[string][4]int64{}
	for _, x := range list {
		m := x.(map[string]any)
		out[m["currency"].(string)] = [4]int64{rcMinor(m["net_expense"]), rcMinor(m["refunds"]), rcMinor(m["income"]), rcMinor(m["claims_reimbursed"])}
	}
	return out
}

// rcLedger recomputes the window's figures from the stored transactions
// with ledger.ClassifyClaims (the rules the analytics SQL implements).
func rcLedger(t *testing.T, s *apitest.Server, uid, from, to string, net bool) map[string][3]int64 {
	t.Helper()
	out := map[string][3]int64{}
	ctx := context.Background()
	err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select type, amount_minor, personal_share_minor, claim_reimbursed_minor, claim_settled_minor, currency
			from transactions where user_id = $1 and deleted_at is null and status = 'posted' and local_date between $2::date and $3::date`, uid, from, to)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var typ, cur string
			var amt, reimb, settled int64
			var share *int64
			if err := rows.Scan(&typ, &amt, &share, &reimb, &settled, &cur); err != nil {
				return err
			}
			c := ledger.ClassifyClaims(typ, amt, share, ledger.ClaimFigures{Reimbursed: reimb, Settled: settled}, net)
			v := out[cur]
			out[cur] = [3]int64{v[0] + c.IncomeMinor, v[1] + c.ExpenseMinor, v[2] + c.RefundMinor}
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The whole lifecycle and every acceptance criterion: outstanding =
// approved − paid exactly (rejected items never count), the employer's
// money is never income twice, net-of-reimbursement spending = gross −
// reimbursed per currency on Dashboard, Analytics, Reports and in the
// rollups, an expense in only one open claim, guards, owed by employers in
// net worth, and 404 for everyone else.
func TestReimbursementClaimsLifecycleAndNetSpending(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "claimant")
	c, _ := s.Login(t, addr)
	other, _ := s.Login(t, s.Register(t, "claimstranger"))
	me := c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()
	uid := me["account"].(map[string]any)["id"].(string)
	today := istToday(t)
	d := func(n int) string { return today.AddDate(0, 0, -n).Format(day) }
	from, to := d(100), today.Format(day)

	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "USD card", "account_type": "bank", "currency": "USD", "opening_balance": "1000"})["id"].(string)
	travel, food, work, groceries := rcCategory(t, c, "travel"), rcCategory(t, c, "food_dining"), rcCategory(t, c, "work_expenses"), rcCategory(t, c, "groceries")
	e1 := rcExpense(t, c, bank, "4000", d(90), travel, "Flight to client")
	e2 := rcExpense(t, c, bank, "2500", d(85), food, "Client dinner")
	e3 := rcExpense(t, c, usd, "50", d(80), travel, "Taxi abroad")
	e4 := rcExpense(t, c, bank, "1000", d(75), work, "Software licence")
	rcExpense(t, c, bank, "700", d(85), groceries, "Personal groceries")
	income := createTx(t, c, map[string]any{"type": "income", "account_id": bank, "amount": "5662.75", "local_date": d(40), "description": "ACME transfer"})["id"].(string)

	// Mark in bulk; the reimbursable filter and the mark on the transaction.
	m := c.Do(t, http.MethodPost, "/claims/reimbursables", map[string]any{"transaction_ids": []string{e1, e2}, "payer_name": "Acme Corp"}).
		Expect(t, http.StatusOK).Data()
	payer := m["payer"].(map[string]any)["id"].(string)
	if m["updated"].(float64) != 2 {
		t.Fatalf("mark = %v", m)
	}
	if l := c.Do(t, http.MethodGet, "/transactions?reimbursable=true", nil).Expect(t, http.StatusOK).List(); len(l) != 2 ||
		l[0].(map[string]any)["reimbursable"].(map[string]any)["status"] != "unclaimed" {
		t.Fatalf("reimbursable filter = %v", l)
	}
	if l := c.Do(t, http.MethodGet, "/transactions?reimbursable=false&type=expense", nil).Expect(t, http.StatusOK).List(); len(l) != 3 {
		t.Fatalf("not reimbursable = %d", len(l))
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/claims/reimbursables", map[string]any{"transaction_ids": []string{income}, "payer_id": payer}),
		http.StatusUnprocessableEntity, "not_reimbursable")
	other.Do(t, http.MethodPost, "/claims/reimbursables", map[string]any{"transaction_ids": []string{e1}, "payer_name": "X"}).Expect(t, http.StatusNotFound)

	// Build: by hand, with a disclosed rate for the USD expense.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Q3 travel", "payer_id": payer, "currency": "INR",
		"items": []any{map[string]any{"transaction_id": e3}}}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "fx_rate_required")
	k := key()
	body := map[string]any{"title": "Q3 travel", "payer_id": payer, "currency": "INR", "period_from": d(95), "period_to": d(70),
		"items": []any{map[string]any{"transaction_id": e1}, map[string]any{"transaction_id": e2}, map[string]any{"transaction_id": e3, "fx_rate": "83.2550"},
			map[string]any{"transaction_id": e4}}}
	cl := c.Do(t, http.MethodPost, "/claims", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	if again := c.Do(t, http.MethodPost, "/claims", body, "Idempotency-Key", k).Expect(t, http.StatusCreated); again.Data()["id"] != cl["id"] {
		t.Fatal("a retried create made a second claim")
	}
	id := cl["id"].(string)
	items := cl["items"].([]any)
	if len(items) != 4 {
		t.Fatalf("items = %d", len(items))
	}
	fx := items[2].(map[string]any)
	if rcMinor(fx["claim_amount"]) != 416275 || fx["fx_rate"] != "83.255" || fx["rounding_delta"] != "0" {
		t.Fatalf("fx item = %v", fx)
	}
	// An expense can be in only one open claim.
	second := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Other", "payer_name": "Client X", "currency": "INR"}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()
	ttExpectCode(t, c.Do(t, http.MethodPost, "/claims/"+second["id"].(string)+"/items", map[string]any{"version": second["version"],
		"items": []any{map[string]any{"transaction_id": e1}}}), http.StatusUnprocessableEntity, "expense_in_claim")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/claims/reimbursables/remove", map[string]any{"transaction_ids": []string{e1}}),
		http.StatusUnprocessableEntity, "expense_in_claim")

	// Guards: a claimed expense keeps its amount and is not voided or refunded.
	v := c.Do(t, http.MethodGet, "/transactions/"+e1, nil).Expect(t, http.StatusOK).Data()["version"]
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/transactions/"+e1, map[string]any{"version": v, "amount": "3999"}), http.StatusUnprocessableEntity, "claim_linked")
	ttExpectCode(t, c.Do(t, http.MethodDelete, "/transactions/"+e1, nil), http.StatusUnprocessableEntity, "claim_linked")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/transactions/"+e1+"/refunds", map[string]any{"amount": "10"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "claim_linked")
	c.Do(t, http.MethodPatch, "/transactions/"+e1, map[string]any{"version": v, "notes": "Boarding pass attached"}).Expect(t, http.StatusOK)

	// Submit, approve (one partial, one rejected and written off).
	rcPost(t, c, id, "submit", map[string]any{"submitted_on": d(70)}, http.StatusOK)
	ttExpectCode(t, rcPost(t, c, id, "items", map[string]any{"items": []any{map[string]any{"transaction_id": e4}}}, http.StatusUnprocessableEntity),
		http.StatusUnprocessableEntity, "claim_not_draft")
	ids := make([]string, 4)
	for i, x := range items {
		ids[i] = x.(map[string]any)["id"].(string)
	}
	ttExpectCode(t, rcPost(t, c, id, "approve", map[string]any{"items": []any{map[string]any{"item_id": ids[1], "decision": "approved",
		"approved_amount": "2500.01"}}}, http.StatusUnprocessableEntity), http.StatusUnprocessableEntity, "approved_above_claimed")
	ap := rcPost(t, c, id, "approve", map[string]any{"approved_on": d(60), "items": []any{
		map[string]any{"item_id": ids[1], "decision": "approved", "approved_amount": "2000"},
		map[string]any{"item_id": ids[3], "decision": "rejected", "rejected_to": "written_off"}}}, http.StatusOK).Data()
	rcCheckOutstanding(t, ap)
	tot := rcTotals(ap)
	if ap["status"] != "approved" || tot["approved"] != 1016275 || tot["rejected"] != 100000 || tot["claimed"] != 1166275 || tot["outstanding"] != 1016275 {
		t.Fatalf("approved claim = %v %v", ap["status"], tot)
	}
	if st := c.Do(t, http.MethodGet, "/transactions/"+e4, nil).Data()["reimbursable"].(map[string]any)["status"]; st != "written_off" {
		t.Fatalf("rejected item mark = %v", st)
	}

	// Owed by employers: approved unpaid, plus a submitted claim of another payer.
	e6 := rcExpense(t, c, bank, "300", d(20), "", "Courier")
	sec := c.Do(t, http.MethodGet, "/claims/"+second["id"].(string), nil).Data()
	rcPost(t, c, second["id"].(string), "items", map[string]any{"version": sec["version"], "items": []any{map[string]any{"transaction_id": e6}}}, http.StatusOK)
	rcPost(t, c, second["id"].(string), "submit", nil, http.StatusOK)
	sum := c.Do(t, http.MethodGet, "/claims/summary", nil).Expect(t, http.StatusOK).Data()
	inr := sum["totals"].([]any)[0].(map[string]any)
	if rcMinor(inr["approved_unpaid"]) != 1016275 || rcMinor(inr["submitted"]) != 30000 || rcMinor(inr["total"]) != 1046275 || sum["counts"].(map[string]any)["open"].(float64) != 2 {
		t.Fatalf("summary = %v", sum)
	}
	acc := c.Do(t, http.MethodGet, "/analytics/accounts", nil).Expect(t, http.StatusOK).Data()
	worth := map[string]int64{}
	for _, x := range acc["totals"].([]any) {
		worth[x.(map[string]any)["currency"].(string)] = rcMinor(x.(map[string]any)["net_worth"])
	}
	found := false
	for _, x := range acc["recorded"].([]any) {
		r := x.(map[string]any)
		if r["currency"] == "INR" {
			found = true
			if rcMinor(r["owed_by_employers"]) != 1046275 || rcMinor(r["net_worth_with_recorded"]) != worth["INR"]+1046275 {
				t.Fatalf("recorded INR = %v (worth %d)", r, worth["INR"])
			}
		}
	}
	if !found || acc["recorded_label_code"] != "recorded_not_guaranteed" {
		t.Fatalf("accounts = %v", acc)
	}

	// A first partial payment, recorded into the bank account.
	p1 := rcPost(t, c, id, "payments", map[string]any{"account_id": bank, "amount": "5000", "received_on": d(50)}, http.StatusCreated).Data()
	rcCheckOutstanding(t, p1)
	if p1["status"] != "approved" || rcTotals(p1)["outstanding"] != 516275 {
		t.Fatalf("after a partial payment = %v %v", p1["status"], p1["totals"])
	}
	// The imported income is more than what is owed: refused unless the extra is other income.
	ttExpectCode(t, rcPost(t, c, id, "payments", map[string]any{"transaction_id": income}, http.StatusUnprocessableEntity),
		http.StatusUnprocessableEntity, "claim_overpaid")
	p2 := rcPost(t, c, id, "payments", map[string]any{"transaction_id": income, "extra_as_other_income": true}, http.StatusCreated).Data()
	rcCheckOutstanding(t, p2)
	tot = rcTotals(p2)
	if p2["status"] != "paid" || tot["paid"] != 1016275 || tot["outstanding"] != 0 || tot["other_income"] != 50000 {
		t.Fatalf("paid claim = %v %v", p2["status"], tot)
	}
	linked := c.Do(t, http.MethodGet, "/transactions/"+income, nil).Expect(t, http.StatusOK).Data()
	if linked["type"] != "reimbursement" || rcMinor(linked["claim_settled"]) != 516275 {
		t.Fatalf("linked payment = %v %v", linked["type"], linked["claim_settled"])
	}
	ttExpectCode(t, c.Do(t, http.MethodDelete, "/transactions/"+income, nil), http.StatusUnprocessableEntity, "claim_linked")
	if r := c.Do(t, http.MethodGet, "/transactions/"+e3, nil).Data(); rcMinor(r["claim_reimbursed"]) != 5000 || r["reimbursable"].(map[string]any)["status"] != "reimbursed" {
		t.Fatalf("USD expense = %v %v", r["claim_reimbursed"], r["reimbursable"])
	}

	// Net of reimbursements = gross − reimbursed, per currency, everywhere;
	// the employer's money is income only for the marked extra.
	q := "?from=" + from + "&to=" + to
	gross := rcFlow(c.Do(t, http.MethodGet, "/analytics/cash-flow"+q+"&reimbursements=gross", nil).Expect(t, http.StatusOK).Data()["totals"].([]any))
	netR := c.Do(t, http.MethodGet, "/analytics/cash-flow"+q+"&reimbursements=net", nil).Expect(t, http.StatusOK).Data()
	net := rcFlow(netR["totals"].([]any))
	if netR["reimbursement_view"] != "net" {
		t.Fatalf("view = %v", netR["reimbursement_view"])
	}
	if gross["INR"][0] != 850000 || net["INR"][0] != 850000-600000 || net["INR"][3] != 600000 || gross["USD"][0] != 5000 || net["USD"][0] != 0 {
		t.Fatalf("gross %v net %v", gross, net)
	}
	for cur := range gross {
		if net[cur][0] != gross[cur][0]-net[cur][3] || gross[cur][3] != net[cur][3] {
			t.Fatalf("%s: net %d ≠ gross %d − reimbursed %d", cur, net[cur][0], gross[cur][0], net[cur][3])
		}
	}
	if net["INR"][2] != 50000 || gross["INR"][2] != 50000 {
		t.Fatalf("income INR = %d / %d, want only the 500.00 marked as other income", net["INR"][2], gross["INR"][2])
	}
	for _, view := range []bool{true, false} {
		want := rcLedger(t, s, uid, from, to, view)
		got := gross
		if view {
			got = net
		}
		for cur, w := range want {
			if got[cur][2] != w[0] || got[cur][0] != w[1]-w[2] {
				t.Fatalf("net=%v %s: SQL %v, ledger.ClassifyClaims %v", view, cur, got[cur], w)
			}
		}
	}
	// The default follows the setting (on unless turned off).
	if def := rcFlow(c.Do(t, http.MethodGet, "/analytics/cash-flow"+q, nil).Data()["totals"].([]any)); def["INR"] != net["INR"] {
		t.Fatalf("default view = %v", def)
	}
	st := c.Do(t, http.MethodGet, "/claims/settings", nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/claims/settings", map[string]any{"version": st["version"], "net_of_reimbursements": false}).Expect(t, http.StatusOK)
	if def := rcFlow(c.Do(t, http.MethodGet, "/analytics/cash-flow"+q, nil).Data()["totals"].([]any)); def["INR"] != gross["INR"] {
		t.Fatalf("default view after turning it off = %v", def)
	}
	st = c.Do(t, http.MethodGet, "/claims/settings", nil).Data()
	c.Do(t, http.MethodPatch, "/claims/settings", map[string]any{"version": st["version"], "net_of_reimbursements": true}).Expect(t, http.StatusOK)

	// Dashboard, categories and reports agree exactly.
	for _, view := range []string{"net", "gross"} {
		want := net
		if view == "gross" {
			want = gross
		}
		dash := rcFlow(c.Do(t, http.MethodGet, "/dashboard/summary"+q+"&reimbursements="+view, nil).Expect(t, http.StatusOK).Data()["cash_flow"].([]any))
		cats := map[string]int64{}
		for _, x := range c.Do(t, http.MethodGet, "/analytics/categories"+q+"&reimbursements="+view, nil).Expect(t, http.StatusOK).Data()["categories"].([]any) {
			cm := x.(map[string]any)
			cats[cm["currency"].(string)] += rcMinor(cm["amount"])
		}
		rep := reportOf(t, s, c, map[string]any{"report_type": "cash_flow", "format": "json", "filters": map[string]any{"from": from, "to": to,
			"reimbursements": view}})
		var doc struct {
			Sections []struct {
				Title   string `json:"title"`
				Columns []struct {
					Title string `json:"title"`
				} `json:"columns"`
				Rows  [][]string `json:"rows"`
				Notes []string   `json:"notes"`
			} `json:"sections"`
		}
		if err := json.Unmarshal(download(t, s, c, rep["id"].(string)), &doc); err != nil {
			t.Fatal(err)
		}
		reported := map[string]string{}
		for _, sct := range doc.Sections {
			if sct.Title != "Totals" {
				continue
			}
			col := -1
			for i, cc := range sct.Columns {
				if cc.Title == "Net expense" {
					col = i
				}
			}
			for _, r := range sct.Rows {
				reported[r[0]] = r[col]
			}
			if !strings.Contains(strings.Join(sct.Notes, " "), map[string]string{"net": "net of reimbursements", "gross": "gross"}[view]) {
				t.Fatalf("report notes = %v", sct.Notes)
			}
		}
		for cur, w := range want {
			if dash[cur][0] != w[0] || cats[cur] != w[0] || reported[cur] != fmt.Sprintf("%d.%02d", w[0]/100, w[0]%100) {
				t.Fatalf("%s %s: analytics %d, dashboard %d, categories %d, report %s", view, cur, w[0], dash[cur][0], cats[cur], reported[cur])
			}
		}
	}

	// Rollups still equal the live figures in both views.
	if err := s.WorkerSvcs.Analytics.RollupUser(context.Background(), uuid.MustParse(uid)); err != nil {
		t.Fatal(err)
	}
	r10RollupMatchesLive(t, s, c, uid, []string{"/analytics/cash-flow" + q + "&reimbursements=net", "/analytics/cash-flow" + q + "&reimbursements=gross",
		"/analytics/expenses" + q + "&reimbursements=net", "/analytics/income" + q})

	// Removing the linked payment: back to approved, the transaction an income again.
	pays := p2["payments"].([]any)
	var linkedPay string
	for _, x := range pays {
		if x.(map[string]any)["origin"] == "linked" {
			linkedPay = x.(map[string]any)["id"].(string)
		}
	}
	back := c.Do(t, http.MethodDelete, fmt.Sprintf("/claims/%s/payments/%s?version=%v", id, linkedPay, p2["version"]), nil).Expect(t, http.StatusOK).Data()
	rcCheckOutstanding(t, back)
	if back["status"] != "approved" || rcTotals(back)["outstanding"] != 516275 {
		t.Fatalf("after removing a payment = %v %v", back["status"], back["totals"])
	}
	if tx := c.Do(t, http.MethodGet, "/transactions/"+income, nil).Data(); tx["type"] != "income" || tx["claim_settled"] != nil {
		t.Fatalf("unlinked payment = %v", tx)
	}
	again := rcPost(t, c, id, "payments", map[string]any{"transaction_id": income, "extra_as_other_income": true}, http.StatusCreated).Data()
	closed := rcPost(t, c, id, "close", map[string]any{"version": again["version"]}, http.StatusOK).Data()
	if closed["status"] != "closed" || len(closed["actions"].([]any)) == 0 {
		t.Fatalf("closed = %v", closed)
	}
	kinds := []string{}
	for _, x := range closed["timeline"].([]any) {
		kinds = append(kinds, x.(map[string]any)["kind"].(string))
	}
	for _, k := range []string{"created", "item_added", "submitted", "approved", "payment_recorded", "payment_removed", "paid", "closed"} {
		if !strings.Contains(strings.Join(kinds, ","), k) {
			t.Fatalf("timeline %v misses %s", kinds, k)
		}
	}

	// Everyone else gets 404.
	other.Do(t, http.MethodGet, "/claims/"+id, nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPost, "/claims/"+id+"/cancel", map[string]any{"version": closed["version"]}).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodGet, "/claims/"+id+"/payment-candidates", nil).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodPatch, "/claims/payers/"+payer, map[string]any{"version": 1, "name": "Mine"}).Expect(t, http.StatusNotFound)
	if l := other.Do(t, http.MethodGet, "/claims", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("a stranger lists %d claims", len(l))
	}
	if hits := other.Do(t, http.MethodGet, "/search?q=Q3+tr&scope=claims", nil).Expect(t, http.StatusOK).Data()["claims"].([]any); len(hits) != 0 {
		t.Fatal("a stranger finds the claim")
	}
	if hits := c.Do(t, http.MethodGet, "/search?q=Q3+tr&scope=claims", nil).Expect(t, http.StatusOK).Data()["claims"].([]any); len(hits) != 1 {
		t.Fatalf("search = %v", hits)
	}
}

// The claim pack holds only the ticked parts, answers no URL and downloads
// through a short-lived signed link for its owner only.
func TestReimbursementClaimPackOnlyTickedParts(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "packer"))
	other, _ := s.Login(t, s.Register(t, "packstranger"))
	today := istToday(t)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	e1 := rcExpense(t, c, bank, "1200", today.AddDate(0, 0, -5).Format(day), rcCategory(t, c, "travel"), "Zqtaxi airport")
	e2 := rcExpense(t, c, bank, "800", today.AddDate(0, 0, -4).Format(day), rcCategory(t, c, "food_dining"), "Zqlunch client")
	photo := uploadFile(t, c, "transaction_attachment", "taxi.png", "image/png", mediaPNG(t, 60, 40))
	invoice := uploadFile(t, c, "transaction_attachment", "lunch.pdf", "application/pdf", smallPDF(t, "LUNCH-INVOICE"))
	c.Do(t, http.MethodPost, "/transactions/"+e1+"/attachments", map[string]any{"file_id": photo}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/transactions/"+e2+"/attachments", map[string]any{"file_id": invoice}).Expect(t, http.StatusOK)
	cl := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Trip", "payer_name": "Acme", "currency": "INR", "notes": "Zqnotes cost centre",
		"items": []any{map[string]any{"transaction_id": e1}, map[string]any{"transaction_id": e2}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	id := cl["id"].(string)

	open := func(p map[string]any, file string) []byte {
		t.Helper()
		path := "/claims/" + id + "/packs/" + p["id"].(string) + "/access"
		other.Do(t, http.MethodPost, path, map[string]any{"file": file}).Expect(t, http.StatusNotFound)
		acc := c.Do(t, http.MethodPost, path, map[string]any{"file": file}).Expect(t, http.StatusOK).Data()
		if !strings.Contains(acc["url"].(string), "sig=") || acc["expires_at"] == nil {
			t.Fatalf("access = %v", acc)
		}
		return ownDownload(t, s, acc["url"].(string))
	}
	// Nothing ticked: the summary table alone.
	r := c.Do(t, http.MethodPost, "/claims/"+id+"/packs", map[string]any{"parts": []string{}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	if strings.Contains(string(r.Raw), "http") || strings.Contains(string(r.Raw), `"url"`) {
		t.Fatalf("a claim pack answered a link: %s", r.Raw)
	}
	bare := r.Data()
	raw := open(bare, "pdf")
	txt := pdfText(t, raw)
	if !strings.Contains(txt, "Trip") || !strings.Contains(txt, "1200.00") {
		t.Fatalf("summary pack:\n%s", txt)
	}
	for _, unticked := range []string{"Zqtaxi", "Zqlunch", "Travel", "Zqnotes", "Receipts in this pack"} {
		if strings.Contains(txt, unticked) {
			t.Fatalf("summary pack includes unticked %q:\n%s", unticked, txt)
		}
	}
	if bytes.Contains(raw, []byte("/EmbeddedFile")) || bytes.Contains(raw, []byte("/DCTDecode")) {
		t.Fatal("receipts in a pack without receipts ticked")
	}
	c.Do(t, http.MethodPost, "/claims/"+id+"/packs/"+bare["id"].(string)+"/access", map[string]any{"file": "csv"}).Expect(t, http.StatusNotFound)

	// Receipts, descriptions and the CSV.
	full := c.Do(t, http.MethodPost, "/claims/"+id+"/packs", map[string]any{"parts": []string{"csv", "receipts", "descriptions"}}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()
	if strings.Join(ownStrs(full["parts"]), ",") != "receipts,descriptions,csv" || full["has_csv"] != true {
		t.Fatalf("parts = %v", full)
	}
	raw = open(full, "pdf")
	txt = pdfText(t, raw)
	if !strings.Contains(txt, "Zqtaxi") || !strings.Contains(txt, "Zqlunch") || strings.Contains(txt, "Travel") || strings.Contains(txt, "Zqnotes") {
		t.Fatalf("full pack:\n%s", txt)
	}
	if !bytes.Contains(raw, []byte("/EmbeddedFile")) || !bytes.Contains(raw, []byte("/DCTDecode")) {
		t.Fatal("the PDF receipt is not attached or the picture is not a page")
	}
	csv := string(open(full, "csv"))
	if !strings.Contains(csv, "Zqtaxi") || strings.Contains(csv, "Travel") {
		t.Fatalf("csv = %s", csv)
	}
	// Categories and notes when ticked; a ticked empty part is refused.
	cn := c.Do(t, http.MethodPost, "/claims/"+id+"/packs", map[string]any{"parts": []string{"categories", "notes"}}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()
	if txt = pdfText(t, open(cn, "pdf")); !strings.Contains(txt, "Travel") || !strings.Contains(txt, "Zqnotes") || strings.Contains(txt, "Zqtaxi") {
		t.Fatalf("categories pack:\n%s", txt)
	}
	plain := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Plain", "payer_name": "Acme", "currency": "INR",
		"items": []any{map[string]any{"transaction_id": rcExpense(t, c, bank, "10", today.Format(day), "", "x")}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	ttExpectCode(t, c.Do(t, http.MethodPost, "/claims/"+plain["id"].(string)+"/packs", map[string]any{"parts": []string{"receipts"}}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "claim_part_empty")
	if packs := rcGet(t, c, id)["packs"].([]any); len(packs) != 3 {
		t.Fatalf("packs = %d", len(packs))
	}
	other.Do(t, http.MethodPost, "/claims/"+id+"/packs", map[string]any{"parts": []string{}}, "Idempotency-Key", key()).Expect(t, http.StatusNotFound)
}

// "A claim has been waiting for {n} days" is sent once, 30 days after
// submission, never when the person turned it off.
func TestReimbursementClaimReminderSentOnce(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "waiter"))
	today := istToday(t)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	mk := func(title string) string {
		cl := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": title, "payer_name": "Acme", "currency": "INR",
			"items": []any{map[string]any{"transaction_id": rcExpense(t, c, bank, "100", today.AddDate(0, 0, -40).Format(day), "", "x")}}}, "Idempotency-Key", key()).
			Expect(t, http.StatusCreated).Data()
		rcPost(t, c, cl["id"].(string), "submit", map[string]any{"submitted_on": today.AddDate(0, 0, -29).Format(day)}, http.StatusOK)
		return cl["id"].(string)
	}
	id := mk("Waiting")
	count := func() []map[string]any {
		var out []map[string]any
		for _, x := range c.Do(t, http.MethodGet, "/notifications?limit=50", nil).Expect(t, http.StatusOK).List() {
			if n := x.(map[string]any); n["category"] == "claims" {
				out = append(out, n)
			}
		}
		return out
	}
	run := func() {
		if err := s.WorkerSvcs.Claims.Reminders(context.Background()); err != nil {
			t.Fatal(err)
		}
		s.RunJobs(t)
	}
	run()
	if n := count(); len(n) != 0 {
		t.Fatalf("reminded before 30 days: %v", n)
	}
	at := time.Now().Add(48 * time.Hour)
	s.WorkerSvcs.Claims.Now = func() time.Time { return at }
	defer func() { s.WorkerSvcs.Claims.Now = nil }()
	run()
	run()
	n := count()
	if len(n) != 1 || !strings.HasPrefix(n[0]["title"].(string), "A claim has been waiting for 3") || !strings.HasSuffix(n[0]["deep_link"].(string), "/claims/"+id) {
		t.Fatalf("reminders = %v", n)
	}
	// Turned off: no reminder for another waiting claim.
	st := c.Do(t, http.MethodGet, "/claims/settings", nil).Data()
	c.Do(t, http.MethodPatch, "/claims/settings", map[string]any{"version": st["version"], "reminders_enabled": false}).Expect(t, http.StatusOK)
	mk("Quiet")
	run()
	if len(count()) != 1 {
		t.Fatal("reminded although turned off")
	}
}

// Caps (200 open claims, shown in /limits), the export and deletion.
func TestReimbursementClaimsCapsExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "capper")
	c, _ := s.Login(t, addr)
	me := c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()
	uid := me["account"].(map[string]any)["id"].(string)
	lim := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()
	if lim["max_open_claims"].(float64) != 200 || lim["max_reimbursement_payers"].(float64) != 200 {
		t.Fatalf("limits = %v %v", lim["max_open_claims"], lim["max_reimbursement_payers"])
	}
	first := c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "First", "payer_name": "Acme", "currency": "INR", "notes": "Zqexportnote"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	s.Env.ExecWorker(t, `insert into reimbursement_claims (user_id, payer_id, title, currency)
		select $1, $2, 'Filler ' || g, 'INR' from generate_series(1, 199) g`, uid, first["payer_id"])
	ttExpectCode(t, c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Over", "payer_name": "Acme", "currency": "INR"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "record_limit_reached")
	// A cancelled claim no longer counts.
	rcPost(t, c, first["id"].(string), "cancel", nil, http.StatusOK)
	c.Do(t, http.MethodPost, "/claims", map[string]any{"title": "Fits", "payer_name": "Acme", "currency": "INR"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)

	// Export.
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
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(b)
	}
	for _, sec := range []string{"reimbursement_claims", "reimbursement_claim_items", "reimbursement_claim_payments", "reimbursement_claim_events",
		"reimbursement_claim_packs", "reimbursement_claim_reminders", "reimbursable_expenses", "reimbursement_payers", "reimbursement_settings"} {
		if _, ok := files[sec+".json"]; !ok {
			t.Errorf("export misses %s", sec)
		}
	}
	if !strings.Contains(files["reimbursement_claims.json"], "Zqexportnote") {
		t.Fatal("export misses the claim")
	}

	// Deletion removes every record.
	s.Env.ExecWorker(t, `insert into account_deletion_requests (user_id, status, scheduled_for) values ($1, 'scheduled', now() - interval '1 minute')`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'rc-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"reimbursement_claims", "reimbursement_claim_events", "reimbursable_expenses", "reimbursement_payers", "reimbursement_settings"} {
		if n := ownWorkerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, uid); n != 0 {
			t.Errorf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}
