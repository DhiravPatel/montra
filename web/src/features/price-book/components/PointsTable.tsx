import { useState } from 'react';
import { Link } from 'react-router';
import { Button } from '@/shared/components/Button';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { IconButton } from '@/shared/components/IconButton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { receiptPath, transactionPath } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { priceBookApi, useAllProductPoints } from '../api';
import { pointFormula, usePriceFormat } from '../format';
import { useProductAction } from '../hooks';
import { kindLabel, sourceLabel } from '../labels';
import type { PricePoint, TrackedProductDetail } from '../types';
import { EditPointDialog } from './EditPointDialog';
import { ExactPrice } from './ExactPrice';
import { UsualHint } from './UsualHint';

const PAGE = 25;

/** Where a point came from, with a link to the receipt or expense when there is one. */
function SourceText({ point }: { point: PricePoint }) {
  const t = useT();
  const label = t(sourceLabel[point.source]);
  if (point.receipt_id) {
    return (
      <Link to={receiptPath(point.receipt_id)} className="underline underline-offset-4">
        {label}
      </Link>
    );
  }
  if (point.transaction_id) {
    return (
      <Link to={transactionPath(point.transaction_id)} className="underline underline-offset-4">
        {label}
      </Link>
    );
  }
  return <>{label}</>;
}

/**
 * Every price of a product (newest first, every currency) with what its
 * per-unit price is computed from: paid ÷ (quantity × pack size × unit
 * factor), exact and rounded, plus each point's usual-price hint and the
 * points it used. Price checks are labelled "Seen, not bought".
 */
