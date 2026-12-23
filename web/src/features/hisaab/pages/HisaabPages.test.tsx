import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { beforeAll, describe, expect, it } from 'vitest';
import type { Money } from '@/shared/api/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { HisaabDay, HisaabItem, HisaabMonth } from '../types';

const COOK = '5a1b2c3d-2222-4222-8222-000000000001';
const MILK = '5a1b2c3d-2222-4222-8222-000000000002';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function inr(amount: string): Money {
  const [whole = '0', fraction = ''] = amount.replace('-', '').split('.');
  const minor = Number(whole) * 100 + Number(fraction.padEnd(2, '0').slice(0, 2));
  return { amount, amount_minor: amount.startsWith('-') ? -minor : minor, currency: 'INR' };
}

function makeItem(overrides: Partial<HisaabItem> = {}): HisaabItem {
  return {
    id: COOK,
    kind: 'helper',
    role: 'cook',
    label: 'Sunita (cook)',
    currency: 'INR',
    pay_basis: 'monthly',
    work_days: [1, 2, 3, 4, 5, 6],
    paid_leaves_per_month: 1,
    deduct_absences: true,
    start_on: '2026-12-01',
    archived: false,
    current_rate: inr('6000.00'),
    rates: [{ id: 'r1', effective_from: '2026-12-01', amount: inr('6000.00') }],
    advance_outstanding: inr('500.00'),
    today: { date: '2026-12-22', scheduled: true, status: 'present', marked: false },
    this_month: {
      month: '2026-12',
      due: inr('6000.00'),
      settled: inr('0.00'),
      balance: inr('6000.00'),
      balance_state: 'to_pay',
      projected: true,
    },
    version: 1,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  };
}

function milk(): HisaabItem {
  return makeItem({
    id: MILK,
    kind: 'supply',
    role: 'milk',
    label: 'Milk (Gokul)',
    pay_basis: 'per_unit',
    unit: 'litre',
    default_quantity: '1.5',
    work_days: [1, 2, 3, 4, 5, 6, 7],
    paid_leaves_per_month: 0,
    deduct_absences: false,
    current_rate: inr('60.00'),
    advance_outstanding: inr('0.00'),
    today: {
      date: '2026-12-22',
      scheduled: true,
      status: 'delivered',
      marked: false,
      quantity: '1.5',
    },
    this_month: {
      month: '2026-12',
      due: inr('2760.00'),
      settled: inr('2760.00'),
      balance: inr('0.00'),
      balance_state: 'settled',
      projected: true,
    },
  });
}

/** December 2026 for the cook: Sundays off, the 2nd absent (marked). */
function decemberDays(): HisaabDay[] {
  return Array.from({ length: 31 }, (_, i) => {
    const date = `2026-12-${String(i + 1).padStart(2, '0')}`;
    const sunday = new Date(`${date}T00:00:00Z`).getUTCDay() === 0;
    if (i === 1)
      return {
        date,
        in_range: true,
        scheduled: true,
        status: 'absent',
        marked: true,
        future: false,
      };
    return {
      date,
      in_range: true,
      scheduled: !sunday,
      status: sunday ? 'off' : 'present',
      marked: false,
      future: i + 1 > 22,
    };
  });
}

function makeMonth(overrides: Partial<HisaabMonth> = {}): HisaabMonth {
  return {
    item_id: COOK,
    month: '2026-12',
    currency: 'INR',
    kind: 'helper',
    pay_basis: 'monthly',
    working_days: 27,
    scheduled_days: 27,
    worked_days: '26',
    absent_days: 1,
    half_days: 0,
    paid_leave_days: 0,
    extra_days: '0',
    unpaid_days: '0',
    paid_leaves_per_month: 1,
    deduct_absences: true,
    delivered_days: 0,
    skipped_days: 0,
    total_quantity: '0',
    days: decemberDays(),
    lines: [
      {
        code: 'salary',
        quantity: '27',
        rate: inr('6000.00'),
        working_days: 27,
        amount: inr('6000.00'),
        subtract: false,
      },
    ],
    earned: inr('6000.00'),
    bonuses: inr('1000.00'),
    deductions: inr('0.00'),
    due: inr('7000.00'),
    paid: inr('5000.00'),
    advance_recovered: inr('1500.00'),
    balance: inr('500.00'),
    balance_state: 'to_pay',
    projected: true,
    entries: [
      {
        id: 'e1',
        kind: 'payment',
        month: '2026-12',
        on_date: '2026-12-21',
        amount: inr('5000.00'),
        advance_recovered: inr('1500.00'),
        transaction_id: '5a1b2c3d-3333-4333-8333-000000000001',
        created_at: '2026-12-21T00:00:00Z',
      },
    ],
    advance_outstanding: inr('500.00'),
    ...overrides,
  };
}

