import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

export function DetailSkeleton() {
  return (
    <div className="space-y-6" aria-hidden="true">
      <Skeleton className="h-9 w-1/2" />
      <Skeleton className="h-40 w-full" />
      <Skeleton className="h-64 w-full" />
    </div>
  );
}

/**
 * Loading, not-found, permission and error states of a record. Anything a
 * person may not see answers 404, so "not found" also covers records that
 * are someone else's.
 */
export function RecordQueryState({
  isPending,
  error,
  retrying,
  onRetry,
  loadingLabel,
  errorTitle,
}: {
  isPending: boolean;
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
  loadingLabel: string;
  errorTitle: string;
}) {
  const t = useT();
  if (isPending) {
    return (
      <LoadingState label={loadingLabel}>
        <DetailSkeleton />
      </LoadingState>
    );
  }
  if (hasErrorCode(error, 'NOT_FOUND')) {
    return (
      <EmptyState
        titleAs="h2"
        icon="handshake"
        title={t('lendBorrow.notFound')}
        description={t('lendBorrow.notFoundBody')}
        action={<ButtonLink to={paths.lendBorrow}>{t('lendBorrow.backHome')}</ButtonLink>}
      />
    );
  }
  if (hasErrorCode(error, 'FORBIDDEN')) return <PermissionDenied titleAs="h2" />;
  return (
    <ErrorState
      titleAs="h2"
      title={errorTitle}
      error={error}
      retrying={retrying}
      onRetry={onRetry}
    />
  );
}
