import type {
  QuickAddSuggestion,
  QuickAddTemplate,
  QuickAddUseResult,
} from '@/features/quick-add/types';
import {
  ACCOUNT_CASH,
  CATEGORY_GROCERIES,
  METHOD_UPI,
  makeTransaction,
  money,
} from './financeFixtures';

export const TEMPLATE_CHAI = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaa01';
export const TEMPLATE_LUNCH = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaa02';
export const TEMPLATE_BROKEN = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaa03';
export const MERCHANT_METRO = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbb01';

/** A ready one-tap expense template (₹45.50). */
export function makeTemplate(overrides: Partial<QuickAddTemplate> = {}): QuickAddTemplate {
  return {
    id: TEMPLATE_CHAI,
    name: 'Morning chai',
    type: 'expense',
    state: 'ready',
    problems: [],
    needs_input: [],
    one_tap: true,
    account: { id: ACCOUNT_CASH, name: 'Cash', currency: 'INR', account_type: 'cash' },
    category: { id: CATEGORY_GROCERIES, name: 'Groceries' },
    merchant: { id: MERCHANT_METRO, name: 'Chai Point' },
    payment_method: { id: METHOD_UPI, label: 'GPay', kind: 'upi' },
    tags: [],
    description: 'Morning chai',
    amount: money('45.50'),
    currency: 'INR',
    pinned: true,
    pinned_position: 1,
    usage_count: 3,
    last_used_at: '2026-11-20T03:00:00Z',
    version: 1,
    created_at: '2026-11-01T00:00:00Z',
    updated_at: '2026-11-20T03:00:00Z',
    ...overrides,
  };
}

/** An amount-less template (the amount is asked at use time). */
export function makeAskTemplate(overrides: Partial<QuickAddTemplate> = {}): QuickAddTemplate {
  const base = makeTemplate({
    id: TEMPLATE_LUNCH,
    name: 'Lunch',
    needs_input: ['amount'],
    one_tap: false,
    pinned_position: 2,
    usage_count: 0,
    ...overrides,
  });
  delete base.amount;
  return base;
}

/** A template whose payment method was removed. */
export function makeBrokenTemplate(overrides: Partial<QuickAddTemplate> = {}): QuickAddTemplate {
  const base = makeTemplate({
    id: TEMPLATE_BROKEN,
    name: 'Old card',
    state: 'needs_fixing',
    problems: [{ field: 'payment_method', code: 'payment_method_unavailable' }],
    one_tap: false,
    pinned_position: 3,
    ...overrides,
  });
  delete base.payment_method;
  return base;
}

export function makeSuggestion(overrides: Partial<QuickAddSuggestion> = {}): QuickAddSuggestion {
  return {
    type: 'expense',
    merchant: { id: MERCHANT_METRO, name: 'Metro' },
    category: { id: CATEGORY_GROCERIES, name: 'Groceries' },
    amount: money('40.00'),
    account: { id: ACCOUNT_CASH, name: 'Cash', currency: 'INR', account_type: 'cash' },
    times: 3,
    last_date: '2026-11-20',
    window_days: 60,
    ...overrides,
  };
}

export function makeUseResult(template = makeTemplate()): QuickAddUseResult {
  return {
    template: { ...template, usage_count: template.usage_count + 1 },
    transaction: makeTransaction({ amount: money('45.50') }),
    possible_duplicates: [],
  };
}
