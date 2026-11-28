import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { useToast } from '@/shared/components/toast/ToastContext';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useT } from '@/shared/i18n/I18nContext';
import { yearReviewApi } from '../api';
import { settingsErrorMessage } from '../errors';
import { yearReviewKeys } from '../keys';
import type { YearReviewOverview, YearReviewSettings } from '../types';

function SettingsForm({
  settings,
  notice,
  onStale,
}: {
  settings: YearReviewSettings;
  /** Said after a reload because the settings changed elsewhere. */
  notice: string | null;
  /** Shows (or clears, with null) the changed-elsewhere notice. */
  onStale: (message: string | null) => void;
}) {
  const t = useT();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [yearly, setYearly] = useState(settings.yearly_notification);
  const [monthly, setMonthly] = useState(settings.monthly_notification);
  const [pinned, setPinned] = useState(settings.dashboard_pinned);
  const [error, setError] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: () =>
      yearReviewApi.updateSettings({
        version: settings.version,
        yearly_notification: yearly,
        monthly_notification: monthly,
        dashboard_pinned: pinned,
      }),
    onMutate: () => {
      setError(null);
      onStale(null);
    },
    onSuccess: (next) => {
      queryClient.setQueryData<YearReviewOverview>(yearReviewKeys.overview(), (overview) =>
        overview ? { ...overview, settings: next } : overview,
      );
      // Pinning changes whether the dashboard card shows.
      void queryClient.invalidateQueries({ queryKey: yearReviewKeys.overview() });
      toast.show({ tone: 'success', title: t('yearInReview.settings.saved') });
    },
    onError: (failure) => {
      const message = settingsErrorMessage(failure, t);
      if (hasErrorCode(failure, 'VERSION_CONFLICT')) {
        onStale(message);
        void queryClient.invalidateQueries({ queryKey: yearReviewKeys.overview() });
        return;
      }
      setError(message);
    },
  });
  const changed =
    yearly !== settings.yearly_notification ||
    monthly !== settings.monthly_notification ||
    pinned !== settings.dashboard_pinned;
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (!save.isPending) save.mutate();
      }}
    >
      <FormAlert message={error ?? notice} />
      <Checkbox
        label={t('yearInReview.settings.yearly')}
        description={t('yearInReview.settings.yearlyHelp')}
        checked={yearly}
        onChange={(event) => {
          setYearly(event.target.checked);
        }}
      />
      <Checkbox
        label={t('yearInReview.settings.monthly')}
        description={t('yearInReview.settings.monthlyHelp')}
        checked={monthly}
        onChange={(event) => {
          setMonthly(event.target.checked);
        }}
      />
      <Checkbox
        label={t('yearInReview.settings.pinned')}
        description={t('yearInReview.settings.pinnedHelp')}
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
        {t('yearInReview.settings.save')}
      </Button>
    </form>
  );
}

/**
 * Notifications (yearly on unless turned off, monthly opt-in) and keeping
 * the dashboard card all year. A stale version (changed elsewhere) reloads
 * the settings and says so.
 */
export function SettingsCard({ settings }: { settings: YearReviewSettings }) {
  const t = useT();
  const [notice, setNotice] = useState<string | null>(null);
  return (
    <Card title={t('yearInReview.settings.title')}>
      <SettingsForm
        key={settings.version}
        settings={settings}
        notice={notice}
        onStale={setNotice}
      />
    </Card>
  );
}
