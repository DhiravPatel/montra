import type { components } from '@/shared/api/schema';

/**
 * First-party, privacy-minimal product analytics (PA-001).
 *
 * The one module that sends `POST /analytics/events`. It only ever holds
 * events from the closed allowlist in the contract: a route template
 * (`/budgets/:budgetId`, never an ID or query string), a feature key, an
 * onboarding step and outcome, or an error code. No user ID, amounts,
 * merchants, names, free text or timestamps exist in this module.
 *
 * - Off unless enabled: the signed-in person's `analytics_opt_in`
 *   preference (the same setting as the `product_analytics` consent).
 *   Disabling drops everything queued and abandons a send in progress.
 * - Batches of up to 20 events, sent 30 s after the first queued event or
 *   when 20 are queued, and when the page is hidden (keepalive fetch).
 * - Nothing is sent offline (the small queue waits for the connection).
 * - At most one retry, on a network failure or 5xx; 4xx (including 429)
 *   drops the batch. Callers never wait and never see an error.
 */

export type AnalyticsEvent = components['schemas']['AnalyticsEventInput'];
export type FeatureKey = NonNullable<AnalyticsEvent['feature']>;
export type OnboardingStepId = NonNullable<AnalyticsEvent['step']>;
export type OnboardingOutcome = NonNullable<AnalyticsEvent['outcome']>;
export type AnalyticsErrorCode = NonNullable<AnalyticsEvent['code']>;
export type AnalyticsBatch = components['schemas']['AnalyticsBatchInput'];

/** What a send attempt concluded: sent, worth one retry, or to be dropped. */
export type SendOutcome = 'sent' | 'retry' | 'drop';

export interface AnalyticsTransport {
  send(batch: AnalyticsBatch, options: { keepalive: boolean }): Promise<SendOutcome>;
  isOnline(): boolean;
}

export const BATCH_SIZE = 20;
export const MAX_QUEUE = 50;
export const FLUSH_DELAY_MS = 30_000;
export const RETRY_DELAY_MS = 3_000;
export const SEARCH_DEDUPE_MS = 60_000;

const STATIC_SEGMENT = /^[a-z]+(-[a-z]+)*$/;
const PARAM_SEGMENT = /^:[a-zA-Z]{1,40}$/;
const VERSION = /^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,4}$/;

/**
 * Whether `route` is a route template the API accepts: `/`, or up to 8
 * segments that are lowercase words with hyphens (at most 32 characters)
 * or `:param` placeholders. Mirrors the server's check.
 */
export function isRouteTemplate(route: string): boolean {
  if (route === '/') return true;
  if (route.length > 120 || !route.startsWith('/') || route.endsWith('/')) return false;
  const segments = route.slice(1).split('/');
  if (segments.length > 8) return false;
  return segments.every(
    (segment) =>
      PARAM_SEGMENT.test(segment) || (segment.length <= 32 && STATIC_SEGMENT.test(segment)),
  );
}

/** `1.4.0+12` → `1.4.0`; null when the version is not MAJOR.MINOR.PATCH. */
export function analyticsAppVersion(version: string): string | null {
  const plain = version.split('+')[0]?.trim() ?? '';
  return VERSION.test(plain) ? plain : null;
}

export interface ProductAnalytics {
  /** Turns sending on or off. Off clears the queue at once. */
  setEnabled(enabled: boolean): void;
  isEnabled(): boolean;
  screenView(routeTemplate: string): void;
  featureUsed(feature: FeatureKey): void;
  onboardingStep(step: OnboardingStepId, outcome: OnboardingOutcome): void;
  errorShown(code: AnalyticsErrorCode): void;
  /** Sends what is queued now (page hidden, back online). */
  flush(options?: { keepalive?: boolean }): Promise<void>;
  /** Events waiting to be sent (tests and diagnostics). */
  pending(): number;
}

export function createProductAnalytics(
  transport: AnalyticsTransport,
  clientVersion: string,
  now: () => number = Date.now,
): ProductAnalytics {
  const appVersion = analyticsAppVersion(clientVersion);
  let enabled = false;
  // Bumped on every disable, so a send or retry started before it is abandoned.
  let generation = 0;
  let queue: AnalyticsEvent[] = [];
  let timer: ReturnType<typeof setTimeout> | null = null;
  let lastScreen: string | null = null;
  let lastSearch = Number.NEGATIVE_INFINITY;

  const clearTimer = () => {
    if (timer !== null) clearTimeout(timer);
    timer = null;
  };

  const flush = async (options: { keepalive?: boolean } = {}): Promise<void> => {
    clearTimer();
    if (!enabled || queue.length === 0 || appVersion === null) return;
    if (!transport.isOnline()) return; // kept for a later flush
    const events = queue.slice(0, MAX_QUEUE);
    queue = queue.slice(events.length);
    const batch: AnalyticsBatch = { app_version: appVersion, events };
    const started = generation;
    const keepalive = options.keepalive ?? false;
    const attempt = async (): Promise<SendOutcome> => {
      try {
        return await transport.send(batch, { keepalive });
      } catch {
        return 'retry';
      }
    };
    const outcome = await attempt();
    // One retry at most, and never after the page is hidden or sending was turned off.
    if (outcome !== 'retry' || keepalive) return;
    await new Promise((resolve) => setTimeout(resolve, RETRY_DELAY_MS));
    // Every disable bumps the generation, so this also stops after an opt-out.
    if (started !== generation || !transport.isOnline()) return;
    await attempt();
  };

  const schedule = () => {
    if (queue.length >= BATCH_SIZE) {
      void flush();
    } else {
      timer ??= setTimeout(() => {
        timer = null;
        void flush();
      }, FLUSH_DELAY_MS);
    }
  };

  const enqueue = (event: AnalyticsEvent) => {
    if (!enabled || appVersion === null) return;
    queue.push(event);
    if (queue.length > MAX_QUEUE) queue = queue.slice(queue.length - MAX_QUEUE);
    schedule();
  };

  return {
    setEnabled(next) {
      if (next === enabled) return;
      enabled = next;
      if (!next) {
        generation += 1;
        queue = [];
        lastScreen = null;
        clearTimer();
      }
    },
    isEnabled: () => enabled,
    screenView(routeTemplate) {
      if (!enabled || !isRouteTemplate(routeTemplate) || routeTemplate === lastScreen) return;
      lastScreen = routeTemplate;
      enqueue({ name: 'screen_view', route: routeTemplate });
    },
    featureUsed(feature) {
      if (feature === 'search_used') {
        const at = now();
        if (at - lastSearch < SEARCH_DEDUPE_MS) return;
        if (enabled) lastSearch = at;
      }
      enqueue({ name: 'feature_used', feature });
    },
    onboardingStep(step, outcome) {
      enqueue({ name: 'onboarding_step', step, outcome });
    },
    errorShown(code) {
      enqueue({ name: 'error_shown', code });
    },
    flush,
    pending: () => queue.length,
  };
}
