import type { components } from '@/shared/api/schema';

/** Lend & Borrow types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type Iou = Schemas['IOUDTO'];
export type IouDetail = Schemas['IOUDetailDTO'];
export type IouStatus = Iou['status'];
export type IouRole = Iou['my_role'];
export type IouActions = Schemas['IOUActions'];
export type IouCalculation = Schemas['IOUCalculationDTO'];
export type IouSegment = Schemas['IOUSegmentDTO'];
export type IouRepayment = Schemas['IOURepaymentDTO'];
export type IouForgiveness = Schemas['IOUForgivenessDTO'];
export type IouProposal = Schemas['IOUProposalDTO'];
export type IouProposalChanges = Schemas['IOUProposalChanges'];
export type IouInput = Schemas['IOUInput'];
export type IouPatch = Schemas['IOUPatch'];
export type IouProposalInput = Schemas['IOUProposalInput'];
export type IouRepaymentInput = Schemas['IOURepaymentInput'];
export type IouRepaymentActionInput = Schemas['IOURepaymentActionInput'];
export type ItemLoan = Schemas['ItemLoanDTO'];
export type ItemLoanStatus = ItemLoan['status'];
export type ItemCondition = ItemLoan['condition_lent'];
export type ItemLoanInput = Schemas['ItemLoanInput'];
/** A Things I Own item that can be lent (the picker when lending a thing). */
export type OwnedItemChoice = Schemas['OwnedItem'];
export type ItemLoanPatch = Schemas['ItemLoanPatch'];
export type ItemLoanReturnInput = Schemas['ItemLoanReturnInput'];
export type ItemLoanCloseInput = Schemas['ItemLoanCloseInput'];
export type ItemLoanProposal = Schemas['ItemLoanProposalDTO'];
export type ItemLoanProposalInput = Schemas['ItemLoanProposalInput'];
/** One of your transactions that could stand for your side of a loan or repayment. */
export type LendingCandidate = Schemas['LendingCandidate'];
export type DeclinedTransferAction = Schemas['IOUDeclinedTransferInput']['action'];

/**
 * Where you record your side of a loan or repayment: a new lending transfer
 * in an account, or one of your existing transactions (re-typed to a
 * lending transfer). Neither: nothing is recorded in your accounts.
 */
export type LinkTarget =
  | { kind: 'account'; accountId: string }
  | { kind: 'transaction'; transactionId: string }
  | { kind: 'none' };
export type LendBorrowSummary = Schemas['LendBorrowSummaryDTO'];
export type LendBorrowTotals = Schemas['LendBorrowTotalsDTO'];
export type LendBorrowPerson = Schemas['LendBorrowPersonDTO'];
export type PersonRef = Schemas['LendBorrowPersonRef'];
export type TimelineEntry = Schemas['LendBorrowTimelineEntryDTO'];
export type GroupConversionInput = Schemas['LendBorrowGroupConversionInput'];
export type Direction = IouInput['direction'];

export type IouTab = 'money' | 'settled' | 'all';
export type ItemTab = 'open' | 'closed' | 'all';

/** Whose records to list: a friend on Montra (user_id) or a typed name (private records). */
export interface PersonQuery {
  userId?: string;
  name?: string;
}

/** A friend who can share a record (GET /connections). */
export type FriendProfile = Schemas['PublicProfile'];
