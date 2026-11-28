import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser, meta } from '@/tests/fixtures';
import {
  makeEvent,
  makeGift,
  makeInvitation,
  makeRegister,
  makeSeason,
  REGISTER_MINE,
} from '@/tests/giftRegisterFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function noInvitations() {
  return http.get(`${API}/gift-register/invitations`, () => HttpResponse.json(envelope([])));
}

describe('GiftsHomePage', () => {
  it('shows upcoming events, the season budget, recent entries and export', async () => {
    server.use(
      noInvitations(),
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
      http.get(`${API}/gift-register/registers`, () =>
        HttpResponse.json(
          envelope([{ id: REGISTER_MINE, role: 'owner', owner: { user_id: 'x' } }]),
        ),
      ),
      http.get(`${API}/gift-register/events`, () =>
        HttpResponse.json({ data: [makeEvent()], meta: meta() }),
      ),
      http.get(`${API}/gift-register/seasons`, () => HttpResponse.json(envelope([makeSeason()]))),
      http.get(`${API}/gift-register/gifts`, () =>
        HttpResponse.json(
          envelope([
            makeGift({ kind: 'item', estimated: true, item_name: 'Silver bowl' }),
            makeGift({
              id: 'e4e4e4e4-0000-4000-8000-0000000000cc',
              direction: 'given',
              amount: { amount: '501.00', amount_minor: 50100, currency: 'INR' },
              voided: true,
              voided_at: '2026-11-18T08:00:00Z',
              voided_by: { kind: 'you' },
              void_reason: 'Entered twice',
            }),
            makeGift({
              id: 'e4e4e4e4-0000-4000-8000-0000000000bb',
              direction: 'given',
              kind: 'item',
              estimated: true,
              item_name: 'Rocking chair',
              source: 'things_i_own',
              owned_item_id: '0e0e0e0e-0000-4000-8000-000000000001',
            }),
          ]),
        ),
      ),
    );
    const { container } = renderRoute('/gifts', { user: signedIn() });
    await findPageHeading('Gift register');
    const upcoming = await screen.findByRole('link', { name: /Neha’s wedding/ });
    expect(upcoming).toHaveAttribute('href', '/gifts/events/e3e3e3e3-0000-4000-8000-000000000001');
    expect(await screen.findByText('80 % of the budget used')).toBeInTheDocument();
    expect(await screen.findByText(/Silver bowl/)).toBeInTheDocument();
    expect(screen.getAllByText('estimated').length).toBeGreaterThan(0);
    // A gift recorded from Things I Own links back to the item (one link only).
    expect(screen.getByRole('link', { name: 'Open the item in Things I own' })).toHaveAttribute(
      'href',
      '/things-i-own/items/0e0e0e0e-0000-4000-8000-000000000001',
    );
    // A voided gift stays in the history, marked voided with its reason, with Restore.
    expect(screen.getByText('Voided')).toBeInTheDocument();
    expect(screen.getByText('Reason: Entered twice')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Restore: Given to Sharma family, ₹501.00' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Edit: Given to Sharma family, ₹501.00' }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Edit: Received from Sharma family, ₹2,101.00' }),
    ).toBeInTheDocument();
    // No invitations: no inbox banner.
    expect(screen.queryByText(/invitations? to co-edit/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Download register (CSV)' })).toBeInTheDocument();
    const nav = screen.getByRole('navigation', { name: 'Gift register' });
    expect(within(nav).getByRole('link', { name: 'Families' })).toHaveAttribute(
      'href',
      '/gifts/families',
    );
    await expectNoAxeViolations(container);
  });

  it('shows empty states without sample data', async () => {
    server.use(
      noInvitations(),
      http.get(`${API}/gift-register`, () =>
        HttpResponse.json(envelope(makeRegister({ gift_count: 0 }))),
      ),
      http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/gift-register/events`, () => HttpResponse.json({ data: [], meta: meta() })),
      http.get(`${API}/gift-register/seasons`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/gift-register/gifts`, () => HttpResponse.json(envelope([]))),
    );
    renderRoute('/gifts', { user: signedIn() });
    expect(await screen.findByText('No upcoming events')).toBeInTheDocument();
    expect(await screen.findByText('No gifts recorded yet')).toBeInTheDocument();
    expect(screen.getByText(/No season is running now/)).toBeInTheDocument();
  });

  it('points to the invitations inbox when friends invited you to co-edit', async () => {
    server.use(
      http.get(`${API}/gift-register/invitations`, () =>
        HttpResponse.json(
          envelope([
            makeInvitation(),
            makeInvitation({ id: 'e7e7e7e7-0000-4000-8000-000000000002' }),
          ]),
        ),
      ),
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
      http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/gift-register/events`, () => HttpResponse.json({ data: [], meta: meta() })),
      http.get(`${API}/gift-register/seasons`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/gift-register/gifts`, () => HttpResponse.json(envelope([]))),
    );
    renderRoute('/gifts', { user: signedIn() });
    expect(
      await screen.findByText('You have 2 invitations to co-edit a gift register'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Review invitations' })).toHaveAttribute(
      'href',
      '/gifts/invitations',
    );
  });

  it('answers not found for a register you can no longer open', async () => {
    server.use(
      noInvitations(),
      http.get(`${API}/gift-register`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
      http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
    );
    renderRoute(`/gifts?register=${REGISTER_MINE}`, { user: signedIn() });
    expect(await screen.findByText('Not found')).toBeInTheDocument();
  });
});
