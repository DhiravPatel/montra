import { useState } from 'react';
import { Link } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card as Section } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState } from '@/shared/components/states';
import { cardPath, cardSettingsPath, paths } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cardsApi, useCardsOverview } from '../api';
import { ManageCardDialog } from '../components/ManageCardDialog';
import { CardStatusChip, QueryState } from '../components/States';
import { InterestFreeLine, OutstandingLine, UtilizationBar } from '../components/Utilization';
import type { Card } from '../types';
import { useCardAction } from '../useCardAction';

function cardTitle(card: Card, t: ReturnType<typeof useI18n>['t']) {
  return card.last4
    ? t('creditCards.nameLast4', { name: card.name, last4: card.last4 })
    : card.name;
}

/** One managed card: utilization, next due date with its status and interest-free days. */
function CardItem({ card }: { card: Card }) {
  const { t, formatLocale } = useI18n();
  const next = card.next_due;
  return (
    <li className="space-y-3 rounded-lg bg-surface-muted p-4 sm:p-5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h3 className="text-base font-bold tracking-tight text-fg">
            <Link to={cardPath(card.id)} className="underline-offset-4 hover:underline">
              {card.name}
            </Link>
          </h3>
          <p className="text-sm text-fg-muted">
            {[
              card.last4 ? t('creditCards.last4Label', { last4: card.last4 }) : null,
              card.institution_label,
              card.currency,
            ]
              .filter(Boolean)
              .join(' · ')}
          </p>
        </div>
        {next ? <CardStatusChip status={next.status} /> : null}
      </div>
      {card.utilization ? (
        <UtilizationBar name={cardTitle(card, t)} utilization={card.utilization} onTile />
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
      {card.needs_cycle_days ? (
        <Alert tone="warning">
          {t('creditCards.needsDays')}{' '}
          <Link to={cardSettingsPath(card.id)} className="underline underline-offset-4">
            {t('creditCards.openSettings')}
          </Link>
        </Alert>
      ) : null}
      {next ? (
        <p className="flex items-start gap-2 text-sm text-fg">
          <Icon name="clock" className="mt-0.5 size-4 shrink-0 text-fg-muted" />
          {t(next.estimated ? 'creditCards.nextDueEstimated' : 'creditCards.nextDue', {
            date: formatLocalDate(next.due_date, formatLocale),
          })}
        </p>
      ) : null}
      <InterestFreeLine card={card} />
    </li>
  );
}

function ArchivedItem({ card }: { card: Card }) {
  const { t } = useI18n();
  const restore = useCardAction(
    card.id,
    () => cardsApi.unarchive(card.id, card.version),
    'creditCards.restored',
  );
  return (
    <li className="flex flex-col gap-2 py-3.5 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between">
      <div className="min-w-0">
        <Link
          to={cardPath(card.id)}
          className="font-semibold text-fg underline-offset-4 hover:underline"
        >
          {cardTitle(card, t)}
        </Link>
        {restore.error ? <p className="text-sm text-danger">{restore.error}</p> : null}
      </div>
      <Button
        variant="secondary"
        size="sm"
        loading={restore.pending}
        aria-label={t('creditCards.restoreLabel', { name: card.name })}
        onClick={() => {
          restore.run(undefined);
        }}
      >
        <Icon name="archive-restore" className="size-4" />
        {t('creditCards.restore')}
      </Button>
    </li>
  );
}

/** Cards overview (WAVE3 §2.6): utilization bars and next due dates for every managed card. */
export function CardsPage() {
  const { t } = useI18n();
  const overview = useCardsOverview();
  const [managing, setManaging] = useState(false);
  useDocumentTitle(t('creditCards.title'));
  const manageButton = (
    <Button
      onClick={() => {
        setManaging(true);
      }}
    >
      <Icon name="plus" className="size-4" />
      {t('creditCards.manage.open')}
    </Button>
  );
  if (overview.isPending || overview.isError) {
    return (
      <>
        <PageHeader title={t('creditCards.title')} description={t('creditCards.description')} />
        <QueryState
          isPending={overview.isPending}
          error={overview.error}
          retrying={overview.isFetching}
          onRetry={() => {
            void overview.refetch();
          }}
          loadingLabel={t('creditCards.list.loading')}
          errorTitle={t('creditCards.list.error')}
        />
      </>
    );
  }
  const data = overview.data;
  return (
    <>
      <PageHeader
        title={t('creditCards.title')}
        description={t('creditCards.description')}
        actions={manageButton}
      />
      <div className="space-y-6">
        <Section
          title={t('creditCards.list.title')}
          description={t('creditCards.list.count', {
            count: data.cards.length,
            max: data.max_cards,
          })}
        >
          {data.cards.length === 0 ? (
            <EmptyState
              titleAs="h3"
              icon="credit-card"
              title={t('creditCards.list.empty')}
              description={
                data.available_accounts.length > 0
                  ? t('creditCards.list.emptyBody')
                  : t('creditCards.list.emptyNoAccounts')
              }
              action={
                data.available_accounts.length > 0 ? (
                  manageButton
                ) : (
                  <ButtonLink to={paths.accountNew}>
                    {t('creditCards.manage.createAccount')}
                  </ButtonLink>
                )
              }
            />
          ) : (
            <ul className="grid gap-4 lg:grid-cols-2">
              {data.cards.map((card) => (
                <CardItem key={card.id} card={card} />
              ))}
            </ul>
          )}
          <p className="mt-4 text-sm text-fg-muted">{t('creditCards.privacyNote')}</p>
        </Section>
        {data.archived_cards.length > 0 ? (
          <Section
            title={t('creditCards.archived.title')}
            description={t('creditCards.archived.description')}
          >
            <ul className="divide-y divide-line">
              {data.archived_cards.map((card) => (
                <ArchivedItem key={card.id} card={card} />
              ))}
            </ul>
          </Section>
        ) : null}
      </div>
      <ManageCardDialog
        options={data.available_accounts}
        open={managing}
        onClose={() => {
          setManaging(false);
        }}
      />
    </>
  );
}
