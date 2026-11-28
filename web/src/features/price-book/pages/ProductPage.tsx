import { useState } from 'react';
import { useParams, useSearchParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { priceBookProductEditPath, priceBookVehiclePath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { priceBookApi, useProduct } from '../api';
import { AddPriceDialog } from '../components/AddPriceDialog';
import { ExactPrice } from '../components/ExactPrice';
import { FuelFillDialog } from '../components/FuelFillDialog';
import { BackLink, LoadProblem } from '../components/LoadProblem';
import { PointsTable } from '../components/PointsTable';
import { PriceChart } from '../components/PriceChart';
import { ChangesCard, CheapestCard, PackChangesCard, RulesCard } from '../components/ProductCards';
import { ProductFlags } from '../components/ProductFlags';
import { usePriceFormat } from '../format';
import { useProductAction } from '../hooks';
import { kindLabel } from '../labels';
import { takesFillsOnly } from '../pointForm';
import type { TrackedProductDetail } from '../types';

function DetailSkeleton() {
  const t = useT();
  return (
    <LoadingState label={t('priceBook.detail.loading')}>
      <div className="space-y-6" aria-hidden="true">
        <Skeleton className="h-9 w-1/2" />
        <Skeleton className="h-56 w-full" />
        <Skeleton className="h-40 w-full" />
      </div>
    </LoadingState>
  );
}

/** One chart per currency: prices in different currencies are never mixed. */
function ChartCard({ product }: { product: TrackedProductDetail }) {
  const t = useT();
  const currencies = [...new Set(product.series.map((series) => series.currency))];
  return (
    <Card title={t('priceBook.chart.title')}>
      {currencies.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('priceBook.chart.empty')}</p>
      ) : (
        <div className="space-y-8">
          {currencies.map((currency) => (
            <PriceChart
              key={currency}
              currency={currency}
              unit={product.unit}
              series={product.series.filter((series) => series.currency === currency)}
            />
          ))}
        </div>
      )}
    </Card>
  );
}

function ManageCard({ product }: { product: TrackedProductDetail }) {
  const t = useT();
  const [confirm, setConfirm] = useState(false);
  const archive = useProductAction(
    product.id,
    () => priceBookApi.archive(product.id, product.version),
    'priceBook.manage.archived',
    () => {
      setConfirm(false);
    },
  );
  const restore = useProductAction(
    product.id,
    () => priceBookApi.restore(product.id, product.version),
    'priceBook.manage.restored',
  );
  return (
    <Card title={t('priceBook.manage.title')}>
      {product.archived ? (
        <div className="space-y-2">
          {restore.error ? (
            <p role="alert" className="text-sm text-danger">
              {restore.error}
            </p>
          ) : null}
          <Button
            variant="secondary"
            loading={restore.pending}
            onClick={() => {
              restore.run(undefined);
            }}
          >
            <Icon name="archive-restore" className="size-4" />
            {t('priceBook.manage.restore')}
          </Button>
          <p className="text-sm text-fg-muted">{t('priceBook.manage.restoreHelp')}</p>
        </div>
      ) : (
        <div className="space-y-2">
          <Button
            variant="secondary"
            onClick={() => {
              archive.reset();
              setConfirm(true);
            }}
          >
            <Icon name="archive" className="size-4" />
            {t('priceBook.manage.archive')}
          </Button>
          <p className="text-sm text-fg-muted">{t('priceBook.manage.archiveHelp')}</p>
        </div>
      )}
      <ConfirmDialog
        open={confirm}
        onOpenChange={setConfirm}
        title={t('priceBook.manage.archiveTitle')}
        description={t('priceBook.manage.archiveBody')}
        confirmLabel={t('priceBook.manage.archive')}
        pending={archive.pending}
        error={archive.error}
        onConfirm={() => {
          archive.run(undefined);
        }}
      />
    </Card>
  );
}

/**
 * A tracked product (spec §6.4): the per-unit price chart (a line per
 * store, price checks hollow), every price with how its per-unit price is
 * computed and its usual-price hint, the 12-month change per currency, the
 * cheapest store in 90 days, pack-size changes, fuel fill-ups and archive.
 * `?fill=1` (IDs only: a receipt's fuel line) opens the fill-up form of fuel
 * linked to a vehicle. Anyone else's product answers 404 and shows "not
 * found".
 */
