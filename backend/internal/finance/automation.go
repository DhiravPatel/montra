package finance

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/domain/ledger"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/outbox"
)

// Automation Rules (docs/WAVE3_FEATURES.md §5, ADR-058) run inside the
// database transaction that creates or edits a transaction. finance calls
// the hook the app wires in as Service.Automation after a create (category
// rules have already run) and after the person's own edits; the rules'
// changes come back through ApplyAutomationInTx, which never calls the
// hook, so automation never retriggers itself.

// AutomationHook runs Automation Rules on one of uid's transactions.
type AutomationHook interface {
	// TransactionCreated runs after a transaction exists. source is
	// transactions.source; manual lists the fields the person set by hand
	// (category, merchant, notes, tags).
	TransactionCreated(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, source string, manual []string) error
	// TransactionEdited runs after the person edited a transaction; fields
	// lists what changed (category, merchant, notes and tags are recorded
	// as set by hand).
	TransactionEdited(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, fields []string) error
}

// automationBatchKey marks a context as one batch of creates or edits.
type automationBatchKey struct{}

// AutomationBatchCache holds what the automation hook read for earlier
// transactions of one batch (an import, a bulk edit), so it does not read
// the same records again for each transaction. Values are read-only.
type AutomationBatchCache struct {
	mu sync.Mutex
	m  map[string]any
}

// Get returns a value stored under key.
func (c *AutomationBatchCache) Get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[key]
	return v, ok
}

// Put stores a value under key.
func (c *AutomationBatchCache) Put(key string, v any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]any{}
	}
	c.m[key] = v
}

// AutomationBatch marks ctx as one batch of transaction creates or edits
// (a statement import, a bulk edit): the automation hook may reuse the
// records its rules refer to across the batch's transactions. The rules
// themselves are still read for every transaction, so a rule changed
// during the batch takes effect at once.
func AutomationBatch(ctx context.Context) context.Context {
	if AutomationBatchFrom(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, automationBatchKey{}, &AutomationBatchCache{})
}

// AutomationBatchFrom returns the batch cache of ctx (nil outside a batch).
func AutomationBatchFrom(ctx context.Context) *AutomationBatchCache {
	c, _ := ctx.Value(automationBatchKey{}).(*AutomationBatchCache)
	return c
}

// lockOrder dedupes ids and sorts them as PostgreSQL orders uuids, so
// everything that locks several transactions (bulk edits, apply-to-past
// runs and their undo) locks them in one order and cannot deadlock.
func lockOrder(ids []uuid.UUID) []uuid.UUID {
	out := dedupeIDs(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return out
}

// LockTransactionsInTx locks uid's transactions among ids, in uuid order
// (the order every multi-row lock of transactions uses).
func LockTransactionsInTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `select 1 from transactions where id = any($1) and user_id = $2 order by id for update`, lockOrder(ids), uid)
	return err
}

// manualOnCreate lists the fields of a new transaction the person set by
// hand: what they typed or chose when creating it by hand or confirming a
// receipt. Values from a statement, a recurring rule, a provider, a
// merchant default or a category rule are not set by hand.
func manualOnCreate(in TransactionInput, source string) []string {
	if source != "manual" && source != "receipt" {
		return nil
	}
	var out []string
	if in.CategoryID != nil {
		out = append(out, "category")
	}
	if in.MerchantID != nil || strings.TrimSpace(in.MerchantName) != "" {
		out = append(out, "merchant")
	}
	if strings.TrimSpace(in.Notes) != "" {
		out = append(out, "notes")
	}
	if len(in.TagIDs) > 0 || len(in.TagNames) > 0 {
		out = append(out, "tags")
	}
	return out
}

// automationCreated runs the hook for a new transaction.
func (s *Service) automationCreated(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, in TransactionInput, source string) error {
	if s.Automation == nil {
		return nil
	}
	return s.Automation.TransactionCreated(ctx, tx, uid, id, source, manualOnCreate(in, source))
}

// editedFieldNames maps an edit's audit diff keys to field names.
var editedFieldNames = map[string]string{
	"category_id": "category", "merchant_id": "merchant", "notes_changed": "notes", "tags": "tags", "tags_added": "tags",
	"tags_removed": "tags", "description": "description", "amount_minor": "amount", "local_date": "date", "account_id": "account",
	"status": "status", "payment_method_id": "payment_method", "original_amount_minor": "original_amount",
}

// automationEdited runs the hook after the person's edit (changes is the
// edit's audit diff); nothing changed, nothing runs.
func (s *Service) automationEdited(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, changes map[string]map[string]any) error {
	if s.Automation == nil || len(changes) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var fields []string
	for k := range changes {
		name := editedFieldNames[k]
		if name == "" {
			name = k
		}
		if !seen[name] {
			seen[name] = true
			fields = append(fields, name)
		}
	}
	return s.Automation.TransactionEdited(ctx, tx, uid, id, fields)
}

