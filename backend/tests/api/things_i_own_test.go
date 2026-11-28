package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ledongthuc/pdf"

	"montra/backend/internal/ownership"
	"montra/backend/internal/reports/render"
	"montra/backend/internal/testutil/apitest"
)

// Things I Own (docs/PENDING_FEATURE.md §5): a purchase becomes an item
// with a life.

func ownCreate(t *testing.T, c *apitest.Client, body map[string]any) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodPost, "/owned-items", body, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
}

func ownGet(t *testing.T, c *apitest.Client, id string) map[string]any {
	t.Helper()
	return c.Do(t, http.MethodGet, "/owned-items/"+id, nil).Expect(t, http.StatusOK).Data()
}

// ownDo posts to an item action with its current version.
func ownDo(t *testing.T, c *apitest.Client, method, id, path string, body map[string]any, headers ...string) *apitest.Response {
	t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	if _, ok := body["version"]; !ok {
		body["version"] = ownGet(t, c, id)["version"]
	}
	return c.Do(t, method, "/owned-items/"+id+path, body, headers...)
}

func ownList(t *testing.T, c *apitest.Client, q string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, x := range c.Do(t, http.MethodGet, "/owned-items?"+q, nil).Expect(t, http.StatusOK).List() {
		out = append(out, x.(map[string]any))
	}
	return out
}

func ownIDs(l []map[string]any) map[string]bool {
	out := map[string]bool{}
	for _, x := range l {
		out[x["id"].(string)] = true
	}
	return out
}

func ownSetClock(s *apitest.Server, at time.Time) {
	f := func() time.Time { return at }
	s.Svcs.Ownership.Now, s.WorkerSvcs.Ownership.Now = f, f
}

func ownResetClock(s *apitest.Server) { s.Svcs.Ownership.Now, s.WorkerSvcs.Ownership.Now = nil, nil }

