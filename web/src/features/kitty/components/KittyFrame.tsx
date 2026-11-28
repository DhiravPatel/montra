import type { ReactNode } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { useT } from '@/shared/i18n/I18nContext';
import { GroupSubNav } from '@/features/groups/components/GroupSubNav';
import { useKittyGroup } from '../api';
import type { GroupDetail } from '../types';

interface KittyFrameProps {
  groupId: string;
  /** The page's h1 (never in the document title when it is user text). */
  title: string;
  description?: ReactNode;
  back?: { to: string; label: string };
  actions?: (group: GroupDetail) => ReactNode;
  children: (group: GroupDetail) => ReactNode;
}

/**
 * Frame for the kitty pages of a group: loads the group (members, role,
 * currency, status), shows the group's tabs, and the loading, not-found
 * (non-members get 404), permission and error states.
 */
export function KittyFrame({
  groupId,
  title,
  description,
  back,
  actions,
  children,
}: KittyFrameProps) {
  const t = useT();
  const query = useKittyGroup(groupId);
  const group = query.data;

  let body: ReactNode;
  if (query.isPending) {
    body = <LoadingState label={t('kitty.group.loading')} />;
  } else if (query.isError) {
    if (hasErrorCode(query.error, 'NOT_FOUND')) {
      body = (
        <EmptyState
          titleAs="h2"
          icon="users"
          title={t('kitty.group.notFound')}
          description={t('kitty.group.notFoundBody')}
          action={<ButtonLink to={paths.groups}>{t('kitty.group.backToGroups')}</ButtonLink>}
        />
      );
    } else if (hasErrorCode(query.error, 'FORBIDDEN')) {
      body = <PermissionDenied titleAs="h2" />;
    } else {
      body = (
        <ErrorState
          titleAs="h2"
          title={t('kitty.group.error')}
          error={query.error}
          retrying={query.isFetching}
          onRetry={() => {
            void query.refetch();
          }}
        />
      );
    }
  } else {
    body = (
      <>
        {query.data.status !== 'active' ? (
          <Alert tone="info" className="mb-6" title={t('kitty.group.archivedTitle')}>
            {t('kitty.group.archivedBody')}
          </Alert>
        ) : null}
        {children(query.data)}
      </>
    );
  }

  return (
    <>
      {back ? (
        <p className="mb-2">
          <TextLink to={back.to}>
            <Icon name="arrow-left" className="me-1 inline size-4" />
            {back.label}
          </TextLink>
        </p>
      ) : null}
      <PageHeader
        title={title}
        description={description ?? group?.name}
        actions={group && actions ? actions(group) : undefined}
      />
      {group ? <GroupSubNav groupId={groupId} /> : null}
      {body}
    </>
  );
}
