import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import {
  exactAmount,
  hintPoint,
  makeDetail,
  makeFuelProduct,
  makePoint,
  POINT_1,
  POINT_2,
  POINT_4,
  PRODUCT_MILK,
  PRODUCT_PETROL,
} from '@/tests/priceBookFixtures';
import { money } from '@/tests/financeFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';

const PRODUCT_URL = `${API}/price-book/products/${PRODUCT_MILK}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('ProductPage', () => {
  it('shows the chart, every price with its formula and rounding, the hint, cheapest store and pack changes', async () => {
    server.use(http.get(PRODUCT_URL, () => HttpResponse.json(envelope(makeDetail()))));
    const user = userEvent.setup();
    const { container } = renderRoute(`/price-book/products/${PRODUCT_MILK}`, { user: signedIn() });
    await findPageHeading('Amul Taaza milk');

    // The chart: a summary, a hollow-marker note and a table view.
    const chart = screen.getByRole('figure', { name: 'Per-unit price by store in INR' });
    expect(within(chart).getByText(/5 prices at 2 store\(s\) in INR/)).toBeInTheDocument();
    expect(within(chart).getByText(/Hollow markers are price checks/)).toBeInTheDocument();
    await user.click(within(chart).getByRole('button', { name: 'Show as table' }));
    const chartTable = within(chart).getByRole('table');
    expect(within(chartTable).getAllByText('Seen, not bought')).toHaveLength(1);

    // The points table: formula, rounding, the seen label and the hint with its basis.
    const table = screen.getByRole('table', { name: 'Every price of this product, newest first' });
    expect(
      within(table).getByText(
        '₹32.80 ÷ (3 × 450 ml × 1/1000) = ₹32.80 ÷ 1.35 L = ₹24.296296 → ₹24.30',
      ),
    ).toBeInTheDocument();
    expect(within(table).getByText('rounded from ₹24.296296')).toBeInTheDocument();
    expect(within(table).getByText('Seen, not bought')).toBeInTheDocument();
    expect(
      within(table).getByText('You usually pay ₹55.00/L. This is ₹66.00/L (+20.00%).'),
    ).toBeInTheDocument();

    // The page-level hint for the latest price.
    expect(screen.getByText('You paid more than usual')).toBeInTheDocument();

    const cheapest = screen.getByRole('region', { name: 'Cheapest in the last 90 days' });
    expect(within(cheapest).getByText('Fresh Mart')).toBeInTheDocument();
    expect(
      within(cheapest).getByText(/Compared 4 bought prices at 2 store\(s\)/),
    ).toBeInTheDocument();

    const packs = screen.getByRole('region', { name: 'Pack-size changes' });
    expect(
      within(packs).getByText(
        'Pack got smaller: 0.5 L → 0.45 L at the same price. That’s a 11.11% per-unit increase.',
      ),
    ).toBeInTheDocument();

    const change = screen.getByRole('region', { name: '12-month change' });
    expect(within(change).getByText('+8.33%')).toBeInTheDocument();
    expect(
      within(change).getByText(/Earlier 12 months \(average of 3 prices\)/),
    ).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('adds a price and shows the usual-price hint with the points it used', async () => {
    let body: Record<string, unknown> | null = null;
    let key: string | null = null;
    server.use(
      http.get(PRODUCT_URL, () => HttpResponse.json(envelope(makeDetail()))),
      http.post(`${PRODUCT_URL}/points`, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        key = request.headers.get('Idempotency-Key');
        return HttpResponse.json(envelope({ point: hintPoint(), product: makeDetail() }), {
          status: 201,
        });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/price-book/products/${PRODUCT_MILK}`, { user: signedIn() });
    await findPageHeading('Amul Taaza milk');
    await user.click(screen.getAllByRole('button', { name: 'Add price' })[0]!);
    const dialog = await screen.findByRole('dialog', { name: 'Add a price' });
    await user.type(within(dialog).getByLabelText(/^Total paid/), '33');
    await user.type(within(dialog).getByLabelText(/^Merchant/), 'Corner Store');
    await user.click(within(dialog).getByRole('button', { name: 'Add price' }));

    const done = await screen.findByRole('dialog', { name: 'Price added' });
    expect(within(done).getByText('That’s ₹66.00/L.')).toBeInTheDocument();
    expect(
      within(done).getByText('You usually pay ₹55.00/L. This is ₹66.00/L (+20.00%).'),
    ).toBeInTheDocument();
    expect(within(done).getByText('Oct 10, 2026 · Fresh Mart · ₹56.00/L')).toBeInTheDocument();
    expect(body).toMatchObject({
      kind: 'bought',
      paid: '33.00',
      currency: 'INR',
      store: 'Corner Store',
      pack_size: '500',
      pack_unit: 'ml',
      quantity: '1',
    });
    expect(key).toMatch(/^web-/);
  });

  it('records a price check as seen, not bought', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.get(PRODUCT_URL, () => HttpResponse.json(envelope(makeDetail()))),
      http.post(`${PRODUCT_URL}/points`, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(
          envelope({
            point: { ...hintPoint(), kind: 'seen', usual: undefined },
            product: makeDetail(),
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/price-book/products/${PRODUCT_MILK}`, { user: signedIn() });
    await findPageHeading('Amul Taaza milk');
    await user.click(screen.getAllByRole('button', { name: 'Add price' })[0]!);
    const dialog = await screen.findByRole('dialog', { name: 'Add a price' });
    await user.click(within(dialog).getByRole('radio', { name: /Price check/ }));
    await user.type(within(dialog).getByLabelText(/^Price seen/), '30');
    await user.click(within(dialog).getByRole('button', { name: 'Add price check' }));
    const done = await screen.findByRole('dialog', { name: 'Price added' });
    expect(within(done).getByText(/never counts in My inflation/)).toBeInTheDocument();
    expect(body).toMatchObject({ kind: 'seen', paid: '30.00' });
  });

  it('removes a price with its version and reloads after a stale edit', async () => {
    let removed: string | null = null;
    server.use(
      http.get(PRODUCT_URL, () => HttpResponse.json(envelope(makeDetail()))),
      http.delete(`${API}/price-book/points/${POINT_1}`, ({ request }) => {
        removed = new URL(request.url).searchParams.get('version');
        return HttpResponse.json(envelope(makeDetail()));
      }),
      http.patch(`${API}/price-book/points/${POINT_4}`, () =>
        HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 }),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/price-book/products/${PRODUCT_MILK}`, { user: signedIn() });
    await findPageHeading('Amul Taaza milk');
    await user.click(
      screen.getByRole('button', { name: 'Remove the price of ₹27.00 on Oct 1, 2026' }),
    );
    const confirm = await screen.findByRole('dialog', { name: 'Remove this price?' });
    await user.click(within(confirm).getByRole('button', { name: 'Remove price' }));
    expect(await screen.findByText('Price removed')).toBeInTheDocument();
    expect(removed).toBe('1');

    await user.click(
      screen.getByRole('button', { name: 'Change the price of ₹33.00 on Nov 1, 2026' }),
    );
    const edit = await screen.findByRole('dialog', { name: 'Change a price' });
    const paid = within(edit).getByLabelText(/^Total paid/);
    await user.clear(paid);
    await user.type(paid, '34');
    await user.click(within(edit).getByRole('button', { name: 'Save' }));
    expect(await within(edit).findByText(/This changed somewhere else/)).toBeInTheDocument();
  });

  it('pages past the newest 200 prices the product page carries', async () => {
    const many = Array.from({ length: 200 }, (_, i) =>
      makePoint({ id: `f2f2f2f2-0000-4000-8000-${String(1000 + i).padStart(12, '0')}` }),
    );
    let asked: string | null = null;
    server.use(
      http.get(PRODUCT_URL, () =>
        HttpResponse.json(envelope(makeDetail({ points: many, point_count: 201 }))),
      ),
      http.get(`${PRODUCT_URL}/points`, ({ request }) => {
        asked = new URL(request.url).searchParams.get('limit');
        const older = makePoint({
          id: 'f2f2f2f2-0000-4000-8000-000000009999',
          observed_on: '2020-01-01',
        });
        return HttpResponse.json(envelope([...many, older]));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/price-book/products/${PRODUCT_MILK}`, { user: signedIn() });
    await findPageHeading('Amul Taaza milk');
    const table = screen.getByRole('table', { name: 'Every price of this product, newest first' });
    for (let shown = 25; shown < 200; shown += 25) {
      await user.click(screen.getByRole('button', { name: `Show ${201 - shown} more` }));
    }
    expect(asked).toBeNull();
    await user.click(screen.getByRole('button', { name: 'Show 1 more' }));
    expect(await within(table).findAllByRole('row')).toHaveLength(202);
    expect(asked).toBe('200');
  });

  it('shows the server’s cheapest store in 90 days and never works out its own', async () => {
    // A local date `days` before today (the API applies the 90-day cut-off, not the client).
    const daysAgo = (days: number) => {
      const date = new Date();
      date.setUTCDate(date.getUTCDate() - days);
      return date.toISOString().slice(0, 10);
    };
    const storeA = { merchant_id: 'f3f3f3f3-0000-4000-8000-00000000000a', name: 'Store A' };
    const storeB = { merchant_id: 'f3f3f3f3-0000-4000-8000-00000000000b', name: 'Store B' };
    // Store A, 89 days ago, dearer; Store B, 91 days ago, cheaper but outside the window.
    const dearer = makePoint({
      id: POINT_1,
      observed_on: daysAgo(89),
      store: storeA,
      paid: money('30.00'),
      per_unit: exactAmount('60.00'),
      per_pack: exactAmount('30.00'),
    });
    const cheaper = makePoint({
      id: POINT_2,
      observed_on: daysAgo(91),
      store: storeB,
      paid: money('25.00'),
      per_unit: exactAmount('50.00'),
      per_pack: exactAmount('25.00'),
    });
    server.use(
      http.get(PRODUCT_URL, () =>
        HttpResponse.json(
          envelope(
            makeDetail({
              points: [dearer, cheaper],
              point_count: 2,
              flags: [],
              latest: {
                point_id: POINT_1,
                observed_on: dearer.observed_on,
                kind: 'bought',
                per_unit: exactAmount('60.00'),
                store: storeA,
              },
              series: [
                {
                  currency: 'INR',
                  store: storeA,
                  points: [
                    {
                      point_id: POINT_1,
                      observed_on: dearer.observed_on,
                      per_unit: money('60.00'),
                      kind: 'bought',
                    },
                  ],
                },
                {
                  currency: 'INR',
                  store: storeB,
                  points: [
                    {
                      point_id: POINT_2,
                      observed_on: cheaper.observed_on,
                      per_unit: money('50.00'),
                      kind: 'bought',
                    },
                  ],
                },
              ],
              cheapest_90d: [
                {
                  currency: 'INR',
                  store: storeA,
                  point_id: POINT_1,
                  observed_on: dearer.observed_on,
                  per_unit: exactAmount('60.00'),
                  considered: 1,
                  stores: 1,
                },
              ],
              pack_changes: [],
            }),
          ),
        ),
      ),
    );
    renderRoute(`/price-book/products/${PRODUCT_MILK}`, { user: signedIn() });
    await findPageHeading('Amul Taaza milk');
    const cheapest = screen.getByRole('region', { name: 'Cheapest in the last 90 days' });
    expect(within(cheapest).getByText('Store A')).toBeInTheDocument();
    expect(within(cheapest).getByText('₹60.00/L')).toBeInTheDocument();
    expect(within(cheapest).queryByText('Store B')).not.toBeInTheDocument();
    expect(within(cheapest).queryByText('₹50.00/L')).not.toBeInTheDocument();
    expect(
      within(cheapest).getByText(/Compared 1 bought price at 1 store\(s\)/),
    ).toBeInTheDocument();
    // Store B's older, cheaper price is still in the history.
    const table = screen.getByRole('table', { name: 'Every price of this product, newest first' });
    expect(within(table).getByText('Store B')).toBeInTheDocument();
    expect(within(table).getByText('Store A')).toBeInTheDocument();
  });

  it('shows "not found" for anyone else’s product', async () => {
    server.use(
      http.get(PRODUCT_URL, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    const { container } = renderRoute(`/price-book/products/${PRODUCT_MILK}`, {
      user: signedIn(),
    });
    expect(await screen.findByRole('heading', { name: 'Product not found' })).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('keeps an archived product read-only and restores it', async () => {
    let archived = true;
    server.use(
      http.get(PRODUCT_URL, () => HttpResponse.json(envelope(makeDetail({ archived, flags: [] })))),
      http.post(`${PRODUCT_URL}/restore`, async ({ request }) => {
        expect(await request.json()).toEqual({ version: 5 });
        archived = false;
        return HttpResponse.json(envelope(makeDetail({ archived: false, flags: [] })));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/price-book/products/${PRODUCT_MILK}`, { user: signedIn() });
    await findPageHeading('Amul Taaza milk');
    expect(screen.getByText('This product is archived')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add price' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Restore product' }));
    expect(await screen.findByText('Product restored')).toBeInTheDocument();
    expect(await screen.findAllByRole('button', { name: 'Add price' })).not.toHaveLength(0);
  });
});

