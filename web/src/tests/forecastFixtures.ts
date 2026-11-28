import type {
  CashForecast,
  ForecastAccount,
  ForecastDay,
  ForecastItem,
  ForecastSettings,
  LinkCandidate,
  PlannedItem,
  SafeToSpend,
  SafeToSpendSummary,
} from '@/features/forecast/types';
import { ACCOUNT_CARD, ACCOUNT_CASH, money } from './financeFixtures';

/** Cash-flow Forecast fixtures shaped like the contract (tests only). */

export const TODAY = '2026-11-21';
export const PLANNED_ID = 'f0f0f0f0-0000-4000-8000-000000000001';
export const PLANNED_PAST_ID = 'f0f0f0f0-0000-4000-8000-000000000002';
export const PLANNED_DONE_ID = 'f0f0f0f0-0000-4000-8000-000000000003';
export const TX_CANDIDATE = 'f0f0f0f0-0000-4000-8000-0000000000c1';

function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** Days from today with the given balances (the rest repeat the last one). */
export function makeDays(
  balances: readonly string[],
  count = 4,
  low: (balance: string, index: number) => boolean = () => false,
): ForecastDay[] {
  return Array.from({ length: count }, (_, index) => {
    const balance = balances[Math.min(index, balances.length - 1)] ?? '0.00';
    const previous =
      index === 0 ? balance : (balances[Math.min(index - 1, balances.length - 1)] ?? balance);
    const change = index === 0 || balance === previous ? '0.00' : index === 2 ? '-4000.00' : '0.00';
    return {
      date: addDays(TODAY, index),
      balance: money(balance),
      change: money(change),
      low: low(balance, index),
    };
  });
}

export function makeForecastAccount(overrides: Partial<ForecastAccount> = {}): ForecastAccount {
  const days = makeDays(['5000.00', '5000.00', '1000.00', '1000.00'], 4, (_, index) => index >= 2);
  return {
    account_id: ACCOUNT_CASH,
    name: 'Wallet',
    account_type: 'cash',
    is_liability: false,
    currency: 'INR',
    spending: true,
    opening: money('5000.00'),
    pending_net: money('0.00'),
    closing: money('1000.00'),
    buffer: money('2000.00'),
    lowest: { date: addDays(TODAY, 2), balance: money('1000.00') },
    low_days: 2,
    low_stretches: [
      {
        from: addDays(TODAY, 2),
        to: addDays(TODAY, 3),
        days: 2,
        lowest: money('1000.00'),
        lowest_on: addDays(TODAY, 2),
      },
    ],
    days,
    counted_items: 2,
    default_for_unassigned: false,
    ...overrides,
  };
}

export function makeItem(overrides: Partial<ForecastItem> = {}): ForecastItem {
  return {
    key: 'planned:rent',
    source_kind: 'planned',
    source_id: PLANNED_ID,
    label: 'School fees',
    date: addDays(TODAY, 2),
    due_on: addDays(TODAY, 2),
    overdue: false,
    week_of: '2026-11-16',
    direction: 'out',
    amount: money('4000.00'),
    amount_basis: 'fixed',
    account_id: ACCOUNT_CASH,
    account_name: 'Wallet',
    account_source: 'item',
    link: '/forecast/planned',
    ...overrides,
  };
}

export function makeSafe(overrides: Partial<SafeToSpend> = {}): SafeToSpend {
  return {
    currency: 'INR',
    amount: money('1000.00'),
    short: false,
    before: addDays(TODAY, 10),
    balance: money('7000.00'),
    outflows: money('4000.00'),
    buffers: money('2000.00'),
    window_from: TODAY,
    window_to: addDays(TODAY, 9),
    next_income_on: addDays(TODAY, 10),
    no_income_in_horizon: false,
    accounts: [
      {
        account_id: ACCOUNT_CASH,
        name: 'Wallet',
        balance: money('7000.00'),
        buffer: money('2000.00'),
      },
    ],
    items: [
      {
        key: 'planned:rent',
        source_kind: 'planned',
        label: 'School fees',
        date: addDays(TODAY, 2),
        amount: money('4000.00'),
        link: '/forecast/planned',
      },
    ],
    income_not_counted: [],
    formula: 'balance − outflows − buffers',
    formula_code: 'balance_minus_outflows_minus_buffers',
    ...overrides,
  };
}

