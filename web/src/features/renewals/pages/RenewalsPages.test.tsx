import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { RenewalDocument } from '../types';

const PASSPORT = '7a1b2c3d-1111-4111-8111-000000000001';
const PUC = '7a1b2c3d-1111-4111-8111-000000000002';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function makeDocument(overrides: Partial<RenewalDocument> = {}): RenewalDocument {
  return {
    id: PASSPORT,
    kind: 'passport',
    label: 'Asha’s passport',
    holder_label: 'Asha',
    ref_last4: 'Z567',
    issued_on: '2017-01-11',
    expires_on: '2027-01-10',
    days_left: 19,
    state: 'due_soon',
    remind_days_before: 30,
    reminders_on: true,
    renewal_note: 'Passport Seva Kendra, Pune',
    archived: false,
    version: 1,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  };
}

// Load the lazy route modules once up front so a cold transform cannot outlast the query timeouts.
beforeAll(async () => {
  await Promise.all([
    import('./RenewalsPage'),
    import('./RenewalNewPage'),
    import('./RenewalPage'),
    import('./RenewalEditPage'),
  ]);
});

describe('RenewalsPage', () => {
  it('lists documents soonest first with their state, and switches to archived ones', async () => {
    const asked: string[] = [];
    server.use(
      http.get(`${API}/renewals`, ({ request }) => {
        const show = new URL(request.url).searchParams.get('show') ?? '';
        asked.push(show);
        return HttpResponse.json(
          envelope(
            show === 'archived'
              ? [
                  makeDocument({
                    id: PUC,
                    kind: 'puc',
                    label: 'Old car PUC',
                    state: 'archived',
                    archived: true,
                  }),
                ]
              : [
                  makeDocument({
                    id: PUC,
                    kind: 'puc',
                    label: 'Car PUC',
                    holder_label: undefined,
                    ref_last4: undefined,
                    expires_on: '2026-12-20',
                    days_left: -2,
                    state: 'expired',
                  }),
                  makeDocument(),
                ],
          ),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/renewals', { user: signedIn() });
    await findPageHeading('Renewals');

    expect(await screen.findByText('2 documents need attention.')).toBeInTheDocument();
    const puc = screen.getByRole('link', { name: /Car PUC/ });
    const passport = screen.getByRole('link', { name: /Asha’s passport/ });
    // Soonest first.
    expect(puc.compareDocumentPosition(passport) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(puc).toHaveTextContent('Expired');
    expect(puc).toHaveTextContent('Expired 2 days ago');
    expect(passport).toHaveTextContent('Passport · Asha · Ending Z567');
    expect(passport).toHaveTextContent('Renew soon');
    expect(passport).toHaveTextContent('Expires in 19 days');
    expect(passport).toHaveAttribute('href', `/renewals/${PASSPORT}`);
    expect(screen.getByRole('link', { name: 'Current' })).toHaveAttribute('aria-current', 'page');
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('link', { name: 'Archived' }));
    expect(await screen.findByText('Old car PUC')).toBeInTheDocument();
    expect(asked).toEqual(['current', 'archived']);
  });

  it('invites adding the first document', async () => {
    server.use(http.get(`${API}/renewals`, () => HttpResponse.json(envelope([]))));
    renderRoute('/renewals', { user: signedIn() });
    expect(await screen.findByText('No documents yet')).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Add document' })[0]).toHaveAttribute(
      'href',
      '/renewals/new',
    );
  });
});

describe('RenewalNewPage', () => {
  it('checks the form, sends an Idempotency-Key, shows a refused number and opens the new document', async () => {
    const bodies: unknown[] = [];
    const keys: (string | null)[] = [];
    let refuse = true;
    server.use(
      http.post(`${API}/renewals`, async ({ request }) => {
        bodies.push(await request.json());
        keys.push(request.headers.get('Idempotency-Key'));
        if (refuse) {
          refuse = false;
          return HttpResponse.json(
            errorBody({
              code: 'VALIDATION_ERROR',
              details: [{ field: 'body.label', code: 'masked_only', message: 'x' }],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(envelope(makeDocument({ kind: 'puc', label: 'Car PUC' })), {
          status: 201,
        });
      }),
      http.get(`${API}/renewals/${PASSPORT}`, () =>
        HttpResponse.json(envelope(makeDocument({ kind: 'puc', label: 'Car PUC' }))),
      ),
    );
    const user = userEvent.setup();
    const { router } = renderRoute('/renewals/new', { user: signedIn() });
    await findPageHeading('Add a document');

    await user.click(screen.getByRole('button', { name: 'Add document' }));
    expect(await screen.findByText('Name the document.')).toBeInTheDocument();
    expect(screen.getByText('Enter the expiry date.')).toBeInTheDocument();
    expect(bodies).toHaveLength(0);

    await user.selectOptions(screen.getByLabelText('Kind of document'), 'puc');
    await user.type(screen.getByLabelText('Name'), 'MH12AB1234');
    await user.type(screen.getByLabelText(/^Last 4 characters/), 'mh-12ab1234');
    expect(screen.getByLabelText(/^Last 4 characters/)).toHaveValue('1234');
    await user.type(screen.getByLabelText('Expires on'), '2027-01-10');
    await user.selectOptions(screen.getByLabelText('First reminder'), '15');
    await user.click(screen.getByRole('button', { name: 'Add document' }));

    expect(
      await screen.findAllByText(
        'Keep only a name here. Montra never stores a document number; add its last 4 characters instead.',
      ),
    ).not.toHaveLength(0);
    await user.clear(screen.getByLabelText('Name'));
    await user.type(screen.getByLabelText('Name'), 'Car PUC');
    await user.click(screen.getByRole('button', { name: 'Add document' }));

    await findPageHeading('Car PUC');
    expect(router.state.location.pathname).toBe(`/renewals/${PASSPORT}`);
    expect(bodies[1]).toEqual({
      kind: 'puc',
      label: 'Car PUC',
      ref_last4: '1234',
      expires_on: '2027-01-10',
      remind_days_before: 15,
      reminders_on: true,
    });
    expect(keys[0]).toMatch(/^web-/);
    // A retry after a refusal reuses the key; the server decides what is new.
    expect(keys[1]).toBe(keys[0]);
  });
});

describe('RenewalPage', () => {
  it('shows the facts and records a renewal with the version shown', async () => {
    let current = makeDocument();
    const renewals: unknown[] = [];
    server.use(
      http.get(`${API}/renewals/${PASSPORT}`, () => HttpResponse.json(envelope(current))),
      http.post(`${API}/renewals/${PASSPORT}/renew`, async ({ request }) => {
        renewals.push(await request.json());
        current = makeDocument({
          expires_on: '2037-01-10',
          issued_on: '2026-12-20',
          days_left: 3672,
          state: 'valid',
          last_renewed_on: '2026-12-22',
          version: 2,
        });
        return HttpResponse.json(envelope(current));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/renewals/${PASSPORT}`, { user: signedIn() });
    await findPageHeading('Asha’s passport');
    expect(screen.getByText('Renew soon')).toBeInTheDocument();
    expect(screen.getByText('Ending Z567')).toBeInTheDocument();
    expect(screen.getByText('30 days before, 7 days before and on the day')).toBeInTheDocument();
    expect(screen.getByText('Passport Seva Kendra, Pune')).toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Record renewal' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record the renewal' });
    await user.type(within(dialog).getByLabelText('New expiry date'), '2027-01-01');
    await user.click(within(dialog).getByRole('button', { name: 'Save renewal' }));
    expect(
      within(dialog).getByText('The new date must be after the current one.'),
    ).toBeInTheDocument();
    await user.clear(within(dialog).getByLabelText('New expiry date'));
    await user.type(within(dialog).getByLabelText('New expiry date'), '2037-01-10');
    await user.type(within(dialog).getByLabelText(/^New issue date/), '2026-12-20');
    await user.click(within(dialog).getByRole('button', { name: 'Save renewal' }));

    expect(await screen.findByText('Renewal saved')).toBeInTheDocument();
    expect(renewals).toEqual([{ expires_on: '2037-01-10', issued_on: '2026-12-20', version: 1 }]);
    expect(await screen.findByText('Valid')).toBeInTheDocument();
    expect(screen.getByText('Last renewed')).toBeInTheDocument();
  });

  it('archives with the version and reloads after a conflict, then deletes', async () => {
    let current = makeDocument({ version: 3 });
    let conflict = true;
    let loads = 0;
    const deleted: string[] = [];
    server.use(
      http.get(`${API}/renewals/${PASSPORT}`, () => {
        loads += 1;
        return HttpResponse.json(envelope(current));
      }),
      http.get(`${API}/renewals`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/renewals/${PASSPORT}/archive`, async ({ request }) => {
        const body = (await request.json()) as { version: number };
        if (conflict) {
          conflict = false;
          current = makeDocument({ version: 4 });
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        expect(body.version).toBe(4);
        current = makeDocument({ version: 5, archived: true, state: 'archived' });
        return HttpResponse.json(envelope(current));
      }),
      http.delete(`${API}/renewals/${PASSPORT}`, ({ request }) => {
        deleted.push(new URL(request.url).searchParams.get('version') ?? '');
        return HttpResponse.json(envelope({ ok: true }));
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/renewals/${PASSPORT}`, { user: signedIn() });
    await findPageHeading('Asha’s passport');

    await user.click(screen.getByRole('button', { name: 'Archive' }));
    let dialog = await screen.findByRole('dialog', { name: 'Archive this document?' });
    await user.click(within(dialog).getByRole('button', { name: 'Archive' }));
    expect(
      await within(dialog).findByText(
        'This document changed somewhere else. We’ve loaded the latest; check it and try again.',
      ),
    ).toBeInTheDocument();
    // The conflict reloads the document; the reloaded version is the one sent next.
    await waitFor(() => {
      expect(loads).toBe(2);
    });
    await user.click(within(dialog).getByRole('button', { name: 'Archive' }));
    expect(await screen.findByText('Document archived')).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Restore' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Record renewal' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Delete' }));
    dialog = await screen.findByRole('dialog', { name: 'Delete this document?' });
    await user.click(within(dialog).getByRole('button', { name: 'Delete' }));
    await waitFor(() => {
      expect(router.state.location.pathname).toBe('/renewals');
    });
    expect(deleted).toEqual(['5']);
  });

  it('says when the document is not there', async () => {
    server.use(
      http.get(`${API}/renewals/${PASSPORT}`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/renewals/${PASSPORT}`, { user: signedIn() });
    expect(
      await screen.findByText('This document doesn’t exist or isn’t yours.'),
    ).toBeInTheDocument();
  });
});

describe('RenewalEditPage', () => {
  it('sends only the changed fields with the version', async () => {
    const patches: unknown[] = [];
    server.use(
      http.get(`${API}/renewals/${PASSPORT}`, () => HttpResponse.json(envelope(makeDocument()))),
      http.patch(`${API}/renewals/${PASSPORT}`, async ({ request }) => {
        patches.push(await request.json());
        return HttpResponse.json(envelope(makeDocument({ holder_label: undefined, version: 2 })));
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/renewals/${PASSPORT}/edit`, { user: signedIn() });
    await findPageHeading('Edit document');
    expect(screen.getByLabelText('Name')).toHaveValue('Asha’s passport');
    await user.clear(screen.getByLabelText(/^Whose is it/));
    await user.click(screen.getByRole('checkbox', { name: /Send reminders/ }));
    await user.click(screen.getByRole('button', { name: 'Save changes' }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe(`/renewals/${PASSPORT}`);
    });
    expect(patches).toEqual([{ version: 1, holder_label: '', reminders_on: false }]);
  });
});
