import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { components } from '@/shared/api/schema';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  CLAIM_ID,
  makeClaim,
  makeClaimsSummary,
  PAYER_ID,
  TX_A,
  TX_B,
} from '@/tests/claimsFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { money } from '@/tests/financeFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { foreignCurrencies, isValidRate } from '../preview';

type Schemas = components['schemas'];

const user = () => makeUser({ onboarding_completed: true, base_currency: 'INR' });

function expense(
  id: string,
  amount: string,
  currency: string,
  description: string,
): Schemas['ReimbursableExpenseDTO'] {
  return {
    transaction_id: id,
    local_date: '2026-10-05',
    amount: money(amount, currency),
    account_name: 'Card',
    payer_id: PAYER_ID,
    payer_name: 'Acme Corp',
    status: 'unclaimed',
    has_receipt: false,
    source: 'manual',
    marked_at: '2026-10-05T10:00:00Z',
    description,
  };
}

function builderBackend(record: { reimbursables: URL[]; created: unknown[] }) {
  server.use(
    http.get(`${API}/claims/payers`, () =>
      HttpResponse.json(
        envelope([
          {
            id: PAYER_ID,
            name: 'Acme Corp',
            archived: false,
            open_claims: 0,
            unclaimed_count: 2,
            version: 1,
            created_at: '2026-10-01T00:00:00Z',
          },
        ]),
      ),
    ),
    http.get(`${API}/claims/reimbursables`, ({ request }) => {
      record.reimbursables.push(new URL(request.url));
      return HttpResponse.json(
        envelope([
          expense(TX_A, '4000.00', 'INR', 'Hotel'),
          expense(TX_B, '50.00', 'USD', 'Software'),
        ]),
      );
    }),
    http.post(`${API}/claims`, async ({ request }) => {
      record.created.push(await request.json());
      return HttpResponse.json(envelope(makeClaim()), { status: 201 });
    }),
    http.get(`${API}/claims/${CLAIM_ID}`, () => HttpResponse.json(envelope(makeClaim()))),
  );
}

