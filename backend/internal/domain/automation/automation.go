// Package automation holds the pure rules of Automation Rules
// (docs/WAVE3_FEATURES.md §5, ADR-058): the rule shape, its validation,
// literal condition matching (no regular expressions), and the planning of
// a rule's actions against a transaction's state, honouring values the
// person set by hand. Nothing here reads or writes a database: the
// automation service loads the state, asks Plan what would change, and
// applies exactly that, so a preview and an apply can never disagree.
package automation

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"montra/backend/internal/domain/currency"
	"montra/backend/internal/domain/textsafe"
)

// Limits.
const (
	MaxRules         = 100   // rules per person (fair use, GET /limits)
	MaxConditions    = 10    // conditions per rule
	MaxActions       = 10    // actions per rule
	MaxTagsPerAction = 20    // tags per add_tags / remove_tags action
	MaxApplyTxns     = 50000 // transactions one apply-to-past run may cover
	MaxNameRunes     = 80
	MaxTextRunes     = 200  // description condition text
	MaxNoteRunes     = 500  // an appended note
	MaxPayerRunes    = 80   // a reimbursement payer label
	MaxNotesRunes    = 4000 // a transaction's notes (finance limit)
	PreviewDays      = 90   // the default preview window
)

// Condition fields.
const (
	FieldDescription   = "description"
	FieldMerchant      = "merchant"
	FieldAmount        = "amount"
	FieldType          = "type"
	FieldAccount       = "account"
	FieldCategory      = "category"
	FieldTag           = "tag"
	FieldPaymentMethod = "payment_method"
	FieldDayOfWeek     = "day_of_week"
	FieldDayOfMonth    = "day_of_month"
	FieldCurrency      = "currency"
	FieldSource        = "source"
)

// Operators.
const (
	OpContains        = "contains"
	OpStartsWith      = "starts_with"
	OpEquals          = "equals"
	OpIs              = "is"
	OpIsNot           = "is_not"
	OpBetween         = "between"
	OpAbove           = "above"
	OpBelow           = "below"
	OpIsUncategorized = "is_uncategorized"
	OpHas             = "has"
	OpLacks           = "lacks"
)

// Action kinds, run in the rule's order.
const (
	ActSetCategory      = "set_category"
	ActSetMerchant      = "set_merchant"
	ActAddTags          = "add_tags"
	ActRemoveTags       = "remove_tags"
	ActAppendNote       = "append_note"
	ActMarkReimbursable = "mark_reimbursable"
	ActAssignEnvelope   = "assign_envelope"
	ActProposeGroup     = "propose_group"
	ActNotify           = "notify"
	ActStopProcessing   = "stop_processing"
)

// Match modes.
const (
	MatchAll = "all"
	MatchAny = "any"
)

// Split methods a group proposal may use.
const SplitEqual = "equal"

// Changed fields (automation_changes.field).
const (
	ChangeCategory     = "category"
	ChangeMerchant     = "merchant"
	ChangeTag          = "tag"
	ChangeNotes        = "notes"
	ChangeReimbursable = "reimbursable"
	ChangeEnvelope     = "envelope"
)

// Fields a person can set by hand (automation_manual_fields.field).
const (
	ManualCategory = "category"
	ManualMerchant = "merchant"
	ManualNotes    = "notes"
	ManualTags     = "tags"
)

// Why an action changed nothing (shown in previews and history; clients
// localize by code).
const (
	SkipManualValue          = "manual_value"           // the person set this field by hand; the rule does not overwrite it
	SkipCategoryUnavailable  = "category_unavailable"   // the category is archived, merged or gone
	SkipCategoryTypeMismatch = "category_type_mismatch" // an income category for an expense, or the reverse
	SkipMerchantUnavailable  = "merchant_unavailable"   // the merchant was merged or is gone
	SkipTagUnavailable       = "tag_unavailable"        // the tag is archived or gone
	SkipNotesTooLong         = "notes_too_long"         // the notes would pass 4,000 characters
	SkipActionUnavailable    = "action_unavailable"     // the feature behind the action is not available
	SkipNotAnExpense         = "not_an_expense"         // reimbursable and group proposals apply to expenses only
	SkipNotCashAccount       = "not_cash_account"       // envelopes exist in cash accounts only
	SkipEnvelopeOtherAccount = "envelope_other_account" // the envelope belongs to another cash account
	SkipEnvelopeUnavailable  = "envelope_unavailable"   // the envelope is archived or gone
	SkipGroupUnavailable     = "group_unavailable"      // you are no longer an active member of an active group
	SkipAlreadyProposed      = "already_proposed"       // this transaction was already proposed for the group
	SkipNotForPast           = "not_for_past"           // notifications are not sent for past transactions
)

