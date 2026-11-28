package api_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/app"
	"montra/backend/internal/auth/passkeytest"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/testutil/apitest"
)

// The test API's web app is http://localhost:5173, so the relying party id is
// "localhost" and that origin is the only accepted one.
func testAuthenticator() *passkeytest.Authenticator {
	return passkeytest.New("localhost", "http://localhost:5173")
}

func optionsOf(t *testing.T, r *apitest.Response) (string, map[string]any) {
	t.Helper()
	d := r.Data()
	id, _ := d["challenge_id"].(string)
	opts, _ := d["options"].(map[string]any)
	if id == "" || opts == nil {
		t.Fatalf("no challenge in %s", r.Raw)
	}
	return id, opts
}

func registerPasskey(t *testing.T, c *apitest.Client, auth *passkeytest.Authenticator, nickname string) map[string]any {
	t.Helper()
	id, opts := optionsOf(t, c.Do(t, http.MethodPost, "/me/passkeys/registration-options", nil).Expect(t, http.StatusOK))
	answer, err := auth.Create(opts)
	if err != nil {
		t.Fatal(err)
	}
	return c.Do(t, http.MethodPost, "/me/passkeys", map[string]any{"challenge_id": id, "credential": answer, "nickname": nickname}).
		Expect(t, http.StatusCreated).Data()
}

func passkeySignIn(t *testing.T, c *apitest.Client, auth *passkeytest.Authenticator, email string) *apitest.Response {
	t.Helper()
	body := map[string]any{}
	if email != "" {
		body["email"] = email
	}
	id, opts := optionsOf(t, c.Do(t, http.MethodPost, "/auth/passkey/options", body).Expect(t, http.StatusOK))
	answer, err := auth.Get(opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c.Do(t, http.MethodPost, "/auth/passkey", map[string]any{"challenge_id": id, "credential": answer, "device_name": "Test phone"})
}

// userCount reads one integer as the account (the worker role has no access
// to passkeys).
func userCount(t *testing.T, s *apitest.Server, uid uuid.UUID, q string, args ...any) int {
	t.Helper()
	var n int
	ctx := context.Background()
	if err := s.Env.App.WithUserTx(ctx, uid, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q, args...).Scan(&n) }); err != nil {
		t.Fatal(err)
	}
	return n
}

func securityEventCount(t *testing.T, s *apitest.Server, eventType string) int {
	t.Helper()
	return workerCount(t, s, `select count(*) from security_events where event_type = $1`, eventType)
}

