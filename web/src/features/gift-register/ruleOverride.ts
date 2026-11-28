import type { Translate } from '@/shared/i18n/types';
import type { GiftRule, GiftRuleKind } from './types';

export type RuleSource = 'register' | 'event';

/** An event form's suggestion rule: the register's, or one for this event only (spec §3.5). */
export interface RuleOverrideValue {
  source: RuleSource;
  kind: GiftRuleKind;
  percent: string;
  rounding: boolean;
}

/** A rule as form fields (no rule: match last, no percentage, no rounding). */
export function ruleFields(rule: GiftRule | undefined): Omit<RuleOverrideValue, 'source'> {
  return {
    kind: rule?.kind ?? 'match_last',
    percent: String(rule?.percent ?? 0),
    rounding: rule?.shagun_rounding ?? false,
  };
}

/** The starting value: the event's own rule when it has one, else the register's. */
export function ruleOverrideValue(
  override: GiftRule | undefined,
  registerRule: GiftRule | undefined,
): RuleOverrideValue {
  return { source: override ? 'event' : 'register', ...ruleFields(override ?? registerRule) };
}

export type RuleOverrideResult =
  { ok: true; rule: GiftRule | null } | { ok: false; message: string };

/** The event's own rule to send (null: use the register's), or why the percentage is wrong. */
export function readRuleOverride(value: RuleOverrideValue, t: Translate): RuleOverrideResult {
  if (value.source === 'register') return { ok: true, rule: null };
  let percent = 0;
  if (value.kind === 'last_plus_percent') {
    const raw = value.percent.trim();
    if (!/^\d{1,3}$/.test(raw) || Number(raw) > 100) {
      return { ok: false, message: t('gifts.settings.percentInvalid') };
    }
    percent = Number(raw);
  }
  return { ok: true, rule: { kind: value.kind, percent, shagun_rounding: value.rounding } };
}
