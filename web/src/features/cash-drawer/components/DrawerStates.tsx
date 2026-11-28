import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { accountPath, paths } from '@/shared/config/paths';
import { domainRuleCode } from '@/shared/finance/domainErrors';
import { useI18n } from '@/shared/i18n/I18nContext';

export function DrawerSkeleton() {
  return (
    <div className="space-y-6" aria-hidden="true">
      <Skeleton className="h-9 w-1/2" />
      <Skeleton className="h-40 w-full" />
      <Skeleton className="h-64 w-full" />
    </div>
  );
}

/** Loading, not-found, not-a-cash-account, permission and error states of a drawer. */
export function DrawerQueryState({
  accountId,
  isPending,
  error,
  retrying,
  onRetry,
}: {
  accountId: string;
  isPending: boolean;
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
}) {
  const { t } = useI18n();
  if (isPending) {
    return (
      <LoadingState label={t('cashDrawer.loading')}>
        <DrawerSkeleton />
      </LoadingState>
    );
  }
  if (hasErrorCode(error, 'NOT_FOUND')) {
    return (
      <EmptyState
        titleAs="h2"
        icon="wallet"
        title={t('cashDrawer.notFound')}
        description={t('cashDrawer.notFoundBody')}
        action={<ButtonLink to={paths.accounts}>{t('cashDrawer.toAccounts')}</ButtonLink>}
      />
    );
  }
  if (domainRuleCode(error)?.code === 'not_cash_account') {
    return (
      <EmptyState
        titleAs="h2"
        icon="wallet"
        title={t('cashDrawer.notCash')}
        description={t('cashDrawer.notCashBody')}
        action={<ButtonLink to={accountPath(accountId)}>{t('cashDrawer.toAccount')}</ButtonLink>}
      />
    );
  }
  if (hasErrorCode(error, 'FORBIDDEN')) return <PermissionDenied titleAs="h2" />;
  return (
    <ErrorState
      titleAs="h2"
      title={t('cashDrawer.error')}
      error={error}
      retrying={retrying}
      onRetry={onRetry}
    />
  );
}
