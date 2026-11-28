import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { makeDetail, makePolicy, POLICY_ID, serveInsurance } from '@/tests/insuranceFixtures';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';
import { makeOwnedItem } from '@/tests/thingsIOwnFixtures';

/** Full route tree + axe at two viewports: generous when many test files run at once. */
const SLOW_PAGE_MS = 60_000;
const user = makeUser({ onboarding_completed: true });

/** The page's h1 (lazy routes can take a while to load when many test files run at once). */
function findPageHeading(name: string) {
  return screen.findByRole('heading', { level: 1, name }, { timeout: 30_000 });
}
const VEHICLE_ID = '13131313-1313-4131-8131-131313131313';

function field(name: RegExp) {
  return screen.getByLabelText(name);
}

function validation(details: { field: string; code: string }[]) {
  return HttpResponse.json(
    errorBody({
      code: 'VALIDATION_ERROR',
      message: 'Invalid.',
      details: details.map((detail) => ({ ...detail, message: 'SERVER TEXT' })),
    }),
    { status: 422 },
  );
}

describe('Add a policy', { timeout: SLOW_PAGE_MS }, () => {
  it('asks for the required fields and checks the term before sending', async () => {
    const calls = serveInsurance();
    const u = userEvent.setup();
    const { container } = renderRoute('/insurance/new', { user });
    await findPageHeading('Add a policy');
    expect(
      screen.getByText('Labels only: Montra never stores a full policy number.'),
    ).toBeVisible();
    await u.clear(field(/^Start date/));
    await u.type(field(/^Premium/), '18000');
    await u.clear(field(/^Grace days/));
    await u.type(field(/^Grace days/), '400');
    await u.click(screen.getByRole('button', { name: 'Add policy' }));
    expect(field(/^Label/)).toHaveAccessibleDescription(expect.stringContaining('Enter a label.'));
    expect(field(/^Start date/)).toHaveAccessibleDescription(
      expect.stringContaining('Enter the start date.'),
    );
    expect(field(/^How often/)).toHaveAccessibleDescription(
      expect.stringContaining('Choose how often the premium is paid.'),
    );
    expect(field(/^Grace days/)).toHaveAccessibleDescription(
      expect.stringContaining('Grace days must be a whole number from 0 to 365.'),
    );
    expect(calls.created).toHaveLength(0);
    await expectNoAxeViolations(container);
  });

  it('says the end date must not be before the start date', async () => {
    const calls = serveInsurance();
    const u = userEvent.setup();
    renderRoute('/insurance/new', { user });
    await findPageHeading('Add a policy');
    await u.type(field(/^Label/), 'Family floater');
    await u.clear(field(/^Start date/));
    await u.type(field(/^Start date/), '2026-11-10');
    await u.type(field(/^End date/), '2026-01-01');
    await u.click(screen.getByRole('button', { name: 'Add policy' }));
    expect(field(/^End date/)).toHaveAccessibleDescription(
      expect.stringContaining('The end date must be on or after the start date.'),
    );
    expect(calls.created).toHaveLength(0);
  });

  it('keeps at most the last 4 characters of the policy number and explains why', async () => {
    serveInsurance();
    const u = userEvent.setup();
    renderRoute('/insurance/new', { user });
    await findPageHeading('Add a policy');
    const ref = field(/^Last 4 characters of the policy number/);
    expect(ref).toHaveAttribute('maxLength', '4');
    expect(ref).toHaveAccessibleDescription(
      expect.stringContaining(
        'At most 4 letters or digits. Montra never stores the full policy number, so it cannot be leaked or misused.',
      ),
    );
    await u.type(ref, 'AB-12345678');
    expect(ref).toHaveValue('AB12');
  });

  it('shows health fields for a health policy and the vehicle picker for a motor policy', async () => {
    const calls = serveInsurance();
    server.use(
      http.get(`${API}/owned-items`, () =>
        HttpResponse.json(envelope([makeOwnedItem({ id: VEHICLE_ID, name: 'Swift VXi' })])),
      ),
    );
    const u = userEvent.setup();
    renderRoute('/insurance/new', { user });
    await findPageHeading('Add a policy');
    // Health is the default kind: top-up and room-rent limit are offered.
    expect(screen.getByRole('region', { name: 'Health details' })).toBeVisible();
    expect(field(/^Top-up/)).toBeVisible();
    expect(field(/^Room-rent limit/)).toBeVisible();
    expect(screen.queryByLabelText(/^Vehicle in Things I Own/)).not.toBeInTheDocument();
    await u.type(field(/^Top-up/), 'Super top-up 10 lakh');

    await u.selectOptions(field(/^Kind of policy/), 'motor');
    expect(screen.queryByRole('region', { name: 'Health details' })).not.toBeInTheDocument();
    const vehicle = field(/^Vehicle in Things I Own/);
    expect(vehicle).toHaveAccessibleDescription(
      expect.stringContaining('Links the policy to the vehicle it covers.'),
    );
    await within(vehicle).findByRole('option', { name: 'Swift VXi' });
    await u.selectOptions(vehicle, VEHICLE_ID);
    await u.type(field(/^Label/), 'Car cover');
    await u.click(screen.getByRole('button', { name: 'Add policy' }));
    await vi.waitFor(() => {
      expect(calls.created).toHaveLength(1);
    });
    const body = calls.created[0]!.body as Record<string, unknown>;
    expect(body).toMatchObject({ kind: 'motor', label: 'Car cover', owned_item_id: VEHICLE_ID });
    // A motor policy sends no health notes, even when one was typed before.
    expect(body).not.toHaveProperty('top_up_note');
  });

  it('sends the policy with an Idempotency-Key reused on a retry, then opens it', async () => {
    const calls = serveInsurance();
    let attempts = 0;
    server.use(
      http.post(`${API}/insurance/policies`, async ({ request }) => {
        attempts += 1;
        calls.created.push({
          body: await request.json(),
          key: request.headers.get('Idempotency-Key'),
        });
        if (attempts === 1) {
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
        }
        return HttpResponse.json(envelope(makeDetail()), { status: 201 });
      }),
    );
    const u = userEvent.setup();
    const { router } = renderRoute('/insurance/new', { user });
    await findPageHeading('Add a policy');
    await u.type(field(/^Label/), 'Family floater');
    await u.type(field(/^Insurer/), 'Care Health');
    await u.type(field(/^Last 4 characters/), '4321');
    await u.clear(field(/^Start date/));
    await u.type(field(/^Start date/), '2025-11-10');
    await u.type(field(/^End date/), '2026-11-09');
    await u.type(field(/^Cover/), '5,00,000');
    await u.type(field(/^Premium/), '18,000');
    await u.selectOptions(field(/^How often/), 'yearly');
    await u.type(field(/^First premium date/), '2025-11-10');
    await u.type(field(/^Who is covered/), 'Me{Enter}Asha{Enter}');
    await u.type(field(/^Nominees/), 'Asha');
    await u.type(field(/^Agent or helpline/), 'Ravi (agent)');
    await u.type(field(/^Phone/), '+91 98765 43210');
    await u.type(field(/^Room-rent limit/), '1% of cover');
    await u.click(screen.getByRole('button', { name: 'Add policy' }));
    await vi.waitFor(() => {
      expect(calls.created).toHaveLength(1);
    });
    expect((await screen.findAllByRole('alert')).length).toBeGreaterThan(0);
    await u.click(screen.getByRole('button', { name: 'Add policy' }));
    await findPageHeading('Family floater');
    expect(router.state.location.pathname).toBe(`/insurance/policies/${POLICY_ID}`);
    expect(calls.created).toHaveLength(2);
    const [first, second] = calls.created;
    expect(first!.key).toMatch(/^web-/);
    expect(second!.key).toBe(first!.key);
    expect(second!.body).toEqual({
      kind: 'health',
      label: 'Family floater',
      currency: 'INR',
      start_on: '2025-11-10',
      insurer_label: 'Care Health',
      ref_last4: '4321',
      covered_people: ['Me', 'Asha'],
      nominees: ['Asha'],
      agent_label: 'Ravi (agent)',
      agent_phone: '+91 98765 43210',
      room_rent_note: '1% of cover',
      end_on: '2026-11-09',
      cover: '500000',
      premium: '18000',
      frequency: 'yearly',
      first_due_on: '2025-11-10',
      grace_days: 30,
    });
  });

  it('puts the server’s coded errors beside the right fields in its own words', async () => {
    serveInsurance();
    server.use(
      http.post(`${API}/insurance/policies`, () =>
        validation([
          { field: 'body.ref_last4', code: 'masked_only' },
          { field: 'body.notes', code: 'contains_secret' },
          { field: 'body.agent_phone', code: 'invalid_phone' },
          { field: 'body.first_due_on', code: 'premium_after_end' },
        ]),
      ),
    );
    const u = userEvent.setup();
    const { container } = renderRoute('/insurance/new', { user });
    await findPageHeading('Add a policy');
    await u.type(field(/^Label/), 'Family floater');
    await u.type(field(/^Notes/), 'Card 4111 1111 1111 1111');
    await u.click(screen.getByRole('button', { name: 'Add policy' }));
    await vi.waitFor(() => {
      expect(field(/^Last 4 characters/)).toHaveAccessibleDescription(
        expect.stringContaining(
          'Keep only a label, or at most the last 4 letters or digits. Montra never stores a full policy number.',
        ),
      );
    });
    expect(field(/^Notes/)).toHaveAccessibleDescription(
      expect.stringContaining(
        'Never store policy, card or account numbers, CVVs, PINs, OTPs or passwords here.',
      ),
    );
    expect(field(/^Phone/)).toHaveAccessibleDescription(
      expect.stringContaining('Enter a phone number with + and the country code'),
    );
    expect(field(/^First premium date/)).toHaveAccessibleDescription(
      expect.stringContaining('The premium date must fall before the end date.'),
    );
    expect(screen.queryByText('SERVER TEXT')).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });
});