describe('Claim builder', () => {
  it('builds a claim from a date range with one rate per currency, shown with the converted amount', async () => {
    const record = { reimbursables: [] as URL[], created: [] as unknown[] };
    builderBackend(record);
    renderRoute('/claims/new', { user: user() });
    await findPageHeading('New reimbursement claim');
    await userEvent.type(screen.getByRole('textbox', { name: /^Title/ }), 'October travel');
    await screen.findByRole('option', { name: 'Acme Corp' });
    await userEvent.selectOptions(screen.getByRole('combobox', { name: /^Payer/ }), PAYER_ID);
    await userEvent.click(
      screen.getByRole('radio', { name: 'Every unclaimed expense in a date range' }),
    );
    expect(
      screen.getByText('Choose both dates to see which expenses will be added.'),
    ).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('Expenses from'), '2026-10-01');
    await userEvent.type(screen.getByLabelText('Expenses to'), '2026-10-31');
    expect(await screen.findByText('2 expenses will be added')).toBeInTheDocument();
    const ranged = record.reimbursables.at(-1)!;
    expect(ranged.searchParams.get('from')).toBe('2026-10-01');
    expect(ranged.searchParams.get('to')).toBe('2026-10-31');
    expect(ranged.searchParams.get('status')).toBe('unclaimed');

    // One rate field for USD; saving without it puts the error on that field.
    const rate = screen.getByRole('textbox', { name: /^Rate \(INR per 1 USD\)/ });
    expect(screen.getByText('Needs a USD rate')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Save claim' }));
    expect(rate).toHaveAccessibleDescription(/Enter a rate above zero for USD\./);
    expect(record.created).toHaveLength(0);
    await expectNoAxeViolations();

    await userEvent.type(rate, '83.25');
    expect(screen.getByText('4162.50 INR at 83.25 INR per 1 USD')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Save claim' }));
    await waitFor(() => {
      expect(record.created).toHaveLength(1);
    });
    expect(record.created[0]).toEqual({
      title: 'October travel',
      currency: 'INR',
      payer_id: PAYER_ID,
      range: { from: '2026-10-01', to: '2026-10-31' },
      fx_rates: [{ currency: 'USD', rate: '83.25' }],
    });
  });

  it('builds a claim by hand and puts a missing title on its field', async () => {
    const record = { reimbursables: [] as URL[], created: [] as unknown[] };
    builderBackend(record);
    renderRoute('/claims/new', { user: user() });
    await findPageHeading('New reimbursement claim');
    await screen.findByRole('option', { name: 'Acme Corp' });
    await userEvent.selectOptions(screen.getByRole('combobox', { name: /^Payer/ }), PAYER_ID);
    await userEvent.click(await screen.findByRole('checkbox', { name: /^Hotel/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Save claim' }));
    expect(screen.getByRole('textbox', { name: /^Title/ })).toHaveAccessibleDescription(
      /Give the claim a title\./,
    );
    await userEvent.type(screen.getByRole('textbox', { name: /^Title/ }), 'Hotel');
    await userEvent.click(screen.getByRole('button', { name: 'Save claim' }));
    await waitFor(() => {
      expect(record.created).toHaveLength(1);
    });
    expect(record.created[0]).toMatchObject({ items: [{ transaction_id: TX_A }] });
    expect(record.created[0]).not.toHaveProperty('fx_rates');
  });
});

describe('Claim detail actions', () => {
  it('keeps an approved amount above the claimed amount on its field', async () => {
    let approved = 0;
    server.use(
      http.get(`${API}/claims/${CLAIM_ID}`, () =>
        HttpResponse.json(
          envelope(makeClaim({ status: 'submitted', actions: ['approve', 'cancel', 'export'] })),
        ),
      ),
      http.post(`${API}/claims/${CLAIM_ID}/approve`, () => {
        approved += 1;
        return HttpResponse.json(envelope(makeClaim({ status: 'approved' })));
      }),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    await userEvent.click(screen.getByRole('button', { name: 'Record approval' }));
    const dialog = await screen.findByRole('dialog');
    const amounts = within(dialog).getAllByRole('textbox', { name: /^Approved amount/ });
    await userEvent.clear(amounts[0]!);
    await userEvent.type(amounts[0]!, '99999');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save approval' }));
    expect(amounts[0]).toHaveAccessibleDescription(/cannot be more than ₹4,000\.00/);
    expect(approved).toBe(0);
  });

  it('reloads the claim and says so when it changed elsewhere (409)', async () => {
    let reads = 0;
    server.use(
      http.get(`${API}/claims/${CLAIM_ID}`, () => {
        reads += 1;
        return HttpResponse.json(envelope(makeClaim({ version: reads })));
      }),
      http.post(`${API}/claims/${CLAIM_ID}/cancel`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 }),
      ),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel claim' }));
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel claim' }));
    expect(await within(dialog).findByText(/changed somewhere else/i)).toBeInTheDocument();
    await waitFor(() => {
      expect(reads).toBeGreaterThan(1);
    });
  });

  it('explains when incoming transactions cannot be loaded for linking', async () => {
    server.use(
      http.get(`${API}/claims/${CLAIM_ID}`, () =>
        HttpResponse.json(
          envelope(
            makeClaim({ status: 'approved', actions: ['record_payment', 'close', 'export'] }),
          ),
        ),
      ),
      http.get(`${API}/claims/${CLAIM_ID}/payment-candidates`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    await userEvent.click(screen.getByRole('button', { name: 'Record a payment' }));
    const dialog = await screen.findByRole('dialog');
    await userEvent.click(
      within(dialog).getByRole('radio', { name: 'Link a transaction I already have' }),
    );
    expect(
      await within(dialog).findByText('We couldn’t load your incoming transactions'),
    ).toBeInTheDocument();
  });
});

describe('Claims settings', () => {
  it('explains a failed settings load instead of hiding the switches', async () => {
    server.use(
      http.get(`${API}/claims/summary`, () => HttpResponse.json(envelope(makeClaimsSummary()))),
      http.get(`${API}/claims`, () =>
        HttpResponse.json({ ...envelope([]), meta: { request_id: 'r', next_cursor: null } }),
      ),
      http.get(`${API}/claims/settings`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/claims', { user: user() });
    expect(await screen.findByText('We couldn’t load your claim settings')).toBeInTheDocument();
  });
});

describe('builder rates', () => {
  it('needs one positive rate per foreign currency', () => {
    expect(isValidRate('83.25')).toBe(true);
    expect(isValidRate('0')).toBe(false);
    expect(isValidRate('-1')).toBe(false);
    expect(isValidRate('')).toBe(false);
    expect(
      foreignCurrencies(
        [
          { amount: { currency: 'USD' } },
          { amount: { currency: 'INR' } },
          { amount: { currency: 'EUR' } },
          { amount: { currency: 'USD' } },
        ],
        'INR',
      ),
    ).toEqual(['EUR', 'USD']);
  });
});
