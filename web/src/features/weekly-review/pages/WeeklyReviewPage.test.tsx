import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';
import {
  REVIEW_ID,
  WEEK_START,
  makeRecord,
  makeReview,
  makeSettings,
  makeTask,
} from '@/tests/weeklyReviewFixtures';
import type { WeeklyReview } from '../types';

const user = () => makeUser({ onboarding_completed: true });

function serve(review: WeeklyReview = makeReview()) {
  server.use(
    http.get(`${API}/weekly-review`, () => HttpResponse.json(envelope(review))),
    http.get(`${API}/weekly-review/settings`, () => HttpResponse.json(envelope(makeSettings()))),
  );
}

async function openReview() {
  const result = renderRoute('/review', { user: user() });
  await screen.findByRole('heading', { level: 1, name: 'Weekly review' }, { timeout: 10_000 });
  await screen.findByTestId('streak');
  return { ...result, u: userEvent.setup() };
}

describe('WeeklyReviewPage', () => {
  it('lists the tasks with their counts and links, the streak and the week in numbers', async () => {
    serve();
    const { container } = await openReview();
    expect(screen.getByTestId('streak')).toHaveTextContent('2 weeks in a row');
    expect(screen.getByText(/Up to last week\. Longest: 4 weeks\./)).toBeVisible();
    expect(screen.getByText('2 tasks with something to do')).toBeVisible();
    const uncategorized = screen.getByTestId('review-task-uncategorized_transactions');
    expect(
      within(uncategorized).getByRole('heading', { name: 'Transactions without a category' }),
    ).toBeVisible();
    expect(
      within(uncategorized).getByText('3 expenses and incomes have no category.'),
    ).toBeVisible();
    expect(within(uncategorized).getByText('To do')).toBeVisible();
    expect(
      within(uncategorized).getByRole('link', { name: /Open: Transactions without a category/ }),
    ).toHaveAttribute('href', '/transactions?type=expense,income&uncategorized=true');
    const bills = screen.getByTestId('review-task-bills_due');
    expect(within(bills).getByText('1 bill is due in the next 7 days or overdue.')).toBeVisible();
    expect(within(bills).getByRole('link', { name: /Open: Bills due/ })).toHaveAttribute(
      'href',
      '/planning/bills?due_within_days=7',
    );
    // A done task is ticked, with no link or count to act on.
    const receipts = screen.getByTestId('review-task-receipts_to_review');
    expect(within(receipts).getByText('Done')).toBeVisible();
    expect(within(receipts).getByText('Nothing left to do here this week.')).toBeVisible();
    expect(within(receipts).queryByRole('link')).toBeNull();
    // The week in numbers (in the app only).
    const inr = screen.getByTestId('week-numbers-INR');
    expect(within(inr).getByText('₹1,800.00')).toBeVisible();
    expect(within(inr).getByText('+₹900.00')).toBeVisible();
    expect(within(inr).getByRole('link', { name: 'Groceries' })).toBeVisible();
    expect(within(inr).getByRole('link', { name: 'FreshMart' })).toHaveAttribute(
      'href',
      '/transactions/d0d0d0d0-0000-4000-8000-000000000001',
    );
    expect(screen.getByText('Refunds reduce spending.')).toBeVisible();
    await expectNoAxeViolations(container);
  });

  it('marks a task "not this week" and undoes it for the shown week', async () => {
    const review = makeReview();
    serve(review);
    const sent: { path: string; body: unknown }[] = [];
    const skipped = makeReview({
      tasks: [
        makeTask({ status: 'skipped' }),
        ...review.tasks.filter((task) => task.code !== 'uncategorized_transactions'),
      ],
    });
    server.use(
      http.post(`${API}/weekly-review/tasks/:code/skip`, async ({ request, params }) => {
        sent.push({ path: `skip:${String(params.code)}`, body: await request.json() });
        server.use(http.get(`${API}/weekly-review`, () => HttpResponse.json(envelope(skipped))));
        return HttpResponse.json(envelope(skipped));
      }),
      http.post(`${API}/weekly-review/tasks/:code/unskip`, async ({ request, params }) => {
        sent.push({ path: `unskip:${String(params.code)}`, body: await request.json() });
        server.use(http.get(`${API}/weekly-review`, () => HttpResponse.json(envelope(review))));
        return HttpResponse.json(envelope(review));
      }),
    );
    const { u } = await openReview();
    const task = screen.getByTestId('review-task-uncategorized_transactions');
    await u.click(within(task).getByRole('button', { name: /Not this week/ }));
    await waitFor(() => {
      expect(sent[0]).toEqual({
        path: 'skip:uncategorized_transactions',
        body: { week_start: WEEK_START },
      });
    });
    expect(await within(task).findByText('Not this week')).toBeVisible();
    await u.click(within(task).getByRole('button', { name: /Undo “not this week”/ }));
    await waitFor(() => {
      expect(sent[1]?.path).toBe('unskip:uncategorized_transactions');
    });
  });

  it('finishes the week with a private note and an Idempotency-Key, then shows it finished', async () => {
    serve();
    let body: unknown = null;
    let key: string | null = null;
    server.use(
      http.post(`${API}/weekly-review/finish`, async ({ request }) => {
        body = await request.json();
        key = request.headers.get('Idempotency-Key');
        server.use(
          http.get(`${API}/weekly-review`, () =>
            HttpResponse.json(
              envelope(
                makeReview({
                  status: 'finished',
                  finished_review: makeRecord(),
                  streak: { weeks: 3, finished_this_week: true, longest: 4 },
                }),
              ),
            ),
          ),
        );
        return HttpResponse.json(envelope(makeRecord()), { status: 201 });
      }),
    );
    const { u } = await openReview();
    await u.type(screen.getByLabelText(/Private note/), 'Sorted the receipts.');
    expect(screen.getByText(/^20 of 1,?000 characters\. Only you can see it\.$/)).toBeVisible();
    await u.click(screen.getByRole('button', { name: 'Finish review' }));
    await waitFor(() => {
      expect(body).toEqual({ week_start: WEEK_START, note: 'Sorted the receipts.' });
    });
    expect(key).toMatch(/^web-/);
    expect(await screen.findByText('This week’s review is finished')).toBeVisible();
    expect(screen.getByRole('link', { name: 'View it' })).toHaveAttribute(
      'href',
      `/review/${REVIEW_ID}`,
    );
    expect(screen.getByTestId('streak')).toHaveTextContent('3 weeks in a row');
  });

  it('reloads when the week changed under the screen and shows note errors on the field', async () => {
    serve();
    let calls = 0;
    server.use(
      http.post(`${API}/weekly-review/finish`, () => {
        calls++;
        return calls === 1
          ? HttpResponse.json(
              errorBody({
                code: 'VALIDATION_ERROR',
                details: [{ field: 'body.note', code: 'contains_secret', message: 'secret' }],
              }),
              { status: 422 },
            )
          : HttpResponse.json(
              errorBody({
                code: 'CONFLICT',
                details: [
                  {
                    code: 'review_week_changed',
                    message: 'changed',
                    params: { week_start: '2026-11-30' },
                  },
                ],
              }),
              { status: 409 },
            );
      }),
    );
    const { u } = await openReview();
    await u.type(screen.getByLabelText(/Private note/), 'pin 1234');
    await u.click(screen.getByRole('button', { name: 'Finish review' }));
    expect(
      await screen.findByText(
        'Never store card or account numbers, CVVs, PINs, OTPs or passwords here.',
      ),
    ).toBeVisible();
    await u.click(screen.getByRole('button', { name: 'Finish review' }));
    const title = await screen.findByText('This changed somewhere else');
    expect(title.closest('[role="alert"]')).toHaveTextContent('A new week has started');
  });

  it('says so when nothing needs attention, and shows load errors honestly', async () => {
    serve(makeReview({ tasks: [], streak: { weeks: 0, finished_this_week: false, longest: 0 } }));
    const { container } = await openReview();
    expect(screen.getByText('Nothing needs attention this week')).toBeVisible();
    expect(screen.getByText('Weeks you finish in a row are counted here.')).toBeVisible();
    await expectNoAxeViolations(container);
  });

  it('shows an error state with retry when the review cannot load', async () => {
    server.use(
      http.get(`${API}/weekly-review`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL' }), { status: 500 }),
      ),
      http.get(`${API}/weekly-review/settings`, () => HttpResponse.json(envelope(makeSettings()))),
    );
    renderRoute('/review', { user: user() });
    expect(
      await screen.findByText('We couldn’t load this week’s review', undefined, {
        timeout: 10_000,
      }),
    ).toBeVisible();
    expect(screen.getByRole('button', { name: /Try again/ })).toBeVisible();
  });

  it('saves the weekly reminder with the version it showed', async () => {
    serve();
    let saved: unknown = null;
    server.use(
      http.put(`${API}/weekly-review/settings`, async ({ request }) => {
        saved = await request.json();
        return HttpResponse.json(
          envelope(
            makeSettings({ reminder_enabled: true, reminder_weekday: 'friday', version: 1 }),
          ),
        );
      }),
    );
    const { u } = await openReview();
    const reminder = await screen.findByLabelText('Remind me every week');
    await u.click(reminder);
    await u.selectOptions(screen.getByLabelText('Day'), 'friday');
    await u.selectOptions(screen.getByLabelText('Time'), '09:15');
    await u.click(screen.getByRole('button', { name: 'Save reminder' }));
    await waitFor(() => {
      expect(saved).toEqual({
        reminder_enabled: true,
        reminder_weekday: 'friday',
        reminder_time: '09:15',
        version: 0,
      });
    });
  });
});
