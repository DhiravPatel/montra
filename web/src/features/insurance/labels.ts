import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type {
  ClaimStatus,
  DueState,
  EndStatus,
  Frequency,
  PolicyKind,
  PolicyStatus,
} from './types';

export const POLICY_KINDS = [
  'term_life',
  'savings_life',
  'health',
  'personal_accident',
  'critical_illness',
  'motor',
  'home',
  'travel',
  'other',
] as const satisfies readonly PolicyKind[];

type MissingKinds = Exclude<PolicyKind, (typeof POLICY_KINDS)[number]>;
/** Compile-time check: every policy kind in the contract is listed above. */
export const policyKindsAreListed: [MissingKinds] extends [never] ? true : MissingKinds = true;

export const policyKindLabel: Readonly<Record<PolicyKind, MessageKey>> = {
  term_life: 'insurance.kind.term_life',
  savings_life: 'insurance.kind.savings_life',
  health: 'insurance.kind.health',
  personal_accident: 'insurance.kind.personal_accident',
  critical_illness: 'insurance.kind.critical_illness',
  motor: 'insurance.kind.motor',
  home: 'insurance.kind.home',
  travel: 'insurance.kind.travel',
  other: 'insurance.kind.other',
};

export const policyKindIcon: Readonly<Record<PolicyKind, IconName>> = {
  term_life: 'shield',
  savings_life: 'shield-check',
  health: 'shield-check',
  personal_accident: 'shield',
  critical_illness: 'shield',
  motor: 'package',
  home: 'home',
  travel: 'globe',
  other: 'shield',
};

interface StatusLook {
  label: MessageKey;
  icon: IconName;
  tone: Tone;
}

/** Policy statuses: always an icon and words beside the colour. */
export const policyStatusLook: Readonly<Record<PolicyStatus, StatusLook>> = {
  active: { label: 'insurance.status.active', icon: 'check-circle', tone: 'success' },
  in_grace: { label: 'insurance.status.in_grace', icon: 'clock', tone: 'warning' },
  lapsed: { label: 'insurance.status.lapsed', icon: 'alert-circle', tone: 'danger' },
  matured: { label: 'insurance.status.matured', icon: 'flag', tone: 'neutral' },
  surrendered: { label: 'insurance.status.surrendered', icon: 'flag', tone: 'neutral' },
  claimed_out: { label: 'insurance.status.claimed_out', icon: 'flag', tone: 'neutral' },
  closed: { label: 'insurance.status.closed', icon: 'flag', tone: 'neutral' },
};

/** Premium due-row states. */
export const dueStateLook: Readonly<Record<DueState, StatusLook>> = {
  paid: { label: 'insurance.due.paid', icon: 'check-circle', tone: 'success' },
  upcoming: { label: 'insurance.due.upcoming', icon: 'calendar', tone: 'neutral' },
  due: { label: 'insurance.due.due', icon: 'bell', tone: 'info' },
  in_grace: { label: 'insurance.due.in_grace', icon: 'clock', tone: 'warning' },
  overdue: { label: 'insurance.due.overdue', icon: 'alert-circle', tone: 'danger' },
  missed: { label: 'insurance.due.missed', icon: 'x-circle', tone: 'neutral' },
};

export const FREQUENCIES = [
  'once',
  'monthly',
  'quarterly',
  'half_yearly',
  'yearly',
] as const satisfies readonly Frequency[];

export const frequencyLabel: Readonly<Record<Frequency, MessageKey>> = {
  once: 'insurance.frequency.once',
  monthly: 'insurance.frequency.monthly',
  quarterly: 'insurance.frequency.quarterly',
  half_yearly: 'insurance.frequency.half_yearly',
  yearly: 'insurance.frequency.yearly',
};

export const END_STATUSES = [
  'matured',
  'surrendered',
  'claimed_out',
  'closed',
] as const satisfies readonly EndStatus[];

export const CLAIM_STATUSES = [
  'filed',
  'in_review',
  'settled',
  'partly_settled',
  'rejected',
  'withdrawn',
] as const satisfies readonly ClaimStatus[];

export const claimStatusLook: Readonly<Record<ClaimStatus, StatusLook>> = {
  filed: { label: 'insurance.claim.status.filed', icon: 'file-text', tone: 'neutral' },
  in_review: { label: 'insurance.claim.status.in_review', icon: 'clock', tone: 'info' },
  settled: { label: 'insurance.claim.status.settled', icon: 'check-circle', tone: 'success' },
  partly_settled: {
    label: 'insurance.claim.status.partly_settled',
    icon: 'check-circle',
    tone: 'warning',
  },
  rejected: { label: 'insurance.claim.status.rejected', icon: 'x-circle', tone: 'danger' },
  withdrawn: { label: 'insurance.claim.status.withdrawn', icon: 'undo', tone: 'neutral' },
};

/** A claim that pays out has an amount settled. */
export function claimPaysOut(status: ClaimStatus): boolean {
  return status === 'settled' || status === 'partly_settled';
}

/** Policies renewed yearly for a new term (R3). */
export function isRenewable(kind: PolicyKind): boolean {
  return kind === 'health' || kind === 'motor' || kind === 'home' || kind === 'travel';
}
