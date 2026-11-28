import { useId } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { Spinner } from '@/shared/components/Spinner';
import { TextLink } from '@/shared/components/TextLink';
import { groupSplitwiseImportPath, withQuery } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';
import type { GroupDetail, SplitwiseBatch } from '../types';
import { recordCount } from '../people';
import { Blockers } from './Blockers';
import { BalanceChecks, GroupChange, PreviewCounts, SkippedRows } from './PreviewDetails';

/**
 * Step 4: what will be imported and the proof that it reproduces the file
 * (every member's balance equals the Total balance row). Confirming is
 * all or nothing and stays off while anything blocks it.
 */
export function PreviewStep({
  group,
  batch,
  myId,
  confirming,
  error,
  onBack,
  onConfirm,
}: {
  group: GroupDetail;
  batch: SplitwiseBatch;
  myId: string;
  confirming: boolean;
  error: string | null;
  onBack: () => void;
  onConfirm: () => void;
}) {
  const t = useT();
  const blockersId = useId();
  const blocked = batch.blockers.length > 0;
  const count = recordCount(batch);
  return (
    <div className="space-y-6">
      <Card title={t('splitwise.preview.title')} description={t('splitwise.preview.description')}>
        <PreviewCounts preview={batch.preview} />
      </Card>
      {batch.duplicate_of ? (
        <Alert tone="info" title={t('splitwise.preview.duplicateTitle')}>
          <p>{t('splitwise.preview.duplicateBody')}</p>
          <p className="mt-2">
            <TextLink
              to={withQuery(groupSplitwiseImportPath(group.id), { batch: batch.duplicate_of })}
            >
              {t('splitwise.preview.duplicateLink')}
            </TextLink>
          </p>
        </Alert>
      ) : null}
      <BalanceChecks preview={batch.preview} group={group} myId={myId} />
      <GroupChange preview={batch.preview} group={group} myId={myId} />
      <SkippedRows preview={batch.preview} />
      <Card title={t('splitwise.confirm.title')} description={t('splitwise.confirm.description')}>
        <div className="space-y-4">
          <FormAlert message={error} />
          <Blockers batch={batch} id={blockersId} />
          <div role="status" aria-live="polite" className="empty:hidden">
            {confirming ? (
              <p className="flex items-center gap-2 text-sm text-fg">
                <Spinner size="sm" />
                {t('splitwise.confirm.progress', { count })}
              </p>
            ) : null}
          </div>
          <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-between">
            <Button variant="secondary" onClick={onBack} disabled={confirming}>
              <Icon name="arrow-left" className="size-4" />
              {t('common.back')}
            </Button>
            <Button
              loading={confirming}
              disabled={blocked}
              aria-describedby={blocked ? blockersId : undefined}
              onClick={onConfirm}
            >
              <Icon name="download" className="size-4" />
              {t('splitwise.confirm.button', { count })}
            </Button>
          </div>
        </div>
      </Card>
    </div>
  );
}
