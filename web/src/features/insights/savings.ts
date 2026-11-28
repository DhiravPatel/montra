import type { MessageKey, Translate } from '@/shared/i18n/types';
import { humanizeSubtype } from './labels';
import type { Context } from './messages';
import { type NoteSpec, noteText } from './notes';
import type {
  CodedNote,
  SavingsInput,
  SavingsProjection,
  SavingsStep,
  SavingsStepOp,
} from './types';

/*
 * Words for a savings suggestion's calculation (docs/API.md "Savings
 * suggestions"). The server computes every amount exactly; this module
 * only names the codes. Amounts are never recomputed or rounded here.
 */

const projectionLabels: Readonly<Record<SavingsProjection, MessageKey>> = {
  saving: 'insights.savings.projection.saving',
  saving_up_to: 'insights.savings.projection.saving_up_to',
  cost: 'insights.savings.projection.cost',
};

const projectionNotes: Readonly<Record<SavingsProjection, MessageKey>> = {
  saving: 'insights.savings.projectionNote.saving',
  saving_up_to: 'insights.savings.projectionNote.saving_up_to',
  cost: 'insights.savings.projectionNote.cost',
};

/** What the amount is: an estimated saving, an upper bound, or a cost (no saving claimed). */
export function projectionLabel(projection: string, t: Translate): string {
  const key = projectionLabels[projection as SavingsProjection] as MessageKey | undefined;
  return key ? t(key) : humanizeSubtype(projection);
}

/** One sentence on how to read the projection; null for one this client does not know. */
export function projectionNote(projection: string, t: Translate): string | null {
  const key = projectionNotes[projection as SavingsProjection] as MessageKey | undefined;
  return key ? t(key) : null;
}

const opLabels: Readonly<Record<SavingsStepOp, MessageKey>> = {
  sum: 'insights.savings.op.sum',
  subtract: 'insights.savings.op.subtract',
  multiply_ratio: 'insights.savings.op.multiply_ratio',
  median: 'insights.savings.op.median',
  minimum: 'insights.savings.op.minimum',
};

/** What a calculation step does ("Add", "Median", …). */
export function opLabel(op: string, t: Translate): string {
  const key = opLabels[op as SavingsStepOp] as MessageKey | undefined;
  return key ? t(key) : humanizeSubtype(op);
}

/** The numbers a calculation starts from. */
export const INPUT_SPECS: Readonly<Record<string, NoteSpec>> = {
  subscription_price: [
    {
      key: 'insights.savings.input.subscription_price.named',
      params: { name: 'text', billing_frequency: 'text' },
    },
    { key: 'insights.savings.input.subscription_price.nameOnly', params: { name: 'text' } },
    { key: 'insights.savings.input.subscription_price' },
  ],
  period_overspend: [
    {
      key: 'insights.savings.input.period_overspend.named',
      params: { period_start: 'date', period_end: 'date', spent: 'money', limit: 'money' },
    },
    { key: 'insights.savings.input.period_overspend' },
  ],
  month_total: [
    {
      key: 'insights.savings.input.month_total.named',
      params: { category_name: 'text', month: 'month' },
    },
    { key: 'insights.savings.input.month_total' },
  ],
  usual_month_total: [
    { key: 'insights.savings.input.usual_month_total.named', params: { month: 'month' } },
    { key: 'insights.savings.input.usual_month_total' },
  ],
  payment: [
    {
      key: 'insights.savings.input.payment.named',
      params: { name: 'text', local_date: 'date' },
    },
    { key: 'insights.savings.input.payment' },
  ],
  previous_payment: [
    {
      key: 'insights.savings.input.previous_payment.named',
      params: { name: 'text', local_date: 'date' },
    },
    { key: 'insights.savings.input.previous_payment' },
  ],
};

/** What each calculation step computes. */
export const STEP_SPECS: Readonly<Record<string, NoteSpec>> = {
  monthly_equivalent: [
    { key: 'insights.savings.step.monthly_equivalent.named', params: { name: 'text' } },
    { key: 'insights.savings.step.monthly_equivalent' },
  ],
  total: [{ key: 'insights.savings.step.total' }],
  monthly_total: [{ key: 'insights.savings.step.monthly_total' }],
  saving: [{ key: 'insights.savings.step.saving' }],
  total_overspend: [{ key: 'insights.savings.step.total_overspend' }],
  per_period_average: [{ key: 'insights.savings.step.per_period_average' }],
  usual_month: [{ key: 'insights.savings.step.usual_month' }],
  increase: [{ key: 'insights.savings.step.increase' }],
  monthly_average: [{ key: 'insights.savings.step.monthly_average' }],
};