// AutomationEdit is a change an Automation Rule makes to a transaction, or
// the undo of one. Only the parts that are set change.
type AutomationEdit struct {
	SetCategory bool
	CategoryID  *uuid.UUID // nil clears it
	SetMerchant bool
	MerchantID  *uuid.UUID // nil clears it
	SetNotes    bool
	Notes       *string // nil clears them
	AddTags     []uuid.UUID
	RemoveTags  []uuid.UUID
	// Undo audits the change as automation_undone instead of
	// automation_applied.
	Undo bool
	// Created: the transaction was created in this database transaction.
	// Its transaction.created event, handled after commit, already covers
	// the change, so no transaction.updated event is emitted (rollups,
	// budgets, reconciliation and Think Twice read the final state).
	Created bool
	// Details are recorded with the audit event (rule, version, run).
	Details map[string]any
}

// ApplyAutomationInTx changes one of uid's transactions for an Automation
// Rule (or undoes such a change) inside tx. The values come from the rule
// engine, which already checked them; here only ownership and the
// transaction being active are checked. The transaction gets a new
// version, an automation_applied (or automation_undone) audit event from
// the system and a transaction.updated event. It never runs the automation
// hook and never records fields as set by hand.
func (s *Service) ApplyAutomationInTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, e AutomationEdit) error {
	t, err := lockTx(ctx, tx, id, uid)
	if err != nil {
		return err
	}
	if t.Status == ledger.StatusVoided {
		return apperr.Rule("transaction_voided", "Restore this transaction before editing it.", nil)
	}
	if metadataOnlyTypes[t.Type] && e.SetCategory {
		return apperr.Rule("limited_edit", "Only the description, notes, merchant and tags of this transaction can be edited here.", nil)
	}
	d := diff{}
	cat, mer, notes := t.CategoryID, t.MerchantID, t.Notes
	owned := func(table string, ref *uuid.UUID) error {
		if ref == nil {
			return nil
		}
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from `+table+` where id = $1 and user_id = $2)`, *ref, uid).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return apperr.NotFound(strings.TrimSuffix(table, "s"))
		}
		return nil
	}
	// A split transaction keeps its categories: a rule never collapses a split.
	if e.SetCategory && !t.IsSplit {
		if err := owned("categories", e.CategoryID); err != nil {
			return err
		}
		cat = e.CategoryID
		d.add("category_id", deref(t.CategoryID), deref(cat))
	}
	if e.SetMerchant {
		if err := owned("merchants", e.MerchantID); err != nil {
			return err
		}
		mer = e.MerchantID
		d.add("merchant_id", deref(t.MerchantID), deref(mer))
	}
	if e.SetNotes {
		notes = trimKeep(e.Notes, 4000)
		if notes != nil && *notes == "" {
			notes = nil
		}
		d.add("notes_changed", false, strOr(t.Notes) != strOr(notes))
	}
	nv := t.Version + 1
	if _, err := tx.Exec(ctx, `update transactions set category_id = $2, merchant_id = $3, notes = $4, version = $5 where id = $1`,
		id, cat, mer, notes, nv); err != nil {
		return err
	}
	added, removed := 0, 0
	for _, tid := range e.AddTags {
		tag, err := tx.Exec(ctx, `insert into transaction_tags (transaction_id, tag_id, user_id)
			select $1, id, $3 from tags where id = $2 and user_id = $3 on conflict do nothing`, id, tid, uid)
		if err != nil {
			return err
		}
		added += int(tag.RowsAffected())
	}
	if len(e.RemoveTags) > 0 {
		tag, err := tx.Exec(ctx, `delete from transaction_tags where transaction_id = $1 and tag_id = any($2)`, id, e.RemoveTags)
		if err != nil {
			return err
		}
		removed = int(tag.RowsAffected())
	}
	if added > 0 {
		d.add("tags_added", 0, added)
	}
	if removed > 0 {
		d.add("tags_removed", 0, removed)
	}
	changes := map[string]any{}
	for k, v := range d {
		changes[k] = v
	}
	for k, v := range e.Details {
		changes[k] = v
	}
	action := "automation_applied"
	if e.Undo {
		action = "automation_undone"
	}
	if err := txAudit(ctx, tx, uid, id, "system", action, nv, changes); err != nil {
		return err
	}
	if e.Created {
		return nil
	}
	return outbox.Emit(ctx, tx, outbox.Event{Type: "transaction.updated", AggregateType: "transaction", AggregateID: id, UserID: &uid,
		Payload: map[string]any{"account_id": t.AccountID, "local_date": LocalDateString(t.LocalDate), "previous_local_date": LocalDateString(t.LocalDate)}})
}
