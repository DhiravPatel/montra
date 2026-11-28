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
 * Coded Investments answers (422 DOMAIN_RULE_VIOLATION, 409 CONFLICT and
 * coded VALIDATION_ERROR details), in the interface language. The server's
 * English text is never shown for a code this map knows.
 */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  masked_only: 'investments.errors.masked_only',
  contains_secret: 'investments.errors.contains_secret',
  account_not_eligible: 'investments.errors.account_not_eligible',
  transaction_mismatch: 'investments.errors.transaction_mismatch',
  transaction_already_linked: 'investments.errors.transaction_already_linked',
  sip_installment_recorded: 'investments.errors.sip_installment_recorded',
  holding_archived: 'investments.errors.holding_archived',
  holding_not_archived: 'investments.errors.holding_not_archived',
  holding_ended: 'investments.errors.holding_ended',
  already_voided: 'investments.errors.already_voided',
  renewal_not_supported: 'investments.errors.renewal_not_supported',
  no_maturity_date: 'investments.errors.no_maturity_date',
  deposit_terms_invalid: 'investments.errors.deposit_terms_invalid',
  record_limit_reached: 'investments.errors.record_limit_reached',
};

/** A failed Investments request in the interface language. */
export function investmentErrorMessage(error: unknown, t: Translate, locale: string): string {
  if (isApiError(error)) {
    const coded =
      errorDetail(error) ??
      (() => {
        const detail = error.details.find((item) => item.code);
        return detail?.code ? { code: detail.code, params: detail.params ?? {} } : null;
      })();
    if (coded?.code === 'record_limit_reached') return recordLimitMessage(coded.params, t);
    const key = coded ? codeMessages[coded.code] : undefined;
    if (key) return t(key);
    if (hasErrorCode(error, 'NOT_FOUND')) return t('investments.errors.notFound');
  }
  if (isStaleRecordError(error)) return t('investments.errors.changedElsewhere');
  return financeErrorMessage(error, t, locale);
}

/** `record_limit_reached`: 500 holdings, or a holding's flows or values (params.resource). */
function recordLimitMessage(params: unknown, t: Translate): string {
  const limit = detailCount(params, 'limit');
  const resource = detailParam(params, 'resource');
  if (limit === null) return t('investments.errors.record_limit_reached');
  if (resource === 'investment_flows') return t('investments.errors.record_limit_flows', { limit });
  if (resource === 'investment_values') {
    return t('investments.errors.record_limit_values', { limit });
  }
  return t('investments.errors.record_limit_holdings', { limit });
}

/** Codes that mean the screen showed an older state of the holding. */
const staleCodes = new Set(['holding_archived', 'holding_not_archived', 'holding_ended']);

/**
 * The holding changed somewhere else (409 VERSION_CONFLICT, a status that
 * no longer fits, or archived / restored / ended meanwhile): the screen
 * reloads it and says so.
 */
export function isStaleHolding(error: unknown): boolean {
  if (isStaleRecordError(error)) return true;
  const coded = errorDetail(error);
  return coded !== null && staleCodes.has(coded.code);
}

/**
 * Field errors from a VALIDATION_ERROR answer, by field name without
 * `body.`, in the interface language (masked_only and contains_secret in
 * Investments' words; other codes by the shared field wording).
 */
export function investmentFieldErrors(error: unknown, t: Translate): Record<string, string> {
  const out: Record<string, string> = {};
  if (!isApiError(error)) return out;
  for (const detail of error.details) {
    const field = (detail.field ?? '').replace(/^(body|query)\./, '');
    if (!field || out[field]) continue;
    const key =
      detail.code === 'masked_only' || detail.code === 'contains_secret'
        ? codeMessages[detail.code]
        : undefined;
    out[field] = key ? t(key) : fieldIssueMessage(detail, t);
  }
  return out;
}

/** 404: the holding does not exist or is not the caller's. */
export function isNotFound(error: unknown): boolean {
  return hasErrorCode(error, 'NOT_FOUND');
}
