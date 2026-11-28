import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { makeFuelProduct, makeProduct, PRODUCT_RICE } from '@/tests/priceBookFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('PriceBookPage', () => {
  it('lists products by group with the latest per-unit price, its rounding, the change chip and flags', async () => {
    const queries: Record<string, string>[] = [];
    server.use(
      http.get(`${API}/price-book/products`, ({ request }) => {
        const query = Object.fromEntries(new URL(request.url).searchParams);
        queries.push(query);
        if (query.status === 'archived') return HttpResponse.json(envelope([]));
        return HttpResponse.json(
          envelope([
            makeFuelProduct(),
            makeProduct(),
            makeProduct({
              id: PRODUCT_RICE,
              name: 'Sona masoori rice',
              group: undefined,
              unit: 'kg',
              flags: ['shrinkflation'],
              change_12m: undefined,
              latest: undefined,
              point_count: 0,
            }),
          ]),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/price-book', { user: signedIn() });
    await findPageHeading('My Price Book');

    const milkGroup = await screen.findByRole('region', { name: /^Milk/ });
    const milk = within(milkGroup)
      .getByRole('link', { name: 'Amul Taaza milk' })
      .closest('article')!;
    expect(within(milk).getByText('₹54.67/L')).toBeInTheDocument();
    expect(within(milk).getByText('rounded from ₹54.666667')).toBeInTheDocument();
    expect(within(milk).getByText('+8.33% in 12 months (INR)')).toBeInTheDocument();
    expect(within(milk).getByText('Above your usual price')).toBeInTheDocument();
    expect(within(milk).getByText(/Latest: Nov 1, 2026 at Corner Store/)).toBeInTheDocument();

    const fuel = within(screen.getByRole('region', { name: /^Fuel/ }))
      .getByRole('link', { name: 'Petrol' })
      .closest('article')!;
    expect(within(fuel).getByText('Fuel')).toBeInTheDocument();
    expect(within(fuel).getByText(/Vehicle: Hatchback/)).toBeInTheDocument();

    const other = screen.getByRole('region', { name: /^No group/ });
    expect(within(other).getByText('No prices yet')).toBeInTheDocument();
    expect(within(other).getByText('Pack got smaller')).toBeInTheDocument();
    expect(queries[0]).toEqual({ status: 'active' });
    await expectNoAxeViolations(container);

    const filters = screen.getByRole('navigation', { name: 'Show' });
    await user.click(within(filters).getByRole('link', { name: 'Archived' }));
    expect(await screen.findByText('No archived products')).toBeInTheDocument();
    expect(queries.at(-1)).toEqual({ status: 'archived' });
  });

  it('filters fuel products and shows the empty state with a way to add the first product', async () => {
    const queries: Record<string, string>[] = [];
    server.use(
      http.get(`${API}/price-book/products`, ({ request }) => {
        queries.push(Object.fromEntries(new URL(request.url).searchParams));
        return HttpResponse.json(envelope([]));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/price-book', { user: signedIn() });
    expect(await screen.findByText('No products tracked yet')).toBeInTheDocument();
    const add = screen.getAllByRole('link', { name: 'Add product' });
    expect(add.at(-1)).toHaveAttribute('href', '/price-book/new');
    await expectNoAxeViolations(container);

    await user.selectOptions(screen.getByLabelText(/^Fuel/), 'true');
    expect(await screen.findByText('No products match')).toBeInTheDocument();
    expect(queries.at(-1)).toEqual({ status: 'active', fuel: 'true' });
  });

  it('shows an error with a retry when the list cannot load', async () => {
    let fail = true;
    server.use(
      http.get(`${API}/price-book/products`, () =>
        fail
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope([makeProduct()])),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/price-book', { user: signedIn() });
    expect(await screen.findByText('We couldn’t load your products')).toBeInTheDocument();
    fail = false;
    await user.click(screen.getByRole('button', { name: /Try again/ }));
    expect(await screen.findByRole('link', { name: 'Amul Taaza milk' })).toBeInTheDocument();
  });
});
