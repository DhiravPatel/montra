import { detailParam, errorDetail } from '@/shared/finance/domainErrors';

/**
 * "Paid by: Kitty — {name}" (spec §1.6 C). The payer picker keeps people
 * by user ID and a kitty as `kitty:<id>`, so one choice is either a
 * person or a kitty, never both.
 */
const PREFIX = 'kitty:';

export function kittyPayerValue(kittyId: string): string {
  return `${PREFIX}${kittyId}`;
}

/** The kitty chosen as the payer, or null when a person paid. */
export function kittyIdOf(singlePayer: string): string | null {
  return singlePayer.startsWith(PREFIX) ? singlePayer.slice(PREFIX.length) || null : null;
}

/** 422 kitty_insufficient_funds: what the kitty has and what it is short. */
export interface KittyShortfall {
  available: string;
  shortfall: string;
  currency: string;
  /** The holder may say they paid the shortfall themselves (an advance). */
  canAdvance: boolean;
  kittyId: string | null;
}

export function kittyShortfall(error: unknown): KittyShortfall | null {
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
