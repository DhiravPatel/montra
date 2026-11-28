import { describe, expect, it } from 'vitest';
import { createTranslator } from '@/shared/i18n/translate';
import { GROUP_ID, ME, makeActivity, makeGroupDetailFull } from '@/tests/groupsFixtures';
import { describeActivity } from './activity';

const BATCH = '5a5a5a5a-0000-4000-8000-000000000001';
const context = (language: 'en' | 'hi' = 'en') => ({
  groupId: GROUP_ID,
  members: makeGroupDetailFull().members,
  myId: ME,
  t: createTranslator(language, language === 'en' ? 'en-US' : 'hi-IN'),
  locale: 'en-US',
});

describe('Splitwise import activity (WAVE3 §7)', () => {
  it('shows one entry per import, with the count, linking to the import history', () => {
    const line = describeActivity(
      makeActivity({
        kind: 'splitwise_imported',
        actor_id: ME,
        entity_type: 'splitwise_import',
        entity_id: BATCH,
        summary: { count: 12, expenses: 9, payments: 3 },
      }),
      context(),
    );
    expect(line.text).toBe('You imported 12 records from Splitwise');
    expect(line.icon).toBe('download');
    expect(line.to).toBe(`/groups/${GROUP_ID}/splitwise-import`);
    expect(
      describeActivity(
        makeActivity({
          kind: 'splitwise_imported',
          actor_id: ME,
          entity_type: 'splitwise_import',
          entity_id: BATCH,
          summary: { count: 1 },
        }),
        context(),
      ).text,
    ).toBe('You imported 1 record from Splitwise');
  });

  it('describes an undone import, and reads without a count', () => {
    const undone = makeActivity({
      kind: 'splitwise_import_undone',
      actor_id: ME,
      entity_type: 'splitwise_import',
      entity_id: BATCH,
      summary: { count: 12 },
    });
    expect(describeActivity(undone, context()).text).toBe(
      'You undid a Splitwise import (12 records)',
    );
    expect(describeActivity(undone, context('hi')).text).toBe(
      'आप ने Splitwise इम्पोर्ट वापस लिया (12 रिकॉर्ड)',
    );
    expect(
      describeActivity(
        makeActivity({
          kind: 'splitwise_imported',
          actor_id: ME,
          entity_type: 'splitwise_import',
          entity_id: BATCH,
          summary: {},
        }),
        context(),
      ).text,
    ).toBe('You imported records from Splitwise');
  });
});
