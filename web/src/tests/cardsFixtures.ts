import type {
  Card,
  CardCycleComparison,
  CardDetail,
  CardsOverview,
  CardsSummary,
  CardStatementView,
  CardTxn,
} from '@/features/credit-cards/types';
import { money } from './financeFixtures';

/** Credit Card Manager fixtures shaped like the contract (tests only). */

export const CARD_ID = 'cc0c0c0c-0000-4000-8000-000000000001';
export const CARD_ACCOUNT_OPTION = 'cc0c0c0c-0000-4000-8000-0000000000a1';
export const ARCHIVED_CARD_ID = 'cc0c0c0c-0000-4000-8000-000000000002';
export const STATEMENT_ID = 'cc0c0c0c-0000-4000-8000-0000000000c1';
export const TX_SPEND = 'cc0c0c0c-0000-4000-8000-0000000000b1';
export const TX_REFUND = 'cc0c0c0c-0000-4000-8000-0000000000b2';
export const TX_PAYMENT = 'cc0c0c0c-0000-4000-8000-0000000000b3';
export const TX_LATE = 'cc0c0c0c-0000-4000-8000-0000000000b4';

export function makeTxn(overrides: Partial<CardTxn> = {}): CardTxn {
  return {
    id: TX_SPEND,
    local_date: '2026-11-10',
    type: 'expense',
    direction: 'outflow',
    kind: 'spend',
    amount: money('1200.00'),
    counted: money('1200.00'),
    merchant: 'Blue Tokai',
    status: 'posted',
    ...overrides,
  };
}

const totals = (spends: string, credits: string, total: string, payments = '0.00', count = 2) => ({
  spends: money(spends),
  credits: money(credits),
  total: money(total),
  payments: money(payments),
  count,
});

/** The last closed cycle without a recorded statement: Montra's estimate only. */
export function makeEstimatedView(overrides: Partial<CardStatementView> = {}): CardStatementView {
  return {
    cycle_start: '2026-10-16',
    statement_date: '2026-11-15',
    due_date: '2026-12-05',
    recorded: false,
    estimated: true,
    estimate_amount: money('4500.00'),
    montra: totals('5000.00', '500.00', '4500.00'),
    paid_on_time: money('0.00'),
    paid_after_due: money('0.00'),
    status: 'not_recorded',
    ...overrides,
  };
}

/** A recorded statement whose amount differs from Montra's total. */
export function makeRecordedView(overrides: Partial<CardStatementView> = {}): CardStatementView {
  return {
    cycle_start: '2026-10-16',
    statement_date: '2026-11-15',
    due_date: '2026-12-05',
    recorded: true,
    estimated: false,
    statement_id: STATEMENT_ID,
    statement_amount: money('4800.00'),
    minimum_due: money('240.00'),
    montra: totals('5000.00', '500.00', '4500.00'),
    difference: money('300.00'),
    paid_on_time: money('300.00'),
    paid_after_due: money('0.00'),
    remaining: money('4500.00'),
    status: 'minimum_paid',
    revision: 1,
    version: 1,
    ...overrides,
  };
}

export function makeCardSummary(overrides: Partial<Card> = {}): Card {
  return {
    id: CARD_ID,
    name: 'HDFC Regalia',
    last4: '4242',
    currency: 'INR',
    account_status: 'active',
    statement_day: 15,
    payment_due_day: 5,
    needs_cycle_days: false,
    credit_limit: money('100000.00'),
    balance: money('-34500.00'),
    utilization: {
      outstanding: money('34500.00'),
      limit: money('100000.00'),
      basis_points: 3450,
      percent: '34.5',
      above_note: true,
      formula:
        'outstanding ÷ credit limit × 100 = 34500.00 ÷ 100000.00 × 100 = 34.5 % (rounded half up to 2 decimals)',
    },
    next_due: {
      due_date: '2026-12-05',
      statement_date: '2026-11-15',
      status: 'not_recorded',
      estimated: true,
    },
    interest_free: { purchase_on: '2026-11-19', pay_by: '2027-01-05', days: 47 },
    reminders: { due: true, statement: true, overdue: true },
    archived: false,
    version: 3,
    created_at: '2026-10-01T08:00:00Z',
    updated_at: '2026-11-01T08:00:00Z',
    ...overrides,
  };
}

