import type {
  Inventory,
  OwnedClaimPack,
  OwnedItem,
  OwnedItemDetail,
  OwnedItemPrefill,
  OwnershipSettings,
  OwnershipSummary,
} from '@/features/things-i-own/types';
import { money } from './financeFixtures';

/** Things I Own fixtures shaped like the contract (tests only). */

export const OWNED_PHONE = 'e5e5e5e5-0000-4000-8000-000000000001';
export const OWNED_AC = 'e5e5e5e5-0000-4000-8000-000000000002';
export const OWNED_NEW = 'e5e5e5e5-0000-4000-8000-000000000003';
export const PACK_ID = 'e6e6e6e6-0000-4000-8000-000000000001';
export const EXPORT_FILE = 'e7e7e7e7-0000-4000-8000-000000000001';
export const INVOICE_FILE = 'e8e8e8e8-0000-4000-8000-000000000001';
export const WISHLIST_ID = 'b1b1b1b1-0000-4000-8000-000000000009';
export const TX_PHONE = '77777777-7777-4777-8777-777777777799';

export function makeOwnedItem(overrides: Partial<OwnedItem> = {}): OwnedItem {
  return {
    id: OWNED_PHONE,
    name: 'Pixel phone',
    model: 'Pixel 9',
    room: 'Bedroom',
    price: money('60000.00'),
    purchased_on: '2026-11-10',
    return_window_days: 10,
    return_closes_on: '2026-11-20',
    badges: ['returnable', 'in_warranty'],
    service_due: false,
    source: 'manual',
    status: 'owned',
    value: { amount: money('60000.00'), basis: 'purchase', estimated: false },
    warnings: [],
    accessory_count: 0,
    version: 1,
    created_at: '2026-11-10T06:00:00Z',
    updated_at: '2026-11-10T06:00:00Z',
    ...overrides,
  };
}

export function makeOwnedDetail(overrides: Partial<OwnedItemDetail> = {}): OwnedItemDetail {
  return {
    id: OWNED_PHONE,
    name: 'Pixel phone',
    model: 'Pixel 9',
    serial_number: 'SN-12345',
    room: 'Bedroom',
    seller_name: 'Phone Shop',
    price: money('60000.00'),
    purchased_on: '2026-11-10',
    return_window_days: 10,
    return_closes_on: '2026-11-20',
    warranty: { months: 12, starts: 'purchase', start_on: '2026-11-10', ends_on: '2027-11-09' },
    badges: ['returnable', 'in_warranty'],
    service_due: false,
    source: 'manual',
    status: 'owned',
    value: { amount: money('60000.00'), basis: 'purchase', estimated: false },
    warnings: [],
    version: 3,
    accessories: [],
    accessory_count: 0,
    check_ins: 0,
    claim_packs: [],
    claims: [],
    cost_of_ownership: [
      {
        currency: 'INR',
        parts: [{ kind: 'purchase', amount: money('60000.00'), on: '2026-11-10' }],
        total: money('60000.00'),
      },
    ],
    coverages: [],
    documents: [],
    schedules: [],
    services: [],
    timeline: [{ kind: 'purchased', on: '2026-11-10' }],
    usage: [],
    created_at: '2026-11-10T06:00:00Z',
    updated_at: '2026-11-10T06:00:00Z',
    ...overrides,
  };
}

export function makePrefill(overrides: Partial<OwnedItemPrefill> = {}): OwnedItemPrefill {
  return {
    transaction_id: TX_PHONE,
    name: 'Phone Shop',
    price: money('60000.00'),
    purchased_on: '2026-11-08',
    seller_name: 'Phone Shop',
    existing_items: [],
    invoice_file_ids: [],
    ...overrides,
  };
}

export function makePack(overrides: Partial<OwnedClaimPack> = {}): OwnedClaimPack {
  return {
    id: PACK_ID,
    parts: ['invoice', 'serial'],
    created_at: '2026-11-17T06:00:00Z',
    expires_at: '2026-11-24T06:00:00Z',
    expired: false,
    size_bytes: 20480,
    ...overrides,
  };
}

export function makeInventory(overrides: Partial<Inventory> = {}): Inventory {
  return {
    count: 2,
    group_by: 'room',
    valuation: 'value',
    totals: [
      { value: money('75000.00'), estimated: true },
      { value: money('300.00', 'USD'), estimated: false },
    ],
    groups: [
      {
        key: 'bedroom',
        label: 'Bedroom',
        count: 2,
        totals: [
          { value: money('75000.00'), estimated: true },
          { value: money('300.00', 'USD'), estimated: false },
        ],
        items: [
          {
            id: OWNED_AC,
            name: 'Split AC',
            model: 'Cool 1.5T',
            serial_number: 'AC-9988',
            purchased_on: '2024-04-01',
            status: 'owned',
            value: { amount: money('30000.00'), basis: 'depreciated', estimated: true },
          },
          {
            id: OWNED_PHONE,
            name: 'Pixel phone',
            purchased_on: '2026-11-10',
            status: 'in_repair',
            value: { amount: money('300.00', 'USD'), basis: 'purchase', estimated: false },
          },
        ],
      },
    ],
    ...overrides,
  };
}

export function makeOwnershipSummary(overrides: Partial<OwnershipSummary> = {}): OwnershipSummary {
  return {
    active: 3,
    returnable: 1,
    in_repair: 0,
    lent: 0,
    coverage_ending: [
      { item_id: OWNED_PHONE, kind: 'return_window_end', name: 'Pixel phone', on: '2026-11-20' },
    ],
    service_due: [{ item_id: OWNED_AC, kind: 'service_due', name: 'Split AC', on: '2026-11-25' }],
    ...overrides,
  };
}

export function makeOwnershipSettings(
  overrides: Partial<OwnershipSettings> = {},
): OwnershipSettings {
  return {
    prompt_enabled: true,
    prompt_threshold: money('5000.00'),
    category_rule: 'default_names',
    category_ids: [],
    default_categories: ['Electronics', 'Appliances', 'Furniture', 'Vehicles'],
    version: 1,
    ...overrides,
  };
}
