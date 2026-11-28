package lendborrow

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/iou"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// PhotoPurpose is the upload purpose of an item photo (location metadata
// is refused, like community images).
const PhotoPurpose = "item_loan_photo"

// ItemLoanDTO is a thing lent or borrowed.
type ItemLoanDTO struct {
	ID                    uuid.UUID                    `json:"id"`
	Person                LendBorrowPersonRef          `json:"person"`
	MyRole                string                       `json:"my_role" enum:"lender,borrower" doc:"lender: the thing is yours"`
	Visibility            string                       `json:"visibility" enum:"private,shared"`
	Status                string                       `json:"status" enum:"lent,returned,closed_with_note,given_away"`
	Acknowledgement       string                       `json:"acknowledgement" enum:"not_needed,pending,confirmed,declined" doc:"Shared: whether the other person (the one who did not record it) confirmed it: the borrower that they have it, or the lender that they lent it"`
	Overdue               bool                         `json:"overdue" doc:"Still lent after its due-back date"`
	ItemName              string                       `json:"item_name"`
	PhotoFileID           *uuid.UUID                   `json:"photo_file_id,omitempty" doc:"Location data removed; read with GET /files/{id}/access"`
	ConditionLent         string                       `json:"condition_lent" enum:"good,fair,worn"`
	ConditionLentNote     *string                      `json:"condition_lent_note,omitempty"`
	ConditionReturned     *string                      `json:"condition_returned,omitempty" enum:"good,fair,worn"`
	ConditionReturnedNote *string                      `json:"condition_returned_note,omitempty"`
	LentOn                string                       `json:"lent_on"`
	DueBackOn             *string                      `json:"due_back_on,omitempty"`
	ReturnedOn            *string                      `json:"returned_on,omitempty"`
	CloseOutcome          *string                      `json:"close_outcome,omitempty" enum:"lost,damaged"`
	CloseNote             *string                      `json:"close_note,omitempty"`
	CompensationIOUID     *uuid.UUID                   `json:"compensation_iou_id,omitempty"`
	OwnedItemID           *uuid.UUID                   `json:"owned_item_id,omitempty" doc:"The lender's Things I Own item (visible to the lender only in Things I Own)"`
	Owned                 bool                         `json:"owned" doc:"You created this record"`
	ReadOnly              bool                         `json:"read_only"`
	MyNote                *string                      `json:"my_note,omitempty" doc:"Your private note"`
	Proposals             []ItemLoanProposalDTO        `json:"proposals,omitempty" doc:"Detail only: proposed changes to a confirmed shared loan, pending first, then history"`
	Timeline              []LendBorrowTimelineEntryDTO `json:"timeline,omitempty" doc:"Detail only, oldest first"`
	Actions               ItemLoanActions              `json:"actions"`
	Version               int32                        `json:"version"`
	CreatedAt             time.Time                    `json:"created_at"`
	UpdatedAt             time.Time                    `json:"updated_at"`
}

// ItemLoanActions says what the caller may do now.
type ItemLoanActions struct {
	Edit          bool `json:"edit" doc:"PATCH: private records, or shared ones the other person has not confirmed (the person who recorded it)"`
	ProposeChange bool `json:"propose_change" doc:"Confirmed shared loans: the name, photo, condition note and due-back date change only when the other person accepts"`
	Acknowledge   bool `json:"acknowledge" doc:"The other person (who did not record it) confirms it: the borrower that they have it, the lender that they lent it"`
	MarkReturn    bool `json:"mark_returned"`
	Close         bool `json:"close"`
	GiveAway      bool `json:"give_away"`
}

const itemCols = `l.id, l.owner_user_id, l.counterpart_user_id, l.counterpart_deleted, l.direction, l.visibility, l.status, l.acknowledgement,
	l.item_name, l.photo_file_id, l.condition_lent, l.condition_lent_note, l.condition_returned, l.condition_returned_note, l.lent_on, l.due_back_on,
	l.returned_on, l.close_outcome, l.close_note, l.compensation_iou_id, l.owned_item_id, l.timezone, l.version, l.created_at, l.updated_at,
	case when l.owner_user_id = montra.current_user_id()
	     then case when l.counterpart_deleted then null
	               else coalesce(montra.lend_borrow_party_name(l.counterpart_user_id), l.counterpart_name) end
	     else montra.lend_borrow_party_name(l.owner_user_id) end,
	(l.visibility = 'shared' and l.counterpart_user_id is not null and montra.is_blocked_between(l.owner_user_id, l.counterpart_user_id)),
	l.counterpart_name`

