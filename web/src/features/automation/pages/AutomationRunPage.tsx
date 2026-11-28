import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState, ErrorState, LoadingState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { automationRulePath, paths } from '@/shared/config/paths';
import { invalidateFinance } from '@/shared/finance/keys';
import { formatDateTime, formatLocalDateRange, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { automationApi, useRun } from '../api';
import { automationErrorMessage, isStaleError } from '../errors';
import { automationKeys } from '../keys';
import { runTone } from '../runLook';
import type { AutomationRun } from '../types';

/** processed / total as a native-feeling progress bar (role=progressbar). */
function RunProgress({ run }: { run: AutomationRun }) {
  const { t, formatLocale } = useI18n();
  const total = Math.max(run.total, 0);
  const done = Math.min(run.processed, total);
  const percent = total === 0 ? (run.status === 'completed' ? 100 : 0) : (done / total) * 100;
  const number = new Intl.NumberFormat(formatLocale);
  const text = t('automation.run.progressText', {
    processed: number.format(done),
    total: number.format(total),
  });
  return (
    <div className="space-y-2">
      <div
        role="progressbar"
        aria-label={t('automation.run.progressLabel')}
        aria-valuemin={0}
        aria-valuemax={total}
        aria-valuenow={done}
        aria-valuetext={text}
        className="h-3 w-full rounded-full bg-surface-muted ring-1 ring-line ring-inset"
      >
        <div
          className="h-full rounded-full bg-accent transition-[width] motion-reduce:transition-none"
          style={{ width: `${String(Math.round(percent))}%` }}
        />
      </div>
      <p className="text-sm text-fg">{text}</p>
    </div>
  );
}

/**
 * An apply-to-past run (/automation/runs/:runId): progress while it works
 * (polled every 1.5 s, stopping when done), Cancel, a summary when it
 * finishes, and "Undo this run" with the undo's own progress and result.
 */
export function AutomationRunPage() {
  const { t, formatLocale } = useI18n();
  useDocumentTitle(t('automation.run.documentTitle'));
  const { runId = '' } = useParams();
  const run = useRun(runId);
  const queryClient = useQueryClient();
  const [undoOpen, setUndoOpen] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  const afterWrite = (next: AutomationRun) => {
    queryClient.setQueryData(automationKeys.run(next.id), next);
    void invalidateFinance(queryClient);
  };
  const onActionError = (error: unknown) => {
    setNotice(automationErrorMessage(error, t));
    if (isStaleError(error) || hasErrorCode(error, 'CONFLICT')) void run.refetch();
  };

  const cancel = useMutation({
    mutationFn: (current: AutomationRun) => automationApi.cancelRun(current.id, current.version),
    onSuccess: afterWrite,
    onError: onActionError,
  });
  const undo = useMutation({
    mutationFn: (current: AutomationRun) => automationApi.undoRun(current.id, current.version),
    onSuccess: (next) => {
      setUndoOpen(false);
      afterWrite(next);
    },
    onError: (error) => {
      setUndoOpen(false);
      onActionError(error);
    },
  });

  const back = (
    <p className="mb-2">
      <TextLink to={paths.automation}>
        <Icon name="arrow-left" className="me-1 inline size-4" />
        {t('automation.backToRules')}
      </TextLink>
    </p>
  );

  if (!run.isSuccess) {
    let state;
    if (run.isPending) state = <LoadingState label={t('automation.run.loading')} />;
    else if (hasErrorCode(run.error, 'NOT_FOUND')) {
      state = (
        <EmptyState
          titleAs="h2"
          icon="history"
          title={t('automation.run.notFound')}
          description={t('automation.run.notFoundBody')}
          action={<ButtonLink to={paths.automation}>{t('automation.backToRules')}</ButtonLink>}
        />
      );
    } else {
      state = (
        <ErrorState
          titleAs="h2"
          title={t('automation.run.error')}
          error={run.error}
          retrying={run.isFetching}
          onRetry={() => {
            void run.refetch();
          }}
        />
      );
    }
    return (
      <>
        {back}
        <PageHeader title={t('automation.run.documentTitle')} />
        {state}
      </>
    );
  }

  const r = run.data;
  const working = r.status === 'queued' || r.status === 'running';
  const undoing = r.undo_status === 'queued' || r.undo_status === 'running';
  const finished = !working;
  const finishedAt = parseTimestamp(r.finished_at);
  const canUndo = finished && r.undo_status === 'none' && r.changed > 0;
  const statusLabel =
    r.undo_status === 'none'
      ? t(`automation.runStatus.${r.status}`)
      : t(`automation.undoStatus.${r.undo_status}`);

  return (
    <>
      {back}
      <PageHeader
        title={t('automation.run.title', { name: r.rule_name })}
        description={t('automation.run.range', {
          range: formatLocalDateRange(r.from, r.to, formatLocale),
        })}
      />
      <div className="space-y-6">
        {notice ? (
          <Alert tone="warning" live="assertive">
            {notice}
          </Alert>
        ) : null}
        <Card
          title={t('automation.run.progressTitle')}
          actions={<StatusBadge tone={runTone(r)}>{statusLabel}</StatusBadge>}
        >
          <div className="space-y-4" aria-live="polite">
            <RunProgress run={r} />
            {working ? (
              <p className="text-sm text-fg-muted">{t('automation.run.workingBody')}</p>
            ) : null}
            {r.status === 'failed' ? (
              <Alert tone="danger">{t('automation.run.failed')}</Alert>
            ) : null}
            {r.status === 'cancelled' ? (
              <Alert tone="warning">{t('automation.run.cancelled')}</Alert>
            ) : null}
            {working ? (
              <Button
                variant="secondary"
                loading={cancel.isPending}
                onClick={() => {
                  setNotice(null);
                  cancel.mutate(r);
                }}
              >
                {t('automation.run.cancel')}
              </Button>
            ) : null}
          </div>
        </Card>

        {finished ? (
          <Card title={t('automation.run.summaryTitle')}>
            <Facts>
              <Fact label={t('automation.run.checked')}>
                {t('automation.preview.transactions', { count: r.processed })}
              </Fact>
              <Fact label={t('automation.run.matched')}>
                {t('automation.preview.transactions', { count: r.matched })}
              </Fact>
              <Fact label={t('automation.run.changed')}>
                {t('automation.preview.transactions', { count: r.changed })}
              </Fact>
              {finishedAt ? (
                <Fact label={t('automation.run.finishedAt')}>
                  {formatDateTime(finishedAt, formatLocale)}
                </Fact>
              ) : null}
              <Fact label={t('automation.run.rule')}>
                <TextLink to={automationRulePath(r.rule_id)}>{r.rule_name}</TextLink>
              </Fact>
            </Facts>
          </Card>
        ) : null}

        {finished && (r.changed > 0 || r.undo_status !== 'none') ? (
          <Card title={t('automation.run.undoTitle')} description={t('automation.run.undoHelp')}>
            <div className="space-y-4" aria-live="polite">
              {undoing ? (
                <LoadingState label={t('automation.run.undoing')} className="py-4" />
              ) : null}
              {r.undo_status === 'completed' ? (
                <Alert tone="success" title={t('automation.run.undone', { count: r.undone })}>
                  {r.undo_skipped > 0
                    ? t('automation.run.undoSkipped', { count: r.undo_skipped })
                    : t('automation.run.undoAll')}
                </Alert>
              ) : null}
              {r.undo_status === 'failed' ? (
                <Alert tone="danger">{t('automation.run.undoFailed')}</Alert>
              ) : null}
              {canUndo ? (
                <Button
                  variant="danger"
                  onClick={() => {
                    setNotice(null);
                    undo.reset();
                    setUndoOpen(true);
                  }}
                >
                  <Icon name="undo" className="size-4" />
                  {t('automation.run.undo')}
                </Button>
              ) : null}
            </div>
          </Card>
        ) : null}
      </div>
      <ConfirmDialog
        open={undoOpen}
        onOpenChange={setUndoOpen}
        title={t('automation.run.undoConfirmTitle')}
        description={t('automation.run.undoConfirmBody', { count: r.changed })}
        confirmLabel={t('automation.run.undoConfirm')}
        pending={undo.isPending}
        onConfirm={() => {
          undo.mutate(r);
        }}
      />
    </>
  );
}
