import { rawApi } from '@/shared/api/transport';
import { appConfig } from '@/shared/config/env';
import {
  type AnalyticsTransport,
  type ProductAnalytics,
  type SendOutcome,
  createProductAnalytics,
} from './productAnalytics';

/**
 * Sends a batch with the plain API client (no session recovery: an expired
 * session simply drops the batch). The answer is 204 whether or not the
 * server counted it, so nothing here learns the server-side setting.
 */
export const apiTransport: AnalyticsTransport = {
  async send(batch, { keepalive }): Promise<SendOutcome> {
    const { response } = await rawApi.POST('/analytics/events', { body: batch, keepalive });
    if (response.ok) return 'sent';
    return response.status >= 500 ? 'retry' : 'drop';
  },
  isOnline: () => typeof navigator === 'undefined' || navigator.onLine,
};

/** The app's product analytics (off until the signed-in person has opted in). */
export const productAnalytics: ProductAnalytics = createProductAnalytics(
  apiTransport,
  appConfig.clientVersion,
);

let currentScreen: string | null = null;

/** Records the screen now shown (a route template) and reports it. */
export function reportScreen(template: string): void {
  currentScreen = template;
  productAnalytics.screenView(template);
}

/**
 * Applies the signed-in person's opt-in. Turning it on also reports the
 * screen already open; turning it off stops sending at once.
 */
export function setAnalyticsOptIn(optedIn: boolean): void {
  const was = productAnalytics.isEnabled();
  productAnalytics.setEnabled(optedIn);
  if (optedIn && !was && currentScreen) productAnalytics.screenView(currentScreen);
}

let listening = false;

/** Flushes when the page is hidden or closed and when the connection returns. */
export function installAnalyticsFlush(target: ProductAnalytics = productAnalytics): () => void {
  if (listening || typeof window === 'undefined') return () => undefined;
  listening = true;
  const hidden = () => {
    if (document.visibilityState === 'hidden') void target.flush({ keepalive: true });
  };
  const pageHide = () => void target.flush({ keepalive: true });
  const online = () => void target.flush();
  document.addEventListener('visibilitychange', hidden);
  window.addEventListener('pagehide', pageHide);
  window.addEventListener('online', online);
  return () => {
    listening = false;
    document.removeEventListener('visibilitychange', hidden);
    window.removeEventListener('pagehide', pageHide);
    window.removeEventListener('online', online);
  };
}
