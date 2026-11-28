import type { Money } from '@/shared/api/types';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TRANSACTION_TYPES, transactionTypeLabel } from '@/shared/finance/labels';
import type { TransactionType } from '@/shared/finance/types';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { feeKindLabel, txnKindLabel } from '../labels';
import type { CardBoundaryTxn, CardTxn } from '../types';
import { ScrollRegion } from './ScrollRegion';

const head = 'px-3 py-2 text-start font-medium text-fg-muted';
const headEnd = 'px-3 py-2 text-end font-medium text-fg-muted';

function isTransactionType(value: string): value is TransactionType {
  return (TRANSACTION_TYPES as readonly string[]).includes(value);
}

function isBoundary(txn: CardTxn | CardBoundaryTxn): txn is CardBoundaryTxn {
  return 'explains_difference' in txn;
}

/**
 * Card transactions with how each one counts: spends add to the cycle
 * total, refunds and credits subtract, payments are never counted. The
 * optional total row is the API's figure (the rows add up to it exactly).
 */
export function TxnTable({
  txns,
  caption,
  total,
  totalLabel,
}: {
  txns: readonly (CardTxn | CardBoundaryTxn)[];
  caption: string;
  total?: Money;
  totalLabel?: string;
}) {
  const { t, formatLocale } = useI18n();
  const typeName = (type: string) =>
    isTransactionType(type) ? t(transactionTypeLabel[type]) : null;
  return (
    <ScrollRegion label={caption} className="rounded-lg border border-line">
      <table className="w-full min-w-max border-collapse text-sm">
        <caption className="sr-only">{caption}</caption>
        <thead className="bg-surface-muted">
          <tr className="border-b border-line">
            <th scope="col" className={head}>
              {t('creditCards.txn.date')}
            </th>
            <th scope="col" className={head}>
              {t('creditCards.txn.description')}
            </th>
            <th scope="col" className={head}>
              {t('creditCards.txn.kind')}
            </th>
            <th scope="col" className={headEnd}>
              {t('creditCards.txn.amount')}
            </th>
            <th scope="col" className={headEnd}>
              {t('creditCards.txn.counted')}
            </th>
          </tr>
        </thead>
        <tbody>
          {txns.map((txn) => {
            const label =
              txn.merchant ??
              txn.description ??
              typeName(txn.type) ??
              t('creditCards.txn.untitled');
            return (
              <tr key={txn.id} className="border-b border-line last:border-b-0">
                <td className="px-3 py-2 whitespace-nowrap text-fg">
                  {formatLocalDate(txn.local_date, formatLocale)}
                </td>
                <th scope="row" className="px-3 py-2 text-start font-normal text-fg">
                  <span className="block">{label}</span>
                  <span className="flex flex-wrap gap-1">
                    {txn.fee_kind ? (
                      <StatusBadge tone="neutral" icon="tag">
                        {t(feeKindLabel[txn.fee_kind])}
                      </StatusBadge>
                    ) : null}
                    {txn.status === 'pending' ? (
                      <StatusBadge tone="neutral" icon="clock">
                        {t('creditCards.txn.pending')}
                      </StatusBadge>
                    ) : null}
                    {isBoundary(txn) && txn.explains_difference ? (
                      <StatusBadge tone="info" icon="scale">
                        {t('creditCards.cycle.explainsDifference')}
                      </StatusBadge>
                    ) : null}
                  </span>
                </th>
                <td className="px-3 py-2 text-fg">{t(txnKindLabel[txn.kind])}</td>
                <td className="px-3 py-2 text-end">
                  <MoneyText money={txn.amount} />
                </td>
                <td className="px-3 py-2 text-end">
                  <MoneyText money={txn.counted} signDisplay="exceptZero" />
                </td>
              </tr>
            );
          })}
        </tbody>
        {total ? (
          <tfoot>
            <tr className="border-t-2 border-line-strong bg-surface-muted">
              <th scope="row" colSpan={4} className="px-3 py-2 text-start font-semibold text-fg">
                {totalLabel ?? t('creditCards.txn.total')}
              </th>
              <td className="px-3 py-2 text-end font-semibold">
                <MoneyText money={total} />
              </td>
            </tr>
          </tfoot>
        ) : null}
      </table>
    </ScrollRegion>
  );
}
