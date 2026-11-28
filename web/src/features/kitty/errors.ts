import { hasErrorCode, isApiError } from '@/shared/api/errors';
import { detailCount, detailParam, errorDetail } from '@/shared/finance/domainErrors';
import { formatMoney } from '@/shared/formatting/money';
import { describeError } from '@/shared/i18n/describeError';
import type { MessageKey, Translate } from '@/shared/i18n/types';

/** Coded kitty answers (422 rules and 409 conflicts) without values. */
const codeMessages: Readonly<Record<string, MessageKey>> = {
  kitty_state: 'kitty.errors.kitty_state',
  kitty_not_open: 'kitty.errors.kitty_not_open',
  kitty_contribution_state: 'kitty.errors.kitty_contribution_state',
  kitty_handover_pending: 'kitty.errors.kitty_handover_pending',
  kitty_handover_state: 'kitty.errors.kitty_handover_state',
  kitty_settlement_state: 'kitty.errors.kitty_settlement_state',
  kitty_in_use: 'kitty.errors.kitty_in_use',
  kitty_rollover_target: 'kitty.errors.kitty_rollover_target',
  kitty_rollover_holder: 'kitty.errors.kitty_rollover_holder',
  kitty_rollover_currency: 'kitty.errors.kitty_rollover_currency',
  kitty_fx_rate_required: 'kitty.errors.kitty_fx_rate_required',
  kitty_treat_pending: 'kitty.errors.kitty_treat_pending',
  kitty_treat_answered: 'kitty.errors.kitty_treat_answered',
  kitty_counterparty_deleted: 'kitty.errors.kitty_counterparty_deleted',
  kitty_holder_deleted: 'kitty.errors.kitty_holder_deleted',
  kitty_move_currency: 'kitty.errors.kitty_move_currency',
  kitty_holder_position: 'kitty.errors.kitty_holder_position',
  kitty_position_zero: 'kitty.errors.kitty_position_zero',
  kitty_no_members: 'kitty.errors.kitty_no_members',
  kitty_position_open: 'kitty.errors.kitty_position_open',
  hand_over_first: 'kitty.errors.hand_over_first',
  kitty_active: 'kitty.errors.kitty_active',
  kitty_payer_fixed: 'kitty.errors.kitty_payer_fixed',
  kitty_member_required: 'kitty.errors.kitty_member_required',
  kitty_currency: 'kitty.errors.kitty_currency',
  group_archived: 'kitty.errors.group_archived',
};

/** Codes that mean the kitty moved on elsewhere: reload it. */
const STALE_CODES: ReadonlySet<string> = new Set([
  'kitty_state',
  'kitty_not_open',
  'kitty_contribution_state',
  'kitty_handover_pending',
  'kitty_handover_state',
  'kitty_settlement_state',
  'kitty_treat_answered',
]);

const CODED = ['DOMAIN_RULE_VIOLATION', 'CONFLICT', 'VALIDATION_ERROR'] as const;

function money(amount: string | null, currency: string | null, locale: string): string | null {
  if (!amount || !currency || !/^-?\d+(\.\d+)?$/.test(amount)) return null;
  try {
    return formatMoney(amount, currency, locale);
  } catch {
    return null;
  }
}

/** The reason code of a coded kitty answer, or null. */
export function kittyCode(error: unknown): string | null {
  return errorDetail(error, [...CODED])?.code ?? null;
}

/** 422 kitty_insufficient_funds: what the kitty has, what it is short, and whether the holder may cover it. */
export interface Shortfall {
  available: string;
  shortfall: string;
  currency: string;
  canAdvance: boolean;
  kittyId: string | null;
}

export function insufficientFunds(error: unknown): Shortfall | null {
  const detail = errorDetail(error, ['DOMAIN_RULE_VIOLATION']);
  if (detail?.code !== 'kitty_insufficient_funds') return null;
  const { params } = detail;
  return {
    available: detailParam(params, 'available') ?? '0',
    shortfall: detailParam(params, 'shortfall') ?? '0',
    currency: detailParam(params, 'currency') ?? '',
    canAdvance: detailParam(params, 'can_advance') === 'true',
    kittyId: detailParam(params, 'kitty_id'),
  };
}

/** 422 kitty_count_differs: the count and cash on hand (decimals in the kitty currency). */
export interface CountDifference {
  expected: string;
  counted: string;
  difference: string;
  currency: string;
}

export function countDiffers(error: unknown): CountDifference | null {
  const detail = errorDetail(error, ['DOMAIN_RULE_VIOLATION']);
  if (detail?.code !== 'kitty_count_differs') return null;
  const { params } = detail;
  return {
    expected: detailParam(params, 'expected') ?? '0',
    counted: detailParam(params, 'counted') ?? '0',
    difference: detailParam(params, 'difference') ?? '0',
    currency: detailParam(params, 'currency') ?? '',
  };
}

/**
 * Coded kitty answers in the interface language (with their values: the
 * cash the kitty has, how many contributions wait). Null for anything else.
 */
export function kittyRuleMessage(error: unknown, t: Translate, locale: string): string | null {
  const detail = errorDetail(error, [...CODED]);
  if (!detail) return null;
  const { code, params } = detail;
  switch (code) {
    case 'kitty_insufficient_funds': {
      const currency = detailParam(params, 'currency');
      const available = money(detailParam(params, 'available'), currency, locale);
      const shortfall = money(detailParam(params, 'shortfall'), currency, locale);
      return available && shortfall
        ? t('kitty.errors.insufficient', { available, shortfall })
        : t('kitty.errors.insufficientGeneric');
    }
    case 'kitty_count_differs': {
      const currency = detailParam(params, 'currency');
      const difference = money(detailParam(params, 'difference'), currency, locale);
      return difference
        ? t('kitty.errors.countDiffers', { difference })
        : t('kitty.errors.countDiffersGeneric');
    }
    case 'kitty_contributions_pending': {
      const count = detailCount(params, 'count');
      return count === null
        ? t('kitty.errors.pendingGeneric')
        : t('kitty.errors.kitty_contributions_pending', { count });
    }
    case 'record_limit_reached': {
      const limit = detailCount(params, 'limit');
      return limit === null
        ? t('kitty.errors.limitGeneric')
        : t('kitty.errors.limit', { count: limit });
    }
    default: {
      const key = codeMessages[code];
      return key ? t(key) : null;
    }
  }
}

/**
 * A failed kitty write: coded answers first, then a stale version (the
 * screen reloads the kitty), then the generic text for the error code.
 */
export function kittyErrorMessage(error: unknown, t: Translate, locale: string): string {
  const rule = kittyRuleMessage(error, t, locale);
  if (rule) return rule;
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return t('kitty.errors.changedElsewhere');
  if (hasErrorCode(error, 'IDEMPOTENCY_CONFLICT')) return t('finance.errors.maybeSaved');
  if (hasErrorCode(error, 'NOT_FOUND')) return t('kitty.errors.notFound');
  if (hasErrorCode(error, 'FORBIDDEN')) return t('kitty.errors.forbidden');
  if (isApiError(error) && error.code === 'VALIDATION_ERROR') {
    const messages = error.details.map((detail) => detail.message).filter(Boolean);
    if (messages.length > 0) return messages.join(' ');
  }
  return describeError(error, t);
}

/** The kitty changed elsewhere: reload it. */
export function isStaleError(error: unknown): boolean {
  if (hasErrorCode(error, 'VERSION_CONFLICT')) return true;
  const code = kittyCode(error);
  return code !== null && STALE_CODES.has(code);
}