type itemRow struct {
	ItemLoanDTO
	OwnerID     uuid.UUID
	Counterpart *uuid.UUID
	Deleted     bool
	Direction   string
	Lent        time.Time
	Due         *time.Time
	Timezone    string
	Blocked     bool
	TypedName   string
	ShownName   *string // the other person's name as the caller may see it (nil: hidden or deleted)
	PersonName  string  // ShownName, or the stored fallback text (see fallbackName)
}

func scanItem(r pgx.Row) (*itemRow, error) {
	var x itemRow
	var returned *time.Time
	if err := r.Scan(&x.ID, &x.OwnerID, &x.Counterpart, &x.Deleted, &x.Direction, &x.Visibility, &x.Status, &x.Acknowledgement, &x.ItemName,
		&x.PhotoFileID, &x.ConditionLent, &x.ConditionLentNote, &x.ConditionReturned, &x.ConditionReturnedNote, &x.Lent, &x.Due, &returned,
		&x.CloseOutcome, &x.CloseNote, &x.CompensationIOUID, &x.OwnedItemID, &x.Timezone, &x.Version, &x.CreatedAt, &x.UpdatedAt, &x.ShownName,
		&x.Blocked, &x.TypedName); err != nil {
		return nil, err
	}
	x.PersonName = fallbackName(x.ShownName, x.Deleted)
	x.LentOn, x.DueBackOn, x.ReturnedOn = dateStr(x.Lent), dateStrP(x.Due), dateStrP(returned)
	return &x, nil
}

func (x *itemRow) shared() bool { return x.Visibility == VisShared && x.Counterpart != nil }

func (x *itemRow) role(me uuid.UUID) string {
	if (x.Direction == DirLent) == (x.OwnerID == me) {
		return RoleLender
	}
	return RoleBorrower
}

func (x *itemRow) other(me uuid.UUID) *uuid.UUID {
	if !x.shared() {
		return nil
	}
	if x.OwnerID == me {
		return x.Counterpart
	}
	return &x.OwnerID
}

// lenderSide: the lender, or the owner of a private record.
func (x *itemRow) lenderSide(me uuid.UUID) bool {
	return (!x.shared() && x.OwnerID == me) || x.role(me) == RoleLender
}

// termsConfirmed: both people agreed on a shared loan, so its shared details
// (name, photo, condition note, due-back date) change only by proposal.
func (x *itemRow) termsConfirmed() bool { return x.shared() && x.Acknowledgement == "confirmed" }

// canEdit: the owner of a private record, or the person who recorded a
// shared one until the other person confirms it.
func (x *itemRow) canEdit(me uuid.UUID) bool {
	return x.OwnerID == me && !x.termsConfirmed()
}

// awaitsMyAcknowledgement: a shared loan the caller did not record and has
// not answered yet (the borrower confirms they have it; for a borrowed
// record, the lender confirms they lent it). Never while either blocked the
// other (the record is read-only).
func (x *itemRow) awaitsMyAcknowledgement(me uuid.UUID) bool {
	return x.shared() && x.OwnerID != me && x.Acknowledgement == "pending" && !x.Blocked
}

func (s *Service) finishItem(me uuid.UUID, x *itemRow) ItemLoanDTO {
	d := x.ItemLoanDTO
	d.Person = partyRef(x.ShownName, x.Deleted)
	if o := x.other(me); o != nil {
		id := *o
		d.Person.UserID, d.Person.OnApp = &id, true
	}
	d.MyRole, d.Owned, d.ReadOnly = x.role(me), x.OwnerID == me, x.shared() && x.Blocked
	if x.OwnerID != me {
		d.OwnedItemID = nil // the lender's own Things I Own record
	}
	d.Overdue = x.Status == iou.ItemLent && x.Due != nil && s.today(x.Timezone).After(*x.Due)
	if !d.ReadOnly && x.Status == iou.ItemLent {
		lender := x.lenderSide(me)
		d.Actions = ItemLoanActions{Edit: x.canEdit(me), ProposeChange: x.termsConfirmed(), Acknowledge: x.awaitsMyAcknowledgement(me),
			MarkReturn: lender, Close: lender, GiveAway: lender}
	}
	return d
}

