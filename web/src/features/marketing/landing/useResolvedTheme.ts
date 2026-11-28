import { useSyncExternalStore } from 'react';
import { useTheme } from '@/shared/theme/ThemeContext';

const DARK_QUERY = '(prefers-color-scheme: dark)';

function subscribe(onChange: () => void) {
  const query = window.matchMedia(DARK_QUERY);
  query.addEventListener('change', onChange);
  return () => {
    query.removeEventListener('change', onChange);
  };
}

function systemPrefersDark(): boolean {
  return window.matchMedia(DARK_QUERY).matches;
}

/** The theme actually showing: the saved choice, or the system setting. */
export function useResolvedTheme(): 'light' | 'dark' {
  const { preference } = useTheme();
  const systemDark = useSyncExternalStore(subscribe, systemPrefersDark, () => false);
  if (preference === 'system') return systemDark ? 'dark' : 'light';
  return preference;
}
