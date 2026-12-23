import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import type { DocumentKind, DocumentState, RemindDays } from './types';

export const DOCUMENT_KINDS: readonly DocumentKind[] = [
  'passport',
  'driving_licence',
  'vehicle_registration',
  'puc',
  'rent_agreement',
  'membership',
  'visa',
  'id_card',
  'other',
];

export const REMIND_CHOICES: readonly RemindDays[] = [7, 15, 30, 60, 90, 180];

export const kindLabel: Readonly<Record<DocumentKind, MessageKey>> = {
  passport: 'renewals.kind.passport',
  driving_licence: 'renewals.kind.driving_licence',
  vehicle_registration: 'renewals.kind.vehicle_registration',
  puc: 'renewals.kind.puc',
  rent_agreement: 'renewals.kind.rent_agreement',
  membership: 'renewals.kind.membership',
  visa: 'renewals.kind.visa',
  id_card: 'renewals.kind.id_card',
  other: 'renewals.kind.other',
};

export const kindIcon: Readonly<Record<DocumentKind, IconName>> = {
  passport: 'globe',
  driving_licence: 'credit-card',
  vehicle_registration: 'key',
  puc: 'shield-check',
  rent_agreement: 'home',
  membership: 'users',
  visa: 'globe',
  id_card: 'user',
  other: 'file-text',
};

export const stateLook: Readonly<Record<DocumentState, { label: MessageKey; tone: Tone }>> = {
  valid: { label: 'renewals.state.valid', tone: 'success' },
  due_soon: { label: 'renewals.state.due_soon', tone: 'warning' },
  expired: { label: 'renewals.state.expired', tone: 'danger' },
  archived: { label: 'renewals.state.archived', tone: 'neutral' },
};

/** "Expires in 19 days", "Expires today", "Expired 2 days ago". */
export function daysLeftText(daysLeft: number, t: Translate): string {
  if (daysLeft === 0) return t('renewals.days.today');
  if (daysLeft > 0) return t('renewals.days.left', { count: daysLeft });
  return t('renewals.days.ago', { count: -daysLeft });
}
