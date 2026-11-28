package thinktwice

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
)

// Job types.
const (
	// JobScan (every 15 minutes) moves items whose wait ended to
	// ready_to_decide with one reminder each, and sends regret checks that
	// are due.
	JobScan = "think_twice.scan"
	// JobNotifyBuddy tells the buddy they were asked (outbox).
	JobNotifyBuddy = "think_twice.notify_buddy"
	// JobNotifyOwner tells the owner the buddy answered (outbox).
	JobNotifyOwner = "think_twice.notify_owner"
)

// NotificationCategory is the preference category of every Think Twice
// notification.
const NotificationCategory = "think_twice"

// Notification texts (docs/PENDING_FEATURE.md §4.8): no amounts, item names
// or notes; deep links carry IDs only.
const (
	TitleReady    = "An item on your Think Twice list is ready for a decision."
	TitleRegret   = "How's that purchase working out?"
	titleAsked    = " wants your opinion on a purchase."
	titleAnswered = " answered your Think Twice question."
	bodyOpen      = "Open Think Twice to see it."
)

// scanBatch bounds one scan pass per kind.
const scanBatch = 1000

// RegisterJobs registers Think Twice jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobScan, func(ctx context.Context, _ jobs.Job) error { return s.Scan(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
	reg.Register(JobNotifyBuddy, func(ctx context.Context, j jobs.Job) error {
		var p struct {
			RequestID uuid.UUID `json:"request_id"`
		}
		if err := j.Decode(&p); err != nil {
			return jobs.Permanent(err)
		}
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return notifyBuddy(ctx, tx, p.RequestID) })
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(2))
	reg.Register(JobMatchPurchases, s.matchJob, jobs.WithTimeout(2*time.Minute), jobs.WithConcurrency(2))
	reg.Register(JobNotifyOwner, func(ctx context.Context, j jobs.Job) error {
		var p struct {
			RequestID uuid.UUID `json:"request_id"`
		}
		if err := j.Decode(&p); err != nil {
			return jobs.Permanent(err)
		}
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return notifyOwner(ctx, tx, p.RequestID) })
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(2))
}

// OutboxRoutes maps buddy events to notification jobs, and expense
// changes (and items bought or unlinked) to the possible-purchase job.
func OutboxRoutes(relay *outbox.Relay) {
	route := func(event, job string) {
		relay.On(event, func(e outbox.Stored) []jobs.Spec {
			var p struct {
				RequestID uuid.UUID `json:"request_id"`
			}
			if json.Unmarshal(e.Payload, &p) != nil || p.RequestID == uuid.Nil {
				return nil
			}
			return []jobs.Spec{{Type: job, UserID: e.UserID, Payload: map[string]any{"request_id": p.RequestID},
				DedupeKey: job + ":" + strconv.FormatInt(e.ID, 10)}}
		})
	}
	route(EventBuddyAsked, JobNotifyBuddy)
	route(EventBuddyAnswered, JobNotifyOwner)
	for _, ev := range matchEvents {
		relay.On(ev, MatchSpecs)
	}
}

// displayName is the person's display name, or a neutral word.
func displayName(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (string, error) {
	var name *string
	err := tx.QueryRow(ctx, `select p.display_name from profiles p join users u on u.id = p.user_id where p.user_id = $1 and u.status = 'active'`,
		uid).Scan(&name)
	if err != nil && !database.IsNoRows(err) {
		return "", err
	}
	if name == nil || *name == "" {
		return "A friend", nil
	}
	return *name, nil
}

func notifyBuddy(ctx context.Context, tx pgx.Tx, requestID uuid.UUID) error {
	var owner, buddy uuid.UUID
	var status string
	err := tx.QueryRow(ctx, `select owner_user_id, buddy_user_id, status from wishlist_buddy_requests where id = $1`, requestID).
		Scan(&owner, &buddy, &status)
	if database.IsNoRows(err) || status != "pending" {
		return nil // withdrawn, answered or deleted meanwhile
	}
	if err != nil {
		return err
	}
	name, err := displayName(ctx, tx, owner)
	if err != nil {
		return err
	}
	rid := requestID
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: buddy, Category: NotificationCategory, EventType: "think_twice_buddy_asked",
		Title: name + titleAsked, Body: bodyOpen, DeepLink: "/think-twice/buddy/" + rid.String(), EntityType: "wishlist_buddy_request",
		EntityID: &rid, DedupeKey: "think_twice_buddy_asked:" + rid.String()})
	return err
}

