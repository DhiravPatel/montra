import { hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  detailParam,
  errorDetail,
  fieldIssueMessage,
  financeErrorMessage,
  isStaleRecordError,
} from '@/shared/finance/domainErrors';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/**
 * Coded Insurance answers (422 DOMAIN_RULE_VIOLATION, 409 CONFLICT and coded
 * VALIDATION_ERROR details), in the interface language. The server's English
 * text is never shown for a code this map knows.
 */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  masked_only: 'insurance.errors.masked_only',
  contains_secret: 'insurance.errors.contains_secret',
  invalid_phone: 'insurance.errors.invalid_phone',
  premium_after_end: 'insurance.errors.premium_after_end',
  next_due_required: 'insurance.errors.next_due_required',
  not_a_due_date: 'insurance.errors.not_a_due_date',
  too_many: 'insurance.errors.too_many',
  policy_ended: 'insurance.errors.policy_ended',
  no_premium_schedule: 'insurance.errors.no_premium_schedule',
  premium_already_paid: 'insurance.errors.premium_already_paid',
  transaction_already_linked: 'insurance.errors.transaction_already_linked',
  transaction_mismatch: 'insurance.errors.transaction_mismatch',
  account_not_eligible: 'insurance.errors.account_not_eligible',
  expense_unavailable: 'insurance.errors.expense_unavailable',
  already_removed: 'insurance.errors.already_removed',
  renewal_not_supported: 'insurance.errors.renewal_not_supported',
  renewal_overlaps_term: 'insurance.errors.renewal_overlaps_term',
  invalid_status_transition: 'insurance.errors.invalid_status_transition',
  settled_amount_required: 'insurance.errors.settled_amount_required',
  settled_amount_not_allowed: 'insurance.errors.settled_amount_not_allowed',
  settled_not_partial: 'insurance.errors.settled_not_partial',
  claim_not_settled: 'insurance.errors.claim_not_settled',
  claim_transaction_mismatch: 'insurance.errors.claim_transaction_mismatch',
  claim_transaction_linked: 'insurance.errors.claim_transaction_linked',
  wrong_file_purpose: 'insurance.errors.wrong_file_purpose',
  document_not_ready: 'insurance.errors.document_not_ready',
  document_already_attached: 'insurance.errors.document_already_attached',
};

/** Field codes shown in Insurance's own words beside the field. */
const fieldCodes = new Set([
  'masked_only',
  'contains_secret',
  'invalid_phone',
  'premium_after_end',
  'next_due_required',
  'not_a_due_date',
  'too_many',
  'renewal_overlaps_term',
  'settled_amount_required',
  'settled_amount_not_allowed',
  'settled_not_partial',
  'claim_not_settled',
  'wrong_file_purpose',
]);

/** A failed Insurance request in the interface language. */
export function insuranceErrorMessage(error: unknown, t: Translate, locale: string): string {
  if (isApiError(error)) {
    const coded =
      errorDetail(error) ??
      (() => {
        const detail = error.details.find((item) => item.code && codeMessages[item.code]);
        return detail?.code ? { code: detail.code, params: detail.params ?? {} } : null;
      })();
    if (coded?.code === 'record_limit_reached') {
      const limit = detailCount(coded.params, 'limit');
      const resource = detailParam(coded.params, 'resource');
      if (limit === null) return t('insurance.errors.record_limit_generic');
      if (resource === 'policies') return t('insurance.errors.record_limit_policies', { limit });
      return t('insurance.errors.record_limit', { limit });
    }
    const key = coded ? codeMessages[coded.code] : undefined;
    if (key) return t(key);
    if (hasErrorCode(error, 'NOT_FOUND')) return t('insurance.errors.notFound');
  }
  if (isStaleRecordError(error)) return t('insurance.errors.changedElsewhere');
  return financeErrorMessage(error, t, locale);
}

/**
 * The policy changed somewhere else (409 VERSION_CONFLICT, a lifecycle
 * action that no longer fits, or it ended meanwhile): reload and say so.
 */
export function isStalePolicy(error: unknown): boolean {
  if (isStaleRecordError(error)) return true;
  return errorDetail(error)?.code === 'policy_ended';
}

/**
 * Field errors from a VALIDATION_ERROR answer, by field name without
 * `body.`, in the interface language.
 */
export function insuranceFieldErrors(error: unknown, t: Translate): Record<string, string> {
  const out: Record<string, string> = {};
  if (!isApiError(error)) return out;
  for (const detail of error.details) {
    const field = (detail.field ?? '')
      .replace(/^(body|query)\./, '')
      .replace(/\[\d+\]$/, '')
      .replace(/^expense\./, 'expense_');
    if (!field || out[field]) continue;
    const key = detail.code && fieldCodes.has(detail.code) ? codeMessages[detail.code] : undefined;
    out[field] = key ? t(key) : fieldIssueMessage(detail, t);
  }
  return out;
}

/** 404: the policy does not exist or is not the caller's. */
export function isNotFound(error: unknown): boolean {
  return hasErrorCode(error, 'NOT_FOUND');
}
