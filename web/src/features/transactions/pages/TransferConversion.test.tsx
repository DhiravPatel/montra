import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type {
  Transaction,
  TransferConversion,
  TransferPairLeg,
  TransferPairSuggestion,
} from '@/shared/finance/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  ACCOUNT_CARD,
  ACCOUNT_CASH,
  TX_GROCERIES,
  makeAccount,
  makeCard,
  makeTransaction,
  makeTransfer,
  money,
} from '@/tests/financeFixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

const signedIn = () => makeUser({ onboarding_completed: true });

const OUT_ID = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbb01';
const IN_ID = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbb02';
const IN_2 = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbb03';

function leg(overrides: Partial<TransferPairLeg> = {}): TransferPairLeg {
  return {
    transaction_id: OUT_ID,
    account_id: ACCOUNT_CASH,
    account_name: 'Wallet',
    type: 'expense',
    direction: 'outflow',
    amount: money('25000.00'),
    local_date: '2026-11-12',
    description: 'NEFT TRF TO HDFC',
    source: 'import',
    version: 4,
    ...overrides,
  };
}

function pair(overrides: Partial<TransferPairSuggestion> = {}): TransferPairSuggestion {
  return {
    from: leg(),
    to: leg({
      transaction_id: IN_ID,
      account_id: ACCOUNT_CARD,
      account_name: 'HDFC Credit',
      type: 'income',
      direction: 'inflow',
      local_date: '2026-11-13',
      description: 'Payment received',
      version: 2,
    }),
    amount: money('25000.00'),
    days_apart: 1,
    confidence: '0.880',
    reason_codes: ['same_amount_and_currency', 'one_day_apart', 'transfer_wording'],
    reasons: ['Same amount and currency on two of your accounts', 'One day apart', 'x'],
    ...overrides,
  };
}

function conversion(overrides: Partial<TransferConversion> = {}): TransferConversion {
  const transfer = makeTransfer({
    from_transaction_id: OUT_ID,
    to_transaction_id: IN_ID,
    fee: undefined,
    fee_transaction_id: undefined,
    conversion_id: 'cccccccc-cccc-4ccc-8ccc-cccccccccc09',
  });
  return {
    id: 'cccccccc-cccc-4ccc-8ccc-cccccccccc09',
    transfer_id: transfer.id,
    from_transaction_id: OUT_ID,
    to_transaction_id: IN_ID,
    origin: 'suggestion',
    status: 'active',
    transfer,
    created_at: '2026-11-17T08:00:00Z',
    ...overrides,
  };
}

function ineligible(reason: string) {
  return HttpResponse.json(
    errorBody({
      code: 'DOMAIN_RULE_VIOLATION',
      details: [
        { code: 'transfer_pair_ineligible', message: 'x', params: { reason, side: 'from' } },
      ],
    }),
    { status: 422 },
  );
}

