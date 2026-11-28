import { useState } from 'react';
import { useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextLink } from '@/shared/components/TextLink';
import { iouPath, paths, withQuery } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { lendBorrowApi, useItemLoan } from '../api';
import { ReasonDialog } from '../components/ActionDialogs';
import { CloseDialog, EditItemDialog, ReturnDialog } from '../components/ItemDialogs';
import { ItemPhoto } from '../components/ItemPhoto';
import { ItemProposalsCard, ProposeItemDialog } from '../components/ItemProposals';
import { NoteCard } from '../components/NoteCard';
import { usePersonName } from '../usePersonName';
import { OverdueChip } from '../components/Rows';
import { RecordQueryState } from '../components/States';
import { TimelineCard } from '../components/Timeline';
import { acknowledgementKey, closeOutcomeLabel, conditionLabel, itemStatusLook } from '../labels';
import type { ItemLoan } from '../types';
import { useItemAction } from '../useRecordAction';

type DialogName = 'return' | 'close' | 'giveAway' | 'edit' | 'propose' | null;

function ItemDetailView({ item }: { item: ItemLoan }) {
  const { t, formatLocale } = useI18n();
  const name = usePersonName();
  const [dialog, setDialog] = useState<DialogName>(null);
  const close = () => {
    setDialog(null);
  };
  const acknowledge = useItemAction(
    item.id,
    (accept: boolean) => lendBorrowApi.acknowledge(item.id, item.version, accept),
    (result) =>
      result.acknowledgement === 'confirmed'
        ? 'lendBorrow.item.doneAcknowledged'
        : 'lendBorrow.item.doneDeclined',
  );
  const giveAway = useItemAction(
    item.id,
    (note: string) => lendBorrowApi.giveAway(item.id, item.version, note),
    'lendBorrow.item.doneGivenAway',
    close,
  );
  const note = useItemAction(
    item.id,
    (body: string) => lendBorrowApi.itemNote(item.id, body),
    (result) => (result.my_note ? 'lendBorrow.note.doneSaved' : 'lendBorrow.note.doneRemoved'),
  );
  const look = itemStatusLook[item.status];
  const person = name(item.person);
  const lender = item.my_role === 'lender';
  const { actions } = item;
  const personLink = item.person.user_id
    ? withQuery(paths.lendBorrowPerson, { user_id: item.person.user_id })
    : item.person.deleted
      ? null
      : withQuery(paths.lendBorrowPerson, { name: item.person.name });

  return (
    <>
      <p className="mb-2">
        <TextLink to={withQuery(paths.lendBorrow, { tab: 'things' })}>
          <Icon name="arrow-left" className="me-1 inline size-4" />
          {t('lendBorrow.backHome')}
        </TextLink>
      </p>
      <PageHeader
        title={item.item_name}
        description={
          <span className="flex flex-wrap items-center gap-2">
            <span>
              {lender
                ? t('lendBorrow.item.lentTo', { name: person })
                : t('lendBorrow.item.borrowedFrom', { name: person })}
            </span>
            <StatusBadge tone={look.tone} icon={look.icon}>
              {t(look.label)}
            </StatusBadge>
            {item.overdue ? <OverdueChip /> : null}
            <StatusBadge tone="neutral" icon={item.visibility === 'private' ? 'lock' : 'users'}>
              {item.visibility === 'private' ? t('lendBorrow.private') : t('lendBorrow.shared')}
            </StatusBadge>
          </span>
        }
      />
      <div className="space-y-6">
        {item.read_only ? (
          <Alert tone="warning" title={t('lendBorrow.warning.readOnlyTitle')}>
            {t('lendBorrow.warning.readOnlyBody')}
          </Alert>
        ) : null}
        {item.person.deleted ? (
          <Alert tone="warning" title={t('lendBorrow.warning.deletedTitle')}>
            {t('lendBorrow.warning.deletedBody')}
          </Alert>
        ) : null}
        {item.visibility === 'shared' &&
        item.owned &&
        item.status === 'lent' &&
        item.acknowledgement === 'pending' ? (
          <Alert tone="info" title={t('lendBorrow.item.waitingThem', { name: person })}>
            {lender ? t('lendBorrow.item.waitingThemHave') : t('lendBorrow.item.waitingThemLent')}
          </Alert>
        ) : null}
        {actions.acknowledge ? (
          // The person who did not record it answers: the borrower that they
          // have it, the lender (for a borrowed record) that they lent it.
          <Card
            title={lender ? t('lendBorrow.item.ackTitleLent') : t('lendBorrow.item.ackTitle')}
            description={
              lender
                ? t('lendBorrow.item.ackBodyLent', { name: person })
                : t('lendBorrow.item.ackBody', { name: person })
            }
          >
            <div className="space-y-3">
              <FormAlert message={acknowledge.error} />
              <div className="flex flex-wrap gap-2">
                <Button
                  loading={acknowledge.pending}
                  onClick={() => {
                    acknowledge.run(true);
                  }}
                >
                  <Icon name="check" className="size-4" />
                  {lender ? t('lendBorrow.item.ackYesLent') : t('lendBorrow.item.ackYes')}
                </Button>
                <Button
                  variant="secondary"
                  disabled={acknowledge.pending}
                  onClick={() => {
                    acknowledge.run(false);
                  }}
                >
                  <Icon name="x" className="size-4" />
                  {lender ? t('lendBorrow.item.ackNoLent') : t('lendBorrow.item.ackNo')}
                </Button>
              </div>
            </div>
          </Card>
        ) : null}
        <Card title={t('lendBorrow.item.details')}>
          <div className="flex flex-col gap-6 sm:flex-row">
            <ItemPhoto
              fileId={item.photo_file_id}
              name={item.item_name}
              variant="preview"
              className="size-40"
            />
            <div className="min-w-0 flex-1 space-y-4">
              <Facts>
                <Fact label={t('lendBorrow.item.conditionLent')}>
                  {t(conditionLabel[item.condition_lent])}
                  {item.condition_lent_note ? ` · ${item.condition_lent_note}` : ''}
                </Fact>
                <Fact
                  label={lender ? t('lendBorrow.form.lentOn') : t('lendBorrow.form.borrowedOn')}
                >
                  {formatLocalDate(item.lent_on, formatLocale)}
                </Fact>
                <Fact label={t('lendBorrow.form.dueBackOn')}>
                  {item.due_back_on
                    ? formatLocalDate(item.due_back_on, formatLocale)
                    : t('lendBorrow.item.noDueDate')}
                </Fact>
                {item.visibility === 'shared' ? (
                  <Fact label={t('lendBorrow.item.acknowledgement')}>
                    {t(acknowledgementKey(item))}
                  </Fact>
                ) : null}
                {item.returned_on ? (
                  <Fact label={t('lendBorrow.item.returnedOn')}>
                    {formatLocalDate(item.returned_on, formatLocale)}
                    {item.condition_returned
                      ? ` · ${t(conditionLabel[item.condition_returned])}`
                      : ''}
                    {item.condition_returned_note ? ` · ${item.condition_returned_note}` : ''}
                  </Fact>
                ) : null}
                {item.close_outcome ? (
                  <Fact label={t('lendBorrow.item.outcome')}>
                    {t(closeOutcomeLabel[item.close_outcome])}
                    {item.close_note ? ` · ${item.close_note}` : ''}
                  </Fact>
                ) : null}
              </Facts>
              {item.compensation_iou_id ? (
                <p>
                  <TextLink to={iouPath(item.compensation_iou_id)}>
                    {t('lendBorrow.item.openCompensation')}
                  </TextLink>
                </p>
              ) : null}
              <div className="flex flex-wrap gap-2">
                {actions.mark_returned ? (
                  <Button
                    onClick={() => {
                      setDialog('return');
                    }}
                  >
                    <Icon name="check-circle" className="size-4" />
                    {t('lendBorrow.item.markReturned')}
                  </Button>
                ) : null}
                {actions.edit ? (
                  <Button
                    variant="secondary"
                    onClick={() => {
                      setDialog('edit');
                    }}
                  >
                    <Icon name="pencil" className="size-4" />
                    {t('lendBorrow.item.edit')}
                  </Button>
                ) : null}
                {actions.propose_change ? (
                  <Button
                    variant="secondary"
                    onClick={() => {
                      setDialog('propose');
                    }}
                  >
                    <Icon name="pencil" className="size-4" />
                    {t('lendBorrow.itemProposal.action')}
                  </Button>
                ) : null}
                {actions.give_away ? (
                  <Button
                    variant="secondary"
                    onClick={() => {
                      giveAway.clearError();
                      setDialog('giveAway');
                    }}
                  >
                    <Icon name="share" className="size-4" />
                    {t('lendBorrow.item.giveAway')}
                  </Button>
                ) : null}
                {actions.close ? (
                  <Button
                    variant="secondary"
                    onClick={() => {
                      setDialog('close');
                    }}
                  >
                    <Icon name="alert-triangle" className="size-4" />
                    {t('lendBorrow.item.closeAction')}
                  </Button>
                ) : null}
              </div>
            </div>
          </div>
        </Card>
        <ItemProposalsCard item={item} />
        {item.timeline ? <TimelineCard entries={item.timeline} /> : null}
        <NoteCard
          key={item.my_note ?? ''}
          note={item.my_note}
          pending={note.pending}
          error={note.error}
          onSave={(body) => {
            note.run(body);
          }}
        />
        {personLink ? (
          <p>
            <TextLink to={personLink}>
              {t('lendBorrow.person.everything', { name: person })}
            </TextLink>
          </p>
        ) : null}
      </div>
      {dialog === 'return' ? (
        <ReturnDialog
          item={item}
          open
          onOpenChange={(open) => {
            if (!open) close();
          }}
        />
      ) : null}
      {dialog === 'close' ? (
        <CloseDialog
          item={item}
          open
          onOpenChange={(open) => {
            if (!open) close();
          }}
        />
      ) : null}
      {dialog === 'propose' ? (
        <ProposeItemDialog
          item={item}
          open
          onOpenChange={(open) => {
            if (!open) close();
          }}
        />
      ) : null}
      {dialog === 'edit' ? (
        <EditItemDialog
          item={item}
          open
          onOpenChange={(open) => {
            if (!open) close();
          }}
        />
      ) : null}
      <ReasonDialog
        open={dialog === 'giveAway'}
        onOpenChange={(open) => {
          if (!open) close();
        }}
        title={t('lendBorrow.item.giveAwayTitle')}
        description={t('lendBorrow.item.giveAwayBody', { name: person })}
        label={t('lendBorrow.item.giveAwayNote')}
        help={t('lendBorrow.item.giveAwayNoteHelp', { name: person })}
        submitLabel={t('lendBorrow.item.giveAway')}
        pending={giveAway.pending}
        error={giveAway.error}
        onSubmit={(value) => {
          giveAway.run(value);
        }}
      />
    </>
  );
}

/** One thing lent or borrowed (spec §2.4 G): acknowledge, return, lost or damaged, give away. */
export function ItemDetailPage() {
  const { t } = useI18n();
  // The title never carries the item's name or the person's.
  useDocumentTitle(t('lendBorrow.item.documentTitle'));
  const { itemId = '' } = useParams();
  const query = useItemLoan(itemId);
  if (query.isSuccess) return <ItemDetailView item={query.data} />;
  return (
    <>
      {query.isPending ? null : <PageHeader title={t('lendBorrow.item.documentTitle')} />}
      <RecordQueryState
        isPending={query.isPending}
        error={query.error}
        retrying={query.isFetching}
        onRetry={() => {
          void query.refetch();
        }}
        loadingLabel={t('lendBorrow.item.loading')}
        errorTitle={t('lendBorrow.item.error')}
      />
    </>
  );
}
