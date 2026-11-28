import { describe, expect, it } from 'vitest';
import { ApiError } from '@/shared/api/errors';
import { createTranslator } from '@/shared/i18n/translate';
import { lendBorrowRuleMessage } from './errors';

const en = createTranslator('en', 'en-IN');
const hi = createTranslator('hi', 'hi-IN');

function ineligible(reason: string) {
  return new ApiError({
    status: 422,
    code: 'DOMAIN_RULE_VIOLATION',
    message: 'English fallback.',
    details: [
      {
        message: 'English fallback.',
        code: 'lending_link_ineligible',
        params: { reason, direction: 'outflow' },
      },
    ],
  });
}

describe('Lend & Borrow link refusals', () => {
  it('says another feature already uses the transaction (linked_elsewhere)', () => {
    const error = ineligible('linked_elsewhere');
    expect(lendBorrowRuleMessage(error, en, 'en-IN')).toBe(
      'This transaction can’t be linked: another feature already uses it (a loan EMI, reimbursement, kitty, investment, gift, owned item or cash envelope). Unlink it there first.',
    );
    const shown = lendBorrowRuleMessage(error, hi, 'hi-IN');
    expect(shown).toContain('कोई दूसरी सुविधा');
    expect(shown).not.toContain('English fallback');
  });

  it('falls back to a generic reason for one it does not know', () => {
    expect(lendBorrowRuleMessage(ineligible('something_new'), en, 'en-IN')).toBe(
      'This transaction can’t be linked: it isn’t eligible.',
    );
  });
});
