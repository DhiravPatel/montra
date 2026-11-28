import type { components } from '@/shared/api/schema';

/** Tax Saver Tracker types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type TaxYears = Schemas['TaxYears'];
export type TaxYearListItem = Schemas['TaxYearListItem'];
export type TaxYearOverview = Schemas['TaxYearOverview'];
export type TaxYearWarning = TaxYearOverview['warnings'][number];
export type TaxCategoryRow = Schemas['TaxCategoryRow'];
export type TaxCategory = TaxCategoryRow['category'];
export type TaxLimitsInfo = Schemas['TaxLimitsInfo'];
export type TaxExplanation = Schemas['TaxExplanation'];
export type TaxSource = Schemas['TaxSource'];
export type TaxSourceLine = Schemas['TaxSourceLine'];
export type TaxSourceDecision = Schemas['TaxSourceDecision'];
export type TaxEntry = Schemas['TaxEntry'];
export type TaxEntryDetail = Schemas['TaxEntryDetail'];
export type TaxEntryInput = Schemas['TaxEntryInput'];
export type TaxEntryUpdate = Schemas['TaxEntryUpdate'];
export type TaxEntryList = Schemas['TaxEntryList'];
export type TaxProof = Schemas['TaxProof'];
export type TaxDocument = Schemas['TaxDocument'];
export type TaxDocumentList = Schemas['TaxDocumentList'];
export type TaxRentReceiptsInput = Schemas['TaxRentReceiptsInput'];
export type TaxSaverSettings = Schemas['TaxSaverSettings'];
export type TaxSaverSettingsInput = Schemas['TaxSaverSettingsInput'];
export type TaxSaverSummary = Schemas['TaxSaverSummary'];
export type CheckupFor = NonNullable<TaxEntry['checkup_for']>;
export type DonationEligibility = NonNullable<TaxEntry['donation_eligibility']>;
export type RentFrequency = TaxRentReceiptsInput['frequency'];
export type DocumentFile = Schemas['TaxDocumentAccessInput']['file'];
