package api_test

import (
	"archive/zip"
	"bytes"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// My Price Book (docs/PENDING_FEATURE.md §6): prices actually paid, the
// usual-price hint, shrinkflation, My inflation and fuel mileage, every
// number reproducible from the values returned with it.

// pbToday is the fixed "today" of these tests (06:00 UTC is the same
// calendar day in UTC and in India).
var pbToday = time.Date(2026, 11, 10, 6, 0, 0, 0, time.UTC)

func pbDay(days int) string { return pbToday.AddDate(0, 0, days).Format(day) }

func pbSetClock(s *apitest.Server) {
	f := func() time.Time { return pbToday }
	s.Svcs.PriceBook.Now, s.WorkerSvcs.PriceBook.Now = f, f
	s.Svcs.Insights.Now, s.WorkerSvcs.Insights.Now = f, f
}

func pbProduct(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/price-book/products", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func pbGet(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/price-book/products/"+id, nil).Expect(t, http.StatusOK).Data()
}

// pbPrice adds a price and returns the new point.
func pbPrice(t *testing.T, c *apitest.Client, id string, body map[string]any) map[string]any {
	t.Helper()
	return ttMap(c.Do(t, http.MethodPost, "/price-book/products/"+id+"/points", body, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated).Data()["point"])
}

func pbRat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("not a number: %q", s)
	}
	return r
}

// pbExact reads an exact amount {numerator, denominator}.
func pbExact(t *testing.T, v any) *big.Rat {
	t.Helper()
	m := ttMap(v)
	return new(big.Rat).SetFrac(pbRat(t, m["numerator"].(string)).Num(), pbRat(t, m["denominator"].(string)).Num())
}

// pbCheckPerUnit reproduces a point's per-unit price from the columns
// returned with it: paid ÷ (quantity × pack size × unit factor).
func pbCheckPerUnit(t *testing.T, p map[string]any) {
	t.Helper()
	paid := big.NewRat(int64(ttMap(p["paid"])["amount_minor"].(float64)), 1)
	units := new(big.Rat).Mul(pbRat(t, p["quantity"].(string)), pbRat(t, ttMap(p["pack"])["size"].(string)))
	units.Mul(units, pbRat(t, p["unit_factor"].(string)))
	if units.Cmp(pbRat(t, p["total_units"].(string))) != 0 {
		t.Fatalf("total units %v ≠ %s", units, p["total_units"])
	}
	want := new(big.Rat).Quo(paid, units)
	if got := pbExact(t, p["per_unit"]); got.Cmp(want) != 0 {
		t.Fatalf("per unit %v, reproduced %v (%v)", got, want, p)
	}
	// The rounded value is half away from zero of the exact one.
	r := new(big.Rat).Add(want, big.NewRat(1, 2))
	q := new(big.Int).Quo(r.Num(), r.Denom())
	if int64(ttMap(ttMap(p["per_unit"])["rounded"])["amount_minor"].(float64)) != q.Int64() {
		t.Fatalf("rounding of %v = %v", want, p["per_unit"])
	}
}

func pbIDs(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		switch y := x.(type) {
		case string:
			out = append(out, y)
		case map[string]any:
			if id, ok := y["point_id"].(string); ok {
				out = append(out, id)
			} else {
				out = append(out, y["id"].(string))
			}
		}
	}
	return out
}

func pbPoint(d map[string]any, id string) map[string]any {
	for _, p := range d["points"].([]any) {
		if ttMap(p)["id"] == id {
			return ttMap(p)
		}
	}
	return nil
}

