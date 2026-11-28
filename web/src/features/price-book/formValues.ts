import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import type { Translate } from '@/shared/i18n/types';
import { isPriceUnit, packUnitsFor } from './labels';
import type {
  MatchType,
  PriceUnit,
  ReceiptTrackPrefill,
  TrackedProductDetail,
  TrackedProductInput,
} from './types';

export const NAME_MAX = 120;
export const GROUP_MAX = 60;
export const NOTES_MAX = 500;
export const PATTERN_MAX = 120;
export const STORE_MAX = 120;
export const NOTE_MAX = 300;
export const MAX_RULES = 10;

export interface MerchantChoice {
  id: string;
  name: string;
}

export interface RuleDraft {
  /** Stable React key for the row. */
  key: string;
  matchType: MatchType;
  pattern: string;
  merchants: MerchantChoice[];
}

export interface ProductFormValues {
  name: string;
  group: string;
  unit: PriceUnit;
  packSize: string;
  packUnit: PriceUnit;
  notes: string;
  isFuel: boolean;
  vehicleItemId: string;
  rules: RuleDraft[];
}

let ruleSequence = 0;

export function newRule(partial: Partial<Omit<RuleDraft, 'key'>> = {}): RuleDraft {
  ruleSequence += 1;
  return {
    key: `rule-${ruleSequence}`,
    matchType: partial.matchType ?? 'contains',
    pattern: partial.pattern ?? '',
    merchants: partial.merchants ?? [],
  };
}

export function emptyProductValues(): ProductFormValues {
  return {
    name: '',
    group: '',
    unit: 'kg',
    packSize: '1',
    packUnit: 'kg',
    notes: '',
    isFuel: false,
    vehicleItemId: '',
    rules: [],
  };
}

/** A receipt line's "Track this product": its name and an equals rule at that store. */
export function prefillValues(prefill: ReceiptTrackPrefill): ProductFormValues {
  const rule = prefill.capture_rule;
  return {
    ...emptyProductValues(),
    name: prefill.name.slice(0, NAME_MAX),
    rules: [
      newRule({
        matchType: rule.match_type,
        pattern: rule.pattern,
        // The prefill names no merchant: the picker looks each one up by ID.
        merchants: (rule.merchant_ids ?? []).map((id) => ({ id, name: '' })),
      }),
    ],
  };
}

export function productValues(product: TrackedProductDetail): ProductFormValues {
  return {
    name: product.name,
    group: product.group ?? '',
    unit: product.unit,
    packSize: product.default_pack.size,
    packUnit: product.default_pack.unit,
    notes: product.notes ?? '',
    isFuel: product.is_fuel,
    vehicleItemId: product.vehicle_item_id ?? '',
    rules: product.capture_rules.map((rule) =>
      newRule({
        matchType: rule.match_type,
        pattern: rule.pattern,
        merchants: rule.merchant_ids.map((id, index) => ({
          id,
          name: rule.merchant_names[index] ?? '',
        })),
      }),
    ),
  };
}

/**
 * A quantity or pack size as the API reads it (up to 3 decimals, more than
 * zero): "1,5" → "1.5", "500" → "500". Null when it can't be read exactly.
 */
export function readQuantity(raw: string, locale: string): string | null {
  const result = normalizeDecimalInput(raw, locale, { exponent: 3 });
  if (!result.ok) return null;
  const trimmed = result.value.includes('.')
    ? result.value.replace(/0+$/, '').replace(/\.$/, '')
    : result.value;
  if (!/^\d{1,10}(\.\d{1,3})?$/.test(trimmed)) return null;
  return trimmed;
}

export type ProductErrors = Partial<Record<string, string>>;

export function ruleErrorKey(index: number, field: 'pattern' | 'merchants'): string {
  return `rules.${index}.${field}`;
}

/** Checks the form; returns the API body or the problems by field. */
export function validateProduct(
  values: ProductFormValues,
  t: Translate,
  locale: string,
): { errors: ProductErrors; input: TrackedProductInput | null } {
  const errors: ProductErrors = {};
  const name = values.name.trim();
  if (!name) errors.name = t('priceBook.form.nameRequired');
  else if (name.length > NAME_MAX) errors.name = t('priceBook.form.tooLong', { count: NAME_MAX });
  const group = values.group.trim();
  if (group.length > GROUP_MAX) errors.group = t('priceBook.form.tooLong', { count: GROUP_MAX });
  const unit: PriceUnit = values.isFuel ? 'L' : values.unit;
  if (!isPriceUnit(unit)) errors.unit = t('priceBook.form.unitRequired');
  const packSize = readQuantity(values.packSize, locale);
  if (!packSize) errors.packSize = t('priceBook.form.quantityInvalid');
  const packUnit = packUnitsFor(unit).includes(values.packUnit) ? values.packUnit : unit;
  const notes = values.notes.trim();
  if (notes.length > NOTES_MAX) errors.notes = t('priceBook.form.tooLong', { count: NOTES_MAX });
  values.rules.forEach((rule, index) => {
    const pattern = rule.pattern.trim();
    if (!pattern) errors[ruleErrorKey(index, 'pattern')] = t('priceBook.form.patternRequired');
    else if (pattern.length > PATTERN_MAX) {
      errors[ruleErrorKey(index, 'pattern')] = t('priceBook.form.tooLong', { count: PATTERN_MAX });
    }
  });
  if (Object.keys(errors).length > 0 || !packSize) return { errors, input: null };
  return {
    errors,
    input: {
      name,
      ...(group ? { group } : {}),
      unit,
      default_pack_size: packSize,
      default_pack_unit: packUnit,
      ...(notes ? { notes } : {}),
      is_fuel: values.isFuel,
      ...(values.isFuel && values.vehicleItemId ? { vehicle_item_id: values.vehicleItemId } : {}),
      capture_rules: values.rules.map((rule) => ({
        match_type: rule.matchType,
        pattern: rule.pattern.trim(),
        merchant_ids: rule.merchants.map((merchant) => merchant.id),
      })),
    },
  };
}
