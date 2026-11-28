import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary as makeDashboardSummary } from '@/tests/financeFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { LOAN_ID, makeSummary } from '@/tests/loansFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const returning = () => makeUser({ onboarding_completed: true });

function onlyLoans() {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'loans', position: 0, visible: true, settings: {} }];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
  );
}

describe('LoansWidget', () => {
  it('shows what is owed and the EMIs per currency, and the next EMI', async () => {
    onlyLoans();
    server.use(http.get(`${API}/loans/summary`, () => HttpResponse.json(envelope(makeSummary()))));
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    const card = await screen.findByRole('region', { name: 'Loans & EMIs' });
    const inr = await within(card).findByLabelText('Loans in INR');
    expect(within(inr).getByText('₹92,004.85')).toBeInTheDocument();
    expect(within(card).getByLabelText('Loans in USD')).toBeInTheDocument();
    expect(within(card).getByRole('link', { name: /^Next EMI: #2 on/ })).toHaveAttribute(
      'href',
      `/loans/${LOAN_ID}`,
    );
    expect(within(card).getByText('1 EMI is overdue')).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('shows an empty state without open loans', async () => {
    onlyLoans();
    server.use(
      http.get(`${API}/loans/summary`, () =>
        HttpResponse.json(
          envelope(
            makeSummary({
              active_count: 0,
              outstanding: [],
              monthly_emi: [],
              debt_free: [],
              next_emi: undefined,
            }),
          ),
        ),
      ),
    );
    renderRoute('/dashboard', { user: returning() });
    await findPageHeading('Home');
    expect(await screen.findByText('No open loans')).toBeInTheDocument();
  });
});
