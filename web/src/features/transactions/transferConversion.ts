import { hasErrorCode } from '@/shared/api/errors';
import { detailParam, domainRuleCode } from '@/shared/finance/domainErrors';
import type { TransferPairReasonCode } from '@/shared/finance/types';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/**
 * Convert to transfer (spec §20B.11): localized reasons a pair matched,
 * reasons a transaction cannot be converted, and the coded errors of the
 * convert / undo endpoints (docs/API.md "Domain rule codes").
 */

export const reasonLabels: Readonly<Record<TransferPairReasonCode, MessageKey>> = {
  same_amount_and_currency: 'transactions.convert.reason.same_amount_and_currency',
  same_date: 'transactions.convert.reason.same_date',
  one_day_apart: 'transactions.convert.reason.one_day_apart',
  within_3_days: 'transactions.convert.reason.within_3_days',
  within_a_week: 'transactions.convert.reason.within_a_week',
  transfer_wording: 'transactions.convert.reason.transfer_wording',
  counterpart_account_named: 'transactions.convert.reason.counterpart_account_named',
  both_imported: 'transactions.convert.reason.both_imported',
  only_candidate: 'transactions.convert.reason.only_candidate',
};

/** The localized reasons a pair matched; the server's English text is the fallback. */
export function pairReasons(
  codes: readonly string[],
  english: readonly string[],
  t: Translate,
): string[] {
  return codes.map((code, index) => {
    const key = (reasonLabels as Readonly<Record<string, MessageKey>>)[code];
    return key ? t(key) : (english[index] ?? code);
  });
}

const ineligibleLabels: Readonly<Record<string, MessageKey>> = {
  voided: 'transactions.convert.ineligible.voided',
  not_posted: 'transactions.convert.ineligible.not_posted',
  already_transfer: 'transactions.convert.ineligible.already_transfer',
  type_not_convertible: 'transactions.convert.ineligible.type_not_convertible',
  wrong_direction: 'transactions.convert.ineligible.wrong_direction',
  group_linked: 'transactions.convert.ineligible.group_linked',
  has_linked_refunds: 'transactions.convert.ineligible.has_linked_refunds',
  subscription_linked: 'transactions.convert.ineligible.subscription_linked',
  goal_linked: 'transactions.convert.ineligible.goal_linked',
  recurring_linked: 'transactions.convert.ineligible.recurring_linked',
  account_inactive: 'transactions.convert.ineligible.account_inactive',
  dates_too_far_apart: 'transactions.convert.ineligible.dates_too_far_apart',
};

const ruleLabels: Readonly<Record<string, MessageKey>> = {
  transfer_pair_currency_mismatch: 'transactions.convert.errors.currency',
  transfer_pair_amount_mismatch: 'transactions.convert.errors.amount',
  same_account: 'transactions.convert.errors.sameAccount',
  transfer_voided: 'transactions.convert.errors.voided',
  transfer_not_converted: 'transactions.convert.errors.notConverted',
  transfer_unconverted: 'transactions.convert.errors.unconverted',
};

/** The reason a pair is ineligible (transfer_pair_ineligible), localized, or null. */
export function ineligibleReason(error: unknown, t: Translate): string | null {
  const rule = domainRuleCode(error);
  if (rule?.code !== 'transfer_pair_ineligible') return null;
  const reason = detailParam(rule.params, 'reason');
  const key = reason ? ineligibleLabels[reason] : undefined;
  return t(key ?? 'transactions.convert.ineligible.generic');
}

/** A localized message for a failed convert, undo or dismiss. */
export function conversionErrorMessage(error: unknown, t: Translate): string {
  const ineligible = ineligibleReason(error, t);
  if (ineligible) return ineligible;
  const rule = domainRuleCode(error);
  const key = rule ? ruleLabels[rule.code] : undefined;
  if (key) return t(key);
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('transactions.convert.errors.changed');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('transactions.convert.errors.notFound');
  return describeError(error, t);
}

/** "88%" from the API's "0.880" (three decimals, 0–1). */
export function formatConfidence(confidence: string, locale: string): string {
  const value = Number(confidence);
  if (!Number.isFinite(value)) return confidence;
  return new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 0 }).format(
    value,
  );
}
