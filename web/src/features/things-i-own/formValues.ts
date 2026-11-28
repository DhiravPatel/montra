import { decimalToInput } from '@/shared/formatting/decimal';
import type {
  OwnedClearField,
  OwnedCoverageInput,
  OwnedCoverageKind,
  OwnedDocumentInput,
  OwnedItemDetail,
  OwnedItemInput,
  OwnedItemPatch,
  OwnedItemPrefill,
  OwnedSourceRef,
  OwnedUsageMethod,
  OwnedUsagePeriod,
  OwnedUsageUnit,
} from './types';

/** A coverage typed on the new-item form (extended warranty or insurance). */
export interface CoverageDraft {
  key: string;
  kind: OwnedCoverageKind;
  provider: string;
  endsOn: string;
  policyRef: string;
  cost: string;
}

/** A file uploaded on the new-item form, attached when the item is created. */
export interface DocumentDraft {
  fileId: string;
  kind: OwnedDocumentInput['kind'];
  filename: string;
}

export interface ItemFormValues {
  name: string;
  currency: string;
  price: string;
  purchasedOn: string;
  sellerName: string;
  categoryId: string;
  room: string;
  model: string;
  serialNumber: string;
  /** '0' (none), '7', '10', '15' or '30'. */
  returnWindow: string;
  warrantyMonths: string;
  warrantyStarts: 'purchase' | 'installation';
  installedOn: string;
  usageMethod: OwnedUsageMethod | 'none';
  usageUnit: OwnedUsageUnit;
  estimateCount: string;
  estimatePeriod: OwnedUsagePeriod;
  currentValue: string;
  depreciationYears: string;
  notes: string;
  /** Edit only: the item this one is an accessory of ('' for none). */
  parentItemId: string;
  coverages: CoverageDraft[];
  documents: DocumentDraft[];
}

/** The validated values with every amount in canonical decimal form. */
export interface ItemFormResult {
  values: ItemFormValues;
  /** Canonical decimal (e.g. "45000.00"). */
  price: string;
  /** Canonical decimal, or '' when not entered. */
  currentValue: string;
  /** Canonical decimal cost per coverage (same order), '' when not entered. */
  coverageCosts: string[];
}

export function emptyItemValues(currency: string, today: string): ItemFormValues {
  return {
    name: '',
    currency,
    price: '',
    purchasedOn: today,
    sellerName: '',
    categoryId: '',
    room: '',
    model: '',
    serialNumber: '',
    returnWindow: '0',
    warrantyMonths: '',
    warrantyStarts: 'purchase',
    installedOn: '',
    usageMethod: 'none',
    usageUnit: 'km',
    estimateCount: '',
    estimatePeriod: 'week',
    currentValue: '',
    depreciationYears: '',
    notes: '',
    parentItemId: '',
    coverages: [],
    documents: [],
  };
}

/** The new-item form filled in from a transaction, receipt or Think Twice item. */
export function prefillValues(
  prefill: OwnedItemPrefill,
  base: ItemFormValues,
  locale: string,
): ItemFormValues {
  return {
    ...base,
    name: prefill.name ?? base.name,
    currency: prefill.price?.currency ?? base.currency,
    price: prefill.price ? decimalToInput(prefill.price.amount, locale) : base.price,
    purchasedOn: prefill.purchased_on ?? base.purchasedOn,
    sellerName: prefill.seller_name ?? base.sellerName,
    categoryId: prefill.category_id ?? base.categoryId,
  };
}

/** How uses are counted for this item (`usage_settings`; `usage` lists the readings and check-ins). */
export function usageOf(item: Pick<OwnedItemDetail, 'usage_settings'>): {
  method: OwnedUsageMethod;
  unit: OwnedUsageUnit | undefined;
  estimateCount: number | undefined;
  estimatePeriod: OwnedUsagePeriod | undefined;
} | null {
  const settings = item.usage_settings;
  if (!settings) return null;
  return {
    method: settings.method,
    unit: settings.unit,
    estimateCount: settings.estimate_count,
    estimatePeriod: settings.estimate_period,
  };
}

