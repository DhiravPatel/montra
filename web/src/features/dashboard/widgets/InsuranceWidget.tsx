import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import { TextLink } from '@/shared/components/TextLink';
import { paths, policyPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { useInsuranceSummary } from '@/features/insurance/api';
import type { UpcomingPremium } from '@/features/insurance/types';
import { WidgetCard } from '../components/WidgetCard';

const stateLook: Readonly<
  Record<UpcomingPremium['state'], { label: MessageKey; icon: IconName; tone: Tone }>
> = {
  upcoming: { label: 'dashboard.insurance.state.upcoming', icon: 'calendar', tone: 'neutral' },
  due: { label: 'dashboard.insurance.state.due', icon: 'bell', tone: 'info' },
  in_grace: { label: 'dashboard.insurance.state.in_grace', icon: 'clock', tone: 'warning' },
  overdue: { label: 'dashboard.insurance.state.overdue', icon: 'alert-circle', tone: 'danger' },
};

/**
 * Premiums coming up (WAVE4 §2 widget `insurance`): each open policy's next
 * premium due within 30 days or already past due. Loads its own data.
 */
export function InsuranceWidget({ title }: { title: string }) {
  const { t, formatLocale } = useI18n();
  const summary = useInsuranceSummary();
  const scope = t('dashboard.insurance.scope');
  if (summary.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.insurance.loading')}>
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
            title={t('dashboard.insurance.error')}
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
  if (!data.has_policies) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="shield"
          title={t('dashboard.insurance.empty')}
          description={t('dashboard.insurance.emptyBody')}
          action={<ButtonLink to={paths.insuranceNew}>{t('dashboard.insurance.add')}</ButtonLink>}
        />
      </WidgetCard>
    );
  }
  return (
    <WidgetCard title={title} scopeLabel={scope}>
      {data.upcoming.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('dashboard.insurance.none')}</p>
      ) : (
        <ul className="divide-y divide-line">
          {data.upcoming.map((item) => {
            const look = stateLook[item.state];
            return (
              <li
                key={`${item.policy_id}-${item.due_on}`}
                className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-3 first:pt-0 last:pb-0"
              >
                <div className="min-w-0">
                  <Link
                    to={policyPath(item.policy_id)}
                    className="font-semibold text-accent underline-offset-4 hover:underline"
                  >
                    {item.label}
                  </Link>
                  <p className="text-sm text-fg-muted">
                    {t('dashboard.insurance.dueOn', {
                      date: formatLocalDate(item.due_on, formatLocale),
                    })}
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <StatusBadge tone={look.tone} icon={look.icon}>
                    {t(look.label)}
                  </StatusBadge>
                  <MoneyText money={item.amount} className="font-semibold text-fg tabular-nums" />
                </div>
              </li>
            );
          })}
        </ul>
      )}
      {data.more > 0 ? (
        <p className="mt-3 text-sm text-fg-muted">
          {t('dashboard.insurance.more', { count: data.more })}
        </p>
      ) : null}
      <p className="mt-3">
        <TextLink to={paths.insurance}>{t('dashboard.insurance.open')}</TextLink>
      </p>
    </WidgetCard>
  );
}
