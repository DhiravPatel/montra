import {
  accountPath,
  budgetPath,
  merchantPath,
  paths,
  priceBookProductPath,
  recurringPath,
  subscriptionPath,
  transactionPath,
  withQuery,
} from '@/shared/config/paths';
import type { MessageKey } from '@/shared/i18n/types';
import { humanizeSubtype } from './labels';
import type { Context } from './messages';
import { formatMonth } from './messages';
import { type NoteSpec, noteText, paramsOf } from './notes';
import type { EvidenceRef, EvidenceRefType, Insight, Seasonality } from './types';

/*
 * "Why am I seeing this": the seasonality note and the records an insight
 * cites (`evidence_refs`, always the person's own). Links carry IDs and
 * dates only.
 */

/** How the insight compares with the same time in earlier years. */
export const SEASONALITY_SPECS: Readonly<Record<string, NoteSpec>> = {
  seasonal_pattern: [
    { key: 'insights.seasonality.seasonal_pattern', params: { reference: 'money' } },
    { key: 'insights.seasonality.seasonal_pattern.plain' },
  ],
  above_seasonal_pattern: [
    {
      key: 'insights.seasonality.above_seasonal_pattern',
      params: { reference: 'money', tolerance_percent: 'count' },
    },
    { key: 'insights.seasonality.above_seasonal_pattern.plain' },
  ],
  no_seasonal_pattern: [
    { key: 'insights.seasonality.no_seasonal_pattern', count: 'years_compared' },
    { key: 'insights.seasonality.no_seasonal_pattern.plain' },
  ],
  seasonal_history_insufficient: [
    {
      key: 'insights.seasonality.seasonal_history_insufficient',
      params: { required_months: 'count', history_months: 'count' },
    },
    { key: 'insights.seasonality.seasonal_history_insufficient.plain' },
  ],
};

/** The seasonality note in the interface language (the code in words when unknown). */
export function seasonalityText(season: Seasonality, context: Context): string {
  return noteText(SEASONALITY_SPECS, season.code, season.params, context);
}

/** "Compared with: November 2025, November 2024", or null without months. */
export function seasonalityMonths(season: Seasonality, context: Context): string | null {
  const raw = paramsOf(season.params).reference_months;
  const list: unknown[] = Array.isArray(raw) ? raw : [];
  const months = list
    .map((value) => (typeof value === 'string' ? formatMonth(value, context.locale) : null))
    .filter((value): value is string => value !== null);
  if (months.length === 0) return null;
  return context.t('insights.seasonality.months', { months: months.join(', ') });
}

export const refTypeLabel: Readonly<Record<EvidenceRefType, MessageKey>> = {
  transaction: 'insights.ref.type.transaction',
  subscription: 'insights.ref.type.subscription',
  subscription_event: 'insights.ref.type.subscription_event',
  recurring_rule: 'insights.ref.type.recurring_rule',
  recurring_occurrence: 'insights.ref.type.recurring_occurrence',
  budget: 'insights.ref.type.budget',
  category: 'insights.ref.type.category',
  merchant: 'insights.ref.type.merchant',
  account: 'insights.ref.type.account',
  tracked_product: 'insights.ref.type.tracked_product',
  price_point: 'insights.ref.type.price_point',
};

export interface CitedRecord {
  key: string;
  type: EvidenceRefType;
  id: string;
  /** A name the insight gives the record (subscription, category, bill), if any. */
  name: string | null;
  /** Where the record opens; null for records without a page. */
  to: string | null;
}

function text(value: unknown): string | null {
  return typeof value === 'string' && value.trim() ? value.trim() : null;
}

/** Names the insight itself gives its records (no extra requests). */
function namesOf(insight: Insight): Map<string, string> {
  const names = new Map<string, string>();
  for (const input of insight.savings?.calculation.inputs ?? []) {
    const name = text(paramsOf(input.params).name) ?? text(paramsOf(input.params).category_name);
    if (input.ref && name && !names.has(input.ref.id)) names.set(input.ref.id, name);
  }
  const params = paramsOf(insight.message_params);
  const pairs: readonly (readonly [idKey: string, nameKey: string])[] = [
    ['category_id', 'category_name'],
    ['recurring_rule_id', 'name'],
    ['subscription_id', 'name'],
    ['merchant_id', 'merchant_name'],
    ['budget_id', 'budget_name'],
    ['tracked_product_id', 'product_name'],
  ];
  for (const [idKey, nameKey] of pairs) {
    const id = text(params[idKey]);
    const name = text(params[nameKey]);
    if (id && name && !names.has(id)) names.set(id, name);
  }
  return names;
}

function linkOf(ref: EvidenceRef, insight: Insight): string | null {
  switch (ref.type) {
    case 'transaction':
      return transactionPath(ref.id);
    case 'subscription':
      return subscriptionPath(ref.id);
    case 'recurring_rule':
      return recurringPath(ref.id);
    case 'budget':
      return budgetPath(ref.id);
    case 'merchant':
      return merchantPath(ref.id);
    case 'account':
      return accountPath(ref.id);
    case 'tracked_product':
      return priceBookProductPath(ref.id);
    case 'price_point': {
      // A price opens its product's page (the insight names the product).
      const product = text(paramsOf(insight.message_params).tracked_product_id);
      return product ? priceBookProductPath(product) : null;
    }
    case 'category':
      return withQuery(paths.transactions, {
        category_id: ref.id,
        ...(insight.period_start && insight.period_end
          ? { range: 'custom', from: insight.period_start, to: insight.period_end }
          : {}),
      });
    default:
      return null;
  }
}

/** The records an insight cites, with names and links where the client has them. */
export function citedRecords(insight: Insight): CitedRecord[] {
  const names = namesOf(insight);
  return (insight.evidence_refs ?? []).map((ref) => ({
    key: `${ref.type}:${ref.id}`,
    type: ref.type,
    id: ref.id,
    name: names.get(ref.id) ?? null,
    to: linkOf(ref, insight),
  }));
}

/** A record in words: "Subscription: Prime", or "Transaction: record 1a2b3c4d". */
export function recordText(record: CitedRecord, context: Context): string {
  const key = refTypeLabel[record.type] as MessageKey | undefined;
  const type = key ? context.t(key) : humanizeSubtype(record.type);
  if (record.name) return context.t('insights.ref.named', { type, name: record.name });
  return context.t('insights.ref.record', { type, id: record.id.slice(0, 8) });
}
