package insurance

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/inscalc"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
)

// JobReminders sends the insurance reminders (scheduled hourly,
// docs/BACKGROUND_JOBS.md).
const JobReminders = "insurance.reminders"

// Category is the notification category (preferences, quiet hours).
const Category = "insurance"

// Reminder kinds: the notification event types and the sent-marker kinds.
const (
	RemindDue30   = "premium_due_30"
	RemindDue7    = "premium_due_7"
	RemindDue1    = "premium_due_1"
	RemindInGrace = "premium_in_grace"
	RemindEnds30  = "policy_ends_30"
)

// Safe notification texts (docs/WAVE4_FEATURES.md §2): never an amount, a
// label or an insurer; deep links carry the policy ID only.
const (
	textDue30   = "A premium is due in 30 days."
	textDue7    = "A premium is due in 7 days."
	textDue1    = "A premium is due tomorrow."
	textInGrace = "A policy is in its grace period."
	textEnds30  = "A policy ends in 30 days."
	bodyPremium = "Open Insurance to see the premium and record the payment."
	bodyGrace   = "Open Insurance to see the premium that is waiting."
	bodyEnds    = "Open Insurance to renew it or record how it ended."

	reminderBatch   = 500
	maxReminderScan = 200000 // policies per run, in batches of reminderBatch
)

// RegisterJobs registers the Insurance jobs (worker, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
}

// reminderRow is one open policy with what the reminders need.
type reminderRow struct {
	p        policy
	tz       string
	due      bool // remind_premium_due
	grace    bool // remind_in_grace
	ends     bool // remind_policy_ends
	paidDues []time.Time
}

// Reminders sends each reminder exactly once: a premium due in 30, 7 and
// 1 days, a policy in its grace period, and a policy whose term ends in
// 30 days. Days are counted on the person's own calendar. A reminder is
// sent only when its marker row is inserted, and each kind can be turned
// off in the Insurance settings. It walks open policies in id order in
// bounded batches (a keyset cursor), one transaction per batch.
func (s *Service) Reminders(ctx context.Context) error {
	after := uuid.Nil
	for seen := 0; seen < maxReminderScan; {
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < 20*time.Second {
			return nil
		}
		var n int
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			list, err := loadReminderBatch(ctx, tx, after, reminderBatch)
			if err != nil {
				return err
			}
			n = len(list)
			for i := range list {
				if err := s.remindPolicy(ctx, tx, &list[i]); err != nil {
					return err
				}
			}
			if n > 0 {
				after = list[n-1].p.ID
			}
			return nil
		})
		if err != nil {
			return database.MapError(err)
		}
		seen += n
		if n < reminderBatch {
			return nil
		}
	}
	return nil
}

// loadReminderBatch reads the next batch of open policies of active
// people, with their current term, time zone, reminder settings and the
// due dates of the current term that are paid (a payment counts only
// while its transaction is posted and not deleted).
func loadReminderBatch(ctx context.Context, tx pgx.Tx, after uuid.UUID, limit int) ([]reminderRow, error) {
	rows, err := tx.Query(ctx, `select p.id, p.user_id, p.current_term, p.reinstated_on, t.end_on, t.premium_minor, t.frequency, t.first_due_on,
		t.grace_days, pr.timezone, coalesce(st.remind_premium_due, true), coalesce(st.remind_in_grace, true), coalesce(st.remind_policy_ends, true),
		coalesce((select array_agg(pp.due_on) from insurance_premium_payments pp join transactions x on x.id = pp.transaction_id
			where pp.policy_id = p.id and pp.term_no = p.current_term and pp.removed_at is null and x.status = 'posted' and x.deleted_at is null),
			'{}'::date[])
		from insurance_policies p
		join insurance_policy_terms t on t.policy_id = p.id and t.term_no = p.current_term
		join users u on u.id = p.user_id join user_preferences pr on pr.user_id = p.user_id
		left join insurance_settings st on st.user_id = p.user_id
		where p.status = 'active' and u.status = 'active' and p.id > $1 and (t.premium_minor is not null or t.end_on is not null)
		order by p.id limit $2`, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (reminderRow, error) {
		var x reminderRow
		x.p.Status = StatusActive
		err := r.Scan(&x.p.ID, &x.p.UserID, &x.p.CurrentTerm, &x.p.ReinstatedOn, &x.p.Term.EndOn, &x.p.Term.Premium, &x.p.Term.Frequency,
			&x.p.Term.FirstDue, &x.p.Term.GraceDays, &x.tz, &x.due, &x.grace, &x.ends, &x.paidDues)
		return x, err
	})
}