export function makeForecast(overrides: Partial<CashForecast> = {}): CashForecast {
  const wallet = makeForecastAccount();
  return {
    today: TODAY,
    to: addDays(TODAY, 3),
    horizon_days: 30,
    include_pending: true,
    pending_count: 0,
    what_if: false,
    has_accounts: true,
    spending_source: 'chosen',
    accounts: [
      wallet,
      makeForecastAccount({
        account_id: ACCOUNT_CARD,
        name: 'HDFC Credit',
        account_type: 'credit_card',
        is_liability: true,
        spending: false,
        opening: money('-2000.00'),
        closing: money('-2000.00'),
        buffer: undefined,
        lowest: { date: TODAY, balance: money('-2000.00') },
        low_days: 0,
        low_stretches: [],
        days: makeDays(['-2000.00']),
        counted_items: 0,
      }),
    ],
    currencies: [
      {
        currency: 'INR',
        opening: money('5000.00'),
        closing: money('1000.00'),
        lowest: { date: addDays(TODAY, 2), balance: money('1000.00') },
        days: makeDays(['5000.00', '5000.00', '1000.00', '1000.00']),
        accounts: 1,
      },
    ],
    items: [
      makeItem(),
      makeItem({
        key: 'bill:power:2026-11-24',
        source_kind: 'bill',
        label: 'Electricity',
        date: '2026-11-24',
        due_on: '2026-11-24',
        week_of: '2026-11-23',
        amount: money('1200.00'),
        amount_basis: 'estimate_last_amount',
        account_source: 'forecast_default',
        link: '/planning/bills/b1',
      }),
    ],
    excluded: [
      {
        key: 'subscription:music:2026-11-23',
        source_kind: 'subscription',
        label: 'Music',
        due_on: '2026-11-23',
        direction: 'out',
        reason: 'amount_unknown',
      },
    ],
    excluded_counts: {
      total: 1,
      amount_unknown: 1,
      no_account: 0,
      account_inactive: 0,
      currency_mismatch: 0,
      billed_to_card: 0,
      switched_off: 0,
    },
    safe_to_spend: [makeSafe()],
    low_days: 2,
    first_low_on: addDays(TODAY, 2),
    notes: ['Only scheduled and planned items are counted; everyday spending is not predicted.'],
    note_codes: ['only_scheduled_counted', 'currencies_separate', 'estimates_labelled'],
    generated_at: `${TODAY}T08:00:00Z`,
    settings_version: 1,
    ...overrides,
  };
}

export function makeSummary(overrides: Partial<SafeToSpendSummary> = {}): SafeToSpendSummary {
  return {
    today: TODAY,
    to: addDays(TODAY, 30),
    horizon_days: 30,
    has_accounts: true,
    spending_source: 'chosen',
    safe_to_spend: [makeSafe()],
    low_days: 2,
    first_low_on: addDays(TODAY, 2),
    excluded_count: 1,
    ...overrides,
  };
}

export function makePlanned(overrides: Partial<PlannedItem> = {}): PlannedItem {
  return {
    id: PLANNED_ID,
    label: 'School fees',
    direction: 'expense',
    amount: money('4000.00'),
    planned_on: '2099-01-10',
    account_id: ACCOUNT_CASH,
    account_name: 'Wallet',
    account_active: true,
    status: 'open',
    state: 'upcoming',
    version: 1,
    created_at: `${TODAY}T08:00:00Z`,
    updated_at: `${TODAY}T08:00:00Z`,
    ...overrides,
  };
}

export function makeCandidate(overrides: Partial<LinkCandidate> = {}): LinkCandidate {
  return {
    transaction_id: TX_CANDIDATE,
    local_date: '2026-11-19',
    amount: money('25000.00'),
    account_id: ACCOUNT_CASH,
    account_name: 'Wallet',
    description: 'Diwali bonus',
    same_amount: true,
    same_account: true,
    ...overrides,
  };
}

export function makeSettings(overrides: Partial<ForecastSettings> = {}): ForecastSettings {
  return {
    horizon_days: 30,
    include_pending: true,
    alert_low_balance: false,
    alert_planned_overdue: false,
    spending_source: 'default',
    accounts: [
      {
        account_id: ACCOUNT_CASH,
        name: 'Wallet',
        account_type: 'cash',
        is_liability: false,
        currency: 'INR',
        spending: true,
        buffer: money('0.00'),
        default_for_unassigned: false,
      },
      {
        account_id: ACCOUNT_CARD,
        name: 'HDFC Credit',
        account_type: 'credit_card',
        is_liability: true,
        currency: 'INR',
        spending: false,
        buffer: money('0.00'),
        default_for_unassigned: false,
      },
    ],
    version: 0,
    ...overrides,
  };
}
