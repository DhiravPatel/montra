import { describe, expect, it } from 'vitest';
import { paths } from '@/shared/config/paths';
import { ACCOUNT_CASH } from '@/tests/financeFixtures';
import { makeNotification } from '@/tests/notificationsFixtures';
import type { AppNotification } from './types';
import { notificationLink } from './links';

/** The count reminder as the server sends it (spec §7.3 D): no amounts, IDs only. */
function reminder(overrides: Partial<AppNotification> = {}): AppNotification {
  return makeNotification({
    category: 'recurring',
    event_type: 'cash_count_due',
    title: 'Time to count your cash',
    body: 'Count your cash so Montra stays accurate.',
    deep_link: `/accounts/${ACCOUNT_CASH}/cash`,
    entity_type: 'account',
    entity_id: ACCOUNT_CASH,
    ...overrides,
  });
}

describe('notificationLink — Cash Drawer count reminder (spec §7.3 D)', () => {
  it('opens the account’s Cash Drawer, like the server’s deep link', () => {
    expect(notificationLink(reminder())).toBe(`/accounts/${ACCOUNT_CASH}/cash`);
  });

  it('opens the account itself for other notices about an account', () => {
    expect(notificationLink(reminder({ event_type: 'account_reviewed' }))).toBe(
      `/accounts/${ACCOUNT_CASH}`,
    );
  });

  it('falls back to the category home without a usable account ID', () => {
    const missing = reminder();
    delete missing.entity_id;
    expect(notificationLink(missing)).toBe(paths.recurring);
    expect(notificationLink(reminder({ entity_id: 'not-an-id' }))).toBe(paths.recurring);
  });
});
