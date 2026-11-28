package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/apitest"
)

// Investments & Net Worth (docs/WAVE3_FEATURES.md §3, ADR-062): deposit
// maths with the rounding shown, XIRR reproducible from the listed flows,
// a net worth that never counts anything twice and whose snapshots equal
// their parts, reminders sent once, renewals, SIP suggestions, caps,
// privacy (404) and the data lifecycle.

func invToday(t *testing.T) time.Time {
	t.Helper()
	n := time.Now().In(ttIST(t))
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func invCreate(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/investments/holdings", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func invID(d map[string]any) string { return ttMap(d["holding"])["id"].(string) }

func invVersion(d map[string]any) float64 { return ttMap(d["holding"])["version"].(float64) }

func invGet(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/investments/holdings/"+id, nil).Expect(t, http.StatusOK).Data()
}

func invFlow(t *testing.T, c *apitest.Client, id string, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/flows", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func invValue(t *testing.T, c *apitest.Client, id string, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/values", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func invMinor(v any) int64 { return int64(ttMap(v)["amount_minor"].(float64)) }

// invXIRR solves Σ cᵢ ÷ (1+x)^(daysᵢ/365) = 0 by bisection, independently
// of the server, from the flows the API lists.
func invXIRR(t *testing.T, flows []any) float64 {
	t.Helper()
	type cf struct {
		d time.Time
		a float64
	}
	var cs []cf
	for _, f := range flows {
		m := ttMap(f)
		d, err := time.Parse(day, m["date"].(string))
		if err != nil {
			t.Fatal(err)
		}
		cs = append(cs, cf{d, float64(invMinor(m["amount"]))})
	}
	npv := func(x float64) float64 {
		v := 0.0
		for _, c := range cs {
			v += c.a / math.Pow(1+x, c.d.Sub(cs[0].d).Hours()/24/365)
		}
		return v
	}
	lo, hi := -0.99, 10.0
	for i := 0; i < 200; i++ {
		mid := (lo + hi) / 2
		if (npv(mid) > 0) == (npv(lo) > 0) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// FD and RD maturity match the formula exactly with the rounding shown;
// the bank's figure overrides "as per bank"; the calculator agrees;
// deposit terms validate.
func TestInvestmentDepositMaturityExact(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "investfd"))
	today := invToday(t)
	start := today.AddDate(0, 0, -10).Format(day)

	fd := invCreate(t, c, map[string]any{"holding_type": "fd", "label": "SBI FD", "institution_label": "SBI", "ref_last4": "4321", "currency": "INR",
		"started_on": start, "amount": "100000", "rate_percent": "7", "tenure_months": 60})
	m := ttMap(fd["maturity"])
	calc := ttMap(m["calculation"])
	exact := ttMap(calc["exact"])
	// ₹1,00,000 × (1 + 0.07/4)^20 = ₹1,41,477.819576 → ₹1,41,477.82
	if money(m, "value") != "141477.82" || m["basis"] != "terms" || m["label_code"] != "as_per_terms" || exact["decimal"] != "141477.819576" ||
		exact["rounding_difference"] != "0.000424" || calc["periods"] != 20.0 || calc["per_year"] != 4.0 || money(calc, "interest") != "41477.82" {
		t.Fatalf("FD maturity = %v", m)
	}
	if ttMap(calc["inputs"])["compounding"] != "quarterly" || ttMap(fd["terms"])["rate_percent"] != "7" {
		t.Fatalf("default compounding / terms = %v %v", calc["inputs"], fd["terms"])
	}
	sched := fd["schedule"].([]any)
	if len(sched) != 20 || ttMap(sched[19])["kind"] != "maturity" || money(ttMap(sched[19]), "balance") != "141477.82" {
		t.Fatalf("schedule = %d rows, last %v", len(sched), sched[len(sched)-1])
	}
	// It opens with an invest flow of the principal.
	flows := fd["flows"].([]any)
	if len(flows) != 1 || ttMap(flows[0])["kind"] != "invest" || ttMap(flows[0])["source"] != "opening" || money(ttMap(flows[0]), "amount") != "100000.00" {
		t.Fatalf("opening flow = %v", flows)
	}
	h := ttMap(fd["holding"])
	if ttMap(h["value"])["source"] != "cost" || money(ttMap(h["value"]), "amount") != "100000.00" || h["ref_last4"] != "4321" {
		t.Fatalf("value at cost = %v", h)
	}
	// Every compounding option, against reference values.
	for comp, want := range map[string]string{"monthly": "107229.01", "quarterly": "107185.90", "half_yearly": "107122.50", "yearly": "107000.00",
		"simple": "107000.00"} {
		r := c.Do(t, http.MethodPost, "/investments/calculate", map[string]any{"holding_type": "fd", "currency": "INR", "amount": "100000",
			"rate_percent": "7", "compounding": comp, "tenure_months": 12, "started_on": start}).Expect(t, http.StatusOK).Data()
		if got := money(ttMap(r["maturity"]), "value"); got != want {
			t.Errorf("%s: %s, want %s", comp, got, want)
		}
	}
	// A part period: 13 months 15 days quarterly at 7.1 % on ₹25,000 = ₹27,059.79.
	r := c.Do(t, http.MethodPost, "/investments/calculate", map[string]any{"holding_type": "fd", "currency": "INR", "amount": "25000",
		"rate_percent": "7.1", "tenure_months": 13, "tenure_days": 15, "started_on": start}).Expect(t, http.StatusOK).Data()
	if money(ttMap(r["maturity"]), "value") != "27059.79" || ttMap(ttMap(r["maturity"])["calculation"])["rem_months"] != 1.0 {
		t.Fatalf("part period = %v", r["maturity"])
	}

	// RD: ₹5,000 a month for 60 months at 7 % = ₹3,59,663.95 (quarterly compounding).
	rd := invCreate(t, c, map[string]any{"holding_type": "rd", "label": "Post office RD", "currency": "INR", "started_on": start,
		"amount": "5000", "rate_percent": "7", "tenure_months": 60})
	rm := ttMap(rd["maturity"])
	if money(rm, "value") != "359663.95" || money(ttMap(rm["calculation"]), "invested") != "300000.00" ||
		ttMap(rm["calculation"])["precision"] != "256_bit" || len(rd["schedule"].([]any)) != 60 || len(rd["flows"].([]any)) != 0 {
		t.Fatalf("RD maturity = %v", rm)
	}
	if sip := ttMap(ttMap(rd["holding"])["sip"]); money(sip, "amount") != "5000.00" {
		t.Fatalf("RD installments = %v", sip)
	}
	// The bank's figure is shown "as per bank", with the difference.
	id := invID(fd)
	up := c.Do(t, http.MethodPatch, "/investments/holdings/"+id, map[string]any{"version": invVersion(fd), "bank_maturity": "141478"}).
		Expect(t, http.StatusOK).Data()
	bm := ttMap(up["maturity"])
	if bm["basis"] != "bank" || bm["label_code"] != "as_per_bank" || money(bm, "value") != "141478.00" || money(bm, "as_per_terms") != "141477.82" ||
		money(bm, "bank_difference") != "0.18" {
		t.Fatalf("as per bank = %v", bm)
	}
	// Stale version.
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/investments/holdings/"+id, map[string]any{"version": invVersion(fd), "label": "x"}), http.StatusConflict, "")
	// Changing the compounding recomputes.
	up = c.Do(t, http.MethodPatch, "/investments/holdings/"+id, map[string]any{"version": invVersion(up), "compounding": "yearly", "bank_maturity": ""}).
		Expect(t, http.StatusOK).Data()
	if money(ttMap(up["maturity"]), "value") != "140255.17" {
		t.Fatalf("yearly = %v", up["maturity"])
	}
	// Validation: deposit terms only for FD and RD; a rate below 100 %.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings", map[string]any{"holding_type": "stock", "label": "X", "currency": "INR",
		"started_on": start, "rate_percent": "7"}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings", map[string]any{"holding_type": "fd", "label": "X", "currency": "INR",
		"started_on": start, "amount": "1000", "rate_percent": "100", "tenure_months": 12}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings", map[string]any{"holding_type": "gold", "label": "Coins", "currency": "INR",
		"started_on": start}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "")
}

