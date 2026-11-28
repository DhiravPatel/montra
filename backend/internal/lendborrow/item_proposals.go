package lendborrow

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/iou"
	"montra/backend/internal/platform/apperr"
)

// Changes to a confirmed shared item loan (spec §2.6 "A change after
// confirmation"): once the other person confirmed it, the item's name,
// photo, condition note and due-back date change only when they accept a
// proposal, as with a shared IOU's terms. Either person proposes; the
// other accepts or rejects; the proposer may withdraw. Private notes stay
// free to edit (PUT /note).

// ItemLoanProposalInput proposes a change to a confirmed shared item loan.
type ItemLoanProposalInput struct {
	Version        int32      `json:"version" doc:"The item loan's version"`
	ItemName       *string    `json:"item_name,omitempty" maxLength:"120"`
	PhotoFileID    *uuid.UUID `json:"photo_file_id,omitempty" doc:"A new photo you uploaded (purpose item_loan_photo)"`
	RemovePhoto    bool       `json:"remove_photo,omitempty"`
	ConditionNote  *string    `json:"condition_note,omitempty" maxLength:"500" doc:"Empty clears the condition note"`
	DueBackOn      *string    `json:"due_back_on,omitempty"`
	ClearDueBackOn bool       `json:"clear_due_back_on,omitempty"`
	Message        string     `json:"message,omitempty" maxLength:"500" doc:"Shown to the other person with the proposal"`
}

// ItemLoanProposalChanges are the proposed values.
type ItemLoanProposalChanges struct {
	ItemName           *string    `json:"item_name,omitempty"`
	PhotoFileID        *uuid.UUID `json:"photo_file_id,omitempty" doc:"Readable by both people while the proposal waits"`
	RemovePhoto        bool       `json:"remove_photo"`
	ConditionNote      *string    `json:"condition_note,omitempty"`
	ClearConditionNote bool       `json:"clear_condition_note"`
	DueBackOn          *string    `json:"due_back_on,omitempty"`
	ClearDueBackOn     bool       `json:"clear_due_back_on"`
}

// ItemLoanProposalDTO is a proposed change to an item loan.
type ItemLoanProposalDTO struct {
	ID           uuid.UUID               `json:"id"`
	ProposedByMe bool                    `json:"proposed_by_me"`
	Status       string                  `json:"status" enum:"pending,accepted,rejected,withdrawn"`
	Changes      ItemLoanProposalChanges `json:"changes"`
	Message      *string                 `json:"message,omitempty"`
	DecidedAt    *time.Time              `json:"decided_at,omitempty"`
	CreatedAt    time.Time               `json:"created_at"`
}

const itemProposalCols = `id, proposed_by, status, item_name, photo_file_id, remove_photo, condition_note, clear_condition_note, due_back_on,
	clear_due_back_on, message, decided_at, created_at`

type itemProposalRow struct {
	ItemLoanProposalDTO
	By  uuid.UUID
	Due *time.Time
}

func scanItemProposal(r pgx.Row, me uuid.UUID) (*itemProposalRow, error) {
	var p itemProposalRow
	c := &p.Changes
	if err := r.Scan(&p.ID, &p.By, &p.Status, &c.ItemName, &c.PhotoFileID, &c.RemovePhoto, &c.ConditionNote, &c.ClearConditionNote, &p.Due,
		&c.ClearDueBackOn, &p.Message, &p.DecidedAt, &p.CreatedAt); err != nil {
		return nil, err
	}
	p.ProposedByMe, c.DueBackOn = p.By == me, dateStrP(p.Due)
	return &p, nil
}