describe('Edit a policy', { timeout: SLOW_PAGE_MS }, () => {
  it('sends only the changed fields with the version, then opens the policy', async () => {
    const calls = serveInsurance({
      detail: makeDetail({ top_up_note: 'Top-up 5 lakh', notes: 'Papers in the cupboard' }),
    });
    const u = userEvent.setup();
    const { container, router } = renderRoute(`/insurance/policies/${POLICY_ID}/edit`, { user });
    await findPageHeading('Edit policy');
    const label = await screen.findByLabelText(/^Label/);
    expect(label).toHaveValue('Family floater');
    // Kind and currency are fixed; the date is the next premium.
    expect(field(/^Kind of policy/)).toBeDisabled();
    expect(field(/^Kind of policy/)).toHaveAccessibleDescription(
      expect.stringContaining('The kind cannot change after the policy is added.'),
    );
    expect(field(/^Currency/)).toBeDisabled();
    expect(field(/^Next premium date/)).toHaveValue('2026-11-10');
    expect(field(/^Top-up/)).toHaveValue('Top-up 5 lakh');
    await expectNoAxeViolations(container);

    await u.clear(label);
    await u.type(label, 'Family floater 2026');
    await u.clear(field(/^Top-up/));
    await u.type(field(/^Nominees/), '{Enter}Ravi');
    await u.click(screen.getByRole('button', { name: 'Save changes' }));
    await vi.waitFor(() => {
      expect(calls.patched).toHaveLength(1);
    });
    expect(calls.patched[0]).toEqual({
      version: 3,
      label: 'Family floater 2026',
      nominees: ['Asha', 'Ravi'],
      top_up_note: '',
    });
    await vi.waitFor(() => {
      expect(router.state.location.pathname).toBe(`/insurance/policies/${POLICY_ID}`);
    });
  });

  it('asks for the next premium date when the server needs it (next_due_required)', async () => {
    serveInsurance();
    const bodies: unknown[] = [];
    server.use(
      http.patch(`${API}/insurance/policies/:id`, async ({ request }) => {
        bodies.push(await request.json());
        return validation([{ field: 'body.next_due_on', code: 'next_due_required' }]);
      }),
    );
    const u = userEvent.setup();
    renderRoute(`/insurance/policies/${POLICY_ID}/edit`, { user });
    await findPageHeading('Edit policy');
    await u.selectOptions(await screen.findByLabelText(/^How often/), 'monthly');
    await u.click(screen.getByRole('button', { name: 'Save changes' }));
    await vi.waitFor(() => {
      expect(field(/^Next premium date/)).toHaveAccessibleDescription(
        expect.stringContaining('Enter the next premium date: the new schedule runs from it.'),
      );
    });
    expect(bodies[0]).toEqual({ version: 3, frequency: 'monthly' });
  });

  it('reloads and says so when the policy changed elsewhere (409 VERSION_CONFLICT)', async () => {
    let reads = 0;
    serveInsurance();
    server.use(
      http.get(`${API}/insurance/policies/:id`, () => {
        reads += 1;
        return HttpResponse.json(
          envelope(
            makeDetail({
              policy: makePolicy({
                version: reads === 1 ? 3 : 4,
                label: reads === 1 ? 'Family floater' : 'Floater (renamed)',
              }),
            }),
          ),
        );
      }),
      http.patch(`${API}/insurance/policies/:id`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT', message: 'Changed.' }), {
          status: 409,
        }),
      ),
    );
    const u = userEvent.setup();
    renderRoute(`/insurance/policies/${POLICY_ID}/edit`, { user });
    await findPageHeading('Edit policy');
    const label = await screen.findByLabelText(/^Label/);
    await u.type(label, ' new');
    await u.click(screen.getByRole('button', { name: 'Save changes' }));
    await vi.waitFor(() => {
      expect(reads).toBe(2);
    });
    // The form shows the policy as it is now.
    await vi.waitFor(() => {
      expect(screen.getByLabelText(/^Label/)).toHaveValue('Floater (renamed)');
    });
    const alert = screen.getByText('This policy changed elsewhere').closest('[role="alert"]')!;
    expect(alert).toHaveTextContent(
      'It was changed somewhere else. The form now shows it as it is: make your change again.',
    );
  });

  it('keeps an ended policy’s terms: only labels and notes change', async () => {
    serveInsurance({
      detail: makeDetail({
        policy: makePolicy({ status: 'matured', ended_on: '2026-11-01' }),
        actions: { ...makeDetail().actions, edit_terms: false },
      }),
    });
    renderRoute(`/insurance/policies/${POLICY_ID}/edit`, { user });
    await findPageHeading('Edit policy');
    expect(
      await screen.findByText(/This policy has ended, so its dates, cover and premium stay/),
    ).toBeVisible();
    expect(screen.queryByLabelText(/^Start date/)).not.toBeInTheDocument();
  });

  it('shows a not-found view for a policy that is not theirs', async () => {
    serveInsurance();
    server.use(
      http.get(`${API}/insurance/policies/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'Not found.' }), { status: 404 }),
      ),
    );
    renderRoute(`/insurance/policies/${POLICY_ID}/edit`, { user });
    expect(
      await screen.findByRole('heading', { level: 2, name: 'Policy not found' }),
    ).toBeVisible();
  });
});
