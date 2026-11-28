package automation

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	auto "montra/backend/internal/domain/automation"
	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/money"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/caps"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/idempotency"
	"montra/backend/internal/platform/identity"
)

// rulesQ counts the rules that count towards the cap (disabled ones too).
const rulesQ = `select count(*) from automation_rules where user_id = $1 and deleted_at is null`

// toDomain converts the API condition (decimal amounts) for validation.
func (c AutomationCondition) toDomain(p string) (auto.Condition, []apperr.Detail) {
	out := auto.Condition{Field: c.Field, Operator: c.Operator, Text: c.Text, RefID: c.RefID, Value: c.Value, Currency: c.Currency,
		Day: c.Day, DayTo: c.DayTo}
	var errs []apperr.Detail
	if c.Field == auto.FieldAmount && currency.Valid(c.Currency) {
		parse := func(field, v string) int64 {
			if strings.TrimSpace(v) == "" {
				return 0
			}
			n, err := money.Parse(strings.TrimSpace(v), c.Currency, money.ParseOptions{})
			if err != nil {
				msg := "Enter a positive amount like 1234.50."
				if errors.Is(err, money.ErrTooPrecise) {
					msg = c.Currency + " supports " + strconv.Itoa(currency.Exponent(c.Currency)) + " decimal places."
				}
				errs = append(errs, apperr.Detail{Field: p + "." + field, Code: auto.CodeInvalid, Message: msg})
				return -1
			}
			return n
		}
		out.Amount = parse("amount", c.Amount)
		if c.Operator == auto.OpBetween {
			out.AmountTo = parse("amount_to", c.AmountTo)
		}
	}
	return out, errs
}

// fromDomainCondition turns a stored condition back into the API shape.
func fromDomainCondition(c auto.Condition) AutomationCondition {
	out := AutomationCondition{Field: c.Field, Operator: c.Operator, Text: c.Text, RefID: c.RefID, Value: c.Value, Currency: c.Currency,
		Day: c.Day, DayTo: c.DayTo}
	if c.Field == auto.FieldAmount {
		out.Amount = money.Format(c.Amount, c.Currency)
		if c.Operator == auto.OpBetween {
			out.AmountTo = money.Format(c.AmountTo, c.Currency)
		}
	}
	return out
}

// definition validates an input and returns the domain definition, or a
// 422 VALIDATION_ERROR listing every problem (fields under body.).
func definition(prefix, matchMode string, conds []AutomationCondition, acts []AutomationAction, sources []string, onEdit, overwrite bool) (auto.Definition, error) {
	d := auto.Definition{MatchMode: matchMode, RunOnEdit: onEdit, OverwriteManual: overwrite, Sources: slices.Clone(sources)}
	if len(d.Sources) == 0 {
		d.Sources = slices.Clone(auto.Sources)
	}
	var details []apperr.Detail
	for i, c := range conds {
		dc, errs := c.toDomain(prefix + "conditions[" + strconv.Itoa(i) + "]")
		details = append(details, errs...)
		d.Conditions = append(d.Conditions, dc)
	}
	for _, a := range acts {
		d.Actions = append(d.Actions, auto.Action{Kind: a.Kind, RefID: a.RefID, TagIDs: slices.Clone(a.TagIDs), Text: a.Text, Split: a.Split})
	}
	for _, p := range d.Validate() {
		details = append(details, apperr.Detail{Field: prefix + p.Field, Code: p.Code, Message: p.Message, Params: p.Params})
	}
	if len(details) > 0 {
		return d, apperr.Validation("Check the rule.", details...)
	}
	return d, nil
}

