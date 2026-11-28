import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { Skeleton } from '@/shared/components/Skeleton';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { accountCashCountPath, accountCashPath, paths } from '@/shared/config/paths';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useCashDrawers } from '../api';
import { WidgetCard } from '../components/WidgetCard';

/** Envelopes shown per drawer on the card (the drawer page lists all). */
const ENVELOPES_SHOWN = 4;

/**
 * Cash Drawer (§9 widget `cash_drawer`): each cash account's balance, when
 * it was last counted and its envelopes. Loads its own data.
 */
export function CashDrawerWidget({ title }: { title: string }) {
  const { t, formatLocale } = useI18n();
  const drawers = useCashDrawers();
  const scope = t('dashboard.cashDrawer.scope');
  if (drawers.isPending) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <LoadingState label={t('dashboard.cashDrawer.loading')}>
          <Skeleton className="h-16 w-full" aria-hidden="true" />
        </LoadingState>
      </WidgetCard>
    );
  }
  if (drawers.isError) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        {hasErrorCode(drawers.error, 'FORBIDDEN') ? (
          <PermissionDenied titleAs="p" />
        ) : (
          <ErrorState
            titleAs="p"
            title={t('dashboard.cashDrawer.error')}
            error={drawers.error}
            retrying={drawers.isFetching}
            onRetry={() => {
              void drawers.refetch();
            }}
          />
        )}
      </WidgetCard>
    );
  }
  if (drawers.data.length === 0) {
    return (
      <WidgetCard title={title} scopeLabel={scope}>
        <EmptyState
          titleAs="p"
          icon="wallet"
          title={t('dashboard.cashDrawer.empty')}
          description={t('dashboard.cashDrawer.emptyBody')}
          action={
            <ButtonLink to={paths.accountNew} size="sm">
              {t('dashboard.cashDrawer.add')}
            </ButtonLink>
          }
        />
      </WidgetCard>
    );
  }
  return (
    <WidgetCard title={title} scopeLabel={scope}>
      <ul className="divide-y divide-line">
        {drawers.data.map((d) => {
          const last = parseTimestamp(d.last_counted_at);
          const shown = d.envelopes.slice(0, ENVELOPES_SHOWN);
          return (
            <li key={d.account_id} className="py-5 first:pt-0 last:pb-0">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0 space-y-1">
                  <h3 className="font-semibold text-fg">
                    <TextLink to={accountCashPath(d.account_id)}>{d.account_name}</TextLink>
                  </h3>
                  <p className="text-2xl font-bold tracking-tight">
                    <MoneyText money={d.balance} emphasis="signed" />
                  </p>
                  <p className="text-sm text-fg-muted">
                    {last
                      ? t('dashboard.cashDrawer.lastCounted', {
                          date: formatDateTime(last, formatLocale),
                        })
                      : t('dashboard.cashDrawer.neverCounted')}
                  </p>
                </div>
                <ButtonLink to={accountCashCountPath(d.account_id)} size="sm" variant="secondary">
                  <Icon name="banknote" className="size-4" />
                  {t('dashboard.cashDrawer.count', { name: d.account_name })}
                </ButtonLink>
              </div>
              {shown.length > 0 ? (
                <ul
                  className="mt-4 grid gap-x-8 gap-y-2 sm:grid-cols-2"
                  aria-label={t('dashboard.cashDrawer.envelopes', { name: d.account_name })}
                >
                  {shown.map((e) => (
                    <li key={e.id} className="flex items-center gap-2 text-sm">
                      <span
                        className="size-3 shrink-0 rounded-full"
                        style={{ backgroundColor: e.color }}
                        aria-hidden="true"
                      />
                      <span className="min-w-0 flex-1 truncate">{e.name}</span>
                      <MoneyText money={e.balance} emphasis={e.negative ? 'signed' : 'none'} />
                    </li>
                  ))}
                  <li className="flex items-center gap-2 text-sm text-fg-muted">
                    <span className="min-w-0 flex-1">{t('dashboard.cashDrawer.unassigned')}</span>
                    <MoneyText money={d.unassigned} emphasis="signed" />
                  </li>
                </ul>
              ) : null}
              {d.envelopes.length > ENVELOPES_SHOWN ? (
                <p className="mt-2 text-sm">
                  <TextLink to={accountCashPath(d.account_id)}>
                    {t('dashboard.cashDrawer.allEnvelopes', { count: d.envelopes.length })}
                  </TextLink>
                </p>
              ) : null}
            </li>
          );
        })}
      </ul>
    </WidgetCard>
  );
}
