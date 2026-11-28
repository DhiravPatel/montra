import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Skeleton } from '@/shared/components/Skeleton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { loanStateLook } from '../labels';
import type { LoanState } from '../types';

export function LoanStateBadge({ state }: { state: LoanState }) {
  const t = useT();
  const look = loanStateLook[state];
  return (
    <StatusBadge tone={look.tone} icon={look.icon}>
      {t(look.label)}
    </StatusBadge>
  );
}

/**
 * Loading, not-found, permission and error states of a query. Anything a
 * person may not see answers 404, so "not found" covers loans that are
 * someone else's too.
 */
export function QueryState({
  isPending,
  error,
  retrying,
  onRetry,
  loadingLabel,
  errorTitle,
  titleAs = 'h2',
  notFound = false,
}: {
  isPending: boolean;
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
  loadingLabel: string;
  errorTitle: string;
  titleAs?: 'h2' | 'h3' | 'p';
  /** Show "loan not found" for a 404 (the loan page). */
  notFound?: boolean;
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
  if (notFound && hasErrorCode(error, 'NOT_FOUND')) {
    return (
      <EmptyState
        titleAs={titleAs}
        icon="landmark"
        title={t('loans.notFound')}
        description={t('loans.notFoundBody')}
        action={<ButtonLink to={paths.loans}>{t('loans.backToList')}</ButtonLink>}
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
