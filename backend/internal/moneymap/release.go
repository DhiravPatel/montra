package moneymap

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// MoneyMapRulesInput saves the release rules. The first save records the
// money_map_release consent: send its current version (GET /money-map
// consent.version).
type MoneyMapRulesInput struct {
	Version        int32  `json:"version" minimum:"1"`
	Enabled        bool   `json:"enabled" doc:"Automatic release under these rules"`
	InactivityDays int    `json:"inactivity_days" enum:"30,60,90,180" doc:"Days without signing in and without answering a check-in"`
	WaitingDays    int    `json:"waiting_days" enum:"3,7,14" doc:"After a contact asks, you can deny for this long"`
	RequestMode    string `json:"request_mode" enum:"any_one,two_required" doc:"any_one contact may ask, or two must both ask"`
	NotifyContacts bool   `json:"notify_contacts" doc:"Tell contacts when they can request access (off by default to avoid alarming people)"`
	ConsentVersion string `json:"consent_version,omitempty" maxLength:"40" doc:"Required until the money_map_release consent is recorded at its current version"`
}

// SaveRules saves the release rules (recent re-authentication required).
// Two-contact mode needs two contacts. Saving them for the first time
// records the money_map_release consent and counts as activity.
func (s *Service) SaveRules(ctx context.Context, in MoneyMapRulesInput) (*MoneyMapHome, error) {
	if !mm.ValidInactivity(in.InactivityDays) {
		return nil, apperr.FieldError("body.inactivity_days", "Choose 30, 60, 90 or 180 days.")
	}
	if !mm.ValidWaiting(in.WaitingDays) {
		return nil, apperr.FieldError("body.waiting_days", "Choose 3, 7 or 14 days.")
	}
	return s.change(ctx, in.Version, func(tx pgx.Tx, uid uuid.UUID, m *mapRow) error {
		now := s.now()
		var c MoneyMapConsent
		if err := s.consent(ctx, tx, uid, &c); err != nil {
			return err
		}
		if !c.Recorded {
			if in.ConsentVersion != ConsentVersion {
				return apperr.FieldCode("body.consent_version", "consent_version_outdated",
					"Review and accept how release works ("+ConsentVersion+") before saving the rules.", map[string]string{"version": ConsentVersion})
			}
			if _, err := tx.Exec(ctx, `update user_consents set revoked_at = now() where user_id = $1 and consent_type = $2 and revoked_at is null`,
				uid, ConsentType); err != nil {
				return err
			}
			var cid uuid.UUID
			var ck *string
			if p, ok := identity.From(ctx); ok {
				ck = &p.ClientKind
			}
			if err := tx.QueryRow(ctx, `insert into user_consents (user_id, consent_type, version, client_kind) values ($1,$2,$3,$4) returning id`,
				uid, ConsentType, ConsentVersion, ck).Scan(&cid); err != nil {
				return err
			}
			if err := record(ctx, tx, uid, uid, "consent", &cid, "granted", map[string]any{"consent_type": ConsentType, "version": ConsentVersion}); err != nil {
				return err
			}
		}
		if in.RequestMode == mm.ModeTwoRequired {
			n, err := activeContacts(ctx, tx, uid)
			if err != nil {
				return err
			}
			if n < mm.RequestsNeeded(mm.ModeTwoRequired) {
				return apperr.Rule("two_contacts_needed", "Name at least two trusted contacts before requiring two of them to ask.", nil)
			}
		}
		if _, err := tx.Exec(ctx, `update money_maps set rules_enabled = $2, inactivity_days = $3, waiting_days = $4, request_mode = $5,
			notify_contacts = $6, rules_saved_at = coalesce(rules_saved_at, $7), rules_updated_at = $7, version = version + 1 where user_id = $1`,
			uid, in.Enabled, in.InactivityDays, in.WaitingDays, in.RequestMode, in.NotifyContacts, now); err != nil {
			return err
		}
		if !in.Enabled && mm.Pending(m.State) {
			if err := s.backToOwner(ctx, tx, uid, m, now, "rules_off"); err != nil {
				return err
			}
		}
		if err := logAccess(ctx, tx, uid, &uid, nil, nil, "rules_saved", nil, now); err != nil {
			return err
		}
		return record(ctx, tx, uid, uid, "money_map", &uid, "rules_saved", map[string]any{"enabled": in.Enabled, "inactivity_days": in.InactivityDays,
			"waiting_days": in.WaitingDays, "request_mode": in.RequestMode, "notify_contacts": in.NotifyContacts})
	})
}

