import { hasErrorCode } from '@/shared/api/errors';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { Skeleton } from '@/shared/components/Skeleton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { groupSplitwiseImportPath, withQuery } from '@/shared/config/paths';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useSplitwiseImports } from '../api';
import { isKnown, statusLook, undoBlockedLabel } from '../labels';
import { personName } from '../people';
import type { GroupDetail, SplitwiseBatchSummary } from '../types';
import { UndoButton } from './UndoButton';

function when(value: string | undefined, locale: string): string | null {
  const date = parseTimestamp(value);
  return date ? formatDateTime(date, locale) : null;
}

function HistoryItem({
  item,
  group,
  myId,
  isAdmin,
}: {
  item: SplitwiseBatchSummary;
  group: GroupDetail;
  myId: string;
  isAdmin: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const look = statusLook[item.status];
  const name = item.file_name || t('splitwise.history.unnamed');
  const started = when(item.created_at, formatLocale);
  const imported = when(item.imported_at, formatLocale);
  const undone = when(item.undone_at, formatLocale);
  const to = withQuery(groupSplitwiseImportPath(group.id), { batch: item.id });
  const canContinue = item.status === 'draft' && isAdmin && group.status === 'active';
  return (
    <li className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-start sm:justify-between">
      <div className="min-w-0 space-y-1">
        <p className="flex flex-wrap items-center gap-2">
          <span className="break-all font-semibold text-fg">{name}</span>
          {isKnown(statusLook, item.status) ? (
            <StatusBadge tone={look.tone} icon={look.icon}>
              {t(look.label)}
            </StatusBadge>
          ) : null}
        </p>
        <p className="text-sm text-fg">
          {t('splitwise.history.counts', {
            expenses: item.expenses,
            payments: item.payments,
            skipped: item.skipped,
          })}
        </p>
        {item.status === 'imported' || item.status === 'undone' ? (
          <p className="text-sm text-fg">
            {t('splitwise.history.importedCount', { count: item.imported_count })}
          </p>
        ) : null}
        <p className="text-sm text-fg-muted">
          {started
            ? t('splitwise.history.started', {
                date: started,
                name: personName(group, item.created_by, myId, t),
              })
            : null}
          {imported ? (
            <span className="block">{t('splitwise.history.importedAt', { date: imported })}</span>
          ) : null}
          {undone ? (
            <span className="block">{t('splitwise.history.undoneAt', { date: undone })}</span>
          ) : null}
        </p>
        {item.status === 'imported' && !item.can_undo && item.undo_blocked ? (
          <p className="flex items-start gap-1.5 text-sm text-fg-muted">
            <Icon name="info" className="mt-0.5 size-4 shrink-0" />
            <span>
              {t('splitwise.undo.blocked', {
                reason: isKnown(undoBlockedLabel, item.undo_blocked)
                  ? t(undoBlockedLabel[item.undo_blocked])
                  : t('splitwise.undoBlocked.other'),
              })}
            </span>
          </p>
        ) : null}
      </div>
      <div className="flex max-w-full shrink-0 flex-wrap gap-2">
        <ButtonLink
          to={to}
          variant={canContinue ? 'primary' : 'secondary'}
          size="sm"
          aria-label={
            canContinue
              ? t('splitwise.history.continueNamed', { name })
              : t('splitwise.history.viewNamed', { name })
          }
        >
          {canContinue ? t('splitwise.history.continue') : t('splitwise.history.view')}
        </ButtonLink>
        {item.status === 'imported' && item.can_undo && isAdmin ? (
          <UndoButton
            groupId={group.id}
            batchId={item.id}
            version={item.version}
            count={item.imported_count}
            label={t('splitwise.undo.buttonNamed', { name })}
          />
        ) : null}
      </div>
    </li>
  );
}

/** A group's Splitwise imports, newest first, with undo while it's still possible. */
export function HistoryList({
  group,
  myId,
  isAdmin,
  canImport,
  onNew,
}: {
  group: GroupDetail;
  myId: string;
  isAdmin: boolean;
  canImport: boolean;
  onNew: () => void;
}) {
  const { t } = useI18n();
  const history = useSplitwiseImports(group.id);

  let content;
  if (history.isPending) {
    content = (
      <LoadingState label={t('splitwise.history.loading')}>
        <div className="space-y-3" aria-hidden="true">
          <Skeleton className="h-20 w-full" />
          <Skeleton className="h-20 w-full" />
        </div>
      </LoadingState>
    );
  } else if (history.isError) {
    if (hasErrorCode(history.error, 'FORBIDDEN')) {
      content = <PermissionDenied titleAs="h3" />;
    } else if (hasErrorCode(history.error, 'NOT_FOUND')) {
      content = (
        <EmptyState
          titleAs="h3"
          icon="users"
          title={t('splitwise.groupNotFound')}
          description={t('splitwise.groupNotFoundBody')}
        />
      );
    } else {
      content = (
        <ErrorState
          titleAs="h3"
          title={t('splitwise.history.error')}
          error={history.error}
          retrying={history.isFetching}
          onRetry={() => {
            void history.refetch();
          }}
        />
      );
    }
  } else if (history.data.length === 0) {
    content = (
      <EmptyState
        titleAs="h3"
        icon="upload"
        title={t('splitwise.history.empty')}
        description={
          canImport ? t('splitwise.history.emptyBody') : t('splitwise.history.emptyMemberBody')
        }
        action={
          canImport ? (
            <Button onClick={onNew}>
              <Icon name="upload" className="size-4" />
              {t('splitwise.new')}
            </Button>
          ) : undefined
        }
      />
    );
  } else {
    content = (
      <ul className="divide-y divide-line" aria-label={t('splitwise.history.title')}>
        {history.data.map((item) => (
          <HistoryItem key={item.id} item={item} group={group} myId={myId} isAdmin={isAdmin} />
        ))}
      </ul>
    );
  }

  return (
    <Card title={t('splitwise.history.title')} description={t('splitwise.history.description')}>
      <div aria-live="polite" aria-busy={history.isFetching}>
        {content}
      </div>
    </Card>
  );
}
