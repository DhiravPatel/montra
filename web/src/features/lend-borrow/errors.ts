import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { exponentFor } from '@/shared/currency/api';
import { detailCount, detailParam, errorDetail } from '@/shared/finance/domainErrors';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { minorToDecimal } from '@/shared/formatting/decimal';
import { formatMoney } from '@/shared/formatting/money';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded answers (422 rules and 409 conflicts) without values. */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  terms_need_acceptance: 'lendBorrow.errors.terms_need_acceptance',
  change_below_repaid: 'lendBorrow.errors.change_below_repaid',
  iou_read_only: 'lendBorrow.errors.iou_read_only',
  reminders_muted: 'lendBorrow.errors.reminders_muted',
  iou_not_shared: 'lendBorrow.errors.iou_not_shared',
  edit_pending_directly: 'lendBorrow.errors.edit_pending_directly',
  date_before_given: 'lendBorrow.errors.date_before_given',
  no_balance_to_move: 'lendBorrow.errors.no_balance_to_move',
  settlement_converted_to_iou: 'lendBorrow.errors.settlement_converted_to_iou',
  account_inactive: 'lendBorrow.errors.account_inactive',
  location_metadata: 'lendBorrow.errors.location_metadata',
  iou_not_open: 'lendBorrow.errors.iou_not_open',
  iou_not_pending: 'lendBorrow.errors.iou_not_pending',
  iou_not_draft: 'lendBorrow.errors.iou_not_draft',
  iou_not_confirmed: 'lendBorrow.errors.iou_not_confirmed',
  proposal_pending: 'lendBorrow.errors.proposal_pending',
  proposal_not_pending: 'lendBorrow.errors.proposal_not_pending',
  repayment_not_reported: 'lendBorrow.errors.repayment_not_reported',
  repayment_not_confirmed: 'lendBorrow.errors.repayment_not_confirmed',
  repayment_rejected: 'lendBorrow.errors.repayment_rejected',
  account_already_linked: 'lendBorrow.errors.account_already_linked',
  conversion_pending: 'lendBorrow.errors.conversion_pending',
  group_balance_changed: 'lendBorrow.errors.group_balance_changed',
  group_archived: 'lendBorrow.errors.group_archived',
  nothing_remaining: 'lendBorrow.errors.nothing_remaining',
  item_loan_closed: 'lendBorrow.errors.item_loan_closed',
  item_loan_acknowledged: 'lendBorrow.errors.item_loan_acknowledged',
  owned_item_not_available: 'lendBorrow.errors.owned_item_not_available',
  item_loan_not_shared: 'lendBorrow.errors.item_loan_not_shared',
  transaction_already_linked: 'lendBorrow.errors.transaction_already_linked',
  no_declined_transfer: 'lendBorrow.errors.no_declined_transfer',
  iou_not_declined: 'lendBorrow.errors.iou_not_declined',
};

/** Why an existing transaction cannot be linked (params.reason of lending_link_ineligible). */
const linkReasons: Readonly<Record<string, MessageKey>> = {
  voided: 'lendBorrow.errors.linkReason.voided',
  not_posted: 'lendBorrow.errors.linkReason.not_posted',
  already_transfer: 'lendBorrow.errors.linkReason.already_transfer',
  type_not_convertible: 'lendBorrow.errors.linkReason.wrong_type',
  wrong_direction: 'lendBorrow.errors.linkReason.wrong_type',
  group_linked: 'lendBorrow.errors.linkReason.group_linked',
  has_linked_refunds: 'lendBorrow.errors.linkReason.has_linked_refunds',
  subscription_linked: 'lendBorrow.errors.linkReason.subscription_linked',
  goal_linked: 'lendBorrow.errors.linkReason.goal_linked',
  recurring_linked: 'lendBorrow.errors.linkReason.recurring_linked',
  account_inactive: 'lendBorrow.errors.linkReason.account_inactive',
  linked_elsewhere: 'lendBorrow.errors.linkReason.linked_elsewhere',
};

/** Codes that mean the record moved on elsewhere: reload it. */
const STALE_CODES: ReadonlySet<string> = new Set([
  'iou_not_open',
  'iou_not_pending',
  'iou_not_draft',
  'proposal_not_pending',
  'repayment_not_reported',
  'item_loan_closed',
  'item_loan_acknowledged',
  'iou_read_only',
  'terms_need_acceptance',
  'no_declined_transfer',
  'iou_not_declined',
]);

