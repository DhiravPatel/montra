import { useMemo } from 'react';
import type { Money } from '@/shared/api/types';
import { formatLocalDate } from '@/shared/formatting/dates';
import { formatMoney } from '@/shared/formatting/money';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { unitSymbol } from './labels';
import type { PriceExactAmount, PricePackSize, PricePoint, PriceRatio, PriceUnit } from './types';

/*
 * Every number on a Price Book screen is the server's exact value: money as
 * its decimal string, per-unit prices with the 6-decimal value they were
 * rounded from, ratios as basis points. Nothing here does money arithmetic;
 * it only formats what the API sent, so each figure can be reproduced from
 * the table beside it.
 */

function money(amount: string, currency: string, locale: string): string {
  try {
    return formatMoney(amount, currency, locale);
  } catch {
    return `${amount} ${currency}`; // never hide a value because formatting failed
  }
}

/** A decimal string from the API with the locale's separators ("1.35" → "1.35", "1,35"). */
function decimalText(value: string, locale: string): string {
  const match = /^(-?)(\d+)(?:\.(\d+))?$/.exec(value);
  if (!match) return value;
  const [, sign = '', integer = '0', fraction] = match;
  const parts = new Intl.NumberFormat(locale, { useGrouping: true }).formatToParts(1234.5);
  const decimal = parts.find((part) => part.type === 'decimal')?.value ?? '.';
  const grouped = new Intl.NumberFormat(locale, { useGrouping: true }).format(BigInt(integer));
  return `${sign}${grouped}${fraction ? `${decimal}${fraction}` : ''}`;
}

export interface PriceFormat {
  locale: string;
  money: (value: Pick<Money, 'amount' | 'currency'>) => string;
  /** The rounded value of an exact amount ("₹54.67"). */
  rounded: (value: PriceExactAmount) => string;
  /** The 6-decimal value it was rounded from ("₹54.666667"), or null when no rounding happened. */
  unrounded: (value: PriceExactAmount) => string | null;
  /** "₹54.666667 → ₹54.67", or the rounded value alone when it was exact. */
  withRounding: (value: PriceExactAmount) => string;
  /** "₹54.67/L" (rounded). */
  perUnit: (value: Pick<Money, 'amount' | 'currency'>, unit: PriceUnit) => string;
  /** "+11.11 %" (signed) or "11.11 %". */
  percent: (ratio: PriceRatio, signed?: boolean) => string;
  /** A whole percent such as a threshold ("15 %"). */
  wholePercent: (value: number) => string;
  /** "500 ml". */
  pack: (pack: PricePackSize) => string;
  /** A decimal from the API in the locale ("1.35"). */
  decimal: (value: string) => string;
  /** "3 Nov 2026". */
  date: (value: string) => string;
  unit: (unit: PriceUnit) => string;
}

export function priceFormat(t: Translate, locale: string): PriceFormat {
  const percentFormat = (signed: boolean) =>
    new Intl.NumberFormat(locale, {
      style: 'percent',
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
      signDisplay: signed ? 'exceptZero' : 'auto',
    });
  const format: PriceFormat = {
    locale,
    money: (value) => money(value.amount, value.currency, locale),
    rounded: (value) => money(value.rounded.amount, value.rounded.currency, locale),
    unrounded: (value) =>
      value.exact ? null : money(value.decimal, value.rounded.currency, locale),
    withRounding: (value) => {
      const full = format.unrounded(value);
      const rounded = format.rounded(value);
      return full ? t('priceBook.rounding', { exact: full, rounded }) : rounded;
    },
    perUnit: (value, unit) =>
      t('priceBook.perUnit', {
        price: money(value.amount, value.currency, locale),
        unit: t(unitSymbol[unit]),
      }),
    // Basis points are integers; dividing by 10,000 only places the decimal point.
    percent: (ratio, signed = true) => percentFormat(signed).format(ratio.basis_points / 10_000),
    wholePercent: (value) =>
      new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 0 }).format(
        value / 100,
      ),
    pack: (pack) =>
      t('priceBook.quantityUnit', {
        value: decimalText(pack.size, locale),
        unit: t(unitSymbol[pack.unit]),
      }),
    decimal: (value) => decimalText(value, locale),
    date: (value) => formatLocalDate(value, locale),
    unit: (unit) => t(unitSymbol[unit]),
  };
  return format;
}

/** The Price Book formatters in the interface language. */
export function usePriceFormat(): PriceFormat {
  const { t, formatLocale } = useI18n();
  return useMemo(() => priceFormat(t, formatLocale), [t, formatLocale]);
}

/**
 * How a point's per-unit price is computed, from the point's own fields:
 * paid ÷ (quantity × pack size × unit factor) = paid ÷ total units.
 */
export function pointFormula(
  point: PricePoint,
  unit: PriceUnit,
  format: PriceFormat,
  t: Translate,
): string {
  return t('priceBook.formula', {
    paid: format.money(point.paid),
    quantity: format.decimal(point.quantity),
    pack: format.pack(point.pack),
    factor: point.unit_factor,
    total: t('priceBook.quantityUnit', {
      value: format.decimal(point.total_units),
      unit: format.unit(unit),
    }),
    result: format.withRounding(point.per_unit),
  });
}
