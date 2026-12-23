import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useI18n } from '@/shared/i18n/I18nContext';
import { hisaabApi } from '../api';
import { hisaabErrorMessage } from '../errors';
import { hisaabKeys } from '../keys';
import { statusLook } from '../labels';
import type { HisaabItem, MarkStatus } from '../types';

const pill =
  'inline-flex min-h-9 items-center rounded-full border border-line px-3 text-sm font-medium text-fg ' +
  'hover:bg-surface-muted aria-pressed:border-accent aria-pressed:bg-accent-soft aria-pressed:font-bold ' +
  'disabled:opacity-60';

/**
 * Today in one tap from the list: present, absent or half day for a
 * helper; delivered or skipped for a supply. On a day off the only choice
 * is "came today" (an extra day). The server keeps only what differs from
 * the usual, so tapping the usual again changes nothing.
 */
export function QuickMark({ item }: { item: HisaabItem }) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const today = item.today;
  const mark = useMutation({
    mutationFn: (status: MarkStatus) => hisaabApi.setDay(item.id, today?.date ?? '', { status }),
    onSuccess: (month) => {
      setError(null);
      queryClient.setQueryData(hisaabKeys.month(item.id, month.month), month);
      void queryClient.invalidateQueries({ queryKey: hisaabKeys.all });
    },
    onError: (failure) => {
      setError(hisaabErrorMessage(failure, t, formatLocale));
    },
  });
  if (!today || item.archived) return null;
  let options: Exclude<MarkStatus, 'usual'>[];
  if (item.kind === 'supply') {
    options = today.scheduled ? ['delivered', 'skipped'] : [];
  } else {
    options = today.scheduled ? ['present', 'absent', 'half_day'] : ['present'];
  }
  const current = today.status;
  return (
    <div className="mt-2">
      <div
        role="group"
        aria-label={t('hisaab.quick.label', { name: item.label })}
        className="flex flex-wrap items-center gap-2"
      >
        {!today.scheduled ? (
          <span className="text-sm text-fg-muted">
            {item.kind === 'supply' ? t('hisaab.quick.noDelivery') : t('hisaab.quick.dayOff')}
          </span>
        ) : null}
        {options.map((status) => {
          const pressed = current === status;
          const label =
            !today.scheduled && status === 'present'
              ? t('hisaab.quick.cameToday')
              : t(statusLook[status].label);
          return (
            <button
              key={status}
              type="button"
              className={pill}
              aria-pressed={pressed}
              disabled={mark.isPending}
              onClick={() => {
                if (!today.scheduled && pressed) {
                  mark.mutate('usual');
                  return;
                }
                if (!pressed) mark.mutate(status);
              }}
            >
              {label}
            </button>
          );
        })}
      </div>
      {error ? (
        <p role="alert" className="mt-1 text-sm font-medium text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}
