import type { Message } from '../../types';

/** English `adminProductAnalytics` messages (source of truth for their keys). */
const messages = {
  // Product analytics staff view (PA-001, platform admins)
  'adminProductAnalytics.title': 'Product analytics',
  'adminProductAnalytics.description':
    'Daily counts of screens, features, onboarding steps and error codes from people who opted in.',
  'adminProductAnalytics.privacy.title': 'Aggregate counts only',
  'adminProductAnalytics.privacy.body':
    'Counts come only from people who turned on anonymous usage counts. They are stored as daily totals with no link to anyone. Buckets with fewer than {threshold} events are hidden so no one can be singled out.',
  'adminProductAnalytics.loading': 'Loading product analytics…',
  'adminProductAnalytics.error': 'We couldn’t load product analytics',
  'adminProductAnalytics.forbidden.title': 'This page is for Montra admins',
  'adminProductAnalytics.forbidden.body': 'Your account doesn’t have admin access.',
  'adminProductAnalytics.windowLegend': 'Period',
  'adminProductAnalytics.lastDays': { one: 'Last {count} day', other: 'Last {count} days' },
  'adminProductAnalytics.eventFilter': 'Event',
  'adminProductAnalytics.allEvents': 'All events',
  'adminProductAnalytics.split': 'Split by device type and app version',
  'adminProductAnalytics.splitHelp': 'Smaller buckets, so more of them are hidden.',
  'adminProductAnalytics.event.screen_view': 'Screen viewed',
  'adminProductAnalytics.event.feature_used': 'Feature used',
  'adminProductAnalytics.event.onboarding_step': 'Onboarding step',
  'adminProductAnalytics.event.error_shown': 'Error shown',
  'adminProductAnalytics.table.caption': 'Daily counts per event and detail, newest day first',
  'adminProductAnalytics.table.day': 'Day (UTC)',
  'adminProductAnalytics.table.event': 'Event',
  'adminProductAnalytics.table.dimension': 'Detail',
  'adminProductAnalytics.table.client': 'Device type',
  'adminProductAnalytics.table.version': 'App version',
  'adminProductAnalytics.table.count': 'Count',
  'adminProductAnalytics.range': '{from} to {to} (UTC)',
  'adminProductAnalytics.noneSuppressed': 'No buckets were hidden.',
  'adminProductAnalytics.suppressed': {
    one: '{count} bucket with fewer than {threshold} events is hidden.',
    other: '{count} buckets with fewer than {threshold} events are hidden.',
  },
  'adminProductAnalytics.truncated':
    'Only the first 5,000 buckets are shown. Choose a shorter period or one event.',
  'adminProductAnalytics.empty': 'No bucket has {threshold} or more events in this period.',
} as const satisfies Record<string, Message>;

export default messages;
