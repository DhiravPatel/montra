import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type {
  CheckupFor,
  DonationEligibility,
  RentFrequency,
  TaxCategory,
  TaxCategoryRow,
  TaxDocument,
  TaxLimitsInfo,
  TaxSource,
  TaxSourceLine,
  TaxYearWarning,
} from './types';

/*
 * Every enumeration the Tax Saver API returns, mapped to its words. The
 * maps are typed against the contract, so a value added there fails
 * compilation here until it has a label in both languages. Section numbers
 * are never written here: they come from the year's limits table
 * (`section_label`, `former_section`).
 */

export const TAX_CATEGORIES = [
  'investments_and_insurance',
  'home_loan_principal',
  'nps_additional',
  'health_insurance_self_family',
  'health_insurance_parents',
  'preventive_health_checkup',
  'education_loan_interest',
  'home_loan_interest_self_occupied',
  'savings_interest',
  'donations',
  'rent_paid',
] as const satisfies readonly TaxCategory[];

type MissingCategories = Exclude<TaxCategory, (typeof TAX_CATEGORIES)[number]>;
/** Compile-time check: every category in the contract is listed above. */
export const taxCategoriesAreListed: [MissingCategories] extends [never]
  ? true
  : MissingCategories = true;

export function isTaxCategory(value: string | null | undefined): value is TaxCategory {
  return typeof value === 'string' && (TAX_CATEGORIES as readonly string[]).includes(value);
}

export const categoryLabel: Readonly<Record<TaxCategory, MessageKey>> = {
  investments_and_insurance: 'taxSaver.category.investments_and_insurance',
  home_loan_principal: 'taxSaver.category.home_loan_principal',
  nps_additional: 'taxSaver.category.nps_additional',
  health_insurance_self_family: 'taxSaver.category.health_insurance_self_family',
  health_insurance_parents: 'taxSaver.category.health_insurance_parents',
  preventive_health_checkup: 'taxSaver.category.preventive_health_checkup',
  education_loan_interest: 'taxSaver.category.education_loan_interest',
  home_loan_interest_self_occupied: 'taxSaver.category.home_loan_interest_self_occupied',
  savings_interest: 'taxSaver.category.savings_interest',
  donations: 'taxSaver.category.donations',
  rent_paid: 'taxSaver.category.rent_paid',
};

export const categoryIcon: Readonly<Record<TaxCategory, IconName>> = {
  investments_and_insurance: 'line-chart',
  home_loan_principal: 'home',
  nps_additional: 'target',
  health_insurance_self_family: 'shield',
  health_insurance_parents: 'users',
  preventive_health_checkup: 'check-circle',
  education_loan_interest: 'book-open',
  home_loan_interest_self_occupied: 'landmark',
  savings_interest: 'banknote',
  donations: 'gift',
  rent_paid: 'key',
};

export const withinLabel: Readonly<Record<NonNullable<TaxCategoryRow['within']>, MessageKey>> = {
  investments_and_insurance: 'taxSaver.within.investments_and_insurance',
  health_insurance: 'taxSaver.within.health_insurance',
};

export const actLabel: Readonly<Record<TaxLimitsInfo['act'], MessageKey>> = {
  income_tax_act_1961: 'taxSaver.act.income_tax_act_1961',
  income_tax_act_2025: 'taxSaver.act.income_tax_act_2025',
};

export const disclaimerLabel: Readonly<Record<TaxLimitsInfo['disclaimer_code'], MessageKey>> = {
  limits_as_recorded_old_regime_check_professional:
    'taxSaver.disclaimer.limits_as_recorded_old_regime_check_professional',
};

export const warningLabel: Readonly<
  Record<TaxYearWarning, { title: MessageKey; body: MessageKey }>
