package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"montra/backend/internal/testutil/apitest"
)

// Investments & Net Worth → Money Map (docs/WAVE3_FEATURES.md §9, ADR-062,
// ADR-054): active holdings are included automatically in "Investments"
// as live records with labels and figures only — the type, label,
// institution label, the latest value with its date and stale flag (or the
// net invested amount "at cost") and a deposit's maturity date — never the
// ref_last4 or any account or folio identifier. Every copy masks a label
// that looks like a number; archived and ended holdings drop out; nobody
// else's map shows them.
func TestHoldingsInMoneyMapInvestments(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "HoldMap"), lbNew(t, s, "HoldMapC")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	today := invToday(t)
	d := func(days int) string { return today.AddDate(0, 0, days).Format(day) }

	// An FD with no value entered: shown at cost, with its maturity date.
	fd := invCreate(t, owner.c, map[string]any{"holding_type": "fd", "label": "SBI FD", "institution_label": "SBI", "ref_last4": "4321",
		"currency": "INR", "started_on": d(-10), "amount": "100000", "rate_percent": "7", "tenure_months": 60, "notes": "Locker key with Ravi"})
	fdID := invID(fd)
	maturity := ttMap(fd["maturity"])["date"].(string)
	// A mutual fund with a value older than 90 days: shown with its date and stale.
	mf := invCreate(t, owner.c, map[string]any{"holding_type": "mutual_fund", "label": "Index fund", "institution_label": "Kuvera",
		"ref_last4": "7788", "currency": "INR", "started_on": d(-400), "opening_amount": "10000"})
	mfID := invID(mf)
	invValue(t, owner.c, mfID, map[string]any{"date": d(-120), "amount": "12500"})
	// One to archive and one to close.
	gold := invID(invCreate(t, owner.c, map[string]any{"holding_type": "gold", "gold_form": "physical", "label": "Gold coins", "currency": "INR", "started_on": d(-30),
		"opening_amount": "50000"}))
	stock := invID(invCreate(t, owner.c, map[string]any{"holding_type": "stock", "label": "Nifty shares", "institution_label": "Zerodha",
		"currency": "INR", "started_on": d(-30), "opening_amount": "20000"}))

	records := func(u lbUser) (map[string]map[string]any, string) {
		t.Helper()
		data := u.c.Do(t, http.MethodGet, "/money-map/sections/investments", nil).Expect(t, http.StatusOK).Data()
		raw, _ := json.Marshal(data)
		out := map[string]map[string]any{}
		for _, x := range data["automatic"].([]any) {
			if r := x.(map[string]any); r["kind"] == "holding" {
				out[r["id"].(string)] = r
			}
		}
		return out, string(raw)
	}
	recs, raw := records(owner)
	if len(recs) != 4 {
		t.Fatalf("investments automatic = %s", raw)
	}
	f := recs[fdID]
	if f["name"] != "SBI FD" || f["detail"] != "SBI" || f["holding_type"] != "fd" || f["available"] != true || f["status"] != "active" ||
		money(f, "amount") != "100000.00" || f["value_basis"] != "cost" || f["matures_on"] != maturity {
		t.Fatalf("FD record %v", f)
	}
	if _, ok := f["value_as_of"]; ok {
		t.Fatalf("an at-cost value has a date: %v", f)
	}
	m := recs[mfID]
	if m["name"] != "Index fund" || m["detail"] != "Kuvera" || m["holding_type"] != "mutual_fund" || money(m, "amount") != "12500.00" ||
		m["value_basis"] != "recorded" || m["value_as_of"] != d(-120) || m["value_stale"] != true {
		t.Fatalf("mutual fund record %v", m)
	}
	if _, ok := m["matures_on"]; ok {
		t.Fatalf("a mutual fund has a maturity: %v", m)
	}
	// No reference, note, linked account or nominee reaches Money Map.
	for _, r := range recs {
		for _, k := range []string{"last_digits", "ref_last4", "account_type", "loan_type"} {
			if _, ok := r[k]; ok {
				t.Fatalf("%s reached Money Map: %v", k, r)
			}
		}
	}
	if strings.Contains(raw, "4321") || strings.Contains(raw, "7788") || strings.Contains(raw, "Locker key") {
		t.Fatalf("Money Map shows a reference or a note: %s", raw)
	}
	// The home screen counts them as filled.
	for _, x := range mmHome(t, owner)["sections"].([]any) {
		if sec := x.(map[string]any); sec["key"] == "investments" && (sec["automatic"].(float64) != 4 || sec["filled"] != true) {
			t.Fatalf("investments summary %v", sec)
		}
	}
	// Nobody else's map shows them.
	mmStart(t, contact)
	if got, _ := records(contact); len(got) != 0 {
		t.Fatalf("another person's Money Map shows holdings: %v", got)
	}

	// The contact's preview carries them as holdings.
	cid := mmAddContact(t, owner, contact, "investments")["id"].(string)
	mmAccept(t, contact, cid)
	preview := func() (map[string]any, string) {
		doc := owner.c.Do(t, http.MethodGet, "/money-map/contacts/"+cid+"/preview", nil).Expect(t, http.StatusOK).Data()
		b, _ := json.Marshal(doc)
		return doc, string(b)
	}
	doc, praw := preview()
	found := 0
	for _, x := range doc["sections"].([]any) {
		sec := x.(map[string]any)
		for _, it := range sec["items"].([]any) {
			item := it.(map[string]any)
			if rec, _ := item["record"].(map[string]any); rec != nil && (rec["id"] == fdID || rec["id"] == mfID) && sec["key"] == "investments" &&
				item["source_type"] == "holding" {
				found++
			}
		}
	}
	if found != 2 || doc["masked"] != false || strings.Contains(praw, "4321") || strings.Contains(praw, "7788") {
		t.Fatalf("preview %s", praw)
	}

	// A label saved by another path is masked in every copy.
	const full = "30012345678901"
	if err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `update investment_holdings set label = $2 where id = $1`, fdID, "SBI FD "+full)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	doc, praw = preview()
	if strings.Contains(praw, full) || !strings.Contains(praw, "SBI FD ••••8901") || doc["masked"] != true {
		t.Fatalf("holding label not masked: %s", praw)
	}
	snap := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	got, _ := json.Marshal(contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data())
	if strings.Contains(string(got), full) || !strings.Contains(string(got), "SBI FD ••••8901") || !strings.Contains(string(got), `"source_type":"holding"`) ||
		!strings.Contains(string(got), `"value_basis":"cost"`) || !strings.Contains(string(got), `"matures_on":"`+maturity+`"`) ||
		strings.Contains(string(got), "4321") || strings.Contains(string(got), "7788") {
		t.Fatalf("snapshot %s", got)
	}
	text := pdfText(t, contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusOK).Raw)
	flat := strings.ReplaceAll(text, " ", "")
	if strings.Contains(flat, full) || strings.Contains(flat, "4321") || strings.Contains(flat, "7788") || !strings.Contains(text, "Fixed deposit") ||
		!strings.Contains(text, "at cost") || !strings.Contains(text, "Matures: "+maturity) || !strings.Contains(text, "as of "+d(-120)+" (stale)") {
		t.Fatalf("pdf %q", text)
	}

	// An archived holding and an ended (closed) one drop out of the live section.
	owner.c.Do(t, http.MethodPost, "/investments/holdings/"+gold+"/archive", map[string]any{"version": invVersion(invGet(t, owner.c, gold))}).
		Expect(t, http.StatusOK)
	owner.c.Do(t, http.MethodPost, "/investments/holdings/"+stock+"/close", map[string]any{"version": invVersion(invGet(t, owner.c, stock)),
		"date": d(0)}).Expect(t, http.StatusOK)
	recs, raw = records(owner)
	if _, ok := recs[gold]; ok {
		t.Fatalf("an archived holding is still in Money Map: %s", raw)
	}
	if _, ok := recs[stock]; ok {
		t.Fatalf("a closed holding is still in Money Map: %s", raw)
	}
	if len(recs) != 2 {
		t.Fatalf("investments automatic after archive and close = %s", raw)
	}
	// The snapshot taken before keeps its copy.
	if again, _ := json.Marshal(contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data()); !strings.Contains(string(again), "Gold coins") {
		t.Fatalf("snapshot lost its copy: %s", again)
	}
}
