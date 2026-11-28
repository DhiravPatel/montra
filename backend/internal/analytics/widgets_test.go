package analytics

import (
	"reflect"
	"strings"
	"testing"
)

// The contract's widget key enum must list every registered widget, in the
// default order, so generated clients know them all. This package only
// holds the built-in widgets; features wired by the app register theirs at
// start-up (RegisterWidget), so here the built-ins must be the start of
// the enum, and internal/app's TestWidgetKeyEnumMatchesWiredRegistry
// checks the whole list after wiring.
func TestWidgetKeyEnumMatchesRegistry(t *testing.T) {
	f, ok := reflect.TypeOf(WidgetDTO{}).FieldByName("Key")
	if !ok {
		t.Fatal("WidgetDTO.Key missing")
	}
	got, want := f.Tag.Get("enum"), strings.Join(widgetRegistry, ",")
	if got != want && !strings.HasPrefix(got, want+",") {
		t.Fatalf("WidgetDTO.Key enum = %q does not start with the built-in registry %q", got, want)
	}
}
