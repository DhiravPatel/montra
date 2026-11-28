package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/crypto"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/jobs"
)

// Passkeys (WebAuthn, AUTH-014). The relying party is go-webauthn; Montra
// owns the ceremony state: every challenge is a single-use row in
// webauthn_challenges (5-minute TTL) identified by a random token the
// client returns with the authenticator's answer. Credentials live in
// webauthn_credentials (owner-only RLS); sign-in resolves a credential id
// before a user is known through the SECURITY DEFINER function
// auth_lookup_passkey, like the password flow resolves an email.

const (
	passkeyChallengeTTL = 5 * time.Minute
	maxPasskeysPerUser  = 10
	passkeyNicknameMax  = 60

	purposeRegistration     = "registration"
	purposeAuthentication   = "authentication"
	purposeReauthentication = "reauthentication"
)

// newWebAuthn builds the relying party from configuration. Web origins
// are matched with origin semantics; Android app origins
// (android:apk-key-hash:…) are opaque and matched exactly.
func newWebAuthn(a config.AuthConfig) (*webauthn.WebAuthn, error) {
	var origins, opaque []string
	for _, o := range a.PasskeyOrigins {
		if protocol.IsOpaqueOrigin(o) {
			opaque = append(opaque, o)
		} else {
			origins = append(origins, o)
		}
	}
	name := a.PasskeyRPName
	if name == "" {
		name = "Montra"
	}
	resident := false
	return webauthn.New(&webauthn.Config{
		RPID:            a.PasskeyRPID,
		RPDisplayName:   name,
		RPOrigins:       origins,
		RPOpaqueOrigins: opaque,
		// Passkeys: discoverable credentials preferred, user verification
		// preferred (a platform authenticator with biometrics or PIN when
		// available, never a hard requirement that would exclude roaming keys).
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementPreferred,
			RequireResidentKey: &resident,
			UserVerification:   protocol.VerificationPreferred,
		},
		// Attestation is not needed to trust a passkey for a consumer
		// account; asking for none keeps the ceremony private and fast.
		AttestationPreference: protocol.PreferNoAttestation,
		Timeouts: webauthn.TimeoutsConfig{
			Login:        webauthn.TimeoutConfig{Enforce: true, Timeout: passkeyChallengeTTL, TimeoutUVD: passkeyChallengeTTL},
			Registration: webauthn.TimeoutConfig{Enforce: true, Timeout: passkeyChallengeTTL, TimeoutUVD: passkeyChallengeTTL},
		},
	})
}

// ---------------------------------------------------------------------------
// DTOs
// ---------------------------------------------------------------------------

