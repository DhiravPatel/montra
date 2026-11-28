import { Link } from 'react-router';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { giftEventPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { eventIcon, eventTypeLabel } from '../labels';
import type { GiftEvent } from '../types';

/** One event: name, type, date, host, planned amount and whether a gift was given. */
export function EventRow({ event }: { event: GiftEvent }) {
  const { t, formatLocale } = useI18n();
  return (
    <li>
      <Link
        to={giftEventPath(event.id)}
        className="flex flex-wrap items-start justify-between gap-3 rounded-lg p-3 hover:bg-surface-muted"
      >
        <span className="flex min-w-0 items-start gap-2">
          <Icon name={eventIcon(event.event_type)} className="mt-1 size-4 shrink-0 text-fg-muted" />
          <span className="min-w-0">
            <span className="block font-semibold text-fg">{event.title}</span>
            <span className="block text-sm text-fg-muted">
              {t(eventTypeLabel[event.event_type])}
              {' · '}
              {formatLocalDate(event.event_date, formatLocale)}
              {event.host_family ? ` · ${event.host_family.name}` : ''}
              {event.side === 'ours' ? ` · ${t('gifts.event.ours')}` : ''}
            </span>
          </span>
        </span>
        <span className="flex items-center gap-2">
          {event.given_count > 0 ? (
            <StatusBadge tone="success" icon="check">
              {t('gifts.event.given')}
            </StatusBadge>
          ) : event.planned ? (
            <span className="text-sm text-fg-muted">
              {t('gifts.event.plannedShort')}{' '}
              <MoneyText money={event.planned} className="text-fg" />
            </span>
          ) : null}
          {event.side === 'ours' && event.received_count > 0 ? (
            <span className="text-sm text-fg-muted">
              {t('gifts.event.receivedCount', { count: event.received_count })}
            </span>
          ) : null}
        </span>
      </Link>
    </li>
  );
}
