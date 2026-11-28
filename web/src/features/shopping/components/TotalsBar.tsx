import { MoneyText } from '@/shared/components/MoneyText';
import { useT } from '@/shared/i18n/I18nContext';
import type { ShoppingBudgetLeft, ShoppingTotals } from '../types';

/**
 * The totals, pinned to the bottom of the screen while shopping: the
 * estimated total and how many items it leaves out, what is ticked and what
 * is still to get, and "left in <budget> this period" beside it. Every
 * figure is the server's exact sum. It wraps at large text sizes.
 */
export function TotalsBar({
  totals,
  budget,
}: {
  totals: ShoppingTotals;
  budget?: ShoppingBudgetLeft | undefined;
}) {
  const t = useT();
  return (
    <section
      aria-label={t('shopping.totals.label')}
      className="hero-surface sticky bottom-2 z-10 mt-6 rounded-2xl p-4 shadow-raised sm:p-5"
    >
      <dl className="flex flex-wrap items-end gap-x-8 gap-y-3">
        <div className="min-w-0">
          <dt className="text-sm text-fg-muted">{t('shopping.totals.estimated')}</dt>
          <dd className="text-2xl font-extrabold text-fg">
            <MoneyText money={totals.estimated} />
          </dd>
          <dd className="text-sm text-fg-muted">
            {totals.items_without_estimate > 0
              ? t('shopping.totals.noEstimate', { count: totals.items_without_estimate })
              : t('shopping.totals.allEstimated')}
          </dd>
        </div>
        <div className="min-w-0">
          <dt className="text-sm text-fg-muted">{t('shopping.totals.ticked')}</dt>
          <dd className="font-bold text-fg">
            <MoneyText money={totals.ticked} className="tabular-nums" />
          </dd>
        </div>
        <div className="min-w-0">
          <dt className="text-sm text-fg-muted">{t('shopping.totals.remaining')}</dt>
          <dd className="font-bold text-fg">
            <MoneyText money={totals.remaining} className="tabular-nums" />
          </dd>
        </div>
        {budget ? <BudgetLeft budget={budget} /> : null}
      </dl>
      <p className="mt-2 text-xs text-fg-muted">{t('shopping.totals.estimateNote')}</p>
    </section>
  );
}

function BudgetLeft({ budget }: { budget: ShoppingBudgetLeft }) {
  const t = useT();
  const over = budget.overspent && budget.overspent.amount_minor > 0;
  return (
    <div className="min-w-0 [overflow-wrap:anywhere]">
      {budget.remaining ? (
        <>
          <dt className="text-sm text-fg-muted">
            {over
              ? t('shopping.budget.over', { name: budget.name })
              : t('shopping.budget.left', { name: budget.name })}
          </dt>
          <dd className="font-bold text-fg">
            <MoneyText
              money={over && budget.overspent ? budget.overspent : budget.remaining}
              className="tabular-nums"
            />
          </dd>
        </>
      ) : (
        <>
          <dt className="text-sm text-fg-muted">{budget.name}</dt>
          <dd className="text-sm text-fg-muted">
            {t('shopping.budget.paused', { name: budget.name })}
          </dd>
        </>
      )}
      {!budget.same_currency ? (
        <dd className="text-xs text-fg-muted">{t('shopping.budget.otherCurrency')}</dd>
      ) : null}
    </div>
  );
}
