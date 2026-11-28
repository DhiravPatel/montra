import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';

/** Loading, not-found (anything not yours answers 404), permission and error states of a claim. */
export function ClaimQueryState({
  isPending,
  error,
  retrying,
  onRetry,
}: {
  isPending: boolean;
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
}) {
  const { t } = useI18n();
  if (isPending) {
    return (
      <LoadingState label={t('claims.loading')}>
        <div className="space-y-6" aria-hidden="true">
          <Skeleton className="h-9 w-1/2" />
          <Skeleton className="h-40 w-full" />
          <Skeleton className="h-64 w-full" />
        </div>
      </LoadingState>
    );
  }
  if (hasErrorCode(error, 'NOT_FOUND')) {
    return (
      <EmptyState
        titleAs="h2"
        icon="receipt"
        title={t('claims.notFound')}
        description={t('claims.notFoundBody')}
        action={<ButtonLink to={paths.claims}>{t('claims.toList')}</ButtonLink>}
      />
    );
  }
  if (hasErrorCode(error, 'FORBIDDEN')) return <PermissionDenied titleAs="h2" />;
  return (
    <ErrorState
      titleAs="h2"
      title={t('claims.error')}
      error={error}
      retrying={retrying}
      onRetry={onRetry}
    />
  );
}
