import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import {
  LINE_BREAD,
  makeDetail,
  makeSuggestions,
  makeVehicle,
  MERCHANT_FRESH,
  PRODUCT_MILK,
  RECEIPT_ID,
  VEHICLE_CAR,
} from '@/tests/priceBookFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('ProductNewPage', () => {
  it('tracks a product with a group, pack size and an auto-capture rule', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.post(`${API}/price-book/products`, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(envelope(makeDetail({ points: [] })), { status: 201 });
      }),
      http.get(`${API}/price-book/products/${PRODUCT_MILK}`, () =>
        HttpResponse.json(envelope(makeDetail())),
      ),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/price-book/new', { user: signedIn() });
    await findPageHeading('Track a product');
    await expectNoAxeViolations(container);
    await user.type(screen.getByLabelText(/^Name/), 'Amul Taaza milk');
    await user.type(screen.getByLabelText(/^Group/), 'Milk');
    await user.selectOptions(screen.getByLabelText(/^Compare prices per/), 'L');
    const size = screen.getByLabelText(/^Usual pack size/);
    await user.clear(size);
    await user.type(size, '500');
    await user.selectOptions(screen.getByLabelText(/^Pack unit/), 'ml');
    await user.click(screen.getByRole('button', { name: 'Add a rule' }));
    await user.type(screen.getByLabelText(/^Text/), 'amul taaza');
    await user.click(screen.getByRole('button', { name: 'Save product' }));
    await findPageHeading('Amul Taaza milk');
    expect(body).toEqual({
      name: 'Amul Taaza milk',
      group: 'Milk',
      unit: 'L',
      default_pack_size: '500',
      default_pack_unit: 'ml',
      is_fuel: false,
      capture_rules: [{ match_type: 'contains', pattern: 'amul taaza', merchant_ids: [] }],
    });
  });

  it('puts a taken name next to the name field and checks fields before sending', async () => {
    let calls = 0;
    server.use(
      http.post(`${API}/price-book/products`, () => {
        calls += 1;
        return HttpResponse.json(
          errorBody({
            code: 'CONFLICT',
            details: [{ message: 'taken', code: 'product_name_taken' }],
          }),
          { status: 409 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute('/price-book/new', { user: signedIn() });
    await findPageHeading('Track a product');
    const size = screen.getByLabelText(/^Usual pack size/);
    await user.clear(size);
    await user.type(size, '0');
    await user.click(screen.getByRole('button', { name: 'Save product' }));
    expect(screen.getByText('Enter a name.')).toBeInTheDocument();
    expect(
      screen.getByText('Enter a number above zero with up to 3 decimals.'),
    ).toBeInTheDocument();
    expect(calls).toBe(0);
    await user.type(screen.getByLabelText(/^Name/), 'Milk');
    await user.clear(size);
    await user.type(size, '1');
    await user.click(screen.getByRole('button', { name: 'Save product' }));
    expect(
      await screen.findByText('You already track a product with this name.'),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/^Name/)).toHaveAccessibleDescription(
      /You already track a product with this name/,
    );
  });

  it('turns on fuel mode with an eligible vehicle (litres only)', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.get(`${API}/price-book/vehicles`, () =>
        HttpResponse.json(
          envelope([
            makeVehicle(),
            makeVehicle({
              item_id: 'f4f4f4f4-0000-4000-8000-000000000009',
              name: 'Generator',
              usage_unit: 'hours',
              eligible: false,
            }),
          ]),
        ),
      ),
      http.post(`${API}/price-book/products`, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/price-book/new', { user: signedIn() });
    await findPageHeading('Track a product');
    await user.type(screen.getByLabelText(/^Name/), 'Petrol');
    await user.click(screen.getByRole('checkbox', { name: /This is fuel for a vehicle/ }));
    expect(screen.getByLabelText(/^Compare prices per/)).toBeDisabled();
    await screen.findByRole('option', { name: 'Hatchback' });
    expect(screen.getByRole('option', { name: 'Generator (needs readings in km)' })).toBeDisabled();
    await user.selectOptions(screen.getByLabelText(/^Vehicle/), VEHICLE_CAR);
    await user.click(screen.getByRole('button', { name: 'Save product' }));
    await waitFor(() => {
      expect(body).not.toBeNull();
    });
    expect(body).toMatchObject({
      name: 'Petrol',
      unit: 'L',
      default_pack_unit: 'L',
      is_fuel: true,
      vehicle_item_id: VEHICLE_CAR,
    });
  });

  it('fills in a receipt line’s name and an equals rule for "Track this product"', async () => {
    server.use(
      http.get(`${API}/price-book/receipts/${RECEIPT_ID}/suggestions`, () =>
        HttpResponse.json(envelope(makeSuggestions())),
      ),
      http.get(`${API}/merchants/${MERCHANT_FRESH}`, () =>
        HttpResponse.json(
          envelope({ id: MERCHANT_FRESH, name: 'Fresh Mart', status: 'active', aliases: [] }),
        ),
      ),
    );
    renderRoute(`/price-book/new?receipt_id=${RECEIPT_ID}&line_item_id=${LINE_BREAD}`, {
      user: signedIn(),
    });
    await findPageHeading('Track a product');
    expect(await screen.findByText('Filled in from your receipt')).toBeInTheDocument();
    expect(screen.getByLabelText(/^Name/)).toHaveValue('BROWN BREAD');
    expect(screen.getByLabelText(/^Line text/)).toHaveValue('equals');
    expect(screen.getByLabelText(/^Text/)).toHaveValue('BROWN BREAD');
    expect(await screen.findByText('Fresh Mart')).toBeInTheDocument();
  });
});

describe('ProductEditPage', () => {
  it('locks the unit once the product has prices and sends the version', async () => {
    let body: Record<string, unknown> | null = null;
    let name = 'Amul Taaza milk';
    server.use(
      http.get(`${API}/price-book/products/${PRODUCT_MILK}`, () =>
        HttpResponse.json(envelope(makeDetail({ name }))),
      ),
      http.put(`${API}/price-book/products/${PRODUCT_MILK}`, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        name = 'Amul Gold milk';
        return HttpResponse.json(envelope(makeDetail({ name })));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/price-book/products/${PRODUCT_MILK}/edit`, {
      user: signedIn(),
    });
    await findPageHeading('Change product');
    const unit = screen.getByLabelText(/^Compare prices per/);
    expect(unit).toBeDisabled();
    expect(unit).toHaveAccessibleDescription(/already has 4 prices/);
    await expectNoAxeViolations(container);
    const field = screen.getByLabelText(/^Name/);
    await user.clear(field);
    await user.type(field, 'Amul Gold milk');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    await findPageHeading('Amul Gold milk');
    expect(body).toMatchObject({ name: 'Amul Gold milk', unit: 'L', version: 5 });
  });

  it('reloads the product after a stale edit', async () => {
    let version = 5;
    server.use(
      http.get(`${API}/price-book/products/${PRODUCT_MILK}`, () =>
        HttpResponse.json(envelope(makeDetail({ version }))),
      ),
      http.put(`${API}/price-book/products/${PRODUCT_MILK}`, () => {
        version = 6;
        return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/price-book/products/${PRODUCT_MILK}/edit`, { user: signedIn() });
    await findPageHeading('Change product');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    const alert = await screen.findByText(/This changed somewhere else/);
    expect(
      within(alert.closest('[role]') ?? document.body).getByText(/latest version/),
    ).toBeTruthy();
  });
});
