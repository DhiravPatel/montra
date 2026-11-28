import type { Page } from '@playwright/test';
import { openPeerPage } from './support/community';
import { PASSWORD, api, navigateTo, newUser, pageHeading, type TestUser } from './support/session';
import { test as base, expect } from './support/test';

/**
 * Money Map & Trusted Contact journey (PENDING_FEATURE §8) against the local
 * Go API with two people: the owner builds a map (and is refused a secret),
 * names friend B as a trusted contact, B accepts and sees nothing yet, the
 * owner shares now, B opens the read-only copy (the view is in the owner's
 * access log), and the owner stops sharing: B loses access at once. A second
 * journey pulls an account named with a full account number into the map:
 * "Preview as {contact}" shows it masked (with a note to the owner), and
 * removing the contact takes the owner off their "People who trust you".
 * Everything goes through the UI or the API, never the database.
 *
 * `page` is the owner (A); `peer` is the contact (B) in a separate browser
 * context with the same device settings.
 * Run with: E2E_PORT=5199 PW_CHANNEL=chrome pnpm exec playwright test e2e/money-map.spec.ts --project=desktop-chromium
 */
const test = base.extend<{ peer: Page }>({
  peer: async ({ browser }, provide, testInfo) => {
    const peer = await openPeerPage(browser, testInfo);
    await provide(peer);
    await peer.context().close();
  },
});

/** A throwaway user (API sign-up, e2e.<timestamp>.map<n>@example.com), signed in on Home. */
async function person(page: Page, name: string): Promise<TestUser> {
  const user = await newUser(page, 'map', { name });
  await page.goto('/dashboard');
  await expect(pageHeading(page, 'Home')).toBeVisible();
  return user;
}

/** What an accepted contact reads while nothing is shared: nothing about the person's state. */
const nothingVisible = (name: string) =>
  `Nothing is visible to you now. You can ask for ${name}’s Money Map only if they stop answering check-ins.`;

/** Naming or removing a contact may ask for the password again (a fresh sign-in may count). */
async function confirmItsYouIfAsked(page: Page, done: ReturnType<Page['getByText']>) {
  const reauth = page.getByRole('dialog', { name: 'Confirm it’s you' });
  await expect(reauth.or(done).first()).toBeVisible({ timeout: 15_000 });
  if (await reauth.isVisible()) {
    await reauth.getByLabel('Password', { exact: true }).fill(PASSWORD);
    await reauth.getByRole('button', { name: 'Confirm' }).click();
  }
}

