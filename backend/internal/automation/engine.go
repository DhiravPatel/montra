package automation

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	auto "montra/backend/internal/domain/automation"
	"montra/backend/internal/finance"
	"montra/backend/internal/notifications"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
)

// ruleCols reads a rule's current version for the engine.
const ruleCols = `r.id, r.version, r.name, r.match_mode, r.conditions, r.actions, r.sources, r.run_on_edit, r.overwrite_manual`

func scanRule(row pgx.Row) (auto.Rule, error) {
	var r auto.Rule
	var conds, acts []byte
	if err := row.Scan(&r.ID, &r.Version, &r.Name, &r.MatchMode, &conds, &acts, &r.Sources, &r.RunOnEdit, &r.OverwriteManual); err != nil {
		return r, err
	}
	if err := json.Unmarshal(conds, &r.Conditions); err != nil {
		return r, err
	}
	return r, json.Unmarshal(acts, &r.Actions)
}

// enabledRules returns the person's enabled rules in their order.
func enabledRules(ctx context.Context, tx pgx.Tx, uid uuid.UUID) ([]auto.Rule, error) {
	rows, err := tx.Query(ctx, `select `+ruleCols+` from automation_rules r where r.user_id = $1 and r.enabled and r.deleted_at is null
		order by r.position, r.created_at, r.id`, uid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (auto.Rule, error) { return scanRule(r) })
}

// ruleVersion loads one stored version of a rule (what a run applies).
func ruleVersion(ctx context.Context, tx pgx.Tx, uid, ruleID uuid.UUID, version int32) (auto.Rule, error) {
	var r auto.Rule
	var def []byte
	err := tx.QueryRow(ctx, `select rule_id, version, name, definition from automation_rule_versions where rule_id = $1 and version = $2 and user_id = $3`,
		ruleID, version, uid).Scan(&r.ID, &r.Version, &r.Name, &def)
	if err != nil {
		if database.IsNoRows(err) {
			return r, apperr.NotFound("rule")
		}
		return r, err
	}
	return r, json.Unmarshal(def, &r.Definition)
}

// txRow is a transaction's rule state plus what a preview shows of it.
type txRow struct {
	t           auto.Txn
	accountName string
	desc        *string
}

// stateSelect reads the state rules see: the transaction, its tags, the
// fields set by hand, tags a rule added that are still in place and the
// groups it was already proposed for. $1 is the owner.
const stateSelect = `select t.id, t.type, t.source, t.currency, t.amount_minor, coalesce(t.description, ''), t.account_id, a.account_type = 'cash',
	t.merchant_id, t.category_id, t.payment_method_id, t.local_date, coalesce(t.notes, ''),
	coalesce((select array_agg(tt.tag_id order by tt.tag_id) from transaction_tags tt where tt.transaction_id = t.id), '{}'::uuid[]),
	coalesce((select array_agg(mf.field order by mf.field) from automation_manual_fields mf where mf.transaction_id = t.id), '{}'::text[]),
	coalesce((select array_agg(x.tag_id) from (select distinct on (c.tag_id) c.tag_id, c.new_value, c.undone_at from automation_changes c
		where c.transaction_id = t.id and c.field = 'tag' order by c.tag_id, c.id desc) x
		where x.undone_at is null and coalesce((x.new_value ->> 'present')::boolean, false)), '{}'::uuid[]),
	coalesce((select array_agg(sg.group_id) from automation_suggestions sg where sg.transaction_id = t.id and sg.status <> 'withdrawn'), '{}'::uuid[]),
	a.name, t.description
	from transactions t join financial_accounts a on a.id = t.account_id
	where t.user_id = $1 and t.deleted_at is null and t.type in ('expense','income','refund','reimbursement')`

