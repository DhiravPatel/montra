import { hasErrorCode } from '@/shared/api/errors';
import {
  detailParam,
  domainRuleCode,
  domainRuleMessage,
  errorDetail,
} from '@/shared/finance/domainErrors';
import { formatMoney } from '@/shared/formatting/money';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** DOMAIN_RULE_VIOLATION codes of the Cash Drawer endpoints (docs/API.md). */
const ruleMessages: Readonly<Record<string, MessageKey>> = {
  not_cash_account: 'cashDrawer.errors.not_cash_account',
  count_not_open: 'cashDrawer.errors.count_not_open',
  envelope_archived: 'cashDrawer.errors.envelope_archived',
  envelope_limit: 'cashDrawer.errors.envelope_limit',
  atm_currency_mismatch: 'cashDrawer.errors.atm_currency_mismatch',
  account_inactive: 'cashDrawer.errors.account_inactive',
  transaction_not_active: 'cashDrawer.errors.transaction_not_active',
};

function money(amount: string | null, currency: string | null, locale: string): string {
  if (!amount || !currency) return amount ?? '';
  try {
    return formatMoney(amount, currency, locale);
  } catch {
    return `${amount} ${currency}`;
  }
}

/**
 * A localized message for a failed Cash Drawer request: coded rules first
 * (amounts quoted from the server), then conflicts, then generic text.
 */
export function cashDrawerErrorMessage(error: unknown, t: Translate, locale: string): string {
  const rule = domainRuleCode(error);
  if (rule) {
    const p = (key: string) => detailParam(rule.params, key);
    switch (rule.code) {
      case 'envelope_sum_mismatch':
        return t('cashDrawer.errors.envelope_sum_mismatch', {
          total: money(p('total'), p('currency'), locale),
          balance: money(p('balance'), p('currency'), locale),
        });
      case 'envelope_insufficient':
        return t('cashDrawer.errors.envelope_insufficient', {
          available: money(p('available'), p('currency'), locale),
        });
      case 'envelope_would_go_negative':
        return t('cashDrawer.errors.envelope_would_go_negative', {
          available: money(p('available'), p('currency'), locale),
          shortfall: money(p('shortfall'), p('currency'), locale),
        });
    }
    const key = ruleMessages[rule.code];
    if (key) return t(key);
    return domainRuleMessage(error, t, locale) ?? describeError(error, t);
  }
  const conflict = errorDetail(error, ['CONFLICT']);
  if (conflict?.code === 'envelope_balance_changed')
    return t('cashDrawer.errors.envelope_balance_changed');
  if (conflict?.code === 'envelope_name_taken') return t('cashDrawer.errors.envelope_name_taken');
  if (conflict?.code === 'envelope_category_taken')
    return t('cashDrawer.errors.envelope_category_taken');
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('cashDrawer.errors.changed');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('cashDrawer.errors.notFound');
  return describeError(error, t);
}

/** The shortfall details of an envelope_would_go_negative answer, or null. */
export function negativeWarning(error: unknown): { available: string; shortfall: string } | null {
  const rule = domainRuleCode(error);
  if (rule?.code !== 'envelope_would_go_negative') return null;
  const available = detailParam(rule.params, 'available');
  const shortfall = detailParam(rule.params, 'shortfall');
  return available && shortfall ? { available, shortfall } : null;
}
