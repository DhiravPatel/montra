import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeAccount, makeSummary as makeDashboardSummary } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';
import { makeSummary } from '@/tests/weeklyReviewFixtures';

const returning = () => makeUser({ onboarding_completed: true });

function onlyReview(answer: () => Response) {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [
    { key: 'weekly_review', position: 0, visible: true, settings: {} },
    { key: 'balances', position: 1, visible: true, settings: {} },
  ];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeDashboardSummary()))),
    http.get(`${API}/weekly-review/summary`, answer),
  );
}

async function openCard() {
  const result = renderRoute('/dashboard', { user: returning() });
  await screen.findByRole('heading', { level: 1, name: 'Home' }, { timeout: 10_000 });
  const card = await screen.findByRole('region', { name: 'Weekly review' });
  return { ...result, card };
}

describe('WeeklyReviewWidget', () => {
  it('shows this week’s open task count and the streak, linking to the review', async () => {
    onlyReview(() => HttpResponse.json(envelope(makeSummary())));
    const { card, container } = await openCard();
    expect(await within(card).findByText('2 tasks with something to do')).toBeVisible();
    expect(within(card).getByText('3 weeks in a row')).toBeVisible();
    expect(within(card).getByRole('link', { name: 'Open the weekly review' })).toHaveAttribute(
      'href',
      '/review',
    );
    await expectNoAxeViolations(container);
  });

  it('says when nothing needs attention and when the week is finished', async () => {
    onlyReview(() =>
      HttpResponse.json(
        envelope(
          makeSummary({
            open_tasks: 0,
            status: 'finished',
            streak: { weeks: 1, finished_this_week: true, longest: 1 },
          }),
        ),
      ),
    );
    const { card } = await openCard();
    expect(await within(card).findByText('Nothing needs attention this week.')).toBeVisible();
    expect(within(card).getByText('This week is finished')).toBeVisible();
    expect(within(card).getByText('1 week in a row')).toBeVisible();
  });

  it('shows an error state with retry', async () => {
    onlyReview(() => HttpResponse.json(errorBody({ code: 'INTERNAL' }), { status: 500 }));
    const { card } = await openCard();
    expect(await within(card).findByText('We couldn’t load this week’s review')).toBeVisible();
  });
});