// Products, units and the unit lock; per-unit prices with the rounding
// shown; the usual-price hint with its minimum history and the points it
// used; seen points; currencies never mixed; MRP; transactions; archive;
// idempotency and versions; search, limits; 404 for everyone else.
func TestPriceBookProductsPointsAndHints(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	c, _ := s.Login(t, s.Register(t, "shopper"))
	other, _ := s.Login(t, s.Register(t, "snoop"))

	// Units convert only within a dimension; fuel is in litres.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products", map[string]any{"name": "Rice", "unit": "kg", "default_pack_size": "500",
		"default_pack_unit": "ml"}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "unit_dimension")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products", map[string]any{"name": "Petrol", "unit": "kg", "default_pack_size": "1",
		"is_fuel": true}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "fuel_unit")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products", map[string]any{"name": "Card 4111 1111 1111 1111", "unit": "kg",
		"default_pack_size": "1"}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "contains_secret")

	// Idempotent create; the key cannot be reused for another body; names are unique.
	body := map[string]any{"name": "Amul Taaza", "group": "Milk", "unit": "L", "default_pack_size": "500", "default_pack_unit": "ml"}
	k := key()
	milk := c.Do(t, http.MethodPost, "/price-book/products", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	again := c.Do(t, http.MethodPost, "/price-book/products", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != milk["id"] {
		t.Fatalf("replay = %s", again.Raw)
	}
	if r := c.Do(t, http.MethodPost, "/price-book/products", map[string]any{"name": "Other", "unit": "kg", "default_pack_size": "1"},
		"Idempotency-Key", k); r.ErrorCode() != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("reused key = %s", r.Raw)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products", map[string]any{"name": "amul  taaza", "unit": "L", "default_pack_size": "1"},
		"Idempotency-Key", key()), http.StatusConflict, "product_name_taken")
	mid := milk["id"].(string)
	if milk["unit_locked"] != false || ttMap(milk["default_pack"])["size"] != "500" || ttMap(milk["default_pack"])["unit"] != "ml" || milk["version"] != 1.0 {
		t.Fatalf("milk = %v", milk)
	}

	// Exact per-unit prices: ₹164 for 3 × 1 L is 54.666… per L, shown rounded to 54.67.
	p1 := pbPrice(t, c, mid, map[string]any{"paid": "164", "quantity": "3", "pack_size": "1", "pack_unit": "L", "store": "Fresh Mart",
		"observed_on": pbDay(-60)})
	pu := ttMap(p1["per_unit"])
	if pu["numerator"] != "16400" || pu["denominator"] != "3" || pu["exact"] != false || pu["decimal"] != "54.666667" ||
		ttMap(pu["rounded"])["amount"] != "54.67" || p1["unit_factor"] != "1" || p1["total_units"] != "3" || p1["usual"] != nil {
		t.Fatalf("per unit = %v", p1)
	}
	pbCheckPerUnit(t, p1)
	// A 500 ml pack of a product in litres: factor 1/1000, ₹30 → ₹60.00/L exactly. MRP shows the discount.
	p2 := pbPrice(t, c, mid, map[string]any{"paid": "60", "quantity": "2", "mrp": "35", "store": "Corner Shop", "observed_on": pbDay(-50)})
	if p2["unit_factor"] != "1/1000" || p2["total_units"] != "1" || ttMap(ttMap(p2["per_unit"])["rounded"])["amount"] != "60.00" ||
		ttMap(p2["per_unit"])["exact"] != true || money(p2, "discount") != "10.00" || money(p2, "mrp") != "35.00" {
		t.Fatalf("pack in ml = %v", p2)
	}
	pbCheckPerUnit(t, p2)
	// The unit is locked once there are points.
	cur := pbGet(t, c, mid)
	ttExpectCode(t, c.Do(t, http.MethodPut, "/price-book/products/"+mid, map[string]any{"name": "Amul Taaza", "unit": "kg", "default_pack_size": "1",
		"version": cur["version"]}), http.StatusUnprocessableEntity, "unit_locked")
	if cur["unit_locked"] != true || cur["point_count"] != 2.0 {
		t.Fatalf("locked = %v", cur)
	}

	// The hint needs 3 earlier bought points; a seen price check never counts in its basis.
	p3 := pbPrice(t, c, mid, map[string]any{"paid": "56", "pack_size": "1", "pack_unit": "L", "store": "Fresh Mart", "observed_on": pbDay(-40)})
	if p3["usual"] != nil {
		t.Fatalf("hint with 2 earlier points = %v", p3["usual"])
	}
	seen := pbPrice(t, c, mid, map[string]any{"kind": "seen", "paid": "999", "pack_size": "1", "pack_unit": "L", "store": "Mall",
		"observed_on": pbDay(-35)})
	if seen["kind"] != "seen" || seen["source"] != "manual" {
		t.Fatalf("seen = %v", seen)
	}
	// Median of 54.666…, 60, 56 = 56; ₹64.40/L is exactly +15 %.
	hot := pbPrice(t, c, mid, map[string]any{"paid": "64.40", "pack_size": "1", "pack_unit": "L", "store": "Fresh Mart", "observed_on": pbDay(-5)})
	u := ttMap(hot["usual"])
	if u == nil || u["triggered"] != true || ttMap(ttMap(u["usual"])["rounded"])["amount"] != "56.00" || ttMap(u["change"])["basis_points"] != 1500.0 ||
		u["threshold_pct"] != 15.0 || strings.Join(pbIDs(u["basis"]), ",") != strings.Join([]string{p1["id"].(string), p2["id"].(string), p3["id"].(string)}, ",") {
		t.Fatalf("hint = %v", u)
	}
	// One paisa less is below the threshold.
	cool := pbPrice(t, c, mid, map[string]any{"kind": "seen", "paid": "64.39", "pack_size": "1", "pack_unit": "L", "observed_on": pbDay(-5)})
	if ttMap(cool["usual"])["triggered"] != false {
		t.Fatalf("below threshold = %v", cool["usual"])
	}
	// The threshold is the person's (5–50 %), versioned.
	ttExpectCode(t, c.Do(t, http.MethodPut, "/price-book/settings", map[string]any{"hint_threshold_pct": 60, "hint_insights": true, "version": 0}),
		http.StatusUnprocessableEntity, "too_large")
	st := c.Do(t, http.MethodPut, "/price-book/settings", map[string]any{"hint_threshold_pct": 20, "hint_insights": true, "version": 0}).
		Expect(t, http.StatusOK).Data()
	if r := c.Do(t, http.MethodPut, "/price-book/settings", map[string]any{"hint_threshold_pct": 30, "hint_insights": true, "version": 0}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale settings = %s", r.Raw)
	}
	if p := pbPoint(pbGet(t, c, mid), hot["id"].(string)); ttMap(p["usual"])["triggered"] != false || ttMap(p["usual"])["threshold_pct"] != 20.0 {
		t.Fatalf("20 %% threshold = %v", p["usual"])
	}
	c.Do(t, http.MethodPut, "/price-book/settings", map[string]any{"hint_threshold_pct": 15, "hint_insights": false, "version": st["version"]}).
		Expect(t, http.StatusOK)

	// The insight follows the same rule, only when hints in Insights are on, and says why.
	priceInsights := func() []map[string]any {
		c.Do(t, http.MethodPost, "/ai/insights/generate", nil).Expect(t, http.StatusOK)
		var out []map[string]any
		for _, x := range c.Do(t, http.MethodGet, "/insights?kind=anomaly", nil).Expect(t, http.StatusOK).List() {
			if ttMap(x)["subtype"] == "price_above_usual" {
				out = append(out, ttMap(x))
			}
		}
		return out
	}
	if l := priceInsights(); len(l) != 0 {
		t.Fatalf("insight while off = %v", l)
	}
	st = c.Do(t, http.MethodGet, "/price-book/settings", nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPut, "/price-book/settings", map[string]any{"hint_threshold_pct": 15, "hint_insights": true, "version": st["version"]}).
		Expect(t, http.StatusOK)
	l := priceInsights()
	if len(l) != 1 || l[0]["rule_code"] != "per_unit_above_median_of_last_5_by_threshold" || l[0]["message_code"] != "price_above_usual" ||
		ttMap(l[0]["evidence"])["price_point_id"] != hot["id"] || ttMap(l[0]["evidence"])["basis_count"] != 3.0 ||
		ttMap(ttMap(l[0]["message_params"])["usual"])["amount"] != "56.00" || ttMap(l[0]["message_params"])["percent"] != "15.00" {
		t.Fatalf("insight = %v", l)
	}
	refs := map[string]bool{}
	for _, r := range l[0]["evidence_refs"].([]any) {
		refs[ttMap(r)["type"].(string)+":"+ttMap(r)["id"].(string)] = true
	}
	if !refs["tracked_product:"+mid] || !refs["price_point:"+p1["id"].(string)] {
		t.Fatalf("refs = %v", l[0]["evidence_refs"])
	}
	if len(priceInsights()) != 1 {
		t.Fatal("the insight was recorded twice")
	}

	// Currencies are never mixed: a USD price has its own history.
	usd := pbPrice(t, c, mid, map[string]any{"paid": "2.50", "currency": "USD", "pack_size": "1", "pack_unit": "L", "observed_on": pbDay(-3)})
	if usd["usual"] != nil || ttMap(ttMap(usd["per_unit"])["rounded"])["currency"] != "USD" {
		t.Fatalf("usd = %v", usd)
	}
	d := pbGet(t, c, mid)
	if strings.Join(ownStrs(d["currencies"]), ",") != "INR,USD" {
		t.Fatalf("currencies = %v", d["currencies"])
	}
	for _, sr := range d["series"].([]any) {
		for _, pt := range ttMap(sr)["points"].([]any) {
			if ttMap(ttMap(pt)["per_unit"])["currency"] != ttMap(sr)["currency"] {
				t.Fatalf("mixed series = %v", sr)
			}
		}
	}
	for _, p := range d["points"].([]any) {
		pbCheckPerUnit(t, ttMap(p))
	}
	// The cheapest store in 90 days compares bought points with a store: Fresh Mart's 54.67 (the USD point has no store).
	ch := d["cheapest_90d"].([]any)
	if len(ch) != 1 || ttMap(ttMap(ch[0])["store"])["name"] != "Fresh Mart" || ttMap(ch[0])["point_id"] != p1["id"] {
		t.Fatalf("cheapest = %v", ch)
	}

	// Shrinkflation: 500 g → 450 g at the same price at the same store, an 11.11 % per-unit increase.
	bis := pbProduct(t, c, map[string]any{"name": "Marie biscuits", "group": "Biscuits", "unit": "g", "default_pack_size": "500"})
	bid := bis["id"].(string)
	pbPrice(t, c, bid, map[string]any{"paid": "99", "store": "Fresh Mart", "observed_on": pbDay(-30)})
	pbPrice(t, c, bid, map[string]any{"paid": "60", "pack_size": "300", "store": "Corner Shop", "observed_on": pbDay(-25)})
	small := pbPrice(t, c, bid, map[string]any{"paid": "99", "pack_size": "450", "store": "Fresh Mart", "observed_on": pbDay(-10)})
	pc := ttMap(small["pack_change"])
	if pc == nil || pc["shrinkflation"] != true || ttMap(pc["per_unit_change"])["percent"] != "11.11" || ttMap(pc["from_pack"])["size"] != "500" ||
		ttMap(pc["to_pack"])["size"] != "450" || ttMap(pc["per_pack_change"])["basis_points"] != 0.0 {
		t.Fatalf("pack change = %v", pc)
	}
	bd := pbGet(t, c, bid)
	if strings.Join(ownStrs(bd["flags"]), ",") != "shrinkflation" || len(bd["pack_changes"].([]any)) != 1 {
		t.Fatalf("biscuits = %v / %v", bd["flags"], bd["pack_changes"])
	}

	// Add to Price Book from a transaction: the price is the transaction amount, once.
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	cut := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "350", "merchant_name": "Style Barber",
		"local_date": pbDay(-9)})["id"].(string)
	hair := pbProduct(t, c, map[string]any{"name": "Haircut", "unit": "visit", "default_pack_size": "1"})
	hp := pbPrice(t, c, hair["id"].(string), map[string]any{"transaction_id": cut})
	if hp["source"] != "transaction" || money(hp, "paid") != "350.00" || hp["observed_on"] != pbDay(-9) || ttMap(hp["store"])["name"] != "Style Barber" ||
		ttMap(ttMap(hp["per_unit"])["rounded"])["amount"] != "350.00" {
		t.Fatalf("from transaction = %v", hp)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products/"+hair["id"].(string)+"/points", map[string]any{"transaction_id": cut},
		"Idempotency-Key", key()), http.StatusConflict, "price_already_added")
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/price-book/points/"+hp["id"].(string), map[string]any{"version": hp["version"], "paid": "1"}),
		http.StatusUnprocessableEntity, "linked_to_transaction")
	othersTx := createTx(t, other, map[string]any{"type": "expense", "account_id": createAccount(t, other, map[string]any{"name": "B", "account_type": "bank",
		"currency": "INR", "opening_balance": "100"})["id"], "amount": "10"})["id"].(string)
	gfField(t, c.Do(t, http.MethodPost, "/price-book/products/"+hair["id"].(string)+"/points", map[string]any{"transaction_id": othersTx},
		"Idempotency-Key", key()), "body.transaction_id")

	// Versioned point edits and deletes.
	upd := c.Do(t, http.MethodPatch, "/price-book/points/"+p2["id"].(string), map[string]any{"version": p2["version"], "quantity": "1"}).
		Expect(t, http.StatusOK).Data()
	if ttMap(ttMap(ttMap(upd["point"])["per_unit"])["rounded"])["amount"] != "120.00" {
		t.Fatalf("edited = %v", upd["point"])
	}
	if r := c.Do(t, http.MethodPatch, "/price-book/points/"+p2["id"].(string), map[string]any{"version": p2["version"], "quantity": "3"}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale point = %s", r.Raw)
	}
	c.Do(t, http.MethodDelete, "/price-book/points/"+cool["id"].(string)+"?version=2", nil).Expect(t, http.StatusConflict)
	c.Do(t, http.MethodDelete, "/price-book/points/"+cool["id"].(string)+"?version=1", nil).Expect(t, http.StatusOK)

	// Archive keeps the points and stops new ones.
	hd := pbGet(t, c, hair["id"].(string))
	arch := c.Do(t, http.MethodPost, "/price-book/products/"+hair["id"].(string)+"/archive", map[string]any{"version": hd["version"]}).Expect(t, http.StatusOK).Data()
	if arch["archived"] != true || arch["point_count"] != 1.0 {
		t.Fatalf("archived = %v", arch)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products/"+hair["id"].(string)+"/archive", map[string]any{"version": arch["version"]}),
		http.StatusConflict, "product_already_archived")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products/"+hair["id"].(string)+"/points", map[string]any{"paid": "300"},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "product_archived")
	list := c.Do(t, http.MethodGet, "/price-book/products", nil).Expect(t, http.StatusOK).List()
	if len(list) != 2 || ttMap(list[0])["name"] != "Marie biscuits" || ttMap(list[1])["name"] != "Amul Taaza" {
		t.Fatalf("list = %v", list)
	}
	c.Do(t, http.MethodPost, "/price-book/products/"+hair["id"].(string)+"/restore", map[string]any{"version": arch["version"]}).Expect(t, http.StatusOK)

	// The list carries the latest price and its flags.
	for _, x := range c.Do(t, http.MethodGet, "/price-book/products?group=milk", nil).Expect(t, http.StatusOK).List() {
		if ttMap(x)["id"] != mid || ttMap(ttMap(x)["latest"])["point_id"] != usd["id"] {
			t.Fatalf("milk in list = %v", x)
		}
	}

	// Search finds tracked products by name or group; limits are listed.
	sr := c.Do(t, http.MethodGet, "/search?q=biscu&scope=tracked_products&save=true", nil).Expect(t, http.StatusOK).Data()
	if hits := sr["tracked_products"].([]any); len(hits) != 1 || ttMap(hits[0])["id"] != bid || ttMap(hits[0])["unit"] != "g" {
		t.Fatalf("search = %v", sr["tracked_products"])
	}
	if hits := other.Do(t, http.MethodGet, "/search?q=biscu", nil).Expect(t, http.StatusOK).Data()["tracked_products"].([]any); len(hits) != 0 {
		t.Fatalf("someone else found %v", hits)
	}
	lim := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()
	if lim["max_tracked_products"] != 500.0 || lim["max_price_points"] != 20000.0 {
		t.Fatalf("limits = %v", lim)
	}

	// Anyone else gets 404 everywhere.
	for _, rq := range []struct {
		m, p string
		b    map[string]any
	}{
		{http.MethodGet, "/price-book/products/" + mid, nil},
		{http.MethodPut, "/price-book/products/" + mid, map[string]any{"name": "X", "unit": "L", "default_pack_size": "1", "version": 1}},
		{http.MethodPost, "/price-book/products/" + mid + "/archive", map[string]any{"version": 1}},
		{http.MethodPost, "/price-book/products/" + mid + "/points", map[string]any{"paid": "1"}},
		{http.MethodPatch, "/price-book/points/" + p1["id"].(string), map[string]any{"version": 1, "quantity": "1"}},
		{http.MethodDelete, "/price-book/points/" + p1["id"].(string) + "?version=1", nil},
	} {
		if r := other.Do(t, rq.m, rq.p, rq.b, "Idempotency-Key", key()); r.Status != http.StatusNotFound {
			t.Fatalf("%s %s by someone else = %d %s", rq.m, rq.p, r.Status, r.Raw)
		}
	}
	if l := other.Do(t, http.MethodGet, "/price-book/products", nil).Expect(t, http.StatusOK).List(); len(l) != 0 {
		t.Fatalf("someone else lists %v", l)
	}

	// Fair use: 500 products (archived included).
	capper := newPerson(t, s, "capper", nil)
	s.Env.ExecWorker(t, `insert into price_book_products (user_id, name, name_normalized, unit, default_pack_size, default_pack_unit, archived_at)
		select $1, 'Box ' || g, 'box ' || g, 'kg', 1, 'kg', case when g % 2 = 0 then now() end from generate_series(1, 499) g`, capper.id)
	pbProduct(t, capper.c, map[string]any{"name": "Last one", "unit": "kg", "default_pack_size": "1"})
	ttExpectCode(t, capper.c.Do(t, http.MethodPost, "/price-book/products", map[string]any{"name": "One too many", "unit": "kg", "default_pack_size": "1"},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "record_limit_reached")
}

