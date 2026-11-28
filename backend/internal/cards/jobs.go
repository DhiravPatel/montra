package cards

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/cardcycle"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/jobs"
)

// Job types.
const (
	JobReminders = "cards.reminders" // due in 3 days, statement ready to record, overdue (hourly)
)

// Category is the notification category (preferences, quiet hours).
const Category = "cards"

// Reminder kinds (card_reminders.kind) and their safe texts (spec §2.5):
// never an amount, a card name, a bank or a number. Deep links carry the
// card's ID only.
const (
	RemindDueSoon        = "due_soon"
	RemindStatementReady = "statement_ready"
	RemindOverdue        = "overdue"
)

var remindTexts = map[string][2]string{
	RemindDueSoon:        {"A card payment is due in 3 days.", "Open Cards to see what is due."},
	RemindStatementReady: {"A card statement is ready to record.", "Open Cards to record it from your bank's statement."},
	RemindOverdue:        {"A card payment is overdue.", "Open Cards to see it."},
}

// Windows: a statement prompt is sent in the 5 days after the statement
// date; an overdue reminder in the 7 days after the due date (a card
// managed late does not remind about old cycles).
const (
	statementWindowDays = 5
	overdueWindowDays   = 7
)

// RegisterJobs registers the cards jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(1))
}

// Reminders sends each card reminder at most once per cycle (durable
// sent-markers in card_reminders), in each person's time zone, for
// managed active cards of active users with that reminder on:
//   - due in 3 days: the due date is 3 days away and the statement is not
//     paid in full (without a recorded statement: Montra's cycle total is
//     above 0, with the due date from the due day);
//   - statement ready to record: in the 5 days after a statement date
//     with no statement recorded;
//   - overdue: a recorded statement past its due date below the minimum
//     (in the 7 days after the due date).
func (s *Service) Reminders(ctx context.Context) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, cardSelect+`, users u, user_preferences p
			where u.id = c.user_id and u.status = 'active' and p.user_id = c.user_id and c.archived_at is null and a.status = 'active'
			  and a.statement_day is not null and a.payment_due_day is not null
			  and (c.remind_due or c.remind_statement or c.remind_overdue)`)
		if err != nil {
			return err
		}
		var list []*cardRow
		for rows.Next() {
			c, err := scanCard(rows)
			if err != nil {
				rows.Close()
				return err
			}
			list = append(list, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, c := range list {
			if err := s.remindCard(ctx, tx, c); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) remindCard(ctx context.Context, tx pgx.Tx, c *cardRow) error {
	var uid uuid.UUID
	var tz string
	if err := tx.QueryRow(ctx, `select c.user_id, p.timezone from credit_cards c join user_preferences p on p.user_id = c.user_id
		where c.account_id = $1`, c.id).Scan(&uid, &tz); err != nil {
		return err
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	today := cardcycle.Today(s.now(), loc)
	sd, dd, _ := c.days()
	latest, _ := cardcycle.LastClosed(today, sd)
	before := cardcycle.Previous(latest, sd)
	sts, err := loadStatements(ctx, tx, c.id, before.Start)
	if err != nil {
		return err
	}
	txns, err := loadTxns(ctx, tx, c.id, c.currency, before.Start, today.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	for i, cy := range []cardcycle.Cycle{latest, before} {
		var st *stmtRow
		if x, ok := sts[dateStr(cy.End)]; ok {
			st = &x
		}
		v := view(c, cy, st, txns, today, dd, sd)
		due := mustDate(v.DueDate)
		if i == 0 && c.remindStmt && st == nil && today.After(cy.End) && !today.After(cy.End.AddDate(0, 0, statementWindowDays)) {
			if err := remind(ctx, tx, uid, c.id, RemindStatementReady, cy.End); err != nil {
				return err
			}
		}
		if c.remindDue && today.Equal(due.AddDate(0, 0, -3)) {
			owed := v.Status != cardcycle.StatusPaidInFull
			if st == nil {
				owed = v.EstimateAmount != nil && v.EstimateAmount.AmountMinor > 0
			}
			if owed {
				if err := remind(ctx, tx, uid, c.id, RemindDueSoon, cy.End); err != nil {
					return err
				}
			}
		}
		if c.remindOver && st != nil && v.Status == cardcycle.StatusOverdue && !today.After(due.AddDate(0, 0, overdueWindowDays)) {
			if err := remind(ctx, tx, uid, c.id, RemindOverdue, cy.End); err != nil {
				return err
			}
		}
	}
	return nil
}

// remind writes the sent-marker and, when it is new, the notification.
func remind(ctx context.Context, tx pgx.Tx, uid, cardID uuid.UUID, kind string, statementDate time.Time) error {
	tag, err := tx.Exec(ctx, `insert into card_reminders (account_id, user_id, kind, statement_date) values ($1,$2,$3,$4)
		on conflict (account_id, kind, statement_date) do nothing`, cardID, uid, kind, statementDate)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	text := remindTexts[kind]
	id := cardID
	priority := "normal"
	if kind == RemindOverdue {
		priority = "high"
	}
	_, _, err = notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: Category, EventType: "card_" + kind,
		Title: text[0], Body: text[1], DeepLink: "/cards/" + cardID.String(), EntityType: "credit_card", EntityID: &id, Priority: priority,
		DedupeKey: "cards:" + kind + ":" + cardID.String() + ":" + dateStr(statementDate)})
	return database.MapError(err)
}
