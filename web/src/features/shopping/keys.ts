import type { ListFilter } from './types';

/**
 * Shopping Lists query keys. They start with `finance`: a list reads its
 * estimates from the Price Book and its "left in budget" from Budgets, so
 * any finance write (a recorded purchase, a new price) refreshes them.
 */
export const shoppingKeys = {
  all: ['finance', 'shopping'] as const,
  lists: (filter: ListFilter) => ['finance', 'shopping', 'lists', filter] as const,
  usuals: () => ['finance', 'shopping', 'usuals'] as const,
  list: (id: string) => ['finance', 'shopping', 'list', id] as const,
  suggestions: (q: string) => ['finance', 'shopping', 'suggestions', q] as const,
  budgets: () => ['finance', 'shopping', 'budgets'] as const,
};