func loadItem(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (*itemRow, error) {
	q := `select ` + itemCols + ` from item_loans l where l.id = $1`
	if lock {
		q += ` for update of l`
	}
	x, err := scanItem(tx.QueryRow(ctx, q, id))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("item_loan")
	}
	return x, err
}

// ItemListFilter selects item loans.
type ItemListFilter struct {
	Tab          string    `query:"tab" enum:"open,closed,all," doc:"open (default): still lent; closed: returned, closed or given away"`
	PersonUserID uuid.UUID `query:"person_user_id"`
	PersonName   string    `query:"person_name" maxLength:"80"`
}

func (s *Service) itemRows(ctx context.Context, tx pgx.Tx, f ItemListFilter) ([]*itemRow, error) {
	where, args := []string{"true"}, []any{}
	switch f.Tab {
	case "", "open":
		where = append(where, "l.status = 'lent'")
	case "closed":
		where = append(where, "l.status <> 'lent'")
	}
	if f.PersonUserID != uuid.Nil {
		args = append(args, f.PersonUserID)
		where = append(where, "((l.owner_user_id = montra.current_user_id() and l.counterpart_user_id = $1 and not l.counterpart_deleted) or (l.counterpart_user_id = montra.current_user_id() and l.owner_user_id = $1))")
	} else if n := strings.TrimSpace(f.PersonName); n != "" {
		args = append(args, n)
		where = append(where, "(l.owner_user_id = montra.current_user_id() and (l.counterpart_user_id is null or l.counterpart_deleted) and lower(l.counterpart_name) = lower($1))")
	}
	rows, err := tx.Query(ctx, `select `+itemCols+` from item_loans l where `+strings.Join(where, " and ")+`
		order by (l.status = 'lent' and l.due_back_on is not null) desc, l.due_back_on, l.created_at desc limit 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*itemRow
	for rows.Next() {
		x, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ListItems returns the caller's item loans.
func (s *Service) ListItems(ctx context.Context, f ItemListFilter) ([]ItemLoanDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := []ItemLoanDTO{}
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		list, err := s.itemRows(ctx, tx, f)
		for _, x := range list {
			out = append(out, s.finishItem(me, x))
		}
		return err
	})
	return out, database.MapError(err)
}

// GetItem returns one item loan with its timeline.
func (s *Service) GetItem(ctx context.Context, id uuid.UUID) (*ItemLoanDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *ItemLoanDTO
	err = s.DB.WithUserReadTx(ctx, me, func(tx pgx.Tx) error {
		out, err = s.itemDetail(ctx, tx, me, id)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) itemDetail(ctx context.Context, tx pgx.Tx, me, id uuid.UUID) (*ItemLoanDTO, error) {
	x, err := loadItem(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	d := s.finishItem(me, x)
	if err := tx.QueryRow(ctx, `select body from lend_borrow_notes where item_loan_id = $1 and author_user_id = $2`, id, me).Scan(&d.MyNote); err != nil &&
		!database.IsNoRows(err) {
		return nil, err
	}
	if d.Proposals, err = itemProposals(ctx, tx, me, id); err != nil {
		return nil, err
	}
	for _, p := range d.Proposals {
		if p.Status == "pending" {
			d.Actions.ProposeChange = false
		}
	}
	rows, err := tx.Query(ctx, `select e.id, e.kind, e.actor_user_id, montra.lend_borrow_party_name(e.actor_user_id), e.related_id,
		e.params, e.created_at from lend_borrow_events e where e.item_loan_id = $1 order by e.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	d.Timeline = []LendBorrowTimelineEntryDTO{}
	for rows.Next() {
		var t LendBorrowTimelineEntryDTO
		var actor *uuid.UUID
		if err := rows.Scan(&t.ID, &t.Kind, &actor, &t.ActorName, &t.RelatedID, &t.Params, &t.At); err != nil {
			return nil, err
		}
		t.ActorIsMe = actor != nil && *actor == me
		t.setActor(actor == nil || (x.Deleted && !t.ActorIsMe))
		if t.Params == nil {
			t.Params = map[string]any{}
		}
		d.Timeline = append(d.Timeline, t)
	}
	return &d, rows.Err()
}

// ItemLoanInput records a thing lent or borrowed.
type ItemLoanInput struct {
	Direction         string     `json:"direction" enum:"lent,borrowed"`
	CounterpartUserID *uuid.UUID `json:"counterpart_user_id,omitempty" doc:"A friend on Montra: shared (they confirm they have it) unless keep_private"`
	CounterpartName   string     `json:"counterpart_name,omitempty" maxLength:"80"`
	KeepPrivate       bool       `json:"keep_private,omitempty"`
	ItemName          string     `json:"item_name" minLength:"1" maxLength:"120"`
	PhotoFileID       *uuid.UUID `json:"photo_file_id,omitempty" doc:"Upload with purpose item_loan_photo (location data removed first)"`
	Condition         string     `json:"condition" enum:"good,fair,worn"`
	ConditionNote     string     `json:"condition_note,omitempty" maxLength:"500"`
	LentOn            string     `json:"lent_on,omitempty" doc:"Default today"`
	DueBackOn         string     `json:"due_back_on,omitempty"`
	OwnedItemID       *uuid.UUID `json:"owned_item_id,omitempty" doc:"Lent things only: one of your Things I Own items that is owned now. It becomes lent; returned puts it back to owned, lost or damaged sets lost, given away sets given away"`
	Note              string     `json:"note,omitempty" maxLength:"2000" doc:"Private to you"`
}

func checkPhoto(ctx context.Context, tx pgx.Tx, me, file uuid.UUID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from files where id = $1 and owner_user_id = $2 and purpose = $3 and status = 'ready')`,
		file, me, PhotoPurpose).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		if err := filescan.Gate(ctx, tx, file); err != nil {
			return err
		}
		return apperr.FieldError("body.photo_file_id", "Upload the photo first (purpose item_loan_photo).")
	}
	return nil
}

// CreateItem records an item loan (idempotent).
func (s *Service) CreateItem(ctx context.Context, key string, in ItemLoanInput) (*ItemLoanDTO, bool, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out ItemLoanDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, me, key, "lend_borrow.item.create", in, func() (ItemLoanDTO, error) {
			id, err := s.createItem(ctx, tx, me, in)
			if err != nil {
				return ItemLoanDTO{}, err
			}
			d, err := s.itemDetail(ctx, tx, me, id)
			if err != nil {
				return ItemLoanDTO{}, err
			}
			return *d, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

func (s *Service) createItem(ctx context.Context, tx pgx.Tx, me uuid.UUID, in ItemLoanInput) (uuid.UUID, error) {
	if in.Direction != DirLent && in.Direction != DirBorrowed {
		return uuid.Nil, apperr.FieldError("body.direction", "Choose lent or borrowed.")
	}
	name := strings.TrimSpace(in.ItemName)
	if name == "" {
		return uuid.Nil, apperr.FieldError("body.item_name", "Name the item.")
	}
	if in.Condition != "good" && in.Condition != "fair" && in.Condition != "worn" {
		return uuid.Nil, apperr.FieldError("body.condition", "Choose good, fair or worn.")
	}
	u, err := finance.LoadUser(ctx, tx, me)
	if err != nil {
		return uuid.Nil, err
	}
	today := s.today(u.Timezone)
	lent := today
	if in.LentOn != "" {
		if lent, err = parseDate("body.lent_on", in.LentOn); err != nil {
			return uuid.Nil, err
		}
		if lent.After(today) {
			return uuid.Nil, apperr.FieldError("body.lent_on", "The date cannot be in the future.")
		}
	}
	var due *time.Time
	if in.DueBackOn != "" {
		d, err := parseDate("body.due_back_on", in.DueBackOn)
		if err != nil {
			return uuid.Nil, err
		}
		if d.Before(lent) {
			return uuid.Nil, apperr.FieldError("body.due_back_on", "The due-back date must be on or after the date it was lent.")
		}
		due = &d
	}
	visibility, ack, person := VisPrivate, "not_needed", strings.TrimSpace(in.CounterpartName)
	var counterpart *uuid.UUID
	switch {
	case in.CounterpartUserID != nil:
		n, err := counterpartFor(ctx, tx, me, *in.CounterpartUserID, true)
		if err != nil {
			return uuid.Nil, err
		}
		person, counterpart = n, in.CounterpartUserID
		if !in.KeepPrivate {
			visibility, ack = VisShared, "pending"
		}
	case person == "":
		return uuid.Nil, apperr.FieldError("body.counterpart_name", "Choose a friend or type a name.")
	}
	if in.PhotoFileID != nil {
		if err := checkPhoto(ctx, tx, me, *in.PhotoFileID); err != nil {
			return uuid.Nil, err
		}
	}
	if in.OwnedItemID != nil && in.Direction != DirLent {
		return uuid.Nil, apperr.FieldError("body.owned_item_id", "Only things you lend can come from Things I Own.")
	}
	if err := caps.Check(ctx, tx, me, "item_loans", `select count(*) from item_loans where (owner_user_id = $1 or counterpart_user_id = $1)
		and status = 'lent'`, MaxOpenItemLoans); err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	if _, err := tx.Exec(ctx, `insert into item_loans (id, owner_user_id, counterpart_user_id, counterpart_name, direction, visibility, acknowledgement,
		item_name, photo_file_id, condition_lent, condition_lent_note, lent_on, due_back_on, owned_item_id, timezone)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		id, me, counterpart, clip(person, 80), in.Direction, visibility, ack, clip(name, 120), in.PhotoFileID, in.Condition,
		trimOrNil(in.ConditionNote, 500), lent, due, in.OwnedItemID, u.Timezone); err != nil {
		return uuid.Nil, err
	}
	if in.OwnedItemID != nil && s.OwnedItems.Lend != nil {
		if err := s.OwnedItems.Lend(ctx, tx, me, *in.OwnedItemID, id); err != nil {
			return uuid.Nil, err
		}
	}
	if err := event(ctx, tx, me, nil, &id, "created", nil, nil, map[string]any{"direction": in.Direction, "condition": in.Condition}); err != nil {
		return uuid.Nil, err
	}
	if err := setNote(ctx, tx, me, nil, &id, in.Note); err != nil {
		return uuid.Nil, err
	}
	if err := record(ctx, tx, me, "item_loan", id, "created", map[string]any{"visibility": visibility}); err != nil {
		return uuid.Nil, err
	}
	if visibility == VisShared {
		return id, notify(ctx, tx, me, counterpart, NoticeRecorded, "item_loan", id)
	}
	return id, nil
}

