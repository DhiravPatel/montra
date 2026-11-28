/**
 * Year in Review query keys. They start with `finance` so any finance
 * write (a transaction, a goal, a settle-up) refreshes the recaps: every
 * figure is computed from the person's own records when asked.
 */
export const yearReviewKeys = {
  all: ['finance', 'year-in-review'] as const,
  /** Same key as the dashboard's entry card. */
  overview: () => ['finance', 'year-in-review', 'overview'] as const,
  recap: (period: string) => ['finance', 'year-in-review', 'recap', period] as const,
};
