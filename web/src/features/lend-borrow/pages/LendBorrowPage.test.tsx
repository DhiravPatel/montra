import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { IOU_2, IOU_ID, ITEM_ID, makeIou, makeItem, makeSummary } from '@/tests/lendBorrowFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function serve({
  summary = makeSummary(),
  ious = [
    makeIou({ overdue: true }),
    makeIou({
      id: IOU_2,
      my_role: 'borrower',
      status: 'pending_confirmation',
      owned: false,
      person: {
        party_kind: 'named',
        name: 'Priya Shah',
        on_montra: true,
        deleted: false,
        user_id: 'x',
      },
      remaining: money('2000.00'),
      principal: money('2000.00'),
      promise_date: undefined,
      interest_rate_bp: undefined,
      waiting_for_me: ['confirm'],
    }),
  ],
  items = [makeItem()],
}: {
  summary?: ReturnType<typeof makeSummary>;
  ious?: ReturnType<typeof makeIou>[];
  items?: ReturnType<typeof makeItem>[];
} = {}) {
  const seen: string[] = [];
  server.use(
    http.get(`${API}/lend-borrow/summary`, () => HttpResponse.json(envelope(summary))),
    http.get(`${API}/lend-borrow/ious`, ({ request }) => {
      const tab = new URL(request.url).searchParams.get('tab') ?? '';
      seen.push(`ious:${tab}`);
      return HttpResponse.json(envelope(tab === 'money' ? ious : []));
    }),
    http.get(`${API}/lend-borrow/items`, ({ request }) => {
      const tab = new URL(request.url).searchParams.get('tab') ?? '';
      seen.push(`items:${tab}`);
      return HttpResponse.json(envelope(tab === 'open' ? items : []));
    }),
  );
  return seen;
}

describe('LendBorrowPage', () => {
  it('shows totals per currency, the next promise and rows with overdue and waiting markers', async () => {
    serve();
    const { container } = renderRoute('/lend-borrow', { user: signedIn() });
    await findPageHeading('Lend & Borrow');

    const totals = await screen.findByRole('region', { name: 'Totals in INR' });
    expect(within(totals).getByText('Owed to me')).toBeInTheDocument();
    expect(within(totals).getByText('₹10,147.95')).toBeInTheDocument();
    expect(within(totals).getByText('₹2,000.00')).toBeInTheDocument();
    expect(within(totals).getByText('+₹8,147.95')).toBeInTheDocument();
    expect(screen.getAllByText('Recorded, not guaranteed.').length).toBeGreaterThan(0);
    expect(
      screen.getByRole('link', { name: /^Rohan Mehta promised to repay by .*2026$/ }),
    ).toHaveAttribute('href', `/lend-borrow/ious/${IOU_ID}`);
    expect(screen.getByText('1 record is waiting for you')).toBeInTheDocument();

    const rohan = await screen.findByRole('link', { name: 'Rohan Mehta' });
    expect(rohan).toHaveAttribute('href', `/lend-borrow/ious/${IOU_ID}`);
    const row = rohan.closest('li')!;
    expect(within(row).getByText('Overdue')).toBeInTheDocument();
    expect(within(row).getByText('Owes you')).toBeInTheDocument();
    const priya = screen.getByRole('link', { name: 'Priya Shah' }).closest('li')!;
    expect(within(priya).getByText('Waiting for you: confirm the loan')).toBeInTheDocument();
    expect(within(priya).getByText('Waiting for confirmation')).toBeInTheDocument();
    expect(within(priya).getByText('You owe')).toBeInTheDocument();

    await expectNoAxeViolations(container);
  });

  it('switches to things and settled records and keeps the tab in the address', async () => {
    const seen = serve();
    const user = userEvent.setup();
    const { router } = renderRoute('/lend-borrow', { user: signedIn() });
    await findPageHeading('Lend & Borrow');
    await screen.findByRole('link', { name: 'Rohan Mehta' });

    await user.click(screen.getByRole('link', { name: 'Things' }));
    const drill = await screen.findByRole('link', { name: 'Cordless drill' });
    expect(drill).toHaveAttribute('href', `/lend-borrow/items/${ITEM_ID}`);
    expect(screen.getByText(/^Lent to Rohan Mehta · Good · due back .*2026$/)).toBeInTheDocument();
    expect(router.state.location.search).toBe('?tab=things');

    await user.click(screen.getByRole('link', { name: 'Settled' }));
    expect(await screen.findByText('Nothing settled yet')).toBeInTheDocument();
    expect(seen).toEqual(
      expect.arrayContaining(['ious:money', 'items:open', 'ious:settled', 'items:closed']),
    );
  });

  it('shows a first-use state with the four ways to start', async () => {
    serve({
      summary: makeSummary({
        totals: [],
        next_promise: undefined,
        waiting_for_me: 0,
        items_lent_out: 0,
      }),
      ious: [],
    });
    const user = userEvent.setup();
    renderRoute('/lend-borrow', { user: signedIn() });
    await findPageHeading('Lend & Borrow');
    expect(await screen.findByText('No money lent or borrowed yet')).toBeInTheDocument();
    expect(screen.getByText('Nothing is open right now.')).toBeInTheDocument();

    await user.click(screen.getAllByRole('button', { name: 'New' })[0]!);
    const menu = await screen.findByRole('menu');
    expect(within(menu).getByRole('menuitem', { name: 'I lent money' })).toHaveAttribute(
      'href',
      '/lend-borrow/new?type=lent_money',
    );
    expect(within(menu).getByRole('menuitem', { name: 'I borrowed something' })).toHaveAttribute(
      'href',
      '/lend-borrow/new?type=borrowed_thing',
    );
  });

  it('shows a recoverable error and a permission state', async () => {
    let calls = 0;
    server.use(
      http.get(`${API}/lend-borrow/summary`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
      http.get(`${API}/lend-borrow/ious`, () => {
        calls += 1;
        if (calls === 1) {
          return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR', request_id: 'req-lb' }), {
            status: 500,
          });
        }
        return HttpResponse.json(envelope([makeIou()]));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/lend-borrow', { user: signedIn() });
    await findPageHeading('Lend & Borrow');
    expect(await screen.findByText('We couldn’t load these records')).toBeInTheDocument();
    expect(screen.getByText('You don’t have access to this')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('link', { name: 'Rohan Mehta' })).toBeInTheDocument();
  });
});
