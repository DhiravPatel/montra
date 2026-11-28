package api_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/testutil/apitest"
)

// Import from Splitwise, review coverage (docs/WAVE3_FEATURES.md §7,
// ADR-063): the synthetic fixtures end to end, every way a member can
// change an imported record, the comment/undo race, personal state after
// undo, overlapping exports and the limits. All files are synthetic.

// swMap maps the draft's Splitwise names, in header order, to users.
func swMap(t *testing.T, u ktUser, gid string, d map[string]any, users []ktUser) map[string]any {
	t.Helper()
	m := map[string]any{}
	for i, x := range d["members"].([]any) {
		m[x.(map[string]any)["name"].(string)] = users[i].id
	}
	return u.c.Do(t, http.MethodPatch, "/groups/"+gid+"/splitwise-imports/"+d["id"].(string), map[string]any{"members": m, "version": d["version"]}).
		Expect(t, http.StatusOK).Data()
}

// swFileTotals reads the group-currency Total balance row of a preview.
func swFileTotals(d map[string]any, cur string) []int64 {
	for _, x := range d["preview"].(map[string]any)["checks"].([]any) {
		c := x.(map[string]any)
		if c["currency"] != cur {
			continue
		}
		var out []int64
		for _, m := range c["members"].([]any) {
			out = append(out, ktM(m.(map[string]any)["file_total"]))
		}
		return out
	}
	return nil
}

// Every synthetic export in internal/domain/splitwise/testdata, imported
// into its own group: each member's group balance equals the file's Total
// balance row to the paisa (for the file in other currencies: the INR
// Total plus the converted rows, as the preview said).
func TestSplitwiseImportFixturesEndToEnd(t *testing.T) {
	s := apitest.New(t, nil)
	for i, fx := range []struct {
		file    string
		rates   map[string]any
		records int
	}{
		{"payer_only.csv", nil, 5}, {"unequal.csv", nil, 4}, {"multi_payer.csv", nil, 3}, {"payments.csv", nil, 5},
		{"refunds.csv", nil, 5}, {"zero_rows.csv", nil, 1}, {"member_left.csv", nil, 3}, {"quoted_names.csv", nil, 3},
		{"net_exceeds_cost.csv", nil, 3}, {"other_currency.csv", map[string]any{"USD": "83.4567", "JPY": "0.5612"}, 5},
	} {
		t.Run(fx.file, func(t *testing.T) {
			raw, err := os.ReadFile("../../internal/domain/splitwise/testdata/" + fx.file)
			if err != nil {
				t.Fatal(err)
			}
			// Fresh people per file: the write rate limit is per person.
			users := []ktUser{ktNew(t, s, fmt.Sprintf("swX%dA", i)), ktNew(t, s, fmt.Sprintf("swX%dB", i)), ktNew(t, s, fmt.Sprintf("swX%dC", i)),
				ktNew(t, s, fmt.Sprintf("swX%dD", i))}
			a := users[0]
			gid := ktGroup(t, a, users[1:]...)
			d := swStart(t, a, gid, raw, http.StatusCreated).Data()
			d = swMap(t, a, gid, d, users)
			if fx.rates != nil {
				d = a.c.Do(t, http.MethodPatch, "/groups/"+gid+"/splitwise-imports/"+d["id"].(string), map[string]any{"rates": fx.rates,
					"version": d["version"]}).Expect(t, http.StatusOK).Data()
			}
			if len(d["blockers"].([]any)) != 0 || d["preview"].(map[string]any)["balanced"] != true {
				t.Fatalf("blockers %v preview %v", d["blockers"], d["preview"])
			}
			change := map[string]int64{}
			for _, x := range d["preview"].(map[string]any)["group_change"].([]any) {
				m := x.(map[string]any)
				change[m["user_id"].(string)] = ktM(m["change"])
			}
			d = swAct(t, a, gid, d, "confirm", http.StatusOK).Data()
			if int(d["imported_count"].(float64)) != fx.records {
				t.Fatalf("imported %v records, want %d", d["imported_count"], fx.records)
			}
			bal := swBalances(t, a, gid)
			for i, want := range swFileTotals(d, "INR") {
				id := users[i].id
				if fx.rates == nil && bal[id] != want {
					t.Fatalf("%s: balance %d, Total balance row %d", d["members"].([]any)[i].(map[string]any)["name"], bal[id], want)
				}
				if bal[id] != change[id] {
					t.Fatalf("%s: balance %d, preview change %d", id, bal[id], change[id])
				}
			}
			if len(swFileTotals(d, "INR")) < 4 && bal[users[3].id] != 0 {
				t.Fatalf("a member not in the file moved: %d", bal[users[3].id])
			}
		})
	}
}

