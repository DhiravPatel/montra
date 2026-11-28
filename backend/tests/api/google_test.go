package api_test

import (
	"net/http"
	"testing"

	"montra/backend/internal/auth/oidctest"
	"montra/backend/internal/testutil/apitest"
)

func googleServer(t *testing.T) (*apitest.Server, *oidctest.Provider) {
	t.Helper()
	p := oidctest.New(t, "montra-client", "montra-secret")
	s := apitest.New(t, map[string]string{"AUTH_GOOGLE_CLIENT_ID": "montra-client", "AUTH_GOOGLE_CLIENT_SECRET": "montra-secret", "AUTH_GOOGLE_ISSUER": p.Issuer()})
	return s, p
}

func signUpBody() map[string]any {
	return map[string]any{"intent": "sign_up", "accept_terms": true, "confirm_adult": true, "terms_version": "2026-11-01",
		"privacy_version": "2026-11-01", "timezone": "Asia/Kolkata", "currency": "INR", "locale": "en-IN"}
}

// startGoogle begins a flow and returns the code and state the provider
// would redirect with (the person approved as claims).
func startGoogle(t *testing.T, c *apitest.Client, p *oidctest.Provider, body map[string]any, claims oidctest.Claims) (code, state string) {
	t.Helper()
	start := c.Do(t, http.MethodPost, "/auth/google/start", body).Expect(t, http.StatusOK).Data()
	return p.Authorize(t, start["authorization_url"].(string), claims)
}

func callback(t *testing.T, c *apitest.Client, code, state string) *apitest.Response {
	t.Helper()
	return c.Do(t, http.MethodPost, "/auth/google/callback", map[string]any{"code": code, "state": state, "device_name": "Test browser"})
}

// Without credentials the feature is off: hidden from /auth/providers and
// its endpoints answer 404.
func TestGoogleSignInOffUnlessConfigured(t *testing.T) {
	s := apitest.New(t, nil)
	c := s.NewClient("web")
	providers := c.Do(t, http.MethodGet, "/auth/providers", nil).Expect(t, http.StatusOK).Data()
	if providers["google"] != false || providers["passkeys"] != true {
		t.Fatalf("providers = %v", providers)
	}
	if r := c.Do(t, http.MethodPost, "/auth/google/start", signUpBody()); r.Status != http.StatusNotFound || r.ErrorCode() != "NOT_FOUND" {
		t.Fatalf("start with Google off: %d %s", r.Status, r.Raw)
	}
	if r := c.Do(t, http.MethodPost, "/auth/google/callback", map[string]any{"code": "x", "state": "0123456789abcdef"}); r.Status != http.StatusNotFound {
		t.Fatalf("callback with Google off: %d %s", r.Status, r.Raw)
	}
	user, _ := s.Login(t, s.Register(t, "googleoff"))
	if r := user.Do(t, http.MethodPost, "/me/identities/google/start", nil); r.Status != http.StatusNotFound {
		t.Fatalf("link start with Google off: %d %s", r.Status, r.Raw)
	}
	if got := user.Do(t, http.MethodGet, "/me/identities", nil).Expect(t, http.StatusOK).List(); len(got) != 0 {
		t.Fatalf("identities: %v", got)
	}
}