test('build a map, name a contact, share now, the contact views it, revoke', async ({
  page,
  peer,
}) => {
  test.setTimeout(240_000);
  const owner = await person(page, 'Asha Owner');
  const contact = await person(peer, 'Ravi Contact');

  // Friends (setup, not the subject): A asks, B's own request accepts it.
  await api(page, 'POST', '/friend-requests', { user_id: contact.id });
  await api(peer, 'POST', '/friend-requests', { user_id: owner.id });

  // A starts a Money Map from the navigation.
  await navigateTo(page, 'Money Map');
  await expect(pageHeading(page, 'Money Map')).toBeVisible();
  await expect(
    page.getByText(
      'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
    ),
  ).toBeVisible();
  await page.getByRole('button', { name: 'Start my Money Map' }).click();
  await expect(page.getByText(/^0 of 9 sections filled/)).toBeVisible();

  // A adds an insurance policy; a note holding an OTP is refused on its field.
  await page.getByRole('link', { name: 'Open Insurance', exact: true }).click();
  await expect(pageHeading(page, 'Insurance')).toBeVisible();
  await page.getByRole('button', { name: 'Add an entry' }).click();
  const add = page.getByRole('dialog', { name: 'Add an entry' });
  await add.getByLabel('Kind', { exact: true }).selectOption({ label: 'Life' });
  await add.getByLabel(/^Insurer/).fill('LIC');
  await add.getByLabel(/^Last 4 characters/).fill('4321');
  await add.getByLabel(/^Note for your contacts/).fill('OTP: 556677');
  await add.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(
    add.getByText(/^Never enter passwords, PINs, OTPs, CVVs, net-banking IDs/).first(),
  ).toBeVisible();
  await add.getByLabel(/^Note for your contacts/).fill('Policy papers in the blue file');
  await add.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(add).toBeHidden();
  await expect(page.getByRole('heading', { name: 'Life', exact: true })).toBeVisible();
  await expect(page.getByText('Policy papers in the blue file')).toBeVisible();

  // A names friend B, who may see insurance only.
  await page.getByRole('link', { name: 'Back to Money Map' }).first().click();
  await expect(pageHeading(page, 'Money Map')).toBeVisible();
  await page.getByRole('button', { name: 'Add a contact' }).click();
  const nominate = page.getByRole('dialog', { name: 'Name a trusted contact' });
  await nominate.getByLabel('Friend', { exact: true }).selectOption({ label: 'Ravi Contact' });
  await nominate.getByRole('checkbox', { name: 'Insurance', exact: true }).check();
  await nominate.getByRole('button', { name: 'Name as trusted contact' }).click();
  await expect(nominate).toBeHidden();
  const contacts = page.getByRole('region', { name: 'Trusted contacts' });
  await expect(contacts.getByText('Waiting for an answer')).toBeVisible();

  // B sees A's name only, accepts, and still sees nothing.
  await peer.goto('/money-map/trusted');
  await expect(pageHeading(peer, 'People who trust you')).toBeVisible();
  await expect(peer.getByText('Asha Owner has named you as a trusted contact.')).toBeVisible();
  await expect(peer.getByText('Policy papers in the blue file')).toHaveCount(0);
  await peer.getByRole('button', { name: 'Accept', exact: true }).click();
  await expect(peer.getByText(nothingVisible('Asha Owner'))).toBeVisible();
  await expect(peer.getByText(/is active/)).toHaveCount(0);
  await expect(peer.getByRole('link', { name: 'Open Asha Owner’s Money Map' })).toHaveCount(0);

  // A shares now with B.
  await page.reload();
  await expect(contacts.getByText('Accepted', { exact: true })).toBeVisible();
  await contacts.getByRole('button', { name: 'Share now', exact: true }).click();
  const share = page.getByRole('dialog', { name: 'Share your Money Map with Ravi Contact now?' });
  await share.getByRole('button', { name: 'Share now', exact: true }).click();
  await expect(contacts.getByText('Shared now', { exact: true })).toBeVisible();

  // B opens the read-only copy: only insurance, with the snapshot date.
  await peer.reload();
  await peer.getByRole('link', { name: 'Open Asha Owner’s Money Map' }).click();
  await expect(pageHeading(peer, 'Asha Owner’s Money Map')).toBeVisible();
  await expect(peer.getByText(/^Snapshot as of /)).toBeVisible();
  await expect(peer.getByText('Policy papers in the blue file')).toBeVisible();
  await expect(peer.getByRole('button', { name: 'Download PDF' })).toBeVisible();
  const snapshotUrl = peer.url();

  // A sees the view in the access log, then stops sharing.
  await page.reload();
  const log = page.getByRole('region', { name: 'Access log' });
  await expect(log.getByText('Ravi Contact viewed your Money Map')).toBeVisible();
  await contacts.getByRole('button', { name: 'Stop sharing' }).click();
  await expect(contacts.getByText('Shared now', { exact: true })).toHaveCount(0);

  // B loses access at once.
  await peer.goto(snapshotUrl);
  await expect(peer.getByRole('heading', { name: 'This copy is not available' })).toBeVisible();
  await expect(peer.getByText('Policy papers in the blue file')).toHaveCount(0);
});

