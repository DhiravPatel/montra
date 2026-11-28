import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import {
  makeDetail,
  makeFuelProduct,
  makePoint,
  makeVehicleFuel,
  PRODUCT_PETROL,
  VEHICLE_CAR,
} from '@/tests/priceBookFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('VehicleFuelPage', () => {
  it('shows full-to-full mileage, cost per km, monthly spending, fills and the pending note', async () => {
    server.use(
      http.get(`${API}/price-book/vehicles/${VEHICLE_CAR}/fuel`, () =>
        HttpResponse.json(envelope(makeVehicleFuel())),
      ),
      http.get(`${API}/price-book/products`, () =>
        HttpResponse.json(envelope([makeFuelProduct()])),
      ),
    );
    const { container } = renderRoute(`/price-book/vehicles/${VEHICLE_CAR}`, { user: signedIn() });
    await findPageHeading('Hatchback');
    expect(screen.getByText('Overall 16.90 km/L: 600 km ÷ 35.5 L.')).toBeInTheDocument();
    expect(
      screen.getByText(/mileage is measured only between two full-tank fills/),
    ).toBeInTheDocument();
    const cost = screen.getByRole('region', { name: 'Cost per km' });
    expect(within(cost).getByText('₹6.10/km')).toBeInTheDocument();
    expect(within(cost).getByText('rounded from ₹6.098417')).toBeInTheDocument();
    expect(within(cost).getByText('₹3,659.05 of fuel over 600 km')).toBeInTheDocument();
    const monthly = screen.getByRole('region', { name: 'Fuel spending by month' });
    expect(within(monthly).getByText('₹6,741.00')).toBeInTheDocument();
    const fills = screen.getByRole('table', { name: 'Fill-ups' });
    expect(within(fills).getByText('Partial fill · not counted yet')).toBeInTheDocument();
    await expectNoAxeViolations(container);
  });

  it('records a fill-up and explains an odometer reading out of order', async () => {
    const bodies: Record<string, unknown>[] = [];
    server.use(
      http.get(`${API}/price-book/vehicles/${VEHICLE_CAR}/fuel`, () =>
        HttpResponse.json(envelope(makeVehicleFuel())),
      ),
      http.get(`${API}/price-book/products`, () =>
        HttpResponse.json(envelope([makeFuelProduct()])),
      ),
      http.post(`${API}/price-book/products/${PRODUCT_PETROL}/fuel-fills`, async ({ request }) => {
        bodies.push((await request.json()) as Record<string, unknown>);
        if (bodies.length === 1) {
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
            point: makePoint({
              product_id: PRODUCT_PETROL,
              source: 'fuel',
              fuel: { full_tank: true, odometer_km: 11000 },
            }),
            product: makeDetail({ id: PRODUCT_PETROL, name: 'Petrol', is_fuel: true }),
          }),
          { status: 201 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/price-book/vehicles/${VEHICLE_CAR}`, { user: signedIn() });
    await findPageHeading('Hatchback');
    await user.click(screen.getByRole('button', { name: 'Record a fill-up' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record a fill-up' });
    await user.type(within(dialog).getByLabelText(/^Litres/), '20');
    await user.type(within(dialog).getByLabelText(/^Price per litre/), '103.50');
    await user.type(within(dialog).getByLabelText(/^Odometer/), '9000');
    await user.click(within(dialog).getByRole('button', { name: 'Save fill-up' }));
    expect(
      await within(dialog).findByText(/Odometer readings must increase with the date/),
    ).toBeInTheDocument();
    expect(bodies[0]).toMatchObject({
      litres: '20',
      price_per_litre: '103.50',
      currency: 'INR',
      odometer_km: 9000,
      full_tank: true,
    });
    const odometer = within(dialog).getByLabelText(/^Odometer/);
    await user.clear(odometer);
    await user.type(odometer, '11000');
    await user.click(within(dialog).getByRole('radio', { name: 'Total' }));
    await user.clear(within(dialog).getByLabelText(/^Total paid/));
    await user.type(within(dialog).getByLabelText(/^Total paid/), '2070');
    await user.click(within(dialog).getByRole('button', { name: 'Save fill-up' }));
    expect(await screen.findByRole('dialog', { name: 'Fill-up recorded' })).toBeInTheDocument();
    expect(bodies[1]).toMatchObject({ total: '2070.00', odometer_km: 11000 });
    expect(bodies[1]).not.toHaveProperty('price_per_litre');
  });

  it('shows "not found" for anyone else’s vehicle', async () => {
    server.use(
      http.get(`${API}/price-book/vehicles/${VEHICLE_CAR}/fuel`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
      http.get(`${API}/price-book/products`, () => HttpResponse.json(envelope([]))),
    );
    renderRoute(`/price-book/vehicles/${VEHICLE_CAR}`, { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'Vehicle not found' })).toBeInTheDocument();
  });
});
