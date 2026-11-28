package moneymap

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// MoneyMapTrustedPerson is someone who named the caller as a trusted
// contact ("People who trust you"). Nothing here depends on what their
// map holds: before release a contact sees the person's name only.
type MoneyMapTrustedPerson struct {
	ContactID    *uuid.UUID `json:"contact_id,omitempty" doc:"Absent when the person's account was deleted and only a released copy remains (for 90 days)"`
	OwnerUserID  uuid.UUID  `json:"owner_user_id"`
	OwnerName    string     `json:"owner_name"`
	Status       string     `json:"status" enum:"invited,accepted,declined" doc:"declined only in the answer to a decline"`
	State        string     `json:"state" enum:"nothing_visible,can_request,waiting,released"`
	CanRequest   bool       `json:"can_request"`
	Requested    bool       `json:"requested" doc:"You asked in the current cycle"`
	BlockedUntil *time.Time `json:"request_blocked_until,omitempty" doc:"Your request was denied: you can ask again after this time"`
	SnapshotID   *uuid.UUID `json:"snapshot_id,omitempty" doc:"Open it with GET /money-map/snapshots/{id}"`
	SnapshotKind *string    `json:"snapshot_kind,omitempty" enum:"release,manual"`
	SnapshotAt   *time.Time `json:"snapshot_at,omitempty"`
	InvitedAt    time.Time  `json:"invited_at"`
	RespondedAt  *time.Time `json:"responded_at,omitempty"`
	Version      int32      `json:"version"`
}

type trustedRow struct {
	contactID   *uuid.UUID
	owner       uuid.UUID
	ownerName   string
	status      string
	mapState    string
	cycle       int32
	mode        string
	requested   bool
	requestID   *uuid.UUID
	blocked     *time.Time
	invitedAt   time.Time
	respondedAt *time.Time
	version     int32
	snapID      *uuid.UUID
	snapKind    *string
	snapAt      *time.Time
}

func (s *Service) trustedRows(ctx context.Context, tx pgx.Tx, contact *uuid.UUID) ([]trustedRow, error) {
	rows, err := tx.Query(ctx, `select contact_id, owner_user_id, owner_name, status, map_state, map_cycle, request_mode, requested_this_cycle,
		my_request_id, blocked_until, invited_at, responded_at, version, snapshot_id, snapshot_kind, snapshot_taken_at
		from montra.money_map_contact_rows($1) order by owner_name, invited_at`, contact)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []trustedRow
	for rows.Next() {
		var r trustedRow
		if err := rows.Scan(&r.contactID, &r.owner, &r.ownerName, &r.status, &r.mapState, &r.cycle, &r.mode, &r.requested, &r.requestID,
			&r.blocked, &r.invitedAt, &r.respondedAt, &r.version, &r.snapID, &r.snapKind, &r.snapAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) trustedDTO(r trustedRow, now time.Time) MoneyMapTrustedPerson {
	blocked := r.blocked != nil && now.Before(*r.blocked)
	p := MoneyMapTrustedPerson{ContactID: r.contactID, OwnerUserID: r.owner, OwnerName: r.ownerName, Status: r.status, Requested: r.requested,
		InvitedAt: r.invitedAt, RespondedAt: r.respondedAt, Version: r.version, SnapshotID: r.snapID, SnapshotKind: r.snapKind, SnapshotAt: r.snapAt}
	if blocked {
		p.BlockedUntil = r.blocked
	}
	p.State = mm.ContactView(r.status, r.mapState, r.snapID != nil, r.requested, blocked)
	p.CanRequest = mm.CanRequest(mm.RequestCheck{ContactStatus: r.status, MapState: r.mapState, RequestedThisCycle: r.requested,
		BlockedUntil: r.blocked}, now) == ""
	return p
}

// Trusted lists the people who named the caller as a trusted contact.
func (s *Service) Trusted(ctx context.Context) ([]MoneyMapTrustedPerson, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	out := []MoneyMapTrustedPerson{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := s.trustedRows(ctx, tx, nil)
		if err != nil {
			return err
		}
		now := s.now()
		for _, r := range rows {
			out = append(out, s.trustedDTO(r, now))
		}
		return nil
	})
	return out, database.MapError(err)
}

func (s *Service) trustedOne(ctx context.Context, tx pgx.Tx, id uuid.UUID) (*trustedRow, error) {
	rows, err := s.trustedRows(ctx, tx, &id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("trusted contact")
	}
	return &rows[0], nil
}

// MoneyMapTrustedResponse accepts or declines.
type MoneyMapTrustedResponse struct {
	Version int32 `json:"version" minimum:"1"`
}

// Respond accepts or declines an invitation (from invited only).
func (s *Service) Respond(ctx context.Context, id uuid.UUID, accept bool, version int32) (*MoneyMapTrustedPerson, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapTrustedPerson
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `select montra.money_map_contact_lock($1)`, id).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return apperr.NotFound("trusted contact")
		}
		r, err := s.trustedOne(ctx, tx, id)
		if err != nil {
			return err
		}
		if r.version != version {
			return apperr.VersionConflict()
		}
		if r.status != mm.ContactInvited {
			return apperr.ConflictCode("already_answered", "You already answered.", nil)
		}
		var v *int32
		if err := tx.QueryRow(ctx, `select montra.money_map_contact_respond($1, $2, $3)`, id, accept, s.now()).Scan(&v); err != nil {
			return err
		}
		if v == nil {
			return apperr.NotFound("trusted contact")
		}
		action := "declined"
		if accept {
			action = "accepted"
		}
		if err := record(ctx, tx, r.owner, uid, "money_map_contact", &id, action, nil); err != nil {
			return err
		}
		if !accept && r.mode == mm.ModeTwoRequired {
			// The owner may be left with one contact: re-check who can ask (JobRecheck).
			if err := emitContactsChanged(ctx, tx, r.owner); err != nil {
				return err
			}
		}
		if !accept {
			// A declined invitation disappears from the list.
			out = &MoneyMapTrustedPerson{ContactID: &id, OwnerUserID: r.owner, OwnerName: r.ownerName, Status: mm.ContactDeclined,
				State: mm.SeeNothing, InvitedAt: r.invitedAt, Version: *v}
			return nil
		}
		r, err = s.trustedOne(ctx, tx, id)
		if err != nil {
			return err
		}
		d := s.trustedDTO(*r, s.now())
		out = &d
		return nil
	})
	return out, database.MapError(err)
}

