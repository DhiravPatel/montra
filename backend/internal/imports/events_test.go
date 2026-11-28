package imports

import "testing"

// The reconciliation candidates job routes this event by name
// (reconciliation.EventImportRowsChanged); feature packages do not import
// each other, so both sides pin it.
func TestRowsChangedEventName(t *testing.T) {
	if EventRowsChanged != "import.rows_changed" {
		t.Fatalf("EventRowsChanged = %q", EventRowsChanged)
	}
}
