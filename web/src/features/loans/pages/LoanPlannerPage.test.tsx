import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { LoanPlannerInput } from '@/features/loans/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { ACCOUNT_CARD, money } from '@/tests/financeFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { LOAN_ID, makePlannerResult, makePlannerSetup } from '@/tests/loansFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

function serve(result = makePlannerResult()) {
  const runs: LoanPlannerInput[] = [];
  const saves: LoanPlannerInput[] = [];
  server.use(
    http.get(`${API}/loans/planner`, () => HttpResponse.json(envelope(makePlannerSetup()))),
    http.post(`${API}/loans/planner/simulate`, async ({ request }) => {
      runs.push((await request.json()) as LoanPlannerInput);
      return HttpResponse.json(envelope(result));
    }),
    http.put(`${API}/loans/planner/preset`, async ({ request }) => {
      saves.push((await request.json()) as LoanPlannerInput);
      return HttpResponse.json(envelope(makePlannerSetup()));
    }),
  );
  return { runs, saves };
}

describe('LoanPlannerPage', () => {
  it('asks for card terms, runs the plan and compares strategies with the baseline', async () => {
    const { runs } = serve();
    const user = userEvent.setup();
    const { container } = renderRoute('/loans/planner', { user: signedIn() });
    await findPageHeading('Debt-free planner');

    await user.click(await screen.findByRole('button', { name: 'Run the plan' }));
    expect(
      await screen.findAllByText('Enter the APR and minimum due, or leave the card out.'),
    ).not.toHaveLength(0);
    expect(runs).toHaveLength(0);

    await user.type(screen.getByLabelText('APR (% a year)'), '42');
    await user.type(screen.getByLabelText('Minimum due (% of balance)'), '5');
    await user.type(screen.getByLabelText(/Extra each month/), '2000');
    await user.click(screen.getByRole('button', { name: 'Run the plan' }));
    await waitFor(() => {
      expect(runs).toHaveLength(1);
    });
    expect(runs[0]).toMatchObject({
      strategy: 'avalanche',
      currency: 'INR',
      extra_monthly: '2000.00',
      excluded: [],
      cards: [{ account_id: ACCOUNT_CARD, apr: '42', min_due_percent: '5' }],
    });

    const compare = await screen.findByRole('table', { name: 'Strategies side by side' });
    expect(within(compare).getByText('Minimum payments only')).toBeInTheDocument();
    expect(within(compare).getByText('₹300.00')).toBeInTheDocument();
    expect(screen.getByText('Estimate')).toBeInTheDocument();
    expect(screen.getByText('Rates stay as they are today.')).toBeInTheDocument();
    expect(screen.getByRole('table', { name: 'Month by month' })).toBeInTheDocument();
    expect(
      screen.getByRole('img', { name: /2 debts fall to zero over 2 months/ }),
    ).toBeInTheDocument();
    await expectNoAxeViolations(container);

    // The chart's table fallback lists each debt's balance month by month.
    await user.click(screen.getByRole('button', { name: 'Show as table' }));
    const table = screen.getByRole('table', {
      name: 'Balance of each debt at the end of each month',
    });
    expect(within(table).getByRole('columnheader', { name: 'HDFC Credit' })).toBeInTheDocument();
    expect(within(table).getByText('₹84,019.70')).toBeInTheDocument();
    expect(screen.queryByRole('img', { name: /debts fall to zero/ })).not.toBeInTheDocument();
  });

  it('leaves a debt out, orders debts by hand and saves the settings', async () => {
    const { runs, saves } = serve();
    const user = userEvent.setup();
    renderRoute('/loans/planner', { user: signedIn() });
    await findPageHeading('Debt-free planner');
    await user.click(await screen.findByLabelText('Include HDFC Credit'));
    await user.click(screen.getByLabelText(/My order/));
    expect(screen.getByRole('button', { name: 'Move HDFC home loan up' })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Save settings' }));
    await waitFor(() => {
      expect(saves).toHaveLength(1);
    });
    expect(saves[0]).toMatchObject({ strategy: 'custom', excluded: [ACCOUNT_CARD], cards: [] });
    expect(saves[0]?.custom_order).toEqual([LOAN_ID, ACCOUNT_CARD]);
    expect(await screen.findByText('Planner settings saved')).toBeInTheDocument();
    expect(runs).toHaveLength(0);
  });

  it('says when a card’s EMIs are planned as loans and left out of its balance', async () => {
    serve();
    const setup = makePlannerSetup();
    server.use(
      http.get(`${API}/loans/planner`, () =>
        HttpResponse.json(
          envelope({
            ...setup,
            debts: setup.debts.map((debt) =>
              debt.kind === 'card' ? { ...debt, in_loans: money('30000.00') } : debt,
            ),
          }),
        ),
      ),
    );
    renderRoute('/loans/planner', { user: signedIn() });
    await findPageHeading('Debt-free planner');
    expect(
      await screen.findByText(
        'Card EMIs on this card (₹30,000.00) are planned as loans and left out of this balance.',
      ),
    ).toBeInTheDocument();
  });

  it('shows no card EMI note when a card has none', async () => {
    serve();
    renderRoute('/loans/planner', { user: signedIn() });
    await findPageHeading('Debt-free planner');
    await screen.findByLabelText('Include HDFC Credit');
    expect(screen.queryByText(/are planned as loans/)).not.toBeInTheDocument();
  });

  it('says so when the plan never finishes', async () => {
    const base = makePlannerResult();
    serve(
      makePlannerResult({
        plan: { ...base.plan, finished: false, diverging: true, debt_free_on: undefined },
      }),
    );
    const user = userEvent.setup();
    renderRoute('/loans/planner', { user: signedIn() });
    await findPageHeading('Debt-free planner');
    await user.click(await screen.findByLabelText('Include HDFC Credit'));
    await user.click(screen.getByRole('button', { name: 'Run the plan' }));
    expect(await screen.findByText('This plan never finishes')).toBeInTheDocument();
    expect(screen.getByText(/A balance keeps growing/)).toBeInTheDocument();
  });
});
