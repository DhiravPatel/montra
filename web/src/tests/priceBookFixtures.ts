import type {
  FuelVehicle,
  InflationCurrency,
  MyInflation,
  PriceBookSettings,
  PriceExactAmount,
  PricePoint,
  PriceReceiptSuggestions,
  PriceRatio,
  TrackedProduct,
  TrackedProductDetail,
  VehicleFuel,
} from '@/features/price-book/types';
import { money } from './financeFixtures';

/** My Price Book fixtures shaped like the contract (tests only). */

export const PRODUCT_MILK = 'f1f1f1f1-0000-4000-8000-000000000001';
export const PRODUCT_RICE = 'f1f1f1f1-0000-4000-8000-000000000002';
export const PRODUCT_PETROL = 'f1f1f1f1-0000-4000-8000-000000000003';
export const POINT_1 = 'f2f2f2f2-0000-4000-8000-000000000001';
export const POINT_2 = 'f2f2f2f2-0000-4000-8000-000000000002';
export const POINT_3 = 'f2f2f2f2-0000-4000-8000-000000000003';
export const POINT_4 = 'f2f2f2f2-0000-4000-8000-000000000004';
export const POINT_SEEN = 'f2f2f2f2-0000-4000-8000-000000000005';
export const MERCHANT_FRESH = 'f3f3f3f3-0000-4000-8000-000000000001';
export const MERCHANT_CORNER = 'f3f3f3f3-0000-4000-8000-000000000002';
export const VEHICLE_CAR = 'f4f4f4f4-0000-4000-8000-000000000001';
export const RECEIPT_ID = 'f5f5f5f5-0000-4000-8000-000000000001';
export const LINE_MILK = 'f6f6f6f6-0000-4000-8000-000000000001';
export const LINE_BREAD = 'f6f6f6f6-0000-4000-8000-000000000002';
export const TX_PETROL = 'f7f7f7f7-0000-4000-8000-000000000001';

/** An exact amount: `exact` when no rounding happened. */
export function exactAmount(
  rounded: string,
  {
    decimal,
    numerator = '0',
    denominator = '1',
    currency = 'INR',
  }: {
    decimal?: string;
    numerator?: string;
    denominator?: string;
    currency?: string;
  } = {},
): PriceExactAmount {
  return {
    rounded: money(rounded, currency),
    numerator,
    denominator,
    exact: decimal === undefined,
    decimal: decimal ?? `${rounded}0000`,
  };
}

export function ratio(basisPoints: number): PriceRatio {
  const sign = basisPoints < 0 ? '-' : '';
  const abs = Math.abs(basisPoints);
  return {
    basis_points: basisPoints,
    percent: `${sign}${Math.floor(abs / 100)}.${String(abs % 100).padStart(2, '0')}`,
    numerator: String(basisPoints),
    denominator: '10000',
  };
}

export function makePoint(overrides: Partial<PricePoint> = {}): PricePoint {
  return {
    id: POINT_1,
    product_id: PRODUCT_MILK,
    kind: 'bought',
    observed_on: '2026-10-01',
    store: { merchant_id: MERCHANT_FRESH, name: 'Fresh Mart' },
    paid: money('27.00'),
    quantity: '1',
    pack: { size: '500', unit: 'ml' },
    unit_factor: '1/1000',
    total_units: '0.5',
    per_unit: exactAmount('54.00'),
    per_pack: exactAmount('27.00'),
    source: 'manual',
    version: 1,
    created_at: '2026-10-01T06:00:00Z',
    updated_at: '2026-10-01T06:00:00Z',
    ...overrides,
  };
}

