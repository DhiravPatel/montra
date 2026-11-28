import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { HoldingDetail, NetWorthTimeline, Portfolio } from '../types';

const user = makeUser({ onboarding_completed: true });
const HOLDING_ID = '11111111-1111-4111-8111-111111111111';

function money(amount: string, currency = 'INR') {
  const [whole = '0', fraction = ''] = amount.replace('-', '').split('.');
  const minor =
    Number(whole + fraction.padEnd(2, '0').slice(0, 2)) * (amount.startsWith('-') ? -1 : 1);
  return { amount, amount_minor: minor, currency };
}

const holding = {
  id: HOLDING_ID,
  holding_type: 'fd',
  label: 'SBI FD',
  institution_label: 'SBI',
  currency: 'INR',
  counted_in_account: false,
  started_on: '2026-11-01',
  status: 'active',
  archived: false,
  value: { amount: money('100000.00'), source: 'cost', stale: false },
  net_invested: money('100000.00'),
  gain: money('0.00'),
  maturity: {
    date: '2031-11-01',
    value: money('141477.82'),
    basis: 'terms',
    days_left: 1809,
    due: false,
    reminders: [30, 7],
  },
  version: 1,
  created_at: '2026-11-01T00:00:00Z',
} as const;

const noData = {
  available: false,
  reason: 'no_value',
  formula: 'Σ CFᵢ ÷ (1 + x)^((dᵢ − d₀) ÷ 365) = 0',
  flows: [],
  excluded_after_value: 0,
  holdings_without_value: 1,
};

const portfolio = {
  as_of: '2026-11-18',
  currencies: [
    {
      currency: 'INR',
      value: money('100000.00'),
      net_invested: money('100000.00'),
      gain: money('0.00'),
      xirr: noData,
      holding_count: 1,
      by_type: [
        {
          holding_type: 'fd',
          value: money('100000.00'),
          count: 1,
          share_basis_points: 10000,
          share_percent: '100.00',
        },
      ],
    },
  ],
  by_currency: [{ currency: 'INR', value: money('100000.00'), holding_count: 1 }],
  stale: [],
  maturities: [],
  holdings: [holding],
  ended_count: 0,
  archived_count: 0,
  limit: 500,
  used: 1,
  not_advice: 'Montra shows what the numbers are.',
} as unknown as Portfolio;

const detail = {
  holding,
  terms: {
    amount: money('100000.00'),
    rate_percent: '7',
    compounding: 'quarterly',
    tenure_months: 60,
    tenure_days: 0,
  },
  maturity: {
    date: '2031-11-01',
    value: money('141477.82'),
    basis: 'terms',
    label_code: 'as_per_terms',
    label: 'As per these terms',
    as_per_terms: money('141477.82'),
    calculation: {
      formula: 'P × (1 + r ÷ n)^q × (1 + r × (m ÷ 12 + d ÷ 365))',
      inputs: {
        principal: money('100000.00'),
        rate_percent: '7',
        compounding: 'quarterly',
        tenure_months: 60,
        tenure_days: 0,
        started_on: '2026-11-01',
      },
      periods: 20,
      per_year: 4,
      rem_months: 0,
      rem_days: 0,
      exact: {
        rounded: money('141477.82'),
        decimal: '141477.819576',
        rounding_difference: '0.000424',
        exact: false,
      },
      invested: money('100000.00'),
      interest: money('41477.82'),
      precision: 'exact',
    },
  },
  schedule: [{ n: 1, date: '2031-11-01', kind: 'maturity', balance: money('141477.82') }],
  flows: [
    {
      id: '22222222-2222-4222-8222-222222222222',
      kind: 'invest',
      date: '2026-11-01',
      amount: money('100000.00'),
      signed: money('-100000.00'),
      source: 'opening',
      voided: false,
      created_at: '2026-11-01T00:00:00Z',
    },
  ],
  values: [],
  value_series: [],
  xirr: noData,
  put_in: money('100000.00'),
  taken_out: money('0.00'),
  renewal_chain: [
    { id: HOLDING_ID, label: 'SBI FD', started_on: '2026-11-01', status: 'active', current: true },
  ],
  actions: {
    edit: true,
    add_flow: true,
    add_value: true,
    record_maturity: true,
    renew: true,
    close: true,
    archive: true,
    restore: false,
  },
  not_advice: 'Montra shows what the numbers are.',
} as unknown as HoldingDetail;

