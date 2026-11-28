import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Disclosure } from '@/shared/components/Disclosure';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { groupBalancesPath, groupExpensesPath, groupPath } from '@/shared/config/paths';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { isKnown, statusLook, undoBlockedLabel } from '../labels';
import { personName } from '../people';
import type { GroupDetail, SplitwiseBatch } from '../types';
import { Blockers } from './Blockers';
import { BalanceChecks, GroupChange, PreviewCounts, SkippedRows } from './PreviewDetails';
import { UndoButton } from './UndoButton';

/**
 * An import that is no longer a draft (imported, undone or discarded), or a
 * draft seen by someone who can't continue it: what happened, links to the
 * group's balances, and undo while it is still possible.
 */
export function BatchResult({
  group,
  batch,
  myId,
  isAdmin,
}: {
  group: GroupDetail;
  batch: SplitwiseBatch;
  myId: string;
  isAdmin: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const look = isKnown(statusLook, batch.status) ? statusLook[batch.status] : null;
  const at = (value: string | undefined) => {
    const date = parseTimestamp(value);
    return date ? formatDateTime(date, formatLocale) : null;
  };
  const imported = at(batch.imported_at);
  const undone = at(batch.undone_at);
  const titles = {
    draft: t('splitwise.result.draftTitle'),
    imported: t('splitwise.result.importedTitle', { count: batch.imported_count }),
    undone: t('splitwise.result.undoneTitle'),
    discarded: t('splitwise.result.discardedTitle'),
  } as const;
  const title = isKnown(titles, batch.status)
    ? titles[batch.status]
    : t('splitwise.result.otherTitle');
  return (
    <div className="space-y-6">
      <Card title={title}>
        <div className="space-y-5">
          {batch.status === 'imported' ? (
            <Alert tone="success" live="polite">
              {t('splitwise.result.importedBody')}
            </Alert>
          ) : null}
          {batch.status === 'undone' ? (
            <Alert tone="info">{t('splitwise.result.undoneBody')}</Alert>
          ) : null}
          {batch.status === 'draft' ? (
            <Alert tone="info">{t('splitwise.result.draftReadOnly')}</Alert>
          ) : null}
          <Facts>
            <Fact label={t('splitwise.result.file')}>
              <span className="break-all">{batch.file_name || t('splitwise.history.unnamed')}</span>
            </Fact>
            <Fact label={t('splitwise.result.status')}>
              {look ? (
                <StatusBadge tone={look.tone} icon={look.icon}>
                  {t(look.label)}
                </StatusBadge>
              ) : (
                batch.status
              )}
            </Fact>
            {batch.status === 'imported' || batch.status === 'undone' ? (
              <Fact label={t('splitwise.result.records')}>
                <span data-testid="imported-count">{batch.imported_count}</span>
              </Fact>
            ) : null}
            {imported ? (
              <Fact label={t('splitwise.result.importedAt')}>
                {t('splitwise.result.when', {
                  date: imported,
                  name: personName(group, batch.imported_by, myId, t),
                })}
              </Fact>
            ) : null}
            {undone ? (
              <Fact label={t('splitwise.result.undoneAt')}>
                {t('splitwise.result.when', {
                  date: undone,
                  name: personName(group, batch.undone_by, myId, t),
                })}
              </Fact>
            ) : null}
            <Fact label={t('splitwise.result.parser')}>{batch.parser_version}</Fact>
          </Facts>
          {batch.status === 'imported' && !batch.can_undo && batch.undo_blocked ? (
            <Alert tone="info" title={t('splitwise.undo.unavailableTitle')}>
              {t('splitwise.undo.blocked', {
                reason: isKnown(undoBlockedLabel, batch.undo_blocked)
                  ? t(undoBlockedLabel[batch.undo_blocked])
                  : t('splitwise.undoBlocked.other'),
              })}
            </Alert>
          ) : null}
          {batch.status === 'draft' ? <Blockers batch={batch} /> : null}
          <div className="flex flex-wrap gap-2">
            {batch.status === 'imported' ? (
              <>
                <ButtonLink to={groupBalancesPath(group.id)}>
                  <Icon name="handshake" className="size-4" />
                  {t('splitwise.result.balances')}
                </ButtonLink>
                <ButtonLink to={groupExpensesPath(group.id)} variant="secondary">
                  <Icon name="receipt" className="size-4" />
                  {t('splitwise.result.expenses')}
                </ButtonLink>
              </>
            ) : null}
            <ButtonLink to={groupPath(group.id)} variant="secondary">
              <Icon name="users" className="size-4" />
              {t('splitwise.result.group')}
            </ButtonLink>
            {batch.status === 'imported' && batch.can_undo && isAdmin ? (
              <UndoButton
                groupId={group.id}
                batchId={batch.id}
                version={batch.version}
                count={batch.imported_count}
              />
            ) : null}
          </div>
        </div>
      </Card>
      {batch.status !== 'discarded' ? (
        <Disclosure summary={t('splitwise.result.details')}>
          <div className="space-y-6 pt-4">
            <PreviewCounts preview={batch.preview} />
            <BalanceChecks preview={batch.preview} group={group} myId={myId} />
            <GroupChange preview={batch.preview} group={group} myId={myId} />
            <SkippedRows preview={batch.preview} />
          </div>
        </Disclosure>
      ) : null}
    </div>
  );
}