// Reviewed receipt line items matched by auto-capture rules (only the
// person's reviewed values), confirmed with an edited pack and quantity,
// once per line; unmatched lines offer "Track this product".
func TestPriceBookReceiptSuggestions(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	c, _ := s.Login(t, s.Register(t, "receipts"))
	other, _ := s.Login(t, s.Register(t, "peeker"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "1", "merchant_name": "Other Store"})
	var otherStore string
	for _, m := range c.Do(t, http.MethodGet, "/merchants", nil).Expect(t, http.StatusOK).List() {
		if ttMap(m)["name"] == "Other Store" {
			otherStore = ttMap(m)["id"].(string)
		}
	}
	milk := pbProduct(t, c, map[string]any{"name": "Amul Taaza", "unit": "L", "default_pack_size": "500", "default_pack_unit": "ml",
		"capture_rules": []any{map[string]any{"match_type": "contains", "pattern": "taaza"}}})
	rice := pbProduct(t, c, map[string]any{"name": "Basmati", "unit": "kg", "default_pack_size": "5",
		"capture_rules": []any{map[string]any{"match_type": "starts_with", "pattern": "basmati", "merchant_ids": []string{otherStore}}}})
	if r := ttMap(rice["capture_rules"].([]any)[0]); strings.Join(ownStrs(r["merchant_names"]), ",") != "Other Store" {
		t.Fatalf("rule = %v", r)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products", map[string]any{"name": "X", "unit": "kg", "default_pack_size": "1",
		"capture_rules": []any{map[string]any{"match_type": "regex", "pattern": ".*"}}}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "invalid_choice")

	page := uploadFile(t, c, "receipt", "bill.png", "image/png", mediaPNG(t, 30, 40))
	rc := c.Do(t, http.MethodPost, "/receipts", map[string]any{"file_ids": []string{page}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	rcID := rc["id"].(string)
	// Unreviewed values are never used.
	ttExpectCode(t, c.Do(t, http.MethodGet, "/price-book/receipts/"+rcID+"/suggestions", nil), http.StatusUnprocessableEntity, "receipt_not_reviewed")
	rc = c.Do(t, http.MethodGet, "/receipts/"+rcID, nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/receipts/"+rcID+"/review", map[string]any{"merchant_name": "Fresh Mart", "receipt_date": pbDay(-2), "currency": "INR",
		"total": "550", "version": rc["version"], "line_items": []any{
			map[string]any{"description": "AMUL TAAZA 500ML", "quantity": "2", "amount": "60"},
			map[string]any{"description": "Basmati Rice 5kg", "amount": "450"},
			map[string]any{"description": "Soap", "amount": "40"},
		}}).Expect(t, http.StatusOK)
	sg := c.Do(t, http.MethodGet, "/price-book/receipts/"+rcID+"/suggestions", nil).Expect(t, http.StatusOK).Data()
	lines := sg["lines"].([]any)
	if sg["found_count"] != 1.0 || sg["receipt_date"] != pbDay(-2) || ttMap(sg["store"])["name"] != "Fresh Mart" || len(lines) != 3 {
		t.Fatalf("suggestions = %v", sg)
	}
	l1 := ttMap(lines[0])
	m := ttMap(l1["matches"].([]any)[0])
	if m["product_id"] != milk["id"] || m["quantity"] != "2" || ttMap(m["pack"])["size"] != "500" || m["already_added"] != false ||
		ttMap(ttMap(m["preview_per_unit"])["rounded"])["amount"] != "60.00" || money(l1, "paid") != "60.00" {
		t.Fatalf("milk line = %v", l1)
	}
	// The rice rule is scoped to another store; unmatched lines offer "Track this product".
	l2 := ttMap(lines[1])
	if len(l2["matches"].([]any)) != 0 || ttMap(l2["track"])["name"] != "Basmati Rice 5kg" || ttMap(ttMap(l2["track"])["capture_rule"])["match_type"] != "equals" {
		t.Fatalf("rice line = %v", l2)
	}
	other.Do(t, http.MethodGet, "/price-book/receipts/"+rcID+"/suggestions", nil).Expect(t, http.StatusNotFound)

	// Confirm with an edited quantity: date, store and currency come from the receipt.
	k := key()
	conf := map[string]any{"items": []any{map[string]any{"line_item_id": l1["line_item_id"], "product_id": milk["id"], "quantity": "2", "pack_size": "0.5",
		"pack_unit": "L"}}}
	res := c.Do(t, http.MethodPost, "/price-book/receipts/"+rcID+"/points", conf, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	pt := ttMap(res["points"].([]any)[0])
	if pt["source"] != "receipt" || pt["receipt_id"] != rcID || pt["observed_on"] != pbDay(-2) || ttMap(pt["store"])["name"] != "Fresh Mart" ||
		money(pt, "paid") != "60.00" || ttMap(ttMap(pt["per_unit"])["rounded"])["amount"] != "60.00" {
		t.Fatalf("receipt point = %v", pt)
	}
	pbCheckPerUnit(t, pt)
	if r := c.Do(t, http.MethodPost, "/price-book/receipts/"+rcID+"/points", conf, "Idempotency-Key", k); r.Headers.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay = %s", r.Raw)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/receipts/"+rcID+"/points", conf, "Idempotency-Key", key()), http.StatusConflict, "price_already_added")
	if r := other.Do(t, http.MethodPost, "/price-book/receipts/"+rcID+"/points", conf, "Idempotency-Key", key()); r.Status != http.StatusNotFound ||
		r.ErrorCode() != "NOT_FOUND" {
		t.Fatalf("someone else's receipt = %d %s", r.Status, r.Raw)
	}
	sg = c.Do(t, http.MethodGet, "/price-book/receipts/"+rcID+"/suggestions", nil).Expect(t, http.StatusOK).Data()
	if sg["found_count"] != 0.0 || sg["added_count"] != 1.0 || ttMap(ttMap(sg["lines"].([]any)[0])["matches"].([]any)[0])["already_added"] != true {
		t.Fatalf("after adding = %v", sg)
	}
}

