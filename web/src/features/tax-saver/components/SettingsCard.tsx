import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi, useTaxSettings } from '../api';
import { isStaleTaxError, taxErrorMessage } from '../errors';
import { taxKeys } from '../keys';
import type { TaxSaverSettings } from '../types';
import { TaxQueryState } from './States';

function SettingsForm({ settings }: { settings: TaxSaverSettings }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [reminders, setReminders] = useState(settings.reminders_enabled);
  const [pinned, setPinned] = useState(settings.widget_pinned);
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: () =>
      taxApi.updateSettings({
        version: settings.version,
        reminders_enabled: reminders,
        widget_pinned: pinned,
      }),
    onMutate: () => {
      setError(null);
    },
    onSuccess: (next) => {
      queryClient.setQueryData(taxKeys.settings(), next);
      void queryClient.invalidateQueries({ queryKey: taxKeys.summary() });
      toast.show({ tone: 'success', title: t('taxSaver.settings.saved') });
    },
    onError: (failure) => {
      setError(taxErrorMessage(failure, t, formatLocale));
      if (isStaleTaxError(failure)) {
        void queryClient.invalidateQueries({ queryKey: taxKeys.settings() });
      }
    },
  });
  const changed = reminders !== settings.reminders_enabled || pinned !== settings.widget_pinned;
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (!save.isPending) save.mutate();
      }}
    >
      <FormAlert message={error} />
      <Checkbox
        label={t('taxSaver.settings.reminders')}
        description={t('taxSaver.settings.remindersHelp')}
        checked={reminders}
        onChange={(event) => {
          setReminders(event.target.checked);
        }}
      />
      <Checkbox
        label={t('taxSaver.settings.pinned')}
        description={t('taxSaver.settings.pinnedHelp')}
        checked={pinned}
        onChange={(event) => {
          setPinned(event.target.checked);
        }}
      />
      <Button
        type="submit"
        size="sm"
        variant="secondary"
        loading={save.isPending}
        disabled={!changed}
      >
        {t('taxSaver.settings.save')}
      </Button>
    </form>
  );
}

/** Reminder opt-out and "Keep on the dashboard all year". */
export function SettingsCard() {
  const { t } = useI18n();
  const settings = useTaxSettings();
  return (
    <Card title={t('taxSaver.settings.title')}>
      {settings.isPending || settings.isError ? (
        <TaxQueryState
          isPending={settings.isPending}
          error={settings.error}
          retrying={settings.isFetching}
          onRetry={() => {
            void settings.refetch();
          }}
          loadingLabel={t('taxSaver.settings.loading')}
          errorTitle={t('taxSaver.settings.error')}
          titleAs="h3"
        />
      ) : (
        <SettingsForm key={settings.data.version} settings={settings.data} />
      )}
    </Card>
  );
}
