import type { EventTab, GiftDirection } from './types';

/**
 * Gift Register query keys. They start with `finance` (recording a payment
 * or a deposit writes a transaction), so any finance write refreshes them and
 * a gift write that records a transaction refreshes accounts too. The
 * dashboard widget reads ['finance', 'gift-register', 'upcoming', …].
 * `register` is the register's id, or '' for your own.
 */
export const giftKeys = {
  all: ['finance', 'gift-register'] as const,
  registers: () => ['finance', 'gift-register', 'registers'] as const,
  /** Co-editor invitations addressed to you (your inbox). */
  invitations: () => ['finance', 'gift-register', 'invitations'] as const,
  register: (register: string) => ['finance', 'gift-register', 'register', register] as const,
  families: (register: string, q: string, status: string) =>
    ['finance', 'gift-register', 'families', register, q, status] as const,
  family: (id: string) => ['finance', 'gift-register', 'family', id] as const,
  events: (register: string, tab: EventTab) =>
    ['finance', 'gift-register', 'events', register, tab] as const,
  event: (id: string) => ['finance', 'gift-register', 'event', id] as const,
  envelopes: (id: string) => ['finance', 'gift-register', 'envelopes', id] as const,
  gifts: (register: string) => ['finance', 'gift-register', 'gifts', register] as const,
  gift: (id: string) => ['finance', 'gift-register', 'gift', id] as const,
  /** Your transactions already linked to a gift that counts (never offered again). */
  linked: (register: string, direction: GiftDirection) =>
    ['finance', 'gift-register', 'linked', register, direction] as const,
  seasons: (register: string) => ['finance', 'gift-register', 'seasons', register] as const,
  season: (id: string) => ['finance', 'gift-register', 'season', id] as const,
  suggestion: (familyId: string, currency: string) =>
    ['finance', 'gift-register', 'suggestion', familyId, currency] as const,
  /** Friends, photos and denominations do not change with finance writes. */
  friends: () => ['gift-register', 'friends'] as const,
  photo: (fileId: string, variant: string) => ['gift-register', 'photo', fileId, variant] as const,
  denominations: (currency: string) => ['gift-register', 'denominations', currency] as const,
};
