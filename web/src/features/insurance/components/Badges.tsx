import { StatusBadge } from '@/shared/components/StatusBadge';
import { useT } from '@/shared/i18n/I18nContext';
import { claimStatusLook, dueStateLook, policyStatusLook } from '../labels';
import type { ClaimStatus, DueState, PolicyStatus } from '../types';

/** A policy's status: icon and words, never colour alone ("lapsed (as recorded)"). */
export function PolicyStatusBadge({ status }: { status: PolicyStatus }) {
  const t = useT();
  const look = policyStatusLook[status];
  return (
    <StatusBadge tone={look.tone} icon={look.icon}>
      {t(look.label)}
    </StatusBadge>
  );
}

/** A premium due row's state. */
export function DueStateBadge({ state }: { state: DueState }) {
  const t = useT();
  const look = dueStateLook[state];
  return (
    <StatusBadge tone={look.tone} icon={look.icon}>
      {t(look.label)}
    </StatusBadge>
  );
}

/** A claim's status. */
export function ClaimStatusBadge({ status }: { status: ClaimStatus }) {
  const t = useT();
  const look = claimStatusLook[status];
  return (
    <StatusBadge tone={look.tone} icon={look.icon}>
      {t(look.label)}
    </StatusBadge>
  );
}
