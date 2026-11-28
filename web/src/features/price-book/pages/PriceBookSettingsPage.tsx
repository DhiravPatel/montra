import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { PageHeader } from '@/shared/components/PageHeader';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextField } from '@/shared/components/TextField';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useT } from '@/shared/i18n/I18nContext';
import { priceBookApi, usePriceBookSettings } from '../api';
import { PriceBookNav } from '../components/PriceBookNav';
import { priceBookErrorMessage } from '../errors';
import { priceBookKeys } from '../keys';
import type { PriceBookSettings } from '../types';

const MIN = 5;
const MAX = 50;

function SettingsForm({
  settings,
  onConflict,
}: {
  settings: PriceBookSettings;
  onConflict: () => void;
}) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [threshold, setThreshold] = useState(String(settings.hint_threshold_pct));
  const [insights, setInsights] = useState(settings.hint_insights);
  const [error, setError] = useState<string | undefined>();
  const [formError, setFormError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (body: { hint_threshold_pct: number; hint_insights: boolean }) =>
      priceBookApi.updateSettings({ ...body, version: settings.version }),
    onSuccess: (saved) => {
      queryClient.setQueryData(priceBookKeys.settings(), saved);
      // Hints on every product and in Insights follow the new threshold.
      void queryClient.invalidateQueries({ queryKey: ['finance'] });
    },
  });
  return (
    <form
      noValidate
      className="space-y-5"
      onSubmit={(event) => {
        event.preventDefault();
        const value = threshold.trim();
        if (!/^\d{1,2}$/.test(value) || Number(value) < MIN || Number(value) > MAX) {
          setError(t('priceBook.settings.thresholdInvalid', { min: MIN, max: MAX }));
          return;
        }
        setError(undefined);
        setFormError(null);
        save.mutate(
          { hint_threshold_pct: Number(value), hint_insights: insights },
          {
            onSuccess: () => {
              toast.show({ tone: 'success', title: t('priceBook.settings.saved') });
            },
            onError: (failure) => {
              if (hasErrorCode(failure, 'VERSION_CONFLICT')) onConflict();
              setFormError(priceBookErrorMessage(failure, t));
            },
          },
        );
      }}
    >
      <FormAlert message={formError} />
      <TextField
        label={t('priceBook.settings.threshold')}
        help={t('priceBook.settings.thresholdHelp', { min: MIN, max: MAX })}
        inputMode="numeric"
        autoComplete="off"
        error={error}
        value={threshold}
        onChange={(event) => {
          setThreshold(event.target.value);
        }}
      />
      <Checkbox
        label={t('priceBook.settings.insights')}
        description={t('priceBook.settings.insightsHelp')}
        checked={insights}
        onChange={(event) => {
          setInsights(event.target.checked);
        }}
      />
      <Button type="submit" loading={save.isPending}>
        {t('priceBook.settings.save')}
      </Button>
    </form>
  );
}

/**
 * Price Book settings: the usual-price threshold (5–50 %, default 15 %)
 * and whether the hint also shows in Insights. The hint always needs 3
 * earlier bought prices and compares with the median of the last 5.
 */
export function PriceBookSettingsPage() {
  const t = useT();
  useDocumentTitle(t('priceBook.settings.title'));
  const settings = usePriceBookSettings();
  const [conflict, setConflict] = useState(false);
  let body;
  if (settings.isPending) body = <LoadingState label={t('priceBook.settings.loading')} />;
  else if (settings.isError) {
    body = hasErrorCode(settings.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="h2" />
    ) : (
      <ErrorState
        titleAs="h2"
        title={t('priceBook.settings.error')}
        error={settings.error}
        retrying={settings.isFetching}
        onRetry={() => {
          void settings.refetch();
        }}
      />
    );
  } else {
    body = (
      <Card
        title={t('priceBook.settings.hintTitle')}
        description={t('priceBook.settings.hintHelp')}
      >
        {conflict ? (
          <Alert
            tone="warning"
            live="assertive"
            className="mb-5"
            title={t('finance.conflict.title')}
          >
            {t('priceBook.errors.changedElsewhere')}
          </Alert>
        ) : null}
        <SettingsForm
          key={settings.data.version}
          settings={settings.data}
          onConflict={() => {
            setConflict(true);
            void settings.refetch();
          }}
        />
      </Card>
    );
  }
  return (
    <>
      <PageHeader
        title={t('priceBook.settings.title')}
        description={t('priceBook.settings.description')}
      />
      <PriceBookNav />
      {body}
    </>
  );
}
