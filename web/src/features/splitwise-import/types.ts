import type { components } from '@/shared/api/schema';

type Schemas = components['schemas'];

/** Contract types for Import from Splitwise (WAVE3_FEATURES §7). */
/** The group the import belongs to (members, role, currency, status). */
export type GroupDetail = Schemas['GroupDetail'];
export type SplitwiseBatch = Schemas['SplitwiseBatchDTO'];
export type SplitwiseBatchSummary = Schemas['SplitwiseBatchSummaryDTO'];
export type SplitwiseStatus = SplitwiseBatch['status'];
export type SplitwiseBlocker = SplitwiseBatch['blockers'][number];
export type SplitwiseUndoBlocked = NonNullable<SplitwiseBatch['undo_blocked']>;
export type SplitwiseMemberMap = Schemas['SplitwiseMemberMapDTO'];
export type SplitwisePreview = Schemas['SplitwisePreviewDTO'];
export type SplitwiseCurrencyCheck = Schemas['SplitwiseCurrencyCheckDTO'];
export type SplitwiseMemberCheck = Schemas['SplitwiseMemberCheckDTO'];
export type SplitwiseMemberChange = Schemas['SplitwiseMemberChangeDTO'];
export type SplitwiseRate = Schemas['SplitwiseRateDTO'];
export type SplitwiseSkippedRow = Schemas['SplitwiseSkippedRowDTO'];
export type SplitwiseSkipReason = SplitwiseSkippedRow['reason'];
/** PATCH body: names → user ID ("" clears), currencies → rate ("" clears), version. */
export type SplitwiseUpdate = Schemas['SplitwiseUpdateInput'];
/** The mark on an imported group expense or settlement. */
export type ImportMark = Schemas['ImportMark'];

/** Reasons the server gives for refusing a file (422 splitwise_file_invalid, params.reason). */
export type SplitwiseFileProblem =
  | 'empty'
  | 'malformed'
  | 'not_splitwise'
  | 'too_large'
  | 'too_many_rows'
  | 'too_many_columns'
  | 'cell_too_long'
  | 'duplicate_member'
  | 'no_total_row';

/** Actions on an import that only carry its version. */
export type SplitwiseAction = 'confirm' | 'undo' | 'discard';
