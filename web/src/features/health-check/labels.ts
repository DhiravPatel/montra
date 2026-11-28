import type { Tone } from '@/shared/components/tones';
import type { IconName } from '@/shared/components/Icon';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import type {
  Band,
  CoverKind,
  FormulaCode,
  HealthMeasure,
  HealthThresholdSet,
  InputLabel,
  MeasureKey,
  NoteCode,
  PartNote,
  PeriodCode,
  Reason,
} from './types';

/** Typed against the contract enums: a new value fails compilation until it has words. */
export const measureName: Readonly<Record<MeasureKey, MessageKey>> = {
  cushion: 'healthCheck.measure.cushion',
  savings_rate: 'healthCheck.measure.savings_rate',
  debt_load: 'healthCheck.measure.debt_load',
  card_utilization: 'healthCheck.measure.card_utilization',
  budgets_kept: 'healthCheck.measure.budgets_kept',
  bills_on_time: 'healthCheck.measure.bills_on_time',
  cover_on_record: 'healthCheck.measure.cover_on_record',
  records_up_to_date: 'healthCheck.measure.records_up_to_date',
};

export const formulaText: Readonly<Record<FormulaCode, MessageKey>> = {
  cushion_v1: 'healthCheck.formula.cushion_v1',
  savings_rate_v1: 'healthCheck.formula.savings_rate_v1',
  debt_load_v1: 'healthCheck.formula.debt_load_v1',
  card_utilization_v1: 'healthCheck.formula.card_utilization_v1',
  budgets_kept_v1: 'healthCheck.formula.budgets_kept_v1',
  bills_on_time_v1: 'healthCheck.formula.bills_on_time_v1',
  cover_on_record_v1: 'healthCheck.formula.cover_on_record_v1',
  records_up_to_date_v1: 'healthCheck.formula.records_up_to_date_v1',
};

export const reasonText: Readonly<Record<Reason, MessageKey>> = {
  essential_categories_not_chosen: 'healthCheck.reason.essential_categories_not_chosen',
  no_liquid_accounts: 'healthCheck.reason.no_liquid_accounts',
  no_essential_spending: 'healthCheck.reason.no_essential_spending',
  months_not_recorded: 'healthCheck.reason.months_not_recorded',
  no_income: 'healthCheck.reason.no_income',
  card_statement_missing: 'healthCheck.reason.card_statement_missing',
  no_cards: 'healthCheck.reason.no_cards',
  no_card_limits: 'healthCheck.reason.no_card_limits',
  no_closed_budget_periods: 'healthCheck.reason.no_closed_budget_periods',
  no_bills_due: 'healthCheck.reason.no_bills_due',
  no_transactions: 'healthCheck.reason.no_transactions',
  source_unavailable: 'healthCheck.reason.source_unavailable',
};

export const inputLabel: Readonly<Record<InputLabel, MessageKey>> = {
  liquid_balance: 'healthCheck.input.liquid_balance',
  essential_spending: 'healthCheck.input.essential_spending',
  income: 'healthCheck.input.income',
  spending: 'healthCheck.input.spending',
  months_recorded: 'healthCheck.input.months_recorded',
  months_counted: 'healthCheck.input.months_counted',
  monthly_emis: 'healthCheck.input.monthly_emis',
  card_minimum_dues: 'healthCheck.input.card_minimum_dues',
  cards_outstanding: 'healthCheck.input.cards_outstanding',
  cards_limits: 'healthCheck.input.cards_limits',
  cards_without_limit: 'healthCheck.input.cards_without_limit',
  budget_periods_kept: 'healthCheck.input.budget_periods_kept',
  budget_periods: 'healthCheck.input.budget_periods',
  bills_paid_on_time: 'healthCheck.input.bills_paid_on_time',
  bills_due: 'healthCheck.input.bills_due',
  bills_payment_date_unknown: 'healthCheck.input.bills_payment_date_unknown',
  health_cover_recorded: 'healthCheck.input.health_cover_recorded',
  life_cover_recorded: 'healthCheck.input.life_cover_recorded',
  days_since_last_transaction: 'healthCheck.input.days_since_last_transaction',
  last_transaction_on: 'healthCheck.input.last_transaction_on',
  transactions_30_days: 'healthCheck.input.transactions_30_days',
  uncategorized_30_days: 'healthCheck.input.uncategorized_30_days',
};

