import { accountTypeLabel } from '@/shared/finance/labels';
import type { MessageKey } from '@/shared/i18n/types';
import type {
  MoneyMapAccessAction,
  MoneyMapDecision,
  MoneyMapEntrySection,
  MoneyMapFields,
  MoneyMapLive,
  MoneyMapPullSection,
  MoneyMapSectionKey,
  MoneyMapSourceType,
  MoneyMapState,
  MoneyMapTrustedState,
} from './types';

/** A loan's type (Loans & EMI Planner, included automatically in liabilities). */
export const loanTypeLabel: Readonly<Record<NonNullable<MoneyMapLive['loan_type']>, MessageKey>> = {
  home: 'loans.type.home',
  car: 'loans.type.car',
  two_wheeler: 'loans.type.two_wheeler',
  education: 'loans.type.education',
  personal: 'loans.type.personal',
  gold: 'loans.type.gold',
  consumer_durable: 'loans.type.consumer_durable',
  no_cost_emi: 'loans.type.no_cost_emi',
  loan_against_property: 'loans.type.loan_against_property',
  other: 'loans.type.other',
};

/**
 * A holding's type (Investments & Net Worth, included automatically in
 * Investments).
 */
export const holdingTypeLabel: Readonly<
  Record<NonNullable<MoneyMapLive['holding_type']>, MessageKey>
> = {
  fd: 'investments.type.fd',
  rd: 'investments.type.rd',
  ppf: 'investments.type.ppf',
  epf: 'investments.type.epf',
  nps: 'investments.type.nps',
  mutual_fund: 'investments.type.mutual_fund',
  stock: 'investments.type.stock',
  gold: 'investments.type.gold',
  real_estate: 'investments.type.real_estate',
  other: 'investments.type.other',
};

/**
 * A policy's kind (Insurance Tracker, included automatically in Insurance):
 * named in Money Map's own words, labels only.
 */
export const policyKindLabel: Readonly<
  Record<NonNullable<MoneyMapLive['policy_kind']>, MessageKey>
> = {
  term_life: 'moneyMap.policyKind.term_life',
  savings_life: 'moneyMap.policyKind.savings_life',
  health: 'moneyMap.policyKind.health',
  personal_accident: 'moneyMap.policyKind.personal_accident',
  critical_illness: 'moneyMap.policyKind.critical_illness',
  motor: 'moneyMap.policyKind.motor',
  home: 'moneyMap.policyKind.home',
  travel: 'moneyMap.policyKind.travel',
  other: 'moneyMap.policyKind.other',
};

/** Sections in display order (the server's order). */
export const SECTIONS: readonly MoneyMapSectionKey[] = [
  'accounts',
  'insurance',
  'investments',
  'liabilities',
  'owed_to_me',
  'recurring',
  'valuables',
  'people',
  'letter',
];

export function isSectionKey(value: string | undefined): value is MoneyMapSectionKey {
  return value !== undefined && (SECTIONS as readonly string[]).includes(value);
}

export const sectionLabel: Readonly<Record<MoneyMapSectionKey, MessageKey>> = {
  accounts: 'moneyMap.section.accounts',
  insurance: 'moneyMap.section.insurance',
  investments: 'moneyMap.section.investments',
  liabilities: 'moneyMap.section.liabilities',
  owed_to_me: 'moneyMap.section.owed_to_me',
  recurring: 'moneyMap.section.recurring',
  valuables: 'moneyMap.section.valuables',
  people: 'moneyMap.section.people',
  letter: 'moneyMap.section.letter',
};

export const sectionHelp: Readonly<Record<MoneyMapSectionKey, MessageKey>> = {
  accounts: 'moneyMap.sectionHelp.accounts',
  insurance: 'moneyMap.sectionHelp.insurance',
  investments: 'moneyMap.sectionHelp.investments',
  liabilities: 'moneyMap.sectionHelp.liabilities',
  owed_to_me: 'moneyMap.sectionHelp.owed_to_me',
  recurring: 'moneyMap.sectionHelp.recurring',
  valuables: 'moneyMap.sectionHelp.valuables',
  people: 'moneyMap.sectionHelp.people',
  letter: 'moneyMap.sectionHelp.letter',
};

/** Sections that can pull records from Montra. */
export const PULL_SECTIONS: readonly MoneyMapPullSection[] = [
  'accounts',
  'liabilities',
  'recurring',
  'valuables',
];

export function isPullSection(section: MoneyMapSectionKey): section is MoneyMapPullSection {
  return (PULL_SECTIONS as readonly string[]).includes(section);
}

export type FieldName = keyof MoneyMapFields;

/** Fields a typed entry accepts, per section (mirrors the server's rules). */
export const manualFields: Readonly<Record<MoneyMapEntrySection, readonly FieldName[]>> = {
  accounts: ['type', 'label', 'institution', 'branch', 'last4', 'nominee', 'note'],
  insurance: [
    'type',
    'label',
    'institution',
    'last4',
    'sum_assured',
    'nominee',
    'renewal_on',
    'location',
    'note',
  ],
  investments: ['type', 'label', 'institution', 'last4', 'nominee', 'location', 'note'],
  liabilities: ['type', 'label', 'institution', 'last4', 'note'],
  owed_to_me: ['type', 'label', 'note'],
  recurring: ['type', 'label', 'frequency', 'decision', 'note'],
  valuables: ['type', 'label', 'institution', 'branch', 'location', 'note'],
  people: ['role', 'label', 'phone', 'email', 'note'],
};

/** Fields a pulled entry accepts (the live record supplies the rest). */
export const pulledFields: Readonly<Record<MoneyMapSourceType, readonly FieldName[]>> = {
  account: ['nominee', 'note'],
  bill: ['decision', 'note'],
  subscription: ['decision', 'note'],
  recurring_rule: ['decision', 'note'],
  owned_item: ['location', 'note'],
};

