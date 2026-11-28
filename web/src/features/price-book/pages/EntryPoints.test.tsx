import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeTransaction, money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import {
  exactAmount,
  hintPoint,
  LINE_BREAD,
  LINE_MILK,
  makeDetail,
  makeFuelProduct,
  makePoint,
  makeProduct,
  makeSuggestions,
  POINT_4,
  PRODUCT_MILK,
  PRODUCT_PETROL,
  RECEIPT_ID,
  TX_PETROL,
  VEHICLE_CAR,
} from '@/tests/priceBookFixtures';
import { makeReviewedReceipt, previewHandlers } from '@/tests/receiptsFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';

/*
 * The ways into My Price Book from other features (spec §9): a reviewed
 * receipt's "tracked products found" panel and its review page, and "Add to
 * Price Book" on an expense.
 */

const signedIn = () => makeUser({ onboarding_completed: true });

describe('Receipt detail: My Price Book panel', () => {
  it('says how many tracked products were found and links to adding them or tracking a line', async () => {
    const receipt = makeReviewedReceipt({ id: RECEIPT_ID });
    server.use(
      http.get(`${API}/receipts/:id`, () => HttpResponse.json(envelope(receipt))),
      http.get(`${API}/price-book/receipts/${RECEIPT_ID}/suggestions`, () =>
        HttpResponse.json(envelope(makeSuggestions())),
      ),
      ...previewHandlers(),
    );
    renderRoute(`/receipts/${RECEIPT_ID}`, { user: signedIn() });
    await findPageHeading('Cafe Uno');
    const panel = await screen.findByRole('region', { name: 'My Price Book' });
    expect(
      within(panel).getByText('1 tracked product found on this receipt. Add its price?'),
    ).toBeInTheDocument();
    expect(within(panel).getByText('AMUL TAAZA 500ML → Amul Taaza milk')).toBeInTheDocument();
    expect(within(panel).getByRole('link', { name: 'Check and add prices' })).toHaveAttribute(
      'href',
      `/price-book/receipts/${RECEIPT_ID}`,
    );
    expect(
      within(panel).getByRole('link', { name: 'Track BROWN BREAD in My Price Book' }),
    ).toHaveAttribute(
      'href',
      `/price-book/new?receipt_id=${RECEIPT_ID}&line_item_id=${LINE_BREAD}`,
    );
  });
});

describe('Receipt detail: fuel linked to a vehicle', () => {
  it('links a fuel line to its fill-up form, not to adding a price', async () => {
    const receipt = makeReviewedReceipt({ id: RECEIPT_ID });
    server.use(
      http.get(`${API}/receipts/:id`, () => HttpResponse.json(envelope(receipt))),
      http.get(`${API}/price-book/receipts/${RECEIPT_ID}/suggestions`, () =>
        HttpResponse.json(
          envelope(
            makeSuggestions({
              found_count: 0,
              added_count: 0,
              lines: [
                {
                  line_item_id: LINE_MILK,
                  position: 1,
                  description: 'PETROL 12.5L',
                  quantity: '12.5',
                  paid: money('1290.00'),
                  matches: [
                    {
                      product_id: PRODUCT_PETROL,
                      name: 'Petrol',
                      unit: 'L',
                      match_type: 'contains',
                      pattern: 'petrol',
                      pack: { size: '1', unit: 'L' },
                      quantity: '12.5',
                      already_added: false,
                      archived: false,
                      fill_up_required: true,
                    },
                  ],
                },
              ],
            }),
          ),
        ),
      ),
      ...previewHandlers(),
    );
    renderRoute(`/receipts/${RECEIPT_ID}`, { user: signedIn() });
    await findPageHeading('Cafe Uno');
    const panel = await screen.findByRole('region', { name: 'My Price Book' });
    expect(
      within(panel).getByText(/Fuel for a vehicle: record it as a fill-up/),
    ).toBeInTheDocument();
    expect(within(panel).getByText('PETROL 12.5L')).toBeInTheDocument();
    expect(
      within(panel).queryByRole('link', { name: 'Check and add prices' }),
    ).not.toBeInTheDocument();
    // IDs only in the link: never the line's text or amount.
    expect(
      within(panel).getByRole('link', { name: 'Record a fill-up for Petrol' }),
    ).toHaveAttribute('href', `/price-book/products/${PRODUCT_PETROL}?fill=1`);
  });
});

