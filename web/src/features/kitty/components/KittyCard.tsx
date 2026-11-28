import { Link } from 'react-router';
import { MoneyText } from '@/shared/components/MoneyText';
import { ProgressMeter } from '@/shared/components/ProgressMeter';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { kittyPath } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { stateLook } from '../labels';
import { initials, usePersonName } from '../person';
import { shareBp } from '../progress';
import type { Kitty } from '../types';

/** A holder's avatar: initials in a circle (no photos), with the name for screen readers. */
export function HolderAvatar({ name }: { name: string }) {
  return (
    <span
      aria-hidden="true"
      className="inline-flex size-9 shrink-0 items-center justify-center rounded-full bg-accent-soft text-sm font-semibold text-accent"
    >
      {initials(name)}
    </span>
  );
}

/**
 * A kitty card (spec §1.10): name, holder, cash on hand and confirmed
 * contributions against pledges ("3 of 6 have paid", never who).
 */
export function KittyCard({ kitty }: { kitty: Kitty }) {
  const t = useT();
  const name = usePersonName();
  const look = stateLook[kitty.state];
  const holder = name(kitty.holder);
  return (
    <article
      aria-labelledby={`kitty-${kitty.id}`}
      className="flex h-full flex-col gap-4 rounded-lg bg-surface-muted p-4 sm:p-5"
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1">
          <h3 id={`kitty-${kitty.id}`} className="text-base font-bold tracking-tight text-fg">
            <Link
              to={kittyPath(kitty.group_id, kitty.id)}
              className="break-words underline-offset-4 hover:underline"
            >
              {kitty.name}
            </Link>
          </h3>
          <div className="flex flex-wrap gap-2">
            <StatusBadge tone={look.tone} icon={look.icon}>
              {t(look.label)}
            </StatusBadge>
            {kitty.low_balance ? (
              <StatusBadge tone="warning" icon="alert-triangle">
                {t('kitty.lowBalance')}
              </StatusBadge>
            ) : null}
            {kitty.repeat === 'monthly' ? (
              <StatusBadge tone="neutral" icon="repeat">
                {t('kitty.monthly')}
              </StatusBadge>
            ) : null}
          </div>
        </div>
        <div className="shrink-0 text-end">
          <p className="text-sm font-medium text-fg-muted">{t('kitty.cashOnHand')}</p>
          <MoneyText
            money={kitty.cash_on_hand}
            className="text-2xl font-bold tracking-tight text-fg"
          />
        </div>
      </div>
      <p className="flex items-center gap-2 text-sm text-fg">
        <HolderAvatar name={holder} />
        <span>
          {kitty.holder_accepted
            ? t('kitty.heldBy', { name: holder })
            : t('kitty.waitingFor', { name: name(kitty.holder, true) })}
        </span>
      </p>
      <div className="space-y-1">
        <ProgressMeter
          size="sm"
          label={t('kitty.progressLabel')}
          percentBp={shareBp(kitty.confirmed, kitty.pledged)}
          valueText={t('kitty.paidCount', {
            paid: kitty.paid_count,
            count: kitty.pledged_count,
          })}
          tone="success"
        />
        <p className="flex flex-wrap justify-between gap-2 text-sm text-fg-muted">
          <span>
            {t('kitty.paidCount', { paid: kitty.paid_count, count: kitty.pledged_count })}
          </span>
          <span>
            <MoneyText money={kitty.confirmed} /> / <MoneyText money={kitty.pledged} />
          </span>
        </p>
      </div>
      {kitty.my_role !== 'viewer' ? (
        <p className="text-sm text-fg">
          {t('kitty.myPosition')}{' '}
          <MoneyText money={kitty.my_net} signDisplay="exceptZero" className="font-semibold" />
        </p>
      ) : null}
      {kitty.to_confirm > 0 ? (
        <p className="text-sm font-semibold text-fg">
          {t('kitty.toConfirmCount', { count: kitty.to_confirm })}
        </p>
      ) : null}
    </article>
  );
}
