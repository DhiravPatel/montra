import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { makeCashFlowReport } from '@/tests/analyticsFixtures';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { money } from '@/tests/financeFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function day(bucket: string, spent: string, currency = 'INR') {
  return {
    bucket,
    currency,
    income: money('0.00', currency),
    net_expense: money(spent, currency),
    net: money('0.00', currency),
  };
}

function report(from: string, to: string, series: ReturnType<typeof day>[]) {
  return makeCashFlowReport({
    window: { from, to, days: 30 } as never,
    series,
    series_granularity: 'day',
  });
}

describe('AnalyticsPage — spending calendar', () => {
  beforeEach(() => {
    // "Today" is 5 Nov 2026 in Asia/Kolkata.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-11-05T06:00:00Z'));
  });

  it('shows daily spending with no-spend days, links each day and moves between months', async () => {
    const asked: URL[] = [];
    server.use(
      http.get(`${API}/analytics/expenses`, ({ request }) => {
        const url = new URL(request.url);
        asked.push(url);
        const from = url.searchParams.get('from') ?? '';
        if (from === '2026-10-01') {
          return HttpResponse.json(
            envelope(report('2026-10-01', '2026-10-31', [day('2026-10-02', '75.00')])),
          );
        }
        return HttpResponse.json(
          envelope(
            report('2026-11-01', '2026-11-30', [
              day('2026-11-01', '0.00'),
              day('2026-11-02', '1200.00'),
              day('2026-11-03', '0.00'),
              day('2026-11-04', '0.00'),
              day('2026-11-05', '300.00'),
              day('2026-11-06', '0.00'),
              day('2026-11-02', '12.00', 'USD'),
            ]),
          ),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute('/analytics?view=spending-calendar', {
      user: makeUser({ onboarding_completed: true }),
    });
    await findPageHeading('Analytics');

    const table = await screen.findByRole('table', {
      name: 'Spending by day in November 2026 (INR)',
    });
    expect(asked[0]?.searchParams.get('granularity')).toBe('day');
    expect(asked[0]?.searchParams.get('to')).toBe('2026-11-30');
    expect(within(table).getAllByRole('columnheader')[0]).toHaveTextContent('Mon');
    expect(screen.getByText('No-spend days').nextElementSibling).toHaveTextContent('3');
    expect(screen.getByText('of 5 days so far')).toBeInTheDocument();
    expect(screen.getByText('Longest no-spend streak').nextElementSibling).toHaveTextContent(
      '2 days',
    );

    const busy = within(table).getByRole('link', { name: 'November 2, 2026: spent ₹1,200.00' });
    expect(busy).toHaveAttribute(
      'href',
      '/transactions?from=2026-11-02&to=2026-11-02&status=posted&type=expense%2Cgroup_expense%2Crefund%2Creimbursement&currency=INR',
    );
    expect(
      within(table).getByRole('link', { name: 'November 3, 2026: no spending' }),
    ).toBeInTheDocument();
    // Future days are not links.
    expect(within(table).queryByRole('link', { name: /November 6, 2026/ })).not.toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Currency'), 'USD');
    expect(await screen.findByRole('table', { name: /\(USD\)/ })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Previous month' }));
    expect(await screen.findByRole('heading', { name: 'October 2026' })).toBeInTheDocument();
    expect(
      await screen.findByRole('table', { name: 'Spending by day in October 2026 (INR)' }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'This month' }));
    expect(await screen.findByRole('heading', { name: 'November 2026' })).toBeInTheDocument();
  });
});
