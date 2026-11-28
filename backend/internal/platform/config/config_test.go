package config

import (
	"strings"
	"testing"
)

func load(t *testing.T, extra map[string]string) error {
	t.Helper()
	vals := map[string]string{
		"DATABASE_URL": "postgres://unused/none?sslmode=verify-full", "DATA_ENCRYPTION_KEYS": "t1:KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio=",
		"URL_SIGNING_KEY": "KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio=", "STORAGE_PROVIDER": "disabled", "EMAIL_PROVIDER": "smtp", "SMTP_HOST": "smtp.invalid",
	}
	for k, v := range extra {
		vals[k] = v
	}
	_, err := LoadFrom(func(k string) (string, bool) { v, ok := vals[k]; return v, ok })
	return err
}

// The email-verification bypass exists only for local development, and
// verification can never be switched off in staging or production.
func TestEmailVerificationBypassIsDevelopmentOnly(t *testing.T) {
	if err := load(t, map[string]string{"APP_ENV": "development", "AUTH_DEV_AUTO_VERIFY_EMAIL": "true", "AUTH_COOKIE_SECURE": "false"}); err != nil {
		t.Fatalf("development bypass refused: %v", err)
	}
	for _, env := range []string{"test", "staging", "production"} {
		err := load(t, map[string]string{"APP_ENV": env, "AUTH_DEV_AUTO_VERIFY_EMAIL": "true"})
		if err == nil || !strings.Contains(err.Error(), "AUTH_DEV_AUTO_VERIFY_EMAIL") {
			t.Fatalf("%s accepted the bypass: %v", env, err)
		}
	}
	for _, env := range []string{"staging", "production"} {
		err := load(t, map[string]string{"APP_ENV": env, "AUTH_REQUIRE_EMAIL_VERIFIED": "false"})
		if err == nil || !strings.Contains(err.Error(), "AUTH_REQUIRE_EMAIL_VERIFIED") {
			t.Fatalf("%s accepted unverified sign-in: %v", env, err)
		}
	}
	if err := load(t, map[string]string{"APP_ENV": "production"}); err != nil {
		t.Fatalf("plain production config rejected: %v", err)
	}
}

// The relaxed auth rate limit for end-to-end runs exists only in
// development and test, within bounds.
func TestDevAuthRateIsDevelopmentOnly(t *testing.T) {
	if err := load(t, map[string]string{"APP_ENV": "development", "AUTH_COOKIE_SECURE": "false", "AUTH_DEV_RATE_PER_MINUTE": "600"}); err != nil {
		t.Fatalf("development override refused: %v", err)
	}
	for _, env := range []string{"staging", "production"} {
		err := load(t, map[string]string{"APP_ENV": env, "AUTH_DEV_RATE_PER_MINUTE": "600"})
		if err == nil || !strings.Contains(err.Error(), "AUTH_DEV_RATE_PER_MINUTE") {
			t.Fatalf("%s accepted the override: %v", env, err)
		}
	}
	if err := load(t, map[string]string{"APP_ENV": "development", "AUTH_COOKIE_SECURE": "false", "AUTH_DEV_RATE_PER_MINUTE": "-1"}); err == nil {
		t.Fatal("negative override accepted")
	}
}

// The end-to-end test hooks exist only in development and test: staging
// and production refuse to start with them.
func TestTestHooksAreDevelopmentAndTestOnly(t *testing.T) {
	for _, env := range []string{"development", "test"} {
		if err := load(t, map[string]string{"APP_ENV": env, "AUTH_COOKIE_SECURE": "false", "TEST_HOOKS_ENABLED": "true"}); err != nil {
			t.Fatalf("%s refused the test hooks: %v", env, err)
		}
	}
	for _, env := range []string{"staging", "production"} {
		err := load(t, map[string]string{"APP_ENV": env, "TEST_HOOKS_ENABLED": "true"})
		if err == nil || !strings.Contains(err.Error(), "TEST_HOOKS_ENABLED") {
			t.Fatalf("%s accepted the test hooks: %v", env, err)
		}
	}
}

