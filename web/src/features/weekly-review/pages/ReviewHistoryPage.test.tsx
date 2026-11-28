import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';
import {
  PAST_REVIEW_ID,
  REVIEW_ID,
  makeListItem,
  makeNumbers,
  makeRecord,
} from '@/tests/weeklyReviewFixtures';

const user = () => makeUser({ onboarding_completed: true });

describe('ReviewHistoryPage', () => {
  it('lists finished reviews newest first and pages with the cursor', async () => {
    const cursors: (string | null)[] = [];
    server.use(
      http.get(`${API}/weekly-review/history`, ({ request }) => {
        const cursor = new URL(request.url).searchParams.get('cursor');
        cursors.push(cursor);
        if (cursor === 'next-1') {
          return HttpResponse.json(
            envelope([
              makeListItem({
                id: PAST_REVIEW_ID,
                week_start: '2026-11-09',
                week_end: '2026-11-15',
                has_note: false,
                open_tasks: 0,
              }),
            ]),
          );
        }
        const body = envelope([makeListItem()]);
        return HttpResponse.json({
          ...body,
          meta: { ...body.meta, next_cursor: 'next-1', has_more: true },
        });
      }),
    );
    const { container } = renderRoute('/review/history', { user: user() });
    await screen.findByRole('heading', { level: 1, name: 'Past reviews' }, { timeout: 10_000 });
    const first = await screen.findByTestId('review-history-item');
    expect(within(first).getByRole('link', { name: /Week of/ })).toHaveAttribute(
      'href',
      `/review/${REVIEW_ID}`,
    );
    expect(within(first).getByText('2 tasks')).toBeVisible();
    expect(within(first).getByText('1 still to do')).toBeVisible();
    expect(within(first).getByText('Note')).toBeVisible();
    await expectNoAxeViolations(container);
    await userEvent.setup().click(screen.getByRole('button', { name: 'Show more' }));
    await waitFor(() => {
      expect(screen.getAllByTestId('review-history-item')).toHaveLength(2);
    });
    expect(cursors).toEqual([null, 'next-1']);
  });

  it('says there are no finished reviews yet', async () => {
    server.use(http.get(`${API}/weekly-review/history`, () => HttpResponse.json(envelope([]))));
    renderRoute('/review/history', { user: user() });
    expect(
      await screen.findByText('No finished reviews yet', undefined, { timeout: 10_000 }),
    ).toBeVisible();
    expect(screen.getByRole('link', { name: 'Open this week’s review' })).toHaveAttribute(
      'href',
      '/review',
    );
  });
});

describe('ReviewRecordPage', () => {
  it('shows the snapshot as a table, the numbers for that week, and edits the note with its version', async () => {
    let patched: unknown = null;
    server.use(
      http.get(`${API}/weekly-review/history/:id`, () =>
        HttpResponse.json(envelope(makeRecord({ numbers: makeNumbers() }))),
      ),
      http.patch(`${API}/weekly-review/history/:id`, async ({ request }) => {
        patched = await request.json();
        return HttpResponse.json(envelope(makeRecord({ note: 'Edited', version: 2 })));
      }),
    );
    const { container } = renderRoute(`/review/${REVIEW_ID}`, { user: user() });
    await screen.findByRole('heading', { level: 1, name: /Week of/ }, { timeout: 10_000 });
    const table = screen.getByRole('table', { name: 'Tasks when finished' });
    const row = within(table).getByRole('row', { name: /Transactions without a category/ });
    expect(within(row).getByText('3')).toBeVisible();
    expect(within(row).getByText('To do')).toBeVisible();
    expect(screen.getByTestId('week-numbers-INR')).toBeVisible();
    await expectNoAxeViolations(container);
    const u = userEvent.setup();
    const note = screen.getByLabelText(/Private note/);
    expect(note).toHaveValue('Sorted the receipts.');
    await u.clear(note);
    await u.type(note, 'Edited');
    await u.click(screen.getByRole('button', { name: 'Save note' }));
    await waitFor(() => {
      expect(patched).toEqual({ note: 'Edited', version: 1 });
    });
  });

  it('answers a review that is not yours as not found', async () => {
    server.use(
      http.get(`${API}/weekly-review/history/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/review/${PAST_REVIEW_ID}`, { user: user() });
    expect(
      await screen.findByText('Review not found', undefined, { timeout: 10_000 }),
    ).toBeVisible();
    expect(screen.getByRole('link', { name: 'Back to past reviews' })).toHaveAttribute(
      'href',
      '/review/history',
    );
  });
});
