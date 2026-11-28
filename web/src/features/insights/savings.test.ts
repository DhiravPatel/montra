import { describe, expect, it } from 'vitest';
import en from '@/shared/i18n/locales/en/insights';
import hi from '@/shared/i18n/locales/hi/insights';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import { citedRecords, recordText, SEASONALITY_SPECS, seasonalityText } from './explain';
import { knowsMessageCode, readParam } from './messages';
import type { NoteSpec } from './notes';
import {
  ASSUMPTION_SPECS,
  assumptionText,
  INPUT_SPECS,
  inputText,
  opLabel,
  projectionLabel,
  STEP_SPECS,
  TRADE_OFF_SPECS,
  tradeOffText,
} from './savings';
import type { Insight } from './types';

type Catalog = Readonly<Record<string, string | Readonly<Record<string, string>>>>;

/** A translator over one catalog (plural forms picked by `count`, like the app's). */
function translator(catalog: Catalog, locale: string): Translate {
  const rules = new Intl.PluralRules(locale);
  return (key: MessageKey, params?: Record<string, string | number>) => {
    const message = catalog[key];
    if (message === undefined) return `MISSING ${key}`;
    const count = typeof params?.count === 'number' ? params.count : 0;
    const template =
      typeof message === 'string'
        ? message
        : (message[rules.select(count)] ?? message.other ?? Object.values(message)[0] ?? '');
    return template.replace(/\{(\w+)\}/g, (match, name: string) =>
      params?.[name] === undefined ? match : String(params[name]),
    );
  };
}

const ctx = (catalog: Catalog, locale: string) => ({ t: translator(catalog, locale), locale });

const money = (amount: string, currency = 'INR') => ({
  amount,
  amount_minor: Math.round(Number(amount) * 100),
  currency,
});

const ALL_SPECS: readonly (readonly [string, Readonly<Record<string, NoteSpec>>])[] = [
  ['input', INPUT_SPECS],
  ['step', STEP_SPECS],
  ['assumption', ASSUMPTION_SPECS],
  ['trade-off', TRADE_OFF_SPECS],
  ['seasonality', SEASONALITY_SPECS],
];

/** Every code the API documents for savings and seasonality (docs/API.md). */
const DOCUMENTED = {
  input: [
    'subscription_price',
    'period_overspend',
    'month_total',
    'usual_month_total',
    'payment',
    'previous_payment',
  ],
  step: [
    'monthly_equivalent',
    'total',
    'monthly_total',
    'saving',
    'total_overspend',
    'per_period_average',
    'usual_month',
    'increase',
    'monthly_average',
  ],
  assumption: [
    'past_records_only',
    'not_guaranteed',
    'same_currency_only',
    'monthly_equivalent_from_billing_frequency',
    'prices_as_recorded',
    'no_price_changes',
    'trial_counted_at_post_trial_price',
    'future_periods_like_average',
    'monthly_equivalent_from_budget_period',
    'spending_kept_within_limit',
    'overlap_by_category_only',
    'cancel_cheapest_only',
    'usual_is_median_of_months',
    'spending_returns_to_usual',
    'earlier_amount_obtainable',
    'increase_continues',
    'monthly_equivalent_from_frequency',
    'fees_continue_at_average',
    'fees_avoidable_unknown',
  ],
  'trade-off': [
    'stops_future_renewals_only',
    'lose_access_to_service',
    'cancellation_fees_unknown',
    'spending_less_means_doing_without',
    'raising_limit_instead_removes_prompt',
    'services_may_differ',
    'shared_plan_unknown',
    'one_off_costs_may_explain',
    'switching_provider_effort',
    'lower_plan_fewer_features',
    'some_fees_unavoidable',
    'may_need_balance_or_plan_change',
  ],
  seasonality: [
    'seasonal_pattern',
    'above_seasonal_pattern',
    'no_seasonal_pattern',
    'seasonal_history_insufficient',
  ],
} as const;

