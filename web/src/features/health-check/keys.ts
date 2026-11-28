/**
 * Money Health Check query keys. They start with `finance`: every measure
 * is computed from accounts, transactions, budgets, bills, loans, cards and
 * policies, so any finance write refreshes it.
 */
export const healthKeys = {
  all: ['finance', 'health-check'] as const,
  check: () => ['finance', 'health-check', 'check'] as const,
  summary: () => ['finance', 'health-check', 'summary'] as const,
  settings: () => ['finance', 'health-check', 'settings'] as const,
  snapshots: () => ['finance', 'health-check', 'snapshots'] as const,
  history: (key: string) => ['finance', 'health-check', 'history', key] as const,
};
