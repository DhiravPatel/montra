import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Dialog } from '@/shared/components/Dialog';
import { Disclosure } from '@/shared/components/Disclosure';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { Skeleton } from '@/shared/components/Skeleton';
import { LoadingState } from '@/shared/components/states';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useToast } from '@/shared/components/toast/ToastContext';
import { thinkTwiceItemPath } from '@/shared/config/paths';
import {
  formatBasisPoints,
  formatLocalDate,
  formatLocalDateRange,
} from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi, useDecision } from '../api';
import { BuyAction } from '../components/BuyAction';
import { ChangeWaitDialog } from '../components/ChangeWaitDialog';
import { Countdown } from '../components/Countdown';
import { GoalPicker } from '../components/GoalPicker';
import { BackLink, ItemLoadProblem } from '../components/ItemLoadProblem';
import { KeptNote } from '../components/KeptNote';
import { PriceChange } from '../components/PriceChange';
import { thinkTwiceErrorMessage } from '../errors';
import { useItemMutation } from '../hooks';
import {
  budgetStatusNote,
  buddyAnswerLabel,
  decisionNotes,
  isOpen,
  paceLabel,
  paceTone,
  statusLook,
  upcomingLabel,
} from '../labels';
import type {
  WishlistBeforeIncome,
  WishlistBudgetCheck,
  WishlistBudgetFigures,
  WishlistDecision,
  WishlistHistory,
  WishlistItem,
} from '../types';

function Figures({ figures }: { figures: WishlistBudgetFigures }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const over = figures.overspent.amount_minor > 0;
  return (
    <div className="space-y-2">
      <p className="text-2xl font-bold tracking-tight text-fg">
        {over
          ? t('thinkTwice.decide.budget.over', { amount: formatMoney(figures.overspent) })
          : t('thinkTwice.decide.budget.left', { amount: formatMoney(figures.remaining) })}
      </p>
      <p className="text-sm text-fg-muted">
        {t('thinkTwice.decide.budget.spentOf', {
          spent: formatMoney(figures.spent),
          limit: formatMoney(figures.limit),
          percent: formatBasisPoints(figures.percent_bp, formatLocale),
        })}
      </p>
      <StatusBadge tone={paceTone[figures.pace]}>{t(paceLabel[figures.pace])}</StatusBadge>
    </div>
  );
}

function BudgetCheckCard({ check }: { check: WishlistBudgetCheck }) {
  const { t, formatLocale } = useI18n();
  const period =
    check.period_start && check.period_end
      ? formatLocalDateRange(check.period_start, check.period_end, formatLocale)
      : null;
  const name = [check.budget_name, check.allocation_name].filter(Boolean).join(' › ');
  return (
    <Card
      title={t('thinkTwice.decide.budget.title')}
      description={
        name
          ? [name, period].filter(Boolean).join(' · ')
          : t('thinkTwice.decide.budget.description')
      }
    >
      <div className="space-y-4">
        {check.status !== 'ok' ? (
          <Alert tone="info">{t(budgetStatusNote[check.status])}</Alert>
        ) : null}
        {check.now || check.after ? (
          <div className="grid gap-4 sm:grid-cols-2">
            {check.now ? (
              <section
                aria-label={t('thinkTwice.decide.budget.now')}
                className="space-y-2 rounded-lg bg-surface-muted p-4"
              >
                <h3 className="text-sm font-medium text-fg-muted">
                  {t('thinkTwice.decide.budget.now')}
                </h3>
                <Figures figures={check.now} />
              </section>
            ) : null}
            {check.after ? (
              <section
                aria-label={t('thinkTwice.decide.budget.after')}
                className="space-y-2 rounded-lg bg-surface-muted p-4"
              >
                <h3 className="text-sm font-medium text-fg-muted">
                  {t('thinkTwice.decide.budget.after')}
                </h3>
                <Figures figures={check.after} />
              </section>
            ) : null}
          </div>
        ) : null}
        {check.budget_pace_now ? (
          <p className="text-sm text-fg-muted">
            {t('thinkTwice.decide.budget.wholePace', { pace: t(paceLabel[check.budget_pace_now]) })}
          </p>
        ) : null}
      </div>
    </Card>
  );
}

