import type {
  HealthCheck,
  HealthCheckSummary,
  HealthMeasure,
  HealthMeasureHistory,
  HealthSettings,
  HealthThresholdSet,
  HealthThresholds,
  MeasureKey,
} from '@/features/health-check/types';
import { ACCOUNT_CARD, ACCOUNT_CASH, ACCOUNT_USD, money } from './financeFixtures';

/** Money Health Check fixtures shaped like the contract (tests only). */

export const HC_TODAY = '2026-11-28';
export const CAT_RENT = 'c0c0c0c0-0000-4000-8000-000000000001';
export const CAT_GROCERIES = 'c0c0c0c0-0000-4000-8000-000000000002';
export const CAT_FUN = 'c0c0c0c0-0000-4000-8000-000000000003';
export const SNAPSHOT_1 = '5a5a5a5a-0000-4000-8000-000000000001';
export const SNAPSHOT_2 = '5a5a5a5a-0000-4000-8000-000000000002';

const ratio = (good: number, attention: number, lower = false): HealthThresholdSet => ({
  unit: 'percent_bp',
  direction: lower ? 'lower_is_better' : 'higher_is_better',
  good_bp: good,
  attention_bp: attention,
  is_default: true,
});

export function defaultThresholds(): HealthThresholds {
  return {
    cushion: {
      unit: 'months',
      direction: 'higher_is_better',
      good_months: '6.00',
      attention_months: '3.00',
      is_default: true,
    },
    savings_rate: ratio(2000, 1000),
    debt_load: ratio(3000, 4000, true),
    card_utilization: ratio(3000, 5000, true),
    budgets_kept: ratio(8000, 5000),
    bills_on_time: ratio(9500, 8000),
    cover_on_record: {
      unit: 'cover_kinds',
      direction: 'higher_is_better',
      required: ['health', 'life'],
      is_default: true,
    },
    records_up_to_date: {
      unit: 'days_and_share',
      direction: 'lower_is_better',
      good_days: 7,
      good_uncategorized_bp: 500,
      attention_days: 30,
      is_default: true,
    },
  };
}

const months = { code: 'last_3_full_months', from: '2026-08-01', to: '2026-10-31' } as const;
const today = { code: 'today', from: HC_TODAY, to: HC_TODAY } as const;

/** One measure of each key, as the worked example in the API test. */
export function makeMeasure(
  key: MeasureKey,
  overrides: Partial<HealthMeasure> = {},
): HealthMeasure {
  const th = defaultThresholds()[key];
  const base: HealthMeasure = {
    key,
    band: 'good',
    rounding: th.direction === 'lower_is_better' ? 'up' : 'down',
    thresholds: th,
    formula_code: `${key}_v1`,
    formula: 'English formula',
    inputs: [],
    period: months,
    not_included: [],
    link: '/accounts',
  };
  switch (key) {
    case 'cushion':
      return {
        ...base,
        band: 'watch',
        value_months: '4.87',
        inputs: [
          { label_code: 'liquid_balance', amount: money('194848.50'), link: '/accounts' },
          { label_code: 'essential_spending', amount: money('120001.50'), link: '/analytics' },
          { label_code: 'months_counted', count: 3, link: '/analytics' },
          { label_code: 'months_recorded', count: 3, link: '/transactions' },
        ],
        parts: [
          {
            kind: 'account',
            id: ACCOUNT_CASH,
            label: 'Wallet',
            amount: money('19850.00'),
            link: `/accounts/${ACCOUNT_CASH}`,
          },
        ],
        not_included: ['EUR'],
        ...overrides,
      };
    case 'savings_rate':
      return {
        ...base,
        value_bp: 3499,
        link: '/analytics',
        inputs: [
          { label_code: 'income', amount: money('300000.00'), link: '/analytics' },
          { label_code: 'spending', amount: money('195001.50'), link: '/analytics' },
        ],
        ...overrides,
      };
    case 'debt_load':
      return {
        ...base,
        value_bp: 1600,
        link: '/loans',
        inputs: [
          { label_code: 'monthly_emis', amount: money('15000.00'), link: '/loans' },
          { label_code: 'card_minimum_dues', amount: money('1000.00'), link: '/cards' },
        ],
        parts: [
          {
            kind: 'card',
            id: ACCOUNT_CARD,
            label: 'Regalia',
            amount: money('1000.00'),
            link: `/cards/${ACCOUNT_CARD}`,
          },
          {
            kind: 'loan',
            id: ACCOUNT_USD,
            label: 'Card EMI',
            amount: money('1805.00'),
            note_code: 'billed_to_card',
            link: `/loans/${ACCOUNT_USD}`,
          },
        ],
        ...overrides,
      };
    case 'card_utilization':
      return { ...base, value_bp: 2000, period: today, link: '/cards', ...overrides };
    case 'budgets_kept':
      return {
        ...base,
        band: 'watch',
        value_bp: 6666,
        link: '/budgets',
        period: { code: 'last_3_closed_periods', from: '2026-08-01', to: '2026-10-31' },
        inputs: [
          { label_code: 'budget_periods_kept', count: 2, link: '/budgets' },
          { label_code: 'budget_periods', count: 3, link: '/budgets' },
        ],
        ...overrides,
      };
    case 'bills_on_time':
      return { ...base, band: 'attention', value_bp: 3333, link: '/planning/bills', ...overrides };
    case 'cover_on_record':
      return {
        ...base,
        band: 'watch',
        rounding: 'none',
        value_count: 1,
        value_of: 2,
        period: today,
        link: '/insurance',
        inputs: [
          { label_code: 'health_cover_recorded', count: 1, link: '/insurance' },
          { label_code: 'life_cover_recorded', count: 0, link: '/insurance' },
        ],
        ...overrides,
      };
    case 'records_up_to_date':
      return {
        ...base,
        band: 'watch',
        rounding: 'up',
        value_days: 0,
        uncategorized_bp: 5000,
        period: { code: 'last_30_days', from: '2026-10-30', to: HC_TODAY },
        link: '/transactions',
        ...overrides,
      };
  }
}

