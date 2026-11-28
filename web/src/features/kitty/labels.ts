import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type {
  CloseRule,
  ContributionMethod,
  CountReason,
  KittyContribution,
  KittySettlement,
  KittyState,
  PledgeMethod,
  RepeatLeftover,
  TopUpBasis,
  UnexplainedTreatment,
} from './types';

export interface StatusLook {
  label: MessageKey;
  tone: Tone;
  icon: IconName;
}

export const stateLook: Readonly<Record<KittyState, StatusLook>> = {
  draft: { label: 'kitty.state.draft', tone: 'neutral', icon: 'pencil' },
  collecting: { label: 'kitty.state.collecting', tone: 'info', icon: 'banknote' },
  active: { label: 'kitty.state.active', tone: 'success', icon: 'wallet' },
  closing: { label: 'kitty.state.closing', tone: 'warning', icon: 'clock' },
  closed: { label: 'kitty.state.closed', tone: 'neutral', icon: 'check-circle' },
  cancelled: { label: 'kitty.state.cancelled', tone: 'neutral', icon: 'x-circle' },
};

export const contributionLook: Readonly<Record<KittyContribution['status'], StatusLook>> = {
  reported: { label: 'kitty.contribution.status.reported', tone: 'info', icon: 'clock' },
  confirmed: {
    label: 'kitty.contribution.status.confirmed',
    tone: 'success',
    icon: 'check-circle',
  },
  disputed: { label: 'kitty.contribution.status.disputed', tone: 'danger', icon: 'flag' },
  voided: { label: 'kitty.contribution.status.voided', tone: 'neutral', icon: 'x-circle' },
};

export const settlementLook: Readonly<Record<KittySettlement['status'], StatusLook>> = {
  proposed: { label: 'kitty.settlement.status.proposed', tone: 'info', icon: 'clock' },
  user_reported_paid: {
    label: 'kitty.settlement.status.user_reported_paid',
    tone: 'warning',
    icon: 'banknote',
  },
  confirmed: { label: 'kitty.settlement.status.confirmed', tone: 'success', icon: 'check-circle' },
  disputed: { label: 'kitty.settlement.status.disputed', tone: 'danger', icon: 'flag' },
  waived: { label: 'kitty.settlement.status.waived', tone: 'neutral', icon: 'handshake' },
  moved_to_group: {
    label: 'kitty.settlement.status.moved_to_group',
    tone: 'neutral',
    icon: 'users',
  },
  cancelled: { label: 'kitty.settlement.status.cancelled', tone: 'neutral', icon: 'x-circle' },
};

export const CLOSE_RULES: readonly CloseRule[] = [
  'return_by_usage',
  'return_equally',
  'return_by_contribution',
  'roll_over',
  'donate',
];

export const closeRuleLabel: Readonly<Record<CloseRule, MessageKey>> = {
  return_by_usage: 'kitty.rule.return_by_usage',
  return_equally: 'kitty.rule.return_equally',
  return_by_contribution: 'kitty.rule.return_by_contribution',
  roll_over: 'kitty.rule.roll_over',
  donate: 'kitty.rule.donate',
};

export const closeRuleHelp: Readonly<Record<CloseRule, MessageKey>> = {
  return_by_usage: 'kitty.rule.return_by_usageHelp',
  return_equally: 'kitty.rule.return_equallyHelp',
  return_by_contribution: 'kitty.rule.return_by_contributionHelp',
  roll_over: 'kitty.rule.roll_overHelp',
  donate: 'kitty.rule.donateHelp',
};

export const PLEDGE_METHODS: readonly PledgeMethod[] = ['equal', 'custom', 'shares'];

export const pledgeMethodLabel: Readonly<Record<PledgeMethod, MessageKey>> = {
  equal: 'kitty.pledge.equal',
  custom: 'kitty.pledge.custom',
  shares: 'kitty.pledge.shares',
};

export const treatmentLabel: Readonly<Record<UnexplainedTreatment, MessageKey>> = {
  holder_absorbs: 'kitty.treatment.holder_absorbs',
  split_equally: 'kitty.treatment.split_equally',
};

export const treatmentHelp: Readonly<Record<UnexplainedTreatment, MessageKey>> = {
  holder_absorbs: 'kitty.treatment.holder_absorbsHelp',
  split_equally: 'kitty.treatment.split_equallyHelp',
};