// My inflation: the basket, weights from earlier spending, change per
// product, the weighted rate per currency, coverage of all spending, the
// typed-in official figure and saved snapshots — all reproducible from
// the table. Seen points never count.
func TestPriceBookInflation(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	c, _ := s.Login(t, s.Register(t, "inflation"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "9000", "local_date": "2026-05-01"})

	empty := c.Do(t, http.MethodGet, "/price-book/inflation", nil).Expect(t, http.StatusOK).Data()
	if len(empty["currencies"].([]any)) != 0 || empty["recent"].(map[string]any)["from"] != "2025-11-11" || ttMap(empty["earlier"])["to"] != "2025-11-10" {
		t.Fatalf("empty = %v", empty)
	}
	milk := pbProduct(t, c, map[string]any{"name": "Milk", "unit": "L", "default_pack_size": "1"})["id"].(string)
	rice := pbProduct(t, c, map[string]any{"name": "Rice", "unit": "kg", "default_pack_size": "5"})["id"].(string)
	onlyNew := pbProduct(t, c, map[string]any{"name": "New thing", "unit": "piece", "default_pack_size": "1"})["id"].(string)
	for _, p := range []struct{ id, on, paid, kind string }{
		{milk, "2025-03-01", "50", ""}, {milk, "2025-06-01", "50", ""}, {milk, "2026-01-01", "55", ""}, {milk, "2026-06-01", "65", ""},
		{milk, "2026-07-01", "999", "seen"}, {milk, "2025-04-01", "1", "seen"},
		{rice, "2025-08-01", "300", ""}, {rice, "2026-08-01", "330", ""},
		{onlyNew, "2026-09-01", "10", ""},
	} {
		body := map[string]any{"paid": p.paid, "observed_on": p.on}
		if p.kind != "" {
			body["kind"] = p.kind
		}
		pbPrice(t, c, p.id, body)
	}
	pbPrice(t, c, rice, map[string]any{"paid": "5", "currency": "USD", "observed_on": "2026-08-02"})
	inf := c.Do(t, http.MethodGet, "/price-book/inflation", nil).Expect(t, http.StatusOK).Data()
	curs := inf["currencies"].([]any)
	if len(curs) != 2 {
		t.Fatalf("currencies = %v", curs)
	}
	in := ttMap(curs[0])
	if in["currency"] != "INR" || in["product_count"] != 2.0 || ttMap(in["rate"])["basis_points"] != 1250.0 || ttMap(in["rate"])["numerator"] != "1" ||
		ttMap(in["rate"])["denominator"] != "8" || money(in, "earlier_total") != "400.00" || money(in, "recent_total") != "450.00" ||
		money(in, "spending") != "9000.00" || ttMap(in["coverage"])["basis_points"] != 500.0 || in["low_coverage"] != true {
		t.Fatalf("INR = %v", in)
	}
	// Reproduce the rate from the table: Σ earlier_spend × (new ÷ old − 1) ÷ Σ earlier_spend.
	sum, total := new(big.Rat), new(big.Rat)
	for _, r := range in["rows"].([]any) {
		row := ttMap(r)
		spend := big.NewRat(int64(ttMap(row["earlier_spend"])["amount_minor"].(float64)), 1)
		change := new(big.Rat).Quo(pbExact(t, row["new_average"]), pbExact(t, row["old_average"]))
		change.Sub(change, big.NewRat(1, 1))
		if change.Cmp(pbExact(t, row["change"])) != 0 {
			t.Fatalf("change of %v", row)
		}
		sum.Add(sum, new(big.Rat).Mul(spend, change))
		total.Add(total, spend)
		if w := new(big.Rat).Quo(spend, big.NewRat(40000, 1)); w.Cmp(pbExact(t, row["weight"])) != 0 {
			t.Fatalf("weight of %v", row)
		}
	}
	if sum.Quo(sum, total).Cmp(big.NewRat(1, 8)) != 0 {
		t.Fatalf("not reproducible: %v", sum)
	}
	// Every figure of the table reproduces from the columns shown with it:
	// weight = earlier_spend ÷ earlier_total, contribution = weight × change,
	// Σ contributions = rate, coverage = recent_total ÷ spending, and the
	// row spends add up to the totals.
	earlierTotal := big.NewRat(int64(ttMap(in["earlier_total"])["amount_minor"].(float64)), 1)
	recentTotal := big.NewRat(int64(ttMap(in["recent_total"])["amount_minor"].(float64)), 1)
	contribs, earlierSum, recentSum := new(big.Rat), new(big.Rat), new(big.Rat)
	for _, r := range in["rows"].([]any) {
		row := ttMap(r)
		spend := big.NewRat(int64(ttMap(row["earlier_spend"])["amount_minor"].(float64)), 1)
		earlierSum.Add(earlierSum, spend)
		recentSum.Add(recentSum, big.NewRat(int64(ttMap(row["recent_spend"])["amount_minor"].(float64)), 1))
		w := new(big.Rat).Quo(spend, earlierTotal)
		if w.Cmp(pbExact(t, row["weight"])) != 0 {
			t.Fatalf("weight ≠ earlier_spend ÷ earlier_total: %v", row)
		}
		if c := new(big.Rat).Mul(w, pbExact(t, row["change"])); c.Cmp(pbExact(t, row["contribution"])) != 0 {
			t.Fatalf("contribution ≠ weight × change: %v", row)
		}
		contribs.Add(contribs, pbExact(t, row["contribution"]))
	}
	if contribs.Cmp(pbExact(t, in["rate"])) != 0 || earlierSum.Cmp(earlierTotal) != 0 || recentSum.Cmp(recentTotal) != 0 {
		t.Fatalf("totals: Σ contributions %v, Σ earlier %v, Σ recent %v, row %v", contribs, earlierSum, recentSum, in)
	}
	spent := big.NewRat(int64(ttMap(in["spending"])["amount_minor"].(float64)), 1)
	if cov := new(big.Rat).Quo(recentTotal, spent); cov.Cmp(pbExact(t, in["coverage"])) != 0 {
		t.Fatalf("coverage ≠ recent_total ÷ spending: %v", in["coverage"])
	}
	first := ttMap(in["rows"].([]any)[0])
	if first["name"] != "Rice" || ttMap(first["weight"])["percent"] != "75.00" || ttMap(ttMap(first["old_average"])["rounded"])["amount"] != "60.00" {
		t.Fatalf("rice row = %v", first)
	}
	// Milk's averages ignore the ₹999 and ₹1 price checks.
	if m := ttMap(in["rows"].([]any)[1]); ttMap(ttMap(m["new_average"])["rounded"])["amount"] != "60.00" || ttMap(ttMap(m["old_average"])["rounded"])["amount"] != "50.00" {
		t.Fatalf("milk row = %v", m)
	}
	// USD stays separate: one point is not a basket.
	if u := ttMap(curs[1]); u["currency"] != "USD" || u["rate"] != nil || u["product_count"] != 0.0 {
		t.Fatalf("USD = %v", u)
	}
	nib := inf["not_in_basket"].([]any)
	if len(nib) != 1 || ttMap(nib[0])["product_id"] != onlyNew || ttMap(nib[0])["reason"] != "no_earlier_purchase" {
		t.Fatalf("not in basket = %v", nib)
	}

	// The official figure is typed in by hand, versioned.
	b := c.Do(t, http.MethodPut, "/price-book/inflation/benchmarks/INR", map[string]any{"rate": "5.4", "label": "Official CPI", "version": 0}).
		Expect(t, http.StatusOK).Data()
	if ttMap(b["rate"])["basis_points"] != 540.0 || b["version"] != 1.0 {
		t.Fatalf("benchmark = %v", b)
	}
	if r := c.Do(t, http.MethodPut, "/price-book/inflation/benchmarks/INR", map[string]any{"rate": "6", "label": "CPI", "version": 0}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale benchmark = %s", r.Raw)
	}
	inf = c.Do(t, http.MethodGet, "/price-book/inflation", nil).Expect(t, http.StatusOK).Data()
	if bm := ttMap(ttMap(inf["currencies"].([]any)[0])["benchmark"]); bm["label"] != "Official CPI" {
		t.Fatalf("benchmark shown = %v", bm)
	}
	c.Do(t, http.MethodDelete, "/price-book/inflation/benchmarks/INR?version=1", nil).Expect(t, http.StatusOK)

	// Snapshots: one per currency per day, idempotent, none for an empty basket.
	k := key()
	snap := c.Do(t, http.MethodPost, "/price-book/inflation/snapshots", map[string]any{"currency": "INR"}, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	if snap["rate_basis_points"] != 1250.0 || snap["as_of"] != pbDay(0) || len(ttMap(snap["result"])["rows"].([]any)) != 2 {
		t.Fatalf("snapshot = %v", snap)
	}
	c.Do(t, http.MethodPost, "/price-book/inflation/snapshots", map[string]any{"currency": "INR"}, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/inflation/snapshots", map[string]any{"currency": "INR"}, "Idempotency-Key", key()),
		http.StatusConflict, "snapshot_exists")
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/inflation/snapshots", map[string]any{"currency": "USD"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "basket_empty")
	if l := c.Do(t, http.MethodGet, "/price-book/inflation/snapshots?currency=INR", nil).Expect(t, http.StatusOK).List(); len(l) != 1 {
		t.Fatalf("snapshots = %v", l)
	}
}

// Fuel mode: mileage only between full-tank fills (partial fills carried
// forward), cost per km, rounding of litres × price per litre, odometer
// order, and the readings reaching the vehicle in Things I Own (once per
// fill, removed with it) where they move its km-based service schedule.
func TestPriceBookFuelMileageFeedsThingsIOwn(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	c, _ := s.Login(t, s.Register(t, "rider"))
	other, _ := s.Login(t, s.Register(t, "stranger"))
	noUnit := ownCreate(t, c, map[string]any{"name": "Lamp", "price": "100", "purchased_on": "2026-01-01"})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products", map[string]any{"name": "Petrol", "unit": "L", "default_pack_size": "1",
		"is_fuel": true, "vehicle_item_id": noUnit["id"]}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "vehicle_needs_km")
	scooter := ownCreate(t, c, map[string]any{"name": "Scooter", "price": "60000", "purchased_on": "2026-01-01", "usage_method": "readings", "usage_unit": "km"})
	sid := scooter["id"].(string)
	ownDo(t, c, http.MethodPost, sid, "/schedules", map[string]any{"label": "Service", "every_usage": 500, "last_reading": 10000}).Expect(t, http.StatusOK)
	gfField(t, other.Do(t, http.MethodPost, "/price-book/products", map[string]any{"name": "Petrol", "unit": "L", "default_pack_size": "1",
		"is_fuel": true, "vehicle_item_id": sid}, "Idempotency-Key", key()), "body.vehicle_item_id")

	petrol := pbProduct(t, c, map[string]any{"name": "Petrol", "unit": "L", "default_pack_size": "1", "is_fuel": true, "vehicle_item_id": sid})
	pid := petrol["id"].(string)
	if petrol["vehicle_name"] != "Scooter" {
		t.Fatalf("petrol = %v", petrol)
	}
	milk := pbProduct(t, c, map[string]any{"name": "Milk", "unit": "L", "default_pack_size": "1"})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products/"+milk["id"].(string)+"/fuel-fills", map[string]any{"litres": "1", "total": "1",
		"odometer_km": 1, "full_tank": true}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "not_fuel")
	fill := func(on string, odo int, litres string, price map[string]any, full bool) map[string]any {
		body := map[string]any{"observed_on": on, "odometer_km": odo, "litres": litres, "full_tank": full, "store": "HP Pump"}
		for k, v := range price {
			body[k] = v
		}
		return c.Do(t, http.MethodPost, "/price-book/products/"+pid+"/fuel-fills", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	}
	gfField(t, c.Do(t, http.MethodPost, "/price-book/products/"+pid+"/fuel-fills", map[string]any{"litres": "1", "odometer_km": 1, "full_tank": true,
		"total": "1", "price_per_litre": "1"}, "Idempotency-Key", key()), "body.total")
	f1 := fill(pbDay(-30), 10000, "5", map[string]any{"price_per_litre": "100"}, true)
	if money(ttMap(f1["point"]), "paid") != "500.00" || ttMap(ttMap(f1["point"])["fuel"])["full_tank"] != true {
		t.Fatalf("fill 1 = %v", f1)
	}
	f2 := fill(pbDay(-20), 10100, "2", map[string]any{"total": "210"}, false)
	f3 := fill(pbDay(-10), 10400, "4", map[string]any{"total": "400"}, true)
	// Litres × price per litre is rounded half away from zero, and the rounding is shown.
	f4 := fill(pbDay(-5), 10500, "35.123", map[string]any{"price_per_litre": "105.40"}, false)
	if money(ttMap(f4["point"]), "paid") != "3701.96" || ttMap(f4["total_exact"])["decimal"] != "3701.964200" || ttMap(f4["total_exact"])["exact"] != false {
		t.Fatalf("fill 4 = %v", f4)
	}
	// Readings must increase with the date.
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products/"+pid+"/fuel-fills", map[string]any{"observed_on": pbDay(-1), "odometer_km": 10450,
		"litres": "1", "total": "100", "full_tank": false}, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "odometer_out_of_order")

	fuel := c.Do(t, http.MethodGet, "/price-book/vehicles/"+sid+"/fuel", nil).Expect(t, http.StatusOK).Data()
	segs := fuel["segments"].([]any)
	if len(segs) != 1 {
		t.Fatalf("segments = %v", segs)
	}
	sg := ttMap(segs[0])
	// 400 km on 2 + 4 L (the partial fill carried in) = 66.67 km/L; ₹610 / 400 km = ₹1.525 → ₹1.53/km.
	if sg["from_point_id"] != ttMap(f1["point"])["id"] || sg["to_point_id"] != ttMap(f3["point"])["id"] || sg["distance_km"] != 400.0 ||
		sg["litres"] != "6" || ttMap(sg["km_per_litre"])["value"] != "66.67" || ttMap(sg["km_per_litre"])["numerator"] != "200" ||
		ttMap(ttMap(sg["cost"])["rounded"])["amount"] != "610.00" || ttMap(ttMap(sg["cost_per_km"])["rounded"])["amount"] != "1.53" ||
		ttMap(sg["cost_per_km"])["decimal"] != "1.525000" || strings.Join(pbIDs(sg["point_ids"]), ",") != ttMap(f2["point"])["id"].(string)+","+ttMap(f3["point"])["id"].(string) {
		t.Fatalf("segment = %v", sg)
	}
	if p := fuel["pending_point_ids"].([]any); len(p) != 1 || p[0] != ttMap(f4["point"])["id"] {
		t.Fatalf("pending = %v", fuel["pending_point_ids"])
	}
	if len(fuel["fills"].([]any)) != 4 || len(fuel["monthly"].([]any)) == 0 || len(fuel["cost_per_km"].([]any)) != 1 {
		t.Fatalf("fuel page = %v", fuel)
	}
	other.Do(t, http.MethodGet, "/price-book/vehicles/"+sid+"/fuel", nil).Expect(t, http.StatusNotFound)
	if vs := c.Do(t, http.MethodGet, "/price-book/vehicles", nil).Expect(t, http.StatusOK).List(); len(vs) != 1 || ttMap(vs[0])["eligible"] != true ||
		ttMap(vs[0])["fills"] != 4.0 {
		t.Fatalf("vehicles = %v", vs)
	}

	// Each reading reached the vehicle once, and its km schedule is due (10,000 + 500).
	item := ownGet(t, c, sid)
	var fromPB int
	for _, u := range item["usage"].([]any) {
		if ttMap(u)["source"] == "price_book" {
			fromPB++
		}
	}
	if item["latest_reading"] != 10500.0 || fromPB != 4 {
		t.Fatalf("vehicle usage = %v / %v", item["latest_reading"], item["usage"])
	}
	if sch := ttMap(item["schedules"].([]any)[0]); sch["due"] != true || sch["due_by"] != "usage" {
		t.Fatalf("schedule = %v", sch)
	}
	// A replayed fill adds no second reading.
	k := key()
	body := map[string]any{"observed_on": pbDay(-1), "odometer_km": 10600, "litres": "3", "total": "300", "full_tank": true}
	c.Do(t, http.MethodPost, "/price-book/products/"+pid+"/fuel-fills", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	c.Do(t, http.MethodPost, "/price-book/products/"+pid+"/fuel-fills", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if n := ownWorkerCount(t, s, `select count(*) from owned_item_usage where item_id = $1 and source = 'price_book'`, sid); n != 5 {
		t.Fatalf("readings after replay = %d", n)
	}
	// Correcting a reading moves it on the vehicle; deleting a fill removes it.
	p4 := ttMap(f4["point"])
	c.Do(t, http.MethodPatch, "/price-book/points/"+p4["id"].(string), map[string]any{"version": p4["version"], "odometer_km": 10550}).Expect(t, http.StatusOK)
	if n := ownWorkerCount(t, s, `select count(*) from owned_item_usage where source_ref = $1 and reading = 10550`, p4["id"]); n != 1 {
		t.Fatal("corrected reading not moved")
	}
	cur := pbGet(t, c, pid)
	v := pbPoint(cur, p4["id"].(string))["version"]
	c.Do(t, http.MethodDelete, "/price-book/points/"+p4["id"].(string)+"?version="+strconv.Itoa(int(v.(float64))), nil).Expect(t, http.StatusOK)
	if n := ownWorkerCount(t, s, `select count(*) from owned_item_usage where source_ref = $1`, p4["id"]); n != 0 {
		t.Fatal("deleted fill kept its reading")
	}
	// Fuel mode stays on while there are fill-ups.
	cur = pbGet(t, c, pid)
	ttExpectCode(t, c.Do(t, http.MethodPut, "/price-book/products/"+pid, map[string]any{"name": "Petrol", "unit": "L", "default_pack_size": "1",
		"version": cur["version"]}), http.StatusUnprocessableEntity, "fuel_has_fills")
}

// Fair use on points, the data export and account deletion.
func TestPriceBookPointCapExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	owner := newPerson(t, s, "pricer", nil)
	c := owner.c
	uid := uuid.MustParse(owner.id)
	milk := pbProduct(t, c, map[string]any{"name": "Milk", "unit": "L", "default_pack_size": "1",
		"capture_rules": []any{map[string]any{"match_type": "contains", "pattern": "milk"}}})["id"].(string)
	pbPrice(t, c, milk, map[string]any{"paid": "56", "store": "Fresh Mart"})
	c.Do(t, http.MethodPut, "/price-book/settings", map[string]any{"hint_threshold_pct": 25, "hint_insights": true, "version": 0}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPut, "/price-book/inflation/benchmarks/INR", map[string]any{"rate": "5", "label": "CPI", "version": 0}).Expect(t, http.StatusOK)

	// Fair use: 20,000 points.
	s.Env.ExecWorker(t, `insert into price_book_points (product_id, user_id, kind, observed_on, currency, paid_minor, quantity, pack_size, pack_unit, source)
		select $1, $2, 'bought', date '2026-01-01', 'INR', 100, 1, 1, 'L', 'manual' from generate_series(1, 19998) g`, milk, uid)
	pbPrice(t, c, milk, map[string]any{"paid": "1"})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/products/"+milk+"/points", map[string]any{"paid": "1"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "record_limit_reached")
	// The product page carries the newest 200 points; the rest page through.
	d := pbGet(t, c, milk)
	if len(d["points"].([]any)) != 200 || d["point_count"] != 20000.0 {
		t.Fatalf("page size = %d of %v", len(d["points"].([]any)), d["point_count"])
	}
	pg := c.Do(t, http.MethodGet, "/price-book/products/"+milk+"/points?limit=150", nil).Expect(t, http.StatusOK)
	next := ttMap(pg.Body["meta"])["next_cursor"].(string)
	if len(pg.List()) != 150 || next == "" {
		t.Fatalf("first page = %d", len(pg.List()))
	}
	if l := c.Do(t, http.MethodGet, "/price-book/products/"+milk+"/points?limit=150&cursor="+next, nil).Expect(t, http.StatusOK).List(); len(l) != 150 {
		t.Fatalf("second page = %d", len(l))
	}
	s.Env.ExecWorker(t, `delete from price_book_points where user_id = $1 and observed_on = date '2026-01-01'`, uid)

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
	for name, want := range map[string]string{"price_book_products.json": "capture_rules", "price_book_points.json": "Fresh Mart",
		"price_book_settings.json": "hint_threshold_pct", "price_book_benchmarks.json": "CPI"} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.200q (want %q)", name, got, want)
		}
	}

	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"price_book_products", "price_book_capture_rules", "price_book_points", "price_book_fuel_fills", "price_book_settings",
		"price_book_benchmarks", "price_book_inflation_snapshots"} {
		if n := ownWorkerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, uid); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}

