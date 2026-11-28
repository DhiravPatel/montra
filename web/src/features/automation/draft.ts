import {
  type DecimalIssue,
  decimalToInput,
  normalizeDecimalInput,
} from '@/shared/formatting/decimal';
import type {
  ActionKind,
  AutomationAction,
  AutomationCondition,
  AutomationRule,
  AutomationRuleInput,
  ConditionField,
  ConditionOperator,
  MatchMode,
  RuleSource,
} from './types';

/*
 * The rule editor's draft: what the person typed, before it becomes an
 * AutomationRuleInput. Amounts stay as typed (locale separators) until
 * they are read exactly with normalizeDecimalInput().
 */

export const MAX_CONDITIONS = 10;
export const MAX_ACTIONS = 10;
export const MAX_TAGS_PER_ACTION = 20;
export const NAME_MAX = 80;
export const CONDITION_TEXT_MAX = 200;
export const NOTE_MAX = 500;
export const PAYER_MAX = 80;

export const CONDITION_FIELDS: readonly ConditionField[] = [
  'description',
  'merchant',
  'amount',
  'type',
  'account',
  'category',
  'tag',
  'payment_method',
  'day_of_week',
  'day_of_month',
  'currency',
  'source',
];

/** The operators each field supports, the first being the default. */
export const OPERATORS: Readonly<Record<ConditionField, readonly ConditionOperator[]>> = {
  description: ['contains', 'starts_with', 'equals'],
  merchant: ['is', 'is_not'],
  amount: ['between', 'equals', 'above', 'below'],
  type: ['is'],
  account: ['is'],
  category: ['is', 'is_uncategorized'],
  tag: ['has', 'lacks'],
  payment_method: ['is'],
  day_of_week: ['is'],
  day_of_month: ['is', 'between'],
  currency: ['is'],
  source: ['is'],
};

export const ACTION_KINDS: readonly ActionKind[] = [
  'set_category',
  'set_merchant',
  'add_tags',
  'remove_tags',
  'append_note',
  'mark_reimbursable',
  'assign_envelope',
  'propose_group',
  'notify',
  'stop_processing',
];

export const RULE_SOURCES: readonly RuleSource[] = [
  'manual',
  'import',
  'receipt',
  'recurring',
  'integration',
];

export const TRANSACTION_TYPES = ['expense', 'income', 'refund', 'reimbursement'] as const;

export interface ConditionDraft {
  /** Stable React key (not sent). */
  key: string;
  field: ConditionField;
  operator: ConditionOperator;
  text: string;
  refId: string;
  /** The referenced record's name from the server (kept for pickers that page). */
  refName: string;
  value: string;
  amount: string;
  amountTo: string;
  currency: string;
  day: string;
  dayTo: string;
}

export interface ActionDraft {
  key: string;
  kind: ActionKind;
  refId: string;
  refName: string;
  tagIds: string[];
  text: string;
  /** False when the server says the action's feature is not available here. */
  available: boolean;
}

export interface RuleDraft {
  name: string;
  enabled: boolean;
  matchMode: MatchMode;
  conditions: ConditionDraft[];
  actions: ActionDraft[];
  sources: RuleSource[];
  runOnEdit: boolean;
  overwriteManual: boolean;
}

let nextKey = 0;
function newKey(prefix: string): string {
  nextKey += 1;
  return `${prefix}-${String(nextKey)}`;
}

export function newCondition(field: ConditionField = 'description', currency = ''): ConditionDraft {
  return {
    key: newKey('c'),
    field,
    operator: OPERATORS[field][0] ?? 'is',
    text: '',
    refId: '',
    refName: '',
    value:
      field === 'type'
        ? 'expense'
        : field === 'source'
          ? 'manual'
          : field === 'currency'
            ? currency
            : '',
    amount: '',
    amountTo: '',
    currency,
    day: '',
    dayTo: '',
  };
}

/** A condition switched to another field starts over with that field's defaults. */
export function withField(condition: ConditionDraft, field: ConditionField, currency: string) {
  return { ...newCondition(field, currency), key: condition.key };
}

export function newAction(kind: ActionKind = 'set_category'): ActionDraft {
  return { key: newKey('a'), kind, refId: '', refName: '', tagIds: [], text: '', available: true };
}