// Every way a member can change an imported record blocks undo, with its
// reason; an edit that is refused (who paid can't become a kitty) does not.
func TestSplitwiseImportUndoBlockedByEveryChange(t *testing.T) {
	s := apitest.New(t, nil)
	n := 0
	// Each scenario has its own group (the write rate limit is per person)
	// and imports a two-row file: Bilal paid a dinner, Chen paid Asha back.
	type scenario struct {
		a, b, c       ktUser
		gid           string
		d, e, x       map[string]any
		exp, st, path string
	}
	setup := func(tag string) *scenario {
		n++
		sc := &scenario{a: ktNew(t, s, fmt.Sprintf("swV%dA", n)), b: ktNew(t, s, fmt.Sprintf("swV%dB", n)), c: ktNew(t, s, fmt.Sprintf("swV%dC", n))}
		sc.gid = ktGroup(t, sc.a, sc.b, sc.c)
		file := swCSV([]string{sc.a.name, sc.b.name, sc.c.name}, []string{
			fmt.Sprintf(`2026-10-%02d,%s dinner,Dining out,300.00,INR,-100.00,200.00,-100.00`, n, tag),
			fmt.Sprintf(`2026-10-%02d,%s settle,Payment,50.00,INR,-50.00,0.00,50.00`, n, tag),
		}, `2026-10-31,Total balance, , ,INR,-150.00,200.00,-50.00`)
		d := swStart(t, sc.a, sc.gid, file, http.StatusCreated).Data()
		sc.d = swAct(t, sc.a, sc.gid, d, "confirm", http.StatusOK).Data()
		sc.e, sc.x = swExpenses(t, sc.a, sc.gid)[0], swSettlements(t, sc.a, sc.gid)[0]
		if sc.e["import"] == nil || sc.x["import"] == nil {
			t.Fatalf("%s: imported records not marked", tag)
		}
		sc.exp = "/groups/" + sc.gid + "/expenses/" + sc.e["id"].(string)
		sc.st = "/groups/" + sc.gid + "/settlements/" + sc.x["id"].(string)
		sc.path = "/groups/" + sc.gid + "/splitwise-imports/" + sc.d["id"].(string)
		return sc
	}
	blocked := func(tag string, sc *scenario, want string) {
		t.Helper()
		cur := sc.a.c.Do(t, http.MethodGet, sc.path, nil).Expect(t, http.StatusOK).Data()
		got, _ := cur["undo_blocked"].(string)
		if got != want || cur["can_undo"] != (want == "") {
			t.Fatalf("%s: undo_blocked %q can_undo %v, want %q", tag, got, cur["can_undo"], want)
		}
		if want == "" {
			return
		}
		if r := swAct(t, sc.a, sc.gid, cur, "undo", http.StatusConflict); ktCode(r) != "splitwise_import_changed" || ktParam(r, "reason") != want {
			t.Fatalf("%s: undo %s %s", tag, ktCode(r), ktParam(r, "reason"))
		}
	}
	account := func(u ktUser) string {
		return createAccount(t, u.c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "5000"})["id"].(string)
	}

	// An admin deletes an imported expense.
	sc := setup("Delete")
	sc.a.c.Do(t, http.MethodDelete, sc.exp, nil).Expect(t, http.StatusOK)
	blocked("delete", sc, "expense_changed")

	// A dispute on an expense; still blocked once withdrawn.
	sc = setup("Dispute")
	dsp := sc.c.c.Do(t, http.MethodPost, sc.exp+"/disputes", map[string]any{"reason": "Not my share"}).Expect(t, http.StatusCreated).Data()
	blocked("dispute open", sc, "expense_changed")
	sc.c.c.Do(t, http.MethodPost, "/groups/"+sc.gid+"/disputes/"+dsp["id"].(string)+"/resolve", map[string]any{"withdraw": true}).Expect(t, http.StatusOK)
	blocked("dispute withdrawn", sc, "disputed")

	// The payer records the imported expense in their own account.
	sc = setup("Link")
	sc.b.c.Do(t, http.MethodPost, sc.exp+"/my-record", map[string]any{"action": "link", "account_id": account(sc.b)}).Expect(t, http.StatusOK)
	blocked("personal expense record", sc, "personal_record")

	// Settlements: voided, corrected, disputed, recorded in an account.
	sc = setup("Void")
	sc.c.c.Do(t, http.MethodPost, sc.st+"/void", map[string]any{"version": sc.x["version"], "reason": "Duplicate"}).Expect(t, http.StatusOK)
	blocked("settlement void", sc, "settlement_changed")
	sc = setup("Correct")
	ktIdem(t, sc.a, sc.st+"/correct", map[string]any{"payer_user_id": sc.c.id, "payee_user_id": sc.a.id, "amount": "40"}, http.StatusCreated)
	blocked("settlement correction", sc, "settlement_changed")
	sc = setup("SDispute")
	sc.a.c.Do(t, http.MethodPost, sc.st+"/dispute", map[string]any{"version": sc.x["version"], "reason": "Never received"}).Expect(t, http.StatusOK)
	blocked("settlement dispute", sc, "settlement_changed")
	sc = setup("Record")
	sc.a.c.Do(t, http.MethodPost, sc.st+"/record", map[string]any{"version": sc.x["version"], "account_id": account(sc.a)}).Expect(t, http.StatusOK)
	blocked("personal settlement record", sc, "personal_record")

	// Attachments and notes are added by editing the expense (version 2).
	sc = setup("Edit")
	parts := []map[string]any{}
	for _, y := range sc.e["shares"].([]any) {
		sh := y.(map[string]any)
		parts = append(parts, map[string]any{"user_id": sh["user_id"], "value": sh["share"].(map[string]any)["amount"]})
	}
	sc.b.c.Do(t, http.MethodPatch, sc.exp, map[string]any{"description": sc.e["description"], "amount": sc.e["amount"].(map[string]any)["amount"],
		"split_method": "exact", "participants": parts, "payers": []map[string]any{{"user_id": sc.b.id, "amount": "300.00"}},
		"expense_date": sc.e["expense_date"], "notes": "Receipt in the chat", "version": sc.e["version"]}).Expect(t, http.StatusOK)
	blocked("edit", sc, "expense_changed")

	// Who paid can't change to a kitty: the refused edit changes nothing,
	// and the batch can still be undone.
	sc = setup("Kitty")
	if r := sc.b.c.Do(t, http.MethodPatch, sc.exp, map[string]any{"description": "Kitty", "amount": "300", "split_method": "equal",
		"participants": []map[string]any{{"user_id": sc.a.id}, {"user_id": sc.b.id}}, "payer_kitty_id": uuid.NewString(),
		"version": sc.e["version"]}); r.Status == http.StatusOK {
		t.Fatal("an imported expense became kitty-paid")
	}
	blocked("refused kitty edit", sc, "")
	swAct(t, sc.a, sc.gid, sc.d, "undo", http.StatusOK)
}

