import type { components } from '@/shared/api/schema';

/** Money Health Check types generated from the OpenAPI contract (never hand-written). */
type Schemas = components['schemas'];

export type HealthCheck = Schemas['HealthCheck'];
export type HealthCheckSummary = Schemas['HealthCheckSummary'];
export type HealthMeasure = Schemas['HealthMeasure'];
export type HealthInput = Schemas['HealthInput'];
export type HealthPart = Schemas['HealthPart'];
export type HealthThresholdSet = Schemas['HealthThresholdSet'];
export type HealthThresholds = Schemas['HealthThresholds'];
export type HealthHeadline = Schemas['HealthHeadline'];
export type HealthSettings = Schemas['HealthCheckSettings'];
export type HealthSettingsInput = Schemas['HealthCheckSettingsInput'];
export type HealthThresholdsInput = Schemas['HealthThresholdsInput'];
export type HealthSnapshot = Schemas['HealthSnapshot'];
export type HealthSnapshotListItem = Schemas['HealthSnapshotListItem'];
export type HealthMeasureHistory = Schemas['HealthMeasureHistory'];
export type HealthHistoryPoint = Schemas['HealthHistoryPoint'];

export type MeasureKey = HealthMeasure['key'];
export type Band = HealthMeasure['band'];
export type Reason = NonNullable<HealthMeasure['reason']>;
export type InputLabel = HealthInput['label_code'];
export type PartNote = NonNullable<HealthPart['note_code']>;
export type PeriodCode = HealthMeasure['period']['code'];
export type FormulaCode = HealthMeasure['formula_code'];
export type NoteCode = HealthCheck['note_codes'][number];
export type CoverKind = NonNullable<HealthThresholdSet['required']>[number];

/** Display order (the server's). */
export const MEASURE_KEYS: readonly MeasureKey[] = [
  'cushion',
  'savings_rate',
  'debt_load',
  'card_utilization',
  'budgets_kept',
  'bills_on_time',
  'cover_on_record',
  'records_up_to_date',
];

export function isMeasureKey(value: string | undefined): value is MeasureKey {
  return value !== undefined && (MEASURE_KEYS as readonly string[]).includes(value);
}