func ownRemind(t *testing.T, s *apitest.Server) {
	t.Helper()
	if err := s.WorkerSvcs.Ownership.Reminders(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.RunJobs(t)
}

func ownBadges(x map[string]any) string {
	var b []string
	for _, v := range x["badges"].([]any) {
		b = append(b, v.(string))
	}
	return strings.Join(b, ",")
}

func ownStrs(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func istToday(t *testing.T) time.Time {
	n := time.Now().In(ttIST(t))
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// From a transaction, from a receipt and by hand; price shares of one
// bill; secrets refused while serial numbers are fine; idempotent creates
// and versioned edits; the prompt, list filters, search and calendar; 404
// for everyone else on every route.
func TestThingsIOwnItemsFromPurchases(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "owner"))
	other, _ := s.Login(t, s.Register(t, "snoop"))
	today := istToday(t)

	electronics := c.Do(t, http.MethodPost, "/categories", map[string]any{"name": "Electronics", "kind": "expense"}).Expect(t, http.StatusCreated).Data()["id"].(string)
	phones := c.Do(t, http.MethodPost, "/categories", map[string]any{"name": "Phones", "kind": "expense", "parent_id": electronics}).
		Expect(t, http.StatusCreated).Data()["id"].(string)
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "500000"})["id"].(string)
	bill := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "62000", "category_id": phones,
		"merchant_name": "Phone Store", "description": "Phone, case and screen guard", "local_date": today.AddDate(0, 0, -3).Format(day)})
	billID := bill["id"].(string)
	small := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "4999", "category_id": phones})["id"].(string)
	food := createTx(t, c, map[string]any{"type": "expense", "account_id": acct, "amount": "9000"})["id"].(string)

	// "Track warranty?" on large expenses in Electronics (or a subcategory), with the reason.
	prompt := func(id string) map[string]any {
		return c.Do(t, http.MethodGet, "/owned-items/track-prompt?transaction_id="+id, nil).Expect(t, http.StatusOK).Data()
	}
	if p := prompt(billID); p["show"] != true || p["reason"] != "eligible" || p["category_name"] != "Electronics" || money(p, "threshold") != "5000.00" {
		t.Fatalf("prompt = %v", p)
	}
	if p := prompt(small); p["show"] != false || p["reason"] != "below_threshold" {
		t.Fatalf("small = %v", p)
	}
	if p := prompt(food); p["show"] != false || p["reason"] != "category_not_included" {
		t.Fatalf("food = %v", p)
	}
	other.Do(t, http.MethodGet, "/owned-items/track-prompt?transaction_id="+billID, nil).Expect(t, http.StatusNotFound)
	// Dismissed for good on one transaction; the threshold is the person's.
	c.Do(t, http.MethodPost, "/owned-items/track-prompt/dismissals", map[string]any{"transaction_id": food}).Expect(t, http.StatusOK)
	if p := prompt(food); p["reason"] != "dismissed" {
		t.Fatalf("dismissed = %v", p)
	}
	st := c.Do(t, http.MethodGet, "/owned-items/settings", nil).Expect(t, http.StatusOK).Data()
	if st["prompt_enabled"] != true || st["category_rule"] != "default_names" {
		t.Fatalf("settings = %v", st)
	}
	c.Do(t, http.MethodPut, "/owned-items/settings", map[string]any{"version": st["version"], "prompt_enabled": true, "prompt_threshold": "4000",
		"category_rule": "chosen", "category_ids": []string{electronics}}).Expect(t, http.StatusOK)
	if p := prompt(small); p["show"] != true {
		t.Fatalf("lower threshold = %v", p)
	}
	if r := c.Do(t, http.MethodPut, "/owned-items/settings", map[string]any{"version": st["version"], "prompt_enabled": false, "prompt_threshold": "1",
		"category_rule": "default_names"}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale settings = %s", r.Raw)
	}

	// Prefill from the transaction: name, price, date, seller, category.
	pre := c.Do(t, http.MethodGet, "/owned-items/prefill?transaction_id="+billID, nil).Expect(t, http.StatusOK).Data()
	if pre["name"] != "Phone, case and screen guard" || money(pre, "price") != "62000.00" || pre["purchased_on"] != today.AddDate(0, 0, -3).Format(day) ||
		pre["seller_name"] != "Phone Store" || pre["category_id"] != phones {
		t.Fatalf("prefill = %v", pre)
	}
	// One bill backs three items, each with its own share; the shares cannot exceed the bill.
	body := map[string]any{"transaction_id": billID, "name": "Phone", "price": "59000", "serial_number": "356938035643809", "model": "X-200",
		"return_window_days": 7, "warranty_months": 12, "room": "Bedroom"}
	k := key()
	phone := c.Do(t, http.MethodPost, "/owned-items", body, "Idempotency-Key", k).Expect(t, http.StatusCreated).Data()
	again := c.Do(t, http.MethodPost, "/owned-items", body, "Idempotency-Key", k).Expect(t, http.StatusCreated)
	if again.Headers.Get("Idempotent-Replayed") != "true" || again.Data()["id"] != phone["id"] {
		t.Fatalf("replay = %s", again.Raw)
	}
	if r := c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "Other", "price": "1"}, "Idempotency-Key", k); r.ErrorCode() != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("reused key = %s", r.Raw)
	}
	phoneID := phone["id"].(string)
	if phone["source"] != "transaction" || money(phone, "price") != "59000.00" || phone["seller_name"] != "Phone Store" || phone["category_id"] != phones ||
		phone["serial_number"] != "356938035643809" || ownBadges(phone) != "returnable,in_warranty" || phone["status"] != "owned" || phone["version"] != 1.0 {
		t.Fatalf("phone = %v", phone)
	}
	if pre := c.Do(t, http.MethodGet, "/owned-items/prefill?transaction_id="+billID, nil).Expect(t, http.StatusOK).Data(); money(pre, "price") != "3000.00" ||
		money(pre, "shares_used") != "59000.00" || len(pre["existing_items"].([]any)) != 1 {
		t.Fatalf("remaining share = %v", pre)
	}
	ownCreate(t, c, map[string]any{"transaction_id": billID, "name": "Case", "price": "2000", "parent_item_id": phoneID})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/owned-items", map[string]any{"transaction_id": billID, "name": "Screen guard", "price": "1000.01"},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "price_share_exceeded")
	guard := ownCreate(t, c, map[string]any{"transaction_id": billID, "name": "Screen guard"}) // the rest: exactly the bill
	if money(guard, "price") != "1000.00" {
		t.Fatalf("guard share = %v", guard["price"])
	}
	ttExpectCode(t, ownDo(t, c, http.MethodPatch, phoneID, "", map[string]any{"price": "59000.01"}), http.StatusUnprocessableEntity, "price_share_exceeded")
	gfField(t, c.Do(t, http.MethodPost, "/owned-items", map[string]any{"transaction_id": billID, "name": "More", "currency": "USD"},
		"Idempotency-Key", key()), "body.currency")

	// Card, account and policy numbers are refused; serial and model numbers are fine.
	for _, bad := range []map[string]any{
		{"name": "Card 4111 1111 1111 1111", "price": "1"},
		{"name": "TV", "price": "1", "notes": "a/c no 123456789012"},
		{"name": "TV", "price": "1", "serial_number": "CVV 123"},
		{"name": "TV", "price": "1", "seller_name": "policy number 99887766554"},
	} {
		ttExpectCode(t, c.Do(t, http.MethodPost, "/owned-items", bad, "Idempotency-Key", key()), http.StatusUnprocessableEntity, "contains_secret")
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "TV", "price": "1", "coverages": []any{map[string]any{
		"kind": "insurance", "provider": "Acme", "ends_on": today.AddDate(1, 0, 0).Format(day), "policy_ref_label": "POL-12345678"}}},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "masked_only")

	// By hand, with photos refused when they carry a location.
	gps := intentFor(t, c, "owned_item_photo", "geo.jpg", gpsJPEG(t))
	r := putContent(t, c, gps, gpsJPEG(t))
	if r.Status != http.StatusUnprocessableEntity || !strings.Contains(string(r.Raw), "location_metadata") {
		t.Fatalf("location photo = %d %s", r.Status, r.Raw)
	}
	photo := uploadFile(t, c, "owned_item_photo", "fridge.png", "image/png", mediaPNG(t, 20, 10))
	fridge := ownCreate(t, c, map[string]any{"name": "Fridge", "price": "45000", "purchased_on": today.AddDate(-2, 0, 0).Format(day),
		"warranty_months": 12, "room": "Kitchen", "documents": []any{map[string]any{"file_id": photo, "kind": "photo"}}})
	fridgeID := fridge["id"].(string)
	if fridge["source"] != "manual" || ownBadges(fridge) != "out_of_warranty" || fridge["photo_file_id"] != photo {
		t.Fatalf("fridge = %v", fridge)
	}
	gfField(t, c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "Bad photo", "price": "1",
		"documents": []any{map[string]any{"file_id": uuid.NewString(), "kind": "photo"}}}, "Idempotency-Key", key()), "body.documents[0].file_id")
	gfField(t, c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "No price"}, "Idempotency-Key", key()), "body.price")
	gfField(t, c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "Future", "price": "1", "purchased_on": today.AddDate(0, 0, 2).Format(day)},
		"Idempotency-Key", key()), "body.purchased_on")

	// From a receipt: its pages become the invoice.
	page := uploadFile(t, c, "receipt", "bill.png", "image/png", mediaPNG(t, 30, 40))
	rc := c.Do(t, http.MethodPost, "/receipts", map[string]any{"file_ids": []string{page}}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	rcID := rc["id"].(string)
	rc = c.Do(t, http.MethodGet, "/receipts/"+rcID, nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPatch, "/receipts/"+rcID+"/review", map[string]any{"merchant_name": "Mixer Mart", "receipt_date": today.AddDate(0, 0, -1).Format(day),
		"total": "7500", "currency": "INR", "version": rc["version"]}).Expect(t, http.StatusOK)
	mixerPre := c.Do(t, http.MethodGet, "/owned-items/prefill?receipt_id="+rcID, nil).Expect(t, http.StatusOK).Data()
	if mixerPre["seller_name"] != "Mixer Mart" || money(mixerPre, "price") != "7500.00" || len(mixerPre["invoice_file_ids"].([]any)) != 1 {
		t.Fatalf("receipt prefill = %v", mixerPre)
	}
	mixer := ownCreate(t, c, map[string]any{"receipt_id": rcID, "name": "Mixer grinder", "warranty_months": 24, "warranty_starts": "installation",
		"installed_on": today.Format(day), "room": "kitchen"})
	docs := mixer["documents"].([]any)
	if mixer["source"] != "receipt" || len(docs) != 1 || docs[0].(map[string]any)["kind"] != "invoice" || docs[0].(map[string]any)["file_id"] != page ||
		ttMap(mixer["warranty"])["starts"] != "installation" || ttMap(mixer["warranty"])["start_on"] != today.Format(day) {
		t.Fatalf("mixer = %v", mixer)
	}
	other.Do(t, http.MethodGet, "/owned-items/prefill?receipt_id="+rcID, nil).Expect(t, http.StatusUnprocessableEntity)

	// Edits are versioned; stale edits are refused.
	edited := ownDo(t, c, http.MethodPatch, phoneID, "", map[string]any{"version": 1, "room": "Study", "model": "X-200 Pro"}).Expect(t, http.StatusOK).Data()
	if edited["room"] != "Study" || edited["model"] != "X-200 Pro" || edited["version"] != 2.0 {
		t.Fatalf("edit = %v", edited)
	}
	if r := c.Do(t, http.MethodPatch, "/owned-items/"+phoneID, map[string]any{"version": 1, "room": "Hall"}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale edit = %s", r.Raw)
	}

	// Filters, rooms, search and the calendar.
	if ids := ownIDs(ownList(t, c, "filter=returnable")); !ids[phoneID] || ids[fridgeID] {
		t.Fatalf("returnable = %v", ids)
	}
	if ids := ownIDs(ownList(t, c, "room=KITCHEN")); !ids[fridgeID] || !ids[mixer["id"].(string)] || ids[phoneID] {
		t.Fatalf("room filter = %v", ids)
	}
	if ids := ownIDs(ownList(t, c, "filter=warranty_ending")); len(ids) != 0 {
		t.Fatalf("warranty ending = %v", ids)
	}
	if ids := ownIDs(ownList(t, c, "q=356938")); !ids[phoneID] || len(ids) != 1 {
		t.Fatalf("serial search in the list = %v", ids)
	}
	rooms := c.Do(t, http.MethodGet, "/owned-items/rooms", nil).Expect(t, http.StatusOK).Body["data"].([]any)
	if len(rooms) != 2 { // Kitchen and kitchen are one room; Bedroom became Study
		t.Fatalf("rooms = %v", rooms)
	}
	for _, q := range []string{"x-200", "356938035", "fridge"} {
		hits := c.Do(t, http.MethodGet, "/search?q="+q+"&scope=owned_items&save=true", nil).Expect(t, http.StatusOK).Data()["owned_items"].([]any)
		if len(hits) != 1 {
			t.Fatalf("search %q = %v", q, hits)
		}
	}
	if h := other.Do(t, http.MethodGet, "/search?q=fridge", nil).Expect(t, http.StatusOK).Data()["owned_items"].([]any); len(h) != 0 {
		t.Fatalf("another user's search = %v", h)
	}
	from, to := today.Format(day), today.AddDate(0, 0, 60).Format(day)
	kinds := map[string]string{}
	for _, x := range c.Do(t, http.MethodGet, "/calendar?from="+from+"&to="+to, nil).Expect(t, http.StatusOK).List() {
		m := x.(map[string]any)
		if m["entity_type"] == "owned_item" {
			kinds[m["kind"].(string)+":"+m["entity_id"].(string)] = m["date"].(string)
		}
	}
	if kinds["return_window_end:"+phoneID] != today.AddDate(0, 0, 4).Format(day) {
		t.Fatalf("calendar = %v", kinds)
	}

	// Everyone else gets 404, on every route.
	for _, rq := range []struct{ m, p string }{{http.MethodGet, ""}, {http.MethodPatch, ""}, {http.MethodPost, "/repair"}, {http.MethodPost, "/back"},
		{http.MethodPost, "/end"}, {http.MethodPost, "/coverages"}, {http.MethodPost, "/documents"}, {http.MethodPost, "/schedules"},
		{http.MethodPost, "/services"}, {http.MethodPost, "/readings"}, {http.MethodPost, "/check-ins"}, {http.MethodPost, "/claims"},
		{http.MethodPost, "/claim-packs"}, {http.MethodPost, "/claim-packs/" + uuid.NewString() + "/access"},
		{http.MethodDelete, "/documents/" + photo + "?version=1"}} {
		bodies := map[string]map[string]any{"/end": {"kind": "discarded"}, "/coverages": {"kind": "insurance", "provider": "X", "ends_on": "2030-01-01"},
			"/documents": {"file_id": photo, "kind": "photo"}, "/schedules": {"label": "S", "every_months": 6}, "/services": {"kind": "repair"},
			"/readings": {"reading": 5}, "/claim-packs": {"parts": []string{"serial"}}}
		body := map[string]any{"version": 1}
		if rq.p == "/readings" || rq.p == "/check-ins" || rq.p == "/claim-packs" || strings.HasSuffix(rq.p, "/access") {
			body = map[string]any{}
		}
		for k, v := range bodies[rq.p] {
			body[k] = v
		}
		if rq.m == http.MethodGet || rq.m == http.MethodDelete {
			body = nil
		}
		r := other.Do(t, rq.m, "/owned-items/"+phoneID+rq.p, body, "Idempotency-Key", key())
		if r.Status != http.StatusNotFound {
			t.Fatalf("%s %s by another user = %d %s", rq.m, rq.p, r.Status, r.Raw)
		}
	}
	if l := ownList(t, other, "filter=all"); len(l) != 0 {
		t.Fatalf("another user's list = %v", l)
	}

	// A voided linked transaction leaves the item in place with a warning.
	c.Do(t, http.MethodDelete, "/transactions/"+billID, nil).Expect(t, http.StatusOK)
	if p := ownGet(t, c, phoneID); len(ownStrs(p["warnings"])) != 1 || ownStrs(p["warnings"])[0] != ownership.WarnTransactionVoided || p["status"] != "owned" {
		t.Fatalf("after void = %v", p["warnings"])
	}
}

