import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ChartFrame, ChartTable } from '@/shared/components/charts/ChartFrame';
import { ColumnChart } from '@/shared/components/charts/ColumnChart';
import { formatAxisMoney } from '@/shared/components/charts/scale';
import { Skeleton } from '@/shared/components/Skeleton';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useCashLeak } from '../api';

function monthLabel(month: string, locale: string): string {
  const [y, m] = month.split('-').map(Number);
  if (!y || !m) return month;
  return new Intl.DateTimeFormat(locale, {
    month: 'short',
    year: '2-digit',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(y, m - 1, 1)));
}

function percent(bp: number | undefined, locale: string): string {
  if (bp === undefined) return '—';
  return new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 1 }).format(
    bp / 10000,
  );
}

/**
 * Cash leak (§7.3 D): unexplained cash per month, with the share of cash
 * spending it represents. Unexplained cash is never inside a category.
 */
export function LeakCard({ accountId, title }: { accountId: string; title: string }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const leak = useCashLeak(accountId);
  let body;
  if (leak.isPending) body = <Skeleton className="h-48 w-full" />;
  else if (leak.isError)
    body = (
      <Alert tone="danger" title={t('cashDrawer.leak.error')}>
        <Button
          size="sm"
          variant="secondary"
          onClick={() => {
            void leak.refetch();
          }}
        >
          {t('common.retry')}
        </Button>
      </Alert>
    );
  else {
    const account = leak.data.accounts[0];
    if (!account) body = <p className="text-sm text-fg-muted">{t('cashDrawer.leak.empty')}</p>;
    else {
      const months = account.months;
      const labels = months.map((m) => monthLabel(m.month, formatLocale));
      const hasLeak = months.some((m) => m.unexplained.amount_minor !== 0);
      body = !hasLeak ? (
        <p className="text-sm text-fg-muted">{t('cashDrawer.leak.none')}</p>
      ) : (
        <ChartFrame
          label={title}
          summary={t('cashDrawer.leak.summary', {
            amount: formatMoney(account.unexplained),
            share: percent(account.unexplained_share_bp, formatLocale),
          })}
          table={
            <ChartTable
              caption={title}
              columns={[
                t('cashDrawer.leak.month'),
                t('cashDrawer.leak.unexplained'),
                t('cashDrawer.leak.spending'),
                t('cashDrawer.leak.share'),
              ]}
              rows={months.map((m, i) => ({
                key: m.month,
                cells: [
                  labels[i] ?? m.month,
                  formatMoney(m.unexplained),
                  formatMoney(m.cash_spending),
                  percent(m.unexplained_share_bp, formatLocale),
                ],
              }))}
            />
          }
        >
          <div aria-hidden="true">
            <ColumnChart
              xLabels={labels}
              formatTick={(value) =>
                formatAxisMoney(
                  value,
                  account.currency,
                  (account.unexplained.amount.split('.')[1] ?? '').length,
                  formatLocale,
                )
              }
              series={[
                {
                  key: 'unexplained',
                  label: t('cashDrawer.leak.unexplained'),
                  fillClass: 'fill-chart-1',
                  values: months.map((m) => m.unexplained.amount_minor),
                  valueTexts: months.map((m) => formatMoney(m.unexplained)),
                },
              ]}
            />
          </div>
        </ChartFrame>
      );
    }
  }
  return (
    <Card title={title} description={t('cashDrawer.leak.description')}>
      {body}
    </Card>
  );
}
