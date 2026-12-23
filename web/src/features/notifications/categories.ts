import type { IconName } from '@/shared/components/Icon';
import type { MessageKey } from '@/shared/i18n/types';
import type { NotificationChannel } from './types';

/**
 * Notification categories (the server's `notifications.category` values).
 * The server is the source of truth: a category it adds later is still
 * shown, with a generic label.
 */
export const NOTIFICATION_CATEGORIES = [
  'budget',
  'bill',
  'subscription',
  'recurring',
  'goal',
  'think_twice',
  'loans',
  'cards',
  'import',
  'receipt',
  'insight',
  'automation',
  'group',
  'settlement',
  'lend_borrow',
  'kitty',
  'gift_register',
  'ownership',
  'claims',
  'money_map',
  'investments',
  'forecast',
  'tax_saver',
  'insurance',
  'renewals',
  'health_check',
  'weekly_review',
  'year_in_review',
  'trip',
  'social',
  'community',
  'challenge',
  'security',
  'account',
  'export',
  'system',
] as const;

export type NotificationCategory = (typeof NOTIFICATION_CATEGORIES)[number];

export function isNotificationCategory(value: string): value is NotificationCategory {
  return (NOTIFICATION_CATEGORIES as readonly string[]).includes(value);
}

/**
 * Security and account notifications stay on in the app and by email
 * (the server reports them `locked`, and refuses to turn them off).
 */
export const ALWAYS_ON_CATEGORIES: ReadonlySet<string> = new Set(['security', 'account']);

interface CategoryInfo {
  label: MessageKey;
  description: MessageKey;
  icon: IconName;
}

export const categoryInfo: Readonly<Record<NotificationCategory, CategoryInfo>> = {
  budget: {
    label: 'notifications.category.budget',
    description: 'notifications.categoryHelp.budget',
    icon: 'pie-chart',
  },
  bill: {
    label: 'notifications.category.bill',
    description: 'notifications.categoryHelp.bill',
    icon: 'calendar',
  },
  subscription: {
    label: 'notifications.category.subscription',
    description: 'notifications.categoryHelp.subscription',
    icon: 'repeat',
  },
  recurring: {
    label: 'notifications.category.recurring',
    description: 'notifications.categoryHelp.recurring',
    icon: 'clock',
  },
  goal: {
    label: 'notifications.category.goal',
    description: 'notifications.categoryHelp.goal',
    icon: 'target',
  },
  think_twice: {
    label: 'notifications.category.think_twice',
    description: 'notifications.categoryHelp.think_twice',
    icon: 'shopping-bag',
  },
  loans: {
    label: 'notifications.category.loans',
    description: 'notifications.categoryHelp.loans',
    icon: 'landmark',
  },
  cards: {
    label: 'notifications.category.cards',
    description: 'notifications.categoryHelp.cards',
    icon: 'credit-card',
  },
  import: {
    label: 'notifications.category.import',
    description: 'notifications.categoryHelp.import',
    icon: 'upload',
  },
  receipt: {
    label: 'notifications.category.receipt',
    description: 'notifications.categoryHelp.receipt',
    icon: 'receipt',
  },
  insight: {
    label: 'notifications.category.insight',
    description: 'notifications.categoryHelp.insight',
    icon: 'trending-up',
  },
  automation: {
    label: 'notifications.category.automation',
    description: 'notifications.categoryHelp.automation',
    icon: 'sliders',
  },
  group: {
    label: 'notifications.category.group',
    description: 'notifications.categoryHelp.group',
    icon: 'users',
  },
  settlement: {
    label: 'notifications.category.settlement',
    description: 'notifications.categoryHelp.settlement',
    icon: 'handshake',
  },
  lend_borrow: {
    label: 'notifications.category.lend_borrow',
    description: 'notifications.categoryHelp.lend_borrow',
    icon: 'handshake',
  },
  kitty: {
    label: 'notifications.category.kitty',
    description: 'notifications.categoryHelp.kitty',
    icon: 'wallet',
  },
  gift_register: {
    label: 'notifications.category.gift_register',
    description: 'notifications.categoryHelp.gift_register',
    icon: 'gift',
  },
  ownership: {
    label: 'notifications.category.ownership',
    description: 'notifications.categoryHelp.ownership',
    icon: 'package',
  },
  claims: {
    label: 'notifications.category.claims',
    description: 'notifications.categoryHelp.claims',
    icon: 'receipt',
  },
  money_map: {
    label: 'notifications.category.money_map',
    description: 'notifications.categoryHelp.money_map',
    icon: 'book-open',
  },
  investments: {
    label: 'notifications.category.investments',
    description: 'notifications.categoryHelp.investments',
    icon: 'line-chart',
  },
  forecast: {
    label: 'notifications.category.forecast',
    description: 'notifications.categoryHelp.forecast',
    icon: 'calendar',
  },
  tax_saver: {
    label: 'notifications.category.tax_saver',
    description: 'notifications.categoryHelp.tax_saver',
    icon: 'shield-check',
  },
  insurance: {
    label: 'notifications.category.insurance',
    description: 'notifications.categoryHelp.insurance',
    icon: 'shield',
  },
  renewals: {
    label: 'notifications.category.renewals',
    description: 'notifications.categoryHelp.renewals',
    icon: 'file-text',
  },
  health_check: {
    label: 'notifications.category.health_check',
    description: 'notifications.categoryHelp.health_check',
    icon: 'scale',
  },
  weekly_review: {
    label: 'notifications.category.weekly_review',
    description: 'notifications.categoryHelp.weekly_review',
    icon: 'check-circle',
  },
  year_in_review: {
    label: 'notifications.category.year_in_review',
    description: 'notifications.categoryHelp.year_in_review',
    icon: 'history',
  },
  trip: {
    label: 'notifications.category.trip',
    description: 'notifications.categoryHelp.trip',
    icon: 'globe',
  },
  social: {
    label: 'notifications.category.social',
    description: 'notifications.categoryHelp.social',
    icon: 'user-plus',
  },
  community: {
    label: 'notifications.category.community',
    description: 'notifications.categoryHelp.community',
    icon: 'message-square',
  },
  challenge: {
    label: 'notifications.category.challenge',
    description: 'notifications.categoryHelp.challenge',
    icon: 'flag',
  },
  security: {
    label: 'notifications.category.security',
    description: 'notifications.categoryHelp.security',
    icon: 'shield',
  },
  account: {
    label: 'notifications.category.account',
    description: 'notifications.categoryHelp.account',
    icon: 'user',
  },
  export: {
    label: 'notifications.category.export',
    description: 'notifications.categoryHelp.export',
    icon: 'download',
  },
  system: {
    label: 'notifications.category.system',
    description: 'notifications.categoryHelp.system',
    icon: 'info',
  },
};