// Staging and production refuse database URLs that would not verify the
// server certificate and host name (DB-002); development and test are not
// checked, so local plaintext URLs keep working.
func TestDatabaseTLSRequiredOutsideDevelopment(t *testing.T) {
	t.Setenv("PGSSLMODE", "") // pgx reads it when a URL sets no sslmode
	weak := map[string]string{
		"no sslmode (prefer)":         "postgres://app:secret@db.example.com:5432/montra",
		"disable":                     "postgres://app:secret@db.example.com:5432/montra?sslmode=disable",
		"allow":                       "postgres://app:secret@db.example.com:5432/montra?sslmode=allow",
		"prefer":                      "postgres://app:secret@db.example.com:5432/montra?sslmode=prefer",
		"require":                     "postgres://app:secret@db.example.com:5432/montra?sslmode=require",
		"verify-ca":                   "postgres://app:secret@db.example.com:5432/montra?sslmode=verify-ca",
		"ssl=true alias (require)":    "postgres://app:secret@db.example.com:5432/montra?ssl=true",
		"keyword/value require":       "host=db.example.com user=app password=secret dbname=montra sslmode=require",
		"later sslmode wins (prefer)": "postgres://app:secret@db.example.com:5432/montra?sslmode=verify-full&sslmode=prefer",
	}
	for _, env := range []string{"staging", "production"} {
		for name, url := range weak {
			for _, key := range []string{"DATABASE_URL", "DATABASE_MIGRATION_URL"} {
				err := load(t, map[string]string{"APP_ENV": env, key: url})
				if err == nil || !strings.Contains(err.Error(), key+" must use sslmode=verify-full") {
					t.Fatalf("%s accepted %s for %s: %v", env, name, key, err)
				}
				if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "db.example.com") {
					t.Fatalf("error leaks the connection string: %v", err)
				}
			}
		}
		for _, url := range []string{
			"postgres://app:secret@db.example.com:5432/montra?sslmode=verify-full",
			"postgres://app:secret@db1.example.com:5432,db2.example.com:5432/montra?sslmode=verify-full",
			"host=db.example.com user=app password=secret dbname=montra sslmode=verify-full",
		} {
			if err := load(t, map[string]string{"APP_ENV": env, "DATABASE_URL": url, "DATABASE_MIGRATION_URL": url}); err != nil {
				t.Fatalf("%s rejected verify-full: %v", env, err)
			}
		}
		if err := load(t, map[string]string{"APP_ENV": env, "DATABASE_URL": "::not a url::"}); err == nil ||
			!strings.Contains(err.Error(), "DATABASE_URL could not be parsed") {
			t.Fatalf("%s accepted an unparseable URL: %v", env, err)
		}
	}
	// A URL without sslmode follows PGSSLMODE, as pgx does.
	t.Setenv("PGSSLMODE", "verify-full")
	if err := load(t, map[string]string{"APP_ENV": "production", "DATABASE_URL": "postgres://app:secret@db.example.com:5432/montra"}); err != nil {
		t.Fatalf("PGSSLMODE=verify-full rejected: %v", err)
	}
	t.Setenv("PGSSLMODE", "")
	for _, env := range []string{"development", "test"} {
		if err := load(t, map[string]string{"APP_ENV": env, "AUTH_COOKIE_SECURE": "false",
			"DATABASE_URL": "postgres://app:secret@localhost:5432/montra_dev?sslmode=disable", "DATABASE_MIGRATION_URL": "postgres://owner@localhost/montra_dev"}); err != nil {
			t.Fatalf("%s refused a local plaintext URL: %v", env, err)
		}
	}
}