// Shrinkflation (spec §6.3 D): a smaller pack at the same store while the
// pack price stays within ±2 % is flagged with its per-unit increase; a
// smaller pack at a clearly higher price is a pack change but not
// shrinkflation; points at different stores are never compared.
func TestPriceBookShrinkflation(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	c, _ := s.Login(t, s.Register(t, "shrinker"))
	other, _ := s.Login(t, s.Register(t, "glancer"))
	p := pbProduct(t, c, map[string]any{"name": "Biscuits", "unit": "g", "default_pack_size": "500"})
	id := p["id"].(string)
	add := func(on int, store, pack, paid string) map[string]any {
		return pbPrice(t, c, id, map[string]any{"observed_on": pbDay(on), "store": store, "pack_size": pack, "paid": paid})
	}
	add(-60, "Corner Shop", "500", "50")
	shrunk := add(-30, "Corner Shop", "450", "50.90") // +1.8 %: same price
	add(-50, "Big Bazaar", "500", "50")
	pricier := add(-20, "Big Bazaar", "450", "52") // +4 %: not the same price
	add(-10, "Hilltop", "400", "40")               // one point at this store

	if pc := ttMap(shrunk["pack_change"]); pc["shrinkflation"] != true || ttMap(pc["from_pack"])["size"] != "500" ||
		ttMap(pc["to_pack"])["size"] != "450" || ttMap(pc["store"])["name"] != "Corner Shop" {
		t.Fatalf("shrunk pack change = %v", pc)
	}
	if pc := ttMap(pricier["pack_change"]); pc == nil || pc["shrinkflation"] != false {
		t.Fatalf("pricier pack change = %v", pricier["pack_change"])
	}
	d := pbGet(t, c, id)
	changes := d["pack_changes"].([]any)
	if len(changes) != 2 {
		t.Fatalf("pack changes = %v", changes)
	}
	flagged := 0
	for _, x := range changes {
		if ttMap(x)["shrinkflation"] == true {
			flagged++
			// 50.90 / 450 g vs 50 / 500 g: +13.11 % per unit, shown with the points it used.
			if ttMap(ttMap(x)["per_unit_change"])["percent"] != "13.11" || ttMap(x)["to_point_id"] != shrunk["id"] {
				t.Fatalf("shrinkflation = %v", x)
			}
		}
	}
	if flagged != 1 || strings.Join(ownStrs(d["flags"]), ",") != "shrinkflation" {
		t.Fatalf("flags %v, flagged %d", d["flags"], flagged)
	}
	for _, x := range c.Do(t, http.MethodGet, "/price-book/products", nil).Expect(t, http.StatusOK).List() {
		if ttMap(x)["id"] == id && strings.Join(ownStrs(ttMap(x)["flags"]), ",") != "shrinkflation" {
			t.Fatalf("list flags = %v", ttMap(x)["flags"])
		}
	}
	other.Do(t, http.MethodGet, "/price-book/products/"+id, nil).Expect(t, http.StatusNotFound)
}

