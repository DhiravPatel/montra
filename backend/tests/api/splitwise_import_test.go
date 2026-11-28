package api_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// Import from Splitwise (docs/WAVE3_FEATURES.md §7, ADR-063). Every file is
// a synthetic export: made-up members (the test users' display names are
// "Test <name>") and amounts.

func swCSV(names []string, rows []string, totals string) []byte {
	var b strings.Builder
	b.WriteString("\xef\xbb\xbfDate,Description,Category,Cost,Currency," + strings.Join(names, ",") + "\r\n\r\n")
	for _, r := range rows {
		b.WriteString(r + "\r\n")
	}
	b.WriteString("\r\n" + totals + "\r\n")
	return []byte(b.String())
}

var swRows = []string{
	`2026-01-03,"Groceries, week 1",Groceries,"1,200.00",INR,800.00,-400.00,-400.00`,
	`2026-01-05,Dinner,Dining out,900.00,INR,-300.00,600.00,-300.00`,
	`2026-01-08,Shared rent,Rent,30000.00,INR,5000.00,5000.00,-10000.00`,
	`2026-01-09,Settle up,Payment,250.00,INR,250.00,-250.00,-0.00`,
	`2026-01-10,Nothing owed,General,100.00,INR,0.00,0.00,0.00`,
}

const swTotals = `2026-01-31,Total balance, , ,INR,5750.00,4950.00,-10700.00`

func swUpload(t *testing.T, u ktUser, body []byte) string {
	t.Helper()
	return uploadFile(t, u.c, "splitwise_import", "splitwise-group.csv", "text/csv", body)
}

func swStart(t *testing.T, u ktUser, gid string, body []byte, status int) *apitest.Response {
	t.Helper()
	fid := swUpload(t, u, body)
	return u.c.Do(t, http.MethodPost, "/groups/"+gid+"/splitwise-imports", map[string]any{"file_id": fid}, "Idempotency-Key", ktKey()).Expect(t, status)
}

func swAct(t *testing.T, u ktUser, gid string, b map[string]any, action string, status int) *apitest.Response {
	t.Helper()
	return u.c.Do(t, http.MethodPost, "/groups/"+gid+"/splitwise-imports/"+b["id"].(string)+"/"+action, map[string]any{"version": b["version"]}).
		Expect(t, status)
}

func swBalances(t *testing.T, u ktUser, gid string) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for _, x := range u.c.Do(t, http.MethodGet, "/groups/"+gid+"/balances", nil).Expect(t, http.StatusOK).Data()["balances"].([]any) {
		m := x.(map[string]any)
		out[m["user_id"].(string)] = ktM(m["net"])
	}
	return out
}

func swExpenses(t *testing.T, u ktUser, gid string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, x := range u.c.Do(t, http.MethodGet, "/groups/"+gid+"/expenses?limit=200", nil).Expect(t, http.StatusOK).List() {
		out = append(out, x.(map[string]any))
	}
	return out
}

func swSettlements(t *testing.T, u ktUser, gid string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, x := range u.c.Do(t, http.MethodGet, "/groups/"+gid+"/settlements", nil).Expect(t, http.StatusOK).List() {
		out = append(out, x.(map[string]any))
	}
	return out
}

func swIDs(list []map[string]any) []string {
	var ids []string
	for _, x := range list {
		ids = append(ids, x["id"].(string))
	}
	sort.Strings(ids)
	return ids
}

func swEvents(t *testing.T, u ktUser) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, x := range u.c.Do(t, http.MethodGet, "/notifications", nil).Expect(t, http.StatusOK).List() {
		out[x.(map[string]any)["event_type"].(string)]++
	}
	return out
}