test('preview as a contact masks a full account number, then removing the contact', async ({
  page,
  peer,
}) => {
  test.setTimeout(240_000);
  const owner = await person(page, 'Meera Owner');
  const contact = await person(peer, 'Kabir Contact');

  // Setup (not the subject): friends, an account whose name holds a full
  // account number (Montra accounts may be named anything), a started map.
  await api(page, 'POST', '/friend-requests', { user_id: contact.id });
  await api(peer, 'POST', '/friend-requests', { user_id: owner.id });
  await api(page, 'POST', '/accounts', {
    name: 'SBI 30012345678901',
    account_type: 'savings',
    currency: 'INR',
    opening_balance: '0',
  });
  await api(page, 'POST', '/money-map/start');

  // A pulls the account into Accounts; A's own editor shows its name as it is.
  await page.goto('/money-map');
  await expect(pageHeading(page, 'Money Map')).toBeVisible();
  await page.getByRole('link', { name: 'Open Accounts', exact: true }).click();
  await expect(pageHeading(page, 'Accounts')).toBeVisible();
  await page.getByRole('button', { name: 'Pull from Montra' }).click();
  const pull = page.getByRole('dialog', { name: 'Include records from Montra' });
  await pull.getByRole('checkbox', { name: 'SBI 30012345678901', exact: true }).check();
  await pull.getByRole('button', { name: 'Include 1 record', exact: true }).click();
  await expect(pull).toBeHidden();
  await expect(
    page.getByRole('heading', { name: 'SBI 30012345678901', exact: true }),
  ).toBeVisible();

  // A names friend B, who may see Accounts; B accepts and sees nothing.
  await page.getByRole('link', { name: 'Back to Money Map' }).first().click();
  await expect(pageHeading(page, 'Money Map')).toBeVisible();
  await page.getByRole('button', { name: 'Add a contact' }).click();
  const nominate = page.getByRole('dialog', { name: 'Name a trusted contact' });
  await nominate.getByLabel('Friend', { exact: true }).selectOption({ label: 'Kabir Contact' });
  await nominate.getByRole('checkbox', { name: 'Accounts', exact: true }).check();
  await nominate.getByRole('button', { name: 'Name as trusted contact' }).click();
  await confirmItsYouIfAsked(page, page.getByText('Trusted contact named'));
  await expect(nominate).toBeHidden();
  const contacts = page.getByRole('region', { name: 'Trusted contacts' });
  await expect(contacts.getByText('Waiting for an answer')).toBeVisible();

  await peer.goto('/money-map/trusted');
  await expect(pageHeading(peer, 'People who trust you')).toBeVisible();
  await expect(peer.getByText('Meera Owner has named you as a trusted contact.')).toBeVisible();
  await peer.getByRole('button', { name: 'Accept', exact: true }).click();
  await expect(peer.getByText(nothingVisible('Meera Owner'))).toBeVisible();

  // A previews B's copy: the number keeps its last 4 only, and A is told why.
  await page.reload();
  await expect(contacts.getByText('Accepted', { exact: true })).toBeVisible();
  await contacts.getByRole('link', { name: 'Preview what Kabir Contact would see' }).click();
  await expect(pageHeading(page, 'Preview as Kabir Contact')).toBeVisible();
  const copy = page.getByRole('article', { name: 'Meera Owner’s Money Map' });
  await expect(copy.getByText('SBI ••••8901', { exact: true })).toBeVisible();
  await expect(page.getByText('Some text is masked', { exact: true })).toBeVisible();
  await expect(
    page.getByText(
      'Some text looked like a full account or card number, a password or an ID, so it is masked (••••) here and in every copy.',
    ),
  ).toBeVisible();
  await expect(
    copy
      .getByRole('region', { name: 'Accounts' })
      .getByText('Some text in this section is masked.'),
  ).toBeVisible();
  await expect(page.locator('body')).not.toContainText('30012345678901');

  // A removes B as a trusted contact.
  await page.getByRole('link', { name: 'Back to Money Map' }).first().click();
  await expect(pageHeading(page, 'Money Map')).toBeVisible();
  await contacts.getByRole('button', { name: 'Remove', exact: true }).click();
  const remove = page.getByRole('dialog', { name: 'Remove Kabir Contact as a trusted contact?' });
  await remove.getByRole('button', { name: 'Remove', exact: true }).click();
  await confirmItsYouIfAsked(page, page.getByText('Trusted contact removed'));
  await expect(remove).toBeHidden();
  await expect(contacts.getByText('No trusted contacts yet.')).toBeVisible();

  // B's "People who trust you" no longer lists A.
  await peer.reload();
  await expect(pageHeading(peer, 'People who trust you')).toBeVisible();
  await expect(peer.getByRole('heading', { name: 'No one yet' })).toBeVisible();
  await expect(peer.getByText('Meera Owner')).toHaveCount(0);
});

/*
 * The same screens against a mocked API (page.route): nothing reaches the Go
 * API or the database. Covers what a live stack cannot stage on demand: a
 * release with its access log and Revoke, a request denied after
 * re-authentication with the second factor, release rules changed elsewhere,
 * and the watermarked PDF download, at 200 % text with high contrast and
 * reduced motion.
 */
