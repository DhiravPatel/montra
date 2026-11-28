import type { CDPSession, Page } from '@playwright/test';
import { expect, test } from './support/test';
import { api, newUser, pageHeading, signInWithForm } from './support/session';

/**
 * Passkeys end to end (AUTH-014) with Chromium's virtual authenticator
 * (CDP WebAuthn domain): register a passkey from Security, sign out, sign in
 * with the passkey (no password), see the session counted as two-step
 * verified, then remove the passkey. Desktop project only: the ceremony is
 * the same at every viewport and the virtual authenticator is a browser
 * feature, not a layout one.
 */
test.describe.configure({ mode: 'serial' });

async function addVirtualAuthenticator(page: Page): Promise<CDPSession> {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('WebAuthn.enable');
  await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: {
      protocol: 'ctap2',
      transport: 'internal',
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
      // A synced (backed-up) passkey, like one saved to a password manager.
      defaultBackupEligibility: true,
      defaultBackupState: true,
    },
  });
  return cdp;
}

test('register a passkey, sign out, sign in with it, then remove it', async ({
  page,
}, testInfo) => {
  test.skip(
    testInfo.project.name !== 'desktop-chromium',
    'The virtual authenticator exercises the same ceremony at every viewport; it runs once, on desktop.',
  );
  test.setTimeout(180_000);
  await addVirtualAuthenticator(page);
  const user = await newUser(page, 'r10pk');

  // Register from Security (the fresh sign-in counts as re-authentication).
  await page.goto('/settings/security');
  await expect(pageHeading(page, 'Security')).toBeVisible();
  const passkeys = page.getByRole('region', { name: 'Passkeys' });
  await expect(passkeys.getByText('No passkeys yet')).toBeVisible();
  await passkeys.getByRole('button', { name: 'Add a passkey' }).click();
  const dialog = page.getByRole('dialog', { name: 'Add a passkey' });
  await dialog.getByLabel('Name').fill('E2E laptop');
  await dialog.getByRole('button', { name: 'Create passkey' }).click();
  await expect(page.getByText('Passkey “E2E laptop” added')).toBeVisible();
  await expect(passkeys.getByText('E2E laptop')).toBeVisible();
  await expect(passkeys.getByText('Syncs across your devices')).toBeVisible();
  await expect(passkeys.getByText(/not used yet/)).toBeVisible();

  // Sign out, then sign in with the passkey alone.
  // Chromium's virtual authenticator answers the email autofill's passkey
  // request (conditional UI) by itself, which would sign in before the button
  // is pressed. Report autofill as unavailable so this step tests the button.
  await page.addInitScript(() => {
    Object.defineProperty(window.PublicKeyCredential, 'isConditionalMediationAvailable', {
      configurable: true,
      value: () => Promise.resolve(false),
    });
  });
  await api(page, 'POST', '/auth/logout');
  await page.goto('/sign-in');
  await expect(pageHeading(page, 'Sign in')).toBeVisible();
  await expect(page.getByLabel('Email')).toHaveAttribute('autocomplete', 'username webauthn');
  const login = page.waitForResponse(
    (response) =>
      response.url().endsWith('/api/v1/auth/passkey') && response.request().method() === 'POST',
  );
  await page.getByRole('button', { name: 'Sign in with a passkey' }).click();
  expect((await login).status()).toBe(200);
  await expect(pageHeading(page, 'Home')).toBeVisible();

  // The passkey session counts as two-step verified; the passkey records its use.
  const session = await api<{ session: { mfa_verified: boolean }; user: { email: string } }>(
    page,
    'GET',
    '/auth/session',
  );
  expect(session.user.email).toBe(user.email);
  expect(session.session.mfa_verified).toBe(true);
  await page.goto('/settings/security');
  await expect(passkeys.getByText(/last used/)).toBeVisible();
  await expect(
    page
      .getByRole('region', { name: 'Signed-in devices' })
      .getByText('Verified with two-step verification'),
  ).toBeVisible();

  // Rename, then remove (removal needs re-authentication; the sign-in is fresh).
  await passkeys.getByRole('button', { name: 'Rename: E2E laptop' }).click();
  const rename = page.getByRole('dialog', { name: 'Rename passkey' });
  await rename.getByLabel('Name').fill('E2E key');
  await rename.getByRole('button', { name: 'Save name' }).click();
  await expect(passkeys.getByText('E2E key')).toBeVisible();
  await passkeys.getByRole('button', { name: 'Remove: E2E key' }).click();
  await page
    .getByRole('dialog', { name: 'Remove this passkey?' })
    .getByRole('button', { name: 'Remove passkey' })
    .click();
  await expect(page.getByText('Passkey “E2E key” removed')).toBeVisible();
  await expect(passkeys.getByText('No passkeys yet')).toBeVisible();

  // Without the passkey, the password still works.
  await api(page, 'POST', '/auth/logout');
  await signInWithForm(page, user);
  await expect(pageHeading(page, 'Home')).toBeVisible();
});
