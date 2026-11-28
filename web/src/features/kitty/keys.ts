import type { CloseRule, KittyListState } from './types';

/**
 * Kitty query keys. They start with `finance`: a kitty-paid group expense,
 * a contribution recorded in an account or a settlement changes balances,
 * so every finance write refreshes the kitty views and a kitty write that
 * refreshes finance also refreshes accounts, groups and the dashboard
 * widget (same `mine` key as features/dashboard).
 */
export const kittyKeys = {
  all: ['finance', 'kitty'] as const,
  /** Same key as the dashboard widget's (features/dashboard/api useMyKitties). */
  mine: () => ['finance', 'kitty', 'mine'] as const,
  /** Same key as the Accounts page's "Held for others" (features/accounts/api). */
  held: () => ['finance', 'kitty', 'held'] as const,
  group: (groupId: string, state: KittyListState) =>
    ['finance', 'kitty', 'group', groupId, state] as const,
  kitty: (id: string) => ['finance', 'kitty', 'detail', id] as const,
  closePlan: (id: string, rule: CloseRule | '') =>
    ['finance', 'kitty', 'detail', id, 'close-plan', rule] as const,
  /** The group a kitty belongs to (members, role, currency); the group pages' own key. */
  groupDetail: (groupId: string) => ['finance', 'groups', 'group', groupId] as const,
  /** Montra's current rate for a pair (prefills a rate the person confirms). */
  rate: (from: string, to: string) => ['kitty', 'rate', from, to] as const,
  /** Denominations change only in Cash Drawer settings (kept outside `finance`). */
  denominations: (currency: string) => ['kitty', 'denominations', currency] as const,
};