// PasskeyDTO describes a registered passkey (never the public key).
type PasskeyDTO struct {
	ID             uuid.UUID  `json:"id"`
	Nickname       string     `json:"nickname"`
	Transports     []string   `json:"transports" doc:"Authenticator transports reported at registration (internal, hybrid, usb, …)"`
	BackupEligible bool       `json:"backup_eligible" doc:"The passkey can sync between the person's devices"`
	AAGUID         *uuid.UUID `json:"aaguid,omitempty" doc:"Authenticator model identifier, when the authenticator reports one"`
	CreatedAt      time.Time  `json:"created_at"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
}

// PasskeyOptions starts a ceremony: the options for navigator.credentials
// (PublicKeyCredentialCreationOptions or PublicKeyCredentialRequestOptions
// in their JSON form, binary fields base64url) plus the challenge id the
// client returns with the authenticator's answer.
type PasskeyOptions struct {
	ChallengeID string         `json:"challenge_id" doc:"Opaque, single use, valid for 5 minutes"`
	Options     map[string]any `json:"options" doc:"PublicKeyCredential options JSON (base64url binary fields)"`
}

// PasskeyAssertionInput is the authenticator's answer to a sign-in or
// re-authentication challenge.
type PasskeyAssertionInput struct {
	ChallengeID string
	Credential  map[string]any
}

// ---------------------------------------------------------------------------
// Storage (hand-written SQL, RLS-scoped like the rest of the package)
// ---------------------------------------------------------------------------

type passkeyRow struct {
	ID              uuid.UUID
	UserID          uuid.UUID
	CredentialID    []byte
	PublicKey       []byte
	AttestationType string
	AAGUID          *uuid.UUID
	Transports      []string
	SignCount       int64
	BackupEligible  bool
	BackupState     bool
	UserVerified    bool
	Nickname        string
	CreatedAt       time.Time
	LastUsedAt      *time.Time
}

//nolint:gosec // column list, not a credential
const passkeyColumns = `id, user_id, credential_id, public_key, attestation_type, aaguid, transports, sign_count,
	backup_eligible, backup_state, user_verified, nickname, created_at, last_used_at`

func scanPasskeys(rows pgx.Rows) ([]passkeyRow, error) {
	defer rows.Close()
	var out []passkeyRow
	for rows.Next() {
		var r passkeyRow
		if err := rows.Scan(&r.ID, &r.UserID, &r.CredentialID, &r.PublicKey, &r.AttestationType, &r.AAGUID, &r.Transports, &r.SignCount,
			&r.BackupEligible, &r.BackupState, &r.UserVerified, &r.Nickname, &r.CreatedAt, &r.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func listPasskeys(ctx context.Context, q database.Querier, userID uuid.UUID) ([]passkeyRow, error) {
	rows, err := q.Query(ctx, `select `+passkeyColumns+` from webauthn_credentials where user_id = $1 order by created_at`, userID)
	if err != nil {
		return nil, err
	}
	return scanPasskeys(rows)
}

func (r passkeyRow) credential() webauthn.Credential {
	transports := make([]protocol.AuthenticatorTransport, 0, len(r.Transports))
	for _, t := range r.Transports {
		transports = append(transports, protocol.AuthenticatorTransport(t))
	}
	var aaguid []byte
	if r.AAGUID != nil {
		aaguid = r.AAGUID[:]
	}
	return webauthn.Credential{
		ID: r.CredentialID, PublicKey: r.PublicKey, AttestationType: r.AttestationType, Transport: transports,
		Flags:         webauthn.CredentialFlags{UserPresent: true, UserVerified: r.UserVerified, BackupEligible: r.BackupEligible, BackupState: r.BackupState},
		Authenticator: webauthn.Authenticator{AAGUID: aaguid, SignCount: uint32(r.SignCount)}, //nolint:gosec // stored from a uint32
	}
}

func (r passkeyRow) dto() PasskeyDTO {
	t := r.Transports
	if t == nil {
		t = []string{}
	}
	return PasskeyDTO{ID: r.ID, Nickname: r.Nickname, Transports: t, BackupEligible: r.BackupEligible, AAGUID: r.AAGUID,
		CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt}
}

// passkeyUser adapts an account to go-webauthn's User. The user handle is
// the account id (opaque, stable, no personal data).
type passkeyUser struct {
	id      uuid.UUID
	email   string
	display string
	creds   []webauthn.Credential
}

func (u passkeyUser) WebAuthnID() []byte                         { return u.id[:] }
func (u passkeyUser) WebAuthnName() string                       { return u.email }
func (u passkeyUser) WebAuthnDisplayName() string                { return u.display }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func (s *Service) loadPasskeyUser(ctx context.Context, q database.Querier, userID uuid.UUID) (*passkeyUser, []passkeyRow, error) {
	u := &passkeyUser{id: userID}
	if err := q.QueryRow(ctx, `select u.email, p.display_name from users u join profiles p on p.user_id = u.id where u.id = $1`, userID).
		Scan(&u.email, &u.display); err != nil {
		return nil, nil, err
	}
	rows, err := listPasskeys(ctx, q, userID)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows {
		u.creds = append(u.creds, r.credential())
	}
	return u, rows, nil
}

func (s *Service) storeChallenge(ctx context.Context, q database.Querier, userID *uuid.UUID, purpose string, session *webauthn.SessionData) (string, error) {
	data, err := json.Marshal(session)
	if err != nil {
		return "", err
	}
	token := crypto.MustRandomToken(32)
	_, err = q.Exec(ctx, `insert into webauthn_challenges (token_hash, user_id, purpose, session_data, client_kind, expires_at)
		values ($1, $2, $3, $4, $5, $6)`, crypto.HashToken(token), userID, purpose, data, httpx.Client(ctx).Kind, s.Now().Add(passkeyChallengeTTL))
	return token, err
}

type consumedChallenge struct {
	UserID  *uuid.UUID
	Session webauthn.SessionData
}

var errPasskeyChallengeExpired = apperr.New(apperr.CodeMFAChallengeExpired, http.StatusUnauthorized,
	"This passkey attempt has expired or was already used. Try again.")

// consumeChallenge marks a challenge used (single use) and returns its
// ceremony state. A missing, expired or used challenge is reported as
// expired, whoever asks.
func (s *Service) consumeChallenge(ctx context.Context, q database.Querier, challengeID, purpose string) (*consumedChallenge, error) {
	if challengeID == "" || len(challengeID) > 128 {
		return nil, errPasskeyChallengeExpired
	}
	var c consumedChallenge
	var raw []byte
	err := q.QueryRow(ctx, `update webauthn_challenges set consumed_at = now()
		where token_hash = $1 and purpose = $2 and consumed_at is null and expires_at > now()
		returning user_id, session_data`, crypto.HashToken(challengeID), purpose).Scan(&c.UserID, &raw)
	if database.IsNoRows(err) {
		return nil, errPasskeyChallengeExpired
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &c.Session); err != nil {
		return nil, err
	}
	return &c, nil
}

func marshalOptions(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func credentialJSON(credential map[string]any) ([]byte, error) {
	if len(credential) == 0 {
		return nil, apperr.FieldError("body.credential", "Send the passkey response from the browser.")
	}
	b, err := json.Marshal(credential)
	if err != nil {
		return nil, apperr.FieldError("body.credential", "The passkey response could not be read.")
	}
	if len(b) > 64<<10 {
		return nil, apperr.FieldError("body.credential", "The passkey response is too large.")
	}
	return b, nil
}

func normalizeNickname(n string) (string, error) {
	n = strings.Join(strings.Fields(n), " ")
	if n == "" || len([]rune(n)) > passkeyNicknameMax {
		return "", apperr.FieldError("body.nickname", fmt.Sprintf("Give the passkey a name of 1 to %d characters.", passkeyNicknameMax))
	}
	return n, nil
}

// ---------------------------------------------------------------------------
// Registration (signed in, recent re-authentication enforced by the route)
// ---------------------------------------------------------------------------

// BeginPasskeyRegistration issues creation options for the current user,
// excluding the passkeys already registered.
func (s *Service) BeginPasskeyRegistration(ctx context.Context) (*PasskeyOptions, error) {
	p, err := identity.Require(ctx)
	if err != nil {
		return nil, err
	}
	var out *PasskeyOptions
	err = s.DB.WithUserTx(ctx, p.UserID, func(tx pgx.Tx) error {
		user, rows, err := s.loadPasskeyUser(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		if len(rows) >= maxPasskeysPerUser {
			return apperr.ConflictCode("passkey_limit", fmt.Sprintf("You can register up to %d passkeys. Remove one first.", maxPasskeysPerUser), nil)
		}
		creation, session, err := s.WebAuthn.BeginRegistration(user,
			webauthn.WithExclusions(webauthn.Credentials(user.creds).CredentialDescriptors()),
			webauthn.WithExtensions(webauthn.WithExtensionCredProps()))
		if err != nil {
			return apperr.Internal(err)
		}
		token, err := s.storeChallenge(ctx, tx, &p.UserID, purposeRegistration, session)
		if err != nil {
			return err
		}
		opts, err := marshalOptions(creation.Response)
		if err != nil {
			return err
		}
		out = &PasskeyOptions{ChallengeID: token, Options: opts}
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	s.metric("passkey_registration_started")
	return out, nil
}

// FinishPasskeyRegistration verifies the attestation for a registration
// challenge of the current user and stores the credential.
func (s *Service) FinishPasskeyRegistration(ctx context.Context, challengeID string, credential map[string]any, nickname string) (*PasskeyDTO, error) {
	p, err := identity.Require(ctx)
	if err != nil {
		return nil, err
	}
	nickname, err = normalizeNickname(nickname)
	if err != nil {
		return nil, err
	}
	raw, err := credentialJSON(credential)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(raw)
	if err != nil {
		return nil, apperr.FieldError("body.credential", "The passkey response could not be read.").WithCause(err)
	}
	var out *PasskeyDTO
	err = s.DB.WithUserTx(ctx, p.UserID, func(tx pgx.Tx) error {
		ch, err := s.consumeChallenge(ctx, tx, challengeID, purposeRegistration)
		if err != nil {
			return err
		}
		if ch.UserID == nil || *ch.UserID != p.UserID {
			return errPasskeyChallengeExpired
		}
		user, _, err := s.loadPasskeyUser(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		cred, err := s.WebAuthn.CreateCredential(user, ch.Session, parsed)
		if err != nil {
			slog.InfoContext(ctx, "passkey registration rejected", slog.String("reason", protocolErrorInfo(err)))
			_ = audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &p.UserID, Type: "passkey_registration_failed", Severity: "warning", SessionID: &p.SessionID})
			return apperr.FieldError("body.credential", "The passkey could not be verified. Try again.").WithCause(err)
		}
		row := passkeyRow{Nickname: nickname}
		var aaguid *uuid.UUID
		if id, err := uuid.FromBytes(cred.Authenticator.AAGUID); err == nil && id != uuid.Nil {
			aaguid = &id
		}
		transports := make([]string, 0, len(cred.Transport))
		for _, t := range cred.Transport {
			transports = append(transports, string(t))
		}
		err = tx.QueryRow(ctx, `insert into webauthn_credentials (user_id, credential_id, public_key, attestation_type, aaguid, transports,
			sign_count, backup_eligible, backup_state, user_verified, nickname)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) returning `+passkeyColumns,
			p.UserID, cred.ID, cred.PublicKey, cred.AttestationType, aaguid, transports, int64(cred.Authenticator.SignCount),
			cred.Flags.BackupEligible, cred.Flags.BackupState, cred.Flags.UserVerified, nickname).
			Scan(&row.ID, &row.UserID, &row.CredentialID, &row.PublicKey, &row.AttestationType, &row.AAGUID, &row.Transports, &row.SignCount,
				&row.BackupEligible, &row.BackupState, &row.UserVerified, &row.Nickname, &row.CreatedAt, &row.LastUsedAt)
		if database.IsUniqueViolation(err, "webauthn_credentials_credential_id_key") {
			return apperr.ConflictCode("passkey_exists", "This passkey is already registered.", nil)
		}
		if err != nil {
			return err
		}
		dto := row.dto()
		out = &dto
		if err := audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &p.UserID, Type: "passkey_registered", Severity: "warning",
			SessionID: &p.SessionID, Details: map[string]any{"passkey_id": row.ID, "backup_eligible": row.BackupEligible}}); err != nil {
			return err
		}
		_, _, err = jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobSendSecurityEmail, UserID: &p.UserID,
			Payload: map[string]string{"template": "sign_in_method_changed", "state": "passkey_added"}})
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	s.metric("passkey_registered")
	return out, nil
}

// ListPasskeys lists the current user's passkeys.
func (s *Service) ListPasskeys(ctx context.Context) ([]PasskeyDTO, error) {
	p, err := identity.Require(ctx)
	if err != nil {
		return nil, err
	}
	out := []PasskeyDTO{}
	err = s.DB.WithUserReadTx(ctx, p.UserID, func(tx pgx.Tx) error {
		rows, err := listPasskeys(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, r.dto())
		}
		return nil
	})
	return out, database.MapError(err)
}

// RenamePasskey changes a passkey's nickname.
func (s *Service) RenamePasskey(ctx context.Context, id uuid.UUID, nickname string) (*PasskeyDTO, error) {
	p, err := identity.Require(ctx)
	if err != nil {
		return nil, err
	}
	nickname, err = normalizeNickname(nickname)
	if err != nil {
		return nil, err
	}
	var out *PasskeyDTO
	err = s.DB.WithUserTx(ctx, p.UserID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `update webauthn_credentials set nickname = $1 where id = $2 and user_id = $3 returning `+passkeyColumns, nickname, id, p.UserID)
		if err != nil {
			return err
		}
		list, err := scanPasskeys(rows)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return apperr.NotFound("passkey")
		}
		dto := list[0].dto()
		out = &dto
		return nil
	})
	return out, database.MapError(err)
}

// DeletePasskey removes a passkey (the route requires recent re-authentication).
func (s *Service) DeletePasskey(ctx context.Context, id uuid.UUID) error {
	p, err := identity.Require(ctx)
	if err != nil {
		return err
	}
	return database.MapError(s.DB.WithUserTx(ctx, p.UserID, func(tx pgx.Tx) error {
		methods, err := s.signInMethods(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `delete from webauthn_credentials where id = $1 and user_id = $2`, id, p.UserID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFound("passkey")
		}
		if !methods.password && !methods.google && methods.passkeys <= 1 {
			// Keep at least one way to sign in.
			return apperr.ConflictCode("last_sign_in_method", "This passkey is the only way to sign in to this account. Set a password first.", nil)
		}
		if err := audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &p.UserID, Type: "passkey_removed", Severity: "warning",
			SessionID: &p.SessionID, Details: map[string]any{"passkey_id": id}}); err != nil {
			return err
		}
		_, _, err = jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobSendSecurityEmail, UserID: &p.UserID,
			Payload: map[string]string{"template": "sign_in_method_changed", "state": "passkey_removed"}})
		return err
	}))
}

// ---------------------------------------------------------------------------
// Sign-in (discoverable credentials; no email needed)
// ---------------------------------------------------------------------------

var errPasskeyInvalid = apperr.New(apperr.CodeUnauthenticated, http.StatusUnauthorized, "The passkey could not be verified.")

type passkeyLookup struct {
	passkeyRow
	UserStatus      string
	LockedUntil     *time.Time
	EmailVerifiedAt *time.Time
}

// lookupPasskey resolves a credential id before any user identity exists
// (SECURITY DEFINER; migration 20261114000036).
func lookupPasskey(ctx context.Context, q database.Querier, credentialID []byte) (*passkeyLookup, error) {
	var r passkeyLookup
	r.CredentialID = credentialID
	err := q.QueryRow(ctx, `select credential_uuid, user_id, public_key, attestation_type, aaguid, transports, sign_count,
		backup_eligible, backup_state, user_verified, user_status, locked_until, email_verified_at from montra.auth_lookup_passkey($1)`, credentialID).
		Scan(&r.ID, &r.UserID, &r.PublicKey, &r.AttestationType, &r.AAGUID, &r.Transports, &r.SignCount,
			&r.BackupEligible, &r.BackupState, &r.UserVerified, &r.UserStatus, &r.LockedUntil, &r.EmailVerifiedAt)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, database.MapError(err)
	}
	return &r, nil
}

// BeginPasskeyLogin issues assertion options. Without a session the
// challenge is anonymous and the browser shows the discoverable passkeys for
// this site (an optional email hint narrows the list to that account's
// passkeys). With a session (the re-authentication dialog) the challenge is
// bound to the signed-in user and lists only their passkeys.
func (s *Service) BeginPasskeyLogin(ctx context.Context, emailHint string) (*PasskeyOptions, error) {
	if p, ok := identity.From(ctx); ok && p.UserID != uuid.Nil {
		return s.beginPasskeyReauth(ctx, p)
	}
	ipHash := httpx.HashIP(httpx.Client(ctx).IP, s.ipSalt)
	if err := s.checkIPThrottle(ctx, ipHash); err != nil {
		return nil, err
	}
	var allow []protocol.CredentialDescriptor
	if strings.TrimSpace(emailHint) != "" {
		_, normalized, err := NormalizeEmail(emailHint)
		if err != nil {
			return nil, err
		}
		if err := s.checkThrottle(ctx, crypto.HashWithPepper(s.pepper, normalized), ipHash); err != nil {
			return nil, err
		}
		rows, err := s.DB.Pool.Query(ctx, `select credential_id, transports from montra.auth_lookup_passkeys_by_email($1)`, normalized)
		if err != nil {
			return nil, database.MapError(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id []byte
			var transports []string
			if err := rows.Scan(&id, &transports); err != nil {
				return nil, database.MapError(err)
			}
			d := protocol.CredentialDescriptor{Type: protocol.PublicKeyCredentialType, CredentialID: id}
			for _, t := range transports {
				d.Transport = append(d.Transport, protocol.AuthenticatorTransport(t))
			}
			allow = append(allow, d)
		}
		if err := rows.Err(); err != nil {
			return nil, database.MapError(err)
		}
	}
	opts := []webauthn.LoginOption{webauthn.WithUserVerification(protocol.VerificationPreferred)}
	if len(allow) > 0 {
		opts = append(opts, webauthn.WithAllowedCredentials(allow))
	}
	assertion, session, err := s.WebAuthn.BeginDiscoverableLogin(opts...)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	var token string
	err = s.DB.WithAnonTx(ctx, func(tx pgx.Tx) error {
		var err error
		token, err = s.storeChallenge(ctx, tx, nil, purposeAuthentication, session)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	options, err := marshalOptions(assertion.Response)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &PasskeyOptions{ChallengeID: token, Options: options}, nil
}

func (s *Service) beginPasskeyReauth(ctx context.Context, p identity.Principal) (*PasskeyOptions, error) {
	var out *PasskeyOptions
	err := s.DB.WithUserTx(ctx, p.UserID, func(tx pgx.Tx) error {
		user, _, err := s.loadPasskeyUser(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		if len(user.creds) == 0 {
			return apperr.ConflictCode("no_passkeys", "This account has no passkeys yet.", nil)
		}
		assertion, session, err := s.WebAuthn.BeginLogin(user, webauthn.WithUserVerification(protocol.VerificationPreferred))
		if err != nil {
			return apperr.Internal(err)
		}
		token, err := s.storeChallenge(ctx, tx, &p.UserID, purposeReauthentication, session)
		if err != nil {
			return err
		}
		options, err := marshalOptions(assertion.Response)
		if err != nil {
			return err
		}
		out = &PasskeyOptions{ChallengeID: token, Options: options}
		return nil
	})
	return out, database.MapError(err)
}

// checkIPThrottle applies the per-network failure limit to flows that have
// no email to count against (passkey ceremonies).
func (s *Service) checkIPThrottle(ctx context.Context, ipHash string) error {
	if ipHash == "" {
		return nil
	}
	var n int64
	if err := s.DB.Pool.QueryRow(ctx, `select count(*) from login_attempts where ip_hash = $1 and not succeeded
		and attempted_at > now() - make_interval(secs => $2)`, ipHash, s.Cfg.Auth.LoginFailureWindow.Seconds()).Scan(&n); err != nil {
		return database.MapError(err)
	}
	if n >= int64(s.Cfg.Auth.LoginMaxFailures*5) {
		s.metric("login_throttled_ip")
		return apperr.New(apperr.CodeLoginThrottled, http.StatusTooManyRequests,
			"Too many failed sign-in attempts from this network. Try again later.").
			WithRetryAfter(s.throttleRemaining(ctx, `ip_hash = $1`, ipHash))
	}
	return nil
}

// FinishPasskeyLogin verifies an assertion and signs the owner in. A
// passkey is phishing-resistant and (with user verification) a possession
// plus knowledge/biometric factor, so the session counts as MFA-verified
// and no TOTP step follows.
func (s *Service) FinishPasskeyLogin(ctx context.Context, in PasskeyAssertionInput, deviceName string) (*AuthResult, *issued, error) {
	ipHash := httpx.HashIP(httpx.Client(ctx).IP, s.ipSalt)
	if err := s.checkIPThrottle(ctx, ipHash); err != nil {
		return nil, nil, err
	}
	raw, err := credentialJSON(in.Credential)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(raw)
	if err != nil {
		s.passkeyFailed(ctx, ipHash, nil, nil, "unparseable")
		return nil, nil, errPasskeyInvalid.WithCause(err)
	}
	var ch *consumedChallenge
	err = s.DB.WithAnonTx(ctx, func(tx pgx.Tx) error {
		var err error
		ch, err = s.consumeChallenge(ctx, tx, in.ChallengeID, purposeAuthentication)
		return err
	})
	if err != nil {
		return nil, nil, database.MapError(err)
	}
	found, err := lookupPasskey(ctx, s.DB.Pool, parsed.RawID)
	if err != nil {
		return nil, nil, err
	}
	if found == nil {
		s.passkeyFailed(ctx, ipHash, nil, nil, "unknown_credential")
		return nil, nil, errPasskeyInvalid
	}
	credHash := crypto.HashWithPepper(s.pepper, "passkey:"+base64.RawURLEncoding.EncodeToString(found.CredentialID))
	if err := s.checkThrottle(ctx, credHash, ipHash); err != nil {
		return nil, nil, err
	}
	user := passkeyUser{id: found.UserID, creds: []webauthn.Credential{found.credential()}}
	handler := func(rawID, userHandle []byte) (webauthn.User, error) { return user, nil }
	_, cred, err := s.WebAuthn.ValidatePasskeyLogin(handler, ch.Session, parsed)
	if err != nil {
		s.passkeyFailed(ctx, ipHash, credHash, &found.UserID, protocolErrorInfo(err))
		return nil, nil, errPasskeyInvalid.WithCause(err)
	}
	if cred.Authenticator.CloneWarning {
		// The authenticator's counter went backwards: a cloned credential
		// may be in use. Refuse and record it.
		s.recordAttempt(ctx, credHash, ipHash, false)
		s.metric("passkey_clone_detected")
		_ = s.DB.WithUserTx(ctx, found.UserID, func(tx pgx.Tx) error {
			return audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &found.UserID, Type: "passkey_sign_count_regression", Severity: "critical",
				Details: map[string]any{"passkey_id": found.ID, "stored_sign_count": found.SignCount, "reported_sign_count": parsed.Response.AuthenticatorData.Counter}})
		})
		return nil, nil, errPasskeyInvalid
	}
	switch {
	case found.UserStatus == "deleted" || found.UserStatus == "pending_deletion":
		s.passkeyFailed(ctx, ipHash, credHash, &found.UserID, "account_gone")
		return nil, nil, errPasskeyInvalid
	case found.UserStatus == "locked" || (found.LockedUntil != nil && found.LockedUntil.After(s.Now())):
		return nil, nil, apperr.New(apperr.CodeAccountLocked, http.StatusForbidden, "This account is locked. Contact support to restore access.")
	case s.Cfg.Auth.RequireEmailVerified && found.EmailVerifiedAt == nil && !s.Cfg.Auth.DevAutoVerifyEmail:
		_ = s.queueVerification(ctx, found.UserID, false)
		return nil, nil, apperr.New(apperr.CodeEmailNotVerified, http.StatusForbidden,
			"Verify your email address to sign in. We've sent you a new verification link.")
	}
	s.recordAttempt(ctx, credHash, ipHash, true)
	err = s.DB.WithUserTx(ctx, found.UserID, func(tx pgx.Tx) error {
		if err := s.touchPasskey(ctx, tx, found.ID, found.UserID, cred, parsed); err != nil {
			return err
		}
		return audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &found.UserID, Type: "passkey_sign_in",
			Details: map[string]any{"passkey_id": found.ID, "user_verified": parsed.Response.AuthenticatorData.Flags.HasUserVerified()}})
	})
	if err != nil {
		return nil, nil, database.MapError(err)
	}
	s.metric("passkey_sign_in")
	return s.completeLogin(ctx, found.UserID, deviceName, true)
}

func (s *Service) touchPasskey(ctx context.Context, tx pgx.Tx, id, userID uuid.UUID, cred *webauthn.Credential, parsed *protocol.ParsedCredentialAssertionData) error {
	flags := parsed.Response.AuthenticatorData.Flags
	_, err := tx.Exec(ctx, `update webauthn_credentials set sign_count = $1, backup_state = $2, user_verified = user_verified or $3, last_used_at = now()
		where id = $4 and user_id = $5`, int64(cred.Authenticator.SignCount), flags.HasBackupState(), flags.HasUserVerified(), id, userID)
	return err
}

// passkeyFailed records a failed ceremony for throttling and audit.
func (s *Service) passkeyFailed(ctx context.Context, ipHash string, credHash []byte, userID *uuid.UUID, reason string) {
	if credHash == nil {
		credHash = crypto.HashWithPepper(s.pepper, "passkey:unknown:"+ipHash)
	}
	s.recordAttempt(ctx, credHash, ipHash, false)
	s.metric("passkey_failed")
	_ = s.DB.WithAnonTx(ctx, func(tx pgx.Tx) error {
		return audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: userID, Type: "passkey_sign_in_failed", Severity: "warning",
			Details: map[string]any{"reason": reason}})
	})
}

// reauthenticateWithPasskey confirms the current user with one of their
// passkeys (challenge from BeginPasskeyLogin while signed in) and marks the
// session re-authenticated and MFA-verified.
func (s *Service) reauthenticateWithPasskey(ctx context.Context, p identity.Principal, in PasskeyAssertionInput) error {
	raw, err := credentialJSON(in.Credential)
	if err != nil {
		return err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(raw)
	if err != nil {
		return apperr.New(apperr.CodeReauthRequired, http.StatusUnauthorized, "The passkey could not be verified.").WithCause(err)
	}
	return database.MapError(s.DB.WithUserTx(ctx, p.UserID, func(tx pgx.Tx) error {
		ch, err := s.consumeChallenge(ctx, tx, in.ChallengeID, purposeReauthentication)
		if err != nil {
			return err
		}
		if ch.UserID == nil || *ch.UserID != p.UserID {
			return errPasskeyChallengeExpired
		}
		user, rows, err := s.loadPasskeyUser(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		cred, err := s.WebAuthn.ValidateLogin(user, ch.Session, parsed)
		if err != nil {
			_ = audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &p.UserID, Type: "reauth_failed", Severity: "warning", SessionID: &p.SessionID,
				Details: map[string]any{"method": "passkey"}})
			return apperr.New(apperr.CodeReauthRequired, http.StatusUnauthorized, "The passkey could not be verified.").WithCause(err)
		}
		var row *passkeyRow
		for i := range rows {
			if string(rows[i].CredentialID) == string(cred.ID) {
				row = &rows[i]
			}
		}
		if row == nil {
			return errPasskeyChallengeExpired
		}
		if cred.Authenticator.CloneWarning {
			if err := audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &p.UserID, Type: "passkey_sign_count_regression", Severity: "critical",
				SessionID: &p.SessionID, Details: map[string]any{"passkey_id": row.ID}}); err != nil {
				return err
			}
			return apperr.New(apperr.CodeReauthRequired, http.StatusUnauthorized, "The passkey could not be verified.")
		}
		if err := s.touchPasskey(ctx, tx, row.ID, p.UserID, cred, parsed); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update user_sessions set mfa_verified = true, last_reauth_at = now() where id = $1 and revoked_at is null`, p.SessionID); err != nil {
			return err
		}
		return audit.Security(ctx, tx, s.ipSalt, audit.SecurityEvent{UserID: &p.UserID, Type: "reauthenticated", SessionID: &p.SessionID,
			Details: map[string]any{"method": "passkey", "passkey_id": row.ID}})
	}))
}

// protocolErrorInfo extracts go-webauthn's developer detail for logs
// (never sent to clients).
func protocolErrorInfo(err error) string {
	var pe *protocol.Error
	if errors.As(err, &pe) {
		if pe.DevInfo != "" {
			return pe.Details + ": " + pe.DevInfo
		}
		return pe.Details
	}
	return err.Error()
}
