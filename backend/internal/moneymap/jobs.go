package moneymap

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	mm "montra/backend/internal/domain/moneymap"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
)

// Job types.
const (
	JobNotify   = "money_map.notify"  // one safe notification to the other person (or the owner)
	JobScan     = "money_map.scan"    // inactivity, check-ins, waiting-period expiry and release
	JobReview   = "money_map.review"  // "Review your Money Map." every six months
	JobPurge    = "money_map.purge"   // released copies 90 days after the owner's account deletion
	JobRecheck  = "money_map.recheck" // one map after a contact declined: "two contacts must both ask" still possible
	EventNotify = "money_map.notify"
	// EventContactsChanged is emitted when a contact leaves a map from their
	// side (a decline); JobRecheck re-checks who can ask.
	EventContactsChanged = "money_map.contacts_changed"
)

// Batch sizes of the scan and the review reminders: one transaction reads
// at most this many maps, and a run continues batch after batch until
// every map is done.
const (
	DefaultScanBatch   = 500
	DefaultReviewBatch = 500
)

// NotificationCategory is the preference category of every Money Map
// notification.
const NotificationCategory = "money_map"

// Notices sent through the outbox (from an API request).
const (
	NoticeNamed       = "named"
	NoticeRemoved     = "removed"
	NoticeNotReleased = "not_released"
	NoticeWithdrawn   = "withdrawn"
	NoticeShared      = "shared"
	NoticeRequested   = "requested"
	// NoticeModeChanged tells the owner that "two contacts must both ask"
	// became "any one" because fewer than two contacts remain (gap 11).
	NoticeModeChanged = "mode_changed"
)

// Safe texts (spec §8.8): never content, amounts or notes; %n is a display
// name. Deep links carry no IDs of content.
const (
	TextNamed       = "%n has named you as a trusted contact."
	TextRemoved     = "You're no longer a trusted contact for %n."
	TextCheckIn     = "Are you okay? Tap to confirm it's you."
	TextRequested   = "Someone requested access to your Money Map."
	TextRequestBody = "If this is a mistake, deny it."
	TextReleased    = "%n's Money Map is now available to you."
	TextNotReleased = "Access to %n's Money Map was not released."
	TextWithdrawn   = "Access to %n's Money Map was withdrawn."
	TextReview      = "Review your Money Map."
	TextCanRequest  = "You can now request access to %n's Money Map."
	TextModeChanged = "Who can ask for your Money Map changed."
	BodyModeChanged = "Fewer than two trusted contacts remain, so any one contact can now ask. Open Money Map in Montra to review it."
	BodyContact     = "Open People who trust you in Montra."
	BodyOwner       = "Open Money Map in Montra."
)

const (
	linkOwner   = "/money-map"
	linkTrusted = "/money-map/trusted"
)

type notifyPayload struct {
	Kind        string    `json:"kind"`
	ActorID     uuid.UUID `json:"actor_id"`
	RecipientID uuid.UUID `json:"recipient_id"`
	ContactID   uuid.UUID `json:"contact_id"`
	EventID     int64     `json:"event_id"`
}

// emit records a notice for another person (delivered by JobNotify).
func emit(ctx context.Context, tx pgx.Tx, actor, recipient uuid.UUID, kind string, contactID uuid.UUID) error {
	if actor == recipient {
		return nil
	}
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventNotify, AggregateType: "money_map_contact", AggregateID: contactID, UserID: &recipient,
		Payload: map[string]any{"kind": kind, "actor_id": actor, "recipient_id": recipient}})
}

// emitOwner records a notice for the owner about their own map (delivered
// by JobNotify; the map ID is the owner's user ID).
func emitOwner(ctx context.Context, tx pgx.Tx, owner uuid.UUID, kind string) error {
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventNotify, AggregateType: "money_map", AggregateID: owner, UserID: &owner,
		Payload: map[string]any{"kind": kind, "actor_id": owner, "recipient_id": owner}})
}

// emitContactsChanged asks for a re-check of the owner's map after a
// contact left it from their side (JobRecheck).
func emitContactsChanged(ctx context.Context, tx pgx.Tx, owner uuid.UUID) error {
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventContactsChanged, AggregateType: "money_map", AggregateID: owner, UserID: &owner,
		Payload: map[string]any{"owner_id": owner}})
}

type recheckPayload struct {
	OwnerID uuid.UUID `json:"owner_id"`
}

