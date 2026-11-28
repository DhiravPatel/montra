import type {
  WishlistBuddyRequest,
  WishlistDecision,
  WishlistItem,
  WishlistItemDetail,
  WishlistSettings,
  WishlistStats,
  WishlistSummary,
  WishlistWaitPreview,
} from '@/features/think-twice/types';
import { CATEGORY_GROCERIES, money } from './financeFixtures';

export const ITEM_HEADPHONES = 'b1b1b1b1-0000-4000-8000-000000000001';
export const ITEM_LAMP = 'b1b1b1b1-0000-4000-8000-000000000002';
export const BUDDY_REQUEST = 'b2b2b2b2-0000-4000-8000-000000000001';
export const FRIEND_RAVI = 'c3c3c3c3-0000-4000-8000-000000000001';
export const TX_PURCHASE = 'd4d4d4d4-0000-4000-8000-000000000001';

const HOUR = 3_600_000;

/** An ISO timestamp `ms` from now (waits are relative to the real clock). */
export function fromNow(ms: number): string {
  return new Date(Date.now() + ms).toISOString();
}

export function makeWishlistItem(overrides: Partial<WishlistItem> = {}): WishlistItem {
  return {
    id: ITEM_HEADPHONES,
    name: 'Noise-cancelling headphones',
    price: money('18800.00'),
    added_price: money('20000.00'),
    price_change: money('-1200.00'),
    merchant_name: 'Sound Store',
    category_id: CATEGORY_GROCERIES,
    category_name: 'Gadgets',
    reason: 'My old pair broke',
    link_url: 'https://shop.example.com/headphones',
    status: 'waiting',
    impulse: false,
    possible_purchases: 0,
    wait: {
      hours: 168,
      rule_hours: 168,
      source: 'rule',
      basis: {
        rules_currency: 'INR',
        compared_price: money('20000.00'),
        tier_min: money('10000.00'),
        tier_wait_hours: 168,
        category_raised: false,
        no_rate: false,
      },
    },
    added_at: '2026-11-10T06:00:00Z',
    // 2 days 3.5 hours left: "Decide in 2 days 4 hours" for the next half hour.
    wait_ends_at: fromNow(51.5 * HOUR),
    version: 3,
    created_at: '2026-11-10T06:00:00Z',
    updated_at: '2026-11-12T06:00:00Z',
    ...overrides,
  };
}

export function makeItemDetail(overrides: Partial<WishlistItemDetail> = {}): WishlistItemDetail {
  return {
    ...makeWishlistItem(),
    price_history: [
      { price: money('20000.00'), source: 'added', recorded_at: '2026-11-10T06:00:00Z' },
      { price: money('18800.00'), source: 'updated', recorded_at: '2026-11-12T06:00:00Z' },
    ],
    ...overrides,
  };
}

export function makeWaitPreview(overrides: Partial<WishlistWaitPreview> = {}): WishlistWaitPreview {
  return {
    rule_hours: 72,
    decide_at: '2026-11-21T09:30:00Z',
    basis: {
      rules_currency: 'INR',
      compared_price: money('4500.00'),
      tier_min: money('1000.00'),
      tier_wait_hours: 72,
      category_raised: false,
      no_rate: false,
    },
    ...overrides,
  };
}