// mutateItem runs fn on a locked item loan and returns the fresh detail.
func (s *Service) mutateItem(ctx context.Context, id uuid.UUID, version *int32, fn func(tx pgx.Tx, me uuid.UUID, x *itemRow) error) (*ItemLoanDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *ItemLoanDTO
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		x, err := loadItem(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if version != nil && *version != x.Version {
			return apperr.VersionConflict()
		}
		if x.shared() && x.Blocked {
			return errReadOnly()
		}
		if err := fn(tx, me, x); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update item_loans set version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		out, err = s.itemDetail(ctx, tx, me, id)
		return err
	})
	return out, database.MapError(err)
}

func errItemClosed(status string) error {
	return apperr.ConflictCode("item_loan_closed", "This item loan is already closed.", map[string]string{"status": status})
}

// ItemLoanPatch edits an open item loan: a private record (its owner), or a
// shared one the other person has not confirmed yet (the person who
// recorded it). Confirmed shared details change only through proposals.
type ItemLoanPatch struct {
	Version         int32      `json:"version"`
	ItemName        *string    `json:"item_name,omitempty" maxLength:"120"`
	PhotoFileID     *uuid.UUID `json:"photo_file_id,omitempty"`
	RemovePhoto     bool       `json:"remove_photo,omitempty"`
	ConditionNote   *string    `json:"condition_note,omitempty" maxLength:"500"`
	DueBackOn       *string    `json:"due_back_on,omitempty"`
	ClearDueBackOn  bool       `json:"clear_due_back_on,omitempty"`
	CounterpartName *string    `json:"counterpart_name,omitempty" maxLength:"80"`
}

