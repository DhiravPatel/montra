package automation

import (
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/apitypes"
)

// AutomationCondition is one condition as the API takes and returns it.
// Only the values its field and operator use are set.
type AutomationCondition struct {
	Field    string     `json:"field" enum:"description,merchant,amount,type,account,category,tag,payment_method,day_of_week,day_of_month,currency,source"`
	Operator string     `json:"operator" enum:"contains,starts_with,equals,is,is_not,between,above,below,is_uncategorized,has,lacks" doc:"description: contains, starts_with, equals (literal, case-insensitive; no patterns). merchant: is, is_not. amount: between, equals, above, below. category: is, is_uncategorized. tag: has, lacks. day_of_month: is, between. Others: is"`
	Text     string     `json:"text,omitempty" maxLength:"200" doc:"description: the text to look for"`
	RefID    *uuid.UUID `json:"ref_id,omitempty" doc:"merchant, account, category (is), tag or payment method: one of yours"`
	Value    string     `json:"value,omitempty" maxLength:"20" doc:"type: expense, income, refund or reimbursement; currency: an ISO code; source: manual, import, receipt, recurring or integration"`
	Amount   string     `json:"amount,omitempty" doc:"amount: a decimal in currency (the lower bound for between, inclusive)"`
	AmountTo string     `json:"amount_to,omitempty" doc:"amount between: the upper bound (inclusive)"`
	Currency string     `json:"currency,omitempty" pattern:"^[A-Z]{3}$" doc:"amount: the currency of the amounts; transactions in other currencies never match"`
	Day      int        `json:"day,omitempty" minimum:"0" maximum:"31" doc:"day_of_week: 1 = Monday … 7 = Sunday; day_of_month: 1–31 (the first day for between)"`
	DayTo    int        `json:"day_to,omitempty" minimum:"0" maximum:"31" doc:"day_of_month between: the last day (inclusive)"`
}

// AutomationAction is one action as the API takes it. Actions run in
// order; each kind once per rule; stop_processing last.
type AutomationAction struct {
	Kind   string      `json:"kind" enum:"set_category,set_merchant,add_tags,remove_tags,append_note,mark_reimbursable,assign_envelope,propose_group,notify,stop_processing"`
	RefID  *uuid.UUID  `json:"ref_id,omitempty" doc:"set_category: a category; set_merchant: a merchant; assign_envelope: a Cash Drawer envelope (applies to transactions in its cash account); propose_group: a group you are an active member of"`
	TagIDs []uuid.UUID `json:"tag_ids,omitempty" maxItems:"20" doc:"add_tags, remove_tags"`
	Text   string      `json:"text,omitempty" maxLength:"500" doc:"append_note: the note (up to 500 characters, added on a new line once); mark_reimbursable: the payer, e.g. Acme Corp (up to 80)"`
	Split  string      `json:"split,omitempty" enum:"equal" doc:"propose_group: equal between the group's active members (the default)"`
}

// AutomationRuleInput creates a rule.
type AutomationRuleInput struct {
	Name            string                `json:"name" minLength:"1" maxLength:"80"`
	Enabled         *bool                 `json:"enabled,omitempty" doc:"Default true"`
	MatchMode       string                `json:"match_mode,omitempty" enum:"all,any" doc:"all (default): every condition must hold; any: at least one"`
	Conditions      []AutomationCondition `json:"conditions" minItems:"1" maxItems:"10"`
	Actions         []AutomationAction    `json:"actions" minItems:"1" maxItems:"10"`
	Sources         []string              `json:"sources,omitempty" maxItems:"5" enum:"manual,import,receipt,recurring,integration" doc:"The sources of new transactions the rule runs for. Default: all"`
	RunOnEdit       bool                  `json:"run_on_edit,omitempty" doc:"Also run when you edit a transaction"`
	OverwriteManual bool                  `json:"overwrite_manual,omitempty" doc:"Change fields you set by hand too (default off: they are kept)"`
}

// AutomationRulePatch edits a rule; absent fields are unchanged.
type AutomationRulePatch struct {
	Version         int32                  `json:"version" doc:"Current version (optimistic concurrency)"`
	Name            *string                `json:"name,omitempty" minLength:"1" maxLength:"80"`
	Enabled         *bool                  `json:"enabled,omitempty"`
	MatchMode       *string                `json:"match_mode,omitempty" enum:"all,any"`
	Conditions      *[]AutomationCondition `json:"conditions,omitempty" minItems:"1" maxItems:"10"`
	Actions         *[]AutomationAction    `json:"actions,omitempty" minItems:"1" maxItems:"10"`
	Sources         *[]string              `json:"sources,omitempty" minItems:"1" maxItems:"5" enum:"manual,import,receipt,recurring,integration"`
	RunOnEdit       *bool                  `json:"run_on_edit,omitempty"`
	OverwriteManual *bool                  `json:"overwrite_manual,omitempty"`
}