export function emptyDraft(currency: string): RuleDraft {
  return {
    name: '',
    enabled: true,
    matchMode: 'all',
    conditions: [newCondition('description', currency)],
    actions: [newAction('set_category')],
    sources: [...RULE_SOURCES],
    runOnEdit: false,
    overwriteManual: false,
  };
}

function decimalForInput(amount: string | undefined, locale: string): string {
  return amount ? decimalToInput(amount, locale) : '';
}

/** A saved rule as an editable draft. */
export function draftFromRule(rule: AutomationRule, locale: string): RuleDraft {
  return {
    name: rule.name,
    enabled: rule.enabled,
    matchMode: rule.match_mode,
    conditions: rule.conditions.map((c) => ({
      key: newKey('c'),
      field: c.field,
      operator: c.operator,
      text: c.text ?? '',
      refId: c.ref_id ?? '',
      refName: c.ref_name ?? '',
      value: c.value ?? '',
      amount: decimalForInput(c.amount, locale),
      amountTo: decimalForInput(c.amount_to, locale),
      currency: c.currency ?? '',
      day: c.day ? String(c.day) : '',
      dayTo: c.day_to ? String(c.day_to) : '',
    })),
    actions: rule.actions.map((a) => ({
      key: newKey('a'),
      kind: a.kind,
      refId: a.ref_id ?? '',
      refName: a.ref_name ?? '',
      tagIds: a.tag_ids ?? a.tags.map((tag) => tag.id),
      text: a.text ?? '',
      available: a.available,
    })),
    sources: [...rule.sources],
    runOnEdit: rule.run_on_edit,
    overwriteManual: rule.overwrite_manual,
  };
}

/** A problem the editor finds before asking the server. */
export type DraftIssue =
  | { kind: 'required' }
  | { kind: 'tooLong'; max: number }
  | { kind: 'amount'; issue: DecimalIssue }
  | { kind: 'rangeOrder' }
  | { kind: 'day'; min: number; max: number }
  | { kind: 'stopNotLast' }
  | { kind: 'sources' }
  | { kind: 'tags'; max: number };

/** Issues by API field path without `body.` (e.g. `conditions[0].text`). */
export type DraftIssues = Record<string, DraftIssue>;

export interface DraftOptions {
  locale: string;
  /** Minor-unit digits of a currency. */
  exponent: (currency: string) => number;
}

function readAmount(raw: string, currency: string, options: DraftOptions) {
  return normalizeDecimalInput(raw, options.locale, {
    exponent: options.exponent(currency),
    allowZero: true,
    allowNegative: false,
  });
}

function readDay(raw: string, min: number, max: number): number | null {
  if (!/^\d{1,2}$/.test(raw.trim())) return null;
  const n = Number(raw.trim());
  return n >= min && n <= max ? n : null;
}

function conditionInput(
  c: ConditionDraft,
  at: string,
  issues: DraftIssues,
  options: DraftOptions,
): AutomationCondition {
  const out: AutomationCondition = { field: c.field, operator: c.operator };
  const need = (key: string, value: string) => {
    if (value.trim() === '') issues[`${at}.${key}`] = { kind: 'required' };
  };
  switch (c.field) {
    case 'description': {
      need('text', c.text);
      if (c.text.trim().length > CONDITION_TEXT_MAX) {
        issues[`${at}.text`] = { kind: 'tooLong', max: CONDITION_TEXT_MAX };
      }
      out.text = c.text.trim();
      break;
    }
    case 'merchant':
    case 'account':
    case 'tag':
    case 'payment_method':
      need('ref_id', c.refId);
      out.ref_id = c.refId;
      break;
    case 'category':
      if (c.operator === 'is') {
        need('ref_id', c.refId);
        out.ref_id = c.refId;
      }
      break;
    case 'amount': {
      need('currency', c.currency);
      out.currency = c.currency;
      const low = readAmount(c.amount, c.currency || 'XXX', options);
      if (!low.ok) issues[`${at}.amount`] = { kind: 'amount', issue: low.issue };
      else out.amount = low.value;
      if (c.operator === 'between') {
        const high = readAmount(c.amountTo, c.currency || 'XXX', options);
        if (!high.ok) issues[`${at}.amount_to`] = { kind: 'amount', issue: high.issue };
        else out.amount_to = high.value;
        if (low.ok && high.ok && Number(low.value) > Number(high.value)) {
          issues[`${at}.amount_to`] = { kind: 'rangeOrder' };
        }
      }
      break;
    }
    case 'type':
    case 'currency':
    case 'source':
      need('value', c.value);
      out.value = c.value;
      break;
    case 'day_of_week': {
      const day = readDay(c.day, 1, 7);
      if (day === null) issues[`${at}.day`] = { kind: 'day', min: 1, max: 7 };
      else out.day = day;
      break;
    }
    case 'day_of_month': {
      const day = readDay(c.day, 1, 31);
      if (day === null) issues[`${at}.day`] = { kind: 'day', min: 1, max: 31 };
      else out.day = day;
      if (c.operator === 'between') {
        const to = readDay(c.dayTo, 1, 31);
        if (to === null) issues[`${at}.day_to`] = { kind: 'day', min: 1, max: 31 };
        else out.day_to = to;
        if (day !== null && to !== null && day > to)
          issues[`${at}.day_to`] = { kind: 'rangeOrder' };
      }
      break;
    }
  }
  return out;
}