// UpdateItem edits the item's details.
func (s *Service) UpdateItem(ctx context.Context, id uuid.UUID, p ItemLoanPatch) (*ItemLoanDTO, error) {
	return s.mutateItem(ctx, id, &p.Version, func(tx pgx.Tx, me uuid.UUID, x *itemRow) error {
		if x.Status != iou.ItemLent {
			return errItemClosed(x.Status)
		}
		if x.termsConfirmed() {
			return apperr.Rule("terms_need_acceptance", "The other person must accept changes to a confirmed loan; propose the change instead.", nil)
		}
		if !x.canEdit(me) {
			return apperr.Forbidden()
		}
		name, photo, note, due, person := x.ItemName, x.PhotoFileID, x.ConditionLentNote, x.Due, x.TypedName
		changed := []string{}
		if p.ItemName != nil {
			n := strings.TrimSpace(*p.ItemName)
			if n == "" {
				return apperr.FieldError("body.item_name", "Name the item.")
			}
			name = clip(n, 120)
			changed = append(changed, "item_name")
		}
		if p.RemovePhoto {
			photo = nil
			changed = append(changed, "photo")
		} else if p.PhotoFileID != nil {
			if err := checkPhoto(ctx, tx, me, *p.PhotoFileID); err != nil {
				return err
			}
			photo = p.PhotoFileID
			changed = append(changed, "photo")
		}
		if p.ConditionNote != nil {
			note = trimOrNil(*p.ConditionNote, 500)
			changed = append(changed, "condition_note")
		}
		if p.ClearDueBackOn {
			due = nil
			changed = append(changed, "due_back_on")
		} else if p.DueBackOn != nil {
			d, err := parseDate("body.due_back_on", *p.DueBackOn)
			if err != nil {
				return err
			}
			if d.Before(x.Lent) {
				return apperr.FieldError("body.due_back_on", "The due-back date must be on or after the date it was lent.")
			}
			due = &d
			changed = append(changed, "due_back_on")
		}
		if p.CounterpartName != nil {
			if x.Counterpart != nil || x.Deleted {
				return apperr.FieldError("body.counterpart_name", "The name of a Montra member cannot be changed here.")
			}
			n := strings.TrimSpace(*p.CounterpartName)
			if n == "" {
				return apperr.FieldError("body.counterpart_name", "Type a name.")
			}
			person = clip(n, 80)
			changed = append(changed, "counterpart_name")
		}
		if len(changed) == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `update item_loans set item_name = $2, photo_file_id = $3, condition_lent_note = $4, due_back_on = $5,
			counterpart_name = $6 where id = $1`, x.ID, name, photo, note, due, person); err != nil {
			return err
		}
		if err := event(ctx, tx, me, nil, &x.ID, "details_edited", nil, nil, map[string]any{"fields": changed}); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "item_loan", x.ID, "updated", map[string]any{"fields": changed}); err != nil {
			return err
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "item_loan", x.ID)
	})
}

