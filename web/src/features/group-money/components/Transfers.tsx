import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { iouPath, settlementPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { settlementMethodLabel } from '../labels';
import { type People, byCurrency, settlementTitle, useTransferSentence } from '../people';
import type { GroupTransfer, Settlement } from '../types';
import { ImportedBadge, SettlementStatusBadge } from './StatusBadges';

/** Debts or suggested payments from the server, per currency, with an optional action per row. */
export function TransferList({
  transfers,
  people,
  label,
  action,
}: {
  transfers: readonly GroupTransfer[];
  people: People;
  /** Accessible name for each currency's list. */
  label: (currency: string) => string;
  action?: (transfer: GroupTransfer) => ReactNode;
}) {
  const sentence = useTransferSentence(people);
  const groups = byCurrency(transfers, (transfer) => transfer.amount.currency);
  return (
    <div className="space-y-4">
      {groups.map(([currency, items]) => (
        <section key={currency} aria-label={label(currency)}>
          {groups.length > 1 ? (
            <h3 className="mb-2 text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
              {currency}
            </h3>
          ) : null}
          <ul className="divide-y divide-line">
            {items.map((transfer) => (
              <li
                key={`${transfer.from_user_id}-${transfer.to_user_id}`}
                className="flex flex-wrap items-center justify-between gap-3 py-3.5 first:pt-0 last:pb-0"
              >
                <span className={transfer.involves_me ? 'font-semibold text-fg' : 'text-fg'}>
                  {sentence(transfer)}
                </span>
                <span className="flex flex-wrap items-center gap-3">
                  <MoneyText money={transfer.amount} className="font-bold" />
                  {action ? action(transfer) : null}
                </span>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}

/** One settlement in a list: who paid whom, when, how, and its two-sided status. */
export function SettlementRow({
  settlement,
  people,
  groupId,
}: {
  settlement: Settlement;
  people: People;
  groupId: string;
}) {
  const { t, formatLocale } = useI18n();
  const title = settlementTitle(settlement, people, t);
  return (
    <li className="flex gap-4 py-3.5 first:pt-0 last:pb-0">
      <span className="inline-flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-muted text-fg-muted">
        <Icon name="handshake" className="size-5" />
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0 space-y-1">
          <Link
            to={settlementPath(groupId, settlement.id)}
            className="font-semibold text-fg underline-offset-4 hover:underline"
          >
            {title}
          </Link>
          <p className="text-sm text-fg-muted">
            {formatLocalDate(settlement.settled_on, formatLocale)} ·{' '}
            {t(settlementMethodLabel[settlement.method])}
          </p>
          <span className="flex flex-wrap gap-2">
            <SettlementStatusBadge status={settlement.status} />
            <ImportedBadge mark={settlement.import} />
            {settlement.converted_to_iou && settlement.iou_id ? (
              <Link
                to={iouPath(settlement.iou_id)}
                className="rounded-full underline-offset-4 hover:underline"
              >
                <StatusBadge tone="info" icon="handshake">
                  {t('groupMoney.settlement.converted')}
                </StatusBadge>
              </Link>
            ) : settlement.converted_to_iou ? (
              <StatusBadge tone="info" icon="handshake">
                {t('groupMoney.settlement.converted')}
              </StatusBadge>
            ) : null}
          </span>
        </div>
        <MoneyText money={settlement.amount} className="shrink-0 font-bold" />
      </div>
    </li>
  );
}
