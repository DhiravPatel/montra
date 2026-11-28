import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Dialog } from '@/shared/components/Dialog';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextArea } from '@/shared/components/TextArea';
import { TextField } from '@/shared/components/TextField';
import type { Tone } from '@/shared/components/tones';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatLocalDate, isLocalDate } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { lendBorrowApi } from '../api';
import type { ItemLoan, ItemLoanProposal, ItemLoanProposalInput } from '../types';
import { usePersonName } from '../usePersonName';
import { useItemAction } from '../useRecordAction';
import { ItemPhoto } from './ItemPhoto';
import { PhotoField } from './PhotoField';

const MESSAGE_MAX = 500;

const statusLook: Readonly<Record<ItemLoanProposal['status'], { label: MessageKey; tone: Tone }>> =
  {
    pending: { label: 'lendBorrow.proposal.pending', tone: 'info' },
    accepted: { label: 'lendBorrow.proposal.accepted', tone: 'success' },
    rejected: { label: 'lendBorrow.proposal.rejected', tone: 'neutral' },
    withdrawn: { label: 'lendBorrow.proposal.withdrawn', tone: 'neutral' },
  };

type Answer = 'accept' | 'reject' | 'withdraw';

const done: Readonly<Record<Answer, MessageKey>> = {
  accept: 'lendBorrow.proposal.doneAccept',
  reject: 'lendBorrow.proposal.doneReject',
  withdraw: 'lendBorrow.proposal.doneWithdraw',
};

/** The changes a proposal makes, one line each (a new photo is shown beside them). */
function useChangeLines() {
  const { t, formatLocale } = useI18n();
  return (proposal: ItemLoanProposal): string[] => {
    const c = proposal.changes;
    const lines: string[] = [];
    if (c.item_name) lines.push(t('lendBorrow.itemProposal.name', { name: c.item_name }));
    if (c.remove_photo) lines.push(t('lendBorrow.itemProposal.removePhoto'));
    else if (c.photo_file_id) lines.push(t('lendBorrow.itemProposal.photo'));
    if (c.clear_condition_note) lines.push(t('lendBorrow.itemProposal.clearNote'));
    else if (c.condition_note) {
      lines.push(t('lendBorrow.itemProposal.note', { note: c.condition_note }));
    }
    if (c.clear_due_back_on) lines.push(t('lendBorrow.itemProposal.clearDue'));
    else if (c.due_back_on) {
      lines.push(
        t('lendBorrow.itemProposal.due', { date: formatLocalDate(c.due_back_on, formatLocale) }),
      );
    }
    return lines;
  };
}

/**
 * Proposed changes to a confirmed shared item loan (spec §2.6): the other
 * person accepts or rejects; the proposer may withdraw.
 */