/** The category's name in the interface language (generic for unknown categories). */
export function categoryLabelKey(category: string): MessageKey {
  return isNotificationCategory(category)
    ? categoryInfo[category].label
    : 'notifications.category.other';
}

export function categoryIcon(category: string): IconName {
  return isNotificationCategory(category) ? categoryInfo[category].icon : 'bell';
}

/** Settings sections (categories grouped the way people think about them). */
export const categorySections: readonly {
  id: string;
  label: MessageKey;
  categories: readonly NotificationCategory[];
}[] = [
  {
    id: 'money',
    label: 'notifications.section.money',
    categories: [
      'budget',
      'bill',
      'subscription',
      'recurring',
      'goal',
      'think_twice',
      'loans',
      'cards',
      'ownership',
      'claims',
      'investments',
      'forecast',
      'tax_saver',
      'insurance',
      'renewals',
      'health_check',
      'weekly_review',
      'year_in_review',
      'import',
      'receipt',
      'insight',
      'automation',
    ],
  },
  {
    id: 'people',
    label: 'notifications.section.people',
    categories: [
      'group',
      'settlement',
      'kitty',
      'lend_borrow',
      'money_map',
      'trip',
      'social',
      'community',
      'challenge',
    ],
  },
  {
    id: 'account',
    label: 'notifications.section.account',
    categories: ['security', 'account', 'export', 'system'],
  },
];

export const CHANNELS: readonly NotificationChannel[] = ['in_app', 'email', 'web_push', 'push'];

export const channelLabel: Readonly<Record<NotificationChannel, MessageKey>> = {
  in_app: 'notifications.channel.in_app',
  email: 'notifications.channel.email',
  web_push: 'notifications.channel.web_push',
  push: 'notifications.channel.push',
};
