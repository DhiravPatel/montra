import type { MessageKey } from '@/shared/i18n/types';
import { normalizeRateInput, type RateIssue } from '@/features/fx/rate';

const issueText: Readonly<Record<RateIssue, MessageKey>> = {
  empty: 'kitty.rate.issue.empty',
  format: 'kitty.rate.issue.format',
  precision: 'kitty.rate.issue.precision',
  zero: 'kitty.rate.issue.zero',
  ambiguous: 'kitty.rate.issue.ambiguous',
};

/**
 * Reads a rate the person typed (group-currency units per kitty unit) into
 * the API's exact decimal, or the message to show.
 */
export function readRate(
  raw: string,
  locale: string,
): { ok: true; value: string } | { ok: false; message: MessageKey } {
  const result = normalizeRateInput(raw, locale);
  return result.ok ? result : { ok: false, message: issueText[result.issue] };
}
