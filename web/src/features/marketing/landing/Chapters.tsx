import { type CSSProperties, type ReactNode, useEffect, useRef, useState } from 'react';
import { Icon } from '@/shared/components/Icon';
import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { cx } from '@/shared/utils/cx';
import {
  cabSplit,
  challenge,
  foodBudget,
  overlapInsight,
  quickEntry,
  receiptExample,
  statementRows,
  tripGoal,
  upcoming,
} from './figures';
import { Meter } from './Meter';
import { delay, useActiveSection, vars } from './motion';
import { Odometer } from './Odometer';
import { PhoneFrame } from './PhoneFrame';
import type { ScreenId } from './screens';
import { Lines } from './Lines';
import { Words } from './Words';
import { Stage } from './Stage';

interface ChapterProps {
  id: string;
  eyebrow: MessageKey;
  title: MessageKey;
  body: MessageKey;
  /** Prose describing what the demo shows (the demo itself is decorative). */
  summary: MessageKey;
  /** The app screen this chapter shows in the phone. */
  screen: ScreenId;
  /** Background tone that drifts with the scroll. */
  tone: 'accent' | 'warm';
  children: ReactNode;
}

/**
 * One feature chapter: copy, a live-feeling demo and (on narrow screens) the
 * app screen in a phone. On wide screens the phone is pinned beside the
 * flowing chapters instead (see Chapters).
 */
function Chapter({
  id,
  eyebrow,
  title,
  body,
  summary,
  screen,
  tone,
  number,
  children,
}: ChapterProps & { number: number }) {
  const t = useT();
  const titleId = `${id}-title`;
  return (
    <Stage id={id} aria-labelledby={titleId} className="ld-section ld-chapter-section">
      <div
        className="ld-tone"
        aria-hidden="true"
        style={vars({ '--tone': tone === 'accent' ? 'var(--ld-glow)' : 'var(--ld-glow-2)' })}
      />
      <div className="ld-chapter-flow">
        <div className="relative max-w-xl">
          <span className="ld-chapter-num" aria-hidden="true">
            {String(number).padStart(2, '0')}
          </span>
          <p className="ld-eyebrow ld-r">{t(eyebrow)}</p>
          <h2 id={titleId} className="ld-h2 mt-3" style={delay(1)}>
            <Words text={t(title)} />
          </h2>
          <p className="ld-lede mt-5" style={delay(3)}>
            <Lines text={t(body)} />
          </p>
        </div>
        <div className="ld-a-tile min-w-0 max-w-2xl" style={delay(4)}>
          <div className="ld-demo ld-tile ld-tile--static" aria-hidden="true">
            {children}
          </div>
          <p className="ld-demo-caption">
            <span className="font-semibold text-fg">{t('landing.exampleLabel')}</span> {t(summary)}
          </p>
        </div>
        <div className="ld-chapter-phone ld-r" style={delay(3)}>
          <PhoneFrame screens={[screen]} />
          <p className="ld-demo-caption text-center">{t('landing.screens.caption')}</p>
        </div>
      </div>
    </Stage>
  );
}

function Field({
  label,
  value,
  money = false,
  style,
}: {
  label: MessageKey;
  value: string;
  money?: boolean;
  style?: CSSProperties;
}) {
  const t = useT();
  return (
    <div className="ld-field ld-a-rise" style={style}>
      <span className="ld-field-label">{t(label)}</span>
      <span className={cx('text-sm text-fg', money && 'ld-money font-semibold')}>{value}</span>
    </div>
  );
}

