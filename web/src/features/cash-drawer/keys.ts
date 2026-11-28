/**
 * Query keys for Cash Drawer. They start with `finance`, so any finance
 * write (and invalidateFinance) refreshes drawers, counts, envelopes and
 * the cash-leak report.
 */
export const cashDrawerKeys = {
  all: ['finance', 'cash-drawer'] as const,
  drawer: (accountId: string) => ['finance', 'cash-drawer', accountId, 'drawer'] as const,
  counts: (accountId: string) => ['finance', 'cash-drawer', accountId, 'counts'] as const,
  /** One count, opened from the history (route account + count ID). */
  count: (accountId: string, countId: string) =>
    ['finance', 'cash-drawer', accountId, 'count', countId] as const,
  envelopes: (accountId: string) => ['finance', 'cash-drawer', accountId, 'envelopes'] as const,
  envelopeTransactions: (accountId: string) =>
    ['finance', 'cash-drawer', accountId, 'envelope-transactions'] as const,
  leak: (accountId: string) => ['finance', 'cash-drawer', accountId, 'leak'] as const,
  denominations: (currency: string) => ['cash-denominations', currency] as const,
};