// pdfText extracts the plain text of a PDF.
func pdfText(t *testing.T, data []byte) string {
	t.Helper()
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for i := 1; i <= r.NumPage(); i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		rows, err := p.GetTextByRow()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			for _, w := range row.Content {
				b.WriteString(w.S)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// download fetches a signed link (no session needed: the signature is
// the only key) and returns the bytes.
func ownDownload(t *testing.T, s *apitest.Server, url string) []byte {
	t.Helper()
	resp, err := http.Get(strings.Replace(url, s.Cfg.HTTP.PublicBaseURL, s.URL, 1))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download %d %s", resp.StatusCode, b)
	}
	return b
}

func ownWorkerCount(t *testing.T, s *apitest.Server, q string, args ...any) int {
	t.Helper()
	var n int
	ctx := context.Background()
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q, args...).Scan(&n) }); err != nil {
		t.Fatal(err)
	}
	return n
}

func ownNotes(t *testing.T, c *apitest.Client) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, n := range c.Do(t, http.MethodGet, "/notifications?limit=100", nil).Expect(t, http.StatusOK).List() {
		m := n.(map[string]any)
		ev, _ := m["event_type"].(string)
		if !strings.HasPrefix(ev, "ownership_") {
			continue
		}
		out[ev]++
		title := m["title"].(string)
		switch title {
		case ownership.TitleReturn, ownership.TitleWarrant, ownership.TitleService, ownership.TitleCover:
		default:
			t.Fatalf("unexpected reminder text %q", title)
		}
		if m["category"] != "ownership" || !strings.HasPrefix(m["deep_link"].(string), "/things-i-own/items/") || strings.Contains(title, "Laptop") {
			t.Fatalf("reminder = %v", m)
		}
	}
	return out
}

// Reminders fire exactly once per threshold (durable sent-markers), each
// in the safe §5.4 B text, and stop when the item ends its life. The
// service clock is injected; nothing sleeps.
func TestThingsIOwnRemindersFireExactlyOnce(t *testing.T) {
	s := apitest.New(t, nil)
	t.Cleanup(func() { ownResetClock(s) })
	c, _ := s.Login(t, s.Register(t, "reminded"))
	at := func(date string) time.Time {
		d, _ := time.Parse(day, date)
		return d.Add(6 * time.Hour) // 11:30 in India
	}
	ownSetClock(s, at("2027-03-01"))
	laptop := ownCreate(t, c, map[string]any{"name": "Laptop", "price": "80000", "purchased_on": "2027-03-01", "return_window_days": 7,
		"warranty_months": 12, "coverages": []any{map[string]any{"kind": "insurance", "provider": "Shield", "ends_on": "2027-12-31", "cost": "1500"}}})
	id := laptop["id"].(string)
	if ttMap(laptop["warranty"])["ends_on"] != "2028-02-29" {
		t.Fatalf("warranty = %v", laptop["warranty"])
	}
	ownDo(t, c, http.MethodPost, id, "/schedules", map[string]any{"label": "Clean-up", "every_months": 6}).Expect(t, http.StatusOK)
	// An item that ends its life before any threshold never reminds.
	sold := ownCreate(t, c, map[string]any{"name": "Old tablet", "price": "20000", "purchased_on": "2027-03-01", "return_window_days": 7,
		"warranty_months": 12})
	ownDo(t, c, http.MethodPost, sold["id"].(string), "/end", map[string]any{"kind": "sold", "sale_price": "15000"}, "Idempotency-Key", key()).
		Expect(t, http.StatusOK)

	step := func(date string, want map[string]int) {
		t.Helper()
		ownSetClock(s, at(date))
		ownRemind(t, s)
		ownRemind(t, s) // twice: still once
		if got := ownNotes(t, c); len(got) != len(want) || func() bool {
			for k, v := range want {
				if got[k] != v {
					return true
				}
			}
			return false
		}() {
			t.Fatalf("%s: reminders = %v, want %v", date, got, want)
		}
	}
	step("2027-03-05", map[string]int{})
	step("2027-03-06", map[string]int{"ownership_return_window": 1})
	step("2027-03-08", map[string]int{"ownership_return_window": 1})
	step("2027-09-01", map[string]int{"ownership_return_window": 1, "ownership_service_due": 1})
	// The service moves the schedule forward: a new cycle reminds again once.
	ownDo(t, c, http.MethodPost, id, "/services", map[string]any{"kind": "cleaning", "serviced_on": "2027-09-01",
		"schedule_id": ttMap(ownGet(t, c, id)["schedules"].([]any)[0])["id"]}, "Idempotency-Key", key()).Expect(t, http.StatusOK)
	if sc := ttMap(ownGet(t, c, id)["schedules"].([]any)[0]); sc["next_due_on"] != "2028-03-01" || sc["due"] != false {
		t.Fatalf("schedule after service = %v", sc)
	}
	step("2027-12-01", map[string]int{"ownership_return_window": 1, "ownership_service_due": 1, "ownership_cover_renewal": 1})
	step("2028-01-30", map[string]int{"ownership_return_window": 1, "ownership_service_due": 1, "ownership_cover_renewal": 1, "ownership_warranty_30": 1})
	// Check it now shows before the warranty ends, with the warranty-ending filter and the widget.
	d := ownGet(t, c, id)
	if ttMap(d["check_it_now"])["ends_on"] != "2028-02-29" || len(ttMap(d["check_it_now"])["items"].([]any)) != 3 {
		t.Fatalf("check it now = %v", d["check_it_now"])
	}
	if ids := ownIDs(ownList(t, c, "filter=warranty_ending")); !ids[id] {
		t.Fatalf("warranty ending = %v", ids)
	}
	sum := c.Do(t, http.MethodGet, "/owned-items/summary", nil).Expect(t, http.StatusOK).Data()
	if sum["active"] != 1.0 || len(sum["coverage_ending"].([]any)) != 1 || ttMap(sum["coverage_ending"].([]any)[0])["kind"] != "warranty_end" {
		t.Fatalf("summary = %v", sum)
	}
	step("2028-02-22", map[string]int{"ownership_return_window": 1, "ownership_service_due": 1, "ownership_cover_renewal": 1, "ownership_warranty_30": 1,
		"ownership_warranty_7": 1})
	step("2028-03-03", map[string]int{"ownership_return_window": 1, "ownership_service_due": 2, "ownership_cover_renewal": 1, "ownership_warranty_30": 1,
		"ownership_warranty_7": 1})
	if n := ownWorkerCount(t, s, `select count(*) from owned_item_reminders where item_id = $1`, uuid.MustParse(sold["id"].(string))); n != 0 {
		t.Fatalf("the sold item has %d reminder markers", n)
	}

	// A late item: within 7 days of the end, the 30-day warning is
	// superseded (recorded, not sent) and only the 7-day one is sent.
	late := ownCreate(t, c, map[string]any{"name": "Router", "price": "3000", "purchased_on": "2027-03-08", "warranty_months": 12})
	step("2028-03-03", map[string]int{"ownership_return_window": 1, "ownership_service_due": 2, "ownership_cover_renewal": 1, "ownership_warranty_30": 1,
		"ownership_warranty_7": 2})
	if n := ownWorkerCount(t, s, `select count(*) from owned_item_reminders where item_id = $1 and outcome = 'superseded'`,
		uuid.MustParse(late["id"].(string))); n != 1 {
		t.Fatalf("superseded markers = %d", n)
	}
	// Reminders stop when the item ends its life: the next service cycle is never announced.
	ownDo(t, c, http.MethodPost, id, "/end", map[string]any{"kind": "discarded", "notes": "Broken"}, "Idempotency-Key", key()).Expect(t, http.StatusOK)
	step("2028-09-10", map[string]int{"ownership_return_window": 1, "ownership_service_due": 2, "ownership_cover_renewal": 1, "ownership_warranty_30": 1,
		"ownership_warranty_7": 2})
	ttExpectCode(t, ownDo(t, c, http.MethodPatch, id, "", map[string]any{"room": "Hall"}), http.StatusUnprocessableEntity, "item_ended")
	if d := ownGet(t, c, id); len(ownStrs(d["badges"])) != 0 || d["status"] != "discarded" || d["check_it_now"] != nil {
		t.Fatalf("ended item = %v", d)
	}
}

