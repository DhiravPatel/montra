import { hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  errorDetail,
  fieldIssueMessage,
  financeErrorMessage,
  isStaleRecordError,
} from '@/shared/finance/domainErrors';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded Renewals answers, in the interface language (never the server's English). */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  masked_only: 'renewals.errors.masked_only',
  contains_secret: 'renewals.errors.contains_secret',
  document_archived: 'renewals.errors.document_archived',
};

/** A failed Renewals request in the interface language. */
export function renewalErrorMessage(error: unknown, t: Translate, locale: string): string {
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
        ? t('renewals.errors.record_limit_generic')
        : t('renewals.errors.record_limit', { limit });
    }
    const key = coded ? codeMessages[coded.code] : undefined;
    if (key) return t(key);
    if (hasErrorCode(error, 'NOT_FOUND')) return t('renewals.errors.notFound');
  }
  if (isStaleRecordError(error)) return t('renewals.errors.changedElsewhere');
  return financeErrorMessage(error, t, locale);
}

/** Field errors from a VALIDATION_ERROR answer, by field name without `body.`. */
export function renewalFieldErrors(error: unknown, t: Translate): Record<string, string> {
  const out: Record<string, string> = {};
  if (!isApiError(error)) return out;
  for (const detail of error.details) {
    const field = (detail.field ?? '').replace(/^(body|query)\./, '');
    if (!field || out[field]) continue;
    const key = detail.code ? codeMessages[detail.code] : undefined;
    out[field] = key ? t(key) : fieldIssueMessage(detail, t);
  }
  return out;
}
