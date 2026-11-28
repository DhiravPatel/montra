import type { LoanDetail, LoanEvent } from './types';

/** Open loans take links, events and changes; closed and archived ones are history. */
export function canLink(loan: Pick<LoanDetail, 'state'>): boolean {
  return loan.state === 'active' || loan.state === 'paused';
}

/**
 * An event can be voided while the loan is open; on a loan closed by
 * foreclosure, voiding the foreclosure reopens it. Archived loans are
 * read-only (422 loan_archived).
 */
export function canVoid(
  loan: Pick<LoanDetail, 'state'>,
  event: Pick<LoanEvent, 'kind' | 'status'>,
): boolean {
  if (event.status === 'voided') return false;
  return canLink(loan) || (loan.state === 'closed' && event.kind === 'foreclosure');
}
