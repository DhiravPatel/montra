package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/loancalc"
	"montra/backend/internal/testutil/apitest"
)

// Loans & EMI Planner (docs/WAVE3_FEATURES.md §1, ADR-059).

const loanEMIDay = 10

// loanFirstDue is the 10th of the month `back` months before today's (IST).
func loanFirstDue(t *testing.T, back int) time.Time {
	today := istToday(t)
	return time.Date(today.Year(), today.Month()-time.Month(back), loanEMIDay, 0, 0, 0, 0, time.UTC)
}

func loanDue(first time.Time, n int) time.Time { return loancalc.Due(first, loanEMIDay, n) }

func loanBody(acct string, first time.Time, extra map[string]any) map[string]any {
	b := map[string]any{"lender_label": "SBI Home Loan", "loan_type": "home", "account_id": acct, "principal": "300000", "annual_rate": "10.5",
		"start_on": first.AddDate(0, -1, 5).Format(day), "emi_day": loanEMIDay, "first_due_on": first.Format(day), "tenure_months": 24}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func loanCreate(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/loans", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func loanGet(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/loans/"+id, nil).Expect(t, http.StatusOK).Data()
}

func loanSchedule(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/loans/"+id+"/schedule", nil).Expect(t, http.StatusOK).Data()
}

func loanRows(sched map[string]any) []map[string]any {
	var out []map[string]any
	for _, r := range sched["rows"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func loanRow(sched map[string]any, n int) map[string]any {
	for _, r := range loanRows(sched) {
		if int(r["number"].(float64)) == n {
			return r
		}
	}
	return nil
}

// loanEvent records an event with the loan's current version.
func loanEvent(t *testing.T, c *apitest.Client, id string, body map[string]any) *apitest.Response {
	t.Helper()
	if _, ok := body["version"]; !ok {
		body["version"] = loanGet(t, c, id)["version"]
	}
	return c.Do(t, http.MethodPost, "/loans/"+id+"/events", body, "Idempotency-Key", key())
}

func loanCode(t *testing.T, r *apitest.Response, status int, code string) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("expected HTTP %d (%s), got %d: %s", status, code, r.Status, r.Raw)
	}
	if got, _ := convDetail(t, r); got != code {
		t.Fatalf("expected detail %q, got %q: %s", code, got, r.Raw)
	}
}

// loanBalances snapshots every account balance of the caller.
func loanBalances(t *testing.T, c *apitest.Client) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, a := range c.Do(t, http.MethodGet, "/accounts?include_archived=true", nil).Expect(t, http.StatusOK).List() {
		m := a.(map[string]any)
		out[m["id"].(string)] = money(m, "balance")
	}
	return out
}

func minorOf(m map[string]any, field string) int64 {
	return int64(m[field].(map[string]any)["amount_minor"].(float64))
}

func rupees(minor int64) string {
	return strconv.FormatInt(minor/100, 10) + "." + fmt.Sprintf("%02d", minor%100)
}

