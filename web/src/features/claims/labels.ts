import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type { ClaimEvent, ClaimPackPart, ClaimStatus, ClaimView } from './types';

export const statusLabel: Readonly<Record<ClaimStatus, MessageKey>> = {
  draft: 'claims.status.draft',
  submitted: 'claims.status.submitted',
  approved: 'claims.status.approved',
  paid: 'claims.status.paid',
  closed: 'claims.status.closed',
  cancelled: 'claims.status.cancelled',
};

export const statusTone: Readonly<Record<ClaimStatus, Tone>> = {
  draft: 'neutral',
  submitted: 'info',
  approved: 'warning',
  paid: 'success',
  closed: 'neutral',
  cancelled: 'neutral',
};

export const timelineLabel: Readonly<Record<ClaimEvent['kind'], MessageKey>> = {
  created: 'claims.timeline.created',
  edited: 'claims.timeline.edited',
  item_added: 'claims.timeline.item_added',
  item_removed: 'claims.timeline.item_removed',
  submitted: 'claims.timeline.submitted',
  approved: 'claims.timeline.approved',
  payment_recorded: 'claims.timeline.payment_recorded',
  payment_removed: 'claims.timeline.payment_removed',
  paid: 'claims.timeline.paid',
  closed: 'claims.timeline.closed',
  cancelled: 'claims.timeline.cancelled',
  pack_created: 'claims.timeline.pack_created',
  reminder_sent: 'claims.timeline.reminder_sent',
};

export const packPartLabel: Readonly<Record<ClaimPackPart, MessageKey>> = {
  receipts: 'claims.pack.part.receipts',
  categories: 'claims.pack.part.categories',
  descriptions: 'claims.pack.part.descriptions',
  notes: 'claims.pack.part.notes',
  csv: 'claims.pack.part.csv',
};

export const PACK_PARTS: readonly ClaimPackPart[] = [
  'receipts',
  'categories',
  'descriptions',
  'notes',
  'csv',
];

type TabView = Exclude<ClaimView, 'all'>;

export const VIEW_INFO: Readonly<
  Record<TabView, { label: MessageKey; empty: MessageKey; emptyBody: MessageKey }>
> = {
  open: {
    label: 'claims.tabs.open',
    empty: 'claims.empty.open',
    emptyBody: 'claims.empty.openBody',
  },
  submitted: {
    label: 'claims.tabs.submitted',
    empty: 'claims.empty.submitted',
    emptyBody: 'claims.empty.submittedBody',
  },
  paid: {
    label: 'claims.tabs.paid',
    empty: 'claims.empty.paid',
    emptyBody: 'claims.empty.paidBody',
  },
  cancelled: {
    label: 'claims.tabs.cancelled',
    empty: 'claims.empty.cancelled',
    emptyBody: 'claims.empty.cancelledBody',
  },
};

export const VIEWS: readonly TabView[] = ['open', 'submitted', 'paid', 'cancelled'];