function TrackDemo() {
  const t = useT();
  return (
    <div className="mx-auto max-w-sm">
      <div className="ld-card ld-card--deep ld-a-pop p-4">
        <div className="flex items-center justify-between gap-3">
          <p className="text-sm font-semibold text-fg">{t('landing.track.form.title')}</p>
          <span className="ld-chip ld-chip--success ld-a-pop" style={delay(0, 0, 1400)}>
            <Icon name="check" className="size-3" />
            {t('landing.track.saved')}
          </span>
        </div>
        <div className="mt-3 grid gap-2">
          <Field
            label="landing.track.form.merchant"
            value={t('landing.track.form.merchantValue')}
            style={delay(1, 120, 300)}
          />
          <Field
            label="landing.track.form.amount"
            value={quickEntry.amount}
            money
            style={delay(2, 120, 300)}
          />
          <div className="grid grid-cols-2 gap-2">
            <Field
              label="landing.track.form.category"
              value={t('landing.track.form.categoryValue')}
              style={delay(3, 120, 300)}
            />
            <Field
              label="landing.track.form.account"
              value={t('landing.track.form.accountValue')}
              style={delay(4, 120, 300)}
            />
          </div>
        </div>
      </div>
      <div
        className="ld-card ld-a-rise mt-3 flex items-center justify-between gap-3 p-3 text-sm"
        style={delay(0, 0, 1700)}
      >
        <span className="text-fg-muted">{t('landing.track.balance')}</span>
        <span className="ld-money text-fg">
          <s className="text-fg-muted">{quickEntry.balanceBefore}</s>{' '}
          <span className="font-semibold">{quickEntry.balanceAfter}</span>
        </span>
      </div>
    </div>
  );
}

function BudgetDemo() {
  const t = useT();
  return (
    <div className="mx-auto max-w-md">
      <div className="ld-card ld-card--deep ld-a-pop p-5">
        <div className="flex items-center justify-between gap-3">
          <p className="text-sm font-semibold text-fg">{t('landing.budgets.meterTitle')}</p>
          <span className="ld-chip ld-chip--success ld-a-pop" style={delay(0, 0, 1500)}>
            <Icon name="check" className="size-3" />
            {t('landing.hero.budget.pace')}
          </span>
        </div>
        <Meter
          percentBp={foodBudget.percentBp}
          markerBp={foodBudget.expectedBp}
          className="ld-scroll-fill mt-5"
          style={delay(0, 0, 500)}
        />
        <div className="mt-2 flex items-center justify-between gap-3 text-xs text-fg-muted">
          <span className="ld-money">
            {t('landing.hero.budget.of', { spent: foodBudget.spent, limit: foodBudget.limit })}
          </span>
          <span>{t('landing.hero.budget.today')}</span>
        </div>
        <p className="ld-money mt-3 text-2xl font-bold text-fg" style={delay(0, 0, 700)}>
          <Odometer value={foodBudget.remaining} />{' '}
          <span className="text-sm font-medium text-fg-muted">
            {t('landing.budgets.remaining')}
          </span>
        </p>
      </div>
      <div className="ld-card ld-a-right mt-3 flex gap-3 p-4" style={delay(0, 0, 2000)}>
        <span className="ld-avatar bg-warning-soft text-warning">
          <Icon name="bell" className="size-4" />
        </span>
        <div className="min-w-0">
          <p className="text-sm font-semibold text-fg">
            {t('landing.budgets.alert.title', { threshold: foodBudget.alertThreshold })}
          </p>
          <p className="ld-money mt-0.5 text-xs text-fg-muted">
            {t('landing.budgets.alert.body', {
              spent: foodBudget.alertSpent,
              limit: foodBudget.limit,
            })}
          </p>
          <div className="mt-2 flex gap-2">
            <span className="ld-chip ld-chip--neutral">{t('landing.budgets.alert.snooze')}</span>
            <span className="ld-chip ld-chip--neutral">{t('landing.budgets.alert.dismiss')}</span>
          </div>
        </div>
      </div>
    </div>
  );
}

const calendarDays = Array.from({ length: 21 }, (_, index) => 9 + index);
const TODAY = 14;
const dotted = new Set([17, 22, 28]);

const planItems: readonly {
  label: MessageKey;
  meta: MessageKey;
  amount?: string;
  tone: 'warning' | 'info' | 'neutral' | 'accent';
}[] = [
  {
    label: 'landing.plan.item.internet',
    meta: 'landing.plan.item.internetMeta',
    amount: upcoming.internet,
    tone: 'warning',
  },
  {
    label: 'landing.plan.item.music',
    meta: 'landing.plan.item.musicMeta',
    amount: upcoming.music,
    tone: 'info',
  },
  { label: 'landing.plan.item.gym', meta: 'landing.plan.item.gymMeta', tone: 'neutral' },
  {
    label: 'landing.plan.item.rent',
    meta: 'landing.plan.item.rentMeta',
    amount: upcoming.rent,
    tone: 'accent',
  },
];

