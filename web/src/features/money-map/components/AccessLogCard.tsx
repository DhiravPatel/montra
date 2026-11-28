import { Card } from '@/shared/components/Card';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useAccessLog } from '../api';
import { actionLabel } from '../labels';

/** Every view and download by a contact, requests, decisions and check-ins (newest first). */
export function AccessLogCard() {
  const { t, formatLocale } = useI18n();
  const log = useAccessLog();
  let content;
  if (log.isPending) content = <LoadingState label={t('moneyMap.log.loading')} />;
  else if (log.isError) {
    content = (
      <ErrorState
        title={t('moneyMap.log.error')}
        error={log.error}
        retrying={log.isFetching}
        onRetry={() => {
          void log.refetch();
        }}
      />
    );
  } else if (log.data.length === 0) {
    content = <p className="text-sm text-fg-muted">{t('moneyMap.log.empty')}</p>;
  } else {
    content = (
      <ul className="divide-y divide-line">
        {log.data.map((entry) => {
          const at = parseTimestamp(entry.at);
          const who = entry.actor_is_me
            ? t('moneyMap.log.you')
            : (entry.actor_name ?? t('moneyMap.log.montra'));
          return (
            <li key={entry.id} className="flex flex-wrap justify-between gap-2 py-2 text-sm">
              <span className="text-fg">
                {t(actionLabel[entry.action], { who, attempt: entry.attempt ?? 1 })}
              </span>
              <span className="text-fg-muted">{at ? formatDateTime(at, formatLocale) : ''}</span>
            </li>
          );
        })}
      </ul>
    );
  }
  return (
    <Card title={t('moneyMap.log.title')} description={t('moneyMap.log.description')}>
      {content}
    </Card>
  );
}