func itemProposals(ctx context.Context, tx pgx.Tx, me, itemID uuid.UUID) ([]ItemLoanProposalDTO, error) {
	rows, err := tx.Query(ctx, `select `+itemProposalCols+` from item_loan_change_proposals where item_loan_id = $1
		order by (status = 'pending') desc, created_at desc limit 100`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ItemLoanProposalDTO{}
	for rows.Next() {
		p, err := scanItemProposal(rows, me)
		if err != nil {
			return nil, err
		}
		out = append(out, p.ItemLoanProposalDTO)
	}
	return out, rows.Err()
}

// itemChange is a validated change of an item loan's shared details.
type itemChange struct {
	Name        *string
	Photo       *uuid.UUID
	RemovePhoto bool
	Note        *string
	ClearNote   bool
	Due         *time.Time
	ClearDue    bool
}

func (c itemChange) empty() bool {
	return c.Name == nil && c.Photo == nil && !c.RemovePhoto && c.Note == nil && !c.ClearNote && c.Due == nil && !c.ClearDue
}

// ProposeItemChange records a proposed change to a confirmed shared item
// loan; the other person accepts or rejects it.
func (s *Service) ProposeItemChange(ctx context.Context, id uuid.UUID, in ItemLoanProposalInput) (*ItemLoanDTO, error) {
	return s.mutateItem(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *itemRow) error {
		if x.Status != iou.ItemLent {
			return errItemClosed(x.Status)
		}
		if !x.shared() {
			return apperr.Rule("item_loan_not_shared", "Only shared item loans take proposals; edit a private record directly.", nil)
		}
		if !x.termsConfirmed() {
			return apperr.Rule("edit_pending_directly", "Edit the loan directly until it is confirmed.", nil)
		}
		var pending bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from item_loan_change_proposals where item_loan_id = $1 and status = 'pending')`, x.ID).
			Scan(&pending); err != nil {
			return err
		}
		if pending {
			return apperr.ConflictCode("proposal_pending", "A proposed change is already waiting for an answer.", nil)
		}
		var c itemChange
		if in.ItemName != nil {
			n := strings.TrimSpace(*in.ItemName)
			if n == "" {
				return apperr.FieldError("body.item_name", "Name the item.")
			}
			if n != x.ItemName {
				n = clip(n, 120)
				c.Name = &n
			}
		}
		switch {
		case in.RemovePhoto && in.PhotoFileID != nil:
			return apperr.FieldError("body.remove_photo", "Choose a new photo or remove it, not both.")
		case in.RemovePhoto:
			c.RemovePhoto = x.PhotoFileID != nil
		case in.PhotoFileID != nil:
			if err := checkPhoto(ctx, tx, me, *in.PhotoFileID); err != nil {
				return err
			}
			if x.PhotoFileID == nil || *x.PhotoFileID != *in.PhotoFileID {
				c.Photo = in.PhotoFileID
			}
		}
		if in.ConditionNote != nil {
			n := trimOrNil(*in.ConditionNote, 500)
			switch {
			case n == nil && x.ConditionLentNote != nil:
				c.ClearNote = true
			case n != nil && (x.ConditionLentNote == nil || *x.ConditionLentNote != *n):
				c.Note = n
			}
		}
		if in.ClearDueBackOn {
			c.ClearDue = x.Due != nil
		} else if in.DueBackOn != nil {
			d, err := parseDate("body.due_back_on", *in.DueBackOn)
			if err != nil {
				return err
			}
			if d.Before(x.Lent) {
				return apperr.FieldError("body.due_back_on", "The due-back date must be on or after the date it was lent.")
			}
			if x.Due == nil || !x.Due.Equal(d) {
				c.Due = &d
			}
		}
		if c.empty() {
			return apperr.Validation("Propose at least one change.")
		}
		pid := uuid.New()
		if _, err := tx.Exec(ctx, `insert into item_loan_change_proposals (id, item_loan_id, proposed_by, item_name, photo_file_id, remove_photo,
			condition_note, clear_condition_note, due_back_on, clear_due_back_on, message) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
			pid, x.ID, me, c.Name, c.Photo, c.RemovePhoto, c.Note, c.ClearNote, c.Due, c.ClearDue, trimOrNil(in.Message, 500)); err != nil {
			return err
		}
		if err := event(ctx, tx, me, nil, &x.ID, "change_proposed", &pid, nil, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "item_loan_change_proposal", pid, "created", map[string]any{"item_loan_id": x.ID}); err != nil {
			return err
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "item_loan", x.ID)
	})
}

