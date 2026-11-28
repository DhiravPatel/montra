import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import type { components } from '@/shared/api/schema';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { ownedItemPath, paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { useOwnershipSummary } from '../api';
import { WidgetCard } from '../components/WidgetCard';

type Soon = components['schemas']['OwnershipSoon'];

/** What ends (or is due) on an item; typed against the contract enum. */
const soonKindLabel: Readonly<Record<Soon['kind'], MessageKey>> = {
  return_window_end: 'dashboard.ownership.kind.return_window_end',
  warranty_end: 'dashboard.ownership.kind.warranty_end',
  extended_warranty_end: 'dashboard.ownership.kind.extended_warranty_end',
  insurance_end: 'dashboard.ownership.kind.insurance_end',
  service_due: 'dashboard.ownership.kind.service_due',
};

function SoonList({ label, entries }: { label: string; entries: readonly Soon[] }) {
  const { t, formatLocale } = useI18n();
  return (
    <section aria-label={label} className="space-y-2">
      <h3 className="text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">{label}</h3>
      <ul className="space-y-2">
        {entries.map((entry) => (
          <li key={`${entry.item_id}-${entry.kind}`}>
            <Link
              to={ownedItemPath(entry.item_id)}
              className="flex min-h-11 items-start gap-2 rounded-md text-sm text-fg underline-offset-4 hover:underline"
            >
              <Icon
                name={entry.kind === 'service_due' ? 'wrench' : 'shield'}
                className="mt-0.5 size-4 shrink-0 text-fg-muted"
              />
              <span className="min-w-0">
                <span className="block truncate font-semibold">{entry.name}</span>
                <span className="block text-fg-muted">
                  {entry.on
                    ? t('dashboard.ownership.on', {
                        what: t(soonKindLabel[entry.kind]),
                        date: formatLocalDate(entry.on, formatLocale),
                      })
                    : t('dashboard.ownership.byUsage')}
                </span>
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

/**
 * Things I Own (§9 widget `ownership`): return windows, warranties and
 * cover ending in the next 60 days, and services due. Loads its own data.
 */
export function OwnershipWidget({ title }: { title: string }) {
  const { t } = useI18n();
  const summary = useOwnershipSummary();
  const scope = t('dashboard.ownership.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.ownership.loading')}>
          <Skeleton className="h-16 w-full" aria-hidden="true" />
        </LoadingState>
      </WidgetCard>
    );
  }
  if (summary.isError) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        {hasErrorCode(summary.error, 'FORBIDDEN') ? (
          <PermissionDenied titleAs="p" />
        ) : (
          <ErrorState
            titleAs="p"
            title={t('dashboard.ownership.error')}
            error={summary.error}
            retrying={summary.isFetching}
            onRetry={() => {
              void summary.refetch();
            }}
          />
        )}
      </WidgetCard>
    );
  }
  const data = summary.data;
  if (data.active === 0) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="package"
          title={t('dashboard.ownership.empty')}
          description={t('dashboard.ownership.emptyBody')}
          action={
            <ButtonLink to={paths.thingsIOwnNew} size="sm">
              {t('dashboard.ownership.add')}
            </ButtonLink>
          }
        />
      </WidgetCard>
    );
  }
  return (
    <WidgetCard
      title={title}
      scopeLabel={scope}
      drillDown={{ to: paths.thingsIOwn, label: t('dashboard.ownership.open') }}
    >
      <div className="space-y-4">
        <p className="text-sm text-fg">
          {t('dashboard.ownership.counts', { count: data.active })}
          {data.returnable > 0
            ? ` · ${t('dashboard.ownership.returnable', { count: data.returnable })}`
            : ''}
          {data.in_repair > 0
            ? ` · ${t('dashboard.ownership.inRepair', { count: data.in_repair })}`
            : ''}
        </p>
        {data.coverage_ending.length > 0 ? (
          <SoonList
            label={t('dashboard.ownership.coverageEnding')}
            entries={data.coverage_ending}
          />
        ) : (
          <p className="text-sm text-fg-muted">{t('dashboard.ownership.noCoverageEnding')}</p>
        )}
        {data.service_due.length > 0 ? (
          <SoonList label={t('dashboard.ownership.serviceDue')} entries={data.service_due} />
        ) : (
          <p className="text-sm text-fg-muted">{t('dashboard.ownership.noServiceDue')}</p>
        )}
      </div>
    </WidgetCard>
  );
}
