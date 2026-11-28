import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Skeleton } from '@/shared/components/Skeleton';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { invalidateFinance } from '@/shared/finance/keys';
import { useI18n } from '@/shared/i18n/I18nContext';
import { claimsApi, useClaimSettings } from '../api';
import { claimsErrorMessage } from '../errors';
import { claimsKeys } from '../keys';
import type { ClaimSettingsPatch } from '../types';

/** The net-of-reimbursements view (Dashboard, Analytics, Reports) and the 30-day reminder. */
export function SettingsCard() {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const settings = useClaimSettings();
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (body: ClaimSettingsPatch) => claimsApi.updateSettings(body),
    onSuccess: (next) => {
      queryClient.setQueryData(claimsKeys.settings(), next);
      void invalidateFinance(queryClient);
      toast.show({ tone: 'success', title: t('claims.settings.saved') });
    },
    onError: (failure) => {
      setError(claimsErrorMessage(failure, t, formatLocale));
      void settings.refetch();
    },
  });
  if (settings.isPending) {
    return (
      <Card title={t('claims.settings.title')}>
        <LoadingState label={t('claims.settings.loading')}>
          <Skeleton className="h-16 w-full" aria-hidden="true" />
        </LoadingState>
      </Card>
    );
  }
  if (settings.isError) {
    return (
      <Card title={t('claims.settings.title')}>
        <ErrorState
          titleAs="p"
          title={t('claims.settings.error')}
          error={settings.error}
          retrying={settings.isFetching}
          onRetry={() => {
            void settings.refetch();
          }}
        />
      </Card>
    );
  }
  const s = settings.data;
  const change = (patch: Omit<ClaimSettingsPatch, 'version'>) => {
    setError(null);
    save.mutate({ version: s.version, ...patch });
  };
  return (
    <Card title={t('claims.settings.title')}>
      <div className="space-y-4">
        <FormAlert message={error} />
        <Checkbox
          label={t('claims.settings.net')}
          description={t('claims.settings.netHelp')}
          checked={s.net_of_reimbursements}
          disabled={save.isPending}
          onChange={(event) => {
            change({ net_of_reimbursements: event.target.checked });
          }}
        />
        <Checkbox
          label={t('claims.settings.reminders')}
          description={t('claims.settings.remindersHelp')}
          checked={s.reminders_enabled}
          disabled={save.isPending}
          onChange={(event) => {
            change({ reminders_enabled: event.target.checked });
          }}
        />
      </div>
    </Card>
  );
}
