import { Link, useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { TextLink } from '@/shared/components/TextLink';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths, withQuery } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useItems, useThinkTwiceSummary } from '../api';
import { ItemCard } from '../components/ItemCard';
import { KeptNote } from '../components/KeptNote';
import { ThinkTwiceNav } from '../components/ThinkTwiceNav';
import { isListTab, LIST_TABS, type ListTab, tabEmpty, tabLabel } from '../labels';

const tabClasses =
  'inline-flex min-h-11 items-center gap-2 border-b-4 border-transparent px-1 text-sm font-medium whitespace-nowrap text-fg-muted ' +
  'hover:text-fg aria-[current=page]:border-accent aria-[current=page]:font-semibold aria-[current=page]:text-fg';

/** Ready to decide, waiting and kept this month (per currency, never added together). */
function SummaryCard() {
  const t = useT();
  const summary = useThinkTwiceSummary();
  if (summary.isPending || summary.isError) return null;
  const data = summary.data;
  return (
    <Card title={t('thinkTwice.summary.title')} className="mb-6">
      <dl className="grid gap-4 sm:grid-cols-3">
        <div className="space-y-1 rounded-lg bg-surface-muted p-4">
          <dt className="text-sm font-medium text-fg-muted">{t('thinkTwice.summary.ready')}</dt>
          <dd className="text-2xl font-bold tracking-tight text-fg">{data.ready_to_decide}</dd>
        </div>
        <div className="space-y-1 rounded-lg bg-surface-muted p-4">
          <dt className="text-sm font-medium text-fg-muted">{t('thinkTwice.summary.waiting')}</dt>
          <dd className="text-2xl font-bold tracking-tight text-fg">{data.waiting}</dd>
        </div>
        <div className="space-y-1 rounded-lg bg-surface-muted p-4">
          <dt className="text-sm font-medium text-fg-muted">
            {t('thinkTwice.summary.keptThisMonth')}
          </dt>
          <dd className="text-fg">
            {data.kept_this_month.length === 0 ? (
              <span className="text-2xl font-bold tracking-tight">
                {t('thinkTwice.summary.keptNone')}
              </span>
            ) : (
              <ul className="space-y-1">
                {data.kept_this_month.map((kept) => (
                  <li key={kept.currency}>
                    <MoneyText money={kept} className="text-2xl font-bold tracking-tight" />
                  </li>
                ))}
              </ul>
            )}
          </dd>
        </div>
      </dl>
      {data.possible_purchases > 0 ? (
        <p className="mt-4 text-sm">
          <TextLink to={withQuery(paths.thinkTwice, { tab: 'bought' })}>
            <Icon name="search" className="me-1 inline size-4" />
            {t('thinkTwice.summary.possiblePurchases', { count: data.possible_purchases })}
          </TextLink>
        </p>
      ) : null}
      <KeptNote className="mt-4 text-sm text-fg-muted" />
    </Card>
  );
}

function ItemList({ tab }: { tab: ListTab }) {
  const t = useT();
  const items = useItems(tab);
  if (items.isPending) return <LoadingState label={t('thinkTwice.list.loading')} />;
  if (items.isError) {
    return hasErrorCode(items.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h3" />
    ) : (
      <ErrorState
        titleAs="h3"
        title={t('thinkTwice.list.error')}
        error={items.error}
        retrying={items.isFetching}
        onRetry={() => {
          void items.refetch();
        }}
      />
    );
  }
  const all = items.data.pages.flatMap((page) => page.items);
  if (all.length === 0) {
    const empty = tabEmpty[tab];
    return (
      <EmptyState
        titleAs="h3"
        icon="shopping-bag"
        title={t(empty.title)}
        description={t(empty.body)}
        action={
          tab === 'waiting' ? (
            <ButtonLink to={paths.thinkTwiceNew}>
              <Icon name="plus" className="size-4" />
              {t('thinkTwice.add')}
            </ButtonLink>
          ) : undefined
        }
      />
    );
  }
  return (
    <div className="space-y-4">
      <ul className="grid gap-4 md:grid-cols-2">
        {all.map((item) => (
          <li key={item.id}>
            <ItemCard item={item} />
          </li>
        ))}
      </ul>
      {items.hasNextPage ? (
        <div className="flex justify-center">
          <Button
            variant="secondary"
            loading={items.isFetchingNextPage}
            onClick={() => {
              void items.fetchNextPage();
            }}
          >
            {t('thinkTwice.list.more')}
          </Button>
        </div>
      ) : null}
    </div>
  );
}

/** Think Twice list: tabs Waiting, Decide, Bought and Skipped (spec §4.7). */
export function ThinkTwicePage() {
  const t = useT();
  useDocumentTitle(t('thinkTwice.title'));
  const [searchParams] = useSearchParams();
  const requested = searchParams.get('tab');
  const tab: ListTab = isListTab(requested) ? requested : 'waiting';

  return (
    <>
      <PageHeader
        title={t('thinkTwice.title')}
        description={t('thinkTwice.description')}
        actions={
          <ButtonLink to={paths.thinkTwiceNew}>
            <Icon name="plus" className="size-4" />
            {t('thinkTwice.add')}
          </ButtonLink>
        }
      />
      <ThinkTwiceNav />
      <SummaryCard />
      <section aria-labelledby="think-twice-items" className="space-y-4">
        <h2 id="think-twice-items" className="sr-only">
          {t('thinkTwice.list.heading')}
        </h2>
        <nav
          aria-label={t('thinkTwice.list.tabs')}
          className="overflow-x-auto border-b border-line"
        >
          <ul className="flex gap-6">
            {LIST_TABS.map((value) => (
              <li key={value}>
                <Link
                  to={
                    value === 'waiting'
                      ? paths.thinkTwice
                      : withQuery(paths.thinkTwice, { tab: value })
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
        <ItemList key={tab} tab={tab} />
      </section>
    </>
  );
}
