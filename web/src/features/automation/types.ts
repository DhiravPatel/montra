import type { components, operations } from '@/shared/api/schema';

/** Automation Rules types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type AutomationRule = Schemas['AutomationRuleDTO'];
export type AutomationRules = Schemas['AutomationRulesDTO'];
export type AutomationRuleInput = Schemas['AutomationRuleInput'];
export type AutomationRulePatch = Schemas['AutomationRulePatch'];
export type AutomationCondition = Schemas['AutomationCondition'];
export type AutomationConditionDTO = Schemas['AutomationConditionDTO'];
export type AutomationAction = Schemas['AutomationAction'];
export type AutomationActionDTO = Schemas['AutomationActionDTO'];
export type ConditionField = AutomationCondition['field'];
export type ConditionOperator = AutomationCondition['operator'];
export type ActionKind = AutomationAction['kind'];
export type RuleSource = NonNullable<AutomationRuleInput['sources']>[number];
export type MatchMode = NonNullable<AutomationRuleInput['match_mode']>;
export type UnavailableAction = AutomationRules['unavailable_actions'][number];

export type AutomationPreview = Schemas['AutomationPreviewDTO'];
export type AutomationPreviewInput = Schemas['AutomationPreviewInput'];
export type AutomationPreviewItem = Schemas['AutomationPreviewItemDTO'];
export type AutomationChange = Schemas['AutomationChangeDTO'];
export type AutomationValue = Schemas['AutomationValueDTO'];
export type AutomationEffect = Schemas['AutomationEffectDTO'];
export type AutomationSkip = Schemas['AutomationSkipDTO'];
export type SkipReason = AutomationSkip['reason'];
export type AutomationTransactionRef = Schemas['AutomationTransactionRefDTO'];

export type AutomationRun = Schemas['AutomationRunDTO'];
export type RunStatus = AutomationRun['status'];
export type UndoStatus = AutomationRun['undo_status'];
export type AutomationRunInput = Schemas['AutomationRunInput'];

export type AutomationHistoryEntry = Schemas['AutomationHistoryEntryDTO'];
export type AutomationHistoryChange = Schemas['AutomationHistoryChangeDTO'];
export type UndoSkippedReason = NonNullable<AutomationHistoryChange['undo_skipped_reason']>;
export type AutomationUndoResult = Schemas['AutomationUndoResultDTO'];
export type HistoryTrigger = AutomationHistoryEntry['trigger'];

export type AutomationSuggestion = Schemas['AutomationSuggestionDTO'];
export type SuggestionStatus = AutomationSuggestion['status'];
type SuggestionQuery = NonNullable<
  operations['automation-suggestions-list']['parameters']['query']
>;
export type SuggestionFilter = NonNullable<SuggestionQuery['status']>;

/** Cash Drawer drawers (GET /cash-drawer), for the envelope picker. */
export type CashDrawer = Schemas['CashDrawerDTO'];
/** Groups (GET /groups), for the group picker. */
export type GroupSummary = Schemas['GroupDTO'];
