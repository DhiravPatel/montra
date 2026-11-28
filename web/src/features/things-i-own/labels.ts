import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import type {
  InventoryGroupBy,
  InventoryValuation,
  OwnedBadge,
  OwnedCheckItem,
  OwnedClaimPart,
  OwnedClaimStatus,
  OwnedCostPartKind,
  OwnedCoverageKind,
  OwnedDocumentKind,
  OwnedEndKind,
  OwnedFilter,
  OwnedItem,
  OwnedServiceKind,
  OwnedSource,
  OwnedStatus,
  OwnedTimelineEntry,
  OwnedUsageMethod,
  OwnedUsagePeriod,
  OwnedUsageUnit,
  RegretAnswer,
} from './types';

export interface Look {
  label: MessageKey;
  icon: IconName;
  tone: Tone;
}

/** Item statuses (typed against the contract enum). */
export const statusLook: Readonly<Record<OwnedStatus, Look>> = {
  owned: { label: 'thingsIOwn.status.owned', icon: 'check-circle', tone: 'success' },
  lent: { label: 'thingsIOwn.status.lent', icon: 'handshake', tone: 'info' },
  in_repair: { label: 'thingsIOwn.status.in_repair', icon: 'wrench', tone: 'warning' },
  sold: { label: 'thingsIOwn.status.sold', icon: 'banknote', tone: 'neutral' },
  given_away: { label: 'thingsIOwn.status.given_away', icon: 'gift', tone: 'neutral' },
  discarded: { label: 'thingsIOwn.status.discarded', icon: 'archive', tone: 'neutral' },
  lost: { label: 'thingsIOwn.status.lost', icon: 'alert-circle', tone: 'neutral' },
  stolen: { label: 'thingsIOwn.status.stolen', icon: 'alert-triangle', tone: 'neutral' },
};

/** "Name · model · room" in pickers: tells items with the same name apart. */
export function itemChoiceLabel(item: Pick<OwnedItem, 'name' | 'model' | 'room'>): string {
  return [item.name, item.model, item.room].filter(Boolean).join(' · ');
}

/** Items whose life has ended: read-only, history kept. */
export function isEnded(status: OwnedStatus): boolean {
  return !['owned', 'lent', 'in_repair'].includes(status);
}

/** Coverage badges computed by the API (Returnable, In warranty, ...). */
export const badgeLook: Readonly<Record<OwnedBadge, Look>> = {
  returnable: { label: 'thingsIOwn.badge.returnable', icon: 'undo', tone: 'info' },
  in_warranty: { label: 'thingsIOwn.badge.in_warranty', icon: 'shield-check', tone: 'success' },
  extended_warranty: {
    label: 'thingsIOwn.badge.extended_warranty',
    icon: 'shield-check',
    tone: 'success',
  },
  insured: { label: 'thingsIOwn.badge.insured', icon: 'shield', tone: 'success' },
  out_of_warranty: { label: 'thingsIOwn.badge.out_of_warranty', icon: 'shield', tone: 'neutral' },
};

/** The list's filters, in order (Active first). */
export const LIST_FILTERS = [
  'active',
  'returnable',
  'warranty_ending',
  'service_due',
  'ended',
  'all',
] as const satisfies readonly OwnedFilter[];

export function isListFilter(value: string | null): value is OwnedFilter {
  return value !== null && (LIST_FILTERS as readonly string[]).includes(value);
}

export const filterLabel: Readonly<Record<OwnedFilter, MessageKey>> = {
  active: 'thingsIOwn.filter.active',
  returnable: 'thingsIOwn.filter.returnable',
  warranty_ending: 'thingsIOwn.filter.warranty_ending',
  service_due: 'thingsIOwn.filter.service_due',
  ended: 'thingsIOwn.filter.ended',
  all: 'thingsIOwn.filter.all',
};

export const filterEmpty: Readonly<Record<OwnedFilter, MessageKey>> = {
  active: 'thingsIOwn.empty.active',
  returnable: 'thingsIOwn.empty.returnable',
  warranty_ending: 'thingsIOwn.empty.warranty_ending',
  service_due: 'thingsIOwn.empty.service_due',
  ended: 'thingsIOwn.empty.ended',
  all: 'thingsIOwn.empty.all',
};

export const sourceLabel: Readonly<Record<OwnedSource, MessageKey>> = {
  manual: 'thingsIOwn.source.manual',
  transaction: 'thingsIOwn.source.transaction',
  receipt: 'thingsIOwn.source.receipt',
  wishlist: 'thingsIOwn.source.wishlist',
  replacement: 'thingsIOwn.source.replacement',
};

/** Return window presets (spec §5.4 A); 0 means none. */
export const RETURN_WINDOWS = [0, 7, 10, 15, 30] as const;

export const coverageKindLabel: Readonly<Record<OwnedCoverageKind, MessageKey>> = {
  extended_warranty: 'thingsIOwn.coverage.kind.extended_warranty',
  insurance: 'thingsIOwn.coverage.kind.insurance',
};

