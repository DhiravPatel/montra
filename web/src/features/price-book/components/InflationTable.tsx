import { Link } from 'react-router';
import { priceBookProductPath } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { usePriceFormat } from '../format';
import type { InflationCurrency } from '../types';
import { ExactPrice } from './ExactPrice';

const head = 'py-2 pe-4 font-medium text-fg-muted';

/**
 * The full My inflation table of one currency, largest weight first: each
 * product's spend in the earlier 12 months, its weight (spend ÷ the
 * basket's earlier total), its old and new average per-unit prices, the
 * change and its contribution (weight × change). The contributions add up
 * to the rate in the last row, so the figure can be reproduced from here.
 */
export function InflationTable({
  result,
  caption,
  linkProducts = true,
}: {
  result: InflationCurrency;
  caption: string;
  linkProducts?: boolean;
}) {
  const t = useT();
  const format = usePriceFormat();
  return (
    <div className="relative overflow-x-auto">
      <table className="w-full min-w-max border-collapse text-sm">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr className="border-b border-line">
            <th scope="col" className={`${head} text-start`}>
              {t('priceBook.inflation.col.product')}
            </th>
            <th scope="col" className={`${head} text-end`}>
              {t('priceBook.inflation.col.earlierSpend')}
            </th>
            <th scope="col" className={`${head} text-end`}>
              {t('priceBook.inflation.col.weight')}
            </th>
            <th scope="col" className={`${head} text-end`}>
              {t('priceBook.inflation.col.oldAverage')}
            </th>
            <th scope="col" className={`${head} text-end`}>
              {t('priceBook.inflation.col.newAverage')}
            </th>
            <th scope="col" className={`${head} text-end`}>
              {t('priceBook.inflation.col.change')}
            </th>
            <th scope="col" className={`${head} text-end`}>
              {t('priceBook.inflation.col.contribution')}
            </th>
          </tr>
        </thead>
        <tbody>
          {result.rows.map((row) => (
            <tr key={row.product_id} className="border-b border-line align-top">
              <th scope="row" className="py-2 pe-4 text-start font-normal text-fg">
                {linkProducts ? (
                  <Link
                    to={priceBookProductPath(row.product_id)}
                    className="underline-offset-4 hover:underline"
                  >
                    {row.name}
                  </Link>
                ) : (
                  row.name
                )}
                {row.group ? (
                  <span className="block text-xs text-fg-muted">{row.group}</span>
                ) : null}
              </th>
              <td className="py-2 pe-4 text-end tabular-nums text-fg">
                {format.money(row.earlier_spend)}
              </td>
              <td className="py-2 pe-4 text-end tabular-nums text-fg">
                {format.percent(row.weight, false)}
              </td>
              <td className="py-2 pe-4 text-end text-fg">
                <ExactPrice value={row.old_average} unit={row.unit} />
                <span className="block text-xs text-fg-muted">
                  {t('priceBook.inflation.points', { count: row.earlier_points })}
                </span>
              </td>
              <td className="py-2 pe-4 text-end text-fg">
                <ExactPrice value={row.new_average} unit={row.unit} />
                <span className="block text-xs text-fg-muted">
                  {t('priceBook.inflation.points', { count: row.recent_points })}
                </span>
              </td>
              <td className="py-2 pe-4 text-end tabular-nums text-fg">
                {format.percent(row.change)}
              </td>
              <td className="py-2 pe-4 text-end tabular-nums text-fg">
                {format.percent(row.contribution)}
              </td>
            </tr>
          ))}
        </tbody>
        <tfoot>
          <tr className="border-t-2 border-line-strong font-semibold">
            <th scope="row" className="py-2 pe-4 text-start text-fg">
              {t('priceBook.inflation.col.total')}
            </th>
            <td className="py-2 pe-4 text-end tabular-nums text-fg">
              {format.money(result.earlier_total)}
            </td>
            <td className="py-2 pe-4 text-end tabular-nums text-fg">
              {result.rows.length > 0 ? format.wholePercent(100) : ''}
            </td>
            <td />
            <td />
            <td />
            <td className="py-2 pe-4 text-end tabular-nums text-fg">
              {result.rate ? format.percent(result.rate) : '—'}
            </td>
          </tr>
        </tfoot>
      </table>
    </div>
  );
}