function PlanDemo() {
  const t = useT();
  return (
    <div>
      <div className="grid gap-3 sm:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] sm:items-start">
        <div className="ld-card ld-card--deep ld-a-pop p-4">
          <p className="text-sm font-semibold text-fg">{t('landing.plan.calendar.month')}</p>
          <div className="ld-calendar mt-3">
            {calendarDays.map((day, index) => (
              <span
                key={day}
                className={cx('ld-cal-day ld-a-fade', day === TODAY && 'ld-cal-day--today')}
                style={delay(index, 30, 300)}
              >
                {day}
                {dotted.has(day) ? <span className="ld-cal-dot" /> : null}
              </span>
            ))}
          </div>
        </div>
        <ul className="grid gap-2">
          {planItems.map((item, index) => (
            <li
              key={item.label}
              className="ld-card ld-a-left flex items-center gap-3 p-3"
              style={delay(index, 150, 600)}
            >
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-semibold text-fg">{t(item.label)}</p>
                <span className={`ld-chip ld-chip--${item.tone} mt-1`}>{t(item.meta)}</span>
              </div>
              {item.amount ? (
                <span className="ld-money text-sm font-semibold text-fg">{item.amount}</span>
              ) : null}
            </li>
          ))}
        </ul>
      </div>
      <div
        className="ld-card ld-a-rise mt-3 flex items-center gap-3 p-3 text-sm"
        style={delay(0, 0, 1500)}
      >
        <span className="ld-avatar">
          <Icon name="repeat" className="size-4" />
        </span>
        <span className="min-w-0 flex-1 text-fg">{t('landing.plan.detected')}</span>
        <span className="ld-money font-semibold text-fg">{upcoming.detected}</span>
      </div>
    </div>
  );
}

function GoalDemo() {
  const t = useT();
  const reached = tripGoal.percentBp / 100;
  return (
    <div className="ld-card ld-card--deep ld-a-pop mx-auto max-w-md p-5">
      <div className="flex items-center justify-between gap-3">
        <p className="text-sm font-semibold text-fg">{t('landing.goals.name')}</p>
        <span className="ld-chip ld-chip--accent">
          <Icon name="target" className="size-3" />
          {t('landing.goals.milestone', { percent: reached })}
        </span>
      </div>
      <p className="ld-money mt-2 text-xl font-bold text-fg">
        {t('landing.goals.of', { saved: tripGoal.saved, target: tripGoal.target })}
      </p>
      <div className="ld-goal-track">
        {tripGoal.milestones.map((milestone, index) => (
          <span
            key={milestone}
            className={cx('ld-milestone', milestone <= reached && 'ld-milestone--lit ld-a-pop')}
            style={{ ...vars({ '--at': milestone }), ...delay(index, 0, 1300) }}
          >
            {t('landing.goals.milestone', { percent: milestone })}
          </span>
        ))}
        <Meter percentBp={tripGoal.percentBp} className="ld-scroll-fill" style={delay(0, 0, 400)} />
      </div>
      <p className="text-sm text-fg">{t('landing.goals.forecast')}</p>
      <p className="mt-1 text-xs text-fg-muted">{t('landing.goals.assumption')}</p>
    </div>
  );
}

