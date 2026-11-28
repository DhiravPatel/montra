package social

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/contact"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/ratelimit"
)

// Privacy-preserving contact discovery (FRND-003). The data flow and where
// each guarantee is enforced:
//
//   - Clients normalize their address book in memory (E.164 phone numbers,
//     lowercase emails; domain/contact) and send only SHA-256 hashes, at
//     most 500 per call. Raw contacts never reach the server (clients), and
//     the API refuses anything that is not a 32-byte hex hash (MatchContacts).
//   - The API re-hashes every client hash with the deployment pepper
//     (HMAC-SHA256, SOCIAL_CONTACT_HASH_KEY) before storing or comparing
//     (pepper). Stored values are HMAC(pepper, sha256(identifier)); client
//     hashes are never persisted (SyncContactHashes stores only the user's
//     own peppered email and phone hash).
//   - Two-sided opt-in: a person is stored and matched only while they hold
//     the contacts_discovery consent at contact.ConsentVersion, and only such
//     a person may run a match (montra.contact_discovery_active, checked by
//     MatchContacts and again inside montra.match_contact_hashes).
//     Withdrawing the consent deletes the hashes in the same transaction
//     (SyncContactHashes, called by the users service), so matching stops
//     both ways at once.
//   - The API role sees only its own rows (owner RLS on user_contact_hashes)
//     and matches through the SECURITY DEFINER function, which returns user
//     ids and minimal profiles of consenting, active, non-blocked people,
//     never a hash (migration 000038).
//   - The submitted list is processed in one transaction and discarded; the
//     only record is an audit event with counts (sent, matched).
//   - Email and phone changes invalidate the stored hash (database
//     triggers); the API re-derives it from the current verified email and
//     profile phone number whenever the person uses the feature.

// ContactsConfig turns contact discovery on and carries the pepper.
type ContactsConfig struct {
	Enabled bool
	// Key is the HMAC-SHA256 pepper applied to client hashes (32 bytes).
	Key []byte
}

// contactMatchEntity is the audit entity type of a match request.
const contactMatchEntity = "contact_match"

// pepper derives the stored form of a client hash: HMAC-SHA256(pepper,
// sha256(identifier)). Without the key (feature off) nothing is derived.
func (s *Service) pepper(clientHash []byte) []byte {
	m := hmac.New(sha256.New, s.Contacts.Key)
	m.Write(clientHash)
	return m.Sum(nil)
}

// ownIdentifierHash is the stored hash of one of the caller's own
// identifiers, derived server-side from the normalized value.
func (s *Service) ownIdentifierHash(normalized string) []byte {
	h := contact.Hash(normalized)
	return s.pepper(h[:])
}

// SyncContactHashes brings the user's stored hashes in line with their
// consent and identifiers, inside the caller's transaction: with an active
// consent (current version) it stores the peppered hash of their verified
// email and of their profile phone number (if any) and removes stale kinds;
// without one, or with the feature off, it deletes every hash. It is called
// on consent grant and withdrawal, on phone number changes, and whenever the
// person uses the feature (which also heals the email hash after an email
// change or verification removed it). Idempotent.
func (s *Service) SyncContactHashes(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	var active bool
	if err := tx.QueryRow(ctx, `select montra.contact_discovery_active($1, $2)`, uid, contact.ConsentVersion).Scan(&active); err != nil {
		return err
	}
	if !active || !s.Contacts.Enabled || len(s.Contacts.Key) == 0 {
		_, err := tx.Exec(ctx, `delete from user_contact_hashes where user_id = $1`, uid)
		return err
	}
	var email string
	var verified *time.Time
	if err := tx.QueryRow(ctx, `select email_normalized, email_verified_at from users where id = $1`, uid).Scan(&email, &verified); err != nil {
		return err
	}
	var phone *string
	if err := tx.QueryRow(ctx, `select phone_number from profiles where user_id = $1`, uid).Scan(&phone); err != nil {
		return err
	}
	want := map[string][]byte{}
	if verified != nil {
		if e, ok := contact.NormalizeEmail(email); ok {
			want[contact.KindEmail] = s.ownIdentifierHash(e)
		}
	}
	if phone != nil {
		if p, ok := contact.NormalizePhone(*phone, contact.DefaultRegion); ok {
			want[contact.KindPhone] = s.ownIdentifierHash(p)
		}
	}
	kinds := make([]string, 0, len(want))
	for k := range want {
		kinds = append(kinds, k)
	}
	if _, err := tx.Exec(ctx, `delete from user_contact_hashes where user_id = $1 and kind <> all($2::text[])`, uid, kinds); err != nil {
		return err
	}
	for kind, h := range want {
		if _, err := tx.Exec(ctx, `insert into user_contact_hashes (user_id, kind, hash) values ($1, $2, $3)
			on conflict (user_id, kind) do update set hash = excluded.hash,
			created_at = case when user_contact_hashes.hash = excluded.hash then user_contact_hashes.created_at else now() end`, uid, kind, h); err != nil {
			return err
		}
	}
	return nil
}