// The cheapest store in the last 90 days (spec §6.2) compares bought points
// with a store observed after today − 90 days: a point 89 days old counts,
// one 90 or 91 days old does not, and price checks never do.
func TestPriceBookCheapestStoreNinetyDayCutoff(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	c, _ := s.Login(t, s.Register(t, "bargain"))
	p := pbProduct(t, c, map[string]any{"name": "Rice", "unit": "kg", "default_pack_size": "1"})
	id := p["id"].(string)
	pbPrice(t, c, id, map[string]any{"observed_on": pbDay(-91), "store": "Old Mart", "paid": "40"})
	pbPrice(t, c, id, map[string]any{"observed_on": pbDay(-90), "store": "Edge Mart", "paid": "45"})
	near := pbPrice(t, c, id, map[string]any{"observed_on": pbDay(-89), "store": "Near Mart", "paid": "60"})
	pbPrice(t, c, id, map[string]any{"observed_on": pbDay(-5), "store": "Cheap Seen", "paid": "10", "kind": "seen"})
	cheapest := func() map[string]any {
		ch := pbGet(t, c, id)["cheapest_90d"].([]any)
		if len(ch) != 1 {
			t.Fatalf("cheapest = %v", ch)
		}
		return ttMap(ch[0])
	}
	if ch := cheapest(); ttMap(ch["store"])["name"] != "Near Mart" || ch["point_id"] != near["id"] || ch["observed_on"] != pbDay(-89) ||
		ch["considered"] != 1.0 || ch["stores"] != 1.0 || ttMap(ttMap(ch["per_unit"])["rounded"])["amount"] != "60.00" {
		t.Fatalf("cheapest with an 89-day-old point = %v", ch)
	}
	pbPrice(t, c, id, map[string]any{"observed_on": pbDay(-1), "store": "Fresh Mart", "paid": "70"})
	if ch := cheapest(); ttMap(ch["store"])["name"] != "Near Mart" || ch["considered"] != 2.0 || ch["stores"] != 2.0 {
		t.Fatalf("cheapest with two stores = %v", ch)
	}
	// Only price checks in the window: no cheapest store.
	q := pbProduct(t, c, map[string]any{"name": "Dal", "unit": "kg", "default_pack_size": "1"})
	pbPrice(t, c, q["id"].(string), map[string]any{"observed_on": pbDay(-91), "store": "Old Mart", "paid": "90"})
	pbPrice(t, c, q["id"].(string), map[string]any{"observed_on": pbDay(-3), "store": "Seen Mart", "paid": "80", "kind": "seen"})
	if ch := pbGet(t, c, q["id"].(string))["cheapest_90d"].([]any); len(ch) != 0 {
		t.Fatalf("cheapest without bought points in 90 days = %v", ch)
	}
}