test.describe('with a mocked API', () => {
  const SNAPSHOT = '44444444-4444-4444-8444-444444444444';
  const CONTACT = '11111111-1111-4111-8111-111111111111';
  const REQUEST = '66666666-6666-4666-8666-666666666666';
  const meta = { request_id: 'e2e-mock', timestamp: '2026-11-19T06:00:00Z' };
  const json = (data: unknown, status = 200) => ({
    status,
    contentType: 'application/json',
    body: JSON.stringify(status < 400 ? { data, meta } : data),
  });
  const failure = (code: string, details: unknown[] = []) => ({
    error: { code, message: 'Request failed.', details, request_id: 'e2e-mock' },
  });
  const sections = [
    'accounts',
    'insurance',
    'investments',
    'liabilities',
    'owed_to_me',
    'recurring',
    'valuables',
    'people',
    'letter',
  ].map((key) => ({ key, relevant: true, filled: false, entries: 0, automatic: 0 }));
  const contact = {
    id: CONTACT,
    user_id: '22222222-2222-4222-8222-222222222222',
    display_name: 'Ravi Kumar',
    status: 'accepted',
    sections: ['insurance'],
    invited_at: '2026-11-01T05:00:00Z',
    responded_at: '2026-11-01T06:00:00Z',
    version: 2,
  };
  const home = (overrides: Record<string, unknown> = {}) => ({
    started: true,
    sections,
    completeness: { filled: 0, relevant: 9, percent: 0 },
    letter_written: false,
    rules: {
      enabled: true,
      inactivity_days: 90,
      waiting_days: 7,
      request_mode: 'any_one',
      notify_contacts: false,
      check_ins: 3,
      grace_days: 14,
      saved_at: '2026-11-01T05:00:00Z',
    },
    consent: {
      type: 'money_map_release',
      version: '2026-11-18',
      recorded: true,
      recorded_version: '2026-11-18',
    },
    release: { state: 'active_owner', state_changed_at: '2026-11-01T05:00:00Z', check_ins_sent: 0 },
    contacts: [contact],
    pending_requests: [],
    disclaimer:
      'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
    version: 3,
    ...overrides,
  });

  interface Mock {
    home: ReturnType<typeof home>;
    reauthenticated: boolean;
    reauthBodies: { code?: string }[];
    denied: string[];
    rules: { version: number; inactivity_days: number }[];
    revoked: number[];
    pdf: number;
  }

  async function mockApi(page: Page, start: ReturnType<typeof home>): Promise<Mock> {
    const mock: Mock = {
      home: start,
      reauthenticated: false,
      reauthBodies: [],
      denied: [],
      rules: [],
      revoked: [],
      pdf: 0,
    };
    const user = {
      id: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
      email: 'mock@example.com',
      email_verified: true,
      display_name: 'Asha Rao',
      locale: 'en-IN',
      timezone: 'Asia/Kolkata',
      base_currency: 'INR',
      mfa_enabled: false,
      has_password: true,
      passkey_count: 0,
      onboarding_completed: true,
      platform_role: 'user',
      created_at: '2026-10-01T08:30:00Z',
    };
    const session = {
      id: '3f1c2d4e-5b6a-4c7d-8e9f-0a1b2c3d4e5f',
      client_kind: 'web',
      device_name: 'Chrome',
      created_at: '2026-11-01T09:00:00Z',
      last_seen_at: '2026-11-19T05:55:00Z',
    };
    const reauthRequired = json(failure('REAUTH_REQUIRED'), 401);
    // Registered after the fixture's read-retry route, so it answers first.
    await page.route('**/api/v1/**', async (route) => {
      const request = route.request();
      const path = new URL(request.url()).pathname.replace(/^\/api\/v1/, '');
      const method = request.method();
      const body = request.postDataJSON() as Record<string, unknown> | null;
      if (path === '/auth/session') {
        await route.fulfill(json({ status: 'authenticated', user, session, csrf_token: 'mock' }));
      } else if (path === '/auth/reauthenticate') {
        mock.reauthBodies.push(body as { code?: string });
        // Two-step verification is on: the password alone is not enough.
        if (!body?.code) {
          await route.fulfill(json(failure('MFA_REQUIRED'), 401));
          return;
        }
        mock.reauthenticated = true;
        await route.fulfill(json({ ok: true }));
      } else if (path === '/money-map' && method === 'GET') {
        await route.fulfill(json(mock.home));
      } else if (path === '/money-map/access-log') {
        await route.fulfill(
          json([
            {
              id: '55555555-5555-4555-8555-555555555555',
              action: 'downloaded',
              actor_name: 'Ravi Kumar',
              actor_is_me: false,
              at: '2026-11-18T07:00:00Z',
            },
          ]),
        );
      } else if (path === `/money-map/requests/${REQUEST}/deny`) {
        if (!mock.reauthenticated) {
          await route.fulfill(reauthRequired);
          return;
        }
        mock.denied.push(REQUEST);
        mock.home = home();
        await route.fulfill(json(mock.home));
      } else if (path === '/money-map/release-settings') {
        const rules = body as { version: number; inactivity_days: number };
        mock.rules.push(rules);
        if (rules.version === 3) {
          // Saved on another device meanwhile.
          mock.home = home({
            version: 5,
            rules: { ...mock.home.rules, inactivity_days: 180 },
          });
          await route.fulfill(json(failure('VERSION_CONFLICT'), 409));
          return;
        }
        mock.home = home({ version: 6, rules: { ...mock.home.rules, ...rules } });
        await route.fulfill(json(mock.home));
      } else if (path === '/money-map/revoke') {
        mock.revoked.push((body as { version: number }).version);
        mock.home = home({ version: 4 });
        await route.fulfill(json(mock.home));
      } else if (path === `/money-map/snapshots/${SNAPSHOT}`) {
        await route.fulfill(
          json({
            owner_name: 'Meera Shah',
            kind: 'release',
            snapshot_at: '2026-11-18T05:00:00Z',
            disclaimer: 'This is not a will or a legal nomination.',
            masked: false,
            sections: [
              {
                key: 'insurance',
                masked: false,
                items: [{ fields: { type: 'life', institution: 'LIC', last4: '4321' } }],
              },
            ],
          }),
        );
      } else if (path === `/money-map/snapshots/${SNAPSHOT}/pdf`) {
        mock.pdf += 1;
        await route.fulfill({ status: 200, contentType: 'application/pdf', body: '%PDF-1.7\n' });
      } else if (
        method === 'GET' &&
        /^\/(notifications|accounts|categories|currencies|connections)\b/.test(path)
      ) {
        await route.fulfill(json([]));
      } else if (method === 'GET') {
        await route.fulfill(json(failure('NOT_FOUND'), 404));
      } else {
        // Nothing else may be written, even by accident.
        await route.fulfill(json(failure('FORBIDDEN'), 403));
      }
    });
    return mock;
  }

  /**
   * Nothing on the Money Map page sticks out sideways: everything in the main
   * area reflows (a strip that scrolls on its own, like the tabs, is fine).
   */
  async function expectContentReflows(page: Page) {
    const offenders = await page.evaluate(() => {
      const main = document.querySelector('main');
      if (!main) return ['no main'];
      const edge = main.getBoundingClientRect().right + 1;
      const scrolls = (element: Element) => {
        for (let node = element.parentElement; node && node !== main; node = node.parentElement) {
          if (getComputedStyle(node).overflowX !== 'visible') return true;
        }
        return false;
      };
      return Array.from(main.querySelectorAll<HTMLElement>('*'))
        .filter((element) => element.getBoundingClientRect().right > edge && !scrolls(element))
        .map((element) => element.outerHTML.slice(0, 80));
    });
    expect(offenders).toEqual([]);
  }

  test('a released map shows when, who downloaded it, and Revoke at 200 % text', async ({
    page,
  }) => {
    const mock = await mockApi(
      page,
      home({
        contacts: [
          {
            ...contact,
            share: { kind: 'release', snapshot_id: SNAPSHOT, taken_at: '2026-11-18T05:00:00Z' },
          },
        ],
        release: {
          state: 'released',
          state_changed_at: '2026-11-18T05:00:00Z',
          check_ins_sent: 3,
          released_at: '2026-11-18T05:00:00Z',
        },
      }),
    );
    // High contrast and reduced motion, as a person may have them set.
    await page.emulateMedia({ forcedColors: 'active', reducedMotion: 'reduce' });
    await page.goto('/money-map');
    await expect(pageHeading(page, 'Money Map')).toBeVisible();
    await page.addStyleTag({ content: 'html { font-size: 200% !important; }' });
    await expect(page.getByText(/^Your Money Map was released on /)).toBeVisible();
    const log = page.getByRole('region', { name: 'Access log' });
    await expect(log.getByText('Ravi Kumar downloaded a PDF copy')).toBeVisible();
    await expectContentReflows(page);

    await page.getByRole('button', { name: 'Revoke access', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: 'Revoke access to your Money Map?' });
    await expect(
      dialog.getByText(/Copies they already downloaded can’t be recalled/),
    ).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused();
    await dialog.getByRole('button', { name: 'Revoke access', exact: true }).click();
    await expect(page.getByRole('status').filter({ hasText: 'Access revoked' })).toHaveCount(1);
    await expect(page.getByText(/^Your Money Map was released on /)).toHaveCount(0);
    expect(mock.revoked).toEqual([3]);
  });

  test('denying a request asks for the password and the code, then retries', async ({ page }) => {
    const mock = await mockApi(
      page,
      home({
        release: {
          state: 'waiting_period',
          state_changed_at: '2026-11-18T05:00:00Z',
          check_ins_sent: 3,
          waiting_ends_at: '2026-11-25T05:00:00Z',
        },
        pending_requests: [
          {
            id: REQUEST,
            contact_id: CONTACT,
            contact_name: 'Ravi Kumar',
            status: 'pending',
            requested_at: '2026-11-18T05:00:00Z',
          },
        ],
      }),
    );
    await page.goto('/money-map');
    await expect(page.getByText('Someone requested access to your Money Map')).toBeVisible();
    await page.getByRole('button', { name: 'Deny Ravi Kumar’s request', exact: true }).click();
    const confirm = page.getByRole('dialog', { name: 'Deny Ravi Kumar’s request?' });
    await confirm.getByRole('button', { name: 'Deny request', exact: true }).click();
    const reauth = page.getByRole('dialog', { name: 'Confirm it’s you' });
    await reauth.getByLabel('Password', { exact: true }).fill('quiet-harbor-71');
    await reauth.getByRole('button', { name: 'Confirm', exact: true }).click();
    await reauth.getByLabel(/^Authenticator code/).fill('123456');
    await reauth.getByRole('button', { name: 'Confirm', exact: true }).click();
    await expect(page.getByRole('status').filter({ hasText: 'Request denied' })).toHaveCount(1);
    await expect(page.getByText('Someone requested access to your Money Map')).toHaveCount(0);
    expect(mock.denied).toEqual([REQUEST]);
    expect(mock.reauthBodies).toHaveLength(2);
  });

  test('release rules changed elsewhere are reloaded, never overwritten', async ({ page }) => {
    const mock = await mockApi(page, home());
    await page.goto('/money-map');
    const rules = page.getByRole('region', { name: 'Release rules', exact: true });
    await rules.getByRole('radio', { name: '30 days', exact: true }).check();
    await rules.getByRole('button', { name: 'Save release rules', exact: true }).click();
    await expect(
      rules.getByText('This changed somewhere else. We’ve reloaded it: try again.'),
    ).toBeVisible();
    await expect(rules.getByRole('radio', { name: '180 days', exact: true })).toBeChecked();
    expect(mock.rules).toEqual([expect.objectContaining({ version: 3, inactivity_days: 30 })]);
  });

  test('a contact downloads the watermarked PDF as a file', async ({ page }) => {
    const mock = await mockApi(page, home());
    await page.goto(`/money-map/trusted/snapshots/${SNAPSHOT}`);
    await expect(pageHeading(page, 'Meera Shah’s Money Map')).toBeVisible();
    await expect(page.getByText(/^Snapshot as of /)).toBeVisible();
    await expect(
      page
        .getByText(
          'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
        )
        .first(),
    ).toBeVisible();
    const download = page.waitForEvent('download');
    await page.getByRole('button', { name: 'Download PDF', exact: true }).click();
    expect((await download).suggestedFilename()).toMatch(/^money-map-\d{4}-\d{2}-\d{2}\.pdf$/);
    await expect(page.getByRole('status').filter({ hasText: 'PDF downloaded' })).toHaveCount(1);
    expect(mock.pdf).toBe(1);
  });
});
