import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { AutomationHistoryEntry } from '@/features/automation/types';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  APPLICATION_ID,
  APPLICATION_ID_2,
  GROUP_FLAT,
  RULE_RENT,
  RUN_ID,
  makeHistoryEntry,
} from '@/tests/automationFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { TX_GROCERIES, makeCategory, makeTransaction } from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });
const path = `/transactions/${TX_GROCERIES}`;

function serve(history: AutomationHistoryEntry[] | 'missing') {
  const seen = { undos: [] as unknown[] };
  let current = history;
  testBackend.categories = [makeCategory()];
  server.use(
    http.get(`${API}/transactions/:id`, () => HttpResponse.json(envelope(makeTransaction()))),
    http.get(`${API}/transactions/:id/audit`, () => HttpResponse.json(envelope([]))),
    http.get(`${API}/transactions/:id/attachments`, () => HttpResponse.json(envelope([]))),
    http.get(`${API}/automation/transactions/:id/history`, () =>
      current === 'missing'
        ? HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'Not found.' }), {
            status: 404,
          })
        : HttpResponse.json(envelope(current)),
    ),
    http.post(`${API}/automation/transactions/:id/undo`, async ({ request }) => {
      const body = (await request.json()) as { application_id?: string };
      seen.undos.push(body);
      const after =
        history === 'missing'
          ? []
          : history.map((entry) =>
              !body.application_id || entry.application_id === body.application_id
                ? {
                    ...entry,
                    undoable: false,
                    changes: entry.changes.map((change) => ({
                      ...change,
                      undone_at: '2026-11-05T06:00:00Z',
                    })),
                  }
                : entry,
            );
      current = after;
      return HttpResponse.json(envelope({ undone: 1, skipped: 0, history: after }));
    }),
  );
  return seen;
}

const two = () => [
  makeHistoryEntry(),
  makeHistoryEntry({
    application_id: APPLICATION_ID_2,
    rule_id: RULE_RENT,
    rule_name: 'Work tags',
    trigger: 'apply',
    run_id: RUN_ID,
    changes: [
      {
        id: 2,
        field: 'tag',
        tag_name: 'Work',
        from: { present: false },
        to: { present: true },
        undo_skipped_reason: 'edited_by_hand',
      },
    ],
    proposals: [{ id: 'p1', group_id: GROUP_FLAT, group_name: 'Flatmates', status: 'pending' }],
    notified: true,
  }),
];

describe('AutomationHistoryCard on a transaction', () => {
  it('shows which rule changed what, from → to, and undoes one rule', async () => {
    const seen = serve(two());
    const u = userEvent.setup();
    renderRoute(path, { user: signedIn() });
    await findPageHeading('Big Bazaar');
    const card = await screen.findByRole('region', { name: 'Automation' });
    expect(within(card).getAllByText('Changed by rule')).toHaveLength(2);
    expect(within(card).getByRole('link', { name: 'Coffee' })).toBeInTheDocument();
    expect(within(card).getByText('category Food → Groceries')).toBeInTheDocument();
    expect(within(card).getByText('added tag Work')).toBeInTheDocument();
    expect(within(card).getByText('left as is: you edited it by hand since')).toBeInTheDocument();
    expect(
      within(card).getByText('suggested adding it to Flatmates: waiting for you'),
    ).toBeInTheDocument();
    expect(within(card).getByText('notified you')).toBeInTheDocument();
    expect(within(card).getByRole('link', { name: 'from a run' })).toHaveAttribute(
      'href',
      `/automation/runs/${RUN_ID}`,
    );
    await expectNoAxeViolations(card);

    await u.click(within(card).getByRole('button', { name: 'Undo the changes of rule Coffee' }));
    await waitFor(() => {
      expect(seen.undos).toEqual([{ application_id: APPLICATION_ID }]);
    });
    expect(await within(card).findByText('Restored 1 change.')).toBeInTheDocument();
    expect(within(card).getByText('Undone')).toBeInTheDocument();
    expect(
      within(card).queryByRole('button', { name: 'Undo the changes of rule Coffee' }),
    ).not.toBeInTheDocument();
  });

  it('undoes every rule change at once', async () => {
    const seen = serve(two());
    const u = userEvent.setup();
    renderRoute(path, { user: signedIn() });
    const card = await screen.findByRole('region', { name: 'Automation' });
    await u.click(within(card).getByRole('button', { name: 'Undo all' }));
    await waitFor(() => {
      expect(seen.undos).toEqual([{}]);
    });
  });

  it('says why an undo failed and shows the latest history', async () => {
    serve(two());
    let reads = 0;
    server.use(
      http.get(`${API}/automation/transactions/:id/history`, () => {
        reads += 1;
        return HttpResponse.json(envelope(two()));
      }),
      http.post(`${API}/automation/transactions/:id/undo`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'Not found.' }), {
          status: 404,
        }),
      ),
    );
    const u = userEvent.setup();
    renderRoute(path, { user: signedIn() });
    const card = await screen.findByRole('region', { name: 'Automation' });
    const before = reads;
    await u.click(within(card).getByRole('button', { name: 'Undo the changes of rule Coffee' }));
    expect(
      await within(card).findByText('This was not found. It may have been deleted.'),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(reads).toBeGreaterThan(before);
    });
  });

  it('is hidden when no rule changed the transaction, or on 404', async () => {
    serve([]);
    const first = renderRoute(path, { user: signedIn() });
    await screen.findByRole('region', { name: 'History' });
    expect(screen.queryByRole('region', { name: 'Automation' })).not.toBeInTheDocument();
    first.unmount();

    serve('missing');
    renderRoute(path, { user: signedIn() });
    await screen.findByRole('region', { name: 'History' });
    await waitFor(() => {
      expect(screen.queryByText('Loading automation history…')).not.toBeInTheDocument();
    });
    expect(screen.queryByRole('region', { name: 'Automation' })).not.toBeInTheDocument();
  });
});