function BeforeIncomeCard({ income }: { income: WishlistBeforeIncome }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const nextDate = income.next_income_date
    ? formatLocalDate(income.next_income_date, formatLocale)
    : null;
  let summary;
  if (income.status === 'no_recurring_income') {
    summary = <Alert tone="info">{t('thinkTwice.decide.income.noIncome')}</Alert>;
  } else if (income.totals.length === 0) {
    summary = (
      <p className="text-fg">
        {t('thinkTwice.decide.income.nothingDue', {
          name: income.next_income_name ?? t('thinkTwice.decide.income.income'),
          date: nextDate ?? '',
        })}
      </p>
    );
  } else {
    summary = (
      <ul className="space-y-1">
        {income.totals.map((total) => (
          <li key={total.currency} className="text-fg">
            {t('thinkTwice.decide.income.due', {
              amount: formatMoney(total),
              name: income.next_income_name ?? t('thinkTwice.decide.income.income'),
              date: nextDate ?? '',
            })}
          </li>
        ))}
      </ul>
    );
  }
  return (
    <Card
      title={t('thinkTwice.decide.income.title')}
      description={t('thinkTwice.decide.income.description')}
    >
      <div className="space-y-4">
        {summary}
        {income.items.length > 0 ? (
          <ul className="divide-y divide-line">
            {income.items.map((entry, index) => {
              const kind = upcomingLabel(entry.kind);
              return (
                <li
                  key={`${entry.entity_type}-${entry.entity_id}-${entry.date}-${String(index)}`}
                  className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-3 first:pt-0 last:pb-0"
                >
                  <div className="min-w-0 flex-1">
                    <p className="font-semibold break-words text-fg">{entry.title}</p>
                    <p className="text-sm text-fg-muted">
                      {[formatLocalDate(entry.date, formatLocale), kind ? t(kind) : null]
                        .filter(Boolean)
                        .join(' · ')}
                    </p>
                  </div>
                  {entry.amount ? (
                    <MoneyText money={entry.amount} className="font-semibold text-fg" />
                  ) : (
                    <span className="text-sm text-fg-muted">
                      {t('thinkTwice.decide.income.varies')}
                    </span>
                  )}
                </li>
              );
            })}
          </ul>
        ) : null}
        {income.without_amount > 0 ? (
          <p className="text-sm text-fg-muted">
            {t('thinkTwice.decide.income.withoutAmount', { count: income.without_amount })}
          </p>
        ) : null}
      </div>
    </Card>
  );
}

function HistoryCard({ history }: { history: WishlistHistory }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card title={t('thinkTwice.decide.history.title')}>
      <p className="text-fg">
        {t('thinkTwice.decide.history.regret', {
          regret: history.regret,
          count: history.reviews,
          category: history.category_name,
        })}
      </p>
      <p className="mt-2 text-sm text-fg-muted">
        {t('thinkTwice.decide.history.breakdown', {
          worth: history.worth_it,
          meh: history.meh,
          rate: formatBasisPoints(history.regret_rate_bp, formatLocale),
        })}
      </p>
    </Card>
  );
}

function PriceCard({ decision }: { decision: WishlistDecision }) {
  const { t } = useI18n();
  const buddy = decision.item.buddy;
  return (
    <Card title={t('thinkTwice.decide.price.title')}>
      <Facts>
        <Fact label={t('thinkTwice.detail.priceNow')}>
          <MoneyText money={decision.price_now} className="text-2xl font-bold tracking-tight" />
        </Fact>
        <Fact label={t('thinkTwice.detail.priceAdded')}>
          <MoneyText money={decision.price_added} />
        </Fact>
      </Facts>
      <PriceChange change={decision.price_change} className="mt-3" />
      <div className="mt-4 border-t border-line pt-4">
        <h3 className="text-sm font-medium text-fg-muted">{t('thinkTwice.buddy.title')}</h3>
        {buddy?.status === 'answered' && buddy.answer ? (
          <div className="mt-1 space-y-1">
            <p className="text-fg">
              {t('thinkTwice.buddy.answeredBy', {
                name: buddy.display_name ?? t('thinkTwice.buddy.someone'),
              })}{' '}
              <strong className="font-semibold">{t(buddyAnswerLabel[buddy.answer])}</strong>
            </p>
            {buddy.comment ? <p className="whitespace-pre-line text-fg">{buddy.comment}</p> : null}
          </div>
        ) : (
          <p className="mt-1 text-sm text-fg-muted">
            {buddy
              ? t('thinkTwice.buddy.pending', {
                  name: buddy.display_name ?? t('thinkTwice.buddy.someone'),
                })
              : t('thinkTwice.decide.noBuddy')}
          </p>
        )}
      </div>
    </Card>
  );
}

function SkipDialog({
  item,
  open,
  onOpenChange,
  onSkipped,
}: {
  item: WishlistItem;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSkipped: () => void;
}) {
  const { t } = useI18n();
  const toast = useToast();
  const formatMoney = useFormatMoney();
  const [plan, setPlan] = useState(false);
  const [goalId, setGoalId] = useState('');
  const [error, setError] = useState<string | null>(null);
  const skip = useItemMutation(item.id, (goal: string | null) =>
    thinkTwiceApi.skip(item.id, item.version, goal),
  );
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('thinkTwice.skip.title')}
      description={t('thinkTwice.skip.body', { amount: formatMoney(item.price) })}
      busy={skip.isPending}
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (skip.isPending) return;
          setError(null);
          skip.mutate(plan && goalId ? goalId : null, {
            onSuccess: (updated) => {
              toast.show({
                tone: 'success',
                title: t('thinkTwice.skip.done'),
                description: updated.planned_contribution_id
                  ? t('thinkTwice.plan.done')
                  : undefined,
              });
              onSkipped();
            },
            onError: (failure) => {
              setError(thinkTwiceErrorMessage(failure, t));
            },
          });
        }}
      >
        {error ? (
          <Alert tone="danger" live="assertive">
            {error}
          </Alert>
        ) : null}
        <KeptNote />
        <Checkbox
          label={t('thinkTwice.plan.action')}
          description={t('thinkTwice.plan.plannedOnly')}
          checked={plan}
          onChange={(event) => {
            setPlan(event.target.checked);
          }}
        />
        {plan ? (
          <GoalPicker currency={item.price.currency} value={goalId} onChange={setGoalId} optional />
        ) : null}
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button
            variant="secondary"
            disabled={skip.isPending}
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={skip.isPending}>
            {t('thinkTwice.skip.confirm')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}

