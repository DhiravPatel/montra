import { useState } from 'react';
import { useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ChartFrame, ChartTable } from '@/shared/components/charts/ChartFrame';
import { LineChart } from '@/shared/components/charts/LineChart';
import { axisDateLabels } from '@/shared/components/charts/scale';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Select } from '@/shared/components/Select';
import { EmptyState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { ownedItemPath, paths, priceBookProductPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { useProducts, useVehicleFuel } from '../api';
import { ExactPrice } from '../components/ExactPrice';
import { FuelFillDialog } from '../components/FuelFillDialog';
import { BackLink, LoadProblem } from '../components/LoadProblem';
import { usePriceFormat } from '../format';
import type { FuelMileageSegment, VehicleFuel } from '../types';

/** "15.23" → 1523: hundredths for chart geometry only (every label shows the server's text). */
function hundredths(value: string): number {
  const match = /^(\d+)(?:\.(\d{1,2}))?/.exec(value);
  if (!match) return 0;
  return Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'));
}

function MileageCard({ fuel }: { fuel: VehicleFuel }) {
  const t = useT();
  const format = usePriceFormat();
  const segments = fuel.segments;
  return (
    <Card
      title={t('priceBook.vehicle.mileageTitle')}
      description={t('priceBook.vehicle.fullToFull')}
    >
      {segments.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('priceBook.vehicle.noMileage')}</p>
      ) : (
        <div className="space-y-4">
          {fuel.km_per_litre ? (
            <p className="text-fg">
              {t('priceBook.vehicle.overall', {
                kmpl: format.decimal(fuel.km_per_litre.value),
                km: fuel.distance_km,
                litres: format.decimal(fuel.litres),
              })}
            </p>
          ) : null}
          <ChartFrame
            label={t('priceBook.vehicle.trendLabel')}
            summary={
              <p>
                {t('priceBook.vehicle.trendSummary', {
                  count: segments.length,
                  first: format.decimal(segments[0]?.km_per_litre.value ?? ''),
                  last: format.decimal(segments[segments.length - 1]?.km_per_litre.value ?? ''),
                })}
              </p>
            }
            table={<SegmentsTable segments={segments} />}
          >
            <LineChart
              series={[
                {
                  key: 'kmpl',
                  label: t('priceBook.vehicle.kmpl'),
                  strokeClass: 'stroke-chart-1',
                  fillClass: 'fill-chart-1',
                  points: segments.map((segment) => ({
                    value: hundredths(segment.km_per_litre.value),
                    valueText: t('priceBook.vehicle.kmplValue', {
                      value: format.decimal(segment.km_per_litre.value),
                    }),
                  })),
                },
              ]}
              xLabels={axisDateLabels(
                segments.map((segment) => segment.to_on),
                format.locale,
              )}
              formatTick={(value) =>
                t('priceBook.vehicle.kmplValue', {
                  value: new Intl.NumberFormat(format.locale, { maximumFractionDigits: 1 }).format(
                    value / 100,
                  ),
                })
              }
            />
          </ChartFrame>
        </div>
      )}
    </Card>
  );
}

function SegmentsTable({ segments }: { segments: readonly FuelMileageSegment[] }) {
  const t = useT();
  const format = usePriceFormat();
  return (
    <ChartTable
      caption={t('priceBook.vehicle.segmentsCaption')}
      columns={[
        t('priceBook.vehicle.col.between'),
        t('priceBook.vehicle.col.distance'),
        t('priceBook.vehicle.col.litres'),
        t('priceBook.vehicle.col.kmpl'),
        t('priceBook.vehicle.col.cost'),
        t('priceBook.vehicle.col.costPerKm'),
      ]}
      rows={segments.map((segment) => ({
        key: `${segment.from_point_id}-${segment.to_point_id}`,
        cells: [
          t('priceBook.vehicle.between', {
            from: format.date(segment.from_on),
            to: format.date(segment.to_on),
            fromKm: segment.from_km,
            toKm: segment.to_km,
            fills: segment.point_ids.length,
          }),
          t('priceBook.vehicle.km', { km: segment.distance_km }),
          format.decimal(segment.litres),
          format.decimal(segment.km_per_litre.value),
          segment.cost ? format.withRounding(segment.cost) : t('priceBook.vehicle.mixedCurrency'),
          segment.cost_per_km ? (
            <ExactPrice key="per-km" value={segment.cost_per_km} unit="km" />
          ) : (
            t('priceBook.vehicle.mixedCurrency')
          ),
        ],
      }))}
    />
  );
}

