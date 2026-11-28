import { useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { paths, shoppingListPath, withQuery } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n, useT } from '@/shared/i18n/I18nContext';
import { useShoppingLists } from '../api';
import { ListFormDialog } from '../components/ListFormDialog';
import { statusIcon, statusLabel, statusTone } from '../labels';
import type { ListFilter, ShoppingList } from '../types';

const tabClasses =
  'inline-flex min-h-11 items-center gap-2 border-b-4 border-transparent px-1 text-sm font-medium whitespace-nowrap text-fg-muted ' +
  'hover:text-fg aria-[current=page]:border-accent aria-[current=page]:font-semibold aria-[current=page]:text-fg';

function isFilter(value: string | null): value is ListFilter {
  return value === 'active' || value === 'done' || value === 'archived';
}

function ListRow({ list }: { list: ShoppingList }) {
  const t = useT();
  const { formatLocale } = useI18n();
  const { totals } = list;
  return (
    <Link
      to={shoppingListPath(list.id)}
      className="block rounded-2xl border border-line bg-surface p-5 shadow-card transition-shadow hover:shadow-raised motion-reduce:transition-none"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 flex-1 basis-48 [overflow-wrap:anywhere]">
          <h2 className="text-base font-semibold text-fg">{list.name}</h2>
          <p className="text-sm text-fg-muted">
            {[
              list.store ? t('shopping.row.store', { store: list.store }) : null,
              list.planned_on
                ? t('shopping.row.planned', {
                    date: formatLocalDate(list.planned_on, formatLocale),
                  })
                : null,
              t('shopping.row.items', { ticked: totals.ticked_count, count: totals.item_count }),
            ]
              .filter(Boolean)
              .join(' · ')}
          </p>
        </div>
        <div className="text-end">
          <MoneyText money={totals.estimated} className="font-bold text-fg tabular-nums" />
          <p className="text-xs text-fg-muted">
            {totals.items_without_estimate > 0
              ? t('shopping.totals.noEstimate', { count: totals.items_without_estimate })
              : t('shopping.totals.estimated')}
          </p>
        </div>
      </div>
      <div className="mt-3 flex flex-wrap gap-2">
        <StatusBadge tone={statusTone[list.status]} icon={statusIcon[list.status]}>
          {statusLabel(t, list.status)}
        </StatusBadge>
        {list.is_usuals ? <StatusBadge icon="repeat">{t('shopping.usuals')}</StatusBadge> : null}
        {list.role === 'member' ? (
          <StatusBadge tone="info" icon="share">
            {t('shopping.sharedBy', { name: list.owner.name })}
          </StatusBadge>
        ) : list.shared ? (
          <StatusBadge tone="info" icon="users">
            {t('shopping.shared')} · {t('shopping.row.people', { count: list.people_count })}
          </StatusBadge>
        ) : null}
      </div>
    </Link>
  );
}

function Lists({ filter, onCreate }: { filter: ListFilter; onCreate: () => void }) {
  const t = useT();
  const lists = useShoppingLists(filter);
  if (lists.isPending) return <LoadingState label={t('shopping.loading')} />;
  if (lists.isError) {
    return (
      <ErrorState
        titleAs="h2"
        title={t('shopping.error')}
        error={lists.error}
        retrying={lists.isFetching}
        onRetry={() => {
          void lists.refetch();
        }}
      />
    );
  }
  if (lists.data.length === 0) {
    return (
      <EmptyState
        titleAs="h2"
        icon="list"
        title={
          filter === 'done'
            ? t('shopping.empty.done')
            : filter === 'archived'
              ? t('shopping.empty.archived')
              : t('shopping.empty.title')
        }
        description={filter === 'active' ? t('shopping.empty.body') : undefined}
        action={
          filter === 'active' ? (
            <Button onClick={onCreate}>
              <Icon name="plus" className="size-4" />
              {t('shopping.new')}
            </Button>
          ) : undefined
        }
      />
    );
  }
  return (
    <ul className="grid gap-4 md:grid-cols-2" aria-busy={lists.isFetching}>
      {lists.data.map((list) => (
        <li key={list.id}>
          <ListRow list={list} />
        </li>
      ))}
    </ul>
  );
}

/** Shopping lists (WAVE4 §4): yours and the ones shared with you, with their estimated totals. */
export function ShoppingListsPage() {
  const t = useT();
  useDocumentTitle(t('shopping.title'));
  const [params] = useSearchParams();
  const requested = params.get('status');
  const filter: ListFilter = isFilter(requested) ? requested : 'active';
  const [creating, setCreating] = useState(false);
  const open = () => {
    setCreating(true);
  };
  return (
    <>
      <PageHeader
        title={t('shopping.title')}
        description={t('shopping.description')}
        actions={
          <Button onClick={open}>
            <Icon name="plus" className="size-4" />
            {t('shopping.new')}
          </Button>
        }
      />
      <nav
        aria-label={t('shopping.tabs.label')}
        className="mb-6 flex flex-wrap gap-x-6 border-b border-line"
      >
        {(['active', 'done', 'archived'] as const).map((tab) => (
          <Link
            key={tab}
            to={withQuery(paths.shopping, { status: tab === 'active' ? undefined : tab })}
            aria-current={tab === filter ? 'page' : undefined}
            className={tabClasses}
          >
            {tab === 'active'
              ? t('shopping.tabs.active')
              : tab === 'done'
                ? t('shopping.tabs.done')
                : t('shopping.tabs.archived')}
          </Link>
        ))}
      </nav>
      <Lists filter={filter} onCreate={open} />
      <p className="mt-6 text-sm text-fg-muted">{t('shopping.neverBalance')}</p>
      <ListFormDialog open={creating} onOpenChange={setCreating} />
    </>
  );
}