func swHas(list []any, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// After import every member's group balance equals the file's Total
// balance row to the paisa; nobody is notified per row; re-uploading the
// same file imports nothing; a later export imports only its new rows.
func TestSplitwiseImportBalancesEqualTotalBalanceRow(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := ktNew(t, s, "swA"), ktNew(t, s, "swB"), ktNew(t, s, "swC")
	gid := ktGroup(t, a, b, c)
	s.RunJobs(t)
	baseline := swEvents(t, b)
	names := []string{a.name, b.name, c.name}
	file := swCSV(names, swRows, swTotals)

	d := swStart(t, a, gid, file, http.StatusCreated).Data()
	if d["status"] != "draft" || len(d["unmapped"].([]any)) != 0 || len(d["blockers"].([]any)) != 0 {
		t.Fatalf("draft: status %v unmapped %v blockers %v", d["status"], d["unmapped"], d["blockers"])
	}
	for i, x := range d["members"].([]any) {
		m := x.(map[string]any)
		if m["suggested"] != true || m["user_id"] != []string{a.id, b.id, c.id}[i] {
			t.Fatalf("exact display-name suggestion: %v", m)
		}
	}
	p := d["preview"].(map[string]any)
	if p["expenses"].(float64) != 2 || p["net_expenses"].(float64) != 1 || p["payments"].(float64) != 1 || p["balanced"] != true ||
		p["date_from"] != "2026-01-03" || p["date_to"] != "2026-01-09" || p["skipped_count"].(float64) != 1 {
		t.Fatalf("preview %v", p)
	}
	if sk := p["skipped"].([]any)[0].(map[string]any); sk["reason"] != "zero_row" || sk["description"] != "Nothing owed" {
		t.Fatalf("skipped %v", sk)
	}
	for _, x := range p["checks"].([]any)[0].(map[string]any)["members"].([]any) {
		m := x.(map[string]any)
		if m["equal"] != true || ktM(m["imported"]) != ktM(m["file_total"]) || ktM(m["difference"]) != 0 {
			t.Fatalf("check %v", m)
		}
	}

	d = swAct(t, a, gid, d, "confirm", http.StatusOK).Data()
	if d["status"] != "imported" || d["imported_count"].(float64) != 4 || d["can_undo"] != true {
		t.Fatalf("imported: %v %v %v", d["status"], d["imported_count"], d["can_undo"])
	}
	s.RunJobs(t)
	want := map[string]int64{a.id: 575000, b.id: 495000, c.id: -1070000}
	for id, v := range want {
		if got := swBalances(t, a, gid)[id]; got != v {
			t.Fatalf("balance of %s = %d, Total balance row %d", id, got, v)
		}
	}
	exps := swExpenses(t, b, gid)
	if len(exps) != 3 {
		t.Fatalf("%d expenses", len(exps))
	}
	nets := 0
	for _, e := range exps {
		imp, _ := e["import"].(map[string]any)
		if imp == nil || imp["source"] != "splitwise" || imp["batch_id"] != d["id"] {
			t.Fatalf("expense not marked imported: %v", e)
		}
		if imp["net"] == true {
			nets++
			if ktM(e["amount"]) != 1000000 || !strings.Contains(e["notes"].(string), "Full cost: 30000.00 INR") || e["category_key"] != "housing_rent" {
				t.Fatalf("net entry %v", e)
			}
		}
		if e["description"] == "Groceries, week 1" && (e["expense_date"] != "2026-01-03" || e["category_key"] != "groceries" || ktM(e["amount"]) != 120000) {
			t.Fatalf("groceries %v", e)
		}
	}
	if nets != 1 {
		t.Fatalf("%d net entries", nets)
	}
	sts := swSettlements(t, b, gid)
	if len(sts) != 1 || sts[0]["status"] != "confirmed" || sts[0]["payer_user_id"] != a.id || sts[0]["payee_user_id"] != b.id ||
		ktM(sts[0]["amount"]) != 25000 || sts[0]["import"] == nil {
		t.Fatalf("settlements %v", sts)
	}
	// One activity entry for the batch, none per row.
	kinds := map[string]int{}
	var count float64
	for _, x := range a.c.Do(t, http.MethodGet, "/groups/"+gid+"/activity", nil).Expect(t, http.StatusOK).Data()["events"].([]any) {
		ev := x.(map[string]any)
		kinds[ev["kind"].(string)]++
		if ev["kind"] == "splitwise_imported" {
			count = ev["summary"].(map[string]any)["count"].(float64)
		}
	}
	if kinds["splitwise_imported"] != 1 || count != 4 || kinds["expense_added"] != 0 || kinds["settlement_confirmed"] != 0 {
		t.Fatalf("activity %v (count %v)", kinds, count)
	}
	after := swEvents(t, b)
	for k, n := range after {
		if n != baseline[k] && k != "splitwise_imported" {
			t.Fatalf("per-row notification %s", k)
		}
	}
	if after["splitwise_imported"] != 1 {
		t.Fatalf("batch notification %v", after)
	}

	// The same file again imports nothing.
	again := swStart(t, a, gid, file, http.StatusCreated).Data()
	if again["duplicate_of"] != d["id"] || !swHas(again["blockers"].([]any), "already_imported") ||
		again["preview"].(map[string]any)["already_imported"].(float64) != 4 {
		t.Fatalf("re-upload draft %v %v", again["duplicate_of"], again["blockers"])
	}
	if r := swAct(t, a, gid, again, "confirm", http.StatusConflict); ktCode(r) != "splitwise_file_already_imported" {
		t.Fatalf("re-upload confirm %s", ktCode(r))
	}
	if len(swExpenses(t, a, gid)) != 3 || swBalances(t, a, gid)[c.id] != -1070000 {
		t.Fatal("re-upload changed the group")
	}

	// A later export of the same group: only the new row is imported.
	later := swCSV(names, append(append([]string{}, swRows...), `2026-01-15,Taxi,Taxi,300.00,INR,0.00,-150.00,150.00`),
		`2026-02-01,Total balance, , ,INR,5750.00,4800.00,-10550.00`)
	l := swStart(t, a, gid, later, http.StatusCreated).Data()
	lp := l["preview"].(map[string]any)
	if lp["already_imported"].(float64) != 4 || lp["expenses"].(float64) != 1 || lp["balanced"] != true || len(l["blockers"].([]any)) != 0 {
		t.Fatalf("later export preview %v blockers %v", lp, l["blockers"])
	}
	swAct(t, a, gid, l, "confirm", http.StatusOK)
	for id, v := range map[string]int64{a.id: 575000, b.id: 480000, c.id: -1055000} {
		if got := swBalances(t, a, gid)[id]; got != v {
			t.Fatalf("after later export %s = %d, want %d", id, got, v)
		}
	}
	hist := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/splitwise-imports", nil).Expect(t, http.StatusOK).List()
	if len(hist) != 3 {
		t.Fatalf("history %d", len(hist))
	}
}

// Undo restores the group exactly; it is refused once a member edits an
// imported record; an undone file can be imported again.
func TestSplitwiseImportUndo(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := ktNew(t, s, "swUA"), ktNew(t, s, "swUB"), ktNew(t, s, "swUC")
	gid := ktGroup(t, a, b, c)
	// A record that was there before the import.
	ktIdem(t, b, "/groups/"+gid+"/expenses", map[string]any{"description": "Before", "amount": "90", "split_method": "equal",
		"participants": []map[string]any{{"user_id": a.id}, {"user_id": b.id}, {"user_id": c.id}}}, http.StatusCreated)
	balBefore, expBefore, setBefore := swBalances(t, a, gid), swIDs(swExpenses(t, a, gid)), swIDs(swSettlements(t, a, gid))
	sugBefore := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/settlement-suggestions", nil).Expect(t, http.StatusOK).Data()["suggestions"]

	file := swCSV([]string{a.name, b.name, c.name}, swRows, swTotals)
	d := swStart(t, a, gid, file, http.StatusCreated).Data()
	d = swAct(t, a, gid, d, "confirm", http.StatusOK).Data()
	if r := swAct(t, b, gid, d, "undo", http.StatusForbidden); r == nil {
		t.Fatal("members who are not admins can't undo")
	}
	u := swAct(t, a, gid, d, "undo", http.StatusOK).Data()
	if u["status"] != "undone" || u["undone_by"] != a.id || u["can_undo"] != false {
		t.Fatalf("undone %v", u)
	}
	if got := swBalances(t, a, gid); fmt.Sprint(got) != fmt.Sprint(balBefore) {
		t.Fatalf("balances after undo %v, before %v", got, balBefore)
	}
	if got := swIDs(swExpenses(t, a, gid)); fmt.Sprint(got) != fmt.Sprint(expBefore) {
		t.Fatalf("expenses after undo %v, before %v", got, expBefore)
	}
	if got := swIDs(swSettlements(t, a, gid)); fmt.Sprint(got) != fmt.Sprint(setBefore) {
		t.Fatalf("settlements after undo %v", got)
	}
	if got := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/settlement-suggestions", nil).Expect(t, http.StatusOK).Data()["suggestions"]; fmt.Sprint(got) != fmt.Sprint(sugBefore) {
		t.Fatalf("simplified debts after undo %v, before %v", got, sugBefore)
	}
	if r := swAct(t, a, gid, u, "undo", http.StatusConflict); ktCode(r) != "splitwise_import_not_imported" {
		t.Fatalf("second undo %s", ktCode(r))
	}

	// The undone file can be imported again; then a member edits a record.
	d = swStart(t, a, gid, file, http.StatusCreated).Data()
	if d["duplicate_of"] != nil {
		t.Fatalf("undone batch still blocks the file: %v", d["duplicate_of"])
	}
	d = swAct(t, a, gid, d, "confirm", http.StatusOK).Data()
	var dinner map[string]any
	for _, e := range swExpenses(t, b, gid) {
		if e["description"] == "Dinner" {
			dinner = e
		}
	}
	parts, payers := []map[string]any{}, []map[string]any{}
	for _, x := range dinner["shares"].([]any) {
		sh := x.(map[string]any)
		parts = append(parts, map[string]any{"user_id": sh["user_id"], "value": sh["share"].(map[string]any)["amount"]})
	}
	for _, x := range dinner["payers"].([]any) {
		p := x.(map[string]any)
		payers = append(payers, map[string]any{"user_id": p["user_id"], "amount": p["paid"].(map[string]any)["amount"]})
	}
	b.c.Do(t, http.MethodPatch, "/groups/"+gid+"/expenses/"+dinner["id"].(string), map[string]any{"description": "Dinner (edited)",
		"amount": dinner["amount"].(map[string]any)["amount"], "split_method": "exact", "participants": parts, "payers": payers,
		"expense_date": dinner["expense_date"], "version": dinner["version"]}).Expect(t, http.StatusOK)
	cur := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/splitwise-imports/"+d["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if cur["can_undo"] != false || cur["undo_blocked"] != "expense_changed" {
		t.Fatalf("after edit: can_undo %v blocked %v", cur["can_undo"], cur["undo_blocked"])
	}
	r := swAct(t, a, gid, cur, "undo", http.StatusConflict)
	if ktCode(r) != "splitwise_import_changed" || ktParam(r, "reason") != "expense_changed" {
		t.Fatalf("undo after edit: %s %s", ktCode(r), ktParam(r, "reason"))
	}
	hist := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/splitwise-imports", nil).Expect(t, http.StatusOK).List()
	if h := hist[0].(map[string]any); h["can_undo"] != false || h["undo_blocked"] != "expense_changed" {
		t.Fatalf("history %v", h)
	}
}