/**
 * A vehicle's fuel page (spec §6.3 F, §6.4): full-to-full mileage (km/L,
 * oldest first), cost per km per currency, monthly fuel spending and every
 * fill-up; fills after the last full tank wait for the next full one.
 * Anyone else's vehicle answers 404 and shows "not found".
 */
export function VehicleFuelPage() {
  const t = useT();
  const format = usePriceFormat();
  useDocumentTitle(t('priceBook.vehicle.documentTitle'));
  const { vehicleId = '' } = useParams();
  const query = useVehicleFuel(vehicleId);
  const products = useProducts({ status: 'active', fuel: 'true', q: '' });
  const [productId, setProductId] = useState('');
  const [filling, setFilling] = useState(false);

  if (query.isPending) {
    return (
      <>
        <BackLink />
        <LoadingState label={t('priceBook.vehicle.loading')} />
      </>
    );
  }
  if (query.isError) {
    return (
      <>
        <BackLink />
        <PageHeader title={t('priceBook.vehicle.documentTitle')} />
        <LoadProblem
          error={query.error}
          title={t('priceBook.vehicle.error')}
          notFoundTitle={t('priceBook.vehicle.notFound')}
          notFoundBody={t('priceBook.vehicle.notFoundBody')}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      </>
    );
  }

  const fuel = query.data;
  const linked = (products.data ?? []).filter((product) => product.vehicle_item_id === vehicleId);
  const chosen = linked.find((product) => product.id === productId) ?? linked[0];
  const pending = new Set(fuel.pending_point_ids);
  return (
    <>
      <BackLink />
      <PageHeader
        title={fuel.vehicle.name}
        description={t('priceBook.vehicle.description')}
        actions={
          chosen && fuel.vehicle.eligible ? (
            <Button
              onClick={() => {
                setFilling(true);
              }}
            >
              <Icon name="plus" className="size-4" />
              {t('priceBook.fuel.add')}
            </Button>
          ) : undefined
        }
      />
      <div className="mb-6 space-y-4 empty:hidden">
        {!fuel.vehicle.eligible ? (
          <Alert tone="info">{t('priceBook.vehicle.ineligible')}</Alert>
        ) : null}
        {products.data && linked.length === 0 ? (
          <Alert tone="info">
            {t('priceBook.vehicle.noProduct')}{' '}
            <TextLink to={paths.priceBookNew}>{t('priceBook.add')}</TextLink>
          </Alert>
        ) : null}
        {linked.length > 1 ? (
          <Select
            label={t('priceBook.vehicle.fuelProduct')}
            options={linked.map((product) => ({ value: product.id, label: product.name }))}
            value={chosen?.id ?? ''}
            onChange={(event) => {
              setProductId(event.target.value);
            }}
          />
        ) : null}
        {pending.size > 0 ? (
          <Alert tone="info" title={t('priceBook.vehicle.pendingTitle')}>
            {t('priceBook.vehicle.pending', { count: pending.size })}
          </Alert>
        ) : null}
      </div>
      {fuel.fills.length === 0 ? (
        <EmptyState
          titleAs="h2"
          icon="tag"
          title={t('priceBook.vehicle.emptyTitle')}
          description={t('priceBook.vehicle.emptyBody')}
        />
      ) : (
        <div className="grid gap-6 lg:grid-cols-3">
          <div className="min-w-0 space-y-6 lg:col-span-2">
            <MileageCard fuel={fuel} />
            <Card title={t('priceBook.vehicle.fillsTitle')}>
              <div className="relative overflow-x-auto">
                <ChartTable
                  caption={t('priceBook.vehicle.fillsTitle')}
                  columns={[
                    t('priceBook.points.date'),
                    t('priceBook.vehicle.col.litres'),
                    t('priceBook.points.paid'),
                    t('priceBook.vehicle.col.perLitre'),
                    t('priceBook.vehicle.col.odometer'),
                    t('priceBook.vehicle.col.tank'),
                  ]}
                  rows={fuel.fills.map((fill) => ({
                    key: fill.id,
                    cells: [
                      format.date(fill.observed_on),
                      format.decimal(fill.total_units),
                      format.money(fill.paid),
                      <ExactPrice key="per-litre" value={fill.per_unit} unit="L" />,
                      fill.fuel ? t('priceBook.vehicle.km', { km: fill.fuel.odometer_km }) : '—',
                      `${fill.fuel?.full_tank ? t('priceBook.fuel.full') : t('priceBook.fuel.partial')}${
                        pending.has(fill.id) ? ` · ${t('priceBook.vehicle.notYetCounted')}` : ''
                      }`,
                    ],
                  }))}
                />
              </div>
            </Card>
          </div>
          <div className="min-w-0 space-y-6">
            <Card title={t('priceBook.vehicle.costPerKmTitle')}>
              {fuel.cost_per_km.length === 0 ? (
                <p className="text-sm text-fg-muted">{t('priceBook.vehicle.noMileage')}</p>
              ) : (
                <ul className="space-y-3">
                  {fuel.cost_per_km.map((cost) => (
                    <li key={cost.currency} className="space-y-1">
                      <ExactPrice
                        value={cost.cost_per_km}
                        unit="km"
                        className="text-2xl font-bold tracking-tight text-fg"
                      />
                      <p className="text-sm text-fg-muted">
                        {t('priceBook.vehicle.costPerKmDetail', {
                          cost: format.withRounding(cost.cost),
                          km: cost.distance_km,
                        })}
                      </p>
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <Card title={t('priceBook.vehicle.monthlyTitle')}>
              {fuel.monthly.length === 0 ? (
                <p className="text-sm text-fg-muted">{t('priceBook.vehicle.noMonths')}</p>
              ) : (
                <ChartTable
                  caption={t('priceBook.vehicle.monthlyTitle')}
                  columns={[
                    t('priceBook.vehicle.col.month'),
                    t('priceBook.vehicle.col.spent'),
                    t('priceBook.vehicle.col.litres'),
                  ]}
                  rows={fuel.monthly.map((month) => ({
                    key: `${month.month}-${month.spent.currency}`,
                    cells: [
                      axisDateLabels([`${month.month}-01`], format.locale, 'month')[0] ??
                        month.month,
                      format.money(month.spent),
                      t('priceBook.vehicle.litresFills', {
                        litres: format.decimal(month.litres),
                        count: month.fills,
                      }),
                    ],
                  }))}
                />
              )}
            </Card>
            <Card title={t('priceBook.vehicle.aboutTitle')}>
              <ul className="space-y-2 text-sm">
                {linked.map((product) => (
                  <li key={product.id}>
                    <TextLink to={priceBookProductPath(product.id)}>{product.name}</TextLink>
                  </li>
                ))}
                <li>
                  <TextLink to={ownedItemPath(fuel.vehicle.item_id)}>
                    {t('priceBook.vehicle.openItem')}
                  </TextLink>
                </li>
              </ul>
            </Card>
          </div>
        </div>
      )}
      {chosen ? <FuelFillDialog product={chosen} open={filling} onOpenChange={setFilling} /> : null}
    </>
  );
}