// Cost of ownership equals the sum of its itemized parts per currency
// (sale net); cost per use by readings, check-ins and estimates (always
// flagged estimated); depreciation and the inventory are labelled
// estimated; service expenses and sale income are recorded.
func TestThingsIOwnCostsAndEstimates(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "costs"))
	today := istToday(t)
	acct := createAccount(t, c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "100000"})["id"].(string)
	bought := today.AddDate(0, -3, 0)
	car := ownCreate(t, c, map[string]any{"name": "Scooter", "price": "60000", "purchased_on": bought.Format(day), "usage_method": "readings",
		"usage_unit": "km", "room": "Garage", "coverages": []any{
			map[string]any{"kind": "insurance", "provider": "Road Cover", "ends_on": today.AddDate(1, 0, 0).Format(day), "cost": "1500", "policy_ref_label": "7781"},
			map[string]any{"kind": "extended_warranty", "provider": "Maker+", "ends_on": today.AddDate(3, 0, 0).Format(day), "cost": "50", "cost_currency": "USD"}}})
	id := car["id"].(string)
	ownCreate(t, c, map[string]any{"name": "Helmet", "price": "500", "parent_item_id": id, "purchased_on": bought.Format(day)})
	ownDo(t, c, http.MethodPost, id, "/services", map[string]any{"kind": "repair", "cost": "300", "provider": "Garage One", "under_warranty": false,
		"serviced_on": bought.AddDate(0, 1, 0).Format(day)}, "Idempotency-Key", key()).Expect(t, http.StatusOK)
	svc := ownDo(t, c, http.MethodPost, id, "/services", map[string]any{"kind": "scheduled_service", "cost": "200", "create_expense": map[string]any{"account_id": acct},
		"reading": 2500}, "Idempotency-Key", key()).Expect(t, http.StatusOK).Data()
	var svcTx string
	for _, x := range svc["services"].([]any) {
		if m := x.(map[string]any); m["kind"] == "scheduled_service" {
			svcTx, _ = m["transaction_id"].(string)
		}
	}
	if svcTx == "" || money(c.Do(t, http.MethodGet, "/transactions/"+svcTx, nil).Expect(t, http.StatusOK).Data(), "amount") != "200.00" {
		t.Fatalf("service expense = %v", svc["services"])
	}
	mistake := ownDo(t, c, http.MethodPost, id, "/services", map[string]any{"kind": "cleaning", "cost": "999"}, "Idempotency-Key", key()).Expect(t, http.StatusOK).Data()
	for _, x := range mistake["services"].([]any) {
		if m := x.(map[string]any); m["kind"] == "cleaning" {
			ownDo(t, c, http.MethodPost, id, "/services/"+m["id"].(string)+"/void", nil).Expect(t, http.StatusOK)
		}
	}
	c.Do(t, http.MethodPost, "/owned-items/"+id+"/readings", map[string]any{"reading": 500, "recorded_on": bought.Format(day)}, "Idempotency-Key", key()).
		Expect(t, http.StatusOK)

	checkSums := func(d map[string]any) map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, x := range d["cost_of_ownership"].([]any) {
			ct := x.(map[string]any)
			var sum int64
			for _, p := range ct["parts"].([]any) {
				m := ttMap(ttMap(p)["amount"])
				if m["currency"] != ct["currency"] {
					t.Fatalf("a %v part in the %v total", m["currency"], ct["currency"])
				}
				sum += int64(m["amount_minor"].(float64))
			}
			if int64(ttMap(ct["total"])["amount_minor"].(float64)) != sum {
				t.Fatalf("%v total is not the sum of its parts: %v", ct["currency"], ct)
			}
			out[ct["currency"].(string)] = money(ct, "total")
		}
		return out
	}
	d := ownGet(t, c, id)
	if got := checkSums(d); got["INR"] != "62500.00" || got["USD"] != "50.00" || len(got) != 2 { // 60000 + 1500 + 500 + 300 + 200
		t.Fatalf("cost of ownership = %v", got)
	}
	cpu := ttMap(d["cost_per_use"])
	if cpu["unit"] != "km" || cpu["estimated"] != false || cpu["uses"] != 2000.0 || money(cpu, "per_use") != "31.25" ||
		ownStrs(cpu["excluded_currencies"])[0] != "USD" || len(cpu["curve"].([]any)) == 0 {
		t.Fatalf("cost per km = %v", cpu)
	}
	// Sold: the cost of ownership becomes net; the income is recorded in "Sale of personal items".
	end := ownDo(t, c, http.MethodPost, id, "/end", map[string]any{"kind": "sold", "sale_price": "40000", "buyer_label": "Neighbour",
		"create_income": map[string]any{"account_id": acct}}, "Idempotency-Key", key()).Expect(t, http.StatusOK).Data()
	if got := checkSums(end); got["INR"] != "22500.00" {
		t.Fatalf("net cost = %v", got)
	}
	disp := ttMap(end["disposal"])
	income := c.Do(t, http.MethodGet, "/transactions/"+disp["income_transaction_id"].(string), nil).Expect(t, http.StatusOK).Data()
	if income["type"] != "income" || money(income, "amount") != "40000.00" || money(disp, "sale_price") != "40000.00" {
		t.Fatalf("sale income = %v / %v", income, disp)
	}
	cat := ttMap(income["category"])
	catName, _ := cat["name"].(string)
	if cat["system_key"] != ownership.SaleCategoryKey {
		t.Fatalf("sale category = %v", cat)
	}
	if catName != "Sale of personal items" {
		t.Fatalf("sale category = %q", catName)
	}

	// Estimated uses are flagged estimated; check-ins are not.
	bag := ownCreate(t, c, map[string]any{"name": "Gym bag", "price": "1400", "purchased_on": today.AddDate(0, 0, -13).Format(day),
		"usage_method": "estimated", "usage_estimate_count": 5, "usage_estimate_period": "week"})
	if b := ttMap(bag["cost_per_use"]); b["estimated"] != true || b["uses"] != 10.0 || money(b, "per_use") != "140.00" {
		t.Fatalf("estimated = %v", b)
	}
	guitar := ownCreate(t, c, map[string]any{"name": "Guitar", "price": "9000", "purchased_on": today.AddDate(0, 0, -5).Format(day), "usage_method": "check_ins"})
	gid := guitar["id"].(string)
	k := key()
	c.Do(t, http.MethodPost, "/owned-items/"+gid+"/check-ins", map[string]any{}, "Idempotency-Key", k).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/owned-items/"+gid+"/check-ins", map[string]any{}, "Idempotency-Key", k).Expect(t, http.StatusOK) // replay: one check-in
	g := c.Do(t, http.MethodPost, "/owned-items/"+gid+"/check-ins", map[string]any{}, "Idempotency-Key", key()).Expect(t, http.StatusOK).Data()
	if cp := ttMap(g["cost_per_use"]); g["check_ins"] != 2.0 || cp["estimated"] != false || money(cp, "per_use") != "4500.00" {
		t.Fatalf("check-ins = %v %v", g["check_ins"], cp)
	}
	ttExpectCode(t, c.Do(t, http.MethodPost, "/owned-items/"+gid+"/readings", map[string]any{"reading": 1}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "usage_unit_required")

	// Depreciation is estimated; a value you entered is not.
	tv := ownCreate(t, c, map[string]any{"name": "TV", "price": "120000", "purchased_on": today.AddDate(0, -6, 0).Format(day), "depreciation_years": 1, "room": "Hall"})
	if v := ttMap(tv["value"]); v["basis"] != "depreciated" || v["estimated"] != true || money(v, "amount") != "60000.00" {
		t.Fatalf("depreciated = %v", v)
	}
	sofa := ownCreate(t, c, map[string]any{"name": "Sofa", "price": "30000", "current_value": "18000", "room": "Hall"})
	if v := ttMap(sofa["value"]); v["basis"] != "current" || v["estimated"] != false {
		t.Fatalf("current value = %v", v)
	}
	inv := c.Do(t, http.MethodGet, "/owned-items/inventory?group_by=room", nil).Expect(t, http.StatusOK).Data()
	var hall map[string]any
	for _, g := range inv["groups"].([]any) {
		if m := g.(map[string]any); m["label"] == "Hall" {
			hall = m
		}
	}
	if hall == nil || hall["count"] != 2.0 || ttMap(hall["totals"].([]any)[0])["estimated"] != true || money(ttMap(hall["totals"].([]any)[0]), "value") != "78000.00" {
		t.Fatalf("inventory hall = %v", hall)
	}
	// The sold scooter is gone; its helmet, the gym bag, the guitar, the TV and the sofa remain.
	if inv["count"] != 5.0 {
		t.Fatalf("inventory count = %v", inv["count"])
	}
	exp := c.Do(t, http.MethodPost, "/owned-items/inventory/exports", map[string]any{"format": "csv"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	if _, ok := exp["url"]; ok {
		t.Fatal("an export answered a URL")
	}
	acc := c.Do(t, http.MethodPost, "/owned-items/inventory/exports/"+exp["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
	csv := string(ownDownload(t, s, acc["url"].(string)))
	if !strings.Contains(csv, "TV") || !strings.Contains(csv, "depreciated (estimated)") || !strings.Contains(csv, "Hall") {
		t.Fatalf("inventory csv = %s", csv)
	}
	pdfExp := c.Do(t, http.MethodPost, "/owned-items/inventory/exports", map[string]any{"format": "pdf"}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	acc = c.Do(t, http.MethodPost, "/owned-items/inventory/exports/"+pdfExp["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
	if txt := pdfText(t, ownDownload(t, s, acc["url"].(string))); !strings.Contains(txt, "Home inventory") || !strings.Contains(txt, "estimated") {
		t.Fatalf("inventory pdf = %s", txt)
	}
	other, _ := s.Login(t, s.Register(t, "peek"))
	other.Do(t, http.MethodPost, "/owned-items/inventory/exports/"+exp["file_id"].(string)+"/access", nil).Expect(t, http.StatusNotFound)

	// Repair and back; versions move.
	r := ownDo(t, c, http.MethodPost, gid, "/repair", nil).Expect(t, http.StatusOK).Data()
	if r["status"] != "in_repair" {
		t.Fatalf("repair = %v", r["status"])
	}
	ttExpectCode(t, ownDo(t, c, http.MethodPost, gid, "/repair", nil), http.StatusUnprocessableEntity, "invalid_status_transition")
	if r := ownDo(t, c, http.MethodPost, gid, "/back", nil).Expect(t, http.StatusOK).Data(); r["status"] != "owned" {
		t.Fatalf("back = %v", r["status"])
	}
}

// smallPDF is a valid one-page PDF (an invoice that is itself a PDF).
func smallPDF(t *testing.T, text string) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := render.PDF(&b, render.Document{Title: text}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A claim pack holds only the ticked parts (text extracted to check),
// answers no URL, and downloads through a short-lived signed link for the
// owner only. A replacement carries the warranty over.
func TestThingsIOwnClaimPackOnlyTickedParts(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "claimer"))
	other, _ := s.Login(t, s.Register(t, "outsider"))
	today := istToday(t)
	invoice := uploadFile(t, c, "owned_item_document", "invoice.pdf", "application/pdf", smallPDF(t, "INVOICE-INSIDE"))
	card := uploadFile(t, c, "owned_item_document", "card.png", "image/png", mediaPNG(t, 40, 30))
	photo := uploadFile(t, c, "owned_item_photo", "tv.png", "image/png", mediaPNG(t, 64, 48))
	tv := ownCreate(t, c, map[string]any{"name": "Television", "model": "QLED-55", "serial_number": "SN-TV-998877", "price": "45000",
		"purchased_on": today.AddDate(0, -4, 0).Format(day), "warranty_months": 24, "seller_name": "Big Store", "documents": []any{
			map[string]any{"file_id": invoice, "kind": "invoice"}, map[string]any{"file_id": card, "kind": "warranty_card"},
			map[string]any{"file_id": photo, "kind": "photo"}}})
	id := tv["id"].(string)
	ownDo(t, c, http.MethodPost, id, "/services", map[string]any{"kind": "repair", "provider": "Fixit Centre", "notes": "Panel reseated"},
		"Idempotency-Key", key()).Expect(t, http.StatusOK)
	d := ownDo(t, c, http.MethodPost, id, "/claims", map[string]any{"reference_label": "SR-4471", "issue_description": "Screen flickers at night"}).
		Expect(t, http.StatusOK).Data()
	claim := ttMap(d["claims"].([]any)[0])

	// Ticked: invoice and photos only.
	pack := c.Do(t, http.MethodPost, "/owned-items/"+id+"/claim-packs", map[string]any{"parts": []string{"photos", "invoice"}}, "Idempotency-Key", key()).
		Expect(t, http.StatusCreated)
	if strings.Contains(string(pack.Raw), "http") || strings.Contains(string(pack.Raw), `"url"`) {
		t.Fatalf("a claim pack answered a link: %s", pack.Raw)
	}
	p := pack.Data()
	if strings.Join(ownStrs(p["parts"]), ",") != "invoice,photos" {
		t.Fatalf("parts = %v", p["parts"])
	}
	accessPath := "/owned-items/" + id + "/claim-packs/" + p["id"].(string) + "/access"
	other.Do(t, http.MethodPost, accessPath, nil).Expect(t, http.StatusNotFound)
	acc := c.Do(t, http.MethodPost, accessPath, nil).Expect(t, http.StatusOK).Data()
	if acc["expires_at"] == nil || !strings.Contains(acc["url"].(string), "sig=") {
		t.Fatalf("access = %v", acc)
	}
	raw := ownDownload(t, s, acc["url"].(string))
	txt := pdfText(t, raw)
	for _, want := range []string{"Television", "QLED-55", "Big Store", "Invoice", "Photo"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("pack misses %q:\n%s", want, txt)
		}
	}
	for _, unticked := range []string{"SN-TV-998877", "Screen flickers", "Fixit Centre", "Service history", "Warranty card", "Description of the issue"} {
		if strings.Contains(txt, unticked) {
			t.Fatalf("pack includes the unticked %q:\n%s", unticked, txt)
		}
	}
	if !bytes.Contains(raw, []byte("/EmbeddedFile")) || !bytes.Contains(raw, []byte("/DCTDecode")) {
		t.Fatal("the invoice PDF is not attached or the photo is not a page")
	}

	// Ticked: serial, service history and the issue (from the claim).
	p2 := c.Do(t, http.MethodPost, "/owned-items/"+id+"/claim-packs", map[string]any{"parts": []string{"serial", "service_history", "issue_description"},
		"claim_id": claim["id"]}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	acc = c.Do(t, http.MethodPost, "/owned-items/"+id+"/claim-packs/"+p2["id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
	raw = ownDownload(t, s, acc["url"].(string))
	txt = pdfText(t, raw)
	for _, want := range []string{"SN-TV-998877", "Screen flickers", "Fixit Centre", "SR-4471"} {
		if !strings.Contains(txt, want) {
			t.Fatalf("second pack misses %q:\n%s", want, txt)
		}
	}
	if bytes.Contains(raw, []byte("/EmbeddedFile")) || bytes.Contains(raw, []byte("/DCTDecode")) || strings.Contains(txt, "Documents in this pack") {
		t.Fatal("the second pack carries documents that were not ticked")
	}
	// A ticked part with nothing in it is refused.
	bare := ownCreate(t, c, map[string]any{"name": "Kettle", "price": "900"})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/owned-items/"+bare["id"].(string)+"/claim-packs", map[string]any{"parts": []string{"photos"}},
		"Idempotency-Key", key()), http.StatusUnprocessableEntity, "claim_part_empty")
	if packs := ownGet(t, c, id)["claim_packs"].([]any); len(packs) != 2 {
		t.Fatalf("claim packs = %v", packs)
	}

	// Claim log, then a replacement that carries the warranty over.
	upd := c.Do(t, http.MethodPatch, "/owned-items/"+id+"/claims/"+claim["id"].(string), map[string]any{"version": claim["version"], "status": "approved"}).
		Expect(t, http.StatusOK).Data()
	cl := ttMap(upd["claims"].([]any)[0])
	if cl["status"] != "approved" {
		t.Fatalf("claim = %v", cl)
	}
	if r := c.Do(t, http.MethodPatch, "/owned-items/"+id+"/claims/"+claim["id"].(string), map[string]any{"version": claim["version"], "status": "open"}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale claim = %s", r.Raw)
	}
	repl := c.Do(t, http.MethodPost, "/owned-items/"+id+"/claims/"+claim["id"].(string)+"/replacement", map[string]any{"version": cl["version"],
		"serial_number": "SN-TV-NEW-1"}, "Idempotency-Key", key()).Expect(t, http.StatusOK).Data()
	w, ow := ttMap(repl["warranty"]), ttMap(tv["warranty"])
	if repl["source"] != "replacement" || repl["replaced_item_id"] != id || w["starts"] != "carried_over" || w["ends_on"] != ow["ends_on"] ||
		money(repl, "price") != "0.00" || repl["serial_number"] != "SN-TV-NEW-1" {
		t.Fatalf("replacement = %v (old warranty %v)", repl, ow)
	}
	old := ownGet(t, c, id)
	if old["status"] != "discarded" || ttMap(old["disposal"])["insurance_claim_id"] != claim["id"] || ttMap(old["replacement_item"])["id"] != repl["id"] ||
		ttMap(old["claims"].([]any)[0])["status"] != "replaced" {
		t.Fatalf("replaced item = %v", old)
	}
}

// Lend & Borrow: lending an owned item puts it in lent; returned puts it
// back; lost or damaged sets lost; given away sets given_away. Think
// Twice: "Track this item" from a bought item, and the same regret check
// on both.
func TestThingsIOwnLendBorrowAndThinkTwiceWiring(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "lender"))
	other, _ := s.Login(t, s.Register(t, "neighbour"))
	drill := ownCreate(t, c, map[string]any{"name": "Drill", "price": "4000"})
	did := drill["id"].(string)
	lend := func(owned string, dir string) *apitest.Response {
		return c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": dir, "counterpart_name": "Ravi", "item_name": "Drill",
			"condition": "good", "owned_item_id": owned}, "Idempotency-Key", key())
	}
	gfField(t, lend(did, "borrowed"), "body.owned_item_id")
	theirs := ownCreate(t, other, map[string]any{"name": "Ladder", "price": "100"})
	gfField(t, lend(theirs["id"].(string), "lent"), "body.owned_item_id")
	loan := lend(did, "lent").Expect(t, http.StatusCreated).Data()
	if loan["owned_item_id"] != did || ownGet(t, c, did)["status"] != "lent" {
		t.Fatalf("lent = %v / %v", loan, ownGet(t, c, did)["status"])
	}
	ttExpectCode(t, lend(did, "lent"), http.StatusUnprocessableEntity, "owned_item_not_available")
	ttExpectCode(t, ownDo(t, c, http.MethodPost, did, "/end", map[string]any{"kind": "sold", "sale_price": "1"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "item_on_loan")
	ttExpectCode(t, ownDo(t, c, http.MethodPost, did, "/repair", nil), http.StatusUnprocessableEntity, "item_on_loan")
	if l := ttMap(ownGet(t, c, did)["loan"]); l["item_loan_id"] != loan["id"] || l["status"] != "lent" {
		t.Fatalf("loan link = %v", l)
	}
	c.Do(t, http.MethodPost, "/lend-borrow/items/"+loan["id"].(string)+"/return", map[string]any{"version": loan["version"], "condition": "good"}).
		Expect(t, http.StatusOK)
	if st := ownGet(t, c, did)["status"]; st != "owned" {
		t.Fatalf("after return = %v", st)
	}
	loan = lend(did, "lent").Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/lend-borrow/items/"+loan["id"].(string)+"/close", map[string]any{"version": loan["version"], "outcome": "damaged",
		"note": "Motor burnt"}).Expect(t, http.StatusOK)
	d := ownGet(t, c, did)
	if d["status"] != "lost" || ttMap(d["disposal"])["item_loan_id"] != loan["id"] || d["ended_at"] == nil {
		t.Fatalf("after damaged = %v", d)
	}
	saw := ownCreate(t, c, map[string]any{"name": "Saw", "price": "800"})
	loan = c.Do(t, http.MethodPost, "/lend-borrow/items", map[string]any{"direction": "lent", "counterpart_name": "Ravi", "item_name": "Saw",
		"condition": "good", "owned_item_id": saw["id"]}, "Idempotency-Key", key()).Expect(t, http.StatusCreated).Data()
	c.Do(t, http.MethodPost, "/lend-borrow/items/"+loan["id"].(string)+"/give-away", map[string]any{"version": loan["version"]}).Expect(t, http.StatusOK)
	if st := ownGet(t, c, saw["id"].(string))["status"]; st != "given_away" {
		t.Fatalf("after give-away = %v", st)
	}

	// Think Twice: track a bought item; the regret check shows on both.
	w := ttCreate(t, c, map[string]any{"name": "Headphones", "price": "7000", "merchant_name": "Sound Shop"})
	gfField(t, c.Do(t, http.MethodPost, "/owned-items", map[string]any{"wishlist_item_id": w["id"]}, "Idempotency-Key", key()), "body.wishlist_item_id")
	ttAct(t, c, w["id"].(string), "buy", map[string]any{"confirm_impulse": true})
	tracked := ownCreate(t, c, map[string]any{"wishlist_item_id": w["id"], "warranty_months": 12})
	if tracked["source"] != "wishlist" || tracked["name"] != "Headphones" || money(tracked, "price") != "7000.00" || tracked["seller_name"] != "Sound Shop" {
		t.Fatalf("tracked = %v", tracked)
	}
	wl := ttMap(tracked["wishlist"])
	if wl["wishlist_item_id"] != w["id"] || wl["status"] != "bought" || wl["regret_due_on"] == nil {
		t.Fatalf("wishlist link = %v", wl)
	}
	if ttGet(t, c, w["id"].(string))["owned_item_id"] != tracked["id"] {
		t.Fatal("the wishlist item does not point at the owned item")
	}
	if r := c.Do(t, http.MethodPost, "/owned-items", map[string]any{"wishlist_item_id": w["id"]}, "Idempotency-Key", key()); r.Status != http.StatusConflict {
		t.Fatalf("tracked twice = %s", r.Raw)
	}
	c.Do(t, http.MethodPost, "/think-twice/items/"+w["id"].(string)+"/review", map[string]any{"version": wl["wishlist_version"], "answer": "worth_it"}).
		Expect(t, http.StatusOK)
	if wl := ttMap(ownGet(t, c, tracked["id"].(string))["wishlist"]); wl["regret_answer"] != "worth_it" || wl["status"] != "reviewed" {
		t.Fatalf("regret on the owned item = %v", wl)
	}
}

// Documents count toward the storage allowance; the fair-use cap; the
// usage-reading function for other features; the data export and
// account deletion.
func TestThingsIOwnStorageCapExportAndDeletion(t *testing.T) {
	s := apitest.New(t, map[string]string{"STORAGE_USER_QUOTA_BYTES": "6000"})
	owner := newPerson(t, s, "keeper", nil)
	c := owner.c
	uid := uuid.MustParse(owner.id)
	doc := mediaPNG(t, 30, 30)
	before := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()
	if before["max_owned_items"] != 1000.0 {
		t.Fatalf("limits = %v", before)
	}
	f := uploadFile(t, c, "owned_item_document", "card.png", "image/png", doc)
	bike := ownCreate(t, c, map[string]any{"name": "Bicycle", "price": "15000", "usage_method": "readings", "usage_unit": "km",
		"documents": []any{map[string]any{"file_id": f, "kind": "warranty_card"}}})
	after := c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()
	if after["storage_used_bytes"].(float64)-before["storage_used_bytes"].(float64) < float64(len(doc)) {
		t.Fatalf("documents do not count: %v -> %v", before["storage_used_bytes"], after["storage_used_bytes"])
	}
	big := make([]byte, 6000)
	r := c.Do(t, http.MethodPost, "/files/upload-intent", map[string]any{"purpose": "owned_item_document", "filename": "big.pdf",
		"content_type": "application/pdf", "size_bytes": len(big)})
	ttExpectCode(t, r, http.StatusUnprocessableEntity, "storage_quota_exceeded")

	// Another feature adds readings once per reference.
	ref := uuid.New()
	add := func() bool {
		var created bool
		ctx := context.Background()
		if err := s.Env.App.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
			var err error
			created, err = s.Svcs.Ownership.AddUsageReadingInTx(ctx, tx, uid, ownership.UsageReading{ItemID: uuid.MustParse(bike["id"].(string)),
				Reading: 1200, RecordedOn: time.Now(), Source: "price_book", SourceRef: ref})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return created
	}
	if !add() || add() {
		t.Fatal("a repeated reference added a second reading")
	}
	if b := ownGet(t, c, bike["id"].(string)); b["latest_reading"] != 1200.0 || ttMap(b["usage"].([]any)[0])["source"] != "price_book" {
		t.Fatalf("reading from another feature = %v", b["usage"])
	}

	// Fair use: 1,000 items.
	s.Env.ExecWorker(t, `insert into owned_items (user_id, name, currency, purchase_price_minor, purchased_on, source)
		select $1, 'Box ' || g, 'INR', 100, current_date, 'manual' from generate_series(1, 998) g`, uid)
	ownCreate(t, c, map[string]any{"name": "Last one", "price": "1"})
	ttExpectCode(t, c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "One too many", "price": "1"}, "Idempotency-Key", key()),
		http.StatusUnprocessableEntity, "record_limit_reached")

	// The export carries every Things I Own record.
	ownDo(t, c, http.MethodPost, bike["id"].(string), "/claims", map[string]any{"issue_description": "Chain slips"}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPut, "/owned-items/settings", map[string]any{"version": 1, "prompt_enabled": false, "prompt_threshold": "5000",
		"category_rule": "default_names"}).Expect(t, http.StatusOK)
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
	for name, want := range map[string]string{"owned_items.json": "Bicycle", "owned_item_documents.json": f, "owned_item_usage.json": "price_book",
		"owned_item_claims.json": "Chain slips", "ownership_settings.json": "prompt_threshold_minor", "owned_item_events.json": "created"} {
		if got, ok := files[name]; !ok || !strings.Contains(got, want) {
			t.Fatalf("export %s = %.200q (want %q)", name, got, want)
		}
	}

	// Account deletion removes every Things I Own record.
	ageReauth(s, t)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/deletion-request", map[string]any{"confirm": "DELETE"}).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `update account_deletion_requests set scheduled_for = now() - interval '1 minute' where status = 'scheduled' and user_id = $1`, uid)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'test-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	for _, tbl := range []string{"owned_items", "owned_item_events", "owned_item_coverages", "owned_item_service_schedules", "owned_item_services",
		"owned_item_usage", "owned_item_claims", "owned_item_claim_packs", "owned_item_documents", "owned_item_disposals", "owned_item_reminders",
		"ownership_settings", "owned_item_prompt_dismissals"} {
		if n := ownWorkerCount(t, s, `select count(*) from `+tbl+` where user_id = $1`, uid); n != 0 {
			t.Fatalf("%s keeps %d rows after deletion", tbl, n)
		}
	}
}

