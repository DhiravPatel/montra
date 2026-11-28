import { describe, expect, it } from 'vitest';
import { categoryLabelKey } from './categories';
import { notificationLink } from './links';
import { makeNotification } from '@/tests/notificationsFixtures';

describe('notificationLink — monthly health check (WAVE4 §5 R4)', () => {
  it('opens the health check (the notice carries no figure, band or name)', () => {
    const notice = makeNotification({
      category: 'health_check',
      event_type: 'monthly_ready',
      title: 'Your monthly health check is ready.',
      body: 'Open it to see how each measure has moved.',
      deep_link: '/health',
      entity_type: 'health_check_snapshot',
      entity_id: '5a5a5a5a-0000-4000-8000-000000000001',
    });
    expect(notificationLink(notice)).toBe('/health');
    expect(categoryLabelKey('health_check')).toBe('notifications.category.health_check');
  });
});