// Registration (recent re-authentication), listing, renaming, discoverable
// sign-in without an email, the email hint, replay refusal, sign-count
// regression, ownership and removal.
func TestPasskeyRegistrationAndSignIn(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "passkey")
	c, _ := s.Login(t, addr)
	auth := testAuthenticator()

	// Registration needs a recent re-authentication (the fresh sign-in counts).
	s.Env.ExecWorker(t, `update user_sessions set last_reauth_at = now() - interval '1 hour'`)
	if r := c.Do(t, http.MethodPost, "/me/passkeys/registration-options", nil); r.Status != http.StatusUnauthorized || r.ErrorCode() != "REAUTH_REQUIRED" {
		t.Fatalf("registration must require re-authentication: %d %s", r.Status, r.Raw)
	}
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)

	id, opts := optionsOf(t, c.Do(t, http.MethodPost, "/me/passkeys/registration-options", nil).Expect(t, http.StatusOK))
	if rp, _ := opts["rp"].(map[string]any); rp["id"] != "localhost" {
		t.Fatalf("rp = %v", rp)
	}
	if sel, _ := opts["authenticatorSelection"].(map[string]any); sel["residentKey"] != "preferred" || sel["userVerification"] != "preferred" {
		t.Fatalf("authenticatorSelection = %v", sel)
	}
	answer, err := auth.Create(opts)
	if err != nil {
		t.Fatal(err)
	}
	c.Do(t, http.MethodPost, "/me/passkeys", map[string]any{"challenge_id": id, "credential": answer, "nickname": "   "}).Expect(t, http.StatusUnprocessableEntity)
	created := c.Do(t, http.MethodPost, "/me/passkeys", map[string]any{"challenge_id": id, "credential": answer, "nickname": " Work  laptop "}).
		Expect(t, http.StatusCreated).Data()
	if created["nickname"] != "Work laptop" || created["backup_eligible"] != false {
		t.Fatalf("created = %v", created)
	}
	// The challenge is single use: the same answer again is refused.
	if r := c.Do(t, http.MethodPost, "/me/passkeys", map[string]any{"challenge_id": id, "credential": answer, "nickname": "Again"}); r.Status != http.StatusUnauthorized || r.ErrorCode() != "MFA_CHALLENGE_EXPIRED" {
		t.Fatalf("replayed registration: %d %s", r.Status, r.Raw)
	}
	s.RunJobs(t)
	if n := notificationsOf(t, c, "security", "security.sign_in_method_changed"); n != 1 {
		t.Fatalf("security alerts after adding a passkey: %d", n)
	}
	if n := securityEventCount(t, s, "passkey_registered"); n != 1 {
		t.Fatalf("passkey_registered events: %d", n)
	}

	me := c.Do(t, http.MethodGet, "/auth/session", nil).Expect(t, http.StatusOK).Data()["user"].(map[string]any)
	if me["passkey_count"] != float64(1) || me["has_password"] != true {
		t.Fatalf("account summary: %v", me)
	}
	list := c.Do(t, http.MethodGet, "/me/passkeys", nil).Expect(t, http.StatusOK).List()
	if len(list) != 1 {
		t.Fatalf("passkeys listed: %d", len(list))
	}
	pkID := created["id"].(string)
	renamed := c.Do(t, http.MethodPatch, "/me/passkeys/"+pkID, map[string]any{"nickname": "Laptop"}).Expect(t, http.StatusOK).Data()
	if renamed["nickname"] != "Laptop" {
		t.Fatalf("renamed = %v", renamed)
	}

	// Another user can neither see, rename nor remove it (404, not 403).
	other, _ := s.Login(t, s.Register(t, "pkother"))
	if got := other.Do(t, http.MethodGet, "/me/passkeys", nil).Expect(t, http.StatusOK).List(); len(got) != 0 {
		t.Fatalf("another user sees %d passkeys", len(got))
	}
	other.Do(t, http.MethodPatch, "/me/passkeys/"+pkID, map[string]any{"nickname": "Mine"}).Expect(t, http.StatusNotFound)
	other.Do(t, http.MethodDelete, "/me/passkeys/"+pkID, nil).Expect(t, http.StatusNotFound)
	if got := c.Do(t, http.MethodGet, "/me/passkeys", nil).Expect(t, http.StatusOK).List(); len(got) != 1 {
		t.Fatal("passkey was removed by another user")
	}

	// Discoverable sign-in: no email, a fresh client; the session is MFA-verified.
	phone := s.NewClient("android")
	r := passkeySignIn(t, phone, auth, "").Expect(t, http.StatusOK)
	if r.Data()["status"] != "authenticated" || r.Data()["access_token"] == nil {
		t.Fatalf("passkey sign-in: %s", r.Raw)
	}
	phone.Bearer = r.Data()["access_token"].(string)
	sess := phone.Do(t, http.MethodGet, "/auth/session", nil).Expect(t, http.StatusOK).Data()
	if sess["session"].(map[string]any)["mfa_verified"] != true {
		t.Fatalf("passkey session must count as MFA verified: %v", sess["session"])
	}
	if n := securityEventCount(t, s, "passkey_sign_in"); n != 1 {
		t.Fatalf("passkey_sign_in events: %d", n)
	}
	used := c.Do(t, http.MethodGet, "/me/passkeys", nil).Expect(t, http.StatusOK).List()[0].(map[string]any)
	if used["last_used_at"] == nil {
		t.Fatal("last_used_at not recorded")
	}

	// Replay of a sign-in answer: the challenge is gone.
	id, opts = optionsOf(t, s.NewClient("android").Do(t, http.MethodPost, "/auth/passkey/options", nil).Expect(t, http.StatusOK))
	answer, _ = auth.Get(opts, nil)
	replay := s.NewClient("android")
	replay.Do(t, http.MethodPost, "/auth/passkey", map[string]any{"challenge_id": id, "credential": answer}).Expect(t, http.StatusOK)
	if r := replay.Do(t, http.MethodPost, "/auth/passkey", map[string]any{"challenge_id": id, "credential": answer}); r.Status != http.StatusUnauthorized || r.ErrorCode() != "MFA_CHALLENGE_EXPIRED" {
		t.Fatalf("replayed assertion: %d %s", r.Status, r.Raw)
	}

	// Email hint: the options list that account's passkeys only.
	_, hinted := optionsOf(t, s.NewClient("android").Do(t, http.MethodPost, "/auth/passkey/options", map[string]any{"email": addr}).Expect(t, http.StatusOK))
	if allow, _ := hinted["allowCredentials"].([]any); len(allow) != 1 {
		t.Fatalf("allowCredentials with hint = %v", hinted["allowCredentials"])
	}
	_, unknown := optionsOf(t, s.NewClient("android").Do(t, http.MethodPost, "/auth/passkey/options", map[string]any{"email": "nobody.here@example.com"}).Expect(t, http.StatusOK))
	if _, has := unknown["allowCredentials"]; has {
		t.Fatalf("unknown email must get the same discoverable options: %v", unknown)
	}

	// Sign-count regression (a cloned authenticator): refused and recorded.
	uid := userID(t, s, addr)
	stored := userCount(t, s, uid, `select sign_count from webauthn_credentials where id = $1`, pkID)
	auth.Credentials()[0].SignCount = 0
	if r := passkeySignIn(t, s.NewClient("android"), auth, ""); r.Status != http.StatusUnauthorized || r.ErrorCode() != "UNAUTHENTICATED" {
		t.Fatalf("regressed counter accepted: %d %s", r.Status, r.Raw)
	}
	if n := securityEventCount(t, s, "passkey_sign_count_regression"); n != 1 {
		t.Fatalf("regression events: %d", n)
	}
	if after := userCount(t, s, uid, `select sign_count from webauthn_credentials where id = $1`, pkID); after != stored {
		t.Fatalf("stored counter changed on a refused assertion: %d -> %d", stored, after)
	}
	// Back in step, the key works again.
	auth.Credentials()[0].SignCount = uint32(stored) //nolint:gosec // test value
	passkeySignIn(t, s.NewClient("android"), auth, "").Expect(t, http.StatusOK)

	// A response for another origin is refused.
	auth.Origin = "https://evil.example"
	if r := passkeySignIn(t, s.NewClient("android"), auth, ""); r.Status != http.StatusUnauthorized {
		t.Fatalf("foreign origin accepted: %d %s", r.Status, r.Raw)
	}
	auth.Origin = "http://localhost:5173"

	// Removal needs recent re-authentication, then the passkey is gone.
	s.Env.ExecWorker(t, `update user_sessions set last_reauth_at = now() - interval '1 hour'`)
	if r := c.Do(t, http.MethodDelete, "/me/passkeys/"+pkID, nil); r.ErrorCode() != "REAUTH_REQUIRED" {
		t.Fatalf("delete without re-auth: %d %s", r.Status, r.Raw)
	}
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"password": apitest.Password}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodDelete, "/me/passkeys/"+pkID, nil).Expect(t, http.StatusOK)
	c.Do(t, http.MethodDelete, "/me/passkeys/"+pkID, nil).Expect(t, http.StatusNotFound)
	if got := c.Do(t, http.MethodGet, "/me/passkeys", nil).Expect(t, http.StatusOK).List(); len(got) != 0 {
		t.Fatalf("passkeys after delete: %d", len(got))
	}
	if r := passkeySignIn(t, s.NewClient("android"), auth, ""); r.Status != http.StatusUnauthorized {
		t.Fatalf("removed passkey still signs in: %d %s", r.Status, r.Raw)
	}
}

