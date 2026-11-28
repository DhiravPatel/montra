import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { apiData } from '@/shared/api/request';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { TextLink } from '@/shared/components/TextLink';
import { paths, priceBookFillUpPath, priceBookReceiptPath, withQuery } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';

/** Lines offered "Track this product" here; the rest are on the Price Book page. */
const TRACK_SHOWN = 5;

/** Same key as My Price Book's receipt suggestions, so writes on either side refresh both. */
const suggestionsKey = (receiptId: string) =>
  ['finance', 'price-book', 'receipt', receiptId] as const;

/**
 * My Price Book on a reviewed receipt (spec §6.3 B): "3 tracked products
 * found on this receipt. Add prices?" with the matched lines, and "Track
 * this product" for unmatched lines with a price. The prices are confirmed
 * (pack size and quantity) on the Price Book's receipt page. Fuel linked to
 * a vehicle (`fill_up_required`, never in found_count) links to its fill-up
 * form instead (IDs only). Nothing shows while it loads, when nothing
 * matches, or when the suggestions can't be read.
 */
export function PriceBookCard({ receiptId }: { receiptId: string }) {
  const { t } = useI18n();
  const query = useQuery({
    queryKey: suggestionsKey(receiptId),
    queryFn: ({ signal }) =>
      apiData(
        api.GET('/price-book/receipts/{id}/suggestions', {
          params: { path: { id: receiptId } },
          signal,
        }),
      ),
    retry: false,
  });
  if (!query.data) return null;
  const data = query.data;
  const matched = data.lines.filter((line) =>
    line.matches.some(
      (match) => !match.already_added && !match.archived && !match.fill_up_required,
    ),
  );
  const trackable = data.lines.filter((line) => line.matches.length === 0 && line.track);
  const fillUps = data.lines.flatMap((line) =>
    line.matches
      .filter((match) => match.fill_up_required && !match.already_added && !match.archived)
      .map((match) => ({ line, match })),
  );
  if (
    data.found_count === 0 &&
    data.added_count === 0 &&
    trackable.length === 0 &&
    fillUps.length === 0
  ) {
    return null;
  }
  return (
    <Card title={t('receipts.priceBook.title')}>
      <div className="space-y-4">
        {data.found_count > 0 ? (
          <div className="space-y-3">
            <p className="text-fg">{t('receipts.priceBook.found', { count: data.found_count })}</p>
            <ul className="space-y-1 text-sm text-fg">
              {matched.map((line) => {
                const product = line.matches.find(
                  (match) => !match.already_added && !match.archived && !match.fill_up_required,
                );
                return (
                  <li key={line.line_item_id} className="break-words">
                    {t('receipts.priceBook.line', {
                      line:
                        line.description ??
                        t('receipts.priceBook.lineNumber', { number: line.position }),
                      product: product?.name ?? '',
                    })}
                  </li>
                );
              })}
            </ul>
            <ButtonLink to={priceBookReceiptPath(receiptId)} size="sm">
              <Icon name="tag" className="size-4" />
              {t('receipts.priceBook.add')}
            </ButtonLink>
          </div>
        ) : null}
        {data.added_count > 0 ? (
          <p className="text-sm text-fg-muted">
            {t('receipts.priceBook.added', { count: data.added_count })}{' '}
            <TextLink to={priceBookReceiptPath(receiptId)}>
              {t('receipts.priceBook.review')}
            </TextLink>
          </p>
        ) : null}
        {fillUps.length > 0 ? (
          <div className="space-y-2">
            <p className="text-sm text-fg-muted">{t('receipts.priceBook.fillUpHelp')}</p>
            <ul className="space-y-2">
              {fillUps.map(({ line, match }) => (
                <li
                  key={`${line.line_item_id}-${match.product_id}`}
                  className="flex flex-wrap items-center justify-between gap-2"
                >
                  <span className="min-w-0 break-words text-sm text-fg">
                    {line.description ??
                      t('receipts.priceBook.lineNumber', { number: line.position })}
                  </span>
                  <ButtonLink
                    to={priceBookFillUpPath(match.product_id)}
                    size="sm"
                    variant="secondary"
                  >
                    <Icon name="plus" className="size-4" />
                    {t('receipts.priceBook.fillUp', { name: match.name })}
                  </ButtonLink>
                </li>
              ))}
            </ul>
          </div>
        ) : null}
        {trackable.length > 0 ? (
          <div className="space-y-2">
            <p className="text-sm text-fg-muted">{t('receipts.priceBook.trackHelp')}</p>
            <ul className="space-y-2">
              {trackable.slice(0, TRACK_SHOWN).map((line) => (
                <li
                  key={line.line_item_id}
                  className="flex flex-wrap items-center justify-between gap-2"
                >
                  <span className="min-w-0 break-words text-sm text-fg">
                    {line.track?.name ?? line.description}
                  </span>
                  <ButtonLink
                    to={withQuery(paths.priceBookNew, {
                      receipt_id: receiptId,
                      line_item_id: line.line_item_id,
                    })}
                    size="sm"
                    variant="secondary"
                    aria-label={t('receipts.priceBook.trackLine', {
                      name: line.track?.name ?? line.description ?? '',
                    })}
                  >
                    {t('receipts.priceBook.track')}
                  </ButtonLink>
                </li>
              ))}
            </ul>
            {trackable.length > TRACK_SHOWN ? (
              <TextLink to={priceBookReceiptPath(receiptId)}>
                {t('receipts.priceBook.more', { count: trackable.length - TRACK_SHOWN })}
              </TextLink>
            ) : null}
          </div>
        ) : null}
      </div>
    </Card>
  );
}
