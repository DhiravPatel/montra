import type { ReactNode } from 'react';
import type { Money } from '@/shared/api/types';
import { MoneyText } from '@/shared/components/MoneyText';
import {
  formatBasisPoints,
  formatLocalDate,
  formatLocalDateRange,
} from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { figureLabel, monthLabel } from '../labels';
import type {
  RecapFigure,
  RecapSection,
  YearReviewInterest,
  YearReviewRanked,
  YearReviewRecap,
} from '../types';
import { HowWeCounted } from './HowWeCounted';

type Recap = YearReviewRecap;

/** One figure: its name, its value and its "How we counted" control. */
function Figure({
  figure,
  recap,
  children,
}: {
  figure: RecapFigure;
  recap: Recap;
  children: ReactNode;
}) {
  const { t } = useI18n();
  return (
    <div className="py-3 first:pt-0 last:pb-0">
      <dt className="text-sm font-medium text-fg-muted">{figureLabel(figure, t)}</dt>
      <dd className="mt-1 min-w-0 break-words text-fg">
        {children}
        <HowWeCounted figure={figure} recap={recap} />
      </dd>
    </div>
  );
}

function Figures({ children }: { children: ReactNode }) {
  return <dl className="divide-y divide-line">{children}</dl>;
}

const BIG = 'text-2xl font-bold tracking-tight text-fg';

/** Amounts per currency, one per line (never added together). */
function MoneyList({ amounts, signed = false }: { amounts: readonly Money[]; signed?: boolean }) {
  return (
    <ul className="space-y-1">
      {amounts.map((money) => (
        <li key={money.currency}>
          <MoneyText money={money} className={BIG} emphasis={signed ? 'signed' : 'none'} />
        </li>
      ))}
    </ul>
  );
}

function CurrencyHeading({ currency, show }: { currency: string; show: boolean }) {
  const { t } = useI18n();
  if (!show) return null;
  return (
    <h3 className="mb-2 text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
      {t('yearInReview.money.currency', { currency })}
    </h3>
  );
}

function MoneySection({ recap }: { recap: Recap }) {
  const { t, formatLocale } = useI18n();
  const several = recap.money.length > 1;
  return (
    <div className="space-y-6">
      {recap.money.map((row) => (
        <div key={row.currency}>
          <CurrencyHeading currency={row.currency} show={several} />
          <Figures>
            {row.money_in.amount_minor !== 0 ? (
              <Figure figure="money_in" recap={recap}>
                <MoneyText money={row.money_in} className={BIG} />
              </Figure>
            ) : null}
            {row.money_out.amount_minor !== 0 ? (
              <Figure figure="money_out" recap={recap}>
                <MoneyText money={row.money_out} className={BIG} />
              </Figure>
            ) : null}
            {row.savings_rate_bp !== undefined ? (
              <Figure figure="savings_rate" recap={recap}>
                <span className={BIG}>{formatBasisPoints(row.savings_rate_bp, formatLocale)}</span>
              </Figure>
            ) : null}
          </Figures>
          <p className="mt-2 text-sm text-fg-muted">
            {t('yearInReview.transactions', { count: row.transaction_count })}
          </p>
        </div>
      ))}
    </div>
  );
}

/** Rows grouped by currency, in the server's order (largest first within each). */
function byCurrency<T extends { currency: string }>(rows: readonly T[]): [string, T[]][] {
  const groups = new Map<string, T[]>();
  for (const row of rows) {
    const list = groups.get(row.currency) ?? [];
    list.push(row);
    groups.set(row.currency, list);
  }
  return [...groups.entries()];
}

function RankedSection({
  rows,
  figure,
  recap,
}: {
  rows: readonly YearReviewRanked[];
  figure: 'top_categories' | 'top_merchants';
  recap: Recap;
}) {
  const { t, formatLocale } = useI18n();
  const groups = byCurrency(rows);
  return (
    <div className="space-y-6">
      {groups.map(([currency, items]) => (
        <div key={currency}>
          <CurrencyHeading currency={currency} show={groups.length > 1} />
          <ol className="divide-y divide-line">
            {items.map((item) => (
              <li
                key={`${item.rank}-${item.id ?? item.name}`}
                className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-3 first:pt-0 last:pb-0"
              >
                <span className="min-w-0 font-semibold break-words text-fg">
                  <span className="text-fg-muted">{item.rank}. </span>
                  {item.system_key === 'uncategorized'
                    ? t('yearInReview.uncategorized')
                    : item.name}
                </span>
                <span className="text-end">
                  <MoneyText money={item.amount} className="font-semibold" />
                  <span className="block text-sm text-fg-muted">
                    {item.share_bp !== undefined
                      ? `${t('yearInReview.ranked.share', {
                          share: formatBasisPoints(item.share_bp, formatLocale),
                        })} · `
                      : null}
                    {t('yearInReview.transactions', { count: item.count })}
                  </span>
                </span>
              </li>
            ))}
          </ol>
        </div>
      ))}
      <HowWeCounted figure={figure} recap={recap} />
    </div>
  );
}

