import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { RouterProvider, createMemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import { AppProviders } from '@/app/providers/AppProviders';
import { routes } from '@/app/router/routes';
import type { LoanEvent, LoanEventInput } from '@/features/loans/types';
import { CSRF_COOKIE } from '@/shared/api/csrf';
import { expectNoAxeViolations } from '@/tests/axe';
import { money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { LOAN_ID, makeComparison, makeLoanDetail } from '@/tests/loansFixtures';
import { serveLoanPage } from '@/tests/loansMsw';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { createTestQueryClient, findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });
const PAGE = `/loans/${LOAN_ID}`;
const EVENT_ID = 'c1c1c1c1-0000-4000-8000-0000000000e1';
const PREVIEW_WAIT = { timeout: 3000 };

function makeEvent(overrides: Partial<LoanEvent> = {}): LoanEvent {
  return {
    id: EVENT_ID,
    kind: 'prepayment',
    status: 'recorded',
    amount: money('50000.00'),
    on: '2026-11-05',
    mode: 'reduce_tenure',
    monthly: false,
    created_at: '2026-11-05T08:00:00Z',
    ...overrides,
  };
}

function rule(code: string) {
  return HttpResponse.json(
    errorBody({ code: 'DOMAIN_RULE_VIOLATION', details: [{ message: 'Refused.', code }] }),
    { status: 422 },
  );
}

/** What-ifs answer `code` for the given mode and a comparison otherwise. */
function refuseMode(mode: string, code: string) {
  const seen: LoanEventInput[][] = [];
  server.use(
    http.post(`${API}/loans/${LOAN_ID}/what-if`, async ({ request }) => {
      const { events } = (await request.json()) as { events: LoanEventInput[] };
      seen.push(events);
      return events[0]?.mode === mode ? rule(code) : HttpResponse.json(envelope(makeComparison()));
    }),
  );
  return seen;
}

async function openRecord(user: ReturnType<typeof userEvent.setup>, name: string) {
  await findPageHeading('HDFC home loan');
  await user.click(screen.getByRole('button', { name }));
  return screen.findByRole('dialog', { name });
}

describe('Record event dialogs', () => {
  it('rate change: says when keeping the EMI never repays, offers changing it, then records', async () => {
    const calls = serveLoanPage();
    const seen = refuseMode('keep_emi', 'emi_below_interest');
    const user = userEvent.setup();
    renderRoute(PAGE, { user: signedIn() });
    const dialog = await openRecord(user, 'Record a rate change');
    expect(
      within(dialog).getByRole('radio', { name: 'Keep the EMI, change the tenure' }),
    ).toBeChecked();
    await user.type(within(dialog).getByLabelText(/New rate/), '14');
    await user.type(within(dialog).getByLabelText(/From EMI number/), '3');

    expect(
      await within(dialog).findByText(
        'At this EMI the loan would never be repaid: the EMI doesn’t cover the interest. Choose to change the EMI instead.',
        {},
        PREVIEW_WAIT,
      ),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Confirm and record' })).toBeDisabled();

    await user.click(
      within(dialog).getByRole('button', {
        name: 'Use “Change the EMI, keep the end date” instead',
      }),
    );
    expect(
      within(dialog).getByRole('radio', { name: 'Change the EMI, keep the end date' }),
    ).toBeChecked();
    expect(
      await within(dialog).findByRole(
        'table',
        { name: 'Before and after, side by side' },
        PREVIEW_WAIT,
      ),
    ).toBeInTheDocument();
    expect(seen.at(-1)).toEqual([
      { kind: 'rate_change', annual_rate: '14', from_installment: 3, mode: 'change_emi' },
    ]);
    await expectNoAxeViolations(dialog);

    await waitFor(() => {
      expect(within(dialog).getByRole('button', { name: 'Confirm and record' })).toBeEnabled();
    });
    await user.click(within(dialog).getByRole('button', { name: 'Confirm and record' }));
    await waitFor(() => {
      expect(calls.events).toHaveLength(1);
    });
    expect(calls.events[0]?.body).toEqual({
      kind: 'rate_change',
      annual_rate: '14',
      from_installment: 3,
      mode: 'change_emi',
      version: 3,
    });
    expect(calls.events[0]?.key).toMatch(/^web-/);
    expect(await screen.findByText('Recorded. The schedule is updated.')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('moratorium: interest paid or capitalized, with the other mode when the end date cannot hold', async () => {
    const calls = serveLoanPage();
    const seen = refuseMode('keep_end_date', 'moratorium_past_end');
    const user = userEvent.setup();
    renderRoute(PAGE, { user: signedIn() });
    const dialog = await openRecord(user, 'Record a moratorium');
    expect(within(dialog).getByRole('radio', { name: 'Add it to the principal' })).toBeChecked();
    await user.type(within(dialog).getByLabelText(/From EMI number/), '3');
    await user.type(within(dialog).getByLabelText('Months'), '2');
    await user.click(within(dialog).getByRole('radio', { name: 'I pay it each month' }));
    await user.click(
      within(dialog).getByRole('radio', { name: 'Keep the end date, raise the EMI afterwards' }),
    );
    expect(
      await within(dialog).findByText(
        'The moratorium runs past the end of the loan.',
        {},
        PREVIEW_WAIT,
      ),
    ).toBeInTheDocument();
    await user.click(
      within(dialog).getByRole('button', {
        name: 'Use “Keep the EMI afterwards, end later” instead',
      }),
    );
    await within(dialog).findByRole(
      'table',
      { name: 'Before and after, side by side' },
      PREVIEW_WAIT,
    );
    expect(seen.at(-1)).toEqual([
      {
        kind: 'moratorium',
        from_installment: 3,
        months: 2,
        interest: 'pay',
        mode: 'extend_tenure',
      },
    ]);
    // Old and new schedules can both be read in full.
    await user.click(within(dialog).getByRole('button', { name: 'Show the current schedule' }));
    expect(
      within(dialog).getByRole('table', { name: 'Schedule now, without the change' }),
    ).toBeInTheDocument();

    await waitFor(() => {
      expect(within(dialog).getByRole('button', { name: 'Confirm and record' })).toBeEnabled();
    });
    await user.click(within(dialog).getByRole('button', { name: 'Confirm and record' }));
    await waitFor(() => {
      expect(calls.events).toHaveLength(1);
    });
    expect(calls.events[0]?.body).toMatchObject({
      kind: 'moratorium',
      interest: 'pay',
      mode: 'extend_tenure',
      version: 3,
    });
  });

  it('foreclosure: says it closes the loan, and reloads after a version conflict', async () => {
    const calls = serveLoanPage();
    let gets = 0;
    server.use(
      http.get(`${API}/loans/${LOAN_ID}`, () => {
        gets += 1;
        return HttpResponse.json(envelope(makeLoanDetail({ version: gets > 1 ? 4 : 3 })));
      }),
      http.post(`${API}/loans/${LOAN_ID}/events`, async ({ request }) => {
        calls.events.push({
          body: (await request.json()) as never,
          key: request.headers.get('Idempotency-Key'),
        });
        return calls.events.length === 1
          ? HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 })
          : HttpResponse.json(envelope(makeLoanDetail({ state: 'closed', version: 5 })), {
              status: 201,
            });
      }),
    );
    const user = userEvent.setup();
    renderRoute(PAGE, { user: signedIn() });
    const dialog = await openRecord(user, 'Record a foreclosure');
    expect(
      within(dialog).getByText('A foreclosure closes the loan. Voiding it reopens the loan.'),
    ).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/Foreclosure charge/), '2000');
    await user.type(within(dialog).getByLabelText('Date'), '2027-01-05');
    await within(dialog).findByRole(
      'table',
      { name: 'Before and after, side by side' },
      PREVIEW_WAIT,
    );
    await waitFor(() => {
      expect(within(dialog).getByRole('button', { name: 'Confirm and record' })).toBeEnabled();
    });
    await user.click(within(dialog).getByRole('button', { name: 'Confirm and record' }));
    expect(
      await within(dialog).findByText(
        'This loan changed somewhere else, so we reloaded it. Check it and try again.',
      ),
    ).toBeInTheDocument();
    expect(calls.events[0]?.body).toEqual({
      kind: 'foreclosure',
      amount: '2000.00',
      on: '2027-01-05',
      version: 3,
    });
    await waitFor(() => {
      expect(gets).toBeGreaterThanOrEqual(2);
    });

    await user.click(within(dialog).getByRole('button', { name: 'Confirm and record' }));
    await waitFor(() => {
      expect(calls.events).toHaveLength(2);
    });
    expect(calls.events[1]?.body).toMatchObject({ kind: 'foreclosure', version: 4 });
    // The same form session keeps its Idempotency-Key.
    expect(calls.events[1]?.key).toBe(calls.events[0]?.key);
  });
});

describe('Void and confirm event dialogs', () => {
  it('voids an event with a reason, and explains a refused reason', async () => {
    serveLoanPage(makeLoanDetail({ events: [makeEvent()] }));
    const voids: { version: number; reason?: string }[] = [];
    server.use(
      http.post(`${API}/loans/${LOAN_ID}/events/${EVENT_ID}/void`, async ({ request }) => {
        voids.push((await request.json()) as { version: number; reason?: string });
        return voids.length === 1
          ? HttpResponse.json(
              errorBody({
                code: 'VALIDATION_ERROR',
                details: [{ field: 'body.reason', code: 'contains_secret', message: 'No.' }],
              }),
              { status: 422 },
            )
          : HttpResponse.json(envelope(makeLoanDetail({ version: 4 })));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PAGE, { user: signedIn() });
    await findPageHeading('HDFC home loan');
    await user.click(screen.getByRole('button', { name: 'Void' }));
    const dialog = await screen.findByRole('dialog', { name: 'Void this Prepayment?' });
    expect(
      within(dialog).getByText(
        'It stays in the history and the schedule is recomputed without it.',
      ),
    ).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/Reason/), 'card 4111111111111111');
    await user.click(within(dialog).getByRole('button', { name: 'Void' }));
    expect(
      await within(dialog).findByText(
        'Remove the card, account or loan number. Montra never stores full numbers.',
      ),
    ).toBeInTheDocument();

    const reason = within(dialog).getByLabelText(/Reason/);
    await user.clear(reason);
    await user.type(reason, 'Bank reversed it');
    await user.click(within(dialog).getByRole('button', { name: 'Void' }));
    await waitFor(() => {
      expect(voids).toHaveLength(2);
    });
    expect(voids[1]).toEqual({ version: 3, reason: 'Bank reversed it' });
    expect(await screen.findByText('Event voided')).toBeInTheDocument();
  });

  it('offers voiding the foreclosure of a closed loan, which reopens it', async () => {
    serveLoanPage(
      makeLoanDetail({
        state: 'closed',
        closed_reason: 'foreclosed',
        next_due: undefined,
        events: [makeEvent({ kind: 'foreclosure', amount: money('2000.00'), mode: undefined })],
      }),
    );
    const user = userEvent.setup();
    renderRoute(PAGE, { user: signedIn() });
    await findPageHeading('HDFC home loan');
    expect(screen.queryByRole('button', { name: 'Record a prepayment' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Void' }));
    const dialog = await screen.findByRole('dialog', { name: 'Void this Foreclosure?' });
    expect(
      within(dialog).getByText(
        'It stays in the history, the loan reopens and the schedule is recomputed without it.',
      ),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('confirms a planned prepayment in a dialog, and explains a refusal', async () => {
    serveLoanPage(makeLoanDetail({ events: [makeEvent({ status: 'planned', on: '2026-01-05' })] }));
    const confirms: { version: number }[] = [];
    server.use(
      http.post(`${API}/loans/${LOAN_ID}/events/${EVENT_ID}/confirm`, async ({ request }) => {
        confirms.push((await request.json()) as { version: number });
        return confirms.length === 1
          ? rule('event_not_planned')
          : HttpResponse.json(envelope(makeLoanDetail({ version: 4 })));
      }),
    );
    const user = userEvent.setup();
    renderRoute(PAGE, { user: signedIn() });
    await findPageHeading('HDFC home loan');
    await user.click(screen.getByRole('button', { name: 'Confirm it was paid' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Confirm this prepayment was paid?',
    });
    expect(within(dialog).getByText('₹50,000.00')).toBeInTheDocument();
    expect(confirms).toHaveLength(0);
    await user.click(within(dialog).getByRole('button', { name: 'Confirm it was paid' }));
    expect(
      await within(dialog).findByText(
        'Only a planned prepayment whose date has come can be confirmed.',
      ),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Confirm it was paid' }));
    await waitFor(() => {
      expect(confirms).toHaveLength(2);
    });
    expect(confirms[1]).toEqual({ version: 3 });
    expect(await screen.findByText('Prepayment confirmed')).toBeInTheDocument();
  });

  it('speaks Hindi in the rate change dialog', async () => {
    serveLoanPage();
    refuseMode('keep_emi', 'emi_below_interest');
    testBackend.user = signedIn();
    document.cookie = `${CSRF_COOKIE}=csrf-cookie-token; path=/`;
    const user = userEvent.setup();
    render(
      <AppProviders queryClient={createTestQueryClient()} language="hi">
        <RouterProvider router={createMemoryRouter(routes, { initialEntries: [PAGE] })} />
      </AppProviders>,
    );
    await findPageHeading('HDFC home loan');
    await user.click(screen.getByRole('button', { name: 'दर में बदलाव दर्ज करें' }));
    const dialog = await screen.findByRole('dialog', { name: 'दर में बदलाव दर्ज करें' });
    await user.type(within(dialog).getByLabelText(/नई दर/), '14');
    await user.type(within(dialog).getByLabelText(/EMI नंबर/), '3');
    expect(
      await within(dialog).findByText(
        'इस EMI पर लोन कभी नहीं चुकेगा: EMI ब्याज पूरा नहीं करती। इसके बजाय EMI बदलना चुनें।',
        {},
        PREVIEW_WAIT,
      ),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole('button', {
        name: 'इसके बजाय “EMI बदले, ख़त्म होने की तारीख वही” चुनें',
      }),
    ).toBeInTheDocument();
  });
});