func (s *Service) remindPolicy(ctx context.Context, tx pgx.Tx, x *reminderRow) error {
	p := &x.p
	loc, err := time.LoadLocation(x.tz)
	if err != nil {
		loc = time.UTC
	}
	today := s.today(loc)
	link := "/insurance/policies/" + p.ID.String()
	if x.ends && p.Term.EndOn != nil && inscalc.DaysBetween(today, *p.Term.EndOn) == 30 {
		if err := remind(ctx, tx, p.UserID, RemindEnds30, p.ID, dateStr(*p.Term.EndOn), textEnds30, bodyEnds, link); err != nil {
			return err
		}
	}
	if !p.Term.hasPremium() {
		return nil
	}
	paid := map[string]bool{}
	for _, d := range x.paidDues {
		paid[dateStr(d)] = true
	}
	sched := inscalc.Build(p.terms(), paid, today, 0)
	if sched.NextDue == nil {
		return nil
	}
	due := *sched.NextDue
	if sched.Status == inscalc.StatusInGrace {
		if !x.grace {
			return nil
		}
		return remind(ctx, tx, p.UserID, RemindInGrace, p.ID, dateStr(due), textInGrace, bodyGrace, link)
	}
	if !x.due || sched.Status != inscalc.StatusActive {
		return nil
	}
	var kind, title string
	switch inscalc.DaysBetween(today, due) {
	case 30:
		kind, title = RemindDue30, textDue30
	case 7:
		kind, title = RemindDue7, textDue7
	case 1:
		kind, title = RemindDue1, textDue1
	default:
		return nil
	}
	return remind(ctx, tx, p.UserID, kind, p.ID, dateStr(due), title, bodyPremium, link)
}

// remind inserts the marker and, only when it is new, the notification.
func remind(ctx context.Context, tx pgx.Tx, uid uuid.UUID, kind string, policyID uuid.UUID, dueKey, title, body, link string) error {
	tag, err := tx.Exec(ctx, `insert into insurance_reminders (user_id, kind, ref_id, due_key) values ($1,$2,$3,$4) on conflict do nothing`,
		uid, kind, policyID, dueKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: Category, EventType: kind, Title: title, Body: body,
		DeepLink: link, EntityType: "insurance_policy", EntityID: &policyID, DedupeKey: "insurance:" + kind + ":" + policyID.String() + ":" + dueKey})
	return database.MapError(err)
}

// ---------------------------------------------------------------- settings

// InsuranceSettings are the Insurance reminder options (all on until you
// change them).
type InsuranceSettings struct {
	RemindPremiumDue bool  `json:"remind_premium_due" doc:"\"A premium is due in 30 days / 7 days / tomorrow.\""`
	RemindInGrace    bool  `json:"remind_in_grace" doc:"\"A policy is in its grace period.\""`
	RemindPolicyEnds bool  `json:"remind_policy_ends" doc:"\"A policy ends in 30 days.\""`
	Version          int32 `json:"version" doc:"0 until you first save the settings"`
}

// InsuranceSettingsInput saves the settings.
type InsuranceSettingsInput struct {
	RemindPremiumDue bool  `json:"remind_premium_due"`
	RemindInGrace    bool  `json:"remind_in_grace"`
	RemindPolicyEnds bool  `json:"remind_policy_ends"`
	Version          int32 `json:"version" minimum:"0"`
}

func loadSettings(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (InsuranceSettings, error) {
	st := InsuranceSettings{RemindPremiumDue: true, RemindInGrace: true, RemindPolicyEnds: true}
	err := tx.QueryRow(ctx, `select remind_premium_due, remind_in_grace, remind_policy_ends, version from insurance_settings where user_id = $1`, uid).
		Scan(&st.RemindPremiumDue, &st.RemindInGrace, &st.RemindPolicyEnds, &st.Version)
	if database.IsNoRows(err) {
		return st, nil
	}
	return st, err
}

// GetSettings returns the caller's settings.
func (s *Service) GetSettings(ctx context.Context) (*InsuranceSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out InsuranceSettings
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		out, err = loadSettings(ctx, tx, uid)
		return err
	})
	return &out, database.MapError(err)
}

// SaveSettings saves the settings (optimistic version; 0 before the first save).
func (s *Service) SaveSettings(ctx context.Context, in InsuranceSettingsInput) (*InsuranceSettings, error) {
	uid, err := userCtx(ctx)
	if err != nil {
		return nil, err
	}
	var out InsuranceSettings
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := loadSettings(ctx, tx, uid)
		if err != nil {
			return err
		}
		if cur.Version != in.Version {
			return apperr.VersionConflict()
		}
		if in.Version == 0 {
			_, err = tx.Exec(ctx, `insert into insurance_settings (user_id, remind_premium_due, remind_in_grace, remind_policy_ends)
				values ($1,$2,$3,$4)`, uid, in.RemindPremiumDue, in.RemindInGrace, in.RemindPolicyEnds)
		} else {
			_, err = tx.Exec(ctx, `update insurance_settings set remind_premium_due = $2, remind_in_grace = $3, remind_policy_ends = $4,
				version = version + 1 where user_id = $1`, uid, in.RemindPremiumDue, in.RemindInGrace, in.RemindPolicyEnds)
		}
		if database.IsUniqueViolation(err, "insurance_settings_pkey") {
			return apperr.VersionConflict()
		}
		if err != nil {
			return err
		}
		if err := record(ctx, tx, uid, "insurance_settings", uid, "updated", map[string]any{"remind_premium_due": in.RemindPremiumDue,
			"remind_in_grace": in.RemindInGrace, "remind_policy_ends": in.RemindPolicyEnds}); err != nil {
			return err
		}
		out, err = loadSettings(ctx, tx, uid)
		return err
	})
	return &out, database.MapError(err)
}
