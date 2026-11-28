package lendborrow

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/apitypes"
	"montra/backend/internal/domain/iou"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
)

// IOUForgiveInput forgives all or part of what remains.
type IOUForgiveInput struct {
	Version int32  `json:"version"`
	Amount  string `json:"amount,omitempty" doc:"Part to forgive; omit to forgive everything that remains today"`
	// RecordAsGift and GiftFamilyID link the forgiven amount to the Gift
	// Register (docs/PENDING_FEATURE.md §9).
	RecordAsGift *bool      `json:"record_as_gift,omitempty" doc:"Default true: also record it on your Gift Register as a gift given (gift_record_id links both ways)"`
	GiftFamilyID *uuid.UUID `json:"gift_family_id,omitempty" doc:"The Gift Register card to record it under (default: the card named after the other person, created when missing)"`
}

// ForgivenGift is a forgiven amount to record as a gift given.
type ForgivenGift struct {
	GiftID        uuid.UUID // chosen here: the forgiveness row points at it
	ForgivenessID uuid.UUID
	IOUID         uuid.UUID
	PersonName    string // the other person as the forgiver sees them
	FamilyID      *uuid.UUID
	AmountMinor   int64
	Currency      string
	On            time.Time
}

// IOUForgivenessDTO is a forgiven amount (recorded as a gift given).
type IOUForgivenessDTO struct {
	ID             uuid.UUID       `json:"id"`
	Amount         apitypes.Money  `json:"amount"`
	ForgivenOn     string          `json:"forgiven_on"`
	Whole          bool            `json:"whole" doc:"Everything that remained was forgiven"`
	ToInterest     *apitypes.Money `json:"to_interest,omitempty"`
	ToPrincipal    *apitypes.Money `json:"to_principal,omitempty"`
	RemainingAfter *apitypes.Money `json:"remaining_after,omitempty"`
	CountsAsGift   bool            `json:"counts_as_gift_given" doc:"Always true: a forgiven amount is a gift given"`
	GiftRecordID   *uuid.UUID      `json:"gift_record_id,omitempty" doc:"The Gift Register gift given that records it (when recorded; only for the person who forgave)"`
	ForgivenByMe   bool            `json:"forgiven_by_me"`
	CreatedAt      time.Time       `json:"created_at"`
}

