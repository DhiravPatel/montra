import { Link } from 'react-router';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { renewalPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { daysLeftText, kindIcon, kindLabel, stateLook } from '../labels';
import type { RenewalDocument } from '../types';

/** One document in the list: what it is, whose, when it expires and its state. */
export function DocumentRow({ document }: { document: RenewalDocument }) {
  const { t, formatLocale } = useI18n();
  const look = stateLook[document.state];
  return (
    <li>
      <Link
        to={renewalPath(document.id)}
        className="flex items-center gap-4 rounded-lg px-3 py-3 hover:bg-surface-muted focus-visible:outline-2 focus-visible:outline-focus"
      >
        <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-accent-soft text-accent">
          <Icon name={kindIcon[document.kind]} className="size-5" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate font-semibold text-fg">{document.label}</span>
          <span className="block truncate text-sm text-fg-muted">
            {[
              t(kindLabel[document.kind]),
              document.holder_label,
              document.ref_last4 ? t('renewals.endingIn', { last4: document.ref_last4 }) : null,
            ]
              .filter(Boolean)
              .join(' · ')}
          </span>
        </span>
        <span className="shrink-0 text-end">
          <StatusBadge tone={look.tone}>{t(look.label)}</StatusBadge>
          <span className="mt-1 block text-sm text-fg-muted">
            {document.archived
              ? formatLocalDate(document.expires_on, formatLocale)
              : daysLeftText(document.days_left, t)}
          </span>
        </span>
      </Link>
    </li>
  );
}