// A fuel product linked to a vehicle takes bought prices only as fill-ups
// (ADR-067): plain bought points by hand, from a transaction or from a
// receipt answer 422 fuel_fill_required, so mileage cannot silently miss
// them; price checks are fine; the transaction becomes a fill-up instead.
// Fuel without a vehicle still takes plain points.
func TestPriceBookFuelProductsTakeFillUpsOnly(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	c, _ := s.Login(t, s.Register(t, "fueler"))
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "50000"})["id"].(string)
	bike := ownCreate(t, c, map[string]any{"name": "Bike", "price": "90000", "purchased_on": "2026-01-01", "usage_method": "readings", "usage_unit": "km"})
	petrol := pbProduct(t, c, map[string]any{"name": "Petrol", "unit": "L", "default_pack_size": "1", "is_fuel": true, "vehicle_item_id": bike["id"],
		"capture_rules": []any{map[string]any{"match_type": "contains", "pattern": "petrol"}}})
	pid := petrol["id"].(string)
	points := "/price-book/products/" + pid + "/points"
	for _, body := range []map[string]any{{"paid": "500", "pack_size": "5"}, {"paid": "500", "pack_size": "5", "kind": "bought"}} {
		p := ttExpectParams(t, c.Do(t, http.MethodPost, points, body, "Idempotency-Key", key()), "fuel_fill_required")
		if p["product_id"] != pid {
			t.Fatalf("params = %v", p)
		}
	}
	seen := pbPrice(t, c, pid, map[string]any{"paid": "104", "kind": "seen", "store": "HP Pump"})
	ttExpectCode(t, c.Do(t, http.MethodPatch, "/price-book/points/"+seen["id"].(string), map[string]any{"version": seen["version"], "kind": "bought"}),
		http.StatusUnprocessableEntity, "fuel_fill_required")
	// From a transaction: refused as a plain price, recorded as a fill-up.
	exp := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "520", "local_date": pbDay(-1), "merchant_name": "HP Pump"})
	ttExpectCode(t, c.Do(t, http.MethodPost, points, map[string]any{"transaction_id": exp["id"], "pack_size": "5"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "fuel_fill_required")
	fill := c.Do(t, http.MethodPost, "/price-book/products/"+pid+"/fuel-fills", map[string]any{"transaction_id": exp["id"], "litres": "5",
		"odometer_km": 1200, "full_tank": true}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	if fp := ttMap(fill["point"]); money(fp, "paid") != "520.00" || fp["transaction_id"] != exp["id"] || ttMap(fp["fuel"])["odometer_km"] != 1200.0 {
		t.Fatalf("fill-up from the transaction = %v", fp)
	}
	d := pbGet(t, c, pid)
	if d["point_count"] != 2.0 {
		t.Fatalf("points = %v", d["point_count"])
	}
	// From a receipt: suggested but marked fill-up only, not counted, refused.
	page := uploadFile(t, c, "receipt", "pump.png", "image/png", mediaPNG(t, 30, 40))
	rc := c.Do(t, http.MethodPost, "/receipts", map[string]any{"file_ids": []string{page}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	rcID := rc["id"].(string)
	rc = c.Do(t, http.MethodGet, "/receipts/"+rcID, nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/receipts/"+rcID+"/review", map[string]any{"merchant_name": "HP Pump", "receipt_date": pbDay(-2), "currency": "INR",
		"total": "500", "version": rc["version"], "line_items": []any{map[string]any{"description": "PETROL 5L", "amount": "500"}}}).Expect(t, http.StatusOK)
	sg := c.Do(t, http.MethodGet, "/price-book/receipts/"+rcID+"/suggestions", nil).Expect(t, http.StatusOK).Data()
	line := ttMap(sg["lines"].([]any)[0])
	m := ttMap(line["matches"].([]any)[0])
	if m["product_id"] != pid || m["fill_up_required"] != true || sg["found_count"] != 0.0 || line["track"] != nil {
		t.Fatalf("fuel suggestion = %v", sg)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/price-book/receipts/"+rcID+"/points", map[string]any{"items": []any{map[string]any{
		"line_item_id": line["line_item_id"], "product_id": pid, "pack_size": "5"}}}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "fuel_fill_required")
	// Fuel without a vehicle has no mileage to miss: plain points are fine.
	can := pbProduct(t, c, map[string]any{"name": "Generator diesel", "unit": "L", "default_pack_size": "1", "is_fuel": true})
	if pt := pbPrice(t, c, can["id"].(string), map[string]any{"paid": "450", "pack_size": "5"}); pt["kind"] != "bought" {
		t.Fatalf("fuel without a vehicle = %v", pt)
	}
}

