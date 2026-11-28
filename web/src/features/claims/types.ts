import type { components } from '@/shared/api/schema';

/** Reimbursement Claims types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type Claim = Schemas['ClaimDTO'];
export type ClaimSummary = Schemas['ClaimSummaryDTO'];
export type ClaimItem = Schemas['ClaimItemDTO'];
export type ClaimPayment = Schemas['ClaimPaymentDTO'];
export type ClaimEvent = Schemas['ClaimEventDTO'];
export type ClaimPack = Schemas['ClaimPackDTO'];
export type ClaimTotals = Schemas['ClaimTotals'];
export type ClaimStatus = ClaimSummary['status'];
export type ClaimAction = Claim['actions'][number];
export type ClaimInput = Schemas['ClaimInput'];
export type ClaimPatch = Schemas['ClaimPatch'];
export type ClaimItemsInput = Schemas['ClaimItemsInput'];
export type ClaimApproveInput = Schemas['ClaimApproveInput'];
export type ClaimItemDecision = Schemas['ClaimItemDecision'];
export type ClaimPaymentInput = Schemas['ClaimPaymentInput'];
export type ClaimCloseInput = Schemas['ClaimCloseInput'];
export type ClaimPackPart = Schemas['ClaimPackInput']['parts'][number];
export type ClaimPaymentCandidate = Schemas['ClaimPaymentCandidate'];
export type ClaimsSummary = Schemas['ClaimsSummaryDTO'];
export type ClaimSettings = Schemas['ClaimSettingsDTO'];
export type ClaimSettingsPatch = Schemas['ClaimSettingsPatch'];
export type ClaimPayer = Schemas['ClaimPayerDTO'];
export type ReimbursableExpense = Schemas['ReimbursableExpenseDTO'];
export type ReimbursableStatus = ReimbursableExpense['status'];
export type MarkResult = Schemas['ReimbursableMarkResult'];
export type FileAccess = Schemas['Access'];

/** The list tabs: drafts, waiting for money, paid and closed (and cancelled). */
export type ClaimView = 'open' | 'submitted' | 'paid' | 'cancelled' | 'all';
