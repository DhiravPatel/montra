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
 * Coded Quick Add answers in the interface language. The server's English
 * text is never shown for a code this map knows.
 */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  template_needs_fixing: 'quickAdd.errors.template_needs_fixing',
  template_amount_required: 'quickAdd.errors.template_amount_required',
  template_type_unsupported: 'quickAdd.errors.template_type_unsupported',
  account_inactive: 'quickAdd.errors.account_inactive',
  amount_currency_changed: 'quickAdd.errors.amount_currency_changed',
  contains_secret: 'quickAdd.errors.contains_secret',
};

/** A failed Quick Add request in the interface language. */
export function quickAddErrorMessage(error: unknown, t: Translate, locale: string): string {
  if (isApiError(error)) {
    const coded =
      errorDetail(error) ??
      (() => {
        const detail = error.details.find((item) => item.code);
        return detail?.code ? { code: detail.code, params: detail.params ?? {} } : null;
      })();
    if (coded?.code === 'pin_limit_reached') {
      return t('quickAdd.errors.pin_limit_reached', {
        limit: detailCount(coded.params, 'limit') ?? 8,
      });
    }
    if (coded?.code === 'record_limit_reached') {
      return t('quickAdd.errors.record_limit_reached', {
        limit: detailCount(coded.params, 'limit') ?? 100,
      });
    }
    const key = coded ? codeMessages[coded.code] : undefined;
    if (key) return t(key);
    if (hasErrorCode(error, 'NOT_FOUND')) return t('quickAdd.errors.notFound');
    if (
      hasErrorCode(error, 'IDEMPOTENCY_CONFLICT') ||
      hasErrorCode(error, 'IDEMPOTENCY_IN_PROGRESS')
    ) {
      return t('quickAdd.errors.maybeRecorded');
    }
  }
  if (isStaleRecordError(error)) return t('quickAdd.errors.changedElsewhere');
  return financeErrorMessage(error, t, locale);
}

/** The template or the pinned list changed somewhere else (409 VERSION_CONFLICT). */
export function isStale(error: unknown): boolean {
  return isStaleRecordError(error);
}

/** Which input a use is waiting for (template_amount_required: params.field). */
export function amountRequiredField(error: unknown): 'amount' | 'to_amount' | null {
  const coded = errorDetail(error);
  if (coded?.code !== 'template_amount_required') return null;
  return detailParam(coded.params, 'field') === 'to_amount' ? 'to_amount' : 'amount';
}

/** Field errors from a VALIDATION_ERROR answer, by field name without `body.`. */
export function quickAddFieldErrors(error: unknown, t: Translate): Record<string, string> {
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

/**
 * An error a retry with the same Idempotency-Key could still resolve (the
 * request may not have reached the server): keep the key.
 */
export function keepsKey(error: unknown): boolean {
  return !isApiError(error) || error.code === 'NETWORK_ERROR' || error.status >= 500;
}
