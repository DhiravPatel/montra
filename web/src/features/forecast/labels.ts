import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type {
  AccountSource,
  AmountBasis,
  ExcludedReason,
  NoteCode,
  PlannedState,
  SourceKind,
} from './types';

/** Typed against the contract enums: a new value fails compilation until it has words. */
export const sourceKindLook: Readonly<Record<SourceKind, { label: MessageKey; icon: IconName }>> = {
  bill: { label: 'forecast.source.bill', icon: 'receipt' },
  recurring: { label: 'forecast.source.recurring', icon: 'repeat' },
  subscription: { label: 'forecast.source.subscription', icon: 'refresh' },
  loan_emi: { label: 'forecast.source.loan_emi', icon: 'landmark' },
  card_due: { label: 'forecast.source.card_due', icon: 'credit-card' },
  sip: { label: 'forecast.source.sip', icon: 'line-chart' },
  deposit_maturity: { label: 'forecast.source.deposit_maturity', icon: 'landmark' },
  insurance_premium: { label: 'forecast.source.insurance_premium', icon: 'shield' },
  planned: { label: 'forecast.source.planned', icon: 'calendar' },
  what_if: { label: 'forecast.source.what_if', icon: 'help-circle' },
};

export const excludedReasonLabel: Readonly<Record<ExcludedReason, MessageKey>> = {
  amount_unknown: 'forecast.excluded.reason.amount_unknown',
  no_account: 'forecast.excluded.reason.no_account',
  account_inactive: 'forecast.excluded.reason.account_inactive',
  currency_mismatch: 'forecast.excluded.reason.currency_mismatch',
  billed_to_card: 'forecast.excluded.reason.billed_to_card',
  switched_off: 'forecast.excluded.reason.switched_off',
};

export const noteLabel: Readonly<Record<NoteCode, MessageKey>> = {
  only_scheduled_counted: 'forecast.note.only_scheduled_counted',
  currencies_separate: 'forecast.note.currencies_separate',
  pending_included: 'forecast.note.pending_included',
  pending_excluded: 'forecast.note.pending_excluded',
  estimates_labelled: 'forecast.note.estimates_labelled',
  overdue_counts_today: 'forecast.note.overdue_counts_today',
};

/** Words for an estimated amount; null for a fixed one (nothing to label). */
export const amountBasisLabel: Readonly<Record<AmountBasis, MessageKey | null>> = {
  fixed: null,
  estimate_last_amount: 'forecast.basis.estimate_last_amount',
  estimate_expected: 'forecast.basis.estimate_expected',
};

/** Where an item's account came from; null when the record names it. */
export const accountSourceLabel: Readonly<Record<AccountSource, MessageKey | null>> = {
  item: null,
  forecast_default: 'forecast.accountSource.default',
  profile_default: 'forecast.accountSource.default',
};

export const plannedStateLook: Readonly<
  Record<PlannedState, { label: MessageKey; icon: IconName; tone: Tone }>
> = {
  upcoming: { label: 'forecast.planned.state.upcoming', icon: 'calendar', tone: 'neutral' },
  due_today: { label: 'forecast.planned.state.due_today', icon: 'clock', tone: 'info' },
  past_due: { label: 'forecast.planned.state.past_due', icon: 'help-circle', tone: 'warning' },
  done: { label: 'forecast.planned.state.done', icon: 'check-circle', tone: 'success' },
};
