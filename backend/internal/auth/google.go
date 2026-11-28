package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/crypto"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/store/db"
)

// Google sign-in (OIDC authorization code + PKCE, AUTH-014). Off unless
// AUTH_GOOGLE_CLIENT_ID/SECRET are set. Account rules: a Google identity
// signs in only an account it is linked to; an existing Montra account with
// the same verified email is never merged silently (the person signs in
// with their password once and links from Security); an unknown email
// creates an account from the sign-up page, with the usual consents.

const (
	providerGoogle   = "google"
	oauthStateTTL    = 10 * time.Minute
	cookieOAuthState = "montra_oauth"
	oauthCookiePath  = "/api/v1/auth/google"
)

// ProvidersDTO reports which optional sign-in methods this deployment offers.
type ProvidersDTO struct {
	Google   bool `json:"google" doc:"Continue with Google is available"`
	Passkeys bool `json:"passkeys" doc:"Passkey sign-in is available (always true)"`
}

// GoogleStart is the beginning of a Google sign-in, sign-up or link.
type GoogleStart struct {
	AuthorizationURL string    `json:"authorization_url" doc:"Open in the browser (web: navigate; mobile: system browser)"`
	State            string    `json:"state" doc:"Return it with the code; mobile clients compare it with the callback's state"`
	ExpiresAt        time.Time `json:"expires_at"`
}

// GoogleStartInput configures a Google sign-in or sign-up.
type GoogleStartInput struct {
	Intent         string // sign_in | sign_up
	LoginHint      string
	AcceptTerms    bool
	ConfirmAdult   bool
	TermsVersion   string
	PrivacyVersion string
	Locale         string
	Timezone       string
	Currency       string
	Country        string
}

