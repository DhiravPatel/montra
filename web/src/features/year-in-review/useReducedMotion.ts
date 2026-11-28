import { useSyncExternalStore } from 'react';
import { usePreferences } from '@/shared/finance/reference';

const QUERY = '(prefers-reduced-motion: reduce)';

function subscribe(onChange: () => void): () => void {
  const media = window.matchMedia(QUERY);
  media.addEventListener('change', onChange);
  return () => {
    media.removeEventListener('change', onChange);
  };
}

function deviceReducesMotion(): boolean {
  return (
    window.matchMedia(QUERY).matches ||
    document.documentElement.getAttribute('data-motion') === 'reduce'
  );
}

/**
 * Either reduced-motion switch: the device setting (followed while the
 * page is open) or the account's own "Reduce motion" display preference.
 */
export function useReducedMotion(): boolean {
  const preferences = usePreferences();
  const device = useSyncExternalStore(subscribe, deviceReducesMotion, () => false);
  return device || preferences.data?.reduced_motion === true;
}
