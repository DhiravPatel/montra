import { hasErrorCode } from '@/shared/api/errors';
import { detailParam, errorDetail } from '@/shared/finance/domainErrors';
import { describeError } from '@/shared/i18n/describeError';
import type { Translate } from '@/shared/i18n/types';

/**
 * The day a recap opens when the server answered 422
 * `recap_not_available` (a period that has not opened yet), else null.
 */
export function recapOpensOn(error: unknown): string | null {
  const detail = errorDetail(error, ['DOMAIN_RULE_VIOLATION']);
  if (detail?.code !== 'recap_not_available') return null;
  return detailParam(detail.params, 'available_from') ?? '';
}

/** A period key the server does not understand (422 on the path) or does not know. */
export function isUnknownPeriod(error: unknown): boolean {
  return hasErrorCode(error, 'VALIDATION_ERROR') || hasErrorCode(error, 'NOT_FOUND');
}

/** A failed settings save: a stale version reloads and says so. */
export function settingsErrorMessage(error: unknown, t: Translate): string {
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('yearInReview.settings.changedElsewhere');
  return describeError(error, t);
}
