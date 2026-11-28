import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type {
  SplitwiseBlocker,
  SplitwiseFileProblem,
  SplitwiseSkipReason,
  SplitwiseStatus,
  SplitwiseUndoBlocked,
} from './types';

export interface StatusLook {
  label: MessageKey;
  tone: Tone;
  icon: IconName;
}

export const statusLook: Readonly<Record<SplitwiseStatus, StatusLook>> = {
  draft: { label: 'splitwise.status.draft', tone: 'info', icon: 'pencil' },
  imported: { label: 'splitwise.status.imported', tone: 'success', icon: 'check-circle' },
  undone: { label: 'splitwise.status.undone', tone: 'neutral', icon: 'undo' },
  discarded: { label: 'splitwise.status.discarded', tone: 'neutral', icon: 'x-circle' },
};

/** Why confirming is refused right now (the preview explains each). */
export const blockerLabel: Readonly<Record<SplitwiseBlocker, MessageKey>> = {
  not_admin: 'splitwise.blocker.not_admin',
  group_archived: 'splitwise.blocker.group_archived',
  already_imported: 'splitwise.blocker.already_imported',
  members_unmapped: 'splitwise.blocker.members_unmapped',
  rate_required: 'splitwise.blocker.rate_required',
  totals_mismatch: 'splitwise.blocker.totals_mismatch',
  nothing_to_import: 'splitwise.blocker.nothing_to_import',
};

export const skipReasonLabel: Readonly<Record<SplitwiseSkipReason, MessageKey>> = {
  zero_row: 'splitwise.skip.zero_row',
  unknown_currency: 'splitwise.skip.unknown_currency',
  invalid_date: 'splitwise.skip.invalid_date',
  invalid_amount: 'splitwise.skip.invalid_amount',
  unbalanced: 'splitwise.skip.unbalanced',
  payment_shape: 'splitwise.skip.payment_shape',
  malformed_row: 'splitwise.skip.malformed_row',
  converted_too_small: 'splitwise.skip.converted_too_small',
};

/** Why an import can no longer be undone (a member changed one of its records). */
export const undoBlockedLabel: Readonly<Record<SplitwiseUndoBlocked, MessageKey>> = {
  expense_changed: 'splitwise.undoBlocked.expense_changed',
  settlement_changed: 'splitwise.undoBlocked.settlement_changed',
  commented: 'splitwise.undoBlocked.commented',
  disputed: 'splitwise.undoBlocked.disputed',
  personal_record: 'splitwise.undoBlocked.personal_record',
};

export const fileProblemLabel: Readonly<Record<SplitwiseFileProblem, MessageKey>> = {
  empty: 'splitwise.file.problem.empty',
  malformed: 'splitwise.file.problem.malformed',
  not_splitwise: 'splitwise.file.problem.not_splitwise',
  too_large: 'splitwise.file.problem.too_large',
  too_many_rows: 'splitwise.file.problem.too_many_rows',
  too_many_columns: 'splitwise.file.problem.too_many_columns',
  cell_too_long: 'splitwise.file.problem.cell_too_long',
  duplicate_member: 'splitwise.file.problem.duplicate_member',
  no_total_row: 'splitwise.file.problem.no_total_row',
};

/** Narrowing for values that come from the network (a newer server may add more). */
export function isKnown<K extends string>(
  table: Readonly<Record<K, unknown>>,
  value: string,
): value is K {
  return Object.prototype.hasOwnProperty.call(table, value);
}
