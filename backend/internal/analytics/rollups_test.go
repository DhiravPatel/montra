package analytics

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/platform/outbox"
)

// Only filters the rollups can answer exactly use them: no pending, no
// category, merchant or tag narrowing, and a type set that is empty, the
// income types or the spending types.
func TestRollupMode(t *testing.T) {
	cases := []struct {
		name string
		f    Filter
		want string
	}{
		{"no filter", Filter{}, "all"},
		{"accounts and currency are dimensions", Filter{AccountIDs: []uuid.UUID{uuid.New()}, Currency: "INR", OverviewOnly: true}, "all"},
		{"income types", Filter{Types: IncomeTypes()}, "income"},
		{"expense types in any order", Filter{Types: []string{"refund", "expense", "reimbursement", "group_expense", "expense"}}, "expense"},
		{"other types", Filter{Types: []string{"expense"}}, ""},
		{"pending", Filter{IncludePending: true}, ""},
		{"category", Filter{CategoryIDs: []uuid.UUID{uuid.New()}}, ""},
		{"merchant", Filter{MerchantIDs: []uuid.UUID{uuid.New()}}, ""},
		{"tags", Filter{Tags: []string{"trip"}}, ""},
	}
	for _, c := range cases {
		if got := rollupMode(c.f); got != c.want {
			t.Errorf("%s: rollupMode = %q, want %q", c.name, got, c.want)
		}
	}
}

// Every ledger event queues one debounced per-user sweep; an update that
// moved a transaction to another date also queues an immediate recompute of
// the day it left, so that day cannot stay stale.
func TestRollupSpecs(t *testing.T) {
	uid := uuid.New()
	payload := func(v any) json.RawMessage {
		b, _ := json.Marshal(v)
		return b
	}
	if got := RollupSpecs(outbox.Stored{Type: "transaction.created", UserID: nil}); got != nil {
		t.Fatalf("event without a user queued %v", got)
	}
	specs := RollupSpecs(outbox.Stored{Type: "transaction.created", UserID: &uid, Payload: payload(map[string]any{"local_date": "2026-11-10"})})
	if len(specs) != 1 || specs[0].Type != JobRollup || !specs[0].CoalesceQueued || specs[0].UserID == nil || *specs[0].UserID != uid {
		t.Fatalf("created specs: %+v", specs)
	}
	if specs[0].RunAfter.Before(time.Now().Add(rollupDebounce - time.Second)) {
		t.Fatalf("sweep not debounced: %v", specs[0].RunAfter)
	}
	moved := RollupSpecs(outbox.Stored{Type: "transaction.updated", UserID: &uid,
		Payload: payload(map[string]any{"local_date": "2026-11-12", "previous_local_date": "2026-11-10"})})
	if len(moved) != 2 {
		t.Fatalf("moved transaction specs: %+v", moved)
	}
	day := moved[1].Payload.(rollupPayload)
	if day.Day != "2026-11-10" || day.UserID == nil || *day.UserID != uid || !moved[1].CoalesceQueued || !moved[1].RunAfter.IsZero() {
		t.Fatalf("day spec: %+v", moved[1])
	}
	same := RollupSpecs(outbox.Stored{Type: "transaction.updated", UserID: &uid,
		Payload: payload(map[string]any{"local_date": "2026-11-12", "previous_local_date": "2026-11-12"})})
	if len(same) != 1 {
		t.Fatalf("unmoved update queued a day job: %+v", same)
	}
	for _, ev := range rollupEvents {
		if ev == "" {
			t.Fatal("empty event")
		}
	}
}

// The rollup series buckets analytics_daily.day exactly as the live series
// buckets transactions.local_date, for every granularity and week start.
func TestRollupBucketsMatchLive(t *testing.T) {
	for _, g := range []string{"day", "week", "month", "year"} {
		for ws := time.Sunday; ws <= time.Saturday; ws++ {
			live := strings.ReplaceAll(bucketExpr(g, "t.local_date", ws), "t.local_date", "d.day")
			if got := bucketExpr(g, "d.day", ws); got != live {
				t.Fatalf("%s/%v: rollup bucket %q, live %q", g, ws, got, live)
			}
		}
	}
}
