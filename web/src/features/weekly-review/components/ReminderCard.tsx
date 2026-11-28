import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Select } from '@/shared/components/Select';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { useToast } from '@/shared/components/toast/ToastContext';
import { useI18n } from '@/shared/i18n/I18nContext';
import { reviewApi, useReviewAction, useReviewSettings } from '../api';
import { reviewErrorMessage } from '../errors';
import { REMINDER_TIMES, weekdayLabel } from '../labels';
import type { ReviewSettings, Weekday } from '../types';
import { WEEKDAYS } from '../types';

function ReminderForm({ settings }: { settings: ReviewSettings }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const save = useReviewAction();
  const [enabled, setEnabled] = useState(settings.reminder_enabled);
  const [weekday, setWeekday] = useState<Weekday>(settings.reminder_weekday);
  const [time, setTime] = useState(settings.reminder_time);
  const [error, setError] = useState<string | null>(null);
  const changed =
    enabled !== settings.reminder_enabled ||
    weekday !== settings.reminder_weekday ||
    time !== settings.reminder_time;

  function submit() {
    setError(null);
    save.mutate(
      () =>
        reviewApi.saveSettings({
          reminder_enabled: enabled,
          reminder_weekday: weekday,
          reminder_time: time,
          version: settings.version,
        }),
      {
        onSuccess: () => {
          toast.show({ tone: 'success', title: t('weeklyReview.reminder.saved') });
        },
        onError: (err) => {
          setError(reviewErrorMessage(err, t, formatLocale));
        },
      },
    );
  }

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
    >
      <Checkbox
        label={t('weeklyReview.reminder.enable')}
        description={t('weeklyReview.reminder.enableHelp')}
        checked={enabled}
        onChange={(event) => {
          setEnabled(event.target.checked);
        }}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Select
          label={t('weeklyReview.reminder.weekday')}
          value={weekday}
          disabled={!enabled}
          options={WEEKDAYS.map((day) => ({ value: day, label: t(weekdayLabel[day]) }))}
          onChange={(event) => {
            const next = WEEKDAYS.find((day) => day === event.target.value);
            if (next) setWeekday(next);
          }}
        />
        <Select
          label={t('weeklyReview.reminder.time')}
          value={time}
          disabled={!enabled}
          help={t('weeklyReview.reminder.timeHelp', { zone: settings.timezone })}
          options={REMINDER_TIMES.map((value) => ({ value, label: value }))}
          onChange={(event) => {
            setTime(event.target.value);
          }}
        />
      </div>
      {error ? (
        <Alert tone="danger" live="assertive" title={t('weeklyReview.actionFailed')}>
          {error}
        </Alert>
      ) : null}
      <Button type="submit" variant="secondary" disabled={!changed} loading={save.isPending}>
        {t('weeklyReview.reminder.save')}
      </Button>
    </form>
  );
}

/** The optional weekly reminder: off by default, no counts or names in it. */
export function ReminderCard() {
  const { t } = useI18n();
  const settings = useReviewSettings();
  let body;
  if (settings.isPending) body = <LoadingState label={t('weeklyReview.reminder.loading')} />;
  else if (settings.isError) {
    body = hasErrorCode(settings.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="p" />
    ) : (
      <ErrorState
        titleAs="p"
        title={t('weeklyReview.reminder.error')}
        error={settings.error}
        retrying={settings.isFetching}
        onRetry={() => {
          void settings.refetch();
        }}
      />
    );
  } else {
    // Not keyed by version: the form stays mounted across a save so its
    // success message is shown; after the refetch the saved values match.
    body = <ReminderForm settings={settings.data} />;
  }
  return (
    <Card
      title={t('weeklyReview.reminder.title')}
      description={t('weeklyReview.reminder.description')}
    >
      {body}
    </Card>
  );
}
