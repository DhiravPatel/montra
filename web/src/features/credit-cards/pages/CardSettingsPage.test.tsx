import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { CARD_ID, makeCardDetail } from '@/tests/cardsFixtures';
import { money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

describe('CardSettingsPage', () => {
  it('sends only what changed, with the version shown', async () => {
    const card = makeCardDetail({ min_due_percent: '5.00', min_due_floor: money('200.00') });
    const patched: unknown[] = [];
    server.use(
      http.get(`${API}/cards/:id`, () => HttpResponse.json(envelope(card))),
      http.patch(`${API}/cards/:id`, async ({ request }) => {
        patched.push(await request.json());
        return HttpResponse.json(envelope({ ...card, version: card.version + 1 }));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/cards/${CARD_ID}/settings`, { user: signedIn() });
    await findPageHeading('Card settings');
    await screen.findByRole('button', { name: 'Save settings' });
    expect(screen.getByText('Now: 5.00 % of the balance, at least ₹200.00.')).toBeInTheDocument();
    expect(
      screen.getByText(
        'Exactly 4 digits, as a label to tell your cards apart. The full card number is never stored.',
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Used only by the debt-free planner in Loans & EMIs\./),
    ).toBeInTheDocument();

    await user.clear(screen.getByLabelText(/^Last 4 digits/));
    await user.type(screen.getByLabelText(/^Last 4 digits/), '12');
    await user.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(
      await screen.findByText('Enter exactly 4 digits, never the full card number.'),
    ).toBeInTheDocument();
    expect(patched).toHaveLength(0);

    await user.type(screen.getByLabelText(/^Last 4 digits/), '34');
    await user.type(screen.getByLabelText(/^Annual percentage rate/), '42');
    await user.click(screen.getByLabelText('A card statement is ready to record'));
    await user.click(screen.getByRole('button', { name: 'Save settings' }));
    await screen.findByText('Card settings saved.');
    expect(patched).toEqual([
      { version: 3, last4: '1234', apr: '42.0000', remind_statement: false },
    ]);
    await expectNoAxeViolations(container);
  });

  it('asks for both parts of the minimum-due rule', async () => {
    server.use(http.get(`${API}/cards/:id`, () => HttpResponse.json(envelope(makeCardDetail()))));
    const user = userEvent.setup();
    renderRoute(`/cards/${CARD_ID}/settings`, { user: signedIn() });
    await findPageHeading('Card settings');
    await screen.findByRole('button', { name: 'Save settings' });
    await user.type(screen.getByLabelText(/^Percent of the balance/), '5');
    await user.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(
      await screen.findByText(
        'Enter both the minimum-due percent and the amount it is at least, or clear both.',
      ),
    ).toBeInTheDocument();
  });

  it('reloads the card when it changed elsewhere (409)', async () => {
    let loads = 0;
    server.use(
      http.get(`${API}/cards/:id`, () => {
        loads += 1;
        return HttpResponse.json(envelope(makeCardDetail({ version: 3 + loads })));
      }),
      http.patch(`${API}/cards/:id`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/cards/${CARD_ID}/settings`, { user: signedIn() });
    await findPageHeading('Card settings');
    await screen.findByRole('button', { name: 'Save settings' });
    await user.clear(screen.getByLabelText(/^Statement day/));
    await user.type(screen.getByLabelText(/^Statement day/), '20');
    await user.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(
      await screen.findByText(
        'This card changed elsewhere. We reloaded it: check the figures and try again.',
      ),
    ).toBeInTheDocument();
    expect(loads).toBeGreaterThan(1);
  });

  it('stops managing the card after confirming', async () => {
    const archived: unknown[] = [];
    server.use(
      http.get(`${API}/cards/:id`, () => HttpResponse.json(envelope(makeCardDetail()))),
      http.post(`${API}/cards/:id/archive`, async ({ request }) => {
        archived.push(await request.json());
        return HttpResponse.json(envelope(makeCardDetail({ archived: true, version: 4 })));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/cards/${CARD_ID}/settings`, { user: signedIn() });
    await findPageHeading('Card settings');
    await screen.findByRole('button', { name: 'Save settings' });
    await user.click(screen.getByRole('button', { name: 'Stop managing' }));
    const dialog = await screen.findByRole('dialog', { name: 'Stop managing this card?' });
    await user.click(within(dialog).getByRole('button', { name: 'Stop managing' }));
    await screen.findByText('The card is no longer managed here.');
    expect(archived).toEqual([{ version: 3 }]);
  });
});