// MoneyMapAccessRequest is "Request access".
type MoneyMapAccessRequest struct {
	Note string `json:"note,omitempty" maxLength:"500" doc:"Optional, e.g. \"He's in hospital\" (checked for secrets; encrypted)"`
}

// Request asks for access: once per cycle, while contacts may request,
// never within 30 days of a denial. The person is told on every channel,
// ignoring quiet hours, and can deny during the waiting period. In
// two-contact mode the waiting period starts once both have asked.
func (s *Service) Request(ctx context.Context, key string, id uuid.UUID, in MoneyMapAccessRequest) (*MoneyMapTrustedPerson, bool, error) {
	note, err := cleanText("body.note", &in.Note, 500)
	if err != nil {
		return nil, false, err
	}
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out *MoneyMapTrustedPerson
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		_, replayed, err = s.idem(ctx, tx, uid, key, "money_map.request", map[string]any{"contact": id, "note": in.Note}, func() (uuid.UUID, error) {
			var ok bool
			if err := tx.QueryRow(ctx, `select montra.money_map_contact_lock($1)`, id).Scan(&ok); err != nil {
				return uuid.Nil, err
			}
			if !ok {
				return uuid.Nil, apperr.NotFound("trusted contact")
			}
			r, err := s.trustedOne(ctx, tx, id)
			if err != nil {
				return uuid.Nil, err
			}
			now := s.now()
			if reason := mm.CanRequest(mm.RequestCheck{ContactStatus: r.status, MapState: r.mapState, RequestedThisCycle: r.requested,
				BlockedUntil: r.blocked}, now); reason != "" {
				return uuid.Nil, requestRefused(reason)
			}
			rid := uuid.New()
			var ct []byte
			var kid *string
			if note != nil {
				c, k, err := s.seal("request", rid, *note)
				if err != nil {
					return uuid.Nil, err
				}
				ct, kid = c, &k
			}
			var count *int32
			if err := tx.QueryRow(ctx, `select montra.money_map_contact_request($1, $2, $3, $4, $5, $6)`, id, rid, r.cycle, ct, kid, now).
				Scan(&count); err != nil {
				if database.IsUniqueViolation(err, "money_map_requests_cycle_key") {
					return uuid.Nil, requestRefused(mm.RefuseAlreadyRequested)
				}
				return uuid.Nil, err
			}
			if count == nil {
				return uuid.Nil, requestRefused(mm.RefuseNotRequestable)
			}
			if err := record(ctx, tx, r.owner, uid, "money_map_request", &rid, "requested", nil); err != nil {
				return uuid.Nil, err
			}
			if err := emit(ctx, tx, uid, r.owner, NoticeRequested, id); err != nil {
				return uuid.Nil, err
			}
			if mm.ReadyForWaiting(r.mode, int(*count)) {
				// The waiting period (the owner's setting) is applied by the narrow function.
				var started bool
				if err := tx.QueryRow(ctx, `select montra.money_map_contact_begin_waiting($1, $2, $3)`, id, r.cycle, now).Scan(&started); err != nil {
					return uuid.Nil, err
				}
			}
			return rid, nil
		})
		if err != nil {
			return err
		}
		r, err := s.trustedOne(ctx, tx, id)
		if err != nil {
			return err
		}
		d := s.trustedDTO(*r, s.now())
		out = &d
		return nil
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return out, replayed, nil
}

