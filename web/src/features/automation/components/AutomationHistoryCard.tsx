import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { ErrorState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { automationRulePath, automationRunPath } from '@/shared/config/paths';
import { invalidateFinance } from '@/shared/finance/keys';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { automationApi, useAutomationHistory } from '../api';
import { describeChange, describeUndoSkipped } from '../describe';
import { automationErrorMessage } from '../errors';
import { automationKeys } from '../keys';
import type { AutomationHistoryEntry } from '../types';

function Entry({
  entry,
  busy,
  onUndo,
}: {
  entry: AutomationHistoryEntry;
  busy: boolean;
  onUndo: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const at = parseTimestamp(entry.created_at);
  return (
    <li className="space-y-2">
      <p className="font-semibold text-fg">
        {entry.rule_deleted ? (
          t('automation.history.changedBy', { name: entry.rule_name })
        ) : (
          <>
            {t('automation.history.changedByPrefix')}{' '}
            <TextLink to={automationRulePath(entry.rule_id)}>{entry.rule_name}</TextLink>
          </>
        )}
      </p>
      <p className="text-sm text-fg-muted">
        {t(`automation.trigger.${entry.trigger}`)}
        {at ? ` · ${formatDateTime(at, formatLocale)}` : ''}
        {entry.rule_deleted ? ` · ${t('automation.history.ruleDeleted')}` : ''}
        {entry.run_id ? (
          <>
            {' · '}
            <TextLink to={automationRunPath(entry.run_id)}>{t('automation.history.run')}</TextLink>
          </>
        ) : null}
      </p>
      <ul className="space-y-1 text-sm">
        {entry.changes.map((change) => (
          <li key={change.id} className="flex flex-wrap items-center gap-2">
            <span className={change.undone_at ? 'text-fg-muted line-through' : 'text-fg'}>
              {describeChange(change, t)}
            </span>
            {change.undone_at ? (
              <StatusBadge tone="neutral" icon="undo">
                {t('automation.history.undone')}
              </StatusBadge>
            ) : null}
            {change.undo_skipped_reason ? (
              <span className="text-fg-muted">
                {describeUndoSkipped(change.undo_skipped_reason, t)}
              </span>
            ) : null}
          </li>
        ))}
        {entry.proposals.map((proposal) => (
          <li key={proposal.id} className="text-fg">
            {t('automation.history.proposal', {
              group: proposal.group_name ?? t('automation.value.removedGroup'),
              status: t(`automation.suggestionStatus.${proposal.status}`),
            })}
          </li>
        ))}
        {entry.notified ? <li className="text-fg">{t('automation.history.notified')}</li> : null}
        {entry.stopped ? (
          <li className="text-fg-muted">{t('automation.history.stopped')}</li>
        ) : null}
      </ul>
      {entry.undoable ? (
        <Button
          variant="secondary"
          size="sm"
          loading={busy}
          aria-label={t('automation.history.undoLabel', { name: entry.rule_name })}
          onClick={onUndo}
        >
          {t('automation.history.undo')}
        </Button>
      ) : null}
    </li>
  );
}

/**
 * "Automation" on a transaction: every rule that changed it, with from → to
 * values, proposals and notifications, per-rule Undo and Undo all. Hidden
 * while loading, when no rule ever acted on it, or when it is not the
 * person's (404).
 */
export function AutomationHistoryCard({ transactionId }: { transactionId: string }) {
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const history = useAutomationHistory(transactionId);
  const [result, setResult] = useState<string | null>(null);

  const undo = useMutation({
    mutationFn: (applicationId: string | null) =>
      automationApi.undoTransaction(transactionId, applicationId),
    onSuccess: async (data) => {
      queryClient.setQueryData(automationKeys.history(transactionId), data.history);
      setResult(
        data.skipped > 0
          ? t('automation.history.undoResultSkipped', { count: data.undone, skipped: data.skipped })
          : t('automation.history.undoResult', { count: data.undone }),
      );
      await invalidateFinance(queryClient);
    },
    onError: () => {
      // The history may have moved on (another undo, an edit): show the latest.
      setResult(null);
      void history.refetch();
    },
  });

  // Most transactions were never changed by a rule: the card appears only
  // once the history is known to have entries (no card that flashes away).
  if (history.isPending) {
    return (
      <p role="status" className="sr-only">
        {t('automation.history.loading')}
      </p>
    );
  }
  if (history.isError) {
    if (hasErrorCode(history.error, 'NOT_FOUND')) return null;
    return (
      <Card title={t('automation.history.title')}>
        <ErrorState
          title={t('automation.history.error')}
          error={history.error}
          retrying={history.isFetching}
          onRetry={() => {
            void history.refetch();
          }}
        />
      </Card>
    );
  }
  if (history.data.length === 0) return null;
  const undoable = history.data.filter((entry) => entry.undoable);
  return (
    <Card
      title={t('automation.history.title')}
      actions={
        undoable.length > 0 ? (
          <Button
            variant="secondary"
            size="sm"
            loading={undo.isPending && undo.variables === null}
            onClick={() => {
              undo.mutate(null);
            }}
          >
            {t('automation.history.undoAll')}
          </Button>
        ) : null
      }
    >
      <div className="space-y-4">
        <div aria-live="polite">
          {result ? <Alert tone="success">{result}</Alert> : null}
          {undo.isError ? (
            <Alert tone="danger">{automationErrorMessage(undo.error, t)}</Alert>
          ) : null}
        </div>
        <ol className="space-y-4 border-s-2 border-line ps-4">
          {history.data.map((entry) => (
            <Entry
              key={entry.application_id}
              entry={entry}
              busy={undo.isPending && undo.variables === entry.application_id}
              onUndo={() => {
                undo.mutate(entry.application_id);
              }}
            />
          ))}
        </ol>
      </div>
    </Card>
  );
}
