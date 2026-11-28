import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { EVENT_NEHA, makeEventDetail, makeRegister } from '@/tests/giftRegisterFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function handlers(posts: { body: Record<string, unknown>; key: string | null }[]) {
  return [
    http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
    http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
    http.post(`${API}/gift-register/events`, async ({ request }) => {
      posts.push({
        body: (await request.json()) as Record<string, unknown>,
        key: request.headers.get('Idempotency-Key'),
      });
      return HttpResponse.json(envelope(makeEventDetail()), { status: 201 });
    }),
    http.get(`${API}/gift-register/events/${EVENT_NEHA}`, () =>
      HttpResponse.json(envelope(makeEventDetail())),
    ),
  ];
}

describe('GiftEventNewPage', () => {
  it('uses the register’s rule unless the event gets its own', async () => {
    const posts: { body: Record<string, unknown>; key: string | null }[] = [];
    server.use(...handlers(posts));
    const user = userEvent.setup();
    renderRoute('/gifts/events/new', { user: signedIn() });
    await findPageHeading('Add an event');
    expect(await screen.findByRole('radio', { name: /Use my register’s rule/ })).toBeChecked();
    expect(
      screen.getByText('Now: What they last gave + 10 %, with shagun rounding'),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText(/^Name of the event/), 'Neha’s wedding');
    await user.click(screen.getByRole('button', { name: 'Save event' }));
    await findPageHeading('Neha’s wedding');
    expect(posts[0]?.body.rule_override).toBeUndefined();
  });

  it('creates their event with its own suggestion rule (percentage checked)', async () => {
    const posts: { body: Record<string, unknown>; key: string | null }[] = [];
    server.use(...handlers(posts));
    const user = userEvent.setup();
    const { container } = renderRoute('/gifts/events/new', { user: signedIn() });
    await findPageHeading('Add an event');
    await user.type(await screen.findByLabelText(/^Name of the event/), 'Neha’s wedding');
    await user.click(screen.getByRole('radio', { name: /Use a different rule for this event/ }));
    // It starts from the register's rule.
    expect(
      screen.getByRole('radio', { name: /What they last gave \+ a percentage/ }),
    ).toBeChecked();
    const percent = screen.getByLabelText(/^Percentage to add/);
    expect(percent).toHaveValue('10');
    await expectNoAxeViolations(container);
    await user.clear(percent);
    await user.type(percent, '150');
    await user.click(screen.getByRole('button', { name: 'Save event' }));
    expect(await screen.findByText('Enter a whole number from 0 to 100.')).toBeInTheDocument();
    expect(posts).toEqual([]);

    await user.clear(percent);
    await user.type(percent, '20');
    await user.click(screen.getByRole('checkbox', { name: /Shagun rounding/ }));
    await user.click(screen.getByRole('button', { name: 'Save event' }));
    await waitFor(() => {
      expect(posts).toHaveLength(1);
    });
    expect(posts[0]?.body.rule_override).toEqual({
      kind: 'last_plus_percent',
      percent: 20,
      shagun_rounding: false,
    });
    expect(posts[0]?.key).toMatch(/^web-/);
    await findPageHeading('Neha’s wedding');
  });

  it('sends no rule for our own event (suggestions are for their events)', async () => {
    const posts: { body: Record<string, unknown>; key: string | null }[] = [];
    server.use(...handlers(posts));
    const user = userEvent.setup();
    renderRoute('/gifts/events/new', { user: signedIn() });
    await findPageHeading('Add an event');
    await user.click(await screen.findByRole('radio', { name: /Our own event/ }));
    expect(
      screen.queryByRole('radio', { name: /Use a different rule for this event/ }),
    ).not.toBeInTheDocument();
    await user.type(screen.getByLabelText(/^Name of the event/), 'Our housewarming');
    await user.click(screen.getByRole('button', { name: 'Save event' }));
    await waitFor(() => {
      expect(posts).toHaveLength(1);
    });
    expect(posts[0]?.body.side).toBe('ours');
    expect(posts[0]?.body.rule_override).toBeUndefined();
  });
});
