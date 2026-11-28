import { MoneyText } from '@/shared/components/MoneyText';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import type { LendBorrowTotals } from '../types';

/**
 * "Owed to me" and "I owe" per currency (never added across currencies),
 * with the net and how many records are open or overdue.
 */
export function TotalsGrid({ totals }: { totals: readonly LendBorrowTotals[] }) {
  const t = useT();
  return (
    <div className={cx('grid gap-4', totals.length > 1 && 'lg:grid-cols-2')}>
      {totals.map((total) => (
        <section
          key={total.currency}
          aria-label={t('lendBorrow.totals.in', { currency: total.currency })}
          className="hero-surface rounded-2xl p-5 sm:p-7"
        >
          {totals.length > 1 ? (
            <h3 className="mb-3 text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
              {total.currency}
            </h3>
          ) : null}
          <dl className="flex flex-wrap gap-x-10 gap-y-4 text-sm">
            <div className="min-w-0 basis-full border-b border-line pb-5">
              <dt className="font-medium text-fg-muted">{t('lendBorrow.totals.net')}</dt>
              <dd className="mt-2 text-4xl font-extrabold tracking-tight text-fg sm:text-5xl">
                <MoneyText money={total.net} signDisplay="exceptZero" />
              </dd>
            </div>
            <div className="min-w-0">
              <dt className="text-fg-muted">{t('lendBorrow.totals.owedToMe')}</dt>
              <dd className="mt-0.5 text-lg font-bold text-fg">
                <MoneyText money={total.owed_to_me} />
              </dd>
            </div>
            <div className="min-w-0">
              <dt className="text-fg-muted">{t('lendBorrow.totals.iOwe')}</dt>
              <dd className="mt-0.5 text-lg font-bold text-fg">
                <MoneyText money={total.i_owe} />
              </dd>
            </div>
          </dl>
          <p className="mt-4 text-sm text-fg-muted">
            {t('lendBorrow.totals.counts', { count: total.open_count })}
            {total.overdue_count > 0
              ? ` · ${t('lendBorrow.totals.overdue', { count: total.overdue_count })}`
              : ''}
          </p>
        </section>
      ))}
    </div>
  );
}
