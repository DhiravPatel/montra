import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Skeleton } from '@/shared/components/Skeleton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { cardStatusLook } from '../labels';
import type { CardStatus } from '../types';

/** A cycle's status as a chip: text and icon, never color alone. */
export function CardStatusChip({ status }: { status: CardStatus }) {
  const t = useT();
  const look = cardStatusLook[status];
  return (
    <StatusBadge tone={look.tone} icon={look.icon}>
      {t(look.label)}
    </StatusBadge>
  );
}

/**
 * What "paid late" means: the minimum was reached only after the due date,
 * so the bank may still charge a late fee and interest. Nothing for any
 * other status.
 */
export function PaidLateNote({ status }: { status: CardStatus }) {
  const t = useT();
  if (status !== 'paid_late') return null;
  return <p className="text-sm text-fg">{t('creditCards.status.paid_lateHelp')}</p>;
}

/** The "estimate" label shown beside any figure Montra worked out without a statement. */
export function EstimateBadge() {
  const t = useT();
  return (
    <StatusBadge tone="neutral" icon="info">
      {t('creditCards.estimate.badge')}
    </StatusBadge>
  );
}

/**
 * Loading, not-found, permission and error states of a query. Anything a
 * person may not see answers 404, so "not found" covers someone else's
 * cards too.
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
  /** Show "card not found" for a 404 (the card pages). */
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
        icon="credit-card"
        title={t('creditCards.notFound')}
        description={t('creditCards.notFoundBody')}
        action={<ButtonLink to={paths.cards}>{t('creditCards.backToList')}</ButtonLink>}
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
