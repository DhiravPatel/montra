import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type { IouStatus, ItemCondition, ItemLoan, ItemLoanStatus, TimelineEntry } from './types';

export interface StatusLook {
  label: MessageKey;
  tone: Tone;
  icon: IconName;
}

export const iouStatusLook: Readonly<Record<IouStatus, StatusLook>> = {
  draft: { label: 'lendBorrow.status.draft', tone: 'neutral', icon: 'pencil' },
  pending_confirmation: {
    label: 'lendBorrow.status.pending_confirmation',
    tone: 'info',
    icon: 'clock',
  },
  open: { label: 'lendBorrow.status.open', tone: 'info', icon: 'handshake' },
  settled: { label: 'lendBorrow.status.settled', tone: 'success', icon: 'check-circle' },
  declined: { label: 'lendBorrow.status.declined', tone: 'neutral', icon: 'x-circle' },
  forgiven: { label: 'lendBorrow.status.forgiven', tone: 'success', icon: 'check-circle' },
};

export const itemStatusLook: Readonly<Record<ItemLoanStatus, StatusLook>> = {
  lent: { label: 'lendBorrow.itemStatus.lent', tone: 'info', icon: 'handshake' },
  returned: { label: 'lendBorrow.itemStatus.returned', tone: 'success', icon: 'check-circle' },
  closed_with_note: {
    label: 'lendBorrow.itemStatus.closed_with_note',
    tone: 'warning',
    icon: 'alert-triangle',
  },
  given_away: { label: 'lendBorrow.itemStatus.given_away', tone: 'neutral', icon: 'share' },
};

type Answered = Exclude<ItemLoan['acknowledgement'], 'not_needed'>;

/** The other person's answer, seen by the one who recorded it (they confirm they have it). */
const ackTheyHave: Readonly<Record<Answered, MessageKey>> = {
  pending: 'lendBorrow.ack.pending',
  confirmed: 'lendBorrow.ack.confirmed',
  declined: 'lendBorrow.ack.declined',
};
/** … when the borrower recorded it: the lender confirms they lent it. */
const ackTheyLent: Readonly<Record<Answered, MessageKey>> = {
  pending: 'lendBorrow.ack.pendingLent',
  confirmed: 'lendBorrow.ack.confirmedLent',
  declined: 'lendBorrow.ack.declinedLent',
};
/** Your own answer to a record the other person made. */
const ackYou: Readonly<Record<Answered, MessageKey>> = {
  pending: 'lendBorrow.ack.youPending',
  confirmed: 'lendBorrow.ack.youConfirmed',
  declined: 'lendBorrow.ack.youDeclined',
};

/**
 * Whether a shared item loan was confirmed, in the viewer's words. The
 * person who did not record it answers (spec §2.4 G.2): the borrower that
 * they have it, or, when the borrower recorded it, the lender that they
 * lent it.
 */
export function acknowledgementKey(
  item: Pick<ItemLoan, 'acknowledgement' | 'owned' | 'my_role'>,
): MessageKey {
  const answer = item.acknowledgement;
  if (answer === 'not_needed') return 'lendBorrow.ack.not_needed';
  if (!item.owned) return ackYou[answer];
  return item.my_role === 'borrower' ? ackTheyLent[answer] : ackTheyHave[answer];
}

export const CONDITIONS = ['good', 'fair', 'worn'] as const satisfies readonly ItemCondition[];

export const conditionLabel: Readonly<Record<ItemCondition, MessageKey>> = {
  good: 'lendBorrow.condition.good',
  fair: 'lendBorrow.condition.fair',
  worn: 'lendBorrow.condition.worn',
};

export const closeOutcomeLabel: Readonly<Record<'lost' | 'damaged', MessageKey>> = {
  lost: 'lendBorrow.close.lost',
  damaged: 'lendBorrow.close.damaged',
};

const waitingLabels: Readonly<Record<string, MessageKey>> = {
  confirm: 'lendBorrow.waiting.confirm',
  review_change: 'lendBorrow.waiting.review_change',
  confirm_repayment: 'lendBorrow.waiting.confirm_repayment',
  resolve_transfer: 'lendBorrow.waiting.resolve_transfer',
};

