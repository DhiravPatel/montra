import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { FRIEND_RAVI, makeRegister, REGISTER_MINE } from '@/tests/giftRegisterFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const FRIEND = FRIEND_RAVI;
const INVITATION = 'e7e7e7e7-0000-4000-8000-0000000000aa';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function friends() {
  return http.get(`${API}/connections`, () =>
    HttpResponse.json(
      envelope([
        {
          user_id: FRIEND,
          display_name: 'Ravi',
          connection: 'friend',
          blocked_by_me: false,
          muted: false,
        },
      ]),
    ),
  );
}

const pending = {
  id: INVITATION,
  invitee: { user_id: FRIEND, display_name: 'Ravi' },
  invited_at: new Date(Date.now() - 2 * 3600_000).toISOString(),
};

describe('GiftSettingsPage', () => {
  it('invites a friend (pending until they accept) and cancels the invitation', async () => {
    let register = makeRegister();
    const puts: unknown[] = [];
    const cancels: string[] = [];
    server.use(
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(register))),
      http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
      friends(),
      http.put(`${API}/gift-register/co-editor`, async ({ request }) => {
        puts.push(await request.json());
        register = makeRegister({ version: 2, invitation: pending });
        return HttpResponse.json(envelope(register));
      }),
      http.delete(`${API}/gift-register/co-editor/invitation`, ({ request }) => {
        cancels.push(new URL(request.url).search);
        register = makeRegister({ version: 3 });
        return HttpResponse.json(envelope(register));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/gifts/settings', { user: signedIn() });
    await findPageHeading('Gift register settings');
    await expectNoAxeViolations(container);
    expect(screen.getByText(/see nothing of your register until they accept/)).toBeInTheDocument();
    await screen.findByRole('option', { name: 'Ravi' });
    await user.selectOptions(screen.getByLabelText(/^Friend/), 'Ravi');
    await user.click(screen.getByRole('button', { name: 'Invite as co-editor' }));

    // Pending: no access yet, so the co-editor is not shown.
    expect(await screen.findByText('Invitation pending to Ravi')).toBeInTheDocument();
    expect(screen.getByText(/^Sent 2 hours ago/)).toBeInTheDocument();
    expect(screen.queryByText('Ravi can see and edit this register.')).not.toBeInTheDocument();
    expect(await screen.findByText('Invitation sent to Ravi')).toBeInTheDocument();
    expect(puts).toEqual([{ user_id: FRIEND, version: 1 }]);
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Cancel invitation' }));
    expect(await screen.findByText('Invitation cancelled')).toBeInTheDocument();
    expect(cancels).toEqual(['?version=2']);
    expect(await screen.findByRole('button', { name: 'Invite as co-editor' })).toBeInTheDocument();
    expect(screen.queryByText('Invitation pending to Ravi')).not.toBeInTheDocument();
  });

  it('shows the co-editor only once they accept, and removing them ends access at once', async () => {
    let register = makeRegister({
      version: 4,
      co_editor: { user_id: FRIEND, display_name: 'Ravi', since: '2026-11-17T10:00:00Z' },
    });
    const deletes: string[] = [];
    server.use(
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(register))),
      http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
      http.delete(`${API}/gift-register/co-editor`, ({ request }) => {
        deletes.push(new URL(request.url).search);
        register = makeRegister({ version: 5 });
        return HttpResponse.json(envelope(register));
      }),
      friends(),
    );
    const user = userEvent.setup();
    renderRoute('/gifts/settings', { user: signedIn() });
    expect(await screen.findByText('Ravi can see and edit this register.')).toBeInTheDocument();
    expect(screen.getByText(/^Co-editor since .*2026$/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Invite as co-editor' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Remove co-editor' }));
    const dialog = await screen.findByRole('dialog', { name: 'Remove the co-editor?' });
    expect(within(dialog).getByText(/Their access ends at once/)).toBeInTheDocument();
    expect(within(dialog).getByText(/added by a former editor/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Remove co-editor' }));
    await waitFor(() => {
      expect(deletes).toEqual(['?version=4']);
    });
    expect(
      await screen.findByText('Co-editor removed. Their access has ended.'),
    ).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Invite as co-editor' })).toBeInTheDocument();
  });

  it('reloads the register when the invitation was answered meanwhile', async () => {
    // The friend accepted while the owner looked at the pending invitation.
    let register = makeRegister({ version: 2, invitation: pending });
    server.use(
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(register))),
      http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
      http.delete(`${API}/gift-register/co-editor/invitation`, () => {
        register = makeRegister({
          version: 3,
          co_editor: { user_id: FRIEND, display_name: 'Ravi', since: '2026-11-18T09:00:00Z' },
        });
        return HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/gifts/settings', { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Cancel invitation' }));
    expect(await screen.findByText('Ravi can see and edit this register.')).toBeInTheDocument();
    expect(screen.queryByText('Invitation pending to Ravi')).not.toBeInTheDocument();
  });

  it('explains a refused invitation (one already pending)', async () => {
    server.use(
      http.get(`${API}/gift-register`, () => HttpResponse.json(envelope(makeRegister()))),
      http.get(`${API}/gift-register/registers`, () => HttpResponse.json(envelope([]))),
      friends(),
      http.put(`${API}/gift-register/co-editor`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ code: 'co_editor_invitation_pending', message: 'Pending.' }],
          }),
          { status: 409 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/gifts/settings', { user: signedIn() });
    await screen.findByRole('option', { name: 'Ravi' });
    await user.selectOptions(screen.getByLabelText(/^Friend/), 'Ravi');
    await user.click(screen.getByRole('button', { name: 'Invite as co-editor' }));
    expect(
      await screen.findByText('An invitation is already waiting for an answer. Cancel it first.'),
    ).toBeInTheDocument();
  });

  it('lets a co-editor leave instead of managing the co-editor (access ends at once)', async () => {
    server.use(
      http.get(`${API}/gift-register`, () =>
        HttpResponse.json(
          envelope(
            makeRegister({ role: 'co_editor', owner: { user_id: FRIEND, display_name: 'Ravi' } }),
          ),
        ),
      ),
      http.get(`${API}/gift-register/registers`, () =>
        HttpResponse.json(
          envelope([
            { id: 'e1e1e1e1-0000-4000-8000-000000000009', role: 'owner', owner: { user_id: 'me' } },
            {
              id: REGISTER_MINE,
              role: 'co_editor',
              owner: { user_id: FRIEND, display_name: 'Ravi' },
            },
          ]),
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/gifts/settings?register=${REGISTER_MINE}`, { user: signedIn() });
    await findPageHeading('Gift register settings');
    expect(await screen.findByText('You’re editing Ravi’s register')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Invite as co-editor' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Leave this register' }));
    const dialog = await screen.findByRole('dialog', { name: 'Leave this register?' });
    expect(within(dialog).getByText(/Your access ends at once/)).toBeInTheDocument();
    expect(dialog.textContent).not.toMatch(/in a moment|within moments/i);
  });
});
