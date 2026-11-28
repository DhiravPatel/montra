import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import {
  KITTY_ID,
  ME,
  MEERA,
  MONEY_GROUP,
  RAVI,
  makeKittyDetail,
  meera,
  serveKitty,
} from '@/tests/kittyFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const PATH = `/groups/${MONEY_GROUP}/kitties/new`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('KittyCreatePage', () => {
  it('creates a kitty held by someone else, who must accept before collecting starts', async () => {
    const created = makeKittyDetail({
      state: 'draft',
      holder: meera(),
      holder_accepted: false,
      my_role: 'member',
    });
    serveKitty(created);
    let body: unknown = null;
    let key: string | null = null;
    server.use(
      http.post(`${API}/groups/:id/kitties`, async ({ request }) => {
        body = await request.json();
        key = request.headers.get('Idempotency-Key');
        return HttpResponse.json(envelope(created), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    const { container, router } = renderRoute(PATH, { user: signedIn() });
    await findPageHeading('New kitty');
    await user.type(await screen.findByLabelText('Name'), 'Goa trip');
    await user.selectOptions(screen.getByLabelText('Holder'), MEERA);
    expect(
      screen.getByText('Collecting starts as soon as the holder accepts.'),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText('Each member puts in'), '5000');
    await expectNoAxeViolations(container);
    await user.click(screen.getByRole('button', { name: 'Create kitty' }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/groups/${MONEY_GROUP}/kitties/${KITTY_ID}`);
    });
    expect(key).toMatch(/^web-/);
    expect(body).toMatchObject({
      name: 'Goa trip',
      currency: 'INR',
      holder_user_id: MEERA,
      pledge_method: 'equal',
      pledge_per_person: '5000.00',
      members: [{ user_id: ME }, { user_id: MEERA }, { user_id: RAVI }],
      close_rule: 'return_by_usage',
      start: true,
    });
    expect(await screen.findByText('Waiting for Meera Rao to accept')).toBeInTheDocument();
  });

  it('asks for a name and an amount before sending anything', async () => {
    serveKitty();
    let calls = 0;
    server.use(
      http.post(`${API}/groups/:id/kitties`, () => {
        calls += 1;
        return HttpResponse.json(envelope(makeKittyDetail()), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(PATH, { user: signedIn() });
    await findPageHeading('New kitty');
    await user.click(await screen.findByRole('button', { name: 'Create kitty' }));
    expect(await screen.findByText('Check the highlighted fields.')).toBeInTheDocument();
    expect(screen.getByText('Give the kitty a name.')).toBeInTheDocument();
    expect(calls).toBe(0);
  });
});
