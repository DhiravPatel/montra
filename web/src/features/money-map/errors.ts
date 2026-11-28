import { type FieldIssue, hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  domainRuleCode,
  errorDetail,
  fieldIssueMessage,
} from '@/shared/finance/domainErrors';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded rules (422 DOMAIN_RULE_VIOLATION) without values. */
const ruleMessages: Readonly<Record<string, MessageKey>> = {
  money_map_not_started: 'moneyMap.errors.money_map_not_started',
  source_not_available: 'moneyMap.errors.source_not_available',
  contact_limit_reached: 'moneyMap.errors.contact_limit_reached',
  two_contacts_needed: 'moneyMap.errors.two_contacts_needed',
  contact_not_accepted: 'moneyMap.errors.contact_not_accepted',
  nothing_shared: 'moneyMap.errors.nothing_shared',
  not_released: 'moneyMap.errors.not_released',
  request_blocked: 'moneyMap.errors.request_blocked',
  not_requestable: 'moneyMap.errors.not_requestable',
};

/** Coded 409 CONFLICT answers. */
const conflictMessages: Readonly<Record<string, MessageKey>> = {
  already_in_map: 'moneyMap.errors.already_in_map',
  already_contact: 'moneyMap.errors.already_contact',
  request_answered: 'moneyMap.errors.request_answered',
  already_answered: 'moneyMap.errors.already_answered',
  already_requested: 'moneyMap.errors.already_requested',
};

/** Field detail codes this feature adds to the shared ones. */
const fieldMessages: Readonly<Record<string, MessageKey>> = {
  contains_secret: 'moneyMap.errors.contains_secret',
  masked_only: 'moneyMap.errors.masked_only',
  field_not_allowed: 'moneyMap.errors.field_not_allowed',
  invalid_type: 'moneyMap.errors.invalid_type',
  invalid_phone: 'moneyMap.errors.invalid_phone',
  invalid_email: 'moneyMap.errors.invalid_email',
  invalid_date: 'moneyMap.errors.invalid_date',
  consent_version_outdated: 'moneyMap.errors.consent_version_outdated',
};

/** A field problem in the interface language (secrets and last-4 first, then shared codes). */
export function moneyMapFieldMessage(detail: FieldIssue, t: Translate): string {
  const key = detail.code ? fieldMessages[detail.code] : undefined;
  return key ? t(key) : fieldIssueMessage(detail, t);
}

/**
 * Field problems keyed by field name (`body.fields.label` → `label`,
 * `body.letter` → `letter`). The value the person typed is never echoed.
 */
export function moneyMapFieldErrors(error: unknown, t: Translate): Record<string, string> {
  const out: Record<string, string> = {};
  if (!isApiError(error)) return out;
  for (const detail of error.details) {
    if (!detail.field) continue;
    const name = detail.field.replace(/^body\.(fields\.)?/, '');
    out[name] ??= moneyMapFieldMessage(detail, t);
  }
  return out;
}

/** The coded rule (422 DOMAIN_RULE_VIOLATION) a Money Map call answered, or null. */
export function moneyMapRuleCode(error: unknown): string | null {
  return domainRuleCode(error)?.code ?? null;
}

/** Coded Money Map answers in the interface language, or null. */
export function moneyMapRuleMessage(error: unknown, t: Translate): string | null {
  const rule = domainRuleCode(error);
  if (rule) {
    if (rule.code === 'record_limit_reached') {
      const max = detailCount(rule.params, 'max');
      return max === null
        ? t('moneyMap.errors.limitGeneric')
        : t('moneyMap.errors.limit', { count: max });
    }
    const key = ruleMessages[rule.code];
    if (key) return t(key);
  }
  const conflict = errorDetail(error, ['CONFLICT']);
  if (conflict) {
    const key = conflictMessages[conflict.code];
    if (key) return t(key);
  }
  return null;
}

/**
 * A failed Money Map action: coded answers, then field problems, then a
 * stale version, then the generic text for the error code.
 */
export function moneyMapErrorMessage(error: unknown, t: Translate): string {
  const rule = moneyMapRuleMessage(error, t);
  if (rule) return rule;
  if (isApiError(error) && hasErrorCode(error, 'VALIDATION_ERROR') && error.details.length > 0) {
    return error.details.map((detail) => moneyMapFieldMessage(detail, t)).join(' ');
  }
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('moneyMap.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('moneyMap.errors.notFound');
  return describeError(error, t);
}
