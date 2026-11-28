import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { CONTACT_ID, SNAPSHOT_ID, makeTrustedPerson } from '@/tests/moneyMapFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('MoneyMapTrustedPage', () => {
  it('shows each person’s state and never anything about their map', async () => {
    server.use(
      http.get(`${API}/money-map/trusted`, () =>
        HttpResponse.json(
          envelope([
            makeTrustedPerson({ owner_name: 'Asha Rao', status: 'invited', version: 1 }),
            makeTrustedPerson({
              contact_id: 'a0000000-0000-4000-8000-000000000002',
              owner_name: 'Meera Shah',
              state: 'released',
              snapshot_id: SNAPSHOT_ID,
              snapshot_kind: 'release',
              snapshot_at: '2026-11-18T05:00:00Z',
            }),
            makeTrustedPerson({
              contact_id: 'a0000000-0000-4000-8000-000000000003',
              owner_name: 'Vikram Rao',
              state: 'waiting',
              requested: true,
            }),
            makeTrustedPerson({
              contact_id: 'a0000000-0000-4000-8000-000000000004',
              owner_name: 'Kiran Das',
            }),
          ]),
        ),
      ),
    );
    const { container } = renderRoute('/money-map/trusted', { user: signedIn() });
    await findPageHeading('People who trust you');
    expect(await screen.findByText('Asha Rao has named you as a trusted contact.')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Accept' })).toBeVisible();
    expect(screen.getByRole('link', { name: 'Open Meera Shah’s Money Map' })).toHaveAttribute(
      'href',
      `/money-map/trusted/snapshots/${SNAPSHOT_ID}`,
    );
    expect(
      screen.getByText('You asked. Waiting for Vikram Rao’s waiting period to end.'),
    ).toBeVisible();
    // Nothing visible says nothing about the person (active, or not answering a check-in).
    expect(
      screen.getByText(
        'Nothing is visible to you now. You can ask for Kiran Das’s Money Map only if they stop answering check-ins.',
      ),
    ).toBeVisible();
    expect(screen.queryByText(/is active/)).not.toBeInTheDocument();
    // Not a legal document, here as on every Money Map screen.
    expect(
      screen.getByText(
        'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
      ),
    ).toBeVisible();
    await expectNoAxeViolations(container);
  });

  it('accepts an invitation and requests access when the person can be asked', async () => {
    let person = makeTrustedPerson({ status: 'invited', version: 1 });
    const requests: unknown[] = [];
    server.use(
      http.get(`${API}/money-map/trusted`, () => HttpResponse.json(envelope([person]))),
      http.post(`${API}/money-map/trusted/:id/accept`, async ({ params, request }) => {
        expect(params.id).toBe(CONTACT_ID);
        expect(await request.json()).toEqual({ version: 1 });
        person = makeTrustedPerson({ state: 'can_request', can_request: true });
        return HttpResponse.json(envelope(person));
      }),
      http.post(`${API}/money-map/trusted/:id/request`, async ({ request }) => {
        requests.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        person = makeTrustedPerson({ state: 'waiting', requested: true });
        return HttpResponse.json(envelope(person));
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map/trusted', { user: signedIn() });
    await events.click(await screen.findByRole('button', { name: 'Accept' }));
    expect(await screen.findByText('You’re now a trusted contact')).toBeVisible();
    expect(
      await screen.findByText(
        'Asha Rao has not answered check-ins for a while. You can request access.',
      ),
    ).toBeVisible();
    await events.click(screen.getByRole('button', { name: 'Request access' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Request access to Asha Rao’s Money Map',
    });
    await events.type(within(dialog).getByLabelText(/^Note/), 'She is in hospital');
    await events.click(within(dialog).getByRole('button', { name: 'Request access' }));
    expect(await screen.findByText('Request sent')).toBeVisible();
    expect(requests).toHaveLength(1);
    expect(requests[0]).toMatchObject({ body: { note: 'She is in hospital' } });
    expect((requests[0] as { key: string }).key).toMatch(/^web-/);
  });

  it('shows an empty state when no one has named you', async () => {
    server.use(http.get(`${API}/money-map/trusted`, () => HttpResponse.json(envelope([]))));
    renderRoute('/money-map/trusted', { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'No one yet' })).toBeVisible();
  });

  it('shows a permission state when the list is refused', async () => {
    server.use(
      http.get(`${API}/money-map/trusted`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
    );
    renderRoute('/money-map/trusted', { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'You don’t have access to this', level: 2 }),
    ).toBeVisible();
  });

  it('says when a denied contact can ask again, while someone else’s request waits', async () => {
    server.use(
      http.get(`${API}/money-map/trusted`, () =>
        HttpResponse.json(
          envelope([
            makeTrustedPerson({
              state: 'waiting',
              request_blocked_until: '2026-12-18T05:00:00Z',
            }),
          ]),
        ),
      ),
    );
    renderRoute('/money-map/trusted', { user: signedIn() });
    expect(
      await screen.findByText('Someone asked for Asha Rao’s Money Map. Waiting.'),
    ).toBeVisible();
    expect(
      screen.getByText(/^Your request was denied\. You can ask again after .*2026\.$/),
    ).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Request access' })).not.toBeInTheDocument();
  });

  it('says a contact already asked when they ask twice', async () => {
    server.use(
      http.get(`${API}/money-map/trusted`, () =>
        HttpResponse.json(
          envelope([makeTrustedPerson({ state: 'can_request', can_request: true })]),
        ),
      ),
      http.post(`${API}/money-map/trusted/:id/request`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ code: 'already_requested', message: 'Already asked.' }],
          }),
          { status: 409 },
        ),
      ),
    );
    const events = userEvent.setup();
    renderRoute('/money-map/trusted', { user: signedIn() });
    await events.click(await screen.findByRole('button', { name: 'Request access' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Request access to Asha Rao’s Money Map',
    });
    expect(within(dialog).getByLabelText(/^Note/)).toHaveAccessibleDescription(
      expect.stringContaining('Never enter passwords'),
    );
    await events.click(within(dialog).getByRole('button', { name: 'Request access' }));
    expect(
      await within(dialog).findByText('You already asked. Each contact can ask once.'),
    ).toBeVisible();
  });
});