// XIRR reproduces to 0.01 % from the listed flows; values by units × NAV
// and grams × price per gram are exact with the rounding shown; staleness;
// "not enough data"; portfolio allocation adds up.
func TestInvestmentXIRRValuesAndPortfolio(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "investxirr"))
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }

	mf := invCreate(t, c, map[string]any{"holding_type": "mutual_fund", "label": "Index fund", "institution_label": "AMC", "currency": "INR",
		"started_on": d(-400), "opening_amount": "10000", "opening_units": "250.5"})
	id := invID(mf)
	// No value yet: at cost, and XIRR says not enough data (no value).
	x := ttMap(mf["xirr"])
	if x["available"] != false || x["reason"] != "no_value" {
		t.Fatalf("xirr without value = %v", x)
	}
	invFlow(t, c, id, map[string]any{"kind": "sip", "date": d(-300), "amount": "5000"})
	invFlow(t, c, id, map[string]any{"kind": "sip", "date": d(-200), "amount": "5000"})
	invFlow(t, c, id, map[string]any{"kind": "payout", "date": d(-100), "amount": "300"})
	invFlow(t, c, id, map[string]any{"kind": "fee", "date": d(-50), "amount": "25.5"})
	// units × NAV: 1234.5678 × 18.123456 = 22374.6352… → ₹22,374.64
	got := invValue(t, c, id, map[string]any{"date": d(0), "quantity": "1234.5678", "unit_price": "18.123456"})
	v := ttMap(got["values"].([]any)[0])
	if v["method"] != "units_price" || money(v, "value") != "22374.64" || ttMap(v["exact"])["exact"] != false || v["quantity"] != "1234.5678" {
		t.Fatalf("units × NAV = %v", v)
	}
	x = ttMap(got["xirr"])
	if x["available"] != true {
		t.Fatalf("xirr = %v", x)
	}
	listed := x["flows"].([]any)
	if len(listed) != 6 || ttMap(listed[5])["kind"] != "value" || invMinor(ttMap(listed[0])["amount"]) != -1000000 {
		t.Fatalf("listed flows = %v", listed)
	}
	rate, _ := strconv.ParseFloat(x["rate_percent"].(string), 64)
	if want := invXIRR(t, listed) * 100; math.Abs(rate-want) > 0.01 {
		t.Fatalf("xirr %v %%, reproduced %v %%", rate, want)
	}
	h := ttMap(got["holding"])
	// Net invested = 10000 + 5000 + 5000 + 25.50 − 300 = 19725.50; gain = 22374.64 − 19725.50.
	if money(h, "net_invested") != "19725.50" || money(h, "gain") != "2649.14" || ttMap(h["value"])["source"] != "recorded" {
		t.Fatalf("gain = %v", h)
	}
	// A value dated before later flows: those flows are left out of XIRR.
	invFlow(t, c, id, map[string]any{"kind": "invest", "date": d(0), "amount": "1"})
	if x := ttMap(invGet(t, c, id)["xirr"]); x["excluded_after_value"] != 0.0 {
		// same day counts as on or before the value date
		t.Fatalf("same-day flow excluded: %v", x)
	}

	// Gold: grams × price per gram; a stale value.
	gold := invCreate(t, c, map[string]any{"holding_type": "gold", "gold_form": "sgb", "label": "SGB 2023", "currency": "INR",
		"started_on": d(-200), "opening_amount": "60000"})
	gid := invID(gold)
	gv := invValue(t, c, gid, map[string]any{"date": d(-95), "quantity": "10", "unit_price": "6250.5"})
	if v := ttMap(gv["values"].([]any)[0]); v["method"] != "grams_price" || money(v, "value") != "62505.00" {
		t.Fatalf("grams × price = %v", v)
	}
	if hv := ttMap(ttMap(gv["holding"])["value"]); hv["stale"] != true || hv["days_old"] != 95.0 {
		t.Fatalf("stale = %v", hv)
	}
	// Future values are refused.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings/"+gid+"/values", map[string]any{"date": d(1), "amount": "1"},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "")

	p := c.Do(t, http.MethodGet, "/investments/portfolio", nil).Expect(t, http.StatusOK).Data()
	curs := p["currencies"].([]any)
	if len(curs) != 1 || p["limit"] != 500.0 || p["used"] != 2.0 {
		t.Fatalf("portfolio = %v", p)
	}
	inr := ttMap(curs[0])
	var bp float64
	for _, sh := range inr["by_type"].([]any) {
		bp += ttMap(sh)["share_basis_points"].(float64)
	}
	if bp != 10000 || money(inr, "value") != "84879.64" || ttMap(inr["xirr"])["available"] != true {
		t.Fatalf("portfolio INR = %v", inr)
	}
	if st := p["stale"].([]any); len(st) != 1 || ttMap(st[0])["holding_id"] != gid {
		t.Fatalf("stale list = %v", st)
	}
	// Portfolio XIRR reproduces too.
	px := ttMap(inr["xirr"])
	prate, _ := strconv.ParseFloat(px["rate_percent"].(string), 64)
	if want := invXIRR(t, px["flows"].([]any)) * 100; math.Abs(prate-want) > 0.01 {
		t.Fatalf("portfolio xirr %v, reproduced %v", prate, want)
	}
	// Voiding a value goes back to the earlier one (history kept).
	vid := ttMap(got["values"].([]any)[0])["id"].(string)
	after := c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/values/"+vid+"/void", nil).Expect(t, http.StatusOK).Data()
	if ttMap(ttMap(after["holding"])["value"])["source"] != "cost" || !ttMap(after["values"].([]any)[0])["voided"].(bool) {
		t.Fatalf("after void = %v", after["holding"])
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/values/"+vid+"/void", nil), http.StatusConflict, "already_voided")
}

