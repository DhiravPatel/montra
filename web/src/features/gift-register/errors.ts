import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { detailCount, detailParam, errorDetail } from '@/shared/finance/domainErrors';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded Gift Register answers (422 rules and 409 conflicts) without values. */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  family_has_gifts: 'gifts.errors.family_has_gifts',
  event_has_gifts: 'gifts.errors.event_has_gifts',
  co_editor_exists: 'gifts.errors.co_editor_exists',
  co_editor_must_be_friend: 'gifts.errors.co_editor_must_be_friend',
  co_editor_invitation_pending: 'gifts.errors.co_editor_invitation_pending',
  invitation_not_pending: 'gifts.errors.invitation_not_pending',
  gift_voided: 'gifts.errors.gift_voided',
  gift_not_voided: 'gifts.errors.gift_not_voided',
  owner_cannot_leave: 'gifts.errors.owner_cannot_leave',
  event_is_ours: 'gifts.errors.event_is_ours',
  event_not_ours: 'gifts.errors.event_not_ours',
  count_deposited: 'gifts.errors.count_deposited',
  count_first: 'gifts.errors.count_first',
  nothing_to_deposit: 'gifts.errors.nothing_to_deposit',
  gift_transaction_type: 'gifts.errors.gift_transaction_type',
  gift_currency_mismatch: 'gifts.errors.gift_currency_mismatch',
  transaction_already_linked: 'gifts.errors.transaction_already_linked',
  pdf_too_large: 'gifts.errors.pdf_too_large',
  account_inactive: 'gifts.errors.account_inactive',
  location_metadata: 'gifts.errors.location_metadata',
};

export function isLocationRefusal(error: unknown): boolean {
  return isApiError(error) && error.details.some((detail) => detail.code === 'location_metadata');
}

/** The first field problem's message from the server (validation errors), or null. */
function fieldMessage(error: unknown): string | null {
  if (!hasErrorCode(error, 'VALIDATION_ERROR')) return null;
  const detail = error.details.find((item) => item.message);
  return detail?.message ?? null;
}

/**
 * A failed Gift Register write in the interface language: coded answers
 * first, then a stale version, then the generic text for the error code.
 */
export function giftErrorMessage(error: unknown, t: Translate): string {
  const detail = errorDetail(error, ['DOMAIN_RULE_VIOLATION', 'CONFLICT', 'VALIDATION_ERROR']);
  if (detail) {
    switch (detail.code) {
      case 'envelope_number_taken': {
        const n = detailParam(detail.params, 'envelope_number');
        return n
          ? t('gifts.errors.envelope_number_taken', { number: n })
          : t('gifts.errors.envelope_number_taken_generic');
      }
      case 'deposit_total_mismatch':
        return t('gifts.errors.deposit_total_mismatch');
      case 'record_limit_reached': {
        const limit = detailCount(detail.params, 'limit');
        return limit === null
          ? t('gifts.errors.limitGeneric')
          : t('gifts.errors.limit', { count: limit });
      }
      default: {
        const key = codeMessages[detail.code];
        if (key) return t(key);
      }
    }
  }
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('gifts.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('gifts.errors.notFound');
  return fieldMessage(error) ?? describeError(error, t);
}
