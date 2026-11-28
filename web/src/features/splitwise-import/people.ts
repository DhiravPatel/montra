import type { Translate } from '@/shared/i18n/types';
import type { GroupDetail, SplitwiseBatch } from './types';

/** Current members who can stand for a Splitwise name. */
export function activeMembers(group: GroupDetail) {
  return group.members.filter((member) => member.status === 'active');
}

/**
 * A member's name from the group's list (current and former members), "You"
 * for the signed-in person, or "Someone" when the list doesn't have them.
 */
export function personName(
  group: GroupDetail,
  userId: string | undefined,
  myId: string,
  t: Translate,
): string {
  if (!userId) return t('splitwise.someone');
  if (userId === myId) return t('splitwise.you');
  return (
    group.members.find((member) => member.user_id === userId)?.display_name ??
    t('splitwise.someone')
  );
}

/** Owners and admins import, undo and discard (the API re-checks). */
export function isGroupAdmin(group: Pick<GroupDetail, 'my_role'>): boolean {
  return group.my_role === 'owner' || group.my_role === 'admin';
}

/** How many records confirming would add. */
export function recordCount(batch: SplitwiseBatch): number {
  const { preview } = batch;
  return preview.expenses + preview.net_expenses + preview.payments;
}