export function ItemProposalsCard({ item }: { item: ItemLoan }) {
  const { t } = useI18n();
  const name = usePersonName();
  const lines = useChangeLines();
  const action = useItemAction(
    item.id,
    (input: { proposal: ItemLoanProposal; answer: Answer }) =>
      lendBorrowApi.answerItemProposal(item.id, input.proposal.id, input.answer, item.version),
    (result) => {
      const last = result.timeline?.at(-1)?.kind;
      return last === 'change_accepted'
        ? done.accept
        : last === 'change_withdrawn'
          ? done.withdraw
          : done.reject;
    },
  );
  const proposals = item.proposals ?? [];
  if (proposals.length === 0) return null;
  return (
    <Card title={t('lendBorrow.proposal.title')}>
      <div className="space-y-3">
        <FormAlert message={action.error} />
        <ul className="divide-y divide-line">
          {proposals.map((proposal) => {
            const look = statusLook[proposal.status];
            const open = proposal.status === 'pending' && !item.read_only;
            return (
              <li key={proposal.id} className="space-y-2 py-3.5 first:pt-0 last:pb-0">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className="font-semibold text-fg">
                    {proposal.proposed_by_me
                      ? t('lendBorrow.proposal.byYou')
                      : t('lendBorrow.proposal.byThem', { name: name(item.person) })}
                  </p>
                  <StatusBadge tone={look.tone}>{t(look.label)}</StatusBadge>
                </div>
                <div className="flex flex-col gap-3 sm:flex-row">
                  {proposal.status === 'pending' &&
                  proposal.changes.photo_file_id &&
                  !proposal.changes.remove_photo ? (
                    <ItemPhoto
                      fileId={proposal.changes.photo_file_id}
                      name={proposal.changes.item_name ?? item.item_name}
                      className="size-20"
                    />
                  ) : null}
                  <ul className="list-disc space-y-1 ps-5 text-sm text-fg">
                    {lines(proposal).map((line) => (
                      <li key={line} className="break-words">
                        {line}
                      </li>
                    ))}
                  </ul>
                </div>
                {proposal.message ? (
                  <p className="text-sm break-words text-fg-muted">
                    {t('lendBorrow.proposal.message', { message: proposal.message })}
                  </p>
                ) : null}
                {open ? (
                  <div className="flex flex-wrap gap-2">
                    {proposal.proposed_by_me ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={action.pending}
                        onClick={() => {
                          action.run({ proposal, answer: 'withdraw' });
                        }}
                      >
                        <Icon name="undo" className="size-4" />
                        {t('lendBorrow.proposal.withdraw')}
                      </Button>
                    ) : (
                      <>
                        <Button
                          size="sm"
                          loading={action.pending}
                          onClick={() => {
                            action.run({ proposal, answer: 'accept' });
                          }}
                        >
                          <Icon name="check" className="size-4" />
                          {t('lendBorrow.proposal.accept')}
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          disabled={action.pending}
                          onClick={() => {
                            action.run({ proposal, answer: 'reject' });
                          }}
                        >
                          <Icon name="x" className="size-4" />
                          {t('lendBorrow.proposal.reject')}
                        </Button>
                      </>
                    )}
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
      </div>
    </Card>
  );
}

/**
 * Propose a change to a confirmed shared item loan: its name, photo,
 * condition note and due-back date change only when the other person
 * accepts. Your private note is edited on its own card at any time.
 */
export function ProposeItemDialog({
  item,
  open,
  onOpenChange,
}: {
  item: ItemLoan;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useI18n();
  const name = usePersonName();
  const [itemName, setItemName] = useState(item.item_name);
  const [photo, setPhoto] = useState(item.photo_file_id ?? '');
  const [uploading, setUploading] = useState(false);
  const [conditionNote, setConditionNote] = useState(item.condition_lent_note ?? '');
  const [dueBackOn, setDueBackOn] = useState(item.due_back_on ?? '');
  const [message, setMessage] = useState('');
  const [errors, setErrors] = useState<{ name?: string; due?: string; form?: string }>({});
  const close = () => {
    onOpenChange(false);
  };
  const action = useItemAction(
    item.id,
    (body: ItemLoanProposalInput) => lendBorrowApi.proposeItemChange(item.id, body),
    'lendBorrow.itemProposal.done',
    close,
  );
  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('lendBorrow.itemProposal.title')}
      description={t('lendBorrow.itemProposal.body', { name: name(item.person) })}
      busy={action.pending}
      size="lg"
    >
      <form
        noValidate
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (uploading) return;
          const next: { name?: string; due?: string; form?: string } = {};
          if (!itemName.trim()) next.name = t('lendBorrow.form.itemRequired');
          if (dueBackOn && (!isLocalDate(dueBackOn) || dueBackOn < item.lent_on)) {
            next.due = t('lendBorrow.form.dueBeforeLent');
          }
          const changes: Omit<ItemLoanProposalInput, 'version'> = {
            ...(itemName.trim() !== item.item_name ? { item_name: itemName.trim() } : {}),
            ...(photo && photo !== item.photo_file_id ? { photo_file_id: photo } : {}),
            ...(!photo && item.photo_file_id ? { remove_photo: true } : {}),
            ...(conditionNote.trim() !== (item.condition_lent_note ?? '')
              ? { condition_note: conditionNote.trim() }
              : {}),
            ...(dueBackOn && dueBackOn !== item.due_back_on ? { due_back_on: dueBackOn } : {}),
            ...(!dueBackOn && item.due_back_on ? { clear_due_back_on: true } : {}),
          };
          if (!next.name && !next.due && Object.keys(changes).length === 0) {
            next.form = t('lendBorrow.terms.nothingChanged');
          }
          setErrors(next);
          if (next.name ?? next.due ?? next.form) return;
          action.run({
            version: item.version,
            ...changes,
            ...(message.trim() ? { message: message.trim() } : {}),
          });
        }}
      >
        <FormAlert message={errors.form ?? action.error} />
        <TextField
          label={t('lendBorrow.form.itemName')}
          maxLength={120}
          value={itemName}
          error={errors.name}
          onChange={(event) => {
            setItemName(event.target.value);
          }}
        />
        <PhotoField value={photo} onChange={setPhoto} name={itemName} onBusyChange={setUploading} />
        <TextArea
          label={t('lendBorrow.form.conditionNote')}
          optional
          maxLength={500}
          value={conditionNote}
          onChange={(event) => {
            setConditionNote(event.target.value);
          }}
        />
        <TextField
          label={t('lendBorrow.form.dueBackOn')}
          type="date"
          optional
          help={t('lendBorrow.terms.clearHelp')}
          value={dueBackOn}
          error={errors.due}
          onChange={(event) => {
            setDueBackOn(event.target.value);
          }}
        />
        <TextArea
          label={t('lendBorrow.itemProposal.message')}
          optional
          help={t('lendBorrow.itemProposal.messageHelp')}
          maxLength={MESSAGE_MAX}
          value={message}
          onChange={(event) => {
            setMessage(event.target.value);
          }}
        />
        <div className="flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <Button variant="secondary" disabled={action.pending} onClick={close}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" loading={action.pending}>
            {t('lendBorrow.itemProposal.submit')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