func notifyOwner(ctx context.Context, tx pgx.Tx, requestID uuid.UUID) error {
	var owner, buddy, item uuid.UUID
	var status string
	err := tx.QueryRow(ctx, `select owner_user_id, buddy_user_id, item_id, status from wishlist_buddy_requests where id = $1`, requestID).
		Scan(&owner, &buddy, &item, &status)
	if database.IsNoRows(err) || status != "answered" {
		return nil
	}
	if err != nil {
		return err
	}
	name, err := displayName(ctx, tx, buddy)
	if err != nil {
		return err
	}
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: owner, Category: NotificationCategory,
		EventType: "think_twice_buddy_answered", Title: name + titleAnswered, Body: bodyOpen, DeepLink: "/think-twice/items/" + item.String(),
		EntityType: "wishlist_item", EntityID: &item, DedupeKey: "think_twice_buddy_answered:" + requestID.String()})
	return err
}

// Scan stores ready_to_decide for items whose wait ended (one reminder per
// wait) and sends the regret checks due today or earlier in each person's
// time zone (once per item). Times come from the service clock.
func (s *Service) Scan(ctx context.Context) error {
	now := s.now()
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select i.id, i.user_id, i.wait_ends_at from wishlist_items i join users u on u.id = i.user_id
			where i.status = 'waiting' and i.wait_ends_at <= $1 and u.status = 'active' order by i.wait_ends_at limit $2`, now, scanBatch)
		if err != nil {
			return err
		}
		type due struct {
			id, owner uuid.UUID
			at        time.Time
		}
		ready, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
			var d due
			err := r.Scan(&d.id, &d.owner, &d.at)
			return d, err
		})
		if err != nil {
			return err
		}
		for _, d := range ready {
			if _, err := tx.Exec(ctx, `update wishlist_items set status = 'ready_to_decide', ready_notified_at = $2, version = version + 1
				where id = $1 and status = 'waiting'`, d.id, now); err != nil {
				return err
			}
			id := d.id
			if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: d.owner, Category: NotificationCategory,
				EventType: "think_twice_ready", Title: TitleReady, Body: bodyOpen, DeepLink: "/think-twice/items/" + id.String() + "/decide",
				EntityType: "wishlist_item", EntityID: &id,
				DedupeKey: "think_twice_ready:" + id.String() + ":" + strconv.FormatInt(d.at.Unix(), 10)}); err != nil {
				return err
			}
		}
		// Regret checks: due when the local date reaches regret_due_on. The
		// index finds candidates up to tomorrow (UTC); each is checked in the
		// person's own time zone.
		rrows, err := tx.Query(ctx, `select i.id, i.user_id, i.regret_due_on, coalesce(p.timezone, 'UTC') from wishlist_items i
			join users u on u.id = i.user_id left join user_preferences p on p.user_id = i.user_id
			where i.status = 'bought' and i.regret_notified_at is null and i.regret_due_on <= ($1::timestamptz at time zone 'UTC')::date + 1
			  and u.status = 'active' order by i.regret_due_on limit $2`, now, scanBatch)
		if err != nil {
			return err
		}
		type reg struct {
			id, owner uuid.UUID
			due       time.Time
			tz        string
		}
		regrets, err := pgx.CollectRows(rrows, func(r pgx.CollectableRow) (reg, error) {
			var x reg
			err := r.Scan(&x.id, &x.owner, &x.due, &x.tz)
			return x, err
		})
		if err != nil {
			return err
		}
		for _, x := range regrets {
			loc, err := time.LoadLocation(x.tz)
			if err != nil {
				loc = time.UTC
			}
			if localDate(now, loc).Before(x.due) {
				continue
			}
			if _, err := tx.Exec(ctx, `update wishlist_items set regret_notified_at = $2 where id = $1`, x.id, now); err != nil {
				return err
			}
			id := x.id
			if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: x.owner, Category: NotificationCategory,
				EventType: "think_twice_regret_check", Title: TitleRegret, Body: bodyOpen, DeepLink: "/think-twice/items/" + id.String(),
				EntityType: "wishlist_item", EntityID: &id, DedupeKey: "think_twice_regret:" + id.String()}); err != nil {
				return err
			}
		}
		return nil
	})
}