/** A point that triggered the usual-price hint (+20 % on a ₹55/L median). */
export function hintPoint(): PricePoint {
  return makePoint({
    id: POINT_4,
    observed_on: '2026-11-01',
    store: { merchant_id: MERCHANT_CORNER, name: 'Corner Store' },
    paid: money('33.00'),
    per_unit: exactAmount('66.00'),
    per_pack: exactAmount('33.00'),
    usual: {
      usual: exactAmount('55.00'),
      change: ratio(2000),
      triggered: true,
      threshold_pct: 15,
      basis: [
        {
          point_id: POINT_1,
          observed_on: '2026-10-01',
          per_unit: money('54.00'),
          store: 'Fresh Mart',
        },
        {
          point_id: POINT_2,
          observed_on: '2026-10-10',
          per_unit: money('56.00'),
          store: 'Fresh Mart',
        },
        {
          point_id: POINT_3,
          observed_on: '2026-10-20',
          per_unit: money('55.00'),
          store: 'Fresh Mart',
        },
      ],
    },
  });
}

export function makeProduct(overrides: Partial<TrackedProduct> = {}): TrackedProduct {
  return {
    id: PRODUCT_MILK,
    name: 'Amul Taaza milk',
    group: 'Milk',
    unit: 'L',
    default_pack: { size: '500', unit: 'ml' },
    is_fuel: false,
    capture_rules: [
      { match_type: 'contains', pattern: 'amul taaza', merchant_ids: [], merchant_names: [] },
    ],
    archived: false,
    point_count: 4,
    unit_locked: true,
    latest: {
      point_id: POINT_4,
      observed_on: '2026-11-01',
      kind: 'bought',
      per_unit: exactAmount('54.67', {
        decimal: '54.666667',
        numerator: '16400',
        denominator: '3',
      }),
      store: { merchant_id: MERCHANT_CORNER, name: 'Corner Store' },
    },
    change_12m: {
      currency: 'INR',
      change: ratio(833),
      old_average: exactAmount('50.00'),
      new_average: exactAmount('54.17', { decimal: '54.166667' }),
      earlier_points: 3,
      recent_points: 4,
    },
    flags: ['price_above_usual'],
    currencies: ['INR'],
    version: 5,
    created_at: '2026-09-01T06:00:00Z',
    updated_at: '2026-11-01T06:00:00Z',
    ...overrides,
  };
}

export function makeDetail(overrides: Partial<TrackedProductDetail> = {}): TrackedProductDetail {
  const points = [
    hintPoint(),
    makePoint({
      id: POINT_SEEN,
      kind: 'seen',
      observed_on: '2026-10-25',
      store: { merchant_id: MERCHANT_CORNER, name: 'Corner Store' },
      paid: money('30.00'),
      per_unit: exactAmount('60.00'),
    }),
    makePoint({
      id: POINT_3,
      observed_on: '2026-10-20',
      paid: money('27.50'),
      per_unit: exactAmount('55.00'),
    }),
    makePoint({
      id: POINT_2,
      observed_on: '2026-10-10',
      paid: money('32.80'),
      quantity: '3',
      pack: { size: '450', unit: 'ml' },
      total_units: '1.35',
      per_unit: exactAmount('24.30', {
        decimal: '24.296296',
        numerator: '65600',
        denominator: '27',
      }),
    }),
    makePoint(),
  ];
  return {
    ...makeProduct(),
    points,
    series: [
      {
        currency: 'INR',
        store: { merchant_id: MERCHANT_FRESH, name: 'Fresh Mart' },
        points: [
          {
            point_id: POINT_1,
            observed_on: '2026-10-01',
            per_unit: money('54.00'),
            kind: 'bought',
          },
          {
            point_id: POINT_2,
            observed_on: '2026-10-10',
            per_unit: money('24.30'),
            kind: 'bought',
          },
          {
            point_id: POINT_3,
            observed_on: '2026-10-20',
            per_unit: money('55.00'),
            kind: 'bought',
          },
        ],
      },
      {
        currency: 'INR',
        store: { merchant_id: MERCHANT_CORNER, name: 'Corner Store' },
        points: [
          {
            point_id: POINT_SEEN,
            observed_on: '2026-10-25',
            per_unit: money('60.00'),
            kind: 'seen',
          },
          {
            point_id: POINT_4,
            observed_on: '2026-11-01',
            per_unit: money('66.00'),
            kind: 'bought',
          },
        ],
      },
    ],
    changes: [
      {
        currency: 'INR',
        change: ratio(833),
        old_average: exactAmount('50.00'),
        new_average: exactAmount('54.17', { decimal: '54.166667' }),
        earlier_points: 3,
        recent_points: 4,
      },
    ],
    cheapest_90d: [
      {
        currency: 'INR',
        store: { merchant_id: MERCHANT_FRESH, name: 'Fresh Mart' },
        point_id: POINT_2,
        observed_on: '2026-10-10',
        per_unit: exactAmount('24.30', { decimal: '24.296296' }),
        considered: 4,
        stores: 2,
      },
    ],
    pack_changes: [
      {
        currency: 'INR',
        store: { merchant_id: MERCHANT_FRESH, name: 'Fresh Mart' },
        from_point_id: POINT_1,
        to_point_id: POINT_2,
        from_on: '2026-10-01',
        to_on: '2026-10-10',
        from_pack: { size: '0.5', unit: 'L' },
        to_pack: { size: '0.45', unit: 'L' },
        from_per_pack: exactAmount('27.00'),
        to_per_pack: exactAmount('27.00'),
        per_pack_change: ratio(0),
        per_unit_change: ratio(1111),
        shrinkflation: true,
      },
    ],
    hint_threshold_pct: 15,
    ...overrides,
  };
}