const KEYS: MeasureKey[] = [
  'cushion',
  'savings_rate',
  'debt_load',
  'card_utilization',
  'budgets_kept',
  'bills_on_time',
  'cover_on_record',
  'records_up_to_date',
];

export function makeHealthCheck(overrides: Partial<HealthCheck> = {}): HealthCheck {
  return {
    as_of: HC_TODAY,
    base_currency: 'INR',
    headline: { good: 3, shown: 8, watch: 4, attention: 1, not_enough_data: 0 },
    measures: KEYS.map((key) => makeMeasure(key)),
    reimbursement_view: 'net',
    liquid_source: 'default',
    settings_version: 1,
    snapshots: { saved_today: false, next_monthly_on: '2026-12-01', count: 0 },
    note_codes: ['rules_of_thumb', 'not_advice', 'base_currency_only'],
    ...overrides,
  };
}

/** Nothing recorded yet: every measure names its missing input. */
export function makeEmptyHealthCheck(): HealthCheck {
  const missing = (key: MeasureKey, reason: NonNullable<HealthMeasure['reason']>, link?: string) =>
    makeMeasure(key, {
      band: 'not_enough_data',
      reason,
      value_bp: undefined,
      value_months: undefined,
      value_days: undefined,
      uncategorized_bp: undefined,
      inputs: [],
      parts: undefined,
      not_included: [],
      ...(link ? { link } : {}),
    });
  return makeHealthCheck({
    headline: { good: 0, shown: 8, watch: 0, attention: 1, not_enough_data: 7 },
    measures: [
      missing('cushion', 'essential_categories_not_chosen', '/health/settings'),
      missing('savings_rate', 'months_not_recorded'),
      missing('debt_load', 'months_not_recorded'),
      missing('card_utilization', 'no_cards'),
      missing('budgets_kept', 'no_closed_budget_periods'),
      missing('bills_on_time', 'no_bills_due'),
      makeMeasure('cover_on_record', { band: 'attention', value_count: 0, value_of: 2 }),
      missing('records_up_to_date', 'no_transactions'),
    ],
  });
}

export function makeHealthSummary(overrides: Partial<HealthCheckSummary> = {}): HealthCheckSummary {
  return {
    as_of: HC_TODAY,
    headline: { good: 3, shown: 8, watch: 4, attention: 1, not_enough_data: 0 },
    attention: ['bills_on_time'],
    ...overrides,
  };
}

export function makeHealthSettings(overrides: Partial<HealthSettings> = {}): HealthSettings {
  return {
    thresholds: defaultThresholds(),
    defaults: defaultThresholds(),
    liquid_source: 'default',
    accounts: [
      {
        account_id: ACCOUNT_CASH,
        name: 'Wallet',
        account_type: 'cash',
        currency: 'INR',
        is_liability: false,
        liquid: true,
      },
      {
        account_id: ACCOUNT_USD,
        name: 'Travel',
        account_type: 'bank',
        currency: 'USD',
        is_liability: false,
        liquid: true,
      },
      {
        account_id: ACCOUNT_CARD,
        name: 'Regalia',
        account_type: 'credit_card',
        currency: 'INR',
        is_liability: true,
        liquid: false,
      },
    ],
    categories: [
      { category_id: CAT_RENT, name: 'Rent', essential: false },
      { category_id: CAT_GROCERIES, name: 'Groceries', essential: false },
      { category_id: CAT_FUN, name: 'Movies', parent_id: CAT_GROCERIES, essential: false },
    ],
    hidden_measures: [],
    notify_monthly: false,
    version: 0,
    ...overrides,
  };
}

export function makeHistory(overrides: Partial<HealthMeasureHistory> = {}): HealthMeasureHistory {
  const th = defaultThresholds().cushion;
  return {
    key: 'cushion',
    current: makeMeasure('cushion'),
    points: [
      {
        snapshot_id: SNAPSHOT_1,
        taken_on: '2026-10-01',
        kind: 'monthly',
        band: 'attention',
        value_months: '2.50',
        thresholds: th,
      },
      {
        snapshot_id: SNAPSHOT_2,
        taken_on: '2026-11-01',
        kind: 'monthly',
        band: 'watch',
        value_months: '4.87',
        thresholds: th,
      },
    ],
    ...overrides,
  };
}