export const COVERAGE_KINDS = [
  'extended_warranty',
  'insurance',
] as const satisfies readonly OwnedCoverageKind[];

export const documentKindLabel: Readonly<Record<OwnedDocumentKind, MessageKey>> = {
  invoice: 'thingsIOwn.document.kind.invoice',
  warranty_card: 'thingsIOwn.document.kind.warranty_card',
  photo: 'thingsIOwn.document.kind.photo',
  job_card: 'thingsIOwn.document.kind.job_card',
  other: 'thingsIOwn.document.kind.other',
};

/** Paper kinds uploaded with purpose owned_item_document (photos have their own purpose). */
export const PAPER_KINDS = [
  'invoice',
  'warranty_card',
  'job_card',
  'other',
] as const satisfies readonly OwnedDocumentKind[];

export const serviceKindLabel: Readonly<Record<OwnedServiceKind, MessageKey>> = {
  scheduled_service: 'thingsIOwn.service.kind.scheduled_service',
  repair: 'thingsIOwn.service.kind.repair',
  part_replacement: 'thingsIOwn.service.kind.part_replacement',
  cleaning: 'thingsIOwn.service.kind.cleaning',
};

export const SERVICE_KINDS = [
  'scheduled_service',
  'repair',
  'part_replacement',
  'cleaning',
] as const satisfies readonly OwnedServiceKind[];

export const usageMethodLabel: Readonly<Record<OwnedUsageMethod, MessageKey>> = {
  check_ins: 'thingsIOwn.usage.method.check_ins',
  estimated: 'thingsIOwn.usage.method.estimated',
  readings: 'thingsIOwn.usage.method.readings',
};

export const usageMethodHelp: Readonly<Record<OwnedUsageMethod, MessageKey>> = {
  check_ins: 'thingsIOwn.usage.methodHelp.check_ins',
  estimated: 'thingsIOwn.usage.methodHelp.estimated',
  readings: 'thingsIOwn.usage.methodHelp.readings',
};

export const USAGE_METHODS = [
  'check_ins',
  'estimated',
  'readings',
] as const satisfies readonly OwnedUsageMethod[];

export const usageUnitLabel: Readonly<Record<OwnedUsageUnit, MessageKey>> = {
  km: 'thingsIOwn.usage.unit.km',
  hours: 'thingsIOwn.usage.unit.hours',
};

export const USAGE_UNITS = ['km', 'hours'] as const satisfies readonly OwnedUsageUnit[];

export const usagePeriodLabel: Readonly<Record<OwnedUsagePeriod, MessageKey>> = {
  day: 'thingsIOwn.usage.period.day',
  week: 'thingsIOwn.usage.period.week',
  month: 'thingsIOwn.usage.period.month',
};

export const USAGE_PERIODS = [
  'day',
  'week',
  'month',
] as const satisfies readonly OwnedUsagePeriod[];

/** "per use", "per km", "per hour" for cost per use. */
export const perUnitLabel: Readonly<Record<'use' | 'km' | 'hours', MessageKey>> = {
  use: 'thingsIOwn.costPerUse.per.use',
  km: 'thingsIOwn.costPerUse.per.km',
  hours: 'thingsIOwn.costPerUse.per.hours',
};

export const claimStatusLook: Readonly<Record<OwnedClaimStatus, Look>> = {
  open: { label: 'thingsIOwn.claim.status.open', icon: 'clock', tone: 'info' },
  approved: { label: 'thingsIOwn.claim.status.approved', icon: 'check-circle', tone: 'success' },
  rejected: { label: 'thingsIOwn.claim.status.rejected', icon: 'x-circle', tone: 'danger' },
  repaired: { label: 'thingsIOwn.claim.status.repaired', icon: 'wrench', tone: 'success' },
  replaced: { label: 'thingsIOwn.claim.status.replaced', icon: 'refresh', tone: 'success' },
};

/** Statuses a claim can be moved to by hand (replaced has its own action). */
export const CLAIM_STATUSES = [
  'open',
  'approved',
  'rejected',
  'repaired',
] as const satisfies Exclude<OwnedClaimStatus, 'replaced'>[];

export const claimKindLabel: Readonly<Record<'warranty' | 'insurance', MessageKey>> = {
  warranty: 'thingsIOwn.claim.kind.warranty',
  insurance: 'thingsIOwn.claim.kind.insurance',
};

/** What a claim pack can include, in the order the PDF uses. */
export const CLAIM_PARTS = [
  'invoice',
  'warranty_card',
  'photos',
  'serial',
  'service_history',
  'issue_description',
] as const satisfies readonly OwnedClaimPart[];

export const claimPartLabel: Readonly<Record<OwnedClaimPart, MessageKey>> = {
  invoice: 'thingsIOwn.pack.part.invoice',
  warranty_card: 'thingsIOwn.pack.part.warranty_card',
  photos: 'thingsIOwn.pack.part.photos',
  serial: 'thingsIOwn.pack.part.serial',
  service_history: 'thingsIOwn.pack.part.service_history',
  issue_description: 'thingsIOwn.pack.part.issue_description',
};