export function makeDecision(overrides: Partial<WishlistDecision> = {}): WishlistDecision {
  const item = makeWishlistItem({ status: 'ready_to_decide', wait_ends_at: fromNow(-HOUR) });
  return {
    item,
    price_now: item.price,
    price_added: item.added_price,
    price_change: item.price_change,
    budget_check: {
      status: 'ok',
      budget_name: 'Monthly',
      allocation_name: 'Gadgets',
      period_start: '2026-11-01',
      period_end: '2026-11-30',
      now: {
        limit: money('25000.00'),
        spent: money('5000.00'),
        remaining: money('20000.00'),
        overspent: money('0.00'),
        percent_bp: 2000,
        pace: 'under_pace',
      },
      budget_pace_now: 'on_track',
      after: {
        limit: money('25000.00'),
        spent: money('23800.00'),
        remaining: money('1200.00'),
        overspent: money('0.00'),
        percent_bp: 9520,
        pace: 'ahead_of_pace',
      },
    },
    before_income: {
      status: 'ok',
      from: '2026-11-17',
      next_income_date: '2026-12-01',
      next_income_name: 'salary',
      through: '2026-11-30',
      items: [
        {
          date: '2026-11-20',
          kind: 'bill',
          title: 'Electricity',
          amount: money('2400.00'),
          status: 'scheduled',
          entity_type: 'bill',
          entity_id: 'e5e5e5e5-0000-4000-8000-000000000001',
        },
        {
          date: '2026-11-25',
          kind: 'subscription_renewal',
          title: 'Music',
          amount: money('16000.00'),
          status: 'expected',
          entity_type: 'subscription',
          entity_id: 'e5e5e5e5-0000-4000-8000-000000000002',
        },
        {
          date: '2026-11-28',
          kind: 'subscription_renewal',
          title: 'Cloud storage',
          amount: money('2.99', 'USD'),
          status: 'expected',
          entity_type: 'subscription',
          entity_id: 'e5e5e5e5-0000-4000-8000-000000000003',
        },
      ],
      totals: [money('18400.00'), money('2.99', 'USD')],
      without_amount: 1,
    },
    history: {
      category_id: CATEGORY_GROCERIES,
      category_name: 'Gadgets',
      reviews: 3,
      worth_it: 1,
      meh: 0,
      regret: 2,
      regret_rate_bp: 6667,
    },
    notes: ['Budget figures match.', 'Bills match.', 'Currencies separate.'],
    note_codes: ['budget_same_as_budgets_screen', 'bills_same_as_calendar', 'currencies_separate'],
    ...overrides,
  };
}

export function makeStats(overrides: Partial<WishlistStats> = {}): WishlistStats {
  return {
    kept: [
      {
        currency: 'INR',
        this_month: money('4500.00'),
        this_year: money('32000.00'),
        all_time: money('32000.00'),
        items: 4,
      },
      {
        currency: 'USD',
        this_month: money('0.00', 'USD'),
        this_year: money('120.00', 'USD'),
        all_time: money('120.00', 'USD'),
        items: 1,
      },
    ],
    kept_note: 'Money you decided not to spend on items you listed.',
    kept_note_code: 'kept_is_not_income_or_savings',
    waiting: 2,
    ready_to_decide: 1,
    bought: 6,
    skipped: 5,
    impulse: 1,
    decided: 11,
    average_wait_hours: 96,
    price_dropped: 3,
    price_dropped_bp: 2727,
    categories: [
      {
        category_id: CATEGORY_GROCERIES,
        category_name: 'Gadgets',
        reviews: 5,
        worth_it: 1,
        meh: 1,
        regret: 3,
        regret_rate_bp: 6000,
        current_min_wait_hours: 168,
        suggested_min_wait_hours: 336,
        suggestion_rule_code: 'five_reviews_longer_wait',
      },
    ],
    ...overrides,
  };
}

export function makeSettings(overrides: Partial<WishlistSettings> = {}): WishlistSettings {
  return {
    currency: 'INR',
    tiers: [
      { min_amount: money('0.00'), wait_hours: 24 },
      { min_amount: money('1000.00'), wait_hours: 72 },
      { min_amount: money('10000.00'), wait_hours: 168 },
      { min_amount: money('50000.00'), wait_hours: 720 },
    ],
    category_waits: [],
    regret_check_days: 30,
    purchase_match_alerts: true,
    version: 1,
    ...overrides,
  };
}

export function makeSummary(overrides: Partial<WishlistSummary> = {}): WishlistSummary {
  return {
    ready_to_decide: 1,
    waiting: 2,
    possible_purchases: 0,
    next_decision_at: '2026-11-19T09:30:00Z',
    kept_this_month: [money('4500.00')],
    ...overrides,
  };
}

export function makeBuddyRequest(
  overrides: Partial<WishlistBuddyRequest> = {},
): WishlistBuddyRequest {
  return {
    id: BUDDY_REQUEST,
    owner_user_id: '7c9e6679-7425-40de-944b-e07fc1f90ae8',
    owner_display_name: 'Meera',
    owner_party_kind: 'named',
    item: {
      name: 'Standing desk',
      price: money('32000.00'),
      link_url: 'https://desks.example.com/standing',
    },
    status: 'pending',
    asked_at: '2026-11-16T06:00:00Z',
    version: 1,
    ...overrides,
  };
}
