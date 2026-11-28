package thinktwice

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"montra/backend/internal/platform/outbox"
)

// The possible-purchase job is queued per person on expense changes and on
// items bought or unlinked, debounced and coalesced; a new transaction that
// is not an expense, or an event without a person, queues nothing.
func TestMatchSpecs(t *testing.T) {
	uid := uuid.New()
	ev := func(typ string, payload map[string]any) outbox.Stored {
		b, _ := json.Marshal(payload)
		return outbox.Stored{Type: typ, UserID: &uid, Payload: b}
	}
	for _, e := range []outbox.Stored{ev("transaction.created", map[string]any{"type": "expense"}), ev("transaction.created", map[string]any{"type": "group_expense"}),
		ev("transaction.updated", nil), ev("transaction.voided", nil), ev("transaction.restored", nil), ev("transactions.bulk_updated", nil),
		ev(EventMatchRequested, map[string]any{"item_id": uuid.New()})} {
		specs := MatchSpecs(e)
		if len(specs) != 1 || specs[0].Type != JobMatchPurchases || !specs[0].CoalesceQueued || specs[0].UserID == nil || *specs[0].UserID != uid ||
			specs[0].RunAfter.IsZero() {
			t.Fatalf("%s: specs = %+v", e.Type, specs)
		}
		if p, ok := specs[0].Payload.(matchPayload); !ok || p.UserID != uid {
			t.Fatalf("%s: payload = %+v", e.Type, specs[0].Payload)
		}
	}
	for _, e := range []outbox.Stored{ev("transaction.created", map[string]any{"type": "income"}), ev("transaction.created", map[string]any{"type": "transfer"}),
		{Type: "transaction.created"}} {
		if specs := MatchSpecs(e); len(specs) != 0 {
			t.Fatalf("%s %s: specs = %+v", e.Type, e.Payload, specs)
		}
	}
	for _, want := range []string{"transaction.created", "transaction.updated", "transaction.voided", "transaction.restored", "transactions.bulk_updated",
		EventMatchRequested} {
		found := false
		for _, e := range matchEvents {
			found = found || e == want
		}
		if !found {
			t.Fatalf("%s is not routed", want)
		}
	}
}