// IdentityDTO is a linked external identity.
type IdentityDTO struct {
	Provider   string     `json:"provider" enum:"google"`
	Email      *string    `json:"email,omitempty" doc:"The email the provider reported when it was linked or last used"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// googleSignUpPayload is kept with the state row for the sign-up intent.
type googleSignUpPayload struct {
	TermsVersion   string  `json:"terms_version"`
	PrivacyVersion string  `json:"privacy_version"`
	Locale         string  `json:"locale"`
	Timezone       string  `json:"timezone"`
	Currency       string  `json:"currency"`
	Country        *string `json:"country,omitempty"`
	LoginHint      string  `json:"login_hint,omitempty"`
}

var errGoogleOff = apperr.New(apperr.CodeNotFound, http.StatusNotFound, "Google sign-in is not available here.")

var errGoogleRejected = apperr.New(apperr.CodeUnauthenticated, http.StatusUnauthorized, "Google did not confirm this sign-in. Try again.")

var errOAuthExpired = apperr.New(apperr.CodeGone, http.StatusGone, "This Google sign-in attempt has expired or was already used. Start again.")

// Providers lists the enabled optional sign-in methods.
func (s *Service) Providers() ProvidersDTO {
	return ProvidersDTO{Google: s.Google != nil, Passkeys: true}
}

func (s *Service) googleRedirectURI() string { return s.webLink("/auth/google/callback") }

// oauthCookie binds a web browser to the flow it started (login-CSRF
// protection); mobile clients keep the state in memory instead.
func (s *Service) oauthCookie(state string, ttl time.Duration) []http.Cookie {
	//nolint:gosec // Secure comes from config; validation forces it true outside development
	return []http.Cookie{{Name: cookieOAuthState, Value: state, Path: oauthCookiePath, Domain: s.Cfg.Auth.CookieDomain,
		HttpOnly: true, Secure: s.Cfg.Auth.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds())}}
}

func (s *Service) clearOAuthCookie() []http.Cookie {
	//nolint:gosec // expiring cookie; Secure comes from config
	return []http.Cookie{{Name: cookieOAuthState, Value: "", Path: oauthCookiePath, Domain: s.Cfg.Auth.CookieDomain,
		HttpOnly: true, Secure: s.Cfg.Auth.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: -1}}
}

// StartGoogle begins a sign-in or sign-up with Google. For sign_up the
// consents are validated now (like POST /auth/register) and applied when
// the account is created at the callback.
func (s *Service) StartGoogle(ctx context.Context, in GoogleStartInput) (*GoogleStart, error) {
	if s.Google == nil {
		return nil, errGoogleOff
	}
	payload := googleSignUpPayload{}
	switch in.Intent {
	case "sign_in":
	case "sign_up":
		if !s.Cfg.Auth.AllowRegistration {
			return nil, apperr.Forbidden()
		}
		if !in.AcceptTerms {
			return nil, apperr.FieldError("body.accept_terms", "You must accept the terms and privacy policy.")
		}
		if in.TermsVersion != TermsVersion || in.PrivacyVersion != PrivacyVersion {
			return nil, apperr.FieldError("body.terms_version", "The terms have been updated. Reload and review them before continuing.")
		}
		if !in.ConfirmAdult {
			return nil, apperr.FieldError("body.confirm_adult", fmt.Sprintf("You must be at least %d years old to use Montra.", s.Cfg.Auth.MinimumAgeYears))
		}
		locale, tz, cur, country, err := s.validateLocaleSettings(in.Locale, in.Timezone, in.Currency, in.Country)
		if err != nil {
			return nil, err
		}
		payload = googleSignUpPayload{TermsVersion: in.TermsVersion, PrivacyVersion: in.PrivacyVersion, Locale: locale, Timezone: tz, Currency: cur, Country: country}
	default:
		return nil, apperr.FieldError("body.intent", "intent must be sign_in or sign_up.")
	}
	if h := strings.TrimSpace(in.LoginHint); h != "" {
		if _, _, err := NormalizeEmail(h); err == nil {
			payload.LoginHint = h
		}
	}
	return s.startGoogleFlow(ctx, in.Intent, nil, payload)
}

// StartGoogleLink begins linking a Google identity to the signed-in
// account (the route requires recent re-authentication).
func (s *Service) StartGoogleLink(ctx context.Context) (*GoogleStart, error) {
	if s.Google == nil {
		return nil, errGoogleOff
	}
	p, err := identity.Require(ctx)
	if err != nil {
		return nil, err
	}
	return s.startGoogleFlow(ctx, "link", &p.UserID, googleSignUpPayload{})
}

func (s *Service) startGoogleFlow(ctx context.Context, intent string, userID *uuid.UUID, payload googleSignUpPayload) (*GoogleStart, error) {
	state := crypto.MustRandomToken(32)
	nonce := crypto.MustRandomToken(32)
	verifier := crypto.MustRandomToken(48) // 64 base64url characters: a valid PKCE verifier
	stateHash := crypto.HashToken(state)
	ct, kid, err := s.Keyring.Encrypt([]byte(verifier), stateHash)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	redirect := s.googleRedirectURI()
	authURL, err := s.Google.authorizationURL(ctx, redirect, state, nonce, verifier, payload.LoginHint)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(payload)
	expires := s.Now().Add(oauthStateTTL)
	insert := func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into oauth_states (provider, intent, state_hash, nonce_hash, code_verifier_ciphertext, key_id, user_id,
			client_kind, redirect_uri, payload, expires_at) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			providerGoogle, intent, stateHash, crypto.HashToken(nonce), ct, kid, userID, httpx.Client(ctx).Kind, redirect, body, expires)
		return err
	}
	if userID != nil {
		err = s.DB.WithUserTx(ctx, *userID, insert)
	} else {
		err = s.DB.WithAnonTx(ctx, insert)
	}
	if err != nil {
		return nil, database.MapError(err)
	}
	s.metric("google_started")
	return &GoogleStart{AuthorizationURL: authURL, State: state, ExpiresAt: expires}, nil
}

type oauthStateRow struct {
	ID          uuid.UUID
	Intent      string
	NonceHash   []byte
	Verifier    []byte
	KeyID       string
	UserID      *uuid.UUID
	ClientKind  string
	RedirectURI string
	Payload     []byte
}

func (s *Service) consumeOAuthState(ctx context.Context, state string) (*oauthStateRow, error) {
	if state == "" || len(state) > 128 {
		return nil, errOAuthExpired
	}
	var r oauthStateRow
	err := s.DB.WithAnonTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `update oauth_states set consumed_at = now()
			where state_hash = $1 and provider = $2 and consumed_at is null and expires_at > now()
			returning id, intent, nonce_hash, code_verifier_ciphertext, key_id, user_id, client_kind, redirect_uri, payload`,
			crypto.HashToken(state), providerGoogle).
			Scan(&r.ID, &r.Intent, &r.NonceHash, &r.Verifier, &r.KeyID, &r.UserID, &r.ClientKind, &r.RedirectURI, &r.Payload)
	})
	if database.IsNoRows(err) {
		return nil, errOAuthExpired
	}
	if err != nil {
		return nil, database.MapError(err)
	}
	return &r, nil
}

func isWebKind(k string) bool { return k == "web" }

// CompleteGoogle finishes a Google flow with the authorization code. The
// state must be the one this client started (web: also present in the
// HttpOnly cookie set by the start call) and the ID token must carry the
// nonce bound to it.
func (s *Service) CompleteGoogle(ctx context.Context, code, state, cookieState, deviceName string) (*AuthResult, *issued, error) {
	if s.Google == nil {
		return nil, nil, errGoogleOff
	}
	if strings.TrimSpace(code) == "" {
		return nil, nil, apperr.FieldError("body.code", "The authorization code is missing.")
	}
	row, err := s.consumeOAuthState(ctx, state)
	if err != nil {
		return nil, nil, err
	}
	kind := httpx.Client(ctx).Kind
	if isWebKind(row.ClientKind) != isWebKind(kind) {
		// Started in the app but finished in a browser (or the reverse):
		// the browser page tells the person to finish in the app.
		return nil, nil, apperr.ConflictCode("oauth_client_mismatch",
			"This sign-in was started in the Montra app. Finish it there by opening the link in the app.", nil)
	}
	if isWebKind(kind) && !crypto.ConstantTimeEqual(cookieState, state) {
		_ = s.DB.WithAnonTx(ctx, func(tx pgx.Tx) error {
			return audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: row.UserID, Type: "oauth_state_mismatch", Severity: "warning"})
		})
		return nil, nil, errOAuthExpired
	}
	verifier, err := s.Keyring.Decrypt(row.Verifier, row.KeyID, crypto.HashToken(state))
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	// The nonce is stored hashed; the ID token must carry the preimage. The
	// client never sees the nonce, so verify by hashing the claim instead.
	claims, err := s.Google.exchangeWithNonceHash(ctx, code, string(verifier), row.RedirectURI, row.NonceHash)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) {
			return nil, nil, err // provider unavailable
		}
		s.metric("google_rejected")
		_ = s.DB.WithAnonTx(ctx, func(tx pgx.Tx) error {
			return audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: row.UserID, Type: "oauth_token_rejected", Severity: "warning",
				Details: map[string]any{"reason": err.Error()}})
		})
		return nil, nil, errGoogleRejected.WithCause(err)
	}
	if !claims.EmailVerified {
		return nil, nil, apperr.Rule("provider_email_unverified", "Google has not verified the email address of this Google account. Verify it with Google or sign in another way.", nil)
	}
	display, normalized, err := NormalizeEmail(claims.Email)
	if err != nil {
		return nil, nil, apperr.Rule("provider_email_unverified", "Google did not report a usable email address for this account.", nil)
	}
	if row.Intent == "link" {
		res, err := s.linkGoogle(ctx, row, claims.Subject, display)
		return res, nil, err
	}

	ident, err := s.lookupIdentity(ctx, claims.Subject)
	if err != nil {
		return nil, nil, err
	}
	if ident != nil {
		return s.signInWithIdentity(ctx, ident, display, deviceName)
	}
	existing, err := lookupLogin(ctx, s.DB.Pool, normalized)
	if err != nil {
		return nil, nil, err
	}
	if existing != nil && existing.Status != "deleted" {
		// Never merge silently: the owner proves the password once, then
		// links Google from Security.
		s.metric("google_link_required")
		_ = s.DB.WithUserTx(ctx, existing.UserID, func(tx pgx.Tx) error {
			return audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &existing.UserID, Type: "google_sign_in_unlinked_email"})
		})
		return &AuthResult{Status: "link_required", ProviderEmail: display}, nil, nil
	}
	if row.Intent != "sign_up" {
		return &AuthResult{Status: "registration_required", ProviderEmail: display}, nil, nil
	}
	var payload googleSignUpPayload
	if err := json.Unmarshal(row.Payload, &payload); err != nil || payload.TermsVersion == "" {
		return nil, nil, errOAuthExpired
	}
	userID, err := s.createGoogleAccount(ctx, claims.Subject, display, normalized, claims.Name, payload, row.ClientKind)
	if err != nil {
		if database.IsUniqueViolation(err, "users_email_normalized_key") || database.IsUniqueViolation(err, "user_identities_provider_subject_key") {
			return &AuthResult{Status: "link_required", ProviderEmail: display}, nil, nil
		}
		return nil, nil, database.MapError(err)
	}
	s.metric("registered")
	s.metric("google_registered")
	return s.completeLogin(ctx, userID, deviceName, false)
}

type identityLookup struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	UserStatus  string
	LockedUntil *time.Time
}

func (s *Service) lookupIdentity(ctx context.Context, subject string) (*identityLookup, error) {
	var r identityLookup
	err := s.DB.Pool.QueryRow(ctx, `select identity_id, user_id, user_status, locked_until from montra.auth_lookup_identity($1, $2)`, providerGoogle, subject).
		Scan(&r.ID, &r.UserID, &r.UserStatus, &r.LockedUntil)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, database.MapError(err)
	}
	return &r, nil
}

func (s *Service) signInWithIdentity(ctx context.Context, ident *identityLookup, email, deviceName string) (*AuthResult, *issued, error) {
	switch {
	case ident.UserStatus == "deleted" || ident.UserStatus == "pending_deletion":
		return nil, nil, errGoogleRejected
	case ident.UserStatus == "locked" || (ident.LockedUntil != nil && ident.LockedUntil.After(s.Now())):
		return nil, nil, apperr.New(apperr.CodeAccountLocked, http.StatusForbidden, "This account is locked. Contact support to restore access.")
	}
	mfa := false
	err := s.DB.WithUserTx(ctx, ident.UserID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update user_identities set last_used_at = now(), email = $1, email_verified = true where id = $2 and user_id = $3`,
			email, ident.ID, ident.UserID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `select exists (select 1 from mfa_factors where user_id = $1 and status = 'active')`, ident.UserID).Scan(&mfa); err != nil {
			return err
		}
		return audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &ident.UserID, Type: "google_sign_in"})
	})
	if err != nil {
		return nil, nil, database.MapError(err)
	}
	s.metric("google_sign_in")
	return s.primaryAuthenticated(ctx, ident.UserID, mfa, deviceName)
}

