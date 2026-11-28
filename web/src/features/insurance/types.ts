import type { components } from '@/shared/api/schema';

/** Insurance Tracker types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type Policy = Schemas['InsurancePolicy'];
export type PolicyDetail = Schemas['InsurancePolicyDetail'];
export type PolicyInput = Schemas['InsurancePolicyInput'];
export type PolicyPatch = Schemas['InsurancePolicyPatch'];
export type PolicyKind = Policy['kind'];
export type PolicyStatus = Policy['status'];
export type PolicyTerm = Schemas['InsurancePolicyTerm'];
export type Frequency = NonNullable<PolicyTerm['frequency']>;
export type PremiumDue = Schemas['InsurancePremiumDue'];
export type DueState = PremiumDue['state'];
export type PremiumPayment = Schemas['InsurancePremiumPayment'];
export type PremiumPayInput = Schemas['InsurancePremiumPayInput'];
export type PremiumCandidate = Schemas['InsurancePremiumCandidate'];
export type RenewInput = Schemas['InsurancePolicyRenewInput'];
export type EndInput = Schemas['InsurancePolicyEndInput'];
export type EndStatus = EndInput['status'];
export type Claim = Schemas['InsuranceClaim'];
export type ClaimStatus = Claim['status'];
export type ClaimInput = Schemas['InsuranceClaimInput'];
export type ClaimPatch = Schemas['InsuranceClaimPatch'];
export type InsuranceDocument = Schemas['InsuranceDocument'];
export type Overview = Schemas['InsuranceOverview'];
export type Cover = Schemas['InsuranceCover'];
export type CoverFigure = Schemas['InsuranceCoverFigure'];
export type PremiumsPerYear = Schemas['InsurancePremiumsPerYear'];
export type UpcomingPremium = Schemas['InsuranceUpcomingPremium'];
export type EndingPolicy = Schemas['InsuranceEndingPolicy'];
export type InsuranceSummary = Schemas['InsuranceSummary'];
export type InsuranceSettings = Schemas['InsuranceSettings'];
export type InsuranceSettingsInput = Schemas['InsuranceSettingsInput'];
export type CoverTargetInput = Schemas['InsuranceCoverTargetInput'];
