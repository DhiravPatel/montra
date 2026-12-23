import type {
  HisaabItem,
  HisaabItemInput,
  HisaabItemPatch,
  HisaabKind,
  HisaabRole,
  HisaabUnit,
} from './types';

export interface HisaabFormValues {
  kind: HisaabKind;
  role: HisaabRole;
  label: string;
  currency: string;
  payBasis: 'monthly' | 'per_day';
  rate: string;
  unit: HisaabUnit;
  defaultQuantity: string;
  workDays: number[];
  paidLeaves: string;
  deductAbsences: boolean;
  startOn: string;
  endOn: string;
  notes: string;
}

export const HELPER_DAYS = [1, 2, 3, 4, 5, 6];
export const SUPPLY_DAYS = [1, 2, 3, 4, 5, 6, 7];

export function emptyHisaabForm(
  kind: HisaabKind,
  currency: string,
  today: string,
): HisaabFormValues {
  return {
    kind,
    role: kind === 'helper' ? 'maid' : 'milk',
    label: '',
    currency,
    payBasis: 'monthly',
    rate: '',
    unit: 'litre',
    defaultQuantity: '1',
    workDays: kind === 'helper' ? HELPER_DAYS : SUPPLY_DAYS,
    paidLeaves: '0',
    deductAbsences: false,
    startOn: today,
    endOn: '',
    notes: '',
  };
}

export function formFromItem(item: HisaabItem): HisaabFormValues {
  return {
    kind: item.kind,
    role: item.role,
    label: item.label,
    currency: item.currency,
    payBasis: item.pay_basis === 'per_day' ? 'per_day' : 'monthly',
    rate: item.current_rate.amount,
    unit: item.unit ?? 'litre',
    defaultQuantity: item.default_quantity ?? '1',
    workDays: item.work_days,
    paidLeaves: String(item.paid_leaves_per_month),
    deductAbsences: item.deduct_absences,
    startOn: item.start_on,
    endOn: item.end_on ?? '',
    notes: item.notes ?? '',
  };
}

/** Grouping separators and spaces are dropped; the server checks the rest. */
export function cleanDecimal(value: string): string {
  return value.trim().replace(/[,\s]/g, '');
}

const QTY = /^\d{1,4}(\.\d{1,2})?$/;

export function validQuantity(value: string): boolean {
  const v = cleanDecimal(value);
  if (!QTY.test(v)) return false;
  const n = Number(v);
  return n > 0 && n <= 1000;
}

const AMOUNT = /^\d+(\.\d{1,3})?$/;

export function validAmount(value: string): boolean {
  const v = cleanDecimal(value);
  return AMOUNT.test(v) && Number(v) > 0;
}

export type HisaabFormProblem =
  'label' | 'rate' | 'defaultQuantity' | 'workDays' | 'paidLeaves' | 'startOn' | 'endOn';

/** What the form must fix before sending (the server checks everything again). */
export function checkHisaabForm(
  values: HisaabFormValues,
  editing: boolean,
): Set<HisaabFormProblem> {
  const out = new Set<HisaabFormProblem>();
  if (values.label.trim() === '') out.add('label');
  if (!editing && !validAmount(values.rate)) out.add('rate');
  if (values.kind === 'supply' && !validQuantity(values.defaultQuantity))
    out.add('defaultQuantity');
  if (values.workDays.length === 0) out.add('workDays');
  const leaves = Number(values.paidLeaves);
  if (!/^\d{1,2}$/.test(values.paidLeaves.trim()) || leaves > 31) out.add('paidLeaves');
  if (values.startOn === '') out.add('startOn');
  if (values.endOn !== '' && values.startOn !== '' && values.endOn < values.startOn)
    out.add('endOn');
  return out;
}

function monthlyHelper(values: HisaabFormValues) {
  return values.kind === 'helper' && values.payBasis === 'monthly';
}

export function createBody(values: HisaabFormValues): HisaabItemInput {
  const supply = values.kind === 'supply';
  return {
    kind: values.kind,
    role: values.role,
    label: values.label.trim(),
    currency: values.currency,
    pay_basis: supply ? 'per_unit' : values.payBasis,
    rate: cleanDecimal(values.rate),
    ...(supply
      ? { unit: values.unit, default_quantity: cleanDecimal(values.defaultQuantity) }
      : {}),
    work_days: [...values.workDays].sort((a, b) => a - b),
    ...(monthlyHelper(values)
      ? { paid_leaves_per_month: Number(values.paidLeaves), deduct_absences: values.deductAbsences }
      : {}),
    start_on: values.startOn,
    ...(values.endOn ? { end_on: values.endOn } : {}),
    ...(values.notes.trim() ? { notes: values.notes.trim() } : {}),
  };
}

/** The changes against the item (kind, currency, pay basis and rate never change here). */
export function patchBody(values: HisaabFormValues, item: HisaabItem): HisaabItemPatch {
  const supply = values.kind === 'supply';
  return {
    version: item.version,
    role: values.role,
    label: values.label.trim(),
    ...(supply
      ? { unit: values.unit, default_quantity: cleanDecimal(values.defaultQuantity) }
      : {}),
    work_days: [...values.workDays].sort((a, b) => a - b),
    ...(monthlyHelper(values)
      ? { paid_leaves_per_month: Number(values.paidLeaves), deduct_absences: values.deductAbsences }
      : {}),
    start_on: values.startOn,
    end_on: values.endOn,
    notes: values.notes.trim(),
  };
}
