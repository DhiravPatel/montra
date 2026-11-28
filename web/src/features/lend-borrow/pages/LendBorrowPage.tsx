import { Link, useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { iouPath, paths, withQuery } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { useIous, useItemLoans, useLendBorrowSummary } from '../api';
import { NewMenu } from '../components/NewMenu';
import { usePersonName } from '../usePersonName';
import { IouRow, ItemRow, OverdueChip } from '../components/Rows';
import { TotalsGrid } from '../components/Totals';

const TABS = ['money', 'things', 'settled'] as const;
type Tab = (typeof TABS)[number];

const tabLabel: Readonly<Record<Tab, MessageKey>> = {
  money: 'lendBorrow.tab.money',
  things: 'lendBorrow.tab.things',
  settled: 'lendBorrow.tab.settled',
};

function isTab(value: string | null): value is Tab {
  return value !== null && (TABS as readonly string[]).includes(value);
}

const tabClasses =
  'inline-flex min-h-11 shrink-0 items-center gap-2 rounded-full border-2 border-transparent px-4 text-sm font-medium whitespace-nowrap text-fg-muted ' +
  'transition-colors hover:bg-surface-muted hover:text-fg motion-reduce:transition-none ' +
  'aria-[current=page]:border-accent aria-[current=page]:bg-accent-soft aria-[current=page]:font-bold aria-[current=page]:text-fg';

// A list of records sits on the page canvas as one white card.
const listCardClasses =
  'divide-y divide-line rounded-2xl border border-line bg-surface p-5 shadow-card sm:p-6';

/** Owed to me / I owe per currency, the next promise date and what waits for you. */
function SummaryCard() {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  const summary = useLendBorrowSummary();
  let content;
  if (summary.isPending) {
    content = (
      <LoadingState label={t('lendBorrow.summary.loading')}>
        <Skeleton className="h-24 w-full" aria-hidden="true" />
      </LoadingState>
    );
  } else if (summary.isError) {
    content = hasErrorCode(summary.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h3" />
    ) : (
      <ErrorState
        titleAs="h3"
        title={t('lendBorrow.summary.error')}
        error={summary.error}
        retrying={summary.isFetching}
        onRetry={() => {
          void summary.refetch();
        }}
      />
    );
  } else {
    const data = summary.data;
    const next = data.next_promise;
    content = (
      <div className="space-y-4">
        {data.totals.length === 0 ? (
          <p className="text-fg-muted">{t('lendBorrow.summary.nothingOpen')}</p>
        ) : (
          <TotalsGrid totals={data.totals} />
        )}
        <ul className="space-y-2 text-sm text-fg">
          {next ? (
            <li className="flex flex-wrap items-center gap-2">
              <Icon name="calendar" className="size-4 text-fg-muted" />
              <Link to={iouPath(next.iou_id)} className="underline-offset-4 hover:underline">
                {t(
                  next.my_role === 'lender'
                    ? 'lendBorrow.summary.nextPromiseLender'
                    : 'lendBorrow.summary.nextPromiseBorrower',
                  {
                    name: name(next.person),
                    date: formatLocalDate(next.date, formatLocale),
                  },
                )}
              </Link>
              <MoneyText money={next.remaining} className="font-bold" />
              {next.overdue ? <OverdueChip /> : null}
            </li>
          ) : null}
          {data.waiting_for_me > 0 ? (
            <li className="flex items-center gap-2">
              <Icon name="bell" className="size-4 text-fg-muted" />
              {t('lendBorrow.summary.waiting', { count: data.waiting_for_me })}
            </li>
          ) : null}
          {data.items_lent_out + data.items_borrowed > 0 ? (
            <li className="flex items-center gap-2">
              <Icon name="shopping-bag" className="size-4 text-fg-muted" />
              {t('lendBorrow.summary.items', {
                lent: data.items_lent_out,
                borrowed: data.items_borrowed,
              })}
              {data.items_overdue > 0
                ? ` · ${t('lendBorrow.summary.itemsOverdue', { count: data.items_overdue })}`
                : ''}
            </li>
          ) : null}
        </ul>
      </div>
    );
  }
  return (
    <Card
      title={t('lendBorrow.summary.title')}
      description={t('lendBorrow.recordedNotGuaranteed')}
      className="mb-6"
    >
      {content}
    </Card>
  );
}

function ListError({
  error,
  retrying,
  onRetry,
}: {
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
}) {
  const { t } = useI18n();
  return hasErrorCode(error, 'FORBIDDEN') ? (
    <PermissionDenied titleAs="h3" />
  ) : (
    <ErrorState
      titleAs="h3"
      title={t('lendBorrow.list.error')}
      error={error}
      retrying={retrying}
      onRetry={onRetry}
    />
  );
}

function MoneyList() {
  const { t } = useI18n();
  const ious = useIous('money');
  if (ious.isPending) return <LoadingState label={t('lendBorrow.list.loading')} />;
  if (ious.isError) {
    return (
      <ListError
        error={ious.error}
        retrying={ious.isFetching}
        onRetry={() => {
          void ious.refetch();
        }}
      />
    );
  }
  if (ious.data.length === 0) {
    return (
      <EmptyState
        titleAs="h3"
        icon="handshake"
        title={t('lendBorrow.list.emptyMoney')}
        description={t('lendBorrow.list.emptyMoneyBody')}
        action={<NewMenu />}
      />
    );
  }
  return (
    <ul className={listCardClasses}>
      {ious.data.map((iou) => (
        <IouRow key={iou.id} iou={iou} />
      ))}
    </ul>
  );
}

function ThingsList() {
  const { t } = useI18n();
  const items = useItemLoans('open');
  if (items.isPending) return <LoadingState label={t('lendBorrow.list.loading')} />;
  if (items.isError) {
    return (
      <ListError
        error={items.error}
        retrying={items.isFetching}
        onRetry={() => {
          void items.refetch();
        }}
      />
    );
  }
  if (items.data.length === 0) {
    return (
      <EmptyState
        titleAs="h3"
        icon="shopping-bag"
        title={t('lendBorrow.list.emptyThings')}
        description={t('lendBorrow.list.emptyThingsBody')}
        action={<NewMenu />}
      />
    );
  }
  return (
    <ul className={listCardClasses}>
      {items.data.map((item) => (
        <ItemRow key={item.id} item={item} />
      ))}
    </ul>
  );
}

function SettledList() {
  const { t } = useI18n();
  const ious = useIous('settled');
  const items = useItemLoans('closed');
  if (ious.isPending || items.isPending) {
    return <LoadingState label={t('lendBorrow.list.loading')} />;
  }
  if (ious.isError || items.isError) {
    return (
      <ListError
        error={ious.error ?? items.error}
        retrying={ious.isFetching || items.isFetching}
        onRetry={() => {
          void ious.refetch();
          void items.refetch();
        }}
      />
    );
  }
  if (ious.data.length === 0 && items.data.length === 0) {
    return (
      <EmptyState
        titleAs="h3"
        icon="check-circle"
        title={t('lendBorrow.list.emptySettled')}
        description={t('lendBorrow.list.emptySettledBody')}
      />
    );
  }
  return (
    <div className="space-y-6">
      {ious.data.length > 0 ? (
        <section aria-labelledby="lend-borrow-settled-money" className="space-y-3">
          <h3 id="lend-borrow-settled-money" className="text-lg font-bold tracking-tight text-fg">
            {t('lendBorrow.tab.money')}
          </h3>
          <ul className={listCardClasses}>
            {ious.data.map((iou) => (
              <IouRow key={iou.id} iou={iou} />
            ))}
          </ul>
        </section>
      ) : null}
      {items.data.length > 0 ? (
        <section aria-labelledby="lend-borrow-settled-things" className="space-y-3">
          <h3 id="lend-borrow-settled-things" className="text-lg font-bold tracking-tight text-fg">
            {t('lendBorrow.tab.things')}
          </h3>
          <ul className={listCardClasses}>
            {items.data.map((item) => (
              <ItemRow key={item.id} item={item} />
            ))}
          </ul>
        </section>
      ) : null}
    </div>
  );
}

/** Lend & Borrow home (spec §2.5): totals per currency and tabs Money, Things and Settled. */
export function LendBorrowPage() {
  const { t } = useI18n();
  useDocumentTitle(t('lendBorrow.title'));
  const [searchParams] = useSearchParams();
  const requested = searchParams.get('tab');
  const tab: Tab = isTab(requested) ? requested : 'money';

  return (
    <>
      <PageHeader
        title={t('lendBorrow.title')}
        description={t('lendBorrow.description')}
        actions={<NewMenu />}
      />
      <SummaryCard />
      <section aria-labelledby="lend-borrow-records" className="space-y-4">
        <h2 id="lend-borrow-records" className="sr-only">
          {t('lendBorrow.list.heading')}
        </h2>
        <nav aria-label={t('lendBorrow.list.tabs')} className="-mx-1 overflow-x-auto px-1 py-1">
          <ul className="flex gap-1.5">
            {TABS.map((value) => (
              <li key={value}>
                <Link
                  to={
                    value === 'money'
                      ? paths.lendBorrow
                      : withQuery(paths.lendBorrow, { tab: value })
                  }
                  replace
                  aria-current={value === tab ? 'page' : undefined}
                  className={tabClasses}
                >
                  {t(tabLabel[value])}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
        {tab === 'money' ? <MoneyList /> : tab === 'things' ? <ThingsList /> : <SettledList />}
      </section>
    </>
  );
}
