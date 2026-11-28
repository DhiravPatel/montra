import { screen, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { renderRoute } from '@/tests/render';

/**
 * Every Weekly Review task links to a screen with a filter, and the count
 * equals what that screen shows (proved against the API in
 * backend/tests/api/weekly_review_test.go). These tests prove each screen
 * passes the linked filter to the same API and says the list is filtered,
 * with a way back to the whole list.
 */
const user = () => makeUser({ onboarding_completed: true });

function capture(path: string) {
  const queries: URLSearchParams[] = [];
  server.use(
    http.get(`${API}${path}`, ({ request }) => {
      queries.push(new URL(request.url).searchParams);
      return HttpResponse.json(envelope([]));
    }),
  );
  return queries;
}

async function expectNotice(text: RegExp, clearTo: string) {
  const notice = await screen.findByTestId('filter-notice', undefined, { timeout: 10_000 });
  expect(notice).toHaveTextContent(text);
  expect(screen.getByRole('link', { name: 'Show all' })).toHaveAttribute('href', clearTo);
}

describe('screens a Weekly Review task links to', () => {
  it('bills due in the next 7 days or overdue', async () => {
    const queries = capture('/bills');
    renderRoute('/planning/bills?due_within_days=7', { user: user() });
    await waitFor(() => {
      expect(queries.at(-1)?.get('due_within_days')).toBe('7');
    });
    await expectNotice(/active bills due in the next 7 days or overdue/, '/planning/bills');
  });

  it('budgets over or close to their limit', async () => {
    const queries = capture('/budgets');
    capture('/budget-alerts');
    renderRoute('/budgets?near_limit=true', { user: user() });
    await waitFor(() => {
      expect(queries.at(-1)?.get('near_limit')).toBe('true');
    });
    await expectNotice(/80 % or more/, '/budgets');
    expect(await screen.findByText('No budget is over or close to its limit')).toBeVisible();
  });

  it('subscriptions renewing this week', async () => {
    const queries = capture('/subscriptions');
    renderRoute('/subscriptions?renews_from=2026-11-23&renews_to=2026-11-29', { user: user() });
    await waitFor(() => {
      expect(queries.at(-1)?.get('renews_from')).toBe('2026-11-23');
    });
    expect(queries.at(-1)?.get('renews_to')).toBe('2026-11-29');
    await expectNotice(/renewing from/, '/subscriptions');
  });

  it('goals behind their pace', async () => {
    const queries = capture('/goals');
    renderRoute('/goals?pace=behind', { user: user() });
    await waitFor(() => {
      expect(queries.at(-1)?.get('pace')).toBe('behind');
    });
    await expectNotice(/not on track/, '/goals');
    expect(await screen.findByText('No goal is behind its pace')).toBeVisible();
  });

  it('possible duplicates (insights of one rule)', async () => {
    const queries = capture('/insights');
    capture('/insights/mutes');
    renderRoute('/insights?subtype=possible_duplicate', { user: user() });
    await waitFor(() => {
      expect(queries.at(-1)?.get('subtype')).toBe('possible_duplicate');
    });
    await expectNotice(/./, '/insights');
  });

  it('an unknown filter value is ignored rather than guessed', async () => {
    const queries = capture('/bills');
    renderRoute('/planning/bills?due_within_days=999', { user: user() });
    await waitFor(() => {
      expect(queries.length).toBeGreaterThan(0);
    });
    expect(queries.at(-1)?.has('due_within_days')).toBe(false);
    expect(screen.queryByTestId('filter-notice')).toBeNull();
  });
});
