import type { GiftFamilyMember, GiftRelation } from './types';

export interface FamilyValues {
  name: string;
  relation: GiftRelation | '';
  city: string;
  notes: string;
  /** One person per line. */
  members: string;
}

export function familyValues(family?: {
  name: string;
  relation?: GiftRelation | undefined;
  city?: string | undefined;
  notes?: string | undefined;
  members: GiftFamilyMember[];
}): FamilyValues {
  return {
    name: family?.name ?? '',
    relation: family?.relation ?? '',
    city: family?.city ?? '',
    notes: family?.notes ?? '',
    members: (family?.members ?? []).map((m) => m.name).join('\n'),
  };
}

export function membersFromText(text: string): GiftFamilyMember[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .slice(0, 50)
    .map((name) => ({ name }));
}