describe('savings and seasonality codes', () => {
  it('knows every documented code, each with English and Hindi text', () => {
    for (const [group, specs] of ALL_SPECS) {
      expect(Object.keys(specs).sort()).toEqual(
        [...DOCUMENTED[group as keyof typeof DOCUMENTED]].sort(),
      );
      for (const spec of Object.values(specs)) {
        for (const variant of spec) {
          expect(en, variant.key).toHaveProperty([variant.key]);
          expect(hi, variant.key).toHaveProperty([variant.key]);
        }
      }
    }
    for (const code of [
      'overlapping_subscriptions',
      'category_above_median',
      'recurring_bill_increase',
      'fees_paid',
    ]) {
      expect(knowsMessageCode(code)).toBe(true);
      for (const part of ['title', 'body']) {
        expect(en).toHaveProperty([`insights.message.${code}.${part}`]);
        expect(hi).toHaveProperty([`insights.message.${code}.${part}`]);
      }
      expect(hi).toHaveProperty([`insights.subtype.${code}`]);
    }
    for (const rule of [
      '2_renewing_subscriptions_same_category',
      'last_month_30_above_3_month_median',
      'latest_payment_5_above_previous',
      'fees_category_last_3_months',
    ]) {
      expect(hi).toHaveProperty([`insights.rule.${rule}`]);
    }
    for (const type of ['transaction', 'subscription', 'recurring_rule', 'category', 'budget']) {
      expect(hi).toHaveProperty([`insights.ref.type.${type}`]);
    }
  });

  it('fills notes from their params in English and Hindi, falling back when a value is missing', () => {
    const english = ctx(en, 'en-IN');
    const hindi = ctx(hi, 'hi-IN');
    expect(
      assumptionText({ code: 'cancel_cheapest_only', params: { name: 'Prime' } }, english),
    ).toBe('Only the cheapest one, Prime, is cancelled');
    expect(assumptionText({ code: 'cancel_cheapest_only' }, english)).toBe(
      'Only the cheapest one is cancelled',
    );
    expect(
      assumptionText({ code: 'usual_is_median_of_months', params: { months: 3 } }, english),
    ).toBe('Your usual month is the median of the 3 months before');
    expect(
      assumptionText(
        { code: 'monthly_equivalent_from_frequency', params: { frequency: 'biweekly' } },
        english,
      ),
    ).toBe('Turned into a monthly amount from how often it is paid (every 2 weeks)');
    expect(
      tradeOffText({ code: 'lose_access_to_service', params: { name: 'Prime' } }, hindi),
    ).toContain('Prime');
    expect(tradeOffText({ code: 'some_fees_unavoidable' }, hindi)).not.toMatch(/MISSING|[a-z]{4,}/);
    expect(
      inputText(
        { code: 'subscription_price', params: { name: 'Prime', billing_frequency: 'yearly' } },
        english,
      ),
    ).toBe('Prime price (yearly)');
    expect(opLabel('multiply_ratio', english.t)).toBe('Multiply by a ratio');
    expect(projectionLabel('saving_up_to', english.t)).toBe('Saving of up to');
    expect(projectionLabel('cost', hindi.t)).not.toContain('MISSING');
  });

  it('shows an unknown code in words instead of failing', () => {
    const english = ctx(en, 'en-IN');
    expect(assumptionText({ code: 'brand_new_assumption' }, english)).toBe('Brand new assumption');
    expect(tradeOffText({ code: 'brand_new_trade_off', params: { x: 1 } }, english)).toBe(
      'Brand new trade off',
    );
    expect(opLabel('divide', english.t)).toBe('Divide');
    expect(projectionLabel('maybe', english.t)).toBe('Maybe');
    expect(seasonalityText({ code: 'leap_year' as never, params: {} }, english)).toBe('Leap year');
  });

  it('formats money exactly as the server sent it', () => {
    const english = ctx(en, 'en-IN');
    expect(readParam(money('1499.00'), 'money', english)).toBe('₹1,499.00');
    expect(readParam(money('124.92'), 'money', english)).toBe('₹124.92');
    // Never rounded to fewer digits than the server sent.
    expect(
      readParam({ amount: '0.005', amount_minor: 5, currency: 'BHD' }, 'money', english),
    ).toMatch(/0\.005/);
    expect(
      seasonalityText(
        { code: 'seasonal_pattern', params: { reference: money('6000.00') } },
        english,
      ),
    ).toBe(
      'Normal for this time of year: you spent ₹6,000.00 around the same time in an earlier year',
    );
    expect(
      seasonalityText(
        {
          code: 'seasonal_history_insufficient',
          params: { history_months: 8, required_months: 12 },
        },
        english,
      ),
    ).toBe('Seasonal patterns are checked once you have 12 months of history (you have 8)');
    expect(
      seasonalityText({ code: 'no_seasonal_pattern', params: { years_compared: 1 } }, english),
    ).toBe('Compared with the same time in the previous 1 year: nothing similar');
  });

  it('names and links the records an insight cites', () => {
    const english = ctx(en, 'en-IN');
    const sub = '11111111-1111-4111-8111-111111111111';
    const cat = '22222222-2222-4222-8222-222222222222';
    const occ = '33333333-3333-4333-8333-333333333333';
    const insight = {
      evidence_refs: [
        { type: 'subscription', id: sub },
        { type: 'category', id: cat },
        { type: 'recurring_occurrence', id: occ },
      ],
      message_params: { category_id: cat, category_name: 'Entertainment' },
      period_start: '2026-10-01',
      period_end: '2026-10-31',
      savings: {
        calculation: {
          inputs: [
            {
              code: 'subscription_price',
              amount: money('1499.00'),
              ref: { type: 'subscription', id: sub },
              params: { name: 'Prime' },
            },
          ],
        },
      },
    } as unknown as Insight;
    const records = citedRecords(insight);
    expect(records.map((r) => r.to)).toEqual([
      `/subscriptions/${sub}`,
      `/transactions?category_id=${cat}&range=custom&from=2026-10-01&to=2026-10-31`,
      null,
    ]);
    expect(records.map((r) => recordText(r, english))).toEqual([
      'Subscription: Prime',
      'Category: Entertainment',
      'Recurring payment due date: record 33333333',
    ]);
    expect(citedRecords({ evidence_refs: undefined } as unknown as Insight)).toEqual([]);
  });
});
