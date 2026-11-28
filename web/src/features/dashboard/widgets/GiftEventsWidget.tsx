import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { giftEventPath, paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useGiftUpcoming } from '../api';
import { WidgetCard } from '../components/WidgetCard';

/**
 * Gift Register (§9 widget `gift_events`): upcoming gift events in the next
 * 30 days with their planned amounts per currency (never added across
 * currencies). Condolence events show no celebratory icon. Loads its own data.
 */
export function GiftEventsWidget({ title }: { title: string }) {
  const { t, formatLocale } = useI18n();
  const upcoming = useGiftUpcoming();
  const scope = t('dashboard.giftEvents.scope');
  if (upcoming.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.giftEvents.loading')}>
          <Skeleton className="h-16 w-full" aria-hidden="true" />
        </LoadingState>
      </WidgetCard>
    );
  }
  if (upcoming.isError) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        {hasErrorCode(upcoming.error, 'FORBIDDEN') ? (
          <PermissionDenied titleAs="p" />
        ) : (
          <ErrorState
            titleAs="p"
            title={t('dashboard.giftEvents.error')}
            error={upcoming.error}
            retrying={upcoming.isFetching}
            onRetry={() => {
              void upcoming.refetch();
            }}
          />
        )}
      </WidgetCard>
    );
  }
  const data = upcoming.data;
  if (data.count === 0) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="gift"
          title={t('dashboard.giftEvents.empty')}
          description={t('dashboard.giftEvents.emptyBody')}
          action={
            <ButtonLink to={paths.gifts} size="sm">
              {t('dashboard.giftEvents.open')}
            </ButtonLink>
          }
        />
      </WidgetCard>
    );
  }
  const more = data.count - data.events.length;
  return (
    <WidgetCard
      title={title}
      scopeLabel={scope}
      drillDown={{ to: paths.gifts, label: t('dashboard.giftEvents.open') }}
    >
      <div className="space-y-4">
        <ul className="space-y-1">
          {data.events.map((event) => (
            <li key={event.id}>
              <Link
                to={giftEventPath(event.id)}
                className="-mx-2 flex flex-wrap items-center justify-between gap-3 rounded-lg p-2 transition-colors hover:bg-surface-muted motion-reduce:transition-none"
              >
                <span className="flex min-w-0 items-center gap-3">
                  <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-accent-soft text-accent">
                    <Icon name={event.quiet ? 'calendar' : 'gift'} className="size-4" />
                  </span>
                  <span className="min-w-0">
                    <span className="block truncate font-semibold text-fg">{event.title}</span>
                    <span className="block text-sm text-fg-muted">
                      {formatLocalDate(event.event_date, formatLocale)}
                      {' · '}
                      {event.days_from_today === 0
                        ? t('dashboard.giftEvents.today')
                        : t('dashboard.giftEvents.inDays', { count: event.days_from_today })}
                    </span>
                  </span>
                </span>
                {event.planned && event.given_count === 0 ? (
                  <MoneyText money={event.planned} className="shrink-0 font-semibold text-fg" />
                ) : null}
              </Link>
            </li>
          ))}
        </ul>
        {more > 0 ? (
          <p className="text-sm text-fg-muted">{t('dashboard.giftEvents.more', { count: more })}</p>
        ) : null}
        {data.planned.length > 0 ? (
          <div className="rounded-lg bg-surface-muted p-4">
            <p className="text-sm font-medium text-fg-muted">{t('dashboard.giftEvents.planned')}</p>
            <ul className="mt-1 space-y-1">
              {data.planned.map((m) => (
                <li key={m.currency}>
                  <MoneyText money={m} className="text-2xl font-bold tracking-tight text-fg" />
                </li>
              ))}
            </ul>
          </div>
        ) : null}
      </div>
    </WidgetCard>
  );
}