func scanState(r pgx.Row) (txRow, error) {
	var x txRow
	var manual []string
	var ruleTags []uuid.UUID
	t := &x.t
	if err := r.Scan(&t.ID, &t.Type, &t.Source, &t.Currency, &t.Amount, &t.Description, &t.AccountID, &t.CashAccount, &t.MerchantID, &t.CategoryID,
		&t.PaymentMethodID, &t.LocalDate, &t.Notes, &t.Tags, &manual, &ruleTags, &t.Proposed, &x.accountName, &x.desc); err != nil {
		return x, err
	}
	t.Manual = map[string]bool{}
	for _, f := range manual {
		t.Manual[f] = true
	}
	t.RuleTags = map[uuid.UUID]bool{}
	for _, id := range ruleTags {
		if slices.Contains(t.Tags, id) {
			t.RuleTags[id] = true
		}
	}
	return x, nil
}

// loadTxns loads transactions in rule state; where uses $2 onwards.
func loadTxns(ctx context.Context, tx pgx.Tx, uid uuid.UUID, where string, args ...any) ([]txRow, error) {
	rows, err := tx.Query(ctx, stateSelect+` and `+where, append([]any{uid}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (txRow, error) { return scanState(r) })
}

// loadEnv loads the records the rules refer to and which hooks exist.
func (s *Service) loadEnv(ctx context.Context, tx pgx.Tx, uid uuid.UUID, rules []auto.Rule, past bool) (auto.Env, error) {
	env := auto.Env{Categories: map[uuid.UUID]auto.CategoryInfo{}, Merchants: map[uuid.UUID]bool{}, Tags: map[uuid.UUID]bool{},
		Envelopes: map[uuid.UUID]auto.EnvelopeInfo{}, Groups: map[uuid.UUID]bool{}, Reimbursements: s.Reimbursements != nil,
		EnvelopesOn: s.Envelopes != nil, GroupsOn: s.Groups != nil, Past: past}
	var cats, merchants, tags []uuid.UUID
	needEnvelopes, needGroups := false, false
	for _, r := range rules {
		for _, a := range r.Actions {
			switch a.Kind {
			case auto.ActSetCategory:
				cats = append(cats, *a.RefID)
			case auto.ActSetMerchant:
				merchants = append(merchants, *a.RefID)
			case auto.ActAddTags:
				tags = append(tags, a.TagIDs...)
			case auto.ActAssignEnvelope:
				needEnvelopes = true
			case auto.ActProposeGroup:
				needGroups = true
			}
		}
	}
	if len(cats) > 0 {
		rows, err := tx.Query(ctx, `select id, kind, status = 'active' from categories where user_id = $1 and id = any($2)`, uid, cats)
		if err != nil {
			return env, err
		}
		for rows.Next() {
			var id uuid.UUID
			var info auto.CategoryInfo
			if err := rows.Scan(&id, &info.Kind, &info.Active); err != nil {
				rows.Close()
				return env, err
			}
			env.Categories[id] = info
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return env, err
		}
	}
	if err := setOf(ctx, tx, env.Merchants, `select id from merchants where user_id = $1 and id = any($2) and status <> 'merged'`, uid, merchants); err != nil {
		return env, err
	}
	if err := setOf(ctx, tx, env.Tags, `select id from tags where user_id = $1 and id = any($2) and archived_at is null`, uid, tags); err != nil {
		return env, err
	}
	if needEnvelopes && s.Envelopes != nil {
		es, err := s.Envelopes.EnvelopesInTx(ctx, tx, uid)
		if err != nil {
			return env, err
		}
		for _, e := range es {
			env.Envelopes[e.ID] = auto.EnvelopeInfo{AccountID: e.AccountID, Active: e.Active}
		}
	}
	if needGroups && s.Groups != nil {
		gs, err := s.Groups.MemberGroupsInTx(ctx, tx, uid)
		if err != nil {
			return env, err
		}
		for _, g := range gs {
			env.Groups[g.ID] = true
		}
	}
	return env, nil
}

// envFor loads the records live rules refer to, once per batch (an import
// or a bulk edit) for the same rule versions: the batch's later
// transactions reuse them (finance.AutomationBatch).
func (s *Service) envFor(ctx context.Context, tx pgx.Tx, uid uuid.UUID, rules []auto.Rule) (auto.Env, error) {
	cache := finance.AutomationBatchFrom(ctx)
	if cache == nil {
		return s.loadEnv(ctx, tx, uid, rules, false)
	}
	var key strings.Builder
	key.WriteString("automation.env:" + uid.String())
	for _, r := range rules {
		key.WriteString(":" + r.ID.String() + "@" + strconv.Itoa(int(r.Version)))
	}
	if v, ok := cache.Get(key.String()); ok {
		return v.(auto.Env), nil
	}
	env, err := s.loadEnv(ctx, tx, uid, rules, false)
	if err == nil {
		cache.Put(key.String(), env)
	}
	return env, err
}

func setOf(ctx context.Context, tx pgx.Tx, into map[uuid.UUID]bool, q string, uid uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, q, uid, ids)
	if err != nil {
		return err
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	for _, id := range got {
		into[id] = true
	}
	return err
}

// lastRuleValue is the newest change a rule made to a field that is still
// in effect (nil when none).
func lastRuleValue(ctx context.Context, tx pgx.Tx, transactionID uuid.UUID, field string) (*auto.Value, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `select new_value from automation_changes where transaction_id = $1 and field = $2 and undone_at is null
		order by id desc limit 1`, transactionID, field).Scan(&raw)
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var v auto.Value
	return &v, json.Unmarshal(raw, &v)
}

