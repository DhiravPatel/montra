import { loanRuleMessage } from '@/features/loans/errors';
import { hasErrorCode } from '@/shared/api/errors';
import { detailCount, detailParam, errorDetail } from '@/shared/finance/domainErrors';
import { formatLocalDate } from '@/shared/formatting/dates';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded Credit Card answers (422 rules, 409 conflicts and field codes) in the interface language. */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  card_account_not_credit_card: 'creditCards.errors.card_account_not_credit_card',
  card_account_inactive: 'creditCards.errors.card_account_inactive',
  card_cycle_days_missing: 'creditCards.errors.card_cycle_days_missing',
  card_archived: 'creditCards.errors.card_archived',
  card_min_due_rule_incomplete: 'creditCards.errors.card_min_due_rule_incomplete',
  card_not_statement_date: 'creditCards.errors.card_not_statement_date',
  card_statement_in_future: 'creditCards.errors.card_statement_in_future',
  card_minimum_above_amount: 'creditCards.errors.card_minimum_above_amount',
  card_due_date_invalid: 'creditCards.errors.card_due_date_invalid',
  card_statement_exists: 'creditCards.errors.card_statement_exists',
  card_statement_voided: 'creditCards.errors.card_statement_voided',
  card_fee_not_spend: 'creditCards.errors.card_fee_not_spend',
  card_fee_exists: 'creditCards.errors.card_fee_exists',
  card_emi_not_purchase: 'creditCards.errors.card_emi_not_purchase',
  card_emi_exists: 'creditCards.errors.card_emi_exists',
  card_emi_rate_not_allowed: 'creditCards.errors.card_emi_rate_not_allowed',
  card_emi_tenure_too_long: 'creditCards.errors.card_emi_tenure_too_long_generic',
  card_emi_first_due_invalid: 'creditCards.errors.card_emi_first_due_invalid_generic',
  card_emi_loan_limit: 'creditCards.errors.card_emi_loan_limit_generic',
  card_emi_terms_invalid: 'creditCards.errors.card_emi_terms_invalid',
  masked_only: 'creditCards.errors.masked_only',
  contains_secret: 'creditCards.errors.contains_secret',
};

/** Codes that mean the card moved on elsewhere: reload it. */
const STALE_CODES: ReadonlySet<string> = new Set([
  'card_archived',
  'card_statement_exists',
  'card_statement_voided',
  'card_fee_exists',
  'card_emi_exists',
]);

const CODED = ['DOMAIN_RULE_VIOLATION', 'CONFLICT', 'VALIDATION_ERROR', 'DUPLICATE'] as const;

/** The Loans fields a card EMI sends, named as the EMI form names them. */
const emiFieldLabel: Readonly<Record<string, MessageKey>> = {
  tenure_months: 'creditCards.emi.tenure',
  annual_rate: 'creditCards.emi.rate',
  processing_fee: 'creditCards.emi.processingFee',
  gst: 'creditCards.emi.gst',
  first_due_on: 'creditCards.emi.firstDue',
};

/** The card EMI answers that carry a figure or a date (params from the API). */
function emiRuleMessage(
  code: string,
  params: unknown,
  t: Translate,
  locale: string,
): string | null {
  switch (code) {
    case 'card_emi_tenure_too_long': {
      const max = detailCount(params, 'max');
      return max === null ? null : t('creditCards.errors.card_emi_tenure_too_long', { max });
    }
    case 'card_emi_first_due_invalid': {
      const purchase = detailParam(params, 'purchase_on');
      return purchase
        ? t('creditCards.errors.card_emi_first_due_invalid', {
            date: formatLocalDate(purchase, locale),
          })
        : null;
    }
    case 'card_emi_loan_limit': {
      const limit = detailCount(params, 'limit');
      return limit === null ? null : t('creditCards.errors.card_emi_loan_limit', { count: limit });
    }
    case 'card_emi_terms_invalid': {
      const field = detailParam(params, 'field') ?? '';
      const label = Object.hasOwn(emiFieldLabel, field) ? emiFieldLabel[field] : undefined;
      return label
        ? t('creditCards.errors.card_emi_terms_invalid_field', { field: t(label) })
        : null;
    }
    default:
      return null;
  }
}

/** The reason code of a coded Credit Card answer, or null. */
export function cardErrorCode(error: unknown): string | null {
  return errorDetail(error, CODED)?.code ?? null;
}

/** A coded Credit Card answer in the interface language, or null for anything else. */
export function cardRuleMessage(error: unknown, t: Translate, locale: string): string | null {
  const detail = errorDetail(error, CODED);
  if (!detail) return null;
  if (detail.code === 'record_limit_reached') {
    const limit = detailCount(detail.params, 'limit');
    return limit === null
      ? t('creditCards.errors.limitGeneric')
      : t('creditCards.errors.record_limit_reached', { count: limit });
  }
  if (detail.code === 'card_not_statement_date') {
    // "nearest" is "YYYY-MM-DD,YYYY-MM-DD": the statement dates around the one entered.
    const near = (detailParam(detail.params, 'nearest') ?? '').split(',');
    const [before, after] = near;
    if (before && after) {
      return t('creditCards.errors.card_not_statement_date_near', {
        before: formatLocalDate(before, locale),
        after: formatLocalDate(after, locale),
      });
    }
  }
  const emi = emiRuleMessage(detail.code, detail.params, t, locale);
  if (emi) return emi;
  const key = Object.hasOwn(codeMessages, detail.code) ? codeMessages[detail.code] : undefined;
  // A card EMI is a loan: Loans' own rule codes (balance_too_large, …) come through unchanged.
  return key ? t(key) : loanRuleMessage(error, t);
}

/**
 * A failed Credit Card request: coded answers first, then a stale version
 * (the screen reloads the card and says so), then the generic text.
 */
export function cardErrorMessage(error: unknown, t: Translate, locale: string): string {
  const rule = cardRuleMessage(error, t, locale);
  if (rule) return rule;
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('creditCards.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'FEATURE_NOT_CONFIGURED')) return t('creditCards.errors.emiUnavailable');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('creditCards.errors.notFound');
  return describeError(error, t);
}

/** The card changed elsewhere: reload it before the next try. */
export function isStaleCardError(error: unknown): boolean {
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return true;
  const code = cardErrorCode(error);
  return code !== null && STALE_CODES.has(code);
}