// Accessories (spec §5.4 D): PATCH links an item as an accessory of
// another of your items and clear unlinks it. One level only — the parent
// is your own item, not the item itself, not an accessory, and an item
// with accessories cannot become one — so no cycle can form. The parent's
// cost of ownership counts its accessories, itemized, per currency.
func TestThingsIOwnAccessoryLinks(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "linker"))
	other, _ := s.Login(t, s.Register(t, "foreign"))
	phone := ownCreate(t, c, map[string]any{"name": "Phone", "price": "60000", "purchased_on": "2026-01-10"})
	pcase := ownCreate(t, c, map[string]any{"name": "Case", "price": "900", "purchased_on": "2026-01-12"})
	charger := ownCreate(t, c, map[string]any{"name": "Charger", "price": "1500", "purchased_on": "2026-01-12"})
	laptop := ownCreate(t, c, map[string]any{"name": "Laptop", "price": "90000", "purchased_on": "2026-01-05"})
	theirs := ownCreate(t, other, map[string]any{"name": "Tablet", "price": "30000"})
	pid, cid, gid, lid := phone["id"].(string), pcase["id"].(string), charger["id"].(string), laptop["id"].(string)
	patch := func(id string, body map[string]any) *apitest.Response {
		body["version"] = ownGet(t, c, id)["version"]
		return c.Do(t, http.MethodPatch, "/owned-items/"+id, body)
	}
	refused := func(r *apitest.Response, code string) {
		t.Helper()
		if r.Status != http.StatusUnprocessableEntity || detail(t, r)["field"] != "body.parent_item_id" || detail(t, r)["code"] != code {
			t.Fatalf("want 422 body.parent_item_id %s, got %d %s", code, r.Status, r.Raw)
		}
	}
	// Link the case to the phone.
	linked := patch(cid, map[string]any{"parent_item_id": pid}).Expect(t, http.StatusOK).Data()
	if linked["parent_item_id"] != pid || ttMap(linked["parent"])["id"] != pid {
		t.Fatalf("linked = %v", linked)
	}
	p := ownGet(t, c, pid)
	acc := p["accessories"].([]any)
	if len(acc) != 1 || ttMap(acc[0])["id"] != cid || ttMap(acc[0])["version"] != linked["version"] {
		t.Fatalf("accessories = %v", acc)
	}
	// The cost of ownership counts it: 60,000 + 900, itemized.
	coo := ttMap(p["cost_of_ownership"].([]any)[0])
	var accParts int
	for _, x := range coo["parts"].([]any) {
		if ttMap(x)["kind"] == "accessory" && ttMap(x)["ref_id"] == cid && money(ttMap(x), "amount") == "900.00" {
			accParts++
		}
	}
	if accParts != 1 || money(coo, "total") != "60900.00" {
		t.Fatalf("cost of ownership = %v", coo)
	}
	counts := map[string]float64{}
	for _, x := range ownList(t, c, "filter=all") {
		counts[x["id"].(string)] = x["accessory_count"].(float64)
	}
	if counts[pid] != 1 || counts[cid] != 0 {
		t.Fatalf("accessory counts = %v", counts)
	}
	if n := workerCount(t, s, `select count(*) from audit_events where entity_type = 'owned_item' and entity_id = $1 and action = 'updated'
		and changes->>'parent_item_id' = $2`, uuid.MustParse(cid), pid); n != 1 {
		t.Fatalf("audit of the link = %d", n)
	}

	// One level, your own items, never itself.
	refused(patch(pid, map[string]any{"parent_item_id": lid}), ownership.CodeAccessoryHasOwnList) // the phone has accessories
	refused(patch(gid, map[string]any{"parent_item_id": cid}), ownership.CodeParentIsAccessory)   // the case is an accessory
	refused(patch(cid, map[string]any{"parent_item_id": cid}), ownership.CodeParentSelf)
	refused(patch(gid, map[string]any{"parent_item_id": theirs["id"]}), ownership.CodeParentInvalid)
	refused(patch(gid, map[string]any{"parent_item_id": uuid.NewString()}), ownership.CodeParentInvalid)
	refused(c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "Strap", "price": "100", "parent_item_id": cid}, "Idempotency-Key", key()),
		ownership.CodeParentIsAccessory)
	gfField(t, patch(gid, map[string]any{"parent_item_id": pid, "clear": []string{"parent_item_id"}}), "body.clear")
	other.Do(t, http.MethodPatch, "/owned-items/"+cid, map[string]any{"version": linked["version"], "clear": []string{"parent_item_id"}}).
		Expect(t, http.StatusNotFound)

	// Move the case to the laptop, then unlink it.
	moved := patch(cid, map[string]any{"parent_item_id": lid}).Expect(t, http.StatusOK).Data()
	if moved["parent_item_id"] != lid || len(ownGet(t, c, pid)["accessories"].([]any)) != 0 || len(ownGet(t, c, lid)["accessories"].([]any)) != 1 {
		t.Fatalf("moved = %v", moved)
	}
	stale := moved["version"]
	un := patch(cid, map[string]any{"clear": []string{"parent_item_id"}}).Expect(t, http.StatusOK).Data()
	if un["parent_item_id"] != nil || un["parent"] != nil {
		t.Fatalf("unlinked = %v", un)
	}
	if r := c.Do(t, http.MethodPatch, "/owned-items/"+cid, map[string]any{"version": stale, "parent_item_id": pid}); r.ErrorCode() != "VERSION_CONFLICT" {
		t.Fatalf("stale link = %s", r.Raw)
	}
	l := ownGet(t, c, lid)
	for _, x := range ttMap(l["cost_of_ownership"].([]any)[0])["parts"].([]any) {
		if ttMap(x)["kind"] == "accessory" {
			t.Fatalf("an unlinked accessory still costs: %v", l["cost_of_ownership"])
		}
	}
	// Once unlinked, the phone (no accessories now) can itself become one.
	patch(pid, map[string]any{"parent_item_id": lid}).Expect(t, http.StatusOK)

	// An item whose life has ended keeps its history: nothing more is
	// linked to it (by PATCH or on create), and its cost stays as it was.
	ownDo(t, c, http.MethodPost, lid, "/end", map[string]any{"kind": "discarded"}, "Idempotency-Key", key()).Expect(t, http.StatusOK)
	endedCost := ownGet(t, c, lid)["cost_of_ownership"]
	refused(patch(gid, map[string]any{"parent_item_id": lid}), ownership.CodeParentEnded)
	refused(c.Do(t, http.MethodPost, "/owned-items", map[string]any{"name": "Sleeve", "price": "700", "parent_item_id": lid}, "Idempotency-Key", key()),
		ownership.CodeParentEnded)
	if got := ownGet(t, c, lid)["cost_of_ownership"]; fmt.Sprint(got) != fmt.Sprint(endedCost) {
		t.Fatalf("an ended item's cost changed: %v -> %v", endedCost, got)
	}
}