// A comment posted while an undo runs: the comment waits for the undo's
// lock and is then refused (the record is gone), instead of landing on a
// removed expense unseen. A comment that commits first blocks the undo
// (TestSplitwiseImportUndoRefusedAfterComment).
func TestSplitwiseImportCommentRacingUndo(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := ktNew(t, s, "swRA"), ktNew(t, s, "swRB")
	gid := ktGroup(t, a, b)
	d := swStart(t, a, gid, swCSV([]string{a.name, b.name}, []string{`2026-03-01,Lunch,Dining out,200.00,INR,100.00,-100.00`},
		`2026-03-31,Total balance, , ,INR,100.00,-100.00`), http.StatusCreated).Data()
	d = swAct(t, a, gid, d, "confirm", http.StatusOK).Data()
	e := swExpenses(t, b, gid)[0]

	// Hold the expense row (a lock that also makes the comment wait) so the
	// undo queues on it first and the comment behind the undo.
	ctx := context.Background()
	hold, err := s.Env.Worker.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(ctx) }()
	var holder int
	if err := hold.QueryRow(ctx, `select pg_backend_pid() from montra.group_expenses where id = $1 for no key update`, e["id"]).Scan(&holder); err != nil {
		t.Fatal(err)
	}
	waiting := func(n int) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			var got int
			// Sessions waiting on the held row, directly or behind one that is
			// (other test packages may be waiting on unrelated locks).
			if err := s.Env.Worker.Pool.QueryRow(ctx, `select count(*) from pg_stat_activity a where $1 = any(pg_blocking_pids(a.pid))
				or exists (select 1 from pg_stat_activity b where $1 = any(pg_blocking_pids(b.pid)) and b.pid = any(pg_blocking_pids(a.pid)))`,
				holder).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got >= n {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%d sessions waiting, want %d", got, n)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	var wg sync.WaitGroup
	var undo, comment *apitest.Response
	wg.Add(2)
	go func() {
		defer wg.Done()
		undo = a.c.Do(t, http.MethodPost, "/groups/"+gid+"/splitwise-imports/"+d["id"].(string)+"/undo", map[string]any{"version": d["version"]})
	}()
	waiting(1)
	go func() {
		defer wg.Done()
		comment = b.c.Do(t, http.MethodPost, "/groups/"+gid+"/expenses/"+e["id"].(string)+"/comments", map[string]any{"body": "Is this right?"})
	}()
	waiting(2)
	if err := hold.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if undo.Status != http.StatusOK {
		t.Fatalf("undo %d %s", undo.Status, undo.Raw)
	}
	if comment.Status != http.StatusConflict || ktCode(comment) != "expense_deleted" {
		t.Fatalf("comment racing the undo: %d %s", comment.Status, comment.Raw)
	}
	got := a.c.Do(t, http.MethodGet, "/groups/"+gid+"/expenses/"+e["id"].(string), nil).Expect(t, http.StatusOK).Data()
	if got["status"] != "deleted" || len(got["comments"].([]any)) != 0 {
		t.Fatalf("expense after the race: %v comments %v", got["status"], got["comments"])
	}
}

