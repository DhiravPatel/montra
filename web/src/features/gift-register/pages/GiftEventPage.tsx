import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { giftEnvelopesPath, paths, withQuery } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterGiftWrite, giftApi, useEvent, useRegister } from '../api';
import { AddedBy } from '../components/AddedBy';
import { EditEventDialog } from '../components/EditEventDialog';
import { ExportButtons } from '../components/ExportButtons';
import { GiftNav } from '../components/GiftNav';
import { GiftRow } from '../components/GiftRow';
import { MarkGivenDialog } from '../components/MarkGivenDialog';
import { QueryProblem } from '../components/QueryProblem';
import { ReciprocityCard } from '../components/ReciprocityCard';
import { SuggestionCard } from '../components/SuggestionCard';
import { TotalsList } from '../components/TotalsList';
import { giftErrorMessage } from '../errors';
import { eventIcon, eventTypeLabel } from '../labels';

/**
 * An event page (spec §3.4 B, §3.7): for their events the reciprocity card
 * with the host family, the suggested amount with "Why this number", the
 * planned amount and Mark given; for our events, envelope counting. A
 * condolence event uses a quiet style (no celebratory icon; suggestions off
 * by default).
 */
export function GiftEventPage() {
  const { t, formatLocale } = useI18n();
  const money = useFormatMoney();
  useDocumentTitle(t('gifts.event.documentTitle'));
  const { eventId = '' } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const event = useEvent(eventId);
  const register = useRegister(event.data?.register_id ?? '');
  const [marking, setMarking] = useState(false);
  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const remove = useMutation({
    mutationFn: () => giftApi.deleteEvent(eventId, event.data?.version ?? 0),
    onSuccess: () => {
      afterGiftWrite(queryClient);
      void navigate(paths.giftEvents);
    },
  });

  if (!event.isSuccess) {
    return (
      <>
        <PageHeader title={t('gifts.event.documentTitle')} />
        <GiftNav />
        <QueryProblem
          isPending={event.isPending}
          error={event.error}
          retrying={event.isFetching}
          onRetry={() => {
            void event.refetch();
          }}
          loadingLabel={t('gifts.event.loading')}
          errorTitle={t('gifts.event.error')}
          notFoundTitle={t('gifts.event.notFound')}
        />
      </>
    );
  }
  const data = event.data;
  const defaultCurrency = register.data?.default_currency ?? data.planned?.currency ?? 'INR';
  const theirs = data.side === 'theirs';
  const hasGifts = data.gifts.length > 0;
  return (
    <>
      <PageHeader
        title={data.title}
        description={
          <span className="inline-flex items-center gap-2">
            <Icon name={eventIcon(data.event_type)} className="size-4" />
            {t(eventTypeLabel[data.event_type])} · {formatLocalDate(data.event_date, formatLocale)}
            {data.host_family ? ` · ${data.host_family.name}` : ''}
            {theirs ? '' : ` · ${t('gifts.event.ours')}`}
          </span>
        }
        actions={
          <div className="flex flex-wrap gap-2">
            {theirs ? (
              <Button
                onClick={() => {
                  setMarking(true);
                }}
              >
                {t('gifts.markGiven.button')}
              </Button>
            ) : (
              <ButtonLink to={giftEnvelopesPath(data.id)}>{t('gifts.envelopes.open')}</ButtonLink>
            )}
            <Button
              variant="secondary"
              onClick={() => {
                setEditing(true);
              }}
            >
              {t('common.edit')}
            </Button>
          </div>
        }
      />
      <GiftNav />
      <div className="space-y-6">
        {data.quiet ? (
          <p className="rounded-lg bg-surface-muted p-4 text-fg">{t('gifts.event.quietNote')}</p>
        ) : null}
        {theirs ? (
          <Card title={t('gifts.event.plannedTitle')}>
            {data.planned ? (
              <p className="text-2xl font-bold tracking-tight text-fg">
                <MoneyText money={data.planned} />
              </p>
            ) : (
              <p className="text-fg-muted">{t('gifts.event.noPlanned')}</p>
            )}
            <p className="mt-2 text-sm text-fg-muted">{t('gifts.event.plannedSeason')}</p>
          </Card>
        ) : null}
        {data.suggestion ? <SuggestionCard suggestion={data.suggestion} /> : null}
        {data.reciprocity ? <ReciprocityCard reciprocity={data.reciprocity} /> : null}
        {theirs && !data.host_family ? (
          <p className="text-fg-muted">{t('gifts.event.noHost')}</p>
        ) : null}
        {!theirs ? (
          <Card title={t('gifts.envelopes.countsTitle')}>
            {data.counts.length === 0 ? (
              <p className="text-fg-muted">{t('gifts.envelopes.noCount')}</p>
            ) : (
              <ul className="space-y-2">
                {data.counts.map((c) => (
                  <li key={c.currency} className="text-fg">
                    {t('gifts.envelopes.summary', {
                      entries: money(c.entries),
                      counted: money(c.counted),
                    })}{' '}
                    <MoneyText money={c.difference} emphasis="signed" />
                  </li>
                ))}
              </ul>
            )}
          </Card>
        ) : null}
        <Card title={t('gifts.event.gifts')}>
          {hasGifts ? (
            <>
              <TotalsList totals={data.totals} />
              <ul className="mt-4 divide-y divide-line">
                {data.gifts.map((gift) => (
                  <GiftRow key={gift.id} gift={gift} showEvent={false} />
                ))}
              </ul>
            </>
          ) : (
            <p className="text-fg-muted">{t('gifts.event.noGifts')}</p>
          )}
          <div className="mt-4">
            <ButtonLink
              variant="secondary"
              size="sm"
              to={withQuery(paths.giftsNew, {
                event: data.id,
                register: data.register_id,
                direction: theirs ? 'given' : 'received',
                ...(data.host_family ? { family: data.host_family.id } : {}),
              })}
            >
              {t('gifts.gift.addAtEvent')}
            </ButtonLink>
          </div>
        </Card>
        <Card title={t('gifts.export.title')}>
          <ExportButtons register={data.register_id} eventId={data.id} />
        </Card>
        <Card title={t('gifts.event.manage')}>
          <div className="space-y-2">
            <AddedBy addedBy={data.added_by} />
            {hasGifts ? (
              <p className="text-sm text-fg-muted">{t('gifts.event.cannotDelete')}</p>
            ) : (
              <Button
                variant="danger"
                onClick={() => {
                  setConfirmDelete(true);
                }}
              >
                {t('gifts.event.delete')}
              </Button>
            )}
          </div>
        </Card>
      </div>
      {marking ? (
        <MarkGivenDialog
          event={data}
          defaultCurrency={defaultCurrency}
          open={marking}
          onOpenChange={setMarking}
        />
      ) : null}
      {editing ? (
        <EditEventDialog
          event={data}
          defaultCurrency={defaultCurrency}
          registerRule={register.data?.rule}
          open={editing}
          onOpenChange={setEditing}
        />
      ) : null}
      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title={t('gifts.event.deleteTitle')}
        description={t('gifts.event.deleteBody')}
        confirmLabel={t('gifts.event.delete')}
        tone="danger"
        pending={remove.isPending}
        error={remove.isError ? giftErrorMessage(remove.error, t) : null}
        onConfirm={() => {
          remove.mutate();
        }}
      />
    </>
  );
}