// ItemProposalAction answers an item loan proposal: accept or reject (the
// other person) or withdraw (the proposer).
func (s *Service) ItemProposalAction(ctx context.Context, id, pid uuid.UUID, action string, in LendBorrowVersionInput) (*ItemLoanDTO, error) {
	return s.mutateItem(ctx, id, &in.Version, func(tx pgx.Tx, me uuid.UUID, x *itemRow) error {
		p, err := scanItemProposal(tx.QueryRow(ctx, `select `+itemProposalCols+` from item_loan_change_proposals where id = $1 and item_loan_id = $2
			for update`, pid, x.ID), me)
		if err != nil {
			if isNoRows(err) {
				return apperr.NotFound("proposal")
			}
			return err
		}
		if p.Status != "pending" {
			return apperr.ConflictCode("proposal_not_pending", "This proposal was already answered.", map[string]string{"status": p.Status})
		}
		if (action == "withdraw") != (p.By == me) {
			return apperr.Forbidden() // the proposer withdraws; the other person answers
		}
		status := map[string]string{"accept": "accepted", "reject": "rejected", "withdraw": "withdrawn"}[action]
		changes := map[string]any{"item_loan_id": x.ID}
		if action == "accept" {
			if x.Status != iou.ItemLent {
				return errItemClosed(x.Status)
			}
			fields, err := applyItemChange(ctx, tx, x, p)
			if err != nil {
				return err
			}
			changes["fields"] = fields
		}
		if _, err := tx.Exec(ctx, `update item_loan_change_proposals set status = $2, decided_by = $3, decided_at = now() where id = $1`,
			pid, status, me); err != nil {
			return err
		}
		if err := event(ctx, tx, me, nil, &x.ID, "change_"+status, &pid, nil, nil); err != nil {
			return err
		}
		if err := record(ctx, tx, me, "item_loan_change_proposal", pid, status, changes); err != nil {
			return err
		}
		if action == "withdraw" {
			return nil
		}
		return notify(ctx, tx, me, x.other(me), NoticeUpdated, "item_loan", x.ID)
	})
}

// applyItemChange writes an accepted proposal and returns the changed fields.
func applyItemChange(ctx context.Context, tx pgx.Tx, x *itemRow, p *itemProposalRow) ([]string, error) {
	name, photo, note, due := x.ItemName, x.PhotoFileID, x.ConditionLentNote, x.Due
	fields := []string{}
	c := p.Changes
	if c.ItemName != nil {
		name = *c.ItemName
		fields = append(fields, "item_name")
	}
	switch {
	case c.RemovePhoto:
		photo = nil
		fields = append(fields, "photo")
	case c.PhotoFileID != nil:
		photo = c.PhotoFileID
		fields = append(fields, "photo")
	}
	switch {
	case c.ClearConditionNote:
		note = nil
		fields = append(fields, "condition_note")
	case c.ConditionNote != nil:
		note = c.ConditionNote
		fields = append(fields, "condition_note")
	}
	switch {
	case c.ClearDueBackOn:
		due = nil
		fields = append(fields, "due_back_on")
	case p.Due != nil:
		if p.Due.Before(x.Lent) {
			return nil, apperr.FieldError("body.due_back_on", "The due-back date must be on or after the date it was lent.")
		}
		due = p.Due
		fields = append(fields, "due_back_on")
	}
	if _, err := tx.Exec(ctx, `update item_loans set item_name = $2, photo_file_id = $3, condition_lent_note = $4, due_back_on = $5 where id = $1`,
		x.ID, name, photo, note, due); err != nil {
		return nil, err
	}
	return fields, nil
}

// closeItemProposals withdraws a pending proposal when the loan closes
// (returned, lost or damaged, given away).
func closeItemProposals(ctx context.Context, tx pgx.Tx, me, itemID uuid.UUID) error {
	_, err := tx.Exec(ctx, `update item_loan_change_proposals set status = 'withdrawn', decided_by = $2, decided_at = now()
		where item_loan_id = $1 and status = 'pending'`, itemID, me)
	return err
}
