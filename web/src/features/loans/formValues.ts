import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { normalizeDecimalInput } from '@/shared/formatting/decimal';
import { isLocalDate } from '@/shared/formatting/dates';
import { decimalToInput } from '@/shared/formatting/decimal';
import type { Translate } from '@/shared/i18n/types';
import { isLoanType } from './labels';
import type { LoanDetail, LoanInput } from './types';

export type TenureMode = 'tenure' | 'emi';

/** The add/edit form as typed (text, so exact decimals are kept). */
export interface LoanFormValues {
  loanType: string;
  lenderLabel: string;
  lenderRef: string;
  accountId: string;
  principal: string;
  annualRate: string;
  startOn: string;
  emiDay: string;
  firstDueOn: string;
  tenureMode: TenureMode;
  tenureMonths: string;
  emi: string;
  processingFee: string;
  gst: string;
  markPaid: boolean;
  paidThrough: string;
  notes: string;
}

export type LoanFormField = keyof LoanFormValues;
export type LoanFormErrors = Partial<Record<LoanFormField, string>>;

export function emptyLoanForm(): LoanFormValues {
  return {
    loanType: '',
    lenderLabel: '',
    lenderRef: '',
    accountId: '',
    principal: '',
    annualRate: '',
    startOn: '',
    emiDay: '',
    firstDueOn: '',
    tenureMode: 'tenure',
    tenureMonths: '',
    emi: '',
    processingFee: '',
    gst: '',
    markPaid: false,
    paidThrough: '',
    notes: '',
  };
}

/** The edit form, filled from a loan's stored terms. */
export function loanFormFrom(loan: LoanDetail, locale: string): LoanFormValues {
  const terms = loan.terms;
  return {
    loanType: loan.loan_type,
    lenderLabel: loan.lender_label,
    lenderRef: loan.lender_ref ?? '',
    accountId: loan.account_id,
    principal: decimalToInput(terms.principal.amount, locale),
    annualRate: terms.annual_rate,
    startOn: terms.start_on,
    emiDay: String(terms.emi_day),
    firstDueOn: terms.first_due_on,
    tenureMode: terms.emi_entered ? 'emi' : 'tenure',
    tenureMonths: terms.emi_entered ? '' : String(terms.tenure_months),
    emi: terms.emi_entered ? decimalToInput(terms.emi_entered.amount, locale) : '',
    processingFee: terms.processing_fee ? decimalToInput(terms.processing_fee.amount, locale) : '',
    gst: terms.gst ? decimalToInput(terms.gst.amount, locale) : '',
    markPaid: terms.paid_through > 0,
    paidThrough: terms.paid_through > 0 ? String(terms.paid_through) : '',
    notes: terms.notes ?? '',
  };
}

const WHOLE = /^\d{1,4}$/;
const RATE = /^\d{1,3}([.,]\d{1,4})?$/;

interface ParseOptions {
  locale: string;
  currency: string;
  exponent: number;
  t: Translate;
  /** Saving needs the account; the live preview does not. */
  requireAccount: boolean;
}

function amount(
  value: string,
  options: ParseOptions,
  allowZero: boolean,
): { ok: true; value: string } | { ok: false; message: string } {
  const parsed = normalizeDecimalInput(value, options.locale, {
    exponent: options.exponent,
    allowZero,
  });
  if (parsed.ok) return parsed;
  return {
    ok: false,
    message: decimalIssueMessage(parsed.issue, options.t, options.currency, options.exponent),
  };
}

/**
 * Reads the form into the API's LoanInput, or the problems to show next to
 * each field. Amounts stay exact decimal strings; nothing is computed here
 * (the API computes the schedule).
 */