> = {
  table_pending_review: {
    title: 'taxSaver.warning.table_pending_review',
    body: 'taxSaver.warning.table_pending_reviewBody',
  },
  pending_sources: {
    title: 'taxSaver.warning.pending_sources',
    body: 'taxSaver.warning.pending_sourcesBody',
  },
  investments_not_connected: {
    title: 'taxSaver.warning.investments_not_connected',
    body: 'taxSaver.warning.investments_not_connectedBody',
  },
  non_inr_sources_skipped: {
    title: 'taxSaver.warning.non_inr_sources_skipped',
    body: 'taxSaver.warning.non_inr_sources_skippedBody',
  },
};

export const sourceKindLabel: Readonly<Record<TaxSource['kind'], MessageKey>> = {
  loan: 'taxSaver.source.kind.loan',
  investment: 'taxSaver.source.kind.investment',
};

export const sourceDetailLabel: Readonly<Record<TaxSource['detail'], MessageKey>> = {
  home: 'taxSaver.source.detail.home',
  education: 'taxSaver.source.detail.education',
  ppf: 'taxSaver.source.detail.ppf',
  elss: 'taxSaver.source.detail.elss',
  nps: 'taxSaver.source.detail.nps',
};

/** Caveats a source carries (`hint`): said beside it, so nothing is labelled as more than it is. */
export const sourceHintLabel: Readonly<
  Record<NonNullable<TaxSource['hint']>, { detail: MessageKey; note: MessageKey }>
> = {
  confirm_only_if_elss: {
    detail: 'taxSaver.source.hint.confirm_only_if_elssDetail',
    note: 'taxSaver.source.hint.confirm_only_if_elss',
  },
};

export const sourceStatusLook: Readonly<
  Record<TaxSource['status'], { label: MessageKey; tone: Tone; icon: IconName }>
> = {
  pending: { label: 'taxSaver.source.status.pending', tone: 'warning', icon: 'clock' },
  confirmed: { label: 'taxSaver.source.status.confirmed', tone: 'success', icon: 'check-circle' },
  ignored: { label: 'taxSaver.source.status.ignored', tone: 'neutral', icon: 'ban' },
};

export const linePartLabel: Readonly<Record<TaxSourceLine['part'], MessageKey>> = {
  interest_paid: 'taxSaver.source.part.interest_paid',
  principal_paid: 'taxSaver.source.part.principal_paid',
  contribution: 'taxSaver.source.part.contribution',
};

export const checkupForLabel: Readonly<Record<CheckupFor, MessageKey>> = {
  self_family: 'taxSaver.checkupFor.self_family',
  parents: 'taxSaver.checkupFor.parents',
};

export const eligibilityLabel: Readonly<Record<DonationEligibility, MessageKey>> = {
  50: 'taxSaver.eligibility.50',
  100: 'taxSaver.eligibility.100',
};

export const frequencyLabel: Readonly<Record<RentFrequency, MessageKey>> = {
  monthly: 'taxSaver.rent.frequency.monthly',
  quarterly: 'taxSaver.rent.frequency.quarterly',
};

export const documentKindLabel: Readonly<Record<TaxDocument['kind'], MessageKey>> = {
  rent_receipts: 'taxSaver.documents.kind.rent_receipts',
  proof_pack: 'taxSaver.documents.kind.proof_pack',
};

/** The names in a category's explanation (`inputs[].name`); unknown names are shown as sent. */
const explainInputLabel: Readonly<Record<string, MessageKey>> = {
  entered: 'taxSaver.explain.input.entered',
  pulled: 'taxSaver.explain.input.pulled',
  included: 'taxSaver.explain.input.included',
  limit: 'taxSaver.explain.input.limit',
  senior_variant: 'taxSaver.explain.input.senior_variant',
};

export function explainInputKey(name: string): MessageKey | null {
  return Object.hasOwn(explainInputLabel, name) ? (explainInputLabel[name] ?? null) : null;
}

/** "2026-27" from the start year 2026 (the API's `fy` format). */
export function fyOf(startYear: number): string {
  return `${startYear}-${String((startYear + 1) % 100).padStart(2, '0')}`;
}
