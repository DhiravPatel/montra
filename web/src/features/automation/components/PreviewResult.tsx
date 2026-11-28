import { Fact, Facts } from '@/shared/components/Facts';
import { MoneyText } from '@/shared/components/MoneyText';
import { TextLink } from '@/shared/components/TextLink';
import { transactionPath } from '@/shared/config/paths';
import { formatLocalDate, formatLocalDateRange } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { describeChange, describeEffect, describeSkip } from '../describe';
import type { AutomationPreview, AutomationPreviewItem, AutomationTransactionRef } from '../types';

/** "Coffee · ₹250.00 · 4 Nov 2026 · HDFC Bank", linked to the transaction. */
export function TransactionLine({
  transaction,
  link = true,
}: {
  transaction: AutomationTransactionRef;
  link?: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const title = transaction.description || t('automation.preview.noDescription');
  return (
    <p className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
      {link ? (
        <TextLink to={transactionPath(transaction.id)} className="font-semibold">
          {title}
        </TextLink>
      ) : (
        <span className="font-semibold text-fg">{title}</span>
      )}
      <MoneyText money={transaction.amount} />
      <span className="text-sm text-fg-muted">
        {formatLocalDate(transaction.local_date, formatLocale)} · {transaction.account_name}
      </span>
    </p>
  );
}

function PreviewItem({ item }: { item: AutomationPreviewItem }) {
  const { t } = useI18n();
  const nothing = item.changes.length === 0 && item.effects.length === 0;
  return (
    <li className="space-y-1 py-3 first:pt-0 last:pb-0">
      <TransactionLine transaction={item.transaction} />
      <ul className="space-y-0.5 text-sm">
        {item.changes.map((change, i) => (
          <li key={`c${String(i)}`} className="text-fg">
            {describeChange(change, t)}
          </li>
        ))}
        {item.effects.map((effect, i) => (
          <li key={`e${String(i)}`} className="text-fg">
            {describeEffect(effect, t)}
          </li>
        ))}
        {item.skipped.map((skip, i) => (
          <li key={`s${String(i)}`} className="text-fg-muted">
            {describeSkip(skip, t)}
          </li>
        ))}
        {nothing ? (
          <li className="text-fg-muted">{t('automation.preview.nothingToChange')}</li>
        ) : null}
      </ul>
    </li>
  );
}

/** Counts and the matched transactions of a preview, with what would change on each. */
export function PreviewResult({ preview }: { preview: AutomationPreview }) {
  const { t, formatLocale } = useI18n();
  return (
    <div className="space-y-4">
      <p className="text-sm text-fg-muted">
        {t('automation.preview.range', {
          range: formatLocalDateRange(preview.from, preview.to, formatLocale),
        })}
      </p>
      <Facts>
        <Fact label={t('automation.preview.scanned')}>
          {t('automation.preview.transactions', { count: preview.scanned })}
        </Fact>
        <Fact label={t('automation.preview.matched')}>
          {t('automation.preview.transactions', { count: preview.matched })}
        </Fact>
        <Fact label={t('automation.preview.changed')}>
          {t('automation.preview.changedCount', {
            count: preview.changed,
            changes: preview.changes,
          })}
        </Fact>
        {preview.proposals > 0 ? (
          <Fact label={t('automation.preview.proposals')}>
            {t('automation.preview.proposalsCount', { count: preview.proposals })}
          </Fact>
        ) : null}
      </Facts>
      {preview.items.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('automation.preview.noMatches')}</p>
      ) : (
        <>
          <h3 className="text-base font-semibold text-fg">
            {t('automation.preview.itemsHeading')}
          </h3>
          <ul className="divide-y divide-line">
            {preview.items.map((item) => (
              <PreviewItem key={item.transaction.id} item={item} />
            ))}
          </ul>
          {preview.truncated ? (
            <p className="text-sm text-fg-muted">
              {t('automation.preview.truncated', { count: preview.items.length })}
            </p>
          ) : null}
        </>
      )}
    </div>
  );
}