export function makeCardDetail(overrides: Partial<CardDetail> = {}): CardDetail {
  const last = makeEstimatedView();
  return {
    ...makeCardSummary(),
    current_cycle: {
      start: '2026-11-16',
      end: '2026-12-15',
      due_date: '2027-01-05',
      unbilled: totals('1200.00', '200.00', '1000.00', '300.00', 2),
      transactions: [
        makeTxn(),
        makeTxn({
          id: TX_REFUND,
          local_date: '2026-11-17',
          type: 'income',
          direction: 'inflow',
          kind: 'credit',
          amount: money('200.00'),
          counted: money('-200.00'),
          merchant: 'Amazon refund',
        }),
        makeTxn({
          id: TX_PAYMENT,
          local_date: '2026-11-18',
          type: 'transfer',
          direction: 'inflow',
          kind: 'payment',
          amount: money('300.00'),
          counted: money('0.00'),
          merchant: undefined,
          description: 'Card payment',
        }),
      ],
    },
    last_statement: last,
    statements: [
      last,
      makeEstimatedView({
        cycle_start: '2026-09-16',
        statement_date: '2026-10-15',
        due_date: '2026-11-05',
        estimate_amount: money('0.00'),
        montra: totals('0.00', '0.00', '0.00', '0.00', 0),
      }),
    ],
    fees: [],
    emis: [],
    voided_statements: [],
    emi_available: false,
    ...overrides,
  };
}

export function makeOverview(overrides: Partial<CardsOverview> = {}): CardsOverview {
  return {
    cards: [makeCardSummary()],
    archived_cards: [
      makeCardSummary({
        id: ARCHIVED_CARD_ID,
        name: 'Old SBI card',
        last4: undefined,
        archived: true,
        utilization: undefined,
        next_due: undefined,
        version: 4,
      }),
    ],
    available_accounts: [{ id: CARD_ACCOUNT_OPTION, name: 'Axis Ace', currency: 'INR' }],
    emi_available: false,
    max_cards: 30,
    ...overrides,
  };
}

export function makeComparison(overrides: Partial<CardCycleComparison> = {}): CardCycleComparison {
  return {
    cycle: makeRecordedView(),
    in_cycle: [
      makeTxn({ local_date: '2026-10-20', amount: money('5000.00'), counted: money('5000.00') }),
      makeTxn({
        id: TX_REFUND,
        local_date: '2026-11-01',
        type: 'income',
        direction: 'inflow',
        kind: 'credit',
        amount: money('500.00'),
        counted: money('-500.00'),
        merchant: 'Store refund',
      }),
    ],
    payments: [],
    before_start: [],
    after_end: [
      {
        ...makeTxn({
          id: TX_LATE,
          local_date: '2026-11-17',
          amount: money('300.00'),
          counted: money('300.00'),
          merchant: 'Late posting',
        }),
        explains_difference: true,
      },
    ],
    explanation: ['difference_shown', 'boundary_transaction_matches'],
    ...overrides,
  };
}

export function makeCardsSummary(overrides: Partial<CardsSummary> = {}): CardsSummary {
  return {
    count: 1,
    totals: [
      {
        currency: 'INR',
        outstanding: money('34500.00'),
        limit: money('100000.00'),
        utilization: '34.5',
        above_note: true,
      },
    ],
    next_due: {
      card_id: CARD_ID,
      name: 'HDFC Regalia',
      due_date: '2026-12-05',
      status: 'unpaid',
      estimated: false,
    },
    overdue: 0,
    due_soon: 1,
    to_record: 1,
    needs_setup: 0,
    ...overrides,
  };
}
