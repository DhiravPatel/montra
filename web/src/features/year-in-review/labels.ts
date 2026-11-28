import type { MessageKey, Translate } from '@/shared/i18n/types';
import type {
  RecapFigure,
  RecapSection,
  YearReviewExplanation,
  YearReviewPeriod,
  YearReviewRecap,
} from './types';

/** Section titles, typed against the contract enum (a new section fails compilation). */
export const sectionTitle: Readonly<Record<RecapSection, MessageKey>> = {
  money: 'yearInReview.section.money',
  top_categories: 'yearInReview.section.top_categories',
  top_merchants: 'yearInReview.section.top_merchants',
  months: 'yearInReview.section.months',
  no_spend: 'yearInReview.section.no_spend',
  subscriptions: 'yearInReview.section.subscriptions',
  goals: 'yearInReview.section.goals',
  think_twice: 'yearInReview.section.think_twice',
  groups: 'yearInReview.section.groups',
  cash_drawer: 'yearInReview.section.cash_drawer',
  loan_interest: 'yearInReview.section.loan_interest',
  card_interest: 'yearInReview.section.card_interest',
  net_worth: 'yearInReview.section.net_worth',
  reimbursements: 'yearInReview.section.reimbursements',
};

/** A figure's name (also names its "How we counted" control). */
export const figureName: Readonly<Record<RecapFigure, MessageKey>> = {
  money_in: 'yearInReview.figure.money_in',
  money_out: 'yearInReview.figure.money_out',
  savings_rate: 'yearInReview.figure.savings_rate',
  top_categories: 'yearInReview.figure.top_categories',
  top_merchants: 'yearInReview.figure.top_merchants',
  biggest_month: 'yearInReview.figure.biggest_month',
  quietest_month: 'yearInReview.figure.quietest_month',
  no_spend_days: 'yearInReview.figure.no_spend_days',
  longest_streak: 'yearInReview.figure.longest_streak',
  subscription_cost: 'yearInReview.figure.subscription_cost',
  subscriptions_cancelled: 'yearInReview.figure.subscriptions_cancelled',
  goals_reached: 'yearInReview.figure.goals_reached',
  kept: 'yearInReview.figure.kept',
  group_expenses: 'yearInReview.figure.group_expenses',
  settle_ups: 'yearInReview.figure.settle_ups',
  unexplained_cash: 'yearInReview.figure.unexplained_cash',
  loan_interest: 'yearInReview.figure.loan_interest',
  card_interest: 'yearInReview.figure.card_interest',
  net_worth_change: 'yearInReview.figure.net_worth_change',
  reimbursements_recovered: 'yearInReview.figure.reimbursements_recovered',
};

/** How each figure is counted, in the interface language. */
const figureRule: Readonly<Record<RecapFigure, MessageKey>> = {
  money_in: 'yearInReview.rule.money_in',
  money_out: 'yearInReview.rule.money_out',
  savings_rate: 'yearInReview.rule.savings_rate',
  top_categories: 'yearInReview.rule.top_categories',
  top_merchants: 'yearInReview.rule.top_merchants',
  biggest_month: 'yearInReview.rule.biggest_month',
  quietest_month: 'yearInReview.rule.quietest_month',
  no_spend_days: 'yearInReview.rule.no_spend_days',
  longest_streak: 'yearInReview.rule.longest_streak',
  subscription_cost: 'yearInReview.rule.subscription_cost',
  subscriptions_cancelled: 'yearInReview.rule.subscriptions_cancelled',
  goals_reached: 'yearInReview.rule.goals_reached',
  kept: 'yearInReview.rule.kept',
  group_expenses: 'yearInReview.rule.group_expenses',
  settle_ups: 'yearInReview.rule.settle_ups',
  unexplained_cash: 'yearInReview.rule.unexplained_cash',
  loan_interest: 'yearInReview.rule.loan_interest',
  card_interest: 'yearInReview.rule.card_interest',
  net_worth_change: 'yearInReview.rule.net_worth_change',
  reimbursements_recovered: 'yearInReview.rule.reimbursements_recovered',
};