// Sources a rule can run for (transactions.source of new transactions).
var Sources = []string{"manual", "import", "receipt", "recurring", "integration"}

// Types rules can match and change (transfers and group, lending and kitty
// records are owned by their own workflows).
var Types = []string{"expense", "income", "refund", "reimbursement"}

// Triggers.
const (
	TriggerCreated = "created"
	TriggerEdited  = "edited"
	TriggerApply   = "apply"
)

// Condition is one literal test. Only the values its field and operator
// use are set: Text (description), RefID (merchant, account, category,
// tag, payment method), Value (type, currency, source), Currency with
// Amount/AmountTo in minor units (amount), Day/DayTo (day of week 1 =
// Monday … 7 = Sunday, or day of month 1–31).
type Condition struct {
	Field    string     `json:"field"`
	Operator string     `json:"operator"`
	Text     string     `json:"text,omitempty"`
	RefID    *uuid.UUID `json:"ref_id,omitempty"`
	Value    string     `json:"value,omitempty"`
	Currency string     `json:"currency,omitempty"`
	Amount   int64      `json:"amount_minor,omitempty"`
	AmountTo int64      `json:"amount_to_minor,omitempty"`
	Day      int        `json:"day,omitempty"`
	DayTo    int        `json:"day_to,omitempty"`
}

// Action is one thing a rule does. RefID is the category, merchant,
// envelope or group; TagIDs the tags to add or remove; Text the note to
// append or the payer label; Split the group proposal's split.
type Action struct {
	Kind   string      `json:"kind"`
	RefID  *uuid.UUID  `json:"ref_id,omitempty"`
	TagIDs []uuid.UUID `json:"tag_ids,omitempty"`
	Text   string      `json:"text,omitempty"`
	Split  string      `json:"split,omitempty"`
}

// Definition is what a rule does, versioned with the rule.
type Definition struct {
	MatchMode       string      `json:"match_mode"`
	Conditions      []Condition `json:"conditions"`
	Actions         []Action    `json:"actions"`
	Sources         []string    `json:"sources"`
	RunOnEdit       bool        `json:"run_on_edit"`
	OverwriteManual bool        `json:"overwrite_manual"`
}

// Rule is one rule version as the engine runs it.
type Rule struct {
	ID      uuid.UUID
	Version int32
	Name    string
	Definition
}

// Problem is a validation problem at a field path (relative to the rule
// body, e.g. "conditions[2].text") with a stable code and its values.
type Problem struct {
	Field   string
	Code    string
	Message string
	Params  map[string]string
}

// Problem codes.
const (
	CodeRequired          = "required"
	CodeTooLong           = "too_long"
	CodeTooMany           = "too_many"
	CodeInvalid           = "invalid"
	CodeUnsupported       = "unsupported_operator"
	CodeOutOfRange        = "out_of_range"
	CodeRangeOrder        = "range_order"
	CodeDuplicateAction   = "duplicate_action"
	CodeStopNotLast       = "stop_not_last"
	CodeContainsSecret    = "contains_secret"
	CodeInvalidCharacters = "invalid_characters"
)

// operators lists the operators each field accepts.
var operators = map[string][]string{
	FieldDescription:   {OpContains, OpStartsWith, OpEquals},
	FieldMerchant:      {OpIs, OpIsNot},
	FieldAmount:        {OpBetween, OpEquals, OpAbove, OpBelow},
	FieldType:          {OpIs},
	FieldAccount:       {OpIs},
	FieldCategory:      {OpIs, OpIsUncategorized},
	FieldTag:           {OpHas, OpLacks},
	FieldPaymentMethod: {OpIs},
	FieldDayOfWeek:     {OpIs},
	FieldDayOfMonth:    {OpIs, OpBetween},
	FieldCurrency:      {OpIs},
	FieldSource:        {OpIs},
}

// Fields lists the condition fields in display order.
func Fields() []string {
	return []string{FieldDescription, FieldMerchant, FieldAmount, FieldType, FieldAccount, FieldCategory, FieldTag, FieldPaymentMethod,
		FieldDayOfWeek, FieldDayOfMonth, FieldCurrency, FieldSource}
}

// Operators lists the operators a field accepts.
func Operators(field string) []string { return slices.Clone(operators[field]) }

