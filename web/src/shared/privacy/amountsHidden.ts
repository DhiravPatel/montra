import { readPreference, writePreference } from '@/shared/utils/preferences';

/**
 * "Hide amounts": a per-device privacy screen for using Montra in public.
 * It changes only what this browser shows (every formatted money value,
 * through formatMoney); forms still show what is typed, and nothing is
 * sent to the server. Kept in localStorage so it survives a reload, and
 * followed across tabs.
 */
const STORED = '1';

let hidden = readPreference('hideAmounts') === STORED;
const listeners = new Set<() => void>();

function emit() {
  for (const listener of listeners) listener();
}

/** Whether amounts are hidden on this device right now. */
export function amountsHidden(): boolean {
  return hidden;
}

export function setAmountsHidden(next: boolean): void {
  if (next === hidden) return;
  hidden = next;
  writePreference('hideAmounts', next ? STORED : null);
  emit();
}

/** For useSyncExternalStore; also follows changes made in other tabs. */
export function subscribeAmountsHidden(listener: () => void): () => void {
  listeners.add(listener);
  const onStorage = () => {
    const stored = readPreference('hideAmounts') === STORED;
    if (stored !== hidden) {
      hidden = stored;
      emit();
    }
  };
  window.addEventListener('storage', onStorage);
  return () => {
    listeners.delete(listener);
    window.removeEventListener('storage', onStorage);
  };
}

/** What a hidden amount shows in place of its digits (never its length). */
export const HIDDEN_DIGITS = '••••';
