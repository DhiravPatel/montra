import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, describe, expect, it } from 'vitest';
import type { ProductAnalyticsReport } from '@/features/admin/types';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const admin = () => makeUser({ onboarding_completed: true, platform_role: 'admin' });

function makeReport(overrides: Partial<ProductAnalyticsReport> = {}): ProductAnalyticsReport {
  return {
    window_days: 30,
    from: '2026-10-15',
    to: '2026-11-13',
    threshold: 10,
    suppressed_buckets: 3,
    truncated: false,
    rows: [
      { day: '2026-11-13', event: 'screen_view', dimension: '/budgets/:budgetId', count: 42 },
      { day: '2026-11-13', event: 'feature_used', dimension: 'transaction_created', count: 1250 },
      { day: '2026-11-12', event: 'onboarding_step', dimension: 'privacy:completed', count: 11 },
    ],
    ...overrides,
  };
}

function serveReport(
  build: (query: URLSearchParams) => ProductAnalyticsReport = () => makeReport(),
) {
  const queries: string[] = [];
  server.use(
    http.get(`${API}/admin/product-analytics`, ({ request }) => {
      const query = new URL(request.url).searchParams;
      queries.push(query.toString());
      return HttpResponse.json(envelope(build(query)));
    }),
  );
  return queries;
}

beforeAll(async () => {
  await import('./AdminProductAnalyticsPage');
});

describe('AdminProductAnalyticsPage', () => {
  it('shows daily counts per event and detail, and how many small buckets were hidden', async () => {
    const queries = serveReport();
    renderRoute('/staff/product-analytics', { user: admin() });
    await findPageHeading('Product analytics');
    expect(screen.getByText(/Buckets with fewer than 10 events are hidden/)).toBeVisible();
    const table = await screen.findByRole('table', {
      name: 'Daily counts per event and detail, newest day first',
    });
    const rows = within(table).getAllByRole('row');
    expect(rows[1]).toHaveTextContent('2026-11-13Screen viewed/budgets/:budgetId42');
    expect(rows[2]).toHaveTextContent('Feature usedtransaction_created1,250');
    expect(rows[3]).toHaveTextContent('Onboarding stepprivacy:completed11');
    expect(screen.getByText(/3 buckets with fewer than 10 events are hidden\./)).toBeVisible();
    expect(queries).toEqual(['days=30']);
  });

  it('filters by period and event, and splits by device type and app version', async () => {
    const queries = serveReport((query) =>
      query.get('split') === 'true'
        ? makeReport({
            suppressed_buckets: 0,
            rows: [
              {
                day: '2026-11-13',
                event: 'screen_view',
                dimension: '/dashboard',
                client_kind: 'android',
                app_version: '1.0.0',
                count: 15,
              },
            ],
          })
        : makeReport(),
    );
    const events = userEvent.setup();
    const { router } = renderRoute('/staff/product-analytics', { user: admin() });
    await findPageHeading('Product analytics');
    await events.click(await screen.findByRole('radio', { name: 'Last 7 days' }));
    await events.selectOptions(screen.getByLabelText('Event'), 'screen_view');
    await events.click(screen.getByLabelText(/Split by device type and app version/));
    const table = await screen.findByRole('table');
    await waitFor(() => {
      expect(within(table).getByRole('columnheader', { name: 'Device type' })).toBeVisible();
    });
    expect(within(table).getAllByRole('row')[1]).toHaveTextContent(
      '2026-11-13Screen viewed/dashboardandroid1.0.015',
    );
    expect(screen.getByText('No buckets were hidden.', { exact: false })).toBeVisible();
    expect(queries.at(-1)).toBe('days=7&event=screen_view&split=true');
    expect(router.state.location.search).toBe('?days=7&event=screen_view&split=true');
  });

  it('says when nothing reaches the threshold or the list was cut', async () => {
    serveReport(() => makeReport({ rows: [], truncated: true }));
    renderRoute('/staff/product-analytics', { user: admin() });
    expect(
      await screen.findByText('No bucket has 10 or more events in this period.'),
    ).toBeVisible();
    expect(screen.getByText(/Only the first 5,000 buckets are shown/)).toBeVisible();
  });

  it('is for admins only', async () => {
    server.use(
      http.get(`${API}/admin/product-analytics`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
    );
    renderRoute('/staff/product-analytics', { user: makeUser({ onboarding_completed: true }) });
    expect(await screen.findByText('This page is for Montra admins')).toBeVisible();
  });
});