export const partNote: Readonly<Record<PartNote, MessageKey>> = {
  no_limit_recorded: 'healthCheck.part.no_limit_recorded',
  statement_not_recorded: 'healthCheck.part.statement_not_recorded',
  billed_to_card: 'healthCheck.part.billed_to_card',
  moratorium: 'healthCheck.part.moratorium',
};

export const periodText: Readonly<Record<PeriodCode, MessageKey>> = {
  last_3_full_months: 'healthCheck.period.last_3_full_months',
  last_3_closed_periods: 'healthCheck.period.last_3_closed_periods',
  today: 'healthCheck.period.today',
  last_30_days: 'healthCheck.period.last_30_days',
};

export const noteText: Readonly<Record<NoteCode, MessageKey>> = {
  rules_of_thumb: 'healthCheck.note.rules_of_thumb',
  not_advice: 'healthCheck.note.not_advice',
  base_currency_only: 'healthCheck.note.base_currency_only',
};

export const coverKindLabel: Readonly<Record<CoverKind, MessageKey>> = {
  health: 'healthCheck.cover.health',
  life: 'healthCheck.cover.life',
};

/** A band in words, with a tone and an icon (status is never colour alone). */
export const bandInfo: Readonly<Record<Band, { label: MessageKey; tone: Tone; icon: IconName }>> = {
  good: { label: 'healthCheck.band.good', tone: 'success', icon: 'check-circle' },
  watch: { label: 'healthCheck.band.watch', tone: 'warning', icon: 'eye' },
  attention: { label: 'healthCheck.band.attention', tone: 'danger', icon: 'alert-triangle' },
  not_enough_data: { label: 'healthCheck.band.not_enough_data', tone: 'neutral', icon: 'info' },
  hidden: { label: 'healthCheck.band.hidden', tone: 'neutral', icon: 'eye-off' },
};

/** Basis points as a percentage with exactly two places (the server's rounding). */
export function formatPercentBP(bp: number, locale: string): string {
  return new Intl.NumberFormat(locale, {
    style: 'percent',
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(bp / 10_000);
}

/** A decimal string of months ("4.87") in the locale, two places. */
export function formatMonths(value: string, locale: string): string {
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(Number(value));
}

/** The measure's figure in words, or null when it has none (not enough data, hidden). */
export function figureText(
  m: Pick<HealthMeasure, 'key'> & FigureFields,
  t: Translate,
  locale: string,
): string | null {
  if (m.value_bp !== undefined && m.value_bp !== null) return formatPercentBP(m.value_bp, locale);
  if (m.value_months)
    return t('healthCheck.figure.months', { value: formatMonths(m.value_months, locale) });
  if (m.value_days !== undefined && m.value_days !== null) {
    return t('healthCheck.figure.records', {
      count: m.value_days,
      share: formatPercentBP(m.uncategorized_bp ?? 0, locale),
    });
  }
  if (
    m.value_count !== undefined &&
    m.value_count !== null &&
    m.value_of !== undefined &&
    m.value_of !== null
  ) {
    return t('healthCheck.figure.cover', { count: m.value_count, of: m.value_of });
  }
  return null;
}

/** The figure fields a measure and a history point share. */
export interface FigureFields {
  value_bp?: number | null;
  value_months?: string | null;
  value_days?: number | null;
  uncategorized_bp?: number | null;
  value_count?: number | null;
  value_of?: number | null;
}

/** The thresholds in use, in words. */
export function thresholdsText(th: HealthThresholdSet, t: Translate, locale: string): string {
  switch (th.unit) {
    case 'months': {
      const good = formatMonths(th.good_months ?? '0', locale);
      const attention = formatMonths(th.attention_months ?? '0', locale);
      return t('healthCheck.thresholds.monthsHigher', { good, attention });
    }
    case 'cover_kinds': {
      const kinds = (th.required ?? []).map((k) => t(coverKindLabel[k])).join(', ');
      return t('healthCheck.thresholds.cover', { kinds });
    }
    case 'days_and_share':
      return t('healthCheck.thresholds.records', {
        goodDays: th.good_days ?? 0,
        share: formatPercentBP(th.good_uncategorized_bp ?? 0, locale),
        attentionDays: th.attention_days ?? 0,
      });
    default: {
      const good = formatPercentBP(th.good_bp ?? 0, locale);
      const attention = formatPercentBP(th.attention_bp ?? 0, locale);
      return th.direction === 'lower_is_better'
        ? t('healthCheck.thresholds.percentLower', { good, attention })
        : t('healthCheck.thresholds.percentHigher', { good, attention });
    }
  }
}
