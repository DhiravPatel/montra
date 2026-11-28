import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  CONTACT_ID,
  CONTACT_USER,
  REQUEST_ID,
  SNAPSHOT_ID,
  makeMoneyMapContact,
  makeMoneyMapHome,
  makeNotStartedHome,
} from '@/tests/moneyMapFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeFriend } from '@/tests/sharingFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

const reauthRequired = () =>
  HttpResponse.json(
    errorBody({ code: 'REAUTH_REQUIRED', message: 'Confirm your password to continue.' }),
    { status: 401 },
  );

function serveHome(home: ReturnType<typeof makeMoneyMapHome>) {
  server.use(
    http.get(`${API}/money-map`, () => HttpResponse.json(envelope(home))),
    http.get(`${API}/money-map/access-log`, () => HttpResponse.json(envelope([]))),
  );
}

async function reauthenticate(events: ReturnType<typeof userEvent.setup>) {
  const dialog = await screen.findByRole('dialog', { name: 'Confirm it’s you' });
  await events.type(within(dialog).getByLabelText('Password'), 'quiet-harbor-71');
  await events.click(within(dialog).getByRole('button', { name: 'Confirm' }));
}

describe('MoneyMapPage', () => {
  it('explains Money Map before it starts, then starts it', async () => {
    let started = false;
    server.use(
      http.get(`${API}/money-map`, () =>
        HttpResponse.json(envelope(started ? makeMoneyMapHome() : makeNotStartedHome())),
      ),
      http.get(`${API}/money-map/access-log`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/money-map/start`, () => {
        started = true;
        return HttpResponse.json(envelope(makeMoneyMapHome()));
      }),
    );
    const events = userEvent.setup();
    const { container } = renderRoute('/money-map', { user: signedIn() });
    await findPageHeading('Money Map');
    expect(await screen.findByRole('heading', { name: 'What is never stored' })).toBeVisible();
    expect(
      screen.getByText(
        'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
      ),
    ).toBeVisible();
    await expectNoAxeViolations(container);

    await events.click(screen.getByRole('button', { name: 'Start my Money Map' }));
    expect(await screen.findByText('1 of 9 sections filled (11%)')).toBeVisible();
    expect(screen.getByRole('link', { name: 'Open Insurance' })).toHaveAttribute(
      'href',
      '/money-map/sections/insurance',
    );
    await expectNoAxeViolations(container);
  });

  it('names a friend as a trusted contact after re-authentication', async () => {
    testBackend.people = [makeFriend({ user_id: CONTACT_USER, display_name: 'Ravi Kumar' })];
    let home = makeMoneyMapHome();
    let reauthenticated = false;
    const bodies: unknown[] = [];
    const keys: (string | null)[] = [];
    server.use(
      http.get(`${API}/money-map`, () => HttpResponse.json(envelope(home))),
      http.get(`${API}/money-map/access-log`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/money-map/contacts`, async ({ request }) => {
        if (!reauthenticated) return reauthRequired();
        bodies.push(await request.json());
        keys.push(request.headers.get('Idempotency-Key'));
        const contact = makeMoneyMapContact({ status: 'invited', responded_at: undefined });
        home = makeMoneyMapHome({ contacts: [contact] });
        return HttpResponse.json(envelope(contact), { status: 201 });
      }),
      http.post(`${API}/auth/reauthenticate`, () => {
        reauthenticated = true;
        return HttpResponse.json(envelope({ ok: true }));
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map', { user: signedIn() });
    await findPageHeading('Money Map');
    await events.click(await screen.findByRole('button', { name: 'Add a contact' }));
    const dialog = await screen.findByRole('dialog', { name: 'Name a trusted contact' });
    await events.click(within(dialog).getByRole('button', { name: 'Name as trusted contact' }));
    expect(await within(dialog).findByText('Choose a friend.')).toBeVisible();
    expect(within(dialog).getByText('Choose at least one section.')).toBeVisible();

    await events.selectOptions(await within(dialog).findByLabelText('Friend'), 'Ravi Kumar');
    await events.click(within(dialog).getByRole('checkbox', { name: 'Accounts' }));
    await events.click(within(dialog).getByRole('checkbox', { name: 'A letter' }));
    await events.click(within(dialog).getByRole('button', { name: 'Name as trusted contact' }));
    await reauthenticate(events);

    expect(await screen.findByText('Trusted contact named')).toBeVisible();
    expect(bodies).toEqual([{ user_id: CONTACT_USER, sections: ['accounts', 'letter'] }]);
    expect(keys[0]).toMatch(/^web-/);
    expect(await screen.findByText('Waiting for an answer')).toBeVisible();
    expect(screen.getByText('Can see: Accounts, A letter')).toBeVisible();
  });

  it('records the release consent the first time the rules are saved', async () => {
    serveHome(makeMoneyMapHome());
    const bodies: unknown[] = [];
    server.use(
      http.put(`${API}/money-map/release-settings`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(
          envelope(
            makeMoneyMapHome({
              version: 4,
              consent: {
                type: 'money_map_release',
                version: '2026-11-18',
                recorded: true,
                recorded_version: '2026-11-18',
              },
            }),
          ),
        );
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map', { user: signedIn() });
    await findPageHeading('Money Map');
    const rules = await screen.findByRole('region', { name: 'Release rules' });
    await events.click(within(rules).getByRole('radio', { name: '30 days' }));
    await events.click(within(rules).getByRole('button', { name: 'Save release rules' }));
    expect(await within(rules).findByText('Tick this to save your release rules.')).toBeVisible();
    expect(bodies).toHaveLength(0);

    await events.click(
      within(rules).getByRole('checkbox', {
        name: /I understand how release works and agree to it/,
      }),
    );
    await events.click(within(rules).getByRole('button', { name: 'Save release rules' }));
    expect(await screen.findByText('Release rules saved')).toBeVisible();
    expect(bodies).toEqual([
      {
        version: 3,
        enabled: true,
        inactivity_days: 30,
        waiting_days: 7,
        request_mode: 'any_one',
        notify_contacts: false,
        consent_version: '2026-11-18',
      },
    ]);
  });

  it('confirms, re-authenticates with the second factor, then denies a request', async () => {
    let home = makeMoneyMapHome({
      contacts: [makeMoneyMapContact()],
      release: {
        state: 'waiting_period',
        state_changed_at: '2026-11-18T05:00:00Z',
        check_ins_sent: 3,
        waiting_ends_at: '2026-11-25T05:00:00Z',
      },
      pending_requests: [
        {
          id: REQUEST_ID,
          contact_id: CONTACT_ID,
          contact_name: 'Ravi Kumar',
          status: 'pending',
          note: 'He is in hospital',
          requested_at: '2026-11-18T05:00:00Z',
        },
      ],
    });
    let reauthenticated = false;
    const reauthBodies: unknown[] = [];
    const denied: string[] = [];
    server.use(
      http.get(`${API}/money-map`, () => HttpResponse.json(envelope(home))),
      http.get(`${API}/money-map/access-log`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/money-map/requests/:id/deny`, ({ params }) => {
        if (!reauthenticated) return reauthRequired();
        denied.push(params.id as string);
        home = makeMoneyMapHome({ contacts: [makeMoneyMapContact()] });
        return HttpResponse.json(envelope(home));
      }),
      // Two-step verification is on: the password alone answers MFA_REQUIRED.
      http.post(`${API}/auth/reauthenticate`, async ({ request }) => {
        const body = (await request.json()) as { code?: string };
        reauthBodies.push(body);
        if (!body.code) {
          return HttpResponse.json(
            errorBody({ code: 'MFA_REQUIRED', message: 'Enter your code.' }),
            { status: 401 },
          );
        }
        reauthenticated = true;
        return HttpResponse.json(envelope({ ok: true }));
      }),
    );
    const events = userEvent.setup();
    const { container, baseElement } = renderRoute('/money-map', { user: signedIn() });
    await findPageHeading('Money Map');
    expect(await screen.findByText('Someone requested access to your Money Map')).toBeVisible();
    expect(screen.getByText('Release status')).toBeVisible();
    expect(screen.getByText('Their note: He is in hospital')).toBeVisible();
    await expectNoAxeViolations(container);

    await events.click(screen.getByRole('button', { name: 'Deny Ravi Kumar’s request' }));
    const confirm = await screen.findByRole('dialog', { name: 'Deny Ravi Kumar’s request?' });
    expect(confirm).toHaveAccessibleDescription(
      'Ravi Kumar is told access was not released and can’t ask again for 30 days.',
    );
    await expectNoAxeViolations(baseElement);
    await events.click(within(confirm).getByRole('button', { name: 'Deny request' }));

    const reauth = await screen.findByRole('dialog', { name: 'Confirm it’s you' });
    await events.type(within(reauth).getByLabelText('Password'), 'quiet-harbor-71');
    await events.click(within(reauth).getByRole('button', { name: 'Confirm' }));
    const code = await within(reauth).findByLabelText(/^Authenticator code/);
    await events.type(code, '123456');
    await events.click(within(reauth).getByRole('button', { name: 'Confirm' }));

    expect(await screen.findByText('Request denied')).toBeVisible();
    expect(denied).toEqual([REQUEST_ID]);
    expect(reauthBodies).toHaveLength(2);
    expect(
      screen.queryByText('Someone requested access to your Money Map'),
    ).not.toBeInTheDocument();
  });

  it('says “I’m here” was recorded', async () => {
    let home = makeMoneyMapHome({
      release: {
        state: 'check_in_pending',
        state_changed_at: '2026-11-18T05:00:00Z',
        check_ins_sent: 1,
      },
    });
    server.use(
      http.get(`${API}/money-map`, () => HttpResponse.json(envelope(home))),
      http.get(`${API}/money-map/access-log`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/money-map/check-in`, () => {
        home = makeMoneyMapHome({ version: 4 });
        return HttpResponse.json(envelope(home));
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map', { user: signedIn() });
    expect(await screen.findByText('Are you okay?')).toBeVisible();
    expect(screen.getByText('Waiting for your check-in')).toBeVisible();
    await events.click(screen.getByRole('button', { name: 'I’m here' }));
    expect(await screen.findByText('Thanks. Any pending release was cancelled.')).toBeVisible();
    expect(await screen.findByText('Nothing pending')).toBeVisible();
    expect(screen.queryByText('Are you okay?')).not.toBeInTheDocument();
  });

  it('shows what each section holds', async () => {
    serveHome(
      makeMoneyMapHome({
        sections: makeMoneyMapHome().sections.map((section) =>
          section.key === 'owed_to_me'
            ? { ...section, filled: true, entries: 0, automatic: 2 }
            : section.key === 'valuables'
              ? { ...section, relevant: false }
              : section.key === 'letter'
                ? { ...section, filled: true }
                : section,
        ),
      }),
    );
    renderRoute('/money-map', { user: signedIn() });
    const sections = await screen.findByRole('region', { name: 'Sections' });
    const item = (name: string) =>
      within(sections).getByRole('heading', { name }).closest('li') as HTMLElement;
    expect(within(item('Accounts')).getByText('1 entry')).toBeVisible();
    expect(
      within(item('Money owed to me')).getByText('0 entries · 2 kept up to date from Montra'),
    ).toBeVisible();
    expect(within(item('Valuables and documents')).getByText('Doesn’t apply to you')).toBeVisible();
    expect(within(item('A letter')).getByText('Written')).toBeVisible();
  });

  it('reloads the rules changed elsewhere and says so, never saving over them', async () => {
    let home = makeMoneyMapHome({
      consent: {
        type: 'money_map_release',
        version: '2026-11-18',
        recorded: true,
        recorded_version: '2026-11-18',
      },
    });
    const bodies: { version: number; inactivity_days: number }[] = [];
    server.use(
      http.get(`${API}/money-map`, () => HttpResponse.json(envelope(home))),
      http.get(`${API}/money-map/access-log`, () => HttpResponse.json(envelope([]))),
      http.put(`${API}/money-map/release-settings`, async ({ request }) => {
        const body = (await request.json()) as { version: number; inactivity_days: number };
        bodies.push(body);
        if (body.version === 3) {
          // Saved on another device meanwhile: 180 days.
          home = makeMoneyMapHome({
            ...home,
            version: 5,
            rules: {
              ...home.rules,
              enabled: true,
              inactivity_days: 180,
              saved_at: '2026-11-19T05:00:00Z',
            },
          });
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        home = makeMoneyMapHome({ ...home, version: 6 });
        return HttpResponse.json(envelope(home));
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map', { user: signedIn() });
    let rules = await screen.findByRole('region', { name: 'Release rules' });
    await events.click(within(rules).getByRole('radio', { name: '30 days' }));
    await events.click(within(rules).getByRole('button', { name: 'Save release rules' }));

    rules = await screen.findByRole('region', { name: 'Release rules' });
    expect(
      await within(rules).findByText('This changed somewhere else. We’ve reloaded it: try again.'),
    ).toBeVisible();
    await waitFor(() => {
      expect(
        within(screen.getByRole('region', { name: 'Release rules' })).getByRole('radio', {
          name: '180 days',
        }),
      ).toBeChecked();
    });
    expect(bodies).toHaveLength(1);

    rules = screen.getByRole('region', { name: 'Release rules' });
    await events.click(within(rules).getByRole('button', { name: 'Save release rules' }));
    expect(await screen.findByText('Release rules saved')).toBeVisible();
    expect(bodies[1]).toMatchObject({ version: 5, inactivity_days: 180 });
    expect(
      screen.queryByText('This changed somewhere else. We’ve reloaded it: try again.'),
    ).not.toBeInTheDocument();
  });

  it('shows “two contacts needed” on who can ask', async () => {
    serveHome(
      makeMoneyMapHome({
        contacts: [makeMoneyMapContact()],
        consent: {
          type: 'money_map_release',
          version: '2026-11-18',
          recorded: true,
          recorded_version: '2026-11-18',
        },
      }),
    );
    server.use(
      http.put(`${API}/money-map/release-settings`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ code: 'two_contacts_needed', message: 'Name two.' }],
          }),
          { status: 422 },
        ),
      ),
    );
    const events = userEvent.setup();
    renderRoute('/money-map', { user: signedIn() });
    const rules = await screen.findByRole('region', { name: 'Release rules' });
    await events.click(within(rules).getByRole('radio', { name: /Two contacts must both ask/ }));
    await events.click(within(rules).getByRole('button', { name: 'Save release rules' }));
    const message = 'Name at least two trusted contacts before requiring two of them to ask.';
    const group = within(rules).getByRole('group', { name: 'Who can ask' });
    await waitFor(() => {
      expect(group).toHaveAccessibleDescription(expect.stringContaining(message));
    });
  });

  it('reloads a contact changed elsewhere instead of saving over it', async () => {
    let home = makeMoneyMapHome({ contacts: [makeMoneyMapContact()] });
    const versions: number[] = [];
    let reauthenticated = false;
    server.use(
      http.get(`${API}/money-map`, () => HttpResponse.json(envelope(home))),
      http.get(`${API}/money-map/access-log`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/auth/reauthenticate`, () => {
        reauthenticated = true;
        return HttpResponse.json(envelope({ ok: true }));
      }),
      http.patch(`${API}/money-map/contacts/:id`, async ({ request }) => {
        if (!reauthenticated) return reauthRequired();
        const body = (await request.json()) as { version: number };
        versions.push(body.version);
        home = makeMoneyMapHome({
          contacts: [makeMoneyMapContact({ sections: ['insurance'], version: 3 })],
        });
        return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map', { user: signedIn() });
    const contacts = await screen.findByRole('region', { name: 'Trusted contacts' });
    await events.click(within(contacts).getByRole('button', { name: 'Change sections' }));
    const dialog = await screen.findByRole('dialog', { name: 'What Ravi Kumar can see' });
    await events.click(within(dialog).getByRole('checkbox', { name: 'Insurance' }));
    await events.click(within(dialog).getByRole('button', { name: 'Save' }));
    await reauthenticate(events);

    expect(
      await within(contacts).findByText(
        'This changed somewhere else. We’ve reloaded it: try again.',
      ),
    ).toBeVisible();
    expect(screen.queryByRole('dialog', { name: 'What Ravi Kumar can see' })).toBeNull();
    expect(await within(contacts).findByText('Can see: Insurance')).toBeVisible();
    expect(versions).toEqual([2]);
  });

  it('keeps a failed removal in its dialog', async () => {
    serveHome(makeMoneyMapHome({ contacts: [makeMoneyMapContact()] }));
    server.use(
      http.delete(`${API}/money-map/contacts/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    const events = userEvent.setup();
    renderRoute('/money-map', { user: signedIn() });
    const contacts = await screen.findByRole('region', { name: 'Trusted contacts' });
    await events.click(within(contacts).getByRole('button', { name: 'Remove' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Remove Ravi Kumar as a trusted contact?',
    });
    await events.click(within(dialog).getByRole('button', { name: 'Remove' }));
    expect(
      await within(dialog).findByText('It was not found. It may have been removed.'),
    ).toBeVisible();
  });

  it('revokes a release and says so', async () => {
    let home = makeMoneyMapHome({
      contacts: [
        makeMoneyMapContact({
          share: { kind: 'release', snapshot_id: SNAPSHOT_ID, taken_at: '2026-11-18T05:00:00Z' },
        }),
      ],
      release: {
        state: 'released',
        state_changed_at: '2026-11-18T05:00:00Z',
        check_ins_sent: 3,
        released_at: '2026-11-18T05:00:00Z',
      },
    });
    const versions: number[] = [];
    server.use(
      http.get(`${API}/money-map`, () => HttpResponse.json(envelope(home))),
      http.get(`${API}/money-map/access-log`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/money-map/revoke`, async ({ request }) => {
        versions.push(((await request.json()) as { version: number }).version);
        home = makeMoneyMapHome({ contacts: [makeMoneyMapContact()], version: 4 });
        return HttpResponse.json(envelope(home));
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map', { user: signedIn() });
    const contacts = await screen.findByRole('region', { name: 'Trusted contacts' });
    expect(await within(contacts).findByText(/^Released on .*2026$/)).toBeVisible();
    await events.click(screen.getByRole('button', { name: 'Revoke access' }));
    const dialog = await screen.findByRole('dialog', { name: 'Revoke access to your Money Map?' });
    await events.click(within(dialog).getByRole('button', { name: 'Revoke access' }));
    expect(await screen.findByText('Access revoked')).toBeVisible();
    expect(versions).toEqual([3]);
    await waitFor(() => {
      expect(screen.queryByText(/^Your Money Map was released on/)).not.toBeInTheDocument();
    });
  });

  it('warns that downloads cannot be recalled before revoking a release', async () => {
    serveHome(
      makeMoneyMapHome({
        release: {
          state: 'released',
          state_changed_at: '2026-11-18T05:00:00Z',
          check_ins_sent: 3,
          released_at: '2026-11-18T05:00:00Z',
        },
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map', { user: signedIn() });
    expect(await screen.findByText(/^Your Money Map was released on .*2026$/)).toBeVisible();
    await events.click(screen.getByRole('button', { name: 'Revoke access' }));
    const dialog = await screen.findByRole('dialog', { name: 'Revoke access to your Money Map?' });
    expect(
      within(dialog).getByText(/Copies they already downloaded can’t be recalled./),
    ).toBeVisible();
  });

  it('shows an error with a retry when the map cannot load', async () => {
    server.use(
      http.get(`${API}/money-map`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/money-map', { user: signedIn() });
    expect(await screen.findByText('We couldn’t load your Money Map')).toBeVisible();
    expect(screen.getByRole('button', { name: /Try again|Retry/ })).toBeVisible();
  });

  describe('removing a contact while two contacts must both ask', () => {
    const SWITCH =
      '“Two contacts must both ask” is on. With fewer than two contacts left, any one contact will be able to ask, and we’ll tell you.';
    const meera = makeMoneyMapContact({
      id: 'f1f1f1f1-0000-4000-8000-000000000011',
      user_id: 'f2f2f2f2-0000-4000-8000-000000000012',
      display_name: 'Meera Shah',
      status: 'invited',
      responded_at: undefined,
    });
    const kiran = makeMoneyMapContact({
      id: 'f1f1f1f1-0000-4000-8000-000000000021',
      user_id: 'f2f2f2f2-0000-4000-8000-000000000022',
      display_name: 'Kiran Das',
    });
    const twoRequired = (contacts: ReturnType<typeof makeMoneyMapContact>[]) =>
      makeMoneyMapHome({
        contacts,
        rules: { ...makeMoneyMapHome().rules, request_mode: 'two_required' },
      });

    it('says any one contact will be able to ask when fewer than two would be left', async () => {
      let home = twoRequired([makeMoneyMapContact(), meera]);
      const removed: unknown[] = [];
      server.use(
        http.get(`${API}/money-map`, () => HttpResponse.json(envelope(home))),
        http.get(`${API}/money-map/access-log`, () => HttpResponse.json(envelope([]))),
        http.delete(`${API}/money-map/contacts/:id`, ({ params, request }) => {
          removed.push({
            id: params.id,
            version: new URL(request.url).searchParams.get('version'),
          });
          // The server switched who can ask to any one contact.
          home = makeMoneyMapHome({ contacts: [meera] });
          return HttpResponse.json(envelope({}));
        }),
      );
      const events = userEvent.setup();
      const { baseElement } = renderRoute('/money-map', { user: signedIn() });
      await findPageHeading('Money Map');
      const contacts = await screen.findByRole('region', { name: 'Trusted contacts' });
      await events.click(within(contacts).getAllByRole('button', { name: 'Remove' })[0]!);
      const dialog = await screen.findByRole('dialog', {
        name: 'Remove Ravi Kumar as a trusted contact?',
      });
      expect(dialog).toHaveAccessibleDescription(
        `They lose any access at once and are told they are no longer a trusted contact. ${SWITCH}`,
      );
      await expectNoAxeViolations(baseElement);
      await events.click(within(dialog).getByRole('button', { name: 'Remove' }));
      expect(await screen.findByText('Trusted contact removed')).toBeVisible();
      expect(removed).toEqual([{ id: CONTACT_ID, version: '2' }]);
    });

    it('says nothing more while two contacts who can ask would remain', async () => {
      serveHome(twoRequired([makeMoneyMapContact(), meera, kiran]));
      const events = userEvent.setup();
      renderRoute('/money-map', { user: signedIn() });
      const contacts = await screen.findByRole('region', { name: 'Trusted contacts' });
      await events.click(within(contacts).getAllByRole('button', { name: 'Remove' })[0]!);
      const dialog = await screen.findByRole('dialog', {
        name: 'Remove Ravi Kumar as a trusted contact?',
      });
      expect(dialog).toHaveAccessibleDescription(
        'They lose any access at once and are told they are no longer a trusted contact.',
      );
      expect(within(dialog).queryByText(SWITCH)).not.toBeInTheDocument();
    });

    it('says nothing more when any one contact can already ask', async () => {
      serveHome(makeMoneyMapHome({ contacts: [makeMoneyMapContact(), meera] }));
      const events = userEvent.setup();
      renderRoute('/money-map', { user: signedIn() });
      const contacts = await screen.findByRole('region', { name: 'Trusted contacts' });
      await events.click(within(contacts).getAllByRole('button', { name: 'Remove' })[0]!);
      const dialog = await screen.findByRole('dialog', {
        name: 'Remove Ravi Kumar as a trusted contact?',
      });
      expect(within(dialog).queryByText(SWITCH)).not.toBeInTheDocument();
    });
  });
});
