import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { EmptyState, ErrorState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';

/** "← Price Book" (or another destination) above the area's pages. */
export function BackLink({ to = paths.priceBook, label }: { to?: string; label?: string }) {
  const t = useT();
  return (
    <p className="mb-2">
      <TextLink to={to}>
        <Icon name="arrow-left" className="me-1 inline size-4" />
        {label ?? t('priceBook.backToList')}
      </TextLink>
    </p>
  );
}

interface LoadProblemProps {
  error: unknown;
  retrying: boolean;
  onRetry: () => void;
  /** What could not be shown ("We couldn't load this product"). */
  title: string;
  notFoundTitle?: string;
  notFoundBody?: string;
}

/**
 * Why a record could not be shown. Anyone else's record answers 404, shown
 * as "not found" (never "forbidden"), so nothing is revealed about it.
 */
export function LoadProblem({
  error,
  retrying,
  onRetry,
  title,
  notFoundTitle,
  notFoundBody,
}: LoadProblemProps) {
  const t = useT();
  if (hasErrorCode(error, 'NOT_FOUND')) {
    return (
      <EmptyState
        titleAs="h2"
        icon="tag"
        title={notFoundTitle ?? t('priceBook.notFound.title')}
        description={notFoundBody ?? t('priceBook.notFound.body')}
        action={<ButtonLink to={paths.priceBook}>{t('priceBook.backToList')}</ButtonLink>}
      />
    );
  }
  if (hasErrorCode(error, 'FORBIDDEN')) return <PermissionDenied titleAs="h2" />;
  return (
    <ErrorState titleAs="h2" title={title} error={error} retrying={retrying} onRetry={onRetry} />
  );
}