/** Kinds per section (the server's lists). */
export const sectionTypes: Readonly<Partial<Record<MoneyMapEntrySection, readonly string[]>>> = {
  accounts: ['savings', 'current', 'salary', 'nri', 'post_office', 'wallet', 'other'],
  insurance: ['life', 'health', 'vehicle', 'home', 'other'],
  investments: [
    'fd',
    'ppf',
    'epf',
    'mutual_funds',
    'stocks',
    'gold',
    'real_estate',
    'nps',
    'bonds',
    'other',
  ],
  liabilities: [
    'home_loan',
    'car_loan',
    'personal_loan',
    'education_loan',
    'gold_loan',
    'credit_card',
    'informal',
    'other',
  ],
  owed_to_me: ['informal', 'deposit', 'other'],
  recurring: ['bill', 'subscription', 'premium', 'rent', 'sip', 'other'],
  valuables: ['locker', 'property_papers', 'jewellery', 'vehicle_papers', 'documents', 'other'],
};

export const ROLES = [
  'ca',
  'insurance_agent',
  'lawyer',
  'employer_hr',
  'financial_advisor',
  'family',
  'other',
] as const;

/** Sections where a kind must be chosen. */
export const TYPE_REQUIRED: readonly MoneyMapEntrySection[] = [
  'insurance',
  'investments',
  'valuables',
  'liabilities',
];

export const DECISIONS: readonly MoneyMapDecision[] = ['continue', 'cancel', 'decide_later'];

export const decisionLabel: Readonly<Record<MoneyMapDecision, MessageKey>> = {
  continue: 'moneyMap.decision.continue',
  cancel: 'moneyMap.decision.cancel',
  decide_later: 'moneyMap.decision.decide_later',
};

export const stateLabel: Readonly<Record<MoneyMapState, MessageKey>> = {
  active_owner: 'moneyMap.state.active_owner',
  check_in_pending: 'moneyMap.state.check_in_pending',
  contact_may_request: 'moneyMap.state.contact_may_request',
  waiting_period: 'moneyMap.state.waiting_period',
  released: 'moneyMap.state.released',
};

export const trustedStateLabel: Readonly<Record<MoneyMapTrustedState, MessageKey>> = {
  nothing_visible: 'moneyMap.trusted.state.nothing_visible',
  can_request: 'moneyMap.trusted.state.can_request',
  waiting: 'moneyMap.trusted.state.waiting',
  released: 'moneyMap.trusted.state.released',
};

export const actionLabel: Readonly<Record<MoneyMapAccessAction, MessageKey>> = {
  nominated: 'moneyMap.log.nominated',
  accepted: 'moneyMap.log.accepted',
  declined: 'moneyMap.log.declined',
  removed: 'moneyMap.log.removed',
  sections_changed: 'moneyMap.log.sections_changed',
  requested: 'moneyMap.log.requested',
  denied: 'moneyMap.log.denied',
  request_cancelled: 'moneyMap.log.request_cancelled',
  released: 'moneyMap.log.released',
  viewed: 'moneyMap.log.viewed',
  downloaded: 'moneyMap.log.downloaded',
  shared: 'moneyMap.log.shared',
  share_revoked: 'moneyMap.log.share_revoked',
  revoked: 'moneyMap.log.revoked',
  check_in_sent: 'moneyMap.log.check_in_sent',
  checked_in: 'moneyMap.log.checked_in',
  rules_saved: 'moneyMap.log.rules_saved',
};

/** A field's label; a few depend on the section (insurer, lender, name). */
export function fieldLabel(field: FieldName, section: MoneyMapSectionKey): MessageKey {
  if (field === 'label' && section === 'people') return 'moneyMap.field.name';
  if (field === 'institution') {
    if (section === 'insurance') return 'moneyMap.field.insurer';
    if (section === 'liabilities') return 'moneyMap.field.lender';
    if (section === 'investments') return 'moneyMap.field.platform';
    if (section === 'valuables') return 'moneyMap.field.bank';
  }
  return `moneyMap.field.${field}`;
}

/** A kind's label (`moneyMap.type.<kind>`), or the raw value for one this app doesn't know. */
export function typeLabelKey(kind: string): MessageKey | null {
  const all = new Set(Object.values(sectionTypes).flat());
  return all.has(kind) ? (`moneyMap.type.${kind}` as MessageKey) : null;
}

export function roleLabelKey(role: string): MessageKey | null {
  return (ROLES as readonly string[]).includes(role)
    ? (`moneyMap.role.${role}` as MessageKey)
    : null;
}

/** A pulled account's type in the interface language (null for a type this app doesn't know). */
export function liveAccountTypeKey(type: string): MessageKey | null {
  return Object.hasOwn(accountTypeLabel, type)
    ? accountTypeLabel[type as keyof typeof accountTypeLabel]
    : null;
}

/** How often a bill, subscription or recurring rule repeats (the schedule's labels). */
const FREQUENCY_LABEL: Readonly<Record<string, MessageKey>> = {
  daily: 'schedule.frequency.daily',
  weekly: 'schedule.frequency.weekly',
  biweekly: 'schedule.frequency.biweekly',
  monthly: 'schedule.frequency.monthly',
  bimonthly: 'schedule.frequency.bimonthly',
  quarterly: 'schedule.frequency.quarterly',
  semiannual: 'schedule.frequency.semiannual',
  yearly: 'schedule.frequency.yearly',
  custom: 'schedule.frequency.custom',
};

export function liveFrequencyKey(frequency: string): MessageKey | null {
  return Object.hasOwn(FREQUENCY_LABEL, frequency) ? (FREQUENCY_LABEL[frequency] ?? null) : null;
}
