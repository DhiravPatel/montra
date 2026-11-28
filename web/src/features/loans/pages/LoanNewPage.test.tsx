import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { LoanInput } from '@/features/loans/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeCard, money } from '@/tests/financeFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import {
  LOAN_ACCOUNT,
  LOAN_ID,
  makeLoanDetail,
  makePreview,
  makeSchedule,
} from '@/tests/loansFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

function serve({ pastDue = 0 }: { pastDue?: number } = {}) {
  const previews: LoanInput[] = [];
  const creates: { body: LoanInput; key: string | null }[] = [];
  server.use(
    http.get(`${API}/accounts`, () =>
      HttpResponse.json(
        envelope([
          makeAccount(),
          makeCard(),
          makeAccount({
            id: LOAN_ACCOUNT,
            name: 'HDFC loan account',
            account_type: 'loan',
            is_liability: true,
            balance: money('-100000.00'),
          }),
        ]),
      ),
    ),
    http.post(`${API}/loans/preview`, async ({ request }) => {
      previews.push((await request.json()) as LoanInput);
      return HttpResponse.json(envelope(makePreview({ past_due: pastDue })));
    }),
    http.post(`${API}/loans`, async ({ request }) => {
      creates.push({
        body: (await request.json()) as LoanInput,
        key: request.headers.get('Idempotency-Key'),
      });
      return HttpResponse.json(envelope(makeLoanDetail()), { status: 201 });
    }),
    http.get(`${API}/loans/${LOAN_ID}`, () => HttpResponse.json(envelope(makeLoanDetail()))),
    http.get(`${API}/loans/${LOAN_ID}/schedule`, () => HttpResponse.json(envelope(makeSchedule()))),
  );
  return { previews, creates };
}

async function fillTerms(user: ReturnType<typeof userEvent.setup>) {
  await user.selectOptions(screen.getByLabelText('Loan type'), 'home');
  await user.type(screen.getByLabelText('Lender'), 'HDFC home loan');
  await user.selectOptions(
    await screen.findByRole('combobox', { name: /Liability account/ }),
    LOAN_ACCOUNT,
  );
  await user.type(screen.getByLabelText(/Amount borrowed/), '100000');
  await user.type(screen.getByLabelText(/Interest rate/), '9');
  await user.type(screen.getByLabelText('Start date'), '2026-10-05');
  await user.type(screen.getByLabelText('EMI day'), '5');
  await user.type(screen.getByLabelText('Number of EMIs (months)'), '12');
}

describe('LoanNewPage', () => {
  it('previews the schedule live, then saves once with a stable Idempotency-Key', async () => {
    const { previews, creates } = serve();
    const user = userEvent.setup();
    const { container, router } = renderRoute('/loans/new', { user: signedIn() });
    await findPageHeading('Add a loan');
    expect(screen.getByText(/Fill in the type, amount, rate/)).toBeInTheDocument();

    await fillTerms(user);
    const preview = screen.getByRole('region', { name: /Schedule preview/ });
    await waitFor(
      () => {
        expect(within(preview).getAllByText('₹8,745.15').length).toBeGreaterThan(0);
      },
      { timeout: 3000 },
    );
    expect(within(preview).getByText('₹4,941.80')).toBeInTheDocument();
    expect(
      within(preview).getByRole('table', { name: 'Schedule preview, one row per installment' }),
    ).toBeInTheDocument();
    expect(previews.at(-1)).toMatchObject({
      loan_type: 'home',
      account_id: LOAN_ACCOUNT,
      principal: '100000.00',
      annual_rate: '9',
      start_on: '2026-10-05',
      emi_day: 5,
      tenure_months: 12,
    });
    await user.click(within(preview).getByRole('button', { name: 'How is “EMI” calculated?' }));
    expect(within(preview).getByText('EMI = P·r·(1+r)ⁿ ÷ ((1+r)ⁿ − 1)')).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Save loan' }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/loans/${LOAN_ID}`);
    });
    expect(creates).toHaveLength(1);
    expect(creates[0]?.key).toMatch(/^web-/);
    expect(creates[0]?.body).toMatchObject({ lender_label: 'HDFC home loan', tenure_months: 12 });
  });

  it('offers to mark EMIs already paid when the start is in the past', async () => {
    const { creates } = serve({ pastDue: 2 });
    const user = userEvent.setup();
    renderRoute('/loans/new', { user: signedIn() });
    await findPageHeading('Add a loan');
    await fillTerms(user);
    expect(
      await screen.findByText(
        'The loan started in the past: 2 EMIs are already due.',
        {},
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    await user.click(screen.getByLabelText('Some EMIs were paid before I started tracking'));
    expect(screen.getByLabelText('Paid up to EMI number')).toHaveValue('2');
    await user.click(screen.getByRole('button', { name: 'Save loan' }));
    await waitFor(() => {
      expect(creates).toHaveLength(1);
    });
    expect(creates[0]?.body.paid_through).toBe(2);
  });

  it('shows what is missing instead of saving incomplete terms', async () => {
    const { creates } = serve();
    const user = userEvent.setup();
    renderRoute('/loans/new', { user: signedIn() });
    await findPageHeading('Add a loan');
    await user.click(screen.getByRole('button', { name: 'Save loan' }));
    expect(await screen.findByText('Check the highlighted fields.')).toBeInTheDocument();
    expect(screen.getByText('Choose the loan type.')).toBeInTheDocument();
    expect(
      screen.getByText('Choose the liability account this loan belongs to.'),
    ).toBeInTheDocument();
    expect(creates).toHaveLength(0);
  });
});