// Accessory links of one person are serialized by a transaction-scoped
// advisory lock: two items asked at the same moment to become each other's
// accessory wait for each other, and exactly one succeeds, so no two-level
// chain (or cycle) can form. The test holds the person's lock, sees both
// requests queue on it, then lets them through.
func TestThingsIOwnAccessoryLinkRace(t *testing.T) {
	s := apitest.New(t, nil)
	p := newPerson(t, s, "racer", nil)
	c := p.c
	a := ownCreate(t, c, map[string]any{"name": "Body", "price": "1000"})
	b := ownCreate(t, c, map[string]any{"name": "Lens", "price": "500"})
	ctx := context.Background()
	conn, err := s.Env.Worker.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	const key = `hashtextextended('owned_items.parent:' || $1::text, 0)`
	if _, err := conn.Exec(ctx, `select pg_advisory_lock(`+key+`)`, p.id); err != nil {
		t.Fatal(err)
	}
	locked := true
	defer func() {
		if locked {
			_, _ = conn.Exec(ctx, `select pg_advisory_unlock(`+key+`)`, p.id)
		}
	}()
	out := make(chan *apitest.Response, 2)
	link := func(x, parent map[string]any) {
		out <- c.Do(t, http.MethodPatch, "/owned-items/"+x["id"].(string), map[string]any{"version": x["version"], "parent_item_id": parent["id"]})
	}
	go link(a, b)
	go link(b, a)
	waiting := 0
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if err := conn.QueryRow(ctx, `select count(*) from pg_locks where locktype = 'advisory' and not granted
			and ((classid::bigint << 32) | objid::bigint) = `+key, p.id).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting == 2 {
			break
		}
	}
	if _, err := conn.Exec(ctx, `select pg_advisory_unlock(`+key+`)`, p.id); err != nil {
		t.Fatal(err)
	}
	locked = false
	r1, r2 := <-out, <-out
	if waiting != 2 {
		t.Fatalf("the links did not wait for the accessory lock (%d waiting): %d %d", waiting, r1.Status, r2.Status)
	}
	ok, refused := r1, r2
	if r2.Status == http.StatusOK {
		ok, refused = r2, r1
	}
	if ok.Status != http.StatusOK || refused.Status != http.StatusUnprocessableEntity || detail(t, refused)["field"] != "body.parent_item_id" {
		t.Fatalf("concurrent links = %d %s / %d %s", r1.Status, r1.Raw, r2.Status, r2.Raw)
	}
	if n := ownWorkerCount(t, s, `select count(*) from owned_items a join owned_items p on p.id = a.parent_item_id where p.parent_item_id is not null`); n != 0 {
		t.Fatalf("%d accessories of accessories", n)
	}
}

