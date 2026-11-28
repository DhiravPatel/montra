import { describe, expect, it } from 'vitest';
import { makeNotification } from '@/tests/notificationsFixtures';
import { notificationLink } from './links';

/** A Money Map notice: it names no record (no entity), only who it is for. */
function moneyMapNotice(eventType: string, deepLink: string) {
  const notification = makeNotification({
    category: 'money_map',
    event_type: eventType,
    deep_link: deepLink,
  });
  delete notification.entity_type;
  delete notification.entity_id;
  return notification;
}

describe('notificationLink — Money Map (spec §8)', () => {
  it('opens the map for the owner’s own notices, including who can ask changing', () => {
    for (const event of [
      'money_map_check_in',
      'money_map_requested',
      'money_map_review',
      'money_map_mode_changed',
    ]) {
      expect(notificationLink(moneyMapNotice(event, '/money-map')), event).toBe('/money-map');
    }
  });

  it('opens “People who trust you” for the notices a trusted contact gets', () => {
    for (const event of [
      'money_map_named',
      'money_map_can_request',
      'money_map_released',
      'money_map_removed',
    ]) {
      expect(notificationLink(moneyMapNotice(event, '/money-map/trusted')), event).toBe(
        '/money-map/trusted',
      );
    }
  });
});