// A passkey sign-in skips the TOTP step for an account with two-step
// verification on (the passkey is phishing-resistant and user-verified),
// while password sign-in still asks for a code.
func TestPasskeySignInSatisfiesMFA(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "pkmfa")
	c, _ := s.Login(t, addr)
	auth := testAuthenticator()
	registerPasskey(t, c, auth, "Phone")
	setup := c.Do(t, http.MethodPost, "/me/mfa/totp/setup", nil).Expect(t, http.StatusOK).Data()
	c.Do(t, http.MethodPost, "/me/mfa/totp/activate", map[string]any{"code": totpCode(t, setup["secret"].(string), time.Now())}).Expect(t, http.StatusOK)

	pw := s.NewClient("android").Do(t, http.MethodPost, "/auth/login", map[string]any{"email": addr, "password": apitest.Password}).Expect(t, http.StatusOK)
	if pw.Data()["status"] != "mfa_required" {
		t.Fatalf("password sign-in should need the second step: %s", pw.Raw)
	}
	r := passkeySignIn(t, s.NewClient("android"), auth, "").Expect(t, http.StatusOK)
	if r.Data()["status"] != "authenticated" {
		t.Fatalf("passkey sign-in with MFA on: %s", r.Raw)
	}
	if r.Data()["session"].(map[string]any)["mfa_verified"] != true {
		t.Fatalf("session not MFA verified: %s", r.Raw)
	}
}

