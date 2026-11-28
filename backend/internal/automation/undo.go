package automation

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	auto "montra/backend/internal/domain/automation"
	"montra/backend/internal/finance"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/identity"
)

// Why an undo left a change.
const (
	undoEditedByHand = "edited_by_hand"
	undoChangedSince = "changed_since"
	undoUnavailable  = "unavailable"
)

// changeRow is a stored change.
type changeRow struct {
	ID          int64
	Application uuid.UUID
	Field       string
	TagID       *uuid.UUID
	Old, New    auto.Value
	CreatedAt   time.Time
	UndoneAt    *time.Time
	SkipReason  *string
}

func loadChanges(ctx context.Context, tx pgx.Tx, uid, txID uuid.UUID) ([]changeRow, error) {
	rows, err := tx.Query(ctx, `select id, application_id, field, tag_id, old_value, new_value, created_at, undone_at, undo_skipped_reason
		from automation_changes where transaction_id = $1 and user_id = $2 order by id desc`, txID, uid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (changeRow, error) {
		var c changeRow
		var oldV, newV []byte
		if err := r.Scan(&c.ID, &c.Application, &c.Field, &c.TagID, &oldV, &newV, &c.CreatedAt, &c.UndoneAt, &c.SkipReason); err != nil {
			return c, err
		}
		if err := json.Unmarshal(oldV, &c.Old); err != nil {
			return c, err
		}
		return c, json.Unmarshal(newV, &c.New)
	})
}

// manualKey is the set-by-hand field a change belongs to.
func manualKey(field string) string {
	switch field {
	case auto.ChangeCategory:
		return auto.ManualCategory
	case auto.ChangeMerchant:
		return auto.ManualMerchant
	case auto.ChangeNotes:
		return auto.ManualNotes
	case auto.ChangeTag:
		return auto.ManualTags
	}
	return ""
}

func sameKey(a, b changeRow) bool {
	if a.Field != b.Field {
		return false
	}
	if a.TagID == nil || b.TagID == nil {
		return a.TagID == nil && b.TagID == nil
	}
	return *a.TagID == *b.TagID
}

