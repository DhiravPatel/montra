import type { MoneyMapPullSection, MoneyMapSectionKey } from './types';

/**
 * Money Map query keys. The owner's map starts with `finance`: pulled
 * records (accounts, bills, subscriptions, IOUs, owned items) are read live,
 * so any finance write refreshes the map. The contact side does not change
 * with the viewer's own finance writes and is kept outside `finance`.
 */
export const moneyMapKeys = {
  all: ['finance', 'money-map'] as const,
  home: () => ['finance', 'money-map', 'home'] as const,
  section: (section: MoneyMapSectionKey) => ['finance', 'money-map', 'section', section] as const,
  sources: (section: MoneyMapPullSection) => ['finance', 'money-map', 'sources', section] as const,
  letter: () => ['finance', 'money-map', 'letter'] as const,
  accessLog: () => ['finance', 'money-map', 'access-log'] as const,
  preview: (contactId: string) => ['finance', 'money-map', 'preview', contactId] as const,
  friends: () => ['money-map', 'friends'] as const,
  trusted: () => ['money-map', 'trusted'] as const,
  snapshot: (id: string) => ['money-map', 'snapshot', id] as const,
};
