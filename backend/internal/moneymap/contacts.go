package moneymap

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
)

// MoneyMapShare is a live copy a contact can open.
type MoneyMapShare struct {
	SnapshotID uuid.UUID `json:"snapshot_id"`
	Kind       string    `json:"kind" enum:"release,manual" doc:"manual: shared now (revocable)"`
	TakenAt    time.Time `json:"taken_at"`
}

// MoneyMapContact is a trusted contact (owner side).
type MoneyMapContact struct {
	ID           uuid.UUID      `json:"id"`
	UserID       uuid.UUID      `json:"user_id"`
	DisplayName  string         `json:"display_name"`
	Status       string         `json:"status" enum:"invited,accepted,declined,removed"`
	Sections     []string       `json:"sections" enum:"accounts,insurance,investments,liabilities,owed_to_me,recurring,valuables,people,letter"`
	InvitedAt    time.Time      `json:"invited_at"`
	RespondedAt  *time.Time     `json:"responded_at,omitempty" doc:"Accepted or declined on"`
	BlockedUntil *time.Time     `json:"request_blocked_until,omitempty" doc:"A denied request blocks new requests until this time"`
	Share        *MoneyMapShare `json:"share,omitempty" doc:"The copy they can open now, if any"`
	Version      int32          `json:"version"`
}

