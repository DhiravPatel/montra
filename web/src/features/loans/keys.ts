/**
 * Loans & EMI Planner query keys. They start with `finance` so any finance
 * write (a transaction, a transfer, an account adjustment) refreshes the
 * loans views too: suggestions, links and the account check read
 * transactions and balances.
 */
export const loanKeys = {
  all: ['finance', 'loans'] as const,
  list: (status: string) => ['finance', 'loans', 'list', status] as const,
  /** Same key as the dashboard widget's (widget key `loans`). */
  summary: () => ['finance', 'loans', 'summary'] as const,
  detail: (id: string) => ['finance', 'loans', 'detail', id] as const,
  schedule: (id: string) => ['finance', 'loans', 'schedule', id] as const,
  timeline: (id: string) => ['finance', 'loans', 'timeline', id] as const,
  suggestions: (id: string) => ['finance', 'loans', 'suggestions', id] as const,
  financialYears: (id: string) => ['finance', 'loans', 'financial-years', id] as const,
  planner: () => ['finance', 'loans', 'planner'] as const,
  /** The add form's live preview (POST /loans/preview: nothing is saved). */
  preview: (body: object) => ['finance', 'loans', 'preview', body] as const,
  /** A what-if (POST /loans/{id}/what-if: nothing is saved). */
  whatIf: (id: string, body: object) => ['finance', 'loans', 'what-if', id, body] as const,
  /** Posted transactions in the loan's currency, for "Link payment". */
  transactions: (currency: string, q: string) =>
    ['finance', 'loans', 'transactions', { currency, q }] as const,
};
