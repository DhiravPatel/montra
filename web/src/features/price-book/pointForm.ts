import { isLocalDate } from '@/shared/formatting/dates';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { decimalIssueMessage } from '@/shared/forms/decimalField';
import type { Translate } from '@/shared/i18n/types';
import { NOTE_MAX, readQuantity, STORE_MAX } from './formValues';
import { packUnitsFor } from './labels';
import type {
  PointKind,
  PricePoint,
  PricePointInput,
  PricePointUpdate,
  PriceUnit,
  TrackedProduct,
  TrackedProductDetail,
} from './types';

/**
 * A fuel product linked to a vehicle takes bought prices only as fill-ups
 * (the API refuses a plain bought price with 422 fuel_fill_required, ADR-067):
 * litres, the odometer reading and whether the tank was filled to full, so
 * mileage counts it. Price checks ("seen, not bought") stay allowed.
 */
export function takesFillsOnly(product: TrackedProduct): boolean {
  return product.is_fuel && Boolean(product.vehicle_item_id);
}

/** A price typed by hand (a purchase or a price check). */
export interface PointFormValues {
  kind: PointKind;
  paid: string;
  currency: string;
  store: string;
  packSize: string;
  packUnit: PriceUnit;
  quantity: string;
  observedOn: string;
  mrp: string;
  note: string;
  /** Fuel fill-ups only. */
  odometer: string;
  fullTank: boolean;
}

export type PointErrors = Partial<Record<keyof PointFormValues, string>>;

export function newPointValues(
  product: TrackedProductDetail,
  currency: string,
  today: string,
): PointFormValues {
  return {
    // Fuel for a vehicle is bought only as a fill-up: by hand, a price check.
    kind: takesFillsOnly(product) ? 'seen' : 'bought',
    paid: '',
    currency,
    store: '',
    packSize: product.default_pack.size,
    packUnit: product.default_pack.unit,
    quantity: '1',
    observedOn: today,
    mrp: '',
    note: '',
    odometer: '',
    fullTank: true,
  };
}

export function pointValues(point: PricePoint): PointFormValues {
  return {
    kind: point.kind,
    paid: point.paid.amount,
    currency: point.paid.currency,
    store: point.store?.name ?? '',
    packSize: point.pack.size,
    packUnit: point.pack.unit,
    quantity: point.quantity,
    observedOn: point.observed_on,
    mrp: point.mrp?.amount ?? '',
    note: point.note ?? '',
    odometer: point.fuel ? String(point.fuel.odometer_km) : '',
    fullTank: point.fuel?.full_tank ?? true,
  };
}

interface Context {
  t: Translate;
  locale: string;
  exponent: number;
  today: string;
  unit: PriceUnit;
}

interface Checked {
  errors: PointErrors;
  paid: string | null;
  mrp: string | null;
  packSize: string | null;
  quantity: string | null;
  odometer: number | null;
}

function check(values: PointFormValues, context: Context, fuel: boolean): Checked {
  const { t, locale, exponent, today } = context;
  const errors: PointErrors = {};
  const paid = normalizeDecimalInput(values.paid, locale, { exponent });
  if (!paid.ok) errors.paid = decimalIssueMessage(paid.issue, t, values.currency, exponent);
  let mrp: string | null = null;
  if (values.mrp.trim()) {
    const result = normalizeDecimalInput(values.mrp, locale, { exponent });
    if (result.ok) mrp = result.value;
    else errors.mrp = decimalIssueMessage(result.issue, t, values.currency, exponent);
  }
  const packSize = readQuantity(values.packSize, locale);
  if (!packSize) errors.packSize = t('priceBook.form.quantityInvalid');
  const quantity = readQuantity(values.quantity, locale);
  if (!quantity) errors.quantity = t('priceBook.form.quantityInvalid');
  if (!isLocalDate(values.observedOn) || values.observedOn > today) {
    errors.observedOn = t('validation.dateInvalid');
  }
  if (values.store.trim().length > STORE_MAX) {
    errors.store = t('priceBook.form.tooLong', { count: STORE_MAX });
  }
  if (values.note.trim().length > NOTE_MAX) {
    errors.note = t('priceBook.form.tooLong', { count: NOTE_MAX });
  }
  let odometer: number | null = null;
  if (fuel) {
    const raw = values.odometer.trim();
    if (!/^\d{1,9}$/.test(raw)) errors.odometer = t('priceBook.fuel.odometerInvalid');
    else odometer = Number(raw);
  }
  return {
    errors,
    paid: paid.ok ? paid.value : null,
    mrp,
    packSize,
    quantity,
    odometer,
  };
}

/** The body of POST /price-book/products/{id}/points, or the problems by field. */
export function validateNewPoint(
  values: PointFormValues,
  context: Context,
): { errors: PointErrors; input: PricePointInput | null } {
  const checked = check(values, context, false);
  if (Object.keys(checked.errors).length > 0 || !checked.paid) {
    return { errors: checked.errors, input: null };
  }
  const packUnit = packUnitsFor(context.unit).includes(values.packUnit)
    ? values.packUnit
    : context.unit;
  const store = values.store.trim();
  const note = values.note.trim();
  return {
    errors: {},
    input: {
      kind: values.kind,
      paid: checked.paid,
      currency: values.currency,
      ...(store ? { store } : {}),
      ...(checked.packSize ? { pack_size: checked.packSize } : {}),
      pack_unit: packUnit,
      ...(checked.quantity ? { quantity: checked.quantity } : {}),
      observed_on: values.observedOn,
      ...(checked.mrp ? { mrp: checked.mrp } : {}),
      ...(note ? { note } : {}),
    },
  };
}

/**
 * The body of PATCH /price-book/points/{id}: only the fields that changed
 * (fields left out keep their value). A price from a transaction keeps the
 * transaction's amount and date, so those can't change here.
 */
export function validatePointUpdate(
  values: PointFormValues,
  point: PricePoint,
  context: Context,
): { errors: PointErrors; input: PricePointUpdate | null } {
  const linked = point.source === 'transaction';
  const fuel = point.source === 'fuel';
  const before = pointValues(point);
  const checked = check(linked ? { ...values, paid: point.paid.amount } : values, context, fuel);
  if (Object.keys(checked.errors).length > 0 || !checked.paid) {
    return { errors: checked.errors, input: null };
  }
  const packUnit = packUnitsFor(context.unit).includes(values.packUnit)
    ? values.packUnit
    : context.unit;
  const input: PricePointUpdate = { version: point.version };
  if (!linked && !fuel && values.kind !== point.kind) input.kind = values.kind;
  if (!linked && checked.paid !== point.paid.amount) input.paid = checked.paid;
  if (!linked && values.observedOn !== point.observed_on) input.observed_on = values.observedOn;
  if (values.store.trim() !== before.store) input.store = values.store.trim();
  if (checked.packSize && checked.packSize !== point.pack.size) input.pack_size = checked.packSize;
  if (packUnit !== point.pack.unit) input.pack_unit = packUnit;
  if (checked.quantity && checked.quantity !== point.quantity) input.quantity = checked.quantity;
  if ((checked.mrp ?? '') !== before.mrp) input.mrp = checked.mrp ?? '';
  if (values.note.trim() !== before.note) input.note = values.note.trim();
  if (fuel && checked.odometer !== null && checked.odometer !== point.fuel?.odometer_km) {
    input.odometer_km = checked.odometer;
  }
  if (fuel && values.fullTank !== before.fullTank) input.full_tank = values.fullTank;
  return { errors: {}, input };
}