function SplitDemo() {
  const t = useT();
  const payerName = t(`landing.fig.person.${cabSplit.payer}`);
  return (
    <div className="mx-auto max-w-md">
      <div className="ld-card ld-card--deep ld-a-pop relative p-5">
        <div className="flex items-start justify-between gap-3">
          <div>
            <p className="text-sm font-semibold text-fg">{t('landing.groups.bill')}</p>
            <p className="mt-0.5 text-xs text-fg-muted">
              {t('landing.groups.paidBy', { name: payerName })} · {t('landing.groups.splitWays')}
            </p>
          </div>
          <span className="ld-money text-2xl font-bold text-fg" style={delay(0, 0, 300)}>
            <Odometer value={cabSplit.total} />
          </span>
        </div>
        <span
          className="ld-stamp ld-a-stamp absolute -top-3 right-4 bg-surface text-sm"
          style={delay(0, 0, 2900)}
        >
          {t('landing.groups.allSettled')}
        </span>
      </div>
      <ul className="mt-3 grid grid-cols-3 gap-2">
        {cabSplit.shares.map((share, index) => (
          <li
            key={share.person}
            className="ld-card ld-a-rise flex flex-col gap-2 p-3"
            style={delay(index, 160, 500)}
          >
            <div className="flex items-center gap-2">
              <span className="ld-avatar ld-avatar--wide-only">
                {t(`landing.fig.person.${share.person}`).charAt(0)}
              </span>
              <span className="truncate text-sm font-semibold text-fg">
                {t(`landing.fig.person.${share.person}`)}
              </span>
            </div>
            <p
              className={cx(
                'ld-money text-lg font-bold text-fg',
                share.amountPaise !== cabSplit.equalSharePaise &&
                  'underline decoration-accent decoration-2 underline-offset-4',
              )}
            >
              {share.amount}
            </p>
            {share.payer ? (
              <span className="ld-chip ld-chip--neutral self-start">
                {t('landing.hero.split.paid')}
              </span>
            ) : (
              <>
                <span className="text-xs text-fg-muted">
                  {t('landing.groups.owes', { name: payerName })}
                </span>
                <span
                  className="ld-chip ld-chip--success ld-a-pop self-start"
                  style={delay(index, 650, 1300)}
                >
                  <Icon name="check" className="size-3" />
                  {t('landing.groups.confirmed')}
                </span>
              </>
            )}
          </li>
        ))}
      </ul>
      <p className="ld-a-fade mt-3 text-center text-sm text-fg-muted" style={delay(0, 0, 1200)}>
        {t('landing.groups.paisa')}
      </p>
    </div>
  );
}

function ReceiptDemo() {
  const t = useT();
  return (
    <div className="grid gap-4 sm:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] sm:items-start">
      <div className="ld-receipt ld-a-rise ld-money mx-auto w-full max-w-[15rem] text-sm">
        <p className="text-center text-xs font-bold uppercase tracking-widest text-fg">
          {t('landing.receipts.receipt.store')}
        </p>
        <p className="mt-0.5 text-center text-[11px] text-fg-muted">
          {t('landing.receipts.receipt.title')}
        </p>
        <div className="my-2 border-t border-dashed border-line-strong" />
        {receiptExample.lines.map((line, index) => (
          <p key={line.id} className="ld-receipt-line ld-a-fade" style={delay(index, 150, 500)}>
            <span className="text-fg">{t(`landing.receipts.line.${line.id}`)}</span>
            <span className="ld-leader" />
            <span className="text-fg">{line.amount}</span>
          </p>
        ))}
        <div className="my-2 border-t border-dashed border-line-strong" />
        <p className="ld-receipt-line font-bold">
          <span className="text-fg">{t('landing.receipts.total')}</span>
          <span className="ld-leader" />
          <span className="text-fg">{receiptExample.total}</span>
        </p>
        <div className="mt-3 flex flex-wrap items-center justify-center gap-1.5">
          <span className="ld-chip ld-chip--warning ld-a-fade" style={delay(0, 0, 1000)}>
            {t('landing.receipts.status.review')}
          </span>
          <Icon name="arrow-right" className="ld-a-fade size-3 text-fg-muted" />
          <span className="ld-chip ld-chip--success ld-a-pop" style={delay(0, 0, 1800)}>
            <Icon name="check" className="size-3" />
            {t('landing.receipts.status.linked')}
          </span>
        </div>
      </div>
      <div className="ld-card ld-card--deep ld-a-right relative p-4" style={delay(0, 0, 300)}>
        <p className="text-sm font-semibold text-fg">{t('landing.receipts.import.title')}</p>
        <p className="ld-money mt-0.5 text-xs text-fg-muted">{t('landing.receipts.import.file')}</p>
        <ul className="mt-3">
          {statementRows.map((row, index) => (
            <li
              key={row.id}
              className="ld-a-left flex items-center gap-2 border-b border-line py-2 text-sm last:border-b-0"
              style={delay(index, 140, 700)}
            >
              <span className="min-w-0 flex-1 truncate text-fg">{t(`landing.fig.${row.id}`)}</span>
              <span className="ld-money text-fg">{row.amount}</span>
              <span
                className={cx(
                  'ld-chip',
                  row.status === 'duplicate' ? 'ld-chip--warning' : 'ld-chip--info',
                )}
              >
                {row.status === 'duplicate'
                  ? t('landing.receipts.import.duplicate')
                  : t('landing.receipts.import.new')}
              </span>
            </li>
          ))}
        </ul>
        <span
          className="ld-stamp ld-a-stamp absolute -top-3 right-4 bg-surface"
          style={delay(0, 0, 2000)}
        >
          {t('landing.receipts.import.done')}
        </span>
      </div>
    </div>
  );
}

