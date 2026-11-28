import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Dialog } from '@/shared/components/Dialog';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { forecastApi, useLinkCandidates } from '../api';
import { forecastErrorMessage, isStalePlanned } from '../errors';
import type { PlannedItem } from '../types';
import { usePlannedAction } from '../usePlannedAction';

interface LinkTransactionDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  item: PlannedItem;
  onDone: (item: PlannedItem) => void;
  onStale: (message: string) => void;
}

/**
 * Mark a planned item done by linking the transaction that happened (from
 * GET …/link-candidates: same currency and direction, within 30 days).
 */
export function LinkTransactionDialog({
  open,
  onOpenChange,
  item,
  onDone,
  onStale,
}: LinkTransactionDialogProps) {
  const { t, formatLocale } = useI18n();
  const candidates = useLinkCandidates(item.id, open);
  const [chosen, setChosen] = useState('');
  const [error, setError] = useState<string | null>(null);
  const done = usePlannedAction((transactionId: string) =>
    forecastApi.markDone(item.id, { version: item.version, transaction_id: transactionId }),
  );

  function submit(event: { preventDefault: () => void }) {
    event.preventDefault();
    setError(null);
    if (!chosen) {
      setError(t('forecast.link.chooseOne'));
      return;
    }
    done.mutate(chosen, {
      onSuccess: (saved) => {
        onDone(saved);
        onOpenChange(false);
      },
      onError: (failure) => {
        const message = forecastErrorMessage(failure, t, formatLocale);
        if (isStalePlanned(failure)) {
          onOpenChange(false);
          onStale(message);
          return;
        }
        setError(message);
      },
    });
  }

  let body;
  if (candidates.isPending) body = <LoadingState label={t('forecast.link.loading')} />;
  else if (candidates.isError) {
    body = (
      <ErrorState
        titleAs="h3"
        title={t('forecast.link.error')}
        error={candidates.error}
        retrying={candidates.isFetching}
        onRetry={() => {
          void candidates.refetch();
        }}
      />
    );
  } else if (candidates.data.length === 0) {
    body = <p className="text-sm text-fg-muted">{t('forecast.link.none')}</p>;
  } else {
    body = (
      <fieldset className="space-y-2">
        <legend className="mb-2 text-sm font-semibold">{t('forecast.link.legend')}</legend>
        {candidates.data.map((candidate) => {
          const id = `candidate-${candidate.transaction_id}`;
          const name =
            candidate.merchant_name ?? candidate.description ?? t('forecast.link.untitled');
          return (
            <div
              key={candidate.transaction_id}
              className="flex min-h-11 items-start gap-3 rounded-lg bg-surface-muted p-3"
            >
              <input
                id={id}
                type="radio"
                name="transaction"
                value={candidate.transaction_id}
                checked={chosen === candidate.transaction_id}
                onChange={() => {
                  setChosen(candidate.transaction_id);
                }}
                className="mt-1 size-5 shrink-0 accent-accent"
              />
              <label htmlFor={id} className="min-w-0 flex-1 cursor-pointer text-sm">
                <span className="block font-semibold break-words">{name}</span>
                <span className="block text-fg-muted">
                  {formatLocalDate(candidate.local_date, formatLocale)} · {candidate.account_name}
                </span>
                <span className="mt-1 flex flex-wrap gap-2">
                  <MoneyText money={candidate.amount} className="font-medium" />
                  {candidate.same_amount ? (
                    <StatusBadge tone="success" icon="check">
                      {t('forecast.link.sameAmount')}
                    </StatusBadge>
                  ) : null}
                  {candidate.same_account ? (
                    <StatusBadge tone="info" icon="wallet">
                      {t('forecast.link.sameAccount')}
                    </StatusBadge>
                  ) : null}
                </span>
              </label>
            </div>
          );
        })}
      </fieldset>
    );
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('forecast.link.title')}
      description={t('forecast.link.help', { label: item.label })}
      busy={done.isPending}
      size="lg"
    >
      <form noValidate onSubmit={submit} className="space-y-4">
        <FormAlert message={error} />
        {body}
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            variant="secondary"
            type="button"
            onClick={() => {
              onOpenChange(false);
            }}
          >
            {t('forecast.cancel')}
          </Button>
          <Button
            type="submit"
            loading={done.isPending}
            disabled={!candidates.data || candidates.data.length === 0}
          >
            {t('forecast.link.submit')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
