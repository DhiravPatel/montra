import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary as makeDashboardSummary, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeInsuranceSummary, POLICY_ID } from '@/tests/insuranceFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';

/** Full route tree + axe at two viewports: generous when many test files run at once. */
const SLOW_PAGE_MS = 60_000;
const returning = () => makeUser({ onboarding_completed: true });

function onlyInsurance() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [
    { key: 'insurance', position: 0, visible: true, settings: {} },
    { key: 'balances', position: 1, visible: true, settings: {} },
  ];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
  );
}

function findHome() {
  return screen.findByRole('heading', { level: 1, name: 'Home' }, { timeout: 30_000 });
}

describe('InsuranceWidget', { timeout: SLOW_PAGE_MS }, () => {
  it('lists the premiums coming up with their state in words and links to each policy', async () => {
    onlyInsurance();
    server.use(
      http.get(`${API}/insurance/summary`, () =>
        HttpResponse.json(
          envelope(
            makeInsuranceSummary({
              upcoming: [
                ...makeInsuranceSummary().upcoming,
                {
                  policy_id: '66666666-6666-4666-8666-666666666666',
                  label: 'Term plan',
                  kind: 'term_life',
                  due_on: '2026-12-01',
                  amount: money('1000.00'),
                  state: 'upcoming',
                  days_left: 13,
                  grace_ends_on: '2026-12-31',
                },
              ],
              more: 2,
            }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findHome();
    const card = await screen.findByRole('region', { name: 'Premiums coming up' });
    const floater = await within(card).findByRole('link', { name: 'Family floater' });
    expect(floater).toHaveAttribute('href', `/insurance/policies/${POLICY_ID}`);
    const floaterRow = floater.closest('li')!;
    expect(within(floaterRow).getByText('In grace')).toBeVisible();
    expect(floaterRow).toHaveTextContent(/Due .*2026/);
    expect(floaterRow).toHaveTextContent(/18,000\.00/);
    const term = within(card).getByRole('link', { name: 'Term plan' }).closest('li')!;
    expect(within(term).getByText('Upcoming')).toBeVisible();
    expect(within(card).getByText('2 more waiting')).toBeVisible();
    expect(within(card).getByText('Next 30 days')).toBeVisible();
    expect(within(card).getByRole('link', { name: 'Open Insurance' })).toHaveAttribute(
      'href',
      '/insurance',
    );
    await expectNoAxeViolations();
  });

  it('says nothing is due when there are policies but no premium in the next 30 days', async () => {
    onlyInsurance();
    server.use(
      http.get(`${API}/insurance/summary`, () =>
        HttpResponse.json(envelope(makeInsuranceSummary({ upcoming: [] }))),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    const card = await screen.findByRole(
      'region',
      { name: 'Premiums coming up' },
      { timeout: 30_000 },
    );
    expect(await within(card).findByText('No premium is due in the next 30 days.')).toBeVisible();
  });

  it('shows an empty state with an add link when there is no policy', async () => {
    onlyInsurance();
    server.use(
      http.get(`${API}/insurance/summary`, () =>
        HttpResponse.json(
          envelope(
            makeInsuranceSummary({
              has_policies: false,
              upcoming: [],
              counts: { active: 0, in_grace: 0, lapsed: 0, ended: 0 },
            }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    const card = await screen.findByRole(
      'region',
      { name: 'Premiums coming up' },
      { timeout: 30_000 },
    );
    expect(await within(card).findByText('No insurance policies yet')).toBeVisible();
    expect(within(card).getByRole('link', { name: 'Add a policy' })).toHaveAttribute(
      'href',
      '/insurance/new',
    );
    await expectNoAxeViolations();
  });

  it('shows an error with a retry', async () => {
    onlyInsurance();
    let reads = 0;
    server.use(
      http.get(`${API}/insurance/summary`, () => {
        reads += 1;
        if (reads === 1) {
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
        }
        return HttpResponse.json(envelope(makeInsuranceSummary()));
      }),
    );
    const u = userEvent.setup();
    renderRoute('/dashboard', { user: returning() });
    const card = await screen.findByRole(
      'region',
      { name: 'Premiums coming up' },
      { timeout: 30_000 },
    );
    expect(await within(card).findByText('We couldn’t load your premiums')).toBeVisible();
    await u.click(within(card).getByRole('button', { name: 'Try again' }));
    expect(await within(card).findByRole('link', { name: 'Family floater' })).toBeVisible();
  });
});
