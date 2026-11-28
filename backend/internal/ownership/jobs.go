package ownership

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/owned"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/jobs"
)

// JobReminders (hourly) sends the Things I Own reminders that are due, at
// most once per threshold.
const JobReminders = "ownership.reminders"

// NotificationCategory is the preference category of every Things I Own
// notification.
const NotificationCategory = "ownership"

// Notification texts (docs/PENDING_FEATURE.md §5.4 B): no item names,
// amounts or notes; the deep link carries the item ID only.
const (
	TitleReturn  = "Return window closing soon for an item you track."
	TitleWarrant = "Warranty ending soon for an item you track."
	TitleService = "Service due for an item you track."
	TitleCover   = "Cover renewal coming up for an item you track."
	BodyOpen     = "Open Things I Own to see it."
)

var titles = map[string]string{owned.RemindReturn: TitleReturn, owned.RemindWarr30: TitleWarrant, owned.RemindWarr7: TitleWarrant,
	owned.RemindService: TitleService, owned.RemindCover: TitleCover}

// reminderBatch bounds one page of the scan.
const reminderBatch = 500

// RegisterJobs registers Things I Own jobs.
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobReminders, func(ctx context.Context, _ jobs.Job) error { return s.Reminders(ctx) },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

// Reminders sends every reminder due now. Candidates are items still in
// their owner's life with a date near a threshold (or a schedule that may
// be due); each threshold is checked in the owner's time zone and sent
// only when its sent-marker is inserted, so it fires exactly once. Items
// whose life has ended are never candidates. Times come from the service
// clock.
func (s *Service) Reminders(ctx context.Context) error {
	now := s.now()
	day := owned.Day(now.UTC())
	after := uuid.Nil
	for {
		var last uuid.UUID
		n := 0
		err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select `+itemCols+`, coalesce(p.timezone, 'UTC')`+itemFrom+`
				join users u on u.id = i.user_id left join user_preferences p on p.user_id = i.user_id
				where i.status in ('owned','lent','in_repair') and u.status = 'active' and i.id > $2 and (
				  (i.return_window_days is not null and i.purchased_on + i.return_window_days between $1::date - 1 and $1::date + 3)
				  or (i.warranty_months is not null and ((coalesce(i.warranty_start_on, i.purchased_on) + make_interval(months => i.warranty_months))::date - 1)
				      between $1::date - 1 and $1::date + 32)
				  or exists (select 1 from owned_item_coverages c where c.item_id = i.id and c.removed_at is null and c.ends_on between $1::date - 1 and $1::date + 32)
				  or exists (select 1 from owned_item_service_schedules sc where sc.item_id = i.id and sc.removed_at is null
				      and (sc.next_due_on <= $1::date + 1 or sc.next_due_reading is not null)))
				order by i.id limit $3`, day, after, reminderBatch)
			if err != nil {
				return err
			}
			var items []*itemRow
			zones := map[uuid.UUID]string{}
			for rows.Next() {
				var x itemRow
				var tz string
				if err := rows.Scan(&x.ID, &x.owner, &x.Name, &x.CategoryID, &x.CategoryName, &x.Room, &x.Model, &x.SerialNumber, &x.SellerName, &x.cur,
					&x.price, &x.purchased, &x.Source, &x.TransactionID, &x.ReceiptID, &x.WishlistItemID, &x.ParentItemID, &x.ReplacedItemID,
					&x.Status, &x.ReturnWindowDays, &x.warrMonths, &x.warrStarts, &x.warrStartOn, &x.currentValue, &x.currentOn,
					&x.DepreciationYears, &x.usageMethod, &x.estCount, &x.estPeriod, &x.usageUnit, &x.EndedAt, &x.Version, &x.CreatedAt,
					&x.UpdatedAt, &x.txStatus, &x.notes, &x.PhotoFileID, &tz); err != nil {
					rows.Close()
					return err
				}
				x.purchased = owned.Day(x.purchased)
				items = append(items, &x)
				zones[x.ID] = tz
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			if err := attach(ctx, tx, items); err != nil {
				return err
			}
			for _, x := range items {
				last, n = x.ID, n+1
				loc, err := time.LoadLocation(zones[x.ID])
				if err != nil {
					loc = time.UTC
				}
				if err := s.remindItem(ctx, tx, x, owned.Day(now.In(loc))); err != nil {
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

// remindItem inserts the sent-markers of the thresholds due today and
// notifies for each one inserted (never for a superseded 30-day warning).
func (s *Service) remindItem(ctx context.Context, tx pgx.Tx, x *itemRow, today time.Time) error {
	in := owned.ReminderInput{Status: x.Status, ItemRef: x.ID.String()}
	if x.ReturnWindowDays != nil {
		in.ReturnClosesOn = ptr(owned.ReturnClosesOn(x.purchased, int(*x.ReturnWindowDays)))
	}
	if e := x.coverageInput().ManufacturerEnds(); e != nil {
		in.Warranties = append(in.Warranties, owned.WarrantyEnd{Ref: x.ID.String(), Ends: *e})
	}
	rows, err := tx.Query(ctx, `select id, kind, ends_on from owned_item_coverages where item_id = $1 and removed_at is null`, x.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id uuid.UUID
		var kind string
		var ends time.Time
		if err := rows.Scan(&id, &kind, &ends); err != nil {
			rows.Close()
			return err
		}
		if kind == CoverExtended {
			in.Warranties = append(in.Warranties, owned.WarrantyEnd{Ref: id.String(), Ends: owned.Day(ends)})
		} else {
			in.Covers = append(in.Covers, owned.CoverEnd{Ref: id.String(), Ends: owned.Day(ends)})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, sc := range x.schedules {
		due, _ := owned.Due(sc.domain(), today, x.latestReading)
		in.Schedules = append(in.Schedules, owned.ScheduleDue{Ref: sc.id.String(), Cycle: owned.CycleKey(sc.domain()), Due: due})
	}
	for _, r := range owned.DueReminders(in, today) {
		ref, err := uuid.Parse(r.Ref)
		if err != nil {
			continue
		}
		outcome := "sent"
		if r.Superseded {
			outcome = "superseded"
		}
		tag, err := tx.Exec(ctx, `insert into owned_item_reminders (item_id, user_id, kind, ref_id, due_key, outcome, sent_at) values ($1,$2,$3,$4,$5,$6,$7)
			on conflict do nothing`, x.ID, x.owner, r.Kind, ref, r.Key, outcome, s.now())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 || r.Superseded {
			continue
		}
		id := x.ID
		if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: x.owner, Category: NotificationCategory,
			EventType: "ownership_" + r.Kind, Title: titles[r.Kind], Body: BodyOpen, DeepLink: "/things-i-own/items/" + id.String(),
			EntityType: "owned_item", EntityID: &id, DedupeKey: "ownership:" + r.Kind + ":" + ref.String() + ":" + r.Key}); err != nil {
			return err
		}
	}
	return nil
}
