import { featureUsageMiddleware } from '@/shared/analytics/featureUsage';
import { productAnalytics } from '@/shared/analytics/instance';
import { sessionRecoveryMiddleware } from './session-recovery';
import { createMontraClient, type MontraClient } from './transport';

/**
 * The typed Montra API client (types generated from the OpenAPI contract
 * with `pnpm gen:api`). Every request carries `X-Montra-Client: web`,
 * `X-Client-Version`, cookies, and `X-CSRF-Token` on unsafe methods, and
 * recovers expired sessions transparently. Use with apiData()/apiEnvelope().
 * Successful operations listed in shared/analytics/featureUsage count as
 * feature use for product analytics (only while the person has opted in).
 */
export const api: MontraClient = createMontraClient(
  sessionRecoveryMiddleware,
  featureUsageMiddleware(() => productAnalytics),
);