// ActionKinds lists the action kinds in display order.
func ActionKinds() []string {
	return []string{ActSetCategory, ActSetMerchant, ActAddTags, ActRemoveTags, ActAppendNote, ActMarkReimbursable, ActAssignEnvelope,
		ActProposeGroup, ActNotify, ActStopProcessing}
}

// RefKind names the record a condition's RefID points at ("" when none).
func (c Condition) RefKind() string {
	switch c.Field {
	case FieldMerchant, FieldAccount, FieldTag, FieldPaymentMethod:
		return c.Field
	case FieldCategory:
		if c.Operator == OpIs {
			return FieldCategory
		}
	}
	return ""
}

// RefKind names the record an action's RefID points at ("" when none).
func (a Action) RefKind() string {
	switch a.Kind {
	case ActSetCategory:
		return "category"
	case ActSetMerchant:
		return "merchant"
	case ActAssignEnvelope:
		return "envelope"
	case ActProposeGroup:
		return "group"
	}
	return ""
}

// CleanText trims and cleans user text for a rule (no control or invisible
// characters) and refuses payment secrets; it returns a problem code.
func CleanText(s string, maxRunes int) (string, string) {
	v, err := textsafe.Clean(s, 1, maxRunes)
	if err != nil {
		return "", textsafe.Code(err)
	}
	if textsafe.Secret(v) {
		return "", textsafe.CodeContainsSecret
	}
	return v, ""
}

// Validate checks a definition's shape and returns every problem found.
// References (which category, merchant, tag …) are checked by the
// service against the person's own records.
func (d *Definition) Validate() []Problem {
	var out []Problem
	add := func(field, code, msg string, params map[string]string) {
		out = append(out, Problem{Field: field, Code: code, Message: msg, Params: params})
	}
	switch d.MatchMode {
	case MatchAll, MatchAny:
	case "":
		d.MatchMode = MatchAll
	default:
		add("match_mode", CodeInvalid, "Choose all or any.", nil)
	}
	if len(d.Sources) == 0 {
		add("sources", CodeRequired, "Choose at least one source.", nil)
	}
	seenSrc := map[string]bool{}
	for i, s := range d.Sources {
		if !slices.Contains(Sources, s) || seenSrc[s] {
			add(path("sources", i, ""), CodeInvalid, "Choose manual, import, receipt, recurring or integration (each once).", nil)
		}
		seenSrc[s] = true
	}
	if len(d.Conditions) == 0 {
		add("conditions", CodeRequired, "Add at least one condition.", nil)
	}
	if len(d.Conditions) > MaxConditions {
		add("conditions", CodeTooMany, "A rule can have up to 10 conditions.", map[string]string{"max": "10"})
	}
	for i := range d.Conditions {
		out = append(out, d.Conditions[i].validate(path("conditions", i, ""))...)
	}
	if len(d.Actions) == 0 {
		add("actions", CodeRequired, "Add at least one action.", nil)
	}
	if len(d.Actions) > MaxActions {
		add("actions", CodeTooMany, "A rule can have up to 10 actions.", map[string]string{"max": "10"})
	}
	seen := map[string]bool{}
	for i := range d.Actions {
		a := &d.Actions[i]
		p := path("actions", i, "")
		if seen[a.Kind] {
			add(p+".kind", CodeDuplicateAction, "Each action can be used once per rule.", map[string]string{"kind": a.Kind})
		}
		seen[a.Kind] = true
		if a.Kind == ActStopProcessing && i != len(d.Actions)-1 {
			add(p+".kind", CodeStopNotLast, "Stop processing must be the last action.", nil)
		}
		out = append(out, a.validate(p)...)
	}
	return out
}

