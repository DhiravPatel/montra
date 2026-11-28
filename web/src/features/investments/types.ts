import type { components } from '@/shared/api/schema';

/** Investments & Net Worth types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type Holding = Schemas['HoldingDTO'];
export type HoldingDetail = Schemas['HoldingDetailDTO'];
export type HoldingInput = Schemas['HoldingInput'];
export type HoldingPatch = Schemas['HoldingPatch'];
export type HoldingType = Holding['holding_type'];
export type HoldingStatus = Holding['status'];
export type GoldForm = NonNullable<Holding['gold_form']>;
export type HoldingMatureInput = Schemas['HoldingMatureInput'];
export type InvestmentFlow = Schemas['InvestmentFlowDTO'];
export type FlowKind = InvestmentFlow['kind'];
export type InvestmentFlowInput = Schemas['InvestmentFlowInput'];
export type InvestmentValue = Schemas['InvestmentValueDTO'];
export type InvestmentValueInput = Schemas['InvestmentValueInput'];
export type InvestmentXIRR = Schemas['InvestmentXIRR'];
export type InvestmentMaturity = Schemas['InvestmentMaturity'];
export type InvestmentCalcInput = Schemas['InvestmentCalcInput'];
export type InvestmentCalcResult = Schemas['InvestmentCalcResult'];
export type InvestmentLinkCandidate = Schemas['InvestmentLinkCandidate'];
export type InvestmentSIPSuggestions = Schemas['InvestmentSIPSuggestions'];
export type InvestmentSettings = Schemas['InvestmentSettings'];
export type Portfolio = Schemas['Portfolio'];
export type PortfolioCurrency = Schemas['PortfolioCurrency'];
export type ConvertedTotal = Schemas['ConvertedTotal'];
export type NetWorthTimeline = Schemas['NetWorthTimeline'];
export type NetWorthPoint = Schemas['NetWorthPoint'];
export type NetWorthParts = Schemas['NetWorthParts'];
export type NetWorthBreakdown = Schemas['NetWorthBreakdown'];
export type Compounding = Exclude<NonNullable<InvestmentCalcInput['compounding']>, ''>;