// Tracing and upload scanning are off by default and validated when on.
func TestTracingAndFileScanConfig(t *testing.T) {
	if err := load(t, nil); err != nil {
		t.Fatalf("defaults rejected: %v", err)
	}
	for _, tc := range []struct {
		vals map[string]string
		want string // "" = accepted
	}{
		{map[string]string{"TRACING_ENABLED": "true"}, "OTEL_EXPORTER_OTLP_ENDPOINT"},
		{map[string]string{"TRACING_ENABLED": "true", "OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4318"}, ""},
		{map[string]string{"TRACING_ENABLED": "true", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT": "http://tempo:4318/v1/traces"}, ""},
		{map[string]string{"TRACING_SAMPLE_RATIO": "1.5"}, "TRACING_SAMPLE_RATIO"},
		{map[string]string{"FILE_SCAN_CLAMD_ADDR": "localhost:3310"}, ""},
		{map[string]string{"FILE_SCAN_CLAMD_ADDR": "clamd"}, "FILE_SCAN_CLAMD_ADDR"},
		// Contact discovery (FRND-003) needs its pepper when it is on.
		{map[string]string{"SOCIAL_CONTACT_DISCOVERY_ENABLED": "true"}, "SOCIAL_CONTACT_HASH_KEY"},
		{map[string]string{"SOCIAL_CONTACT_DISCOVERY_ENABLED": "true", "SOCIAL_CONTACT_HASH_KEY": "short"}, "SOCIAL_CONTACT_HASH_KEY"},
		{map[string]string{"SOCIAL_CONTACT_DISCOVERY_ENABLED": "true", "SOCIAL_CONTACT_HASH_KEY": "KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio="}, ""},
		{map[string]string{"SOCIAL_CONTACT_HASH_KEY": "KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio="}, ""},
	} {
		err := load(t, tc.vals)
		if tc.want == "" && err != nil {
			t.Errorf("%v rejected: %v", tc.vals, err)
		}
		if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%v: err = %v, want mention of %s", tc.vals, err, tc.want)
		}
	}
}

// Passkey relying-party settings derive from WEB_APP_URL and accept the
// Android app-origin form; Google sign-in is off unless both credentials are
// set, and its issuer can be replaced only outside staging and production.
func TestPasskeyAndGoogleConfig(t *testing.T) {
	cfg, err := LoadFrom(func(k string) (string, bool) {
		vals := map[string]string{
			"APP_ENV": "development", "AUTH_COOKIE_SECURE": "false", "DATABASE_URL": "postgres://unused/none?sslmode=verify-full",
			"DATA_ENCRYPTION_KEYS": "t1:KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio=", "URL_SIGNING_KEY": "KioqKioqKioqKioqKioqKioqKioqKioqKioqKioqKio=",
			"STORAGE_PROVIDER": "disabled", "EMAIL_PROVIDER": "smtp", "SMTP_HOST": "smtp.invalid", "WEB_APP_URL": "https://app.montra.example:8443/",
		}
		v, ok := vals[k]
		return v, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.PasskeyRPID != "app.montra.example" || len(cfg.Auth.PasskeyOrigins) != 1 || cfg.Auth.PasskeyOrigins[0] != "https://app.montra.example:8443" {
		t.Fatalf("derived rp id/origins = %q %q", cfg.Auth.PasskeyRPID, cfg.Auth.PasskeyOrigins)
	}
	if cfg.Auth.GoogleEnabled() || cfg.Auth.GoogleIssuer != GoogleDefaultIssuer {
		t.Fatalf("google should be off by default: %+v", cfg.Auth)
	}
	if err := load(t, map[string]string{"APP_ENV": "development", "AUTH_COOKIE_SECURE": "false",
		"AUTH_PASSKEY_ORIGINS": "https://app.montra.example,android:apk-key-hash:pNiP5iKyQ8JwgGOaKA1zGPUPJIS-0H1xKCQcfIoGLck"}); err != nil {
		t.Fatalf("android origin refused: %v", err)
	}
	if err := load(t, map[string]string{"APP_ENV": "development", "AUTH_COOKIE_SECURE": "false", "AUTH_PASSKEY_ORIGINS": "https://app.montra.example/path"}); err == nil {
		t.Fatal("origin with a path accepted")
	}
	if err := load(t, map[string]string{"APP_ENV": "development", "AUTH_COOKIE_SECURE": "false", "AUTH_GOOGLE_CLIENT_ID": "id-only"}); err == nil {
		t.Fatal("client id without secret accepted")
	}
	if err := load(t, map[string]string{"APP_ENV": "test", "AUTH_COOKIE_SECURE": "false", "AUTH_GOOGLE_ISSUER": "http://127.0.0.1:9/fake"}); err != nil {
		t.Fatalf("test issuer override refused: %v", err)
	}
	for _, env := range []string{"staging", "production"} {
		err := load(t, map[string]string{"APP_ENV": env, "AUTH_GOOGLE_ISSUER": "https://fake.example"})
		if err == nil || !strings.Contains(err.Error(), "AUTH_GOOGLE_ISSUER") {
			t.Fatalf("%s accepted a non-Google issuer: %v", env, err)
		}
	}
}