// Import creates no personal records, so a member's own figures (their net
// across the group, accounts, transactions) are the same before the import
// and after an undo.
func TestSplitwiseImportUndoLeavesPersonalStateExactly(t *testing.T) {
	s := apitest.New(t, nil)
	a, b := ktNew(t, s, "swPA"), ktNew(t, s, "swPB")
	gid := ktGroup(t, a, b)
	acct := createAccount(t, b.c, map[string]any{"name": "Bank", "account_type": "bank", "currency": "INR", "opening_balance": "1000"})["id"].(string)
	snapshot := func() string {
		var myNet int64
		for _, g := range b.c.Do(t, http.MethodGet, "/groups", nil).Expect(t, http.StatusOK).List() {
			if g.(map[string]any)["id"] == gid {
				myNet = ktM(g.(map[string]any)["my_net"])
			}
		}
		txs := len(b.c.Do(t, http.MethodGet, "/transactions?limit=100", nil).Expect(t, http.StatusOK).List())
		return fmt.Sprintf("net %d, %d transactions, account %s", myNet, txs, balance(t, b.c, acct))
	}
	before := snapshot()
	d := swStart(t, a, gid, swCSV([]string{a.name, b.name}, []string{`2026-03-01,Lunch,Dining out,200.00,INR,100.00,-100.00`,
		`2026-03-02,Paid back,Payment,40.00,INR,-40.00,40.00`}, `2026-03-31,Total balance, , ,INR,60.00,-60.00`), http.StatusCreated).Data()
	d = swAct(t, a, gid, d, "confirm", http.StatusOK).Data()
	if mid := snapshot(); mid != strings.Replace(before, "net 0", "net -6000", 1) {
		t.Fatalf("after import %q (before %q)", mid, before)
	}
	swAct(t, a, gid, d, "undo", http.StatusOK)
	if after := snapshot(); after != before {
		t.Fatalf("after undo %q, before %q", after, before)
	}
}

// Overlapping exports: drafts of two exports of the same group made before
// either is confirmed; whichever is confirmed second imports only the rows
// the first did not, and a subset of what was imported imports nothing.
func TestSplitwiseImportOverlappingExports(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := ktNew(t, s, "swOA"), ktNew(t, s, "swOB"), ktNew(t, s, "swOC")
	gid := ktGroup(t, a, b, c)
	names := []string{a.name, b.name, c.name}
	early := swCSV(names, swRows, swTotals)
	later := swCSV(names, append(append([]string{}, swRows...), `2026-01-15,Taxi,Taxi,300.00,INR,0.00,-150.00,150.00`),
		`2026-02-01,Total balance, , ,INR,5750.00,4800.00,-10550.00`)
	dEarly := swStart(t, a, gid, early, http.StatusCreated).Data()
	dLater := swStart(t, a, gid, later, http.StatusCreated).Data()
	if got := swAct(t, a, gid, dLater, "confirm", http.StatusOK).Data(); got["imported_count"].(float64) != 5 {
		t.Fatalf("later export imported %v", got["imported_count"])
	}
	// The earlier export is entirely inside what was imported.
	if r := swAct(t, a, gid, dEarly, "confirm", http.StatusUnprocessableEntity); ktCode(r) != "splitwise_nothing_to_import" {
		t.Fatalf("subset confirm %s", ktCode(r))
	}
	for id, v := range map[string]int64{a.id: 575000, b.id: 480000, c.id: -1055000} {
		if got := swBalances(t, a, gid)[id]; got != v {
			t.Fatalf("%s = %d, want %d", id, got, v)
		}
	}

	// Other order in a second group: early first, then the later export
	// (drafted before) adds only the taxi.
	g2 := ktGroup(t, a, b, c)
	d1, d2 := swStart(t, a, g2, early, http.StatusCreated).Data(), swStart(t, a, g2, later, http.StatusCreated).Data()
	swAct(t, a, g2, d1, "confirm", http.StatusOK)
	if got := swAct(t, a, g2, d2, "confirm", http.StatusOK).Data(); got["imported_count"].(float64) != 1 {
		t.Fatalf("later export after the early one imported %v", got["imported_count"])
	}
	for id, v := range map[string]int64{a.id: 575000, b.id: 480000, c.id: -1055000} {
		if got := swBalances(t, a, g2)[id]; got != v {
			t.Fatalf("group 2: %s = %d, want %d", id, got, v)
		}
	}
}

