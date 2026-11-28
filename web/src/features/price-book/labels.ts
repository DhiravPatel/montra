import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type {
  FuelVehicle,
  MatchType,
  NotInBasketReason,
  PointKind,
  PointSource,
  PriceUnit,
  ProductFlag,
  ProductStatusFilter,
} from './types';

/*
 * Localized labels for the Price Book enums. The maps are typed against the
 * generated unions, so a value added to the contract fails compilation
 * until it has a label.
 */

export const PRICE_UNITS = [
  'kg',
  'g',
  'L',
  'ml',
  'piece',
  'pack',
  'km',
  'hour',
  'visit',
  'month',
] as const satisfies readonly PriceUnit[];

type MissingUnits = Exclude<PriceUnit, (typeof PRICE_UNITS)[number]>;
/** Compile-time check: every contract unit is listed above. */
export const priceUnitsAreListed: [MissingUnits] extends [never] ? true : MissingUnits = true;

export function isPriceUnit(value: unknown): value is PriceUnit {
  return typeof value === 'string' && (PRICE_UNITS as readonly string[]).includes(value);
}

/** The unit's name in a picker ("Litre (L)"). */
export const unitLabel: Readonly<Record<PriceUnit, MessageKey>> = {
  kg: 'priceBook.unit.kg',
  g: 'priceBook.unit.g',
  L: 'priceBook.unit.L',
  ml: 'priceBook.unit.ml',
  piece: 'priceBook.unit.piece',
  pack: 'priceBook.unit.pack',
  km: 'priceBook.unit.km',
  hour: 'priceBook.unit.hour',
  visit: 'priceBook.unit.visit',
  month: 'priceBook.unit.month',
};

/** The unit's short symbol after a number or a price ("500 ml", "₹54/L"). */
export const unitSymbol: Readonly<Record<PriceUnit, MessageKey>> = {
  kg: 'priceBook.symbol.kg',
  g: 'priceBook.symbol.g',
  L: 'priceBook.symbol.L',
  ml: 'priceBook.symbol.ml',
  piece: 'priceBook.symbol.piece',
  pack: 'priceBook.symbol.pack',
  km: 'priceBook.symbol.km',
  hour: 'priceBook.symbol.hour',
  visit: 'priceBook.symbol.visit',
  month: 'priceBook.symbol.month',
};

/** Units convert only within one dimension (g ↔ kg, ml ↔ L). */
const DIMENSIONS: readonly (readonly PriceUnit[])[] = [
  ['kg', 'g'],
  ['L', 'ml'],
];

/** Pack units allowed for a product measured in `unit` (its own dimension). */
export function packUnitsFor(unit: PriceUnit): readonly PriceUnit[] {
  return DIMENSIONS.find((dimension) => dimension.includes(unit)) ?? [unit];
}

export const matchTypeLabel: Readonly<Record<MatchType, MessageKey>> = {
  contains: 'priceBook.match.contains',
  starts_with: 'priceBook.match.starts_with',
  equals: 'priceBook.match.equals',
};

export const MATCH_TYPES = [
  'contains',
  'starts_with',
  'equals',
] as const satisfies readonly MatchType[];

export const flagLook: Readonly<
  Record<ProductFlag, { label: MessageKey; icon: IconName; tone: Tone }>
> = {
  shrinkflation: { label: 'priceBook.flag.shrinkflation', icon: 'minus', tone: 'warning' },
  price_above_usual: {
    label: 'priceBook.flag.price_above_usual',
    icon: 'trending-up',
    tone: 'warning',
  },
};

export const kindLabel: Readonly<Record<PointKind, MessageKey>> = {
  bought: 'priceBook.kind.bought',
  seen: 'priceBook.kind.seen',
};

export const sourceLabel: Readonly<Record<PointSource, MessageKey>> = {
  manual: 'priceBook.source.manual',
  transaction: 'priceBook.source.transaction',
  receipt: 'priceBook.source.receipt',
  fuel: 'priceBook.source.fuel',
  shopping_list: 'priceBook.source.shopping_list',
};

export const notInBasketLabel: Readonly<Record<NotInBasketReason, MessageKey>> = {
  no_recent_purchase: 'priceBook.inflation.reason.no_recent_purchase',
  no_earlier_purchase: 'priceBook.inflation.reason.no_earlier_purchase',
  no_purchases: 'priceBook.inflation.reason.no_purchases',
};

export const STATUS_FILTERS = [
  'active',
  'archived',
  'all',
] as const satisfies readonly ProductStatusFilter[];

export function isStatusFilter(value: unknown): value is ProductStatusFilter {
  return typeof value === 'string' && (STATUS_FILTERS as readonly string[]).includes(value);
}

export const statusFilterLabel: Readonly<Record<ProductStatusFilter, MessageKey>> = {
  active: 'priceBook.list.status.active',
  archived: 'priceBook.list.status.archived',
  all: 'priceBook.list.status.all',
};

export const vehicleStatusLabel: Readonly<Record<FuelVehicle['status'], MessageKey>> = {
  owned: 'priceBook.vehicle.status.owned',
  lent: 'priceBook.vehicle.status.lent',
  in_repair: 'priceBook.vehicle.status.in_repair',
  sold: 'priceBook.vehicle.status.sold',
  given_away: 'priceBook.vehicle.status.given_away',
  discarded: 'priceBook.vehicle.status.discarded',
  lost: 'priceBook.vehicle.status.lost',
  stolen: 'priceBook.vehicle.status.stolen',
};
