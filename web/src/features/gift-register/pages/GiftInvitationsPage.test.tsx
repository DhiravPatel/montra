import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser, meta } from '@/tests/fixtures';
import {
  FRIEND_RAVI,
  INVITATION_RAVI,
  makeInvitation,
  makeRegister,
  REGISTER_MINE,
  REGISTER_RAVI,
} from '@/tests/giftRegisterFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

/** Ravi's register as the new co-editor sees it, and the lists on its home. */
function coEditedRegisterHandlers() {
  const ravis = makeRegister({
    id: REGISTER_RAVI,
    role: 'co_editor',
    owner: { user_id: FRIEND_RAVI, display_name: 'Ravi' },
  });
  return [
    http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(ravis))),
    http.get(`${API}/gift-register/registers`, () =>
      HttpResponse.json(
        envelope([
          { id: REGISTER_MINE, role: 'owner', owner: { user_id: 'me' } },
          {
            id: REGISTER_RAVI,
            role: 'co_editor',
            owner: { user_id: FRIEND_RAVI, display_name: 'Ravi' },
          },
        ]),
      ),
    ),
    http.get(`${API}/gift-register/events`, () => HttpResponse.json({ data: [], meta: meta() })),
    http.get(`${API}/gift-register/seasons`, () => HttpResponse.json(envelope([]))),
    http.get(`${API}/gift-register/gifts`, () => HttpResponse.json(envelope([]))),
  ];
}

describe('GiftInvitationsPage (co-editor invitations inbox)', () => {
  it('accepts an invitation and opens the shared register', async () => {
    let inbox = [makeInvitation()];
    const accepted: string[] = [];
    server.use(
      http.get(`${API}/gift-register/invitations`, () => HttpResponse.json(envelope(inbox))),
      http.post(`${API}/gift-register/invitations/:id/accept`, ({ params }) => {
        accepted.push(String(params.id));
        inbox = [];
        return HttpResponse.json(
          envelope(
            makeRegister({
              id: REGISTER_RAVI,
              role: 'co_editor',
              owner: { user_id: FRIEND_RAVI, display_name: 'Ravi' },
            }),
          ),
        );
      }),
      ...coEditedRegisterHandlers(),
    );
    const user = userEvent.setup();
    const { container, router } = renderRoute('/gifts/invitations', { user: signedIn() });
    await findPageHeading('Co-editor invitations');
    const card = await screen.findByRole('article', {
      name: 'Ravi invited you to co-edit their gift register',
    });
    expect(within(card).getByText(/^Invited/)).toBeInTheDocument();
    expect(within(card).getByText(/Accept to see and edit their whole register/)).toBeVisible();
    await expectNoAxeViolations(container);

    await user.click(within(card).getByRole('button', { name: 'Accept the invitation from Ravi' }));
    await findPageHeading('Gift register');
    expect(accepted).toEqual([INVITATION_RAVI]);
    expect(router.state.location.search).toBe(`?register=${REGISTER_RAVI}`);
    expect(await screen.findByText('You’re now co-editing Ravi’s register')).toBeInTheDocument();
    expect(await screen.findByText('You’re editing Ravi’s register')).toBeInTheDocument();
  });

  it('declines after confirming, and the inbox empties', async () => {
    let inbox = [makeInvitation()];
    const declined: string[] = [];
    server.use(
      http.get(`${API}/gift-register/invitations`, () => HttpResponse.json(envelope(inbox))),
      http.post(`${API}/gift-register/invitations/:id/decline`, ({ params }) => {
        declined.push(String(params.id));
        inbox = [];
        return HttpResponse.json(envelope({}));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/gifts/invitations', { user: signedIn() });
    await user.click(
      await screen.findByRole('button', { name: 'Decline the invitation from Ravi' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Decline this invitation?' });
    expect(within(dialog).getByText(/Ravi will see that it was declined/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Decline' }));
    await waitFor(() => {
      expect(declined).toEqual([INVITATION_RAVI]);
    });
    expect(await screen.findByText('Invitation declined')).toBeInTheDocument();
    expect(await screen.findByText('No invitations')).toBeInTheDocument();
  });

  it('says so when the invitation was withdrawn meanwhile, and refreshes the list', async () => {
    let inbox = [makeInvitation()];
    server.use(
      http.get(`${API}/gift-register/invitations`, () => HttpResponse.json(envelope(inbox))),
      http.post(`${API}/gift-register/invitations/:id/accept`, () => {
        inbox = [];
        return HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ code: 'invitation_not_pending', message: 'Not pending.' }],
          }),
          { status: 409 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute('/gifts/invitations', { user: signedIn() });
    await user.click(
      await screen.findByRole('button', { name: 'Accept the invitation from Ravi' }),
    );
    expect(
      await screen.findByText('This invitation was already answered or withdrawn.'),
    ).toBeInTheDocument();
    expect(await screen.findByText('No invitations')).toBeInTheDocument();
  });

  it('explains when you are no longer friends with the owner', async () => {
    server.use(
      http.get(`${API}/gift-register/invitations`, () =>
        HttpResponse.json(envelope([makeInvitation()])),
      ),
      http.post(`${API}/gift-register/invitations/:id/accept`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ code: 'co_editor_must_be_friend', message: 'Friends only.' }],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/gifts/invitations', { user: signedIn() });
    await user.click(
      await screen.findByRole('button', { name: 'Accept the invitation from Ravi' }),
    );
    const card = screen.getByRole('article', {
      name: 'Ravi invited you to co-edit their gift register',
    });
    expect(
      await within(card).findByText(/You’re no longer friends with Ravi, so you can’t accept./),
    ).toBeInTheDocument();
    // Still pending: it can be declined.
    expect(
      screen.getByRole('button', { name: 'Decline the invitation from Ravi' }),
    ).toBeInTheDocument();
  });

  it('shows the empty state without sample data', async () => {
    server.use(http.get(`${API}/gift-register/invitations`, () => HttpResponse.json(envelope([]))));
    const { container } = renderRoute('/gifts/invitations', { user: signedIn() });
    expect(await screen.findByText('No invitations')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to the gift register' })).toHaveAttribute(
      'href',
      '/gifts',
    );
    await expectNoAxeViolations(container);
  });

  it('shows an error with a retry', async () => {
    let fail = true;
    server.use(
      http.get(`${API}/gift-register/invitations`, () =>
        fail
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope([makeInvitation()])),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/gifts/invitations', { user: signedIn() });
    expect(await screen.findByText('We couldn’t load your invitations')).toBeInTheDocument();
    fail = false;
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    expect(
      await screen.findByRole('button', { name: 'Accept the invitation from Ravi' }),
    ).toBeInTheDocument();
  });
});