func (s *Service) linkGoogle(ctx context.Context, row *oauthStateRow, subject, email string) (*AuthResult, error) {
	p, err := identity.Require(ctx)
	if err != nil {
		return nil, err
	}
	if row.UserID == nil || *row.UserID != p.UserID {
		return nil, errOAuthExpired
	}
	other, err := s.lookupIdentity(ctx, subject)
	if err != nil {
		return nil, err
	}
	if other != nil && other.UserID != p.UserID {
		return nil, apperr.ConflictCode("identity_already_linked", "This Google account is already linked to another Montra account.", nil)
	}
	err = s.DB.WithUserTx(ctx, p.UserID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into user_identities (user_id, provider, subject, email, email_verified, last_used_at)
			values ($1, $2, $3, $4, true, now())
			on conflict (user_id, provider) do update set subject = excluded.subject, email = excluded.email, email_verified = true, last_used_at = now()`,
			p.UserID, providerGoogle, subject, email); err != nil {
			return err
		}
		if err := audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &p.UserID, Type: "google_linked", Severity: "warning", SessionID: &p.SessionID}); err != nil {
			return err
		}
		_, _, err := jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobSendSecurityEmail, UserID: &p.UserID,
			Payload: map[string]string{"template": "sign_in_method_changed", "state": "google_linked"}})
		return err
	})
	if database.IsUniqueViolation(err, "user_identities_provider_subject_key") {
		return nil, apperr.ConflictCode("identity_already_linked", "This Google account is already linked to another Montra account.", nil)
	}
	if err != nil {
		return nil, database.MapError(err)
	}
	s.metric("google_linked")
	return &AuthResult{Status: "linked", ProviderEmail: email}, nil
}

// createGoogleAccount creates a verified account without a password from a
// sign-up started on the sign-up page (consents validated at start).
func (s *Service) createGoogleAccount(ctx context.Context, subject, email, normalized, name string, p googleSignUpPayload, clientKind string) (uuid.UUID, error) {
	display := strings.Join(strings.Fields(name), " ")
	if display == "" {
		display, _, _ = strings.Cut(email, "@")
	}
	display = truncate(display, 80)
	userID := uuid.New()
	err := s.DB.WithUserTx(ctx, userID, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.InsertUser(ctx, db.InsertUserParams{ID: userID, Email: email, EmailNormalized: normalized, ConfirmedAdult: true}); err != nil {
			return err
		}
		if err := q.MarkEmailVerified(ctx, userID); err != nil { // Google verified the address
			return err
		}
		if err := q.InsertProfile(ctx, db.InsertProfileParams{UserID: userID, DisplayName: display}); err != nil {
			return err
		}
		if err := q.InsertPreferences(ctx, db.InsertPreferencesParams{UserID: userID, Locale: p.Locale, Timezone: p.Timezone, BaseCurrency: p.Currency, Country: p.Country}); err != nil {
			return err
		}
		for _, c := range []struct{ t, v string }{{"terms", p.TermsVersion}, {"privacy_policy", p.PrivacyVersion}} {
			if err := q.InsertConsent(ctx, db.InsertConsentParams{UserID: userID, ConsentType: c.t, Version: c.v, ClientKind: &clientKind}); err != nil {
				return err
			}
		}
		for _, init := range s.Initializer {
			if err := init(ctx, tx, userID, p.Locale); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `insert into user_identities (user_id, provider, subject, email, email_verified, last_used_at) values ($1,$2,$3,$4,true,now())`,
			userID, providerGoogle, subject, email); err != nil {
			return err
		}
		return audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &userID, Type: "account_registered", Details: map[string]any{"method": "google"}})
	})
	return userID, err
}

// ListIdentities lists the current user's linked identities.
func (s *Service) ListIdentities(ctx context.Context) ([]IdentityDTO, error) {
	p, err := identity.Require(ctx)
	if err != nil {
		return nil, err
	}
	out := []IdentityDTO{}
	err = s.DB.WithUserReadTx(ctx, p.UserID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select provider, email, created_at, last_used_at from user_identities where user_id = $1 order by created_at`, p.UserID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d IdentityDTO
			if err := rows.Scan(&d.Provider, &d.Email, &d.CreatedAt, &d.LastUsedAt); err != nil {
				return err
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}

// UnlinkIdentity removes a linked identity; a password or a passkey must
// remain so the account can still sign in.
func (s *Service) UnlinkIdentity(ctx context.Context, provider string) error {
	p, err := identity.Require(ctx)
	if err != nil {
		return err
	}
	if provider != providerGoogle {
		return apperr.NotFound("identity")
	}
	return database.MapError(s.DB.WithUserTx(ctx, p.UserID, func(tx pgx.Tx) error {
		methods, err := s.signInMethods(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		if !methods.google {
			return apperr.NotFound("identity")
		}
		if !methods.password && methods.passkeys == 0 {
			return apperr.ConflictCode("last_sign_in_method", "Google is the only way to sign in to this account. Set a password or add a passkey first.", nil)
		}
		if _, err := tx.Exec(ctx, `delete from user_identities where user_id = $1 and provider = $2`, p.UserID, provider); err != nil {
			return err
		}
		if err := audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &p.UserID, Type: "google_unlinked", Severity: "warning", SessionID: &p.SessionID}); err != nil {
			return err
		}
		_, _, err = jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobSendSecurityEmail, UserID: &p.UserID,
			Payload: map[string]string{"template": "sign_in_method_changed", "state": "google_unlinked"}})
		return err
	}))
}
