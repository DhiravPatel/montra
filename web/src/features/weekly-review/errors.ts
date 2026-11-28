import { hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  errorDetail,
  fieldIssueMessage,
  financeErrorMessage,
  isStaleRecordError,
} from '@/shared/finance/domainErrors';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/**
 * Coded Weekly Review answers (409 CONFLICT detail codes and coded
 * VALIDATION_ERROR details), in the interface language.
 */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  review_week_changed: 'weeklyReview.errors.review_week_changed',
  week_already_reviewed: 'weeklyReview.errors.week_already_reviewed',
  task_nothing_to_do: 'weeklyReview.errors.task_nothing_to_do',
  contains_secret: 'weeklyReview.errors.contains_secret',
  too_long: 'weeklyReview.errors.too_long',
};

/** The week changed under the screen (rolled over, or a new week start): reload. */
export function isStaleWeek(error: unknown): boolean {
  const coded = isApiError(error) ? errorDetail(error) : null;
  return coded?.code === 'review_week_changed' || coded?.code === 'week_already_reviewed';
}

/** A failed Weekly Review request in the interface language. */
export function reviewErrorMessage(error: unknown, t: Translate, locale: string): string {
  if (isApiError(error)) {
    const coded =
      errorDetail(error) ??
      (() => {
        const detail = error.details.find((item) => item.code);
        return detail?.code ? { code: detail.code, params: detail.params ?? {} } : null;
      })();
    const key = coded ? codeMessages[coded.code] : undefined;
    if (key) return t(key);
    if (hasErrorCode(error, 'NOT_FOUND')) return t('weeklyReview.errors.notFound');
  }
  if (isStaleRecordError(error)) return t('weeklyReview.errors.changedElsewhere');
  return financeErrorMessage(error, t, locale);
}

/** The note field's error from a VALIDATION_ERROR answer, if any. */
export function noteFieldError(error: unknown, t: Translate): string | undefined {
  if (!isApiError(error)) return undefined;
  const detail = error.details.find((item) => (item.field ?? '').endsWith('note'));
  if (!detail) return undefined;
  const key = detail.code ? codeMessages[detail.code] : undefined;
  return key ? t(key) : fieldIssueMessage(detail, t);
}
