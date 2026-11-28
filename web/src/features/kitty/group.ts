import { groupExpenseNewPath, withQuery } from '@/shared/config/paths';
import type { GroupDetail, KittyDetail } from './types';

/** Group admins (owner or admin). */
export function isGroupAdmin(group: GroupDetail): boolean {
  return group.my_role === 'owner' || group.my_role === 'admin';
}

/** Who may start a kitty: admins, or any member when the group allows member invites. */
export function canStartKitty(group: GroupDetail): boolean {
  if (group.status !== 'active') return false;
  return isGroupAdmin(group) || (group.my_role === 'member' && group.allow_member_invites);
}

/** Where "Add expense" goes: the group expense form with "Paid by: Kitty" chosen. */
export function kittyExpenseLink(kitty: KittyDetail): string {
  return withQuery(groupExpenseNewPath(kitty.group_id), { kitty: kitty.id });
}
