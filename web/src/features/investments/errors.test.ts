import { describe, expect, it } from 'vitest';
import { ApiError } from '@/shared/api/errors';
import { createTranslator } from '@/shared/i18n/translate';
import { investmentErrorMessage, investmentFieldErrors, isStaleHolding } from './errors';

const en = createTranslator('en', 'en');
const hi = createTranslator('hi', 'hi-IN');

function coded(code: ApiError['code'], detail: { code: string; params?: Record<string, string> }) {
  return new ApiError({
    status: code === 'DOMAIN_RULE_VIOLATION' ? 422 : 409,
    code,
    message: 'SERVER TEXT',
    details: [{ message: 'SERVER TEXT', ...detail }],
  });
}

describe('investment errors', () => {
  it('words every Investments code in English and Hindi, never the server text', () => {
    for (const [code, kind] of [
      ['contains_secret', 'DOMAIN_RULE_VIOLATION'],
      ['account_not_eligible', 'DOMAIN_RULE_VIOLATION'],
      ['transaction_already_linked', 'CONFLICT'],
      ['holding_archived', 'CONFLICT'],
      ['holding_ended', 'CONFLICT'],
      ['holding_not_archived', 'CONFLICT'],
    ] as const) {
      const error = coded(kind, { code });
      expect(investmentErrorMessage(error, en, 'en')).not.toContain('SERVER TEXT');
      expect(investmentErrorMessage(error, hi, 'hi-IN')).not.toBe(
        investmentErrorMessage(error, en, 'en'),
      );
    }
  });

  it('names the record limit that was reached', () => {
    const limit = (resource: string, value: string) =>
      coded('DOMAIN_RULE_VIOLATION', {
        code: 'record_limit_reached',
        params: { resource, limit: value },
      });
    expect(investmentErrorMessage(limit('holdings', '500'), en, 'en')).toBe(
      'You can keep up to 500 investments. Archive ones you no longer need.',
    );
    expect(investmentErrorMessage(limit('investment_flows', '2000'), en, 'en')).toMatch(
      /2,?000 cash flows/,
    );
    expect(investmentErrorMessage(limit('investment_values', '2000'), hi, 'hi-IN')).toMatch(
      /2,?000 दर्ज मूल्य/,
    );
  });

  it('treats a version conflict and a changed status as a stale holding', () => {
    const conflict = new ApiError({ status: 409, code: 'VERSION_CONFLICT', message: 'x' });
    expect(isStaleHolding(conflict)).toBe(true);
    expect(investmentErrorMessage(conflict, en, 'en')).toMatch(/We loaded the latest version/);
    expect(isStaleHolding(coded('CONFLICT', { code: 'holding_archived' }))).toBe(true);
    expect(isStaleHolding(coded('CONFLICT', { code: 'transaction_already_linked' }))).toBe(false);
  });

  it('puts masked_only and contains_secret under their fields in the interface language', () => {
    const error = new ApiError({
      status: 422,
      code: 'VALIDATION_ERROR',
      message: 'x',
      details: [
        { field: 'body.label', code: 'masked_only', message: 'SERVER TEXT' },
        { field: 'body.notes', code: 'contains_secret', message: 'SERVER TEXT' },
      ],
    });
    const fields = investmentFieldErrors(error, hi);
    expect(fields.label).toContain('खाता');
    expect(fields.notes).not.toContain('SERVER TEXT');
    expect(investmentFieldErrors(error, en).label).toMatch(/never stores account or folio numbers/);
  });
});
