import type { Translate } from '@/shared/i18n/types';
import type {
  AutomationChange,
  AutomationEffect,
  AutomationSkip,
  AutomationValue,
  UndoSkippedReason,
} from './types';

/*
 * Plain sentences for what a rule changes ("category Food → Groceries",
 * "added tag Work"), shared by the live preview, the apply preview and a
 * transaction's automation history. Names come from the server; a record
 * that is gone has no name and is called "a removed …".
 */

function named(value: AutomationValue, removed: string): string {
  return value.name ?? removed;
}

function categoryValue(value: AutomationValue, t: Translate): string {
  return value.id
    ? named(value, t('automation.value.removedCategory'))
    : t('automation.value.uncategorized');
}

function merchantValue(value: AutomationValue, t: Translate): string {
  return value.id
    ? named(value, t('automation.value.removedMerchant'))
    : t('automation.value.noMerchant');
}

function envelopeValue(value: AutomationValue, t: Translate): string {
  if (!value.explicit) return t('automation.value.envelopeAutomatic');
  if (!value.id) return t('automation.value.envelopeUnassigned');
  return named(value, t('automation.value.removedEnvelope'));
}

/** One change as a short phrase (lower case; it follows "Changed by rule …:"). */
export function describeChange(change: AutomationChange, t: Translate): string {
  const tag = change.tag_name ?? t('automation.value.removedTag');
  switch (change.field) {
    case 'category':
      return t('automation.change.category', {
        from: categoryValue(change.from, t),
        to: categoryValue(change.to, t),
      });
    case 'merchant':
      return t('automation.change.merchant', {
        from: merchantValue(change.from, t),
        to: merchantValue(change.to, t),
      });
    case 'tag':
      return change.to.present
        ? t('automation.change.tagAdded', { tag })
        : t('automation.change.tagRemoved', { tag });
    case 'notes':
      return t('automation.change.note');
    case 'reimbursable':
      if (!change.to.marked) return t('automation.change.notReimbursable');
      return change.to.payer
        ? t('automation.change.reimbursablePayer', { payer: change.to.payer })
        : t('automation.change.reimbursable');
    case 'envelope':
      return t('automation.change.envelope', {
        from: envelopeValue(change.from, t),
        to: envelopeValue(change.to, t),
      });
  }
}

/** Something a rule does besides changing a field. */
export function describeEffect(effect: AutomationEffect, t: Translate): string {
  if (effect.kind === 'notify') return t('automation.effect.notify');
  return t('automation.effect.proposeGroup', {
    group: effect.group_name ?? t('automation.value.removedGroup'),
  });
}

/** An action that changed nothing, and why ("Set category: you set it by hand…"). */
export function describeSkip(skip: AutomationSkip, t: Translate): string {
  return t('automation.skip.line', {
    action: t(`automation.action.${skip.action}`),
    reason: t(`automation.skip.${skip.reason}`),
  });
}

export function describeUndoSkipped(reason: UndoSkippedReason, t: Translate): string {
  return t(`automation.undoSkipped.${reason}`);
}
