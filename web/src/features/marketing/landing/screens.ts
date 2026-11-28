import type { MessageKey } from '@/shared/i18n/types';

/**
 * Real screenshots of the Android app (demo data), captured into
 * public/landing/app/ at 390 x 870 px. Light and dark variants exist for
 * every screen; only Home has Hindi captures. The page says so in a
 * caption, and every image carries alt text describing the screen.
 */
export type ScreenId =
  | 'home'
  | 'transactions'
  | 'budget'
  | 'planning'
  | 'group'
  | 'goals'
  | 'insights'
  | 'insightDetail'
  | 'addExpense';

export const SCREEN_WIDTH = 390;
export const SCREEN_HEIGHT = 870;

const files: Readonly<Record<ScreenId, string>> = {
  home: 'home',
  transactions: 'transactions',
  budget: 'budget',
  planning: 'calendar',
  group: 'group-balances',
  goals: 'goals',
  insights: 'insights-list',
  insightDetail: 'insight',
  addExpense: 'add-expense',
};

export const screenAlt: Readonly<Record<ScreenId, MessageKey>> = {
  home: 'landing.screens.home',
  transactions: 'landing.screens.transactions',
  budget: 'landing.screens.budget',
  planning: 'landing.screens.planning',
  group: 'landing.screens.group',
  goals: 'landing.screens.goals',
  insights: 'landing.screens.insights',
  insightDetail: 'landing.screens.insightDetail',
  addExpense: 'landing.screens.addExpense',
};

/** The file for a screen in a theme and language (Hindi only for Home). */
export function screenSrc(id: ScreenId, theme: 'light' | 'dark', lang: string): string {
  const suffix = id === 'home' && lang === 'hi' ? `${theme}-hi` : theme;
  return `/landing/app/${files[id]}-${suffix}.png`;
}