export function parseLoanForm(
  values: LoanFormValues,
  options: ParseOptions,
): { body: LoanInput | null; errors: LoanFormErrors } {
  const { t } = options;
  const errors: LoanFormErrors = {};
  if (!isLoanType(values.loanType)) errors.loanType = t('loans.form.typeRequired');
  if (options.requireAccount && values.lenderLabel.trim() === '') {
    errors.lenderLabel = t('loans.form.lenderRequired');
  }
  const ref = values.lenderRef.trim();
  if (ref !== '' && !/^[\p{L}\p{N}]{1,4}$/u.test(ref))
    errors.lenderRef = t('loans.errors.masked_only');
  if (options.requireAccount && values.accountId === '') {
    errors.accountId = t('loans.form.accountRequired');
  }
  const principal = amount(values.principal, options, false);
  if (!principal.ok) errors.principal = principal.message;
  const rate = values.annualRate.trim();
  if (!RATE.test(rate)) errors.annualRate = t('loans.form.rateInvalid');
  if (!isLocalDate(values.startOn)) errors.startOn = t('validation.dateInvalid');
  const day = Number(values.emiDay);
  if (!WHOLE.test(values.emiDay.trim()) || day < 1 || day > 31) {
    errors.emiDay = t('loans.form.emiDayInvalid');
  }
  if (values.firstDueOn !== '' && !isLocalDate(values.firstDueOn)) {
    errors.firstDueOn = t('validation.dateInvalid');
  }
  let tenure: number | null = null;
  let emi: string | null = null;
  if (values.tenureMode === 'tenure') {
    const months = Number(values.tenureMonths);
    if (!WHOLE.test(values.tenureMonths.trim()) || months < 1 || months > 600) {
      errors.tenureMonths = t('loans.form.tenureInvalid');
    } else tenure = months;
  } else {
    const parsed = amount(values.emi, options, false);
    if (parsed.ok) emi = parsed.value;
    else errors.emi = parsed.message;
  }
  let fee: string | null = null;
  if (values.processingFee.trim() !== '') {
    const parsed = amount(values.processingFee, options, true);
    if (parsed.ok) fee = parsed.value;
    else errors.processingFee = parsed.message;
  }
  let gst: string | null = null;
  if (values.loanType === 'no_cost_emi' && values.gst.trim() !== '') {
    const parsed = amount(values.gst, options, true);
    if (parsed.ok) gst = parsed.value;
    else errors.gst = parsed.message;
  }
  let paidThrough = 0;
  if (values.markPaid) {
    const count = Number(values.paidThrough);
    if (!WHOLE.test(values.paidThrough.trim()) || count < 1) {
      errors.paidThrough = t('loans.form.paidThroughInvalid');
    } else paidThrough = count;
  }
  if (Object.keys(errors).length > 0 || !principal.ok || !isLoanType(values.loanType)) {
    return { body: null, errors };
  }
  const body: LoanInput = {
    loan_type: values.loanType,
    lender_label: values.lenderLabel.trim(),
    principal: principal.value,
    annual_rate: rate.replace(',', '.'),
    start_on: values.startOn,
    emi_day: day,
    ...(values.accountId ? { account_id: values.accountId } : { currency: options.currency }),
    ...(ref ? { lender_ref: ref } : {}),
    ...(values.firstDueOn ? { first_due_on: values.firstDueOn } : {}),
    ...(tenure !== null ? { tenure_months: tenure } : {}),
    ...(emi !== null ? { emi } : {}),
    ...(fee !== null ? { processing_fee: fee } : {}),
    ...(gst !== null ? { gst } : {}),
    ...(paidThrough > 0 ? { paid_through: paidThrough } : {}),
    ...(values.notes.trim() ? { notes: values.notes.trim() } : {}),
  };
  return { body, errors };
}

/** API field (without `body.`) → form field, for server validation answers. */
export const serverFieldMap: Readonly<Record<string, LoanFormField>> = {
  loan_type: 'loanType',
  lender_label: 'lenderLabel',
  lender_ref: 'lenderRef',
  account_id: 'accountId',
  principal: 'principal',
  annual_rate: 'annualRate',
  start_on: 'startOn',
  emi_day: 'emiDay',
  first_due_on: 'firstDueOn',
  tenure_months: 'tenureMonths',
  emi: 'emi',
  processing_fee: 'processingFee',
  gst: 'gst',
  paid_through: 'paidThrough',
  notes: 'notes',
};