describe('ReceiptPricesPage', () => {
  it('confirms the matched lines with an edited pack and shows each new price with its hint', async () => {
    let body: unknown = null;
    server.use(
      http.get(`${API}/price-book/receipts/${RECEIPT_ID}/suggestions`, () =>
        HttpResponse.json(envelope(makeSuggestions())),
      ),
      http.post(`${API}/price-book/receipts/${RECEIPT_ID}/points`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(envelope({ points: [hintPoint()] }), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/price-book/receipts/${RECEIPT_ID}`, { user: signedIn() });
    await findPageHeading('Add prices from a receipt');
    expect(
      screen.getByText('1 tracked product found on this receipt. Add its price?'),
    ).toBeInTheDocument();
    expect(screen.getByText('Matched by the rule: Contains “amul taaza”.')).toBeInTheDocument();
    expect(screen.getByText('₹56.00/L')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /Track this product/ })).toHaveAttribute(
      'href',
      `/price-book/new?receipt_id=${RECEIPT_ID}&line_item_id=${LINE_BREAD}`,
    );
    await expectNoAxeViolations(container);
    const size = screen.getByLabelText(/^Pack size/);
    await user.clear(size);
    await user.type(size, '450');
    await user.click(screen.getByRole('button', { name: 'Add 1 price' }));
    await findPageHeading('Prices added from the receipt');
    expect(body).toEqual({
      items: [
        {
          line_item_id: LINE_MILK,
          product_id: PRODUCT_MILK,
          pack_size: '450',
          pack_unit: 'ml',
          quantity: '2',
        },
      ],
    });
    expect(
      screen.getByText('You usually pay ₹55.00/L. This is ₹66.00/L (+20.00%).'),
    ).toBeInTheDocument();
  });

  it('asks to review a receipt that is not reviewed yet', async () => {
    server.use(
      http.get(`${API}/price-book/receipts/${RECEIPT_ID}/suggestions`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ message: 'x', code: 'receipt_not_reviewed' }],
          }),
          { status: 422 },
        ),
      ),
    );
    renderRoute(`/price-book/receipts/${RECEIPT_ID}`, { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'Review the receipt first' }),
    ).toBeInTheDocument();
    expect(
      screen.getByText('Review the receipt’s details before adding its prices.'),
    ).toBeInTheDocument();
  });
});

describe('Transaction detail: Add to Price Book', () => {
  it('links an own expense to the Price Book', async () => {
    const transaction = makeTransaction({ id: TX_PETROL });
    server.use(
      http.get(`${API}/transactions/:id`, () => HttpResponse.json(envelope(transaction))),
      http.get(`${API}/transactions/:id/audit`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/transactions/:id/attachments`, () => HttpResponse.json(envelope([]))),
    );
    renderRoute(`/transactions/${TX_PETROL}`, { user: signedIn() });
    await findPageHeading(/Big Bazaar|Weekly groceries/);
    expect(screen.getByRole('link', { name: 'Add to Price Book' })).toHaveAttribute(
      'href',
      `/price-book/transactions/${TX_PETROL}`,
    );
  });
});

const LINE_PETROL = 'f6f6f6f6-0000-4000-8000-000000000003';

/** The expense "Add to Price Book" starts from: ₹1,290 of petrol at HP Pump. */
function petrolExpense() {
  return http.get(`${API}/transactions/${TX_PETROL}`, () =>
    HttpResponse.json(
      envelope(
        makeTransaction({
          id: TX_PETROL,
          amount: money('1290.00'),
          merchant: { id: 'm-1', name: 'HP Pump' },
          description: 'Petrol',
        }),
      ),
    ),
  );
}

/** A fill-up recorded from the expense: 12.5 L for ₹1,290.00, a partial fill. */
function fillPoint() {
  return makePoint({
    id: POINT_4,
    product_id: PRODUCT_PETROL,
    observed_on: '2026-11-10',
    store: { name: 'HP Pump' },
    paid: money('1290.00'),
    quantity: '1',
    pack: { size: '12.5', unit: 'L' },
    unit_factor: '1',
    total_units: '12.5',
    per_unit: exactAmount('103.20'),
    per_pack: exactAmount('1290.00'),
    source: 'fuel',
    fuel: { full_tank: false, odometer_km: 10600, vehicle_item_id: VEHICLE_CAR },
  });
}

describe('ReceiptPricesPage: fuel linked to a vehicle', () => {
  it('offers it only as a fill-up on the product page, never as a price to tick', async () => {
    const bodies: unknown[] = [];
    const base = makeSuggestions();
    server.use(
      http.get(`${API}/price-book/receipts/${RECEIPT_ID}/suggestions`, () =>
        HttpResponse.json(
          envelope(
            makeSuggestions({
              lines: [
                ...base.lines,
                {
                  line_item_id: LINE_PETROL,
                  position: 3,
                  description: 'PETROL 12.5L',
                  quantity: '12.5',
                  paid: money('1290.00'),
                  matches: [
                    {
                      product_id: PRODUCT_PETROL,
                      name: 'Petrol',
                      unit: 'L',
                      match_type: 'contains',
                      pattern: 'petrol',
                      pack: { size: '1', unit: 'L' },
                      quantity: '12.5',
                      already_added: false,
                      archived: false,
                      fill_up_required: true,
                    },
                  ],
                },
              ],
            }),
          ),
        ),
      ),
      http.post(`${API}/price-book/receipts/${RECEIPT_ID}/points`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(envelope({ points: [hintPoint()] }), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/price-book/receipts/${RECEIPT_ID}`, { user: signedIn() });
    await findPageHeading('Add prices from a receipt');
    // found_count leaves the fuel line out: only the milk line can be ticked.
    expect(
      screen.getByText('1 tracked product found on this receipt. Add its price?'),
    ).toBeInTheDocument();
    expect(screen.getAllByRole('checkbox')).toHaveLength(1);
    expect(screen.queryByRole('checkbox', { name: /Add to Petrol/ })).not.toBeInTheDocument();
    const fuel = screen.getByRole('heading', { name: 'PETROL 12.5L' }).closest('li');
    expect(fuel).not.toBeNull();
    expect(
      within(fuel as HTMLElement).getByText(/Fuel for a vehicle: record this as a fill-up/),
    ).toBeInTheDocument();
    expect(
      within(fuel as HTMLElement).getByRole('link', { name: 'Record a fill-up for Petrol' }),
    ).toHaveAttribute('href', `/price-book/products/${PRODUCT_PETROL}?fill=1`);
    expect(within(fuel as HTMLElement).queryByLabelText(/^Pack size/)).not.toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Add 1 price' }));
    await findPageHeading('Prices added from the receipt');
    expect(bodies).toEqual([
      {
        items: [
          {
            line_item_id: LINE_MILK,
            product_id: PRODUCT_MILK,
            pack_size: '500',
            pack_unit: 'ml',
            quantity: '2',
          },
        ],
      },
    ]);
  });
});

describe('TransactionPricePage', () => {
  it('adds an expense to a product as one pack of the amount bought', async () => {
    let body: Record<string, unknown> | null = null;
    let calls = 0;
    server.use(
      http.get(`${API}/transactions/${TX_PETROL}`, () =>
        HttpResponse.json(
          envelope(
            makeTransaction({
              id: TX_PETROL,
              amount: money('1290.00'),
              merchant: { id: 'm-1', name: 'HP Pump' },
              description: 'Petrol',
            }),
          ),
        ),
      ),
      // Fuel without a vehicle still takes plain prices.
      http.get(`${API}/price-book/products`, () =>
        HttpResponse.json(
          envelope([
            makeFuelProduct({ vehicle_item_id: undefined, vehicle_name: undefined }),
            makeProduct(),
          ]),
        ),
      ),
      http.post(`${API}/price-book/products/${PRODUCT_PETROL}/points`, async ({ request }) => {
        calls += 1;
        body = (await request.json()) as Record<string, unknown>;
        if (calls === 1) {
          return HttpResponse.json(
            errorBody({
              code: 'CONFLICT',
              details: [{ message: 'x', code: 'price_already_added' }],
            }),
            { status: 409 },
          );
        }
        return HttpResponse.json(
          envelope({
            point: { ...hintPoint(), product_id: PRODUCT_PETROL, usual: undefined },
            product: makeDetail({ id: PRODUCT_PETROL, name: 'Petrol' }),
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/price-book/transactions/${TX_PETROL}`, {
      user: signedIn(),
    });
    await findPageHeading('Add to Price Book');
    expect(await screen.findByText('₹1,290.00')).toBeInTheDocument();
    expect(screen.getByText('HP Pump')).toBeInTheDocument();
    await expectNoAxeViolations(container);
    await user.type(screen.getByLabelText(/^How much/), '12.5');
    await user.click(screen.getByRole('button', { name: 'Add to Price Book' }));
    expect(
      await screen.findByText('This purchase is already in this product’s price history.'),
    ).toBeInTheDocument();
    expect(body).toEqual({
      transaction_id: TX_PETROL,
      pack_size: '12.5',
      pack_unit: 'L',
      quantity: '1',
    });
    await user.click(screen.getByRole('button', { name: 'Add to Price Book' }));
    expect(await screen.findByRole('link', { name: 'Open Petrol' })).toHaveAttribute(
      'href',
      `/price-book/products/${PRODUCT_PETROL}`,
    );
  });

  it('records fuel linked to a vehicle as a fill-up: the total is the expense, never sent', async () => {
    const fills: { body: unknown; key: string | null }[] = [];
    server.use(
      petrolExpense(),
      http.get(`${API}/price-book/products`, () =>
        HttpResponse.json(envelope([makeFuelProduct(), makeProduct()])),
      ),
      http.post(`${API}/price-book/products/${PRODUCT_PETROL}/fuel-fills`, async ({ request }) => {
        fills.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        if (fills.length === 1) {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [{ message: 'x', code: 'odometer_out_of_order' }],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(
          envelope({
            point: fillPoint(),
            product: makeDetail({
              ...makeFuelProduct(),
              points: [fillPoint()],
              series: [],
              changes: [],
              cheapest_90d: [],
              pack_changes: [],
            }),
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/price-book/transactions/${TX_PETROL}`, {
      user: signedIn(),
    });
    await findPageHeading('Add to Price Book');
    expect(await screen.findByText('₹1,290.00')).toBeInTheDocument();
    // A fill-up form: litres, odometer, full tank (on by default) and a note; no pack size.
    expect(screen.queryByLabelText(/^How much/)).not.toBeInTheDocument();
    expect(screen.getByText(/This fuel is linked to Hatchback/)).toBeInTheDocument();
    const full = screen.getByRole('checkbox', { name: 'Filled the tank to full' });
    expect(full).toBeChecked();
    await expectNoAxeViolations(container);

    await user.type(screen.getByLabelText(/^Litres/), '12.5');
    await user.type(screen.getByLabelText(/^Odometer/), '10450');
    await user.click(full);
    await user.type(screen.getByLabelText(/^Note/), 'Highway trip');
    await user.click(screen.getByRole('button', { name: 'Save fill-up' }));

    // A reading lower than an earlier fill-up's is placed at the odometer, in words.
    expect(
      await screen.findByText(
        'Odometer readings must increase with the date: check this reading against your other fill-ups.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/^Odometer/)).toHaveAttribute('aria-invalid', 'true');
    expect(screen.getByText('Check the highlighted fields.')).toBeInTheDocument();

    await user.clear(screen.getByLabelText(/^Odometer/));
    await user.type(screen.getByLabelText(/^Odometer/), '10600');
    await user.click(screen.getByRole('button', { name: 'Save fill-up' }));
    expect(await screen.findByRole('link', { name: 'Open Petrol' })).toHaveAttribute(
      'href',
      `/price-book/products/${PRODUCT_PETROL}`,
    );
    expect(screen.getByText('That’s ₹103.20/L.')).toBeInTheDocument();
    expect(
      screen.getByText('A partial fill: it is counted when you next fill the tank to full.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the fuel page' })).toHaveAttribute(
      'href',
      `/price-book/vehicles/${VEHICLE_CAR}`,
    );

    // Only the transaction, litres, reading, full tank and note: no total, price or currency.
    expect(fills.map((fill) => fill.body)).toEqual([
      {
        transaction_id: TX_PETROL,
        litres: '12.5',
        odometer_km: 10450,
        full_tank: false,
        note: 'Highway trip',
      },
      {
        transaction_id: TX_PETROL,
        litres: '12.5',
        odometer_km: 10600,
        full_tank: false,
        note: 'Highway trip',
      },
    ]);
    // The retry of the same draft keeps its idempotency key.
    expect(fills[0]?.key).toBeTruthy();
    expect(fills[1]?.key).toBe(fills[0]?.key);
  });

  it('adds a plain price for any other product', async () => {
    let body: unknown = null;
    server.use(
      petrolExpense(),
      http.get(`${API}/price-book/products`, () =>
        HttpResponse.json(envelope([makeFuelProduct(), makeProduct()])),
      ),
      http.post(`${API}/price-book/products/${PRODUCT_MILK}/points`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(
          envelope({
            point: { ...hintPoint(), usual: undefined },
            product: makeDetail(),
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/price-book/transactions/${TX_PETROL}`, { user: signedIn() });
    await findPageHeading('Add to Price Book');
    await user.selectOptions(await screen.findByLabelText(/^Product/), 'Amul Taaza milk');
    expect(screen.queryByLabelText(/^Litres/)).not.toBeInTheDocument();
    await user.type(screen.getByLabelText(/^How much/), '2');
    await user.click(screen.getByRole('button', { name: 'Add to Price Book' }));
    expect(await screen.findByRole('link', { name: 'Open Amul Taaza milk' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Open the fuel page' })).not.toBeInTheDocument();
    expect(body).toEqual({
      transaction_id: TX_PETROL,
      pack_size: '2',
      pack_unit: 'L',
      quantity: '1',
    });
  });

  it('explains, in words, fuel that was linked to a vehicle in the meantime', async () => {
    server.use(
      petrolExpense(),
      // The list still shows no vehicle; the API knows better.
      http.get(`${API}/price-book/products`, () =>
        HttpResponse.json(
          envelope([makeFuelProduct({ vehicle_item_id: undefined, vehicle_name: undefined })]),
        ),
      ),
      http.post(`${API}/price-book/products/${PRODUCT_PETROL}/points`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            message: 'Server text that is never shown.',
            details: [
              {
                message: 'x',
                code: 'fuel_fill_required',
                params: { product_id: PRODUCT_PETROL },
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/price-book/transactions/${TX_PETROL}`, { user: signedIn() });
    await findPageHeading('Add to Price Book');
    await user.type(await screen.findByLabelText(/^How much/), '12.5');
    await user.click(screen.getByRole('button', { name: 'Add to Price Book' }));
    expect(
      await screen.findByText(
        'This fuel is linked to a vehicle: record it as a fill-up with the litres and the odometer reading, so the mileage counts it. A price check is still fine.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText('Server text that is never shown.')).not.toBeInTheDocument();
  });
});