export function ProductPage() {
  const t = useT();
  const format = usePriceFormat();
  const { productId = '' } = useParams();
  // The title never carries the product's name (personal data).
  useDocumentTitle(t('priceBook.detail.documentTitle'));
  const query = useProduct(productId);
  const [searchParams, setSearchParams] = useSearchParams();
  const [adding, setAdding] = useState(false);
  const [filling, setFillingState] = useState(() => searchParams.get('fill') === '1');
  const setFilling = (open: boolean) => {
    setFillingState(open);
    // Closing the form drops ?fill=1, so going back or reloading doesn't reopen it.
    if (!open && searchParams.has('fill')) {
      setSearchParams(
        (current) => {
          const next = new URLSearchParams(current);
          next.delete('fill');
          return next;
        },
        { replace: true },
      );
    }
  };

  if (query.isPending) {
    return (
      <>
        <BackLink />
        <DetailSkeleton />
      </>
    );
  }
  if (query.isError) {
    return (
      <>
        <BackLink />
        <PageHeader title={t('priceBook.detail.documentTitle')} />
        <LoadProblem
          error={query.error}
          title={t('priceBook.detail.error')}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }

  const product = query.data;
  const editable = !product.archived;
  const fillsOnly = takesFillsOnly(product);
  const description = [
    product.group,
    t('priceBook.detail.unit', { unit: format.unit(product.unit) }),
    t('priceBook.detail.defaultPack', { pack: format.pack(product.default_pack) }),
  ]
    .filter(Boolean)
    .join(' · ');
  const addPrice = (
    <Button
      onClick={() => {
        setAdding(true);
      }}
    >
      <Icon name="plus" className="size-4" />
      {fillsOnly ? t('priceBook.add.actionSeen') : t('priceBook.add.action')}
    </Button>
  );

  return (
    <>
      <BackLink />
      <PageHeader
        title={product.name}
        description={description}
        actions={
          editable ? (
            <>
              <ButtonLink to={priceBookProductEditPath(product.id)} variant="secondary">
                <Icon name="pencil" className="size-4" />
                {t('common.edit')}
              </ButtonLink>
              {product.is_fuel ? (
                <Button
                  variant="secondary"
                  onClick={() => {
                    setFilling(true);
                  }}
                >
                  <Icon name="plus" className="size-4" />
                  {t('priceBook.fuel.add')}
                </Button>
              ) : null}
              {addPrice}
            </>
          ) : undefined
        }
      />
      <div className="mb-6 space-y-4 empty:hidden">
        <ProductFlags product={product} />
        {product.archived ? (
          <Alert tone="info" title={t('priceBook.detail.archivedTitle')}>
            {t('priceBook.detail.archivedBody')}
          </Alert>
        ) : null}
        {product.flags.includes('price_above_usual') && product.points[0]?.usual?.triggered ? (
          <Alert tone="warning" title={t('priceBook.hint.title')}>
            {t('priceBook.hint.sentence', {
              usual: format.perUnit(product.points[0].usual.usual.rounded, product.unit),
              price: format.perUnit(product.points[0].per_unit.rounded, product.unit),
              change: format.percent(product.points[0].usual.change),
            })}
          </Alert>
        ) : null}
      </div>
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="min-w-0 space-y-6 lg:col-span-2">
          <ChartCard product={product} />
          <Card title={t('priceBook.points.title')} description={t('priceBook.points.description')}>
            {product.points.length === 0 ? (
              <EmptyState
                icon="tag"
                title={t('priceBook.points.empty')}
                description={t('priceBook.points.emptyBody')}
                action={editable ? addPrice : undefined}
              />
            ) : (
              <PointsTable product={product} editable={editable} />
            )}
          </Card>
        </div>
        <div className="min-w-0 space-y-6">
          <Card title={t('priceBook.latest.title')}>
            {product.latest ? (
              <div className="space-y-1">
                <ExactPrice
                  value={product.latest.per_unit}
                  unit={product.unit}
                  className="text-2xl font-bold tracking-tight text-fg"
                />
                <p className="text-sm text-fg-muted">
                  {t('priceBook.card.latest', {
                    date: format.date(product.latest.observed_on),
                    store: product.latest.store?.name ?? t('priceBook.noStore'),
                  })}
                  {` · ${t(kindLabel[product.latest.kind])}`}
                </p>
              </div>
            ) : (
              <p className="text-sm text-fg-muted">{t('priceBook.card.noPrices')}</p>
            )}
          </Card>
          <ChangesCard product={product} />
          <CheapestCard product={product} />
          <PackChangesCard product={product} />
          {product.is_fuel ? (
            <Card title={t('priceBook.fuel.title')}>
              {product.vehicle_item_id ? (
                <p className="text-sm text-fg">
                  {t('priceBook.fuel.linked', { name: product.vehicle_name ?? '' })}{' '}
                  <TextLink to={priceBookVehiclePath(product.vehicle_item_id)}>
                    {t('priceBook.fuel.open')}
                  </TextLink>
                </p>
              ) : (
                <p className="text-sm text-fg-muted">{t('priceBook.fuel.noVehicleLong')}</p>
              )}
            </Card>
          ) : null}
          <RulesCard product={product} />
          <ManageCard product={product} />
        </div>
      </div>
      {editable ? (
        <>
          <AddPriceDialog
            product={product}
            open={adding}
            onOpenChange={setAdding}
            onRecordFill={
              fillsOnly
                ? () => {
                    setFilling(true);
                  }
                : undefined
            }
          />
          {product.is_fuel ? (
            <FuelFillDialog product={product} open={filling} onOpenChange={setFilling} />
          ) : null}
        </>
      ) : null}
    </>
  );
}
