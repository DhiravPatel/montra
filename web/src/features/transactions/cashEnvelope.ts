import type { Envelope, EnvelopeBoard } from '@/features/cash-drawer/types';
import type { CashEnvelopeChoice } from './formValues';

/**
 * Cash Drawer envelopes on a new cash expense (docs/PENDING_FEATURE.md
 * §7.3 C.4): the choices the form offers and the request it sends.
 */

/** The Unassigned choice (envelope IDs are UUIDs). */
export const UNASSIGNED_ENVELOPE = 'unassigned';

/** What the paying envelope holds and what is missing (envelope_would_go_negative). */
export interface EnvelopeShortfall {
  available: string;
  shortfall: string;
}

/** How to answer an envelope that cannot pay the expense. */
export interface EnvelopeResend {
  /** Take the shortfall from this envelope (or UNASSIGNED_ENVELOPE) first. */
  cover?: string;
  allowNegative?: boolean;
}

/** The envelopes an expense can be paid from: the drawer's active ones. */
export function envelopeChoices(board: EnvelopeBoard): Envelope[] {
  return board.envelopes.filter((e) => e.status === 'active');
}

/** The envelope choice exactly as shown (never left to a later default). */
export function cashEnvelopeInput(envelope: string, resend?: EnvelopeResend): CashEnvelopeChoice {
  const pick = (id: string) =>
    id === UNASSIGNED_ENVELOPE
      ? { mode: 'unassigned' as const }
      : { mode: 'envelope' as const, envelope_id: id };
  return {
    envelope: pick(envelope),
    ...(resend?.cover ? { cover: pick(resend.cover) } : {}),
    ...(resend?.allowNegative ? { allow_negative: true } : {}),
  };
}
