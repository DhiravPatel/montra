import type { components } from '@/shared/api/schema';

/** Cash-flow Forecast types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type CashForecast = Schemas['CashForecast'];
export type ForecastAccount = Schemas['CashForecastAccount'];
export type ForecastCurrency = Schemas['CashForecastCurrency'];
export type ForecastDay = Schemas['CashForecastDay'];
export type ForecastItem = Schemas['CashForecastItem'];
export type ExcludedItem = Schemas['CashForecastExcludedItem'];
export type ExcludedCounts = Schemas['CashForecastExcludedCounts'];
export type LowStretch = Schemas['CashForecastLowStretch'];
export type WhatIfInput = Schemas['CashForecastWhatIfInput'];
export type WhatIfItem = Schemas['CashForecastWhatIfItem'];
export type SafeToSpend = Schemas['SafeToSpend'];
export type SafeToSpendItem = Schemas['SafeToSpendItem'];
export type SafeToSpendSummary = Schemas['SafeToSpendSummary'];
export type ForecastSettings = Schemas['CashForecastSettings'];
export type ForecastAccountSetting = Schemas['CashForecastAccountSetting'];
export type ForecastSettingsInput = Schemas['CashForecastSettingsInput'];
export type ForecastAccountSettingInput = Schemas['CashForecastAccountSettingInput'];
export type PlannedItem = Schemas['PlannedItem'];
export type PlannedItemInput = Schemas['PlannedItemInput'];
export type PlannedItemPatch = Schemas['PlannedItemPatch'];
export type PlannedItemDoneInput = Schemas['PlannedItemDoneInput'];
export type LinkCandidate = Schemas['PlannedItemLinkCandidate'];

export type HorizonDays = CashForecast['horizon_days'];
export type SourceKind = ForecastItem['source_kind'];
export type ExcludedReason = ExcludedItem['reason'];
export type NoteCode = CashForecast['note_codes'][number];
export type AmountBasis = ForecastItem['amount_basis'];
export type AccountSource = ForecastItem['account_source'];
export type PlannedState = PlannedItem['state'];
export type PlannedDirection = PlannedItem['direction'];
export type PlannedStatusFilter = 'open' | 'done' | 'all';

export const HORIZONS: readonly HorizonDays[] = [30, 60, 90];
