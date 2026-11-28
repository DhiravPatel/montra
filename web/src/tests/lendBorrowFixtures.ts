import type {
  Iou,
  IouDetail,
  ItemLoan,
  LendBorrowPerson,
  LendBorrowSummary,
  LendingCandidate,
  PersonRef,
} from '@/features/lend-borrow/types';
import { money } from './financeFixtures';

/** Lend & Borrow fixtures (shapes from the OpenAPI contract). */
export const IOU_ID = '10a10a10-0000-4000-8000-000000000001';
export const IOU_2 = '10a10a10-0000-4000-8000-000000000002';
export const ITEM_ID = '1e1e1e1e-0000-4000-8000-000000000001';
export const REPAYMENT_ID = '1b1b1b1b-0000-4000-8000-000000000001';
export const PROPOSAL_ID = '1c1c1c1c-0000-4000-8000-000000000001';
export const ROHAN = '2d2d2d2d-0000-4000-8000-000000000001';

export function rohan(overrides: Partial<PersonRef> = {}): PersonRef {
  return {
    user_id: ROHAN,
    party_kind: 'named',
    name: 'Rohan Mehta',
    on_montra: true,
    deleted: false,
    ...overrides,
  };
}

export function makeIou(overrides: Partial<Iou> = {}): Iou {
  return {
    id: IOU_ID,
    person: rohan(),
    my_role: 'lender',
    visibility: 'shared',
    status: 'open',
    overdue: false,
    currency: 'INR',
    principal: money('10000.00'),
    remaining: money('10147.95'),
    given_on: '2026-10-01',
    promise_date: '2026-12-01',
    interest_rate_bp: 1200,
    origin: 'manual',
    owned: true,
    waiting_for_me: [],
    version: 3,
    created_at: '2026-10-01T09:00:00Z',
    updated_at: '2026-10-01T09:00:00Z',
    ...overrides,
  };
}

const allActions: IouDetail['actions'] = {
  edit: false,
  send: false,
  keep_private: false,
  confirm: false,
  decline: false,
  propose_change: true,
  record_repayment: true,
  send_reminder: true,
  mute_reminders: false,
  forgive: true,
  link_account: false,
  resolve_declined_transfer: false,
};

export function makeIouDetail(
  overrides: Partial<IouDetail> = {},
  actions: Partial<IouDetail['actions']> = {},
): IouDetail {
  return {
    ...makeIou(),
    shared_terms: 'Repay before Diwali.',
    my_note: 'Lent for the bike repair.',
    calculation: {
      as_of: '2026-11-15',
      rate_bp: 1200,
      day_count: 'actual_365',
      segments: [
        {
          from: '2026-10-01',
          to: '2026-11-15',
          days: 45,
          principal: money('10000.00'),
          rate_bp: 1200,
          interest_exact_minor: '14794.520548',
        },
      ],
      accrued_interest_exact_minor: '14794.520548',
      accrued_interest: money('147.95'),
      rounding_difference_minor: '-0.479452',
      principal: money('10000.00'),
      repaid: money('0.00'),
      forgiven: money('0.00'),
      interest_paid: money('0.00'),
      principal_paid: money('0.00'),
      principal_remaining: money('10000.00'),
      interest_outstanding: money('147.95'),
      remaining: money('10147.95'),
      compounding: false,
    },
    repayments: [],
    forgiven: [],
    proposals: [],
    timeline: [
      {
        id: 1,
        kind: 'created',
        actor_is_me: true,
        actor_kind: 'named',
        actor_name: 'Asha Rao',
        amount: money('10000.00'),
        params: {},
        at: '2026-10-01T09:00:00Z',
      },
      {
        id: 2,
        kind: 'confirmed',
        actor_is_me: false,
        actor_kind: 'named',
        actor_name: 'Rohan Mehta',
        params: {},
        at: '2026-10-01T10:00:00Z',
      },
    ],
    read_only: false,
    reminders_muted: false,
    warnings: [],
    notice: 'Recorded by the people involved; Montra never moves money.',
    actions: { ...allActions, ...actions },
    ...overrides,
  };
}

export function makeItem(overrides: Partial<ItemLoan> = {}): ItemLoan {
  return {
    id: ITEM_ID,
    person: rohan(),
    my_role: 'lender',
    visibility: 'shared',
    status: 'lent',
    acknowledgement: 'confirmed',
    overdue: false,
    item_name: 'Cordless drill',
    condition_lent: 'good',
    lent_on: '2026-11-01',
    due_back_on: '2026-11-20',
    owned: true,
    read_only: false,
    // Confirmed by the other person: its details change only by proposal.
    actions: {
      edit: false,
      propose_change: true,
      acknowledge: false,
      mark_returned: true,
      close: true,
      give_away: true,
    },
    version: 2,
    created_at: '2026-11-01T09:00:00Z',
    updated_at: '2026-11-01T09:00:00Z',
    timeline: [],
    ...overrides,
  };
}

export function makeSummary(overrides: Partial<LendBorrowSummary> = {}): LendBorrowSummary {
  return {
    totals: [
      {
        currency: 'INR',
        owed_to_me: money('10147.95'),
        i_owe: money('2000.00'),
        net: money('8147.95'),
        open_count: 2,
        overdue_count: 1,
      },
    ],
    next_promise: {
      iou_id: IOU_ID,
      date: '2026-12-01',
      person: rohan(),
      my_role: 'lender',
      remaining: money('10147.95'),
      overdue: false,
    },
    waiting_for_me: 1,
    items_lent_out: 1,
    items_borrowed: 0,
    items_overdue: 0,
    label: 'Recorded, not guaranteed.',
    ...overrides,
  };
}

export function makePersonView(overrides: Partial<LendBorrowPerson> = {}): LendBorrowPerson {
  return {
    person: rohan(),
    totals: makeSummary().totals,
    ious: [makeIou()],
    items: [makeItem()],
    label: 'Recorded, not guaranteed.',
    ...overrides,
  };
}

/** One of your transactions that could be linked (an imported bank transfer out). */
export function makeLendingCandidate(overrides: Partial<LendingCandidate> = {}): LendingCandidate {
  return {
    transaction_id: '7a7a7a7a-0000-4000-8000-000000000001',
    account_id: '11111111-1111-4111-8111-111111111111',
    account_name: 'HDFC Savings',
    type: 'expense',
    direction: 'outflow',
    amount: money('10000.00'),
    local_date: '2026-10-01',
    description: 'NEFT to Rohan',
    source: 'import',
    ...overrides,
  };
}
