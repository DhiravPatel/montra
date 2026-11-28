import type { IconName } from '@/shared/components/Icon';
import type { Tone } from '@/shared/components/tones';
import type { Translate } from '@/shared/i18n/types';
import type {
  NoEstimateReason,
  ShoppingItem,
  ShoppingPerson,
  ShoppingStatus,
  ShoppingUnit,
} from './types';

export function unitLabel(t: Translate, unit: ShoppingUnit): string {
  switch (unit) {
    case 'kg':
      return t('shopping.units.kg');
    case 'g':
      return t('shopping.units.g');
    case 'L':
      return t('shopping.units.L');
    case 'ml':
      return t('shopping.units.ml');
    case 'piece':
      return t('shopping.units.piece');
    case 'pack':
      return t('shopping.units.pack');
    case 'km':
      return t('shopping.units.km');
    case 'hour':
      return t('shopping.units.hour');
    case 'visit':
      return t('shopping.units.visit');
    case 'month':
      return t('shopping.units.month');
  }
}

/** "2 kg", or just "2" without a unit; nothing for a plain 1. */
export function quantityLabel(t: Translate, item: Pick<ShoppingItem, 'quantity' | 'unit'>): string {
  if (item.unit)
    return t('shopping.items.quantity', { quantity: item.quantity, unit: unitLabel(t, item.unit) });
  return item.quantity === '1' ? '' : item.quantity;
}

export function statusLabel(t: Translate, status: ShoppingStatus): string {
  switch (status) {
    case 'open':
      return t('shopping.status.open');
    case 'shopping':
      return t('shopping.status.shopping');
    case 'done':
      return t('shopping.status.done');
    case 'archived':
      return t('shopping.status.archived');
  }
}

export const statusTone: Record<ShoppingStatus, Tone> = {
  open: 'neutral',
  shopping: 'info',
  done: 'success',
  archived: 'neutral',
};

export const statusIcon: Record<ShoppingStatus, IconName> = {
  open: 'list',
  shopping: 'shopping-bag',
  done: 'check-circle',
  archived: 'archive',
};

export function noEstimateLabel(t: Translate, reason: NoEstimateReason): string {
  switch (reason) {
    case 'not_linked':
      return t('shopping.estimate.none.not_linked');
    case 'no_price':
      return t('shopping.estimate.none.no_price');
    case 'other_currency':
      return t('shopping.estimate.none.other_currency');
    case 'unit_mismatch':
      return t('shopping.estimate.none.unit_mismatch');
  }
}

/** Who ticked an item, with the kept name label of someone who left. */
export function tickedByLabel(t: Translate, person: ShoppingPerson): string {
  switch (person.kind) {
    case 'you':
      return t('shopping.items.tickedByYou');
    case 'member':
      return t('shopping.items.tickedBy', { name: person.name });
    case 'former_member':
      return t('shopping.items.tickedByFormer', { name: person.name });
    case 'deleted_member':
      return t('shopping.items.tickedByDeleted');
  }
}

export function addedByLabel(t: Translate, person: ShoppingPerson): string | null {
  switch (person.kind) {
    case 'member':
      return t('shopping.items.addedBy', { name: person.name });
    case 'former_member':
      return t('shopping.items.addedByFormer', { name: person.name });
    case 'you':
    case 'deleted_member':
      return null;
  }
}
