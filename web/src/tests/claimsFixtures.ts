import type { components } from '@/shared/api/schema';
import { money } from './financeFixtures';

type Schemas = components['schemas'];

export const CLAIM_ID = 'c1a1c1a1-0000-4000-8000-000000000001';
export const PAYER_ID = 'c1a1c1a1-0000-4000-8000-000000000002';
export const ITEM_A = 'c1a1c1a1-0000-4000-8000-000000000003';
export const ITEM_B = 'c1a1c1a1-0000-4000-8000-000000000004';
export const TX_A = 'c1a1c1a1-0000-4000-8000-000000000005';
export const TX_B = 'c1a1c1a1-0000-4000-8000-000000000006';
export const PACK_ID = 'c1a1c1a1-0000-4000-8000-000000000007';

const inr = (amount: string) => money(amount, 'INR');

export function makeClaimTotals(
  overrides: Partial<Schemas['ClaimTotals']> = {},
): Schemas['ClaimTotals'] {
  return {
    claimed: inr('6500.00'),
    approved: inr('0.00'),
    rejected: inr('0.00'),
    paid: inr('0.00'),
    other_income: inr('0.00'),
    outstanding: inr('0.00'),
    awaiting_approval: inr('0.00'),
    written_off: inr('0.00'),
    ...overrides,
  };
}

export function makeClaimItem(
  overrides: Partial<Schemas['ClaimItemDTO']> = {},
): Schemas['ClaimItemDTO'] {
  return {
    id: ITEM_A,
    transaction_id: TX_A,
    spent_on: '2026-10-02',
    description: 'Flight to client',
    claim_amount: inr('4000.00'),
    expense_amount: inr('4000.00'),
    decision: 'pending',
    reimbursed: inr('0.00'),
    reimbursed_expense: inr('0.00'),
    released: false,
    has_receipt: true,
    ...overrides,
  };
}

export function makeClaim(overrides: Partial<Schemas['ClaimDTO']> = {}): Schemas['ClaimDTO'] {
  return {
    id: CLAIM_ID,
    title: 'Q3 travel',
    payer_id: PAYER_ID,
    payer_name: 'Acme Corp',
    currency: 'INR',
    status: 'draft',
    item_count: 2,
    totals: makeClaimTotals(),
    items: [
      makeClaimItem(),
      makeClaimItem({
        id: ITEM_B,
        transaction_id: TX_B,
        description: 'Client dinner',
        claim_amount: inr('2500.00'),
        expense_amount: inr('2500.00'),
        has_receipt: false,
      }),
    ],
    payments: [],
    timeline: [{ kind: 'created', to_status: 'draft', at: '2026-11-01T10:00:00Z' }],
    packs: [],
    actions: ['edit', 'add_items', 'remove_items', 'submit', 'cancel', 'export'],
    version: 1,
    created_at: '2026-11-01T10:00:00Z',
    updated_at: '2026-11-01T10:00:00Z',
    ...overrides,
  };
}

export function makeClaimSummaryRow(
  overrides: Partial<Schemas['ClaimSummaryDTO']> = {},
): Schemas['ClaimSummaryDTO'] {
  const row: Partial<Schemas['ClaimDTO']> = { ...makeClaim() };
  delete row.items;
  delete row.payments;
  delete row.timeline;
  delete row.packs;
  delete row.actions;
  delete row.notes;
  return { ...(row as Schemas['ClaimSummaryDTO']), ...overrides };
}

export function makeClaimsSummary(
  overrides: Partial<Schemas['ClaimsSummaryDTO']> = {},
): Schemas['ClaimsSummaryDTO'] {
  return {
    counts: { draft: 1, submitted: 1, approved: 0, paid: 0, closed: 0, cancelled: 0, open: 2 },
    owed: [
      {
        payer_id: PAYER_ID,
        payer_name: 'Acme Corp',
        currency: 'INR',
        approved_unpaid: inr('0.00'),
        submitted: inr('6500.00'),
        total: inr('6500.00'),
        claims: 1,
      },
    ],
    totals: [
      {
        currency: 'INR',
        approved_unpaid: inr('0.00'),
        submitted: inr('6500.00'),
        total: inr('6500.00'),
      },
    ],
    unclaimed_count: 3,
    oldest_waiting_days: 12,
    recorded_label: 'Recorded, not guaranteed.',
    recorded_label_code: 'recorded_not_guaranteed',
    ...overrides,
  };
}

export function makeClaimSettings(
  overrides: Partial<Schemas['ClaimSettingsDTO']> = {},
): Schemas['ClaimSettingsDTO'] {
  return { net_of_reimbursements: true, reminders_enabled: true, version: 0, ...overrides };
}
