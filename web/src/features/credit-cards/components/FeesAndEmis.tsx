import { useState } from 'react';
import { Link } from 'react-router';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { EmptyState } from '@/shared/components/states';
import { loanPath } from '@/shared/config/paths';
import { formatLocalDate, formatLocalDateRange } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cardsApi } from '../api';
import { emiKindLabel, feeKindLabel } from '../labels';
import type { CardDetail, CardFee } from '../types';
import { useCardAction } from '../useCardAction';

/** Fees and interest charged per cycle, by kind (only tagged charges). */
export function FeesCard({ card, onAdd }: { card: CardDetail; onAdd: (() => void) | null }) {
  const { t, formatLocale } = useI18n();
  const formatMoney = useFormatMoney();
  const [removing, setRemoving] = useState<CardFee | null>(null);
  const remove = useCardAction(
    card.id,
    (fee: CardFee) => cardsApi.removeFee(card.id, fee.id, card.version),
    'creditCards.fee.removed',
    () => {
      setRemoving(null);
    },
  );
  return (
    <Card
      title={t('creditCards.fees.title')}
      description={t('creditCards.fees.description')}
      actions={
        onAdd ? (
          <Button variant="secondary" onClick={onAdd}>
            <Icon name="plus" className="size-4" />
            {t('creditCards.actions.addFee')}
          </Button>
        ) : null
      }
    >
      {card.fees.length === 0 ? (
        <EmptyState titleAs="h3" icon="receipt" title={t('creditCards.fees.empty')} />
      ) : (
        <ul className="space-y-4">
          {card.fees.map((cycle) => (
            <li key={cycle.statement_date} className="space-y-2 rounded-lg bg-surface-muted p-4">
              <h3 className="flex flex-wrap items-baseline justify-between gap-2 font-semibold text-fg">
                <span>
                  {t('creditCards.fees.cycle', {
                    range: formatLocalDateRange(
                      cycle.cycle_start,
                      cycle.statement_date,
                      formatLocale,
                    ),
                  })}
                </span>
                <MoneyText money={cycle.total} />
              </h3>
              <dl className="flex flex-wrap gap-x-6 gap-y-1 text-sm">
                {cycle.by_kind.map((item) => (
                  <div key={item.kind} className="flex gap-2">
                    <dt className="text-fg-muted">{t(feeKindLabel[item.kind])}</dt>
                    <dd>
                      <MoneyText money={item.amount} />
                    </dd>
                  </div>
                ))}
              </dl>
              <ul className="divide-y divide-line text-sm">
                {cycle.fees.map((fee) => (
                  <li
                    key={fee.id}
                    className="flex flex-wrap items-center justify-between gap-2 py-2"
                  >
                    <span>
                      {[
                        formatLocalDate(fee.local_date, formatLocale),
                        t(feeKindLabel[fee.kind]),
                        fee.description,
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </span>
                    <span className="flex items-center gap-2">
                      <MoneyText money={fee.amount} />
                      {card.archived ? null : (
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label={t('creditCards.fee.removeLabel', {
                            kind: t(feeKindLabel[fee.kind]),
                            amount: formatMoney(fee.amount),
                          })}
                          onClick={() => {
                            setRemoving(fee);
                          }}
                        >
                          {t('creditCards.fee.remove')}
                        </Button>
                      )}
                    </span>
                  </li>
                ))}
              </ul>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(next) => {
          if (!next) {
            setRemoving(null);
            remove.clearError();
          }
        }}
        tone="primary"
        title={t('creditCards.fee.removeTitle')}
        description={t('creditCards.fee.removeBody')}
        confirmLabel={t('creditCards.fee.remove')}
        pending={remove.pending}
        error={remove.error}
        onConfirm={() => {
          if (removing) remove.run(removing);
        }}
      />
    </Card>
  );
}

/** Purchases turned into card EMIs, each a loan in Loans & EMIs. */
export function EmisCard({ card, onAdd }: { card: CardDetail; onAdd: (() => void) | null }) {
  const { t, formatLocale } = useI18n();
  return (
    <Card
      title={t('creditCards.emis.title')}
      description={t('creditCards.emis.description')}
      actions={
        onAdd ? (
          <Button variant="secondary" onClick={onAdd}>
            <Icon name="landmark" className="size-4" />
            {t('creditCards.actions.emi')}
          </Button>
        ) : null
      }
    >
      {card.emis.length === 0 ? (
        <EmptyState titleAs="h3" icon="landmark" title={t('creditCards.emis.empty')} />
      ) : (
        <ul className="divide-y divide-line">
          {card.emis.map((emi) => (
            <li
              key={emi.id}
              className="flex flex-col gap-1 py-3 sm:flex-row sm:items-center sm:justify-between"
            >
              <span className="min-w-0 text-sm">
                <span className="block font-medium text-fg">
                  {emi.description ?? t('creditCards.txn.untitled')}
                </span>
                <span className="block text-fg-muted">
                  {[
                    formatLocalDate(emi.purchase_on, formatLocale),
                    t(emiKindLabel[emi.kind]),
                    t('creditCards.emis.months', { count: emi.tenure_months }),
                  ].join(' · ')}
                </span>
              </span>
              <span className="flex items-center gap-3">
                <MoneyText money={emi.amount} className="font-medium" />
                {emi.loan_id ? (
                  <Link
                    to={loanPath(emi.loan_id)}
                    className="text-sm text-accent underline underline-offset-4"
                  >
                    {t('creditCards.emis.openLoan')}
                  </Link>
                ) : null}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
