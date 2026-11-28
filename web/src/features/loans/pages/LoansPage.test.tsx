import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { LOAN_ID, makeLoan, makeSummary } from '@/tests/loansFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

function serve(loans = [makeLoan()], summary = makeSummary()) {
  const seen: string[] = [];
  server.use(
    http.get(`${API}/loans/summary`, () => HttpResponse.json(envelope(summary))),
    http.get(`${API}/loans`, ({ request }) => {
      const status = new URL(request.url).searchParams.get('status') ?? '';
      seen.push(status);
      return HttpResponse.json(envelope(status === 'active' ? loans : []));
    }),
  );
  return seen;
}

describe('LoansPage', () => {
  it('shows outstanding per currency (never added), the next EMI and each loan', async () => {
    serve();
    const { container } = renderRoute('/loans', { user: signedIn() });
    await findPageHeading('Loans & EMIs');

    const inr = await screen.findByLabelText('Loans in INR');
    expect(within(inr).getByText('₹92,004.85')).toBeInTheDocument();
    expect(within(inr).getByText('₹8,745.15')).toBeInTheDocument();
    const usd = screen.getByLabelText('Loans in USD');
    expect(within(usd).getByText('$1,500.00')).toBeInTheDocument();
    expect(screen.getByText('1 EMI is overdue')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /^Next EMI: HDFC home loan #2 on/ })).toHaveAttribute(
      'href',
      `/loans/${LOAN_ID}`,
    );

    const link = await screen.findByRole('link', { name: 'HDFC home loan' });
    expect(link).toHaveAttribute('href', `/loans/${LOAN_ID}`);
    const row = link.closest('li')!;
    expect(within(row).getByText('Home loan · HDFC loan account')).toBeInTheDocument();
    expect(within(row).getByText('Active')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Add loan' })).toHaveAttribute('href', '/loans/new');
    expect(screen.getByRole('link', { name: 'Debt-free planner' })).toHaveAttribute(
      'href',
      '/loans/planner',
    );
    await expectNoAxeViolations(container);
  });

  it('filters by status and keeps the filter in the address', async () => {
    const seen = serve();
    const user = userEvent.setup();
    const { router } = renderRoute('/loans', { user: signedIn() });
    await screen.findByRole('link', { name: 'HDFC home loan' });
    await user.click(screen.getByRole('link', { name: 'Closed' }));
    expect(await screen.findByText('No loans here')).toBeInTheDocument();
    expect(router.state.location.search).toBe('?status=closed');
    expect(seen).toEqual(expect.arrayContaining(['active', 'closed']));
  });

  it('shows a first-use state with a way to add a loan', async () => {
    serve(
      [],
      makeSummary({
        active_count: 0,
        outstanding: [],
        monthly_emi: [],
        debt_free: [],
        next_emi: undefined,
      }),
    );
    renderRoute('/loans', { user: signedIn() });
    expect(await screen.findByText('No loans yet')).toBeInTheDocument();
    expect(screen.getByText('No open loans.')).toBeInTheDocument();
  });

  it('shows an error with a retry when the list fails', async () => {
    serve();
    server.use(
      http.get(`${API}/loans`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/loans', { user: signedIn() });
    expect(await screen.findByText('We couldn’t load your loans')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /try again/i })).toBeInTheDocument();
  });
});