describe('Transfer suggestions', () => {
  it('explains each pair and converts after an explicit confirmation', async () => {
    let items = [pair()];
    const converts: { key: string | null; body: unknown }[] = [];
    server.use(
      http.get(`${API}/transactions/transfer-suggestions`, () =>
        HttpResponse.json({
          ...envelope(items),
          meta: { ...envelope(items).meta, has_more: false },
        }),
      ),
      http.post(`${API}/transactions/transfers/convert`, async ({ request }) => {
        converts.push({ key: request.headers.get('Idempotency-Key'), body: await request.json() });
        items = [];
        return HttpResponse.json(envelope(conversion()), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/transactions/transfer-suggestions', { user: signedIn() });
    await findPageHeading('Possible transfers');
    const list = await screen.findByRole('list', { name: 'Suggested transfers' });
    const card = within(list).getByRole('region', {
      name: '₹25,000.00 from Wallet to HDFC Credit',
    });
    expect(within(card).getByText('88% match')).toBeInTheDocument();
    expect(within(card).getByText('1 day apart')).toBeInTheDocument();
    // Localized by reason code, not the server's English text.
    expect(within(card).getByText('The description reads like a transfer')).toBeInTheDocument();
    expect(within(card).getByText('NEFT TRF TO HDFC', { exact: false })).toBeInTheDocument();
    await expectNoAxeViolations();

    await user.click(
      within(card).getByRole('button', { name: 'Convert ₹25,000.00 from Wallet to HDFC Credit' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Convert to a transfer?' });
    expect(within(dialog).getByText(/no money moves and no payment is made/)).toBeInTheDocument();
    expect(converts).toHaveLength(0);
    await expectNoAxeViolations();
    await user.click(within(dialog).getByRole('button', { name: 'Convert' }));
    expect(await screen.findByText('Converted to a transfer')).toBeInTheDocument();
    expect(converts).toEqual([
      {
        key: expect.stringMatching(/^web-/) as unknown,
        body: {
          from_transaction_id: OUT_ID,
          from_version: 4,
          to_transaction_id: IN_ID,
          to_version: 2,
          origin: 'suggestion',
        },
      },
    ]);
    expect(await screen.findByText('No possible transfers')).toBeInTheDocument();
  });

  it('dismisses a pair after confirmation', async () => {
    let items = [pair()];
    const dismissals: unknown[] = [];
    server.use(
      http.get(`${API}/transactions/transfer-suggestions`, () =>
        HttpResponse.json({
          ...envelope(items),
          meta: { ...envelope(items).meta, has_more: false },
        }),
      ),
      http.post(`${API}/transactions/transfer-suggestions/dismissals`, async ({ request }) => {
        dismissals.push(await request.json());
        items = [];
        return HttpResponse.json(
          envelope({
            from_transaction_id: OUT_ID,
            to_transaction_id: IN_ID,
            dismissed_at: '2026-11-17T08:00:00Z',
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute('/transactions/transfer-suggestions', { user: signedIn() });
    await findPageHeading('Possible transfers');
    await user.click(
      await screen.findByRole('button', {
        name: 'Not a transfer: ₹25,000.00 from Wallet to HDFC Credit',
      }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Not a transfer?' });
    await user.click(within(dialog).getByRole('button', { name: 'Hide suggestion' }));
    expect(await screen.findByText('Suggestion hidden')).toBeInTheDocument();
    expect(dismissals).toEqual([{ from_transaction_id: OUT_ID, to_transaction_id: IN_ID }]);
    expect(await screen.findByText('No possible transfers')).toBeInTheDocument();
  });

  it('pages with the cursor and shows a stale-version error in the dialog', async () => {
    const second = pair({
      from: leg({
        transaction_id: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbb11',
        amount: money('500.00'),
      }),
      to: leg({
        transaction_id: 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbb12',
        account_id: ACCOUNT_CARD,
        account_name: 'HDFC Credit',
        type: 'income',
        direction: 'inflow',
        amount: money('500.00'),
      }),
      amount: money('500.00'),
      days_apart: 0,
    });
    const cursors: (string | null)[] = [];
    server.use(
      http.get(`${API}/transactions/transfer-suggestions`, ({ request }) => {
        const cursor = new URL(request.url).searchParams.get('cursor');
        cursors.push(cursor);
        const body = cursor ? envelope([second]) : envelope([pair()]);
        return HttpResponse.json({
          ...body,
          meta: { ...body.meta, has_more: !cursor, ...(cursor ? {} : { next_cursor: 'c1' }) },
        });
      }),
      http.post(`${API}/transactions/transfers/convert`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/transactions/transfer-suggestions', { user: signedIn() });
    await findPageHeading('Possible transfers');
    await user.click(await screen.findByRole('button', { name: 'Show more' }));
    expect(
      await screen.findByRole('region', { name: '₹500.00 from Wallet to HDFC Credit' }),
    ).toBeInTheDocument();
    expect(screen.getByText('Same day')).toBeInTheDocument();
    expect(cursors).toContain('c1');

    await user.click(
      screen.getByRole('button', { name: 'Convert ₹500.00 from Wallet to HDFC Credit' }),
    );
    const dialog = await screen.findByRole('dialog', { name: 'Convert to a transfer?' });
    await user.click(within(dialog).getByRole('button', { name: 'Convert' }));
    expect(
      await within(dialog).findByText(/One of these transactions changed in the meantime/),
    ).toBeInTheDocument();
  });

  it('is linked from the transactions list', async () => {
    server.use(http.get(`${API}/transactions`, () => HttpResponse.json(envelope([]))));
    renderRoute('/transactions', { user: signedIn() });
    expect(await screen.findByRole('link', { name: 'Review possible transfers' })).toHaveAttribute(
      'href',
      '/transactions/transfer-suggestions',
    );
  });
});

function detailHandlers(transaction: Transaction) {
  return [
    http.get(`${API}/transactions/:id`, () => HttpResponse.json(envelope(transaction))),
    http.get(`${API}/transactions/:id/audit`, () => HttpResponse.json(envelope([]))),
    http.get(`${API}/transactions/:id/attachments`, () => HttpResponse.json(envelope([]))),
  ];
}

describe('Convert to transfer from a transaction', () => {
  it('picks the counterpart, confirms and converts by hand', async () => {
    let current = makeTransaction({ id: OUT_ID, version: 4 });
    const second = pair({
      to: leg({
        transaction_id: IN_2,
        account_id: ACCOUNT_CARD,
        account_name: 'Savings',
        type: 'income',
        direction: 'inflow',
        description: 'Cash in',
        version: 1,
      }),
      confidence: '0.650',
      reason_codes: ['same_amount_and_currency', 'within_a_week'],
    });
    const bodies: unknown[] = [];
    testBackend.accounts = [makeAccount(), makeCard()];
    server.use(
      http.get(`${API}/transactions/:id`, () => HttpResponse.json(envelope(current))),
      http.get(`${API}/transactions/:id/audit`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/transactions/:id/attachments`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/transactions/:id/transfer-counterparts`, () =>
        HttpResponse.json(envelope([pair(), second])),
      ),
      http.post(`${API}/transactions/transfers/convert`, async ({ request }) => {
        bodies.push(await request.json());
        current = makeTransaction({
          id: OUT_ID,
          type: 'transfer',
          transfer_id: conversion().transfer_id,
          category: undefined,
          version: 5,
        });
        return HttpResponse.json(envelope(conversion({ origin: 'manual' })), { status: 201 });
      }),
      http.get(`${API}/transactions/transfers/:id`, () =>
        HttpResponse.json(envelope(conversion().transfer)),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/transactions/${OUT_ID}`, { user: signedIn() });
    await findPageHeading('Big Bazaar');
    await user.click(screen.getByRole('button', { name: 'Convert to transfer' }));
    const picker = await screen.findByRole('dialog', { name: 'Convert to a transfer' });
    const group = await within(picker).findByRole('group', { name: 'Other side of the transfer' });
    expect(within(group).getAllByRole('radio')).toHaveLength(2);
    expect(within(group).getByText('88% match')).toBeInTheDocument();
    await expectNoAxeViolations();
    await user.click(within(group).getByRole('radio', { name: /Savings/ }));
    await user.click(within(picker).getByRole('button', { name: 'Review' }));
    const confirm = await screen.findByRole('dialog', { name: 'Convert to a transfer?' });
    expect(
      within(confirm).getByText(
        /The expense in Wallet and the income in Savings become one transfer/,
      ),
    ).toBeInTheDocument();
    await user.click(within(confirm).getByRole('button', { name: 'Convert' }));
    expect(await screen.findByText('Converted to a transfer')).toBeInTheDocument();
    expect(bodies).toEqual([
      {
        from_transaction_id: OUT_ID,
        from_version: 4,
        to_transaction_id: IN_2,
        to_version: 1,
        origin: 'manual',
      },
    ]);
    // The page now shows the transfer, with undo.
    const section = await screen.findByRole('region', { name: 'Transfer' });
    expect(await within(section).findByRole('button', { name: 'Undo conversion' })).toBeVisible();
  });

  it('explains why a transaction cannot be converted', async () => {
    server.use(
      ...detailHandlers(makeTransaction()),
      http.get(`${API}/transactions/:id/transfer-counterparts`, () =>
        ineligible('has_linked_refunds'),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/transactions/${TX_GROCERIES}`, { user: signedIn() });
    await findPageHeading('Big Bazaar');
    await user.click(screen.getByRole('button', { name: 'Convert to transfer' }));
    const picker = await screen.findByRole('dialog', { name: 'Convert to a transfer' });
    expect(
      await within(picker).findByText(
        'One of the transactions has refunds or reimbursements linked to it.',
      ),
    ).toBeInTheDocument();
    expect(within(picker).queryByRole('radio')).toBeNull();
  });

  it('offers no conversion for pending, transfer or shared transactions', async () => {
    server.use(...detailHandlers(makeTransaction({ status: 'pending' })));
    renderRoute(`/transactions/${TX_GROCERIES}`, { user: signedIn() });
    await findPageHeading('Big Bazaar');
    expect(screen.queryByRole('button', { name: 'Convert to transfer' })).toBeNull();
  });
});

describe('Undo a conversion', () => {
  function legOf(transfer = conversion().transfer) {
    return makeTransaction({
      id: OUT_ID,
      type: 'transfer',
      transfer_id: transfer.id,
      merchant: undefined,
      category: undefined,
      description: 'NEFT TRF TO HDFC',
      amount: money('1000.00'),
    });
  }

  it('undoes after confirmation and shows the result', async () => {
    testBackend.accounts = [makeAccount(), makeCard()];
    let transfer = conversion().transfer;
    let undone = '';
    server.use(
      ...detailHandlers(legOf()),
      http.get(`${API}/transactions/transfers/:id`, () => HttpResponse.json(envelope(transfer))),
      http.post(`${API}/transactions/transfers/:id/undo-conversion`, ({ params }) => {
        undone = String(params.id);
        transfer = { ...transfer, status: 'unconverted' };
        return HttpResponse.json(envelope(conversion({ status: 'undone', transfer })));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/transactions/${OUT_ID}`, { user: signedIn() });
    await findPageHeading('NEFT TRF TO HDFC');
    const section = screen.getByRole('region', { name: 'Transfer' });
    expect(
      await within(section).findByText(/Made from an expense and an income/),
    ).toBeInTheDocument();
    await user.click(within(section).getByRole('button', { name: 'Undo conversion' }));
    const dialog = await screen.findByRole('dialog', { name: 'Undo this conversion?' });
    expect(within(dialog).getByText(/Balances don’t change/)).toBeInTheDocument();
    await expectNoAxeViolations();
    await user.click(within(dialog).getByRole('button', { name: 'Undo conversion' }));
    expect(await screen.findByText('Conversion undone', { selector: 'p' })).toBeInTheDocument();
    expect(undone).toBe(transfer.id);
    expect(await within(section).findByText(/This conversion was undone/)).toBeInTheDocument();
    expect(within(section).queryByRole('button', { name: 'Undo conversion' })).toBeNull();
  });

  it('explains a refused undo', async () => {
    testBackend.accounts = [makeAccount(), makeCard()];
    const transfer = conversion().transfer;
    server.use(
      ...detailHandlers(legOf()),
      http.get(`${API}/transactions/transfers/:id`, () => HttpResponse.json(envelope(transfer))),
      http.post(`${API}/transactions/transfers/:id/undo-conversion`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ code: 'transfer_voided', message: 'x' }],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/transactions/${OUT_ID}`, { user: signedIn() });
    await findPageHeading('NEFT TRF TO HDFC');
    const section = screen.getByRole('region', { name: 'Transfer' });
    await user.click(await within(section).findByRole('button', { name: 'Undo conversion' }));
    const dialog = await screen.findByRole('dialog', { name: 'Undo this conversion?' });
    await user.click(within(dialog).getByRole('button', { name: 'Undo conversion' }));
    expect(
      await within(dialog).findByText(
        'Restore the deleted transfer before undoing the conversion.',
      ),
    ).toBeInTheDocument();
  });

  it('shows no undo for a recorded transfer', async () => {
    testBackend.accounts = [makeAccount(), makeCard()];
    const transfer = makeTransfer();
    server.use(
      ...detailHandlers(legOf(transfer)),
      http.get(`${API}/transactions/transfers/:id`, () => HttpResponse.json(envelope(transfer))),
    );
    renderRoute(`/transactions/${OUT_ID}`, { user: signedIn() });
    await findPageHeading('NEFT TRF TO HDFC');
    const section = screen.getByRole('region', { name: 'Transfer' });
    expect(await within(section).findByRole('link', { name: 'HDFC Credit' })).toBeInTheDocument();
    expect(within(section).queryByRole('button', { name: 'Undo conversion' })).toBeNull();
  });
});
