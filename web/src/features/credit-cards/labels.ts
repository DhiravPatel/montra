import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type {
  CardEMIKind,
  CardExplanation,
  CardFeeKind,
  CardStatementRevision,
  CardStatus,
  CardTxnKind,
} from './types';

export interface StatusLook {
  label: MessageKey;
  icon: IconName;
  tone: Tone;
}

/** A cycle's payment status (WAVE3 §2.3). Text and icon always go with the color. */
export const cardStatusLook: Readonly<Record<CardStatus, StatusLook>> = {
  paid_in_full: { label: 'creditCards.status.paid_in_full', icon: 'check-circle', tone: 'success' },
  minimum_paid: { label: 'creditCards.status.minimum_paid', icon: 'check', tone: 'info' },
  partially_paid: {
    label: 'creditCards.status.partially_paid',
    icon: 'clock',
    tone: 'warning',
  },
  unpaid: { label: 'creditCards.status.unpaid', icon: 'clock', tone: 'neutral' },
  overdue: { label: 'creditCards.status.overdue', icon: 'alert-circle', tone: 'danger' },
  paid_late: { label: 'creditCards.status.paid_late', icon: 'alert-triangle', tone: 'warning' },
  not_recorded: { label: 'creditCards.status.not_recorded', icon: 'info', tone: 'neutral' },
};

/** How a card transaction counts toward the cycle total. */
export const txnKindLabel: Readonly<Record<CardTxnKind, MessageKey>> = {
  spend: 'creditCards.txnKind.spend',
  credit: 'creditCards.txnKind.credit',
  payment: 'creditCards.txnKind.payment',
  not_counted: 'creditCards.txnKind.not_counted',
};

export const FEE_KINDS = [
  'finance_charge',
  'late_fee',
  'gst',
  'annual_fee',
  'other',
] as const satisfies readonly CardFeeKind[];

export const feeKindLabel: Readonly<Record<CardFeeKind, MessageKey>> = {
  finance_charge: 'creditCards.feeKind.finance_charge',
  late_fee: 'creditCards.feeKind.late_fee',
  gst: 'creditCards.feeKind.gst',
  annual_fee: 'creditCards.feeKind.annual_fee',
  other: 'creditCards.feeKind.other',
};

export const emiKindLabel: Readonly<Record<CardEMIKind, MessageKey>> = {
  no_cost: 'creditCards.emi.kind.no_cost',
  standard: 'creditCards.emi.kind.standard',
};

/** The comparison's fixed reasons, in the interface language. */
export const explanationLabel: Readonly<Record<CardExplanation, MessageKey>> = {
  matches: 'creditCards.cycle.explanation.matches',
  difference_shown: 'creditCards.cycle.explanation.difference_shown',
  carried_balance_possible: 'creditCards.cycle.explanation.carried_balance_possible',
  boundary_transaction_matches: 'creditCards.cycle.explanation.boundary_transaction_matches',
  not_recorded: 'creditCards.cycle.explanation.not_recorded',
};

export const revisionChangeLabel: Readonly<Record<CardStatementRevision['change'], MessageKey>> = {
  recorded: 'creditCards.history.change.recorded',
  edited: 'creditCards.history.change.edited',
  voided: 'creditCards.history.change.voided',
};
