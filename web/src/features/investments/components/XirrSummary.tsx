import { ChartTable } from '@/shared/components/charts/ChartFrame';
import { Disclosure } from '@/shared/components/Disclosure';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { flowKindLabel, xirrReasonLabel } from '../labels';
import type { InvestmentXIRR } from '../types';

/**
 * XIRR from the person's own flows (WAVE3 §3.3). When there is no answer it
 * says "not enough data" with the reason; otherwise the rate, with every
 * flow it used one click away so it can be reproduced.
 */
export function XirrSummary({ xirr }: { xirr: InvestmentXIRR }) {
  const { t, formatLocale } = useI18n();
  return (
    <div className="space-y-2">
      {xirr.available && xirr.rate_percent ? (
        <p className="text-2xl font-bold tracking-tight text-fg" data-testid="xirr-value">
          {t('investments.xirr.rate', { rate: xirr.rate_percent })}
        </p>
      ) : (
        <p className="text-fg" data-testid="xirr-value">
          {t('investments.xirr.notEnough')}
          {xirr.reason && xirrReasonLabel[xirr.reason] ? (
            <span className="block text-sm text-fg-muted">
              {t(xirrReasonLabel[xirr.reason] ?? 'investments.xirr.reason.no_solution')}
            </span>
          ) : null}
        </p>
      )}
      {xirr.flows.length > 0 ? (
        <Disclosure summary={t('investments.xirr.showFlows')}>
          <p className="mb-2 text-sm text-fg-muted">
            {t('investments.xirr.formula', { formula: xirr.formula })}
          </p>
          <div className="overflow-x-auto">
            <ChartTable
              caption={t('investments.xirr.flowsCaption')}
              columns={[
                t('investments.column.date'),
                t('investments.column.kind'),
                t('investments.column.amount'),
              ]}
              rows={xirr.flows.map((flow, index) => ({
                key: `${flow.date}-${index}`,
                cells: [
                  formatLocalDate(flow.date, formatLocale),
                  flow.kind === 'value'
                    ? t('investments.xirr.valueFlow')
                    : t(flowKindLabel[flow.kind]),
                  <MoneyText key="amount" money={flow.amount} emphasis="signed" />,
                ],
              }))}
            />
          </div>
          {xirr.excluded_after_value > 0 ? (
            <p className="mt-2 text-sm text-fg-muted">
              {t('investments.xirr.excluded', { count: xirr.excluded_after_value })}
            </p>
          ) : null}
        </Disclosure>
      ) : null}
    </div>
  );
}