function minorMoney(minor: string | null, currency: string | null, locale: string): string | null {
  if (!minor || !currency || !/^-?\d+$/.test(minor)) return null;
  try {
    return formatMoney(
      minorToDecimal(Number(minor), exponentFor(undefined, currency)),
      currency,
      locale,
    );
  } catch {
    return null;
  }
}

/** The reason code of a coded Lend & Borrow answer, or null. */
export function lendBorrowCode(error: unknown): string | null {
  return (
    errorDetail(error, ['DOMAIN_RULE_VIOLATION', 'CONFLICT', 'VALIDATION_ERROR'])?.code ?? null
  );
}

/**
 * Coded Lend & Borrow answers in the interface language (with their values:
 * the remaining amount, the group balance, when the next reminder may go).
 * Null for anything else.
 */
export function lendBorrowRuleMessage(error: unknown, t: Translate, locale: string): string | null {
  const detail = errorDetail(error, ['DOMAIN_RULE_VIOLATION', 'CONFLICT', 'VALIDATION_ERROR']);
  if (!detail) return null;
  const { code, params } = detail;
  switch (code) {
    case 'repayment_exceeds_remaining': {
      const amount = minorMoney(
        detailParam(params, 'remaining_minor'),
        detailParam(params, 'currency'),
        locale,
      );
      return amount
        ? t('lendBorrow.errors.repayment_exceeds_remaining', { amount })
        : t('lendBorrow.errors.repayment_exceeds_remaining_generic');
    }
    case 'amount_exceeds_group_balance': {
      const amount = minorMoney(
        detailParam(params, 'max_minor'),
        detailParam(params, 'currency'),
        locale,
      );
      return amount
        ? t('lendBorrow.errors.amount_exceeds_group_balance', { amount })
        : t('lendBorrow.errors.amount_exceeds_group_balance_generic');
    }
    case 'reminder_too_soon': {
      const next = parseTimestamp(detailParam(params, 'next_allowed_at'));
      return next
        ? t('lendBorrow.errors.reminder_too_soon', { date: formatDateTime(next, locale) })
        : t('lendBorrow.errors.reminder_too_soon_generic');
    }
    case 'lending_link_ineligible': {
      const reason = detailParam(params, 'reason');
      const key = reason && Object.hasOwn(linkReasons, reason) ? linkReasons[reason] : undefined;
      if (key === 'lendBorrow.errors.linkReason.wrong_type') {
        return detailParam(params, 'direction') === 'outflow'
          ? t('lendBorrow.errors.linkReason.wantExpense')
          : t('lendBorrow.errors.linkReason.wantIncome');
      }
      return t('lendBorrow.errors.lending_link_ineligible', {
        reason: key ? t(key) : t('lendBorrow.errors.linkReason.other'),
      });
    }
    case 'lending_link_amount_mismatch': {
      const amount = detailParam(params, 'amount');
      const currency = detailParam(params, 'currency');
      let shown: string | null = null;
      if (amount && currency) {
        try {
          shown = formatMoney(amount, currency, locale);
        } catch {
          shown = null;
        }
      }
      return shown
        ? t('lendBorrow.errors.lending_link_amount_mismatch', { amount: shown })
        : t('lendBorrow.errors.lending_link_amount_mismatch_generic');
    }
    case 'record_limit_reached': {
      const limit = detailCount(params, 'limit');
      const things = detailParam(params, 'resource') === 'item_loans';
      if (limit === null) return t('lendBorrow.errors.limitGeneric');
      return things
        ? t('lendBorrow.errors.itemLimit', { count: limit })
        : t('lendBorrow.errors.iouLimit', { count: limit });
    }
    default: {
      const key = codeMessages[code];
      return key ? t(key) : null;
    }
  }
}

/**
 * A failed Lend & Borrow write: coded answers first, then a stale version
 * (the screen reloads the record), then the generic text for the error code.
 */
export function lendBorrowErrorMessage(error: unknown, t: Translate, locale: string): string {
  const rule = lendBorrowRuleMessage(error, t, locale);
  if (rule) return rule;
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('lendBorrow.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('lendBorrow.errors.notFound');
  return describeError(error, t);
}

/** The record changed elsewhere: reload it. */
export function isStaleError(error: unknown): boolean {
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return true;
  const code = lendBorrowCode(error);
  return code !== null && STALE_CODES.has(code);
}

/** A photo the server refused because it still carries a location. */
export function isLocationRefusal(error: unknown): boolean {
  return isApiError(error) && error.details.some((detail) => detail.code === 'location_metadata');
}