/** "Confirm the loan" for a `waiting_for_me` code; null for a code newer than this client. */
export function waitingLabel(code: string): MessageKey | null {
  return Object.hasOwn(waitingLabels, code) ? (waitingLabels[code] ?? null) : null;
}

const timelineLabels: Readonly<Record<string, MessageKey>> = {
  created: 'lendBorrow.timeline.created',
  sent: 'lendBorrow.timeline.sent',
  confirmed: 'lendBorrow.timeline.confirmed',
  declined: 'lendBorrow.timeline.declined',
  change_proposed: 'lendBorrow.timeline.change_proposed',
  change_accepted: 'lendBorrow.timeline.change_accepted',
  change_rejected: 'lendBorrow.timeline.change_rejected',
  change_withdrawn: 'lendBorrow.timeline.change_withdrawn',
  terms_edited: 'lendBorrow.timeline.terms_edited',
  repayment_reported: 'lendBorrow.timeline.repayment_reported',
  repayment_confirmed: 'lendBorrow.timeline.repayment_confirmed',
  repayment_rejected: 'lendBorrow.timeline.repayment_rejected',
  reminder_sent: 'lendBorrow.timeline.reminder_sent',
  reminders_muted: 'lendBorrow.timeline.reminders_muted',
  reminders_unmuted: 'lendBorrow.timeline.reminders_unmuted',
  forgiven: 'lendBorrow.timeline.forgiven',
  settled: 'lendBorrow.timeline.settled',
  account_linked: 'lendBorrow.timeline.account_linked',
  made_private: 'lendBorrow.timeline.made_private',
  converted_from_group: 'lendBorrow.timeline.converted_from_group',
  acknowledged: 'lendBorrow.timeline.acknowledged',
  acknowledgement_declined: 'lendBorrow.timeline.acknowledgement_declined',
  returned: 'lendBorrow.timeline.returned',
  closed_with_note: 'lendBorrow.timeline.closed_with_note',
  given_away: 'lendBorrow.timeline.given_away',
  details_edited: 'lendBorrow.timeline.details_edited',
  compensation_requested: 'lendBorrow.timeline.compensation_requested',
  conversion_cancelled: 'lendBorrow.timeline.conversion_cancelled',
  declined_transfer_voided: 'lendBorrow.timeline.declined_transfer_voided',
  declined_transfer_kept: 'lendBorrow.timeline.declined_transfer_kept',
};

/**
 * The words for one timeline entry: its kind, refined by its parameters (a
 * lender confirming they lent a thing; an existing transaction linked).
 */
export function timelineEntryLabel(entry: Pick<TimelineEntry, 'kind' | 'params'>): MessageKey {
  const params: Record<string, unknown> = entry.params;
  if (params.role === 'lender') {
    if (entry.kind === 'acknowledged') return 'lendBorrow.timeline.acknowledgedLent';
    if (entry.kind === 'acknowledgement_declined') {
      return 'lendBorrow.timeline.acknowledgementDeclinedLent';
    }
  }
  if (entry.kind === 'account_linked' && params.existing_transaction === true) {
    return 'lendBorrow.timeline.accountLinkedExisting';
  }
  return timelineLabel(entry.kind);
}

/** The words for a timeline entry kind (a kind newer than this client gets a generic text). */
export function timelineLabel(kind: string): MessageKey {
  return Object.hasOwn(timelineLabels, kind)
    ? (timelineLabels[kind] ?? 'lendBorrow.timeline.other')
    : 'lendBorrow.timeline.other';
}

const warningLabels: Readonly<Record<string, { title: MessageKey; body: MessageKey }>> = {
  linked_transaction_voided: {
    title: 'lendBorrow.warning.voidedTitle',
    body: 'lendBorrow.warning.voidedBody',
  },
  read_only: { title: 'lendBorrow.warning.readOnlyTitle', body: 'lendBorrow.warning.readOnlyBody' },
  counterpart_deleted: {
    title: 'lendBorrow.warning.deletedTitle',
    body: 'lendBorrow.warning.deletedBody',
  },
};

export function warningLook(code: string): { title: MessageKey; body: MessageKey } | null {
  return Object.hasOwn(warningLabels, code) ? (warningLabels[code] ?? null) : null;
}
