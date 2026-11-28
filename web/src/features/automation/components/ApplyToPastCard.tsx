import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { LoadingState } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { hasErrorCode } from '@/shared/api/errors';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { automationRunPath } from '@/shared/config/paths';
import {
  addDaysToLocalDate,
  formatLocalDateRange,
  isLocalDate,
  todayInTimeZone,
} from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { automationApi, invalidateAutomation, usePreview } from '../api';
import { automationKeys } from '../keys';
import { automationErrorMessage, serverFieldErrors } from '../errors';
import type { AutomationPreviewInput, AutomationRule } from '../types';
import { PreviewResult } from './PreviewResult';

/**
 * Apply a saved rule to past transactions (§5.3): pick a range (the last
 * 90 days by default), preview exactly that range, confirm the counts, then
 * start a background run of the rule version that was previewed.
 */
export function ApplyToPastCard({
  rule,
  dirty,
  onStale,
}: {
  rule: AutomationRule;
  dirty: boolean;
  /** The rule changed since it was opened (409 VERSION_CONFLICT): reload it. */
  onStale: () => void;
}) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const today = todayInTimeZone(user.timezone);
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const idempotency = useIdempotencyKey();
  const [from, setFrom] = useState(addDaysToLocalDate(today, -89));
  const [to, setTo] = useState(today);
  const [asked, setAsked] = useState<AutomationPreviewInput | null>(null);
  const [confirming, setConfirming] = useState(false);
  const preview = usePreview(asked);

  const rangeError =
    !isLocalDate(from) || !isLocalDate(to)
      ? t('automation.apply.dateInvalid')
      : from > to
        ? t('automation.fieldError.range_order')
        : to > today
          ? t('automation.apply.notFuture')
          : null;

  const start = useMutation({
    mutationFn: () => {
      const range = asked ?? { from, to };
      return automationApi.startRun(
        rule.id,
        { from: range.from ?? from, to: range.to ?? to, version: rule.version },
        idempotency.key,
      );
    },
    onSuccess: async (run) => {
      idempotency.renew();
      queryClient.setQueryData(automationKeys.run(run.id), run);
      await invalidateAutomation(queryClient);
      void navigate(automationRunPath(run.id));
    },
    onError: (error) => {
      if (hasErrorCode(error, 'VERSION_CONFLICT')) {
        setConfirming(false);
        setAsked(null);
        onStale();
      }
    },
  });

  const shown = asked && preview.isSuccess && !preview.isPlaceholderData ? preview.data : null;
  const previewFieldErrors = preview.isError ? serverFieldErrors(preview.error, t) : {};

  return (
    <Card title={t('automation.apply.title')} description={t('automation.apply.description')}>
      {dirty ? (
        <Alert tone="info" className="mb-4">
          {t('automation.apply.unsaved')}
        </Alert>
      ) : null}
      <form
        className="space-y-4"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          if (rangeError) return;
          start.reset();
          setAsked({ rule_id: rule.id, from, to });
        }}
      >
        <div className="grid gap-3 sm:grid-cols-2">
          <TextField
            label={t('automation.apply.from')}
            type="date"
            value={from}
            max={today}
            error={previewFieldErrors.from}
            onChange={(event) => {
              setFrom(event.target.value);
              setAsked(null);
            }}
          />
          <TextField
            label={t('automation.apply.to')}
            type="date"
            value={to}
            max={today}
            error={rangeError ?? previewFieldErrors.to}
            onChange={(event) => {
              setTo(event.target.value);
              setAsked(null);
            }}
          />
        </div>
        <Button type="submit" variant="secondary" disabled={dirty || Boolean(rangeError)}>
          {t('automation.apply.preview')}
        </Button>
      </form>
      <div className="mt-4 space-y-4" aria-live="polite">
        {asked && preview.isFetching ? (
          <LoadingState label={t('automation.preview.loading')} />
        ) : null}
        {asked && preview.isError ? (
          <Alert tone="danger">{automationErrorMessage(preview.error, t)}</Alert>
        ) : null}
        {start.isError && !confirming ? (
          <Alert tone="danger" live="assertive">
            {automationErrorMessage(start.error, t)}
          </Alert>
        ) : null}
        {shown ? (
          <>
            <PreviewResult preview={shown} />
            {shown.changed > 0 || shown.proposals > 0 ? (
              <Button
                onClick={() => {
                  start.reset();
                  setConfirming(true);
                }}
              >
                {t('automation.apply.start', { count: shown.changed })}
              </Button>
            ) : (
              <p className="text-sm text-fg-muted">{t('automation.apply.nothing')}</p>
            )}
          </>
        ) : null}
      </div>
      {shown ? (
        <ConfirmDialog
          open={confirming}
          onOpenChange={setConfirming}
          tone="primary"
          title={t('automation.apply.confirmTitle')}
          description={
            <span className="space-y-2">
              <span className="block">
                {t('automation.apply.confirmBody', {
                  range: formatLocalDateRange(shown.from, shown.to, formatLocale),
                  count: shown.changed,
                  changes: shown.changes,
                })}
              </span>
              {shown.proposals > 0 ? (
                <span className="block">
                  {t('automation.apply.confirmProposals', { count: shown.proposals })}
                </span>
              ) : null}
              <span className="block">{t('automation.apply.confirmUndo')}</span>
            </span>
          }
          confirmLabel={t('automation.apply.confirm')}
          pending={start.isPending}
          error={start.isError ? automationErrorMessage(start.error, t) : null}
          onConfirm={() => {
            start.mutate();
          }}
        />
      ) : null}
    </Card>
  );
}
