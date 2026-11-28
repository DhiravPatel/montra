import type {
  CashCount,
  DenominationSet,
  Drawer,
  Envelope,
  EnvelopeBoard,
  LeakReport,
} from '@/features/cash-drawer/types';
import { ACCOUNT_CASH, money } from './financeFixtures';

export const ENVELOPE_GROCERIES = 'e0000000-0000-4000-8000-000000000001';
export const ENVELOPE_RENT = 'e0000000-0000-4000-8000-000000000002';
export const COUNT_ID = 'c0000000-0000-4000-8000-0000000000c1';

export function makeDrawer(overrides: Partial<Drawer> = {}): Drawer {
  return {
    account_id: ACCOUNT_CASH,
    account_name: 'Wallet',
    currency: 'INR',
    status: 'active',
    balance: money('1000.00'),
    reminder_frequency: 'off',
    settings_version: 0,
    envelopes: [],
    unassigned: money('1000.00'),
    ...overrides,
  };
}

export function makeEnvelope(overrides: Partial<Envelope> = {}): Envelope {
  return {
    id: ENVELOPE_GROCERIES,
    account_id: ACCOUNT_CASH,
    name: 'Groceries',
    color: '#2E7D32',
    balance: money('400.00'),
    monthly_target: money('500.00'),
    negative: false,
    reset_monthly: false,
    reset_leftover: 'keep',
    status: 'active',
    position: 0,
    version: 1,
    created_at: '2026-11-01T10:00:00Z',
    ...overrides,
  };
}

export function makeBoard(overrides: Partial<EnvelopeBoard> = {}): EnvelopeBoard {
  return {
    account_id: ACCOUNT_CASH,
    currency: 'INR',
    balance: money('1000.00'),
    unassigned: money('300.00'),
    envelopes: [
      makeEnvelope(),
      makeEnvelope({
        id: ENVELOPE_RENT,
        name: 'Rent',
        color: '#1565C0',
        balance: money('300.00'),
        monthly_target: undefined,
        position: 1,
      }),
    ],
    ...overrides,
  };
}

/** INR defaults: notes 500, 200, 100, 50, 20, 10; coins 20, 10, 5, 2, 1. */
export function makeDenominations(overrides: Partial<DenominationSet> = {}): DenominationSet {
  const d = (kind: 'note' | 'coin', amount: string) => ({
    kind,
    value: money(amount),
    default: true,
    custom: false,
    hidden: false,
  });
  return {
    currency: 'INR',
    exponent: 2,
    has_defaults: true,
    denominations: [
      d('note', '500.00'),
      d('note', '200.00'),
      d('note', '100.00'),
      d('note', '50.00'),
      d('note', '20.00'),
      d('note', '10.00'),
      d('coin', '20.00'),
      d('coin', '10.00'),
      d('coin', '5.00'),
      d('coin', '2.00'),
      d('coin', '1.00'),
    ],
    ...overrides,
  };
}

export function makeCount(overrides: Partial<CashCount> = {}): CashCount {
  return {
    id: COUNT_ID,
    account_id: ACCOUNT_CASH,
    counted_at: '2026-11-05T06:00:00Z',
    local_date: '2026-11-05',
    lines: [
      { kind: 'note', value: money('500.00'), quantity: 1, subtotal: money('500.00') },
      { kind: 'note', value: money('100.00'), quantity: 1, subtotal: money('100.00') },
      { kind: 'note', value: money('20.00'), quantity: 3, subtotal: money('60.00') },
    ],
    total: money('660.00'),
    expected: money('1000.00'),
    difference: money('-340.00'),
    status: 'open',
    transactions: [],
    balance_changed_since: false,
    version: 1,
    created_at: '2026-11-05T06:00:00Z',
    ...overrides,
  };
}

export function makeLeak(overrides: Partial<LeakReport> = {}): LeakReport {
  const month = (m: string, unexplained: string, spending: string, bp?: number) => ({
    month: m,
    unexplained: money(unexplained),
    cash_spending: money(spending),
    ...(bp === undefined ? {} : { unexplained_share_bp: bp }),
  });
  return {
    from: '2026-06-01',
    to: '2026-11-05',
    accounts: [
      {
        account_id: ACCOUNT_CASH,
        account_name: 'Wallet',
        currency: 'INR',
        months: [
          month('2026-06', '0.00', '0.00'),
          month('2026-07', '0.00', '0.00'),
          month('2026-08', '0.00', '0.00'),
          month('2026-09', '0.00', '0.00'),
          month('2026-10', '50.00', '950.00', 500),
          month('2026-11', '20.00', '320.00', 588),
        ],
        unexplained: money('70.00'),
        cash_spending: money('1270.00'),
        unexplained_share_bp: 522,
      },
    ],
    ...overrides,
  };
}
