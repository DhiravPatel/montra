/**
 * Weekly Review query keys. They start with `finance`: every task is
 * computed live from the records other screens change (a transaction
 * categorized, a bill paid, a receipt reviewed), so any finance write
 * refreshes the review.
 */
export const reviewKeys = {
  all: ['finance', 'weekly-review'] as const,
  current: () => ['finance', 'weekly-review', 'current'] as const,
  summary: () => ['finance', 'weekly-review', 'summary'] as const,
  history: () => ['finance', 'weekly-review', 'history'] as const,
  record: (id: string) => ['finance', 'weekly-review', 'record', id] as const,
  settings: () => ['finance', 'weekly-review', 'settings'] as const,
};
