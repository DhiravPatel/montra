import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  CREATION_OPTIONS,
  fakeCredential,
  installFakeWebAuthn,
  makePasskey,
  uninstallFakeWebAuthn,
} from '@/tests/webauthn';

async function openSecurity(user = makeUser({ passkey_count: 1 })) {
  renderRoute('/settings/security', { user });
  await findPageHeading('Security');
  return screen.getByRole('region', { name: 'Passkeys' });
}

describe('PasskeysCard', () => {
  afterEach(uninstallFakeWebAuthn);

  it('lists passkeys with sync status and last use, and hides "Add" in browsers without WebAuthn', async () => {
    testBackend.passkeys = [
      makePasskey(),
      makePasskey({
        id: '6e2f3d4c-5b6a-4798-8b1c-2d3e4f5a6b7c',
        nickname: 'Office key',
        backup_eligible: false,
        last_used_at: undefined,
      }),
    ];
    const card = await openSecurity();
    expect(await within(card).findByText('Work laptop')).toBeInTheDocument();
    expect(within(card).getByText('Syncs across your devices')).toBeInTheDocument();
    expect(within(card).getByText('Office key')).toBeInTheDocument();
    expect(within(card).getByText('This device only')).toBeInTheDocument();
    expect(within(card).getByText(/not used yet/)).toBeInTheDocument();
    expect(within(card).queryByRole('button', { name: 'Add a passkey' })).not.toBeInTheDocument();
    expect(within(card).getByText(/This browser doesn’t support passkeys/)).toBeInTheDocument();
    await expectNoAxeViolations(card);
  });

  it('adds a passkey: options, the browser ceremony, then the nickname is saved', async () => {
    const { create } = installFakeWebAuthn({
      create: () =>
        Promise.resolve(
          fakeCredential({
            id: 'new-cred',
            rawId: 'new-cred',
            type: 'public-key',
            response: { clientDataJSON: 'e30', attestationObject: 'AA' },
          }),
        ),
    });
    let registered: unknown = null;
    server.use(
      http.post(`${API}/me/passkeys/registration-options`, () =>
        HttpResponse.json(
          envelope({ challenge_id: 'chal-1234567890abcdef', options: CREATION_OPTIONS }),
        ),
      ),
      http.post(`${API}/me/passkeys`, async ({ request }) => {
        registered = await request.json();
        testBackend.passkeys = [makePasskey({ nickname: 'Phone' })];
        return HttpResponse.json(envelope(makePasskey({ nickname: 'Phone' })), { status: 201 });
      }),
    );
    const person = userEvent.setup();
    const card = await openSecurity(makeUser({ passkey_count: 0 }));
    expect(await within(card).findByText('No passkeys yet')).toBeInTheDocument();

    await person.click(within(card).getByRole('button', { name: 'Add a passkey' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add a passkey' });
    const name = within(dialog).getByLabelText('Name');
    await person.clear(name);
    await person.type(name, 'Phone');
    await person.click(within(dialog).getByRole('button', { name: 'Create passkey' }));

    await waitFor(() => {
      expect(registered).toMatchObject({
        challenge_id: 'chal-1234567890abcdef',
        nickname: 'Phone',
      });
    });
    expect(create).toHaveBeenCalledTimes(1);
    const options = create.mock.calls[0]?.[0];
    expect(options?.publicKey?.rp.id).toBe('localhost');
    expect(await screen.findByText('Passkey “Phone” added')).toBeInTheDocument();
    expect(await within(card).findByText('Phone')).toBeInTheDocument();
  });

  it('explains when the browser ceremony is cancelled or the device already holds a passkey', async () => {
    installFakeWebAuthn({
      create: () => Promise.reject(new DOMException('cancelled', 'NotAllowedError')),
    });
    server.use(
      http.post(`${API}/me/passkeys/registration-options`, () =>
        HttpResponse.json(
          envelope({ challenge_id: 'chal-1234567890abcdef', options: CREATION_OPTIONS }),
        ),
      ),
    );
    const person = userEvent.setup();
    const card = await openSecurity(makeUser({ passkey_count: 0 }));
    await within(card).findByText('No passkeys yet');
    await person.click(within(card).getByRole('button', { name: 'Add a passkey' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add a passkey' });
    await person.click(within(dialog).getByRole('button', { name: 'Create passkey' }));
    expect(
      await within(dialog).findByText('The passkey wasn’t created. You can try again.'),
    ).toBeInTheDocument();
  });

  it('asks to re-authenticate before registering when the session is stale', async () => {
    installFakeWebAuthn({
      create: () =>
        Promise.resolve(fakeCredential({ id: 'c', rawId: 'c', type: 'public-key', response: {} })),
    });
    let reauthenticated = false;
    server.use(
      http.post(`${API}/me/passkeys/registration-options`, () =>
        reauthenticated
          ? HttpResponse.json(
              envelope({ challenge_id: 'chal-1234567890abcdef', options: CREATION_OPTIONS }),
            )
          : HttpResponse.json(
              errorBody({ code: 'REAUTH_REQUIRED', message: 'Confirm your password to continue.' }),
              { status: 401 },
            ),
      ),
      http.post(`${API}/auth/reauthenticate`, () => {
        reauthenticated = true;
        return HttpResponse.json(envelope({ ok: true }));
      }),
      http.post(`${API}/me/passkeys`, () =>
        HttpResponse.json(envelope(makePasskey({ nickname: 'Mac' })), { status: 201 }),
      ),
    );
    const person = userEvent.setup();
    const card = await openSecurity(makeUser({ passkey_count: 0 }));
    await within(card).findByText('No passkeys yet');
    await person.click(within(card).getByRole('button', { name: 'Add a passkey' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add a passkey' });
    await person.clear(within(dialog).getByLabelText('Name'));
    await person.type(within(dialog).getByLabelText('Name'), 'Mac');
    await person.click(within(dialog).getByRole('button', { name: 'Create passkey' }));

    const reauth = await screen.findByRole('dialog', { name: 'Confirm it’s you' });
    await person.type(within(reauth).getByLabelText('Password'), 'quiet-harbor-71');
    await person.click(within(reauth).getByRole('button', { name: 'Confirm' }));
    expect(await screen.findByText('Passkey “Mac” added')).toBeInTheDocument();
  });

  it('renames and removes a passkey, and reports the last-method refusal', async () => {
    installFakeWebAuthn();
    testBackend.passkeys = [makePasskey()];
    let renamedTo: unknown = null;
    let deletes = 0;
    server.use(
      http.patch(`${API}/me/passkeys/:id`, async ({ request }) => {
        renamedTo = ((await request.json()) as { nickname: string }).nickname;
        testBackend.passkeys = [makePasskey({ nickname: 'Laptop' })];
        return HttpResponse.json(envelope(makePasskey({ nickname: 'Laptop' })));
      }),
      http.delete(`${API}/me/passkeys/:id`, () => {
        deletes += 1;
        if (deletes === 1) {
          return HttpResponse.json(
            errorBody({
              code: 'CONFLICT',
              message: 'This passkey is the only way to sign in to this account.',
              details: [{ code: 'last_sign_in_method', message: 'Set a password first.' }],
            }),
            { status: 409 },
          );
        }
        testBackend.passkeys = [];
        return HttpResponse.json(envelope({ ok: true }));
      }),
    );
    const person = userEvent.setup();
    const card = await openSecurity();
    await within(card).findByText('Work laptop');

    await person.click(within(card).getByRole('button', { name: 'Rename: Work laptop' }));
    const rename = await screen.findByRole('dialog', { name: 'Rename passkey' });
    const field = within(rename).getByLabelText('Name');
    await person.clear(field);
    await person.click(within(rename).getByRole('button', { name: 'Save name' }));
    expect(await within(rename).findByText('Give the passkey a name.')).toBeInTheDocument();
    await person.type(field, 'Laptop');
    await person.click(within(rename).getByRole('button', { name: 'Save name' }));
    await waitFor(() => {
      expect(renamedTo).toBe('Laptop');
    });
    expect(await within(card).findByText('Laptop')).toBeInTheDocument();

    await person.click(within(card).getByRole('button', { name: 'Remove: Laptop' }));
    const confirm = await screen.findByRole('dialog', { name: 'Remove this passkey?' });
    await person.click(within(confirm).getByRole('button', { name: 'Remove passkey' }));
    expect(
      await within(confirm).findByText(
        'This passkey is the only way to sign in to this account. Set a password first.',
      ),
    ).toBeInTheDocument();
    await person.click(within(confirm).getByRole('button', { name: 'Remove passkey' }));
    expect(await screen.findByText('Passkey “Laptop” removed')).toBeInTheDocument();
    expect(await within(card).findByText('No passkeys yet')).toBeInTheDocument();
  });
});
