import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { FAMILY_SHARMA, makeFamily, makeGift } from '@/tests/giftRegisterFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { makeOwnedDetail, OWNED_PHONE } from '@/tests/thingsIOwnFixtures';

const ITEM_URL = `${API}/owned-items/${OWNED_PHONE}`;
const GIFT_ID = 'e4e4e4e4-0000-4000-8000-0000000000aa';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

/** The item, its end-of-life endpoint (recording each body) and the person's families. */
function serve(onEnd?: () => Response | undefined) {
  const bodies: Record<string, unknown>[] = [];
  let item = makeOwnedDetail();
  server.use(
    http.get(ITEM_URL, () => HttpResponse.json(envelope(item))),
    http.get(`${API}/gift-register/families`, ({ request }) => {
      const q = (new URL(request.url).searchParams.get('q') ?? '').toLowerCase();
      return HttpResponse.json(
        envelope([makeFamily()].filter((f) => f.name.toLowerCase().includes(q))),
      );
    }),
    http.get(`${API}/gift-register/gifts/${GIFT_ID}`, () =>
      HttpResponse.json(
        envelope(
          makeGift({
            id: GIFT_ID,
            direction: 'given',
            kind: 'item',
            estimated: true,
            item_name: 'Pixel phone',
            amount: money('55000.00'),
            source: 'things_i_own',
          }),
        ),
      ),
    ),
    http.post(`${ITEM_URL}/end`, async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      bodies.push(body);
      const refused = onEnd?.();
      if (refused) return refused;
      item = {
        ...item,
        status: 'given_away',
        version: item.version + 1,
        disposal: {
          kind: 'given_away',
          on: String(body.on),
          created_at: '2026-11-17T10:00:00Z',
          ...(body.record_gift ? { gift_id: GIFT_ID } : {}),
        },
      };
      return HttpResponse.json(envelope(item));
    }),
  );
  return bodies;
}

async function openGivenAway(user: ReturnType<typeof userEvent.setup>) {
  renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
  await findPageHeading('Pixel phone');
  await user.click(screen.getByRole('button', { name: 'End of life' }));
  const dialog = await screen.findByRole('dialog', { name: 'End of life' });
  return dialog;
}

describe('Things I Own: given away, recorded in the Gift register', () => {
  it('offers the gift only for “Given away”, pre-fills the estimate from the price and sends record_gift', async () => {
    const bodies = serve();
    const user = userEvent.setup();
    const dialog = await openGivenAway(user);
    // Sold (the default) has no gift option.
    expect(
      within(dialog).queryByRole('checkbox', { name: /record it as a gift given/i }),
    ).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole('radio', { name: 'Given away' }));
    const record = within(dialog).getByRole('checkbox', { name: /record it as a gift given/i });
    expect(within(dialog).queryByLabelText(/Estimated value/)).not.toBeInTheDocument();
    await user.click(record);
    const value = within(dialog).getByLabelText(/Estimated value/);
    expect(value).toHaveValue('60000.00');
    expect(within(dialog).getByText(/shown as “estimated”/)).toBeInTheDocument();

    // A family is required; then pick one from the address book.
    await user.click(within(dialog).getByRole('button', { name: 'End its life' }));
    expect(await within(dialog).findByText('Choose a family or type a name.')).toBeInTheDocument();
    expect(bodies).toHaveLength(0);
    await user.type(within(dialog).getByRole('combobox', { name: 'Given to' }), 'Shar');
    await user.click(await within(dialog).findByRole('option', { name: /Sharma family/ }));
    await user.clear(value);
    await user.type(value, '55000');
    await user.type(within(dialog).getByLabelText(/Note on the gift/), 'For Diwali');
    await expectNoAxeViolations(dialog);
    await user.click(within(dialog).getByRole('button', { name: 'End its life' }));
    expect(await screen.findByText('Item’s life ended')).toBeInTheDocument();
    expect(bodies[0]).toMatchObject({
      kind: 'given_away',
      record_gift: {
        family_id: FAMILY_SHARMA,
        estimated_value: '55000.00',
        currency: 'INR',
        note: 'For Diwali',
      },
    });
    expect(bodies[0]?.record_gift).not.toHaveProperty('family_name');

    // The end-of-life card links to the gift's family, labelled estimated.
    const link = await screen.findByRole('link', { name: 'Recorded as a gift to Sharma family' });
    expect(link).toHaveAttribute('href', `/gifts/families/${FAMILY_SHARMA}`);
    expect(screen.getByText(/\(estimated\)/)).toBeInTheDocument();
  });

  it('sends a typed name for a new card', async () => {
    const bodies = serve();
    const user = userEvent.setup();
    const dialog = await openGivenAway(user);
    await user.click(within(dialog).getByRole('radio', { name: 'Given away' }));
    await user.click(within(dialog).getByRole('checkbox', { name: /record it as a gift given/i }));
    await user.type(within(dialog).getByRole('combobox', { name: 'Given to' }), 'Iyer');
    await user.tab();
    await user.click(within(dialog).getByRole('button', { name: 'End its life' }));
    expect(await screen.findByText('Item’s life ended')).toBeInTheDocument();
    expect(bodies[0]?.record_gift).toEqual({
      family_name: 'Iyer',
      estimated_value: '60000.00',
      currency: 'INR',
    });
  });

  it('leaves the gift out when not asked', async () => {
    const bodies = serve();
    const user = userEvent.setup();
    const dialog = await openGivenAway(user);
    await user.click(within(dialog).getByRole('radio', { name: 'Given away' }));
    await user.click(within(dialog).getByRole('button', { name: 'End its life' }));
    expect(await screen.findByText('Item’s life ended')).toBeInTheDocument();
    expect(bodies[0]).not.toHaveProperty('record_gift');
    expect(screen.queryByRole('link', { name: /Recorded as a gift/ })).not.toBeInTheDocument();
  });

  it('shows a refused estimate next to its field', async () => {
    serve(() =>
      HttpResponse.json(
        errorBody({
          code: 'VALIDATION_ERROR',
          details: [
            {
              field: 'body.record_gift.estimated_value',
              message: 'Enter an estimated value above zero.',
            },
          ],
        }),
        { status: 422 },
      ),
    );
    const user = userEvent.setup();
    const dialog = await openGivenAway(user);
    await user.click(within(dialog).getByRole('radio', { name: 'Given away' }));
    await user.click(within(dialog).getByRole('checkbox', { name: /record it as a gift given/i }));
    await user.type(within(dialog).getByRole('combobox', { name: 'Given to' }), 'Iyer');
    await user.tab();
    await user.click(within(dialog).getByRole('button', { name: 'End its life' }));
    const value = within(dialog).getByLabelText(/Estimated value/);
    await expect.poll(() => value.getAttribute('aria-invalid')).toBe('true');
  });
});
