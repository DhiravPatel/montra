import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { RouterProvider, createMemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { AppProviders } from '@/app/providers/AppProviders';
import { routes } from '@/app/router/routes';
import type { LoanDetail, LoanUpdate } from '@/features/loans/types';
import { CSRF_COOKIE } from '@/shared/api/csrf';
import { expectNoAxeViolations } from '@/tests/axe';
import { ACCOUNT_USD, makeAccount, makeCard, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { LOAN_ACCOUNT, LOAN_ID, makeLoanDetail, makePreview } from '@/tests/loansFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { createTestQueryClient, findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });
const EDIT = `/loans/${LOAN_ID}/edit`;

function serve(loans: LoanDetail[] = [makeLoanDetail({ lender_ref: '1234' })]) {
  const calls = { gets: 0, patches: [] as LoanUpdate[] };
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
            balance: money('-95000.00'),
          }),
          makeAccount({
            id: ACCOUNT_USD,
            name: 'US car loan',
            account_type: 'loan',
            is_liability: true,
            currency: 'USD',
            balance: money('-1500.00', 'USD'),
          }),
        ]),
      ),
    ),
    http.get(`${API}/loans/${LOAN_ID}`, () => {
      const loan = loans[Math.min(calls.gets, loans.length - 1)];
      calls.gets += 1;
      return HttpResponse.json(envelope(loan));
    }),
    http.post(`${API}/loans/preview`, () => HttpResponse.json(envelope(makePreview()))),
    http.patch(`${API}/loans/${LOAN_ID}`, async ({ request }) => {
      calls.patches.push((await request.json()) as LoanUpdate);
      return HttpResponse.json(envelope(makeLoanDetail({ version: 4 })));
    }),
  );
  return calls;
}

/** The page heading shows while the loan loads; wait for the form itself. */
async function formReady() {
  await findPageHeading('Change loan terms');
  await screen.findByRole('button', { name: 'Save terms' }, { timeout: 3000 });
}

function refuse(status: number, body: ReturnType<typeof errorBody>) {
  const patches: LoanUpdate[] = [];
  server.use(
    http.patch(`${API}/loans/${LOAN_ID}`, async ({ request }) => {
      patches.push((await request.json()) as LoanUpdate);
      return HttpResponse.json(body, { status });
    }),
  );
  return patches;
}

