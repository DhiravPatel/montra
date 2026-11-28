import type { ClaimView } from './types';

/**
 * Reimbursement Claims query keys. They start with `finance`: claims change
 * transactions (marks, payments) and the net-of-reimbursements analytics,
 * so any finance write refreshes them and a claims write refreshes
 * transactions, analytics and the dashboard together.
 */
export const claimsKeys = {
  all: ['finance', 'claims'] as const,
  /** Same key as the dashboard widget's (features/dashboard/widgets/ClaimsWidget). */
  summary: () => ['finance', 'claims', 'summary'] as const,
  list: (view: ClaimView) => ['finance', 'claims', 'list', view] as const,
  claim: (id: string) => ['finance', 'claims', 'claim', id] as const,
  candidates: (id: string) => ['finance', 'claims', 'claim', id, 'candidates'] as const,
  reimbursables: (query: object) => ['finance', 'claims', 'reimbursables', query] as const,
  payers: () => ['finance', 'claims', 'payers'] as const,
  settings: () => ['finance', 'claims', 'settings'] as const,
};