// A comment counts as a change too, and settlements are checked as well.
func TestSplitwiseImportUndoRefusedAfterComment(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := ktNew(t, s, "swCA"), ktNew(t, s, "swCB"), ktNew(t, s, "swCC")
	gid := ktGroup(t, a, b, c)
	d := swStart(t, a, gid, swCSV([]string{a.name, b.name, c.name}, swRows, swTotals), http.StatusCreated).Data()
	d = swAct(t, a, gid, d, "confirm", http.StatusOK).Data()
	e := swExpenses(t, c, gid)[0]
	c.c.Do(t, http.MethodPost, "/groups/"+gid+"/expenses/"+e["id"].(string)+"/comments", map[string]any{"body": "Looks right"}).Expect(t, http.StatusCreated)
	if r := swAct(t, a, gid, d, "undo", http.StatusConflict); ktParam(r, "reason") != "commented" {
		t.Fatalf("undo after comment: %s %s", ktCode(r), ktParam(r, "reason"))
	}
}

// Unmapped names block the import with who to invite; mapping rules;
// non-members get 404 and non-admins 403; bad files and mismatched totals.
func TestSplitwiseImportMappingPermissionsAndChecks(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, out := ktNew(t, s, "swMA"), ktNew(t, s, "swMB"), ktNew(t, s, "swMOut")
	gid := ktGroup(t, a, b)
	file := swCSV([]string{a.name, b.name, "Zoya Not Here"}, swRows, swTotals)
	d := swStart(t, a, gid, file, http.StatusCreated).Data()
	if fmt.Sprint(d["unmapped"]) != "[Zoya Not Here]" || !swHas(d["blockers"].([]any), "members_unmapped") {
		t.Fatalf("unmapped %v blockers %v", d["unmapped"], d["blockers"])
	}
	r := swAct(t, a, gid, d, "confirm", http.StatusUnprocessableEntity)
	if ktCode(r) != "splitwise_members_unmapped" || ktParam(r, "names") != "Zoya Not Here" {
		t.Fatalf("confirm with unmapped: %s %s", ktCode(r), ktParam(r, "names"))
	}
	path := "/groups/" + gid + "/splitwise-imports/" + d["id"].(string)
	if r := a.c.Do(t, http.MethodPatch, path, map[string]any{"members": map[string]any{"Zoya Not Here": a.id}, "version": d["version"]}).
		Expect(t, http.StatusUnprocessableEntity); ktCode(r) != "splitwise_member_twice" {
		t.Fatalf("two names to one member: %s", ktCode(r))
	}
	if r := a.c.Do(t, http.MethodPatch, path, map[string]any{"members": map[string]any{"Zoya Not Here": out.id}, "version": d["version"]}).
		Expect(t, http.StatusUnprocessableEntity); ktCode(r) != "splitwise_member_not_active" {
		t.Fatalf("outsider mapped: %s", ktCode(r))
	}
	if r := a.c.Do(t, http.MethodPatch, path, map[string]any{"members": map[string]any{"Nobody": a.id}, "version": d["version"]}).
		Expect(t, http.StatusUnprocessableEntity); ktCode(r) != "splitwise_name_unknown" {
		t.Fatalf("unknown name: %s", ktCode(r))
	}
	a.c.Do(t, http.MethodPatch, path, map[string]any{"members": map[string]any{a.name: ""}, "version": 99}).Expect(t, http.StatusConflict)

	// Members read; only admins change; outsiders see nothing.
	b.c.Do(t, http.MethodGet, path, nil).Expect(t, http.StatusOK)
	b.c.Do(t, http.MethodGet, "/groups/"+gid+"/splitwise-imports", nil).Expect(t, http.StatusOK)
	b.c.Do(t, http.MethodPatch, path, map[string]any{"members": map[string]any{}, "version": d["version"]}).Expect(t, http.StatusForbidden)
	swAct(t, b, gid, d, "confirm", http.StatusForbidden)
	swStart(t, b, gid, file, http.StatusForbidden)
	out.c.Do(t, http.MethodGet, path, nil).Expect(t, http.StatusNotFound)
	out.c.Do(t, http.MethodGet, "/groups/"+gid+"/splitwise-imports", nil).Expect(t, http.StatusNotFound)
	out.c.Do(t, http.MethodPatch, path, map[string]any{"members": map[string]any{}, "version": d["version"]}).Expect(t, http.StatusNotFound)
	for _, act := range []string{"confirm", "undo", "discard"} {
		swAct(t, out, gid, d, act, http.StatusNotFound)
	}
	swStart(t, out, gid, file, http.StatusNotFound)
	a.c.Do(t, http.MethodGet, "/groups/"+gid+"/splitwise-imports/"+uuid.NewString(), nil).Expect(t, http.StatusNotFound)

	// Discard the draft; nothing was imported.
	x := swAct(t, a, gid, d, "discard", http.StatusOK).Data()
	if x["status"] != "discarded" || len(swExpenses(t, a, gid)) != 0 {
		t.Fatalf("discard %v", x["status"])
	}
	swAct(t, a, gid, x, "confirm", http.StatusConflict)

	// Not a Splitwise export; totals that don't match.
	r = swStart(t, a, gid, []byte("Date,Amount,Note\n2026-01-01,5,x\n"), http.StatusUnprocessableEntity)
	if ktCode(r) != "splitwise_file_invalid" || ktParam(r, "reason") != "not_splitwise" {
		t.Fatalf("bad file %s %s", ktCode(r), ktParam(r, "reason"))
	}
	bad := swCSV([]string{a.name, b.name, "Third"}, swRows, `2026-01-31,Total balance, , ,INR,5750.01,4950.00,-10700.01`)
	m := swStart(t, a, gid, bad, http.StatusCreated).Data()
	if !swHas(m["blockers"].([]any), "totals_mismatch") || m["preview"].(map[string]any)["balanced"] != false {
		t.Fatalf("mismatch blockers %v", m["blockers"])
	}
	// A two-person group can't take a three-person file until the third
	// person is invited, so check the mismatch message through a mapped file.
	two := swCSV([]string{a.name, b.name}, []string{`2026-01-03,Lunch,Dining out,200.00,INR,100.00,-100.00`},
		`2026-01-31,Total balance, , ,INR,100.01,-100.01`)
	m2 := swStart(t, a, gid, two, http.StatusCreated).Data()
	if r := swAct(t, a, gid, m2, "confirm", http.StatusUnprocessableEntity); ktCode(r) != "splitwise_totals_mismatch" {
		t.Fatalf("mismatch confirm %s", ktCode(r))
	}
	lim := a.c.Do(t, http.MethodGet, "/limits", nil).Expect(t, http.StatusOK).Data()
	if lim["splitwise_import_max_rows"].(float64) != 5000 || lim["splitwise_uploads_per_day"].(float64) != 30 {
		t.Fatalf("limits %v %v", lim["splitwise_import_max_rows"], lim["splitwise_uploads_per_day"])
	}
}