func path(base string, i int, field string) string {
	p := base + "[" + itoa(i) + "]"
	if field != "" {
		p += "." + field
	}
	return p
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func (c *Condition) validate(p string) []Problem {
	var out []Problem
	add := func(field, code, msg string, params map[string]string) {
		f := p
		if field != "" {
			f += "." + field
		}
		out = append(out, Problem{Field: f, Code: code, Message: msg, Params: params})
	}
	ops, ok := operators[c.Field]
	if !ok {
		add("field", CodeInvalid, "Choose what the condition looks at.", nil)
		return out
	}
	if !slices.Contains(ops, c.Operator) {
		add("operator", CodeUnsupported, "This test does not apply to this field.", map[string]string{"field": c.Field})
		return out
	}
	// Keep only what the field and operator use, so stored rules stay tidy.
	keep := *c
	*c = Condition{Field: keep.Field, Operator: keep.Operator}
	switch c.Field {
	case FieldDescription:
		v, code := CleanText(keep.Text, MaxTextRunes)
		switch code {
		case "":
			c.Text = v
		case textsafe.CodeRequired, textsafe.CodeTooShort:
			add("text", CodeRequired, "Enter the text to look for.", nil)
		case textsafe.CodeTooLong:
			add("text", CodeTooLong, "Use up to 200 characters.", map[string]string{"max": "200"})
		case textsafe.CodeContainsSecret:
			add("text", CodeContainsSecret, "Do not store card numbers, CVVs, PINs or OTPs in Montra.", nil)
		default:
			add("text", CodeInvalidCharacters, "Use plain text.", nil)
		}
	case FieldMerchant, FieldAccount, FieldTag, FieldPaymentMethod:
		if keep.RefID == nil || *keep.RefID == uuid.Nil {
			add("ref_id", CodeRequired, "Choose one.", nil)
		}
		c.RefID = keep.RefID
	case FieldCategory:
		if c.Operator == OpIs {
			if keep.RefID == nil || *keep.RefID == uuid.Nil {
				add("ref_id", CodeRequired, "Choose a category.", nil)
			}
			c.RefID = keep.RefID
		}
	case FieldType:
		if !slices.Contains(Types, keep.Value) {
			add("value", CodeInvalid, "Choose expense, income, refund or reimbursement.", nil)
		}
		c.Value = keep.Value
	case FieldSource:
		if !slices.Contains(Sources, keep.Value) {
			add("value", CodeInvalid, "Choose manual, import, receipt, recurring or integration.", nil)
		}
		c.Value = keep.Value
	case FieldCurrency:
		if !currency.Valid(keep.Value) {
			add("value", CodeInvalid, "Choose a supported currency.", nil)
		}
		c.Value = keep.Value
	case FieldAmount:
		if !currency.Valid(keep.Currency) {
			add("currency", CodeInvalid, "Choose the currency these amounts are in.", nil)
		}
		c.Currency = keep.Currency
		if keep.Amount <= 0 {
			add("amount", CodeRequired, "Enter a positive amount.", nil)
		}
		c.Amount = keep.Amount
		if c.Operator == OpBetween {
			if keep.AmountTo <= 0 {
				add("amount_to", CodeRequired, "Enter a positive amount.", nil)
			} else if keep.Amount > 0 && keep.AmountTo < keep.Amount {
				add("amount_to", CodeRangeOrder, "The upper amount must not be below the lower one.", nil)
			}
			c.AmountTo = keep.AmountTo
		}
	case FieldDayOfWeek:
		if keep.Day < 1 || keep.Day > 7 {
			add("day", CodeOutOfRange, "Choose a day from Monday (1) to Sunday (7).", map[string]string{"min": "1", "max": "7"})
		}
		c.Day = keep.Day
	case FieldDayOfMonth:
		if keep.Day < 1 || keep.Day > 31 {
			add("day", CodeOutOfRange, "Choose a day from 1 to 31.", map[string]string{"min": "1", "max": "31"})
		}
		c.Day = keep.Day
		if c.Operator == OpBetween {
			if keep.DayTo < 1 || keep.DayTo > 31 {
				add("day_to", CodeOutOfRange, "Choose a day from 1 to 31.", map[string]string{"min": "1", "max": "31"})
			} else if keep.Day >= 1 && keep.DayTo < keep.Day {
				add("day_to", CodeRangeOrder, "The last day must not be before the first.", nil)
			}
			c.DayTo = keep.DayTo
		}
	}
	return out
}

func (a *Action) validate(p string) []Problem {
	var out []Problem
	add := func(field, code, msg string, params map[string]string) {
		f := p
		if field != "" {
			f += "." + field
		}
		out = append(out, Problem{Field: f, Code: code, Message: msg, Params: params})
	}
	keep := *a
	*a = Action{Kind: keep.Kind}
	switch keep.Kind {
	case ActSetCategory, ActSetMerchant, ActAssignEnvelope:
		if keep.RefID == nil || *keep.RefID == uuid.Nil {
			add("ref_id", CodeRequired, "Choose one.", nil)
		}
		a.RefID = keep.RefID
	case ActProposeGroup:
		if keep.RefID == nil || *keep.RefID == uuid.Nil {
			add("ref_id", CodeRequired, "Choose a group.", nil)
		}
		a.RefID = keep.RefID
		a.Split = keep.Split
		if a.Split == "" {
			a.Split = SplitEqual
		}
		if a.Split != SplitEqual {
			add("split", CodeInvalid, "Proposals split equally between the group's members.", nil)
		}
	case ActAddTags, ActRemoveTags:
		if len(keep.TagIDs) == 0 {
			add("tag_ids", CodeRequired, "Choose at least one tag.", nil)
		}
		if len(keep.TagIDs) > MaxTagsPerAction {
			add("tag_ids", CodeTooMany, "Choose up to 20 tags.", map[string]string{"max": "20"})
		}
		seen := map[uuid.UUID]bool{}
		for _, id := range keep.TagIDs {
			if id == uuid.Nil || seen[id] {
				continue
			}
			seen[id] = true
			a.TagIDs = append(a.TagIDs, id)
		}
	case ActAppendNote, ActMarkReimbursable:
		limit, label := MaxNoteRunes, "note"
		if keep.Kind == ActMarkReimbursable {
			limit, label = MaxPayerRunes, "payer"
		}
		v, code := CleanText(keep.Text, limit)
		switch code {
		case "":
			a.Text = v
		case textsafe.CodeRequired, textsafe.CodeTooShort:
			add("text", CodeRequired, "Enter the "+label+".", nil)
		case textsafe.CodeTooLong:
			add("text", CodeTooLong, "Use up to "+itoa(limit)+" characters.", map[string]string{"max": itoa(limit)})
		case textsafe.CodeContainsSecret:
			add("text", CodeContainsSecret, "Do not store card numbers, CVVs, PINs or OTPs in Montra.", nil)
		default:
			add("text", CodeInvalidCharacters, "Use plain text.", nil)
		}
	case ActNotify, ActStopProcessing:
	default:
		add("kind", CodeInvalid, "Choose what the rule does.", nil)
	}
	return out
}

// Txn is the state of one transaction as rules read and change it.
type Txn struct {
	ID              uuid.UUID
	Type            string
	Source          string
	Currency        string
	Amount          int64 // minor units, positive
	Description     string
	AccountID       uuid.UUID
	CashAccount     bool
	MerchantID      *uuid.UUID
	CategoryID      *uuid.UUID
	PaymentMethodID *uuid.UUID
	Tags            []uuid.UUID
	LocalDate       time.Time
	Notes           string
	// Manual lists the fields the person set by hand.
	Manual map[string]bool
	// RuleTags are tags a rule added that are still in place (a rule may
	// remove them even when the person also edited tags).
	RuleTags map[uuid.UUID]bool
	// Reimbursable and Envelope are loaded only when a rule needs them.
	Reimbursable *Reimbursable
	Envelope     *Envelope
	// Proposed lists groups this transaction already has a proposal for.
	Proposed []uuid.UUID
}

// Reimbursable is a transaction's reimbursement mark (Reimbursement
// Claims owns it). ByRule: the current mark was set by a rule.
type Reimbursable struct {
	Marked bool
	Payer  string
	ByRule bool
}

// Envelope is a cash transaction's explicit Cash Drawer envelope choice
// (Explicit false: none, so the category's envelope or Unassigned
// applies). ByRule: the current choice was made by a rule.
type Envelope struct {
	Explicit bool
	ID       *uuid.UUID
	ByRule   bool
}

// Clone copies the state so planning can change it freely.
func (t Txn) Clone() Txn {
	c := t
	c.Tags = slices.Clone(t.Tags)
	c.Proposed = slices.Clone(t.Proposed)
	c.Manual = map[string]bool{}
	for k, v := range t.Manual {
		c.Manual[k] = v
	}
	c.RuleTags = map[uuid.UUID]bool{}
	for k, v := range t.RuleTags {
		c.RuleTags[k] = v
	}
	if t.Reimbursable != nil {
		r := *t.Reimbursable
		c.Reimbursable = &r
	}
	if t.Envelope != nil {
		e := *t.Envelope
		c.Envelope = &e
	}
	return c
}

// CategoryInfo describes one of the person's categories.
type CategoryInfo struct {
	Kind   string // expense | income | both
	Active bool
}

// EnvelopeInfo describes one of the person's Cash Drawer envelopes.
type EnvelopeInfo struct {
	AccountID uuid.UUID
	Active    bool
}

// Env is what planning may consult besides the transaction: the person's
// records a rule refers to and which hooks are available.
type Env struct {
	Categories map[uuid.UUID]CategoryInfo
	Merchants  map[uuid.UUID]bool // usable (not merged)
	Tags       map[uuid.UUID]bool // usable (not archived)
	Envelopes  map[uuid.UUID]EnvelopeInfo
	Groups     map[uuid.UUID]bool // active membership of an active group
	// Reimbursements, EnvelopesOn and GroupsOn say whether the features
	// behind those actions are wired in.
	Reimbursements bool
	EnvelopesOn    bool
	GroupsOn       bool
	// Past is an apply-to-past run (no notifications).
	Past bool
}

// Value is one side of a change, stored as JSON (automation_changes
// old_value / new_value).
type Value struct {
	ID       *uuid.UUID `json:"id,omitempty"`       // category, merchant, envelope
	Present  bool       `json:"present,omitempty"`  // tag
	Text     *string    `json:"text,omitempty"`     // notes
	Marked   bool       `json:"marked,omitempty"`   // reimbursable
	Payer    string     `json:"payer,omitempty"`    // reimbursable
	Explicit bool       `json:"explicit,omitempty"` // envelope
}

// Equal compares two values of the same field.
func (v Value) Equal(o Value) bool {
	if !sameID(v.ID, o.ID) || v.Present != o.Present || v.Marked != o.Marked || v.Payer != o.Payer || v.Explicit != o.Explicit {
		return false
	}
	return strOr(v.Text) == strOr(o.Text)
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func strOr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Change is one field a rule changes.
type Change struct {
	Field  string
	TagID  *uuid.UUID
	Action int // index of the action in the rule
	Old    Value
	New    Value
}

// Effect is something a rule does besides changing fields.
type Effect struct {
	Kind    string // propose_group | notify
	Action  int
	GroupID *uuid.UUID
	Split   string
}

// Skip is an action that changed nothing, and why.
type Skip struct {
	Action int
	Kind   string
	Reason string
	TagID  *uuid.UUID
}

// Outcome is what one rule does to one transaction.
type Outcome struct {
	Matched bool
	Changes []Change
	Effects []Effect
	Skips   []Skip
	Stop    bool
}

// Changed reports whether the outcome changes anything.
func (o Outcome) Changed() bool { return len(o.Changes) > 0 }

// normText folds case and runs of white space for literal matching.
func normText(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// Matches evaluates one condition against the transaction.
func (c Condition) Matches(t *Txn) bool {
	switch c.Field {
	case FieldDescription:
		sub, p := normText(t.Description), normText(c.Text)
		if sub == "" || p == "" {
			return false
		}
		switch c.Operator {
		case OpContains:
			return strings.Contains(sub, p)
		case OpStartsWith:
			return strings.HasPrefix(sub, p)
		case OpEquals:
			return sub == p
		}
	case FieldMerchant:
		is := c.RefID != nil && t.MerchantID != nil && *t.MerchantID == *c.RefID
		if c.Operator == OpIsNot {
			return !is
		}
		return is
	case FieldAmount:
		if c.Currency != t.Currency {
			return false
		}
		switch c.Operator {
		case OpBetween:
			return t.Amount >= c.Amount && t.Amount <= c.AmountTo
		case OpEquals:
			return t.Amount == c.Amount
		case OpAbove:
			return t.Amount > c.Amount
		case OpBelow:
			return t.Amount < c.Amount
		}
	case FieldType:
		return t.Type == c.Value
	case FieldAccount:
		return c.RefID != nil && t.AccountID == *c.RefID
	case FieldCategory:
		if c.Operator == OpIsUncategorized {
			return t.CategoryID == nil
		}
		return c.RefID != nil && t.CategoryID != nil && *t.CategoryID == *c.RefID
	case FieldTag:
		has := c.RefID != nil && slices.Contains(t.Tags, *c.RefID)
		if c.Operator == OpLacks {
			return !has
		}
		return has
	case FieldPaymentMethod:
		return c.RefID != nil && t.PaymentMethodID != nil && *t.PaymentMethodID == *c.RefID
	case FieldDayOfWeek:
		wd := int(t.LocalDate.Weekday())
		if wd == 0 {
			wd = 7
		}
		return wd == c.Day
	case FieldDayOfMonth:
		d := t.LocalDate.Day()
		if c.Operator == OpBetween {
			return d >= c.Day && d <= c.DayTo
		}
		return d == c.Day
	case FieldCurrency:
		return t.Currency == c.Value
	case FieldSource:
		return t.Source == c.Value
	}
	return false
}

// Matches evaluates the definition's conditions (ALL or ANY).
func (d Definition) Matches(t *Txn) bool {
	if len(d.Conditions) == 0 {
		return false
	}
	if d.MatchMode == MatchAny {
		for _, c := range d.Conditions {
			if c.Matches(t) {
				return true
			}
		}
		return false
	}
	for _, c := range d.Conditions {
		if !c.Matches(t) {
			return false
		}
	}
	return true
}

// RunsFor reports whether the rule runs for a transaction of this source
// on this trigger (apply-to-past runs every source the rule lists).
func (d Definition) RunsFor(source, trigger string) bool {
	if trigger == TriggerEdited && !d.RunOnEdit {
		return false
	}
	return slices.Contains(d.Sources, source)
}

// NeedsReimbursable reports whether planning needs the reimbursement mark.
func (d Definition) NeedsReimbursable() bool { return d.has(ActMarkReimbursable) }

// NeedsEnvelope reports whether planning needs the envelope choice.
func (d Definition) NeedsEnvelope() bool { return d.has(ActAssignEnvelope) }

func (d Definition) has(kind string) bool {
	return slices.ContainsFunc(d.Actions, func(a Action) bool { return a.Kind == kind })
}

// Plan evaluates the rule against t and plans its actions in order,
// updating t to the state after them (so later rules see it). It never
// changes a field the person set by hand unless the rule overwrites
// manual values, and it never plans a change that would not change the
// value.
func Plan(d Definition, t *Txn, env Env) Outcome {
	var o Outcome
	if !d.Matches(t) {
		return o
	}
	o.Matched = true
	manual := func(field string) bool { return t.Manual[field] && !d.OverwriteManual }
	skip := func(i int, kind, reason string, tag *uuid.UUID) {
		o.Skips = append(o.Skips, Skip{Action: i, Kind: kind, Reason: reason, TagID: tag})
	}
	for i, a := range d.Actions {
		switch a.Kind {
		case ActSetCategory:
			target := a.RefID
			if target == nil {
				skip(i, a.Kind, SkipCategoryUnavailable, nil)
				continue
			}
			if sameID(t.CategoryID, target) {
				continue
			}
			info, ok := env.Categories[*target]
			switch {
			case !ok || !info.Active:
				skip(i, a.Kind, SkipCategoryUnavailable, nil)
			case (t.Type == "expense" && info.Kind == "income") || (t.Type == "income" && info.Kind == "expense"):
				skip(i, a.Kind, SkipCategoryTypeMismatch, nil)
			case manual(ManualCategory):
				skip(i, a.Kind, SkipManualValue, nil)
			default:
				o.Changes = append(o.Changes, Change{Field: ChangeCategory, Action: i, Old: Value{ID: t.CategoryID}, New: Value{ID: target}})
				t.CategoryID = target
			}
		case ActSetMerchant:
			target := a.RefID
			if target == nil {
				skip(i, a.Kind, SkipMerchantUnavailable, nil)
				continue
			}
			if sameID(t.MerchantID, target) {
				continue
			}
			switch {
			case !env.Merchants[*target]:
				skip(i, a.Kind, SkipMerchantUnavailable, nil)
			case manual(ManualMerchant):
				skip(i, a.Kind, SkipManualValue, nil)
			default:
				o.Changes = append(o.Changes, Change{Field: ChangeMerchant, Action: i, Old: Value{ID: t.MerchantID}, New: Value{ID: target}})
				t.MerchantID = target
			}
		case ActAddTags:
			for _, id := range a.TagIDs {
				id := id
				if slices.Contains(t.Tags, id) {
					continue
				}
				if !env.Tags[id] {
					skip(i, a.Kind, SkipTagUnavailable, &id)
					continue
				}
				o.Changes = append(o.Changes, Change{Field: ChangeTag, TagID: &id, Action: i, Old: Value{Present: false}, New: Value{Present: true}})
				t.Tags = append(t.Tags, id)
				if t.RuleTags == nil {
					t.RuleTags = map[uuid.UUID]bool{}
				}
				t.RuleTags[id] = true
			}
		case ActRemoveTags:
			for _, id := range a.TagIDs {
				id := id
				if !slices.Contains(t.Tags, id) {
					continue
				}
				if !t.RuleTags[id] && manual(ManualTags) {
					skip(i, a.Kind, SkipManualValue, &id)
					continue
				}
				o.Changes = append(o.Changes, Change{Field: ChangeTag, TagID: &id, Action: i, Old: Value{Present: true}, New: Value{Present: false}})
				t.Tags = slices.DeleteFunc(t.Tags, func(x uuid.UUID) bool { return x == id })
				delete(t.RuleTags, id)
			}
		case ActAppendNote:
			if strings.Contains(t.Notes, a.Text) {
				continue // already there: appending again would repeat it
			}
			next := a.Text
			if strings.TrimSpace(t.Notes) != "" {
				next = strings.TrimRight(t.Notes, " \n") + "\n" + a.Text
			}
			if utf8.RuneCountInString(next) > MaxNotesRunes {
				skip(i, a.Kind, SkipNotesTooLong, nil)
				continue
			}
			var old *string
			if t.Notes != "" {
				o := t.Notes
				old = &o
			}
			n := next
			o.Changes = append(o.Changes, Change{Field: ChangeNotes, Action: i, Old: Value{Text: old}, New: Value{Text: &n}})
			t.Notes = next
		case ActMarkReimbursable:
			switch {
			case !env.Reimbursements || t.Reimbursable == nil:
				skip(i, a.Kind, SkipActionUnavailable, nil)
				continue
			case t.Type != "expense":
				skip(i, a.Kind, SkipNotAnExpense, nil)
				continue
			}
			cur := *t.Reimbursable
			if cur.Marked && cur.Payer == a.Text {
				continue
			}
			if cur.Marked && !cur.ByRule && !d.OverwriteManual {
				skip(i, a.Kind, SkipManualValue, nil)
				continue
			}
			o.Changes = append(o.Changes, Change{Field: ChangeReimbursable, Action: i, Old: Value{Marked: cur.Marked, Payer: cur.Payer},
				New: Value{Marked: true, Payer: a.Text}})
			t.Reimbursable = &Reimbursable{Marked: true, Payer: a.Text, ByRule: true}
		case ActAssignEnvelope:
			target := a.RefID
			if target == nil {
				skip(i, a.Kind, SkipEnvelopeUnavailable, nil)
				continue
			}
			info, ok := env.Envelopes[*target]
			switch {
			case !env.EnvelopesOn || t.Envelope == nil:
				skip(i, a.Kind, SkipActionUnavailable, nil)
				continue
			case !t.CashAccount:
				skip(i, a.Kind, SkipNotCashAccount, nil)
				continue
			case !ok || !info.Active:
				skip(i, a.Kind, SkipEnvelopeUnavailable, nil)
				continue
			case info.AccountID != t.AccountID:
				skip(i, a.Kind, SkipEnvelopeOtherAccount, nil)
				continue
			}
			cur := *t.Envelope
			if cur.Explicit && sameID(cur.ID, target) {
				continue
			}
			if cur.Explicit && !cur.ByRule && !d.OverwriteManual {
				skip(i, a.Kind, SkipManualValue, nil)
				continue
			}
			o.Changes = append(o.Changes, Change{Field: ChangeEnvelope, Action: i, Old: Value{Explicit: cur.Explicit, ID: cur.ID},
				New: Value{Explicit: true, ID: target}})
			t.Envelope = &Envelope{Explicit: true, ID: target, ByRule: true}
		case ActProposeGroup:
			switch {
			case !env.GroupsOn:
				skip(i, a.Kind, SkipActionUnavailable, nil)
			case t.Type != "expense":
				skip(i, a.Kind, SkipNotAnExpense, nil)
			case a.RefID == nil || !env.Groups[*a.RefID]:
				skip(i, a.Kind, SkipGroupUnavailable, nil)
			case slices.Contains(t.Proposed, *a.RefID):
				skip(i, a.Kind, SkipAlreadyProposed, nil)
			default:
				o.Effects = append(o.Effects, Effect{Kind: ActProposeGroup, Action: i, GroupID: a.RefID, Split: a.Split})
				t.Proposed = append(t.Proposed, *a.RefID)
			}
		case ActNotify:
			if env.Past {
				skip(i, a.Kind, SkipNotForPast, nil)
				continue
			}
			o.Effects = append(o.Effects, Effect{Kind: ActNotify, Action: i})
		case ActStopProcessing:
			o.Stop = true
		}
	}
	return o
}

// Applied is one rule's outcome in a pipeline run.
type Applied struct {
	Rule    Rule
	Outcome Outcome
}

// Run runs rules in order against t (the person's order), each seeing the
// state the earlier ones left, until one stops processing. Rules that do
// not run for the source and trigger are passed over. It returns the
// rules that matched, in order.
func Run(rules []Rule, t *Txn, trigger string, env Env) []Applied {
	var out []Applied
	for _, r := range rules {
		if !r.RunsFor(t.Source, trigger) {
			continue
		}
		o := Plan(r.Definition, t, env)
		if !o.Matched {
			continue
		}
		out = append(out, Applied{Rule: r, Outcome: o})
		if o.Stop {
			break
		}
	}
	return out
}