// AutomationVersionInput carries the current version of a record.
type AutomationVersionInput struct {
	Version int32 `json:"version" minimum:"1"`
}

// AutomationReorderInput is the new order of every rule.
type AutomationReorderInput struct {
	RuleIDs []uuid.UUID `json:"rule_ids" maxItems:"100" doc:"Every rule you have, in the new order (409 rules_changed when the set differs)"`
}

// AutomationRef is a referenced record and its name (absent when it is
// gone or no longer yours).
type AutomationRef struct {
	ID   uuid.UUID `json:"id"`
	Name *string   `json:"name,omitempty"`
}

// AutomationConditionDTO is a stored condition with the referenced
// record's name.
type AutomationConditionDTO struct {
	AutomationCondition
	RefName *string `json:"ref_name,omitempty" doc:"The merchant, account, category, tag or payment method's name (absent when it is gone)"`
}

// AutomationActionDTO is a stored action with names and availability.
type AutomationActionDTO struct {
	AutomationAction
	RefName   *string         `json:"ref_name,omitempty" doc:"The category, merchant, envelope or group's name (absent when it is gone)"`
	Tags      []AutomationRef `json:"tags" doc:"add_tags, remove_tags: the tags with their names"`
	Available bool            `json:"available" doc:"false when the feature behind the action is not available here (it is then skipped as action_unavailable)"`
}

// AutomationRuleStatsDTO describes how often a rule matched.
type AutomationRuleStatsDTO struct {
	Matches30d    int        `json:"matches_30d" doc:"Transactions it matched in the last 30 days (new, edited and apply-to-past)"`
	LastMatchedAt *time.Time `json:"last_matched_at,omitempty"`
}

// AutomationRuleDTO is a rule.
type AutomationRuleDTO struct {
	ID              uuid.UUID                `json:"id"`
	Name            string                   `json:"name"`
	Enabled         bool                     `json:"enabled"`
	Position        int                      `json:"position" doc:"Rules run in this order (0 first), after category rules"`
	MatchMode       string                   `json:"match_mode" enum:"all,any"`
	Conditions      []AutomationConditionDTO `json:"conditions"`
	Actions         []AutomationActionDTO    `json:"actions"`
	Sources         []string                 `json:"sources" enum:"manual,import,receipt,recurring,integration"`
	RunOnEdit       bool                     `json:"run_on_edit"`
	OverwriteManual bool                     `json:"overwrite_manual"`
	Stats           AutomationRuleStatsDTO   `json:"stats"`
	Version         int32                    `json:"version"`
	CreatedAt       time.Time                `json:"created_at"`
	UpdatedAt       time.Time                `json:"updated_at"`
}

// AutomationRulesDTO lists the rules in their order.
type AutomationRulesDTO struct {
	Rules              []AutomationRuleDTO `json:"rules"`
	MaxRules           int                 `json:"max_rules" doc:"Fair-use cap (also in GET /limits)"`
	UnavailableActions []string            `json:"unavailable_actions" enum:"mark_reimbursable,assign_envelope,propose_group" doc:"Actions whose feature is not available here; rules can keep them, and they are skipped as action_unavailable"`
}

// AutomationPreviewInput previews a saved rule or a draft.
type AutomationPreviewInput struct {
	RuleID *uuid.UUID           `json:"rule_id,omitempty" doc:"A saved rule (its current version); or send rule"`
	Rule   *AutomationRuleInput `json:"rule,omitempty" doc:"A draft rule (not saved)"`
	From   string               `json:"from,omitempty" doc:"YYYY-MM-DD; default: 89 days before to (the last 90 days)"`
	To     string               `json:"to,omitempty" doc:"YYYY-MM-DD; default: today"`
}

// AutomationTransactionRefDTO is what a preview, run or proposal shows of
// a transaction.
type AutomationTransactionRefDTO struct {
	ID          uuid.UUID      `json:"id"`
	Type        string         `json:"type" enum:"expense,income,refund,reimbursement"`
	Amount      apitypes.Money `json:"amount"`
	LocalDate   string         `json:"local_date"`
	Description *string        `json:"description,omitempty"`
	AccountID   uuid.UUID      `json:"account_id"`
	AccountName string         `json:"account_name"`
}

