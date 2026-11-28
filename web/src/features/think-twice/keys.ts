import type { WishlistTab } from './types';

/**
 * Think Twice query keys. They start with `finance` (the dashboard widget
 * reads the same summary key), so any finance write refreshes them and a
 * Think Twice write that touches goals or transactions refreshes those too.
 */
export const thinkTwiceKeys = {
  all: ['finance', 'think-twice'] as const,
  list: (tab: WishlistTab) => ['finance', 'think-twice', 'list', tab] as const,
  item: (id: string) => ['finance', 'think-twice', 'item', id] as const,
  decision: (id: string) => ['finance', 'think-twice', 'item', id, 'decision'] as const,
  matches: (id: string) => ['finance', 'think-twice', 'item', id, 'matches'] as const,
  preview: (query: object) => ['finance', 'think-twice', 'preview', query] as const,
  settings: () => ['finance', 'think-twice', 'settings'] as const,
  stats: () => ['finance', 'think-twice', 'stats'] as const,
  /** Same key as the dashboard widget's (features/dashboard/widgets/ThinkTwiceWidget). */
  summary: () => ['finance', 'think-twice', 'summary'] as const,
  buddyRequests: () => ['finance', 'think-twice', 'buddy-requests'] as const,
  buddyRequest: (id: string) => ['finance', 'think-twice', 'buddy-requests', id] as const,
  /** Photos and friends do not change with finance writes (kept outside `finance`). */
  photo: (fileId: string) => ['think-twice', 'photo', fileId] as const,
  friends: () => ['think-twice', 'friends'] as const,
  goals: () => ['finance', 'think-twice', 'goals'] as const,
};
