import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { costPartLabel } from '../labels';
import type { OwnedCostTotal } from '../types';

/**
 * Total cost of ownership per currency (spec §5.4 D): each part itemized
 * and the total exactly as the API summed it; currencies are never added
 * together or converted.
 */
export function CostCard({ totals }: { totals: readonly OwnedCostTotal[] }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card title={t('thingsIOwn.cost.title')} description={t('thingsIOwn.cost.description')}>
      {totals.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('thingsIOwn.cost.none')}</p>
      ) : (
        <div className="space-y-6">
          {totals.map((total) => (
            <div key={total.currency} className="overflow-x-auto">
              <table className="w-full min-w-[20rem] text-sm">
                <caption className="mb-2 text-start font-semibold text-fg">
                  {t('thingsIOwn.cost.in', { currency: total.currency })}
                </caption>
                <thead className="sr-only">
                  <tr>
                    <th scope="col">{t('thingsIOwn.cost.part')}</th>
                    <th scope="col">{t('thingsIOwn.cost.date')}</th>
                    <th scope="col">{t('thingsIOwn.cost.amount')}</th>
                  </tr>
                </thead>
                <tbody>
                  {total.parts.map((part, index) => (
                    <tr
                      key={`${part.kind}-${part.ref_id ?? index}`}
                      className="border-b border-line"
                    >
                      <th scope="row" className="py-2 pe-3 text-start font-normal text-fg">
                        {t(costPartLabel[part.kind])}
                        {part.detail ? (
                          <span className="block text-fg-muted">{part.detail}</span>
                        ) : null}
                      </th>
                      <td className="py-2 pe-3 whitespace-nowrap text-fg-muted">
                        {formatLocalDate(part.on, formatLocale)}
                      </td>
                      <td className="py-2 text-end whitespace-nowrap">
                        <MoneyText money={part.amount} />
                      </td>
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr>
                    <th scope="row" colSpan={2} className="pt-3 text-start font-semibold text-fg">
                      {t('thingsIOwn.cost.total')}
                    </th>
                    <td className="pt-3 text-end font-semibold whitespace-nowrap text-fg">
                      <MoneyText money={total.total} />
                    </td>
                  </tr>
                </tfoot>
              </table>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}
