import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  ACCOUNT_RECORD_ID,
  ENTRY_ID,
  makeMoneyMapEntry,
  makeMoneyMapHome,
  makeMoneyMapSection,
} from '@/tests/moneyMapFixtures';
import { server } from '@/tests/msw/server';
import { createTestQueryClient, findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('MoneyMapSectionPage', () => {
  it('shows a refused secret on the field it belongs to, never echoing it', async () => {
    let section = makeMoneyMapSection();
    const bodies: unknown[] = [];
    server.use(
      http.get(`${API}/money-map/sections/insurance`, () => HttpResponse.json(envelope(section))),
      http.post(`${API}/money-map/entries`, async ({ request }) => {
        const body = (await request.json()) as { fields: Record<string, string> };
        bodies.push(body);
        if (body.fields.note?.includes('OTP')) {
          return HttpResponse.json(
            errorBody({
              code: 'VALIDATION_ERROR',
              details: [{ field: 'body.fields.note', code: 'contains_secret', message: 'secret' }],
            }),
            { status: 422 },
          );
        }
        if (body.fields.last4 && body.fields.last4.length > 4) {
          return HttpResponse.json(errorBody({ code: 'VALIDATION_ERROR' }), { status: 422 });
        }
        const entry = makeMoneyMapEntry({ fields: body.fields });
        section = makeMoneyMapSection({ entries: [entry], filled: true });
        return HttpResponse.json(envelope(entry), { status: 201 });
      }),
    );
    const events = userEvent.setup();
    const { container } = renderRoute('/money-map/sections/insurance', { user: signedIn() });
    await findPageHeading('Insurance');
    expect(await screen.findByText('Nothing here yet')).toBeVisible();
    expect(
      screen.getByText(
        'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
      ),
    ).toBeVisible();
    await expectNoAxeViolations(container);

    await events.click(screen.getByRole('button', { name: 'Add an entry' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add an entry' });
    await events.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(await within(dialog).findByText('Choose what kind it is.')).toBeVisible();
    expect(bodies).toHaveLength(0);

    await events.selectOptions(within(dialog).getByLabelText('Kind'), 'Life');
    await events.type(within(dialog).getByLabelText(/^Insurer/), 'LIC');
    // The field holds at most 4 characters, and a pasted full number keeps its
    // last 4 (a browser would keep the first 4), saying so.
    const last4 = within(dialog).getByLabelText(/^Last 4 characters/);
    expect(last4).toHaveAttribute('maxlength', '4');
    await events.click(last4);
    await events.paste('3001 2345 6789 4321');
    expect(last4).toHaveValue('4321');
    expect(last4).toHaveAccessibleDescription(
      'The last 4 letters or digits only. Only the last 4 characters were kept.',
    );
    await events.type(within(dialog).getByLabelText(/^Note for your contacts/), 'OTP: 556677');
    await events.click(within(dialog).getByRole('button', { name: 'Save' }));
    const note = within(dialog).getByLabelText(/^Note for your contacts/);
    expect(note).toHaveAccessibleDescription(
      expect.stringContaining('Never enter passwords, PINs, OTPs, CVVs'),
    );
    expect(bodies).toHaveLength(1);

    await events.clear(note);
    await events.type(note, 'Papers in the blue file');
    await events.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('heading', { name: 'Life' })).toBeVisible();
    expect(screen.getByText('Papers in the blue file')).toBeVisible();
    expect(bodies[1]).toEqual({
      section: 'insurance',
      fields: { type: 'life', institution: 'LIC', last4: '4321', note: 'Papers in the blue file' },
    });
    // The rest of the pasted number was never sent.
    expect(JSON.stringify(bodies)).not.toMatch(/3001|2345|6789/);
  });

  it('pastes what fits as it is, and drops spaces from a short paste', async () => {
    server.use(
      http.get(`${API}/money-map/sections/insurance`, () =>
        HttpResponse.json(envelope(makeMoneyMapSection())),
      ),
    );
    const events = userEvent.setup();
    renderRoute('/money-map/sections/insurance', { user: signedIn() });
    await events.click(await screen.findByRole('button', { name: 'Add an entry' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add an entry' });
    const last4 = within(dialog).getByLabelText(/^Last 4 characters/);
    await events.click(last4);
    await events.paste('AB12');
    expect(last4).toHaveValue('AB12');
    await events.clear(last4);
    await events.paste(' 43 21 ');
    expect(last4).toHaveValue('4321');
    expect(within(dialog).queryByText('Only the last 4 characters were kept.')).toBeNull();
    // A longer paste is cut to its last 4, and typing again clears the note.
    await events.clear(last4);
    await events.paste('XXXX-XXXX-9876');
    expect(last4).toHaveValue('9876');
    expect(within(dialog).getByText('Only the last 4 characters were kept.')).toBeVisible();
    await events.clear(last4);
    expect(within(dialog).queryByText('Only the last 4 characters were kept.')).toBeNull();
  });

  it('explains how to write a phone number, on the field and when it is refused', async () => {
    const bodies: unknown[] = [];
    server.use(
      http.get(`${API}/money-map/sections/people`, () =>
        HttpResponse.json(envelope(makeMoneyMapSection({ key: 'people' }))),
      ),
      http.post(`${API}/money-map/entries`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [{ field: 'body.fields.phone', code: 'invalid_phone', message: 'phone' }],
          }),
          { status: 422 },
        );
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map/sections/people', { user: signedIn() });
    await findPageHeading('People to contact');
    await events.click(await screen.findByRole('button', { name: 'Add an entry' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add an entry' });
    const phone = within(dialog).getByLabelText(/^Phone/);
    expect(phone).toHaveAccessibleDescription(
      '10 digits, or + and the country code (e.g. +91 22 2345 6789).',
    );
    // Free text refuses 9 or more digits in a row: a phone number needs + and the country code.
    expect(within(dialog).getByLabelText(/^Note for your contacts/)).toHaveAccessibleDescription(
      expect.stringContaining('Write phone numbers with + and the country code'),
    );

    await events.type(within(dialog).getByLabelText(/^Name/), 'Mr Shah');
    await events.type(phone, '022-2345 6789');
    await events.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(phone).toHaveAccessibleDescription(
        expect.stringContaining(
          'Enter 10 digits, or + and the country code (e.g. +91 22 2345 6789).',
        ),
      );
    });
    expect(bodies).toEqual([
      { section: 'people', fields: { label: 'Mr Shah', phone: '022-2345 6789' } },
    ]);
  });

  it('shows a permission state when the section is refused', async () => {
    server.use(
      http.get(`${API}/money-map/sections/insurance`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
    );
    renderRoute('/money-map/sections/insurance', { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'You don’t have access to this', level: 2 }),
    ).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Add an entry' })).not.toBeInTheDocument();
  });

  it('lists holdings from Investments as included automatically, labels only', async () => {
    server.use(
      http.get(`${API}/money-map/sections/investments`, () =>
        HttpResponse.json(
          envelope(
            makeMoneyMapSection({
              key: 'investments',
              filled: true,
              automatic: [
                {
                  kind: 'holding',
                  id: '00000000-0000-4000-8000-0000000000a1',
                  available: true,
                  name: 'SBI FD',
                  detail: 'SBI',
                  holding_type: 'fd',
                  amount: { amount: '100000.00', amount_minor: 10000000, currency: 'INR' },
                  value_basis: 'cost',
                  matures_on: '2031-11-10',
                  status: 'active',
                },
              ],
            }),
          ),
        ),
      ),
    );
    const { container } = renderRoute('/money-map/sections/investments', { user: signedIn() });
    await findPageHeading('Investments');
    expect(await screen.findByRole('heading', { name: 'Included automatically' })).toBeVisible();
    expect(screen.getByText('SBI FD')).toBeVisible();
    const line = screen.getByText(/^Fixed deposit · SBI · /);
    expect(line).toBeVisible();
    expect(line.textContent).toMatch(
      /100,000.* at cost \(no value entered yet\) · matures .*2031$/,
    );
    await expectNoAxeViolations(container);
  });

  it('answers not found for an unknown section', async () => {
    renderRoute('/money-map/sections/passwords', { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'Not found', level: 2 })).toBeVisible();
  });

  it('says not found when the API answers 404, never a raw error', async () => {
    server.use(
      http.get(`${API}/money-map/sections/insurance`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute('/money-map/sections/insurance', { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'Not found', level: 2 })).toBeVisible();
    expect(screen.getByText('It may have been removed, or the link is wrong.')).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Add an entry' })).not.toBeInTheDocument();
  });

  it('shows the start explainer when the map is not started, then the section', async () => {
    let started = false;
    server.use(
      http.get(`${API}/money-map/sections/insurance`, () =>
        started
          ? HttpResponse.json(envelope(makeMoneyMapSection()))
          : HttpResponse.json(
              errorBody({
                code: 'DOMAIN_RULE_VIOLATION',
                details: [{ code: 'money_map_not_started', message: 'Start first.' }],
              }),
              { status: 422 },
            ),
      ),
      http.post(`${API}/money-map/start`, () => {
        started = true;
        return HttpResponse.json(envelope(makeMoneyMapHome()));
      }),
    );
    const events = userEvent.setup();
    const { container } = renderRoute('/money-map/sections/insurance', { user: signedIn() });
    await findPageHeading('Insurance');
    expect(await screen.findByRole('heading', { name: 'What is never stored' })).toBeVisible();
    expect(
      screen.getByText(
        'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
      ),
    ).toBeVisible();
    await expectNoAxeViolations(container);
    await events.click(screen.getByRole('button', { name: 'Start my Money Map' }));
    expect(await screen.findByText('Nothing here yet')).toBeVisible();
  });

  it('reloads an entry changed elsewhere into the form and says so', async () => {
    let entry = makeMoneyMapEntry({ fields: { type: 'life', institution: 'LIC' } });
    const patches: { version: number; fields: Record<string, string> }[] = [];
    server.use(
      http.get(`${API}/money-map/sections/insurance`, () =>
        HttpResponse.json(envelope(makeMoneyMapSection({ entries: [entry], filled: true }))),
      ),
      http.patch(`${API}/money-map/entries/:id`, async ({ request }) => {
        const body = (await request.json()) as { version: number; fields: Record<string, string> };
        patches.push(body);
        if (body.version !== entry.version) {
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        if (body.version === 1) {
          // Edited on another device meanwhile.
          entry = makeMoneyMapEntry({
            fields: { type: 'life', institution: 'HDFC Life' },
            version: 2,
          });
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        entry = makeMoneyMapEntry({ fields: body.fields, version: body.version + 1 });
        return HttpResponse.json(envelope(entry));
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map/sections/insurance', { user: signedIn() });
    await events.click(await screen.findByRole('button', { name: 'Edit Life' }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit the entry' });
    await events.type(within(dialog).getByLabelText(/^Nominee/), 'Asha');
    await events.click(within(dialog).getByRole('button', { name: 'Save' }));

    expect(
      await within(dialog).findByText('This changed somewhere else. We’ve reloaded it: try again.'),
    ).toBeVisible();
    await waitFor(() => {
      expect(within(dialog).getByLabelText(/^Insurer/)).toHaveValue('HDFC Life');
    });
    expect(within(dialog).getByLabelText(/^Nominee/)).toHaveValue('');

    await events.type(within(dialog).getByLabelText(/^Nominee/), 'Ravi');
    await events.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Entry saved')).toBeVisible();
    expect(patches.map((patch) => patch.version)).toEqual([1, 2]);
    expect(patches[1]?.fields).toEqual({ type: 'life', institution: 'HDFC Life', nominee: 'Ravi' });
  });

  it('reloads a letter changed elsewhere and keeps saying so', async () => {
    let letter = { letter: 'Old words', version: 3 };
    const saved: number[] = [];
    server.use(
      http.get(`${API}/money-map/sections/letter`, () =>
        HttpResponse.json(envelope(makeMoneyMapSection({ key: 'letter' }))),
      ),
      http.get(`${API}/money-map/letter`, () => HttpResponse.json(envelope(letter))),
      http.put(`${API}/money-map/letter`, async ({ request }) => {
        const body = (await request.json()) as { version: number };
        saved.push(body.version);
        letter = { letter: 'Written on my phone', version: 4 };
        return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map/sections/letter', { user: signedIn() });
    const field = await screen.findByLabelText(/^Letter/);
    expect(field).toHaveAccessibleDescription(
      expect.stringContaining('Never enter passwords, PINs, OTPs'),
    );
    await events.type(field, ' and new ones');
    await events.click(screen.getByRole('button', { name: 'Save the letter' }));
    expect(
      await screen.findByText('This changed somewhere else. We’ve reloaded it: try again.'),
    ).toBeVisible();
    await waitFor(() => {
      expect(screen.getByLabelText(/^Letter/)).toHaveValue('Written on my phone');
    });
    expect(saved).toEqual([3]);
  });

  it('lists records already included and adds the chosen ones once, even after a retry', async () => {
    const other = 'f7f7f7f7-0000-4000-8000-000000000077';
    const keys: Record<string, string[]> = {};
    let failOnce = true;
    server.use(
      http.get(`${API}/money-map/sections/accounts`, () =>
        HttpResponse.json(envelope(makeMoneyMapSection({ key: 'accounts' }))),
      ),
      http.get(`${API}/money-map/sources`, () =>
        HttpResponse.json(
          envelope([
            {
              entry_id: ENTRY_ID,
              record: {
                kind: 'account',
                id: other,
                name: 'HDFC Salary',
                account_type: 'savings',
                available: true,
              },
            },
            {
              record: {
                kind: 'account',
                id: ACCOUNT_RECORD_ID,
                name: 'SBI Savings',
                account_type: 'savings',
                last_digits: '8901',
                available: true,
              },
            },
          ]),
        ),
      ),
      http.post(`${API}/money-map/entries`, async ({ request }) => {
        const body = (await request.json()) as { source_id: string };
        (keys[body.source_id] ??= []).push(request.headers.get('Idempotency-Key') ?? '');
        if (failOnce) {
          failOnce = false;
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
        }
        return HttpResponse.json(envelope(makeMoneyMapEntry({ section: 'accounts' })), {
          status: 201,
        });
      }),
    );
    const events = userEvent.setup();
    renderRoute('/money-map/sections/accounts', { user: signedIn() });
    await events.click(await screen.findByRole('button', { name: 'Pull from Montra' }));
    const dialog = await screen.findByRole('dialog', { name: 'Include records from Montra' });
    expect(
      await within(dialog).findByRole('heading', { name: 'Already in this section' }),
    ).toBeVisible();
    expect(within(dialog).getByText('HDFC Salary')).toBeVisible();
    expect(within(dialog).queryByRole('checkbox', { name: /HDFC Salary/ })).toBeNull();
    // The account type is shown in the interface language, not as a raw code.
    expect(within(dialog).getByText(/Savings account · ending 8901/)).toBeVisible();

    await events.click(within(dialog).getByRole('checkbox', { name: /SBI Savings/ }));
    await events.click(within(dialog).getByRole('button', { name: 'Include 1 record' }));
    expect(await within(dialog).findByRole('alert')).toBeVisible();
    await events.click(within(dialog).getByRole('button', { name: 'Include 1 record' }));
    expect(await screen.findByText('1 record included')).toBeVisible();
    const sent = keys[ACCOUNT_RECORD_ID] ?? [];
    expect(sent).toHaveLength(2);
    expect(sent[0]).toBe(sent[1]);
  });

  it('shows a refused secret on the letter in Hindi', async () => {
    server.use(
      http.get(`${API}/money-map/sections/letter`, () =>
        HttpResponse.json(envelope(makeMoneyMapSection({ key: 'letter' }))),
      ),
      http.get(`${API}/money-map/letter`, () =>
        HttpResponse.json(envelope({ letter: '', version: 3 })),
      ),
      http.put(`${API}/money-map/letter`, () =>
        HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [{ field: 'body.letter', code: 'contains_secret', message: 'secret' }],
          }),
          { status: 422 },
        ),
      ),
    );
    const { AppProviders } = await import('@/app/providers/AppProviders');
    const { routes } = await import('@/app/router/routes');
    const { createMemoryRouter, RouterProvider } = await import('react-router');
    const { render } = await import('@testing-library/react');
    const { testBackend } = await import('@/tests/msw/backend');
    const { CSRF_COOKIE } = await import('@/shared/api/csrf');
    testBackend.user = signedIn();
    document.cookie = `${CSRF_COOKIE}=csrf-cookie-token; path=/`;
    const router = createMemoryRouter(routes, { initialEntries: ['/money-map/sections/letter'] });
    render(
      <AppProviders queryClient={createTestQueryClient()} language="hi">
        <RouterProvider router={router} />
      </AppProviders>,
    );
    expect(
      await screen.findByText(
        'यह वसीयत या कानूनी नॉमिनेशन नहीं है। अपने बैंक और बीमा कंपनी के पास भी नॉमिनेशन अपडेट करें।',
      ),
    ).toBeVisible();
    const events = userEvent.setup();
    const field = await screen.findByLabelText(/^पत्र/);
    await events.type(field, 'PIN 4455');
    await events.click(screen.getByRole('button', { name: 'पत्र सहेजें' }));
    await waitFor(() => {
      expect(field).toHaveAccessibleDescription(
        expect.stringContaining(
          'कभी भी पासवर्ड, PIN, OTP, CVV, नेट-बैंकिंग ID, पूरे खाते, कार्ड या पॉलिसी नंबर, आधार या PAN न डालें।',
        ),
      );
    });
  });
});
