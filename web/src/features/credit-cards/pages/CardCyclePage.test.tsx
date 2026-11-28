import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { CARD_ID, makeComparison, makeEstimatedView } from '@/tests/cardsFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

describe('CardCyclePage', () => {
  it('shows the difference with the transactions on each side', async () => {
    server.use(
      http.get(`${API}/cards/:id/cycles/:date`, () =>
        HttpResponse.json(envelope(makeComparison())),
      ),
    );
    const { container } = renderRoute(`/cards/${CARD_ID}/cycles/2026-11-15`, {
      user: signedIn(),
    });
    await findPageHeading(/^Statement of .* vs Montra$/);
    expect(screen.getByText('₹4,800.00')).toBeInTheDocument();
    expect(screen.getAllByText('₹4,500.00').length).toBeGreaterThan(0);
    expect(screen.getAllByText('+₹300.00').length).toBeGreaterThan(0);
    expect(
      screen.getByText(
        'A transaction just outside the cycle equals the difference: your bank may have billed it in this statement.',
      ),
    ).toBeInTheDocument();

    const montra = screen.getByRole('table', {
      name: 'Transactions counted in Montra’s cycle total',
    });
    expect(within(montra).getAllByRole('row')).toHaveLength(4); // header, 2 rows, total
    expect(
      within(montra).getByRole('rowheader', { name: 'Montra’s cycle total' }),
    ).toBeInTheDocument();

    const after = screen.getByRole('table', {
      name: 'Transactions in the 5 days after the statement date',
    });
    expect(within(after).getByText('Explains the difference')).toBeInTheDocument();
    expect(screen.getByText('No payments in this cycle.')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('labels an unrecorded cycle as an estimate', async () => {
    server.use(
      http.get(`${API}/cards/:id/cycles/:date`, () =>
        HttpResponse.json(
          envelope(
            makeComparison({
              cycle: makeEstimatedView(),
              after_end: [],
              explanation: ['not_recorded'],
            }),
          ),
        ),
      ),
    );
    renderRoute(`/cards/${CARD_ID}/cycles/2026-11-15`, { user: signedIn() });
    await findPageHeading(/^Statement of .* vs Montra$/);
    expect(screen.getByText('Not recorded')).toBeInTheDocument();
    expect(screen.getByText('Estimate')).toBeInTheDocument();
    expect(
      screen.getByText('Estimate — record your statement for exact figures.'),
    ).toBeInTheDocument();
  });

  it('explains a date that is not a statement date', async () => {
    server.use(
      http.get(`${API}/cards/:id/cycles/:date`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ code: 'card_not_statement_date', message: 'no' }],
          }),
          { status: 422 },
        ),
      ),
    );
    renderRoute(`/cards/${CARD_ID}/cycles/2026-11-14`, { user: signedIn() });
    expect(await screen.findByText('This cycle can’t be shown')).toBeInTheDocument();
    expect(
      screen.getByText(
        'That isn’t one of this card’s statement dates. Check the statement day in card settings.',
      ),
    ).toBeInTheDocument();
  });
});