// The schedule is exact and ends at zero; EMI payments are linked by
// suggestion (same account or payee, ±1 %, ±5 days) or by hand, partially
// or in full, and linking never changes any account balance. Statuses
// follow the due dates; idempotent creates, versioned edits, secrets and
// masked references refused, and everyone else gets 404 on every route.
func TestLoanScheduleLinksNeverChangeBalances(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "loans"))
	other, _ := s.Login(t, s.Register(t, "loansnoop"))
	today := istToday(t)
	bank := createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "1000000",
		"opening_date": today.AddDate(-1, 0, 0).Format(day)})["id"].(string)
	acct := createAccount(t, c, map[string]any{"name": "Home loan", "account_type": "loan", "currency": "INR", "opening_balance": "-300000",
		"opening_date": today.AddDate(-1, 0, 0).Format(day)})["id"].(string)
	first := loanFirstDue(t, 4)
	body := loanBody(acct, first, nil)

	// The live preview: an exact schedule that ends at zero.
	pv := c.Do(t, http.MethodPost, "/loans/preview", body).Expect(t, http.StatusOK).Data()
	wantEMI, _ := loancalc.EMI(30_000_000, 105_000, 24)
	if minorOf(pv, "emi") != wantEMI || int(pv["tenure_months"].(float64)) != 24 {
		t.Fatalf("preview EMI %v want %d", pv["emi"], wantEMI)
	}
	rows := pv["rows"].([]any)
	var sumP, sumI int64
	for _, x := range rows {
		r := x.(map[string]any)
		sumP += minorOf(r, "principal")
		sumI += minorOf(r, "interest")
	}
	last := rows[len(rows)-1].(map[string]any)
	totals := pv["totals"].(map[string]any)
	if money(last, "closing") != "0.00" || sumP != 30_000_000 || sumI != minorOf(totals, "interest") || last["kind"] != "final" {
		t.Fatalf("preview does not end at zero: last %v Σprincipal %d Σinterest %d totals %v", last, sumP, sumI, totals)
	}
	figures := map[string]map[string]any{}
	for _, e := range pv["explanations"].([]any) {
		figures[e.(map[string]any)["figure"].(string)] = e.(map[string]any)
	}
	if e := figures["emi"]; e == nil || e["rounding"] != "up" || e["exact"] == nil || !strings.Contains(e["formula"].(string), "(1 + r)ⁿ") ||
		e["result"] != rupees(wantEMI) {
		t.Fatalf("EMI explanation %v", e)
	}
	for _, f := range []string{"total_interest", "total_paid", "rounding_difference", "end_date"} {
		if figures[f] == nil {
			t.Fatalf("no %s explanation", f)
		}
	}

	// Create (idempotent), and the saved schedule equals the preview.
	k := key()
	created := c.Do(t, http.MethodPost, "/loans", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	loan := created.Data()
	id := loan["id"].(string)
	again := c.Do(t, http.MethodPost, "/loans", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Data()["id"] != id || again.Headers.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay %v", again.Data())
	}
	sched := loanSchedule(t, c, id)
	for i, x := range loanRows(sched) {
		p := rows[i].(map[string]any)
		for _, f := range []string{"installment", "interest", "principal", "closing"} {
			if money(x, f) != money(p, f) {
				t.Fatalf("row %d %s %s != preview %s", i+1, f, money(x, f), money(p, f))
			}
		}
	}
	if loan["state"] != "active" || loan["currency"] != "INR" || loan["method"] != "formula" {
		t.Fatalf("loan %v", loan)
	}
	// The schedule sits beside the ledger: the account still says 3,00,000.
	ac := loan["account"].(map[string]any)
	if money(ac, "account_owed") != "300000.00" || ac["matches"] != false || money(ac, "adjust_target_balance") != "-"+money(ac, "schedule_outstanding") {
		t.Fatalf("account check %v", ac)
	}
	if balance(t, c, acct) != "-300000.00" {
		t.Fatalf("creating a loan changed the account: %s", balance(t, c, acct))
	}

	// Statuses: installments already due are overdue until covered.
	for _, r := range loanRows(sched) {
		n := int(r["number"].(float64))
		due := loanDue(first, n)
		want := "upcoming"
		switch {
		case today.After(due):
			want = "overdue"
		case !due.After(today.AddDate(0, 0, 5)):
			want = "due"
		}
		if r["status"] != want {
			t.Fatalf("row %d due %s status %s, want %s", n, due.Format(day), r["status"], want)
		}
	}

	emi := wantEMI
	before := loanBalances(t, c)
	// EMI #1 paid by transfer into the loan account (same account); EMI #2
	// as an expense to the lender within 1 % (same payee); decoys outside
	// the rule are not suggested.
	tr := c.Do(t, http.MethodPost, "/transactions/transfers", map[string]any{"from_account_id": bank, "to_account_id": acct,
		"amount": rupees(emi), "local_date": loanDue(first, 1).AddDate(0, 0, 2).Format(day), "description": "EMI"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	inflow := tr["to_transaction_id"].(string)
	payee := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": rupees(emi + emi/200),
		"merchant_name": "SBI Home Loan EMI", "local_date": loanDue(first, 2).AddDate(0, 0, -3).Format(day)})["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": rupees(emi + emi/50), "merchant_name": "SBI Home Loan",
		"local_date": loanDue(first, 3).Format(day)})
	createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": rupees(emi), "merchant_name": "SBI Home Loan",
		"local_date": loanDue(first, 3).AddDate(0, 0, 7).Format(day)})
	afterTx := loanBalances(t, c)
	sg := c.Do(t, http.MethodGet, "/loans/"+id+"/suggestions", nil).Expect(t, http.StatusOK).Data()
	if sg["rule_code"] != "same_account_or_payee_1pct_5days" {
		t.Fatalf("rule %v", sg)
	}
	found := map[int]map[string]any{}
	for _, x := range sg["suggestions"].([]any) {
		m := x.(map[string]any)
		found[int(m["installment_number"].(float64))] = m
	}
	c1 := found[1]["candidates"].([]any)[0].(map[string]any)
	c2 := found[2]["candidates"].([]any)[0].(map[string]any)
	if c1["transaction_id"] != inflow || c1["reasons"].([]any)[0] != "same_account" || int(c1["days_off"].(float64)) != 2 {
		t.Fatalf("EMI #1 suggestion %v", found[1])
	}
	if c2["transaction_id"] != payee || c2["reasons"].([]any)[0] != "same_payee" || int64(c2["amount_off_bp"].(float64)) != (emi/200)*10_000/emi {
		t.Fatalf("EMI #2 suggestion %v", found[2])
	}
	if f3, ok := found[3]; ok {
		t.Fatalf("decoys suggested for #3: %v", f3)
	}
	if len(found[1]["candidates"].([]any)) != 1 {
		t.Fatalf("the transfer's outgoing leg was suggested too: %v", found[1])
	}

	// "This is EMI #1 / #2": linking never changes any balance.
	ver := loanGet(t, c, id)["version"]
	lk := key()
	linked := c.Do(t, http.MethodPost, "/loans/"+id+"/links", map[string]any{"version": ver, "links": []map[string]any{
		{"installment_number": 1, "transaction_id": inflow, "source": "suggestion"},
		{"installment_number": 2, "transaction_id": payee, "source": "suggestion", "amount": rupees(emi)}}}, "Idempotency-Key", lk).
		Expect(t, http.StatusCreated).Data()
	if replay := c.Do(t, http.MethodPost, "/loans/"+id+"/links", map[string]any{"version": ver, "links": []map[string]any{
		{"installment_number": 1, "transaction_id": inflow, "source": "suggestion"},
		{"installment_number": 2, "transaction_id": payee, "source": "suggestion", "amount": rupees(emi)}}}, "Idempotency-Key", lk).
		Expect(t, http.StatusCreated); replay.Headers.Get("Idempotent-Replayed") != "true" {
		t.Fatal("link replay")
	}
	if got := loanBalances(t, c); !sameMap(got, afterTx) {
		t.Fatalf("linking changed balances: %v → %v", afterTx, got)
	}
	if !sameMap(withoutKeys(before, bank, acct), withoutKeys(afterTx, bank, acct)) {
		t.Fatal("unrelated accounts changed")
	}
	sched = loanSchedule(t, c, id)
	if loanRow(sched, 1)["status"] != "paid" || loanRow(sched, 2)["status"] != "paid" || int(linked["paid_installments"].(float64)) != 2 {
		t.Fatalf("paid rows %v %v", loanRow(sched, 1), loanRow(sched, 2))
	}
	if l := loanRow(sched, 2)["links"].([]any)[0].(map[string]any); money(l, "amount") != rupees(emi) || l["counts"] != true {
		t.Fatalf("link %v", l)
	}
	// Partial payment: half of EMI #3 (overdue, partly paid).
	half := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": rupees(emi / 2), "merchant_name": "Branch",
		"local_date": loanDue(first, 3).Format(day)})["id"].(string)
	withHalf := loanBalances(t, c)
	c.Do(t, http.MethodPost, "/loans/"+id+"/links", map[string]any{"version": loanGet(t, c, id)["version"], "links": []map[string]any{
		{"installment_number": 3, "transaction_id": half}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	r3 := loanRow(loanSchedule(t, c, id), 3)
	if r3["status"] != "overdue" || minorOf(r3, "paid_amount") != emi/2 {
		t.Fatalf("partial #3 %v", r3)
	}
	// The same transaction cannot pay more than it is.
	loanCode(t, c.Do(t, http.MethodPost, "/loans/"+id+"/links", map[string]any{"version": loanGet(t, c, id)["version"], "links": []map[string]any{
		{"installment_number": 4, "transaction_id": half, "amount": rupees(emi / 2)}}}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "link_exceeds_transaction")
	// Unlink keeps the history and changes nothing else.
	linkID := r3["links"].([]any)[0].(map[string]any)["id"].(string)
	c.Do(t, http.MethodDelete, "/loans/"+id+"/links/"+linkID+"?version="+itoaAny(loanGet(t, c, id)["version"]), nil).Expect(t, http.StatusOK)
	if r3 = loanRow(loanSchedule(t, c, id), 3); minorOf(r3, "paid_amount") != 0 {
		t.Fatalf("unlinked #3 %v", r3)
	}
	if got := loanBalances(t, c); !sameMap(got, withHalf) {
		t.Fatalf("linking or unlinking changed balances: %v → %v", withHalf, got)
	}
	var removed int
	if err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `select count(*) from loan_installment_links where loan_id = $1 and removed_at is not null`, id).Scan(&removed)
	}); err != nil || removed != 1 {
		t.Fatalf("removed links %d (%v)", removed, err)
	}
	tl := c.Do(t, http.MethodGet, "/loans/"+id+"/timeline", nil).Expect(t, http.StatusOK).List()
	kinds := map[string]bool{}
	for _, e := range tl {
		kinds[e.(map[string]any)["kind"].(string)] = true
	}
	if !kinds["created"] || !kinds["links_added"] || !kinds["link_removed"] {
		t.Fatalf("timeline %v", kinds)
	}

	// Versioned edits; masked references; secrets; liability accounts only.
	upd := loanBody(acct, first, map[string]any{"version": 1, "lender_label": "SBI Home Loan", "notes": "Floating rate"})
	if got := c.Do(t, http.MethodPatch, "/loans/"+id, upd).Expect(t, http.StatusConflict).ErrorCode(); got != "VERSION_CONFLICT" {
		t.Fatalf("stale edit %s", got)
	}
	upd["version"] = loanGet(t, c, id)["version"]
	if d := c.Do(t, http.MethodPatch, "/loans/"+id, upd).Expect(t, http.StatusOK).Data(); d["terms"].(map[string]any)["notes"] != "Floating rate" {
		t.Fatalf("edit %v", d["terms"])
	}
	loanCode(t, c.Do(t, http.MethodPost, "/loans", loanBody(acct, first, map[string]any{"lender_ref": "50100012345678"}), "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "masked_only")
	loanCode(t, c.Do(t, http.MethodPost, "/loans", loanBody(acct, first, map[string]any{"notes": "loan account 5010 0012 3456 78"}),
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "contains_secret")
	loanCode(t, c.Do(t, http.MethodPost, "/loans", loanBody(bank, first, nil), "Idempotency-Key", key()), http.StatusUnprocessableEntity,
		"account_not_liability")
	if d := loanCreate(t, c, loanBody(acct, first, map[string]any{"lender_ref": "5678", "lender_label": "Second"})); d["lender_ref"] != "5678" {
		t.Fatalf("ref %v", d["lender_ref"])
	}

	// Search by lender label, the calendar, the dashboard widget and limits.
	res := c.Do(t, http.MethodGet, "/search?q=SBI&scope=loans", nil).Expect(t, http.StatusOK).Data()
	if hits := res["loans"].([]any); len(hits) != 1 || hits[0].(map[string]any)["id"] != id || hits[0].(map[string]any)["state"] != "active" {
		t.Fatalf("search %v", res["loans"])
	}
	if hits := other.Do(t, http.MethodGet, "/search?q=SBI&scope=loans", nil).Expect(t, http.StatusOK).Data()["loans"].([]any); len(hits) != 0 {
		t.Fatalf("someone else found the loan: %v", hits)
	}
	from, to := loanDue(first, 1), loanDue(first, 1).AddDate(0, 2, 0)
	cal := c.Do(t, http.MethodGet, "/calendar?from="+from.Format(day)+"&to="+to.Format(day), nil).Expect(t, http.StatusOK).List()
	var emis int
	for _, x := range cal {
		m := x.(map[string]any)
		if m["kind"] == "emi_due" && m["entity_id"] == id {
			emis++
			if m["entity_type"] != "loan" || (m["date"] == loanDue(first, 1).Format(day) && m["status"] != "paid") {
				t.Fatalf("calendar item %v", m)
			}
		}
	}
	if emis < 2 {
		t.Fatalf("calendar has %d EMIs: %v", emis, cal)
	}
	widgets := c.Do(t, http.MethodGet, "/dashboard/widgets", nil).Expect(t, http.StatusOK).List()
	hasWidget := false
	for _, w := range widgets {
		hasWidget = hasWidget || w.(map[string]any)["key"] == "loans"
	}
	sum := c.Do(t, http.MethodGet, "/loans/summary", nil).Expect(t, http.StatusOK).Data()
	if !hasWidget || int(sum["active_count"].(float64)) != 2 || sum["next_emi"] == nil || len(sum["outstanding"].([]any)) != 1 {
		t.Fatalf("widget %v summary %v", hasWidget, sum)
	}
	if lim := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); int(lim["max_active_loans"].(float64)) != 50 {
		t.Fatalf("limits %v", lim["max_active_loans"])
	}

	// Anyone else: 404 on every route.
	v := loanGet(t, c, id)["version"]
	for _, r := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/loans/" + id, nil}, {http.MethodGet, "/loans/" + id + "/schedule", nil}, {http.MethodGet, "/loans/" + id + "/timeline", nil},
		{http.MethodGet, "/loans/" + id + "/suggestions", nil}, {http.MethodGet, "/loans/" + id + "/financial-years", nil},
		{http.MethodPatch, "/loans/" + id, loanBody(acct, first, map[string]any{"version": v})},
		{http.MethodPost, "/loans/" + id + "/archive", map[string]any{"version": v}},
		{http.MethodPost, "/loans/" + id + "/unarchive", map[string]any{"version": v}},
		{http.MethodPost, "/loans/" + id + "/what-if", map[string]any{"events": []map[string]any{{"kind": "prepayment", "on": today.Format(day), "amount": "100"}}}},
		{http.MethodPost, "/loans/" + id + "/events", map[string]any{"version": v, "kind": "foreclosure", "on": today.Format(day)}},
		{http.MethodPost, "/loans/" + id + "/links", map[string]any{"version": v, "links": []map[string]any{{"installment_number": 1, "transaction_id": inflow}}}},
		{http.MethodDelete, "/loans/" + id + "/links/" + linkID + "?version=" + itoaAny(v), nil},
		{http.MethodPut, "/loans/" + id + "/lender-schedule", map[string]any{"version": v, "rows": []map[string]any{{"number": 1, "due_on": today.Format(day),
			"interest": "1", "principal": "1"}}}},
		{http.MethodPost, "/loans/" + id + "/use-formula", map[string]any{"version": v}},
		{http.MethodPost, "/loans/" + id + "/events/" + uuid.NewString() + "/void", map[string]any{"version": v}},
	} {
		if got := other.Do(t, r.method, r.path, r.body, "Idempotency-Key", key()); got.Status != http.StatusNotFound {
			t.Fatalf("%s %s by someone else = %d %s", r.method, r.path, got.Status, got.Raw)
		}
	}
	if l := other.Do(t, http.MethodGet, "/loans?status=all", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("someone else lists %d loans", len(l))
	}
}

// What-ifs are never saved; recording the same prepayment or rate change
// gives exactly the previewed schedule, and the interest saved is exactly
// the difference of the two schedules. Rules refuse what cannot work;
// planned events, voids and a foreclosure (which closes the loan) follow.
func TestLoanPrepaymentAndRateChangePreviewEqualApplied(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "loanevents"))
	today := istToday(t)
	acct := createAccount(t, c, map[string]any{"name": "Car loan", "account_type": "loan", "currency": "INR", "opening_balance": "-800000"})["id"].(string)
	first := loanFirstDue(t, 6)
	loan := loanCreate(t, c, loanBody(acct, first, map[string]any{"lender_label": "Axis Car Loan", "loan_type": "car", "principal": "800000",
		"annual_rate": "9", "tenure_months": 84}))
	id := loan["id"].(string)
	base := loanSchedule(t, c, id)
	// Pay 50,000 extra after EMI #3: never saved.
	prepay := map[string]any{"kind": "prepayment", "on": loanDue(first, 3).AddDate(0, 0, 2).Format(day), "amount": "50000", "mode": "reduce_tenure"}
	wi := c.Do(t, http.MethodPost, "/loans/"+id+"/what-if", map[string]any{"events": []map[string]any{prepay}}).Expect(t, http.StatusOK).Data()
	if after := loanSchedule(t, c, id); after["schedule_version"] != base["schedule_version"] {
		t.Fatal("a what-if changed the loan")
	}
	b, a := wi["before"].(map[string]any), wi["after"].(map[string]any)
	saved := minorOf(b, "total_interest") - minorOf(a, "total_interest")
	if minorOf(wi, "interest_saved") != saved || saved <= 0 || minorOf(wi, "interest_saved") != minorOf(b, "remaining_interest")-minorOf(a, "remaining_interest") ||
		int(wi["months_saved"].(float64)) <= 0 || int(wi["from_installment"].(float64)) != 4 {
		t.Fatalf("what-if %v", wi)
	}
	var cmp map[string]any
	for _, e := range wi["explanations"].([]any) {
		if e.(map[string]any)["figure"] == "interest_saved" {
			cmp = e.(map[string]any)
		}
	}
	if cmp == nil || cmp["result"] != money(wi, "interest_saved") {
		t.Fatalf("interest saved explanation %v", cmp)
	}
	// Recording it gives exactly the previewed schedule.
	prepay["version"] = loanGet(t, c, id)["version"]
	loanEvent(t, c, id, prepay).Expect(t, http.StatusCreated)
	sameRows(t, loanSchedule(t, c, id), a)
	// A rate change from installment 10, keeping the EMI.
	rate := map[string]any{"kind": "rate_change", "annual_rate": "9.75", "from_installment": 10, "mode": "keep_emi"}
	wi = c.Do(t, http.MethodPost, "/loans/"+id+"/what-if", map[string]any{"events": []map[string]any{rate}}).Expect(t, http.StatusOK).Data()
	if minorOf(wi, "interest_saved") >= 0 || minorOf(wi["after"].(map[string]any), "emi") != minorOf(wi["before"].(map[string]any), "emi") {
		t.Fatalf("rate change what-if %v", wi)
	}
	loanEvent(t, c, id, rate).Expect(t, http.StatusCreated)
	sameRows(t, loanSchedule(t, c, id), wi["after"].(map[string]any))
	// Keeping an EMI that no longer covers the interest is refused (choose change_emi).
	loanCode(t, c.Do(t, http.MethodPost, "/loans/"+id+"/what-if", map[string]any{"events": []map[string]any{{"kind": "rate_change", "annual_rate": "95",
		"from_installment": 12, "mode": "keep_emi"}}}), http.StatusUnprocessableEntity, "emi_below_interest")
	c.Do(t, http.MethodPost, "/loans/"+id+"/what-if", map[string]any{"events": []map[string]any{{"kind": "rate_change", "annual_rate": "95",
		"from_installment": 12, "mode": "change_emi"}}}).Expect(t, http.StatusOK)
	// Prepaying everything is a foreclosure; nothing before the first EMI.
	loanCode(t, loanEvent(t, c, id, map[string]any{"kind": "prepayment", "on": today.Format(day), "amount": "900000"}), http.StatusUnprocessableEntity,
		"prepayment_exceeds_balance")
	loanCode(t, loanEvent(t, c, id, map[string]any{"kind": "prepayment", "on": first.AddDate(0, 0, -3).Format(day), "amount": "100"}),
		http.StatusUnprocessableEntity, "before_first_installment")
	// A recorded payment is dated today or earlier; a planned one may be later.
	loanEvent(t, c, id, map[string]any{"kind": "prepayment", "on": today.AddDate(0, 0, 3).Format(day), "amount": "100"}).Expect(t, http.StatusUnprocessableEntity)
	// A moratorium skips installments (capitalized interest).
	wi = c.Do(t, http.MethodPost, "/loans/"+id+"/what-if", map[string]any{"events": []map[string]any{{"kind": "moratorium", "from_installment": 20,
		"months": 3}}}).Expect(t, http.StatusOK).Data()
	skipped := 0
	for _, r := range wi["after"].(map[string]any)["rows"].([]any) {
		if r.(map[string]any)["kind"] == "moratorium_capitalized" {
			skipped++
		}
	}
	if skipped != 3 || int(wi["months_saved"].(float64)) >= 0 {
		t.Fatalf("moratorium what-if: %d skipped, months saved %v", skipped, wi["months_saved"])
	}
	// "Pay 5,000 more every month" applied as a planned event, then voided.
	extra := map[string]any{"kind": "prepayment", "on": today.Format(day), "amount": "5000", "monthly": true}
	wi = c.Do(t, http.MethodPost, "/loans/"+id+"/what-if", map[string]any{"events": []map[string]any{extra}}).Expect(t, http.StatusOK).Data()
	extra["planned"] = true
	d := loanEvent(t, c, id, extra).Expect(t, http.StatusCreated).Data()
	sameRows(t, loanSchedule(t, c, id), wi["after"].(map[string]any))
	var planned string
	for _, e := range d["events"].([]any) {
		if m := e.(map[string]any); m["monthly"] == true && m["status"] == "planned" {
			planned = m["id"].(string)
		}
	}
	if planned == "" {
		t.Fatalf("no planned event in %v", d["events"])
	}
	loanCode(t, c.Do(t, http.MethodPost, "/loans/"+id+"/events/"+planned+"/confirm", map[string]any{"version": loanGet(t, c, id)["version"]}),
		http.StatusUnprocessableEntity, "event_not_planned")
	c.Do(t, http.MethodPost, "/loans/"+id+"/events/"+planned+"/void", map[string]any{"version": loanGet(t, c, id)["version"], "reason": "Changed my mind"}).
		Expect(t, http.StatusOK)
	sameRows(t, loanSchedule(t, c, id), wi["before"].(map[string]any))
	// Foreclosure records the charge and closes the loan; voiding it reopens.
	fc := loanEvent(t, c, id, map[string]any{"kind": "foreclosure", "on": today.Format(day), "amount": "2500"}).Expect(t, http.StatusCreated).Data()
	rows := loanRows(loanSchedule(t, c, id))
	lastRow := rows[len(rows)-1]
	if fc["state"] != "closed" || fc["closed_reason"] != "foreclosed" || lastRow["kind"] != "foreclosure" || money(lastRow, "charge") != "2500.00" ||
		money(lastRow, "closing") != "0.00" {
		t.Fatalf("foreclosed %v last %v", fc["state"], lastRow)
	}
	loanCode(t, loanEvent(t, c, id, map[string]any{"kind": "prepayment", "on": today.Format(day), "amount": "100"}), http.StatusUnprocessableEntity, "loan_closed")
	// A closed loan keeps its terms too.
	loanCode(t, c.Do(t, http.MethodPatch, "/loans/"+id, loanBody(acct, first, map[string]any{"version": fc["version"], "notes": "Too late"})),
		http.StatusUnprocessableEntity, "loan_closed")
	var fcID string
	for _, e := range fc["events"].([]any) {
		if m := e.(map[string]any); m["kind"] == "foreclosure" {
			fcID = m["id"].(string)
		}
	}
	re := c.Do(t, http.MethodPost, "/loans/"+id+"/events/"+fcID+"/void", map[string]any{"version": fc["version"]}).Expect(t, http.StatusOK).Data()
	if re["state"] != "active" {
		t.Fatalf("voided foreclosure: %v", re["state"])
	}
	// Archive keeps the record and hides it from the active list.
	c.Do(t, http.MethodPost, "/loans/"+id+"/archive", map[string]any{"version": re["version"]}).Expect(t, http.StatusOK)
	if l := c.Do(t, http.MethodGet, "/loans", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("archived loan listed as active: %v", l)
	}
	if l := c.Do(t, http.MethodGet, "/loans?status=archived", nil).Expect(t, http.StatusOK).List(); len(l) != 1 {
		t.Fatalf("archived list %v", l)
	}
	loanCode(t, loanEvent(t, c, id, map[string]any{"kind": "prepayment", "on": today.Format(day), "amount": "100"}), http.StatusUnprocessableEntity, "loan_archived")
}

