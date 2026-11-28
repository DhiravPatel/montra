package auth

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"montra/backend/internal/auth/passkeytest"
	"montra/backend/internal/platform/config"
)

// The relying party is built from the auth configuration: web origins are
// matched as origins, Android app origins are opaque, exact-match values.
func TestNewWebAuthnSplitsOpaqueOrigins(t *testing.T) {
	wa, err := newWebAuthn(config.AuthConfig{PasskeyRPID: "app.montra.example", PasskeyRPName: "Montra",
		PasskeyOrigins: []string{"https://app.montra.example", "android:apk-key-hash:pNiP5iKyQ8JwgGOaKA1zGPUPJIS-0H1xKCQcfIoGLck"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(wa.Config.RPOrigins) != 1 || wa.Config.RPOrigins[0] != "https://app.montra.example" {
		t.Fatalf("web origins = %v", wa.Config.RPOrigins)
	}
	if len(wa.Config.RPOpaqueOrigins) != 1 || !strings.HasPrefix(wa.Config.RPOpaqueOrigins[0], "android:apk-key-hash:") {
		t.Fatalf("opaque origins = %v", wa.Config.RPOpaqueOrigins)
	}
	if wa.Config.AuthenticatorSelection.ResidentKey != protocol.ResidentKeyRequirementPreferred ||
		wa.Config.AuthenticatorSelection.UserVerification != protocol.VerificationPreferred {
		t.Fatalf("passkeys must prefer resident keys and user verification: %+v", wa.Config.AuthenticatorSelection)
	}
}

func rpForTest(t *testing.T) *webauthn.WebAuthn {
	t.Helper()
	wa, err := newWebAuthn(config.AuthConfig{PasskeyRPID: "localhost", PasskeyRPName: "Montra", PasskeyOrigins: []string{"http://localhost:5173"}})
	if err != nil {
		t.Fatal(err)
	}
	return wa
}

func roundTrip(t *testing.T, v any) map[string]any {
	t.Helper()
	m, err := marshalOptions(v)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// A full ceremony with the software authenticator against go-webauthn:
// registration (attestation "none", ES256), then an assertion that verifies,
// then a replayed/stale counter that go-webauthn flags as a possible clone,
// and a response from another origin that is refused.
func TestSoftwareAuthenticatorCeremonies(t *testing.T) {
	wa := rpForTest(t)
	user := &passkeyUser{id: uuid.New(), email: "asha@example.com", display: "Asha"}
	auth := passkeytest.New("localhost", "http://localhost:5173")

	creation, session, err := wa.BeginRegistration(user, webauthn.WithExtensions(webauthn.WithExtensionCredProps()))
	if err != nil {
		t.Fatal(err)
	}
	answer, err := auth.Create(roundTrip(t, creation.Response))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(answer)
	parsed, err := protocol.ParseCredentialCreationResponseBytes(raw)
	if err != nil {
		t.Fatalf("parse creation: %v", err)
	}
	cred, err := wa.CreateCredential(user, *session, parsed)
	if err != nil {
		t.Fatalf("create credential: %v", protocolErrorInfo(err))
	}
	if cred.AttestationType != "none" || len(cred.PublicKey) == 0 || !cred.Flags.UserVerified {
		t.Fatalf("unexpected credential: type=%s pk=%d uv=%v", cred.AttestationType, len(cred.PublicKey), cred.Flags.UserVerified)
	}
	user.creds = []webauthn.Credential{*cred}

	// Registering again with the credential excluded is refused by the authenticator (like a browser's InvalidStateError).
	creation2, _, err := wa.BeginRegistration(user, webauthn.WithExclusions(webauthn.Credentials(user.creds).CredentialDescriptors()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Create(roundTrip(t, creation2.Response)); err == nil {
		t.Fatal("authenticator created a second credential for an excluded account")
	}

	// Discoverable assertion.
	assertion, loginSession, err := wa.BeginDiscoverableLogin()
	if err != nil {
		t.Fatal(err)
	}
	get, err := auth.Get(roundTrip(t, assertion.Response), nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(get)
	parsedGet, err := protocol.ParseCredentialRequestResponseBytes(raw)
	if err != nil {
		t.Fatalf("parse assertion: %v", err)
	}
	handler := func(rawID, handle []byte) (webauthn.User, error) { return user, nil }
	_, used, err := wa.ValidatePasskeyLogin(handler, *loginSession, parsedGet)
	if err != nil {
		t.Fatalf("validate assertion: %v", protocolErrorInfo(err))
	}
	if used.Authenticator.SignCount != 1 || used.Authenticator.CloneWarning {
		t.Fatalf("sign count %d clone=%v", used.Authenticator.SignCount, used.Authenticator.CloneWarning)
	}
	user.creds = []webauthn.Credential{*used}

	// Counter regression: a stale counter is reported as a clone warning.
	auth.Credentials()[0].SignCount = 0
	assertion, loginSession, _ = wa.BeginDiscoverableLogin()
	get, _ = auth.Get(roundTrip(t, assertion.Response), nil)
	raw, _ = json.Marshal(get)
	parsedGet, _ = protocol.ParseCredentialRequestResponseBytes(raw)
	_, stale, err := wa.ValidatePasskeyLogin(handler, *loginSession, parsedGet)
	if err != nil {
		t.Fatalf("validate stale assertion: %v", protocolErrorInfo(err))
	}
	if !stale.Authenticator.CloneWarning {
		t.Fatal("a sign-count regression must raise the clone warning")
	}

	// Another origin's response is refused.
	auth.Origin = "https://evil.example"
	assertion, loginSession, _ = wa.BeginDiscoverableLogin()
	get, _ = auth.Get(roundTrip(t, assertion.Response), nil)
	raw, _ = json.Marshal(get)
	parsedGet, _ = protocol.ParseCredentialRequestResponseBytes(raw)
	if _, _, err := wa.ValidatePasskeyLogin(handler, *loginSession, parsedGet); err == nil {
		t.Fatal("assertion from another origin accepted")
	}
}

func TestNormalizeNickname(t *testing.T) {
	if n, err := normalizeNickname("  Work   laptop "); err != nil || n != "Work laptop" {
		t.Fatalf("got %q %v", n, err)
	}
	if _, err := normalizeNickname("   "); err == nil {
		t.Fatal("blank nickname accepted")
	}
	if _, err := normalizeNickname(strings.Repeat("x", passkeyNicknameMax+1)); err == nil {
		t.Fatal("over-long nickname accepted")
	}
}
