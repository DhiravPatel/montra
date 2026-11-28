import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { kittyPath, paths } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useMyKitties } from '../api';
import { WidgetCard } from '../components/WidgetCard';

const SHOWN = 5;

/**
 * Kitties (§9 widget `kitty`): my open kitties across groups with cash on
 * hand and my position (each in its own currency, never added together).
 * Loads its own data.
 */
export function KittyWidget({ title }: { title: string }) {
  const { t } = useI18n();
  const kitties = useMyKitties();
  const scope = t('dashboard.kitty.scope');
  if (kitties.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.kitty.loading')}>
          <Skeleton className="h-16 w-full" aria-hidden="true" />
        </LoadingState>
      </WidgetCard>
    );
  }
  if (kitties.isError) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        {hasErrorCode(kitties.error, 'FORBIDDEN') ? (
          <PermissionDenied titleAs="p" />
        ) : (
          <ErrorState
            titleAs="p"
            title={t('dashboard.kitty.error')}
            error={kitties.error}
            retrying={kitties.isFetching}
            onRetry={() => {
              void kitties.refetch();
            }}
          />
        )}
      </WidgetCard>
    );
  }
  if (kitties.data.length === 0) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="wallet"
          title={t('dashboard.kitty.empty')}
          description={t('dashboard.kitty.emptyBody')}
          action={
            <ButtonLink to={paths.groups} size="sm">
              {t('dashboard.kitty.open')}
            </ButtonLink>
          }
        />
      </WidgetCard>
    );
  }
  const shown = kitties.data.slice(0, SHOWN);
  const more = kitties.data.length - shown.length;
  return (
    <WidgetCard
      title={title}
      scopeLabel={scope}
      drillDown={{ to: paths.groups, label: t('dashboard.kitty.open') }}
    >
      <ul className="divide-y divide-line">
        {shown.map((kitty) => (
          <li key={kitty.id} className="space-y-1 py-3.5 first:pt-0 last:pb-0">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <Link
                to={kittyPath(kitty.group_id, kitty.id)}
                className="font-semibold text-fg underline-offset-4 hover:underline"
              >
                {kitty.name}
              </Link>
              <span className="text-sm text-fg-muted">{kitty.group_name}</span>
            </div>
            <dl className="flex flex-wrap gap-x-4 gap-y-1 text-sm">
              <div className="flex gap-1">
                <dt className="text-fg-muted">{t('dashboard.kitty.cash')}</dt>
                <dd>
                  <MoneyText money={kitty.cash_on_hand} />
                </dd>
              </div>
              {kitty.my_role !== 'viewer' ? (
                <div className="flex gap-1">
                  <dt className="text-fg-muted">{t('dashboard.kitty.position')}</dt>
                  <dd>
                    <MoneyText money={kitty.my_net} emphasis="signed" />
                  </dd>
                </div>
              ) : null}
            </dl>
            {kitty.my_role === 'holder' ? (
              <p className="flex items-center gap-2 text-sm text-fg">
                <Icon name="wallet" className="size-4 shrink-0 text-fg-muted" />
                {t('dashboard.kitty.holding')}
                {kitty.to_confirm > 0
                  ? ` · ${t('dashboard.kitty.toConfirm', { count: kitty.to_confirm })}`
                  : ''}
              </p>
            ) : null}
          </li>
        ))}
      </ul>
      {more > 0 ? (
        <p className="mt-3 text-sm text-fg-muted">{t('dashboard.kitty.more', { count: more })}</p>
      ) : null}
    </WidgetCard>
  );
}