// ttExpectParams asserts a 422 DOMAIN_RULE_VIOLATION with details[0].code
// and returns its params.
func ttExpectParams(t *testing.T, r *apitest.Response, code string) map[string]any {
	t.Helper()
	ttExpectCode(t, r, http.StatusUnprocessableEntity, code)
	if r.ErrorCode() != "DOMAIN_RULE_VIOLATION" {
		t.Fatalf("error code = %s", r.Raw)
	}
	p, _ := detail(t, r)["params"].(map[string]any)
	return p
}

// The usual-price hint (spec §6.3 C) compares with the median of the last
// 5 earlier bought points only (all stores; price checks never count), and
// says which points it used.
func TestPriceBookUsualHintUsesLastFiveBoughtPoints(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	c, _ := s.Login(t, s.Register(t, "median"))
	id := pbProduct(t, c, map[string]any{"name": "Atta", "unit": "kg", "default_pack_size": "1"})["id"].(string)
	var ids []string
	for i, paid := range []string{"40", "42", "44", "46", "48", "50"} {
		store := []string{"A Mart", "B Mart"}[i%2]
		ids = append(ids, pbPrice(t, c, id, map[string]any{"paid": paid, "store": store, "observed_on": pbDay(-60 + 10*i)})["id"].(string))
	}
	// A price check between them never enters the basis.
	pbPrice(t, c, id, map[string]any{"kind": "seen", "paid": "10", "observed_on": pbDay(-5)})
	// ₹55 against the median of 42, 44, 46, 48, 50 (= 46): +19.57 %. With
	// all six points (median 45) it would be +22.22 %.
	p := pbPrice(t, c, id, map[string]any{"paid": "55", "store": "C Mart", "observed_on": pbDay(-1)})
	u := ttMap(p["usual"])
	if u == nil || u["triggered"] != true || ttMap(ttMap(u["usual"])["rounded"])["amount"] != "46.00" ||
		ttMap(u["change"])["percent"] != "19.57" || strings.Join(pbIDs(u["basis"]), ",") != strings.Join(ids[1:], ",") {
		t.Fatalf("hint = %v", u)
	}
	// Each basis point carries its date, store and per-unit price, so the median reproduces.
	var vals []*big.Rat
	for i, b := range u["basis"].([]any) {
		bm := ttMap(b)
		if bm["observed_on"] != pbDay(-50+10*i) || bm["store"] == nil {
			t.Fatalf("basis %d = %v", i, bm)
		}
		vals = append(vals, pbRat(t, ttMap(bm["per_unit"])["amount"].(string)))
	}
	if vals[2].Cmp(big.NewRat(46, 1)) != 0 {
		t.Fatalf("median of the basis = %v", vals)
	}
}

// Mileage counts a fill-up's litres as quantity × pack size, exactly as
// its per-unit price and the monthly litres do, also after a correction.
func TestPriceBookFuelMileageCountsCorrectedLitres(t *testing.T) {
	s := apitest.New(t, nil)
	pbSetClock(s)
	c, _ := s.Login(t, s.Register(t, "litres"))
	car := ownCreate(t, c, map[string]any{"name": "Car", "price": "500000", "purchased_on": "2026-01-01", "usage_method": "readings", "usage_unit": "km"})
	pid := pbProduct(t, c, map[string]any{"name": "Diesel", "unit": "L", "default_pack_size": "1", "is_fuel": true, "vehicle_item_id": car["id"]})["id"].(string)
	fill := func(on, odo int, litres, total string, full bool) map[string]any {
		return ttMap(c.Do(t, http.MethodPost, "/price-book/products/"+pid+"/fuel-fills", map[string]any{"observed_on": pbDay(on), "odometer_km": odo,
			"litres": litres, "total": total, "full_tank": full}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()["point"])
	}
	fill(-20, 1000, "10", "1000", true)
	partial := fill(-15, 1100, "5", "500", false)
	fill(-10, 1400, "10", "1000", true)
	segment := func() map[string]any {
		segs := c.Do(t, http.MethodGet, "/price-book/vehicles/"+car["id"].(string)+"/fuel", nil).Expect(t, http.StatusOK).Data()["segments"].([]any)
		if len(segs) != 1 {
			t.Fatalf("segments = %v", segs)
		}
		return ttMap(segs[0])
	}
	if sg := segment(); sg["litres"] != "15" || ttMap(sg["km_per_litre"])["value"] != "26.67" {
		t.Fatalf("segment = %v", sg)
	}
	// Two packs of 5 L: 10 L in the point, in the mileage and in the cost.
	upd := ttMap(c.Do(t, http.MethodPatch, "/price-book/points/"+partial["id"].(string), map[string]any{"version": partial["version"], "quantity": "2"}).
		Expect(t, http.StatusOK).Data()["point"])
	if upd["total_units"] != "10" {
		t.Fatalf("corrected fill = %v", upd)
	}
	if sg := segment(); sg["litres"] != "20" || ttMap(sg["km_per_litre"])["value"] != "20.00" || ttMap(ttMap(sg["cost_per_km"])["rounded"])["amount"] != "3.75" {
		t.Fatalf("segment after the correction = %v", sg)
	}
}