// Deny denies a request during the waiting period (or before it starts):
// the release is cancelled, every contact who asked is told access was not
// released, and the denied contact cannot ask again for 30 days. Recent
// re-authentication (with two-step verification when it is on) is
// required.
func (s *Service) Deny(ctx context.Context, requestID uuid.UUID) (*MoneyMapHome, error) {
	return s.change(ctx, 0, func(tx pgx.Tx, uid uuid.UUID, m *mapRow) error {
		var contactID uuid.UUID
		var status string
		var cycle int32
		err := tx.QueryRow(ctx, `select contact_id, status, cycle from money_map_requests where id = $1 and owner_user_id = $2 for update`,
			requestID, uid).Scan(&contactID, &status, &cycle)
		if database.IsNoRows(err) {
			return apperr.NotFound("request")
		}
		if err != nil {
			return err
		}
		if status != "pending" || cycle != m.Cycle {
			return apperr.ConflictCode("request_answered", "This request was already answered.", nil)
		}
		now := s.now()
		if _, err := tx.Exec(ctx, `update money_map_requests set status = 'denied', decided_at = $2 where id = $1`, requestID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update money_map_contacts set request_blocked_until = $3, version = version + 1 where id = $1 and owner_user_id = $2`,
			contactID, uid, mm.DenyBlockUntil(now)); err != nil {
			return err
		}
		var contactUser uuid.UUID
		if err := tx.QueryRow(ctx, `select contact_user_id from money_map_contacts where id = $1`, contactID).Scan(&contactUser); err != nil {
			return err
		}
		if err := logAccess(ctx, tx, uid, &uid, &contactID, nil, "denied", nil, now); err != nil {
			return err
		}
		if err := emit(ctx, tx, uid, contactUser, NoticeNotReleased, contactID); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, uid, "money_map_request", &requestID, "denied", nil); err != nil {
			return err
		}
		// Everyone else who asked in this cycle is told too; the map goes back to active_owner.
		if err := s.cancelRequests(ctx, tx, uid, m.Cycle, now, "cancelled"); err != nil {
			return err
		}
		// Denying needs a signed-in, re-authenticated session: that use of the
		// session is the owner's activity (no separate check-in is recorded).
		return s.backToOwner(ctx, tx, uid, m, now, "denied")
	})
}

// RevokeRelease revokes a release at once: every release copy is wiped,
// contacts are told access was withdrawn and the map returns to
// active_owner. Copies already downloaded cannot be recalled.
func (s *Service) RevokeRelease(ctx context.Context, in MoneyMapVersionInput) (*MoneyMapHome, error) {
	return s.change(ctx, in.Version, func(tx pgx.Tx, uid uuid.UUID, m *mapRow) error {
		if m.State != mm.Released {
			return apperr.Rule("not_released", "Your Money Map is not released.", nil)
		}
		now := s.now()
		users, err := revokeSnapshots(ctx, tx, uid, nil, "release", now)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update money_maps set state = 'active_owner', state_changed_at = $2, released_at = null, check_in_started_at = null,
			check_ins_sent = 0, waiting_started_at = null, waiting_ends_at = null, last_check_in_at = $2, version = version + 1 where user_id = $1`,
			uid, now); err != nil {
			return err
		}
		if err := logAccess(ctx, tx, uid, &uid, nil, nil, "revoked", nil, now); err != nil {
			return err
		}
		for _, u := range users {
			var cid uuid.UUID
			if err := tx.QueryRow(ctx, `select id from money_map_contacts where owner_user_id = $1 and contact_user_id = $2
				order by invited_at desc limit 1`, uid, u).Scan(&cid); err != nil && !database.IsNoRows(err) {
				return err
			}
			if err := emit(ctx, tx, uid, u, NoticeWithdrawn, cid); err != nil {
				return err
			}
		}
		return record(ctx, tx, uid, uid, "money_map", &uid, "release_revoked", map[string]any{"contacts": len(users)})
	})
}

// MoneyMapAccessEntry is one access log row.
type MoneyMapAccessEntry struct {
	ID         uuid.UUID  `json:"id"`
	Action     string     `json:"action" enum:"nominated,accepted,declined,removed,sections_changed,requested,denied,request_cancelled,released,viewed,downloaded,shared,share_revoked,revoked,check_in_sent,checked_in,rules_saved"`
	ActorName  *string    `json:"actor_name,omitempty" doc:"Who did it (you, a contact, or empty for Montra)"`
	ActorIsMe  bool       `json:"actor_is_me"`
	ContactID  *uuid.UUID `json:"contact_id,omitempty"`
	SnapshotID *uuid.UUID `json:"snapshot_id,omitempty"`
	Attempt    *int16     `json:"attempt,omitempty" doc:"check_in_sent: attempt 1-3"`
	At         time.Time  `json:"at"`
}

// AccessLog lists the owner's access log, newest first (at most limit
// rows, before an optional time).
func (s *Service) AccessLog(ctx context.Context, limit int, before *time.Time) ([]MoneyMapAccessEntry, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	out := []MoneyMapAccessEntry{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := loadMap(ctx, tx, uid, false); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select l.id, l.action, l.actor_user_id, case when l.actor_user_id is null then null
			else montra.money_map_party_name(l.actor_user_id) end, l.contact_id, l.snapshot_id, l.attempt, l.at
			from money_map_access_log l where l.owner_user_id = $1 and ($2::timestamptz is null or l.at < $2)
			order by l.at desc, l.id desc limit $3`, uid, before, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e MoneyMapAccessEntry
			var actor *uuid.UUID
			if err := rows.Scan(&e.ID, &e.Action, &actor, &e.ActorName, &e.ContactID, &e.SnapshotID, &e.Attempt, &e.At); err != nil {
				return err
			}
			e.ActorIsMe = actor != nil && *actor == uid
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, database.MapError(err)
}
