import { useParams, useSearchParams } from 'react-router';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { groupPath, groupSplitwiseImportPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { GroupSubNav } from '@/features/groups/components/GroupSubNav';
import { GroupFrame } from '../components/GroupFrame';
import { HistoryList } from '../components/HistoryList';
import { ImportWizard } from '../components/ImportWizard';
import { UploadStep } from '../components/UploadStep';
import { isGroupAdmin } from '../people';
import type { GroupDetail } from '../types';

function ImportScreen({ group }: { group: GroupDetail }) {
  const t = useT();
  const me = useCurrentUser();
  const [search, setSearch] = useSearchParams();
  const batchId = search.get('batch') ?? '';
  const starting = !batchId && search.get('new') === '1';
  const isAdmin = isGroupAdmin(group);
  const canImport = isAdmin && group.status === 'active';

  const showHistory = () => {
    setSearch({});
  };
  const startNew = () => {
    setSearch({ new: '1' });
  };

  let body;
  if (batchId) {
    body = (
      <ImportWizard
        group={group}
        batchId={batchId}
        myId={me.id}
        isAdmin={isAdmin}
        onBack={showHistory}
      />
    );
  } else if (starting) {
    body = canImport ? (
      <UploadStep
        groupId={group.id}
        onCreated={(batch) => {
          setSearch({ batch: batch.id }, { replace: true });
        }}
        onCancel={showHistory}
      />
    ) : (
      <PermissionDenied titleAs="h2" description={t('splitwise.adminsOnly')} />
    );
  } else {
    body = (
      <HistoryList
        group={group}
        myId={me.id}
        isAdmin={isAdmin}
        canImport={canImport}
        onNew={startNew}
      />
    );
  }

  return (
    <>
      <p className="mb-2">
        <TextLink to={groupPath(group.id)}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('splitwise.backToGroup')}
        </TextLink>
      </p>
      <PageHeader
        title={t('splitwise.title')}
        description={group.name}
        actions={
          canImport && !batchId && !starting ? (
            <Button onClick={startNew}>
              <Icon name="upload" className="size-4" />
              {t('splitwise.new')}
            </Button>
          ) : undefined
        }
      />
      <GroupSubNav groupId={group.id} />
      {group.status !== 'active' ? (
        <Alert tone="info" className="mb-6" title={t('splitwise.archivedTitle')}>
          {t('splitwise.archivedBody')}
        </Alert>
      ) : null}
      {batchId || starting ? (
        <p className="mb-4">
          <TextLink to={groupSplitwiseImportPath(group.id)}>
            <Icon name="arrow-left" className="me-1 inline size-4" />
            {t('splitwise.backToHistory')}
          </TextLink>
        </p>
      ) : (
        <p className="mb-6 max-w-prose text-sm text-fg-muted">
          {isAdmin ? t('splitwise.intro') : t('splitwise.introMember')}
        </p>
      )}
      {body}
    </>
  );
}

/** Import from Splitwise (WAVE3_FEATURES §7): the group's import history and the wizard. */
export function SplitwiseImportPage() {
  const t = useT();
  useDocumentTitle(t('splitwise.title'));
  const { groupId = '' } = useParams();
  return (
    <GroupFrame groupId={groupId} title={t('splitwise.title')}>
      {(group) => <ImportScreen group={group} />}
    </GroupFrame>
  );
}