// A service or repair carries its job card: the uploaded document is
// attached to the item as a job_card of that service.
func TestThingsIOwnServiceJobCard(t *testing.T) {
	s := apitest.New(t, nil)
	c, _ := s.Login(t, s.Register(t, "serviced"))
	other, _ := s.Login(t, s.Register(t, "notmine"))
	ac := ownCreate(t, c, map[string]any{"name": "AC", "price": "45000"})
	id := ac["id"].(string)
	card := uploadFile(t, c, "owned_item_document", "job-card.png", "image/png", mediaPNG(t, 24, 24))
	theirs := uploadFile(t, other, "owned_item_document", "theirs.png", "image/png", mediaPNG(t, 24, 24))
	// Someone else's upload is refused, nothing is logged.
	r := ownDo(t, c, http.MethodPost, id, "/services", map[string]any{"kind": "repair", "documents": []any{map[string]any{"file_id": theirs, "kind": "job_card"}}},
		"Idempotency-Key", key())
	if r.Status != http.StatusUnprocessableEntity || detail(t, r)["field"] != "body.documents[0].file_id" {
		t.Fatalf("someone else's job card = %d %s", r.Status, r.Raw)
	}
	if n := len(ownGet(t, c, id)["services"].([]any)); n != 0 {
		t.Fatalf("a refused service was logged: %d", n)
	}
	d := ownDo(t, c, http.MethodPost, id, "/services", map[string]any{"kind": "repair", "provider": "Cool Fix",
		"documents": []any{map[string]any{"file_id": card, "kind": "job_card"}}}, "Idempotency-Key", key()).Expect(t, http.StatusOK).Data()
	svc := ttMap(d["services"].([]any)[0])
	var found map[string]any
	for _, x := range d["documents"].([]any) {
		if ttMap(x)["file_id"] == card {
			found = ttMap(x)
		}
	}
	if found == nil || found["kind"] != "job_card" || found["service_id"] != svc["id"] {
		t.Fatalf("job card = %v (service %v)", d["documents"], svc["id"])
	}
}
