import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { isLocalDate } from '@/shared/formatting/dates';
import type { Translate } from '@/shared/i18n/types';
import type { LoanEventInput, LoanEventKind, LoanEventMode } from './types';

/** A prepayment, rate change, moratorium or foreclosure as typed. */
export interface EventValues {
  kind: LoanEventKind;
  amount: string;
  on: string;
  mode: LoanEventMode;
  monthly: boolean;
  annualRate: string;
  fromInstallment: string;
  months: string;
  interest: 'capitalize' | 'pay';
  planned: boolean;
  note: string;
}

export type EventField = keyof EventValues;
export type EventErrors = Partial<Record<EventField, string>>;

/** The modes each kind takes, its default first (the Indian norm for a rate change). */
export const MODES_BY_KIND: Readonly<Record<LoanEventKind, readonly LoanEventMode[]>> = {
  prepayment: ['reduce_tenure', 'reduce_emi'],
  rate_change: ['keep_emi', 'change_emi'],
  moratorium: ['extend_tenure', 'keep_end_date'],
  foreclosure: [],
};

/**
 * The other mode to offer when the API refuses this one: keeping the EMI
 * never repays the loan (emi_below_interest), runs past 600 installments
 * (tenure_limit_exceeded), or keeping the end date leaves no installment
 * after a moratorium (moratorium_past_end). Null when there is none.
 */
export function otherModeFor(code: string | null, values: EventValues): LoanEventMode | null {
  const keepEmiFails = code === 'emi_below_interest' || code === 'tenure_limit_exceeded';
  if (values.kind === 'rate_change' && values.mode === 'keep_emi' && keepEmiFails) {
    return 'change_emi';
  }
  if (values.kind === 'moratorium') {
    if (values.mode === 'extend_tenure' && keepEmiFails) return 'keep_end_date';
    if (values.mode === 'keep_end_date' && code === 'moratorium_past_end') return 'extend_tenure';
  }
  return null;
}

export function emptyEvent(kind: LoanEventKind, monthly = false): EventValues {
  return {
    kind,
    amount: '',
    on: '',
    mode: MODES_BY_KIND[kind][0] ?? 'reduce_tenure',
    monthly,
    annualRate: '',
    fromInstallment: '',
    months: '',
    interest: 'capitalize',
    planned: false,
    note: '',
  };
}

const WHOLE = /^\d{1,4}$/;
const RATE = /^\d{1,3}([.,]\d{1,4})?$/;

function whole(value: string, min: number): number | null {
  const text = value.trim();
  if (!WHOLE.test(text)) return null;
  const number = Number(text);
  return number >= min ? number : null;
}

/**
 * Reads the event fields into the API's LoanEventInput (the same shape a
 * what-if and a recorded event take), or the problems per field.
 */
export function parseEvent(
  values: EventValues,
  options: { locale: string; currency: string; exponent: number; t: Translate },
): { event: LoanEventInput | null; errors: EventErrors } {
  const { t } = options;
  const errors: EventErrors = {};
  const event: LoanEventInput = { kind: values.kind };
  const money = (text: string, allowZero: boolean): string | null => {
    const parsed = normalizeDecimalInput(text, options.locale, {
      exponent: options.exponent,
      allowZero,
    });
    if (parsed.ok) return parsed.value;
    errors.amount = decimalIssueMessage(parsed.issue, t, options.currency, options.exponent);
    return null;
  };
  switch (values.kind) {
    case 'prepayment': {
      const amount = money(values.amount, false);
      if (amount) event.amount = amount;
      if (!isLocalDate(values.on)) errors.on = t('loans.event.dateRequired');
      else event.on = values.on;
      if (values.monthly) {
        event.monthly = true;
        event.mode = 'reduce_tenure';
      } else {
        event.mode = values.mode;
      }
      break;
    }
    case 'foreclosure': {
      if (values.amount.trim() !== '') {
        const amount = money(values.amount, true);
        if (amount) event.amount = amount;
      }
      if (!isLocalDate(values.on)) errors.on = t('loans.event.dateRequired');
      else event.on = values.on;
      break;
    }
    case 'rate_change': {
      const rate = values.annualRate.trim();
      if (!RATE.test(rate)) errors.annualRate = t('loans.form.rateInvalid');
      else event.annual_rate = rate.replace(',', '.');
      const from = whole(values.fromInstallment, 1);
      if (from === null) errors.fromInstallment = t('loans.event.installmentInvalid');
      else event.from_installment = from;
      event.mode = values.mode;
      break;
    }
    case 'moratorium': {
      const from = whole(values.fromInstallment, 1);
      if (from === null) errors.fromInstallment = t('loans.event.installmentInvalid');
      else event.from_installment = from;
      const months = whole(values.months, 1);
      if (months === null) errors.months = t('loans.event.monthsInvalid');
      else event.months = months;
      event.interest = values.interest;
      event.mode = values.mode;
      break;
    }
  }
  if (values.note.trim()) event.note = values.note.trim();
  return { event: Object.keys(errors).length > 0 ? null : event, errors };
}