// Rows in another currency keep the original amount with the one rate the
// admin entered (disclosed on the record).
func TestSplitwiseImportOtherCurrency(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := ktNew(t, s, "swFA"), ktNew(t, s, "swFB")
	gid := ktGroup(t, a, b)
	file := swCSV([]string{a.name, b.name}, []string{
		`2026-03-01,Lunch,Dining out,200.00,INR,100.00,-100.00`,
		`2026-03-02,Museum,Entertainment,30.00,USD,-15.00,15.00`,
	}, "2026-03-31,Total balance, , ,INR,100.00,-100.00\r\n2026-03-31,Total balance, , ,USD,-15.00,15.00")
	d := swStart(t, a, gid, file, http.StatusCreated).Data()
	if !swHas(d["blockers"].([]any), "rate_required") || len(d["rates"].([]any)) != 1 {
		t.Fatalf("rates %v blockers %v", d["rates"], d["blockers"])
	}
	if r := swAct(t, a, gid, d, "confirm", http.StatusUnprocessableEntity); ktCode(r) != "splitwise_rate_required" || ktParam(r, "currencies") != "USD" {
		t.Fatalf("missing rate %s", ktCode(r))
	}
	path := "/groups/" + gid + "/splitwise-imports/" + d["id"].(string)
	if r := a.c.Do(t, http.MethodPatch, path, map[string]any{"rates": map[string]any{"EUR": "90"}, "version": d["version"]}).
		Expect(t, http.StatusUnprocessableEntity); ktCode(r) != "splitwise_rate_currency" {
		t.Fatalf("rate for a currency not in the file: %s", ktCode(r))
	}
	if r := a.c.Do(t, http.MethodPatch, path, map[string]any{"rates": map[string]any{"USD": "-2"}, "version": d["version"]}).
		Expect(t, http.StatusUnprocessableEntity); ktCode(r) != "splitwise_rate_invalid" {
		t.Fatalf("negative rate: %s", ktCode(r))
	}
	d = a.c.Do(t, http.MethodPatch, path, map[string]any{"rates": map[string]any{"USD": "83.50"}, "version": d["version"]}).Expect(t, http.StatusOK).Data()
	if len(d["blockers"].([]any)) != 0 {
		t.Fatalf("blockers with a rate: %v", d["blockers"])
	}
	if r := d["rates"].([]any)[0].(map[string]any)["rate"]; r != "83.5" {
		t.Fatalf("rate %v", r)
	}
	swAct(t, a, gid, d, "confirm", http.StatusOK)
	var museum map[string]any
	for _, e := range swExpenses(t, a, gid) {
		if e["description"] == "Museum" {
			museum = e
		}
	}
	if ktM(museum["amount"]) != 250500 || museum["fx_rate"] != "83.5" || museum["fx_rate_source"] != "manual" ||
		ktM(museum["original_amount"]) != 3000 || museum["original_amount"].(map[string]any)["currency"] != "USD" {
		t.Fatalf("museum %v", museum)
	}
	if got := swBalances(t, a, gid); got[a.id] != 10000-125250 || got[b.id] != -10000+125250 {
		t.Fatalf("balances %v", got)
	}
}

