import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { invalidateFinance } from '@/shared/finance/keys';
import { formatBasisPoints } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { thinkTwiceApi, useThinkTwiceStats } from '../api';
import { KeptNote } from '../components/KeptNote';
import { ThinkTwiceNav } from '../components/ThinkTwiceNav';
import { thinkTwiceErrorMessage } from '../errors';
import { thinkTwiceKeys } from '../keys';
import type { WishlistCategoryRegret, WishlistStats } from '../types';
import { formatWaitHours } from '../wait';

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="space-y-1 rounded-lg bg-surface-muted p-4">
      <dt className="text-sm font-medium text-fg-muted">{label}</dt>
      <dd className="text-2xl font-bold tracking-tight text-fg">{value}</dd>
    </div>
  );
}

function KeptCard({ stats }: { stats: WishlistStats }) {
  const { t } = useI18n();
  return (
    <Card title={t('thinkTwice.stats.keptTitle')} description={<KeptNote className="text-sm" />}>
      {stats.kept.length === 0 ? (
        <p className="text-fg-muted">{t('thinkTwice.stats.keptEmpty')}</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[32rem] text-start text-sm">
            <caption className="sr-only">{t('thinkTwice.stats.keptCaption')}</caption>
            <thead>
              <tr className="border-b border-line text-fg-muted">
                <th scope="col" className="py-2 pe-4 text-start font-medium">
                  {t('thinkTwice.stats.currency')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium">
                  {t('thinkTwice.stats.thisMonth')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium">
                  {t('thinkTwice.stats.thisYear')}
                </th>
                <th scope="col" className="py-2 pe-4 text-end font-medium">
                  {t('thinkTwice.stats.allTime')}
                </th>
                <th scope="col" className="py-2 text-end font-medium">
                  {t('thinkTwice.stats.items')}
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {stats.kept.map((kept) => (
                <tr key={kept.currency}>
                  <th scope="row" className="py-3 pe-4 text-start font-semibold text-fg">
                    {kept.currency}
                  </th>
                  <td className="py-3 pe-4 text-end">
                    <MoneyText money={kept.this_month} />
                  </td>
                  <td className="py-3 pe-4 text-end">
                    <MoneyText money={kept.this_year} />
                  </td>
                  <td className="py-3 pe-4 text-end font-semibold">
                    <MoneyText money={kept.all_time} />
                  </td>
                  <td className="py-3 text-end">{kept.items}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}

function DecisionsCard({ stats }: { stats: WishlistStats }) {
  const { t, formatLocale } = useI18n();
  const count = (value: number) => new Intl.NumberFormat(formatLocale).format(value);
  return (
    <Card title={t('thinkTwice.stats.decisionsTitle')}>
      <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <Stat label={t('thinkTwice.stats.waiting')} value={count(stats.waiting)} />
        <Stat label={t('thinkTwice.stats.ready')} value={count(stats.ready_to_decide)} />
        <Stat label={t('thinkTwice.stats.bought')} value={count(stats.bought)} />
        <Stat label={t('thinkTwice.stats.skipped')} value={count(stats.skipped)} />
        <Stat label={t('thinkTwice.stats.impulse')} value={count(stats.impulse)} />
        <Stat
          label={t('thinkTwice.stats.averageWait')}
          value={
            stats.average_wait_hours !== undefined
              ? formatWaitHours(t, stats.average_wait_hours)
              : t('thinkTwice.stats.notYet')
          }
        />
      </dl>
      <p className="mt-4 text-sm text-fg">
        {stats.decided > 0
          ? t('thinkTwice.stats.priceDropped', {
              count: stats.price_dropped,
              decided: stats.decided,
              percent: formatBasisPoints(stats.price_dropped_bp, formatLocale),
            })
          : t('thinkTwice.stats.noDecisions')}
      </p>
    </Card>
  );
}

function LongerWaitButton({ category }: { category: WishlistCategoryRegret }) {
  const { t } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const apply = useMutation({
    mutationFn: () =>
      thinkTwiceApi.setCategoryWait(category.category_id ?? '', {
        min_wait_hours: category.suggested_min_wait_hours ?? 0,
        source: 'regret_suggestion',
      }),
    onSuccess: (settings) => {
      queryClient.setQueryData(thinkTwiceKeys.settings(), settings);
      void invalidateFinance(queryClient);
    },
  });
  if (!category.category_id || !category.suggested_min_wait_hours) return null;
  const name = category.category_name ?? '';
  const wait = formatWaitHours(t, category.suggested_min_wait_hours);
  return (
    <div className="space-y-2">
      <p className="text-sm text-fg-muted">
        {t('thinkTwice.stats.suggestion', { category: name, wait })}
      </p>
      <Button
        variant="secondary"
        size="sm"
        loading={apply.isPending}
        onClick={() => {
          if (apply.isPending) return;
          setError(null);
          apply.mutate(undefined, {
            onSuccess: () => {
              toast.show({
                tone: 'success',
                title: t('thinkTwice.stats.longerDone', { category: name, wait }),
              });
            },
            onError: (failure) => {
              setError(thinkTwiceErrorMessage(failure, t));
            },
          });
        }}
      >
        {t('thinkTwice.stats.longer', { category: name })}
      </Button>
      {error ? (
        <p role="alert" className="text-sm text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}

function RegretCard({ stats }: { stats: WishlistStats }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card
      title={t('thinkTwice.stats.regretTitle')}
      description={t('thinkTwice.stats.regretDescription')}
    >
      {stats.categories.length === 0 ? (
        <p className="text-fg-muted">{t('thinkTwice.stats.regretEmpty')}</p>
      ) : (
        <ul className="divide-y divide-line">
          {stats.categories.map((category) => (
            <li
              key={category.category_id ?? 'none'}
              className="space-y-2 py-4 first:pt-0 last:pb-0"
            >
              <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                <h3 className="font-semibold text-fg">
                  {category.category_name ?? t('thinkTwice.stats.noCategory')}
                </h3>
                <span className="text-sm font-medium text-fg">
                  {t('thinkTwice.stats.regretRate', {
                    percent: formatBasisPoints(category.regret_rate_bp, formatLocale),
                  })}
                </span>
              </div>
              <p className="text-sm text-fg-muted">
                {t('thinkTwice.stats.answers', {
                  count: category.reviews,
                  worth: category.worth_it,
                  meh: category.meh,
                  regret: category.regret,
                })}
              </p>
              {category.current_min_wait_hours ? (
                <p className="text-sm text-fg-muted">
                  {t('thinkTwice.stats.currentMin', {
                    wait: formatWaitHours(t, category.current_min_wait_hours),
                  })}
                </p>
              ) : null}
              <LongerWaitButton category={category} />
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

/** Kept per currency, buy/skip/impulse counts, average wait and regret by category (spec §4.5 E). */
export function ThinkTwiceStatsPage() {
  const { t } = useI18n();
  useDocumentTitle(t('thinkTwice.stats.title'));
  const stats = useThinkTwiceStats();

  let content;
  if (stats.isPending) {
    content = <LoadingState label={t('thinkTwice.stats.loading')} />;
  } else if (stats.isError) {
    content = hasErrorCode(stats.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('thinkTwice.stats.error')}
        error={stats.error}
        retrying={stats.isFetching}
        onRetry={() => {
          void stats.refetch();
        }}
      />
    );
  } else if (
    stats.data.decided === 0 &&
    stats.data.waiting === 0 &&
    stats.data.ready_to_decide === 0
  ) {
    content = (
      <EmptyState
        titleAs="h2"
        icon="bar-chart"
        title={t('thinkTwice.stats.emptyTitle')}
        description={t('thinkTwice.stats.emptyBody')}
      />
    );
  } else {
    content = (
      <div className="space-y-6">
        <KeptCard stats={stats.data} />
        <DecisionsCard stats={stats.data} />
        <RegretCard stats={stats.data} />
      </div>
    );
  }

  return (
    <>
      <PageHeader
        title={t('thinkTwice.stats.title')}
        description={t('thinkTwice.stats.description')}
      />
      <ThinkTwiceNav />
      {content}
    </>
  );
}
