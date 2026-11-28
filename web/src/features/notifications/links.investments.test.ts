import { describe, expect, it } from 'vitest';
import { holdingPath, paths } from '@/shared/config/paths';
import { makeNotification } from '@/tests/notificationsFixtures';
import { notificationLink } from './links';

const HOLDING = '11111111-1111-4111-8111-111111111111';
const USER = '22222222-2222-4222-8222-222222222222';

describe('notificationLink — Investments (WAVE3 §3.4)', () => {
  it('opens the deposit for a maturity reminder (30 and 7 days)', () => {
    for (const event of ['maturity_30', 'maturity_7']) {
      const notice = makeNotification({
        category: 'investments',
        event_type: event,
        title: 'A deposit matures in 7 days.',
        deep_link: `/investments/holdings/${HOLDING}`,
        entity_type: 'investment_holding',
        entity_id: HOLDING,
      });
      expect(notificationLink(notice)).toBe(holdingPath(HOLDING));
    }
  });

  it('opens the portfolio for the monthly value reminder', () => {
    const notice = makeNotification({
      category: 'investments',
      event_type: 'value_update',
      title: 'Time to update your investment values.',
      deep_link: '/investments',
      entity_type: 'investments',
      entity_id: USER,
    });
    expect(notificationLink(notice)).toBe(paths.investments);
  });
});