// hydrate loads the reimbursement mark and the envelope choice when a rule
// needs them and their feature is available.
func (s *Service) hydrate(ctx context.Context, tx pgx.Tx, uid uuid.UUID, t *auto.Txn, needReimb, needEnvelope bool) error {
	if needReimb && s.Reimbursements != nil {
		marked, payer, err := s.Reimbursements.ReimbursableInTx(ctx, tx, uid, t.ID)
		if err != nil {
			return err
		}
		r := &auto.Reimbursable{Marked: marked, Payer: payer}
		if marked {
			last, err := lastRuleValue(ctx, tx, t.ID, auto.ChangeReimbursable)
			if err != nil {
				return err
			}
			r.ByRule = last != nil && last.Equal(auto.Value{Marked: marked, Payer: payer})
		}
		t.Reimbursable = r
	}
	if needEnvelope && s.Envelopes != nil {
		e := &auto.Envelope{}
		if t.CashAccount {
			explicit, id, err := s.Envelopes.EnvelopeChoiceInTx(ctx, tx, uid, t.ID)
			if err != nil {
				return err
			}
			e.Explicit, e.ID = explicit, id
			if explicit {
				last, err := lastRuleValue(ctx, tx, t.ID, auto.ChangeEnvelope)
				if err != nil {
					return err
				}
				e.ByRule = last != nil && last.Equal(auto.Value{Explicit: true, ID: id})
			}
		}
		t.Envelope = e
	}
	return nil
}

func needs(rules []auto.Rule) (reimb, envelope bool) {
	for _, r := range rules {
		reimb = reimb || r.NeedsReimbursable()
		envelope = envelope || r.NeedsEnvelope()
	}
	return reimb, envelope
}

// markManual records fields the person set by hand.
func markManual(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, fields []string) error {
	var keep []string
	for _, f := range fields {
		switch f {
		case auto.ManualCategory, auto.ManualMerchant, auto.ManualNotes, auto.ManualTags:
			keep = append(keep, f)
		}
	}
	if len(keep) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `insert into automation_manual_fields (transaction_id, field, user_id) select $1, f, $3 from unnest($2::text[]) f
		on conflict (transaction_id, field) do update set manual_at = now()`, id, keep, uid)
	return err
}

// TransactionCreated runs the person's rules on a new transaction
// (finance.AutomationHook).
func (s *Service) TransactionCreated(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, source string, manual []string) error {
	if err := markManual(ctx, tx, uid, id, manual); err != nil {
		return err
	}
	return s.runLive(ctx, tx, uid, id, source, auto.TriggerCreated)
}