export function makeSettings(overrides: Partial<PriceBookSettings> = {}): PriceBookSettings {
  return { hint_threshold_pct: 15, hint_insights: true, version: 0, ...overrides };
}

export function makeInflationCurrency(
  overrides: Partial<InflationCurrency> = {},
): InflationCurrency {
  return {
    currency: 'INR',
    product_count: 2,
    earlier_total: money('3000.00'),
    recent_total: money('3300.00'),
    spending: money('120000.00'),
    coverage: ratio(275),
    low_coverage: true,
    rate: ratio(733),
    rows: [
      {
        product_id: PRODUCT_MILK,
        name: 'Amul Taaza milk',
        group: 'Milk',
        unit: 'L',
        earlier_spend: money('2000.00'),
        recent_spend: money('2200.00'),
        weight: ratio(6667),
        old_average: exactAmount('50.00'),
        new_average: exactAmount('54.17', { decimal: '54.166667' }),
        change: ratio(833),
        contribution: ratio(556),
        earlier_points: 40,
        recent_points: 41,
      },
      {
        product_id: PRODUCT_RICE,
        name: 'Sona masoori rice',
        unit: 'kg',
        earlier_spend: money('1000.00'),
        recent_spend: money('1100.00'),
        weight: ratio(3333),
        old_average: exactAmount('60.00'),
        new_average: exactAmount('63.20'),
        change: ratio(533),
        contribution: ratio(178),
        earlier_points: 4,
        recent_points: 4,
      },
    ],
    ...overrides,
  };
}

export function makeInflation(overrides: Partial<MyInflation> = {}): MyInflation {
  return {
    as_of: '2026-11-17',
    recent: { from: '2025-11-18', to: '2026-11-17' },
    earlier: { from: '2024-11-18', to: '2025-11-17' },
    currencies: [makeInflationCurrency()],
    not_in_basket: [{ product_id: PRODUCT_PETROL, name: 'Petrol', reason: 'no_earlier_purchase' }],
    benchmarks: [],
    ...overrides,
  };
}

export function makeVehicle(overrides: Partial<FuelVehicle> = {}): FuelVehicle {
  return {
    item_id: VEHICLE_CAR,
    name: 'Hatchback',
    status: 'owned',
    usage_unit: 'km',
    eligible: true,
    fuel_products: [PRODUCT_PETROL],
    fills: 3,
    ...overrides,
  };
}