// checkRefs refuses references that are not the person's own records
// (someone else's record reads the same as a missing one).
func (s *Service) checkRefs(ctx context.Context, tx pgx.Tx, uid uuid.UUID, prefix string, d auto.Definition) error {
	var details []apperr.Detail
	exists := func(q string, id uuid.UUID) (bool, error) {
		var ok bool
		err := tx.QueryRow(ctx, q, id, uid).Scan(&ok)
		return ok, err
	}
	refQ := map[string]string{
		auto.FieldMerchant:      `select exists (select 1 from merchants where id = $1 and user_id = $2 and status <> 'merged')`,
		auto.FieldAccount:       `select exists (select 1 from financial_accounts where id = $1 and user_id = $2)`,
		auto.FieldCategory:      `select exists (select 1 from categories where id = $1 and user_id = $2 and status <> 'merged')`,
		auto.FieldTag:           `select exists (select 1 from tags where id = $1 and user_id = $2)`,
		auto.FieldPaymentMethod: `select exists (select 1 from payment_methods where id = $1 and user_id = $2)`,
	}
	for i, c := range d.Conditions {
		kind := c.RefKind()
		if kind == "" || c.RefID == nil {
			continue
		}
		ok, err := exists(refQ[kind], *c.RefID)
		if err != nil {
			return err
		}
		if !ok {
			details = append(details, apperr.Detail{Field: prefix + "conditions[" + strconv.Itoa(i) + "].ref_id", Code: "not_found",
				Message: "Choose one of yours."})
		}
	}
	var envelopes map[uuid.UUID]Envelope
	var groupIDs map[uuid.UUID]bool
	for i, a := range d.Actions {
		p := prefix + "actions[" + strconv.Itoa(i) + "]"
		bad := func(field, msg string) {
			details = append(details, apperr.Detail{Field: p + "." + field, Code: "not_found", Message: msg})
		}
		switch a.Kind {
		case auto.ActSetCategory:
			ok, err := exists(`select exists (select 1 from categories where id = $1 and user_id = $2 and status = 'active')`, *a.RefID)
			if err != nil {
				return err
			}
			if !ok {
				bad("ref_id", "Choose one of your active categories.")
			}
		case auto.ActSetMerchant:
			ok, err := exists(refQ[auto.FieldMerchant], *a.RefID)
			if err != nil {
				return err
			}
			if !ok {
				bad("ref_id", "Choose one of your merchants.")
			}
		case auto.ActAddTags, auto.ActRemoveTags:
			for _, id := range a.TagIDs {
				q := refQ[auto.FieldTag]
				if a.Kind == auto.ActAddTags {
					q = `select exists (select 1 from tags where id = $1 and user_id = $2 and archived_at is null)`
				}
				ok, err := exists(q, id)
				if err != nil {
					return err
				}
				if !ok {
					bad("tag_ids", "Choose your own tags.")
					break
				}
			}
		case auto.ActAssignEnvelope:
			if s.Envelopes == nil {
				continue // kept; skipped as action_unavailable
			}
			if envelopes == nil {
				envelopes = map[uuid.UUID]Envelope{}
				es, err := s.Envelopes.EnvelopesInTx(ctx, tx, uid)
				if err != nil {
					return err
				}
				for _, e := range es {
					envelopes[e.ID] = e
				}
			}
			if e, ok := envelopes[*a.RefID]; !ok || !e.Active {
				bad("ref_id", "Choose one of your active Cash Drawer envelopes.")
			}
		case auto.ActProposeGroup:
			if s.Groups == nil {
				continue
			}
			if groupIDs == nil {
				groupIDs = map[uuid.UUID]bool{}
				gs, err := s.Groups.MemberGroupsInTx(ctx, tx, uid)
				if err != nil {
					return err
				}
				for _, g := range gs {
					groupIDs[g.ID] = true
				}
			}
			if !groupIDs[*a.RefID] {
				bad("ref_id", "Choose an active group you are a member of.")
			}
		}
	}
	if len(details) > 0 {
		return apperr.Validation("Check the rule.", details...)
	}
	return nil
}

// storedRule is a rule row.
type storedRule struct {
	ID        uuid.UUID
	Name      string
	Enabled   bool
	Position  int
	Def       auto.Definition
	Version   int32
	CreatedAt time.Time
	UpdatedAt time.Time
}

const storedCols = `id, name, enabled, position, match_mode, conditions, actions, sources, run_on_edit, overwrite_manual, version, created_at, updated_at`

