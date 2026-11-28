import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextLink } from '@/shared/components/TextLink';
import { accountCashCountDetailPath } from '@/shared/config/paths';
import { formatDateTime, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useCountHistory } from '../api';
import type { CountStatus } from '../types';

const tones: Record<CountStatus, 'success' | 'warning' | 'neutral' | 'info'> = {
  matched: 'success',
  resolved: 'success',
  open: 'warning',
  left: 'neutral',
};

/**
 * Count history on the account, newest first, with back-dated changes
 * flagged. Each count opens its detail (and an open one can be resolved there).
 */
export function HistoryCard({ accountId }: { accountId: string }) {
  const { t, formatLocale } = useI18n();
  const history = useCountHistory(accountId);
  const counts = history.data?.pages.flatMap((p) => p.items) ?? [];
  return (
    <Card title={t('cashDrawer.history.title')}>
      {history.isPending ? (
        <Skeleton className="h-24 w-full" />
      ) : history.isError ? (
        <Alert tone="danger" title={t('cashDrawer.history.error')}>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => {
              void history.refetch();
            }}
          >
            {t('common.retry')}
          </Button>
        </Alert>
      ) : counts.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('cashDrawer.history.empty')}</p>
      ) : (
        <div className="space-y-3">
          <ul className="divide-y divide-line">
            {counts.map((c) => {
              const at = parseTimestamp(c.counted_at);
              const when = at
                ? formatDateTime(at, formatLocale)
                : formatLocalDate(c.local_date, formatLocale);
              return (
                <li
                  key={c.id}
                  className="flex flex-wrap items-center gap-x-4 gap-y-1 py-3.5 first:pt-0 last:pb-0"
                >
                  <div className="min-w-0 flex-1">
                    <p className="font-semibold text-fg">
                      <TextLink
                        to={accountCashCountDetailPath(accountId, c.id)}
                        aria-label={t('cashDrawer.history.open', { date: when })}
                      >
                        {when}
                      </TextLink>
                      {c.envelope_name ? ` · ${c.envelope_name}` : ''}
                    </p>
                    <p className="text-sm text-fg-muted">
                      {t('cashDrawer.history.counted')} <MoneyText money={c.total} /> ·{' '}
                      {t('cashDrawer.history.difference')}{' '}
                      <MoneyText money={c.difference} emphasis="signed" />
                    </p>
                    {c.balance_changed_since ? (
                      <p className="text-sm text-warning">
                        {t('cashDrawer.history.changedSince')}
                        {c.changed_by ? (
                          <>
                            {' '}
                            (<MoneyText money={c.changed_by} signDisplay="exceptZero" />)
                          </>
                        ) : null}
                      </p>
                    ) : null}
                  </div>
                  <StatusBadge tone={tones[c.status]}>
                    {t(`cashDrawer.status.${c.status}`)}
                  </StatusBadge>
                </li>
              );
            })}
          </ul>
          {history.hasNextPage ? (
            <Button
              variant="secondary"
              size="sm"
              loading={history.isFetchingNextPage}
              onClick={() => {
                void history.fetchNextPage();
              }}
            >
              {t('cashDrawer.history.more')}
            </Button>
          ) : null}
        </div>
      )}
    </Card>
  );
}