// The 5,000-row cap (one row more is refused with an actionable reason), a
// full 5,000-row confirm (timed) and the 30-uploads-a-day cap.
func TestSplitwiseImportLimitsAndScale(t *testing.T) {
	s := apitest.New(t, nil)
	a, b, c := ktNew(t, s, "swLA"), ktNew(t, s, "swLB"), ktNew(t, s, "swLC")
	gid := ktGroup(t, a, b, c)
	rows := func(n int) ([]string, string) {
		var out []string
		var ta, tb, tc int64
		for i := 0; i < n; i++ {
			day := fmt.Sprintf("2025-%02d-%02d", 1+i%12, 1+i%28)
			switch i % 3 {
			case 0: // Asha paid, split three ways (1 paisa rounding)
				out = append(out, fmt.Sprintf(`%s,Row %d,Groceries,100.00,INR,66.67,-33.34,-33.33`, day, i))
				ta, tb, tc = ta+6667, tb-3334, tc-3333
			case 1: // two payers
				out = append(out, fmt.Sprintf(`%s,Row %d,General,90.00,INR,15.00,15.00,-30.00`, day, i))
				ta, tb, tc = ta+1500, tb+1500, tc-3000
			default: // Chen pays Bilal
				out = append(out, fmt.Sprintf(`%s,Row %d,Payment,12.34,INR,0.00,-12.34,12.34`, day, i))
				tb, tc = tb-1234, tc+1234
			}
		}
		f := func(v int64) string {
			sign := ""
			if v < 0 {
				sign, v = "-", -v
			}
			return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
		}
		return out, fmt.Sprintf(`2026-01-01,Total balance, , ,INR,%s,%s,%s`, f(ta), f(tb), f(tc))
	}
	names := []string{a.name, b.name, c.name}
	r, tot := rows(5001)
	if res := swStart(t, a, gid, swCSV(names, r, tot), http.StatusUnprocessableEntity); ktCode(res) != "splitwise_file_invalid" ||
		ktParam(res, "reason") != "too_many_rows" || ktParam(res, "max") != "5000" {
		t.Fatalf("5,001 rows: %s %s", ktCode(res), ktParam(res, "reason"))
	}

	r, tot = rows(5000)
	start := time.Now()
	d := swStart(t, a, gid, swCSV(names, r, tot), http.StatusCreated).Data()
	read := time.Since(start)
	if len(d["blockers"].([]any)) != 0 {
		t.Fatalf("blockers %v", d["blockers"])
	}
	start = time.Now()
	d = swAct(t, a, gid, d, "confirm", http.StatusOK).Data()
	confirm := time.Since(start)
	start = time.Now()
	swAct(t, a, gid, d, "undo", http.StatusOK)
	undo := time.Since(start)
	t.Logf("5,000 rows: upload+read %v, confirm %v, undo %v", read, confirm, undo)
	if d["imported_count"].(float64) != 5000 || confirm > 30*time.Second || undo > 30*time.Second {
		t.Fatalf("imported %v in %v (undo %v)", d["imported_count"], confirm, undo)
	}

	// 30 imports started in a day (the one above and 29 seeded): the 31st is
	// refused.
	s.Env.ExecWorker(t, `insert into splitwise_import_batches (group_id, created_by, file_sha256, parser_version, status)
		select $1, $2, md5(g::text) || md5(g::text), 'splitwise-csv-2', 'discarded' from generate_series(1, 29) g`, uuid.MustParse(gid), uuid.MustParse(a.id))
	if res := swStart(t, a, gid, swCSV(names, r[:3], `2026-01-01,Total balance, , ,INR,48.33,-17.34,-30.99`), http.StatusTooManyRequests); ktCode(res) != "daily_cap" {
		t.Fatalf("31st import: %s", ktCode(res))
	}
}