export function itemToValues(item: OwnedItemDetail, locale: string): ItemFormValues {
  const usage = usageOf(item);
  return {
    name: item.name,
    currency: item.price.currency,
    price: decimalToInput(item.price.amount, locale),
    purchasedOn: item.purchased_on,
    sellerName: item.seller_name ?? '',
    categoryId: item.category_id ?? '',
    room: item.room ?? '',
    model: item.model ?? '',
    serialNumber: item.serial_number ?? '',
    returnWindow: String(item.return_window_days ?? 0),
    warrantyMonths: item.warranty ? String(item.warranty.months) : '',
    warrantyStarts: item.warranty?.starts === 'installation' ? 'installation' : 'purchase',
    installedOn: item.warranty?.starts === 'installation' ? item.warranty.start_on : '',
    usageMethod: usage?.method ?? 'none',
    usageUnit: usage?.unit ?? 'km',
    estimateCount: usage?.estimateCount ? String(usage.estimateCount) : '',
    estimatePeriod: usage?.estimatePeriod ?? 'week',
    currentValue: item.current_value ? decimalToInput(item.current_value.amount, locale) : '',
    depreciationYears: item.depreciation_years ? String(item.depreciation_years) : '',
    notes: item.notes ?? '',
    parentItemId: item.parent_item_id ?? '',
    coverages: [],
    documents: [],
  };
}

function text(value: string): string {
  return value.trim();
}

function wholeNumber(value: string): number {
  const trimmed = value.trim();
  return /^\d+$/.test(trimmed) ? Number(trimmed) : 0;
}

function usageFields(values: ItemFormValues) {
  switch (values.usageMethod) {
    case 'check_ins':
      return { usage_method: 'check_ins' as const };
    case 'estimated':
      return {
        usage_method: 'estimated' as const,
        usage_estimate_count: wholeNumber(values.estimateCount),
        usage_estimate_period: values.estimatePeriod,
      };
    case 'readings':
      return { usage_method: 'readings' as const, usage_unit: values.usageUnit };
    case 'none':
      return {};
  }
}

function coverageInput(draft: CoverageDraft, cost: string, currency: string): OwnedCoverageInput {
  return {
    kind: draft.kind,
    provider: text(draft.provider),
    ends_on: draft.endsOn,
    ...(text(draft.policyRef) ? { policy_ref_label: text(draft.policyRef) } : {}),
    ...(cost ? { cost, cost_currency: currency } : {}),
  };
}

/**
 * The create body: the source (when there is one) plus every field the
 * person sees (fields sent win over the source's); optional fields only
 * when filled.
 */
export function toItemInput(
  { values, price, currentValue, coverageCosts }: ItemFormResult,
  source: OwnedSourceRef | null,
): OwnedItemInput {
  const months = wholeNumber(values.warrantyMonths);
  const years = wholeNumber(values.depreciationYears);
  const returnDays = wholeNumber(values.returnWindow);
  return {
    ...(source?.kind === 'transaction' ? { transaction_id: source.id } : {}),
    ...(source?.kind === 'receipt' ? { receipt_id: source.id } : {}),
    ...(source?.kind === 'wishlist' ? { wishlist_item_id: source.id } : {}),
    name: text(values.name),
    price,
    currency: values.currency,
    purchased_on: values.purchasedOn,
    ...(text(values.sellerName) ? { seller_name: text(values.sellerName) } : {}),
    ...(values.categoryId ? { category_id: values.categoryId } : {}),
    ...(text(values.room) ? { room: text(values.room) } : {}),
    ...(text(values.model) ? { model: text(values.model) } : {}),
    ...(text(values.serialNumber) ? { serial_number: text(values.serialNumber) } : {}),
    ...(returnDays > 0 ? { return_window_days: returnDays as 7 | 10 | 15 | 30 } : {}),
    ...(months > 0
      ? {
          warranty_months: months,
          warranty_starts: values.warrantyStarts,
          ...(values.warrantyStarts === 'installation' ? { installed_on: values.installedOn } : {}),
        }
      : {}),
    ...usageFields(values),
    ...(currentValue ? { current_value: currentValue } : {}),
    ...(years > 0 ? { depreciation_years: years } : {}),
    ...(text(values.notes) ? { notes: text(values.notes) } : {}),
    ...(values.coverages.length > 0
      ? {
          coverages: values.coverages.map((draft, index) =>
            coverageInput(draft, coverageCosts[index] ?? '', values.currency),
          ),
        }
      : {}),
    ...(values.documents.length > 0
      ? {
          documents: values.documents.map((document) => ({
            file_id: document.fileId,
            kind: document.kind,
          })),
        }
      : {}),
  };
}

