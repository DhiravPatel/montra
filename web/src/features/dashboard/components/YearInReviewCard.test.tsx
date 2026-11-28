import { screen } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary } from '@/tests/financeFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makePeriod, makeYearReviewOverview } from '@/tests/yearInReviewFixtures';

const returning = () => makeUser({ onboarding_completed: true });

function dashboardWith(overview: ReturnType<typeof makeYearReviewOverview>) {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'balances', position: 0, visible: true, settings: {} }];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
    http.get(`${API}/year-in-review`, () => HttpResponse.json(envelope(overview))),
  );
}

describe('YearInReviewCard (dashboard entry)', () => {
  it('links to the featured recap while the server says to show it', async () => {
    dashboardWith(
      makeYearReviewOverview({ dashboard_card: true, in_season: true, featured: makePeriod() }),
    );
    const { container } = renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Year in Review' });
    expect(card).toHaveTextContent('Your 2025 recap is ready.');
    expect(screen.getByRole('link', { name: 'Open your 2025 recap' })).toHaveAttribute(
      'href',
      '/year-in-review/2025',
    );
    await expectNoAxeViolations(container);
  });

  it('follows the server, never its own idea of the season', async () => {
    // Pinned in November: out of season, but the server says to show it.
    dashboardWith(
      makeYearReviewOverview({
        dashboard_card: true,
        in_season: false,
        featured: makePeriod({
          key: '2026-10',
          kind: 'month',
          year: 2026,
          month: 10,
          label: 'October 2026',
          from: '2026-10-01',
          to: '2026-10-31',
          available_from: '2026-11-01',
        }),
      }),
    );
    const pinned = renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    await screen.findByRole('region', { name: 'Year in Review' });
    expect(screen.getByRole('link', { name: 'Open your October 2026 recap' })).toHaveAttribute(
      'href',
      '/year-in-review/2026-10',
    );
    pinned.unmount();

    // In season, but the server says not to (e.g. nothing to open yet).
    dashboardWith(makeYearReviewOverview({ dashboard_card: false, in_season: true }));
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    await screen.findByRole('region', { name: 'Balances' });
    expect(screen.queryByRole('region', { name: 'Year in Review' })).toBeNull();
  });

  it('draws nothing out of season (unless pinned)', async () => {
    dashboardWith(makeYearReviewOverview({ dashboard_card: false }));
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    await screen.findByRole('region', { name: 'Balances' });
    expect(screen.queryByRole('region', { name: 'Year in Review' })).toBeNull();
  });
});