// Load the lazy route modules once up front so a cold transform cannot outlast the query timeouts.
beforeAll(async () => {
  await Promise.all([
    import('./HisaabPage'),
    import('./HisaabNewPage'),
    import('./HisaabItemPage'),
    import('./HisaabEditPage'),
  ]);
});

describe('HisaabPage', () => {
  it('lists helpers and supplies with this month and marks today in one tap', async () => {
    const marks: unknown[] = [];
    server.use(
      http.get(`${API}/hisaab`, () => HttpResponse.json(envelope([makeItem(), milk()]))),
      http.put(`${API}/hisaab/:id/days/:date`, async ({ request, params }) => {
        marks.push({ id: params.id, date: params.date, body: await request.json() });
        return HttpResponse.json(envelope(makeMonth()));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/hisaab', { user: signedIn() });
    await findPageHeading('Household hisaab');

    expect(await screen.findByRole('link', { name: 'Sunita (cook)' })).toHaveAttribute(
      'href',
      `/hisaab/${COOK}`,
    );
    expect(screen.getByRole('heading', { name: 'Helpers' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Daily supplies' })).toBeInTheDocument();
    // Only what is still to pay is added up: the milk is settled.
    expect(screen.getByText('Still to pay this month').parentElement).toHaveTextContent(
      '₹6,000.00',
    );
    expect(screen.getByText('Settled')).toBeInTheDocument();
    await expectNoAxeViolations(container);

    const today = screen.getByRole('group', { name: 'Today for Sunita (cook)' });
    expect(within(today).getByRole('button', { name: 'Present' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    await user.click(within(today).getByRole('button', { name: 'Absent' }));
    await waitFor(() => {
      expect(marks).toEqual([{ id: COOK, date: '2026-12-22', body: { status: 'absent' } }]);
    });
    const milkToday = screen.getByRole('group', { name: 'Today for Milk (Gokul)' });
    expect(within(milkToday).getByRole('button', { name: 'Delivered' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
  });

  it('invites adding the first helper or supply', async () => {
    server.use(http.get(`${API}/hisaab`, () => HttpResponse.json(envelope([]))));
    renderRoute('/hisaab', { user: signedIn() });
    expect(await screen.findByText('Nothing here yet')).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Add helper or supply' })[0]).toHaveAttribute(
      'href',
      '/hisaab/new',
    );
  });
});

describe('HisaabNewPage', () => {
  it('checks the form, then adds a helper once with an Idempotency-Key', async () => {
    const posts: { key: string | null; body: unknown }[] = [];
    server.use(
      http.post(`${API}/hisaab`, async ({ request }) => {
        posts.push({ key: request.headers.get('Idempotency-Key'), body: await request.json() });
        return HttpResponse.json(envelope(makeItem()), { status: 201 });
      }),
      http.get(`${API}/hisaab/:id`, () => HttpResponse.json(envelope(makeItem()))),
      http.get(`${API}/hisaab/:id/months/:month`, () => HttpResponse.json(envelope(makeMonth()))),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/hisaab/new', { user: signedIn() });
    await findPageHeading('Add helper or supply');
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect(await screen.findByText('Give them a name.')).toBeInTheDocument();
    expect(screen.getByText('Enter an amount above 0.')).toBeInTheDocument();
    expect(posts).toHaveLength(0);

    await user.selectOptions(screen.getByLabelText('Who they are'), 'cook');
    await user.type(screen.getByLabelText('Name'), 'Sunita (cook)');
    await user.type(screen.getByRole('textbox', { name: /Monthly salary/ }), '6,000');
    await user.click(screen.getByLabelText('Deduct absences from the salary'));
    await user.clear(screen.getByLabelText('Paid leaves a month'));
    await user.type(screen.getByLabelText('Paid leaves a month'), '2');
    await user.click(screen.getByRole('button', { name: 'Add' }));

    await findPageHeading('Sunita (cook)');
    expect(posts).toHaveLength(1);
    expect(posts[0]?.key).toBeTruthy();
    expect(posts[0]?.body).toMatchObject({
      kind: 'helper',
      role: 'cook',
      label: 'Sunita (cook)',
      currency: 'INR',
      pay_basis: 'monthly',
      rate: '6000',
      work_days: [1, 2, 3, 4, 5, 6],
      paid_leaves_per_month: 2,
      deduct_absences: true,
    });
  });

  it('asks a supply for its unit and usual quantity', async () => {
    const posts: unknown[] = [];
    server.use(
      http.post(`${API}/hisaab`, async ({ request }) => {
        posts.push(await request.json());
        return HttpResponse.json(envelope(milk()), { status: 201 });
      }),
      http.get(`${API}/hisaab/:id`, () => HttpResponse.json(envelope(milk()))),
      http.get(`${API}/hisaab/:id/months/:month`, () =>
        HttpResponse.json(envelope(makeMonth({ item_id: MILK, kind: 'supply' }))),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/hisaab/new?kind=supply', { user: signedIn() });
    await findPageHeading('Add helper or supply');
    expect(screen.getByRole('radio', { name: /Daily supply/ })).toBeChecked();
    await user.type(screen.getByLabelText('Name'), 'Milk (Gokul)');
    await user.clear(screen.getByLabelText('Usual quantity a day'));
    await user.type(screen.getByLabelText('Usual quantity a day'), '1.234');
    await user.type(screen.getByLabelText(/Price per litre/), '60');
    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect(await screen.findByText(/Enter a quantity above 0 and up to 1000/)).toBeInTheDocument();
    await user.clear(screen.getByLabelText('Usual quantity a day'));
    await user.type(screen.getByLabelText('Usual quantity a day'), '1.5');
    await user.click(screen.getByRole('button', { name: 'Add' }));
    await findPageHeading('Milk (Gokul)');
    expect(posts[0]).toMatchObject({
      kind: 'supply',
      role: 'milk',
      pay_basis: 'per_unit',
      unit: 'litre',
      default_quantity: '1.5',
      rate: '60',
    });
    expect(posts[0]).not.toHaveProperty('deduct_absences');
  });
});

describe('HisaabItemPage', () => {
  it('shows the month’s sum, marks a day and moves between months', async () => {
    const months: string[] = [];
    const marks: unknown[] = [];
    server.use(
      http.get(`${API}/hisaab/:id`, () => HttpResponse.json(envelope(makeItem()))),
      http.get(`${API}/hisaab/:id/months/:month`, ({ params }) => {
        months.push(String(params.month));
        return HttpResponse.json(envelope(makeMonth({ month: String(params.month) })));
      }),
      http.put(`${API}/hisaab/:id/days/:date`, async ({ request, params }) => {
        marks.push({ date: params.date, body: await request.json() });
        return HttpResponse.json(envelope(makeMonth()));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/hisaab/${COOK}`, { user: signedIn() });
    await findPageHeading('Sunita (cook)');

    expect(await screen.findByText('27 days × ₹6,000.00 ÷ 27 working days')).toBeInTheDocument();
    const sum =
      screen.getByRole('heading', { name: 'The month’s sum' }).closest('section') ?? document.body;
    expect(within(sum).getByText('Bonuses').closest('div')).toHaveTextContent('₹1,000.00');
    expect(within(sum).getByText('Advance adjusted').closest('div')).toHaveTextContent(
      '− ₹1,500.00',
    );
    expect(within(sum).getByText('Balance').closest('div')).toHaveTextContent('₹500.00');
    expect(screen.getByText('Worked 26 of 27 days · 1 absent')).toBeInTheDocument();
    expect(screen.getByText('Linked to a transaction')).toBeInTheDocument();
    await expectNoAxeViolations(container);

    // A marked day says so; choosing a day opens it.
    expect(
      screen.getByRole('button', { name: 'December 2, 2026, Absent, marked by you' }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'December 3, 2026, Present' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('radio', { name: 'Half day' }));
    await user.click(within(dialog).getByRole('button', { name: 'Save day' }));
    await waitFor(() => {
      expect(marks).toEqual([{ date: '2026-12-03', body: { status: 'half_day' } }]);
    });

    await user.click(screen.getByRole('button', { name: 'Previous month' }));
    expect(await screen.findByRole('heading', { name: 'November 2026' })).toBeInTheDocument();
    await waitFor(() => {
      expect(months).toContain('2026-11');
    });
    // Not past next month.
    await user.click(screen.getByRole('button', { name: 'Next month' }));
    await user.click(screen.getByRole('button', { name: 'Next month' }));
    expect(await screen.findByRole('heading', { name: 'January 2027' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Next month' })).toBeDisabled();
  });

  it('records a payment that adjusts the advance and explains a refusal', async () => {
    const entries: { key: string | null; body: unknown }[] = [];
    server.use(
      http.get(`${API}/hisaab/:id`, () => HttpResponse.json(envelope(makeItem()))),
      http.get(`${API}/hisaab/:id/months/:month`, () => HttpResponse.json(envelope(makeMonth()))),
      http.post(`${API}/hisaab/:id/entries`, async ({ request }) => {
        const body = (await request.json()) as { advance_recovered?: string };
        entries.push({ key: request.headers.get('Idempotency-Key'), body });
        if (body.advance_recovered === '900') {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [
                {
                  message: 'x',
                  code: 'advance_exceeds_outstanding',
                  params: { outstanding: '500.00' },
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(envelope(makeMonth().entries[0]), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/hisaab/${COOK}`, { user: signedIn() });
    await findPageHeading('Sunita (cook)');
    await user.click(await screen.findByRole('button', { name: 'Record payment' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record payment' });
    await user.type(within(dialog).getByLabelText(/^Amount/), '4500');
    await user.type(within(dialog).getByLabelText(/Adjust from the advance/), '900');
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(
      await within(dialog).findByText('This is more than the advance still to adjust.'),
    ).toBeInTheDocument();

    await user.clear(within(dialog).getByLabelText(/Adjust from the advance/));
    await user.type(within(dialog).getByLabelText(/Adjust from the advance/), '500');
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    expect(entries).toHaveLength(2);
    expect(entries[1]?.body).toMatchObject({
      kind: 'payment',
      month: '2026-12',
      amount: '4500',
      advance_recovered: '500',
    });
    // A retry of the same form keeps its Idempotency-Key.
    expect(entries[0]?.key).toBe(entries[1]?.key);
  });

  it('keeps an archived item read-only until it is restored', async () => {
    let item = makeItem({ archived: true });
    const restores: unknown[] = [];
    server.use(
      http.get(`${API}/hisaab/:id`, () => HttpResponse.json(envelope(item))),
      http.get(`${API}/hisaab/:id/months/:month`, () => HttpResponse.json(envelope(makeMonth()))),
      http.post(`${API}/hisaab/:id/restore`, async ({ request }) => {
        restores.push(await request.json());
        item = makeItem({ version: 2 });
        return HttpResponse.json(envelope(item));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/hisaab/${COOK}`, { user: signedIn() });
    await findPageHeading('Sunita (cook)');
    expect(
      await screen.findByText('You can read every month. Restore it to mark days or add money.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Record payment' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Remove Payment/ })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Restore' }));
    const dialog = await screen.findByRole('dialog', { name: 'Restore this?' });
    await user.click(within(dialog).getByRole('button', { name: 'Restore' }));
    expect(await screen.findByRole('button', { name: 'Record payment' })).toBeInTheDocument();
    expect(restores).toEqual([{ version: 1 }]);
  });
});
