import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeOwnedDetail, makePrefill, OWNED_PHONE, TX_PHONE } from '@/tests/thingsIOwnFixtures';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function common() {
  server.use(http.get(`${API}/owned-items/rooms`, () => HttpResponse.json(envelope([]))));
}

describe('OwnedItemNewPage', () => {
  it('fills in from an expense and creates the item linked to it', async () => {
    common();
    const prefillQueries: string[] = [];
    const bodies: unknown[] = [];
    const keys: (string | null)[] = [];
    server.use(
      http.get(`${API}/owned-items/prefill`, ({ request }) => {
        prefillQueries.push(new URL(request.url).search);
        return HttpResponse.json(envelope(makePrefill()));
      }),
      http.post(`${API}/owned-items`, async ({ request }) => {
        bodies.push(await request.json());
        keys.push(request.headers.get('Idempotency-Key'));
        return HttpResponse.json(envelope(makeOwnedDetail({ source: 'transaction' })), {
          status: 201,
        });
      }),
      http.get(`${API}/owned-items/${OWNED_PHONE}`, () =>
        HttpResponse.json(envelope(makeOwnedDetail({ source: 'transaction' }))),
      ),
    );
    const user = userEvent.setup();
    const { container, router } = renderRoute(`/things-i-own/new?transaction_id=${TX_PHONE}`, {
      user: signedIn(),
    });
    await findPageHeading('Track an item');
    expect(await screen.findByText('Filled in from your purchase')).toBeInTheDocument();
    expect(prefillQueries).toEqual([`?transaction_id=${TX_PHONE}`]);
    expect(screen.getByLabelText('What is it?')).toHaveValue('Phone Shop');
    expect(screen.getByLabelText(/^Seller/)).toHaveValue('Phone Shop');
    expect(screen.getByLabelText('Bought on')).toHaveValue('2026-11-08');
    expect(screen.getByLabelText<HTMLInputElement>(/^Price/).value).toMatch(/^60,?000(\.00)?$/);
    expect(screen.getByLabelText('Currency')).toBeDisabled();
    await expectNoAxeViolations(container);

    await user.clear(screen.getByLabelText('What is it?'));
    await user.type(screen.getByLabelText('What is it?'), 'Pixel phone');
    await user.click(screen.getByRole('button', { name: 'Save item' }));
    await findPageHeading('Pixel phone');
    expect(router.state.location.pathname).toBe(`/things-i-own/items/${OWNED_PHONE}`);
    expect(bodies).toEqual([
      expect.objectContaining({
        transaction_id: TX_PHONE,
        name: 'Pixel phone',
        price: '60000.00',
        currency: 'INR',
        purchased_on: '2026-11-08',
        seller_name: 'Phone Shop',
      }),
    ]);
    expect(keys[0]).toBeTruthy();
  });

  it('shows contains_secret and masked_only on the fields they belong to', async () => {
    common();
    const bodies: unknown[] = [];
    server.use(
      http.post(`${API}/owned-items`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [
              { field: 'body.serial_number', code: 'contains_secret', message: 'secret' },
              {
                field: 'body.coverages[0].policy_ref_label',
                code: 'masked_only',
                message: 'masked',
              },
            ],
          }),
          { status: 422 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute('/things-i-own/new', { user: signedIn() });
    await findPageHeading('Track an item');
    await user.type(await screen.findByLabelText('What is it?'), 'Camera');
    await user.type(screen.getByLabelText(/^Price/), '25000');
    await user.type(screen.getByLabelText(/^Serial number/), 'card 4111 1111 1111 1111');
    await user.click(screen.getByRole('button', { name: 'Add extended warranty or insurance' }));
    await user.type(screen.getByLabelText('Provider'), 'CarePlus');
    await user.type(screen.getByLabelText('Ends on (last covered day)'), '2028-01-31');
    await user.type(screen.getByLabelText(/^Policy reference/), '1234');
    await user.click(screen.getByRole('button', { name: 'Save item' }));

    expect(await screen.findByText('Check the highlighted fields.')).toBeInTheDocument();
    expect(screen.getByLabelText(/^Serial number/)).toHaveAccessibleDescription(
      expect.stringContaining('Never store card, account or policy numbers') as string,
    );
    expect(screen.getByLabelText(/^Policy reference/)).toHaveAccessibleDescription(
      expect.stringContaining('Keep only the last 4 letters or digits') as string,
    );
    expect(bodies).toHaveLength(1);
  });

  it('points at the price when the shares of one purchase would exceed it', async () => {
    common();
    server.use(
      http.get(`${API}/owned-items/prefill`, () =>
        HttpResponse.json(
          envelope(
            makePrefill({
              price: { amount: '1000.00', amount_minor: 100000, currency: 'INR' },
              transaction_amount: { amount: '61000.00', amount_minor: 6100000, currency: 'INR' },
              shares_used: { amount: '60000.00', amount_minor: 6000000, currency: 'INR' },
              existing_items: [
                {
                  id: OWNED_PHONE,
                  name: 'Pixel phone',
                  price: { amount: '60000.00', amount_minor: 6000000, currency: 'INR' },
                  status: 'owned',
                  version: 1,
                },
              ],
            }),
          ),
        ),
      ),
      http.post(`${API}/owned-items`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [
              {
                code: 'price_share_exceeded',
                message: 'Too much.',
                params: { remaining: '1000.00', currency: 'INR' },
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/things-i-own/new?transaction_id=${TX_PHONE}`, { user: signedIn() });
    await findPageHeading('Track an item');
    expect(await screen.findByText('This purchase already backs:')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Pixel phone' })).toBeInTheDocument();
    await user.clear(screen.getByLabelText('What is it?'));
    await user.type(screen.getByLabelText('What is it?'), 'Phone case');
    await user.clear(screen.getByLabelText(/^Price/));
    await user.type(screen.getByLabelText(/^Price/), '5000');
    await user.click(screen.getByRole('button', { name: 'Save item' }));
    const message =
      'The items from this purchase would add up to more than it cost. Lower this item’s price.';
    expect(await screen.findAllByText(message)).toHaveLength(2);
    expect(screen.getByLabelText(/^Price/)).toHaveAccessibleDescription(
      expect.stringContaining(message) as string,
    );
  });

  it('offers adding by hand when the purchase cannot be tracked', async () => {
    server.use(
      http.get(`${API}/owned-items/prefill`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/things-i-own/new?transaction_id=${TX_PHONE}`, { user: signedIn() });
    expect(await screen.findByText('That purchase can’t be tracked')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Add by hand' })).toHaveAttribute(
      'href',
      '/things-i-own/new',
    );
  });
});
