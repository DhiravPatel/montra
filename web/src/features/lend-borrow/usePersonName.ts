import { useT } from '@/shared/i18n/I18nContext';
import { personName } from './person';
import type { PersonRef } from './types';

/** The other person's name in the interface language ("Deleted member" once deleted). */
export function usePersonName() {
  const t = useT();
  return (person: PersonRef) => personName(person, t);
}