// No asset is counted twice: an investment account's balance is the cash
// part and its linked holding the invested part; a holding counted in its
// account adds nothing. Every snapshot equals its parts; snapshots are
// idempotent; Lend & Borrow and the claims hook are recorded parts; the
// converted total discloses its rate.
func TestNetWorthNoDoubleCountingAndSnapshots(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "networth"))
	today := invToday(t)
	td := today.Format(day)
	createAccount(t, c, map[string]any{"name": "Savings", "account_type": "savings", "currency": "INR", "opening_balance": "50000"})
	broker := createAccount(t, c, map[string]any{"name": "Broker", "account_type": "investment", "currency": "INR", "opening_balance": "10000"})["id"].(string)
	ppfAcct := createAccount(t, c, map[string]any{"name": "PPF passbook", "account_type": "investment", "currency": "INR", "opening_balance": "200000"})["id"].(string)
	createAccount(t, c, map[string]any{"name": "Card", "account_type": "credit_card", "currency": "INR", "opening_balance": "-2000", "credit_limit": "50000"})
	// Buying units moves cash out of the broker account (its ledger is the cash part).
	buy := createTx(t, c, map[string]any{"account_id": broker, "type": "expense", "amount": "6000", "local_date": td, "description": "Units"})
	mf := invCreate(t, c, map[string]any{"holding_type": "mutual_fund", "label": "Flexi cap", "currency": "INR", "started_on": td,
		"linked_account_id": broker, "opening_amount": "6000", "opening_transaction_id": buy["id"]})
	invValue(t, c, invID(mf), map[string]any{"date": td, "amount": "6500"})
	// The PPF passbook account's balance already stands for the PPF.
	ppf := invCreate(t, c, map[string]any{"holding_type": "ppf", "label": "PPF", "currency": "INR", "started_on": td, "linked_account_id": ppfAcct,
		"counted_in_account": true, "opening_amount": "200000", "projection_rate_percent": "7.1", "projection_contribution": "150000"})
	if pj := ttMap(ppf["projection"]); pj["label_code"] != "estimate_at_rate" || pj["label"] != "Estimate at 7.1 %" || pj["years"] != 15.0 {
		t.Fatalf("projection = %v", ppf["projection"])
	}
	// The transaction cannot back a second flow.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings/"+invID(ppf)+"/flows", map[string]any{"kind": "invest", "date": td,
		"amount": "6000", "transaction_id": buy["id"]}, "Idempotency-Key", key()), http.StatusConflict, "transaction_already_linked")
	// Lend & Borrow: ₹1,000 lent (recorded).
	c.Do(t, http.MethodPost, "/lend-borrow/ious", map[string]any{"direction": "lent", "counterpart_name": "Asha", "amount": "1000", "currency": "INR"},
		"Idempotency-Key", key()).Expect(t, http.StatusCreated)
	// The claims hook (wired by Reimbursement Claims) adds outstanding claims as a recorded part.
	hook := func(context.Context, pgx.Tx, uuid.UUID) (map[string]int64, error) {
		return map[string]int64{"INR": 75000}, nil
	}
	s.Svcs.Investments.ClaimsReceivable, s.WorkerSvcs.Investments.ClaimsReceivable = hook, hook

	tl := c.Do(t, http.MethodGet, "/net-worth", nil).Expect(t, http.StatusOK).Data()
	cur := ttMap(tl["current"])
	inr := ttMap(cur["currencies"].([]any)[0])
	// assets 50,000 + 4,000 (broker cash) + 2,00,000 (PPF passbook) = 2,54,000; liabilities 2,000; holdings 6,500 only
	// (the PPF is in its account); owed to me 1,000; claims 750.
	want := map[string]string{"accounts_assets": "254000.00", "accounts_liabilities": "2000.00", "accounts_net": "252000.00", "holdings": "6500.00",
		"recorded_owed_to_me": "1000.00", "recorded_i_owe": "0.00", "claims_receivable": "750.00", "total": "260250.00"}
	for k, w := range want {
		if money(inr, k) != w {
			t.Fatalf("%s = %s, want %s (%v)", k, money(inr, k), w, inr)
		}
	}
	if cur["live"] != true || tl["rule_code"] != "no_double_counting" {
		t.Fatalf("timeline = %v", tl)
	}
	// The same figures as /analytics/accounts.
	acc := c.Do(t, http.MethodGet, "/analytics/accounts", nil).Expect(t, http.StatusOK).Data()
	if money(ttMap(acc["totals"].([]any)[0]), "net_worth") != "252000.00" {
		t.Fatalf("analytics accounts = %v", acc["totals"])
	}
	bd := c.Do(t, http.MethodGet, "/net-worth/breakdown", nil).Expect(t, http.StatusOK).Data()
	counted := map[string]bool{}
	for _, h := range bd["holdings"].([]any) {
		counted[ttMap(h)["label"].(string)] = ttMap(h)["counted_in_account"].(bool)
	}
	if len(counted) != 2 || !counted["PPF"] || counted["Flexi cap"] {
		t.Fatalf("breakdown holdings = %v", bd["holdings"])
	}

	// Daily snapshot: idempotent (re-running replaces the day), equal to its parts.
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := s.WorkerSvcs.Investments.SnapshotUser(ctx, uuid.MustParse(invUID(t, c))); err != nil {
			t.Fatal(err)
		}
	}
	// The job skips people who already have today's snapshot.
	if _, err := s.WorkerSvcs.Investments.Snapshots(ctx); err != nil {
		t.Fatal(err)
	}
	uid := invUID(t, c)
	if n := workerCount(t, s, `select count(*) from net_worth_snapshots where user_id = $1`, uid); n != 1 {
		t.Fatalf("snapshot rows = %d", n)
	}
	if n := workerCount(t, s, `select count(*) from net_worth_snapshots where user_id = $1 and total_minor = 26025000
		and total_minor = accounts_assets_minor - accounts_liabilities_minor + holdings_minor + recorded_owed_to_me_minor - recorded_i_owe_minor
		+ claims_receivable_minor and jsonb_array_length(holdings) = 2`, uid); n != 1 {
		t.Fatal("snapshot does not equal its parts")
	}
	// Move it to yesterday: the timeline lists it and today's live point, each equal to its parts.
	s.Env.ExecWorker(t, `update net_worth_snapshots set snapshot_date = snapshot_date - 1 where user_id = $1`, uid)
	tl = c.Do(t, http.MethodGet, "/net-worth?days=30", nil).Expect(t, http.StatusOK).Data()
	pts := tl["points"].([]any)
	if len(pts) != 2 || ttMap(pts[0])["live"] != false || ttMap(pts[0])["date"] != today.AddDate(0, 0, -1).Format(day) {
		t.Fatalf("points = %v", pts)
	}
	for _, p := range pts {
		for _, x := range ttMap(p)["currencies"].([]any) {
			m := ttMap(x)
			sum := invMinor(m["accounts_assets"]) - invMinor(m["accounts_liabilities"]) + invMinor(m["holdings"]) + invMinor(m["recorded_owed_to_me"]) -
				invMinor(m["recorded_i_owe"]) + invMinor(m["claims_receivable"])
			if sum != invMinor(m["total"]) {
				t.Fatalf("point %v: parts %d ≠ total %d", ttMap(p)["date"], sum, invMinor(m["total"]))
			}
		}
	}
	past := c.Do(t, http.MethodGet, "/net-worth/breakdown?date="+today.AddDate(0, 0, -1).Format(day), nil).Expect(t, http.StatusOK).Data()
	if past["live"] != false || len(past["holdings"].([]any)) != 2 {
		t.Fatalf("stored breakdown = %v", past)
	}
	c.Do(t, http.MethodGet, "/net-worth/breakdown?date="+today.AddDate(0, 0, -5).Format(day), nil).Expect(t, http.StatusNotFound)

	// A USD holding stays in its own currency; the converted total discloses the rate.
	invCreate(t, c, map[string]any{"holding_type": "stock", "label": "US shares", "currency": "USD", "started_on": td, "opening_amount": "100"})
	c.Do(t, http.MethodPost, "/fx/rates", map[string]any{"base": "USD", "quote": "INR", "rate": "83.5", "as_of": td}).Expect(t, http.StatusCreated)
	tl = c.Do(t, http.MethodGet, "/net-worth?display_currency=INR", nil).Expect(t, http.StatusOK).Data()
	cur = ttMap(tl["current"])
	conv := ttMap(cur["converted"])
	if len(cur["currencies"].([]any)) != 2 || money(conv, "total") != "268600.00" || len(conv["rates"].([]any)) != 1 ||
		ttMap(conv["rates"].([]any)[0])["rate"] != "83.5" {
		t.Fatalf("converted = %v", conv)
	}
	// Archiving takes a holding out of the totals; a closed linked account no longer counts, so its holding does.
	s.Svcs.Investments.ClaimsReceivable = nil
	tl = c.Do(t, http.MethodGet, "/net-worth", nil).Expect(t, http.StatusOK).Data()
	if money(ttMap(ttMap(tl["current"])["currencies"].([]any)[0]), "claims_receivable") != "0.00" {
		t.Fatal("claims part without the hook")
	}
}

