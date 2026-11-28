import { describe, expect, it } from 'vitest';
import { KITTY_ID, MONEY_GROUP } from '@/tests/kittyFixtures';
import { makeNotification } from '@/tests/notificationsFixtures';
import { notificationLink } from './links';

describe('notificationLink — kitty (spec §1.9)', () => {
  it('opens the kitty in its group, from IDs only', () => {
    expect(
      notificationLink(
        makeNotification({
          category: 'kitty',
          entity_type: 'kitty',
          entity_id: KITTY_ID,
          group_id: MONEY_GROUP,
        }),
      ),
    ).toBe(`/groups/${MONEY_GROUP}/kitties/${KITTY_ID}`);
  });

  it('falls back to the group, or to groups, when an ID is missing', () => {
    const withoutKitty = makeNotification({
      category: 'kitty',
      entity_type: 'kitty',
      group_id: MONEY_GROUP,
    });
    delete withoutKitty.entity_id;
    expect(notificationLink(withoutKitty)).toBe(`/groups/${MONEY_GROUP}`);
    const withoutGroup = makeNotification({ category: 'kitty', entity_type: 'kitty' });
    delete withoutGroup.group_id;
    expect(notificationLink(withoutGroup)).toBe('/groups');
  });
});
