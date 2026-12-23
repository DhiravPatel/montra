import { hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  errorDetail,
  fieldIssueMessage,
  financeErrorMessage,
  isStaleRecordError,
} from '@/shared/finance/domainErrors';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded Hisaab answers, in the interface language (never the server's English). */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  contains_secret: 'hisaab.errors.contains_secret',
  invalid_quantity: 'hisaab.errors.invalid_quantity',
  item_archived: 'hisaab.errors.item_archived',
  outside_dates: 'hisaab.errors.outside_dates',
  too_far_ahead: 'hisaab.errors.too_far_ahead',
  status_not_allowed: 'hisaab.errors.status_not_allowed',
  month_out_of_range: 'hisaab.errors.month_out_of_range',
  last_rate: 'hisaab.errors.last_rate',
  advance_exceeds_outstanding: 'hisaab.errors.advance_exceeds_outstanding',
  advance_in_use: 'hisaab.errors.advance_in_use',
  transaction_mismatch: 'hisaab.errors.transaction_mismatch',
  transaction_already_linked: 'hisaab.errors.transaction_already_linked',
  account_not_eligible: 'hisaab.errors.account_not_eligible',
  expense_unavailable: 'hisaab.errors.expense_unavailable',
};

/** A failed Hisaab request in the interface language. */
export function hisaabErrorMessage(error: unknown, t: Translate, locale: string): string {
  if (isApiError(error)) {
    const coded =
      errorDetail(error) ??
      (() => {
        const detail = error.details.find((item) => item.code && codeMessages[item.code]);
        return detail?.code ? { code: detail.code, params: detail.params ?? {} } : null;
      })();
    if (coded?.code === 'record_limit_reached') {
      const limit = detailCount(coded.params, 'limit');
      return limit === null
        ? t('hisaab.errors.record_limit_generic')
        : t('hisaab.errors.record_limit', { limit });
    }
    const key = coded ? codeMessages[coded.code] : undefined;
    if (key) return t(key);
    if (hasErrorCode(error, 'NOT_FOUND')) return t('hisaab.errors.notFound');
  }
  if (isStaleRecordError(error)) return t('hisaab.errors.changedElsewhere');
  return financeErrorMessage(error, t, locale);
}

/** Field errors from a VALIDATION_ERROR answer, by field name without `body.`. */
export function hisaabFieldErrors(error: unknown, t: Translate): Record<string, string> {
  const out: Record<string, string> = {};
  if (!isApiError(error)) return out;
  for (const detail of error.details) {
    const field = (detail.field ?? '').replace(/^(body|query|path)\./, '');
    if (!field || out[field]) continue;
    const key = detail.code ? codeMessages[detail.code] : undefined;
    out[field] = key ? t(key) : fieldIssueMessage(detail, t);
  }
  return out;
}
