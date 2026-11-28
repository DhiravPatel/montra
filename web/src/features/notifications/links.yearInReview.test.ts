import { describe, expect, it } from 'vitest';
import { makeNotification } from '@/tests/notificationsFixtures';
import { categoryInfo, categoryLabelKey, categorySections } from './categories';
import { notificationLink } from './links';

function recapNotice(deepLink: string | undefined, eventType = 'year_review_ready') {
  const notice = makeNotification({
    category: 'year_in_review',
    event_type: eventType,
    title: 'Your year in review is ready.',
    body: 'Open Montra to see your year.',
    ...(deepLink === undefined ? {} : { deep_link: deepLink }),
  });
  delete notice.entity_type;
  delete notice.entity_id;
  if (deepLink === undefined) delete notice.deep_link;
  return notice;
}

describe('notificationLink — Year in Review (WAVE3 §8.3)', () => {
  it('opens the recap named by the deep link (a period key only, no amounts)', () => {
    expect(notificationLink(recapNotice('/year-in-review/2025'))).toBe('/year-in-review/2025');
    expect(notificationLink(recapNotice('/year-in-review/2026-10', 'month_review_ready'))).toBe(
      '/year-in-review/2026-10',
    );
    expect(notificationLink(recapNotice('/year-in-review/FY2025'))).toBe('/year-in-review/FY2025');
  });

  it('falls back to the overview for anything else', () => {
    expect(notificationLink(recapNotice(undefined))).toBe('/year-in-review');
    expect(notificationLink(recapNotice('/year-in-review/2025-13'))).toBe('/year-in-review');
    expect(notificationLink(recapNotice('https://example.com/year-in-review/2025'))).toBe(
      '/year-in-review',
    );
  });

  it('has a label, help text and a place in the settings', () => {
    expect(categoryLabelKey('year_in_review')).toBe('notifications.category.year_in_review');
    expect(categoryInfo.year_in_review.description).toBe(
      'notifications.categoryHelp.year_in_review',
    );
    expect(categorySections.flatMap((section) => section.categories)).toContain('year_in_review');
  });
});
