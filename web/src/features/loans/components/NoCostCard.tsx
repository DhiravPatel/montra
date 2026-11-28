import { MoneyText } from '@/shared/components/MoneyText';
import { useT } from '@/shared/i18n/I18nContext';
import type { LoanExplanation, LoanNoCost } from '../types';
import { FigureExplanation } from './Explanation';
import { findExplanation } from '../explain';

/**
 * A no-cost EMI: the installments add up to the item price, the interest is
 * offset by an upfront discount, and the real cost (processing fee plus the
 * GST on the interest, as entered from the statement) is shown separately.
 */
export function NoCostCard({
  noCost,
  explanations,
}: {
  noCost: LoanNoCost;
  explanations: readonly LoanExplanation[];
}) {
  const t = useT();
  return (
    <section aria-labelledby="no-cost-title" className="space-y-3 rounded-lg bg-surface-muted p-4">
      <h3 id="no-cost-title" className="font-semibold text-fg">
        {t('loans.noCost.title')}
      </h3>
      <dl className="grid gap-3 text-sm sm:grid-cols-2">
        <div>
          <dt className="text-fg-muted">{t('loans.noCost.price')}</dt>
          <dd className="font-medium">
            <MoneyText money={noCost.price} />
          </dd>
        </div>
        <div>
          <dt className="text-fg-muted">{t('loans.noCost.financed')}</dt>
          <dd className="font-medium">
            <MoneyText money={noCost.financed} />
          </dd>
          <dd>
            <FigureExplanation explanation={findExplanation(explanations, 'financed_amount')} />
          </dd>
        </div>
        <div>
          <dt className="text-fg-muted">{t('loans.noCost.discount')}</dt>
          <dd className="font-medium">
            <MoneyText money={noCost.discount} />
          </dd>
          <dd>
            <FigureExplanation explanation={findExplanation(explanations, 'no_cost_discount')} />
          </dd>
        </div>
        <div>
          <dt className="text-fg-muted">{t('loans.noCost.realCost')}</dt>
          <dd className="font-medium">
            <MoneyText money={noCost.real_cost} />
          </dd>
          <dd>
            <FigureExplanation explanation={findExplanation(explanations, 'real_cost')} />
          </dd>
        </div>
      </dl>
      <p className="text-sm text-fg-muted">{t('loans.noCost.gstNote')}</p>
    </section>
  );
}
