package shopping

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
)

// Outbox events.
const (
	// EventShared: a list was shared with one friend (user_id) or with its
	// group (no user_id): tell the people who can now open it.
	EventShared = "shopping.list_shared"
	// EventChanged: someone changed a shared list (an item added, changed,
	// removed or ticked; the list finished).
	EventChanged = "shopping.list_changed"
)

// Job types.
const (
	JobNotifyShared  = "shopping.notify_shared"
	JobNotifyChanged = "shopping.notify_changed"
)

// Notification categories. Each can be turned off in notification
// settings: NotificationCategory covers "A shopping list was shared with
// you", NotificationCategoryChanges the optional "A shared list changed".
const (
	NotificationCategory        = "shopping"
	NotificationCategoryChanges = "shopping_changes"
)

// Notification texts (docs/WAVE4_FEATURES.md §4 R4): no item, store, list
// or person names and no amounts; deep links carry IDs only.
const (
	TitleShared  = "A shopping list was shared with you."
	TitleChanged = "A shared shopping list changed."
	bodyOpenList = "Open Shopping lists to see it."
	// changeNoticeEvery is the batching window: at most one "changed"
	// notification per list and person in it (also in the SQL of
	// montra.shopping_change_notice_due).
	changeNoticeEvery = 30 * time.Minute
)

// emitShared records that a list was shared with userID, or with its group
// and everyone on it when userID is nil.
func emitShared(ctx context.Context, tx pgx.Tx, actor, listID uuid.UUID, userID *uuid.UUID) error {
	payload := map[string]any{"list_id": listID, "actor_id": actor}
	if userID != nil {
		payload["user_id"] = *userID
	}
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventShared, AggregateType: "shopping_list", AggregateID: listID, UserID: &actor, Payload: payload})
}

// changed records that the caller changed a list, when that should tell
// anyone: someone else can open it and has not been told in the last 30
// minutes. A list nobody shares, or one being ticked item after item,
// emits nothing.
func (s *Service) changed(ctx context.Context, tx pgx.Tx, me, listID uuid.UUID) error {
	var due bool
	if err := tx.QueryRow(ctx, `select montra.shopping_change_notice_due($1)`, listID).Scan(&due); err != nil {
		return err
	}
	if !due {
		return nil
	}
	return outbox.Emit(ctx, tx, outbox.Event{Type: EventChanged, AggregateType: "shopping_list", AggregateID: listID, UserID: &me,
		Payload: map[string]any{"list_id": listID, "actor_id": me}})
}

type eventPayload struct {
	ListID  uuid.UUID  `json:"list_id"`
	ActorID uuid.UUID  `json:"actor_id"`
	UserID  *uuid.UUID `json:"user_id,omitempty"`
}

// RegisterJobs registers the Shopping Lists jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobNotifyShared, func(ctx context.Context, j jobs.Job) error {
		var p eventPayload
		if err := j.Decode(&p); err != nil {
			return jobs.Permanent(err)
		}
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return notifyShared(ctx, tx, p) })
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(2))
	reg.Register(JobNotifyChanged, func(ctx context.Context, j jobs.Job) error {
		var p eventPayload
		if err := j.Decode(&p); err != nil {
			return jobs.Permanent(err)
		}
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return notifyChanged(ctx, tx, p, s.now()) })
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(2))
}

// OutboxRoutes maps Shopping Lists events to jobs.
func OutboxRoutes(relay *outbox.Relay) {
	relay.On(EventShared, func(e outbox.Stored) []jobs.Spec {
		var p eventPayload
		if json.Unmarshal(e.Payload, &p) != nil || p.ListID == uuid.Nil {
			return nil
		}
		return []jobs.Spec{{Type: JobNotifyShared, UserID: e.UserID, Payload: p, DedupeKey: JobNotifyShared + ":" + strconv.FormatInt(e.ID, 10)}}
	})
	relay.On(EventChanged, func(e outbox.Stored) []jobs.Spec {
		var p eventPayload
		if json.Unmarshal(e.Payload, &p) != nil || p.ListID == uuid.Nil {
			return nil
		}
		// A short delay and coalescing: a burst of changes by one person is
		// one job.
		return []jobs.Spec{{Type: JobNotifyChanged, UserID: e.UserID, Payload: p, RunAfter: time.Now().Add(20 * time.Second), CoalesceQueued: true}}
	})
}

// notifyShared tells the people a list was just shared with: the one
// friend, or everyone who can open it now (a group share). Once per list
// and person; the owner and the person who shared it are never told.
func notifyShared(ctx context.Context, tx pgx.Tx, p eventPayload) error {
	rows, err := tx.Query(ctx, `select pp.user_id from montra.shopping_list_people($1) pp join users u on u.id = pp.user_id
		where u.status = 'active' and pp.role <> 'owner' and pp.user_id <> $2 and ($3::uuid is null or pp.user_id = $3::uuid)`,
		p.ListID, p.ActorID, p.UserID)
	if err != nil {
		return err
	}
	var users []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		users = append(users, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, uid := range users {
		id := p.ListID
		if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: NotificationCategory,
			EventType: "shopping_list_shared", Title: TitleShared, Body: bodyOpenList, DeepLink: "/shopping/" + id.String(),
			EntityType: "shopping_list", EntityID: &id, DedupeKey: "shopping_shared:" + id.String() + ":" + uid.String()}); err != nil {
			return err
		}
	}
	return nil
}

// notifyChanged tells everyone else who can open the list that it changed,
// at most once per list and person in 30 minutes. The notice row is the
// durable marker and is written in the same transaction as the
// notification, so replays and bursts never notify twice.
func notifyChanged(ctx context.Context, tx pgx.Tx, p eventPayload, now time.Time) error {
	rows, err := tx.Query(ctx, `insert into shopping_list_change_notices as n (list_id, user_id, notified_at)
		select $1, pp.user_id, $3 from montra.shopping_list_people($1) pp join users u on u.id = pp.user_id
		where u.status = 'active' and pp.user_id <> $2
		on conflict (list_id, user_id) do update set notified_at = excluded.notified_at
		  where n.notified_at <= excluded.notified_at - make_interval(secs => $4)
		returning user_id`, p.ListID, p.ActorID, now.UTC(), changeNoticeEvery.Seconds())
	if err != nil {
		return err
	}
	var users []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		users = append(users, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, uid := range users {
		id := p.ListID
		if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: NotificationCategoryChanges,
			EventType: "shopping_list_changed", Title: TitleChanged, Body: bodyOpenList, DeepLink: "/shopping/" + id.String(),
			EntityType: "shopping_list", EntityID: &id, Priority: "low",
			DedupeKey: "shopping_changed:" + id.String() + ":" + uid.String() + ":" + strconv.FormatInt(now.UnixNano(), 10)}); err != nil {
			return err
		}
	}
	return nil
}
