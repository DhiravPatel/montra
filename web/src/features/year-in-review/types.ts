import type { components } from '@/shared/api/schema';

/** Year in Review types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type YearReviewOverview = Schemas['YearReviewOverview'];
export type YearReviewPeriod = Schemas['YearReviewPeriod'];
export type YearReviewSettings = Schemas['YearReviewSettings'];
export type YearReviewSettingsInput = Schemas['YearReviewSettingsInput'];
export type YearReviewRecap = Schemas['YearReviewRecap'];
export type YearReviewMoney = Schemas['YearReviewMoney'];
export type YearReviewRanked = Schemas['YearReviewRanked'];
export type YearReviewMonths = Schemas['YearReviewMonths'];
export type YearReviewNoSpend = Schemas['YearReviewNoSpend'];
export type YearReviewSubscriptions = Schemas['YearReviewSubscriptions'];
export type YearReviewCount = Schemas['YearReviewCount'];
export type YearReviewKept = Schemas['YearReviewKept'];
export type YearReviewGroups = Schemas['YearReviewGroups'];
export type YearReviewCash = Schemas['YearReviewCash'];
export type YearReviewInterest = Schemas['YearReviewInterest'];
export type YearReviewNetWorth = Schemas['YearReviewNetWorth'];
export type YearReviewRecovered = Schemas['YearReviewRecovered'];
export type YearReviewExplanation = Schemas['YearReviewExplanation'];
export type RecapSection = YearReviewRecap['sections'][number];
export type RecapFigure = YearReviewExplanation['figure'];
export type PeriodKind = YearReviewPeriod['kind'];