export function PointsTable({
  product,
  editable,
}: {
  product: TrackedProductDetail;
  editable: boolean;
}) {
  const t = useT();
  const format = usePriceFormat();
  const [shown, setShown] = useState(PAGE);
  const [editing, setEditing] = useState<PricePoint | null>(null);
  const [removing, setRemoving] = useState<PricePoint | null>(null);
  const remove = useProductAction(
    product.id,
    (point: PricePoint) => priceBookApi.deletePoint(point.id, point.version),
    'priceBook.points.removed',
    () => {
      setRemoving(null);
    },
  );
  // The product page carries the newest 200 points; past them, every
  // point is read a page at a time.
  const needAll = shown > product.points.length && product.point_count > product.points.length;
  const all = useAllProductPoints(product.id, needAll);
  const loaded = all.data ? all.data.pages.flatMap((page) => page.items) : product.points;
  const points = loaded.slice(0, shown);
  const what = (point: PricePoint) =>
    t('priceBook.points.what', {
      date: format.date(point.observed_on),
      price: format.money(point.paid),
    });

  return (
    <div className="space-y-3">
      {/* `relative` keeps visually hidden labels inside the scrolling area. */}
      <div className="relative overflow-x-auto">
        <table className="w-full min-w-[32rem] border-collapse text-sm">
          <caption className="sr-only">{t('priceBook.points.caption')}</caption>
          <thead>
            <tr className="border-b border-line text-start">
              <th scope="col" className="py-2 pe-4 text-start font-medium text-fg-muted">
                {t('priceBook.points.date')}
              </th>
              <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                {t('priceBook.points.paid')}
              </th>
              <th scope="col" className="py-2 pe-4 text-end font-medium text-fg-muted">
                {t('priceBook.points.perUnit')}
              </th>
              <th scope="col" className="py-2 pe-4 text-start font-medium text-fg-muted">
                {t('priceBook.points.usual')}
              </th>
              {editable ? (
                <th scope="col" className="py-2 text-end font-medium text-fg-muted">
                  <span className="sr-only">{t('priceBook.points.actions')}</span>
                </th>
              ) : null}
            </tr>
          </thead>
          <tbody>
            {points.map((point) => (
              <tr key={point.id} className="border-b border-line align-top last:border-b-0">
                <th scope="row" className="py-3 pe-4 text-start font-normal text-fg">
                  <span className="block whitespace-nowrap">{format.date(point.observed_on)}</span>
                  <span className="block break-words">
                    {point.store?.name ?? t('priceBook.noStore')}
                  </span>
                  {point.kind === 'seen' ? (
                    <span className="mt-1 block">
                      <StatusBadge icon="eye">{t(kindLabel.seen)}</StatusBadge>
                    </span>
                  ) : null}
                  <span className="block text-xs text-fg-muted">
                    <SourceText point={point} />
                  </span>
                </th>
                <td className="py-3 pe-4 text-end text-fg">
                  <span className="block tabular-nums">{format.money(point.paid)}</span>
                  <span className="block text-xs whitespace-nowrap text-fg-muted">
                    {t('priceBook.points.quantityPack', {
                      quantity: format.decimal(point.quantity),
                      pack: format.pack(point.pack),
                    })}
                  </span>
                  {point.mrp ? (
                    <span className="block text-xs text-fg-muted">
                      {t('priceBook.points.mrp', { mrp: format.money(point.mrp) })}
                      {point.discount
                        ? ` · ${t('priceBook.points.discount', { discount: format.money(point.discount) })}`
                        : ''}
                    </span>
                  ) : null}
                  {point.fuel ? (
                    <span className="block text-xs text-fg-muted">
                      {t('priceBook.fuel.reading', { km: point.fuel.odometer_km })}
                      {' · '}
                      {point.fuel.full_tank
                        ? t('priceBook.fuel.full')
                        : t('priceBook.fuel.partial')}
                    </span>
                  ) : null}
                  {point.pack_change?.shrinkflation ? (
                    <span className="mt-1 block">
                      <StatusBadge tone="warning" icon="minus">
                        {t('priceBook.flag.shrinkflation')}
                      </StatusBadge>
                    </span>
                  ) : null}
                </td>
                <td className="py-3 pe-4 text-end text-fg">
                  <ExactPrice value={point.per_unit} unit={product.unit} className="font-medium" />
                  <span className="mt-1 block min-w-[10rem] text-start text-xs break-words text-fg-muted">
                    {pointFormula(point, product.unit, format, t)}
                  </span>
                </td>
                <td className="min-w-[9rem] py-3 pe-4 text-fg">
                  {point.kind === 'seen' && !point.usual ? (
                    <span className="text-fg-muted">{t('priceBook.hint.notForChecks')}</span>
                  ) : (
                    <UsualHint point={point} unit={product.unit} compact />
                  )}
                </td>
                {editable ? (
                  <td className="py-3">
                    <div className="flex flex-col items-end gap-1">
                      <IconButton
                        icon="pencil"
                        size="sm"
                        label={t('priceBook.points.edit', { what: what(point) })}
                        onClick={() => {
                          setEditing(point);
                        }}
                      />
                      <IconButton
                        icon="trash"
                        size="sm"
                        label={t('priceBook.points.remove', { what: what(point) })}
                        onClick={() => {
                          remove.reset();
                          setRemoving(point);
                        }}
                      />
                    </div>
                  </td>
                ) : null}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {product.point_count > shown ? (
        <Button
          variant="secondary"
          size="sm"
          disabled={all.isFetching}
          onClick={() => {
            const next = shown + PAGE;
            setShown(next);
            if (all.data && next > loaded.length && all.hasNextPage) void all.fetchNextPage();
          }}
        >
          {t('priceBook.points.more', {
            count: product.point_count - Math.min(shown, product.point_count),
          })}
        </Button>
      ) : null}
      {editing ? (
        <EditPointDialog
          product={product}
          point={editing}
          onClose={() => {
            setEditing(null);
          }}
        />
      ) : null}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t('priceBook.points.removeTitle')}
        description={
          removing?.source === 'fuel'
            ? t('priceBook.points.removeFuelBody')
            : t('priceBook.points.removeBody')
        }
        confirmLabel={t('priceBook.points.removeConfirm')}
        tone="danger"
        pending={remove.pending}
        error={remove.error}
        onConfirm={() => {
          if (removing) remove.run(removing);
        }}
      />
    </div>
  );
}
