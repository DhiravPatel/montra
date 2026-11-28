package reconciliation

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/reconcile"
	"montra/backend/internal/platform/outbox"
)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func strp(s string) *string { return &s }

func stmtItem(id, date string, amt int64, desc string) item {
	rid := uuid.MustParse(id)
	return item{ci: ReconCandidateItem{Side: "statement", ImportRowID: &rid, Date: date, Amount: apitypes.M(amt, "INR"), Direction: "outflow",
		Description: strp(desc), RecordStatus: "ready", Status: "ready"},
		rec: reconcile.Item{ID: id, Date: day(date), AmountMinor: amt, Direction: "outflow", Description: desc}, cur: "INR"}
}

func ledgerItem(id, date string, amt int64, desc, status, source string) item {
	tid := uuid.MustParse(id)
	return item{ci: ReconCandidateItem{Side: "ledger", TransactionID: &tid, Date: date, Amount: apitypes.M(amt, "INR"), Direction: "outflow",
		Description: strp(desc), RecordStatus: status, Source: strp(source), Status: status + "/" + source},
		rec: reconcile.Item{ID: id, Date: day(date), AmountMinor: amt, Direction: "outflow", Description: desc}, cur: "INR"}
}

const (
	s1 = "00000000-0000-0000-0000-0000000000a1"
	s2 = "00000000-0000-0000-0000-0000000000a2"
	t1 = "00000000-0000-0000-0000-0000000000b1"
	t2 = "00000000-0000-0000-0000-0000000000b2"
	t3 = "00000000-0000-0000-0000-0000000000b3"
)

func sampleStatementInput() kindInput {
	return kindInput{kind: KindStatementToLedger, cur: "INR",
		left: []item{stmtItem(s1, "2026-03-01", 45000, "Grocer Mart"), stmtItem(s2, "2026-03-04", 3000, "Card payment")},
		right: []item{ledgerItem(t1, "2026-03-02", 45000, "Grocer Mart weekly", "posted", "manual"),
			ledgerItem(t2, "2026-03-04", 1000, "Coffee", "posted", "manual"), ledgerItem(t3, "2026-03-05", 2000, "Lunch", "posted", "manual")}}
}

// The matcher is a pure function of its input: the same input gives the
// same candidates, one-to-one pairs first, then one-to-many.
func TestMatchKindIsDeterministic(t *testing.T) {
	in := sampleStatementInput()
	a, b := matchKind(in), matchKind(in)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("matchKind is not deterministic")
	}
	if len(a) != 2 || a[0].Left.ID != s1 || len(a[0].Right) != 1 || a[0].Right[0].ID != t1 {
		t.Fatalf("one-to-one first: %+v", a)
	}
	if a[1].Left.ID != s2 || len(a[1].Right) != 2 {
		t.Fatalf("then one-to-many: %+v", a[1])
	}
	r := render(in, a)
	if r[0].Cardinality != "one_to_one" || r[1].Cardinality != "one_to_many" || r[1].ReasonCodes[0] != reconcile.ReasonAmountsAddUp ||
		r[0].ReasonParams["days_apart"] != "1" {
		t.Fatalf("render: %+v", r)
	}
	if matchKind(kindInput{kind: KindPendingToPosted}) != nil {
		t.Fatal("nothing on the left must give no candidates")
	}
}

// Every value the response carries changes the fingerprint; equal inputs
// give equal fingerprints.
func TestFingerprintCoversEveryInput(t *testing.T) {
	base := sampleStatementInput()
	fp := base.fingerprint()
	if fp != sampleStatementInput().fingerprint() || len(fp) != 64 {
		t.Fatalf("fingerprint not stable: %s", fp)
	}
	batch := uuid.New()
	muts := map[string]func(in *kindInput){
		"kind":            func(in *kindInput) { in.kind = KindManualToImported },
		"currency":        func(in *kindInput) { in.cur = "USD" },
		"batch":           func(in *kindInput) { in.batch = &batch },
		"left removed":    func(in *kindInput) { in.left = in.left[:1] },
		"right removed":   func(in *kindInput) { in.right = in.right[:2] },
		"order":           func(in *kindInput) { in.right[0], in.right[1] = in.right[1], in.right[0] },
		"amount":          func(in *kindInput) { in.left[0].rec.AmountMinor++ },
		"date":            func(in *kindInput) { in.left[0].rec.Date = in.left[0].rec.Date.AddDate(0, 0, 1) },
		"display date":    func(in *kindInput) { in.left[0].ci.Date = "2026-03-09" },
		"direction":       func(in *kindInput) { in.right[0].rec.Direction = "inflow" },
		"description":     func(in *kindInput) { in.right[0].rec.Description = "Other" },
		"reference":       func(in *kindInput) { in.left[0].rec.Reference = "REF1" },
		"record status":   func(in *kindInput) { in.right[0].ci.RecordStatus = "pending" },
		"status":          func(in *kindInput) { in.right[0].ci.Status = "posted/import" },
		"source":          func(in *kindInput) { in.right[0].ci.Source = strp("import") },
		"no source":       func(in *kindInput) { in.right[0].ci.Source = nil },
		"nil description": func(in *kindInput) { in.left[0].ci.Description = nil },
		"empty desc":      func(in *kindInput) { in.left[0].ci.Description = strp("") },
		"id":              func(in *kindInput) { in.right[2].rec.ID = uuid.NewString() },
		"side":            func(in *kindInput) { in.left[0].ci.Side = "ledger" },
	}
	seen := map[string]string{fp: "base"}
	for name, m := range muts {
		in := sampleStatementInput()
		m(&in)
		got := in.fingerprint()
		if prev, dup := seen[got]; dup {
			t.Errorf("%s: fingerprint equals %s's", name, prev)
		}
		seen[got] = name
	}
	// Field boundaries are unambiguous: moving characters between fields
	// changes the hash.
	a, b := sampleStatementInput(), sampleStatementInput()
	a.left[0].rec.Description, a.left[0].rec.Reference = "ab", "c"
	b.left[0].rec.Description, b.left[0].rec.Reference = "a", "bc"
	if a.fingerprint() == b.fingerprint() {
		t.Fatal("field boundaries are ambiguous")
	}
}

