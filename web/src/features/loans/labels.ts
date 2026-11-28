import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type {
  InstallmentStatus,
  Loan,
  LoanCandidate,
  LoanCardPurchase,
  LoanEvent,
  LoanEventKind,
  LoanEventMode,
  LoanExplainInput,
  LoanExplanation,
  LoanLenderCSVResult,
  LoanListStatus,
  LoanMethod,
  LoanPlannerResult,
  LoanRow,
  LoanState,
  LoanTimelineEntry,
  LoanType,
  LoanWarning,
} from './types';

/*
 * Every enumeration the Loans API returns, mapped to its words. The maps are
 * typed against the contract, so a value added there fails compilation here
 * until it has a label in both languages.
 */

export const LOAN_TYPES = [
  'home',
  'car',
  'two_wheeler',
  'education',
  'personal',
  'gold',
  'consumer_durable',
  'no_cost_emi',
  'loan_against_property',
  'other',
] as const satisfies readonly LoanType[];

export const loanTypeLabel: Readonly<Record<LoanType, MessageKey>> = {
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

export function isLoanType(value: string): value is LoanType {
  return (LOAN_TYPES as readonly string[]).includes(value);
}

export const loanStateLook: Readonly<
  Record<LoanState, { label: MessageKey; tone: Tone; icon: IconName }>
> = {
  active: { label: 'loans.state.active', tone: 'info', icon: 'check-circle' },
  paused: { label: 'loans.state.paused', tone: 'warning', icon: 'pause' },
  closed: { label: 'loans.state.closed', tone: 'success', icon: 'flag' },
  archived: { label: 'loans.state.archived', tone: 'neutral', icon: 'archive' },
};

export const LIST_STATUSES = [
  'active',
  'closed',
  'archived',
  'all',
] as const satisfies readonly LoanListStatus[];

export const listStatusLabel: Readonly<Record<LoanListStatus, MessageKey>> = {
  active: 'loans.filter.active',
  closed: 'loans.filter.closed',
  archived: 'loans.filter.archived',
  all: 'loans.filter.all',
};

export function isListStatus(value: string | null): value is LoanListStatus {
  return value !== null && (LIST_STATUSES as readonly string[]).includes(value);
}

export const closedReasonLabel: Readonly<Record<NonNullable<Loan['closed_reason']>, MessageKey>> = {
  foreclosed: 'loans.closedReason.foreclosed',
  repaid: 'loans.closedReason.repaid',
};

/** A card EMI's kind (the card purchase it was created from). */
export const cardEmiKindLabel: Readonly<Record<LoanCardPurchase['kind'], MessageKey>> = {
  no_cost: 'loans.cardPurchase.kind.no_cost',
  standard: 'loans.cardPurchase.kind.standard',
};

export const methodLabel: Readonly<Record<LoanMethod, MessageKey>> = {
  formula: 'loans.method.formula',
  lender_schedule: 'loans.method.lender_schedule',
};

export const installmentStatusLook: Readonly<
  Record<InstallmentStatus, { label: MessageKey; tone: Tone; icon: IconName }>
> = {
  upcoming: { label: 'loans.status.upcoming', tone: 'neutral', icon: 'calendar' },
  due: { label: 'loans.status.due', tone: 'info', icon: 'clock' },
  paid: { label: 'loans.status.paid', tone: 'success', icon: 'check-circle' },
  partially_paid: { label: 'loans.status.partially_paid', tone: 'warning', icon: 'minus' },
  overdue: { label: 'loans.status.overdue', tone: 'danger', icon: 'alert-circle' },
  skipped: { label: 'loans.status.skipped', tone: 'neutral', icon: 'skip-forward' },
};

export const rowKindLabel: Readonly<Record<LoanRow['kind'], MessageKey>> = {
  installment: 'loans.rowKind.installment',
  final: 'loans.rowKind.final',
  moratorium_capitalized: 'loans.rowKind.moratorium_capitalized',
  moratorium_interest_paid: 'loans.rowKind.moratorium_interest_paid',
  foreclosure: 'loans.rowKind.foreclosure',
};

export const eventKindLabel: Readonly<Record<LoanEventKind, MessageKey>> = {
  prepayment: 'loans.event.kind.prepayment',
  rate_change: 'loans.event.kind.rate_change',
  moratorium: 'loans.event.kind.moratorium',
  foreclosure: 'loans.event.kind.foreclosure',
};

export const eventModeLabel: Readonly<Record<LoanEventMode, MessageKey>> = {
  reduce_tenure: 'loans.event.mode.reduce_tenure',
  reduce_emi: 'loans.event.mode.reduce_emi',
  keep_emi: 'loans.event.mode.keep_emi',
  change_emi: 'loans.event.mode.change_emi',
  extend_tenure: 'loans.event.mode.extend_tenure',
  keep_end_date: 'loans.event.mode.keep_end_date',
};

export const eventStatusLook: Readonly<
  Record<LoanEvent['status'], { label: MessageKey; tone: Tone }>
> = {
  planned: { label: 'loans.event.status.planned', tone: 'info' },
  recorded: { label: 'loans.event.status.recorded', tone: 'success' },
  voided: { label: 'loans.event.status.voided', tone: 'neutral' },
};

export const warningLabel: Readonly<Record<LoanWarning, { title: MessageKey; body: MessageKey }>> =
  {
    unlinked_past_installments: {
      title: 'loans.warning.unlinked_past_installments',
      body: 'loans.warning.unlinked_past_installmentsBody',
    },
    account_differs: {
      title: 'loans.warning.account_differs',
      body: 'loans.warning.account_differsBody',
    },
    lender_formula_differs: {
      title: 'loans.warning.lender_formula_differs',
      body: 'loans.warning.lender_formula_differsBody',
    },
    lender_principal_differs: {
      title: 'loans.warning.lender_principal_differs',
      body: 'loans.warning.lender_principal_differsBody',
    },
    planned_prepayment_passed: {
      title: 'loans.warning.planned_prepayment_passed',
      body: 'loans.warning.planned_prepayment_passedBody',
    },
    linked_transaction_voided: {
      title: 'loans.warning.linked_transaction_voided',
      body: 'loans.warning.linked_transaction_voidedBody',
    },
  };

export const timelineKindLabel: Readonly<Record<LoanTimelineEntry['kind'], MessageKey>> = {
  created: 'loans.timeline.created',
  terms_updated: 'loans.timeline.terms_updated',
  event_recorded: 'loans.timeline.event_recorded',
  event_planned: 'loans.timeline.event_planned',
  event_confirmed: 'loans.timeline.event_confirmed',
  event_voided: 'loans.timeline.event_voided',
  links_added: 'loans.timeline.links_added',
  link_removed: 'loans.timeline.link_removed',
  paid_through_set: 'loans.timeline.paid_through_set',
  lender_schedule_replaced: 'loans.timeline.lender_schedule_replaced',
  method_changed: 'loans.timeline.method_changed',
  archived: 'loans.timeline.archived',
  unarchived: 'loans.timeline.unarchived',
  closed: 'loans.timeline.closed',
  reopened: 'loans.timeline.reopened',
};

export const figureLabel: Readonly<Record<LoanExplanation['figure'], MessageKey>> = {
  emi: 'loans.figure.emi',
  tenure_from_emi: 'loans.figure.tenure_from_emi',
  total_interest: 'loans.figure.total_interest',
  total_paid: 'loans.figure.total_paid',
  outstanding: 'loans.figure.outstanding',
  end_date: 'loans.figure.end_date',
  rounding_difference: 'loans.figure.rounding_difference',
  financed_amount: 'loans.figure.financed_amount',
  no_cost_discount: 'loans.figure.no_cost_discount',
  real_cost: 'loans.figure.real_cost',
  account_difference: 'loans.figure.account_difference',
  lender_difference: 'loans.figure.lender_difference',
  row_interest: 'loans.figure.row_interest',
  interest_saved: 'loans.figure.interest_saved',
  months_saved: 'loans.figure.months_saved',
  emi_change: 'loans.figure.emi_change',
  planner_budget: 'loans.figure.planner_budget',
  planner_total_interest: 'loans.figure.planner_total_interest',
  debt_free_date: 'loans.figure.debt_free_date',
  fy_interest: 'loans.figure.fy_interest',
  fy_principal: 'loans.figure.fy_principal',
};

export const roundingLabel: Readonly<Record<LoanExplanation['rounding'], MessageKey>> = {
  up: 'loans.rounding.up',
  half_away_from_zero: 'loans.rounding.half_away_from_zero',
  down_remainder_last: 'loans.rounding.down_remainder_last',
  none: 'loans.rounding.none',
};

export const inputKeyLabel: Readonly<Record<LoanExplainInput['key'], MessageKey>> = {
  principal: 'loans.input.principal',
  annual_rate: 'loans.input.annual_rate',
  monthly_rate: 'loans.input.monthly_rate',
  tenure: 'loans.input.tenure',
  emi: 'loans.input.emi',
  price: 'loans.input.price',
  financed: 'loans.input.financed',
  processing_fee: 'loans.input.processing_fee',
  gst: 'loans.input.gst',
  installments: 'loans.input.installments',
  interest_rows: 'loans.input.interest_rows',
  installments_sum: 'loans.input.installments_sum',
  prepaid_sum: 'loans.input.prepaid_sum',
  last_installment: 'loans.input.last_installment',
  emi_in_effect: 'loans.input.emi_in_effect',
  last_due: 'loans.input.last_due',
  today: 'loans.input.today',
  schedule_outstanding: 'loans.input.schedule_outstanding',
  account_owed: 'loans.input.account_owed',
  lender_interest: 'loans.input.lender_interest',
  formula_interest: 'loans.input.formula_interest',
  before_interest: 'loans.input.before_interest',
  after_interest: 'loans.input.after_interest',
  before_installments: 'loans.input.before_installments',
  after_installments: 'loans.input.after_installments',
  before_emi: 'loans.input.before_emi',
  after_emi: 'loans.input.after_emi',
  minimums: 'loans.input.minimums',
  extra: 'loans.input.extra',
  months: 'loans.input.months',
  monthly_interest_rows: 'loans.input.monthly_interest_rows',
  from: 'loans.input.from',
  to: 'loans.input.to',
};

export const estimateLabel: Readonly<Record<NonNullable<LoanExplanation['estimate']>, MessageKey>> =
  {
    formula_from_lender_balance: 'loans.estimate.formula_from_lender_balance',
    planner_assumptions: 'loans.estimate.planner_assumptions',
  };

export const strategyLabel: Readonly<
  Record<
    LoanPlannerResult['comparison'][number]['strategy'],
    { label: MessageKey; help: MessageKey }
  >
> = {
  avalanche: {
    label: 'loans.planner.strategy.avalanche',
    help: 'loans.planner.strategy.avalancheHelp',
  },
  snowball: {
    label: 'loans.planner.strategy.snowball',
    help: 'loans.planner.strategy.snowballHelp',
  },
  custom: { label: 'loans.planner.strategy.custom', help: 'loans.planner.strategy.customHelp' },
  minimum: { label: 'loans.planner.strategy.minimum', help: 'loans.planner.strategy.minimumHelp' },
};

export const assumptionLabel: Readonly<
  Record<LoanPlannerResult['assumptions'][number], MessageKey>
> = {
  rates_fixed: 'loans.planner.assumption.rates_fixed',
  loan_minimum_is_current_emi: 'loans.planner.assumption.loan_minimum_is_current_emi',
  card_minimum_rule_as_entered: 'loans.planner.assumption.card_minimum_rule_as_entered',
  moratoriums_ignored: 'loans.planner.assumption.moratoriums_ignored',
  interest_monthly_on_opening_balance:
    'loans.planner.assumption.interest_monthly_on_opening_balance',
};

export const excludedReasonLabel: Readonly<
  Record<LoanPlannerResult['excluded'][number]['reason'], MessageKey>
> = {
  other_currency: 'loans.planner.excludedReason.other_currency',
  card_terms_missing: 'loans.planner.excludedReason.card_terms_missing',
  excluded: 'loans.planner.excludedReason.excluded',
  nothing_owed: 'loans.planner.excludedReason.nothing_owed',
};

export const debtKindLabel: Readonly<Record<'loan' | 'card', MessageKey>> = {
  loan: 'loans.planner.kind.loan',
  card: 'loans.planner.kind.card',
};

export const csvProblemLabel: Readonly<
  Record<LoanLenderCSVResult['problems'][number]['problem'], MessageKey>
> = {
  columns: 'loans.lender.problem.columns',
  number: 'loans.lender.problem.number',
  date: 'loans.lender.problem.date',
  amount: 'loans.lender.problem.amount',
  sum: 'loans.lender.problem.sum',
};

export const candidateReasonLabel: Readonly<Record<LoanCandidate['reasons'][number], MessageKey>> =
  {
    same_account: 'loans.match.reason.same_account',
    same_payee: 'loans.match.reason.same_payee',
  };
