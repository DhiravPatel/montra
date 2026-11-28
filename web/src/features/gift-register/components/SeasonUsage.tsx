import { MoneyText } from '@/shared/components/MoneyText';
import { ProgressMeter } from '@/shared/components/ProgressMeter';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useT } from '@/shared/i18n/I18nContext';
import type { GiftSeason } from '../types';

/** A season's use per currency: given + planned against the budget, with the 80 % / 100 % levels. */
export function SeasonUsage({ season }: { season: GiftSeason }) {
  const t = useT();
  const money = useFormatMoney();
  if (season.usage.length === 0) {
    return <p className="text-sm text-fg-muted">{t('gifts.season.nothingYet')}</p>;
  }
  return (
    <ul className="space-y-4">
      {season.usage.map((u) => {
        const pct = u.percent_bp ?? 0;
        const reached100 = u.reached.includes(100);
        const reached80 = u.reached.includes(80);
        return (
          <li key={u.currency} className="space-y-2">
            {u.budget ? (
              <ProgressMeter
                percentBp={pct}
                label={t('gifts.season.meter', { name: season.name, currency: u.currency })}
                valueText={t('gifts.season.meterText', {
                  used: money(u.used),
                  budget: money(u.budget),
                })}
                tone={reached100 ? 'danger' : reached80 ? 'warning' : 'accent'}
              />
            ) : null}
            <p className="text-sm text-fg">
              {u.budget
                ? t('gifts.season.usedOf', { used: money(u.used), budget: money(u.budget) })
                : t('gifts.season.usedNoBudget', { used: money(u.used) })}
            </p>
            <p className="text-sm text-fg-muted">
              {t('gifts.season.given')} <MoneyText money={u.given} /> · {t('gifts.season.planned')}{' '}
              <MoneyText money={u.planned} />
              {u.remaining ? (
                <>
                  {' · '}
                  {t('gifts.season.left')} <MoneyText money={u.remaining} emphasis="signed" />
                </>
              ) : null}
            </p>
            {reached100 ? (
              <StatusBadge tone="danger" icon="alert-triangle">
                {t('gifts.season.reached100')}
              </StatusBadge>
            ) : reached80 ? (
              <StatusBadge tone="warning" icon="alert-circle">
                {t('gifts.season.reached80')}
              </StatusBadge>
            ) : null}
          </li>
        );
      })}
    </ul>
  );
}