func TestStoredScopeAndParams(t *testing.T) {
	b := uuid.New()
	if storedScope(KindStatementToLedger, &b) != &b || storedScope(KindPendingToPosted, &b) != nil || storedScope(KindManualToImported, &b) != nil {
		t.Fatal("only statement_to_ledger is stored per import")
	}
	if p := candidateParams(KindManualToImported); p["min_confidence_milli"] != manualMinConfidenceMilli || p["one_to_many_max_parts"] != nil {
		t.Fatalf("manual params: %v", p)
	}
	if p := candidateParams(KindStatementToLedger); p["min_confidence_milli"] != reconcile.MinConfidenceMilli || p["one_to_many_max_parts"] != oneToManyMaxParts {
		t.Fatalf("statement params: %v", p)
	}
}

// The outbox route queues one debounced run per user and scope, coalesced
// while queued; events without an owner queue nothing, and an edited
// transaction (which may have moved account) refreshes all the user's
// accounts. Payloads carry ids only.
func TestCandidateSpecs(t *testing.T) {
	uid, acct := uuid.New(), uuid.New()
	pl, _ := json.Marshal(map[string]any{"account_id": acct, "local_date": "2026-03-01"})
	before := time.Now()
	specs := CandidateSpecs(outbox.Stored{Type: "transaction.created", UserID: &uid, Payload: pl})
	if len(specs) != 1 {
		t.Fatalf("specs: %v", specs)
	}
	sp := specs[0]
	if sp.Type != JobCandidates || *sp.UserID != uid || !sp.CoalesceQueued || sp.DedupeKey != "" || sp.RunAfter.Before(before.Add(candidatesDebounce)) {
		t.Fatalf("spec: %+v", sp)
	}
	if p := sp.Payload.(candidatesPayload); *p.UserID != uid || p.AccountID == nil || *p.AccountID != acct {
		t.Fatalf("payload: %+v", p)
	}
	b, _ := json.Marshal(sp.Payload)
	if string(b) != `{"user_id":"`+uid.String()+`","account_id":"`+acct.String()+`"}` {
		t.Fatalf("payload json: %s", b)
	}
	if p := CandidateSpecs(outbox.Stored{Type: "transaction.updated", UserID: &uid, Payload: pl})[0].Payload.(candidatesPayload); p.AccountID != nil {
		t.Fatalf("updated must refresh every account: %+v", p)
	}
	if p := CandidateSpecs(outbox.Stored{Type: "transfer.created", UserID: &uid, Payload: []byte(`{}`)})[0].Payload.(candidatesPayload); p.AccountID != nil {
		t.Fatalf("no account: %+v", p)
	}
	if CandidateSpecs(outbox.Stored{Type: "transaction.created", Payload: pl}) != nil {
		t.Fatal("event without an owner queued a job")
	}
	if specs := CandidateSpecs(outbox.Stored{Type: EventChanged, UserID: &uid, Payload: pl}); len(specs) != 1 || specs[0].Type != JobCandidates {
		t.Fatalf("match change: %v", specs)
	}
}

func TestOutboxRoutesCoverRecordChanges(t *testing.T) {
	relay := outbox.NewRelay(nil)
	OutboxRoutes(relay)
	got := map[string]bool{}
	for _, e := range relay.Events() {
		got[e] = true
	}
	for _, e := range []string{"transaction.created", "transaction.updated", "transaction.voided", "transaction.restored", "transfer.created",
		"transactions.bulk_updated", "import.rows_changed", "reconciliation.changed"} {
		if !got[e] {
			t.Errorf("no route for %s", e)
		}
	}
}