export function makeFuelProduct(overrides: Partial<TrackedProduct> = {}): TrackedProduct {
  return makeProduct({
    id: PRODUCT_PETROL,
    name: 'Petrol',
    group: 'Fuel',
    unit: 'L',
    default_pack: { size: '1', unit: 'L' },
    is_fuel: true,
    vehicle_item_id: VEHICLE_CAR,
    vehicle_name: 'Hatchback',
    capture_rules: [],
    flags: [],
    change_12m: undefined,
    latest: {
      point_id: POINT_3,
      observed_on: '2026-10-20',
      kind: 'bought',
      per_unit: exactAmount('103.10'),
      store: { name: 'HP Pump' },
    },
    ...overrides,
  });
}

function fill(id: string, on: string, litres: string, paid: string, km: number, full: boolean) {
  return makePoint({
    id,
    product_id: PRODUCT_PETROL,
    observed_on: on,
    store: { name: 'HP Pump' },
    paid: money(paid),
    quantity: '1',
    pack: { size: litres, unit: 'L' },
    unit_factor: '1',
    total_units: litres,
    per_unit: exactAmount('103.00'),
    source: 'fuel',
    fuel: { full_tank: full, odometer_km: km, vehicle_item_id: VEHICLE_CAR },
  });
}

export function makeVehicleFuel(overrides: Partial<VehicleFuel> = {}): VehicleFuel {
  return {
    vehicle: makeVehicle(),
    segments: [
      {
        from_point_id: POINT_1,
        to_point_id: POINT_3,
        from_on: '2026-10-01',
        to_on: '2026-10-20',
        from_km: 10000,
        to_km: 10600,
        distance_km: 600,
        litres: '35.5',
        km_per_litre: { value: '16.90', numerator: '1200', denominator: '71' },
        cost: exactAmount('3659.05'),
        cost_per_km: exactAmount('6.10', { decimal: '6.098417' }),
        mixed_currency: false,
        point_ids: [POINT_2, POINT_3],
      },
    ],
    km_per_litre: { value: '16.90', numerator: '1200', denominator: '71' },
    distance_km: 600,
    litres: '35.5',
    cost_per_km: [
      {
        currency: 'INR',
        cost: exactAmount('3659.05'),
        cost_per_km: exactAmount('6.10', { decimal: '6.098417' }),
        distance_km: 600,
      },
    ],
    monthly: [{ month: '2026-10', spent: money('6741.00'), litres: '65.5', fills: 4 }],
    fills: [
      fill(POINT_4, '2026-10-28', '10', '1030.00', 10800, false),
      fill(POINT_3, '2026-10-20', '25.5', '2629.05', 10600, true),
      fill(POINT_2, '2026-10-10', '10', '1030.00', 10200, false),
      fill(POINT_1, '2026-10-01', '30', '3051.95', 10000, true),
    ],
    pending_point_ids: [POINT_4],
    ...overrides,
  };
}

export function makeSuggestions(
  overrides: Partial<PriceReceiptSuggestions> = {},
): PriceReceiptSuggestions {
  return {
    receipt_id: RECEIPT_ID,
    receipt_date: '2026-11-10',
    currency: 'INR',
    store: { merchant_id: MERCHANT_FRESH, name: 'Fresh Mart' },
    found_count: 1,
    added_count: 0,
    lines: [
      {
        line_item_id: LINE_MILK,
        position: 1,
        description: 'AMUL TAAZA 500ML',
        quantity: '2',
        paid: money('56.00'),
        matches: [
          {
            product_id: PRODUCT_MILK,
            name: 'Amul Taaza milk',
            unit: 'L',
            match_type: 'contains',
            pattern: 'amul taaza',
            pack: { size: '500', unit: 'ml' },
            quantity: '2',
            already_added: false,
            archived: false,
            fill_up_required: false,
            preview_per_unit: exactAmount('56.00'),
          },
        ],
      },
      {
        line_item_id: LINE_BREAD,
        position: 2,
        description: 'BROWN BREAD',
        paid: money('45.00'),
        matches: [],
        track: {
          name: 'BROWN BREAD',
          capture_rule: {
            match_type: 'equals',
            pattern: 'BROWN BREAD',
            merchant_ids: [MERCHANT_FRESH],
          },
        },
      },
    ],
    ...overrides,
  };
}
