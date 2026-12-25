import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  CATEGORY_GROCERIES,
  CATEGORY_TRAVEL,
  TX_GROCERIES,
  makeAccount,
  makeTransaction,
  money,
  starterCategories,
} from '@/tests/financeFixtures';
import { expectNoAxeViolations } from '@/tests/axe';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { Transaction } from '@/shared/finance/types';

const signedIn = () => makeUser({ onboarding_completed: true });

const splitTransaction = (overrides: Partial<Transaction> = {}) =>
  makeTransaction({
    amount: money('3000.00'),
    is_split: true,
    splits: [
      {
        id: 's1',
        category: { id: CATEGORY_GROCERIES, name: 'Groceries' },
        amount: money('2000.00'),
        note: 'Monthly stock',
      },
      { id: 's2', category: { id: CATEGORY_TRAVEL, name: 'Travel' }, amount: money('1000.00') },
    ],
    ...overrides,
  });

function handlers(transaction: Transaction) {
  return [
    http.get(`${API}/transactions/:id`, () => HttpResponse.json(envelope(transaction))),
    http.get(`${API}/transactions/:id/audit`, () => HttpResponse.json(envelope([]))),
    http.get(`${API}/transactions/:id/attachments`, () => HttpResponse.json(envelope([]))),
  ];
}

describe('Split transactions', () => {
  it('lists the parts of a split transaction', async () => {
    testBackend.categories = starterCategories();
    server.use(...handlers(splitTransaction()));
    const { container } = renderRoute(`/transactions/${TX_GROCERIES}`, { user: signedIn() });
    await findPageHeading('Big Bazaar');
    const card = screen.getByRole('region', { name: 'Categories' });
    const items = within(card).getAllByRole('listitem');
    expect(items).toHaveLength(2);
    expect(within(items[0]!).getByText('Groceries')).toBeInTheDocument();
    expect(within(items[0]!).getByText('Monthly stock')).toBeInTheDocument();
    expect(within(items[1]!).getByText('₹1,000.00')).toBeInTheDocument();
    const details = screen.getByRole('region', { name: 'Details' });
    expect(within(details).getByText('Split across 2 categories')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('splits a bill, showing what is left and checking the total', async () => {
    testBackend.categories = starterCategories();
    let body: unknown = null;
    server.use(
      ...handlers(makeTransaction({ amount: money('3000.00') })),
      http.put(`${API}/transactions/:id/splits`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(envelope(splitTransaction({ version: 4 })));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/transactions/${TX_GROCERIES}`, { user: signedIn() });
    await findPageHeading('Big Bazaar');
    await user.click(screen.getByRole('button', { name: 'Split across categories' }));
    const dialog = await screen.findByRole('dialog', { name: 'Split across categories' });

    // Starts with the whole amount on the current category and an empty part.
    const first = within(dialog).getByRole('textbox', { name: 'Amount for part 1' });
    expect(first).toHaveValue('3000.00');
    expect(within(dialog).getByText('All of it is assigned.')).toBeInTheDocument();

    await user.clear(first);
    await user.type(first, '2000');
    expect(within(dialog).getByText('Left to assign:')).toBeInTheDocument();
    expect(within(dialog).getByText('₹1,000.00')).toBeInTheDocument();

    // A missing category and an unbalanced total are caught before saving.
    await user.click(within(dialog).getByRole('button', { name: 'Save split' }));
    expect(await within(dialog).findByText('Choose a category.')).toBeInTheDocument();
    await user.selectOptions(
      within(dialog).getByRole('combobox', { name: 'Category for part 2' }),
      CATEGORY_TRAVEL,
    );
    await user.type(within(dialog).getByRole('textbox', { name: 'Amount for part 2' }), '900');
    await user.click(within(dialog).getByRole('button', { name: 'Save split' }));
    expect(
      await within(dialog).findByText('The parts must add up to the full amount.'),
    ).toBeInTheDocument();
    expect(body).toBeNull();

    const second = within(dialog).getByRole('textbox', { name: 'Amount for part 2' });
    await user.clear(second);
    await user.type(second, '1000');
    await user.type(
      within(dialog).getByRole('textbox', { name: /Note for part 2/ }),
      'Trip snacks',
    );
    await user.click(within(dialog).getByRole('button', { name: 'Save split' }));
    await waitFor(() => {
      expect(body).toEqual({
        version: 3,
        lines: [
          { category_id: CATEGORY_GROCERIES, amount: '2000.00' },
          { category_id: CATEGORY_TRAVEL, amount: '1000.00', note: 'Trip snacks' },
        ],
      });
    });
    expect(await screen.findByText('Split saved')).toBeInTheDocument();
  });

  it('adds and removes parts and shows server problems on the right part', async () => {
    testBackend.categories = starterCategories();
    server.use(
      ...handlers(splitTransaction()),
      http.put(`${API}/transactions/:id/splits`, () =>
        HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [
              {
                field: 'body.lines[1].category_id',
                message: 'Each line needs a different category.',
                code: 'duplicate_category',
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/transactions/${TX_GROCERIES}`, { user: signedIn() });
    await findPageHeading('Big Bazaar');
    await user.click(screen.getByRole('button', { name: 'Edit split' }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit split' });
    expect(within(dialog).queryByRole('button', { name: 'Remove part 1' })).toBeNull();
    await user.click(within(dialog).getByRole('button', { name: 'Add a part' }));
    expect(within(dialog).getByRole('textbox', { name: 'Amount for part 3' })).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Remove part 3' }));
    expect(within(dialog).queryByRole('textbox', { name: 'Amount for part 3' })).toBeNull();

    await user.click(within(dialog).getByRole('button', { name: 'Save split' }));
    expect(
      await within(dialog).findByText('Each part needs a different category.'),
    ).toBeInTheDocument();
  });

  it('removes a split after confirmation, sending the version', async () => {
    testBackend.categories = starterCategories();
    let url = '';
    server.use(
      ...handlers(splitTransaction()),
      http.delete(`${API}/transactions/:id/splits`, ({ request }) => {
        url = request.url;
        return HttpResponse.json(
          envelope(makeTransaction({ amount: money('3000.00'), version: 4 })),
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/transactions/${TX_GROCERIES}`, { user: signedIn() });
    await findPageHeading('Big Bazaar');
    await user.click(screen.getByRole('button', { name: 'Remove split' }));
    const confirm = await screen.findByRole('dialog', { name: 'Remove the split?' });
    await user.click(within(confirm).getByRole('button', { name: 'Remove split' }));
    await waitFor(() => {
      expect(new URL(url).searchParams.get('version')).toBe('3');
    });
    expect(await screen.findByText('Split removed')).toBeInTheDocument();
  });

  it('locks amount and category on the edit form of a split transaction', async () => {
    testBackend.accounts = [makeAccount()];
    testBackend.categories = starterCategories();
    server.use(...handlers(splitTransaction()));
    renderRoute(`/transactions/${TX_GROCERIES}/edit`, { user: signedIn() });
    await findPageHeading('Edit transaction');
    const amount = await screen.findByLabelText('Amount');
    expect(amount).toBeDisabled();
    expect(screen.getByLabelText(/^Category/)).toBeDisabled();
    expect(
      screen.getAllByText(/This is split across categories\. Change the amount and categories/),
    ).toHaveLength(2);
  });
});