func (s *Service) forgivenesses(ctx context.Context, tx pgx.Tx, x *row, r *iou.Result) ([]IOUForgivenessDTO, error) {
	applied := map[string]iou.Applied{}
	for _, a := range r.Applied {
		applied[a.Ref] = a
	}
	// gift_record_id is the forgiver's own Gift Register record: only they see it.
	rows, err := tx.Query(ctx, `select id, amount_minor, forgiven_on, whole,
		case when forgiven_by = montra.current_user_id() then gift_record_id end, created_at, forgiven_by = montra.current_user_id()
		from iou_forgivenesses where iou_id = $1 order by forgiven_on desc, created_at desc`, x.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IOUForgivenessDTO{}
	for rows.Next() {
		var f IOUForgivenessDTO
		var amt int64
		var on time.Time
		if err := rows.Scan(&f.ID, &amt, &on, &f.Whole, &f.GiftRecordID, &f.CreatedAt, &f.ForgivenByMe); err != nil {
			return nil, err
		}
		f.Amount, f.ForgivenOn, f.CountsAsGift = money(amt, x.Currency), dateStr(on), true
		if a, ok := applied[f.ID.String()]; ok {
			i, p, rem := money(a.Interest, x.Currency), money(a.Principal, x.Currency), money(a.RemainingAfter, x.Currency)
			f.ToInterest, f.ToPrincipal, f.RemainingAfter = &i, &p, &rem
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Forgive forgives the remaining amount or part of it (the lender; the
// owner of a private record). The forgiven part is recorded as a gift
// given; forgiving everything that remains closes the IOU as forgiven.
func (s *Service) Forgive(ctx context.Context, id uuid.UUID, in IOUForgiveInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if !x.actsAsLender(me) {
			return apperr.Forbidden()
		}
		if x.readOnly() {
			return errReadOnly()
		}
		if x.Status != iou.StatusOpen {
			return errFinal(x.Status)
		}
		today := s.today(x.Timezone)
		r, err := s.compute(ctx, tx, x)
		if err != nil {
			return err
		}
		amount := r.Remaining
		if strings.TrimSpace(in.Amount) != "" {
			if amount, err = finance.ParseAmount("body.amount", in.Amount, x.Currency); err != nil {
				return err
			}
		}
		if amount <= 0 {
			return apperr.ConflictCode("nothing_remaining", "Nothing remains to forgive.", nil)
		}
		if err := s.checkFits(ctx, tx, x, iou.Event{Ref: "new", Kind: iou.EventForgiveness, Date: today, Amount: amount}, false, nil); err != nil {
			return err
		}
		fid := uuid.New()
		whole := amount == r.Remaining
		var giftID *uuid.UUID
		if s.GiftRecorder != nil && (in.RecordAsGift == nil || *in.RecordAsGift) {
			g := uuid.New()
			giftID = &g
		}
		if _, err := tx.Exec(ctx, `insert into iou_forgivenesses (id, iou_id, forgiven_by, amount_minor, currency, forgiven_on, whole, gift_record_id)
			values ($1,$2,$3,$4,$5,$6,$7,$8)`, fid, x.ID, me, amount, x.Currency, today, whole, giftID); err != nil {
			return err
		}
		if giftID != nil {
			if err := s.GiftRecorder(ctx, tx, me, ForgivenGift{GiftID: *giftID, ForgivenessID: fid, IOUID: x.ID, PersonName: x.PersonName,
				FamilyID: in.GiftFamilyID, AmountMinor: amount, Currency: x.Currency, On: today}); err != nil {
				return err
			}
		}
		amt := amount
		if err := event(ctx, tx, me, &x.ID, nil, "forgiven", &fid, &amt, map[string]any{"whole": whole, "counts_as_gift_given": true}); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "iou_forgiveness", fid, "created", map[string]any{"iou_id": x.ID, "whole": whole,
			"recorded_as_gift_given": true, "gift_register_record": giftID != nil}); err != nil {
			return err
		}
		return s.afterMoneyEvent(ctx, tx, me, x, NoticeForgiven)
	})
}

// SendReminder sends one polite reminder to the borrower (the lender of a
// shared open loan; at most once every 7 days; never when muted or
// between people who blocked each other).
func (s *Service) SendReminder(ctx context.Context, id uuid.UUID) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, nil, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if !x.shared() || x.roleOf(me) != RoleLender {
			return apperr.Forbidden()
		}
		if x.readOnly() {
			return errReadOnly()
		}
		if x.Status != iou.StatusOpen {
			return errFinal(x.Status)
		}
		if x.RemindersMutedAt != nil {
			return apperr.Rule("reminders_muted", "They muted reminders for this loan.", nil)
		}
		var last *time.Time
		if err := tx.QueryRow(ctx, `select max(sent_at) from iou_reminders where iou_id = $1`, x.ID).Scan(&last); err != nil {
			return err
		}
		if last != nil && s.now().Before(last.Add(reminderGap)) {
			next := last.Add(reminderGap).UTC()
			return apperr.Rule("reminder_too_soon", "You can send one reminder a week for each loan.",
				map[string]string{"next_allowed_at": next.Format(time.RFC3339)})
		}
		recipient := *x.other(me)
		if _, err := tx.Exec(ctx, `insert into iou_reminders (iou_id, sender_id, recipient_id, delivered, sent_at) values ($1,$2,$3,true,$4)`,
			x.ID, me, recipient, s.now()); err != nil {
			return err
		}
		if err := event(ctx, tx, me, &x.ID, nil, "reminder_sent", nil, nil, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "iou", x.ID, "reminder_sent", nil); err != nil {
			return err
		}
		return notify(ctx, tx, me, &recipient, NoticeReminder, "iou", x.ID)
	})
}

// IOUMuteInput mutes or unmutes reminders for one loan.
type IOUMuteInput struct {
	Muted bool `json:"muted"`
}

// MuteReminders lets the borrower mute (or unmute) reminders for one
// loan. The lender sees that reminders are muted, never why.
func (s *Service) MuteReminders(ctx context.Context, id uuid.UUID, in IOUMuteInput) (*IOUDetailDTO, error) {
	return s.mutate(ctx, id, nil, func(tx pgx.Tx, me uuid.UUID, x *row) error {
		if !x.shared() || x.roleOf(me) != RoleBorrower {
			return apperr.Forbidden()
		}
		if (x.RemindersMutedAt != nil) == in.Muted {
			return nil
		}
		kind := "reminders_unmuted"
		var at *time.Time
		if in.Muted {
			n := s.now()
			kind, at = "reminders_muted", &n
		}
		if _, err := tx.Exec(ctx, `update ious set reminders_muted_at = $2 where id = $1`, x.ID, at); err != nil {
			return err
		}
		if err := event(ctx, tx, me, &x.ID, nil, kind, nil, nil, nil); err != nil {
			return err
		}
		return record(ctx, tx, me, "iou", x.ID, kind, nil)
	})
}