func scanStored(r pgx.Row) (storedRule, error) {
	var x storedRule
	var conds, acts []byte
	if err := r.Scan(&x.ID, &x.Name, &x.Enabled, &x.Position, &x.Def.MatchMode, &conds, &acts, &x.Def.Sources, &x.Def.RunOnEdit,
		&x.Def.OverwriteManual, &x.Version, &x.CreatedAt, &x.UpdatedAt); err != nil {
		return x, err
	}
	if err := json.Unmarshal(conds, &x.Def.Conditions); err != nil {
		return x, err
	}
	return x, json.Unmarshal(acts, &x.Def.Actions)
}

func getStored(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, lock bool) (storedRule, error) {
	q := `select ` + storedCols + ` from automation_rules where id = $1 and user_id = $2 and deleted_at is null`
	if lock {
		q += ` for update`
	}
	r, err := scanStored(tx.QueryRow(ctx, q, id, uid))
	if database.IsNoRows(err) {
		return r, apperr.NotFound("rule")
	}
	return r, err
}

// saveVersion appends the rule's current version.
func saveVersion(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r storedRule) error {
	def := struct {
		auto.Definition
		Enabled bool `json:"enabled"`
	}{r.Def, r.Enabled}
	b, err := json.Marshal(def)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into automation_rule_versions (rule_id, version, user_id, name, definition) values ($1,$2,$3,$4,$5)`,
		r.ID, r.Version, uid, r.Name, b)
	return err
}

func cleanName(name string) (string, error) {
	v, code := auto.CleanText(name, auto.MaxNameRunes)
	switch code {
	case "":
		return v, nil
	case "contains_secret":
		return "", apperr.FieldCode("body.name", auto.CodeContainsSecret, "Do not store card numbers, CVVs, PINs or OTPs in Montra.", nil)
	case "too_long":
		return "", apperr.FieldCode("body.name", auto.CodeTooLong, "Use up to 80 characters.", map[string]string{"max": "80"})
	}
	return "", apperr.FieldCode("body.name", auto.CodeRequired, "Name the rule.", nil)
}

func marshalDef(d auto.Definition) (conds, acts []byte, err error) {
	if conds, err = json.Marshal(d.Conditions); err != nil {
		return nil, nil, err
	}
	acts, err = json.Marshal(d.Actions)
	return conds, acts, err
}

// List returns the person's rules in order, with stats.
func (s *Service) List(ctx context.Context) (*AutomationRulesDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	out := &AutomationRulesDTO{Rules: []AutomationRuleDTO{}, MaxRules: caps.AutomationRules, UnavailableActions: s.unavailable()}
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+storedCols+` from automation_rules where user_id = $1 and deleted_at is null
			order by position, created_at, id`, uid)
		if err != nil {
			return err
		}
		rules, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (storedRule, error) { return scanStored(r) })
		if err != nil {
			return err
		}
		out.Rules, err = s.ruleDTOs(ctx, tx, uid, rules)
		return err
	})
	return out, database.MapError(err)
}

// unavailable lists actions whose feature is not wired in.
func (s *Service) unavailable() []string {
	out := []string{}
	if s.Reimbursements == nil {
		out = append(out, auto.ActMarkReimbursable)
	}
	if s.Envelopes == nil {
		out = append(out, auto.ActAssignEnvelope)
	}
	if s.Groups == nil {
		out = append(out, auto.ActProposeGroup)
	}
	return out
}

// Get returns one rule.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*AutomationRuleDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *AutomationRuleDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		out, err = s.oneDTO(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

func (s *Service) oneDTO(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID) (*AutomationRuleDTO, error) {
	r, err := getStored(ctx, tx, uid, id, false)
	if err != nil {
		return nil, err
	}
	l, err := s.ruleDTOs(ctx, tx, uid, []storedRule{r})
	if err != nil {
		return nil, err
	}
	return &l[0], nil
}

// Create adds a rule at the end of the order (idempotent).
func (s *Service) Create(ctx context.Context, key string, in AutomationRuleInput) (*AutomationRuleDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return nil, false, err
	}
	def, err := definition("body.", in.MatchMode, in.Conditions, in.Actions, in.Sources, in.RunOnEdit, in.OverwriteManual)
	if err != nil {
		return nil, false, err
	}
	var out AutomationRuleDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "automation.rule.create", in, func() (AutomationRuleDTO, error) {
			// The cap check and the insert run under the per-person rules
			// lock, so concurrent creates cannot pass 100 together.
			if err := lockRules(ctx, tx, uid); err != nil {
				return AutomationRuleDTO{}, err
			}
			if err := caps.Check(ctx, tx, uid, "automation_rules", rulesQ, caps.AutomationRules); err != nil {
				return AutomationRuleDTO{}, err
			}
			if err := s.checkRefs(ctx, tx, uid, "body.", def); err != nil {
				return AutomationRuleDTO{}, err
			}
			r := storedRule{ID: uuid.New(), Name: name, Enabled: in.Enabled == nil || *in.Enabled, Def: def, Version: 1}
			if err := s.insertRule(ctx, tx, uid, &r, -1); err != nil {
				return AutomationRuleDTO{}, err
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "automation_rule", EntityID: &r.ID,
				Action: "created", Changes: map[string]any{"version": 1}}); err != nil {
				return AutomationRuleDTO{}, err
			}
			x, err := s.oneDTO(ctx, tx, uid, r.ID)
			if err != nil {
				return AutomationRuleDTO{}, err
			}
			return *x, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// lockRules serializes changes to a person's set of rules (the cap and
// the order). It is a transaction-level advisory lock, so taking it again
// in the same transaction is free.
func lockRules(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('automation_rules:' || $1::text, 0))`, uid)
	return err
}

