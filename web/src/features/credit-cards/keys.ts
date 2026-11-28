/**
 * Credit Card Manager query keys. They start with `finance` so any finance
 * write (a spend, a refund, a payment transfer) refreshes the card views
 * too: cycle totals, statuses and utilization all read transactions and
 * balances.
 */
export const cardKeys = {
  all: ['finance', 'cards'] as const,
  overview: () => ['finance', 'cards', 'overview'] as const,
  /** Same key as the dashboard widget's (widget key `cards`). */
  summary: () => ['finance', 'cards', 'summary'] as const,
  detail: (id: string) => ['finance', 'cards', 'detail', id] as const,
  cycle: (id: string, statementDate: string) =>
    ['finance', 'cards', 'cycle', id, statementDate] as const,
  history: (id: string, statementId: string) =>
    ['finance', 'cards', 'history', id, statementId] as const,
};