describe('LoanEditPage', () => {
  it('fills the stored terms, previews them and saves with the version shown', async () => {
    const calls = serve();
    const user = userEvent.setup();
    const { container, router } = renderRoute(EDIT, { user: signedIn() });
    await formReady();
    expect(screen.getByLabelText('Lender')).toHaveValue('HDFC home loan');
    expect(screen.getByLabelText(/Loan reference/)).toHaveValue('1234');
    expect(screen.getByLabelText(/Interest rate/)).toHaveValue('9');
    expect(screen.getByLabelText('EMI day')).toHaveValue('5');
    expect(screen.getByLabelText('Number of EMIs (months)')).toHaveValue('12');

    // A loan keeps its currency: only liability accounts in INR are offered.
    const account = await screen.findByRole('combobox', { name: /Liability account/ });
    await waitFor(() => {
      expect(account).toHaveValue(LOAN_ACCOUNT);
    });
    const options = Array.from(account.querySelectorAll('option')).map((item) => item.textContent);
    expect(options).toContain('HDFC Credit (INR)');
    expect(options).not.toContain('US car loan (USD)');

    const preview = screen.getByRole('region', { name: 'Schedule preview' });
    await waitFor(
      () => {
        expect(within(preview).getAllByText('₹8,745.15').length).toBeGreaterThan(0);
      },
      { timeout: 3000 },
    );
    await expectNoAxeViolations(container);

    const rate = screen.getByLabelText(/Interest rate/);
    await user.clear(rate);
    await user.type(rate, '8.75');
    await user.click(screen.getByRole('button', { name: 'Save terms' }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/loans/${LOAN_ID}`);
    });
    expect(calls.patches).toHaveLength(1);
    expect(calls.patches[0]).toMatchObject({
      version: 3,
      annual_rate: '8.75',
      account_id: LOAN_ACCOUNT,
      lender_ref: '1234',
      tenure_months: 12,
      emi_day: 5,
    });
    expect(await screen.findByText('Loan terms saved')).toBeInTheDocument();
  });

  it('reloads the loan after a version conflict and saves with the new version', async () => {
    const calls = serve([makeLoanDetail(), makeLoanDetail({ version: 5 })]);
    const patches = refuse(409, errorBody({ code: 'VERSION_CONFLICT' }));
    const user = userEvent.setup();
    renderRoute(EDIT, { user: signedIn() });
    await formReady();
    await user.click(screen.getByRole('button', { name: 'Save terms' }));
    expect(
      await screen.findByText(
        'This loan changed somewhere else, so we reloaded it. Check it and try again.',
      ),
    ).toBeInTheDocument();
    expect(patches[0]?.version).toBe(3);
    await waitFor(() => {
      expect(calls.gets).toBeGreaterThanOrEqual(2);
    });

    server.use(
      http.patch(`${API}/loans/${LOAN_ID}`, async ({ request }) => {
        calls.patches.push((await request.json()) as LoanUpdate);
        return HttpResponse.json(envelope(makeLoanDetail({ version: 6 })));
      }),
    );
    await user.click(screen.getByRole('button', { name: 'Save terms' }));
    await waitFor(() => {
      expect(calls.patches).toHaveLength(1);
    });
    expect(calls.patches[0]?.version).toBe(5);
  });

  it('keeps only the last 4 of a reference, before and after the server checks it', async () => {
    serve();
    const user = userEvent.setup();
    renderRoute(EDIT, { user: signedIn() });
    await formReady();
    const masked =
      'Enter at most the last 4 letters or digits of the reference, never the full number.';

    // Checked here first: a symbol is not a letter or digit (no request).
    const ref = screen.getByLabelText(/Loan reference/);
    await user.clear(ref);
    await user.type(ref, '12-4');
    const patches = refuse(
      422,
      errorBody({
        code: 'VALIDATION_ERROR',
        details: [
          {
            field: 'body.lender_ref',
            code: 'masked_only',
            message: 'Keep only the last 4 letters or digits of the loan reference.',
            params: { max: '4' },
          },
        ],
      }),
    );
    await user.click(screen.getByRole('button', { name: 'Save terms' }));
    expect(await screen.findByText(masked)).toBeInTheDocument();
    expect(patches).toHaveLength(0);

    // The server's masked_only answer is shown in the interface language.
    await user.clear(ref);
    await user.type(ref, 'AB12');
    await user.click(screen.getByRole('button', { name: 'Save terms' }));
    await waitFor(() => {
      expect(patches).toHaveLength(1);
    });
    expect(await screen.findByText(masked)).toBeInTheDocument();
    expect(ref).toHaveAccessibleDescription(expect.stringContaining(masked));
    expect(
      screen.queryByText('Keep only the last 4 letters or digits of the loan reference.'),
    ).not.toBeInTheDocument();
  });

  it('refuses a number in the notes (contains_secret) next to the field', async () => {
    serve();
    refuse(
      422,
      errorBody({
        code: 'VALIDATION_ERROR',
        details: [
          {
            field: 'body.notes',
            code: 'contains_secret',
            message: 'Never store card, account or loan numbers here.',
          },
        ],
      }),
    );
    const user = userEvent.setup();
    renderRoute(EDIT, { user: signedIn() });
    await formReady();
    await user.type(screen.getByLabelText(/Notes/), 'loan 1234567890123');
    await user.click(screen.getByRole('button', { name: 'Save terms' }));
    const message =
      'This looks like it contains a password, card number or other secret. Remove it before sending.';
    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(screen.getByLabelText(/Notes/)).toHaveAccessibleDescription(
      expect.stringContaining(message),
    );
  });

  it('shows a closed loan as history, with no form to submit', async () => {
    serve([makeLoanDetail({ state: 'closed', closed_reason: 'foreclosed' })]);
    renderRoute(EDIT, { user: signedIn() });
    await findPageHeading('Change loan terms');
    expect(
      await screen.findByText('This loan is closed or archived, so its terms can’t change.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to the loan' })).toHaveAttribute(
      'href',
      `/loans/${LOAN_ID}`,
    );
    expect(screen.queryByRole('button', { name: 'Save terms' })).not.toBeInTheDocument();
  });

  it('answers not found for a loan that is not yours, and shows a failed load with retry', async () => {
    server.use(
      http.get(`${API}/loans/${LOAN_ID}`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    const { unmount } = renderRoute(EDIT, { user: signedIn() });
    expect(await screen.findByText('Loan not found')).toBeInTheDocument();
    unmount();

    server.use(
      http.get(`${API}/loans/${LOAN_ID}`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL' }), { status: 500 }),
      ),
    );
    renderRoute(EDIT, { user: signedIn() });
    expect(await screen.findByText('We couldn’t load this loan')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Try again|Retry/ })).toBeInTheDocument();
  });

  it('speaks Hindi', async () => {
    serve();
    testBackend.user = makeUser({ onboarding_completed: true });
    document.cookie = `${CSRF_COOKIE}=csrf-cookie-token; path=/`;
    render(
      <AppProviders queryClient={createTestQueryClient()} language="hi">
        <RouterProvider router={createMemoryRouter(routes, { initialEntries: [EDIT] })} />
      </AppProviders>,
    );
    await findPageHeading('लोन की शर्तें बदलें');
    await screen.findByRole('button', { name: 'शर्तें सेव करें' });
    expect(screen.getByLabelText(/लोन रेफ़रेंस/)).toHaveValue('1234');
    expect(screen.getByRole('button', { name: 'शर्तें सेव करें' })).toBeInTheDocument();
  });
});