// undoOnTransaction undoes, newest first, the changes of the given
// applications on one transaction (every rule change when apps is nil)
// that are still in effect. A change is left when the person edited the
// field by hand after it (edited_by_hand), when the value is no longer the
// one the rule set or a later rule change is still in effect
// (changed_since), or when the feature that owns it is not available
// (unavailable). Pending proposals of those applications are withdrawn.
// It returns how many changes (and proposals) it undid and left.
func (s *Service) undoOnTransaction(ctx context.Context, tx pgx.Tx, uid, txID uuid.UUID, apps map[uuid.UUID]bool) (undone, skipped int, err error) {
	var cat, mer *uuid.UUID
	var notes string
	var voided, cash bool
	var tags []uuid.UUID
	if err := tx.QueryRow(ctx, `select t.category_id, t.merchant_id, coalesce(t.notes, ''), t.deleted_at is not null, a.account_type = 'cash',
		coalesce((select array_agg(tt.tag_id) from transaction_tags tt where tt.transaction_id = t.id), '{}'::uuid[])
		from transactions t join financial_accounts a on a.id = t.account_id where t.id = $1 and t.user_id = $2 for update of t`, txID, uid).
		Scan(&cat, &mer, &notes, &voided, &cash, &tags); err != nil {
		if database.IsNoRows(err) {
			return 0, 0, apperr.NotFound("transaction")
		}
		return 0, 0, err
	}
	manual := map[string]time.Time{}
	rows, err := tx.Query(ctx, `select field, manual_at from automation_manual_fields where transaction_id = $1`, txID)
	if err != nil {
		return 0, 0, err
	}
	for rows.Next() {
		var f string
		var at time.Time
		if err := rows.Scan(&f, &at); err != nil {
			rows.Close()
			return 0, 0, err
		}
		manual[f] = at
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	all, err := loadChanges(ctx, tx, uid, txID)
	if err != nil {
		return 0, 0, err
	}
	edit := finance.AutomationEdit{Undo: true, Details: map[string]any{"undo": true}}
	finEdits := false
	undoneIDs := map[int64]bool{}
	current := func(c changeRow) (auto.Value, string, error) {
		switch c.Field {
		case auto.ChangeCategory:
			return auto.Value{ID: cat}, "", nil
		case auto.ChangeMerchant:
			return auto.Value{ID: mer}, "", nil
		case auto.ChangeNotes:
			if notes == "" {
				return auto.Value{}, "", nil
			}
			n := notes
			return auto.Value{Text: &n}, "", nil
		case auto.ChangeTag:
			return auto.Value{Present: slices.Contains(tags, *c.TagID)}, "", nil
		case auto.ChangeReimbursable:
			if s.Reimbursements == nil {
				return auto.Value{}, undoUnavailable, nil
			}
			marked, payer, err := s.Reimbursements.ReimbursableInTx(ctx, tx, uid, txID)
			if !marked {
				payer = ""
			}
			return auto.Value{Marked: marked, Payer: payer}, "", err
		case auto.ChangeEnvelope:
			if s.Envelopes == nil {
				return auto.Value{}, undoUnavailable, nil
			}
			if !cash {
				return auto.Value{}, undoChangedSince, nil
			}
			explicit, id, err := s.Envelopes.EnvelopeChoiceInTx(ctx, tx, uid, txID)
			return auto.Value{Explicit: explicit, ID: id}, "", err
		}
		return auto.Value{}, undoUnavailable, nil
	}
	mark := func(c changeRow, reason string) error {
		if reason == "" {
			undoneIDs[c.ID] = true
			undone++
			_, err := tx.Exec(ctx, `update automation_changes set undone_at = now(), undo_skipped_reason = null where id = $1`, c.ID)
			return err
		}
		skipped++
		_, err := tx.Exec(ctx, `update automation_changes set undo_skipped_reason = $2 where id = $1`, c.ID, reason)
		return err
	}
	for _, c := range all { // newest first
		if c.UndoneAt != nil || (apps != nil && !apps[c.Application]) {
			continue
		}
		reason := ""
		switch {
		case voided:
			reason = undoChangedSince
		case manualKey(c.Field) != "" && manual[manualKey(c.Field)].After(c.CreatedAt):
			reason = undoEditedByHand
		}
		if reason == "" {
			for _, later := range all {
				if later.ID > c.ID && later.UndoneAt == nil && !undoneIDs[later.ID] && sameKey(later, c) {
					reason = undoChangedSince
					break
				}
			}
		}
		if reason == "" {
			cur, why, err := current(c)
			if err != nil {
				return 0, 0, err
			}
			switch {
			case why != "":
				reason = why
			case !cur.Equal(c.New):
				reason = undoChangedSince
			}
		}
		if reason == "" {
			switch c.Field {
			case auto.ChangeCategory:
				edit.SetCategory, edit.CategoryID, cat, finEdits = true, c.Old.ID, c.Old.ID, true
			case auto.ChangeMerchant:
				edit.SetMerchant, edit.MerchantID, mer, finEdits = true, c.Old.ID, c.Old.ID, true
			case auto.ChangeNotes:
				edit.SetNotes, edit.Notes, finEdits = true, c.Old.Text, true
				notes = ""
				if c.Old.Text != nil {
					notes = *c.Old.Text
				}
			case auto.ChangeTag:
				id := *c.TagID
				edit.AddTags = slices.DeleteFunc(edit.AddTags, func(x uuid.UUID) bool { return x == id })
				edit.RemoveTags = slices.DeleteFunc(edit.RemoveTags, func(x uuid.UUID) bool { return x == id })
				if c.Old.Present {
					edit.AddTags = append(edit.AddTags, id)
					tags = append(tags, id)
				} else {
					edit.RemoveTags = append(edit.RemoveTags, id)
					tags = slices.DeleteFunc(tags, func(x uuid.UUID) bool { return x == id })
				}
				finEdits = true
			case auto.ChangeReimbursable:
				ok, err := s.guarded(ctx, tx, func(sp pgx.Tx) error {
					return s.Reimbursements.SetReimbursableInTx(ctx, sp, uid, txID, c.Old.Marked, c.Old.Payer)
				})
				if err != nil {
					return 0, 0, err
				}
				if !ok {
					reason = undoUnavailable
				}
			case auto.ChangeEnvelope:
				ok, err := s.guarded(ctx, tx, func(sp pgx.Tx) error {
					return s.Envelopes.SetEnvelopeChoiceInTx(ctx, sp, uid, txID, c.Old.Explicit, c.Old.ID)
				})
				if err != nil {
					return 0, 0, err
				}
				if !ok {
					reason = undoUnavailable
				}
			}
		}
		if err := mark(c, reason); err != nil {
			return 0, 0, err
		}
	}
	if finEdits {
		if err := s.Finance.ApplyAutomationInTx(ctx, tx, uid, txID, edit); err != nil {
			return 0, 0, err
		}
	}
	// Pending proposals of these applications are withdrawn.
	q := `update automation_suggestions set status = 'withdrawn', decided_at = now(), version = version + 1
		where transaction_id = $1 and user_id = $2 and status = 'pending'`
	args := []any{txID, uid}
	if apps != nil {
		ids := make([]uuid.UUID, 0, len(apps))
		for id := range apps {
			ids = append(ids, id)
		}
		q += ` and application_id = any($3)`
		args = append(args, ids)
	} else {
		q += ` and application_id is not null`
	}
	tag, err := tx.Exec(ctx, q, args...)
	if err != nil {
		return 0, 0, err
	}
	undone += int(tag.RowsAffected())
	return undone, skipped, nil
}

// UndoTransaction undoes rule changes on one of the person's transactions:
// one rule's (application_id) or every one still in effect.
func (s *Service) UndoTransaction(ctx context.Context, txID uuid.UUID, in AutomationUndoInput) (*AutomationUndoResultDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := &AutomationUndoResultDTO{}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var apps map[uuid.UUID]bool
		if in.ApplicationID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from automation_applications where id = $1 and transaction_id = $2 and user_id = $3)`,
				*in.ApplicationID, txID, uid).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return apperr.NotFound("rule change")
			}
			apps = map[uuid.UUID]bool{*in.ApplicationID: true}
		}
		var err error
		if out.Undone, out.Skipped, err = s.undoOnTransaction(ctx, tx, uid, txID, apps); err != nil {
			return err
		}
		out.History, err = s.history(ctx, tx, uid, txID)
		return err
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return out, nil
}

// History is what rules did to one of the person's transactions, newest
// first: "Changed by rule {name}: category Food → Groceries".
func (s *Service) History(ctx context.Context, txID uuid.UUID) ([]AutomationHistoryEntryDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out []AutomationHistoryEntryDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		out, err = s.history(ctx, tx, uid, txID)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) history(ctx context.Context, tx pgx.Tx, uid, txID uuid.UUID) ([]AutomationHistoryEntryDTO, error) {
	var owned bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from transactions where id = $1 and user_id = $2)`, txID, uid).Scan(&owned); err != nil {
		return nil, err
	}
	if !owned {
		return nil, apperr.NotFound("transaction")
	}
	rows, err := tx.Query(ctx, `select a.id, a.rule_id, v.name, a.rule_version, r.deleted_at is not null, a.trigger_kind, a.run_id, a.notified, a.stopped,
		a.created_at from automation_applications a join automation_rule_versions v on v.rule_id = a.rule_id and v.version = a.rule_version
		join automation_rules r on r.id = a.rule_id where a.transaction_id = $1 and a.user_id = $2 order by a.created_at desc, a.id desc`, txID, uid)
	if err != nil {
		return nil, err
	}
	entries, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (AutomationHistoryEntryDTO, error) {
		var e AutomationHistoryEntryDTO
		err := r.Scan(&e.ApplicationID, &e.RuleID, &e.RuleName, &e.RuleVersion, &e.RuleDeleted, &e.Trigger, &e.RunID, &e.Notified, &e.Stopped, &e.CreatedAt)
		e.Changes, e.Proposals = []AutomationHistoryChangeDTO{}, []AutomationSuggestionRefDTO{}
		return e, err
	})
	if err != nil {
		return nil, err
	}
	changes, err := loadChanges(ctx, tx, uid, txID)
	if err != nil {
		return nil, err
	}
	refs := newRefSet()
	for _, c := range changes {
		refs.addChange(auto.Change{Field: c.Field, TagID: c.TagID, Old: c.Old, New: c.New})
	}
	srows, err := tx.Query(ctx, `select id, application_id, group_id, status from automation_suggestions where transaction_id = $1 and user_id = $2
		and application_id is not null order by created_at`, txID, uid)
	if err != nil {
		return nil, err
	}
	type sug struct {
		app uuid.UUID
		ref AutomationSuggestionRefDTO
	}
	sugs, err := pgx.CollectRows(srows, func(r pgx.CollectableRow) (sug, error) {
		var x sug
		err := r.Scan(&x.ref.ID, &x.app, &x.ref.GroupID, &x.ref.Status)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	for _, x := range sugs {
		id := x.ref.GroupID
		refs.add("group", &id)
	}
	n, err := s.loadNames(ctx, tx, uid, refs)
	if err != nil {
		return nil, err
	}
	byApp := map[uuid.UUID]int{}
	for i := range entries {
		byApp[entries[i].ApplicationID] = i
	}
	for i := len(changes) - 1; i >= 0; i-- { // oldest first within an entry
		c := changes[i]
		idx, ok := byApp[c.Application]
		if !ok {
			continue
		}
		d := AutomationHistoryChangeDTO{AutomationChangeDTO: changeDTO(auto.Change{Field: c.Field, TagID: c.TagID, Old: c.Old, New: c.New}, n),
			ID: c.ID, UndoneAt: c.UndoneAt, UndoSkippedReason: c.SkipReason}
		entries[idx].Changes = append(entries[idx].Changes, d)
		if c.UndoneAt == nil {
			entries[idx].Undoable = true
		}
	}
	for _, x := range sugs {
		idx, ok := byApp[x.app]
		if !ok {
			continue
		}
		x.ref.GroupName = n.name("group", x.ref.GroupID)
		entries[idx].Proposals = append(entries[idx].Proposals, x.ref)
		if x.ref.Status == "pending" {
			entries[idx].Undoable = true
		}
	}
	out := make([]AutomationHistoryEntryDTO, 0, len(entries))
	for _, e := range entries {
		if len(e.Changes) > 0 || len(e.Proposals) > 0 || e.Notified {
			out = append(out, e)
		}
	}
	return out, nil
}
