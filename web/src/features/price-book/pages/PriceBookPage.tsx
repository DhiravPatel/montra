import { useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { paths, withQuery } from '@/shared/config/paths';
import { useDebouncedValue } from '@/shared/hooks/useDebouncedValue';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useProducts } from '../api';
import { PriceBookNav } from '../components/PriceBookNav';
import { ProductCard } from '../components/ProductCard';
import { isStatusFilter, STATUS_FILTERS, statusFilterLabel } from '../labels';
import type { ProductListQuery, TrackedProduct } from '../types';

const tabClasses =
  'inline-flex min-h-11 items-center gap-2 border-b-4 border-transparent px-1 text-sm font-medium whitespace-nowrap text-fg-muted ' +
  'hover:text-fg aria-[current=page]:border-accent aria-[current=page]:font-semibold aria-[current=page]:text-fg';

const SEARCH_MAX = 100;

interface ProductGroup {
  key: string;
  name: string | null;
  products: TrackedProduct[];
}

/** Products by group, in the server's order (group, then name); ungrouped ones last. */
function groupProducts(products: readonly TrackedProduct[]): ProductGroup[] {
  const groups = new Map<string, ProductGroup>();
  for (const product of products) {
    const name = product.group?.trim() ? product.group.trim() : null;
    const key = name ? name.toLocaleLowerCase() : '';
    let group = groups.get(key);
    if (!group) {
      group = { key, name, products: [] };
      groups.set(key, group);
    }
    group.products.push(product);
  }
  const list = [...groups.values()];
  return [...list.filter((group) => group.name), ...list.filter((group) => !group.name)];
}

function ProductList({ query, narrowed }: { query: ProductListQuery; narrowed: boolean }) {
  const t = useT();
  const products = useProducts(query);
  if (products.isPending) return <LoadingState label={t('priceBook.list.loading')} />;
  if (products.isError) {
    return hasErrorCode(products.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h3" />
    ) : (
      <ErrorState
        titleAs="h3"
        title={t('priceBook.list.error')}
        error={products.error}
        retrying={products.isFetching}
        onRetry={() => {
          void products.refetch();
        }}
      />
    );
  }
  if (products.data.length === 0) {
    const first = query.status === 'active' && !narrowed;
    return (
      <EmptyState
        titleAs="h3"
        icon="tag"
        title={
          narrowed
            ? t('priceBook.empty.narrowed')
            : query.status === 'archived'
              ? t('priceBook.empty.archived')
              : t('priceBook.empty.title')
        }
        description={
          narrowed ? t('priceBook.empty.narrowedBody') : t('priceBook.empty.description')
        }
        action={
          first ? (
            <ButtonLink to={paths.priceBookNew}>
              <Icon name="plus" className="size-4" />
              {t('priceBook.add')}
            </ButtonLink>
          ) : undefined
        }
      />
    );
  }
  const groups = groupProducts(products.data);
  return (
    <div className="space-y-8" aria-busy={products.isFetching}>
      {groups.map((group) => {
        const headingId = `price-book-group-${group.key || 'other'}`.replace(/[^\w-]/g, '-');
        return (
          <section key={group.key} aria-labelledby={headingId} className="space-y-3">
            <h3 id={headingId} className="text-base font-semibold text-fg">
              {group.name ?? t('priceBook.list.noGroup')}{' '}
              <span className="text-sm font-normal text-fg-muted">
                {t('priceBook.list.groupCount', { count: group.products.length })}
              </span>
            </h3>
            <ul className="grid gap-4 md:grid-cols-2">
              {group.products.map((product) => (
                <li key={product.id}>
                  <ProductCard product={product} />
                </li>
              ))}
            </ul>
          </section>
        );
      })}
    </div>
  );
}

/**
 * My Price Book (spec §6.4): tracked products by group with their latest
 * per-unit price, the 12-month change chip and their flags; active or
 * archived, fuel or not, and a name or group search that stays on this
 * screen (never in the URL).
 */
export function PriceBookPage() {
  const t = useT();
  useDocumentTitle(t('priceBook.title'));
  const [searchParams] = useSearchParams();
  const requested = searchParams.get('status');
  const status = isStatusFilter(requested) ? requested : 'active';
  const [fuel, setFuel] = useState<ProductListQuery['fuel']>('');
  const [search, setSearch] = useState('');
  const q = useDebouncedValue(search.trim(), 300);
  const query: ProductListQuery = { status, fuel, q };
  const narrowed = Boolean(query.fuel || query.q);

  return (
    <>
      <PageHeader
        title={t('priceBook.title')}
        description={t('priceBook.description')}
        actions={
          <ButtonLink to={paths.priceBookNew}>
            <Icon name="plus" className="size-4" />
            {t('priceBook.add')}
          </ButtonLink>
        }
      />
      <PriceBookNav />
      <section aria-labelledby="price-book-products" className="space-y-4">
        <h2 id="price-book-products" className="sr-only">
          {t('priceBook.list.heading')}
        </h2>
        <nav
          aria-label={t('priceBook.list.filters')}
          className="overflow-x-auto border-b border-line"
        >
          <ul className="flex gap-6">
            {STATUS_FILTERS.map((value) => (
              <li key={value}>
                <Link
                  to={
                    value === 'active'
                      ? paths.priceBook
                      : withQuery(paths.priceBook, { status: value })
                  }
                  replace
                  aria-current={value === status ? 'page' : undefined}
                  className={tabClasses}
                >
                  {t(statusFilterLabel[value])}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
        <div className="grid gap-4 md:grid-cols-2">
          <TextField
            label={t('priceBook.list.search')}
            type="search"
            optional
            maxLength={SEARCH_MAX}
            autoComplete="off"
            value={search}
            onChange={(event) => {
              setSearch(event.target.value);
            }}
          />
          <Select
            label={t('priceBook.list.fuel')}
            optional
            options={[
              { value: '', label: t('priceBook.list.fuelAny') },
              { value: 'true', label: t('priceBook.list.fuelOnly') },
              { value: 'false', label: t('priceBook.list.fuelNone') },
            ]}
            value={fuel}
            onChange={(event) => {
              const value = event.target.value;
              setFuel(value === 'true' || value === 'false' ? value : '');
            }}
          />
        </div>
        <ProductList query={query} narrowed={narrowed} />
      </section>
    </>
  );
}
