import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { EmptyState, ErrorState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** "← Think Twice" (or another destination) above an item's pages. */
export function BackLink({ to = paths.thinkTwice, label }: { to?: string; label?: string }) {
  const t = useT();
  return (
    <p className="mb-2">
      <TextLink to={to}>
        <Icon name="arrow-left" className="me-1 inline size-4" />
        {label ?? t('thinkTwice.backToList')}
      </TextLink>
    </p>
  );
}

interface ItemLoadProblemProps {
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
}

/**
 * Why an item could not be shown. Anyone else's item answers 404, shown as
 * "not found" (never "forbidden"), so nothing is revealed about it.
 */
export function ItemLoadProblem({ error, retrying, onRetry }: ItemLoadProblemProps) {
  const t = useT();
  if (hasErrorCode(error, 'NOT_FOUND')) {
    return (
      <EmptyState
        titleAs="h2"
        icon="shopping-bag"
        title={t('thinkTwice.detail.notFound')}
        description={t('thinkTwice.detail.notFoundBody')}
        action={<ButtonLink to={paths.thinkTwice}>{t('thinkTwice.backToList')}</ButtonLink>}
      />
    );
  }
  if (hasErrorCode(error, 'FORBIDDEN')) return <PermissionDenied titleAs="h2" />;
  return (
    <ErrorState
      titleAs="h2"
      title={t('thinkTwice.detail.error')}
      error={error}
      retrying={retrying}
      onRetry={onRetry}
    />
  );
}
