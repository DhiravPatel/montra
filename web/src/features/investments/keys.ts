/**
 * Investments & Net Worth query keys. They start with `finance`: net worth
 * reads every account balance and flows can link to transactions, so any
 * finance write refreshes them.
 */
export const investmentKeys = {
  all: ['finance', 'investments'] as const,
  portfolio: (display: string) => ['finance', 'investments', 'portfolio', display] as const,
  list: (status: string) => ['finance', 'investments', 'list', status] as const,
  holding: (id: string) => ['finance', 'investments', 'holding', id] as const,
  sip: (id: string) => ['finance', 'investments', 'sip', id] as const,
  candidates: (id: string, kind: string, amount: string, date: string) =>
    ['finance', 'investments', 'candidates', id, kind, amount, date] as const,
  settings: () => ['finance', 'investments', 'settings'] as const,
  netWorth: (days: number, display: string) =>
    ['finance', 'investments', 'net-worth', days, display] as const,
  breakdown: (date: string, display: string) =>
    ['finance', 'investments', 'breakdown', date, display] as const,
};