// Re-authentication with a passkey: a signed-in session asks for options
// (bound to its account), answers, and the sensitive action is allowed; the
// challenge of one session cannot be answered by another account.
func TestPasskeyReauthentication(t *testing.T) {
	s := apitest.New(t, nil)
	addr := s.Register(t, "pkreauth")
	c, _ := s.Login(t, addr)
	auth := testAuthenticator()
	registerPasskey(t, c, auth, "Phone")
	s.Env.ExecWorker(t, `update user_sessions set last_reauth_at = now() - interval '1 hour'`)
	if r := c.Do(t, http.MethodPost, "/me/mfa/totp/setup", nil); r.ErrorCode() != "REAUTH_REQUIRED" {
		t.Fatalf("expected REAUTH_REQUIRED, got %d %s", r.Status, r.Raw)
	}
	// Options requested with a session are bound to it and list the account's passkeys.
	id, opts := optionsOf(t, c.Do(t, http.MethodPost, "/auth/passkey/options", nil).Expect(t, http.StatusOK))
	if allow, _ := opts["allowCredentials"].([]any); len(allow) != 1 {
		t.Fatalf("re-auth options must list the account's passkeys: %v", opts)
	}
	answer, err := auth.Get(opts, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Another account cannot use this challenge.
	other, _ := s.Login(t, s.Register(t, "pkreauth2"))
	if r := other.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"passkey": map[string]any{"challenge_id": id, "credential": answer}}); r.Status != http.StatusUnauthorized {
		t.Fatalf("foreign re-auth challenge accepted: %d %s", r.Status, r.Raw)
	}
	// The owner can (the challenge was consumed by the attempt above, so take a new one).
	id, opts = optionsOf(t, c.Do(t, http.MethodPost, "/auth/passkey/options", nil).Expect(t, http.StatusOK))
	answer, _ = auth.Get(opts, nil)
	c.Do(t, http.MethodPost, "/auth/reauthenticate", map[string]any{"passkey": map[string]any{"challenge_id": id, "credential": answer}}).Expect(t, http.StatusOK)
	c.Do(t, http.MethodPost, "/me/mfa/totp/setup", nil).Expect(t, http.StatusOK)
	if n := securityEventCount(t, s, "reauthenticated"); n == 0 {
		t.Fatal("re-authentication not recorded")
	}
	// A session without passkeys gets a clear answer when asking for re-auth options.
	if r := other.Do(t, http.MethodPost, "/auth/passkey/options", nil); r.Status != http.StatusConflict {
		t.Fatalf("options without passkeys: %d %s", r.Status, r.Raw)
	}
}

