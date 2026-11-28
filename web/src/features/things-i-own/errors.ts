import { type FieldIssue, hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  detailParam,
  domainRuleCode,
  errorDetail,
  fieldIssueMessage,
} from '@/shared/finance/domainErrors';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import { claimPartLabel } from './labels';
import type { OwnedClaimPart } from './types';

/** Coded rules (422 DOMAIN_RULE_VIOLATION) without values. */
const ruleMessages: Readonly<Record<string, MessageKey>> = {
  item_ended: 'thingsIOwn.errors.item_ended',
  item_on_loan: 'thingsIOwn.errors.item_on_loan',
  usage_unit_required: 'thingsIOwn.errors.usage_unit_required',
  price_share_exceeded: 'thingsIOwn.errors.price_share_exceeded',
  currency_mismatch: 'thingsIOwn.errors.currency_mismatch',
};

/** Coded 409 CONFLICT answers. */
const conflictMessages: Readonly<Record<string, MessageKey>> = {
  file_scan_pending: 'thingsIOwn.errors.scanPending',
  file_infected: 'thingsIOwn.errors.infected',
  file_scan_failed: 'thingsIOwn.errors.scanFailed',
  already_tracked: 'thingsIOwn.errors.already_tracked',
};

/** Field detail codes this feature adds to the shared ones. */
const fieldMessages: Readonly<Record<string, MessageKey>> = {
  masked_only: 'thingsIOwn.errors.masked_only',
  contains_secret: 'thingsIOwn.errors.contains_secret',
  location_metadata: 'thingsIOwn.errors.location',
  // Accessory links (body.parent_item_id): one level only.
  accessory_parent_invalid: 'thingsIOwn.errors.accessory_parent_invalid',
  accessory_of_itself: 'thingsIOwn.errors.accessory_of_itself',
  accessory_parent_is_accessory: 'thingsIOwn.errors.accessory_parent_is_accessory',
  accessory_has_accessories: 'thingsIOwn.errors.accessory_has_accessories',
  accessory_parent_ended: 'thingsIOwn.errors.accessory_parent_ended',
};

function isClaimPart(value: string | null): value is OwnedClaimPart {
  return value !== null && Object.hasOwn(claimPartLabel, value);
}

/** A field problem in the interface language (masked policy references, secrets, then shared codes). */
export function ownedFieldMessage(detail: FieldIssue, t: Translate): string {
  const key = detail.code ? fieldMessages[detail.code] : undefined;
  return key ? t(key) : fieldIssueMessage(detail, t);
}

/**
 * Coded Things I Own answers in the interface language: the item's rules,
 * the fair-use cap, an empty claim-pack part and the 409 conflicts. Null
 * for anything else.
 */
export function ownedRuleMessage(error: unknown, t: Translate): string | null {
  const rule = domainRuleCode(error);
  if (rule) {
    if (rule.code === 'record_limit_reached') {
      const limit = detailCount(rule.params, 'limit');
      return limit === null
        ? t('thingsIOwn.errors.limitGeneric')
        : t('thingsIOwn.errors.limit', { count: limit });
    }
    if (rule.code === 'claim_part_empty') {
      const part = detailParam(rule.params, 'part');
      return isClaimPart(part)
        ? t('thingsIOwn.errors.claim_part_empty', { part: t(claimPartLabel[part]) })
        : t('thingsIOwn.errors.claim_part_emptyGeneric');
    }
    const key = ruleMessages[rule.code];
    if (key) return t(key);
  }
  const conflict = errorDetail(error, ['CONFLICT']);
  if (conflict) {
    const key = conflictMessages[conflict.code];
    if (key) return t(key);
  }
  return null;
}

/**
 * A failed Things I Own write: coded answers first, then field problems,
 * then a stale version (the screen reloads the item), then the generic
 * text for the error code.
 */
export function ownedErrorMessage(error: unknown, t: Translate): string {
  const rule = ownedRuleMessage(error, t);
  if (rule) return rule;
  if (isApiError(error) && hasErrorCode(error, 'VALIDATION_ERROR') && error.details.length > 0) {
    return error.details.map((detail) => ownedFieldMessage(detail, t)).join(' ');
  }
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('thingsIOwn.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('thingsIOwn.errors.notFound');
  if (hasErrorCode(error, 'GONE')) return t('thingsIOwn.errors.expired');
  return describeError(error, t);
}

/** The item changed elsewhere (a stale version or an ended item): reload it. */
export function isStaleItemError(error: unknown): boolean {
  const code = domainRuleCode(error)?.code;
  return (
    hasErrorCode(error, 'VERSION_CONFLICT') || code === 'item_ended' || code === 'item_on_loan'
  );
}

/** A photo the server refused because it still carries a location. */
export function isLocationRefusal(error: unknown): boolean {
  return isApiError(error) && error.details.some((detail) => detail.code === 'location_metadata');
}