/** What the projection takes for granted. */
export const ASSUMPTION_SPECS: Readonly<Record<string, NoteSpec>> = {
  past_records_only: [{ key: 'insights.assumption.past_records_only' }],
  not_guaranteed: [{ key: 'insights.assumption.not_guaranteed' }],
  same_currency_only: [
    { key: 'insights.assumption.same_currency_only', params: { currency: 'text' } },
    { key: 'insights.assumption.same_currency_only.plain' },
  ],
  monthly_equivalent_from_billing_frequency: [
    { key: 'insights.assumption.monthly_equivalent_from_billing_frequency' },
  ],
  prices_as_recorded: [{ key: 'insights.assumption.prices_as_recorded' }],
  no_price_changes: [{ key: 'insights.assumption.no_price_changes' }],
  trial_counted_at_post_trial_price: [
    { key: 'insights.assumption.trial_counted_at_post_trial_price' },
  ],
  future_periods_like_average: [
    { key: 'insights.assumption.future_periods_like_average', count: 'periods' },
    { key: 'insights.assumption.future_periods_like_average.plain' },
  ],
  monthly_equivalent_from_budget_period: [
    {
      key: 'insights.assumption.monthly_equivalent_from_budget_period',
      params: { budget_period: 'text' },
    },
    { key: 'insights.assumption.monthly_equivalent_from_budget_period.plain' },
  ],
  spending_kept_within_limit: [{ key: 'insights.assumption.spending_kept_within_limit' }],
  overlap_by_category_only: [
    { key: 'insights.assumption.overlap_by_category_only', params: { category_name: 'text' } },
    { key: 'insights.assumption.overlap_by_category_only.plain' },
  ],
  cancel_cheapest_only: [
    { key: 'insights.assumption.cancel_cheapest_only', params: { name: 'text' } },
    { key: 'insights.assumption.cancel_cheapest_only.plain' },
  ],
  usual_is_median_of_months: [
    { key: 'insights.assumption.usual_is_median_of_months', count: 'months' },
    { key: 'insights.assumption.usual_is_median_of_months.plain' },
  ],
  spending_returns_to_usual: [{ key: 'insights.assumption.spending_returns_to_usual' }],
  earlier_amount_obtainable: [{ key: 'insights.assumption.earlier_amount_obtainable' }],
  increase_continues: [{ key: 'insights.assumption.increase_continues' }],
  monthly_equivalent_from_frequency: [
    {
      key: 'insights.assumption.monthly_equivalent_from_frequency',
      params: { frequency: 'text' },
    },
    { key: 'insights.assumption.monthly_equivalent_from_frequency.plain' },
  ],
  fees_continue_at_average: [
    { key: 'insights.assumption.fees_continue_at_average', count: 'months' },
    { key: 'insights.assumption.fees_continue_at_average.plain' },
  ],
  fees_avoidable_unknown: [{ key: 'insights.assumption.fees_avoidable_unknown' }],
};

/** What following the suggestion could cost the person. */
export const TRADE_OFF_SPECS: Readonly<Record<string, NoteSpec>> = {
  stops_future_renewals_only: [{ key: 'insights.tradeOff.stops_future_renewals_only' }],
  lose_access_to_service: [
    { key: 'insights.tradeOff.lose_access_to_service', params: { name: 'text' } },
    { key: 'insights.tradeOff.lose_access_to_service.plain' },
  ],
  cancellation_fees_unknown: [{ key: 'insights.tradeOff.cancellation_fees_unknown' }],
  spending_less_means_doing_without: [
    { key: 'insights.tradeOff.spending_less_means_doing_without' },
  ],
  raising_limit_instead_removes_prompt: [
    { key: 'insights.tradeOff.raising_limit_instead_removes_prompt' },
  ],
  services_may_differ: [{ key: 'insights.tradeOff.services_may_differ' }],
  shared_plan_unknown: [{ key: 'insights.tradeOff.shared_plan_unknown' }],
  one_off_costs_may_explain: [
    { key: 'insights.tradeOff.one_off_costs_may_explain', params: { month: 'month' } },
    { key: 'insights.tradeOff.one_off_costs_may_explain.plain' },
  ],
  switching_provider_effort: [{ key: 'insights.tradeOff.switching_provider_effort' }],
  lower_plan_fewer_features: [{ key: 'insights.tradeOff.lower_plan_fewer_features' }],
  some_fees_unavoidable: [{ key: 'insights.tradeOff.some_fees_unavoidable' }],
  may_need_balance_or_plan_change: [{ key: 'insights.tradeOff.may_need_balance_or_plan_change' }],
};

export function inputText(input: Pick<SavingsInput, 'code' | 'params'>, context: Context) {
  return noteText(INPUT_SPECS, input.code, input.params, context);
}

export function stepText(step: Pick<SavingsStep, 'code' | 'params'>, context: Context) {
  return noteText(STEP_SPECS, step.code, step.params, context);
}

export function assumptionText(note: CodedNote, context: Context) {
  return noteText(ASSUMPTION_SPECS, note.code, note.params, context);
}

export function tradeOffText(note: CodedNote, context: Context) {
  return noteText(TRADE_OFF_SPECS, note.code, note.params, context);
}

/** The rounding rule in words; null for a rule this client does not know. */
export function roundingNote(rounding: string, t: Translate): string | null {
  return rounding === 'half_away_from_zero'
    ? t('insights.savings.rounding.half_away_from_zero')
    : null;
}
