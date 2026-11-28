import { useCallback } from 'react';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { useT } from '@/shared/i18n/I18nContext';
import type { KittyPerson } from './types';

/**
 * A person in a kitty: "You", their display name, or "Deleted member".
 * `inSentence` reads mid-sentence ("Waiting for you to accept").
 */
export function usePersonName() {
  const t = useT();
  const me = useCurrentUser();
  return useCallback(
    (person: KittyPerson | undefined, inSentence = false): string => {
      if (!person) return t('kitty.someone');
      if (person.user_id === me.id) return inSentence ? t('kitty.youInSentence') : t('kitty.you');
      if (person.deleted) return t('kitty.deletedMember');
      return person.name;
    },
    [me.id, t],
  );
}

/** Initials for an avatar ("Riya Shah" → "RS"); never more than two letters. */
export function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  const letters = parts.slice(0, 2).map((part) => Array.from(part)[0] ?? '');
  return letters.join('').toUpperCase() || '?';
}