// Failed passkey sign-ins count against the network's throttle like
// password failures, and a ceremony cannot be driven past the limit.
func TestPasskeyFailuresAreThrottled(t *testing.T) {
	// Per-IP login throttle = 5 failures; the generic auth rate limit is relaxed so it is the throttle that answers.
	s := apitest.New(t, map[string]string{"AUTH_LOGIN_MAX_FAILURES": "1", "AUTH_DEV_RATE_PER_MINUTE": "600"})
	c := s.NewClient("android")
	for i := 0; i < 5; i++ {
		id, _ := optionsOf(t, c.Do(t, http.MethodPost, "/auth/passkey/options", nil).Expect(t, http.StatusOK))
		bogus := map[string]any{"id": "AAAA", "rawId": "AAAA", "type": "public-key", "response": map[string]any{"clientDataJSON": "e30", "authenticatorData": "AAAA", "signature": "AAAA"}}
		r := c.Do(t, http.MethodPost, "/auth/passkey", map[string]any{"challenge_id": id, "credential": bogus})
		if r.Status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d %s", i, r.Status, r.Raw)
		}
	}
	r := c.Do(t, http.MethodPost, "/auth/passkey/options", nil)
	if r.Status != http.StatusTooManyRequests || r.ErrorCode() != "LOGIN_THROTTLED" || r.Headers.Get("Retry-After") == "" {
		t.Fatalf("expected LOGIN_THROTTLED with Retry-After, got %d %s", r.Status, r.Raw)
	}
	// Other networks are unaffected.
	s.NewClient("android").Do(t, http.MethodPost, "/auth/passkey/options", nil).Expect(t, http.StatusOK)
}

// Expired ceremony and OAuth state rows are removed by the retention job;
// live ones stay.
func TestPasskeyChallengeRetention(t *testing.T) {
	s := apitest.New(t, nil)
	c := s.NewClient("android")
	c.Do(t, http.MethodPost, "/auth/passkey/options", nil).Expect(t, http.StatusOK)
	s.Env.ExecWorker(t, `insert into webauthn_challenges (token_hash, purpose, session_data, expires_at) values ('\x01', 'authentication', '{}', now() - interval '2 hours')`)
	s.Env.ExecWorker(t, `insert into oauth_states (provider, intent, state_hash, nonce_hash, code_verifier_ciphertext, key_id, redirect_uri, expires_at)
		values ('google', 'sign_in', '\x02', '\x03', '\x04', 'k', 'http://localhost/cb', now() - interval '2 hours')`)
	ctx := context.Background()
	if err := s.Env.Worker.WithSystemTx(ctx, func(tx pgx.Tx) error {
		_, _, err := jobs.Enqueue(ctx, tx, jobs.Spec{Type: app.JobRetentionCleanup, DedupeKey: fmt.Sprintf("retention:%d", time.Now().UnixNano())})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	s.RunJobs(t)
	if n := workerCount(t, s, `select count(*) from webauthn_challenges where token_hash = '\x01'`); n != 0 {
		t.Fatalf("expired challenge kept: %d", n)
	}
	if n := workerCount(t, s, `select count(*) from webauthn_challenges where expires_at > now()`); n == 0 {
		t.Fatal("live challenge removed")
	}
	if n := workerCount(t, s, `select count(*) from oauth_states where state_hash = '\x02'`); n != 0 {
		t.Fatalf("expired oauth state kept: %d", n)
	}
}