// insertRule stores a new rule at the end of the order, or right after
// position after (after >= 0, moving later rules down).
func (s *Service) insertRule(ctx context.Context, tx pgx.Tx, uid uuid.UUID, r *storedRule, after int) error {
	// Serialize position changes per person.
	if err := lockRules(ctx, tx, uid); err != nil {
		return err
	}
	if after >= 0 {
		if _, err := tx.Exec(ctx, `update automation_rules set position = position + 1 where user_id = $1 and deleted_at is null and position > $2`,
			uid, after); err != nil {
			return err
		}
		r.Position = after + 1
	} else if err := tx.QueryRow(ctx, `select coalesce(max(position) + 1, 0) from automation_rules where user_id = $1 and deleted_at is null`,
		uid).Scan(&r.Position); err != nil {
		return err
	}
	conds, acts, err := marshalDef(r.Def)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into automation_rules (id, user_id, name, enabled, position, match_mode, conditions, actions, sources,
		run_on_edit, overwrite_manual) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, r.ID, uid, r.Name, r.Enabled, r.Position, r.Def.MatchMode,
		conds, acts, r.Def.Sources, r.Def.RunOnEdit, r.Def.OverwriteManual); err != nil {
		return err
	}
	return saveVersion(ctx, tx, uid, *r)
}