// AutomationValueDTO is one side of a change.
type AutomationValueDTO struct {
	ID       *uuid.UUID `json:"id,omitempty" doc:"category, merchant or envelope (absent: none, or for an envelope Unassigned)"`
	Name     *string    `json:"name,omitempty" doc:"Its name (absent when it is gone)"`
	Present  *bool      `json:"present,omitempty" doc:"tag: whether the tag is on the transaction"`
	Text     *string    `json:"text,omitempty" doc:"notes"`
	Marked   *bool      `json:"marked,omitempty" doc:"reimbursable"`
	Payer    *string    `json:"payer,omitempty" doc:"reimbursable: the payer"`
	Explicit *bool      `json:"explicit,omitempty" doc:"envelope: false = no choice (the category's envelope or Unassigned applies)"`
}

// AutomationChangeDTO is one field a rule changes (or would change).
type AutomationChangeDTO struct {
	Field   string             `json:"field" enum:"category,merchant,tag,notes,reimbursable,envelope"`
	TagID   *uuid.UUID         `json:"tag_id,omitempty"`
	TagName *string            `json:"tag_name,omitempty"`
	From    AutomationValueDTO `json:"from"`
	To      AutomationValueDTO `json:"to"`
}

// AutomationEffectDTO is something a rule does besides changing fields.
type AutomationEffectDTO struct {
	Kind      string     `json:"kind" enum:"propose_group,notify"`
	GroupID   *uuid.UUID `json:"group_id,omitempty"`
	GroupName *string    `json:"group_name,omitempty"`
}

// AutomationSkipDTO is an action that changed nothing, and why.
type AutomationSkipDTO struct {
	Action string     `json:"action" enum:"set_category,set_merchant,add_tags,remove_tags,append_note,mark_reimbursable,assign_envelope,propose_group,notify,stop_processing"`
	Reason string     `json:"reason" enum:"manual_value,category_unavailable,category_type_mismatch,merchant_unavailable,tag_unavailable,notes_too_long,action_unavailable,not_an_expense,not_cash_account,envelope_other_account,envelope_unavailable,group_unavailable,already_proposed,not_for_past"`
	TagID  *uuid.UUID `json:"tag_id,omitempty"`
}

// AutomationPreviewItemDTO is one matched transaction and what applying
// would do to it.
type AutomationPreviewItemDTO struct {
	Transaction AutomationTransactionRefDTO `json:"transaction"`
	Changes     []AutomationChangeDTO       `json:"changes"`
	Effects     []AutomationEffectDTO       `json:"effects"`
	Skipped     []AutomationSkipDTO         `json:"skipped"`
}

// AutomationPreviewDTO is exactly what applying the rule to the range
// would change (an apply-to-past run of the same rule version over the
// same range does exactly this, unless the transactions change first).
type AutomationPreviewDTO struct {
	From      string                     `json:"from"`
	To        string                     `json:"to"`
	Scanned   int                        `json:"scanned" doc:"Transactions in the range from the rule's sources"`
	Matched   int                        `json:"matched"`
	Changed   int                        `json:"changed" doc:"Transactions applying would change"`
	Changes   int                        `json:"changes" doc:"Field changes applying would make"`
	Proposals int                        `json:"proposals" doc:"Group proposals applying would make (nothing is shared until you confirm each)"`
	Items     []AutomationPreviewItemDTO `json:"items" doc:"Matched transactions, newest first (at most 200)"`
	Truncated bool                       `json:"truncated" doc:"More transactions matched than items lists"`
}

// AutomationRunInput starts an apply-to-past run.
type AutomationRunInput struct {
	From    string `json:"from" doc:"YYYY-MM-DD"`
	To      string `json:"to" doc:"YYYY-MM-DD, not after today"`
	Version int32  `json:"version" minimum:"1" doc:"The rule version you previewed (409 VERSION_CONFLICT when the rule changed since)"`
}

