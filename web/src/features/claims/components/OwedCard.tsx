import { Link } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Card } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { paths } from '@/shared/config/paths';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useClaimsSummary } from '../api';

/**
 * "Owed by employers": approved and unpaid plus submitted claims per payer
 * and currency (never added across currencies). Recorded, not guaranteed:
 * the same figures appear in net worth as a receivable.
 */
export function OwedCard() {
  const { t } = useI18n();
  const summary = useClaimsSummary();
  let body;
  if (summary.isPending) {
    body = (
      <LoadingState label={t('claims.owed.loading')}>
        <Skeleton className="h-16 w-full" aria-hidden="true" />
      </LoadingState>
    );
  } else if (summary.isError) {
    body = hasErrorCode(summary.error, 'FORBIDDEN') ? (
      <PermissionDenied titleAs="p" />
    ) : (
      <ErrorState
        titleAs="p"
        title={t('claims.owed.error')}
        error={summary.error}
        retrying={summary.isFetching}
        onRetry={() => {
          void summary.refetch();
        }}
      />
    );
  } else {
    const data = summary.data;
    body = (
      <div className="space-y-4">
        {data.owed.length === 0 ? (
          <p className="text-fg">{t('claims.owed.empty')}</p>
        ) : (
          <ul className="space-y-3">
            {data.owed.map((row) => (
              <li
                key={`${row.payer_id}-${row.currency}`}
                className="rounded-lg bg-surface-muted p-4 sm:p-5"
              >
                <p className="font-bold tracking-tight text-fg">
                  {row.payer_name} · {row.currency}
                </p>
                <dl className="mt-3 grid items-end gap-x-6 gap-y-3 text-sm sm:grid-cols-3">
                  <div className="min-w-0">
                    <dt className="text-fg-muted">{t('claims.owed.approved')}</dt>
                    <dd className="mt-0.5 text-lg font-bold tracking-tight text-fg">
                      <MoneyText money={row.approved_unpaid} />
                    </dd>
                  </div>
                  <div className="min-w-0">
                    <dt className="text-fg-muted">{t('claims.owed.submitted')}</dt>
                    <dd className="mt-0.5 text-lg font-bold tracking-tight text-fg">
                      <MoneyText money={row.submitted} />
                    </dd>
                  </div>
                  <div className="min-w-0">
                    <dt className="text-fg-muted">{t('claims.owed.total')}</dt>
                    <dd className="mt-0.5 text-2xl font-bold tracking-tight text-fg">
                      <MoneyText money={row.total} />
                    </dd>
                  </div>
                </dl>
              </li>
            ))}
          </ul>
        )}
        {data.totals.length > 1 ? (
          <ul className="space-y-1 text-sm text-fg">
            {data.totals.map((total) => (
              <li key={total.currency}>
                {t('claims.owed.totalIn', { currency: total.currency })}:{' '}
                <MoneyText money={total.total} />
              </li>
            ))}
          </ul>
        ) : null}
        <ul className="space-y-1 text-sm text-fg">
          <li>{t('claims.owed.open', { count: data.counts.open })}</li>
          {data.oldest_waiting_days !== undefined ? (
            <li>{t('claims.owed.oldest', { count: data.oldest_waiting_days })}</li>
          ) : null}
          {data.unclaimed_count > 0 ? (
            <li>
              <Link
                to={`${paths.transactions}?reimbursable=unclaimed`}
                className="underline underline-offset-4"
              >
                {t('claims.owed.unclaimed', { count: data.unclaimed_count })}
              </Link>
            </li>
          ) : null}
        </ul>
        <p className="text-sm text-fg-muted">{t('claims.owed.label')}</p>
      </div>
    );
  }
  return (
    <Card title={t('claims.owed.title')} description={t('claims.owed.description')}>
      {body}
    </Card>
  );
}
