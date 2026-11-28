import { describe, expect, it } from 'vitest';
import { categoryLabelKey } from './categories';
import { notificationLink } from './links';
import { makeNotification } from '@/tests/notificationsFixtures';

describe('notificationLink — weekly review reminder (WAVE4 §6)', () => {
  it('opens this week’s review (the notice carries no count or name)', () => {
    const notice = makeNotification({
      category: 'weekly_review',
      event_type: 'review_ready',
      title: 'Your weekly review is ready',
      body: 'Open it when you have a few minutes.',
      deep_link: '/review',
      entity_type: 'weekly_review',
    });
    expect(notificationLink(notice)).toBe('/review');
    expect(categoryLabelKey('weekly_review')).toBe('notifications.category.weekly_review');
  });
});
