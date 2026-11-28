import { hasErrorCode } from '@/shared/api/errors';
import { detailCount, errorDetail } from '@/shared/finance/domainErrors';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded Loans answers (422 rules and 409 conflicts) in the interface language. */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  emi_below_interest: 'loans.errors.emi_below_interest',
  tenure_limit_exceeded: 'loans.errors.tenure_limit_exceeded',
  prepayment_exceeds_balance: 'loans.errors.prepayment_exceeds_balance',
  event_after_loan_end: 'loans.errors.event_after_loan_end',
  before_first_installment: 'loans.errors.before_first_installment',
  moratorium_past_end: 'loans.errors.moratorium_past_end',
  events_overlap: 'loans.errors.events_overlap',
  balance_too_large: 'loans.errors.balance_too_large',
  lender_row_invalid: 'loans.errors.lender_row_invalid',
  event_not_supported: 'loans.errors.event_not_supported',
  loan_closed: 'loans.errors.loan_closed',
  loan_archived: 'loans.errors.loan_archived',
  account_not_liability: 'loans.errors.account_not_liability',
  currency_mismatch: 'loans.errors.currency_mismatch',
  linked_installments_removed: 'loans.errors.linked_installments_removed',
  installment_not_payable: 'loans.errors.installment_not_payable',
  link_exceeds_transaction: 'loans.errors.link_exceeds_transaction',
  transaction_not_eligible: 'loans.errors.transaction_not_eligible',
  event_not_planned: 'loans.errors.event_not_planned',
  event_already_voided: 'loans.errors.event_already_voided',
  installment_already_covered: 'loans.errors.installment_already_covered',
  installment_link_exists: 'loans.errors.installment_link_exists',
  masked_only: 'loans.errors.masked_only',
  contains_secret: 'loans.errors.contains_secret',
};

/** Codes that mean the loan moved on elsewhere: reload it. */
const STALE_CODES: ReadonlySet<string> = new Set([
  'loan_closed',
  'loan_archived',
  'event_not_planned',
  'event_already_voided',
  'installment_already_covered',
  'installment_link_exists',
]);

const CODED = ['DOMAIN_RULE_VIOLATION', 'CONFLICT', 'VALIDATION_ERROR', 'DUPLICATE'] as const;

/** The reason code of a coded Loans answer, or null. */
export function loanErrorCode(error: unknown): string | null {
  return errorDetail(error, CODED)?.code ?? null;
}

/** A coded Loans answer in the interface language, or null for anything else. */
export function loanRuleMessage(error: unknown, t: Translate): string | null {
  const detail = errorDetail(error, CODED);
  if (!detail) return null;
  if (detail.code === 'record_limit_reached') {
    const limit = detailCount(detail.params, 'limit');
    return limit === null
      ? t('loans.errors.limitGeneric')
      : t('loans.errors.record_limit_reached', { count: limit });
  }
  const key = Object.hasOwn(codeMessages, detail.code) ? codeMessages[detail.code] : undefined;
  return key ? t(key) : null;
}

/**
 * A failed Loans request: coded answers first, then a stale version (the
 * screen reloads the loan and says so), then the generic text for the code.
 */
export function loanErrorMessage(error: unknown, t: Translate): string {
  const rule = loanRuleMessage(error, t);
  if (rule) return rule;
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('loans.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('loans.errors.notFound');
  return describeError(error, t);
}

/** The loan changed elsewhere: reload it before the next try. */
export function isStaleLoanError(error: unknown): boolean {
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return true;
  const code = loanErrorCode(error);
  return code !== null && STALE_CODES.has(code);
}
