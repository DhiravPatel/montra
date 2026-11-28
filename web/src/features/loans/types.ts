import type { components } from '@/shared/api/schema';

/** Loans & EMI Planner types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type Loan = Schemas['Loan'];
export type LoanDetail = Schemas['LoanDetail'];
export type LoanCardPurchase = Schemas['LoanCardPurchase'];
export type LoanType = Loan['loan_type'];
export type LoanState = Loan['state'];
export type LoanMethod = Loan['method'];
export type LoanInput = Schemas['LoanInput'];
export type LoanUpdate = Schemas['LoanUpdate'];
export type LoanPreview = Schemas['LoanPreview'];
export type LoanRow = Schemas['LoanRow'];
export type LoanInstallment = Schemas['LoanInstallment'];
export type InstallmentStatus = LoanInstallment['status'];
export type LoanSchedule = Schemas['LoanSchedule'];
export type LoanTotals = Schemas['LoanTotals'];
export type LoanAccountCheck = Schemas['LoanAccountCheck'];
export type LoanNoCost = Schemas['LoanNoCost'];
export type LoanEvent = Schemas['LoanEvent'];
export type LoanEventKind = LoanEvent['kind'];
export type LoanEventMode = NonNullable<LoanEvent['mode']>;
export type LoanEventInput = Schemas['LoanEventInput'];
export type LoanEventCreate = Schemas['LoanEventCreate'];
export type LoanComparison = Schemas['LoanComparison'];
export type LoanScenario = Schemas['LoanScenario'];
export type LoanExplanation = Schemas['LoanExplanation'];
export type LoanExplainInput = Schemas['LoanExplainInput'];
export type LoanWarning = LoanDetail['warnings'][number];
export type LoanTimelineEntry = Schemas['LoanTimelineEntry'];
export type LoanFinancialYears = Schemas['LoanFinancialYears'];
export type LoanSuggestions = Schemas['LoanSuggestions'];
export type LoanSuggestion = Schemas['LoanSuggestion'];
export type LoanCandidate = Schemas['LoanCandidate'];
export type LoanLink = Schemas['LoanLink'];
export type LoanLinkInput = Schemas['LoanLinkInput'];
export type LoanLinksCreate = Schemas['LoanLinksCreate'];
export type LoanLenderCSVResult = Schemas['LoanLenderCSVResult'];
export type LoanLenderRowInput = Schemas['LoanLenderRowInput'];
export type LoanLenderSummary = Schemas['LoanLenderSummary'];
export type LoansSummary = Schemas['LoansSummary'];
export type LoanPlannerSetup = Schemas['LoanPlannerSetup'];
export type LoanPlannerDebt = Schemas['LoanPlannerDebt'];
export type LoanPlannerInput = Schemas['LoanPlannerInput'];
export type LoanPlannerResult = Schemas['LoanPlannerResult'];
export type LoanPlannerStrategy = Schemas['LoanPlannerStrategy'];
export type PlannerStrategy = LoanPlannerInput['strategy'];
export type LoanCardTermsInput = Schemas['LoanCardTermsInput'];

/** The list filter (the API's `status` query). */
export type LoanListStatus = 'active' | 'closed' | 'archived' | 'all';
