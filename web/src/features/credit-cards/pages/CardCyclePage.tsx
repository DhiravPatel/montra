import { useParams } from 'react-router';
import { hasErrorCode } from '@/shared/api/errors';
import { Alert } from '@/shared/components/Alert';
import { Card as Section } from '@/shared/components/Card';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { TextLink } from '@/shared/components/TextLink';
import { EmptyState } from '@/shared/components/states';
import { cardPath } from '@/shared/config/paths';
import { formatLocalDate, formatLocalDateRange } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useCardCycle } from '../api';
import { CycleTotalExplain } from '../components/BilledPanels';
import { CardStatusChip, EstimateBadge, PaidLateNote, QueryState } from '../components/States';
import { TxnTable } from '../components/TxnTable';
import { cardErrorMessage } from '../errors';
import { explanationLabel } from '../labels';
import type { CardBoundaryTxn, CardTxn } from '../types';

function TxnSection({
  title,
  description,
  txns,
  caption,
  empty,
  total,
  totalLabel,
}: {
  title: string;
  description: string;
  txns: readonly (CardTxn | CardBoundaryTxn)[];
  caption: string;
  empty: string;
  total?: Parameters<typeof TxnTable>[0]['total'];
  totalLabel?: string;
}) {
  return (
    <Section title={title} description={description}>
      {txns.length === 0 ? (
        <p className="text-sm text-fg-muted">{empty}</p>
      ) : (
        <TxnTable
          txns={txns}
          caption={caption}
          {...(total ? { total } : {})}
          {...(totalLabel ? { totalLabel } : {})}
        />
      )}
    </Section>
  );
}

/**
 * One cycle's statement next to Montra's total (WAVE3 §2.2): the
 * difference, Montra's side (its rows add up to the total exactly),
 * payments (never counted), the transactions just outside each end that
 * the bank may have billed differently, and what was carried over.
 */
export function CardCyclePage() {
  const { t, formatLocale } = useI18n();
  const { cardId = '', statementDate = '' } = useParams();
  const cycle = useCardCycle(cardId, statementDate);
  useDocumentTitle(t('creditCards.cycle.title'));
  const back = (
    <p className="mb-2">
      <TextLink to={cardPath(cardId)}>{t('creditCards.cycle.back')}</TextLink>
    </p>
  );

  if (cycle.isPending || cycle.isError) {
    const rule =
      cycle.isError && hasErrorCode(cycle.error, 'DOMAIN_RULE_VIOLATION')
        ? cardErrorMessage(cycle.error, t, formatLocale)
        : null;
    return (
      <>
        {back}
        <PageHeader title={t('creditCards.cycle.title')} />
        {rule ? (
          <EmptyState icon="calendar" title={t('creditCards.cycle.invalid')} description={rule} />
        ) : (
          <QueryState
            isPending={cycle.isPending}
            error={cycle.error}
            retrying={cycle.isFetching}
            onRetry={() => {
              void cycle.refetch();
            }}
            loadingLabel={t('creditCards.cycle.loading')}
            errorTitle={t('creditCards.cycle.error')}
            notFound
          />
        )}
      </>
    );
  }
  const data = cycle.data;
  const view = data.cycle;
  const range = formatLocalDateRange(view.cycle_start, view.statement_date, formatLocale);
  return (
    <>
      {back}
      <PageHeader
        title={t('creditCards.cycle.heading', {
          date: formatLocalDate(view.statement_date, formatLocale),
        })}
        description={t('creditCards.cycle.range', { range })}
      />
      <div className="space-y-6">
        <Section title={t('creditCards.cycle.summary')}>
          <div className="space-y-4">
            <dl className="grid gap-3 sm:grid-cols-3">
              <div className="rounded-lg bg-surface-muted p-4">
                <dt className="text-sm text-fg-muted">{t('creditCards.cycle.statementAmount')}</dt>
                <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                  {view.recorded && view.statement_amount ? (
                    <MoneyText money={view.statement_amount} />
                  ) : (
                    <span className="text-base font-normal tracking-normal text-fg-muted">
                      {t('creditCards.cycle.notRecorded')}
                    </span>
                  )}
                </dd>
              </div>
              <div className="rounded-lg bg-surface-muted p-4">
                <dt className="text-sm text-fg-muted">{t('creditCards.cycle.montraTotal')}</dt>
                <dd className="mt-1 flex flex-wrap items-center gap-2 text-2xl font-bold tracking-tight text-fg">
                  <MoneyText money={view.montra.total} />
                  {view.estimated ? <EstimateBadge /> : null}
                </dd>
              </div>
              <div className="rounded-lg bg-surface-muted p-4">
                <dt className="text-sm text-fg-muted">{t('creditCards.cycle.difference')}</dt>
                <dd className="mt-1 text-2xl font-bold tracking-tight text-fg">
                  {view.difference ? (
                    <MoneyText money={view.difference} signDisplay="exceptZero" />
                  ) : (
                    <span className="text-base font-normal tracking-normal text-fg-muted">
                      {t('creditCards.statements.noDifference')}
                    </span>
                  )}
                </dd>
              </div>
            </dl>
            <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
              <span className="text-fg-muted">{t('creditCards.statements.status')}:</span>
              <CardStatusChip status={view.status} />
            </p>
            <PaidLateNote status={view.status} />
            {view.estimated ? (
              <p className="text-sm text-fg">{t('creditCards.estimate.note')}</p>
            ) : null}
            {data.explanation.length > 0 ? (
              <ul className="list-disc space-y-1 ps-5 text-sm text-fg">
                {data.explanation.map((code) => (
                  <li key={code}>{t(explanationLabel[code])}</li>
                ))}
              </ul>
            ) : null}
            {data.carried_from_previous ? (
              <Alert tone="info">
                {t('creditCards.cycle.carried')}{' '}
                <MoneyText money={data.carried_from_previous} className="font-semibold" />
              </Alert>
            ) : null}
            <CycleTotalExplain totals={view.montra} />
          </div>
        </Section>
        <TxnSection
          title={t('creditCards.cycle.montraSide')}
          description={t('creditCards.cycle.montraSideHelp')}
          txns={data.in_cycle}
          caption={t('creditCards.cycle.montraCaption')}
          empty={t('creditCards.cycle.noneInCycle')}
          total={view.montra.total}
          totalLabel={t('creditCards.cycle.montraTotal')}
        />
        <TxnSection
          title={t('creditCards.cycle.payments')}
          description={t('creditCards.cycle.paymentsHelp')}
          txns={data.payments}
          caption={t('creditCards.cycle.paymentsCaption')}
          empty={t('creditCards.cycle.nonePayments')}
        />
        <TxnSection
          title={t('creditCards.cycle.beforeStart')}
          description={t('creditCards.cycle.beforeStartHelp')}
          txns={data.before_start}
          caption={t('creditCards.cycle.beforeStartCaption')}
          empty={t('creditCards.cycle.noneBoundary')}
        />
        <TxnSection
          title={t('creditCards.cycle.afterEnd')}
          description={t('creditCards.cycle.afterEndHelp')}
          txns={data.after_end}
          caption={t('creditCards.cycle.afterEndCaption')}
          empty={t('creditCards.cycle.noneBoundary')}
        />
      </div>
    </>
  );
}
