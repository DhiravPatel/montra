import type { SplitwiseBatch } from './types';

/** Splitwise name → chosen member ('' while unmapped). */
export type Choices = Readonly<Record<string, string>>;

export function initialChoices(batch: SplitwiseBatch): Choices {
  return Object.fromEntries(batch.members.map((member) => [member.name, member.user_id ?? '']));
}

/** Only what changed (an empty string clears a mapping on the server). */
export function changedChoices(batch: SplitwiseBatch, choices: Choices): Record<string, string> {
  const changes: Record<string, string> = {};
  for (const member of batch.members) {
    const chosen = choices[member.name] ?? '';
    if (chosen !== (member.user_id ?? '')) changes[member.name] = chosen;
  }
  return changes;
}

/** Names that would stand for the same member as an earlier name. */
export function duplicateChoices(batch: SplitwiseBatch, choices: Choices): Map<string, string> {
  const firstFor = new Map<string, string>();
  const duplicates = new Map<string, string>();
  for (const member of batch.members) {
    const chosen = choices[member.name] ?? '';
    if (!chosen) continue;
    const first = firstFor.get(chosen);
    if (first === undefined) firstFor.set(chosen, member.name);
    else duplicates.set(member.name, first);
  }
  return duplicates;
}
