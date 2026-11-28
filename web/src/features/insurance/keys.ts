/**
 * Insurance Tracker query keys. They start with `finance`: premiums are
 * paid by linking transactions (voiding one un-pays the premium), so any
 * finance write refreshes them.
 */
export const insuranceKeys = {
  all: ['finance', 'insurance'] as const,
  overview: () => ['finance', 'insurance', 'overview'] as const,
  summary: () => ['finance', 'insurance', 'summary'] as const,
  list: (status: string) => ['finance', 'insurance', 'list', status] as const,
  policy: (id: string) => ['finance', 'insurance', 'policy', id] as const,
  candidates: (id: string, due: string) => ['finance', 'insurance', 'candidates', id, due] as const,
  settings: () => ['finance', 'insurance', 'settings'] as const,
};