// ItemLoanAcknowledgeInput is the other person's answer to a shared item
// loan they did not record.
type ItemLoanAcknowledgeInput struct {
	Version int32 `json:"version"`
	Accept  bool  `json:"accept" doc:"Borrower: true I have it, false I don't have this item. Lender (a borrowed record): true I lent it, false I didn't lend this item"`
}

// AcknowledgeItem records the other person confirming a shared item loan
// (spec §2.4 G.2): the borrower that they have it, or, when the borrower
// recorded it, the lender that they lent it. The person who recorded it
// never confirms their own record.
func (s *Service) AcknowledgeItem(ctx context.Context, id uuid.UUID, in ItemLoanAcknowledgeInput) (*ItemLoanDTO, error) {
	return s.mutateItem(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *itemRow) error {
		if !x.shared() || x.OwnerID == me {
			return apperr.Forbidden()
		}
		if x.Acknowledgement != "pending" {
			return apperr.ConflictCode("item_loan_acknowledged", "This was already answered.", map[string]string{"acknowledgement": x.Acknowledgement})
		}
		ack, kind := "confirmed", "acknowledged"
		if !in.Accept {
			ack, kind = "declined", "acknowledgement_declined"
		}
		if _, err := tx.Exec(ctx, `update item_loans set acknowledgement = $2, acknowledged_at = now() where id = $1`, x.ID, ack); err != nil {
			return err
		}
		if err := event(ctx, tx, me, nil, &x.ID, kind, nil, nil, map[string]any{"role": x.role(me)}); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "item_loan", x.ID, kind, nil); err != nil {
			return err
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "item_loan", x.ID)
	})
}