const parts = {
  currency: 'INR',
  accounts_assets: money('254000.00'),
  accounts_liabilities: money('2000.00'),
  accounts_net: money('252000.00'),
  holdings: money('6500.00'),
  recorded_owed_to_me: money('1000.00'),
  recorded_i_owe: money('0.00'),
  claims_receivable: money('0.00'),
  total: money('259500.00'),
};

const timeline = {
  from: '2026-08-20',
  to: '2026-11-18',
  points: [{ date: '2026-11-18', live: true, currencies: [parts] }],
  current: { date: '2026-11-18', live: true, currencies: [parts] },
  rule_code: 'no_double_counting',
  rule: 'Accounts count their ledger balance once.',
  recorded_label_code: 'recorded_not_guaranteed',
  recorded_label: 'Recorded, not guaranteed.',
} as unknown as NetWorthTimeline;

describe('Investments', () => {
  it('shows the portfolio per currency with allocation and "not enough data" for XIRR', async () => {
    server.use(
      http.get(`${API}/investments/portfolio`, () => HttpResponse.json(envelope(portfolio))),
      http.get(`${API}/investments/settings`, () =>
        HttpResponse.json(envelope({ value_reminder: false, version: 0 })),
      ),
    );
    const { container } = renderRoute('/investments', { user });
    await findPageHeading('Investments');
    expect(await screen.findByRole('link', { name: 'SBI FD' })).toBeInTheDocument();
    expect(screen.getAllByText('Not enough data').length).toBeGreaterThan(0);
    expect(screen.getByRole('figure', { name: 'Allocation by type in INR' })).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows an empty state with no holdings', async () => {
    server.use(
      http.get(`${API}/investments/portfolio`, () =>
        HttpResponse.json(
          envelope({ ...portfolio, holdings: [], currencies: [], by_currency: [], used: 0 }),
        ),
      ),
      http.get(`${API}/investments/settings`, () =>
        HttpResponse.json(envelope({ value_reminder: false, version: 0 })),
      ),
    );
    renderRoute('/investments', { user });
    expect(await screen.findByText('No investments yet')).toBeInTheDocument();
  });

  it('shows the maturity as per these terms with the calculation and rounding', async () => {
    server.use(
      http.get(`${API}/investments/holdings/${HOLDING_ID}`, () =>
        HttpResponse.json(envelope(detail)),
      ),
    );
    const u = userEvent.setup();
    const { container } = renderRoute(`/investments/holdings/${HOLDING_ID}`, { user });
    await findPageHeading('SBI FD');
    expect(screen.getByText('As per these terms')).toBeInTheDocument();
    await u.click(screen.getByRole('button', { name: 'Show the calculation' }));
    expect(screen.getByTestId('maturity-exact')).toHaveTextContent('141477.819576');
    expect(screen.getByText(/141477\.819576 → 141477\.82/)).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('answers 404 with a not-found state', async () => {
    server.use(
      http.get(`${API}/investments/holdings/${HOLDING_ID}`, () =>
        HttpResponse.json({ error: { code: 'NOT_FOUND', message: 'Not found.' } }, { status: 404 }),
      ),
    );
    renderRoute(`/investments/holdings/${HOLDING_ID}`, { user });
    expect(await screen.findByText('Investment not found')).toBeInTheDocument();
  });

  it('shows net worth with its parts and the no-double-counting rule', async () => {
    server.use(http.get(`${API}/net-worth`, () => HttpResponse.json(envelope(timeline))));
    server.use(
      http.get(`${API}/net-worth/breakdown`, () =>
        HttpResponse.json(
          envelope({
            date: '2026-11-18',
            live: true,
            currencies: [parts],
            holdings: [],
            rule_code: 'no_double_counting',
            rule: 'x',
          }),
        ),
      ),
    );
    const { container } = renderRoute('/net-worth', { user });
    await findPageHeading('Net worth');
    expect(screen.getByTestId('no-double-counting')).toHaveTextContent(/counts its balance once/);
    const breakdown = await screen.findByRole('table', { name: /Breakdown on/ });
    expect(within(breakdown).getByText('Investments (not in an account)')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('shows a stale value with its date and badge, and the stale list', async () => {
    const stale = {
      ...holding,
      id: '33333333-3333-4333-8333-333333333333',
      holding_type: 'mutual_fund',
      label: 'Old fund',
      maturity: undefined,
      value: {
        amount: money('5000.00'),
        source: 'recorded',
        as_of: '2026-05-01',
        days_old: 201,
        stale: true,
      },
    };
    server.use(
      http.get(`${API}/investments/portfolio`, () =>
        HttpResponse.json(
          envelope({
            ...portfolio,
            holdings: [holding, stale],
            stale: [
              {
                holding_id: stale.id,
                label: 'Old fund',
                holding_type: 'mutual_fund',
                as_of: '2026-05-01',
                days_old: 201,
                value: money('5000.00'),
              },
            ],
          }),
        ),
      ),
      http.get(`${API}/investments/settings`, () =>
        HttpResponse.json(envelope({ value_reminder: false, version: 0 })),
      ),
    );
    renderRoute('/investments', { user });
    const links = await screen.findAllByRole('link', { name: 'Old fund' });
    const row = links.map((link) => link.closest('tr')).find(Boolean)!;
    expect(within(row).getByText('Stale')).toBeInTheDocument();
    expect(within(row).getByText(/^as of .*2026/)).toBeInTheDocument();
    expect(screen.getByText(/201 days ago/)).toBeInTheDocument();
  });

  it('reloads the holding and says so when it changed elsewhere (409 VERSION_CONFLICT)', async () => {
    let reads = 0;
    server.use(
      http.get(`${API}/investments/holdings/${HOLDING_ID}`, () => {
        reads += 1;
        return HttpResponse.json(
          envelope({ ...detail, holding: { ...holding, version: reads === 1 ? 1 : 2 } }),
        );
      }),
      http.post(`${API}/investments/holdings/${HOLDING_ID}/archive`, () =>
        HttpResponse.json(
          { error: { code: 'VERSION_CONFLICT', message: 'Changed.' } },
          { status: 409 },
        ),
      ),
    );
    const u = userEvent.setup();
    renderRoute(`/investments/holdings/${HOLDING_ID}`, { user });
    await findPageHeading('SBI FD');
    await u.click(screen.getByRole('button', { name: 'Archive' }));
    const alert = (await screen.findByText('This changed somewhere else')).closest(
      '[role="alert"]',
    )!;
    expect(alert).toHaveTextContent(/We loaded the latest version/);
    await vi.waitFor(() => {
      expect(reads).toBe(2);
    });
  });

  it('edits only the changed fields with the version, and words masked_only itself', async () => {
    const bodies: unknown[] = [];
    let current = detail;
    server.use(
      http.get(`${API}/investments/holdings/${HOLDING_ID}`, () =>
        HttpResponse.json(envelope(current)),
      ),
      http.get(`${API}/accounts`, () => HttpResponse.json(envelope([]))),
      http.patch(`${API}/investments/holdings/${HOLDING_ID}`, async ({ request }) => {
        const body = (await request.json()) as { label?: string };
        bodies.push(body);
        if (body.label?.includes('1234')) {
          return HttpResponse.json(
            {
              error: {
                code: 'VALIDATION_ERROR',
                message: 'Invalid.',
                details: [
                  {
                    field: 'body.label',
                    code: 'masked_only',
                    message: 'SERVER TEXT',
                    params: { max: '4' },
                  },
                ],
              },
            },
            { status: 422 },
          );
        }
        current = {
          ...detail,
          holding: { ...detail.holding, label: body.label ?? '', version: 2 },
        };
        return HttpResponse.json(envelope(current));
      }),
    );
    const u = userEvent.setup();
    renderRoute(`/investments/holdings/${HOLDING_ID}`, { user });
    await findPageHeading('SBI FD');
    await u.click(screen.getByRole('button', { name: 'Edit investment' }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit investment' });
    const label = within(dialog).getByRole('textbox', { name: /^Label/ });
    await u.clear(label);
    await u.type(label, 'FD 12345678');
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    expect(
      await within(dialog).findAllByText(/never stores account or folio numbers/),
    ).not.toHaveLength(0);
    expect(within(dialog).queryByText('SERVER TEXT')).not.toBeInTheDocument();
    await u.clear(label);
    await u.type(label, 'SBI FD 2031');
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await findPageHeading('SBI FD 2031');
    expect(bodies.at(-1)).toEqual({ version: 1, label: 'SBI FD 2031' });
  });

  it('labels a PPF projection "estimate at {rate} %" with its calculation one click away', async () => {
    server.use(
      http.get(`${API}/investments/holdings/${HOLDING_ID}`, () =>
        HttpResponse.json(
          envelope({
            ...detail,
            holding: { ...holding, holding_type: 'ppf', label: 'My PPF', maturity: undefined },
            maturity: undefined,
            schedule: [],
            projection: {
              label_code: 'estimate_at_rate',
              label: 'Estimate at 7.1 %',
              rate_percent: '7.1',
              formula: 'B × (1 + r) + C each year',
              from: money('100000.00'),
              contribution: money('150000.00'),
              years: 1,
              to_date: '2027-11-18',
              value: money('257100.00'),
              exact: {
                rounded: money('257100.00'),
                decimal: '257100',
                rounding_difference: '0',
                exact: true,
              },
              rows: [
                {
                  year: 1,
                  opening: money('100000.00'),
                  added: money('150000.00'),
                  closing: money('257100.00'),
                },
              ],
            },
          }),
        ),
      ),
    );
    const u = userEvent.setup();
    renderRoute(`/investments/holdings/${HOLDING_ID}`, { user });
    await findPageHeading('My PPF');
    expect(screen.getByText('Estimate at 7.1 %')).toBeInTheDocument();
    await u.click(screen.getByRole('button', { name: 'Show the calculation' }));
    expect(screen.getByTestId('projection-formula')).toHaveTextContent('B × (1 + r) + C');
    expect(screen.getByTestId('projection-exact')).toHaveTextContent('257100');
    expect(screen.getByRole('table', { name: 'Estimate year by year' })).toBeInTheDocument();
  });

  it('discloses a converted total’s rates and the currencies left out', async () => {
    const converted = {
      currency: 'USD',
      total: money('3120.00', 'USD'),
      rates: [
        {
          base: 'INR',
          quote: 'USD',
          rate: '0.012',
          source: 'ecb',
          as_of: '2026-11-18T00:00:00Z',
          inverted: false,
        },
      ],
      unconverted: ['AED'],
      rate_policy_code: 'latest_on_or_before',
      rate_policy_params: { date: '2026-11-18' },
    };
    server.use(
      http.get(`${API}/net-worth`, ({ request }) => {
        const display = new URL(request.url).searchParams.get('display_currency');
        const current = { ...timeline.current, ...(display ? { converted } : {}) };
        return HttpResponse.json(envelope({ ...timeline, current }));
      }),
      http.get(`${API}/net-worth/breakdown`, () =>
        HttpResponse.json(
          envelope({
            date: '2026-11-18',
            live: true,
            currencies: [parts],
            holdings: [],
            rule_code: 'no_double_counting',
            rule: 'x',
          }),
        ),
      ),
    );
    const u = userEvent.setup();
    renderRoute('/net-worth', { user });
    await findPageHeading('Net worth');
    await screen.findByRole('table', { name: /Breakdown on/ });
    expect(screen.getAllByText(/recorded, not guaranteed/i).length).toBeGreaterThan(0);
    await u.selectOptions(screen.getByLabelText(/^Also show a converted total in/), 'USD');
    expect(
      await screen.findByText(/^1 INR = 0\.012 USD \(European Central Bank, .*2026\)$/),
    ).toBeInTheDocument();
    expect(screen.getByText('Left out (no rate): AED')).toBeInTheDocument();
  });

  it('shows permission denied when net worth answers 403', async () => {
    server.use(
      http.get(`${API}/net-worth`, () =>
        HttpResponse.json({ error: { code: 'FORBIDDEN', message: 'No.' } }, { status: 403 }),
      ),
    );
    renderRoute('/net-worth', { user });
    expect(await screen.findByText('You don’t have access to this')).toBeInTheDocument();
  });

  it('asks for a label before adding a holding', async () => {
    const u = userEvent.setup();
    renderRoute('/investments/new', { user });
    await findPageHeading('Add an investment');
    await u.click(screen.getByRole('button', { name: 'Add investment' }));
    expect(screen.getByText('Enter a label.')).toBeInTheDocument();
  });
});

describe('Edit deposit terms and SIP', () => {
  /** Serves `state.detail`; PATCH bodies are recorded and answered by `answer`. */
  function serve(
    state: { detail: HoldingDetail; reads: number },
    answer: (body: Record<string, unknown>) => Response | HoldingDetail,
    bodies: Record<string, unknown>[],
  ) {
    server.use(
      http.get(`${API}/investments/holdings/${HOLDING_ID}`, () => {
        state.reads += 1;
        return HttpResponse.json(envelope(state.detail));
      }),
      http.get(`${API}/accounts`, () => HttpResponse.json(envelope([]))),
      http.patch(`${API}/investments/holdings/${HOLDING_ID}`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        bodies.push(body);
        const out = answer(body);
        if (out instanceof Response) return out;
        state.detail = out;
        return HttpResponse.json(envelope(out));
      }),
    );
  }

  async function openEdit(heading: string) {
    const u = userEvent.setup();
    renderRoute(`/investments/holdings/${HOLDING_ID}`, { user });
    await findPageHeading(heading);
    await u.click(screen.getByRole('button', { name: 'Edit investment' }));
    return { u, dialog: await screen.findByRole('dialog', { name: 'Edit investment' }) };
  }

  const fund = {
    ...holding,
    holding_type: 'mutual_fund',
    label: 'Index fund',
    maturity: undefined,
  };
  const fundDetail = (sip?: object) =>
    ({
      ...detail,
      holding: { ...fund, ...(sip ? { sip } : {}) },
      terms: {},
      maturity: undefined,
      schedule: [],
      renewal_chain: [],
    }) as unknown as HoldingDetail;

  it('changes an active FD’s rate, tenure and compounding, checking them first', async () => {
    const bodies: Record<string, unknown>[] = [];
    const state = { detail, reads: 0 };
    serve(
      state,
      (body) =>
        ({
          ...detail,
          holding: { ...holding, version: 2 },
          terms: { ...detail.terms, ...body },
        }) as unknown as HoldingDetail,
      bodies,
    );
    const { u, dialog } = await openEdit('SBI FD');
    expect(within(dialog).queryByRole('checkbox', { name: /SIP/ })).not.toBeInTheDocument();
    const rate = within(dialog).getByRole('textbox', { name: /^Annual rate/ });
    const months = within(dialog).getByRole('textbox', { name: /^Tenure in months/ });
    const days = within(dialog).getByRole('textbox', { name: /^Extra days/ });
    await u.clear(months);
    await u.type(months, 'six');
    await u.clear(days);
    await u.type(days, '400');
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    expect(months).toHaveAccessibleDescription(/Enter a whole number\./);
    expect(days).toHaveAccessibleDescription(/Enter 0 to 365 extra days\./);
    expect(bodies).toHaveLength(0);
    await expectNoAxeViolations();

    await u.clear(rate);
    await u.type(rate, '7.5');
    await u.clear(months);
    await u.type(months, '72');
    await u.clear(days);
    await u.type(days, '0');
    await u.selectOptions(
      within(dialog).getByRole('combobox', { name: /^Compounding/ }),
      'monthly',
    );
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await vi.waitFor(() => {
      expect(bodies).toHaveLength(1);
    });
    expect(bodies[0]).toEqual({
      version: 1,
      rate_percent: '7.5',
      tenure_months: 72,
      compounding: 'monthly',
    });
  });

  it('shows a coded field error from the server on its field', async () => {
    const bodies: Record<string, unknown>[] = [];
    serve(
      { detail, reads: 0 },
      () =>
        HttpResponse.json(
          {
            error: {
              code: 'VALIDATION_ERROR',
              message: 'Invalid.',
              details: [
                {
                  field: 'body.tenure_months',
                  code: 'out_of_range',
                  message: 'Enter a tenure of at least 1 day.',
                  params: { min: '1' },
                },
              ],
            },
          },
          { status: 422 },
        ),
      bodies,
    );
    const { u, dialog } = await openEdit('SBI FD');
    const months = within(dialog).getByRole('textbox', { name: /^Tenure in months/ });
    await u.clear(months);
    await u.type(months, '0');
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await vi.waitFor(() => {
      expect(months).toHaveAttribute('aria-invalid', 'true');
    });
    expect(bodies[0]).toEqual({ version: 1, tenure_months: 0 });
  });

  it('keeps an RD to whole months at quarterly compounding', async () => {
    const bodies: Record<string, unknown>[] = [];
    const rd = {
      ...detail,
      holding: { ...holding, holding_type: 'rd', label: 'Post office RD' },
      terms: { ...detail.terms, tenure_days: undefined },
    } as unknown as HoldingDetail;
    serve({ detail: rd, reads: 0 }, () => rd, bodies);
    const { u, dialog } = await openEdit('Post office RD');
    expect(
      within(dialog).queryByRole('combobox', { name: /^Compounding/ }),
    ).not.toBeInTheDocument();
    expect(within(dialog).queryByRole('textbox', { name: /^Extra days/ })).not.toBeInTheDocument();
    expect(
      within(dialog).getByText('An RD compounds quarterly and runs in whole months.'),
    ).toBeInTheDocument();
    const months = within(dialog).getByRole('textbox', { name: /^Tenure in months/ });
    await u.clear(months);
    await u.type(months, '36');
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await vi.waitFor(() => {
      expect(bodies).toEqual([{ version: 1, tenure_months: 36 }]);
    });
  });

  it('reloads when the deposit ended meanwhile (409 holding_ended) and stops offering its terms', async () => {
    const bodies: Record<string, unknown>[] = [];
    const ended = {
      ...detail,
      holding: { ...holding, status: 'matured', version: 2 },
    } as unknown as HoldingDetail;
    const state = { detail, reads: 0 };
    serve(
      state,
      () => {
        state.detail = ended;
        return HttpResponse.json(
          {
            error: {
              code: 'CONFLICT',
              message: 'Ended.',
              details: [{ field: '', code: 'holding_ended', message: 'This holding has ended.' }],
            },
          },
          { status: 409 },
        );
      },
      bodies,
    );
    const { u, dialog } = await openEdit('SBI FD');
    const rate = within(dialog).getByRole('textbox', { name: /^Annual rate/ });
    await u.clear(rate);
    await u.type(rate, '8');
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    expect(await within(dialog).findByText('This investment has ended.')).toBeInTheDocument();
    expect(bodies[0]).toEqual({ version: 1, rate_percent: '8' });
    await vi.waitFor(() => {
      expect(state.reads).toBeGreaterThan(1);
    });
    expect(
      await within(dialog).findByText('This deposit has ended, so its terms stay as they were.'),
    ).toBeInTheDocument();
    expect(within(dialog).queryByRole('textbox', { name: /^Annual rate/ })).not.toBeInTheDocument();
  });

  it('starts a SIP, checking the day first, and sends the schedule with the version', async () => {
    const bodies: Record<string, unknown>[] = [];
    serve(
      { detail: fundDetail(), reads: 0 },
      () => fundDetail({ amount: money('2000.00'), day: 5, start: '2026-12-01' }),
      bodies,
    );
    const { u, dialog } = await openEdit('Index fund');
    expect(within(dialog).queryByRole('textbox', { name: /^Annual rate/ })).not.toBeInTheDocument();
    await u.click(
      within(dialog).getByRole('checkbox', { name: 'Invest a fixed amount every month (SIP)' }),
    );
    const day = within(dialog).getByRole('textbox', { name: /^SIP day/ });
    await u.type(day, '30');
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    expect(day).toHaveAccessibleDescription(/Choose a day from 1 to 28\./);
    expect(
      within(dialog).getByRole('textbox', { name: /^SIP amount/ }),
    ).toHaveAccessibleDescription(/Enter a SIP amount above zero\./);
    expect(bodies).toHaveLength(0);
    await u.type(within(dialog).getByRole('textbox', { name: /^SIP amount/ }), '2,000');
    await u.clear(day);
    await u.type(day, '5');
    const start = within(dialog).getByLabelText(/^SIP starts on/);
    await u.clear(start);
    await u.type(start, '2026-12-01');
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await vi.waitFor(() => {
      expect(bodies).toHaveLength(1);
    });
    expect(bodies[0]).toEqual({
      version: 1,
      sip: { amount: '2000', day: 5, start: '2026-12-01' },
    });
  });

  it('clears a SIP when it is switched off', async () => {
    const bodies: Record<string, unknown>[] = [];
    const withSip = fundDetail({ amount: money('2000.00'), day: 5, start: '2026-12-01' });
    serve({ detail: withSip, reads: 0 }, () => fundDetail(), bodies);
    const { u, dialog } = await openEdit('Index fund');
    const toggle = within(dialog).getByRole('checkbox', {
      name: 'Invest a fixed amount every month (SIP)',
    });
    expect(toggle).toBeChecked();
    expect(within(dialog).getByRole('textbox', { name: /^SIP amount/ })).toHaveValue('2000.00');
    await u.click(toggle);
    expect(toggle).toHaveAccessibleDescription(/removes the schedule/);
    await u.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await vi.waitFor(() => {
      expect(bodies).toEqual([{ version: 1, clear_sip: true }]);
    });
  });
});