describe('ProductPage: fuel linked to a vehicle', () => {
  const PETROL_URL = `${API}/price-book/products/${PRODUCT_PETROL}`;
  const petrol = () =>
    makeDetail({
      ...makeFuelProduct(),
      points: [],
      series: [],
      changes: [],
      cheapest_90d: [],
      pack_changes: [],
    });

  it('takes a price check by hand and sends a purchase to the fill-up form (ADR-067)', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.get(PETROL_URL, () => HttpResponse.json(envelope(petrol()))),
      http.post(`${PETROL_URL}/points`, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(
          envelope({
            point: { ...hintPoint(), product_id: PRODUCT_PETROL, kind: 'seen', usual: undefined },
            product: petrol(),
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/price-book/products/${PRODUCT_PETROL}`, {
      user: signedIn(),
    });
    await findPageHeading('Petrol');
    expect(screen.queryByRole('button', { name: 'Add price' })).not.toBeInTheDocument();
    await user.click(screen.getAllByRole('button', { name: 'Add a price check' })[0]!);
    const dialog = await screen.findByRole('dialog', { name: 'Add a price' });
    // No "bought" choice: bought fuel for a vehicle is a fill-up.
    expect(within(dialog).queryByRole('radio')).not.toBeInTheDocument();
    expect(within(dialog).getByText('Bought fuel is a fill-up')).toBeInTheDocument();
    expect(within(dialog).getByText(/linked to Hatchback/)).toBeInTheDocument();
    await expectNoAxeViolations(container);
    await user.type(within(dialog).getByLabelText(/^Price seen/), '104');
    await user.click(within(dialog).getByRole('button', { name: 'Add price check' }));
    await screen.findByRole('dialog', { name: 'Price added' });
    expect(body).toMatchObject({ kind: 'seen', paid: '104.00' });
  });

  it('switches to the fill-up form instead of a plain purchase', async () => {
    server.use(http.get(PETROL_URL, () => HttpResponse.json(envelope(petrol()))));
    const user = userEvent.setup();
    renderRoute(`/price-book/products/${PRODUCT_PETROL}`, { user: signedIn() });
    await findPageHeading('Petrol');
    await user.click(screen.getAllByRole('button', { name: 'Add a price check' })[0]!);
    const dialog = await screen.findByRole('dialog', { name: 'Add a price' });
    await user.click(within(dialog).getByRole('button', { name: 'Record a fill-up instead' }));
    const fill = await screen.findByRole('dialog', { name: 'Record a fill-up' });
    expect(within(fill).getByLabelText(/^Odometer/)).toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: 'Add a price' })).not.toBeInTheDocument();
  });

  it('opens the fill-up form from a link that carries only ?fill=1', async () => {
    server.use(http.get(PETROL_URL, () => HttpResponse.json(envelope(petrol()))));
    renderRoute(`/price-book/products/${PRODUCT_PETROL}?fill=1`, { user: signedIn() });
    const fill = await screen.findByRole('dialog', { name: 'Record a fill-up' });
    expect(within(fill).getByLabelText(/^Litres/)).toBeInTheDocument();
  });
});