/** The rule in the interface language; a figure newer than this client keeps the server's English. */
export function ruleText(explanation: YearReviewExplanation, t: Translate): string {
  const key = Object.hasOwn(figureRule, explanation.figure)
    ? figureRule[explanation.figure]
    : undefined;
  return (key ? t(key) : '') || explanation.rule;
}

/** The figure's name; a figure newer than this client falls back to its key. */
export function figureLabel(figure: RecapFigure, t: Translate): string {
  return Object.hasOwn(figureName, figure) ? t(figureName[figure]) : figure;
}

/** The section's title; a section newer than this client is never rendered. */
export function isKnownSection(section: string): section is RecapSection {
  return Object.hasOwn(sectionTitle, section);
}

/** Whether the recap carries something to show for a listed section (never drawn as zero). */
function sectionHasData(recap: YearReviewRecap, section: RecapSection): boolean {
  switch (section) {
    case 'money':
      return recap.money.length > 0;
    case 'top_categories':
      return recap.top_categories.length > 0;
    case 'top_merchants':
      return recap.top_merchants.length > 0;
    case 'months':
      return recap.months.length > 0;
    case 'no_spend':
      return (recap.no_spend?.days ?? 0) > 0;
    case 'subscriptions':
      return (
        (recap.subscriptions?.cost.length ?? 0) > 0 || (recap.subscriptions?.cancelled ?? 0) > 0
      );
    case 'goals':
      return (recap.goals?.count ?? 0) > 0;
    case 'think_twice':
      return recap.think_twice !== undefined;
    case 'groups':
      return (recap.groups?.expenses_split ?? 0) > 0 || (recap.groups?.settle_ups ?? 0) > 0;
    case 'cash_drawer':
      return (recap.cash_drawer?.unexplained.length ?? 0) > 0;
    case 'loan_interest':
      return (recap.loan_interest?.paid.length ?? 0) > 0;
    case 'card_interest':
      return (recap.card_interest?.paid.length ?? 0) > 0;
    case 'net_worth':
      return (recap.net_worth?.currencies.length ?? 0) > 0;
    case 'reimbursements':
      return recap.reimbursements !== undefined;
    default:
      return false;
  }
}

/**
 * The sections to draw, in the server's story order: only those the
 * server lists (a hidden section is never drawn, not even as zero), that
 * this client knows, and that carry data.
 */
export function visibleSections(recap: YearReviewRecap): RecapSection[] {
  return recap.sections.filter(
    (section): section is RecapSection => isKnownSection(section) && sectionHasData(recap, section),
  );
}

/**
 * A period in the interface language (the server's `label` is English):
 * "2025", "FY 2025-26" or "October 2025".
 */
export function periodLabel(
  period: Pick<YearReviewPeriod, 'kind' | 'year' | 'month' | 'label'>,
  t: Translate,
  locale: string,
): string {
  const year = String(period.year);
  switch (period.kind) {
    case 'calendar_year':
      return t('yearInReview.period.calendarYear', { year });
    case 'financial_year':
      return t('yearInReview.period.financialYear', {
        from: year,
        to: String((period.year + 1) % 100).padStart(2, '0'),
      });
    case 'month':
      if (!period.month) return period.label;
      return new Intl.DateTimeFormat(locale, {
        month: 'long',
        year: 'numeric',
        timeZone: 'UTC',
      }).format(new Date(Date.UTC(period.year, period.month - 1, 1)));
    default:
      return period.label;
  }
}

/** "2025-03" as a month and year ("March 2025"). */
export function monthLabel(month: string, locale: string): string {
  const [year, value] = month.split('-').map(Number);
  if (!year || !value) return month;
  return new Intl.DateTimeFormat(locale, {
    month: 'long',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(year, value - 1, 1)));
}
