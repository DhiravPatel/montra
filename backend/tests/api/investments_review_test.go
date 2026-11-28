package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// Investments & Net Worth review (ADR-062): every asset counts once in net
// worth, whether a holding is valued from a recorded value or at cost, is
// linked to the account it was bought from, is counted in its account (and
// that account is later closed), is archived or has ended; lists, the
// detail, the live breakdown and the daily snapshot all agree on the value
// (the latest live value on or before the day, however long the history).
func TestNetWorthCountsEachAssetOnce(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "nwonce"))
	uid := invUID(t, c)
	today := invToday(t)
	d := func(n int) string { return today.AddDate(0, 0, -n).Format(day) }
	broker := createAccount(t, c, map[string]any{"name": "Broker", "account_type": "investment", "currency": "INR", "opening_balance": "10000"})["id"].(string)
	inr := func() map[string]any {
		t.Helper()
		bd := c.Do(t, http.MethodGet, "/net-worth/breakdown", nil).Expect(t, http.StatusOK).Data()
		for _, x := range bd["currencies"].([]any) {
			if m := ttMap(x); m["currency"] == "INR" {
				return m
			}
		}
		t.Fatalf("no INR in %v", bd)
		return nil
	}
	start := invMinor(inr()["total"])
	if start != 1000000 {
		t.Fatalf("start total = %d", start)
	}

	// At cost: buying from the linked account moves cash into the holding;
	// with no value recorded it counts at cost, so net worth is unchanged.
	buy := createTx(t, c, map[string]any{"account_id": broker, "type": "expense", "amount": "4000", "local_date": d(30), "description": "Units"})
	cost := invCreate(t, c, map[string]any{"holding_type": "mutual_fund", "label": "Index fund", "currency": "INR", "started_on": d(30),
		"linked_account_id": broker, "opening_amount": "4000", "opening_units": "12.3456", "opening_transaction_id": buy["id"]})
	if v := ttMap(ttMap(cost["holding"])["value"]); v["source"] != "cost" || invMinor(v["amount"]) != 400000 {
		t.Fatalf("at cost value = %v", v)
	}
	if p := inr(); invMinor(p["total"]) != start || invMinor(p["accounts_assets"]) != 600000 || invMinor(p["holdings"]) != 400000 {
		t.Fatalf("after buying at cost: %v", p)
	}

	// A long value history: the latest live value on or before today counts
	// (an older one and a voided newer one do not).
	gold := invCreate(t, c, map[string]any{"holding_type": "gold", "gold_form": "physical", "label": "Coins", "currency": "INR", "started_on": d(200),
		"opening_amount": "1200"})
	gid := invID(gold)
	invValue(t, c, gid, map[string]any{"date": d(100), "quantity": "2", "unit_price": "500"})
	invValue(t, c, gid, map[string]any{"date": d(10), "quantity": "2.5", "unit_price": "600.123456"}) // 1,500.30864 → 1,500.31
	bad := invValue(t, c, gid, map[string]any{"date": d(5), "amount": "999999"})
	vals := bad["values"].([]any)
	c.Do(t, http.MethodPost, "/investments/holdings/"+gid+"/values/"+ttMap(vals[0])["id"].(string)+"/void", nil).Expect(t, http.StatusOK)
	detail := invGet(t, c, gid)
	if v := ttMap(ttMap(detail["holding"])["value"]); v["source"] != "recorded" || invMinor(v["amount"]) != 150031 || v["as_of"] != d(10) || v["stale"] != false {
		t.Fatalf("gold value = %v", v)
	}
	listed := map[string]map[string]any{}
	for _, x := range c.Do(t, http.MethodGet, "/investments/holdings", nil).Expect(t, http.StatusOK).List() {
		listed[ttMap(x)["id"].(string)] = ttMap(x)
	}
	if v := ttMap(listed[gid]["value"]); invMinor(v["amount"]) != 150031 || v["as_of"] != d(10) {
		t.Fatalf("listed gold value = %v", v)
	}
	// Stale after 90 days: a value dated 91 days ago gets the badge.
	old := invCreate(t, c, map[string]any{"holding_type": "real_estate", "label": "Plot", "currency": "INR", "started_on": d(400), "opening_amount": "100"})
	invValue(t, c, invID(old), map[string]any{"date": d(91), "amount": "200"})
	pf := c.Do(t, http.MethodGet, "/investments/portfolio", nil).Expect(t, http.StatusOK).Data()
	stale := pf["stale"].([]any)
	if len(stale) != 1 || ttMap(stale[0])["holding_id"] != invID(old) || ttMap(stale[0])["days_old"] != 91.0 {
		t.Fatalf("stale = %v", stale)
	}

	// Counted in its account: the PPF passbook's balance stands for it.
	ppfAcct := createAccount(t, c, map[string]any{"name": "PPF passbook", "account_type": "investment", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	ppf := invCreate(t, c, map[string]any{"holding_type": "ppf", "label": "PPF", "currency": "INR", "started_on": d(50), "linked_account_id": ppfAcct,
		"counted_in_account": true, "opening_amount": "50000"})
	// Archived and ended holdings count nothing.
	arch := invCreate(t, c, map[string]any{"holding_type": "stock", "label": "Old shares", "currency": "INR", "started_on": d(20), "opening_amount": "700"})
	c.Do(t, http.MethodPost, "/investments/holdings/"+invID(arch)+"/archive", map[string]any{"version": invVersion(arch)}).Expect(t, http.StatusOK)
	ended := invCreate(t, c, map[string]any{"holding_type": "nps", "label": "Tier II", "currency": "INR", "started_on": d(20), "opening_amount": "300"})
	c.Do(t, http.MethodPost, "/investments/holdings/"+invID(ended)+"/close", map[string]any{"version": invVersion(ended), "date": d(0)}).
		Expect(t, http.StatusOK)

	p := inr()
	// assets: broker 6,000 + passbook 50,000; holdings: index fund 4,000 at cost + gold 1,500.31 + plot 200 (the PPF is in its account).
	if invMinor(p["accounts_assets"]) != 5600000 || invMinor(p["holdings"]) != 400000+150031+20000 ||
		invMinor(p["total"]) != 5600000+400000+150031+20000 {
		t.Fatalf("parts = %v", p)
	}
	snap := func() int64 {
		t.Helper()
		if _, err := s.WorkerSvcs.Investments.SnapshotUser(context.Background(), uuid.MustParse(uid)); err != nil {
			t.Fatal(err)
		}
		return int64(workerCount(t, s, `select total_minor::int from net_worth_snapshots where user_id = $1 and currency = 'INR'
			and total_minor = accounts_assets_minor - accounts_liabilities_minor + holdings_minor + recorded_owed_to_me_minor - recorded_i_owe_minor
			+ claims_receivable_minor and holdings_minor = (select coalesce(sum((h->>'value_minor')::bigint), 0) from jsonb_array_elements(holdings) h
			where not (h->>'counted_in_account')::boolean)`, uid))
	}
	if got := snap(); got != invMinor(p["total"]) {
		t.Fatalf("snapshot total %d ≠ live %d", got, invMinor(p["total"]))
	}

	// The passbook account is closed: it no longer counts, so its holding does (still once).
	s.Env.ExecWorker(t, `update financial_accounts set status = 'closed' where id = $1`, ppfAcct)
	p = inr()
	if invMinor(p["accounts_assets"]) != 600000 || invMinor(p["holdings"]) != 400000+150031+20000+5000000 {
		t.Fatalf("after closing the passbook: %v", p)
	}
	bd := c.Do(t, http.MethodGet, "/net-worth/breakdown", nil).Expect(t, http.StatusOK).Data()
	for _, x := range bd["holdings"].([]any) {
		h := ttMap(x)
		if h["holding_id"] == invID(ppf) && h["counted_in_account"] != false {
			t.Fatalf("ppf after its account closed = %v", h)
		}
		if h["holding_id"] == invID(arch) || h["holding_id"] == invID(ended) {
			t.Fatalf("archived or ended holding in the breakdown: %v", h)
		}
	}
	if got := snap(); got != invMinor(p["total"]) {
		t.Fatalf("snapshot total %d ≠ live %d", got, invMinor(p["total"]))
	}
}

// The daily job dates each snapshot by the person's own calendar date (time
// zones from UTC−11 to UTC+14) and takes it once per local day.
func TestNetWorthSnapshotLocalDates(t *testing.T) {
	s := apitest.New(t, nil)
	ctx := context.Background()
	type person struct {
		uid string
		loc *time.Location
	}
	people := []person{}
	for _, tz := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago", "Asia/Kolkata"} {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := s.Login(t, s.Register(t, "nwtz"))
		uid := invUID(t, c)
		s.Env.ExecWorker(t, `update user_preferences set timezone = $2 where user_id = $1`, uid, tz)
		createAccount(t, c, map[string]any{"name": "Cash", "account_type": "cash", "currency": "INR", "opening_balance": "100"})
		people = append(people, person{uid, loc})
	}
	for i := 0; i < 2; i++ {
		if _, err := s.WorkerSvcs.Investments.Snapshots(ctx); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	for _, p := range people {
		local := now.In(p.loc).Format(day)
		if n := workerCount(t, s, `select count(*) from net_worth_snapshots where user_id = $1`, p.uid); n != 1 {
			t.Fatalf("%s: %d snapshot rows", p.loc, n)
		}
		if n := workerCount(t, s, `select count(*) from net_worth_snapshots where user_id = $1 and snapshot_date = $2::date`, p.uid, local); n != 1 {
			t.Fatalf("%s: snapshot not dated %s", p.loc, local)
		}
	}
}

// Text fields refuse secrets and account or folio numbers; units and grams
// take at most 4 decimals; another person's holding answers 404 everywhere.
func TestInvestmentTextDecimalsAndPrivacyRefusals(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "invrefuse"))
	other, _ := s.Login(t, s.Register(t, "invrefuse2"))
	td := invToday(t).Format(day)
	base := func(extra map[string]any) map[string]any {
		b := map[string]any{"holding_type": "mutual_fund", "label": "Fund", "currency": "INR", "started_on": td}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	for _, x := range []struct {
		body map[string]any
		code string
	}{
		{base(map[string]any{"notes": "CVV 123"}), "contains_secret"},
		{base(map[string]any{"notes": "password: hunter22"}), "contains_secret"},
		{base(map[string]any{"institution_label": "Folio 1234 5678 90"}), "masked_only"},
		{base(map[string]any{"label": "FD 0012-3456-7890"}), "masked_only"},
		{base(map[string]any{"ref_last4": "12345"}), "masked_only"},
		{base(map[string]any{"opening_amount": "100", "opening_units": "1.23456"}), "VALIDATION_ERROR"},
	} {
		r := c.Do(t, http.MethodPost, "/investments/holdings", x.body, "Idempotency-Key", key())
		if code, detail := ttCode(r); r.Status != http.StatusUnprocessableEntity || (code != x.code && detail != x.code) {
			t.Fatalf("%v: %d %s", x.body, r.Status, r.Raw)
		}
	}
	h := invCreate(t, c, base(map[string]any{"opening_amount": "100", "opening_units": "1.2345", "ref_last4": "AB12"}))
	id := invID(h)
	if u := ttMap(h["flows"].([]any)[0])["units"]; u != "1.2345" {
		t.Fatalf("units = %v", u)
	}
	for _, body := range []map[string]any{
		{"kind": "invest", "date": td, "amount": "10", "note": "OTP 445566"},
		{"kind": "invest", "date": td, "amount": "10", "units": "0.00001"},
	} {
		if r := c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/flows", body, "Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("flow %v accepted: %d", body, r.Status)
		}
	}
	for _, body := range []map[string]any{
		{"date": td, "quantity": "1.23456", "unit_price": "10"},
		{"date": td, "amount": "10", "note": "PIN 1234"},
	} {
		if r := c.Do(t, http.MethodPost, "/investments/holdings/"+id+"/values", body, "Idempotency-Key", key()); r.Status != http.StatusUnprocessableEntity {
			t.Fatalf("value %v accepted: %d", body, r.Status)
		}
	}
	v := invValue(t, c, id, map[string]any{"date": td, "quantity": "1.2345", "unit_price": "10.123456"})
	if val := ttMap(v["values"].([]any)[0]); val["quantity"] != "1.2345" || invMinor(val["value"]) != 1250 {
		t.Fatalf("value = %v", val)
	}
	// 404, never 403, for every route on someone else's holding.
	vid := ttMap(v["values"].([]any)[0])["id"].(string)
	fid := ttMap(v["flows"].([]any)[0])["id"].(string)
	ver := invVersion(v)
	for _, r := range []struct {
		method, path string
		body         map[string]any
	}{
		{http.MethodGet, "/investments/holdings/" + id, nil},
		{http.MethodPatch, "/investments/holdings/" + id, map[string]any{"version": ver, "label": "Mine"}},
		{http.MethodPost, "/investments/holdings/" + id + "/archive", map[string]any{"version": ver}},
		{http.MethodPost, "/investments/holdings/" + id + "/restore", map[string]any{"version": ver}},
		{http.MethodPost, "/investments/holdings/" + id + "/close", map[string]any{"version": ver, "date": td}},
		{http.MethodPost, "/investments/holdings/" + id + "/mature", map[string]any{"version": ver, "action": "payout"}},
		{http.MethodPost, "/investments/holdings/" + id + "/flows", map[string]any{"kind": "invest", "date": td, "amount": "1"}},
		{http.MethodPost, "/investments/holdings/" + id + "/flows/" + fid + "/void", nil},
		{http.MethodPost, "/investments/holdings/" + id + "/values", map[string]any{"date": td, "amount": "1"}},
		{http.MethodPost, "/investments/holdings/" + id + "/values/" + vid + "/void", nil},
		{http.MethodGet, "/investments/holdings/" + id + "/link-candidates?kind=invest&amount=1&date=" + td, nil},
		{http.MethodGet, "/investments/holdings/" + id + "/sip-suggestions", nil},
	} {
		var body any
		if r.body != nil {
			body = r.body
		}
		if got := other.Do(t, r.method, r.path, body, "Idempotency-Key", key()); got.Status != http.StatusNotFound {
			t.Fatalf("%s %s by another person: %d %s", r.method, r.path, got.Status, got.Raw)
		}
	}
	// Nothing changed for the owner.
	if after := invGet(t, c, id); invVersion(after) != ver || ttMap(after["holding"])["label"] != "Fund" {
		t.Fatalf("owner's holding after another person's attempts = %v", after["holding"])
	}
}
