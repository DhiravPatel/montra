import { describe, expect, it } from 'vitest';
import { MONEY_GROUP } from '@/tests/groupMoneyFixtures';
import { makeNotification } from '@/tests/notificationsFixtures';
import { notificationLink } from './links';

describe('notificationLink — Import from Splitwise (WAVE3 §7)', () => {
  it('opens the group’s import history, from IDs only', () => {
    expect(
      notificationLink(
        makeNotification({
          category: 'group',
          event_type: 'splitwise_imported',
          entity_type: 'splitwise_import',
          entity_id: '5a5a5a5a-0000-4000-8000-000000000001',
          group_id: MONEY_GROUP,
        }),
      ),
    ).toBe(`/groups/${MONEY_GROUP}/splitwise-import`);
    const withoutGroup = makeNotification({ category: 'group', entity_type: 'splitwise_import' });
    delete withoutGroup.group_id;
    expect(notificationLink(withoutGroup)).toBe('/groups');
  });
});
