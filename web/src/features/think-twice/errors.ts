import { hasErrorCode, isApiError } from '@/shared/api/errors';
import {
  detailCount,
  detailParam,
  domainRuleCode,
  errorDetail,
} from '@/shared/finance/domainErrors';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import { statusLook } from './labels';
import type { WishlistStatus } from './types';

/** Coded rules (422 DOMAIN_RULE_VIOLATION) without values. */
const ruleMessages: Readonly<Record<string, MessageKey>> = {
  wait_required_no_rate: 'thinkTwice.errors.waitRequired',
  shorter_wait_needs_confirmation: 'thinkTwice.errors.shorterWait',
  impulse_needs_confirmation: 'thinkTwice.errors.impulse',
  goal_currency_mismatch: 'thinkTwice.errors.goalCurrency',
  buddy_must_be_friend: 'thinkTwice.errors.buddyMustBeFriend',
  buddy_account_deleted: 'thinkTwice.errors.buddyAccountDeleted',
};

/** Coded 409 CONFLICT answers. */
const conflictMessages: Readonly<Record<string, MessageKey>> = {
  buddy_already_asked: 'thinkTwice.errors.buddyAlreadyAsked',
  already_planned: 'thinkTwice.errors.alreadyPlanned',
  transaction_already_linked: 'thinkTwice.errors.transactionLinked',
  not_linked: 'thinkTwice.errors.notLinked',
  already_linked: 'thinkTwice.errors.alreadyLinked',
  file_scan_pending: 'thinkTwice.photo.errors.scanPending',
  file_infected: 'thinkTwice.photo.errors.infected',
  file_scan_failed: 'thinkTwice.photo.errors.scanFailed',
};

/** Tier problems (422 VALIDATION_ERROR on body.tiers, by details[].code). */
const tierMessages: Readonly<Record<string, MessageKey>> = {
  tiers_empty: 'thinkTwice.settings.errors.tiers_empty',
  tiers_must_start_at_zero: 'thinkTwice.settings.errors.tiers_must_start_at_zero',
  tiers_not_ascending: 'thinkTwice.settings.errors.tiers_not_ascending',
  tier_wait_out_of_range: 'thinkTwice.settings.errors.tier_wait_out_of_range',
  tiers_too_many: 'thinkTwice.settings.errors.tiers_too_many',
  tiers_wait_decreases: 'thinkTwice.settings.errors.tiers_wait_decreases',
};

/** The reason code of a coded Think Twice answer (rule or conflict), or null. */
export function thinkTwiceCode(error: unknown): string | null {
  return errorDetail(error, ['DOMAIN_RULE_VIOLATION', 'CONFLICT'])?.code ?? null;
}

function isStatus(value: string | null): value is WishlistStatus {
  return value !== null && Object.hasOwn(statusLook, value);
}

/**
 * Coded Think Twice answers in the interface language: the item's rules,
 * the fair-use cap, a status that changed elsewhere and the 409 conflicts.
 * Null for anything else.
 */
export function thinkTwiceRuleMessage(error: unknown, t: Translate): string | null {
  const rule = domainRuleCode(error);
  if (rule) {
    if (rule.code === 'record_limit_reached') {
      const limit = detailCount(rule.params, 'limit');
      return limit === null
        ? t('thinkTwice.errors.limitGeneric')
        : t('thinkTwice.errors.limit', { count: limit });
    }
    if (rule.code === 'invalid_status_transition') {
      const from = detailParam(rule.params, 'from');
      return isStatus(from)
        ? t('thinkTwice.errors.status', { status: t(statusLook[from].label) })
        : t('thinkTwice.errors.statusGeneric');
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
 * A failed Think Twice write: coded answers first, then a stale version
 * (the screen reloads the item), then the generic text for the error code.
 */
export function thinkTwiceErrorMessage(error: unknown, t: Translate): string {
  const rule = thinkTwiceRuleMessage(error, t);
  if (rule) return rule;
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('thinkTwice.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('thinkTwice.errors.notFound');
  return describeError(error, t);
}

/**
 * The item changed elsewhere: reload it (stale version, a status that moved
 * on, or a buddy who deleted their account meanwhile).
 */
export function isStaleItemError(error: unknown): boolean {
  const rule = domainRuleCode(error)?.code;
  return (
    hasErrorCode(error, 'VERSION_CONFLICT') ||
    rule === 'invalid_status_transition' ||
    rule === 'buddy_account_deleted'
  );
}

/** Tier editor problems (by details[].code), the server's text otherwise. */
export function tierErrorMessages(error: unknown, t: Translate): string[] {
  if (!isApiError(error) || !hasErrorCode(error, 'VALIDATION_ERROR')) return [];
  return error.details.map((detail) => {
    const key = detail.code ? tierMessages[detail.code] : undefined;
    return key ? t(key) : detail.message;
  });
}

/** A photo the server refused because it still carries a location. */
export function isLocationRefusal(error: unknown): boolean {
  return isApiError(error) && error.details.some((detail) => detail.code === 'location_metadata');
}
