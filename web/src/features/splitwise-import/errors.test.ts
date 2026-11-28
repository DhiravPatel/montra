import { describe, expect, it } from 'vitest';
import { ApiError, type ApiErrorCode } from '@/shared/api/errors';
import { createTranslator } from '@/shared/i18n/translate';
import { isStaleError, scanPendingWait, splitwiseErrorMessage } from './errors';

const en = createTranslator('en', 'en-IN');
const hi = createTranslator('hi', 'hi-IN');

function coded(
  status: number,
  code: ApiErrorCode,
  detail: string,
  params?: Record<string, string>,
  retryAfterSeconds: number | null = null,
) {
  return new ApiError({
    status,
    code,
    message: 'English fallback',
    details: [{ message: 'English fallback', code: detail, ...(params ? { params } : {}) }],
    retryAfterSeconds,
  });
}

describe('splitwiseErrorMessage', () => {
  it('localizes every file problem the reader reports', () => {
    const file = (reason: string, params: Record<string, string> = {}) =>
      splitwiseErrorMessage(
        coded(422, 'DOMAIN_RULE_VIOLATION', 'splitwise_file_invalid', { reason, ...params }),
        en,
      );
    expect(file('not_splitwise')).toBe(
      'This isn’t a Splitwise group export. The header must be Date, Description, Category, Cost, Currency and then one column per member.',
    );
    expect(file('too_many_rows', { max: '5000' })).toBe(
      'The file has too many rows (at most 5,000). Export a shorter period.',
    );
    expect(file('duplicate_member', { name: 'Asha' })).toBe(
      'Two member columns are both called “Asha”.',
    );
    expect(file('something_new')).toBe(
      'This file can’t be imported. Export the group again from Splitwise.',
    );
    for (const reason of [
      'empty',
      'malformed',
      'too_large',
      'too_many_columns',
      'cell_too_long',
      'no_total_row',
    ]) {
      expect(file(reason)).not.toContain('English fallback');
    }
  });

  it('names who to invite and which rates are missing', () => {
    expect(
      splitwiseErrorMessage(
        coded(422, 'DOMAIN_RULE_VIOLATION', 'splitwise_members_unmapped', {
          names: 'Meera, Kabir',
          count: '2',
        }),
        en,
      ),
    ).toBe(
      'Match these names to members first (invite anyone who isn’t in the group): Meera, Kabir.',
    );
    expect(
      splitwiseErrorMessage(
        coded(422, 'DOMAIN_RULE_VIOLATION', 'splitwise_rate_required', { currencies: 'USD,EUR' }),
        en,
      ),
    ).toBe('Enter a rate for: USD, EUR.');
  });

  it('names the member or currency a refused mapping or rate is about, in Hindi too', () => {
    const field = (detail: string, params: Record<string, string>, t = en) =>
      splitwiseErrorMessage(coded(422, 'VALIDATION_ERROR', detail, params), t);
    expect(field('splitwise_member_twice', { name: 'Kabir', other: 'Meera' })).toBe(
      '“Kabir” and “Meera” can’t both be the same member. Choose a different member for one of them.',
    );
    expect(field('splitwise_member_not_active', { name: 'Kabir' })).toBe(
      'Match “Kabir” to a current member of the group. Invite them first if they aren’t in it.',
    );
    expect(field('splitwise_name_unknown', { name: 'Zed' })).toBe(
      '“Zed” isn’t a member column of this file. Upload the file again.',
    );
    expect(field('splitwise_rate_currency', { currency: 'JPY' })).toBe(
      'JPY isn’t a currency of this file other than the group’s.',
    );
    expect(field('splitwise_rate_invalid', { currency: 'USD' })).toBe(
      'Enter a positive exact rate for USD.',
    );
    expect(field('splitwise_member_twice', { name: 'Kabir', other: 'Meera' }, hi)).toBe(
      '“Kabir” और “Meera” दोनों एक ही सदस्य नहीं हो सकते। इनमें से एक के लिए कोई दूसरा सदस्य चुनें।',
    );
    // Without the values, the general field explanation is shown.
    expect(field('splitwise_member_twice', {})).toBe(
      'Check the matches: each Splitwise name needs a different current member.',
    );
    expect(field('splitwise_rate_invalid', {})).toBe('Enter a positive rate for each currency.');
  });

  it('localizes the confirm and undo conflicts, in Hindi too', () => {
    const changed = coded(409, 'CONFLICT', 'splitwise_import_changed', {
      reason: 'expense_changed',
    });
    expect(splitwiseErrorMessage(changed, en)).toBe(
      'This import can no longer be undone: a member changed an imported expense. Edit or delete those records one by one instead.',
    );
    expect(splitwiseErrorMessage(changed, hi)).toContain('किसी सदस्य ने इम्पोर्ट हुआ खर्च बदला है');
    expect(
      splitwiseErrorMessage(coded(422, 'DOMAIN_RULE_VIOLATION', 'splitwise_totals_mismatch'), hi),
    ).toBe(
      'दोबारा बने बैलेंस फ़ाइल की Total balance पंक्ति से मेल नहीं खाते, इसलिए कुछ भी इम्पोर्ट नहीं हुआ।',
    );
    expect(
      splitwiseErrorMessage(coded(409, 'CONFLICT', 'splitwise_file_already_imported'), en),
    ).toBe('This file was already imported into the group. Nothing new to import.');
    expect(splitwiseErrorMessage(coded(409, 'CONFLICT', 'file_infected'), en)).toBe(
      'This file was blocked because it contains malware. Upload a clean copy.',
    );
  });

  it('explains the daily cap, a stale version and permissions', () => {
    expect(splitwiseErrorMessage(coded(429, 'RATE_LIMITED', 'daily_cap', {}, 3600), en)).toBe(
      'You’ve read the most Splitwise exports allowed in a day. Try again in 60 minutes.',
    );
    const stale = new ApiError({ status: 409, code: 'VERSION_CONFLICT', message: 'x' });
    expect(splitwiseErrorMessage(stale, en)).toBe(
      'Someone changed this import while you were looking. We loaded the latest version; check it and try again.',
    );
    expect(isStaleError(stale)).toBe(true);
    expect(
      splitwiseErrorMessage(new ApiError({ status: 403, code: 'FORBIDDEN', message: 'x' }), en),
    ).toBe('Only group admins can do this.');
  });

  it('reads the wait while the malware scan runs', () => {
    expect(scanPendingWait(coded(409, 'CONFLICT', 'file_scan_pending', {}, 5))).toBe(5);
    expect(scanPendingWait(coded(409, 'CONFLICT', 'file_scan_pending'))).toBe(5);
    expect(scanPendingWait(coded(409, 'CONFLICT', 'file_infected'))).toBeNull();
    expect(isStaleError(coded(409, 'CONFLICT', 'splitwise_import_not_draft'))).toBe(true);
  });
});
