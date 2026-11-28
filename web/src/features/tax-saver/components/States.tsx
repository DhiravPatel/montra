import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Skeleton } from '@/shared/components/Skeleton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { useTaxYears } from '../api';
import { taxErrorCode } from '../errors';
import { LimitsNotice } from './LimitsNotice';

/** "Locked" with when the snapshot was taken. */
export function LockedBadge() {
  const t = useT();
  return (
    <StatusBadge tone="info" icon="lock">
      {t('taxSaver.year.lockedBadge')}
    </StatusBadge>
  );
}

/**
 * The limits notice (FY, Act, disclaimer, review badge) of a year when the
 * screen's own read failed: taken from the list of years, so error and
 * not-found states still say which limits apply. Nothing when the year has
 * no table or the list is not loaded.
 */
export function YearLimits({ year }: { year: number }) {
  const years = useTaxYears();
  const item = years.data?.years.find((entry) => entry.limits.start_year === year);
  return item ? <LimitsNotice limits={item.limits} /> : null;
}

/** "Not found" (an unknown address, or an entry that is not yours: both answer 404). */
export function TaxNotFound({ titleAs = 'h2' }: { titleAs?: 'h2' | 'h3' | 'p' }) {
  const t = useT();
  return (
    <EmptyState
      titleAs={titleAs}
      icon="file-text"
      title={t('taxSaver.notFound')}
      description={t('taxSaver.notFoundBody')}
      action={<ButtonLink to={paths.taxSaver}>{t('taxSaver.backToOverview')}</ButtonLink>}
    />
  );
}

/**
 * Loading, not-found, unsupported-year, permission and error states of a
 * query. Anything a person may not see answers 404, so "not found" covers
 * entries that are someone else's too.
 */
export function TaxQueryState({
  isPending,
  error,
  retrying,
  onRetry,
  loadingLabel,
  errorTitle,
  titleAs = 'h2',
  notFound = false,
  year = null,
}: {
  isPending: boolean;
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
  loadingLabel: string;
  errorTitle: string;
  titleAs?: 'h2' | 'h3' | 'p';
  /** Show "entry not found" for a 404 (the entry pages). */
  notFound?: boolean;
  /** The year the screen is about: its limits are shown above an error. */
  year?: number | null;
}) {
  const t = useT();
  if (isPending) {
    return (
      <LoadingState label={loadingLabel}>
        <div className="space-y-3" aria-hidden="true">
          <Skeleton className="h-8 w-1/2" />
          <Skeleton className="h-32 w-full" />
        </div>
      </LoadingState>
    );
  }
  const state = queryErrorState({ error, retrying, onRetry, errorTitle, titleAs, notFound, t });
  if (year === null) return state;
  return (
    <div className="space-y-6">
      <YearLimits year={year} />
      {state}
    </div>
  );
}

function queryErrorState({
  error,
  retrying,
  onRetry,
  errorTitle,
  titleAs,
  notFound,
  t,
}: {
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
  errorTitle: string;
  titleAs: 'h2' | 'h3' | 'p';
  notFound: boolean;
  t: Translate;
}) {
  if (taxErrorCode(error) === 'tax_year_not_supported') {
    return (
      <EmptyState
        titleAs={titleAs}
        icon="calendar"
        title={t('taxSaver.unsupported.title')}
        description={t('taxSaver.unsupported.body')}
        action={<ButtonLink to={paths.taxSaver}>{t('taxSaver.backToOverview')}</ButtonLink>}
      />
    );
  }
  if (notFound && hasErrorCode(error, 'NOT_FOUND')) return <TaxNotFound titleAs={titleAs} />;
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
