import type { Middleware } from 'openapi-fetch';
import type { paths } from '@/shared/api/schema';
import type { FeatureKey, ProductAnalytics } from './productAnalytics';

type Method = 'GET' | 'POST' | 'PATCH';

/**
 * Which successful API operations count as using a feature (method and
 * contract path template). The mobile client uses the same table. Paths are
 * checked against the generated contract at compile time.
 */
export const FEATURE_OPERATIONS: readonly (readonly [Method, keyof paths, FeatureKey])[] = [
  ['POST', '/accounts', 'account_created'],
  ['POST', '/transactions', 'transaction_created'],
  ['POST', '/transactions/transfers', 'transfer_created'],
  ['POST', '/budgets', 'budget_created'],
  ['POST', '/goals', 'goal_created'],
  ['POST', '/bills', 'bill_created'],
  ['POST', '/recurring-rules', 'recurring_created'],
  ['POST', '/subscriptions', 'subscription_created'],
  ['POST', '/receipts', 'receipt_uploaded'],
  ['POST', '/imports', 'import_started'],
  ['POST', '/accounts/{id}/reconciliations', 'reconciliation_started'],
  ['POST', '/reports', 'report_requested'],
  ['POST', '/me/export', 'data_export_requested'],
  ['GET', '/search', 'search_used'],
  ['POST', '/saved-filters', 'saved_filter_created'],
  ['PATCH', '/dashboard/widgets', 'dashboard_layout_saved'],
  ['POST', '/groups', 'group_created'],
  ['POST', '/groups/{id}/expenses', 'group_expense_created'],
  ['POST', '/groups/{id}/settlements', 'settlement_recorded'],
  ['POST', '/friend-requests', 'friend_request_sent'],
  ['POST', '/communities/{id}/posts', 'community_post_created'],
  ['POST', '/challenges/{id}/join', 'challenge_joined'],
  ['POST', '/support/requests', 'support_request_sent'],
  ['POST', '/insights/{id}/feedback', 'insight_feedback_sent'],
];

const byOperation: ReadonlyMap<string, FeatureKey> = new Map(
  FEATURE_OPERATIONS.map(([method, path, key]) => [`${method} ${path}`, key]),
);

/** The feature a request to `schemaPath` represents, if any. */
export function featureFor(method: string, schemaPath: string): FeatureKey | undefined {
  return byOperation.get(`${method.toUpperCase()} ${schemaPath}`);
}

/**
 * openapi-fetch middleware: reports `feature_used` for successful requests
 * in the table, by the operation's contract path (never the concrete URL).
 */
export function featureUsageMiddleware(analytics: () => ProductAnalytics): Middleware {
  return {
    onResponse({ request, response, schemaPath }) {
      if (!response.ok) return undefined;
      const feature = featureFor(request.method, schemaPath);
      if (feature) analytics().featureUsed(feature);
      return undefined;
    },
  };
}