function DecisionActions({ item }: { item: WishlistItem }) {
  const { t } = useI18n();
  const navigate = useNavigate();
  const [skipping, setSkipping] = useState(false);
  const [waiting, setWaiting] = useState(false);
  const toItem = () => {
    void navigate(thinkTwiceItemPath(item.id));
  };
  return (
    <Card title={t('thinkTwice.decide.actions.title')}>
      <div className="flex flex-col gap-3 sm:flex-row sm:flex-wrap">
        <BuyAction item={item} label={t('thinkTwice.decide.actions.buy')} onBought={toItem} />
        <Button
          variant="secondary"
          onClick={() => {
            setSkipping(true);
          }}
        >
          <Icon name="x-circle" className="size-4" />
          {t('thinkTwice.decide.actions.skip')}
        </Button>
        <Button
          variant="secondary"
          onClick={() => {
            setWaiting(true);
          }}
        >
          <Icon name="clock" className="size-4" />
          {t('thinkTwice.manage.waitLonger')}
        </Button>
      </div>
      {item.status === 'ready_to_decide' ? (
        <SkipDialog
          key={item.version}
          item={item}
          open={skipping}
          onOpenChange={setSkipping}
          onSkipped={toItem}
        />
      ) : null}
      <ChangeWaitDialog
        item={item}
        open={waiting}
        onOpenChange={setWaiting}
        title={t('thinkTwice.manage.waitLonger')}
      />
    </Card>
  );
}

/** The decision screen (spec §4.5 C): price, buddy, budget, bills before income, history. */
export function ThinkTwiceDecidePage() {
  const { t } = useI18n();
  const { itemId = '' } = useParams();
  useDocumentTitle(t('thinkTwice.decide.documentTitle'));
  const query = useDecision(itemId);

  if (query.isPending) {
    return (
      <>
        <BackLink />
        <LoadingState label={t('thinkTwice.decide.loading')}>
          <div className="space-y-6" aria-hidden="true">
            <Skeleton className="h-9 w-1/2" />
            <Skeleton className="h-40 w-full" />
            <Skeleton className="h-56 w-full" />
          </div>
        </LoadingState>
      </>
    );
  }
  if (query.isError) {
    return (
      <>
        <BackLink />
        <PageHeader title={t('thinkTwice.decide.documentTitle')} />
        <ItemLoadProblem
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }

  const decision = query.data;
  const item = decision.item;
  const notes = decisionNotes(decision, t);
  return (
    <>
      <BackLink to={thinkTwiceItemPath(item.id)} label={item.name} />
      <PageHeader
        title={t('thinkTwice.decide.title', { name: item.name })}
        description={t('thinkTwice.decide.description')}
      />
      {!isOpen(item.status) ? (
        <Alert tone="info" className="mb-6" title={t('thinkTwice.decide.closedTitle')}>
          <p>{t('thinkTwice.decide.closedBody', { status: t(statusLook[item.status].label) })}</p>
          <ButtonLink to={thinkTwiceItemPath(item.id)} size="sm" variant="secondary">
            {t('thinkTwice.edit.backToItem')}
          </ButtonLink>
        </Alert>
      ) : null}
      {item.status === 'waiting' ? (
        <Alert tone="warning" className="mb-6" title={t('thinkTwice.decide.stillWaiting')}>
          <Countdown endsAt={item.wait_ends_at} />
        </Alert>
      ) : null}
      <div className="space-y-6">
        <PriceCard decision={decision} />
        <div className="grid gap-6 lg:grid-cols-2">
          <BudgetCheckCard check={decision.budget_check} />
          <BeforeIncomeCard income={decision.before_income} />
        </div>
        {decision.history ? <HistoryCard history={decision.history} /> : null}
        {isOpen(item.status) ? <DecisionActions item={item} /> : null}
        <Card title={t('thinkTwice.decide.notes.title')}>
          <Disclosure summary={t('thinkTwice.decide.notes.show')}>
            <ul className="list-disc space-y-1 ps-5 text-sm text-fg">
              {notes.map((note) => (
                <li key={note}>{note}</li>
              ))}
            </ul>
          </Disclosure>
        </Card>
      </div>
    </>
  );
}
