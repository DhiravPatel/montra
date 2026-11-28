import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { useI18n } from '@/shared/i18n/I18nContext';
import { insuranceApi, useInsuranceSettings } from '../api';
import { insuranceErrorMessage } from '../errors';
import { insuranceKeys } from '../keys';
import type { InsuranceSettings, InsuranceSettingsInput } from '../types';

type Field = 'remind_premium_due' | 'remind_in_grace' | 'remind_policy_ends';

/** The three reminders, each can be turned off (versioned save). */
export function SettingsCard() {
  const { t, formatLocale } = useI18n();
  const settings = useInsuranceSettings();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (body: InsuranceSettingsInput) => insuranceApi.saveSettings(body),
    onSuccess: (saved) => {
      setError(null);
      queryClient.setQueryData(insuranceKeys.settings(), saved);
    },
    onError: (failure) => {
      setError(insuranceErrorMessage(failure, t, formatLocale));
      void queryClient.invalidateQueries({ queryKey: insuranceKeys.settings() });
    },
  });
  if (!settings.data) return null;
  const current: InsuranceSettings = settings.data;
  const toggle = (field: Field, value: boolean) => {
    save.mutate({
      remind_premium_due: current.remind_premium_due,
      remind_in_grace: current.remind_in_grace,
      remind_policy_ends: current.remind_policy_ends,
      version: current.version,
      [field]: value,
    });
  };
  const items: { field: Field; label: string; help: string }[] = [
    {
      field: 'remind_premium_due',
      label: t('insurance.settings.premiumDue'),
      help: t('insurance.settings.premiumDueHelp'),
    },
    {
      field: 'remind_in_grace',
      label: t('insurance.settings.inGrace'),
      help: t('insurance.settings.inGraceHelp'),
    },
    {
      field: 'remind_policy_ends',
      label: t('insurance.settings.policyEnds'),
      help: t('insurance.settings.policyEndsHelp'),
    },
  ];
  return (
    <Card title={t('insurance.settings.title')} description={t('insurance.settings.description')}>
      <div className="space-y-3">
        {items.map((item) => (
          <Checkbox
            key={item.field}
            label={item.label}
            description={item.help}
            checked={current[item.field]}
            disabled={save.isPending}
            onChange={(event) => {
              toggle(item.field, event.target.checked);
            }}
          />
        ))}
      </div>
      {error ? (
        <p role="alert" className="mt-2 text-sm text-danger">
          {error}
        </p>
      ) : null}
    </Card>
  );
}