// OutboxRoutes maps Money Map events to the notify and re-check jobs.
func OutboxRoutes(relay *outbox.Relay) {
	relay.On(EventNotify, func(e outbox.Stored) []jobs.Spec {
		var p notifyPayload
		if e.AggregateID == nil || json.Unmarshal(e.Payload, &p) != nil || p.Kind == "" {
			return nil
		}
		p.ContactID, p.EventID = *e.AggregateID, e.ID
		return []jobs.Spec{{Type: JobNotify, UserID: &p.RecipientID, Payload: p, DedupeKey: "money_map.notify:" + strconv.FormatInt(e.ID, 10)}}
	})
	relay.On(EventContactsChanged, func(e outbox.Stored) []jobs.Spec {
		var p recheckPayload
		if json.Unmarshal(e.Payload, &p) != nil || p.OwnerID == uuid.Nil {
			return nil
		}
		return []jobs.Spec{{Type: JobRecheck, UserID: &p.OwnerID, Payload: p, DedupeKey: "money_map.recheck:" + strconv.FormatInt(e.ID, 10)}}
	})
}

// RegisterJobs registers Money Map jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobNotify, func(ctx context.Context, j jobs.Job) error {
		var p notifyPayload
		if err := j.Decode(&p); err != nil || p.Kind == "" {
			return jobs.Permanent(err)
		}
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return deliver(ctx, tx, p) })
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(4))
	reg.Register(JobScan, func(ctx context.Context, _ jobs.Job) error { return s.Scan(ctx) },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
	reg.Register(JobReview, func(ctx context.Context, _ jobs.Job) error { return s.ReviewReminders(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
	reg.Register(JobPurge, func(ctx context.Context, _ jobs.Job) error { return s.Purge(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
	reg.Register(JobRecheck, func(ctx context.Context, j jobs.Job) error {
		var p recheckPayload
		if err := j.Decode(&p); err != nil || p.OwnerID == uuid.Nil {
			return jobs.Permanent(err)
		}
		return s.Recheck(ctx, p.OwnerID)
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(4))
}

func fill(t, name string) string { return strings.ReplaceAll(t, "%n", name) }

func displayName(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select coalesce((select display_name from profiles where user_id = $1), 'Someone')`, uid).Scan(&name)
	return name, err
}

func activeUser(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from users where id = $1 and status = 'active')`, uid).Scan(&ok)
	return ok, err
}

// deliver re-checks at send time that the two people are still linked by
// the contact row, then creates the notification.
func deliver(ctx context.Context, tx pgx.Tx, p notifyPayload) error {
	if ok, err := activeUser(ctx, tx, p.RecipientID); err != nil || !ok {
		return err
	}
	if p.Kind == NoticeModeChanged {
		return deliverOwner(ctx, tx, p)
	}
	var linked bool
	owner, contact := p.ActorID, p.RecipientID
	if p.Kind == NoticeRequested {
		owner, contact = p.RecipientID, p.ActorID
	}
	if err := tx.QueryRow(ctx, `select exists (select 1 from money_map_contacts where id = $1 and owner_user_id = $2 and contact_user_id = $3)`,
		p.ContactID, owner, contact).Scan(&linked); err != nil {
		return err
	}
	if !linked {
		return nil
	}
	name, err := displayName(ctx, tx, owner)
	if err != nil {
		return err
	}
	n := notifications.Notification{UserID: p.RecipientID, Category: NotificationCategory, EventType: "money_map_" + p.Kind, Body: BodyContact,
		DeepLink: linkTrusted, Priority: "normal", DedupeKey: "money_map:" + strconv.FormatInt(p.EventID, 10)}
	switch p.Kind {
	case NoticeNamed:
		n.Title, n.Priority = fill(TextNamed, name), "high"
	case NoticeRemoved:
		n.Title = fill(TextRemoved, name)
	case NoticeNotReleased:
		n.Title = fill(TextNotReleased, name)
	case NoticeWithdrawn:
		n.Title = fill(TextWithdrawn, name)
	case NoticeShared:
		n.Title, n.Priority = fill(TextReleased, name), "high"
	case NoticeRequested:
		// Urgent: every channel, ignoring quiet hours (critical priority).
		n.Title, n.Body, n.DeepLink, n.Priority, n.AllChannels = TextRequested, TextRequestBody, linkOwner, "critical", true
	default:
		return nil
	}
	_, _, err = notifications.Create(ctx, tx, n)
	return err
}

// deliverOwner sends a notice about the owner's own map, while the map
// still exists.
func deliverOwner(ctx context.Context, tx pgx.Tx, p notifyPayload) error {
	var started bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from money_maps where user_id = $1)`, p.RecipientID).Scan(&started); err != nil || !started {
		return err
	}
	_, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: p.RecipientID, Category: NotificationCategory,
		EventType: "money_map_" + p.Kind, Title: TextModeChanged, Body: BodyModeChanged, DeepLink: linkOwner, Priority: "high",
		DedupeKey: "money_map:" + strconv.FormatInt(p.EventID, 10)})
	return err
}

// ---------------------------------------------------------------- scan

// activity reads the owner's latest sign-in, session use and check-in.
func activity(ctx context.Context, tx pgx.Tx, m *mapRow) (mm.Activity, error) {
	var a mm.Activity
	var login *time.Time
	if err := tx.QueryRow(ctx, `select (select last_login_at from users where id = $1),
		(select max(last_seen_at) from user_sessions where user_id = $1)`, m.UserID).Scan(&login, &a.LastSessionSeen); err != nil {
		return a, err
	}
	for _, t := range []*time.Time{login, a.LastSessionSeen, m.LastCheckInAt, m.RulesSavedAt} {
		if t != nil && t.After(a.LastActive) {
			a.LastActive = *t
		}
	}
	return a, nil
}

func (s *Service) scanBatch() int {
	if s.ScanBatch > 0 {
		return s.ScanBatch
	}
	return DefaultScanBatch
}

func (s *Service) reviewBatch() int {
	if s.ReviewBatch > 0 {
		return s.ReviewBatch
	}
	return DefaultReviewBatch
}

// Scan advances every map with automatic release on, or with a cycle
// under way, by at most one step each run. Maps are read in batches of
// ScanBatch ordered by owner ID with a keyset cursor (the last ID of the
// previous batch), so every map is reached however many there are, and
// each map is advanced in its own transaction. One map's failure never
// stops the others; a cancelled run stops between maps (the next hourly
// run starts over). Times come from the service clock.
func (s *Service) Scan(ctx context.Context) error {
	var first error
	var after *uuid.UUID
	batch := s.scanBatch()
	for {
		ids, err := s.scanPage(ctx, after, batch)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := s.advance(ctx, id); err != nil {
				// One map never blocks the others; only a code is logged, never content.
				slog.ErrorContext(ctx, "money map scan step failed", slog.String("error_code", "money_map_scan_failed"))
				if first == nil {
					first = err
				}
			}
		}
		if len(ids) < batch {
			return first
		}
		last := ids[len(ids)-1]
		after = &last
	}
}

// scanPage reads the next batch of maps to advance, after the cursor.
func (s *Service) scanPage(ctx context.Context, after *uuid.UUID, limit int) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, limit)
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select m.user_id from money_maps m join users u on u.id = m.user_id
			where u.status = 'active' and (m.rules_enabled or m.state in ('check_in_pending','contact_may_request','waiting_period'))
			and ($1::uuid is null or m.user_id > $1) order by m.user_id limit $2`, after, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	return ids, err
}

func (s *Service) advance(ctx context.Context, uid uuid.UUID) error {
	var release bool
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		m, err := loadMap(ctx, tx, uid, true)
		if err != nil {
			return err
		}
		a, err := activity(ctx, tx, m)
		if err != nil {
			return err
		}
		now := s.now()
		step := mm.Advance(m.machine(), m.rules(), a, now)
		// Contacts can leave without the owner (a decline, a deleted account, a
		// block): "two contacts must both ask" falls back to any one so the map
		// never gets stuck. A waiting period it starts is this run's step.
		if _, started, err := s.fitRequestMode(ctx, tx, uid, nil, m, now, "contacts_changed", step.Kind != mm.StepCancel); err != nil || started {
			return err
		}
		switch step.Kind {
		case mm.StepCheckIn:
			return s.sendCheckIn(ctx, tx, m, step.Attempt, now)
		case mm.StepRequestable:
			return s.requestable(ctx, tx, m, now)
		case mm.StepCancel:
			return s.backToOwner(ctx, tx, uid, m, now, step.Reason)
		case mm.StepRelease:
			release = true
		}
		return nil
	})
	if err != nil || !release {
		return err
	}
	return s.release(ctx, uid)
}

func (s *Service) sendCheckIn(ctx context.Context, tx pgx.Tx, m *mapRow, attempt int, now time.Time) error {
	if attempt == 1 {
		if _, err := tx.Exec(ctx, `update money_maps set state = 'check_in_pending', state_changed_at = $2, cycle = cycle + 1,
			check_in_started_at = $2, check_ins_sent = 1, version = version + 1 where user_id = $1`, m.UserID, now); err != nil {
			return err
		}
	} else if _, err := tx.Exec(ctx, `update money_maps set check_ins_sent = $2 where user_id = $1`, m.UserID, attempt); err != nil {
		return err
	}
	a := int16(attempt)
	if err := logAccess(ctx, tx, m.UserID, nil, nil, nil, "check_in_sent", &a, now); err != nil {
		return err
	}
	cycle := m.Cycle
	if attempt == 1 {
		cycle++
	}
	_, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: m.UserID, Category: NotificationCategory,
		EventType: "money_map_check_in", Title: TextCheckIn, Body: BodyOwner, DeepLink: linkOwner, Priority: "high", AllChannels: true,
		DedupeKey: "money_map:check_in:" + m.UserID.String() + ":" + strconv.Itoa(int(cycle)) + ":" + strconv.Itoa(attempt)})
	return err
}

func (s *Service) requestable(ctx context.Context, tx pgx.Tx, m *mapRow, now time.Time) error {
	if _, err := tx.Exec(ctx, `update money_maps set state = 'contact_may_request', state_changed_at = $2, version = version + 1 where user_id = $1`,
		m.UserID, now); err != nil {
		return err
	}
	if !m.NotifyContacts {
		return nil // contacts see "Request access" next time they open the card
	}
	name, err := displayName(ctx, tx, m.UserID)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select c.contact_user_id from money_map_contacts c join users u on u.id = c.contact_user_id
		where c.owner_user_id = $1 and c.status = 'accepted' and u.status = 'active' and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id)`,
		m.UserID)
	if err != nil {
		return err
	}
	var list []uuid.UUID
	for rows.Next() {
		var u uuid.UUID
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return err
		}
		list = append(list, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, u := range list {
		if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: u, Category: NotificationCategory,
			EventType: "money_map_can_request", Title: fill(TextCanRequest, name), Body: BodyContact, DeepLink: linkTrusted, Priority: "high",
			DedupeKey: "money_map:can_request:" + m.UserID.String() + ":" + strconv.Itoa(int(m.Cycle)) + ":" + u.String()}); err != nil {
			return err
		}
	}
	return nil
}

type releaseCopy struct {
	contactID, contactUser uuid.UUID
	sections               []string
	doc                    *MoneyMapDocument
}

// release takes one snapshot per accepted contact (their sections only),
// reading the owner's live records as the owner (RLS), then re-checks the
// state machine and commits the release in one transaction: a sign-in or
// session use in between stops it.
func (s *Service) release(ctx context.Context, uid uuid.UUID) error {
	now := s.now()
	var copies []releaseCopy
	err := s.readDB().WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select c.id, c.contact_user_id, c.sections from money_map_contacts c
			where c.owner_user_id = $1 and c.status = 'accepted' and not montra.is_blocked_between(c.owner_user_id, c.contact_user_id)
			order by c.invited_at`, uid)
		if err != nil {
			return err
		}
		for rows.Next() {
			var c releaseCopy
			if err := rows.Scan(&c.contactID, &c.contactUser, &c.sections); err != nil {
				rows.Close()
				return err
			}
			copies = append(copies, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range copies {
			if copies[i].doc, err = s.buildDocument(ctx, tx, uid, copies[i].sections, "release", now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		m, err := loadMap(ctx, tx, uid, true)
		if err != nil {
			return err
		}
		a, err := activity(ctx, tx, m)
		if err != nil {
			return err
		}
		if step := mm.Advance(m.machine(), m.rules(), a, s.now()); step.Kind != mm.StepRelease {
			return nil // the owner came back meanwhile: the next scan cancels
		}
		name, err := displayName(ctx, tx, uid)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update money_maps set state = 'released', state_changed_at = $2, released_at = $2, waiting_ends_at = null,
			version = version + 1 where user_id = $1`, uid, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update money_map_requests set status = 'released', decided_at = $3 where owner_user_id = $1 and cycle = $2
			and status = 'pending'`, uid, m.Cycle, now); err != nil {
			return err
		}
		for _, c := range copies {
			sid := uuid.New()
			ct, kid, err := s.seal("snapshot", sid, c.doc)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `insert into money_map_snapshots (id, owner_user_id, contact_id, contact_user_id, owner_name, kind, sections,
				content_ciphertext, content_key_id, taken_at) values ($1,$2,$3,$4,$5,'release',$6,$7,$8,$9)`,
				sid, uid, c.contactID, c.contactUser, c.doc.OwnerName, c.sections, ct, kid, now); err != nil {
				return err
			}
			cid := c.contactID
			if err := logAccess(ctx, tx, uid, nil, &cid, &sid, "released", nil, now); err != nil {
				return err
			}
			if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: c.contactUser, Category: NotificationCategory,
				EventType: "money_map_released", Title: fill(TextReleased, name), Body: BodyContact, DeepLink: linkTrusted, Priority: "high",
				DedupeKey: "money_map:released:" + sid.String()}); err != nil {
				return err
			}
		}
		return record(ctx, tx, uid, uid, "money_map", &uid, "released", map[string]any{"contacts": len(copies)})
	})
}

