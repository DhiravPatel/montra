import { describe, expect, it } from 'vitest';
import { createTranslator } from '@/shared/i18n/translate';
import { rohan } from '@/tests/lendBorrowFixtures';
import { partyName, personName } from './person';

/** The API sends no display text for people: party_kind is translated here. */
describe('Lend & Borrow person names', () => {
  const en = createTranslator('en', 'en-IN');
  const hi = createTranslator('hi', 'hi-IN');

  it('shows the name only when the API sends one', () => {
    expect(personName(rohan(), en)).toBe('Rohan Mehta');
    expect(personName(rohan(), hi)).toBe('Rohan Mehta');
    expect(partyName('named', undefined, en)).toBe('Montra member');
  });

  it('translates a deleted member and a member whose name is hidden', () => {
    const deleted = rohan({ party_kind: 'deleted', name: undefined, deleted: true });
    const hidden = rohan({ party_kind: 'montra_user', name: undefined });
    expect(personName(deleted, en)).toBe('Deleted member');
    expect(personName(deleted, hi)).toBe('हटाया गया सदस्य');
    expect(personName(hidden, en)).toBe('Montra member');
    expect(personName(hidden, hi)).toBe('Montra सदस्य');
    expect(partyName('deleted', 'Old name', en)).toBe('Deleted member');
  });
});
