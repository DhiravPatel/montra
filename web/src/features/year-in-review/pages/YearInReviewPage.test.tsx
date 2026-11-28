import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  makeYearReviewOverview,
  makeYearReviewSettings,
  serveYearInReview,
} from '@/tests/yearInReviewFixtures';

const signedIn = () => makeUser({ onboarding_completed: true });

describe('YearInReviewPage', () => {
  it('leads with the featured recap and lists every open year, financial year and month', async () => {
    serveYearInReview();
    const { container } = renderRoute('/year-in-review', { user: signedIn() });
    await findPageHeading('Year in Review');

    const featured = await screen.findByRole('region', { name: 'Ready for you' });
    expect(within(featured).getByText('Your October 2026 recap is ready.')).toBeVisible();
    expect(within(featured).getByRole('link', { name: 'Open October 2026' })).toHaveAttribute(
      'href',
      '/year-in-review/2026-10',
    );
    const picker = screen.getByRole('region', { name: 'All recaps' });
    expect(within(picker).getByText('This year’s recap opens on December 1, 2026.')).toBeVisible();
    expect(within(picker).getByRole('link', { name: '2025' })).toHaveAttribute(
      'href',
      '/year-in-review/2025',
    );
    expect(within(picker).getByRole('link', { name: 'FY 2025-26' })).toHaveAttribute(
      'href',
      '/year-in-review/FY2025',
    );
    expect(within(picker).getByRole('link', { name: 'September 2026' })).toHaveAttribute(
      'href',
      '/year-in-review/2026-09',
    );
    await expectNoAxeViolations(container);
  });

  it('marks a running period "so far"', async () => {
    const december = {
      key: '2026',
      kind: 'calendar_year' as const,
      year: 2026,
      label: '2026',
      from: '2026-01-01',
      to: '2026-12-31',
      available_from: '2026-12-01',
      complete: false,
    };
    serveYearInReview(
      makeYearReviewOverview({ today: '2026-12-02', featured: december, years: [december] }),
    );
    renderRoute('/year-in-review', { user: signedIn() });
    expect(await screen.findByText('Your 2026 recap so far.')).toBeVisible();
    expect(screen.getByRole('link', { name: '2026 (so far)' })).toBeVisible();
    expect(screen.queryByText(/This year’s recap opens on/)).toBeNull();
  });

  it('says there is nothing to recap before any transaction, with no sample data', async () => {
    serveYearInReview(
      makeYearReviewOverview({
        has_data: false,
        featured: undefined,
        years: [],
        financial_years: [],
        months: [],
      }),
    );
    const { container } = renderRoute('/year-in-review', { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'Nothing to recap yet' })).toBeVisible();
    expect(screen.getByRole('link', { name: 'Add a transaction' })).toHaveAttribute(
      'href',
      '/transactions/new',
    );
    expect(screen.queryByRole('region', { name: 'All recaps' })).toBeNull();
    expect(screen.getByRole('region', { name: 'Recap settings' })).toBeVisible();
    await expectNoAxeViolations(container);
  });

  it('saves the notification and dashboard settings with the version it showed', async () => {
    const state = serveYearInReview();
    const user = userEvent.setup();
    renderRoute('/year-in-review', { user: signedIn() });
    const settings = await screen.findByRole('region', { name: 'Recap settings' });
    const yearly = within(settings).getByRole('checkbox', {
      name: 'Tell me when my year in review is ready',
    });
    const monthly = within(settings).getByRole('checkbox', {
      name: 'Tell me when my monthly recap is ready',
    });
    expect(yearly).toBeChecked();
    expect(monthly).not.toBeChecked();
    const save = within(settings).getByRole('button', { name: 'Save settings' });
    expect(save).toBeDisabled();
    await user.click(monthly);
    await user.click(
      within(settings).getByRole('checkbox', {
        name: 'Keep the recap card on my dashboard all year',
      }),
    );
    await user.click(save);
    expect(await screen.findByText('Recap settings saved')).toBeVisible();
    expect(state.puts).toEqual([
      { version: 0, yearly_notification: true, monthly_notification: true, dashboard_pinned: true },
    ]);
  });

  it('reloads the settings and says so when they changed elsewhere', async () => {
    const state = serveYearInReview();
    server.use(
      http.put(`${API}/year-in-review/settings`, () => {
        state.overview = makeYearReviewOverview({
          settings: makeYearReviewSettings({ monthly_notification: true, version: 3 }),
        });
        return HttpResponse.json(
          errorBody({ code: 'VERSION_CONFLICT', message: 'Changed elsewhere.' }),
          { status: 409 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute('/year-in-review', { user: signedIn() });
    const settings = await screen.findByRole('region', { name: 'Recap settings' });
    await user.click(
      within(settings).getByRole('checkbox', {
        name: 'Keep the recap card on my dashboard all year',
      }),
    );
    await user.click(within(settings).getByRole('button', { name: 'Save settings' }));
    expect(
      await within(settings).findByText(/These settings were changed somewhere else/),
    ).toBeVisible();
    // The latest settings are shown (the monthly notification was turned on elsewhere).
    expect(
      await within(settings).findByRole('checkbox', {
        name: 'Tell me when my monthly recap is ready',
        checked: true,
      }),
    ).toBeVisible();
  });

  it('shows an error with a retry', async () => {
    let fail = true;
    server.use(
      http.get(`${API}/year-in-review`, () =>
        fail
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope(makeYearReviewOverview())),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/year-in-review', { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'We couldn’t load your recaps' }),
    ).toBeVisible();
    fail = false;
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('region', { name: 'Ready for you' })).toBeVisible();
  });
});