function MonthsSection({ recap }: { recap: Recap }) {
  const { formatLocale } = useI18n();
  const several = recap.months.length > 1;
  return (
    <div className="space-y-6">
      {recap.months.map((row) => (
        <div key={row.currency}>
          <CurrencyHeading currency={row.currency} show={several} />
          <Figures>
            <Figure figure="biggest_month" recap={recap}>
              <span className={`${BIG} block`}>{monthLabel(row.biggest.month, formatLocale)}</span>
              <MoneyText money={row.biggest.amount} />
            </Figure>
            <Figure figure="quietest_month" recap={recap}>
              <span className={`${BIG} block`}>{monthLabel(row.quietest.month, formatLocale)}</span>
              <MoneyText money={row.quietest.amount} />
            </Figure>
          </Figures>
        </div>
      ))}
    </div>
  );
}

function NoSpendSection({ recap }: { recap: Recap }) {
  const { t, formatLocale } = useI18n();
  const noSpend = recap.no_spend;
  if (!noSpend) return null;
  return (
    <div className="space-y-3">
      <Figures>
        <Figure figure="no_spend_days" recap={recap}>
          <span className={`${BIG} block`}>
            {t('yearInReview.noSpend.days', { count: noSpend.days })}
          </span>
          <span className="text-sm text-fg-muted">
            {t('yearInReview.noSpend.share', {
              share: formatBasisPoints(noSpend.no_spend_bp, formatLocale),
              count: noSpend.tracked_days,
            })}
          </span>
        </Figure>
        {noSpend.longest_streak > 0 ? (
          <Figure figure="longest_streak" recap={recap}>
            <span className={`${BIG} block`}>
              {t('yearInReview.noSpend.streak', { count: noSpend.longest_streak })}
            </span>
            <span className="text-sm text-fg-muted">
              {formatLocalDateRange(noSpend.streak_from, noSpend.streak_to, formatLocale)}
            </span>
          </Figure>
        ) : null}
      </Figures>
      <p className="text-sm text-fg-muted">
        {t('yearInReview.noSpend.counted', {
          from: formatLocalDate(noSpend.counted_from, formatLocale),
          to: formatLocalDate(noSpend.counted_to, formatLocale),
        })}
      </p>
    </div>
  );
}

function SubscriptionsSection({ recap }: { recap: Recap }) {
  const { t } = useI18n();
  const subscriptions = recap.subscriptions;
  if (!subscriptions) return null;
  return (
    <Figures>
      {subscriptions.cost.length > 0 ? (
        <Figure figure="subscription_cost" recap={recap}>
          <MoneyList amounts={subscriptions.cost} />
          <span className="text-sm text-fg-muted">
            {t('yearInReview.subscriptions.payments', { count: subscriptions.payments })}{' '}
            {t('yearInReview.subscriptions.count', { count: subscriptions.subscriptions })}
          </span>
        </Figure>
      ) : null}
      {subscriptions.cancelled > 0 ? (
        <Figure figure="subscriptions_cancelled" recap={recap}>
          <span className={BIG}>
            {t('yearInReview.subscriptions.cancelled', { count: subscriptions.cancelled })}
          </span>
        </Figure>
      ) : null}
    </Figures>
  );
}

function GoalsSection({ recap }: { recap: Recap }) {
  const { t } = useI18n();
  if (!recap.goals) return null;
  return (
    <Figures>
      <Figure figure="goals_reached" recap={recap}>
        <span className={BIG}>{t('yearInReview.goals.count', { count: recap.goals.count })}</span>
      </Figure>
    </Figures>
  );
}

function ThinkTwiceSection({ recap }: { recap: Recap }) {
  const { t } = useI18n();
  const kept = recap.think_twice;
  if (!kept) return null;
  return (
    <div className="space-y-3">
      <Figures>
        <Figure figure="kept" recap={recap}>
          <MoneyList amounts={kept.kept} />
          <span className="text-sm text-fg-muted">
            {t('yearInReview.thinkTwice.items', { count: kept.items })}
          </span>
        </Figure>
      </Figures>
      <p className="text-sm text-fg-muted">{t('yearInReview.thinkTwice.note')}</p>
    </div>
  );
}

