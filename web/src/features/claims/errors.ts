import { hasErrorCode } from '@/shared/api/errors';
import {
  detailCount,
  detailParam,
  errorDetail,
  financeErrorMessage,
} from '@/shared/finance/domainErrors';
import { formatMoney } from '@/shared/formatting/money';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded answers without values. */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  expense_in_claim: 'claims.errors.expense_in_claim',
  not_reimbursable: 'claims.errors.not_reimbursable',
  payer_mismatch: 'claims.errors.payer_mismatch',
  claim_not_draft: 'claims.errors.claim_not_draft',
  claim_empty: 'claims.errors.claim_empty',
  claim_status_invalid: 'claims.errors.claim_status_invalid',
  claim_not_approved: 'claims.errors.claim_not_approved',
  payment_ineligible: 'claims.errors.payment_ineligible',
  payment_currency_mismatch: 'claims.errors.payment_currency_mismatch',
  claim_not_fully_paid: 'claims.errors.claim_not_fully_paid',
  claim_has_payments: 'claims.errors.claim_has_payments',
  claim_has_items: 'claims.errors.claim_has_items',
  claim_part_empty: 'claims.errors.claim_part_empty',
  claim_pack_too_large: 'claims.errors.claim_pack_too_large',
  claim_too_many_items: 'claims.errors.claim_too_many_items',
  claim_nothing_to_add: 'claims.errors.claim_nothing_to_add',
  claim_payment_locked: 'claims.errors.claim_payment_locked',
  payer_archived: 'claims.errors.payer_archived',
  payer_exists: 'claims.errors.payer_exists',
};

/** Codes that mean the claim moved on elsewhere: reload it. */
const STALE_CODES: ReadonlySet<string> = new Set([
  'claim_status_invalid',
  'claim_not_draft',
  'claim_payment_locked',
]);

function money(amount: string | null, currency: string | null, locale: string): string | null {
  if (!amount || !currency) return null;
  try {
    return formatMoney(amount, currency, locale);
  } catch {
    return `${amount} ${currency}`;
  }
}

/** True when the claim should be reloaded (stale version or status). */
export function isStaleClaimError(error: unknown): boolean {
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return true;
  const code = errorDetail(error)?.code;
  return code ? STALE_CODES.has(code) : false;
}

/** A localized sentence for a failed claims request. */
export function claimsErrorMessage(error: unknown, t: Translate, locale: string): string {
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('claims.errors.conflict');
  if (hasErrorCode(error, 'GONE')) return t('claims.errors.gone');
  const detail = errorDetail(error);
  if (detail) {
    const { code, params } = detail;
    switch (code) {
      case 'fx_rate_required': {
        const currency = detailParam(params, 'currency');
        return currency
          ? t('claims.errors.fx_rate_required', { currency })
          : t('claims.errors.fx_rate_required_generic');
      }
      case 'approved_above_claimed': {
        const amount = money(detailParam(params, 'max'), detailParam(params, 'currency'), locale);
        return amount
          ? t('claims.errors.approved_above_claimed', { amount })
          : t('claims.errors.approved_above_claimed_generic');
      }
      case 'claim_overpaid': {
        const amount = money(
          detailParam(params, 'outstanding'),
          detailParam(params, 'currency'),
          locale,
        );
        return amount
          ? t('claims.errors.claim_overpaid', { amount })
          : t('claims.errors.claim_overpaid_generic');
      }
      case 'record_limit_reached': {
        const limit = detailCount(params, 'limit');
        if (detailParam(params, 'resource') === 'claims' && limit !== null) {
          return t('claims.errors.record_limit_reached', { count: limit });
        }
        break;
      }
      default: {
        const key = codeMessages[code];
        if (key) return t(key);
      }
    }
  }
  return financeErrorMessage(error, t, locale);
}
