import { waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { installAnalyticsFlush, productAnalytics, reportScreen } from '@/shared/analytics/instance';
import { observeScreenViews } from '@/shared/analytics/routeTemplate';
import { appConfig } from '@/shared/config/env';
import { makePreferences } from '@/tests/financeFixtures';
import { makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { findPageHeading, renderRoute } from '@/tests/render';

const user = () => makeUser({ onboarding_completed: true });

/** Renders a signed-in page with screen views wired as App.tsx wires them. */
async function open(path: string) {
  const view = renderRoute(path, { user: user() });
  const stopViews = observeScreenViews(view.router, reportScreen);
  const stopFlush = installAnalyticsFlush();
  await findPageHeading(/guides/i);
  return {
    ...view,
    stop: () => {
      stopViews();
      stopFlush();
    },
  };
}

function hidePage() {
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'hidden' });
  document.dispatchEvent(new Event('visibilitychange'));
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' });
}

afterEach(() => {
  productAnalytics.setEnabled(false);
});

describe('product analytics in the app (PA-001)', () => {
  it('sends nothing while the person has not opted in', async () => {
    const view = await open('/help/guides');
    await view.router.navigate('/help/guides/two-step');
    await findPageHeading(/two-step/i);
    hidePage();
    await productAnalytics.flush();
    expect(productAnalytics.isEnabled()).toBe(false);
    expect(testBackend.analyticsBatches).toEqual([]);
    view.stop();
  });

  it('opted in, sends route templates from the router when the page is hidden', async () => {
    testBackend.preferences = makePreferences({ analytics_opt_in: true });
    const view = await open('/help/guides');
    await waitFor(() => {
      expect(productAnalytics.isEnabled()).toBe(true);
    });
    await view.router.navigate('/help/guides/two-step#codes');
    await findPageHeading(/two-step/i);
    hidePage();
    await waitFor(() => {
      expect(testBackend.analyticsBatches).toHaveLength(1);
    });
    expect(testBackend.analyticsBatches[0]).toEqual({
      app_version: appConfig.clientVersion.split('+')[0],
      events: [
        { name: 'screen_view', route: '/help/guides' },
        { name: 'screen_view', route: '/help/guides/:guideId' },
      ],
    });
    // Signing out (leaving the signed-in routes) turns it off.
    view.unmount();
    expect(productAnalytics.isEnabled()).toBe(false);
    view.stop();
  });
});