// sameRows asserts that a saved schedule equals a comparison side's rows.
func sameRows(t *testing.T, sched map[string]any, side map[string]any) {
	t.Helper()
	got := loanRows(sched)
	want := side["rows"].([]any)
	if len(got) != len(want) {
		t.Fatalf("schedule has %d rows, preview %d", len(got), len(want))
	}
	for i := range got {
		w := want[i].(map[string]any)
		for _, f := range []string{"installment", "interest", "principal", "prepayment", "capitalized", "closing", "emi"} {
			if money(got[i], f) != money(w, f) {
				t.Fatalf("row %d %s %s != preview %s", i+1, f, money(got[i], f), money(w, f))
			}
		}
		if got[i]["due_on"] != w["due_on"] || got[i]["kind"] != w["kind"] {
			t.Fatalf("row %d %v/%v != %v/%v", i+1, got[i]["due_on"], got[i]["kind"], w["due_on"], w["kind"])
		}
	}
}

// Interest and principal per Indian financial year (April–March), as the
// Tax Saver reads them: scheduled figures, paid figures (interest first),
// recorded prepayments counted as principal paid.
func TestLoanFinancialYearTotals(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "loanfy")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	today := istToday(t)
	acct := createAccount(t, c, map[string]any{"name": "Edu loan", "account_type": "loan", "currency": "INR", "opening_balance": "-500000"})["id"].(string)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "900000",
		"opening_date": today.AddDate(-2, 0, 0).Format(day)})["id"].(string)
	first := loanFirstDue(t, 14)
	loan := loanCreate(t, c, loanBody(acct, first, map[string]any{"lender_label": "Edu", "loan_type": "education", "principal": "500000",
		"annual_rate": "8", "tenure_months": 36, "paid_through": 2}))
	id := loan["id"].(string)
	sched := loanSchedule(t, c, id)
	emi := minorOf(loanRow(sched, 3), "installment")
	// EMI #3 paid by link; EMI #4 half paid (interest first); a recorded prepayment.
	t3 := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": rupees(emi), "local_date": loanDue(first, 3).Format(day)})["id"].(string)
	t4 := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": rupees(emi / 2), "local_date": loanDue(first, 4).Format(day)})["id"].(string)
	c.Do(t, http.MethodPost, "/loans/"+id+"/links", map[string]any{"version": loanGet(t, c, id)["version"], "links": []map[string]any{
		{"installment_number": 3, "transaction_id": t3}, {"installment_number": 4, "transaction_id": t4}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	pre := loanDue(first, 5).AddDate(0, 0, 1)
	loanEvent(t, c, id, map[string]any{"kind": "prepayment", "on": pre.Format(day), "amount": "20000", "mode": "reduce_emi"}).Expect(t, http.StatusCreated)
	sched = loanSchedule(t, c, id)
	type fy struct{ intS, prinS, intP, prinP int64 }
	want := map[int]*fy{}
	for _, r := range loanRows(sched) {
		dd, _ := time.Parse(day, r["due_on"].(string))
		y := loancalc.FYStart(dd)
		if want[y] == nil {
			want[y] = &fy{}
		}
		w := want[y]
		in, pr := minorOf(r, "interest"), minorOf(r, "principal")
		w.intS += in
		w.prinS += pr
		n := int(r["number"].(float64))
		switch {
		case n <= 3:
			w.intP += in
			w.prinP += pr
		case n == 4:
			i, p := loancalc.Allocate(emi/2, in, pr)
			w.intP += i
			w.prinP += p
		}
	}
	want[loancalc.FYStart(pre)].prinS += 2_000_000
	want[loancalc.FYStart(pre)].prinP += 2_000_000
	got := c.Do(t, http.MethodGet, "/loans/"+id+"/financial-years", nil).Expect(t, http.StatusOK).Data()
	if len(got["years"].([]any)) != len(want) || got["loan_type"] != "education" {
		t.Fatalf("years %v want %d", got["years"], len(want))
	}
	for _, x := range got["years"].([]any) {
		m := x.(map[string]any)
		w := want[int(m["start_year"].(float64))]
		if w == nil || minorOf(m, "interest_scheduled") != w.intS || minorOf(m, "principal_scheduled") != w.prinS || minorOf(m, "interest_paid") != w.intP ||
			minorOf(m, "principal_paid") != w.prinP {
			t.Fatalf("FY %v want %+v", m, w)
		}
		if !strings.HasPrefix(m["from"].(string), strconv.Itoa(int(m["start_year"].(float64)))+"-04-01") {
			t.Fatalf("FY bounds %v", m)
		}
	}
	// The Tax Saver's service function returns the same figures.
	y := loancalc.FYStart(loanDue(first, 3))
	err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		ys, err := s.WorkerSvcs.Loans.FinancialYearInTx(context.Background(), tx, uid, y)
		if err != nil {
			return err
		}
		if len(ys) != 1 || ys[0].LoanType != "education" || ys[0].InterestPaid.AmountMinor != want[y].intP || ys[0].PrincipalPaid.AmountMinor != want[y].prinP {
			t.Fatalf("FinancialYearInTx %+v want %+v", ys, want[y])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// EMI reminders fire exactly once each (durable sent-markers): due in 3
// days, overdue the day after, and "schedule changed" once per change,
// with the exact safe texts and an ID-only deep link.
func TestLoanRemindersSentExactlyOnce(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "loanremind"))
	acct := createAccount(t, c, map[string]any{"name": "Personal", "account_type": "loan", "currency": "INR", "opening_balance": "-120000"})["id"].(string)
	first := loanFirstDue(t, -1) // the 10th of next month
	loan := loanCreate(t, c, loanBody(acct, first, map[string]any{"lender_label": "Bajaj", "loan_type": "personal", "principal": "120000",
		"annual_rate": "14", "tenure_months": 12}))
	id := loan["id"].(string)
	ist := ttIST(t)
	run := func(at time.Time) {
		t.Helper()
		f := func() time.Time { return at }
		s.WorkerSvcs.Loans.Now = f
		for i := 0; i < 2; i++ {
			if err := s.WorkerSvcs.Loans.Reminders(context.Background()); err != nil {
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
			if !strings.HasPrefix(ev, "loan_") {
				continue
			}
			out[ev]++
			want := map[string]string{"loan_due_soon": "An EMI is due in 3 days.", "loan_overdue": "An EMI is overdue.",
				"loan_schedule_changed": "Your loan schedule changed."}[ev]
			if m["title"] != want || m["category"] != "loans" || m["deep_link"] != "/loans/"+id || strings.Contains(m["title"].(string)+m["body"].(string), "Bajaj") {
				t.Fatalf("notification %v", m)
			}
		}
		return out
	}
	due := loanDue(first, 1)
	at := func(d time.Time) time.Time { return time.Date(d.Year(), d.Month(), d.Day(), 9, 0, 0, 0, ist) }
	run(at(due.AddDate(0, 0, -3)))
	run(at(due.AddDate(0, 0, -3)))
	if n := notes(); n["loan_due_soon"] != 1 || n["loan_overdue"] != 0 {
		t.Fatalf("due soon %v", n)
	}
	run(at(due.AddDate(0, 0, 1)))
	run(at(due.AddDate(0, 0, 2)))
	if n := notes(); n["loan_due_soon"] != 1 || n["loan_overdue"] != 1 {
		t.Fatalf("overdue %v", n)
	}
	// A paid installment is never reminded.
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	due2 := loanDue(first, 2)
	pay := createTx(t, c, map[string]any{"type": "expense", "account_id": bank, "amount": money(loanRow(loanSchedule(t, c, id), 2), "installment"),
		"local_date": istToday(t).Format(day)})["id"].(string)
	c.Do(t, http.MethodPost, "/loans/"+id+"/links", map[string]any{"version": loanGet(t, c, id)["version"], "links": []map[string]any{
		{"installment_number": 2, "transaction_id": pay}}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated)
	run(at(due2.AddDate(0, 0, -3)))
	if n := notes(); n["loan_due_soon"] != 1 {
		t.Fatalf("a paid EMI was reminded: %v", n)
	}
	// Schedule changed: once per change.
	upd := loanBody(acct, first, map[string]any{"version": loanGet(t, c, id)["version"], "lender_label": "Bajaj", "loan_type": "personal",
		"principal": "120000", "annual_rate": "13.5", "tenure_months": 12})
	c.Do(t, http.MethodPatch, "/loans/"+id, upd).Expect(t, http.StatusOK)
	run(at(due2))
	run(at(due2))
	if n := notes(); n["loan_schedule_changed"] != 1 {
		t.Fatalf("schedule changed %v", n)
	}
	var markers int
	if err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `select count(*) from loan_reminders where loan_id = $1`, id).Scan(&markers)
	}); err != nil || markers != 3 {
		t.Fatalf("markers %d (%v)", markers, err)
	}
}

// Fair use (50 active loans), the data export and account deletion.
func TestLoanCapsExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "loancap")
	c, _ := s.Login(t, addr)
	uid := userID(t, s, addr)
	acct := createAccount(t, c, map[string]any{"name": "Loans", "account_type": "loan", "currency": "INR", "opening_balance": "-100000"})["id"].(string)
	first := loanFirstDue(t, 1)
	s.Env.ExecWorker(t, `insert into loans (user_id, account_id, lender_label, loan_type, currency, principal_minor, annual_rate_ppm, start_on,
		first_due_on, emi_day, tenure_months) select $1, $2, 'Old ' || g, 'other', 'INR', 100000, 100000, current_date - 60, current_date - 30, 10, 12
		from generate_series(1, 49) g`, uid, acct)
	last := loanCreate(t, c, loanBody(acct, first, map[string]any{"lender_label": "Fiftieth", "principal": "1000", "tenure_months": 12}))
	loanCode(t, c.Do(t, http.MethodPost, "/loans", loanBody(acct, first, map[string]any{"principal": "1000"}), "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "record_limit_reached")
	c.Do(t, http.MethodPost, "/loans/"+last["id"].(string)+"/archive", map[string]any{"version": last["version"]}).Expect(t, http.StatusOK)
	extra := loanCreate(t, c, loanBody(acct, first, map[string]any{"lender_label": "Fits again", "principal": "1000", "tenure_months": 6,
		"lender_ref": "A12"}))
	loanCode(t, c.Do(t, http.MethodPost, "/loans/"+last["id"].(string)+"/unarchive", map[string]any{"version": loanGet(t, c, last["id"].(string))["version"]}),
		http.StatusUnprocessableEntity, "record_limit_reached")
	c.Do(t, http.MethodPut, "/loans/planner/preset", map[string]any{"strategy": "snowball", "extra_monthly": "1000"}).Expect(t, http.StatusOK)

	// The export carries every loan record.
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
	for name, want := range map[string]string{"loans.json": "Fits again", "loan_installments.json": extra["id"].(string), "loan_timeline.json": "created",
		"loan_planner_presets.json": "snowball"} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.200q (want %q)", name, got, want)
		}
	}
	for _, name := range []string{"loan_events.json", "loan_lender_rows.json", "loan_installment_links.json", "loan_reminders.json"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("export has no %s", name)
		}
	}

	// Account deletion removes every loan record.
	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"loans", "loan_events", "loan_installments", "loan_lender_rows", "loan_installment_links", "loan_timeline",
		"loan_reminders", "loan_planner_presets"} {
		if n := ownWorkerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, uid); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}

