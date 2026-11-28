import { fireEvent, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { ACCOUNT_CASH, makeAccount, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  PLANNED_DONE_ID,
  PLANNED_PAST_ID,
  TX_CANDIDATE,
  makeCandidate,
  makePlanned,
} from '@/tests/forecastFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';
import type { PlannedItem } from '../types';

const user = () => makeUser({ onboarding_completed: true });

/** The first lazy route load can be slow when many test files run at once. */
function pageHeading(name: string) {
  return screen.findByRole('heading', { level: 1, name }, { timeout: 10_000 });
}

const upcoming = makePlanned();
const pastDue = makePlanned({
  id: PLANNED_PAST_ID,
  label: 'Diwali bonus',
  direction: 'income',
  amount: money('25000.00'),
  planned_on: '2026-11-15',
  state: 'past_due',
  version: 3,
});
const done = makePlanned({
  id: PLANNED_DONE_ID,
  label: 'Car service',
  status: 'done',
  state: 'done',
  planned_on: '2026-11-10',
  done_at: '2026-11-12T10:00:00Z',
  transaction_id: TX_CANDIDATE,
});

function servePlanned(open: PlannedItem[] = [pastDue, upcoming]) {
  testBackend.accounts = [makeAccount()];
  const statuses: (string | null)[] = [];
  server.use(
    http.get(`${API}/forecast/planned`, ({ request }) => {
      const status = new URL(request.url).searchParams.get('status');
      statuses.push(status);
      return HttpResponse.json(envelope(status === 'done' ? [done] : open));
    }),
  );
  return statuses;
}

async function openPlanned() {
  const result = renderRoute('/forecast/planned', { user: user() });
  await pageHeading('Planned items');
  await screen.findAllByTestId('planned-item');
  return { ...result, u: userEvent.setup() };
}

describe('PlannedItemsPage', () => {
  it('lists past-due items first with "Did this happen?", then the upcoming ones', async () => {
    const statuses = servePlanned();
    const { container } = await openPlanned();
    expect(statuses[0]).toBe('open');
    const past = screen.getByRole('region', { name: 'Did this happen? (1)' });
    expect(within(past).getByRole('heading', { name: 'Diwali bonus' })).toBeVisible();
    expect(within(past).getByText('Did this happen?')).toBeVisible();
    expect(within(past).getByText('Date has passed')).toBeVisible();
    expect(within(past).getByText('+₹25,000.00')).toBeVisible();
    const rest = screen.getByRole('region', { name: 'Coming up' });
    expect(within(rest).getByRole('heading', { name: 'School fees' })).toBeVisible();
    expect(within(rest).getByText('-₹4,000.00')).toBeVisible();
    expect(within(rest).getByText('Upcoming')).toBeVisible();
    expect(within(rest).queryByText('Did this happen?')).not.toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows done items on their own tab with the linked transaction', async () => {
    const statuses = servePlanned();
    const { u } = await openPlanned();
    await u.click(screen.getByRole('button', { name: 'Done' }));
    expect(await screen.findByRole('heading', { name: 'Car service' })).toBeVisible();
    expect(statuses).toContain('done');
    expect(screen.getByRole('link', { name: 'See the linked transaction' })).toHaveAttribute(
      'href',
      expect.stringContaining(TX_CANDIDATE),
    );
    expect(screen.getByRole('button', { name: 'Reopen: Car service' })).toBeVisible();
  });

  it('shows an empty state with a way to add one', async () => {
    servePlanned([]);
    renderRoute('/forecast/planned', { user: user() });
    await pageHeading('Planned items');
    expect(await screen.findByRole('heading', { name: 'No planned items' })).toBeVisible();
    expect(screen.getAllByRole('button', { name: 'Add a planned item' })).toHaveLength(2);
  });

  it('adds a planned item with an Idempotency-Key and shows the API’s field error in the form', async () => {
    servePlanned();
    const bodies: Record<string, unknown>[] = [];
    const keys: (string | null)[] = [];
    server.use(
      http.post(`${API}/forecast/planned`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        bodies.push(body);
        keys.push(request.headers.get('Idempotency-Key'));
        if (bodies.length === 1) {
          return HttpResponse.json(
            errorBody({
              code: 'VALIDATION_ERROR',
              message: 'SERVER TEXT',
              details: [
                {
                  field: 'body.planned_on',
                  code: 'date_out_of_range',
                  message: 'SERVER TEXT',
                  params: { min: '2026-11-28', max: '2028-11-27' },
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(
          envelope(makePlanned({ label: 'Laptop', planned_on: '2027-01-15' })),
          {
            status: 201,
          },
        );
      }),
    );
    const { u } = await openPlanned();
    await u.click(screen.getByRole('button', { name: 'Add a planned item' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add a planned item' });
    await u.click(within(dialog).getByRole('button', { name: 'Add planned item' }));
    expect(within(dialog).getByText('Enter a label.')).toBeVisible();
    expect(bodies).toHaveLength(0);
    await u.type(within(dialog).getByRole('textbox', { name: /^Label/ }), 'Laptop');
    await u.type(within(dialog).getByRole('textbox', { name: /^Amount/ }), '55000');
    fireEvent.change(within(dialog).getByLabelText(/^Expected on/), {
      target: { value: '2030-01-15' },
    });
    await u.click(within(dialog).getByRole('button', { name: 'Add planned item' }));
    const message = 'Choose a date from Nov 28, 2026 to Nov 27, 2028.';
    expect((await within(dialog).findAllByText(message)).length).toBeGreaterThan(0);
    expect(within(dialog).getByLabelText(/^Expected on/)).toHaveAccessibleDescription(
      expect.stringContaining(message),
    );
    expect(within(dialog).queryByText('SERVER TEXT')).not.toBeInTheDocument();
    expect(bodies[0]).toEqual({
      label: 'Laptop',
      direction: 'expense',
      amount: '55000.00',
      planned_on: '2030-01-15',
      account_id: ACCOUNT_CASH,
    });
    fireEvent.change(within(dialog).getByLabelText(/^Expected on/), {
      target: { value: '2027-01-15' },
    });
    await u.click(within(dialog).getByRole('radio', { name: 'Income' }));
    await u.click(within(dialog).getByRole('button', { name: 'Add planned item' }));
    await vi.waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Add a planned item' })).not.toBeInTheDocument();
    });
    expect(await screen.findByText('Planned item added')).toBeVisible();
    expect(bodies[1]).toMatchObject({ direction: 'income', planned_on: '2027-01-15' });
    // A retry of the same create reuses its key.
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
  });

  it('marks a past-due item done by linking the transaction that happened', async () => {
    servePlanned();
    const bodies: unknown[] = [];
    server.use(
      http.get(`${API}/forecast/planned/${PLANNED_PAST_ID}/link-candidates`, () =>
        HttpResponse.json(envelope([makeCandidate()])),
      ),
      http.post(`${API}/forecast/planned/${PLANNED_PAST_ID}/done`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(
          envelope({ ...pastDue, status: 'done', state: 'done', transaction_id: TX_CANDIDATE }),
        );
      }),
    );
    const { u } = await openPlanned();
    await u.click(screen.getByRole('button', { name: 'Link a transaction: Diwali bonus' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Link the transaction that happened',
    });
    const option = await within(dialog).findByRole('radio', { name: /Diwali bonus/ });
    expect(within(dialog).getByText('Same amount')).toBeVisible();
    expect(within(dialog).getByText('Same account')).toBeVisible();
    await u.click(within(dialog).getByRole('button', { name: 'Link and mark done' }));
    expect(within(dialog).getByText('Choose a transaction.')).toBeVisible();
    await u.click(option);
    await u.click(within(dialog).getByRole('button', { name: 'Link and mark done' }));
    expect(await screen.findByText('Marked done')).toBeVisible();
    expect(bodies).toEqual([{ version: 3, transaction_id: TX_CANDIDATE }]);
    await vi.waitFor(() => {
      expect(
        screen.queryByRole('dialog', { name: 'Link the transaction that happened' }),
      ).not.toBeInTheDocument();
    });
  });

  it('shows a coded link refusal in the dialog', async () => {
    servePlanned();
    server.use(
      http.get(`${API}/forecast/planned/${PLANNED_PAST_ID}/link-candidates`, () =>
        HttpResponse.json(envelope([makeCandidate()])),
      ),
      http.post(`${API}/forecast/planned/${PLANNED_PAST_ID}/done`, () =>
        HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            message: 'SERVER TEXT',
            details: [{ message: 'SERVER TEXT', code: 'planned_transaction_already_linked' }],
          }),
          { status: 409 },
        ),
      ),
    );
    const { u } = await openPlanned();
    await u.click(screen.getByRole('button', { name: 'Link a transaction: Diwali bonus' }));
    const dialog = await screen.findByRole('dialog', {
      name: 'Link the transaction that happened',
    });
    await u.click(await within(dialog).findByRole('radio', { name: /Diwali bonus/ }));
    await u.click(within(dialog).getByRole('button', { name: 'Link and mark done' }));
    expect(
      await within(dialog).findByText(
        'That transaction is already linked to another planned item.',
      ),
    ).toBeVisible();
    expect(within(dialog).queryByText('SERVER TEXT')).not.toBeInTheDocument();
  });

  it('marks an item done without a transaction', async () => {
    servePlanned();
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/forecast/planned/${PLANNED_PAST_ID}/done`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(envelope({ ...pastDue, status: 'done', state: 'done' }));
      }),
    );
    const { u } = await openPlanned();
    await u.click(screen.getByRole('button', { name: 'Mark done: Diwali bonus' }));
    expect(await screen.findByText('Marked done')).toBeVisible();
    expect(bodies).toEqual([{ version: 3 }]);
  });

  it('removes an item after confirmation, sending the version shown', async () => {
    servePlanned();
    const versions: (string | null)[] = [];
    server.use(
      http.delete(`${API}/forecast/planned/:id`, ({ request, params }) => {
        expect(params.id).toBe(upcoming.id);
        versions.push(new URL(request.url).searchParams.get('version'));
        return HttpResponse.json(envelope({ deleted: true }));
      }),
    );
    const { u } = await openPlanned();
    await u.click(screen.getByRole('button', { name: 'Remove: School fees' }));
    const dialog = await screen.findByRole('dialog', { name: 'Remove this planned item?' });
    expect(
      within(dialog).getByText(
        '“School fees” leaves the forecast and this list. It stays in your data export.',
      ),
    ).toBeVisible();
    expect(versions).toHaveLength(0);
    await u.click(within(dialog).getByRole('button', { name: 'Remove' }));
    expect(await screen.findByText('Planned item removed')).toBeVisible();
    expect(versions).toEqual(['1']);
  });

  it('reloads and says so when the item changed elsewhere (409 VERSION_CONFLICT)', async () => {
    const statuses = servePlanned();
    server.use(
      http.post(`${API}/forecast/planned/${PLANNED_PAST_ID}/done`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT', message: 'SERVER TEXT' }), {
          status: 409,
        }),
      ),
    );
    const { u } = await openPlanned();
    const before = statuses.length;
    await u.click(screen.getByRole('button', { name: 'Mark done: Diwali bonus' }));
    expect(await screen.findByText('This changed somewhere else')).toBeVisible();
    await vi.waitFor(() => {
      expect(statuses.length).toBeGreaterThan(before);
    });
  });
});
