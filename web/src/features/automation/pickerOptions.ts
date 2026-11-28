import type { SelectGroup, SelectOption } from '@/shared/components/Select';

/** A select that keeps a saved choice the list no longer offers (it shows the saved name). */
export function withSaved(
  options: readonly SelectOption[],
  value: string,
  savedName: string,
  missing: string,
): SelectOption[] {
  if (!value || options.some((option) => option.value === value)) return [...options];
  return [{ value, label: savedName || missing }, ...options];
}

export function inGroups(groups: readonly SelectGroup[], value: string): boolean {
  return groups.some((group) => group.options.some((option) => option.value === value));
}
