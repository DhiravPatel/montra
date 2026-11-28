import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { Card } from '@/shared/components/Card';
import { Select } from '@/shared/components/Select';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cashDrawerApi } from '../api';
import { cashDrawerErrorMessage } from '../errors';
import { cashDrawerKeys } from '../keys';
import type { Drawer, ReminderFrequency } from '../types';

const frequencies: readonly ReminderFrequency[] = ['off', 'weekly', 'biweekly', 'monthly'];

/** Count reminder (§7.3 D): off, weekly, every two weeks or monthly. */
export function ReminderCard({ drawer }: { drawer: Drawer }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (frequency: ReminderFrequency) =>
      cashDrawerApi.updateSettings(drawer.account_id, {
        version: drawer.settings_version,
        reminder_frequency: frequency,
      }),
    onSuccess: (next) => {
      setError(null);
      queryClient.setQueryData(cashDrawerKeys.drawer(drawer.account_id), next);
      toast.show({ tone: 'success', title: t('cashDrawer.reminder.saved') });
    },
    onError: (e) => {
      setError(cashDrawerErrorMessage(e, t, formatLocale));
      void queryClient.invalidateQueries({ queryKey: cashDrawerKeys.drawer(drawer.account_id) });
    },
  });
  const next = parseTimestamp(drawer.next_reminder_at);
  return (
    <Card title={t('cashDrawer.reminder.title')} description={t('cashDrawer.reminder.description')}>
      <div className="max-w-sm space-y-2">
        <FormAlert message={error} />
        <Select
          label={t('cashDrawer.reminder.frequency')}
          value={drawer.reminder_frequency}
          disabled={save.isPending || drawer.status !== 'active'}
          onChange={(event) => {
            const value = frequencies.find((f) => f === event.target.value);
            if (value) save.mutate(value);
          }}
          options={frequencies.map((f) => ({ value: f, label: t(`cashDrawer.reminder.${f}`) }))}
        />
        {next ? (
          <p className="text-sm text-fg-muted">
            {t('cashDrawer.reminder.next', { date: formatDateTime(next, formatLocale) })}
          </p>
        ) : null}
      </div>
    </Card>
  );
}