// ContactDiscoveryDTO is the caller's own contact discovery state.
type ContactDiscoveryDTO struct {
	Available      bool     `json:"available" doc:"Contact discovery is turned on for this deployment"`
	Consented      bool     `json:"consented" doc:"You hold the contacts_discovery consent at its current version (needed both to be found and to search)"`
	ConsentVersion string   `json:"consent_version" doc:"The wording version to grant (POST /me/consents)"`
	PhoneNumber    *string  `json:"phone_number,omitempty" doc:"Your profile phone number (E.164, as you entered it; not verified). Change it with PATCH /me"`
	FindableBy     []string `json:"findable_by" doc:"Which of your identifiers are currently matchable: email, phone (empty without the consent)"`
	MaxHashes      int      `json:"max_hashes" doc:"Most hashes per match request"`
	DailyLimit     int      `json:"daily_limit" doc:"Match requests allowed per 24 hours"`
	RemainingToday int      `json:"remaining_today" doc:"Match requests left in the current 24 hours"`
}

// ContactMatchDTO is a person found through contact discovery: the minimal
// profile, how they matched and the caller's relationship with them.
type ContactMatchDTO struct {
	PublicProfile
	MatchedBy string `json:"matched_by" enum:"email,phone" doc:"Which identifier of yours matched (email when both did)"`
}

// MatchInput carries the caller's contact hashes.
type MatchInput struct {
	Hashes []string `json:"hashes" minItems:"1" maxItems:"500" doc:"SHA-256 (64 hex characters) of each normalized contact: lowercase email, or E.164 phone number such as +919876543210. Never the contacts themselves. Duplicates are ignored"`
}

// decodeHashes checks the client hashes and returns their distinct peppered
// forms, in the order first seen.
func (s *Service) decodeHashes(in []string) ([][]byte, int, error) {
	seen := map[string]bool{}
	out := make([][]byte, 0, len(in))
	for i, h := range in {
		h = strings.ToLower(strings.TrimSpace(h))
		if len(h) != 64 {
			return nil, 0, apperr.FieldCode(fmt.Sprintf("body.hashes[%d]", i), "hash_invalid", "Send the SHA-256 of each contact as 64 hex characters.", nil)
		}
		raw, err := hex.DecodeString(h)
		if err != nil {
			return nil, 0, apperr.FieldCode(fmt.Sprintf("body.hashes[%d]", i), "hash_invalid", "Send the SHA-256 of each contact as 64 hex characters.", nil)
		}
		if seen[h] {
			continue
		}
		seen[h] = true
		out = append(out, s.pepper(raw))
	}
	return out, len(out), nil
}

