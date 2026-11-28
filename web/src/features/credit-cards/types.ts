import type { components } from '@/shared/api/schema';

/** Credit Card Manager types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type Card = Schemas['Card'];
export type CardDetail = Schemas['CardDetail'];
export type CardsOverview = Schemas['CardsOverview'];
export type CardsSummary = Schemas['CardsSummary'];
export type CardAccountOption = Schemas['CardAccountOption'];
export type CardManageInput = Schemas['CardManageInput'];
export type CardSettingsInput = Schemas['CardSettingsInput'];
export type CardUtilization = Schemas['CardUtilization'];
export type CardTxn = Schemas['CardTxn'];
export type CardTxnKind = CardTxn['kind'];
export type CardBoundaryTxn = Schemas['CardBoundaryTxn'];
export type CardCycleTotals = Schemas['CardCycleTotals'];
export type CardCurrentCycle = Schemas['CardCurrentCycle'];
export type CardStatementView = Schemas['CardStatementView'];
export type CardStatus = CardStatementView['status'];
export type CardStatementInput = Schemas['CardStatementInput'];
export type CardStatementEdit = Schemas['CardStatementEdit'];
export type CardStatementHistory = Schemas['CardStatementHistory'];
export type CardStatementRevision = Schemas['CardStatementRevision'];
export type CardVoidedStatement = Schemas['CardVoidedStatement'];
export type CardCycleComparison = Schemas['CardCycleComparison'];
export type CardExplanation = CardCycleComparison['explanation'][number];
export type CardCycleFees = Schemas['CardCycleFees'];
export type CardFee = Schemas['CardFee'];
export type CardFeeKind = CardFee['kind'];
export type CardFeeInput = Schemas['CardFeeInput'];
export type CardEMI = Schemas['CardEMI'];
export type CardEMIKind = CardEMI['kind'];
export type CardEMIInput = Schemas['CardEMIInput'];
export type TransferInput = Schemas['TransferInput'];
