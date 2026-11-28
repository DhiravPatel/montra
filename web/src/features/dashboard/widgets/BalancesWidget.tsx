import { MoneyText } from '@/shared/components/MoneyText';
import { EmptyState } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { WidgetCard } from '../components/WidgetCard';
import type { WidgetProps } from './types';

/** Tracked net worth per currency: what you have and what you owe (overview accounts). */
export function BalancesWidget({ summary, title }: WidgetProps) {
  const t = useT();
  return (
    <WidgetCard
      title={title}
      generatedAt={summary.generated_at}
      drillDown={{ to: paths.accounts, label: t('dashboard.viewAccounts') }}
    >
      {summary.balances.length === 0 ? (
        <EmptyState
          icon="wallet"
          title={t('dashboard.balances.empty')}
          description={t('dashboard.balances.emptyBody')}
        />
      ) : (
        <>
          <ul className={cx('grid gap-4', summary.balances.length > 1 && 'lg:grid-cols-2')}>
            {summary.balances.map((total) => (
              <li key={total.currency} className="hero-surface rounded-2xl p-5 sm:p-7">
                <p className="text-sm font-medium text-fg-muted">
                  {t('dashboard.balances.netWorth', { currency: total.currency })}
                </p>
                <MoneyText
                  money={total.net_worth}
                  className="mt-2 block text-4xl font-extrabold tracking-tight text-fg sm:text-5xl"
                />
                <dl className="mt-6 flex flex-wrap gap-x-10 gap-y-4 border-t border-line pt-5 text-sm">
                  <div className="min-w-0">
                    <dt className="text-fg-muted">{t('accounts.totals.assets')}</dt>
                    <dd className="mt-0.5 text-lg font-bold text-fg">
                      <MoneyText money={total.assets} />
                    </dd>
                  </div>
                  <div className="min-w-0">
                    <dt className="text-fg-muted">{t('accounts.totals.liabilities')}</dt>
                    <dd className="mt-0.5 text-lg font-bold text-fg">
                      <MoneyText money={total.liabilities} />
                    </dd>
                  </div>
                  <div className="min-w-0">
                    <dt className="text-fg-muted">{t('accounts.totals.count')}</dt>
                    <dd className="mt-0.5 text-lg font-bold text-fg tabular-nums">
                      {total.account_count}
                    </dd>
                  </div>
                </dl>
              </li>
            ))}
          </ul>
          <p className="mt-4 text-sm text-fg-muted">
            {summary.coverage.provider_synced
              ? t('dashboard.balances.synced')
              : t('finance.tracked')}
          </p>
        </>
      )}
    </WidgetCard>
  );
}
