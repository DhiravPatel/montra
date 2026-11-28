import { useQueryClient } from '@tanstack/react-query';
import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState, ErrorState, LoadingState, PermissionDenied } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { accountCashPath } from '@/shared/config/paths';
import { formatDateTime, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useCount, useDrawer } from '../api';
import { CountResult } from '../components/CountResult';
import { DrawerQueryState, DrawerSkeleton } from '../components/DrawerStates';
import { cashDrawerKeys } from '../keys';
import type { CashCount, Drawer } from '../types';

/**
 * One saved count, opened from the count history (§7.5): the notes and
 * coins counted (value × quantity = subtotal), the total against what
 * Montra expected, how it was resolved and what it recorded, and whether
 * back-dated entries changed its balance since. An open count is resolved
 * here with the same sheet as right after counting.
 */
export function CashCountDetailPage() {
  const { t } = useI18n();
  useDocumentTitle(t('cashDrawer.detail.documentTitle'));
  const { accountId = '', countId = '' } = useParams();
  const drawer = useDrawer(accountId);
  if (!drawer.isSuccess) {
    return (
      <DrawerQueryState
        accountId={accountId}
        isPending={drawer.isPending}
        error={drawer.error}
        retrying={drawer.isFetching}
        onRetry={() => {
          void drawer.refetch();
        }}
      />
    );
  }
  return <CountDetail drawer={drawer.data} accountId={accountId} countId={countId} />;
}

function CountDetail({
  drawer,
  accountId,
  countId,
}: {
  drawer: Drawer;
  accountId: string;
  countId: string;
}) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const count = useCount(accountId, countId);
  const back = (
    <p className="mb-2">
      <TextLink to={accountCashPath(accountId)}>
        <Icon name="arrow-left" className="me-1 inline size-4" />
        {t('cashDrawer.backToDrawer', { name: drawer.account_name })}
      </TextLink>
    </p>
  );

  if (count.isPending) {
    return (
      <>
        {back}
        <LoadingState label={t('cashDrawer.detail.loading')}>
          <DrawerSkeleton />
        </LoadingState>
      </>
    );
  }
  // Someone else's count, or one of another account, is simply not found here.
  if (
    hasErrorCode(count.error, 'NOT_FOUND') ||
    (count.data !== undefined && count.data.account_id !== accountId)
  ) {
    return (
      <>
        {back}
        <EmptyState
          titleAs="h2"
          icon="wallet"
          title={t('cashDrawer.detail.notFound')}
          description={t('cashDrawer.detail.notFoundBody')}
          action={
            <ButtonLink to={accountCashPath(accountId)}>
              {t('cashDrawer.result.toDrawer')}
            </ButtonLink>
          }
        />
      </>
    );
  }
  if (!count.data) {
    return (
      <>
        {back}
        {hasErrorCode(count.error, 'FORBIDDEN') ? (
          <PermissionDenied titleAs="h2" />
        ) : (
          <ErrorState
            titleAs="h2"
            title={t('cashDrawer.detail.error')}
            error={count.error}
            retrying={count.isFetching}
            onRetry={() => {
              void count.refetch();
            }}
          />
        )}
      </>
    );
  }

  const c = count.data;
  const at = parseTimestamp(c.counted_at);
  const when = at ? formatDateTime(at, formatLocale) : formatLocalDate(c.local_date, formatLocale);
  return (
    <>
      {back}
      <PageHeader
        title={t('cashDrawer.result.title', { name: drawer.account_name })}
        description={
          c.envelope_name
            ? t('cashDrawer.detail.countedAtEnvelope', { name: c.envelope_name, date: when })
            : t('cashDrawer.detail.countedAt', { date: when })
        }
      />
      <CountResult
        count={c}
        accountId={accountId}
        active={drawer.status === 'active'}
        onChange={(next) => {
          queryClient.setQueryData(cashDrawerKeys.count(accountId, countId), next);
        }}
        details={<CountLines count={c} />}
      />
    </>
  );
}

/** The counted notes and coins: value × quantity = subtotal, and the total. */
function CountLines({ count }: { count: CashCount }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const pieces = new Intl.NumberFormat(formatLocale);
  return (
    <Card title={t('cashDrawer.detail.linesTitle')}>
      {count.lines.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('cashDrawer.detail.noLines')}</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <caption className="sr-only">{t('cashDrawer.detail.linesTitle')}</caption>
            <thead>
              <tr className="text-fg-muted">
                <th scope="col" className="py-2 pe-3 text-start font-medium">
                  {t('cashDrawer.detail.denomination')}
                </th>
                <th scope="col" className="px-3 py-2 text-end font-medium">
                  {t('cashDrawer.detail.quantity')}
                </th>
                <th scope="col" className="py-2 ps-3 text-end font-medium">
                  {t('cashDrawer.detail.subtotal')}
                </th>
              </tr>
            </thead>
            <tbody>
              {count.lines.map((line) => {
                const value = formatMoney(line.value);
                return (
                  <tr key={`${line.kind}:${line.value.amount}`} className="border-t border-line">
                    <th scope="row" className="py-2 pe-3 text-start font-medium text-fg">
                      {line.kind === 'note'
                        ? t('cashCounter.noteName', { value })
                        : t('cashCounter.coinName', { value })}
                    </th>
                    <td className="px-3 py-2 text-end tabular-nums text-fg">
                      × {pieces.format(line.quantity)}
                    </td>
                    <td className="py-2 ps-3 text-end text-fg">
                      <MoneyText money={line.subtotal} />
                    </td>
                  </tr>
                );
              })}
            </tbody>
            <tfoot>
              <tr className="border-t-2 border-line-strong">
                <th scope="row" colSpan={2} className="py-2 pe-3 text-start font-semibold text-fg">
                  {t('cashDrawer.detail.total')}
                </th>
                <td className="py-2 ps-3 text-end font-semibold text-fg">
                  <MoneyText money={count.total} />
                </td>
              </tr>
            </tfoot>
          </table>
        </div>
      )}
    </Card>
  );
}
