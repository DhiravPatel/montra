import type { ReactNode } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { useImportGroup } from '../api';
import type { GroupDetail } from '../types';

/**
 * Loads the group for the import pages and shows the loading, not-found
 * (non-members get 404), permission and error states; renders `children`
 * once loaded.
 */
export function GroupFrame({
  groupId,
  title,
  children,
}: {
  groupId: string;
  /** Page heading while the group can't be shown (never the group's name). */
  title: string;
  children: (group: GroupDetail) => ReactNode;
}) {
  const t = useT();
  const query = useImportGroup(groupId);
  if (query.isSuccess) return children(query.data);

  let problem;
  if (query.isPending) {
    problem = (
      <LoadingState label={t('splitwise.groupLoading')}>
        <div className="space-y-6" aria-hidden="true">
          <Skeleton className="h-11 w-full" />
          <Skeleton className="h-64 w-full" />
        </div>
      </LoadingState>
    );
  } else if (hasErrorCode(query.error, 'NOT_FOUND')) {
    problem = (
      <EmptyState
        titleAs="h2"
        icon="users"
        title={t('splitwise.groupNotFound')}
        description={t('splitwise.groupNotFoundBody')}
        action={<ButtonLink to={paths.groups}>{t('splitwise.backToGroups')}</ButtonLink>}
      />
    );
  } else if (hasErrorCode(query.error, 'FORBIDDEN')) {
    problem = <PermissionDenied titleAs="h2" />;
  } else {
    problem = (
      <ErrorState
        titleAs="h2"
        title={t('splitwise.groupError')}
        error={query.error}
        retrying={query.isFetching}
        onRetry={() => {
          void query.refetch();
        }}
      />
    );
  }
  return (
    <>
      <p className="mb-2">
        <TextLink to={paths.groups}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('splitwise.backToGroups')}
        </TextLink>
      </p>
      <PageHeader title={title} />
      {problem}
    </>
  );
}
