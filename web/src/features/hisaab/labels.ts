import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey } from '@/shared/i18n/types';
import type { DayStatus, EntryKind, HisaabKind, HisaabLine, HisaabRole, HisaabUnit } from './types';

export const HELPER_ROLES: readonly HisaabRole[] = [
  'maid',
  'cook',
  'driver',
  'nanny',
  'cleaner',
  'gardener',
  'security',
  'elder_care',
  'other',
];

export const SUPPLY_ROLES: readonly HisaabRole[] = [
  'milk',
  'newspaper',
  'tiffin',
  'water',
  'flowers',
  'laundry',
  'other',
];

export const UNITS: readonly HisaabUnit[] = [
  'litre',
  'packet',
  'piece',
  'can',
  'meal',
  'kg',
  'other',
];

/** ISO weekdays, Monday first. */
export const WEEKDAYS = [1, 2, 3, 4, 5, 6, 7] as const;

export const roleLabel: Readonly<Record<HisaabRole, MessageKey>> = {
  maid: 'hisaab.role.maid',
  cook: 'hisaab.role.cook',
  driver: 'hisaab.role.driver',
  nanny: 'hisaab.role.nanny',
  cleaner: 'hisaab.role.cleaner',
  gardener: 'hisaab.role.gardener',
  security: 'hisaab.role.security',
  elder_care: 'hisaab.role.elder_care',
  milk: 'hisaab.role.milk',
  newspaper: 'hisaab.role.newspaper',
  tiffin: 'hisaab.role.tiffin',
  water: 'hisaab.role.water',
  flowers: 'hisaab.role.flowers',
  laundry: 'hisaab.role.laundry',
  other: 'hisaab.role.other',
};

export function roleIcon(kind: HisaabKind, role: HisaabRole): IconName {
  if (kind === 'supply') return role === 'newspaper' ? 'file-text' : 'package';
  if (role === 'driver') return 'key';
  if (role === 'nanny' || role === 'elder_care') return 'users';
  if (role === 'security') return 'shield';
  return 'user';
}

export const unitLabel: Readonly<Record<HisaabUnit, MessageKey>> = {
  litre: 'hisaab.unit.litre',
  packet: 'hisaab.unit.packet',
  piece: 'hisaab.unit.piece',
  can: 'hisaab.unit.can',
  meal: 'hisaab.unit.meal',
  kg: 'hisaab.unit.kg',
  other: 'hisaab.unit.other',
};

export const weekdayShort: Readonly<Record<number, MessageKey>> = {
  1: 'hisaab.weekday.1',
  2: 'hisaab.weekday.2',
  3: 'hisaab.weekday.3',
  4: 'hisaab.weekday.4',
  5: 'hisaab.weekday.5',
  6: 'hisaab.weekday.6',
  7: 'hisaab.weekday.7',
};

export const statusLook: Readonly<
  Record<DayStatus, { label: MessageKey; short: MessageKey; tone: Tone }>
> = {
  present: { label: 'hisaab.status.present', short: 'hisaab.statusShort.present', tone: 'success' },
  absent: { label: 'hisaab.status.absent', short: 'hisaab.statusShort.absent', tone: 'danger' },
  half_day: {
    label: 'hisaab.status.half_day',
    short: 'hisaab.statusShort.half_day',
    tone: 'warning',
  },
  paid_leave: {
    label: 'hisaab.status.paid_leave',
    short: 'hisaab.statusShort.paid_leave',
    tone: 'info',
  },
  delivered: {
    label: 'hisaab.status.delivered',
    short: 'hisaab.statusShort.delivered',
    tone: 'success',
  },
  skipped: { label: 'hisaab.status.skipped', short: 'hisaab.statusShort.skipped', tone: 'danger' },
  off: { label: 'hisaab.status.off', short: 'hisaab.statusShort.off', tone: 'neutral' },
  none: { label: 'hisaab.status.none', short: 'hisaab.statusShort.none', tone: 'neutral' },
};

export const entryLabel: Readonly<Record<EntryKind, MessageKey>> = {
  advance: 'hisaab.entry.advance',
  bonus: 'hisaab.entry.bonus',
  deduction: 'hisaab.entry.deduction',
  payment: 'hisaab.entry.payment',
};

export const lineLabel: Readonly<Record<HisaabLine['code'], MessageKey>> = {
  salary: 'hisaab.line.salary',
  extra_days: 'hisaab.line.extra_days',
  absence_deduction: 'hisaab.line.absence_deduction',
  day_pay: 'hisaab.line.day_pay',
  supply: 'hisaab.line.supply',
};

export const balanceLook: Readonly<
  Record<'to_pay' | 'settled' | 'overpaid', { label: MessageKey; tone: Tone }>
> = {
  to_pay: { label: 'hisaab.balance.to_pay', tone: 'warning' },
  settled: { label: 'hisaab.balance.settled', tone: 'success' },
  overpaid: { label: 'hisaab.balance.overpaid', tone: 'info' },
};
