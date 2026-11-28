import { describe, expect, it } from 'vitest';
import { ApiError, type ApiErrorCode } from '@/shared/api/errors';
import { createTranslator } from '@/shared/i18n/translate';
import { isStaleTaxError, mapTaxFieldErrors, taxErrorMessage } from './errors';

/**
 * Every reason code the Tax Saver API answers with
 * (backend/internal/taxsaver/*.go), with the status code it comes with.
 */
const RULES: readonly [ApiErrorCode, string, Record<string, string>?][] = [
  ['DOMAIN_RULE_VIOLATION', 'tax_year_locked'],
  ['DOMAIN_RULE_VIOLATION', 'tax_year_not_supported'],
  ['DOMAIN_RULE_VIOLATION', 'tax_year_not_locked'],
  ['DOMAIN_RULE_VIOLATION', 'unlock_not_confirmed'],
  ['DOMAIN_RULE_VIOLATION', 'date_outside_year', { from: '2026-04-01', to: '2027-03-31' }],
  ['DOMAIN_RULE_VIOLATION', 'entry_removed'],
  ['DOMAIN_RULE_VIOLATION', 'transaction_not_usable', { reason: 'direction' }],
  ['CONFLICT', 'transaction_already_used'],
  ['DOMAIN_RULE_VIOLATION', 'currency_not_inr', { currency: 'USD' }],
  ['DOMAIN_RULE_VIOLATION', 'amount_exceeds_transaction'],
  ['DOMAIN_RULE_VIOLATION', 'proof_not_ready', { status: 'pending' }],
  ['CONFLICT', 'proof_already_attached'],
  [
    'DOMAIN_RULE_VIOLATION',
    'record_limit_reached',
    { resource: 'tax_saver_entries', limit: '2000' },
  ],
  ['DOMAIN_RULE_VIOLATION', 'record_limit_reached', { resource: 'tax_saver_proofs', limit: '10' }],
  ['DOMAIN_RULE_VIOLATION', 'tax_year_empty'],
  ['DOMAIN_RULE_VIOLATION', 'tax_pack_no_proofs'],
  ['DOMAIN_RULE_VIOLATION', 'tax_pack_too_large'],
  ['DOMAIN_RULE_VIOLATION', 'tax_amount_too_large'],
];

function coded(code: ApiErrorCode, reason?: string, params?: Record<string, string>) {
  return new ApiError({
    status: code === 'CONFLICT' ? 409 : 422,
    code,
    message: 'English server text',
    details: reason ? [{ message: 'English server text', code: reason, params }] : [],
  });
}

const languages = [
  ['en', createTranslator('en', 'en-IN')],
  ['hi', createTranslator('hi', 'hi-IN')],
] as const;

describe('Tax Saver error messages', () => {
  const generic = createTranslator('en', 'en-IN')('errors.DOMAIN_RULE_VIOLATION');

  it.each(languages)('words every coded answer of the API in %s', (_lang, t) => {
    const seen = new Set<string>();
    for (const [code, reason, params] of RULES) {
      const message = taxErrorMessage(coded(code, reason, params), t, 'en-IN');
      expect(message, reason).not.toBe('English server text');
      expect(message, reason).not.toBe(generic);
      expect(message, reason).not.toMatch(/^taxSaver\./);
      seen.add(message);
    }
    // One sentence per code (both record limits differ too).
    expect(seen.size).toBe(RULES.length);
  });

  it.each(languages)('words 409, 404, 410 and storage outages in %s', (_lang, t) => {
    const conflict = taxErrorMessage(coded('VERSION_CONFLICT'), t, 'en-IN');
    const gone = taxErrorMessage(coded('GONE'), t, 'en-IN');
    const storage = taxErrorMessage(coded('STORAGE_UNAVAILABLE'), t, 'en-IN');
    expect(conflict).toBe(t('taxSaver.errors.changedElsewhere'));
    expect(gone).toBe(t('taxSaver.errors.expired'));
    expect(storage).toBe(t('errors.STORAGE_UNAVAILABLE'));
    expect(taxErrorMessage(coded('NOT_FOUND'), t, 'en-IN')).toBe(t('taxSaver.errors.notFound'));
    for (const message of [conflict, gone, storage])
      expect(message).not.toMatch(/^(taxSaver|errors)\./);
  });

  it.each(languages)(
    'puts contains_secret and masked_only beside their field in %s',
    (_lang, t) => {
      const error = new ApiError({
        status: 422,
        code: 'VALIDATION_ERROR',
        message: 'Invalid.',
        details: [
          { field: 'body.notes', code: 'contains_secret', message: 'English' },
          {
            field: 'body.reference_last4',
            code: 'masked_only',
            message: 'English',
            params: { max: '4' },
          },
        ],
      });
      const mapped = mapTaxFieldErrors(
        error,
        { notes: 'notes', reference_last4: 'reference' } as const,
        t,
        'en-IN',
      );
      expect(mapped.fields.notes).toBe(t('taxSaver.errors.contains_secret'));
      expect(mapped.fields.reference).toBe(t('taxSaver.errors.masked_only'));
      expect(mapped.rest).toEqual([]);
    },
  );

  it('reloads after a stale version or a year that moved on', () => {
    expect(isStaleTaxError(coded('VERSION_CONFLICT'))).toBe(true);
    expect(isStaleTaxError(coded('DOMAIN_RULE_VIOLATION', 'tax_year_locked'))).toBe(true);
    expect(isStaleTaxError(coded('DOMAIN_RULE_VIOLATION', 'entry_removed'))).toBe(true);
    expect(isStaleTaxError(coded('DOMAIN_RULE_VIOLATION', 'date_outside_year'))).toBe(false);
  });
});
