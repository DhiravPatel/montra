import type { ParticipantRow } from './splitForm';
import type { SplitPreset, SplitPresetInput } from './types';

/** The split methods a preset can save. */
export type PresetMethod = SplitPresetInput['split_method'];

export function isPresetMethod(method: string): method is PresetMethod {
  return method === 'percentage' || method === 'shares';
}

/**
 * The form's participants with a preset applied: the people in it are
 * included with their values, everyone else is left out. People who left
 * the group have no row and are skipped (the API marks such a percentage
 * preset unusable, so its values never stop adding up silently).
 */
export function applyPreset(
  preset: Pick<SplitPreset, 'members'>,
  rows: readonly ParticipantRow[],
): ParticipantRow[] {
  const values = new Map(
    preset.members
      .filter((member) => member.active)
      .map((member) => [member.user_id, member.value]),
  );
  return rows.map((row) => {
    const value = values.get(row.userId);
    return value === undefined
      ? { ...row, included: false, value: '' }
      : { ...row, included: true, value };
  });
}

/** The members of a new preset from the form: the included people with a value, in order. */
export function presetMembers(rows: readonly ParticipantRow[]): SplitPresetInput['members'] {
  return rows
    .filter((row) => row.included && row.value.trim() !== '')
    .map((row) => ({ user_id: row.userId, value: row.value.trim() }));
}
