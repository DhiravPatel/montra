import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

interface QueryProblemProps {
  isPending: boolean;
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
  loadingLabel: string;
  errorTitle: string;
  /** Shown for 404: the record does not exist or is outside your registers. */
  notFoundTitle?: string;
}

/**
 * Loading, not found (anything outside a register you own or co-edit answers
 * 404 and looks the same as a record that never existed), permission and
 * error states for one query.
 */
export function QueryProblem({
  isPending,
  error,
  retrying,
  onRetry,
  loadingLabel,
  errorTitle,
  notFoundTitle,
}: QueryProblemProps) {
  const t = useT();
  if (isPending) return <LoadingState label={loadingLabel} />;
  if (hasErrorCode(error, 'NOT_FOUND')) {
    return (
      <EmptyState
        titleAs="h2"
        icon="search"
        title={notFoundTitle ?? t('gifts.notFound')}
        description={t('gifts.notFoundBody')}
        action={<ButtonLink to={paths.gifts}>{t('gifts.backHome')}</ButtonLink>}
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