// Sign-up with Google creates a verified account without a password (with
// the consents given on the sign-up page); the identity then signs that
// account in. A web browser's flow is bound to its cookie and each state and
// code work once.
func TestGoogleSignUpAndSignIn(t *testing.T) {
	s, p := googleServer(t)
	web := s.NewClient("web")
	if got := web.Do(t, http.MethodGet, "/auth/providers", nil).Expect(t, http.StatusOK).Data()["google"]; got != true {
		t.Fatalf("google not reported as enabled: %v", got)
	}
	// Consents are validated at start like POST /auth/register.
	noTerms := signUpBody()
	noTerms["accept_terms"] = false
	web.Do(t, http.MethodPost, "/auth/google/start", noTerms).Expect(t, http.StatusUnprocessableEntity)

	email := "new.google." + s.Register(t, "seed")[5:] // unique, unused address
	code, state := startGoogle(t, web, p, signUpBody(), oidctest.Claims{Subject: "g-new-1", Email: email, EmailVerified: true, Name: "  Google   Person "})
	r := callback(t, web, code, state).Expect(t, http.StatusOK)
	user := r.Data()["user"].(map[string]any)
	if r.Data()["status"] != "authenticated" || user["email"] != email || user["email_verified"] != true || user["has_password"] != false || user["display_name"] != "Google Person" {
		t.Fatalf("sign-up result: %s", r.Raw)
	}
	if _, leaked := r.Data()["access_token"]; leaked {
		t.Fatal("web client received tokens in the body")
	}
	web.Do(t, http.MethodGet, "/auth/session", nil).Expect(t, http.StatusOK)
	ids := web.Do(t, http.MethodGet, "/me/identities", nil).Expect(t, http.StatusOK).List()
	if len(ids) != 1 || ids[0].(map[string]any)["provider"] != "google" || ids[0].(map[string]any)["email"] != email {
		t.Fatalf("identities = %v", ids)
	}
	// The only sign-in method cannot be unlinked.
	if r := web.Do(t, http.MethodDelete, "/me/identities/google", nil); r.Status != http.StatusConflict {
		t.Fatalf("unlink last method: %d %s", r.Status, r.Raw)
	}
	// Replaying the callback: state consumed.
	if r := callback(t, web, code, state); r.Status != http.StatusGone || r.ErrorCode() != "GONE" {
		t.Fatalf("replayed callback: %d %s", r.Status, r.Raw)
	}
	// Starter data was seeded like a normal registration (categories).
	if got := web.Do(t, http.MethodGet, "/categories", nil).Expect(t, http.StatusOK).List(); len(got) == 0 {
		t.Fatal("new Google account has no starter categories")
	}

	// Sign in again with the same Google account from another browser.
	web2 := s.NewClient("web")
	code, state = startGoogle(t, web2, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-new-1", Email: email, EmailVerified: true})
	r = callback(t, web2, code, state).Expect(t, http.StatusOK)
	if r.Data()["status"] != "authenticated" || r.Data()["user"].(map[string]any)["email"] != email {
		t.Fatalf("sign-in result: %s", r.Raw)
	}
	if n := securityEventCount(t, s, "google_sign_in"); n != 1 {
		t.Fatalf("google_sign_in events: %d", n)
	}

	// Login CSRF: a browser cannot finish a flow another browser started.
	attacker := s.NewClient("web")
	code, state = startGoogle(t, attacker, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-new-1", Email: email, EmailVerified: true})
	victim := s.NewClient("web")
	victim.Do(t, http.MethodPost, "/auth/google/start", map[string]any{"intent": "sign_in"}).Expect(t, http.StatusOK) // victim has its own cookie
	if r := callback(t, victim, code, state); r.Status != http.StatusGone {
		t.Fatalf("state/cookie mismatch accepted: %d %s", r.Status, r.Raw)
	}
	if n := securityEventCount(t, s, "oauth_state_mismatch"); n != 1 {
		t.Fatalf("oauth_state_mismatch events: %d", n)
	}

	// Nonce mismatch in the ID token is refused.
	p.TamperNonce = true
	code, state = startGoogle(t, web2, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-new-1", Email: email, EmailVerified: true})
	if r := callback(t, web2, code, state); r.Status != http.StatusUnauthorized || r.ErrorCode() != "UNAUTHENTICATED" {
		t.Fatalf("tampered nonce: %d %s", r.Status, r.Raw)
	}

	// Unverified Google email is refused.
	code, state = startGoogle(t, web2, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-unv", Email: "unverified@example.com", EmailVerified: false})
	r = callback(t, web2, code, state)
	if r.Status != http.StatusUnprocessableEntity || r.ErrorCode() != "DOMAIN_RULE_VIOLATION" {
		t.Fatalf("unverified email: %d %s", r.Status, r.Raw)
	}
	if det := r.Body["error"].(map[string]any)["details"].([]any); det[0].(map[string]any)["code"] != "provider_email_unverified" {
		t.Fatalf("detail code: %v", det)
	}

	// Unknown email on the sign-in page: no account is created.
	code, state = startGoogle(t, web2, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-unknown", Email: "unknown.google@example.com", EmailVerified: true})
	r = callback(t, web2, code, state).Expect(t, http.StatusOK)
	if r.Data()["status"] != "registration_required" || r.Data()["provider_email"] != "unknown.google@example.com" || r.Data()["user"] != nil {
		t.Fatalf("unknown email on sign-in: %s", r.Raw)
	}

	// Provider outage surfaces as PROVIDER_UNAVAILABLE.
	code, state = startGoogle(t, web2, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-new-1", Email: email, EmailVerified: true})
	p.Down = true
	if r := callback(t, web2, code, state); r.Status != http.StatusServiceUnavailable || r.ErrorCode() != "PROVIDER_UNAVAILABLE" {
		t.Fatalf("provider down: %d %s", r.Status, r.Raw)
	}
	p.Down = false
}

// An existing account with the same verified email is never merged
// silently: the person signs in with the password and links from Security;
// afterwards Google signs that account in. Linking needs recent
// re-authentication; one Google account links to one Montra account; unlink
// needs a remaining password or passkey.
func TestGoogleLinkRequiredAndLinking(t *testing.T) {
	s, p := googleServer(t)
	addr := s.Register(t, "googlelink")
	web := s.NewClient("web")
	code, state := startGoogle(t, web, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-link-1", Email: addr, EmailVerified: true})
	r := callback(t, web, code, state).Expect(t, http.StatusOK)
	if r.Data()["status"] != "link_required" || r.Data()["provider_email"] != addr || r.Data()["user"] != nil {
		t.Fatalf("unlinked existing email: %s", r.Raw)
	}
	web.Do(t, http.MethodGet, "/auth/session", nil).Expect(t, http.StatusUnauthorized)
	// Sign-up intent with that email is also refused (no silent merge).
	code, state = startGoogle(t, web, p, signUpBody(), oidctest.Claims{Subject: "g-link-1", Email: addr, EmailVerified: true})
	if r := callback(t, web, code, state).Expect(t, http.StatusOK); r.Data()["status"] != "link_required" {
		t.Fatalf("sign-up with an existing email: %s", r.Raw)
	}

	// Link from Security (mobile client; the fresh sign-in counts as re-auth).
	phone, _ := s.Login(t, addr)
	s.Env.ExecWorker(t, `update user_sessions set last_reauth_at = now() - interval '1 hour'`)
	if r := phone.Do(t, http.MethodPost, "/me/identities/google/start", nil); r.ErrorCode() != "REAUTH_REQUIRED" {
		t.Fatalf("link start without re-auth: %d %s", r.Status, r.Raw)
	}
	phone.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	start := phone.Do(t, http.MethodPost, "/me/identities/google/start", nil).Expect(t, http.StatusOK).Data()
	code, state = p.Authorize(t, start["authorization_url"].(string), oidctest.Claims{Subject: "g-link-1", Email: addr, EmailVerified: true})
	// A browser cannot finish the app's flow (and the reverse).
	if r := callback(t, web, code, state); r.Status != http.StatusConflict {
		t.Fatalf("web finishing a mobile flow: %d %s", r.Status, r.Raw)
	}
	// The state was consumed by that attempt; start again.
	start = phone.Do(t, http.MethodPost, "/me/identities/google/start", nil).Expect(t, http.StatusOK).Data()
	code, state = p.Authorize(t, start["authorization_url"].(string), oidctest.Claims{Subject: "g-link-1", Email: addr, EmailVerified: true})
	r = callback(t, phone, code, state).Expect(t, http.StatusOK)
	if r.Data()["status"] != "linked" {
		t.Fatalf("link result: %s", r.Raw)
	}
	s.RunJobs(t)
	if n := notificationsOf(t, phone, "security", "security.sign_in_method_changed"); n != 1 {
		t.Fatalf("security alerts after linking: %d", n)
	}
	ids := phone.Do(t, http.MethodGet, "/me/identities", nil).Expect(t, http.StatusOK).List()
	if len(ids) != 1 {
		t.Fatalf("identities = %v", ids)
	}

	// Now Google signs this account in (mobile client gets tokens).
	phone2 := s.NewClient("android")
	code, state = startGoogle(t, phone2, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-link-1", Email: addr, EmailVerified: true})
	r = callback(t, phone2, code, state).Expect(t, http.StatusOK)
	if r.Data()["status"] != "authenticated" || r.Data()["access_token"] == nil || r.Data()["user"].(map[string]any)["email"] != addr {
		t.Fatalf("sign-in after linking: %s", r.Raw)
	}
	// A mobile client must present the state it started (no cookie, same rule).
	phone3 := s.NewClient("android")
	code, _ = startGoogle(t, phone3, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-link-1", Email: addr, EmailVerified: true})
	if r := callback(t, phone3, code, "not-the-state-0123456789"); r.Status != http.StatusGone {
		t.Fatalf("wrong state: %d %s", r.Status, r.Raw)
	}

	// Another account cannot link the same Google identity.
	other, _ := s.Login(t, s.Register(t, "googleother"))
	start = other.Do(t, http.MethodPost, "/me/identities/google/start", nil).Expect(t, http.StatusOK).Data()
	code, state = p.Authorize(t, start["authorization_url"].(string), oidctest.Claims{Subject: "g-link-1", Email: addr, EmailVerified: true})
	r = callback(t, other, code, state)
	if r.Status != http.StatusConflict || r.Body["error"].(map[string]any)["details"].([]any)[0].(map[string]any)["code"] != "identity_already_linked" {
		t.Fatalf("second link of the same identity: %d %s", r.Status, r.Raw)
	}

	// Unlink (password remains); then Google no longer signs the account in.
	phone.Do(t, http.MethodDelete, "/me/identities/google", nil).Expect(t, http.StatusOK)
	phone.Do(t, http.MethodDelete, "/me/identities/google", nil).Expect(t, http.StatusNotFound)
	code, state = startGoogle(t, phone2, p, map[string]any{"intent": "sign_in"}, oidctest.Claims{Subject: "g-link-1", Email: addr, EmailVerified: true})
	if r := callback(t, phone2, code, state).Expect(t, http.StatusOK); r.Data()["status"] != "link_required" {
		t.Fatalf("sign-in after unlinking: %s", r.Raw)
	}
	if n := securityEventCount(t, s, "google_unlinked"); n != 1 {
		t.Fatalf("google_unlinked events: %d", n)
	}
}

// A Google-created account has no password: password re-authentication is
// refused with guidance, and "Forgot password" sets a first password.
func TestGoogleAccountWithoutPassword(t *testing.T) {
	s, p := googleServer(t)
	web := s.NewClient("web")
	email := "pwless.google." + s.Register(t, "seed2")[5:]
	code, state := startGoogle(t, web, p, signUpBody(), oidctest.Claims{Subject: "g-pwless", Email: email, EmailVerified: true, Name: "Pw Less"})
	callback(t, web, code, state).Expect(t, http.StatusOK)
	if r := web.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": "Whatever-Pass-2026!"}); r.Status != http.StatusUnauthorized || r.ErrorCode() != "REAUTH_REQUIRED" {
		t.Fatalf("re-auth without a password: %d %s", r.Status, r.Raw)
	}
	// Password sign-in is impossible (generic error, no enumeration).
	if r := s.NewClient("android").Do(t, http.MethodPost, "/auth/login", map[string]any{"email": email, "password": apitest.Password}); r.Status != http.StatusUnauthorized {
		t.Fatalf("password login on a passwordless account: %d %s", r.Status, r.Raw)
	}
	// Forgot password sets the first password.
	s.NewClient("android").Do(t, http.MethodPost, "/auth/password/forgot", map[string]any{"email": email}).Expect(t, http.StatusAccepted)
	s.RunJobs(t)
	tok := s.Mail.LatestToken(t, email, "password_reset")
	s.NewClient("android").Do(t, http.MethodPost, "/auth/password/reset", map[string]any{"token": tok, "new_password": apitest.Password}).Expect(t, http.StatusOK)
	c, _ := s.Login(t, email)
	if me := c.Do(t, http.MethodGet, "/auth/session", nil).Expect(t, http.StatusOK).Data()["user"].(map[string]any); me["has_password"] != true {
		t.Fatalf("has_password after reset: %v", me)
	}
	// With a password in place, Google can be unlinked.
	c.Do(t, http.MethodDelete, "/me/identities/google", nil).Expect(t, http.StatusOK)
}
