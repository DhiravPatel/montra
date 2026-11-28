import { describe, expect, it } from 'vitest';
import { createTranslator } from '@/shared/i18n/translate';
import { makeInsight } from '@/tests/insightsFixtures';
import { citedRecords } from './explain';
import { ruleLabel, subtypeLabel } from './labels';
import { insightText } from './messages';

const PRODUCT = 'f1f1f1f1-0000-4000-8000-000000000001';
const POINT = 'f2f2f2f2-0000-4000-8000-000000000004';

/** My Price Book's usual-price hint as an insight, shaped like the API's. */
function priceInsight(store: string) {
  return makeInsight({
    subtype: 'price_above_usual',
    title: 'You paid more than usual for Amul Taaza milk',
    body: 'English body',
    message_code: 'price_above_usual',
    rule_code: 'per_unit_above_median_of_last_5_by_threshold',
    message_params: {
      tracked_product_id: PRODUCT,
      product_name: 'Amul Taaza milk',
      unit: 'L',
      per_unit: { amount: '66.00', amount_minor: 6600, currency: 'INR' },
      usual: { amount: '55.00', amount_minor: 5500, currency: 'INR' },
      percent: '20.00',
      percent_bp: 2000,
      threshold_pct: 15,
      basis_count: 3,
      local_date: '2026-11-01',
      store,
    },
    evidence_refs: [
      { type: 'tracked_product', id: PRODUCT },
      { type: 'price_point', id: POINT },
    ],
  });
}

describe('price_above_usual insight', () => {
  it('reads in English and Hindi, with and without a store', () => {
    const en = createTranslator('en', 'en-IN');
    const text = insightText(priceInsight('Corner Store'), en, 'en-IN');
    expect(text.localized).toBe(true);
    expect(text.title).toBe('You paid more than usual for Amul Taaza milk');
    expect(text.body).toContain(
      'You usually pay ₹55.00/L for Amul Taaza milk. On 1 Nov 2026 at Corner Store you paid ₹66.00/L (20% more).',
    );
    expect(insightText(priceInsight(''), en, 'en-IN').body).toContain(
      'On 1 Nov 2026 you paid ₹66.00/L',
    );
    const hi = createTranslator('hi', 'hi-IN');
    const hindi = insightText(priceInsight('Corner Store'), hi, 'hi-IN');
    expect(hindi.localized).toBe(true);
    expect(hindi.title).toBe('आपने Amul Taaza milk के लिए सामान्य से ज़्यादा दिया');
    expect(en(subtypeLabel('price_above_usual', 'anomaly'))).toBe(
      'Paid more than usual (Price Book)',
    );
    const rule = ruleLabel('per_unit_above_median_of_last_5_by_threshold');
    expect(rule && hi(rule)).toMatch(/मध्यिका/);
  });

  it('links its records to the product page', () => {
    const records = citedRecords(priceInsight('Corner Store'));
    expect(records.map((record) => [record.type, record.name, record.to])).toEqual([
      ['tracked_product', 'Amul Taaza milk', `/price-book/products/${PRODUCT}`],
      ['price_point', null, `/price-book/products/${PRODUCT}`],
    ]);
  });
});