// ReviewReminders sends "Review your Money Map." six months after the
// last review, once per review period (mm.ReviewDue). The rule is applied
// in SQL, and each batch marks its maps reminded in the same statement
// that selects them, so maps already reminded never fill a batch and every
// due map is reached, batch after batch, however many there are.
func (s *Service) ReviewReminders(ctx context.Context) error {
	now := s.now()
	batch := s.reviewBatch()
	for {
		n, err := s.reviewPage(ctx, now, batch)
		if err != nil || n < batch {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

// reviewPage reminds one batch of due maps and returns how many. A map
// locked by its owner's edit is skipped and picked up by the next run.
func (s *Service) reviewPage(ctx context.Context, now time.Time, limit int) (int, error) {
	type due struct {
		uid uuid.UUID
		at  time.Time
	}
	var list []due
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `with due as (
				select m.user_id from money_maps m join users u on u.id = m.user_id
				where u.status = 'active' and m.last_reviewed_at + make_interval(months => $2) <= $1
					and (m.review_reminded_at is null or m.review_reminded_at < m.last_reviewed_at + make_interval(months => $2))
				order by m.user_id limit $3 for update of m skip locked)
			update money_maps m set review_reminded_at = $1 from due where m.user_id = due.user_id
			returning m.user_id, m.last_reviewed_at + make_interval(months => $2)`, now, mm.ReviewMonths, limit)
		if err != nil {
			return err
		}
		for rows.Next() {
			var d due
			if err := rows.Scan(&d.uid, &d.at); err != nil {
				rows.Close()
				return err
			}
			list = append(list, d)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, d := range list {
			if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: d.uid, Category: NotificationCategory,
				EventType: "money_map_review", Title: TextReview, Body: BodyOwner, DeepLink: linkOwner, Priority: "normal",
				DedupeKey: "money_map:review:" + d.uid.String() + ":" + dateStr(d.at.UTC())}); err != nil {
				return err
			}
		}
		return nil
	})
	return len(list), err
}

// Recheck re-checks one map after a contact left it from their side (a
// decline): when "two contacts must both ask" is no longer possible it
// falls back to any one contact, and a request already made in this cycle
// starts the waiting period (unless the owner is active, which the next
// scan turns into a cancellation).
func (s *Service) Recheck(ctx context.Context, uid uuid.UUID) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		m, err := loadMap(ctx, tx, uid, true)
		if apperr.HasDetail(err, "money_map_not_started") {
			return nil
		}
		if err != nil {
			return err
		}
		a, err := activity(ctx, tx, m)
		if err != nil {
			return err
		}
		now := s.now()
		step := mm.Advance(m.machine(), m.rules(), a, now)
		_, _, err = s.fitRequestMode(ctx, tx, uid, nil, m, now, "contact_declined", step.Kind != mm.StepCancel)
		return err
	})
}

// Purge deletes released copies whose 90 days after the owner's account
// deletion are over (their access log goes with them).
func (s *Service) Purge(ctx context.Context) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `delete from money_map_snapshots where purge_after is not null and purge_after <= $1`, s.now())
		return err
	})
}