// TransactionEdited records what the person set by hand and runs the rules
// that also run on edits (finance.AutomationHook).
func (s *Service) TransactionEdited(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, fields []string) error {
	if err := markManual(ctx, tx, uid, id, fields); err != nil {
		return err
	}
	return s.runLive(ctx, tx, uid, id, "", auto.TriggerEdited)
}

// runLive runs the enabled rules, in order, on one transaction. source is
// the new transaction's source ("" on an edit: read with the state). Rules
// that cannot run for the source or trigger are dropped before anything
// else is read, so a create costs one indexed query when no rule applies.
func (s *Service) runLive(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, source, trigger string) error {
	rules, err := enabledRules(ctx, tx, uid)
	if err != nil {
		return err
	}
	rules = slices.DeleteFunc(rules, func(r auto.Rule) bool {
		if source != "" {
			return !r.RunsFor(source, trigger)
		}
		return trigger == auto.TriggerEdited && !r.RunOnEdit
	})
	if len(rules) == 0 {
		return nil
	}
	rows, err := loadTxns(ctx, tx, uid, `t.id = $2`, id)
	if err != nil || len(rows) == 0 {
		return err // a transfer, group or lending record, or not this person's
	}
	t := rows[0].t
	applicable := slices.DeleteFunc(rules, func(r auto.Rule) bool { return !r.RunsFor(t.Source, trigger) })
	if len(applicable) == 0 {
		return nil
	}
	env, err := s.envFor(ctx, tx, uid, applicable)
	if err != nil {
		return err
	}
	reimb, envelope := needs(applicable)
	if err := s.hydrate(ctx, tx, uid, &t, reimb, envelope); err != nil {
		return err
	}
	for _, a := range auto.Run(applicable, &t, trigger, env) {
		if _, err := s.record(ctx, tx, uid, t.ID, a, trigger, nil); err != nil {
			return err
		}
	}
	return nil
}

