import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { Disclosure } from '@/shared/components/Disclosure';
import { MoneyText } from '@/shared/components/MoneyText';
import { cardCyclePath } from '@/shared/config/paths';
import { isZeroDecimal } from '@/shared/formatting/decimal';
import { formatLocalDate, formatLocalDateRange } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { CardCurrentCycle, CardCycleTotals, CardDetail, CardStatementView } from '../types';
import { CardStatusChip, EstimateBadge, PaidLateNote } from './States';

const box = 'space-y-3 rounded-lg bg-surface-muted p-4 sm:p-5';

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-sm">
      <dt className="min-w-0 text-fg-muted">{label}</dt>
      <dd className="min-w-0 text-fg">{children}</dd>
    </div>
  );
}

/** "Calculations are shown": Montra's cycle total = spends − refunds and credits; payments never count. */
export function CycleTotalExplain({ totals }: { totals: CardCycleTotals }) {
  const { t } = useI18n();
  const formatMoney = useFormatMoney();
  return (
    <Disclosure summary={t('creditCards.cycleTotal.how')}>
      <div className="space-y-2 border-s-2 border-accent py-1 ps-4 text-sm text-fg">
        <p>
          {t('creditCards.cycleTotal.howBody', {
            spends: formatMoney(totals.spends),
            credits: formatMoney(totals.credits),
            total: formatMoney(totals.total),
            count: totals.count,
          })}
        </p>
        <p>{t('creditCards.cycleTotal.payments', { payments: formatMoney(totals.payments) })}</p>
      </div>
    </Disclosure>
  );
}

/**
 * The billed side: the last closed cycle's recorded statement with its
 * status, or Montra's estimate when none is recorded (never an estimated
 * minimum due).
 */
export function BilledPanel({ card, view }: { card: CardDetail; view: CardStatementView }) {
  const { t, formatLocale } = useI18n();
  return (
    <section aria-labelledby="card-billed" className={box}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 id="card-billed" className="font-bold tracking-tight text-fg">
          {t('creditCards.billed.title')}
        </h3>
        <CardStatusChip status={view.status} />
      </div>
      <p className="text-sm text-fg-muted">
        {t('creditCards.billed.cycle', {
          range: formatLocalDateRange(view.cycle_start, view.statement_date, formatLocale),
        })}
      </p>
      <PaidLateNote status={view.status} />
      {view.recorded && view.statement_amount ? (
        <dl className="space-y-2">
          <Row label={t('creditCards.statement.amount')}>
            <MoneyText
              money={view.statement_amount}
              className="text-2xl font-bold tracking-tight"
            />
          </Row>
          {view.minimum_due ? (
            <Row label={t('creditCards.statement.minimum')}>
              <MoneyText money={view.minimum_due} />
            </Row>
          ) : null}
          <Row label={t('creditCards.statement.dueDate')}>
            {formatLocalDate(view.due_date, formatLocale)}
          </Row>
          <Row label={t('creditCards.billed.paidOnTime')}>
            <MoneyText money={view.paid_on_time} />
          </Row>
          {!isZeroDecimal(view.paid_after_due.amount) ? (
            <Row label={t('creditCards.billed.paidAfterDue')}>
              <MoneyText money={view.paid_after_due} />
            </Row>
          ) : null}
          {view.remaining ? (
            <Row label={t('creditCards.billed.remaining')}>
              <MoneyText money={view.remaining} className="font-medium" />
            </Row>
          ) : null}
          <Row label={t('creditCards.billed.montraTotal')}>
            <MoneyText money={view.montra.total} />
          </Row>
          {view.difference ? (
            <Row label={t('creditCards.billed.difference')}>
              <MoneyText money={view.difference} signDisplay="exceptZero" />
            </Row>
          ) : null}
        </dl>
      ) : (
        <div className="space-y-2">
          <dl className="space-y-2">
            <Row label={t('creditCards.billed.estimate')}>
              <span className="inline-flex flex-wrap items-center gap-2">
                {view.estimate_amount ? (
                  <MoneyText
                    money={view.estimate_amount}
                    className="text-2xl font-bold tracking-tight"
                  />
                ) : null}
                <EstimateBadge />
              </span>
            </Row>
            <Row label={t('creditCards.billed.dueEstimated')}>
              {formatLocalDate(view.due_date, formatLocale)}
            </Row>
            <Row label={t('creditCards.billed.paidOnTime')}>
              <MoneyText money={view.paid_on_time} />
            </Row>
          </dl>
          <p className="text-sm text-fg">{t('creditCards.estimate.note')}</p>
          <p className="text-sm text-fg-muted">{t('creditCards.estimate.noMinimum')}</p>
        </div>
      )}
      <p className="text-sm">
        <Link
          to={cardCyclePath(card.id, view.statement_date)}
          className="text-accent underline underline-offset-4"
        >
          {t('creditCards.billed.compare')}
        </Link>
      </p>
    </section>
  );
}

/** The unbilled side: the open cycle so far (statement date and due date ahead). */
export function UnbilledPanel({ cycle }: { cycle: CardCurrentCycle }) {
  const { t, formatLocale } = useI18n();
  return (
    <section aria-labelledby="card-unbilled" className={box}>
      <h3 id="card-unbilled" className="font-bold tracking-tight text-fg">
        {t('creditCards.unbilled.title')}
      </h3>
      <p className="text-sm text-fg-muted">
        {t('creditCards.unbilled.cycle', {
          range: formatLocalDateRange(cycle.start, cycle.end, formatLocale),
        })}
      </p>
      <dl className="space-y-2">
        <Row label={t('creditCards.unbilled.total')}>
          <MoneyText money={cycle.unbilled.total} className="text-2xl font-bold tracking-tight" />
        </Row>
        <Row label={t('creditCards.unbilled.spends')}>
          <MoneyText money={cycle.unbilled.spends} />
        </Row>
        <Row label={t('creditCards.unbilled.credits')}>
          <MoneyText money={cycle.unbilled.credits} />
        </Row>
        <Row label={t('creditCards.unbilled.payments')}>
          <MoneyText money={cycle.unbilled.payments} />
        </Row>
        <Row label={t('creditCards.unbilled.statementOn')}>
          {formatLocalDate(cycle.end, formatLocale)}
        </Row>
        <Row label={t('creditCards.unbilled.dueOn')}>
          {formatLocalDate(cycle.due_date, formatLocale)}
        </Row>
      </dl>
    </section>
  );
}
