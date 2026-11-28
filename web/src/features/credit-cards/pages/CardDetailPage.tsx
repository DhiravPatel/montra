import { useState } from 'react';
import { Link, useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card as Section } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextLink } from '@/shared/components/TextLink';
import { EmptyState } from '@/shared/components/states';
import { cardSettingsPath, paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useCard } from '../api';
import { BilledPanel, CycleTotalExplain, UnbilledPanel } from '../components/BilledPanels';
import { EmiDialog } from '../components/EmiDialog';
import { FeeDialog } from '../components/FeeDialog';
import { EmisCard, FeesCard } from '../components/FeesAndEmis';
import { PaymentDialog } from '../components/PaymentDialog';
import { StatementDialog, type StatementDialogMode } from '../components/StatementDialog';
import { StatementsCard } from '../components/StatementsCard';
import { CardStatusChip, QueryState } from '../components/States';
import { TxnTable } from '../components/TxnTable';
import { InterestFreeLine, OutstandingLine, UtilizationBar } from '../components/Utilization';
import type { CardDetail } from '../types';

type Open = 'payment' | 'fee' | 'emi' | null;

function Overview({ card }: { card: CardDetail }) {
  const { t, formatLocale } = useI18n();
  const title = card.last4
    ? t('creditCards.nameLast4', { name: card.name, last4: card.last4 })
    : card.name;
  return (
    <Section title={t('creditCards.detail.overview')}>
      <div className="space-y-4">
        {card.utilization ? (
          <UtilizationBar name={title} utilization={card.utilization} explain />
        ) : (
          <div className="space-y-1">
            <OutstandingLine card={card} />
            <p className="text-sm text-fg-muted">
              {t('creditCards.utilization.noLimit')}{' '}
              <Link
                to={cardSettingsPath(card.id)}
                className="text-accent underline underline-offset-4"
              >
                {t('creditCards.utilization.setLimit')}
              </Link>
            </p>
          </div>
        )}
        {card.next_due ? (
          <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
            <Icon name="clock" className="size-4 shrink-0 text-fg-muted" />
            {t(card.next_due.estimated ? 'creditCards.nextDueEstimated' : 'creditCards.nextDue', {
              date: formatLocalDate(card.next_due.due_date, formatLocale),
            })}
            <CardStatusChip status={card.next_due.status} />
          </p>
        ) : null}
        <InterestFreeLine card={card} />
      </div>
    </Section>
  );
}

/**
 * One card (WAVE3 §2.6): utilization, the current cycle billed vs
 * unbilled with its transactions, the last 12 statements with their
 * comparison, fees per cycle and card EMIs.
 */
export function CardDetailPage() {
  const { t } = useI18n();
  const { cardId = '' } = useParams();
  const card = useCard(cardId);
  const [open, setOpen] = useState<Open>(null);
  const [statement, setStatement] = useState<StatementDialogMode | null>(null);
  useDocumentTitle(card.data?.name ?? t('creditCards.detail.title'));

  if (card.isPending || card.isError) {
    return (
      <>
        <PageHeader title={t('creditCards.detail.title')} />
        <QueryState
          isPending={card.isPending}
          error={card.error}
          retrying={card.isFetching}
          onRetry={() => {
            void card.refetch();
          }}
          loadingLabel={t('creditCards.detail.loading')}
          errorTitle={t('creditCards.detail.error')}
          notFound
        />
      </>
    );
  }
  const data = card.data;
  const writable = !data.archived && !data.needs_cycle_days;
  const close = () => {
    setOpen(null);
  };
  const current = data.current_cycle;
  return (
    <>
      <p className="mb-2">
        <TextLink to={paths.cards}>{t('creditCards.backToList')}</TextLink>
      </p>
      <PageHeader
        title={data.name}
        description={
          <span className="flex flex-wrap items-center gap-2">
            <span>
              {[
                data.last4 ? t('creditCards.last4Label', { last4: data.last4 }) : null,
                data.institution_label,
                data.currency,
              ]
                .filter(Boolean)
                .join(' · ')}
            </span>
            {data.archived ? (
              <StatusBadge tone="neutral" icon="archive">
                {t('creditCards.archived.badge')}
              </StatusBadge>
            ) : null}
          </span>
        }
        actions={
          <div className="flex flex-wrap gap-3">
            {writable ? (
              <Button
                onClick={() => {
                  setStatement({ kind: 'record' });
                }}
              >
                <Icon name="file-text" className="size-4" />
                {t('creditCards.actions.recordStatement')}
              </Button>
            ) : null}
            <Button
              variant="secondary"
              onClick={() => {
                setOpen('payment');
              }}
            >
              <Icon name="arrow-left-right" className="size-4" />
              {t('creditCards.actions.recordPayment')}
            </Button>
            <ButtonLink variant="secondary" to={cardSettingsPath(data.id)}>
              <Icon name="sliders" className="size-4" />
              {t('creditCards.actions.settings')}
            </ButtonLink>
          </div>
        }
      />
      <div className="space-y-6">
        {data.archived ? <Alert tone="info">{t('creditCards.archived.notice')}</Alert> : null}
        {data.needs_cycle_days ? (
          <Alert tone="warning">
            {t('creditCards.needsDays')}{' '}
            <Link to={cardSettingsPath(data.id)} className="underline underline-offset-4">
              {t('creditCards.openSettings')}
            </Link>
          </Alert>
        ) : null}
        <Overview card={data} />
        {current ? (
          <Section
            title={t('creditCards.current.title')}
            description={t('creditCards.current.description')}
          >
            <div className="space-y-4">
              <div className="grid gap-4 md:grid-cols-2">
                {data.last_statement ? (
                  <BilledPanel card={data} view={data.last_statement} />
                ) : null}
                <UnbilledPanel cycle={current} />
              </div>
              <CycleTotalExplain totals={current.unbilled} />
              <h3 className="font-semibold text-fg">{t('creditCards.current.transactions')}</h3>
              {current.transactions.length === 0 ? (
                <EmptyState titleAs="p" icon="list" title={t('creditCards.current.empty')} />
              ) : (
                <TxnTable
                  txns={current.transactions}
                  caption={t('creditCards.current.caption')}
                  total={current.unbilled.total}
                  totalLabel={t('creditCards.unbilled.total')}
                />
              )}
            </div>
          </Section>
        ) : null}
        {data.needs_cycle_days ? null : <StatementsCard card={data} onStatement={setStatement} />}
        <FeesCard
          card={data}
          onAdd={
            writable
              ? () => {
                  setOpen('fee');
                }
              : null
          }
        />
        <EmisCard
          card={data}
          onAdd={
            writable && data.emi_available
              ? () => {
                  setOpen('emi');
                }
              : null
          }
        />
      </div>
      <StatementDialog
        card={data}
        mode={statement}
        onClose={() => {
          setStatement(null);
        }}
      />
      <PaymentDialog card={data} open={open === 'payment'} onClose={close} />
      <FeeDialog card={data} open={open === 'fee'} onClose={close} />
      {data.emi_available ? <EmiDialog card={data} open={open === 'emi'} onClose={close} /> : null}
    </>
  );
}
