import { hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  detailParam,
  errorDetail,
  fieldIssueMessage,
  financeErrorMessage,
  isStaleRecordError,
} from '@/shared/finance/domainErrors';
import { formatLocalDate } from '@/shared/formatting/dates';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/**
 * Coded Cash-flow Forecast answers (422 DOMAIN_RULE_VIOLATION, 409
 * CONFLICT and coded VALIDATION_ERROR details), in the interface language.
 * The server's English text is never shown for a code this map knows.
 */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  amount_required_for_currency: 'forecast.errors.amount_required_for_currency',
  planned_transaction_already_linked: 'forecast.errors.planned_transaction_already_linked',
  planned_item_done: 'forecast.errors.planned_item_done',
  planned_item_open: 'forecast.errors.planned_item_open',
  liability_account_no_buffer: 'forecast.errors.liability_account_no_buffer',
  contains_secret: 'forecast.errors.contains_secret',
};

const mismatchMessages: Readonly<Record<string, MessageKey>> = {
  currency: 'forecast.errors.planned_transaction_mismatch.currency',
  direction: 'forecast.errors.planned_transaction_mismatch.direction',
  status: 'forecast.errors.planned_transaction_mismatch.status',
};

function codedMessage(
  code: string,
  params: Readonly<Record<string, unknown>>,
  t: Translate,
  locale: string,
): string | null {
  switch (code) {
    case 'date_out_of_range': {
      const min = detailParam(params, 'min');
      const max = detailParam(params, 'max');
      return min && max
        ? t('forecast.errors.date_out_of_range', {
            min: formatLocalDate(min, locale),
            max: formatLocalDate(max, locale),
          })
        : t('forecast.errors.date_out_of_range_generic');
    }
    case 'planned_transaction_mismatch': {
      const reason = detailParam(params, 'reason');
      const key = reason ? mismatchMessages[reason] : undefined;
      return t(key ?? 'forecast.errors.planned_transaction_mismatch.generic');
    }
    case 'one_default_account_per_currency': {
      const currency = detailParam(params, 'currency');
      return currency
        ? t('forecast.errors.one_default_account_per_currency', { currency })
        : t('forecast.errors.one_default_account_per_currency_generic');
    }
    case 'record_limit_reached': {
      const limit = detailCount(params, 'limit');
      return limit === null
        ? t('forecast.errors.record_limit_reached_generic')
        : t('forecast.errors.record_limit_reached', { limit });
    }
    default: {
      const key = codeMessages[code];
      return key ? t(key) : null;
    }
  }
}

/** A failed forecast request in the interface language. */
export function forecastErrorMessage(error: unknown, t: Translate, locale: string): string {
  if (isApiError(error)) {
    const coded =
      errorDetail(error) ??
      (() => {
        const detail = error.details.find((item) => item.code);
        return detail?.code ? { code: detail.code, params: detail.params ?? {} } : null;
      })();
    if (coded) {
      const message = codedMessage(coded.code, coded.params, t, locale);
      if (message) return message;
    }
    if (hasErrorCode(error, 'NOT_FOUND')) return t('forecast.errors.notFound');
  }
  if (isStaleRecordError(error)) return t('forecast.errors.changedElsewhere');
  return financeErrorMessage(error, t, locale);
}

/**
 * Field errors from a VALIDATION_ERROR answer, by field name without
 * `body.` (forecast codes in the forecast's words; other codes by the
 * shared field wording).
 */
export function forecastFieldErrors(
  error: unknown,
  t: Translate,
  locale: string,
): Record<string, string> {
  const out: Record<string, string> = {};
  if (!isApiError(error)) return out;
  for (const detail of error.details) {
    const field = (detail.field ?? '').replace(/^(body|query)\./, '');
    if (!field || out[field]) continue;
    const coded = detail.code ? codedMessage(detail.code, detail.params ?? {}, t, locale) : null;
    out[field] = coded ?? fieldIssueMessage(detail, t);
  }
  return out;
}

/** Codes that mean the screen showed an older state of the planned item. */
const staleCodes = new Set(['planned_item_done', 'planned_item_open']);

/** The planned item changed somewhere else (stale version, or done / reopened meanwhile). */
export function isStalePlanned(error: unknown): boolean {
  if (isStaleRecordError(error)) return true;
  const coded = errorDetail(error);
  return coded !== null && staleCodes.has(coded.code);
}

/** 404: the planned item does not exist (any more) or is not the caller's. */
export function isNotFound(error: unknown): boolean {
  return hasErrorCode(error, 'NOT_FOUND');
}
