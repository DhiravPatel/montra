import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeClaimsSummary } from '@/tests/claimsFixtures';
import { makeAccount, makeSummary as makeDashboardSummary } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function onlyClaims() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'claims', position: 0, visible: true, settings: {} }];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
  );
}

describe('ClaimsWidget', () => {
  it('shows what employers owe per currency, open claims and the oldest wait', async () => {
    onlyClaims();
    server.use(
      http.get(`${API}/claims/summary`, () => HttpResponse.json(envelope(makeClaimsSummary()))),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Reimbursement claims' });
    expect(await within(card).findByText('Owed by employers (INR)')).toBeInTheDocument();
    expect(within(card).getByText('₹6,500.00')).toBeInTheDocument();
    expect(within(card).getByText('2 open claims')).toBeInTheDocument();
    expect(within(card).getByText('The oldest has waited 12 days')).toBeInTheDocument();
    expect(within(card).getByText('Recorded, not guaranteed.')).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('invites a first claim when there is nothing owed and nothing open', async () => {
    onlyClaims();
    server.use(
      http.get(`${API}/claims/summary`, () =>
        HttpResponse.json(
          envelope(
            makeClaimsSummary({
              owed: [],
              totals: [],
              counts: {
                draft: 0,
                submitted: 0,
                approved: 0,
                paid: 0,
                closed: 0,
                cancelled: 0,
                open: 0,
              },
            }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    const card = await screen.findByRole('region', { name: 'Reimbursement claims' });
    expect(await within(card).findByText('No reimbursement claims')).toBeInTheDocument();
  });

  it('explains a failed load with a retry', async () => {
    onlyClaims();
    server.use(
      http.get(`${API}/claims/summary`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    const card = await screen.findByRole('region', { name: 'Reimbursement claims' });
    expect(await within(card).findByText('We couldn’t load your claims')).toBeInTheDocument();
    expect(within(card).getByRole('button', { name: /Try again/ })).toBeInTheDocument();
  });
});