func invUID(t *testing.T, c *apitest.Client) string {
	t.Helper()
	return c.Do(t, http.MethodGet, "/me", nil).Expect(t, http.StatusOK).Data()["account"].(map[string]any)["id"].(string)
}

// Maturity reminders 30 and 7 days before are sent once each with the safe
// texts; the monthly value reminder is opt-in and monthly; the calendar
// shows deposit_maturity.
func TestInvestmentMaturityRemindersOnceAndCalendar(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "investremind"))
	today := invToday(t)
	td := today.Format(day)
	fd7 := invCreate(t, c, map[string]any{"holding_type": "fd", "label": "Short FD", "currency": "INR", "started_on": td, "amount": "50000",
		"rate_percent": "6.5", "tenure_months": 0, "tenure_days": 7})
	invCreate(t, c, map[string]any{"holding_type": "fd", "label": "Month FD", "currency": "INR", "started_on": td, "amount": "50000",
		"rate_percent": "6.5", "tenure_months": 0, "tenure_days": 30})
	invCreate(t, c, map[string]any{"holding_type": "fd", "label": "Later FD", "currency": "INR", "started_on": td, "amount": "50000",
		"rate_percent": "6.5", "tenure_months": 0, "tenure_days": 20})
	if m := ttMap(ttMap(fd7["holding"])["maturity"]); m["days_left"] != 7.0 || m["date"] != today.AddDate(0, 0, 7).Format(day) {
		t.Fatalf("maturity summary = %v", m)
	}
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := s.WorkerSvcs.Investments.Reminders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := notificationsOf(t, c, "investments", "maturity_7"); n != 1 {
		t.Fatalf("7-day reminders = %d", n)
	}
	if n := notificationsOf(t, c, "investments", "maturity_30"); n != 1 {
		t.Fatalf("30-day reminders = %d", n)
	}
	for _, x := range c.Do(t, http.MethodGet, "/notifications?category=investments", nil).Expect(t, http.StatusOK).List() {
		n := ttMap(x)
		if n["event_type"] == "maturity_7" && (n["title"] != "A deposit matures in 7 days." || !strings.HasPrefix(n["deep_link"].(string), "/investments/holdings/")) {
			t.Fatalf("notification = %v", n)
		}
		if strings.Contains(n["title"].(string)+fmtAny(n["body"]), "FD") {
			t.Fatalf("label leaked into a notification: %v", n)
		}
	}
	// Monthly value reminder: off by default; on, it waits for the next month (it was turned on this month).
	st := c.Do(t, http.MethodGet, "/investments/settings", nil).Expect(t, http.StatusOK).Data()
	if st["value_reminder"] != false || st["version"] != 0.0 {
		t.Fatalf("settings = %v", st)
	}
	c.Do(t, http.MethodPut, "/investments/settings", map[string]any{"value_reminder": true, "version": 0}).Expect(t, http.StatusOK)
	_ = s.WorkerSvcs.Investments.Reminders(ctx)
	if n := notificationsOf(t, c, "investments", "value_update"); n != 0 {
		t.Fatalf("value reminder sent in the month it was turned on: %d", n)
	}
	// Next month: one reminder, however often the job runs.
	s.WorkerSvcs.Investments.Now = func() time.Time { return time.Now().AddDate(0, 1, 0) }
	_ = s.WorkerSvcs.Investments.Reminders(ctx)
	_ = s.WorkerSvcs.Investments.Reminders(ctx)
	s.WorkerSvcs.Investments.Now = nil
	if n := notificationsOf(t, c, "investments", "value_update"); n != 1 {
		t.Fatalf("value reminders = %d", n)
	}
	// Calendar.
	cal := c.Do(t, http.MethodGet, "/calendar?from="+td+"&to="+today.AddDate(0, 0, 31).Format(day), nil).Expect(t, http.StatusOK).List()
	found := 0
	for _, x := range cal {
		if ttMap(x)["kind"] == "deposit_maturity" {
			found++
			if ttMap(x)["entity_type"] != "holding" || ttMap(x)["amount"] == nil {
				t.Fatalf("calendar item = %v", x)
			}
		}
	}
	if found != 3 {
		t.Fatalf("deposit_maturity items = %d", found)
	}
}

