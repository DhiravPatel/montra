import { Link } from 'react-router';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { policyPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { policyKindIcon, policyKindLabel } from '../labels';
import type { Policy } from '../types';
import { PolicyStatusBadge } from './Badges';

/** Policies as rows: kind, insurer, cover, next premium and status (icon + words). */
export function PolicyList({ policies }: { policies: readonly Policy[] }) {
  const { t, formatLocale } = useI18n();
  return (
    <ul className="divide-y divide-line">
      {policies.map((policy) => (
        <li
          key={policy.id}
          className="flex flex-wrap items-center gap-x-4 gap-y-2 py-3.5 first:pt-0 last:pb-0"
        >
          <span
            aria-hidden="true"
            className="flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted text-fg-muted"
          >
            <Icon name={policyKindIcon[policy.kind]} className="size-5" />
          </span>
          <div className="min-w-0 flex-1">
            <Link
              to={policyPath(policy.id)}
              className="font-semibold text-accent underline-offset-4 hover:underline"
            >
              {policy.label}
            </Link>
            <p className="text-sm text-fg-muted">
              {[
                t(policyKindLabel[policy.kind]),
                policy.insurer_label,
                policy.ref_last4
                  ? t('insurance.policy.refShort', { last4: policy.ref_last4 })
                  : null,
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
            <p className="text-sm text-fg-muted">
              {policy.next_due_on
                ? t('insurance.policy.nextDue', {
                    date: formatLocalDate(policy.next_due_on, formatLocale),
                  })
                : policy.term.premium
                  ? t('insurance.policy.allPaid')
                  : t('insurance.policy.noPremium')}
              {policy.term.end_on
                ? ` · ${t('insurance.policy.endsOn', { date: formatLocalDate(policy.term.end_on, formatLocale) })}`
                : ` · ${t('insurance.policy.noEnd')}`}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <PolicyStatusBadge status={policy.status} />
            {policy.term_ended &&
            policy.status !== 'matured' &&
            policy.status !== 'closed' &&
            policy.status !== 'surrendered' &&
            policy.status !== 'claimed_out' ? (
              <StatusBadge tone="warning" icon="flag">
                {t('insurance.policy.termEnded')}
              </StatusBadge>
            ) : null}
            {policy.term.cover ? (
              <MoneyText money={policy.term.cover} className="font-semibold text-fg tabular-nums" />
            ) : null}
          </div>
        </li>
      ))}
    </ul>
  );
}