func requestRefused(reason string) error {
	switch reason {
	case mm.RefuseAlreadyRequested:
		return apperr.ConflictCode("already_requested", "You already asked. Each contact can ask once.", nil)
	case mm.RefuseBlocked:
		return apperr.Rule("request_blocked", "Your earlier request was denied. You can ask again later.", nil)
	case mm.RefuseNotAccepted:
		return apperr.Rule("contact_not_accepted", "Accept first to be able to ask.", nil)
	}
	return apperr.Rule("not_requestable", "You can't request access now.", nil)
}

// Snapshot opens a copy shared with the caller (logged as a view).
func (s *Service) Snapshot(ctx context.Context, id uuid.UUID) (*MoneyMapDocument, error) {
	doc, _, err := s.readSnapshot(ctx, id, "viewed")
	return doc, err
}

// SnapshotPDF downloads a copy as a PDF watermarked with the caller's name
// and the date (logged as a download). It is streamed in the response;
// there is no public link.
func (s *Service) SnapshotPDF(ctx context.Context, id uuid.UUID) ([]byte, string, error) {
	doc, name, err := s.readSnapshot(ctx, id, "downloaded")
	if err != nil {
		return nil, "", err
	}
	now := s.now()
	b, err := pdf(doc, name, now)
	if err != nil {
		return nil, "", apperr.Internal(err)
	}
	return b, "money-map-" + slug(doc.OwnerName) + "-" + now.UTC().Format("2006-01-02") + ".pdf", nil
}

func (s *Service) readSnapshot(ctx context.Context, id uuid.UUID, action string) (*MoneyMapDocument, string, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, "", err
	}
	var doc MoneyMapDocument
	var name string
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var sid uuid.UUID
		var ct []byte
		var kid string
		err := tx.QueryRow(ctx, `select id, content_ciphertext, content_key_id from montra.money_map_snapshot_read($1)`, id).Scan(&sid, &ct, &kid)
		if database.IsNoRows(err) {
			return apperr.NotFound("snapshot")
		}
		if err != nil {
			return err
		}
		if err := s.open("snapshot", sid, ct, kid, &doc); err != nil {
			return apperr.Internal(err)
		}
		// Copies taken before a check was tightened are masked on the way out
		// too, for the view and the PDF alike.
		maskDocument(&doc)
		var logged bool
		if err := tx.QueryRow(ctx, `select montra.money_map_snapshot_log($1, $2, $3)`, id, action, s.now()).Scan(&logged); err != nil {
			return err
		}
		if !logged {
			return apperr.NotFound("snapshot")
		}
		name, err = ownerName(ctx, tx, uid)
		return err
	})
	if err != nil {
		return nil, "", database.MapError(err)
	}
	return &doc, name, nil
}

func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
		if b.Len() >= 40 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "copy"
	}
	return out
}