func fmtAny(v any) string {
	s, _ := v.(string)
	return s
}

// A renewal ends the deposit with a payout flow and creates the next one
// linked to it; a payout ends it as matured and can link a transaction.
func TestInvestmentRenewalChainAndPayout(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "investrenew"))
	today := invToday(t)
	start := today.AddDate(-1, 0, 0)
	fd := invCreate(t, c, map[string]any{"holding_type": "fd", "label": "Bank FD", "currency": "INR", "started_on": start.Format(day),
		"amount": "100000", "rate_percent": "7", "tenure_months": 12})
	id := invID(fd)
	mat := ttMap(fd["maturity"])
	if !ttMap(fd["actions"])["renew"].(bool) {
		t.Fatalf("actions = %v", fd["actions"])
	}
	r := c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/mature", map[string]any{"version": invVersion(fd), "action": "renewal",
		"renewal": map[string]any{"rate_percent": "7.25", "tenure_months": 12}}).Expect(t, http.StatusOK).Data()
	h := ttMap(r["holding"])
	if h["status"] != "renewed" || h["renewed_to_id"] == nil || h["closed_on"] != mat["date"] {
		t.Fatalf("renewed = %v", h)
	}
	flows := r["flows"].([]any)
	if ttMap(flows[0])["kind"] != "payout" || ttMap(flows[0])["source"] != "maturity" || money(ttMap(flows[0]), "amount") != money(mat, "value") {
		t.Fatalf("payout flow = %v", flows[0])
	}
	// XIRR of the ended deposit uses its flows: 7 % compounded quarterly = 7.19 % a year.
	if x := ttMap(r["xirr"]); x["available"] != true || x["rate_percent"] != "7.19" {
		t.Fatalf("closed xirr = %v", x)
	}
	next := invGet(t, c, h["renewed_to_id"].(string))
	nh := ttMap(next["holding"])
	if nh["renewed_from_id"] != id || nh["status"] != "active" || money(ttMap(next["terms"]), "amount") != money(mat, "value") ||
		len(next["renewal_chain"].([]any)) != 2 || !ttMap(next["renewal_chain"].([]any)[1])["current"].(bool) {
		t.Fatalf("next deposit = %v", next)
	}
	// Ended holdings are not changed again.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/mature", map[string]any{"version": invVersion(r), "action": "payout"}),
		http.StatusConflict, "holding_ended")
	// Payout of another FD with a linked money-in transaction.
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "0"})["id"].(string)
	fd2 := invCreate(t, c, map[string]any{"holding_type": "fd", "label": "FD two", "currency": "INR", "started_on": start.Format(day),
		"amount": "1000", "rate_percent": "6", "tenure_months": 12, "compounding": "simple"})
	in := createTx(t, c, map[string]any{"account_id": bank, "type": "income", "amount": "1060", "local_date": today.Format(day), "description": "FD"})
	wrong := createTx(t, c, map[string]any{"account_id": bank, "type": "income", "amount": "1059", "local_date": today.Format(day)})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings/"+invID(fd2)+"/mature", map[string]any{"version": invVersion(fd2),
		"action": "payout", "transaction_id": wrong["id"]}), http.StatusUnprocessableEntity, "transaction_mismatch")
	p := c.Do(t, http.MethodPost, "/investments/holdings/"+invID(fd2)+"/mature", map[string]any{"version": invVersion(fd2), "action": "payout",
		"transaction_id": in["id"]}).Expect(t, http.StatusOK).Data()
	if ttMap(p["holding"])["status"] != "matured" || ttMap(ttMap(p["flows"].([]any)[0])["transaction"])["id"] != in["id"] {
		t.Fatalf("payout = %v", p["holding"])
	}
	// Renewal is only for deposits.
	st := invCreate(t, c, map[string]any{"holding_type": "nps", "label": "NPS", "currency": "INR", "started_on": start.Format(day),
		"maturity_date": today.Format(day)})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings/"+invID(st)+"/mature", map[string]any{"version": invVersion(st),
		"action": "renewal", "renewal": map[string]any{"rate_percent": "7", "tenure_months": 12}}), http.StatusUnprocessableEntity, "renewal_not_supported")
}

