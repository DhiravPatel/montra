import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { makeCashFlowReport, totals } from '@/tests/analyticsFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { makeAccount, makeSummary, money } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

/**
 * `reimbursement_view` and `claims_reimbursed` are optional in the contract
 * (older servers and fixtures leave them out). Figures are only called net
 * or gross when the server said which; nothing is assumed.
 */
const returning = () => makeUser({ onboarding_completed: true });

/** A copy of `value` without `key` (an older server's payload). */
function without<T extends object, K extends keyof T>(value: T, key: K): Omit<T, K> {
  return Object.fromEntries(Object.entries(value).filter(([name]) => name !== key)) as Omit<T, K>;
}

function inrWithPaidBack(paidBack: string | null) {
  const base = totals('INR', {
    income: '50000.00',
    gross: '3349.50',
    refunds: '1200.00',
    net: '2149.50',
    flow: '47850.50',
    count: 4,
  });
  if (paidBack === null) {
    return without(base, 'claims_reimbursed');
  }
  return { ...base, claims_reimbursed: money(paidBack) };
}

function serveCashFlow(report: unknown) {
  server.use(http.get(`${API}/analytics/cash-flow`, () => HttpResponse.json(envelope(report))));
}

describe('Analytics cash flow and the net-of-reimbursements view', () => {
  it('says the view and what employers paid back when the server sends both', async () => {
    serveCashFlow(
      makeCashFlowReport({ reimbursement_view: 'net', totals: [inrWithPaidBack('1000.00')] }),
    );
    renderRoute('/analytics', { user: returning() });
    await findPageHeading('Analytics');
    const cashFlow = await screen.findByRole('region', { name: 'Cash flow' });
    expect(
      within(cashFlow).getByText(/Spending here is net of what employers paid back/),
    ).toBeInTheDocument();
    expect(
      within(cashFlow).getByText(
        '₹1,000.00 paid back by employers through claims is taken out of spending.',
      ),
    ).toBeInTheDocument();
  });

  it('words the gross view as still counted', async () => {
    serveCashFlow(
      makeCashFlowReport({ reimbursement_view: 'gross', totals: [inrWithPaidBack('1000.00')] }),
    );
    renderRoute('/analytics', { user: returning() });
    const cashFlow = await screen.findByRole('region', { name: 'Cash flow' });
    expect(await within(cashFlow).findByText(/Spending here is gross/)).toBeInTheDocument();
    expect(
      within(cashFlow).getByText(
        '₹1,000.00 paid back by employers through claims is still counted as spending.',
      ),
    ).toBeInTheDocument();
  });

  it('never calls figures net when the view or the amount is missing', async () => {
    serveCashFlow(
      without(makeCashFlowReport({ totals: [inrWithPaidBack('1000.00')] }), 'reimbursement_view'),
    );
    renderRoute('/analytics', { user: returning() });
    const cashFlow = await screen.findByRole('region', { name: 'Cash flow' });
    expect(await within(cashFlow).findByText('₹2,149.50')).toBeInTheDocument();
    expect(within(cashFlow).queryByText(/Spending here is/)).not.toBeInTheDocument();
    expect(within(cashFlow).queryByText(/paid back by employers/)).not.toBeInTheDocument();
  });

  it('shows no paid-back line when claims_reimbursed is missing', async () => {
    serveCashFlow(
      makeCashFlowReport({ reimbursement_view: 'net', totals: [inrWithPaidBack(null)] }),
    );
    renderRoute('/analytics', { user: returning() });
    const cashFlow = await screen.findByRole('region', { name: 'Cash flow' });
    expect(await within(cashFlow).findByText('₹2,149.50')).toBeInTheDocument();
    expect(within(cashFlow).queryByText(/paid back by employers/)).not.toBeInTheDocument();
  });
});

describe('Dashboard cash flow and the net-of-reimbursements view', () => {
  function serveSummary(summary: unknown) {
    server.use(http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(summary))));
  }
  const withPaidBack = () => {
    const summary = makeSummary();
    return {
      ...summary,
      cash_flow: summary.cash_flow.map((row) => ({
        ...row,
        claims_reimbursed: money('250.00'),
      })),
    };
  };

  it('shows what employers paid back in the net view', async () => {
    testBackend.accounts = [makeAccount()];
    serveSummary({ ...withPaidBack(), reimbursement_view: 'net' });
    renderRoute('/dashboard', { user: returning() });
    const cashFlow = await screen.findByRole('region', { name: 'Cash flow' });
    expect(
      within(cashFlow).getByText(
        '₹250.00 paid back by employers through claims is taken out of spending.',
      ),
    ).toBeInTheDocument();
  });

  it('says nothing about it when the view is missing', async () => {
    testBackend.accounts = [makeAccount()];
    serveSummary(without(withPaidBack(), 'reimbursement_view'));
    renderRoute('/dashboard', { user: returning() });
    const cashFlow = await screen.findByRole('region', { name: 'Cash flow' });
    expect(within(cashFlow).getByText('₹5,000.00')).toBeInTheDocument();
    expect(within(cashFlow).queryByText(/paid back by employers/)).not.toBeInTheDocument();
  });
});