// MoneyMapRequest is a contact's "Request access".
type MoneyMapRequest struct {
	ID          uuid.UUID  `json:"id"`
	ContactID   uuid.UUID  `json:"contact_id"`
	ContactName string     `json:"contact_name"`
	Status      string     `json:"status" enum:"pending,denied,cancelled,released"`
	Note        *string    `json:"note,omitempty" doc:"The contact's note, e.g. \"He's in hospital\""`
	RequestedAt time.Time  `json:"requested_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
}

const contactCols = `c.id, c.contact_user_id, c.status, c.sections, c.invited_at, c.responded_at, c.request_blocked_until, c.version,
	coalesce(montra.money_map_party_name(c.contact_user_id), 'Montra user'),
	(select s.id from money_map_snapshots s where s.contact_id = c.id and s.revoked_at is null order by s.taken_at desc limit 1),
	(select s.kind from money_map_snapshots s where s.contact_id = c.id and s.revoked_at is null order by s.taken_at desc limit 1),
	(select s.taken_at from money_map_snapshots s where s.contact_id = c.id and s.revoked_at is null order by s.taken_at desc limit 1)`

func scanContact(r pgx.Row) (*MoneyMapContact, error) {
	var c MoneyMapContact
	var sid *uuid.UUID
	var kind *string
	var taken *time.Time
	if err := r.Scan(&c.ID, &c.UserID, &c.Status, &c.Sections, &c.InvitedAt, &c.RespondedAt, &c.BlockedUntil, &c.Version, &c.DisplayName,
		&sid, &kind, &taken); err != nil {
		return nil, err
	}
	if sid != nil {
		c.Share = &MoneyMapShare{SnapshotID: *sid, Kind: *kind, TakenAt: *taken}
	}
	return &c, nil
}

// contacts lists the map's active contacts (invited and accepted).
func (s *Service) contacts(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]MoneyMapContact, error) {
	rows, err := tx.Query(ctx, `select `+contactCols+` from money_map_contacts c where c.owner_user_id = $1 and c.status in ('invited','accepted')
		order by c.invited_at, c.id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MoneyMapContact{}
	for rows.Next() {
		c, err := scanContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

func (s *Service) contact(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (*MoneyMapContact, error) {
	q := `select ` + contactCols + ` from money_map_contacts c where c.id = $1 and c.owner_user_id = $2 and c.status in ('invited','accepted')`
	if lock {
		q += ` for update of c`
	}
	c, err := scanContact(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("contact")
	}
	return c, err
}

// requests lists pending requests of the current cycle.
func (s *Service) requests(ctx context.Context, tx pgx.Tx, uid uuid.UUID, cycle int32) ([]MoneyMapRequest, error) {
	rows, err := tx.Query(ctx, `select r.id, r.contact_id, coalesce(montra.money_map_party_name(c.contact_user_id), 'Montra user'), r.status,
		r.note_ciphertext, r.note_key_id, r.requested_at, r.decided_at
		from money_map_requests r join money_map_contacts c on c.id = r.contact_id
		where r.owner_user_id = $1 and r.cycle = $2 and r.status = 'pending' order by r.requested_at, r.id`, uid, cycle)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MoneyMapRequest{}
	for rows.Next() {
		var r MoneyMapRequest
		var ct []byte
		var kid *string
		if err := rows.Scan(&r.ID, &r.ContactID, &r.ContactName, &r.Status, &ct, &kid, &r.RequestedAt, &r.DecidedAt); err != nil {
			return nil, err
		}
		if ct != nil && kid != nil {
			var note string
			if err := s.open("request", r.ID, ct, *kid, &note); err != nil {
				return nil, apperr.Internal(err)
			}
			r.Note = &note
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func cleanSections(field string, l []string) ([]string, error) {
	seen := map[string]bool{}
	for _, k := range l {
		if !mm.ValidSection(k) {
			return nil, apperr.FieldError(field, "Choose sections of your Money Map.")
		}
		seen[k] = true
	}
	if len(seen) == 0 {
		return nil, apperr.FieldCode(field, "required", "Choose at least one section they can see.", nil)
	}
	out := make([]string, 0, len(seen))
	for _, k := range mm.Sections {
		if seen[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

// MoneyMapContactInput nominates a Montra friend.
type MoneyMapContactInput struct {
	UserID   uuid.UUID `json:"user_id" doc:"A Montra friend (404 for anyone else)"`
	Sections []string  `json:"sections" minItems:"1" maxItems:"9" enum:"accounts,insurance,investments,liabilities,owed_to_me,recurring,valuables,people,letter"`
}

// MoneyMapContactPatch changes which sections a contact can see.
type MoneyMapContactPatch struct {
	Version  int32    `json:"version" minimum:"1"`
	Sections []string `json:"sections" minItems:"1" maxItems:"9" enum:"accounts,insurance,investments,liabilities,owed_to_me,recurring,valuables,people,letter"`
}

// AddContact nominates a trusted contact (idempotent). They are told
// "{name} has named you as a trusted contact." and see nothing else.
func (s *Service) AddContact(ctx context.Context, key string, in MoneyMapContactInput) (*MoneyMapContact, bool, error) {
	sections, err := cleanSections("body.sections", in.Sections)
	if err != nil {
		return nil, false, err
	}
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, false, err
	}
	var out *MoneyMapContact
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var id uuid.UUID
		id, replayed, err = s.idem(ctx, tx, uid, key, "money_map.contacts.create", in, func() (uuid.UUID, error) {
			if _, err := loadMap(ctx, tx, uid, true); err != nil {
				return uuid.Nil, err
			}
			if in.UserID == uid {
				return uuid.Nil, apperr.FieldError("body.user_id", "Choose someone other than yourself.")
			}
			var active, blocked, friends bool
			if err := tx.QueryRow(ctx, `select montra.user_is_active($1), montra.is_blocked_between($1, $2), montra.are_connected($2, $1)`,
				in.UserID, uid).Scan(&active, &blocked, &friends); err != nil {
				return uuid.Nil, err
			}
			if !active || blocked || !friends {
				return uuid.Nil, apperr.NotFound("user")
			}
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from money_map_contacts where owner_user_id = $1 and status in ('invited','accepted')`,
				uid).Scan(&n); err != nil {
				return uuid.Nil, err
			}
			if n >= mm.MaxContacts {
				return uuid.Nil, apperr.Rule("contact_limit_reached", "You can name up to 3 trusted contacts.", map[string]string{"max": "3"})
			}
			now := s.now()
			id := uuid.New()
			_, err := tx.Exec(ctx, `insert into money_map_contacts (id, owner_user_id, contact_user_id, sections, invited_at) values ($1,$2,$3,$4,$5)`,
				id, uid, in.UserID, sections, now)
			if database.IsUniqueViolation(err, "money_map_contacts_active_key") {
				return uuid.Nil, apperr.ConflictCode("already_contact", "This person is already one of your trusted contacts.", nil)
			}
			if err != nil {
				return uuid.Nil, err
			}
			if err := logAccess(ctx, tx, uid, &uid, &id, nil, "nominated", nil, now); err != nil {
				return uuid.Nil, err
			}
			if err := record(ctx, tx, uid, uid, "money_map_contact", &id, "nominated", map[string]any{"sections": sections}); err != nil {
				return uuid.Nil, err
			}
			return id, emit(ctx, tx, uid, in.UserID, NoticeNamed, id)
		})
		if err != nil {
			return err
		}
		// A replayed nomination that was removed since answers 404.
		out, err = s.contact(ctx, tx, uid, id, false)
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return out, replayed, nil
}

// UpdateContact changes which sections a contact can see (a copy they
// already have is not changed; share again to refresh it).
func (s *Service) UpdateContact(ctx context.Context, id uuid.UUID, in MoneyMapContactPatch) (*MoneyMapContact, error) {
	sections, err := cleanSections("body.sections", in.Sections)
	if err != nil {
		return nil, err
	}
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapContact
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := s.contact(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if c.Version != in.Version {
			return apperr.VersionConflict()
		}
		if _, err := tx.Exec(ctx, `update money_map_contacts set sections = $3, version = version + 1 where id = $1 and owner_user_id = $2`,
			id, uid, sections); err != nil {
			return err
		}
		if err := logAccess(ctx, tx, uid, &uid, &id, nil, "sections_changed", nil, s.now()); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, uid, "money_map_contact", &id, "sections_changed", map[string]any{"sections": sections}); err != nil {
			return err
		}
		out, err = s.contact(ctx, tx, uid, id, false)
		return err
	})
	return out, database.MapError(err)
}

// activeContacts counts the contacts who can still ask: invited or
// accepted, and not blocked either way.
func activeContacts(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `select count(*) from money_map_contacts c where c.owner_user_id = $1 and c.status in ('invited','accepted')
		and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id)`, uid).Scan(&n)
	return n, err
}

// fitRequestMode keeps "two contacts must both ask" possible (gap 11,
// ADR-054). When fewer than two contacts who can ask remain (the owner
// removed one, one declined, deleted their account or is blocked), who can
// ask switches to any one contact, the change is audited and the owner is
// told (NoticeModeChanged). Contacts cannot be stopped from leaving, so the
// rule adapts instead of leaving the map stuck in contact_may_request. With
// startWaiting (the owner is not active), a request already made in this
// cycle then starts the waiting period, exactly as it would have under any
// one. actor is nil for Montra (the scan or a contact's decline). m is
// updated in place.
func (s *Service) fitRequestMode(ctx context.Context, tx pgx.Tx, uid uuid.UUID, actor *uuid.UUID, m *mapRow, now time.Time, reason string,
	startWaiting bool) (switched, started bool, err error) {
	if m.RequestMode != mm.ModeTwoRequired {
		return false, false, nil
	}
	n, err := activeContacts(ctx, tx, uid)
	if err != nil || n >= mm.RequestsNeeded(mm.ModeTwoRequired) {
		return false, false, err
	}
	if _, err := tx.Exec(ctx, `update money_maps set request_mode = $2, rules_updated_at = $3, version = version + 1 where user_id = $1`,
		uid, mm.ModeAnyOne, now); err != nil {
		return false, false, err
	}
	m.RequestMode = mm.ModeAnyOne
	kind := "user"
	if actor == nil {
		kind = "system"
	}
	if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: actor, ActorKind: kind, EntityType: "money_map", EntityID: &uid,
		Action: "request_mode_changed", Changes: map[string]any{"from": mm.ModeTwoRequired, "to": mm.ModeAnyOne, "reason": reason,
			"contacts": n}}); err != nil {
		return true, false, err
	}
	if err := emitOwner(ctx, tx, uid, NoticeModeChanged); err != nil {
		return true, false, err
	}
	if !startWaiting || m.State != mm.ContactMayRequest {
		return true, false, nil
	}
	var asked int
	if err := tx.QueryRow(ctx, `select count(distinct r.contact_id) from money_map_requests r
		join money_map_contacts c on c.id = r.contact_id and c.status = 'accepted'
		where r.owner_user_id = $1 and r.cycle = $2 and r.status = 'pending'`, uid, m.Cycle).Scan(&asked); err != nil {
		return true, false, err
	}
	if !mm.ReadyForWaiting(mm.ModeAnyOne, asked) {
		return true, false, nil
	}
	ends := now.Add(time.Duration(m.WaitingDays) * 24 * time.Hour)
	if _, err := tx.Exec(ctx, `update money_maps set state = $2, state_changed_at = $3, waiting_started_at = $3, waiting_ends_at = $4,
		version = version + 1 where user_id = $1`, uid, mm.WaitingPeriod, now, ends); err != nil {
		return true, false, err
	}
	m.State, m.StateChangedAt, m.WaitingStartedAt, m.WaitingEndsAt = mm.WaitingPeriod, now, &now, &ends
	return true, true, nil
}

// RemoveContact removes a contact: any copy they had is revoked at once,
// their pending request is cancelled and they are told "You're no longer
// a trusted contact for {name}." When two contacts must both ask and fewer
// than two remain, who can ask switches to any one contact and the owner
// is told (fitRequestMode).
func (s *Service) RemoveContact(ctx context.Context, id uuid.UUID, version int32) error {
	uid, err := userCtx(ctx)
	if err != nil {
		return err
	}
	return database.MapError(s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		// The map first, then the contact: the same lock order as a contact's request.
		m, err := loadMap(ctx, tx, uid, true)
		if apperr.HasDetail(err, "money_map_not_started") {
			return apperr.NotFound("contact")
		}
		if err != nil {
			return err
		}
		c, err := s.contact(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if c.Version != version {
			return apperr.VersionConflict()
		}
		now := s.now()
		if _, err := tx.Exec(ctx, `update money_map_contacts set status = 'removed', removed_at = $3, version = version + 1
			where id = $1 and owner_user_id = $2`, id, uid, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update money_map_requests set status = 'cancelled', decided_at = $3 where contact_id = $1 and owner_user_id = $2
			and status = 'pending'`, id, uid, now); err != nil {
			return err
		}
		if _, err := revokeSnapshots(ctx, tx, uid, &id, "", now); err != nil {
			return err
		}
		if err := logAccess(ctx, tx, uid, &uid, &id, nil, "removed", nil, now); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, uid, "money_map_contact", &id, "removed", nil); err != nil {
			return err
		}
		// The owner is active (re-authenticated): no waiting period starts here.
		if _, _, err := s.fitRequestMode(ctx, tx, uid, &uid, m, now, "contact_removed", false); err != nil {
			return err
		}
		return emit(ctx, tx, uid, c.UserID, NoticeRemoved, id)
	}))
}

// revokeSnapshots revokes live copies (one contact's, or all of a kind) at
// once and wipes their content. It returns the contacts affected.
func revokeSnapshots(ctx context.Context, tx pgx.Tx, uid uuid.UUID, contact *uuid.UUID, kind string, now time.Time) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `update money_map_snapshots set revoked_at = $4, content_ciphertext = null, content_key_id = null
		where owner_user_id = $1 and revoked_at is null and ($2::uuid is null or contact_id = $2) and ($3 = '' or kind = $3)
		returning contact_user_id`, uid, contact, kind, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for rows.Next() {
		var u uuid.UUID
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out, rows.Err()
}

// Preview builds exactly what a contact would see now.
func (s *Service) Preview(ctx context.Context, id uuid.UUID) (*MoneyMapDocument, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapDocument
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := s.contact(ctx, tx, uid, id, false)
		if err != nil {
			return err
		}
		out, err = s.buildDocument(ctx, tx, uid, c.Sections, "preview", s.now())
		return err
	})
	return out, database.MapError(err)
}

// Share shares the map now with an accepted contact (no release needed):
// a snapshot of their sections, revocable at any time. Sharing again
// replaces the earlier copy.
func (s *Service) Share(ctx context.Context, id uuid.UUID) (*MoneyMapContact, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapContact
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := loadMap(ctx, tx, uid, true); err != nil {
			return err
		}
		c, err := s.contact(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if c.Status != mm.ContactAccepted {
			return apperr.Rule("contact_not_accepted", "They have not accepted yet.", nil)
		}
		now := s.now()
		doc, err := s.buildDocument(ctx, tx, uid, c.Sections, "manual", now)
		if err != nil {
			return err
		}
		if _, err := revokeSnapshots(ctx, tx, uid, &id, "manual", now); err != nil {
			return err
		}
		sid := uuid.New()
		ct, kid, err := s.seal("snapshot", sid, doc)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into money_map_snapshots (id, owner_user_id, contact_id, contact_user_id, owner_name, kind, sections,
			content_ciphertext, content_key_id, taken_at) values ($1,$2,$3,$4,$5,'manual',$6,$7,$8,$9)`,
			sid, uid, id, c.UserID, doc.OwnerName, c.Sections, ct, kid, now); err != nil {
			return err
		}
		if err := logAccess(ctx, tx, uid, &uid, &id, &sid, "shared", nil, now); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, uid, "money_map_contact", &id, "shared", map[string]any{"sections": c.Sections}); err != nil {
			return err
		}
		if err := emit(ctx, tx, uid, c.UserID, NoticeShared, id); err != nil {
			return err
		}
		out, err = s.contact(ctx, tx, uid, id, false)
		return err
	})
	return out, database.MapError(err)
}

// Unshare revokes a copy shared now: access ends at once (a release copy is
// revoked with POST /money-map/revoke).
func (s *Service) Unshare(ctx context.Context, id uuid.UUID) (*MoneyMapContact, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out *MoneyMapContact
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		c, err := s.contact(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		now := s.now()
		users, err := revokeSnapshots(ctx, tx, uid, &id, "manual", now)
		if err != nil {
			return err
		}
		if len(users) == 0 {
			return apperr.Rule("nothing_shared", "Nothing is shared with this contact.", nil)
		}
		if err := logAccess(ctx, tx, uid, &uid, &id, nil, "share_revoked", nil, now); err != nil {
			return err
		}
		if err := record(ctx, tx, uid, uid, "money_map_contact", &id, "share_revoked", nil); err != nil {
			return err
		}
		if err := emit(ctx, tx, uid, c.UserID, NoticeWithdrawn, id); err != nil {
			return err
		}
		out, err = s.contact(ctx, tx, uid, id, false)
		return err
	})
	return out, database.MapError(err)
}
