package cards

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/cardcycle"
	"montra/backend/internal/platform/database"
)

// CardsCurrencyTotal is the managed cards' figures in one currency (never
// added across currencies).
type CardsCurrencyTotal struct {
	Currency    string          `json:"currency"`
	Outstanding apitypes.Money  `json:"outstanding"`
	Limit       *apitypes.Money `json:"limit,omitempty" doc:"Sum of the limits of cards that have one"`
	Utilization *string         `json:"utilization,omitempty" doc:"Outstanding of cards with a limit ÷ their limits, percent (2 decimals)"`
	AboveNote   bool            `json:"above_note" doc:"Above 30 %"`
}

// CardsNextDue is the soonest due date across cards.
type CardsNextDue struct {
	CardID    uuid.UUID `json:"card_id"`
	Name      string    `json:"name"`
	DueDate   string    `json:"due_date"`
	Status    string    `json:"status" enum:"paid_in_full,minimum_paid,partially_paid,unpaid,overdue,paid_late,not_recorded"`
	Estimated bool      `json:"estimated"`
}

// CardsSummary is the dashboard widget "cards".
type CardsSummary struct {
	Count      int                  `json:"count" doc:"Managed cards"`
	Totals     []CardsCurrencyTotal `json:"totals"`
	NextDue    *CardsNextDue        `json:"next_due,omitempty"`
	Overdue    int                  `json:"overdue" doc:"Cards whose last recorded statement is overdue"`
	DueSoon    int                  `json:"due_soon" doc:"Cards with a payment due in the next 7 days and not paid in full"`
	ToRecord   int                  `json:"to_record" doc:"Cards whose latest statement is not recorded yet"`
	NeedsSetup int                  `json:"needs_setup" doc:"Cards without a statement day or due day"`
}

// Summary is the dashboard widget.
func (s *Service) Summary(ctx context.Context) (*CardsSummary, error) {
	uid, err := userID(ctx)
	if err != nil {
		return nil, err
	}
	out := &CardsSummary{Totals: []CardsCurrencyTotal{}}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		today, err := s.today(ctx, tx, uid)
		if err != nil {
			return err
		}
		list, err := listCards(ctx, tx, uid)
		if err != nil {
			return err
		}
		type agg struct{ out, limOut, lim int64 }
		per := map[string]*agg{}
		hasLimit := map[string]bool{}
		for _, c := range list {
			if c.archivedAt != nil || c.status != "active" {
				continue
			}
			out.Count++
			a := per[c.currency]
			if a == nil {
				a = &agg{}
				per[c.currency] = a
			}
			a.out += c.outstanding()
			if c.limit != nil {
				a.limOut += c.outstanding()
				a.lim += *c.limit
				hasLimit[c.currency] = true
			}
			card, last, err := s.cardDTO(ctx, tx, c, today)
			if err != nil {
				return err
			}
			if card.NeedsCycleDays {
				out.NeedsSetup++
				continue
			}
			if last != nil {
				if last.Status == cardcycle.StatusOverdue {
					out.Overdue++
				}
				if !last.Recorded {
					out.ToRecord++
				}
			}
			if nd := card.NextDue; nd != nil {
				due := mustDate(nd.DueDate)
				if nd.Status != cardcycle.StatusPaidInFull && nd.Status != cardcycle.StatusOverdue && !due.Before(today) && !due.After(today.AddDate(0, 0, 7)) {
					out.DueSoon++
				}
				if out.NextDue == nil || nd.DueDate < out.NextDue.DueDate {
					out.NextDue = &CardsNextDue{CardID: c.id, Name: c.name, DueDate: nd.DueDate, Status: nd.Status, Estimated: nd.Estimated}
				}
			}
		}
		for cur, a := range per {
			t := CardsCurrencyTotal{Currency: cur, Outstanding: m(a.out, cur)}
			if hasLimit[cur] {
				t.Limit = ptr(m(a.lim, cur))
				if bp, above, ok := cardcycle.Utilization(a.limOut, a.lim); ok {
					t.Utilization, t.AboveNote = ptr(cardcycle.PercentText(bp)), above
				}
			}
			out.Totals = append(out.Totals, t)
		}
		sort.Slice(out.Totals, func(i, j int) bool { return out.Totals[i].Currency < out.Totals[j].Currency })
		return nil
	})
	return out, database.MapError(err)
}

// ---------------------------------------------------------------- calendar

// Calendar kinds.
const (
	KindCardDue       = "card_due"
	KindCardStatement = "card_statement"
)

// CalendarEvent is a card date for the planning calendar.
type CalendarEvent struct {
	Date   time.Time
	Kind   string // KindCardDue or KindCardStatement
	CardID uuid.UUID
	Title  string // the card's name
	Amount *apitypes.Money
	Status string // expected, scheduled, posted, paid or overdue
}

// CalendarInTx lists uid's card statement dates and due dates from..to
// (managed active cards with cycle days). A due date shows what is left of
// a recorded statement (paid once the minimum is met, overdue as the
// status rules say); unrecorded cycles are expected, without an amount.
func (s *Service) CalendarInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, from, to time.Time) ([]CalendarEvent, error) {
	list, err := listCards(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	today, err := s.today(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	from, to = cardcycle.Day(from), cardcycle.Day(to)
	out := []CalendarEvent{}
	for _, c := range list {
		sd, dd, ok := c.days()
		if !ok || c.archivedAt != nil || c.status != "active" {
			continue
		}
		// Cycles whose statement date or due date can fall in the range.
		first := cardcycle.Previous(cardcycle.Previous(cardcycle.CycleFor(from, sd), sd), sd)
		sts, err := loadStatements(ctx, tx, c.id, first.Start)
		if err != nil {
			return nil, err
		}
		txns, err := loadTxns(ctx, tx, c.id, c.currency, first.Start, to.AddDate(0, 0, 62))
		if err != nil {
			return nil, err
		}
		for cy := first; !cy.End.After(to.AddDate(0, 0, 1)); cy = cardcycle.Next(cy, sd) {
			var st *stmtRow
			if x, ok := sts[dateStr(cy.End)]; ok {
				st = &x
			}
			if !cy.End.Before(from) && !cy.End.After(to) {
				status := "expected"
				if st != nil {
					status = "posted"
				}
				out = append(out, CalendarEvent{Date: cy.End, Kind: KindCardStatement, CardID: c.id, Title: c.name, Status: status})
			}
			v := view(c, cy, st, txns, today, dd, sd)
			due := mustDate(v.DueDate)
			if due.Before(from) || due.After(to) {
				continue
			}
			e := CalendarEvent{Date: due, Kind: KindCardDue, CardID: c.id, Title: c.name}
			switch v.Status {
			case cardcycle.StatusNotRecorded:
				e.Status = "expected"
			case cardcycle.StatusPaidInFull, cardcycle.StatusMinimumPaid, cardcycle.StatusPaidLate:
				e.Status, e.Amount = "paid", v.Remaining
			case cardcycle.StatusOverdue:
				e.Status, e.Amount = "overdue", v.Remaining
			default:
				e.Status, e.Amount = "scheduled", v.Remaining
			}
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out, nil
}