// ItemLoanReturnInput marks an item returned (the lender confirms it).
type ItemLoanReturnInput struct {
	Version       int32  `json:"version"`
	Condition     string `json:"condition" enum:"good,fair,worn" doc:"Condition when returned"`
	ConditionNote string `json:"condition_note,omitempty" maxLength:"500"`
	ReturnedOn    string `json:"returned_on,omitempty" doc:"Default today"`
}

// ReturnItem marks the item returned.
func (s *Service) ReturnItem(ctx context.Context, id uuid.UUID, in ItemLoanReturnInput) (*ItemLoanDTO, error) {
	return s.mutateItem(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *itemRow) error {
		if !x.lenderSide(me) {
			return apperr.Forbidden()
		}
		if !iou.CanTransitionItem(x.Status, iou.ItemReturned) {
			return errItemClosed(x.Status)
		}
		if in.Condition != "good" && in.Condition != "fair" && in.Condition != "worn" {
			return apperr.FieldError("body.condition", "Choose good, fair or worn.")
		}
		on := s.today(x.Timezone)
		if in.ReturnedOn != "" {
			d, err := parseDate("body.returned_on", in.ReturnedOn)
			if err != nil {
				return err
			}
			if d.Before(x.Lent) || d.After(on) {
				return apperr.FieldError("body.returned_on", "Choose a date between the day it was lent and today.")
			}
			on = d
		}
		if _, err := tx.Exec(ctx, `update item_loans set status = 'returned', returned_on = $2, condition_returned = $3, condition_returned_note = $4,
			closed_at = now() where id = $1`, x.ID, on, in.Condition, trimOrNil(in.ConditionNote, 500)); err != nil {
			return err
		}
		if err := closeItemProposals(ctx, tx, me, x.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, me, nil, &x.ID, "returned", nil, nil, map[string]any{"condition": in.Condition, "on": dateStr(on)}); err != nil {
			return err
		}
		if err := s.ownedEnded(ctx, tx, me, x, OwnedLoanReturned, ""); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "item_loan", x.ID, "returned", nil); err != nil {
			return err
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "item_loan", x.ID)
	})
}

// ItemLoanCloseInput records an item as lost or damaged, optionally asking for
// compensation as a money IOU (the borrower confirms it when shared).
type ItemLoanCloseInput struct {
	Version              int32  `json:"version"`
	Outcome              string `json:"outcome" enum:"lost,damaged"`
	Note                 string `json:"note,omitempty" maxLength:"500" doc:"Shown to both people"`
	CompensationAmount   string `json:"compensation_amount,omitempty" doc:"Optional: create a money IOU for this amount"`
	CompensationCurrency string `json:"compensation_currency,omitempty" pattern:"^([A-Z]{3})?$"`
}

