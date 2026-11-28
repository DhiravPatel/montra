import type { IouTab, ItemTab, PersonQuery } from './types';

/**
 * Lend & Borrow query keys. They start with `finance` (a lending transfer
 * changes account balances, and the dashboard widget reads the same summary
 * key), so any finance write refreshes them and a Lend & Borrow write that
 * records a transfer refreshes accounts and analytics too.
 */
export const lendBorrowKeys = {
  all: ['finance', 'lend-borrow'] as const,
  /** Same key as the dashboard widget's (features/dashboard/widgets/LendBorrowWidget). */
  summary: () => ['finance', 'lend-borrow', 'summary'] as const,
  ious: (tab: IouTab, person: PersonQuery = {}) =>
    ['finance', 'lend-borrow', 'ious', tab, person] as const,
  iou: (id: string) => ['finance', 'lend-borrow', 'iou', id] as const,
  items: (tab: ItemTab, person: PersonQuery = {}) =>
    ['finance', 'lend-borrow', 'items', tab, person] as const,
  item: (id: string) => ['finance', 'lend-borrow', 'item', id] as const,
  person: (person: PersonQuery) => ['finance', 'lend-borrow', 'person', person] as const,
  /** Transactions that could be linked (any finance write may change them). */
  linkCandidates: (iouId: string, repaymentId: string) =>
    ['finance', 'lend-borrow', 'link-candidates', iouId, repaymentId] as const,
  /** Things I Own items owned now (the lending picker); Things I Own writes refresh it too. */
  ownedItems: () => ['finance', 'things-i-own', 'lend-picker'] as const,
  /** Friends and photos do not change with finance writes (kept outside `finance`). */
  friends: () => ['lend-borrow', 'friends'] as const,
  photo: (fileId: string, variant: string) => ['lend-borrow', 'photo', fileId, variant] as const,
};