/**
 * Only what changed, with the version that was edited; emptied optional
 * text fields go in `clear`, and 0 / 'none' / '' remove the numbers.
 */
export function toItemPatch(
  { values, price, currentValue }: ItemFormResult,
  item: OwnedItemDetail,
): OwnedItemPatch {
  const patch: OwnedItemPatch = { version: item.version };
  const clear: OwnedClearField[] = [];
  const name = text(values.name);
  if (name !== item.name) patch.name = name;
  if (price !== item.price.amount) patch.price = price;
  if (values.purchasedOn !== item.purchased_on) patch.purchased_on = values.purchasedOn;
  const optional = (
    field: 'seller_name' | 'room' | 'model' | 'serial_number' | 'notes',
    value: string,
    current: string | undefined,
  ) => {
    const next = text(value);
    if (next === (current ?? '')) return;
    if (next) patch[field] = next;
    else clear.push(field);
  };
  optional('seller_name', values.sellerName, item.seller_name);
  optional('room', values.room, item.room);
  optional('model', values.model, item.model);
  optional('serial_number', values.serialNumber, item.serial_number);
  optional('notes', values.notes, item.notes);
  if (values.categoryId !== (item.category_id ?? '')) {
    if (values.categoryId) patch.category_id = values.categoryId;
    else clear.push('category_id');
  }
  // An accessory link (one level only); unlinking clears it.
  if (values.parentItemId !== (item.parent_item_id ?? '')) {
    if (values.parentItemId) patch.parent_item_id = values.parentItemId;
    else clear.push('parent_item_id');
  }
  const returnDays = wholeNumber(values.returnWindow);
  if (returnDays !== (item.return_window_days ?? 0)) {
    patch.return_window_days = returnDays as 0 | 7 | 10 | 15 | 30;
  }
  const months = wholeNumber(values.warrantyMonths);
  const warranty = item.warranty;
  if (months !== (warranty?.months ?? 0)) patch.warranty_months = months;
  if (months > 0 && warranty?.starts !== 'carried_over') {
    if (values.warrantyStarts !== (warranty?.starts ?? 'purchase')) {
      patch.warranty_starts = values.warrantyStarts;
    }
    if (
      values.warrantyStarts === 'installation' &&
      values.installedOn !== (warranty?.starts === 'installation' ? warranty.start_on : '')
    ) {
      patch.installed_on = values.installedOn;
    }
  }
  const usage = usageOf(item);
  if (values.usageMethod !== (usage?.method ?? 'none')) patch.usage_method = values.usageMethod;
  if (values.usageMethod === 'readings' && values.usageUnit !== usage?.unit) {
    patch.usage_unit = values.usageUnit;
  }
  // The estimate goes only when it changed (or the method just became estimated).
  if (values.usageMethod === 'estimated') {
    const count = wholeNumber(values.estimateCount);
    const switched = usage?.method !== 'estimated';
    if (switched || count !== usage.estimateCount) patch.usage_estimate_count = count;
    if (switched || values.estimatePeriod !== usage.estimatePeriod) {
      patch.usage_estimate_period = values.estimatePeriod;
    }
  }
  if (currentValue !== (item.current_value?.amount ?? '')) patch.current_value = currentValue;
  const years = wholeNumber(values.depreciationYears);
  if (years !== (item.depreciation_years ?? 0)) patch.depreciation_years = years;
  if (clear.length > 0) patch.clear = clear;
  return patch;
}