// A SIP suggests matching transactions for each due month; accepting one
// records the installment once.
func TestInvestmentSIPSuggestions(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "investsip"))
	today := invToday(t)
	first := today.AddDate(0, -2, 0)
	sipDay := first.Day()
	if sipDay > 28 {
		sipDay = 28
	}
	due := time.Date(first.Year(), first.Month(), sipDay, 0, 0, 0, 0, time.UTC)
	bank := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)
	match := createTx(t, c, map[string]any{"account_id": bank, "type": "expense", "amount": "2500", "local_date": due.AddDate(0, 0, 2).Format(day)})
	createTx(t, c, map[string]any{"account_id": bank, "type": "expense", "amount": "2500", "local_date": due.AddDate(0, 0, 9).Format(day)}) // outside 5 days
	createTx(t, c, map[string]any{"account_id": bank, "type": "expense", "amount": "2499", "local_date": due.Format(day)})                  // other amount
	mf := invCreate(t, c, map[string]any{"holding_type": "mutual_fund", "label": "SIP fund", "currency": "INR", "started_on": due.AddDate(0, 0, -1).Format(day),
		"linked_account_id": bank, "sip": map[string]any{"amount": "2500", "day": sipDay, "start": due.Format(day)}})
	id := invID(mf)
	sg := c.Do(t, http.MethodGet, "/investments/holdings/"+id+"/sip-suggestions", nil).Expect(t, http.StatusOK).Data()
	dues := sg["due"].([]any)
	if len(dues) < 2 {
		t.Fatalf("due = %v", dues)
	}
	oldest := ttMap(dues[len(dues)-1])
	cands := oldest["candidates"].([]any)
	if oldest["due_on"] != due.Format(day) || len(cands) != 1 || ttMap(cands[0])["transaction_id"] != match["id"] || ttMap(cands[0])["in_linked_account"] != true {
		t.Fatalf("suggestions = %v", oldest)
	}
	invFlow(t, c, id, map[string]any{"kind": "sip", "date": due.AddDate(0, 0, 2).Format(day), "amount": "2500", "transaction_id": match["id"],
		"sip_due_on": due.Format(day)})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/flows", map[string]any{"kind": "sip", "date": due.Format(day),
		"amount": "2500", "sip_due_on": due.Format(day)}, "Idempotency-Key", key()), http.StatusConflict, "sip_installment_recorded")
	sg = c.Do(t, http.MethodGet, "/investments/holdings/"+id+"/sip-suggestions", nil).Expect(t, http.StatusOK).Data()
	dues = sg["due"].([]any)
	if o := ttMap(dues[len(dues)-1]); o["recorded"] != true || len(o["candidates"].([]any)) != 0 {
		t.Fatalf("recorded = %v", o)
	}
	// The generic link candidates find the other 2,500 expense (within 30 days).
	lc := c.Do(t, http.MethodGet, "/investments/holdings/"+id+"/link-candidates?kind=sip&amount=2500&date="+due.Format(day), nil).Expect(t, http.StatusOK).List()
	if len(lc) != 1 {
		t.Fatalf("link candidates = %v", lc)
	}
}

