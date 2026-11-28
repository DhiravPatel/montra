import type {
  ShoppingItem,
  ShoppingList,
  ShoppingListDetail,
  ShoppingTotals,
} from '@/features/shopping/types';
import { money } from './financeFixtures';

/** Shopping Lists fixtures shaped like the contract (tests only). */

export const LIST_ID = 'a1a1a1a1-0000-4000-8000-000000000001';
export const ITEM_MILK = 'a2a2a2a2-0000-4000-8000-000000000001';
export const ITEM_BREAD = 'a2a2a2a2-0000-4000-8000-000000000002';
export const ITEM_EGGS = 'a2a2a2a2-0000-4000-8000-000000000003';
export const ME = '7c9e6679-7425-40de-944b-e07fc1f90ae7';
export const FRIEND = 'a3a3a3a3-0000-4000-8000-000000000001';
export const FORMER = 'a3a3a3a3-0000-4000-8000-000000000002';
export const TX_ID = 'a4a4a4a4-0000-4000-8000-000000000001';
export const PRODUCT_MILK = 'a5a5a5a5-0000-4000-8000-000000000001';
export const BUDGET_ID = 'a6a6a6a6-0000-4000-8000-000000000001';

const at = '2026-11-21T06:00:00Z';

export function makeTotals(overrides: Partial<ShoppingTotals> = {}): ShoppingTotals {
  return {
    item_count: 3,
    ticked_count: 1,
    estimated: money('177.50'),
    items_without_estimate: 1,
    ticked: money('45.50'),
    ticked_without_estimate: 0,
    remaining: money('132.00'),
    remaining_without_estimate: 1,
    ...overrides,
  };
}

export function makeList(overrides: Partial<ShoppingList> = {}): ShoppingList {
  return {
    id: LIST_ID,
    name: 'Weekly shop',
    store: 'Fresh Mart',
    planned_on: '2026-11-23',
    currency: 'INR',
    status: 'shopping',
    is_usuals: false,
    role: 'owner',
    owner: { user_id: ME, name: 'Asha Rao', kind: 'you' },
    shared: true,
    people_count: 2,
    totals: makeTotals(),
    budget_id: BUDGET_ID,
    version: 4,
    created_at: at,
    updated_at: at,
    ...overrides,
  };
}

export function makeItem(overrides: Partial<ShoppingItem> = {}): ShoppingItem {
  return {
    id: ITEM_MILK,
    name: 'Milk',
    quantity: '2',
    unit: 'L',
    product: { mine: true, id: PRODUCT_MILK, name: 'Milk', unit: 'L' },
    estimate: {
      amount: money('132.00'),
      source: 'last_price',
      label_code: 'estimate_last_price',
      price_date: '2026-11-11',
      per_unit: money('66.00'),
      per_unit_decimal: '66.000000',
      units: '2',
      unit: 'L',
      exact_decimal: '132.000000',
    },
    last_price: {
      amount: money('132.00'),
      source: 'last_price',
      label_code: 'estimate_last_price',
      price_date: '2026-11-11',
      per_unit: money('66.00'),
      per_unit_decimal: '66.000000',
      units: '2',
      unit: 'L',
      exact_decimal: '132.000000',
    },
    ticked: false,
    version: 1,
    created_at: at,
    updated_at: at,
    ...overrides,
  };
}

export function makeDetail(overrides: Partial<ShoppingListDetail> = {}): ShoppingListDetail {
  return {
    list: makeList(),
    items: [
      makeItem(),
      makeItem({
        id: ITEM_BREAD,
        name: 'Bread',
        quantity: '1',
        unit: undefined,
        product: undefined,
        last_price: undefined,
        estimate: { amount: money('45.50'), source: 'typed', label_code: 'estimate_typed' },
        ticked: true,
        ticked_at: at,
        ticked_by: { user_id: FORMER, name: 'Ravi', kind: 'former_member' },
      }),
      makeItem({
        id: ITEM_EGGS,
        name: 'Eggs',
        quantity: '12',
        unit: 'piece',
        product: undefined,
        estimate: undefined,
        last_price: undefined,
        no_estimate_reason: 'not_linked',
        added_by: { user_id: FRIEND, name: 'Meera', kind: 'member' },
      }),
    ],
    people: [
      { user_id: ME, name: 'Asha Rao', role: 'owner', is_you: true },
      { user_id: FRIEND, name: 'Meera', role: 'friend', is_you: false },
    ],
    budget: {
      budget_id: BUDGET_ID,
      name: 'Groceries',
      status: 'active',
      period_start: '2026-11-01',
      period_end: '2026-11-30',
      remaining: money('6500.00'),
      overspent: money('0.00'),
      same_currency: true,
    },
    can: {
      edit_list: true,
      manage_members: true,
      edit_items: true,
      start: false,
      reopen: true,
      finish: true,
      leave: false,
      carry_over: false,
    },
    max_items: 200,
    ...overrides,
  };
}
