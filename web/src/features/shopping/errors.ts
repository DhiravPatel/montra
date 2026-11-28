import { hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  detailParam,
  financeErrorMessage,
  isStaleRecordError,
} from '@/shared/finance/domainErrors';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/**
 * Coded Shopping Lists answers in the interface language. The server's
 * English text is shown only for a code this map does not know.
 */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  list_not_open: 'shopping.errors.list_not_open',
  list_owner_only: 'shopping.errors.list_owner_only',
  member_must_be_friend: 'shopping.errors.member_must_be_friend',
  owner_cannot_leave: 'shopping.errors.owner_cannot_leave',
  invalid_status_transition: 'shopping.errors.invalid_status_transition',
  purchase_recorded: 'shopping.errors.purchase_recorded',
  purchase_already_recorded: 'shopping.errors.purchase_already_recorded',
  purchase_already_linked: 'shopping.errors.purchase_already_linked',
  transaction_mismatch: 'shopping.errors.transaction_mismatch',
  transaction_voided: 'shopping.errors.transaction_voided',
  list_not_group_shared: 'shopping.errors.list_not_group_shared',
  already_carried_over: 'shopping.errors.already_carried_over',
  list_not_done: 'shopping.errors.list_not_done',
  not_a_usuals_list: 'shopping.errors.not_a_usuals_list',
  currency_locked: 'shopping.errors.currency_locked',
  not_your_product: 'shopping.errors.not_your_product',
  price_already_added: 'shopping.errors.price_already_added',
  fuel_fill_required: 'shopping.errors.fuel_fill_required',
  product_archived: 'shopping.errors.product_archived',
  price_book_unavailable: 'shopping.errors.price_book_unavailable',
};

/** The first coded detail of an error (domain rules, conflicts and field codes). */
function codedDetail(error: unknown): { code: string; params: unknown } | null {
  if (!isApiError(error)) return null;
  const detail = error.details.find((item) => item.code);
  return detail?.code ? { code: detail.code, params: detail.params ?? {} } : null;
}

/** A failed Shopping Lists request in the interface language. */
export function shoppingErrorMessage(error: unknown, t: Translate, locale: string): string {
  if (hasErrorCode(error, 'NOT_FOUND')) return t('shopping.errors.notFound');
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('shopping.errors.changedElsewhere');
  const coded = codedDetail(error);
  if (coded?.code === 'record_limit_reached') {
    const limit = detailCount(coded.params, 'limit') ?? 0;
    return detailParam(coded.params, 'resource') === 'shopping_list_items'
      ? t('shopping.errors.record_limit_items', { limit })
      : t('shopping.errors.record_limit_reached', { limit });
  }
  const key = coded ? codeMessages[coded.code] : undefined;
  if (key) return t(key);
  if (isStaleRecordError(error)) return t('shopping.errors.changedElsewhere');
  return financeErrorMessage(error, t, locale);
}

/** Whether the list is gone for this person (deleted, or no longer shared with them). */
export function isListGone(error: unknown): boolean {
  return hasErrorCode(error, 'NOT_FOUND');
}