// The importer's export carries their imports; deleting their account
// keeps the group records (group rules) and drops their drafts.
func TestSplitwiseImportExportAndDeletion(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := ktNew(t, s, "swEA"), ktNew(t, s, "swEB")
	gid := ktGroup(t, a, b)
	a.c.Do(t, http.MethodPatch, "/groups/"+gid+"/members/"+b.id, map[string]any{"role": "admin"}).Expect(t, http.StatusOK)
	file := swCSV([]string{a.name, b.name}, []string{`2026-03-01,Lunch,Dining out,200.00,INR,-100.00,100.00`},
		`2026-03-31,Total balance, , ,INR,-100.00,100.00`)
	d := swStart(t, b, gid, file, http.StatusCreated).Data()
	swAct(t, b, gid, d, "confirm", http.StatusOK)
	draft := swStart(t, b, gid, swCSV([]string{a.name, b.name}, []string{`2026-04-01,Tea,Dining out,20.00,INR,-10.00,10.00`},
		`2026-04-30,Total balance, , ,INR,-10.00,10.00`), http.StatusCreated).Data()

	ageReauth(s, t)
	b.c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	e := b.c.Do(t, http.MethodPost, "/me/export", nil).Expect(t, http.StatusAccepted).Data()
	s.RunJobs(t)
	done := b.c.Do(t, http.MethodGet, "/me/export/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	acc := b.c.Do(t, http.MethodGet, "/files/"+done["file_id"].(string)+"/access", nil).Expect(t, http.StatusOK).Data()
	resp, err := http.Get(strings.Replace(acc["url"].(string), s.Cfg.HTTP.PublicBaseURL, s.URL, 1))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var batches []map[string]any
	for _, f := range zr.File {
		if f.Name == "splitwise_imports.json" {
			rc, _ := f.Open()
			bb, _ := io.ReadAll(rc)
			_ = rc.Close()
			_ = json.Unmarshal(bb, &batches)
		}
	}
	if len(batches) != 2 {
		t.Fatalf("export has %d splitwise imports", len(batches))
	}

	bID := uuid.MustParse(b.id)
	s.Env.ExecWorker(t, `insert into account_deletion_requests (user_id, status, scheduled_for) values ($1, 'scheduled', now() - interval '1 minute')`, bID)
	s.Env.ExecWorker(t, `insert into jobs (type, dedupe_key) values ('privacy.deletion_due', 'sw-due-' || gen_random_uuid())`)
	s.RunJobs(t)
	s.RunJobs(t)
	hist := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/splitwise-imports", nil).Expect(t, http.StatusOK).List()
	if len(hist) != 1 {
		t.Fatalf("history after deletion: %d batches (the draft must go)", len(hist))
	}
	h := hist[0].(map[string]any)
	if h["status"] != "imported" || h["created_by"] != nil || h["file_name"] != nil {
		t.Fatalf("imported batch after deletion %v", h)
	}
	a.c.Do(t, http.MethodGet, "/groups/"+gid+"/splitwise-imports/"+draft["id"].(string), nil).Expect(t, http.StatusNotFound)
	if got := swBalances(t, a, gid)[a.id]; got != -10000 {
		t.Fatalf("group records changed by deletion: %d", got)
	}
}
