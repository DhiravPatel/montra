import { Link } from 'react-router';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { holdingPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { holdingTypeLabel, statusLabel } from '../labels';
import type { Holding } from '../types';

/** Holdings as a table: label, type, value (with its date and a stale badge), gain, maturity. */
export function HoldingsTable({
  holdings,
  caption,
}: {
  holdings: readonly Holding[];
  caption: string;
}) {
  const { t, formatLocale } = useI18n();
  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-max border-collapse text-sm">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr className="border-b border-line">
            <th scope="col" className="py-2.5 pe-4 text-start font-semibold text-fg-muted">
              {t('investments.column.holding')}
            </th>
            <th scope="col" className="py-2.5 pe-4 text-start font-semibold text-fg-muted">
              {t('investments.column.type')}
            </th>
            <th scope="col" className="py-2.5 pe-4 text-end font-semibold text-fg-muted">
              {t('investments.column.value')}
            </th>
            <th scope="col" className="py-2.5 pe-4 text-end font-semibold text-fg-muted">
              {t('investments.column.gain')}
            </th>
            <th scope="col" className="py-2.5 pe-4 text-start font-semibold text-fg-muted">
              {t('investments.column.maturity')}
            </th>
          </tr>
        </thead>
        <tbody>
          {holdings.map((holding) => (
            <tr key={holding.id} className="border-b border-line last:border-b-0">
              <th scope="row" className="py-3 pe-4 text-start font-normal">
                <Link
                  to={holdingPath(holding.id)}
                  className="font-semibold text-accent underline-offset-4 hover:underline"
                >
                  {holding.label}
                </Link>
                {holding.institution_label ? (
                  <span className="block text-xs text-fg-muted">{holding.institution_label}</span>
                ) : null}
                {holding.status !== 'active' ? (
                  <span className="block text-xs text-fg-muted">
                    {t(statusLabel[holding.status])}
                  </span>
                ) : null}
              </th>
              <td className="py-3 pe-4">{t(holdingTypeLabel[holding.holding_type])}</td>
              <td className="py-3 pe-4 text-end">
                <MoneyText money={holding.value.amount} />
                <span className="block text-xs text-fg-muted">
                  {holding.value.source === 'recorded' && holding.value.as_of
                    ? t('investments.value.asOf', {
                        date: formatLocalDate(holding.value.as_of, formatLocale),
                      })
                    : t('investments.value.atCost')}
                </span>
                {holding.value.stale ? (
                  <StatusBadge tone="warning" icon="clock">
                    {t('investments.value.stale')}
                  </StatusBadge>
                ) : null}
              </td>
              <td className="py-3 pe-4 text-end">
                <MoneyText money={holding.gain} emphasis="signed" />
              </td>
              <td className="py-3 pe-4">
                {holding.maturity ? formatLocalDate(holding.maturity.date, formatLocale) : '—'}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
