package app

import (
	"reflect"
	"strings"
	"testing"

	"montra/backend/internal/analytics"
	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/observability"
)

// TestWidgetKeyEnumMatchesWiredRegistry: after every feature is wired
// (features register their dashboard widgets with analytics.RegisterWidget),
// the contract's widget key enum lists every registered widget in the
// default order, so generated clients know them all. Wiring needs no
// database.
func TestWidgetKeyEnumMatchesWiredRegistry(t *testing.T) {
	vals := map[string]string{
		"APP_ENV": "test", "DATABASE_URL": "postgres://unused/none", "DATA_ENCRYPTION_KEYS": "t1:KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio=",
		"URL_SIGNING_KEY": "KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio=", "EMAIL_PROVIDER": "dev_mailbox", "STORAGE_PROVIDER": "local_disk",
		"STORAGE_LOCAL_DIR": t.TempDir(), "AUTH_COOKIE_SECURE": "false",
	}
	cfg, err := config.LoadFrom(func(k string) (string, bool) { v, ok := vals[k]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewServices(Deps{Cfg: cfg, Metrics: observability.New("montra-widgets")}); err != nil {
		t.Fatal(err)
	}
	f, ok := reflect.TypeOf(analytics.WidgetDTO{}).FieldByName("Key")
	if !ok {
		t.Fatal("WidgetDTO.Key missing")
	}
	if got, want := f.Tag.Get("enum"), strings.Join(analytics.WidgetKeys(), ","); got != want {
		t.Fatalf("WidgetDTO.Key enum = %q, wired registry = %q", got, want)
	}
}
