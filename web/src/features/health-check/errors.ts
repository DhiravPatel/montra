import { hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  errorDetail,
  fieldIssueMessage,
  financeErrorMessage,
  isStaleRecordError,
} from '@/shared/finance/domainErrors';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/**
 * Coded Money Health Check answers (422 DOMAIN_RULE_VIOLATION, 409
 * CONFLICT and coded VALIDATION_ERROR details), in the interface language.
 * The server's English text is never shown for a code this map knows.
 */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  threshold_order: 'healthCheck.errors.threshold_order',
  threshold_out_of_range: 'healthCheck.errors.threshold_out_of_range',
  cover_required_invalid: 'healthCheck.errors.cover_required_invalid',
  liability_not_liquid: 'healthCheck.errors.liability_not_liquid',
  health_snapshot_saved_today: 'healthCheck.errors.health_snapshot_saved_today',
};

function coded(error: unknown): string | null {
  if (!isApiError(error)) return null;
  const detail = errorDetail(error) ?? error.details.find((item) => item.code) ?? null;
  return detail?.code ?? null;
}

/** A failed health check request in the interface language. */
export function healthErrorMessage(error: unknown, t: Translate, locale: string): string {
  const code = coded(error);
  const key = code ? codeMessages[code] : undefined;
  if (key) return t(key);
  if (hasErrorCode(error, 'NOT_FOUND')) return t('healthCheck.errors.notFound');
  if (isStaleRecordError(error)) return t('healthCheck.errors.changedElsewhere');
  return financeErrorMessage(error, t, locale);
}

/** Field errors by field without `body.` (health check codes in its own words). */
export function healthFieldErrors(error: unknown, t: Translate): Record<string, string> {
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

/** 409 health_snapshot_saved_today: a snapshot was already saved today. */
export function isSavedToday(error: unknown): boolean {
  return coded(error) === 'health_snapshot_saved_today';
}
