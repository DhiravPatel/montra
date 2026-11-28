import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { groupKittiesPath } from '@/shared/config/paths';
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
 * Loading, not-found, permission and error states of a kitty. Anything a
 * person may not see answers 404 (someone else's draft, another group's
 * kitty), so "not found" also covers kitties that aren't theirs to see.
 */
export function KittyQueryState({
  groupId,
  isPending,
  error,
  retrying,
  onRetry,
  notFound = false,
}: {
  groupId: string;
  /** The kitty belongs to another group than the URL names. */
  notFound?: boolean;
  isPending: boolean;
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
}) {
  const t = useT();
  if (isPending) {
    return (
      <LoadingState label={t('kitty.detail.loading')}>
        <DetailSkeleton />
      </LoadingState>
    );
  }
  if (notFound || hasErrorCode(error, 'NOT_FOUND')) {
    return (
      <EmptyState
        titleAs="h2"
        icon="wallet"
        title={t('kitty.notFound')}
        description={t('kitty.notFoundBody')}
        action={<ButtonLink to={groupKittiesPath(groupId)}>{t('kitty.backToList')}</ButtonLink>}
      />
    );
  }
  if (hasErrorCode(error, 'FORBIDDEN')) return <PermissionDenied titleAs="h2" />;
  return (
    <ErrorState
      titleAs="h2"
      title={t('kitty.detail.error')}
      error={error}
      retrying={retrying}
      onRetry={onRetry}
    />
  );
}