// Update edits a rule (versioned): every saved change is a new version.
func (s *Service) Update(ctx context.Context, id uuid.UUID, p AutomationRulePatch) (*AutomationRuleDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out *AutomationRuleDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		r, err := getStored(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if r.Version != p.Version {
			return apperr.VersionConflict()
		}
		if p.Name != nil {
			if r.Name, err = cleanName(*p.Name); err != nil {
				return err
			}
		}
		if p.Enabled != nil {
			r.Enabled = *p.Enabled
		}
		matchMode := r.Def.MatchMode
		if p.MatchMode != nil {
			matchMode = *p.MatchMode
		}
		conds := make([]AutomationCondition, 0, len(r.Def.Conditions))
		for _, c := range r.Def.Conditions {
			conds = append(conds, fromDomainCondition(c))
		}
		if p.Conditions != nil {
			conds = *p.Conditions
		}
		acts := make([]AutomationAction, 0, len(r.Def.Actions))
		for _, a := range r.Def.Actions {
			acts = append(acts, AutomationAction{Kind: a.Kind, RefID: a.RefID, TagIDs: a.TagIDs, Text: a.Text, Split: a.Split})
		}
		if p.Actions != nil {
			acts = *p.Actions
		}
		sources := r.Def.Sources
		if p.Sources != nil {
			sources = *p.Sources
		}
		onEdit, overwrite := r.Def.RunOnEdit, r.Def.OverwriteManual
		if p.RunOnEdit != nil {
			onEdit = *p.RunOnEdit
		}
		if p.OverwriteManual != nil {
			overwrite = *p.OverwriteManual
		}
		if r.Def, err = definition("body.", matchMode, conds, acts, sources, onEdit, overwrite); err != nil {
			return err
		}
		if p.Conditions != nil || p.Actions != nil {
			if err := s.checkRefs(ctx, tx, uid, "body.", r.Def); err != nil {
				return err
			}
		}
		r.Version++
		c, a, err := marshalDef(r.Def)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update automation_rules set name = $2, enabled = $3, match_mode = $4, conditions = $5, actions = $6, sources = $7,
			run_on_edit = $8, overwrite_manual = $9, version = $10 where id = $1`, id, r.Name, r.Enabled, r.Def.MatchMode, c, a, r.Def.Sources,
			r.Def.RunOnEdit, r.Def.OverwriteManual, r.Version); err != nil {
			return err
		}
		if err := saveVersion(ctx, tx, uid, r); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "automation_rule", EntityID: &id,
			Action: "updated", Changes: map[string]any{"version": r.Version}}); err != nil {
			return err
		}
		out, err = s.oneDTO(ctx, tx, uid, id)
		return err
	})
	return out, database.MapError(err)
}

// Delete removes a rule from the list. Its history stays (the rule is
// kept, marked deleted, so history still names it); a run in progress must
// finish or be cancelled first.
func (s *Service) Delete(ctx context.Context, id uuid.UUID, version int32) error {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return err
	}
	return database.MapError(s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		r, err := getStored(ctx, tx, uid, id, true)
		if err != nil {
			return err
		}
		if r.Version != version {
			return apperr.VersionConflict()
		}
		var busy bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from automation_runs where rule_id = $1 and (status in ('queued','running')
			or undo_status in ('queued','running')))`, id).Scan(&busy); err != nil {
			return err
		}
		if busy {
			return apperr.ConflictCode("run_in_progress", "A run of this rule is in progress. Wait for it to finish, or cancel it.", nil)
		}
		if _, err := tx.Exec(ctx, `update automation_rules set deleted_at = now(), enabled = false, version = version + 1 where id = $1`, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "automation_rule", EntityID: &id, Action: "deleted"})
	}))
}

// Duplicate copies a rule right after the original, switched off so it
// never acts twice by surprise (idempotent).
func (s *Service) Duplicate(ctx context.Context, id uuid.UUID, key string) (*AutomationRuleDTO, bool, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, false, err
	}
	var out AutomationRuleDTO
	var replayed bool
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		out, replayed, err = idempotency.Run(ctx, tx, uid, key, "automation.rule.duplicate", map[string]any{"rule_id": id}, func() (AutomationRuleDTO, error) {
			src, err := getStored(ctx, tx, uid, id, false)
			if err != nil {
				return AutomationRuleDTO{}, err
			}
			// The cap check and the insert run under the per-person rules
			// lock, so concurrent creates cannot pass 100 together.
			if err := lockRules(ctx, tx, uid); err != nil {
				return AutomationRuleDTO{}, err
			}
			if err := caps.Check(ctx, tx, uid, "automation_rules", rulesQ, caps.AutomationRules); err != nil {
				return AutomationRuleDTO{}, err
			}
			name := src.Name + " (copy)"
			if r := []rune(name); len(r) > auto.MaxNameRunes {
				name = strings.TrimSpace(string(r[:auto.MaxNameRunes]))
			}
			r := storedRule{ID: uuid.New(), Name: name, Enabled: false, Def: src.Def, Version: 1}
			if err := s.insertRule(ctx, tx, uid, &r, src.Position); err != nil {
				return AutomationRuleDTO{}, err
			}
			if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "automation_rule", EntityID: &r.ID,
				Action: "duplicated", Changes: map[string]any{"source_rule_id": id}}); err != nil {
				return AutomationRuleDTO{}, err
			}
			x, err := s.oneDTO(ctx, tx, uid, r.ID)
			if err != nil {
				return AutomationRuleDTO{}, err
			}
			return *x, nil
		})
		return err
	})
	if err != nil {
		return nil, false, database.MapError(err)
	}
	return &out, replayed, nil
}

