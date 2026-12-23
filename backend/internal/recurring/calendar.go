package recurring

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/subscriptions"
)

// CalendarItem is one dated planning entry.
type CalendarItem struct {
	Date         string          `json:"date"`
	Kind         string          `json:"kind" enum:"recurring,bill,group_expense,subscription_renewal,trial_end,goal_target,think_twice_decision,iou_promise,item_due_back,gift_event,warranty_end,return_window_end,service_due,money_map_review,emi_due,deposit_maturity,card_due,card_statement,premium_due,policy_ends,low_balance,document_expires" doc:"A trial whose first charge falls on its end date is one trial_end item carrying that charge's amount; iou_promise is a Lend & Borrow promise date (amount: what remains), item_due_back a lent item's due-back date; gift_event a Gift Register event (amount: the planned amount until a gift given is recorded, then status paid); warranty_end, return_window_end and service_due are Things I Own dates (warranty or extended warranty last day, last day to return, service due by date); money_map_review is when your Money Map is due for its six-monthly review; emi_due is a Loans & EMI Planner installment (amount: what is still due; status paid, overdue, skipped in a moratorium, or scheduled); deposit_maturity is an Investments FD, RD or PPF maturity date (amount: the maturity figure as per the bank when entered, else as per the terms; status expected, or paid once the payout or renewal is recorded); card_statement is a Credit Card Manager statement date (status expected, or posted once the statement is recorded) and card_due its payment due date (amount: what is left of the recorded statement; status paid once the minimum is met, overdue, scheduled, or expected without a recorded statement); low_balance is the first day of a stretch on which the Cash-flow Forecast projects one of your accounts under its buffer (title: the account's name; no amount; status expected); document_expires is a Renewals and Documents expiry date (title: the document's label; no amount; status expected, or overdue once it has passed)"`
	Title        string          `json:"title"`
	Amount       *apitypes.Money `json:"amount,omitempty"`
	Status       string          `json:"status" enum:"scheduled,posted,paid,skipped,overdue,projected,expected,target,decision" doc:"Occurrence status; projected = beyond the generated horizon; expected = subscription renewal or trial end; target = goal target date; decision = a Think Twice item's decision date"`
	EntityType   string          `json:"entity_type" enum:"recurring_rule,bill,group_recurring_expense,subscription,goal,wishlist_item,iou,item_loan,gift_event,owned_item,money_map,loan,holding,credit_card,insurance_policy,account,renewal_document"`
	EntityID     uuid.UUID       `json:"entity_id"`
	OccurrenceID *uuid.UUID      `json:"occurrence_id,omitempty"`
	PostponedTo  *string         `json:"postponed_to,omitempty" doc:"Set when the occurrence was moved; date is then the new date"`
	ScheduledOn  *string         `json:"scheduled_on,omitempty" doc:"The originally scheduled date of a moved occurrence"`
	GroupID      *uuid.UUID      `json:"group_id,omitempty" doc:"Shared expenses of one of your groups"`
	PartyKind    *string         `json:"party_kind,omitempty" enum:"named,deleted,montra_user" doc:"iou_promise: who the loan is with, as Lend & Borrow's person.party_kind. title is their name only when named; otherwise it is empty and the client shows its own words for a deleted member or a Montra member whose name you may not see"`
}

const maxCalendarDays = 93

