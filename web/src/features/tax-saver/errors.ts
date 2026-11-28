import { hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  detailParam,
  errorDetail,
  fieldIssueMessage,
} from '@/shared/finance/domainErrors';
import { formatLocalDate } from '@/shared/formatting/dates';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded Tax Saver answers (422 rules and 409 conflicts) in the interface language. */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  tax_year_locked: 'taxSaver.errors.tax_year_locked',
  tax_year_not_locked: 'taxSaver.errors.tax_year_not_locked',
  unlock_not_confirmed: 'taxSaver.errors.unlock_not_confirmed',
  tax_year_not_supported: 'taxSaver.errors.tax_year_not_supported',
  date_outside_year: 'taxSaver.errors.date_outside_year',
  entry_removed: 'taxSaver.errors.entry_removed',
  transaction_not_usable: 'taxSaver.errors.transaction_not_usable',
  transaction_already_used: 'taxSaver.errors.transaction_already_used',
  currency_not_inr: 'taxSaver.errors.currency_not_inr',
  amount_exceeds_transaction: 'taxSaver.errors.amount_exceeds_transaction',
  proof_not_ready: 'taxSaver.errors.proof_not_ready',
  proof_already_attached: 'taxSaver.errors.proof_already_attached',
  tax_year_empty: 'taxSaver.errors.tax_year_empty',
  tax_pack_no_proofs: 'taxSaver.errors.tax_pack_no_proofs',
  tax_pack_too_large: 'taxSaver.errors.tax_pack_too_large',
  tax_amount_too_large: 'taxSaver.errors.tax_amount_too_large',
  masked_only: 'taxSaver.errors.masked_only',
  contains_secret: 'taxSaver.errors.contains_secret',
};

/** Codes that mean the year or entry moved on elsewhere: reload before the next try. */
const STALE_CODES: ReadonlySet<string> = new Set([
  'tax_year_locked',
  'tax_year_not_locked',
  'entry_removed',
  'proof_already_attached',
]);

const CODED = ['DOMAIN_RULE_VIOLATION', 'CONFLICT', 'VALIDATION_ERROR', 'DUPLICATE'] as const;

/** The reason code of a coded Tax Saver answer, or null. */
export function taxErrorCode(error: unknown): string | null {
  return errorDetail(error, CODED)?.code ?? null;
}

/** A coded Tax Saver answer in the interface language, or null for anything else. */
export function taxRuleMessage(error: unknown, t: Translate, locale: string): string | null {
  const detail = errorDetail(error, CODED);
  if (!detail) return null;
  if (detail.code === 'record_limit_reached') {
    const limit = detailCount(detail.params, 'limit');
    const resource = detailParam(detail.params, 'resource');
    if (limit === null) return t('taxSaver.errors.limitGeneric');
    return resource === 'tax_saver_proofs'
      ? t('taxSaver.errors.record_limit_reached_proofs', { count: limit })
      : t('taxSaver.errors.record_limit_reached', { count: limit });
  }
  if (detail.code === 'date_outside_year') {
    const from = detailParam(detail.params, 'from');
    const to = detailParam(detail.params, 'to');
    if (from && to) {
      return t('taxSaver.errors.date_outside_yearRange', {
        from: formatLocalDate(from, locale),
        to: formatLocalDate(to, locale),
      });
    }
  }
  const key = Object.hasOwn(codeMessages, detail.code) ? codeMessages[detail.code] : undefined;
  return key ? t(key) : null;
}

/**
 * A failed Tax Saver request: coded answers first, then a stale version
 * (the screen reloads and says so), then the generic text for the code.
 */
export function taxErrorMessage(error: unknown, t: Translate, locale: string): string {
  const rule = taxRuleMessage(error, t, locale);
  if (rule) return rule;
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('taxSaver.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('taxSaver.errors.notFound');
  // 410: a generated document (rent receipts, proof pack) expired.
  if (hasErrorCode(error, 'GONE')) return t('taxSaver.errors.expired');
  return describeError(error, t);
}

/** The year or entry changed elsewhere: reload it before the next try. */
export function isStaleTaxError(error: unknown): boolean {
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return true;
  const code = taxErrorCode(error);
  return code !== null && STALE_CODES.has(code);
}

/** Which form field a coded rule belongs to (so it shows beside the field). */
const ruleField: Readonly<Record<string, string>> = {
  date_outside_year: 'date',
  amount_exceeds_transaction: 'amount',
  transaction_not_usable: 'transaction_id',
  transaction_already_used: 'transaction_id',
  currency_not_inr: 'transaction_id',
};

export interface MappedErrors<F extends string> {
  fields: Partial<Record<F, string>>;
  /** Messages that belong to no field, for the form's summary. */
  rest: string[];
}

/**
 * Validation details and field-bound rules of a failed write, by form
 * field. `masked_only` and `contains_secret` are worded for the Tax Saver
 * (PAN, Aadhaar and account numbers are never stored); other codes use the
 * shared field wording. Keys of `fieldMap` are API field names without
 * `body.`.
 */
export function mapTaxFieldErrors<F extends string>(
  error: unknown,
  fieldMap: Readonly<Partial<Record<string, F>>>,
  t: Translate,
  locale: string,
): MappedErrors<F> {
  const fields: Partial<Record<F, string>> = {};
  const rest: string[] = [];
  if (hasErrorCode(error, 'VALIDATION_ERROR') && isApiError(error)) {
    for (const detail of error.details) {
      const apiField = detail.field?.replace(/^body\./, '');
      const field = apiField ? fieldMap[apiField] : undefined;
      const known =
        detail.code === 'masked_only' || detail.code === 'contains_secret'
          ? codeMessages[detail.code]
          : undefined;
      const message = known ? t(known) : fieldIssueMessage(detail, t);
      if (field && fields[field] === undefined) fields[field] = message;
      else rest.push(message);
    }
    if (error.details.length === 0) rest.push(describeError(error, t));
    return { fields, rest };
  }
  const code = taxErrorCode(error);
  const message = taxErrorMessage(error, t, locale);
  const target = code ? ruleField[code] : undefined;
  const field = target ? fieldMap[target] : undefined;
  if (field) fields[field] = message;
  else rest.push(message);
  return { fields, rest };
}