// Reorder sets the order of every rule. The list must hold exactly the
// person's rules (409 rules_changed otherwise, so a stale screen reloads).
func (s *Service) Reorder(ctx context.Context, in AutomationReorderInput) (*AutomationRulesDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('automation_rules:' || $1::text, 0))`, uid); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select id from automation_rules where user_id = $1 and deleted_at is null for update`, uid)
		if err != nil {
			return err
		}
		have, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		want := slices.Clone(in.RuleIDs)
		slices.SortFunc(have, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		slices.SortFunc(want, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		if !slices.Equal(have, want) {
			return apperr.ConflictCode("rules_changed", "Your rules changed since you opened this list. Reload and try again.", nil)
		}
		for i, id := range in.RuleIDs {
			if _, err := tx.Exec(ctx, `update automation_rules set position = $2 where id = $1 and position <> $2`, id, i); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.Event{UserID: &uid, ActorUserID: &uid, EntityType: "automation_rule", Action: "reordered",
			Changes: map[string]any{"count": len(in.RuleIDs)}})
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return s.List(ctx)
}

// ruleDTOs turns stored rules into API rules with names and stats.
func (s *Service) ruleDTOs(ctx context.Context, tx pgx.Tx, uid uuid.UUID, rules []storedRule) ([]AutomationRuleDTO, error) {
	refs := newRefSet()
	ids := make([]uuid.UUID, 0, len(rules))
	for _, r := range rules {
		ids = append(ids, r.ID)
		refs.addDefinition(r.Def)
	}
	n, err := s.loadNames(ctx, tx, uid, refs)
	if err != nil {
		return nil, err
	}
	stats := map[uuid.UUID]AutomationRuleStatsDTO{}
	if len(ids) > 0 {
		rows, err := tx.Query(ctx, `select r.id,
			(select count(*) from automation_applications a where a.rule_id = r.id and a.created_at > now() - interval '30 days')::int,
			(select max(a.created_at) from automation_applications a where a.rule_id = r.id)
			from automation_rules r where r.id = any($1) and r.user_id = $2`, ids, uid)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id uuid.UUID
			var st AutomationRuleStatsDTO
			if err := rows.Scan(&id, &st.Matches30d, &st.LastMatchedAt); err != nil {
				rows.Close()
				return nil, err
			}
			stats[id] = st
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	unavailable := s.unavailable()
	out := make([]AutomationRuleDTO, 0, len(rules))
	for _, r := range rules {
		x := AutomationRuleDTO{ID: r.ID, Name: r.Name, Enabled: r.Enabled, Position: r.Position, MatchMode: r.Def.MatchMode,
			Conditions: []AutomationConditionDTO{}, Actions: []AutomationActionDTO{}, Sources: r.Def.Sources, RunOnEdit: r.Def.RunOnEdit,
			OverwriteManual: r.Def.OverwriteManual, Stats: stats[r.ID], Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
		for _, c := range r.Def.Conditions {
			d := AutomationConditionDTO{AutomationCondition: fromDomainCondition(c)}
			if c.RefID != nil {
				d.RefName = n.name(c.RefKind(), *c.RefID)
			}
			x.Conditions = append(x.Conditions, d)
		}
		for _, a := range r.Def.Actions {
			d := AutomationActionDTO{AutomationAction: AutomationAction{Kind: a.Kind, RefID: a.RefID, TagIDs: a.TagIDs, Text: a.Text, Split: a.Split},
				Tags: []AutomationRef{}, Available: !slices.Contains(unavailable, a.Kind)}
			if a.RefID != nil {
				d.RefName = n.name(a.RefKind(), *a.RefID)
			}
			for _, t := range a.TagIDs {
				d.Tags = append(d.Tags, AutomationRef{ID: t, Name: n.name("tag", t)})
			}
			x.Actions = append(x.Actions, d)
		}
		out = append(out, x)
	}
	return out, nil
}
