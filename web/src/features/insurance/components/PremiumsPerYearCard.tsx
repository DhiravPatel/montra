import { Link } from 'react-router';
import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { policyPath } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { frequencyLabel } from '../labels';
import type { PremiumsPerYear } from '../types';

/** Premiums per year per currency (R6), every part shown: premium × times per year. */
export function PremiumsPerYearCard({ totals }: { totals: readonly PremiumsPerYear[] }) {
  const { t } = useI18n();
  if (totals.length === 0) return null;
  return (
    <Card title={t('insurance.perYear.title')}>
      <div className="space-y-5">
        {totals.map((total) => (
          <section
            key={total.currency}
            aria-label={t('insurance.perYear.inCurrency', { currency: total.currency })}
          >
            <div className="rounded-lg bg-surface-muted p-4">
              <p className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
                {total.currency}
              </p>
              <MoneyText
                money={total.total}
                className="mt-1.5 block text-2xl font-bold tracking-tight text-fg"
              />
            </div>
            {total.parts.length > 0 ? (
              <ul className="mt-3 divide-y divide-line text-sm">
                {total.parts.map((part) => (
                  <li
                    key={part.policy_id}
                    className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-2"
                  >
                    <Link
                      to={policyPath(part.policy_id)}
                      className="font-medium text-accent underline-offset-4 hover:underline"
                    >
                      {part.label}
                    </Link>
                    <span className="tabular-nums text-fg">
                      <MoneyText money={part.premium} /> × {part.times_per_year} (
                      {t(frequencyLabel[part.frequency])}) = <MoneyText money={part.per_year} />
                    </span>
                  </li>
                ))}
              </ul>
            ) : null}
            {total.single_premiums > 0 ? (
              <p className="mt-2 text-sm text-fg-muted">
                {t('insurance.perYear.singleLeftOut', { count: total.single_premiums })}
              </p>
            ) : null}
            <p className="mt-2 text-sm text-fg-muted">{total.formula}</p>
          </section>
        ))}
      </div>
    </Card>
  );
}