function InsightDemo() {
  const t = useT();
  return (
    <div className="ld-card ld-card--deep ld-a-pop mx-auto max-w-lg p-5">
      <div className="flex gap-3">
        <span className="ld-avatar shrink-0">
          <Icon name="trending-down" className="size-4" />
        </span>
        <div className="min-w-0">
          <p className="font-semibold text-fg">{t('landing.insights.card.title')}</p>
          <p className="ld-money mt-1 text-sm text-fg-muted">
            {t('landing.insights.card.body', {
              keep: overlapInsight.keep,
              cancel: overlapInsight.cancel,
            })}
          </p>
        </div>
      </div>
      <ul className="mt-4 grid grid-cols-3 gap-2">
        {overlapInsight.horizons.map((horizon, index) => (
          <li
            key={horizon.months}
            className="ld-a-rise rounded-lg bg-surface-muted p-3"
            style={delay(index, 160, 500)}
          >
            <p className="text-xs text-fg-muted">
              {horizon.months === 1
                ? t('landing.insights.horizonOne')
                : t('landing.insights.horizon', { count: horizon.months })}
            </p>
            <p className="ld-money mt-1 text-base font-bold text-fg sm:text-lg">{horizon.amount}</p>
          </li>
        ))}
      </ul>
      <p className="mt-3 text-xs text-fg-muted">{t('landing.insights.assumption')}</p>
      <p className="ld-a-fade mt-1 text-xs font-medium text-accent" style={delay(0, 0, 1200)}>
        {t('landing.insights.why')}
      </p>
    </div>
  );
}

const dots = Array.from({ length: challenge.total }, (_, index) => index);

function TogetherDemo() {
  const t = useT();
  return (
    <div className="grid gap-3 sm:grid-cols-[minmax(0,6fr)_minmax(0,5fr)] sm:items-start">
      <div className="ld-card ld-card--deep ld-a-pop p-4">
        <div className="flex items-center justify-between gap-3">
          <p className="text-sm font-semibold text-fg">{t('landing.together.challenge')}</p>
          <span className="ld-money whitespace-nowrap text-xs text-fg-muted">
            {t('landing.together.progress', { done: challenge.done, total: challenge.total })}
          </span>
        </div>
        <div className="ld-dots mt-3">
          {dots.map((index) => (
            <span
              key={index}
              className={cx('ld-dot', index < challenge.done && 'ld-dot--done ld-a-pop')}
              style={delay(index, 70, 400)}
            />
          ))}
        </div>
        <span className="ld-chip ld-chip--success ld-a-pop mt-3" style={delay(0, 0, 1500)}>
          <Icon name="check" className="size-3" />
          {t('landing.together.checkIn')}
        </span>
      </div>
      <div className="ld-card ld-a-right p-4" style={delay(0, 0, 400)}>
        <p className="text-sm font-semibold text-fg">{t('landing.together.board')}</p>
        <ul className="mt-3 space-y-3">
          {challenge.board.map((entry, index) => (
            <li key={entry.person} className="text-sm">
              <div className="flex items-center gap-2">
                <span className="ld-avatar">
                  {t(`landing.fig.person.${entry.person}`).charAt(0)}
                </span>
                <span className="min-w-0 flex-1 truncate text-fg">
                  {t(`landing.fig.person.${entry.person}`)}
                </span>
                <span className="ld-money font-semibold text-fg">{entry.percent}</span>
              </div>
              <Meter
                percentBp={entry.percentBp}
                className="ld-meter--sm mt-1.5"
                style={delay(index, 150, 800)}
              />
            </li>
          ))}
        </ul>
        <p className="mt-3 text-xs text-fg-muted">{t('landing.together.percentOnly')}</p>
      </div>
    </div>
  );
}

