import { describe, expect, it } from 'vitest';
import { makeNotification } from '@/tests/notificationsFixtures';
import { categoryLabelKey } from './categories';
import { notificationLink } from './links';

describe('notificationLink — Tax Saver proofs reminder (WAVE3 §6.2)', () => {
  it('opens the Tax Saver (the reminder carries no IDs and no amounts)', () => {
    const reminder = makeNotification({
      category: 'tax_saver',
      event_type: 'tax_saver_proofs_reminder',
      title: 'Time to gather your investment proofs.',
      body: 'Open Tax Saver to see your deductions and attach proofs.',
      deep_link: '/tax-saver',
    });
    delete reminder.entity_type;
    delete reminder.entity_id;
    expect(notificationLink(reminder)).toBe('/tax-saver');
    expect(categoryLabelKey('tax_saver')).toBe('notifications.category.tax_saver');
  });
});
