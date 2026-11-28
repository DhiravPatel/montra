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

// Loans & EMI Planner → Money Map (docs/WAVE3_FEATURES.md §9, ADR-059):
// open loans are included automatically in "Loans and liabilities" as live
// records with labels and figures only (never the loan reference or an
// account number); every copy masks a label that looks like a number, and
// a closed or archived loan drops out.
func TestLoanInMoneyMapLiabilities(t *testing.T) {
	s := apitest.New(t, nil)
	owner, contact := lbNew(t, s, "LoanMap"), lbNew(t, s, "LoanMapC")
	lbFriends(t, owner, contact)
	mmStart(t, owner)
	acct := createAccount(t, owner.c, map[string]any{"name": "Home loan", "account_type": "loan", "currency": "INR", "opening_balance": "-300000"})["id"].(string)
	first := loanFirstDue(t, -1) // the first EMI is next month: nothing is due yet
	loan := loanCreate(t, owner.c, loanBody(acct, first, map[string]any{"lender_label": "HDFC Home Loan", "lender_ref": "X9Q7"}))
	id := loan["id"].(string)

	record := func(u lbUser) map[string]any {
		t.Helper()
		for _, x := range u.c.Do(t, http.MethodGet, "/money-map/sections/liabilities", nil).Expect(t, http.StatusOK).Data()["automatic"].([]any) {
			if r := x.(map[string]any); r["kind"] == "loan" && r["id"] == id {
				return r
			}
		}
		return nil
	}
	r := record(owner)
	if r == nil || r["name"] != "HDFC Home Loan" || r["loan_type"] != "home" || r["available"] != true || r["status"] != "active" ||
		money(r, "amount") != "300000.00" || r["next_date"] != first.Format(day) || r["frequency"] != "monthly" {
		t.Fatalf("loan record %v", r)
	}
	if _, ok := r["last_digits"]; ok {
		t.Fatalf("the loan reference reached Money Map: %v", r)
	}
	if raw, _ := json.Marshal(r); strings.Contains(string(raw), "X9Q7") || strings.Contains(string(raw), acct) {
		t.Fatalf("Money Map shows the reference or the account: %s", raw)
	}
	// The home screen counts it as filled.
	for _, x := range mmHome(t, owner)["sections"].([]any) {
		if m := x.(map[string]any); m["key"] == "liabilities" && (m["automatic"].(float64) < 1 || m["filled"] != true) {
			t.Fatalf("liabilities summary %v", m)
		}
	}
	// Nobody else's map shows it.
	mmStart(t, contact)
	if record(contact) != nil {
		t.Fatal("another person's Money Map shows the loan")
	}

	// The contact's preview carries it as a loan.
	cid := mmAddContact(t, owner, contact, "liabilities")["id"].(string)
	mmAccept(t, contact, cid)
	preview := func() (map[string]any, string) {
		doc := owner.c.Do(t, http.MethodGet, "/money-map/contacts/"+cid+"/preview", nil).Expect(t, http.StatusOK).Data()
		raw, _ := json.Marshal(doc)
		return doc, string(raw)
	}
	doc, raw := preview()
	found := false
	for _, x := range doc["sections"].([]any) {
		sec := x.(map[string]any)
		for _, it := range sec["items"].([]any) {
			item := it.(map[string]any)
			if rec, _ := item["record"].(map[string]any); rec != nil && rec["id"] == id {
				found = sec["key"] == "liabilities" && item["source_type"] == "loan" && rec["name"] == "HDFC Home Loan"
			}
		}
	}
	if !found || doc["masked"] != false || strings.Contains(raw, "X9Q7") {
		t.Fatalf("preview %s", raw)
	}

	// A label saved before the secret check (or by another path) is masked in every copy.
	const full = "30012345678901"
	if err := s.Env.Worker.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `update loans set lender_label = $2 where id = $1`, id, "HDFC "+full)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	doc, raw = preview()
	if strings.Contains(raw, full) || !strings.Contains(raw, "HDFC ••••8901") || doc["masked"] != true {
		t.Fatalf("loan label not masked: %s", raw)
	}
	snap := owner.c.Do(t, http.MethodPost, "/money-map/contacts/"+cid+"/share", nil).Expect(t, http.StatusOK).Data()["share"].(map[string]any)["snapshot_id"].(string)
	got, _ := json.Marshal(contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap, nil).Expect(t, http.StatusOK).Data())
	if strings.Contains(string(got), full) || !strings.Contains(string(got), "HDFC ••••8901") || !strings.Contains(string(got), `"source_type":"loan"`) {
		t.Fatalf("snapshot %s", got)
	}
	text := pdfText(t, contact.c.Do(t, http.MethodGet, "/money-map/snapshots/"+snap+"/pdf", nil).Expect(t, http.StatusOK).Raw)
	if strings.Contains(strings.ReplaceAll(text, " ", ""), full) || !strings.Contains(text, "Loan type: home") {
		t.Fatalf("pdf %q", text)
	}

	// An archived loan drops out of the live section.
	owner.c.Do(t, http.MethodPost, "/loans/"+id+"/archive", map[string]any{"version": loanGet(t, owner.c, id)["version"]}).Expect(t, http.StatusOK)
	if record(owner) != nil {
		t.Fatal("an archived loan is still in Money Map")
	}
}