// matchesToday counts the caller's match requests in the last 24 hours and
// when the oldest of them leaves the window.
func matchesToday(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (int, time.Time, error) {
	var n int
	var oldest *time.Time
	err := tx.QueryRow(ctx, `select count(*), min(created_at) from audit_events
		where user_id = $1 and entity_type = $2 and action = 'matched' and created_at > now() - interval '24 hours'`, uid, contactMatchEntity).Scan(&n, &oldest)
	if err != nil {
		return 0, time.Time{}, err
	}
	var resets time.Time
	if oldest != nil {
		resets = oldest.Add(24 * time.Hour)
	}
	return n, resets, nil
}

// consentRequired is the answer when the caller has not (or no longer)
// agreed to contact discovery at its current wording.
func consentRequired() error {
	return apperr.New(apperr.CodeConsentRequired, http.StatusForbidden,
		"Turn on \"Find friends from your contacts\" (contacts_discovery consent, version "+contact.ConsentVersion+") first. It also lets people who have your details find you.")
}

// notConfigured is the answer when the deployment has the feature off.
func notConfigured() error {
	return apperr.Unavailable(apperr.CodeNotConfigured, "Contact discovery is not available on this server.")
}

// ContactDiscovery reports the caller's state (and heals their own hashes).
func (s *Service) ContactDiscovery(ctx context.Context) (*ContactDiscoveryDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := &ContactDiscoveryDTO{Available: s.Contacts.Enabled, ConsentVersion: contact.ConsentVersion, FindableBy: []string{},
		MaxHashes: contact.MaxHashes, DailyLimit: contact.DailyMatches, RemainingToday: contact.DailyMatches}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := s.SyncContactHashes(ctx, tx, uid); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `select montra.contact_discovery_active($1, $2)`, uid, contact.ConsentVersion).Scan(&out.Consented); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `select phone_number from profiles where user_id = $1`, uid).Scan(&out.PhoneNumber); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select kind from user_contact_hashes where user_id = $1 order by kind`, uid)
		if err != nil {
			return err
		}
		if out.FindableBy, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		n, _, err := matchesToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		out.RemainingToday = max(contact.DailyMatches-n, 0)
		return nil
	})
	return out, database.MapError(err)
}

// MatchContacts finds consenting people among the caller's hashed contacts.
// The list is matched in memory and discarded; only counts are audited.
func (s *Service) MatchContacts(ctx context.Context, in MatchInput) ([]ContactMatchDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if !s.Contacts.Enabled || len(s.Contacts.Key) == 0 {
		return nil, notConfigured()
	}
	if len(in.Hashes) > contact.MaxHashes {
		return nil, apperr.FieldCode("body.hashes", "too_many", fmt.Sprintf("Send at most %d hashes per request.", contact.MaxHashes),
			map[string]string{"max": fmt.Sprint(contact.MaxHashes)})
	}
	peppered, sent, err := s.decodeHashes(in.Hashes)
	if err != nil {
		return nil, err
	}
	out := []ContactMatchDTO{}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := s.SyncContactHashes(ctx, tx, uid); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRow(ctx, `select montra.contact_discovery_active($1, $2)`, uid, contact.ConsentVersion).Scan(&active); err != nil {
			return err
		}
		if !active {
			return consentRequired()
		}
		n, resets, err := matchesToday(ctx, tx, uid)
		if err != nil {
			return err
		}
		if n >= contact.DailyMatches {
			return apperr.RateLimited().WithRetryAfter(time.Until(resets))
		}
		rows, err := tx.Query(ctx, `select user_id, matched_by, display_name, username, avatar_file_id from montra.match_contact_hashes($1, $2)`,
			peppered, contact.ConsentVersion)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ContactMatchDTO, error) {
			var m ContactMatchDTO
			err := r.Scan(&m.UserID, &m.MatchedBy, &m.DisplayName, &m.Username, &m.AvatarFile)
			return m, err
		})
		if err != nil {
			return err
		}
		for i := range list {
			if err := relate(ctx, tx, uid, &list[i].PublicProfile); err != nil {
				return err
			}
		}
		out = list
		// Counts only: never which hashes were sent or who matched.
		return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: contactMatchEntity, Action: "matched",
			Changes: map[string]any{"sent": sent, "matched": len(list)}})
	})
	return out, database.MapError(err)
}

// contactRoutes mounts the contact discovery endpoints.
func (s *Service) contactRoutes(api huma.API) {
	const tag = "Social"
	httpx.Protected(api, describe(httpx.Op("contacts-discovery-status", http.MethodGet, "/social/contacts/discovery",
		"Your contact discovery state: whether it is available, whether you consented, your phone number and which of your identifiers can match", tag),
		"Contact discovery is two-sided: only people who gave the contacts_discovery consent (current version in consent_version) can be found, "+
			"and only they can search. Reading this also refreshes your own stored hashes from your verified email and profile phone number."),
		func(ctx context.Context, _ *struct{}) (*httpx.Response[ContactDiscoveryDTO], error) {
			d, err := s.ContactDiscovery(ctx)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *d), nil
		})
	httpx.Protected(api, httpx.Rate(describe(httpx.Op("contacts-match", http.MethodPost, "/social/contacts/match",
		"Find people among your contacts by hashed email addresses and phone numbers (consent required both ways)", tag),
		"Send SHA-256 hashes (hex) of your normalized contacts: lowercase emails and E.164 phone numbers (your account country's code, India by default). "+
			"At most 500 per request and 5 requests per 24 hours (429 with Retry-After). The server re-hashes them with a secret key before comparing "+
			"and never stores them; only the counts (sent, matched) are audited. Returns the minimal profile of each consenting, active person who "+
			"matched (blocks hide both ways), with matched_by and your connection state. They are not told they matched unless you send a request. "+
			"403 CONSENT_REQUIRED without the contacts_discovery consent at its current version; 503 FEATURE_NOT_CONFIGURED where the feature is off; "+
			"422 hash_invalid on body.hashes[i] for anything that is not 64 hex characters."), ratelimit.Social.Name),
		func(ctx context.Context, in *struct{ Body MatchInput }) (*httpx.Response[[]ContactMatchDTO], error) {
			l, err := s.MatchContacts(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, l), nil
		})
}