// record stores one rule's outcome on one transaction and applies exactly
// what it planned: the field changes (through finance, Reimbursement
// Claims and Cash Drawer), the proposals and the notification. It reports
// whether a field changed.
func (s *Service) record(ctx context.Context, tx pgx.Tx, uid, txID uuid.UUID, a auto.Applied, trigger string, runID *uuid.UUID) (bool, error) {
	appID := uuid.New()
	notified := false
	for _, e := range a.Outcome.Effects {
		if e.Kind != auto.ActNotify {
			continue
		}
		tid := txID
		_, created, err := notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: NotificationCategory,
			EventType: "automation_flagged", Title: "A rule flagged a transaction for you.", Body: "Open it to see which rule and why.",
			DeepLink: "/transactions/" + txID.String(), EntityType: "transaction", EntityID: &tid,
			DedupeKey: "automation.flagged:" + a.Rule.ID.String() + ":" + txID.String()})
		if err != nil {
			return false, err
		}
		notified = created
	}
	// clock_timestamp: rules applied in one database transaction keep their
	// order in the history (now() is the same for all of them).
	if _, err := tx.Exec(ctx, `insert into automation_applications (id, user_id, transaction_id, rule_id, rule_version, run_id, trigger_kind, stopped, notified,
		created_at) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,clock_timestamp())`, appID, uid, txID, a.Rule.ID, a.Rule.Version, runID, trigger, a.Outcome.Stop,
		notified); err != nil {
		return false, err
	}
	details := map[string]any{"rule_id": a.Rule.ID, "rule_version": a.Rule.Version, "application_id": appID}
	if runID != nil {
		details["run_id"] = *runID
	}
	edit := finance.AutomationEdit{Details: details, Created: trigger == auto.TriggerCreated}
	finEdits := false
	var applied []auto.Change
	for _, c := range a.Outcome.Changes {
		switch c.Field {
		case auto.ChangeCategory:
			edit.SetCategory, edit.CategoryID, finEdits = true, c.New.ID, true
		case auto.ChangeMerchant:
			edit.SetMerchant, edit.MerchantID, finEdits = true, c.New.ID, true
		case auto.ChangeNotes:
			edit.SetNotes, edit.Notes, finEdits = true, c.New.Text, true
		case auto.ChangeTag:
			if c.New.Present {
				edit.AddTags = append(edit.AddTags, *c.TagID)
			} else {
				edit.RemoveTags = append(edit.RemoveTags, *c.TagID)
			}
			finEdits = true
		case auto.ChangeReimbursable:
			ok, err := s.guarded(ctx, tx, func(sp pgx.Tx) error {
				return s.Reimbursements.SetReimbursableInTx(ctx, sp, uid, txID, true, c.New.Payer)
			})
			if err != nil {
				return false, err
			}
			if !ok {
				continue
			}
		case auto.ChangeEnvelope:
			ok, err := s.guarded(ctx, tx, func(sp pgx.Tx) error {
				return s.Envelopes.SetEnvelopeChoiceInTx(ctx, sp, uid, txID, true, c.New.ID)
			})
			if err != nil {
				return false, err
			}
			if !ok {
				continue
			}
		}
		applied = append(applied, c)
	}
	if finEdits {
		if err := s.Finance.ApplyAutomationInTx(ctx, tx, uid, txID, edit); err != nil {
			return false, err
		}
	}
	for _, c := range applied {
		oldV, err := json.Marshal(c.Old)
		if err != nil {
			return false, err
		}
		newV, err := json.Marshal(c.New)
		if err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `insert into automation_changes (application_id, user_id, transaction_id, field, tag_id, old_value, new_value)
			values ($1,$2,$3,$4,$5,$6,$7)`, appID, uid, txID, c.Field, c.TagID, oldV, newV); err != nil {
			return false, err
		}
	}
	for _, e := range a.Outcome.Effects {
		if e.Kind != auto.ActProposeGroup {
			continue
		}
		var sid uuid.UUID
		err := tx.QueryRow(ctx, `insert into automation_suggestions (user_id, transaction_id, application_id, rule_id, group_id, split_method)
			values ($1,$2,$3,$4,$5,$6) on conflict (transaction_id, group_id) where status <> 'withdrawn' do nothing returning id`,
			uid, txID, appID, a.Rule.ID, *e.GroupID, e.Split).Scan(&sid)
		if database.IsNoRows(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if trigger != auto.TriggerApply {
			if _, _, err := notifications.Create(ctx, tx, notifications.Notification{UserID: uid, Category: NotificationCategory,
				EventType: "automation_suggestion", Title: "A rule suggested adding a transaction to a group.",
				Body: "Nothing is shared until you confirm it.", DeepLink: "/automation/suggestions", EntityType: "automation_suggestion",
				EntityID: &sid, DedupeKey: "automation.suggestion:" + sid.String()}); err != nil {
				return false, err
			}
		}
	}
	return len(applied) > 0, nil
}

// guarded runs a hook call in a savepoint: a domain refusal (an apperr
// below 500) rolls the savepoint back and reports false, so a feature that
// refuses a change never fails the transaction around it.
func (s *Service) guarded(ctx context.Context, tx pgx.Tx, fn func(sp pgx.Tx) error) (bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	if err := fn(sp); err != nil {
		_ = sp.Rollback(ctx)
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Status < 500 {
			code := string(ae.Code)
			if len(ae.Details) > 0 && ae.Details[0].Code != "" {
				code = ae.Details[0].Code
			}
			slog.InfoContext(ctx, "automation action refused by its feature", slog.String("code", code))
			return false, nil
		}
		return false, err
	}
	return true, sp.Commit(ctx)
}

// localDate is a date's YYYY-MM-DD form.
func localDate(t time.Time) string { return t.Format("2006-01-02") }