function GroupsSection({ recap }: { recap: Recap }) {
  const { t } = useI18n();
  const groups = recap.groups;
  if (!groups) return null;
  return (
    <Figures>
      {groups.expenses_split > 0 ? (
        <Figure figure="group_expenses" recap={recap}>
          <span className={BIG}>
            {t('yearInReview.groups.expenses', { count: groups.expenses_split })}
          </span>
        </Figure>
      ) : null}
      {groups.settle_ups > 0 ? (
        <Figure figure="settle_ups" recap={recap}>
          <span className={BIG}>
            {t('yearInReview.groups.settleUps', { count: groups.settle_ups })}
          </span>
        </Figure>
      ) : null}
    </Figures>
  );
}

function CashSection({ recap }: { recap: Recap }) {
  const { t } = useI18n();
  if (!recap.cash_drawer) return null;
  return (
    <div className="space-y-3">
      <Figures>
        <Figure figure="unexplained_cash" recap={recap}>
          <MoneyList amounts={recap.cash_drawer.unexplained} />
        </Figure>
      </Figures>
      <p className="text-sm text-fg-muted">{t('yearInReview.cash.note')}</p>
    </div>
  );
}

function InterestSection({
  interest,
  figure,
  recap,
}: {
  interest: YearReviewInterest | undefined;
  figure: 'loan_interest' | 'card_interest';
  recap: Recap;
}) {
  const { t } = useI18n();
  if (!interest) return null;
  return (
    <Figures>
      <Figure figure={figure} recap={recap}>
        <MoneyList amounts={interest.paid} />
        <span className="text-sm text-fg-muted">
          {figure === 'loan_interest'
            ? t('yearInReview.interest.loans', { count: interest.count })
            : t('yearInReview.interest.cards', { count: interest.count })}
        </span>
      </Figure>
    </Figures>
  );
}

function NetWorthSection({ recap }: { recap: Recap }) {
  const { t, formatLocale } = useI18n();
  const netWorth = recap.net_worth;
  if (!netWorth) return null;
  const start = formatLocalDate(netWorth.start_date, formatLocale);
  const end = formatLocalDate(netWorth.end_date, formatLocale);
  return (
    <Figures>
      <Figure figure="net_worth_change" recap={recap}>
        <ul className="space-y-4">
          {netWorth.currencies.map((row) => (
            <li key={row.currency}>
              <MoneyText money={row.change} emphasis="signed" className={BIG} />
              {row.change_bp !== undefined ? (
                <span className="block text-sm text-fg-muted">
                  {t('yearInReview.netWorth.changeShare', {
                    share: formatBasisPoints(row.change_bp, formatLocale),
                  })}
                </span>
              ) : null}
              <span className="block text-sm text-fg-muted">
                {t('yearInReview.netWorth.start', { date: start })} <MoneyText money={row.start} />
                {' · '}
                {netWorth.end_live
                  ? t('yearInReview.netWorth.endLive', { date: end })
                  : t('yearInReview.netWorth.end', { date: end })}{' '}
                <MoneyText money={row.end} />
              </span>
            </li>
          ))}
        </ul>
      </Figure>
    </Figures>
  );
}

function ReimbursementsSection({ recap }: { recap: Recap }) {
  const { t } = useI18n();
  const reimbursements = recap.reimbursements;
  if (!reimbursements) return null;
  return (
    <Figures>
      <Figure figure="reimbursements_recovered" recap={recap}>
        <MoneyList amounts={reimbursements.recovered} />
        <span className="text-sm text-fg-muted">
          {t('yearInReview.reimbursements.claims', { count: reimbursements.claims })}
        </span>
      </Figure>
    </Figures>
  );
}

/** One visible section's figures (the server lists only sections with data). */
export function SectionBody({ section, recap }: { section: RecapSection; recap: Recap }) {
  switch (section) {
    case 'money':
      return <MoneySection recap={recap} />;
    case 'top_categories':
      return <RankedSection rows={recap.top_categories} figure="top_categories" recap={recap} />;
    case 'top_merchants':
      return <RankedSection rows={recap.top_merchants} figure="top_merchants" recap={recap} />;
    case 'months':
      return <MonthsSection recap={recap} />;
    case 'no_spend':
      return <NoSpendSection recap={recap} />;
    case 'subscriptions':
      return <SubscriptionsSection recap={recap} />;
    case 'goals':
      return <GoalsSection recap={recap} />;
    case 'think_twice':
      return <ThinkTwiceSection recap={recap} />;
    case 'groups':
      return <GroupsSection recap={recap} />;
    case 'cash_drawer':
      return <CashSection recap={recap} />;
    case 'loan_interest':
      return (
        <InterestSection interest={recap.loan_interest} figure="loan_interest" recap={recap} />
      );
    case 'card_interest':
      return (
        <InterestSection interest={recap.card_interest} figure="card_interest" recap={recap} />
      );
    case 'net_worth':
      return <NetWorthSection recap={recap} />;
    case 'reimbursements':
      return <ReimbursementsSection recap={recap} />;
    default:
      return null;
  }
}
