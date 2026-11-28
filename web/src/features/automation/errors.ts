import { type FieldIssue, hasErrorCode, isApiError } from '@/shared/api/errors';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import {
  detailCount,
  domainRuleCode,
  errorDetail,
  fieldIssueMessage,
} from '@/shared/finance/domainErrors';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import type { DraftIssue } from './draft';

/** Coded 409 CONFLICT answers. */
const conflictMessages: Readonly<Record<string, MessageKey>> = {
  rules_changed: 'automation.errors.rulesChanged',
  run_in_progress: 'automation.errors.runInProgress',
  run_finished: 'automation.errors.runFinished',
  run_not_finished: 'automation.errors.runNotFinished',
  run_already_undone: 'automation.errors.runAlreadyUndone',
  suggestion_not_pending: 'automation.errors.suggestionNotPending',
};

/** Coded rules (422 DOMAIN_RULE_VIOLATION) without values. */
const ruleMessages: Readonly<Record<string, MessageKey>> = {
  group_unavailable: 'automation.errors.groupUnavailable',
  transaction_not_active: 'automation.errors.transactionNotActive',
  action_unavailable: 'automation.errors.actionUnavailable',
};

/** Field problems specific to rules (the shared ones use fieldIssueMessage). */
const fieldMessages: Readonly<Record<string, MessageKey>> = {
  invalid: 'automation.fieldError.invalid',
  unsupported_operator: 'automation.fieldError.unsupported_operator',
  out_of_range: 'automation.fieldError.out_of_range',
  range_order: 'automation.fieldError.range_order',
  duplicate_action: 'automation.fieldError.duplicate_action',
  stop_not_last: 'automation.fieldError.stop_not_last',
  not_found: 'automation.fieldError.not_found',
};

/** The reason code of a coded answer (rule or conflict), or null. */
export function automationCode(error: unknown): string | null {
  return errorDetail(error, ['DOMAIN_RULE_VIOLATION', 'CONFLICT'])?.code ?? null;
}

/** A field problem from the server in the interface language. */
export function automationFieldMessage(detail: FieldIssue, t: Translate): string {
  if (detail.code === 'out_of_range') {
    // Days are the only bounded values: "Enter a day from 1 to 31."
    const min = detailCount(detail.params, 'min');
    const max = detailCount(detail.params, 'max');
    if (min !== null && max !== null) return t('automation.fieldError.day', { min, max });
  }
  const key = detail.code ? fieldMessages[detail.code] : undefined;
  return key ? t(key) : fieldIssueMessage(detail, t);
}

/** A field problem the editor found by itself. */
export function draftIssueMessage(
  issue: DraftIssue,
  t: Translate,
  currency: string,
  exponent: number,
): string {
  switch (issue.kind) {
    case 'required':
      return t('finance.field.required');
    case 'tooLong':
      return t('finance.field.too_long', { count: issue.max });
    case 'amount':
      return decimalIssueMessage(issue.issue, t, currency || '—', exponent);
    case 'rangeOrder':
      return t('automation.fieldError.range_order');
    case 'day':
      return t('automation.fieldError.day', { min: issue.min, max: issue.max });
    case 'stopNotLast':
      return t('automation.fieldError.stop_not_last');
    case 'sources':
      return t('automation.fieldError.sources');
    case 'tags':
      return t('automation.fieldError.tags', { count: issue.max });
  }
}

/**
 * Field errors of a 422 VALIDATION_ERROR by API path without `body.` or
 * `body.rule.` (e.g. `conditions[2].text`), in the interface language.
 */
export function serverFieldErrors(error: unknown, t: Translate): Record<string, string> {
  const out: Record<string, string> = {};
  if (!isApiError(error) || !hasErrorCode(error, 'VALIDATION_ERROR')) return out;
  for (const detail of error.details) {
    const field = detail.field?.replace(/^body\.(rule\.)?/, '') ?? '';
    if (!out[field]) out[field] = automationFieldMessage(detail, t);
  }
  return out;
}

/**
 * A failed automation request in the interface language: coded answers
 * first, then a stale version, then the generic text for the error code.
 */
export function automationErrorMessage(error: unknown, t: Translate): string {
  const rule = domainRuleCode(error);
  if (rule) {
    if (rule.code === 'record_limit_reached') {
      const limit = detailCount(rule.params, 'limit');
      return limit === null
        ? t('automation.errors.ruleLimitGeneric')
        : t('automation.errors.ruleLimit', { count: limit });
    }
    if (rule.code === 'apply_range_too_large') {
      const limit = detailCount(rule.params, 'limit');
      const count = detailCount(rule.params, 'count');
      return limit === null || count === null
        ? t('automation.errors.rangeTooLargeGeneric')
        : t('automation.errors.rangeTooLarge', { count, limit });
    }
    const key = ruleMessages[rule.code];
    if (key) return t(key);
  }
  const conflict = errorDetail(error, ['CONFLICT']);
  if (conflict) {
    const key = conflictMessages[conflict.code];
    if (key) return t(key);
  }
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('automation.errors.changed');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('automation.errors.notFound');
  if (hasErrorCode(error, 'VALIDATION_ERROR')) return t('automation.errors.validation');
  return describeError(error, t);
}

/** The record changed elsewhere: the screen reloads it. */
export function isStaleError(error: unknown): boolean {
  const code = automationCode(error);
  return (
    hasErrorCode(error, 'VERSION_CONFLICT') ||
    code === 'rules_changed' ||
    code === 'suggestion_not_pending' ||
    code === 'run_finished' ||
    code === 'run_already_undone'
  );
}
