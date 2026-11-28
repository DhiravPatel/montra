import { decimalIssueMessage } from '@/shared/forms/decimalField';
import { isLocalDate } from '@/shared/formatting/dates';
import { decimalToInput, normalizeDecimalInput } from '@/shared/formatting/decimal';
import type { Translate } from '@/shared/i18n/types';
import { isTaxCategory } from './labels';
import type {
  CheckupFor,
  DonationEligibility,
  TaxEntryDetail,
  TaxEntryInput,
  TaxEntryUpdate,
  TaxLimitsInfo,
} from './types';

export type EntryMode = 'manual' | 'transaction';

/** The entry form as typed (text, so exact decimals are kept). */
export interface EntryFormValues {
  mode: EntryMode;
  transactionId: string;
  category: string;
  description: string;
  amount: string;
  date: string;
  checkupFor: CheckupFor | '';
  eligibility: '50' | '100' | '';
  reference: string;
  notes: string;
}

export type EntryFormField = keyof EntryFormValues | 'proofs';
export type EntryFormErrors = Partial<Record<EntryFormField, string>>;

/** API field names (without `body.`) → form fields, for server answers. */
export const entryServerFields: Readonly<Record<string, EntryFormField>> = {
  category: 'category',
  description: 'description',
  amount: 'amount',
  date: 'date',
  checkup_for: 'checkupFor',
  donation_eligibility: 'eligibility',
  reference_last4: 'reference',
  notes: 'notes',
  transaction_id: 'transactionId',
  proof_file_ids: 'proofs',
};

const REFERENCE = /^[A-Za-z0-9]{0,4}$/;
const INR_EXPONENT = 2;

export function emptyEntryForm(category: string, transactionId = ''): EntryFormValues {
  return {
    // From another feature's "Add to Tax Saver" (an insurance premium): that transaction, chosen.
    mode: transactionId ? 'transaction' : 'manual',
    transactionId,
    category: isTaxCategory(category) ? category : '',
    description: '',
    amount: '',
    date: '',
    checkupFor: '',
    eligibility: '',
    reference: '',
    notes: '',
  };
}

/** The edit form, filled from a stored entry. */
export function entryFormFrom(entry: TaxEntryDetail, locale: string): EntryFormValues {
  return {
    mode: entry.source === 'transaction' ? 'transaction' : 'manual',
    transactionId: entry.transaction_id ?? '',
    category: entry.category,
    description: entry.description,
    amount: decimalToInput(entry.amount.amount, locale),
    date: entry.date,
    checkupFor: entry.checkup_for ?? '',
    eligibility: entry.donation_eligibility
      ? (String(entry.donation_eligibility) as '50' | '100')
      : '',
    reference: entry.reference_last4 ?? '',
    notes: entry.notes ?? '',
  };
}

interface ParseOptions {
  locale: string;
  t: Translate;
  limits: Pick<TaxLimitsInfo, 'from' | 'to'>;
}

interface Parsed {
  errors: EntryFormErrors;
  category?: TaxEntryInput['category'];
  amount?: string;
  common?: Omit<TaxEntryInput, 'category' | 'amount' | 'date' | 'description' | 'transaction_id'>;
}

function parseCommon(values: EntryFormValues, { locale, t, limits }: ParseOptions): Parsed {
  const errors: EntryFormErrors = {};
  const fromTransaction = values.mode === 'transaction';
  if (!isTaxCategory(values.category)) errors.category = t('taxSaver.form.categoryRequired');
  if (fromTransaction && !values.transactionId) {
    errors.transactionId = t('taxSaver.form.transactionRequired');
  }
  if (!fromTransaction && values.description.trim() === '') {
    errors.description = t('taxSaver.form.descriptionRequired');
  }
  let amount: string | undefined;
  if (values.amount.trim() !== '' || !fromTransaction) {
    const result = normalizeDecimalInput(values.amount, locale, { exponent: INR_EXPONENT });
    if (result.ok) amount = result.value;
    else errors.amount = decimalIssueMessage(result.issue, t, 'INR', INR_EXPONENT);
  }
  if (!fromTransaction) {
    if (!isLocalDate(values.date)) errors.date = t('validation.dateRequired');
    else if (values.date < limits.from || values.date > limits.to) {
      errors.date = t('taxSaver.form.dateInYear');
    }
  }
  if (values.category === 'preventive_health_checkup' && !values.checkupFor) {
    errors.checkupFor = t('taxSaver.form.checkupRequired');
  }
  if (values.category === 'donations' && !values.eligibility) {
    errors.eligibility = t('taxSaver.form.eligibilityRequired');
  }
  if (!REFERENCE.test(values.reference.trim())) errors.reference = t('taxSaver.errors.masked_only');
  if (Object.keys(errors).length > 0 || !isTaxCategory(values.category)) return { errors };
  const checkup = values.category === 'preventive_health_checkup' ? values.checkupFor : '';
  const eligibility: DonationEligibility | 0 =
    values.category === 'donations' && values.eligibility
      ? (Number(values.eligibility) as 50 | 100)
      : 0;
  return {
    errors,
    category: values.category,
    ...(amount === undefined ? {} : { amount }),
    common: {
      ...(checkup ? { checkup_for: checkup } : {}),
      ...(eligibility ? { donation_eligibility: eligibility } : {}),
      ...(values.reference.trim() ? { reference_last4: values.reference.trim() } : {}),
      ...(values.notes.trim() ? { notes: values.notes.trim() } : {}),
    },
  };
}

/** A new entry's body, or the errors to show (nothing is sent while any remain). */
export function parseNewEntry(
  values: EntryFormValues,
  proofIds: readonly string[],
  options: ParseOptions,
): { body: TaxEntryInput | null; errors: EntryFormErrors } {
  const parsed = parseCommon(values, options);
  if (!parsed.category || !parsed.common) return { body: null, errors: parsed.errors };
  const fromTransaction = values.mode === 'transaction';
  const body: TaxEntryInput = {
    category: parsed.category,
    ...parsed.common,
    ...(parsed.amount ? { amount: parsed.amount } : {}),
    ...(values.description.trim() ? { description: values.description.trim() } : {}),
    ...(fromTransaction ? { transaction_id: values.transactionId } : { date: values.date }),
    ...(proofIds.length > 0 ? { proof_file_ids: [...proofIds] } : {}),
  };
  return { body, errors: parsed.errors };
}

/** An edit's body (every field is sent; cleared optional fields are cleared). */
export function parseEntryUpdate(
  values: EntryFormValues,
  version: number,
  options: ParseOptions,
): { body: TaxEntryUpdate | null; errors: EntryFormErrors } {
  // An entry keeps its transaction; only its amount (up to the transaction's) and words change.
  const parsed = parseCommon({ ...values, transactionId: values.transactionId || 'kept' }, options);
  const errors = { ...parsed.errors };
  if (values.description.trim() === '')
    errors.description = options.t('taxSaver.form.descriptionRequired');
  if (!parsed.amount && !errors.amount) errors.amount = options.t('validation.amountRequired');
  if (!parsed.category || !parsed.common || !parsed.amount || errors.description) {
    return { body: null, errors };
  }
  const body: TaxEntryUpdate = {
    version,
    category: parsed.category,
    description: values.description.trim(),
    amount: parsed.amount,
    ...(values.mode === 'manual' ? { date: values.date } : {}),
    checkup_for: parsed.common.checkup_for ?? '',
    donation_eligibility: parsed.common.donation_eligibility ?? 0,
    reference_last4: values.reference.trim(),
    notes: values.notes.trim(),
  };
  return { body, errors };
}
