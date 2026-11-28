package claims

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/claimcalc"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/jobs"
)

// JobReminders (hourly) sends "A claim has been waiting for {n} days" once
// per submission, 30 days after it, while the claim is not fully paid.
const JobReminders = "claims.reminders"

// NotificationCategory is the preference category of every Reimbursement
// Claims notification.
const NotificationCategory = "claims"

// Reminder kinds (reimbursement_claim_reminders.kind).
const reminderWaiting = "waiting_30d"

// Notification texts: no amounts, payers, titles or notes; the deep link
// carries the claim ID only.
const (
	BodyWaiting = "Open Reimbursement Claims to follow it up."
)

// WaitingTitle is the reminder title for n days.
func WaitingTitle(n int) string { return "A claim has been waiting for " + strconv.Itoa(n) + " days." }

const reminderBatch = 500

// RegisterJobs registers Reimbursement Claims jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

// Reminders sends every waiting reminder due now. Candidates are claims
// submitted at least 29 days ago (by the database date) that are
// submitted, or approved with something still owed, of active people who
// keep reminders on; each is checked in the person's time zone and sent
// only when its sent-marker is inserted, so it fires once per submission.
func (s *Service) Reminders(ctx context.Context) error {
	now := s.now()
	after := uuid.Nil
	for {
		var last uuid.UUID
		n := 0
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select c.id, c.user_id, c.status, c.submitted_on, coalesce(p.timezone, 'UTC')
				from reimbursement_claims c join users u on u.id = c.user_id left join user_preferences p on p.user_id = c.user_id
				left join reimbursement_settings st on st.user_id = c.user_id
				where c.status in ('submitted','approved') and c.submitted_on <= $1::date - 29 and u.status = 'active'
				and coalesce(st.reminders_enabled, true) and c.id > $2
				and not exists (select 1 from reimbursement_claim_reminders r where r.claim_id = c.id and r.kind = 'waiting_30d'
				                and r.due_key = c.submitted_on::text)
				and (c.status = 'submitted' or coalesce((select sum(i.approved_minor) from reimbursement_claim_items i where i.claim_id = c.id
				     and i.decision = 'approved'), 0) > coalesce((select sum(x.amount_minor) from reimbursement_claim_payments x
				     where x.claim_id = c.id and x.removed_at is null), 0))
				order by c.id limit $3`, claimcalc.Day(now.UTC()), after, reminderBatch)
			if err != nil {
				return err
			}
			type due struct {
				id, uid   uuid.UUID
				status    string
				submitted time.Time
				tz        string
			}
			list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
				var d due
				err := r.Scan(&d.id, &d.uid, &d.status, &d.submitted, &d.tz)
				return d, err
			})
			if err != nil {
				return err
			}
			for _, d := range list {
				last, n = d.id, n+1
				loc, err := time.LoadLocation(d.tz)
				if err != nil {
					loc = time.UTC
				}
				today := claimcalc.Day(now.In(loc))
				if !claimcalc.ReminderDue(d.status, d.submitted, today, true) {
					continue
				}
				key := dateStr(d.submitted)
				tag, err := tx.Exec(ctx, `insert into reimbursement_claim_reminders (claim_id, user_id, kind, due_key, sent_at) values ($1,$2,$3,$4,$5)
					on conflict do nothing`, d.id, d.uid, reminderWaiting, key, now)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 0 {
					continue
				}
				days := claimcalc.WaitingDays(d.submitted, today)
				id := d.id
				if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: d.uid, Category: NotificationCategory,
					EventType: "claim_waiting", Title: WaitingTitle(days), Body: BodyWaiting, DeepLink: "/claims/" + id.String(),
					EntityType: "reimbursement_claim", EntityID: &id, DedupeKey: "claims:" + reminderWaiting + ":" + id.String() + ":" + key}); err != nil {
					return err
				}
				if err := event(ctx, tx, d.uid, d.id, "reminder_sent", "", "", &today, nil); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if n < reminderBatch {
			return nil
		}
		after = last
	}
}
