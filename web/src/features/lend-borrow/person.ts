import type { Translate } from '@/shared/i18n/types';
import type { PersonRef } from './types';

export type PersonMode = 'friend' | 'name';

/** Who a new record is with: a friend on Montra or a typed name. */
export interface PersonChoice {
  mode: PersonMode;
  friendId: string;
  name: string;
  keepPrivate: boolean;
}

export interface PersonErrors {
  friend?: string | undefined;
  name?: string | undefined;
}

/** The longest typed name the API accepts. */
export const PERSON_NAME_MAX = 80;

/** Problems with the chosen person (shown under the field), empty when it is fine. */
export function personErrors(choice: PersonChoice, t: Translate): PersonErrors {
  if (choice.mode === 'friend') {
    return choice.friendId ? {} : { friend: t('lendBorrow.form.friendRequired') };
  }
  const name = choice.name.trim();
  if (!name) return { name: t('lendBorrow.form.nameRequired') };
  if (name.length > PERSON_NAME_MAX) {
    return { name: t('lendBorrow.form.nameTooLong', { count: PERSON_NAME_MAX }) };
  }
  return {};
}

/** Whether the record will be shared with a friend (who then confirms it). */
export function isShared(choice: PersonChoice): boolean {
  return choice.mode === 'friend' && !choice.keepPrivate;
}

/** What the API says to show for a person (it sends no display text of its own). */
export type PartyKind = PersonRef['party_kind'];

/**
 * A person's name in the interface language: their name when the API sends
 * one (party_kind "named"), "Deleted member" once their account is gone, or
 * "Montra member" when you may not see their name.
 */
export function partyName(kind: PartyKind, name: string | undefined, t: Translate): string {
  if (kind === 'deleted') return t('lendBorrow.person.deleted');
  if (kind === 'named' && name) return name;
  return t('lendBorrow.person.montraUser');
}

/** The other person of a record in the interface language. */
export function personName(person: PersonRef, t: Translate): string {
  return partyName(person.deleted ? 'deleted' : person.party_kind, person.name, t);
}