// The lender's own schedule with Montra's difference, a no-cost EMI's real
// cost, and the debt-free planner (total interest = Σ monthly rows).
func TestLoanLenderScheduleNoCostAndPlanner(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "loanplan"))
	today := istToday(t)
	acct := createAccount(t, c, map[string]any{"name": "Two-wheeler", "account_type": "loan", "currency": "INR", "opening_balance": "-60000"})["id"].(string)
	card := createAccount(t, c, map[string]any{"name": "Card", "account_type": "credit_card", "currency": "INR", "opening_balance": "-40000",
		"credit_limit": "100000"})["id"].(string)
	usd := createAccount(t, c, map[string]any{"name": "US loan", "account_type": "loan", "currency": "USD", "opening_balance": "-1000"})["id"].(string)
	first := loanFirstDue(t, 1)
	loan := loanCreate(t, c, loanBody(acct, first, map[string]any{"lender_label": "Hero FinCorp", "loan_type": "two_wheeler", "principal": "60000",
		"annual_rate": "12", "tenure_months": 6}))
	id := loan["id"].(string)
	usdLoan := loanCreate(t, c, loanBody(usd, first, map[string]any{"lender_label": "US", "principal": "1000", "annual_rate": "5", "tenure_months": 12}))["id"].(string)

	// The lender's table pasted as CSV (a rupee more interest in month 1, a rupee less in month 2).
	formula := loanRows(loanSchedule(t, c, id))
	var csv strings.Builder
	csv.WriteString("EMI No,Due Date,EMI,Interest,Principal\n")
	for i, r := range formula {
		in := minorOf(r, "interest")
		inst := minorOf(r, "installment")
		switch i {
		case 0:
			in, inst = in+100, inst+100
		case 1:
			in, inst = in-100, inst-100
		}
		dd, _ := time.Parse(day, r["due_on"].(string))
		csv.WriteString(strconv.Itoa(i+1) + "," + dd.Format("02/01/2006") + ",\"" + rupees(inst) + "\"," + rupees(in) + "," + money(r, "principal") + "\n")
	}
	parsed := c.Do(t, http.MethodPost, "/loans/lender-schedule/parse", map[string]any{"currency": "INR", "csv": csv.String()}).Expect(t, http.StatusOK).Data()
	if len(parsed["rows"].([]any)) != 6 || len(parsed["problems"].([]any)) != 0 {
		t.Fatalf("parsed %v", parsed)
	}
	var rows []map[string]any
	for _, x := range parsed["rows"].([]any) {
		r := x.(map[string]any)
		rows = append(rows, map[string]any{"number": r["number"], "due_on": r["due_on"], "installment": money(r, "installment"),
			"interest": money(r, "interest"), "principal": money(r, "principal")})
	}
	d := c.Do(t, http.MethodPut, "/loans/"+id+"/lender-schedule", map[string]any{"version": loanGet(t, c, id)["version"], "rows": rows}).
		Expect(t, http.StatusOK).Data()
	if d["method"] != "lender_schedule" || !loanHas(d["warnings"], "lender_formula_differs") {
		t.Fatalf("lender detail %v %v", d["method"], d["warnings"])
	}
	ls := loanSchedule(t, c, id)
	if r1 := loanRow(ls, 1)["formula"].(map[string]any); money(r1, "interest_diff") != "1.00" || money(loanRow(ls, 2)["formula"].(map[string]any), "interest_diff") != "-1.00" {
		t.Fatalf("row differences %v", r1)
	}
	if lsum := ls["lender"].(map[string]any); money(lsum, "difference") != "0.00" || int(lsum["rows_differing"].(float64)) != 2 ||
		money(lsum, "principal_difference") != "0.00" {
		t.Fatalf("lender summary %v", lsum)
	}
	// A lender schedule takes no rate change (the lender's table decides).
	loanCode(t, loanEvent(t, c, id, map[string]any{"kind": "rate_change", "annual_rate": "13", "from_installment": 3}), http.StatusUnprocessableEntity,
		"event_not_supported")
	c.Do(t, http.MethodPost, "/loans/"+id+"/use-formula", map[string]any{"version": loanGet(t, c, id)["version"]}).Expect(t, http.StatusOK)

	// No-cost EMI: the installments add up to the price; the real cost is the fee plus GST.
	nc := loanCreate(t, c, loanBody(acct, first, map[string]any{"lender_label": "Phone EMI", "loan_type": "no_cost_emi", "principal": "30000",
		"annual_rate": "15", "tenure_months": 6, "processing_fee": "199", "gst": "120"}))
	ncd := nc["no_cost"].(map[string]any)
	tot := nc["totals"].(map[string]any)
	if money(ncd, "price") != "30000.00" || money(tot, "installments") != "30000.00" || money(ncd, "discount") != money(tot, "interest") ||
		money(ncd, "real_cost") != "319.00" || minorOf(ncd, "financed")+minorOf(ncd, "discount") != 3_000_000 {
		t.Fatalf("no-cost %v totals %v", ncd, tot)
	}
	loanCode(t, loanEvent(t, c, nc["id"].(string), map[string]any{"kind": "prepayment", "on": today.Format(day), "amount": "100"}),
		http.StatusUnprocessableEntity, "event_not_supported")

	// The planner: loans and the card; the card needs its terms first.
	setup := c.Do(t, http.MethodGet, "/loans/planner", nil).Expect(t, http.StatusOK).Data()
	var cardDebt map[string]any
	for _, x := range setup["debts"].([]any) {
		if m := x.(map[string]any); m["id"] == card {
			cardDebt = m
		}
	}
	if cardDebt == nil || cardDebt["needs_terms"] != true || cardDebt["kind"] != "card" || money(cardDebt, "balance") != "40000.00" {
		t.Fatalf("card debt %v", cardDebt)
	}
	run := func(body map[string]any) map[string]any {
		return c.Do(t, http.MethodPost, "/loans/planner/simulate", body).Expect(t, http.StatusOK).Data()
	}
	res := run(map[string]any{"currency": "INR", "strategy": "avalanche", "extra_monthly": "2000"})
	reasons := map[string]string{}
	for _, x := range res["excluded"].([]any) {
		m := x.(map[string]any)
		reasons[m["id"].(string)] = m["reason"].(string)
	}
	if reasons[card] != "card_terms_missing" || reasons[usdLoan] != "other_currency" {
		t.Fatalf("excluded %v", reasons)
	}
	res = run(map[string]any{"currency": "INR", "strategy": "avalanche", "extra_monthly": "2000",
		"cards": []map[string]any{{"account_id": card, "apr": "42", "min_due_percent": "5", "min_due_floor": "200"}}})
	plan := res["plan"].(map[string]any)
	var sumInterest int64
	for _, x := range plan["months_detail"].([]any) {
		m := x.(map[string]any)
		sumInterest += minorOf(m, "interest")
		var per int64
		for _, v := range m["interest_minor"].([]any) {
			per += int64(v.(float64))
		}
		if per != minorOf(m, "interest") {
			t.Fatalf("month %v: debts' interest %d", m["month"], per)
		}
	}
	if sumInterest != minorOf(plan, "total_interest") || plan["finished"] != true || plan["order"].([]any)[0] != card {
		t.Fatalf("plan interest %d vs %v; order %v", sumInterest, plan["total_interest"], plan["order"])
	}
	strategies := map[string]map[string]any{}
	for _, x := range res["comparison"].([]any) {
		m := x.(map[string]any)
		strategies[m["strategy"].(string)] = m
	}
	if strategies["avalanche"] == nil || strategies["snowball"] == nil || strategies["minimum"] == nil ||
		minorOf(strategies["avalanche"], "total_interest") > minorOf(strategies["minimum"], "total_interest") {
		t.Fatalf("comparison %v", res["comparison"])
	}
	// Custom order: the loan first.
	res = run(map[string]any{"currency": "INR", "strategy": "custom", "custom_order": []string{id},
		"cards": []map[string]any{{"account_id": card, "apr": "42", "min_due_percent": "5"}}})
	if res["plan"].(map[string]any)["order"].([]any)[0] != id || len(res["comparison"].([]any)) != 4 {
		t.Fatalf("custom plan %v", res["plan"].(map[string]any)["order"])
	}
	// Saved settings come back (and the card's terms with them).
	c.Do(t, http.MethodPut, "/loans/planner/preset", map[string]any{"currency": "INR", "strategy": "snowball", "extra_monthly": "1500",
		"cards": []map[string]any{{"account_id": card, "apr": "36", "min_due_percent": "2.5", "min_due_floor": "100"}}}).Expect(t, http.StatusOK)
	setup = c.Do(t, http.MethodGet, "/loans/planner", nil).Expect(t, http.StatusOK).Data()
	pr := setup["preset"].(map[string]any)
	if pr["saved"] != true || pr["strategy"] != "snowball" || money(pr, "extra_monthly") != "1500.00" ||
		pr["cards"].([]any)[0].(map[string]any)["min_due_percent"] != "2.5" {
		t.Fatalf("preset %v", pr)
	}
	for _, x := range setup["debts"].([]any) {
		if m := x.(map[string]any); m["id"] == card && (m["needs_terms"] != false || m["annual_rate"] != "36") {
			t.Fatalf("card with saved terms %v", m)
		}
	}
}

func loanHas(v any, s string) bool {
	for _, x := range v.([]any) {
		if x == s {
			return true
		}
	}
	return false
}

func sameMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func withoutKeys(m map[string]string, keys ...string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = v
	}
	for _, k := range keys {
		delete(out, k)
	}
	return out
}

func itoaAny(v any) string { return strconv.Itoa(int(v.(float64))) }
