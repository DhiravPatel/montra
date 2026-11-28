import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { timelineIcon, timelineText } from '../labels';
import type { OwnedTimelineEntry } from '../types';

/** Purchase, status changes, services, claims, coverages and readings, newest first. */
export function TimelineCard({ entries }: { entries: readonly OwnedTimelineEntry[] }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card title={t('thingsIOwn.timeline.title')}>
      {entries.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('thingsIOwn.timeline.empty')}</p>
      ) : (
        <ol className="space-y-4">
          {entries.map((entry, index) => (
            <li key={`${entry.kind}-${entry.ref_id ?? ''}-${index}`} className="flex gap-3">
              <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted text-fg-muted">
                <Icon name={timelineIcon[entry.kind]} className="size-4" />
              </span>
              <span className="min-w-0 self-center">
                <span className="block font-semibold text-fg">{timelineText(entry, t)}</span>
                <span className="block text-sm text-fg-muted">
                  {formatLocalDate(entry.on, formatLocale)}
                </span>
              </span>
            </li>
          ))}
        </ol>
      )}
    </Card>
  );
}