export const endKindLabel: Readonly<Record<OwnedEndKind, MessageKey>> = {
  sold: 'thingsIOwn.end.kind.sold',
  given_away: 'thingsIOwn.end.kind.given_away',
  discarded: 'thingsIOwn.end.kind.discarded',
  lost: 'thingsIOwn.end.kind.lost',
  stolen: 'thingsIOwn.end.kind.stolen',
};

export const END_KINDS = [
  'sold',
  'given_away',
  'discarded',
  'lost',
  'stolen',
] as const satisfies readonly OwnedEndKind[];

export const costPartLabel: Readonly<Record<OwnedCostPartKind, MessageKey>> = {
  purchase: 'thingsIOwn.cost.part.purchase',
  extended_warranty: 'thingsIOwn.cost.part.extended_warranty',
  insurance: 'thingsIOwn.cost.part.insurance',
  service: 'thingsIOwn.cost.part.service',
  accessory: 'thingsIOwn.cost.part.accessory',
  sale: 'thingsIOwn.cost.part.sale',
};

export const checkItemLabel: Readonly<Record<OwnedCheckItem, MessageKey>> = {
  any_issues: 'thingsIOwn.checkItNow.any_issues',
  book_checkup: 'thingsIOwn.checkItNow.book_checkup',
  gather_documents: 'thingsIOwn.checkItNow.gather_documents',
};

export const regretLabel: Readonly<Record<RegretAnswer, MessageKey>> = {
  worth_it: 'thingsIOwn.regret.worth_it',
  meh: 'thingsIOwn.regret.meh',
  regret: 'thingsIOwn.regret.regret',
};

export const REGRET_ANSWERS = [
  'worth_it',
  'meh',
  'regret',
] as const satisfies readonly RegretAnswer[];

export const groupByLabel: Readonly<Record<InventoryGroupBy, MessageKey>> = {
  room: 'thingsIOwn.inventory.groupBy.room',
  category: 'thingsIOwn.inventory.groupBy.category',
};

export const valuationLabel: Readonly<Record<InventoryValuation, MessageKey>> = {
  value: 'thingsIOwn.inventory.valuation.value',
  purchase: 'thingsIOwn.inventory.valuation.purchase',
};

const statusEventLabel: Readonly<Record<string, MessageKey>> = {
  lent: 'thingsIOwn.timeline.event.lent',
  returned: 'thingsIOwn.timeline.event.returned',
  in_repair: 'thingsIOwn.timeline.event.in_repair',
  back: 'thingsIOwn.timeline.event.back',
  sold: 'thingsIOwn.timeline.event.sold',
  given_away: 'thingsIOwn.timeline.event.given_away',
  discarded: 'thingsIOwn.timeline.event.discarded',
  lost: 'thingsIOwn.timeline.event.lost',
  stolen: 'thingsIOwn.timeline.event.stolen',
  claim_opened: 'thingsIOwn.timeline.event.claim_opened',
  claim_updated: 'thingsIOwn.timeline.event.claim_updated',
  replaced: 'thingsIOwn.timeline.event.replaced',
  replacement_created: 'thingsIOwn.timeline.event.replacement_created',
};

function isServiceKind(value: string | undefined): value is OwnedServiceKind {
  return value !== undefined && Object.hasOwn(serviceKindLabel, value);
}

function isClaimStatus(value: string | undefined): value is OwnedClaimStatus {
  return value !== undefined && Object.hasOwn(claimStatusLook, value);
}

/** One timeline line in the interface language (codes newer than this client read generically). */
export function timelineText(entry: OwnedTimelineEntry, t: Translate): string {
  switch (entry.kind) {
    case 'purchased':
      return t('thingsIOwn.timeline.purchased');
    case 'service':
      return isServiceKind(entry.service_kind)
        ? t(serviceKindLabel[entry.service_kind])
        : t('thingsIOwn.timeline.service');
    case 'claim':
      return isClaimStatus(entry.claim_status)
        ? t('thingsIOwn.timeline.claimStatus', {
            status: t(claimStatusLook[entry.claim_status].label),
          })
        : t('thingsIOwn.timeline.claim');
    case 'reading':
      return entry.reading !== undefined
        ? t('thingsIOwn.timeline.reading', { reading: entry.reading })
        : t('thingsIOwn.timeline.readingGeneric');
    case 'check_in':
      return t('thingsIOwn.timeline.checkIn');
    case 'coverage':
      return t('thingsIOwn.timeline.coverage');
    case 'status': {
      const key = entry.event ? statusEventLabel[entry.event] : undefined;
      return key ? t(key) : t('thingsIOwn.timeline.status');
    }
  }
}

export const timelineIcon: Readonly<Record<OwnedTimelineEntry['kind'], IconName>> = {
  purchased: 'shopping-bag',
  status: 'flag',
  service: 'wrench',
  claim: 'file-text',
  reading: 'line-chart',
  check_in: 'check',
  coverage: 'shield',
};
