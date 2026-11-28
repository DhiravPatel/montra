import type { Money } from '@/shared/api/types';

/**
 * How a report treats what employers paid back through reimbursement
 * claims (WAVE3 §4): `net` takes it out of spending, `gross` keeps it in.
 * `reimbursement_view` and `claims_reimbursed` are optional in the contract
 * (older servers leave them out), so a missing value means "unknown":
 * nothing is said rather than calling figures "net".
 */
export type ReimbursementView = 'net' | 'gross';

/** The view a "paid back by employers" line should be worded for, or null for no line. */
export function claimsReimbursedView(
  view: ReimbursementView | undefined,
  reimbursed: Money | undefined,
): ReimbursementView | null {
  if (!view || !reimbursed || reimbursed.amount_minor === 0) return null;
  return view;
}
