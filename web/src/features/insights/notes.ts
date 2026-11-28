import type { MessageKey, Translate } from '@/shared/i18n/types';
import { humanizeSubtype } from './labels';
import { type Context, type ParamType, readParam } from './messages';

/*
 * Coded notes (savings inputs, steps, assumptions, trade-offs and the
 * seasonality note) arrive as a stable code plus the values it refers to.
 * Each known code has one or more templates, tried in order: the first
 * whose values are all present wins, so a note missing an optional value
 * still reads well. A code this client does not know is shown as its
 * words ("new_code" → "New code"), never as an error.
 */

export interface NoteVariant {
  key: MessageKey;
  /** Placeholders of the template and how to read them from the params. */
  params?: Readonly<Record<string, ParamType>>;
  /** The param that picks the plural form; the template shows it as `{count}`. */
  count?: string;
}

export type NoteSpec = readonly NoteVariant[];

export type NoteParams = Readonly<Record<string, unknown>>;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/** A params object, or an empty one for anything else. */
export function paramsOf(value: unknown): NoteParams {
  return isRecord(value) ? value : {};
}

/** Recurring and subscription frequencies (`monthly`, `biweekly`, …) in words. */
const frequencyKeys: Readonly<Record<string, MessageKey>> = {
  daily: 'insights.frequency.daily',
  weekly: 'insights.frequency.weekly',
  biweekly: 'insights.frequency.biweekly',
  monthly: 'insights.frequency.monthly',
  bimonthly: 'insights.frequency.bimonthly',
  quarterly: 'insights.frequency.quarterly',
  semiannual: 'insights.frequency.semiannual',
  yearly: 'insights.frequency.yearly',
  custom: 'insights.frequency.custom',
};

/** "every {count} weeks" for a custom schedule's interval unit. */
const intervalKeys: Readonly<Record<string, MessageKey>> = {
  day: 'insights.frequency.every.day',
  week: 'insights.frequency.every.week',
  month: 'insights.frequency.every.month',
  year: 'insights.frequency.every.year',
};

const budgetPeriodKeys: Readonly<Record<string, MessageKey>> = {
  weekly: 'insights.budgetPeriod.weekly',
  monthly: 'insights.budgetPeriod.monthly',
  annual: 'insights.budgetPeriod.annual',
};

/** How often something is paid, in words; null for a value this client does not know. */
export function frequencyText(params: NoteParams, field: string, t: Translate): string | null {
  const value = params[field];
  if (typeof value !== 'string') return null;
  if (value === 'custom') {
    const count = params.interval_count;
    const unit = params.interval_unit;
    const key = typeof unit === 'string' ? intervalKeys[unit] : undefined;
    if (key && typeof count === 'number' && Number.isInteger(count) && count > 0) {
      return t(key, { count });
    }
  }
  const key = frequencyKeys[value];
  return key ? t(key) : null;
}

/**
 * The params with enum values (frequencies, budget periods) replaced by
 * their words, read as text by the templates. Unknown values are dropped,
 * so the template falls back to a variant without them.
 */
function localizeEnums(params: NoteParams, t: Translate): NoteParams {
  const out: Record<string, unknown> = { ...params };
  for (const field of ['frequency', 'billing_frequency']) {
    if (field in out) out[field] = frequencyText(params, field, t);
  }
  if ('budget_period' in out) {
    const value = params.budget_period;
    const key = typeof value === 'string' ? budgetPeriodKeys[value] : undefined;
    out.budget_period = key ? t(key) : null;
  }
  return out;
}

function fillVariant(variant: NoteVariant, params: NoteParams, context: Context): string | null {
  const values: Record<string, string | number> = {};
  for (const [name, type] of Object.entries(variant.params ?? {})) {
    const value = readParam(params[name], type, context);
    if (value === null) return null;
    values[name] = value;
  }
  if (variant.count) {
    const count = readParam(params[variant.count], 'count', context);
    if (typeof count !== 'number') return null;
    values.count = count;
  }
  return context.t(variant.key, values);
}

/** The note for `code` in the interface language, or the code in words when unknown. */
export function noteText(
  specs: Readonly<Record<string, NoteSpec>>,
  code: string,
  rawParams: unknown,
  context: Context,
): string {
  const spec = Object.hasOwn(specs, code) ? specs[code] : undefined;
  if (spec) {
    const params = localizeEnums(paramsOf(rawParams), context.t);
    for (const variant of spec) {
      const text = fillVariant(variant, params, context);
      if (text !== null) return text;
    }
  }
  return humanizeSubtype(code);
}
