import { useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { paths, withQuery } from '@/shared/config/paths';
import { categoryOptions } from '@/shared/finance/options';
import { useCategories } from '@/shared/finance/reference';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useOwnedItems, useRooms } from '../api';
import { ItemCard } from '../components/ItemCard';
import { ThingsNav } from '../components/ThingsNav';
import { filterEmpty, filterLabel, isListFilter, LIST_FILTERS } from '../labels';
import type { OwnedFilter, OwnedListQuery } from '../types';

const tabClasses =
  'inline-flex min-h-11 items-center gap-2 border-b-4 border-transparent px-1 text-sm font-medium whitespace-nowrap text-fg-muted ' +
  'hover:text-fg aria-[current=page]:border-accent aria-[current=page]:font-semibold aria-[current=page]:text-fg';

const SEARCH_MAX = 100;

function ItemList({ query, narrowed }: { query: OwnedListQuery; narrowed: boolean }) {
  const { t } = useI18n();
  const items = useOwnedItems(query);
  if (items.isPending) return <LoadingState label={t('thingsIOwn.list.loading')} />;
  if (items.isError) {
    return hasErrorCode(items.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h3" />
    ) : (
      <ErrorState
        titleAs="h3"
        title={t('thingsIOwn.list.error')}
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
    return (
      <EmptyState
        titleAs="h3"
        icon="package"
        title={narrowed ? t('thingsIOwn.empty.narrowed') : t(filterEmpty[query.filter])}
        description={
          narrowed ? t('thingsIOwn.empty.narrowedBody') : t('thingsIOwn.empty.description')
        }
        action={
          query.filter === 'active' && !narrowed ? (
            <ButtonLink to={paths.thingsIOwnNew}>
              <Icon name="plus" className="size-4" />
              {t('thingsIOwn.add')}
            </ButtonLink>
          ) : undefined
        }
      />
    );
  }
  return (
    <div className="space-y-4">
      <ul
        className="grid gap-4 md:grid-cols-2"
        aria-busy={items.isFetching && !items.isFetchingNextPage}
      >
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
            {t('thingsIOwn.list.more')}
          </Button>
        </div>
      ) : null}
    </div>
  );
}

/**
 * Things I own (spec §5.6): filters Returnable now, Warranty ending in 60
 * days, Service due and Ended, plus room, category and a name, model or
 * serial search. The search text stays on this screen (never in the URL).
 */
export function ThingsIOwnPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('thingsIOwn.title'));
  const [searchParams] = useSearchParams();
  const requested = searchParams.get('filter');
  const filter: OwnedFilter = isListFilter(requested) ? requested : 'active';
  const [room, setRoom] = useState('');
  const [categoryId, setCategoryId] = useState('');
  const [search, setSearch] = useState('');
  const q = useDebouncedValue(search.trim(), 300);
  const rooms = useRooms();
  const categories = useCategories();
  const roomOptions = (rooms.data ?? []).map((name) => ({ value: name, label: name }));
  if (room && !roomOptions.some((option) => option.value === room)) {
    roomOptions.push({ value: room, label: room });
  }
  const query: OwnedListQuery = { filter, room, categoryId, q: q.length >= 2 ? q : '' };
  const narrowed = Boolean(query.room || query.categoryId || query.q);

  return (
    <>
      <PageHeader
        title={t('thingsIOwn.title')}
        description={t('thingsIOwn.description')}
        actions={
          <ButtonLink to={paths.thingsIOwnNew}>
            <Icon name="plus" className="size-4" />
            {t('thingsIOwn.add')}
          </ButtonLink>
        }
      />
      <ThingsNav />
      <section aria-labelledby="things-i-own-items" className="space-y-4">
        <h2 id="things-i-own-items" className="sr-only">
          {t('thingsIOwn.list.heading')}
        </h2>
        <nav
          aria-label={t('thingsIOwn.list.filters')}
          className="overflow-x-auto border-b border-line"
        >
          <ul className="flex gap-6">
            {LIST_FILTERS.map((value) => (
              <li key={value}>
                <Link
                  to={
                    value === 'active'
                      ? paths.thingsIOwn
                      : withQuery(paths.thingsIOwn, { filter: value })
                  }
                  replace
                  aria-current={value === filter ? 'page' : undefined}
                  className={tabClasses}
                >
                  {t(filterLabel[value])}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
        <div className="grid gap-4 md:grid-cols-3">
          <TextField
            label={t('thingsIOwn.list.search')}
            type="search"
            optional
            maxLength={SEARCH_MAX}
            autoComplete="off"
            help={t('thingsIOwn.list.searchHelp')}
            value={search}
            onChange={(event) => {
              setSearch(event.target.value);
            }}
          />
          <Select
            label={t('thingsIOwn.list.room')}
            optional
            placeholder={t('thingsIOwn.list.anyRoom')}
            options={roomOptions}
            value={room}
            onChange={(event) => {
              setRoom(event.target.value);
            }}
          />
          <Select
            label={t('thingsIOwn.list.category')}
            optional
            placeholder={t('thingsIOwn.list.anyCategory')}
            options={categoryOptions(
              categories.data ?? [],
              t,
              formatLocale,
              (category) => category.kind !== 'income',
            )}
            value={categoryId}
            onChange={(event) => {
              setCategoryId(event.target.value);
            }}
          />
        </div>
        <ItemList query={query} narrowed={narrowed} />
      </section>
    </>
  );
}
