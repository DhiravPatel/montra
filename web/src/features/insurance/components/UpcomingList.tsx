import { Link } from 'react-router';
import { MoneyText } from '@/shared/components/MoneyText';
import { policyPath } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { policyKindLabel } from '../labels';
import type { UpcomingPremium } from '../types';
import { dueLine } from '../dueLine';
import { DueStateBadge } from './Badges';

/** Premiums coming up, soonest first (the overview and the dashboard widget). */
export function UpcomingList({ items }: { items: readonly UpcomingPremium[] }) {
  const { t, formatLocale } = useI18n();
  return (
    <ul className="divide-y divide-line">
      {items.map((item) => (
        <li
          key={`${item.policy_id}-${item.due_on}`}
          className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3.5 first:pt-0 last:pb-0"
        >
          <div className="min-w-0">
            <Link
              to={policyPath(item.policy_id)}
              className="font-semibold text-accent underline-offset-4 hover:underline"
            >
              {item.label}
            </Link>
            <p className="text-sm text-fg-muted">
              {[t(policyKindLabel[item.kind]), item.insurer_label].filter(Boolean).join(' · ')}
            </p>
            <p className="text-sm text-fg-muted">{dueLine(item, t, formatLocale)}</p>
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <DueStateBadge state={item.state} />
            <MoneyText money={item.amount} className="font-semibold text-fg tabular-nums" />
          </div>
        </li>
      ))}
    </ul>
  );
}