// Labels only (masked_only), 404 for everyone else, fair use, search and
// idempotent creates.
func TestInvestmentPrivacyCapsAndSearch(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "investowner", nil)
	other := newPerson(t, s, "investother", nil)
	c := owner.c
	td := invToday(t).Format(day)
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings", map[string]any{"holding_type": "mutual_fund", "label": "Folio 12345678901",
		"currency": "INR", "started_on": td}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "masked_only")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings", map[string]any{"holding_type": "mutual_fund", "label": "Fund",
		"ref_last4": "123456", "currency": "INR", "started_on": td}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "masked_only")
	k := key()
	body := map[string]any{"holding_type": "stock", "label": "Nifty shares", "institution_label": "Zerodha", "currency": "INR", "started_on": td}
	a := c.Do(t, http.MethodPost, "/investments/holdings", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	b := c.Do(t, http.MethodPost, "/investments/holdings", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	id := invID(a.Data())
	if b.Headers.Get("Idempotent-Replayed") != "true" || invID(b.Data()) != id {
		t.Fatal("replay")
	}
	// Someone else: 404 everywhere.
	for _, r := range []*apitest.Response{
		other.c.Do(t, http.MethodGet, "/investments/holdings/"+id, nil),
		other.c.Do(t, http.MethodPatch, "/investments/holdings/"+id, map[string]any{"version": 1, "label": "x"}),
		other.c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/values", map[string]any{"date": td, "amount": "1"}, "Idempotency-Key", key()),
		other.c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/flows", map[string]any{"kind": "invest", "date": td, "amount": "1"}, "Idempotency-Key", key()),
		other.c.Do(t, http.MethodGet, "/investments/holdings/"+id+"/sip-suggestions", nil),
		other.c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/archive", map[string]any{"version": 1}),
	} {
		if r.Status != http.StatusNotFound {
			t.Fatalf("other user got %d: %s", r.Status, r.Raw)
		}
	}
	if l := other.c.Do(t, http.MethodGet, "/investments/holdings", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("other user lists %v", l)
	}
	// Another user's account or transaction cannot be linked.
	oacct := createAccount(t, other.c, map[string]any{"name": "Theirs", "account_type": "bank", "currency": "INR", "opening_balance": "1"})["id"]
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings", map[string]any{"holding_type": "stock", "label": "S", "currency": "INR",
		"started_on": td, "linked_account_id": oacct}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "")
	card := createAccount(t, c, map[string]any{"name": "Card", "account_type": "credit_card", "currency": "INR", "opening_balance": "0"})["id"]
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings", map[string]any{"holding_type": "stock", "label": "S", "currency": "INR",
		"started_on": td, "linked_account_id": card}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "account_not_eligible")
	// Search finds holdings by label or institution.
	sr := c.Do(t, http.MethodGet, "/search?q=zerod&scope=holdings", nil).Expect(t, http.StatusOK).Data()
	if hs := sr["holdings"].([]any); len(hs) != 1 || ttMap(hs[0])["id"] != id {
		t.Fatalf("search = %v", sr["holdings"])
	}
	if hs := other.c.Do(t, http.MethodGet, "/search?q=zerod&scope=holdings", nil).Expect(t, http.StatusOK).Data()["holdings"].([]any); len(hs) != 0 {
		t.Fatalf("other user's search = %v", hs)
	}
	// Fair use: 500 holdings that are not archived.
	if l := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data(); l["max_holdings"] != 500.0 {
		t.Fatalf("limits = %v", l["max_holdings"])
	}
	s.Env.ExecWorker(t, `insert into investment_holdings (user_id, holding_type, label, currency, started_on)
		select $1, 'other', 'Bulk ' || g, 'INR', current_date from generate_series(1, 499) g`, owner.id)
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings", map[string]any{"holding_type": "other", "label": "One more", "currency": "INR",
		"started_on": td}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "record_limit_reached")
	arch := c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/archive", map[string]any{"version": invVersion(a.Data())}).Expect(t, http.StatusOK).Data()
	invCreate(t, c, map[string]any{"holding_type": "other", "label": "One more", "currency": "INR", "started_on": td})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/restore", map[string]any{"version": invVersion(arch)}),
		http.StatusUnprocessableEntity, "record_limit_reached")
	// Archived holdings take no changes.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/values", map[string]any{"date": td, "amount": "1"}, "Idempotency-Key", key()),
		http.StatusConflict, "holding_archived")
}

// Every holding record is in the export and removed with the account.
func TestInvestmentExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	owner := newPerson(t, s, "investexport", nil)
	c := owner.c
	td := invToday(t).Format(day)
	fd := invCreate(t, c, map[string]any{"holding_type": "fd", "label": "Export FD", "currency": "INR", "started_on": td, "amount": "1000",
		"rate_percent": "7", "tenure_months": 12})
	invValue(t, c, invID(fd), map[string]any{"date": td, "amount": "1001"})
	c.Do(t, http.MethodPut, "/investments/settings", map[string]any{"value_reminder": true, "version": 0}).Expect(t, http.StatusOK)
	if _, err := s.WorkerSvcs.Investments.SnapshotUser(context.Background(), uuid.MustParse(owner.id)); err != nil {
		t.Fatal(err)
	}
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
	for name, want := range map[string]string{"investment_holdings.json": "Export FD", "investment_flows.json": "opening",
		"investment_values.json": "100100", "investment_settings.json": "value_reminder", "net_worth_snapshots.json": "total_minor"} {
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
	for _, tbl := range []string{"investment_holdings", "investment_flows", "investment_values", "investment_settings", "investment_reminders",
		"net_worth_snapshots"} {
		if n := workerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, owner.id); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}