// CloseItem records the item lost or damaged.
func (s *Service) CloseItem(ctx context.Context, id uuid.UUID, in ItemLoanCloseInput) (*ItemLoanDTO, error) {
	return s.mutateItem(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *itemRow) error {
		if !x.lenderSide(me) {
			return apperr.Forbidden()
		}
		if !iou.CanTransitionItem(x.Status, iou.ItemClosedWithNote) {
			return errItemClosed(x.Status)
		}
		if in.Outcome != "lost" && in.Outcome != "damaged" {
			return apperr.FieldError("body.outcome", "Choose lost or damaged.")
		}
		var comp *uuid.UUID
		if strings.TrimSpace(in.CompensationAmount) != "" {
			if in.CompensationCurrency == "" {
				return apperr.FieldError("body.compensation_currency", "Choose the currency.")
			}
			ioIn := IOUInput{Direction: DirLent, Amount: in.CompensationAmount, Currency: in.CompensationCurrency,
				SharedTerms: "Compensation for a lost or damaged item."}
			if x.shared() {
				ioIn.CounterpartUserID = x.other(me)
			} else {
				ioIn.CounterpartName = x.PersonName
			}
			if x.shared() && x.OwnerID != me {
				// The lender is the counterpart of a record the borrower created.
				ioIn.CounterpartUserID = &x.OwnerID
			}
			cid, err := s.createIOU(ctx, tx, me, ioIn)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update ious set origin = 'item_compensation', item_loan_id = $2 where id = $1`, cid, x.ID); err != nil {
				return err
			}
			comp = &cid
		}
		if _, err := tx.Exec(ctx, `update item_loans set status = 'closed_with_note', close_outcome = $2, close_note = $3, compensation_iou_id = $4,
			closed_at = now() where id = $1`, x.ID, in.Outcome, trimOrNil(in.Note, 500), comp); err != nil {
			return err
		}
		if err := closeItemProposals(ctx, tx, me, x.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, me, nil, &x.ID, "closed_with_note", comp, nil, map[string]any{"outcome": in.Outcome}); err != nil {
			return err
		}
		if err := s.ownedEnded(ctx, tx, me, x, OwnedLoanLost, in.Note); err != nil {
			return err
		}
		if comp != nil {
			if err := event(ctx, tx, me, nil, &x.ID, "compensation_requested", comp, nil, nil); err != nil {
				return err
			}
		}
		if err := record(ctx, tx, me, "item_loan", x.ID, "closed_with_note", map[string]any{"outcome": in.Outcome}); err != nil {
			return err
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "item_loan", x.ID)
	})
}

// ItemLoanGiveAwayInput records the item as given away.
type ItemLoanGiveAwayInput struct {
	Version int32  `json:"version"`
	Note    string `json:"note,omitempty" maxLength:"500" doc:"Shared: shown to both people (keep private words in your note)"`
}

// GiveAwayItem records that the lender let them keep it.
func (s *Service) GiveAwayItem(ctx context.Context, id uuid.UUID, in ItemLoanGiveAwayInput) (*ItemLoanDTO, error) {
	return s.mutateItem(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *itemRow) error {
		if !x.lenderSide(me) {
			return apperr.Forbidden()
		}
		if !iou.CanTransitionItem(x.Status, iou.ItemGivenAway) {
			return errItemClosed(x.Status)
		}
		if _, err := tx.Exec(ctx, `update item_loans set status = 'given_away', close_note = $2, closed_at = now() where id = $1`, x.ID,
			trimOrNil(in.Note, 500)); err != nil {
			return err
		}
		if err := closeItemProposals(ctx, tx, me, x.ID); err != nil {
			return err
		}
		if err := event(ctx, tx, me, nil, &x.ID, "given_away", nil, nil, nil); err != nil {
			return err
		}
		if err := s.ownedEnded(ctx, tx, me, x, OwnedLoanGivenAway, in.Note); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "item_loan", x.ID, "given_away", nil); err != nil {
			return err
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "item_loan", x.ID)
	})
}

// SetItemNote writes the caller's private note on an item loan.
func (s *Service) SetItemNote(ctx context.Context, id uuid.UUID, in LendBorrowNoteInput) (*ItemLoanDTO, error) {
	me, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *ItemLoanDTO
	err = s.DB.WithUserTx(ctx, me, func(tx pgx.Tx) error {
		if _, err := loadItem(ctx, tx, id, false); err != nil {
			return err
		}
		if err := setNote(ctx, tx, me, nil, &id, in.Body); err != nil {
			return err
		}
		out, err = s.itemDetail(ctx, tx, me, id)
		return err
	})
	return out, database.MapError(err)
}