// AutomationRunDTO is an apply-to-past run and its progress.
type AutomationRunDTO struct {
	ID             uuid.UUID  `json:"id"`
	RuleID         uuid.UUID  `json:"rule_id"`
	RuleName       string     `json:"rule_name" doc:"The name in the version that ran"`
	RuleVersion    int32      `json:"rule_version"`
	From           string     `json:"from"`
	To             string     `json:"to"`
	Status         string     `json:"status" enum:"queued,running,completed,failed,cancelled"`
	Total          int        `json:"total" doc:"Transactions in the range when it started (at most 50,000)"`
	Processed      int        `json:"processed"`
	Matched        int        `json:"matched"`
	Changed        int        `json:"changed" doc:"Transactions it changed"`
	ErrorCode      *string    `json:"error_code,omitempty"`
	UndoStatus     string     `json:"undo_status" enum:"none,queued,running,completed,failed"`
	Undone         int        `json:"undone" doc:"Field changes the undo restored"`
	UndoSkipped    int        `json:"undo_skipped" doc:"Field changes the undo left because they were edited by hand or changed since"`
	CreatedAt      time.Time  `json:"created_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	UndoFinishedAt *time.Time `json:"undo_finished_at,omitempty"`
	Version        int32      `json:"version"`
}

// AutomationHistoryChangeDTO is a change in a transaction's history.
type AutomationHistoryChangeDTO struct {
	AutomationChangeDTO
	ID                int64      `json:"id"`
	UndoneAt          *time.Time `json:"undone_at,omitempty"`
	UndoSkippedReason *string    `json:"undo_skipped_reason,omitempty" enum:"edited_by_hand,changed_since,unavailable" doc:"Why the last undo left it"`
}

// AutomationSuggestionRefDTO is a proposal in a transaction's history.
type AutomationSuggestionRefDTO struct {
	ID        uuid.UUID `json:"id"`
	GroupID   uuid.UUID `json:"group_id"`
	GroupName *string   `json:"group_name,omitempty"`
	Status    string    `json:"status" enum:"pending,confirmed,dismissed,withdrawn"`
}

// AutomationHistoryEntryDTO is one rule acting on a transaction: "Changed
// by rule {rule_name}: …".
type AutomationHistoryEntryDTO struct {
	ApplicationID uuid.UUID                    `json:"application_id"`
	RuleID        uuid.UUID                    `json:"rule_id"`
	RuleName      string                       `json:"rule_name" doc:"The name in the version that acted"`
	RuleVersion   int32                        `json:"rule_version"`
	RuleDeleted   bool                         `json:"rule_deleted"`
	Trigger       string                       `json:"trigger" enum:"created,edited,apply"`
	RunID         *uuid.UUID                   `json:"run_id,omitempty"`
	Changes       []AutomationHistoryChangeDTO `json:"changes"`
	Proposals     []AutomationSuggestionRefDTO `json:"proposals"`
	Notified      bool                         `json:"notified"`
	Stopped       bool                         `json:"stopped" doc:"It stopped the remaining rules"`
	Undoable      bool                         `json:"undoable" doc:"A change or a pending proposal is still in effect"`
	CreatedAt     time.Time                    `json:"created_at"`
}

// AutomationUndoInput undoes rule changes on one transaction.
type AutomationUndoInput struct {
	ApplicationID *uuid.UUID `json:"application_id,omitempty" doc:"One rule's changes; absent: every rule change still in effect"`
}

// AutomationUndoResultDTO reports an undo and the history after it.
type AutomationUndoResultDTO struct {
	Undone  int                         `json:"undone" doc:"Field changes restored (and proposals withdrawn)"`
	Skipped int                         `json:"skipped" doc:"Field changes left because they were edited by hand or changed since"`
	History []AutomationHistoryEntryDTO `json:"history"`
}

// AutomationSuggestionDTO is a proposal to add a transaction to a group.
type AutomationSuggestionDTO struct {
	ID             uuid.UUID                   `json:"id"`
	Status         string                      `json:"status" enum:"pending,confirmed,dismissed,withdrawn"`
	Transaction    AutomationTransactionRefDTO `json:"transaction"`
	GroupID        uuid.UUID                   `json:"group_id"`
	GroupName      *string                     `json:"group_name,omitempty" doc:"Absent when you are no longer a member"`
	GroupCurrency  *string                     `json:"group_currency,omitempty"`
	MemberCount    int                         `json:"member_count" doc:"Active members the expense would be split between"`
	Split          string                      `json:"split" enum:"equal"`
	Converted      bool                        `json:"converted" doc:"The transaction is in another currency: confirming converts it at Montra's rate for its date"`
	RuleID         *uuid.UUID                  `json:"rule_id,omitempty"`
	RuleName       *string                     `json:"rule_name,omitempty"`
	GroupExpenseID *uuid.UUID                  `json:"group_expense_id,omitempty" doc:"The group expense recorded when you confirmed"`
	CreatedAt      time.Time                   `json:"created_at"`
	DecidedAt      *time.Time                  `json:"decided_at,omitempty"`
	Version        int32                       `json:"version"`
}