function actionInput(a: ActionDraft, at: string, issues: DraftIssues): AutomationAction {
  const out: AutomationAction = { kind: a.kind };
  switch (a.kind) {
    case 'set_category':
    case 'set_merchant':
    case 'assign_envelope':
      if (!a.refId) issues[`${at}.ref_id`] = { kind: 'required' };
      out.ref_id = a.refId;
      break;
    case 'propose_group':
      if (!a.refId) issues[`${at}.ref_id`] = { kind: 'required' };
      out.ref_id = a.refId;
      out.split = 'equal';
      break;
    case 'add_tags':
    case 'remove_tags':
      if (a.tagIds.length === 0) issues[`${at}.tag_ids`] = { kind: 'required' };
      if (a.tagIds.length > MAX_TAGS_PER_ACTION) {
        issues[`${at}.tag_ids`] = { kind: 'tags', max: MAX_TAGS_PER_ACTION };
      }
      out.tag_ids = a.tagIds;
      break;
    case 'append_note':
    case 'mark_reimbursable': {
      const max = a.kind === 'append_note' ? NOTE_MAX : PAYER_MAX;
      if (a.text.trim() === '') issues[`${at}.text`] = { kind: 'required' };
      if (a.text.trim().length > max) issues[`${at}.text`] = { kind: 'tooLong', max };
      out.text = a.text.trim();
      break;
    }
    case 'notify':
    case 'stop_processing':
      break;
  }
  return out;
}

export interface DraftResult {
  input: AutomationRuleInput;
  issues: DraftIssues;
}

/**
 * The draft as the API's rule input, with the problems the editor can see
 * by itself (the server checks the rest, such as references and secrets).
 */
export function draftToInput(draft: RuleDraft, options: DraftOptions): DraftResult {
  const issues: DraftIssues = {};
  const name = draft.name.trim();
  if (!name) issues.name = { kind: 'required' };
  else if (name.length > NAME_MAX) issues.name = { kind: 'tooLong', max: NAME_MAX };
  const conditions = draft.conditions.map((c, i) =>
    conditionInput(c, `conditions[${String(i)}]`, issues, options),
  );
  const actions = draft.actions.map((a, i) => actionInput(a, `actions[${String(i)}]`, issues));
  const stopAt = draft.actions.findIndex((a) => a.kind === 'stop_processing');
  if (stopAt !== -1 && stopAt !== draft.actions.length - 1) {
    issues[`actions[${String(stopAt)}].kind`] = { kind: 'stopNotLast' };
  }
  if (draft.sources.length === 0) issues.sources = { kind: 'sources' };
  return {
    input: {
      name,
      enabled: draft.enabled,
      match_mode: draft.matchMode,
      conditions,
      actions,
      sources: RULE_SOURCES.filter((s) => draft.sources.includes(s)),
      run_on_edit: draft.runOnEdit,
      overwrite_manual: draft.overwriteManual,
    },
    issues,
  };
}

/** Problems that keep the preview from running (the name does not matter there). */
export function previewBlocked(issues: DraftIssues): boolean {
  return Object.keys(issues).some((key) => key !== 'name');
}
