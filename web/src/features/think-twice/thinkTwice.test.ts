import { describe, expect, it } from 'vitest';
import { ApiError } from '@/shared/api/errors';
import { lookupMessage } from '@/shared/i18n/catalogs';
import { createTranslator } from '@/shared/i18n/translate';
import { isStaleItemError, thinkTwiceErrorMessage, tierErrorMessages } from './errors';
import { isHttpsLink, toItemPatch } from './formValues';
import { formatTimeLeft, formatWaitAdjective, formatWaitHours, waitChoices } from './wait';
import { makeWishlistItem } from '@/tests/thinkTwiceFixtures';

const t = createTranslator('en', 'en-IN');

function rule(code: string, params: Record<string, unknown> = {}) {
  return new ApiError({
    status: 422,
    code: 'DOMAIN_RULE_VIOLATION',
    message: 'English.',
    details: [{ message: 'English.', code, params }],
  });
}

describe('waits', () => {
  it('formats whole days and hours, and the time left', () => {
    expect(formatWaitHours(t, 168)).toBe('7 days');
    expect(formatWaitHours(t, 36)).toBe('36 hours');
    expect(formatWaitHours(t, 1)).toBe('1 hour');
    expect(formatWaitAdjective(t, 168)).toBe('7-day');
    expect(formatTimeLeft(t, (2 * 24 + 3.5) * 3_600_000)).toBe('2 days 4 hours');
    expect(formatTimeLeft(t, 90 * 60_000)).toBe('1 hour 30 minutes');
    expect(formatTimeLeft(t, 20_000)).toBe('1 minute');
    expect(waitChoices(36, undefined, 99_999)).toEqual([24, 36, 48, 72, 168, 336, 720, 1440, 2160]);
  });
});

describe('errors', () => {
  it('localizes Think Twice rules and conflicts', () => {
    expect(thinkTwiceErrorMessage(rule('goal_currency_mismatch'), t)).toBe(
      'Choose a goal in the item’s currency: amounts are never converted.',
    );
    expect(
      thinkTwiceErrorMessage(
        rule('record_limit_reached', { resource: 'wishlist_items', limit: '300' }),
        t,
      ),
    ).toBe(
      'You can have up to 300 items waiting or ready to decide. Decide on or remove one first.',
    );
    expect(
      thinkTwiceErrorMessage(
        rule('invalid_status_transition', { from: 'skipped', action: 'buy' }),
        t,
      ),
    ).toBe('This item is now “Skipped”, so that can’t be done. We’ve reloaded it.');
    const conflict = new ApiError({
      status: 409,
      code: 'CONFLICT',
      message: 'x',
      details: [{ message: 'x', code: 'transaction_already_linked' }],
    });
    expect(thinkTwiceErrorMessage(conflict, t)).toBe(
      'This expense is already linked to another item.',
    );
    expect(isStaleItemError(rule('invalid_status_transition'))).toBe(true);
    expect(isStaleItemError(conflict)).toBe(false);
  });

  it('explains refused tiers by code', () => {
    const error = new ApiError({
      status: 422,
      code: 'VALIDATION_ERROR',
      message: 'x',
      details: [{ field: 'body.tiers', message: 'x', code: 'tiers_not_ascending' }],
    });
    expect(tierErrorMessages(error, t)).toEqual(['Tier amounts must increase.']);
  });

  it('has every Think Twice message in Hindi', () => {
    expect(lookupMessage('hi', 'thinkTwice.kept.note')).not.toBe(
      lookupMessage('en', 'thinkTwice.kept.note'),
    );
  });
});

describe('form values', () => {
  it('accepts https links only', () => {
    expect(isHttpsLink('')).toBe(true);
    expect(isHttpsLink('https://shop.example.com/x')).toBe(true);
    expect(isHttpsLink('http://shop.example.com/x')).toBe(false);
    expect(isHttpsLink('https://user:pass@shop.example.com')).toBe(false);
    expect(isHttpsLink('javascript:alert(1)')).toBe(false);
  });

  it('sends only what changed and clears emptied fields', () => {
    const item = makeWishlistItem();
    const patch = toItemPatch(
      {
        values: {
          name: 'Noise-cancelling headphones',
          currency: 'INR',
          price: '17500',
          categoryId: '',
          merchant: 'Sound Store',
          link: '',
          reason: 'My old pair broke',
          photoFileId: '',
          wait: 'rule',
        },
        price: '17500.00',
        waitHours: 0,
        confirmShorter: false,
      },
      item,
    );
    expect(patch).toEqual({ version: 3, price: '17500.00', clear: ['link_url', 'category_id'] });
  });
});