// Calendar merges recurring occurrences, bills, subscription renewals,
// trial ends and goal target dates for a date range (renewal calendar).
func (s *Service) Calendar(ctx context.Context, fromS, toS string) ([]CalendarItem, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []CalendarItem{}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		u, err := finance.LoadUser(ctx, tx, uid)
		if err != nil {
			return err
		}
		today := localToday(s.now(), u.Loc)
		from, to := today, today.AddDate(0, 0, 30)
		if fromS != "" {
			d, err := finance.ParseDate("query.from", fromS, u.Loc)
			if err != nil {
				return err
			}
			from = dateOnly(d)
		}
		if toS != "" {
			d, err := finance.ParseDate("query.to", toS, u.Loc)
			if err != nil {
				return err
			}
			to = dateOnly(d)
		}
		if to.Before(from) || to.Sub(from) > maxCalendarDays*24*time.Hour {
			return apperr.Validation("Choose a range of at most 93 days.")
		}
		// Materialized occurrences.
		occ, err := queryOccs(ctx, tx, `coalesce(o.postponed_to, o.occurrence_date) between $1 and $2 and o.status <> 'cancelled'
			order by coalesce(o.postponed_to, o.occurrence_date)`, from, to)
		if err != nil {
			return err
		}
		for i := range occ {
			o := occ[i]
			item := CalendarItem{Date: o.EffectiveDate, Kind: "recurring", Title: o.RuleName, Amount: o.Amount, Status: o.Status,
				EntityType: "recurring_rule", EntityID: o.RuleID, OccurrenceID: &occ[i].ID}
			if o.PostponedTo != nil {
				scheduled := o.OccurrenceDate
				item.PostponedTo, item.ScheduledOn = o.PostponedTo, &scheduled
			}
			if o.BillID != nil {
				item.Kind, item.EntityType, item.EntityID = "bill", "bill", *o.BillID
			}
			if o.GroupID != nil {
				item.Kind, item.EntityType, item.GroupID = "group_expense", "group_recurring_expense", o.GroupID
			}
			out = append(out, item)
		}
		// Projected occurrences beyond each active rule's generated horizon.
		rows, err := tx.Query(ctx, `select `+ruleCols+` from recurring_rules where status = 'active' and (generated_through is null or generated_through < $1)`, to)
		if err != nil {
			return err
		}
		var rules []*ruleRow
		for rows.Next() {
			x, err := scanRule(rows)
			if err != nil {
				rows.Close()
				return err
			}
			rules = append(rules, x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, x := range rules {
			spec, err := x.spec()
			if err != nil {
				continue
			}
			start := from
			if x.generated != nil && !x.generated.Before(start) {
				start = x.generated.AddDate(0, 0, 1)
			}
			var bill *uuid.UUID
			if x.Kind == "bill" {
				var b uuid.UUID
				if err := tx.QueryRow(ctx, `select id from bills where recurring_rule_id = $1`, x.ID).Scan(&b); err == nil {
					bill = &b
				}
			}
			for _, d := range spec.Between(start, to, 200) {
				item := CalendarItem{Date: finance.LocalDateString(d), Kind: "recurring", Title: x.Name, Amount: x.Amount, Status: "projected",
					EntityType: "recurring_rule", EntityID: x.ID}
				if bill != nil {
					item.Kind, item.EntityType, item.EntityID = "bill", "bill", *bill
				}
				if x.GroupID != nil {
					item.Kind, item.EntityType, item.GroupID = "group_expense", "group_recurring_expense", x.GroupID
				}
				out = append(out, item)
			}
		}
		// Subscription renewals and trial ends.
		srows, err := tx.Query(ctx, `select id, name, amount_minor, currency, billing_frequency, interval_count, interval_unit, start_date,
			next_renewal_date, trial_ends_on, status from subscriptions where status in ('trial','active')`)
		if err != nil {
			return err
		}
		type sub struct {
			id          uuid.UUID
			name, cur   string
			amount      int64
			freq        string
			interval    int16
			unit        *string
			start       time.Time
			next, trial *time.Time
			status      string
		}
		subs, err := pgx.CollectRows(srows, func(r pgx.CollectableRow) (sub, error) {
			var x sub
			err := r.Scan(&x.id, &x.name, &x.amount, &x.cur, &x.freq, &x.interval, &x.unit, &x.start, &x.next, &x.trial, &x.status)
			return x, err
		})
		if err != nil {
			return err
		}
		for _, x := range subs {
			trialEnd := ""
			if x.status == "trial" && x.trial != nil {
				trialEnd = finance.LocalDateString(*x.trial)
			}
			firstCharge := false
			if x.next != nil {
				r := subscriptions.RenewalSchedule(x.freq, x.interval, x.unit, x.start, *x.next)
				for _, d := range r.Between(from, to, 100) {
					// The first charge when a trial ends is one item: the trial end.
					if ds := finance.LocalDateString(d); ds == trialEnd {
						firstCharge = true
						continue
					}
					out = append(out, CalendarItem{Date: finance.LocalDateString(d), Kind: "subscription_renewal", Title: x.name,
						Amount: apitypes.MP(&x.amount, x.cur), Status: "expected", EntityType: "subscription", EntityID: x.id})
				}
			}
			if trialEnd != "" && !x.trial.Before(from) && !x.trial.After(to) {
				item := CalendarItem{Date: trialEnd, Kind: "trial_end", Title: x.name, Status: "expected",
					EntityType: "subscription", EntityID: x.id}
				if firstCharge {
					item.Amount = apitypes.MP(&x.amount, x.cur)
				}
				out = append(out, item)
			}
		}
		// Think Twice decision dates: when the wait of an open item ends (your
		// local date). The title is the item name; amounts are not shown.
		wrows, err := tx.Query(ctx, `select id, name, wait_ends_at from wishlist_items where user_id = $1
			and status in ('waiting','ready_to_decide') and wait_ends_at >= $2 and wait_ends_at < $3 order by wait_ends_at limit 300`,
			uid, time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, u.Loc), time.Date(to.Year(), to.Month(), to.Day()+1, 0, 0, 0, 0, u.Loc))
		if err != nil {
			return err
		}
		wishes, err := pgx.CollectRows(wrows, func(r pgx.CollectableRow) (CalendarItem, error) {
			var c CalendarItem
			var at time.Time
			err := r.Scan(&c.EntityID, &c.Title, &at)
			c.Date, c.Kind, c.Status, c.EntityType = finance.LocalDateString(at.In(u.Loc)), "think_twice_decision", "decision", "wishlist_item"
			return c, err
		})
		if err != nil {
			return err
		}
		out = append(out, wishes...)
		for _, src := range s.CalendarSources {
			items, err := src(ctx, tx, uid, from, to)
			if err != nil {
				return err
			}
			out = append(out, items...)
		}
		// Goal target dates.
		grows, err := tx.Query(ctx, `select id, name, target_date from goals where status = 'active' and target_date between $1 and $2`, from, to)
		if err != nil {
			return err
		}
		defer grows.Close()
		for grows.Next() {
			var id uuid.UUID
			var name string
			var d time.Time
			if err := grows.Scan(&id, &name, &d); err != nil {
				return err
			}
			out = append(out, CalendarItem{Date: finance.LocalDateString(d), Kind: "goal_target", Title: name, Status: "target",
				EntityType: "goal", EntityID: id})
		}
		return grows.Err()
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Kind < out[j].Kind
	})
	return out, nil
}