const chapters: readonly Omit<ChapterProps, 'children'>[] = [
  {
    id: 'track',
    eyebrow: 'landing.track.eyebrow',
    title: 'landing.track.title',
    body: 'landing.track.body',
    summary: 'landing.track.summary',
    screen: 'addExpense',
    tone: 'accent',
  },
  {
    id: 'budgets',
    eyebrow: 'landing.budgets.eyebrow',
    title: 'landing.budgets.title',
    body: 'landing.budgets.body',
    summary: 'landing.budgets.summary',
    screen: 'budget',
    tone: 'warm',
  },
  {
    id: 'plan',
    eyebrow: 'landing.plan.eyebrow',
    title: 'landing.plan.title',
    body: 'landing.plan.body',
    summary: 'landing.plan.summary',
    screen: 'planning',
    tone: 'accent',
  },
  {
    id: 'goals',
    eyebrow: 'landing.goals.eyebrow',
    title: 'landing.goals.title',
    body: 'landing.goals.body',
    summary: 'landing.goals.summary',
    screen: 'goals',
    tone: 'warm',
  },
  {
    id: 'groups',
    eyebrow: 'landing.groups.eyebrow',
    title: 'landing.groups.title',
    body: 'landing.groups.body',
    summary: 'landing.groups.summary',
    screen: 'group',
    tone: 'accent',
  },
  {
    id: 'receipts',
    eyebrow: 'landing.receipts.eyebrow',
    title: 'landing.receipts.title',
    body: 'landing.receipts.body',
    summary: 'landing.receipts.summary',
    screen: 'transactions',
    tone: 'warm',
  },
  {
    id: 'insights',
    eyebrow: 'landing.insights.eyebrow',
    title: 'landing.insights.title',
    body: 'landing.insights.body',
    summary: 'landing.insights.summary',
    screen: 'insightDetail',
    tone: 'accent',
  },
  {
    id: 'together',
    eyebrow: 'landing.together.eyebrow',
    title: 'landing.together.title',
    body: 'landing.together.body',
    summary: 'landing.together.summary',
    screen: 'home',
    tone: 'warm',
  },
];

const demos: Readonly<Record<string, () => ReactNode>> = {
  track: () => <TrackDemo />,
  budgets: () => <BudgetDemo />,
  plan: () => <PlanDemo />,
  goals: () => <GoalDemo />,
  groups: () => <SplitDemo />,
  receipts: () => <ReceiptDemo />,
  insights: () => <InsightDemo />,
  together: () => <TogetherDemo />,
};

const chapterIds = chapters.map((chapter) => chapter.id);
const pinnedScreens = [...new Set(chapters.map((chapter) => chapter.screen))];

/**
 * The phone pinned beside the chapters on wide screens: its screen
 * cross-fades to the chapter in view and the frame tilts in the direction
 * of travel for a moment.
 */
function PinnedPhone() {
  const t = useT();
  const active = useActiveSection(chapterIds);
  const index = Math.max(0, chapterIds.indexOf(active ?? chapterIds[0] ?? ''));
  const previous = useRef(index);
  const [dir, setDir] = useState<'up' | 'down' | null>(null);
  useEffect(() => {
    if (previous.current === index) return;
    setDir(index > previous.current ? 'down' : 'up');
    previous.current = index;
    const timer = window.setTimeout(() => {
      setDir(null);
    }, 700);
    return () => {
      window.clearTimeout(timer);
    };
  }, [index]);
  const screen = chapters[index]?.screen ?? 'home';
  return (
    <div className="ld-pin" data-dir={dir ?? undefined} data-screen={screen}>
      <div className="ld-pin-tilt">
        <PhoneFrame screens={pinnedScreens} active={screen} />
      </div>
      <p className="ld-demo-caption text-center">{t('landing.screens.caption')}</p>
    </div>
  );
}

/** The eight feature chapters flowing past a pinned phone. */
export function Chapters() {
  return (
    <div className="ld-wrap ld-chapters">
      <div className="ld-chapters-flow">
        {chapters.map((chapter, index) => (
          <Chapter key={chapter.id} {...chapter} number={index + 1}>
            {demos[chapter.id]?.()}
          </Chapter>
        ))}
      </div>
      <aside className="ld-chapters-pin">
        <PinnedPhone />
      </aside>
    </div>
  );
}
