import type { Money } from '@/shared/api/types';
import { claimsReimbursedView, type ReimbursementView } from '@/shared/finance/reimbursementView';
import type { MessageKey } from '@/shared/i18n/types';

export type { ReimbursementView };

/**
 * The sentence naming the view a report's figures use. `reimbursement_view`
 * is optional in the contract (older servers leave it out): without it the
 * view is unknown, so nothing is said rather than calling figures "net".
 */
export function reimbursementViewKey(view: ReimbursementView | undefined): MessageKey | null {
  if (view === 'net') return 'analytics.reimbursements.viewNet';
  if (view === 'gross') return 'analytics.reimbursements.viewGross';
  return null;
}

/**
 * The line about what employers paid back in one currency, or null. Needs
 * both the view and `claims_reimbursed` (each optional): with either
 * missing, or nothing paid back, no line is shown.
 */
export function claimsReimbursedNote(
  view: ReimbursementView | undefined,
  reimbursed: Money | undefined,
): { key: MessageKey; money: Money } | null {
  const shown = claimsReimbursedView(view, reimbursed);
  if (!shown || !reimbursed) return null;
  return {
    key:
      shown === 'net'
        ? 'analytics.reimbursements.paidBackNet'
        : 'analytics.reimbursements.paidBackGross',
    money: reimbursed,
  };
}
