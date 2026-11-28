import { ButtonLink } from '@/shared/components/Button';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { hasErrorCode } from '@/shared/api/errors';
import { paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { isUnknownPeriod, recapOpensOn } from '../errors';

function BackToOverview() {
  const { t } = useI18n();
  return <ButtonLink to={paths.yearInReview}>{t('yearInReview.backToOverview')}</ButtonLink>;
}

/**
 * Loading, not-open-yet, unknown-period, permission and error states of a
 * Year in Review query. A recap that has not opened yet says when it opens.
 */
export function RecapQueryState({
  isPending,
  error,
  retrying,
  onRetry,
  loadingLabel,
  errorTitle,
  titleAs = 'h2',
}: {
  isPending: boolean;
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
  loadingLabel: string;
  errorTitle: string;
  titleAs?: 'h2' | 'h3' | 'p';
}) {
  const { t, formatLocale } = useI18n();
  if (isPending) {
    return (
      <LoadingState label={loadingLabel}>
        <div className="space-y-3" aria-hidden="true">
          <Skeleton className="h-8 w-1/2" />
          <Skeleton className="h-48 w-full" />
        </div>
      </LoadingState>
    );
  }
  const opensOn = recapOpensOn(error);
  if (opensOn !== null) {
    return (
      <EmptyState
        titleAs={titleAs}
        icon="calendar"
        title={t('yearInReview.recap.notOpen.title')}
        description={
          opensOn
            ? t('yearInReview.recap.notOpen.body', {
                date: formatLocalDate(opensOn, formatLocale, 'long'),
              })
            : t('yearInReview.recap.notOpen.bodyNoDate')
        }
        action={<BackToOverview />}
      />
    );
  }
  if (isUnknownPeriod(error)) {
    return (
      <EmptyState
        titleAs={titleAs}
        icon="search"
        title={t('yearInReview.recap.unknown.title')}
        description={t('yearInReview.recap.unknown.body')}
        action={<BackToOverview />}
      />
    );
  }
  if (hasErrorCode(error, 'FORBIDDEN')) return <PermissionDenied titleAs={titleAs} />;
  return (
    <ErrorState
      titleAs={titleAs}
      title={errorTitle}
      error={error}
      retrying={retrying}
      onRetry={onRetry}
    />
  );
}
