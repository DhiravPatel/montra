package lendborrow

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
	JobNotify           = "lend_borrow.notify"            // one safe notification to the other person
	JobPromiseReminders = "lend_borrow.promise_reminders" // reminders to yourself before and on promise dates
)

// Category is the notification category (preferences, quiet hours).
const Category = "lend_borrow"

// notice is a safe text: never an amount, an item name or a note (spec
// §2.7). %n is the actor's display name.
type notice struct {
	title, body string
	priority    string
}

var notices = map[string]notice{
	NoticeRecorded:         {"%n recorded a loan with you.", "Please confirm it in Lend & Borrow.", "high"},
	NoticeUpdated:          {"A loan you share was updated.", "Open Lend & Borrow to see what changed.", "normal"},
	NoticeForgiven:         {"%n updated a loan you share.", "Open Lend & Borrow to see what changed.", "normal"},
	NoticeReminder:         {"%n sent a reminder about a loan you share.", "Open Lend & Borrow to see it.", "normal"},
	NoticeRepaymentWaiting: {"A repayment is waiting for your confirmation.", "Open Lend & Borrow to confirm it.", "high"},
	NoticeSettled:          {"A loan you share is settled.", "Open Lend & Borrow to see its history.", "normal"},
}

// RegisterJobs registers Lend & Borrow jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobNotify, func(ctx context.Context, j jobs.Job) error {
		var p notifyPayload
		if err := j.Decode(&p); err != nil || p.Kind == "" {
			return jobs.Permanent(err)
		}
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return deliver(ctx, tx, p) })
	}, jobs.WithTimeout(time.Minute), jobs.WithConcurrency(4))
	reg.Register(JobPromiseReminders, func(ctx context.Context, _ jobs.Job) error {
		return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error { return s.promiseReminders(ctx, tx) })
	}, jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
}

type notifyPayload struct {
	Kind        string    `json:"kind"`
	ActorID     uuid.UUID `json:"actor_id"`
	RecipientID uuid.UUID `json:"recipient_id"`
	EntityType  string    `json:"entity_type"`
	EntityID    uuid.UUID `json:"entity_id"`
	EventID     int64     `json:"event_id"`
}

// OutboxRoutes maps Lend & Borrow events to the notify job.
func OutboxRoutes(relay *outbox.Relay) {
	relay.On(EventNotify, func(e outbox.Stored) []jobs.Spec {
		var p notifyPayload
		if e.AggregateID == nil || json.Unmarshal(e.Payload, &p) != nil || p.Kind == "" {
			return nil
		}
		p.EntityID, p.EventID = *e.AggregateID, e.ID
		return []jobs.Spec{{Type: JobNotify, UserID: &p.RecipientID, Payload: p, DedupeKey: "lend_borrow.notify:" + strconv.FormatInt(e.ID, 10)}}
	})
}

// deliver re-checks, at send time, that the recipient still shares the
// record with the actor (shared, not deleted, no block either way), then
// creates the notification. Deep links carry IDs only.
func deliver(ctx context.Context, tx pgx.Tx, p notifyPayload) error {
	n, ok := notices[p.Kind]
	if !ok {
		return nil
	}
	table := "ious"
	link := "/lend-borrow/ious/" + p.EntityID.String()
	if p.EntityType == "item_loan" {
		table, link = "item_loans", "/lend-borrow/items/"+p.EntityID.String()
	}
	var shares bool
	err := tx.QueryRow(ctx, `select exists (select 1 from `+table+` r where r.id = $1 and r.visibility = 'shared'
		and ((r.owner_user_id = $2 and r.counterpart_user_id = $3) or (r.owner_user_id = $3 and r.counterpart_user_id = $2)))
		and exists (select 1 from users u where u.id = $3 and u.status = 'active') and not montra.is_blocked_between($2, $3)`, p.EntityID, p.ActorID, p.RecipientID).Scan(&shares)
	if err != nil {
		return err
	}
	if !shares {
		return nil
	}
	var name string
	if err := tx.QueryRow(ctx, `select coalesce((select display_name from profiles where user_id = $1), 'Someone')`, p.ActorID).Scan(&name); err != nil {
		return err
	}
	title := fill(n.title, name)
	id := p.EntityID
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: p.RecipientID, Category: Category, EventType: p.Kind,
		Title: title, Body: n.body, DeepLink: link, EntityType: p.EntityType, EntityID: &id, Priority: n.priority,
		DedupeKey: "lend_borrow:" + strconv.FormatInt(p.EventID, 10)})
	return err
}

func fill(t, name string) string {
	out := make([]byte, 0, len(t)+len(name))
	for i := 0; i < len(t); i++ {
		if t[i] == '%' && i+1 < len(t) && t[i+1] == 'n' {
			out = append(out, name...)
			i++
			continue
		}
		out = append(out, t[i])
	}
	return string(out)
}

// promiseReminders reminds both people of an open IOU 3 days before its
// promise date and on the day, in the IOU's time zone (deduplicated, so the
// hourly run sends each at most once). Each is a reminder to oneself, so a
// borrower who muted the lender's reminders still gets their own (spec §2.4
// E). A shared IOU between people who blocked each other is read-only
// history (spec §2.6): neither of them is reminded about it.
func (s *Service) promiseReminders(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `select i.id, i.owner_user_id, i.counterpart_user_id, i.visibility, i.promise_date, i.timezone from ious i
		where i.status = 'open' and i.promise_date between current_date - 2 and current_date + 4
		and not (i.visibility = 'shared' and i.counterpart_user_id is not null
		         and montra.is_blocked_between(i.owner_user_id, i.counterpart_user_id))`)
	if err != nil {
		return err
	}
	type due struct {
		id, owner   uuid.UUID
		counterpart *uuid.UUID
		visibility  string
		promise     time.Time
		tz          string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
		var d due
		err := r.Scan(&d.id, &d.owner, &d.counterpart, &d.visibility, &d.promise, &d.tz)
		return d, err
	})
	if err != nil {
		return err
	}
	for _, d := range list {
		today := s.today(d.tz)
		var when, body string
		switch {
		case d.promise.Equal(today.AddDate(0, 0, 3)):
			when, body = "3d", "It is in 3 days."
		case d.promise.Equal(today):
			when, body = "0d", "It is today."
		default:
			continue
		}
		recipients := []uuid.UUID{d.owner}
		if d.visibility == "shared" && d.counterpart != nil {
			recipients = append(recipients, *d.counterpart)
		}
		id := d.id
		for _, uid := range recipients {
			var active bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from users where id = $1 and status = 'active')`, uid).Scan(&active); err != nil {
				return err
			}
			if !active {
				continue
			}
			if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: Category, EventType: "promise_date_" + when,
				Title: "Your loan's promise date is coming up.", Body: body, DeepLink: "/lend-borrow/ious/" + d.id.String(), EntityType: "iou",
				EntityID: &id, DedupeKey: "lend_borrow_promise:" + d.id.String() + ":" + uid.String() + ":" + dateStr(d.promise) + ":" + when}); err != nil {
				return database.MapError(err)
			}
		}
	}
	return nil
}