export const topUpBasisLabel: Readonly<Record<TopUpBasis, MessageKey>> = {
  pledge_method: 'kitty.topUpBasis.pledge_method',
  spend_so_far: 'kitty.topUpBasis.spend_so_far',
};

export const leftoverLabel: Readonly<Record<RepeatLeftover, MessageKey>> = {
  carry_over: 'kitty.leftover.carry_over',
  return: 'kitty.leftover.return',
};

export const CONTRIBUTION_METHODS: readonly ContributionMethod[] = [
  'cash',
  'upi',
  'bank_transfer',
  'other',
];

export const methodLabel: Readonly<Record<ContributionMethod, MessageKey>> = {
  cash: 'kitty.method.cash',
  upi: 'kitty.method.upi',
  bank_transfer: 'kitty.method.bank_transfer',
  other: 'kitty.method.other',
};

export const countReasonLabel: Readonly<Record<CountReason, MessageKey>> = {
  missed_expense: 'kitty.count.reason.missed_expense',
  missed_contribution: 'kitty.count.reason.missed_contribution',
  unexplained: 'kitty.count.reason.unexplained',
};

export const countOutcomeLabel: Readonly<
  Record<'matches' | 'missed_expense' | 'missed_contribution' | 'unexplained', MessageKey>
> = {
  matches: 'kitty.count.outcome.matches',
  missed_expense: 'kitty.count.outcome.missed_expense',
  missed_contribution: 'kitty.count.outcome.missed_contribution',
  unexplained: 'kitty.count.outcome.unexplained',
};

/** History entries by kind (a kind added later reads as a generic change). */
const eventLabels: Readonly<Record<string, MessageKey>> = {
  created: 'kitty.event.created',
  holder_asked: 'kitty.event.holder_asked',
  holder_accepted: 'kitty.event.holder_accepted',
  holder_declined: 'kitty.event.holder_declined',
  collecting_started: 'kitty.event.collecting_started',
  spending_started: 'kitty.event.spending_started',
  cancelled: 'kitty.event.cancelled',
  member_added: 'kitty.event.member_added',
  settings_updated: 'kitty.event.settings_updated',
  contribution_reported: 'kitty.event.contribution_reported',
  contribution_recorded: 'kitty.event.contribution_recorded',
  contribution_confirmed: 'kitty.event.contribution_confirmed',
  contribution_disputed: 'kitty.event.contribution_disputed',
  contribution_voided: 'kitty.event.contribution_voided',
  expense_added: 'kitty.event.expense_added',
  expense_edited: 'kitty.event.expense_edited',
  expense_deleted: 'kitty.event.expense_deleted',
  top_up_requested: 'kitty.event.top_up_requested',
  low_balance: 'kitty.event.low_balance',
  cash_counted: 'kitty.event.cash_counted',
  discrepancy_recorded: 'kitty.event.discrepancy_recorded',
  handover_requested: 'kitty.event.handover_requested',
  handover_accepted: 'kitty.event.handover_accepted',
  handover_declined: 'kitty.event.handover_declined',
  handover_cancelled: 'kitty.event.handover_cancelled',
  holder_replacement_requested: 'kitty.event.holder_replacement_requested',
  holder_replaced: 'kitty.event.holder_replaced',
  close_started: 'kitty.event.close_started',
  close_rule_changed: 'kitty.event.close_rule_changed',
  treat_declined: 'kitty.event.treat_declined',
  treat_cancelled: 'kitty.event.treat_cancelled',
  settlement_resolved: 'kitty.event.settlement_resolved',
  closed: 'kitty.event.closed',
  settlement_report: 'kitty.event.settlement_report',
  settlement_confirm: 'kitty.event.settlement_confirm',
  settlement_dispute: 'kitty.event.settlement_dispute',
  settlement_waive: 'kitty.event.settlement_waive',
  settlement_move: 'kitty.event.settlement_move',
  position_moved: 'kitty.event.position_moved',
  treat_approved: 'kitty.event.treat_approved',
  treat_recorded: 'kitty.event.treat_recorded',
  rolled_over: 'kitty.event.rolled_over',
  carried_in: 'kitty.event.carried_in',
  period_closed: 'kitty.event.period_closed',
  period_started: 'kitty.event.period_started',
};

export function eventLabel(kind: string): MessageKey {
  return eventLabels[kind] ?? 'kitty.event.other';
}
