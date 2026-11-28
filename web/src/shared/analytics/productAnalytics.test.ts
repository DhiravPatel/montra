import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  type AnalyticsBatch,
  type AnalyticsTransport,
  BATCH_SIZE,
  FLUSH_DELAY_MS,
  MAX_QUEUE,
  RETRY_DELAY_MS,
  type SendOutcome,
  analyticsAppVersion,
  createProductAnalytics,
  isRouteTemplate,
} from './productAnalytics';

function fakeTransport(outcomes: SendOutcome[] = []) {
  const sent: { batch: AnalyticsBatch; keepalive: boolean }[] = [];
  const state = { online: true };
  const transport: AnalyticsTransport = {
    send: (batch, { keepalive }) => {
      sent.push({ batch, keepalive });
      return Promise.resolve(outcomes.shift() ?? 'sent');
    },
    isOnline: () => state.online,
  };
  return { transport, sent, state };
}

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe('product analytics module', () => {
  it('sends nothing while opted out, and turning it off drops what was queued', async () => {
    const { transport, sent } = fakeTransport();
    const analytics = createProductAnalytics(transport, '0.1.0');
    analytics.screenView('/dashboard');
    analytics.featureUsed('transaction_created');
    await analytics.flush();
    await vi.advanceTimersByTimeAsync(FLUSH_DELAY_MS * 2);
    expect(sent).toHaveLength(0);
    expect(analytics.pending()).toBe(0);

    analytics.setEnabled(true);
    analytics.screenView('/budgets/:budgetId');
    analytics.featureUsed('budget_created');
    expect(analytics.pending()).toBe(2);
    analytics.setEnabled(false);
    expect(analytics.pending()).toBe(0);
    await vi.advanceTimersByTimeAsync(FLUSH_DELAY_MS * 2);
    await analytics.flush();
    expect(sent).toHaveLength(0);
  });

  it('batches: 20 events go in one request, fewer wait 30 seconds', async () => {
    const { transport, sent } = fakeTransport();
    const analytics = createProductAnalytics(transport, '0.1.0');
    analytics.setEnabled(true);
    for (let i = 0; i < BATCH_SIZE - 1; i += 1) analytics.featureUsed('transaction_created');
    await vi.advanceTimersByTimeAsync(0);
    expect(sent).toHaveLength(0);
    analytics.featureUsed('goal_created');
    await vi.advanceTimersByTimeAsync(0);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.batch.events).toHaveLength(BATCH_SIZE);
    expect(sent[0]?.batch.app_version).toBe('0.1.0');

    analytics.onboardingStep('privacy', 'completed');
    analytics.errorShown('NETWORK_ERROR');
    await vi.advanceTimersByTimeAsync(FLUSH_DELAY_MS - 1);
    expect(sent).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(sent).toHaveLength(2);
    // Exactly the allowlisted fields: no IDs, amounts, text or timestamps.
    expect(sent[1]?.batch).toEqual({
      app_version: '0.1.0',
      events: [
        { name: 'onboarding_step', step: 'privacy', outcome: 'completed' },
        { name: 'error_shown', code: 'NETWORK_ERROR' },
      ],
    });
  });

  it('flushes on demand with keepalive (page hidden) and never retries then', async () => {
    const { transport, sent } = fakeTransport(['retry']);
    const analytics = createProductAnalytics(transport, '0.1.0');
    analytics.setEnabled(true);
    analytics.screenView('/goals');
    await analytics.flush({ keepalive: true });
    await vi.advanceTimersByTimeAsync(RETRY_DELAY_MS * 2);
    expect(sent).toEqual([{ batch: expect.any(Object) as AnalyticsBatch, keepalive: true }]);
  });

  it('retries a failed batch once, then drops it; 4xx answers are not retried', async () => {
    const { transport, sent } = fakeTransport(['retry', 'retry']);
    const analytics = createProductAnalytics(transport, '0.1.0');
    analytics.setEnabled(true);
    analytics.screenView('/goals');
    const done = analytics.flush();
    await vi.advanceTimersByTimeAsync(RETRY_DELAY_MS);
    await done;
    await vi.advanceTimersByTimeAsync(RETRY_DELAY_MS * 5);
    expect(sent).toHaveLength(2);

    const second = fakeTransport(['drop']);
    const other = createProductAnalytics(second.transport, '0.1.0');
    other.setEnabled(true);
    other.screenView('/goals');
    await other.flush();
    await vi.advanceTimersByTimeAsync(RETRY_DELAY_MS * 5);
    expect(second.sent).toHaveLength(1);
  });

  it('abandons the retry when the person opts out meanwhile', async () => {
    const { transport, sent } = fakeTransport(['retry']);
    const analytics = createProductAnalytics(transport, '0.1.0');
    analytics.setEnabled(true);
    analytics.screenView('/goals');
    const done = analytics.flush();
    await vi.advanceTimersByTimeAsync(0);
    analytics.setEnabled(false);
    await vi.advanceTimersByTimeAsync(RETRY_DELAY_MS);
    await done;
    expect(sent).toHaveLength(1);
  });

  it('sends nothing offline and keeps a bounded queue for later', async () => {
    const { transport, sent, state } = fakeTransport();
    const analytics = createProductAnalytics(transport, '0.1.0');
    analytics.setEnabled(true);
    state.online = false;
    for (let i = 0; i < MAX_QUEUE + 10; i += 1) analytics.featureUsed('transaction_created');
    await vi.advanceTimersByTimeAsync(FLUSH_DELAY_MS);
    expect(sent).toHaveLength(0);
    expect(analytics.pending()).toBe(MAX_QUEUE);
    state.online = true;
    await analytics.flush();
    expect(sent).toHaveLength(1);
    expect(sent[0]?.batch.events).toHaveLength(MAX_QUEUE);
  });

  it('skips non-templates, repeated screens and searches within a minute', () => {
    let clock = 0;
    const { transport } = fakeTransport();
    const analytics = createProductAnalytics(transport, '0.1.0', () => clock);
    analytics.setEnabled(true);
    analytics.screenView('/budgets/123');
    analytics.screenView('/people/a@b.co');
    analytics.screenView('/search?q=rent');
    expect(analytics.pending()).toBe(0);
    analytics.screenView('/budgets/:budgetId');
    analytics.screenView('/budgets/:budgetId');
    expect(analytics.pending()).toBe(1);
    analytics.featureUsed('search_used');
    clock = 59_000;
    analytics.featureUsed('search_used');
    expect(analytics.pending()).toBe(2);
    clock = 61_000;
    analytics.featureUsed('search_used');
    expect(analytics.pending()).toBe(3);
  });

  it('sends nothing when the app version is not MAJOR.MINOR.PATCH', async () => {
    const { transport, sent } = fakeTransport();
    const analytics = createProductAnalytics(transport, 'dev-build');
    analytics.setEnabled(true);
    analytics.screenView('/goals');
    await analytics.flush();
    expect(sent).toHaveLength(0);
    expect(analyticsAppVersion('1.4.0+12')).toBe('1.4.0');
    expect(analyticsAppVersion('1.4')).toBeNull();
  });

  it('accepts route templates only', () => {
    for (const ok of ['/', '/dashboard', '/groups/:groupId/expenses/:expenseId/edit']) {
      expect(isRouteTemplate(ok)).toBe(true);
    }
    for (const bad of ['', 'dashboard', '/dashboard/', '/a/1', '/x?y=1', '/x#y', '/A', '/a b']) {
      expect(isRouteTemplate(bad)).toBe(false);
    }
  });
});
