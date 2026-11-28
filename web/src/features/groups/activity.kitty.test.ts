import { describe, expect, it } from 'vitest';
import { createTranslator } from '@/shared/i18n/translate';
import { GROUP_ID, ME, makeActivity, makeGroupDetailFull } from '@/tests/groupsFixtures';
import { KITTY_ID } from '@/tests/kittyFixtures';
import { describeActivity } from './activity';
import { groupErrorMessage } from './errors';
import { ApiError } from '@/shared/api/errors';

const t = createTranslator('en', 'en-US');
const context = {
  groupId: GROUP_ID,
  members: makeGroupDetailFull().members,
  myId: ME,
  t,
  locale: 'en-US',
};
const kittyLink = `/groups/${GROUP_ID}/kitties/${KITTY_ID}`;

describe('kitty activity (spec §1.6)', () => {
  it('describes a started kitty and links to it', () => {
    const line = describeActivity(
      makeActivity({
        kind: 'kitty_started',
        actor_id: ME,
        entity_type: 'kitty',
        entity_id: KITTY_ID,
        summary: { kitty_name: ' Goa trip ' },
      }),
      context,
    );
    expect(line.text).toBe('You started the kitty “Goa trip”');
    expect(line.to).toBe(kittyLink);
  });

  it('shows the closed summary card with the rule used', () => {
    const line = describeActivity(
      makeActivity({
        kind: 'kitty_closed',
        entity_type: 'kitty',
        entity_id: KITTY_ID,
        summary: { kitty_name: 'Goa trip', close_rule: 'return_by_usage' },
      }),
      context,
    );
    expect(line.text).toBe('The kitty “Goa trip” closed · Returned by usage');
    expect(line.to).toBe(kittyLink);
  });

  it('reads without a name and describes a moved position', () => {
    expect(
      describeActivity(
        makeActivity({
          kind: 'kitty_closed',
          entity_type: 'kitty',
          entity_id: KITTY_ID,
          summary: {},
        }),
        context,
      ).text,
    ).toBe('A kitty closed');
    expect(
      describeActivity(
        makeActivity({
          kind: 'kitty_position_moved',
          actor_id: ME,
          entity_type: 'kitty',
          entity_id: KITTY_ID,
          summary: { kitty_name: 'Goa trip' },
        }),
        context,
      ).text,
    ).toBe('You moved a position in the kitty “Goa trip” into group balances');
  });

  it('localizes the kitty reasons a member cannot leave or a group cannot be archived', () => {
    const rule = (code: string) =>
      new ApiError({
        status: 422,
        code: 'DOMAIN_RULE_VIOLATION',
        message: 'English fallback',
        details: [{ message: 'English fallback', code }],
      });
    expect(groupErrorMessage(rule('hand_over_first'), t)).toBe(
      'Hand your kitty over to another member before leaving.',
    );
    expect(groupErrorMessage(rule('kitty_active'), t)).toBe(
      'Close the group’s active kitties first.',
    );
    expect(groupErrorMessage(rule('kitty_position_open'), t)).toBe(
      'Settle your kitty position, or move it into group balances, before leaving.',
    );
  });
});
