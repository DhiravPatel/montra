import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  makeOwnedDetail,
  makeOwnedItem,
  OWNED_AC,
  OWNED_NEW,
  OWNED_PHONE,
} from '@/tests/thingsIOwnFixtures';

/*
 * Accessories (spec §5.4 D): one level only. The item page lists them and
 * links or unlinks one (a PATCH on the accessory, with its own version);
 * the edit form says what an item is an accessory of.
 */

const PHONE_URL = `${API}/owned-items/${OWNED_PHONE}`;
const CASE_ID = OWNED_NEW;
const CHARGER_ID = 'e5e5e5e5-0000-4000-8000-000000000004';
const DOCK_ID = 'e5e5e5e5-0000-4000-8000-000000000005';
const CASE_URL = `${API}/owned-items/${CASE_ID}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

/** Your active items: the phone itself, a free case, an AC with accessories, a linked charger. */
function activeItems(caseVersion = 2) {
  return [
    makeOwnedItem(),
    makeOwnedItem({ id: CASE_ID, name: 'Phone case', model: 'Clear', version: caseVersion }),
    makeOwnedItem({ id: OWNED_AC, name: 'Split AC', accessory_count: 1, version: 4 }),
    makeOwnedItem({ id: CHARGER_ID, name: 'Charger', parent_item_id: DOCK_ID, version: 1 }),
  ];
}

function caseRef(version = 2) {
  return {
    id: CASE_ID,
    name: 'Phone case',
    price: money('900.00'),
    status: 'owned' as const,
    version,
  };
}

describe('Accessories card', () => {
  it('links one of your items with its version, offering only items that can be accessories', async () => {
    let phone = makeOwnedDetail();
    let phoneReads = 0;
    const patches: unknown[] = [];
    server.use(
      http.get(PHONE_URL, () => {
        phoneReads += 1;
        return HttpResponse.json(envelope(phone));
      }),
      http.get(`${API}/owned-items`, () => HttpResponse.json(envelope(activeItems()))),
      http.patch(CASE_URL, async ({ request }) => {
        patches.push(await request.json());
        phone = { ...phone, accessories: [caseRef(3)], accessory_count: 1 };
        return HttpResponse.json(
          envelope(
            makeOwnedDetail({ id: CASE_ID, name: 'Phone case', parent_item_id: OWNED_PHONE }),
          ),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/things-i-own/items/${OWNED_PHONE}`, {
      user: signedIn(),
    });
    await findPageHeading('Pixel phone');
    const card = screen.getByRole('region', { name: 'Accessories' });
    expect(within(card).getByText('No accessories linked yet.')).toBeInTheDocument();
    await user.click(within(card).getByRole('button', { name: 'Link an accessory' }));
    const dialog = await screen.findByRole('dialog', { name: 'Link an accessory' });
    const picker = await within(dialog).findByLabelText('Item');
    const options = within(picker)
      .getAllByRole('option')
      .map((option) => option.textContent);
    // Not the phone itself, not an item with accessories, not an accessory already.
    expect(options).toEqual(['Choose an item', 'Phone case · Clear · Bedroom']);
    await expectNoAxeViolations(container);

    await user.click(within(dialog).getByRole('button', { name: 'Link' }));
    expect(await within(dialog).findByText('Choose the item to link.')).toBeInTheDocument();
    await user.selectOptions(picker, CASE_ID);
    const before = phoneReads;
    await user.click(within(dialog).getByRole('button', { name: 'Link' }));
    expect(await screen.findByText('Accessory linked')).toBeInTheDocument();
    expect(patches).toEqual([{ version: 2, parent_item_id: OWNED_PHONE }]);
    // Both items are refreshed: the phone now lists the case.
    await waitFor(() => {
      expect(phoneReads).toBeGreaterThan(before);
    });
    expect(await within(card).findByRole('link', { name: 'Phone case' })).toHaveAttribute(
      'href',
      `/things-i-own/items/${CASE_ID}`,
    );
    expect(within(card).getByText('₹900.00')).toBeInTheDocument();
    expect(within(card).getByText('Owned')).toBeInTheDocument();
  });

  it('explains a refused link in words and reloads when the accessory changed', async () => {
    let caseVersion = 2;
    let listReads = 0;
    const patches: { version: number }[] = [];
    server.use(
      http.get(PHONE_URL, () => HttpResponse.json(envelope(makeOwnedDetail()))),
      http.get(`${API}/owned-items`, () => {
        listReads += 1;
        return HttpResponse.json(envelope(activeItems(caseVersion)));
      }),
      http.patch(CASE_URL, async ({ request }) => {
        patches.push((await request.json()) as { version: number });
        if (patches.length === 1) {
          caseVersion = 5;
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        return HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            message: 'Server text.',
            details: [
              {
                field: 'body.parent_item_id',
                code: 'accessory_has_accessories',
                message: 'This item has accessories of its own, so it cannot be an accessory.',
                params: { accessories: '1' },
              },
            ],
          }),
          { status: 422 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
    await findPageHeading('Pixel phone');
    await user.click(screen.getByRole('button', { name: 'Link an accessory' }));
    const dialog = await screen.findByRole('dialog', { name: 'Link an accessory' });
    await user.selectOptions(await within(dialog).findByLabelText('Item'), CASE_ID);
    await user.click(within(dialog).getByRole('button', { name: 'Link' }));
    expect(
      await within(dialog).findByText('This item changed somewhere else. We’ve reloaded it.'),
    ).toBeInTheDocument();
    // The picker is reloaded, so the next try carries the accessory's new version.
    await waitFor(() => {
      expect(listReads).toBeGreaterThan(1);
    });
    await user.selectOptions(within(dialog).getByLabelText('Item'), CASE_ID);
    await user.click(within(dialog).getByRole('button', { name: 'Link' }));
    expect(
      await within(dialog).findByText(
        'This item has accessories of its own, so it can’t be an accessory.',
      ),
    ).toBeInTheDocument();
    expect(patches.map((patch) => patch.version)).toEqual([2, 5]);
  });

  it('unlinks an accessory with the accessory’s version', async () => {
    let phone = makeOwnedDetail({ accessories: [caseRef(7)], accessory_count: 1 });
    const patches: unknown[] = [];
    server.use(
      http.get(PHONE_URL, () => HttpResponse.json(envelope(phone))),
      http.patch(CASE_URL, async ({ request }) => {
        patches.push(await request.json());
        phone = { ...phone, accessories: [], accessory_count: 0 };
        return HttpResponse.json(envelope(makeOwnedDetail({ id: CASE_ID, name: 'Phone case' })));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
    await findPageHeading('Pixel phone');
    const card = screen.getByRole('region', { name: 'Accessories' });
    await user.click(within(card).getByRole('button', { name: 'Unlink Phone case' }));
    const dialog = await screen.findByRole('dialog', { name: 'Unlink this accessory?' });
    expect(
      within(dialog).getByText(
        'Phone case stays in Things I own, but its price no longer counts in the cost of ownership of Pixel phone.',
      ),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Unlink' }));
    expect(await screen.findByText('Accessory unlinked')).toBeInTheDocument();
    expect(patches).toEqual([{ version: 7, clear: ['parent_item_id'] }]);
    expect(await within(card).findByText('No accessories linked yet.')).toBeInTheDocument();
  });
});

describe('Edit item: Accessory of', () => {
  function editHandlers(
    item: ReturnType<typeof makeOwnedDetail>,
    patches: unknown[],
    refuseFirst = true,
  ) {
    return [
      http.get(`${API}/owned-items/${item.id}`, () => HttpResponse.json(envelope(item))),
      http.get(`${API}/owned-items/rooms`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/owned-items`, () => HttpResponse.json(envelope(activeItems()))),
      http.patch(`${API}/owned-items/${item.id}`, async ({ request }) => {
        patches.push(await request.json());
        if (refuseFirst && patches.length === 1) {
          return HttpResponse.json(
            errorBody({
              code: 'VALIDATION_ERROR',
              details: [
                {
                  field: 'body.parent_item_id',
                  code: 'accessory_parent_is_accessory',
                  message: 'That item is an accessory itself. Choose the main item.',
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(envelope(item));
      }),
    ];
  }

  it('offers your other main items, places a refused link at the field, and sends the parent', async () => {
    const patches: unknown[] = [];
    const item = makeOwnedDetail({ id: CASE_ID, name: 'Phone case', version: 2 });
    server.use(...editHandlers(item, patches));
    const user = userEvent.setup();
    const { container } = renderRoute(`/things-i-own/items/${CASE_ID}/edit`, {
      user: signedIn(),
    });
    await findPageHeading('Edit item');
    // Disabled while your items load, then a picker.
    await waitFor(() => {
      expect(screen.getByLabelText(/^Accessory of/)).toBeEnabled();
    });
    const field = screen.getByLabelText(/^Accessory of/);
    const options = within(field)
      .getAllByRole('option')
      .map((option) => option.textContent);
    // Not itself, not the charger (an accessory already); main items with accessories are fine.
    expect(options).toEqual([
      'Not an accessory',
      'Pixel phone · Pixel 9 · Bedroom',
      'Split AC · Pixel 9 · Bedroom',
    ]);
    await expectNoAxeViolations(container);

    await user.selectOptions(field, OWNED_PHONE);
    await user.click(screen.getByRole('button', { name: 'Save' }));
    expect(
      await screen.findByText('That item is an accessory itself. Choose the main item.'),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/^Accessory of/)).toHaveAttribute('aria-invalid', 'true');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await findPageHeading('Phone case');
    expect(patches).toEqual([
      { version: 2, parent_item_id: OWNED_PHONE },
      { version: 2, parent_item_id: OWNED_PHONE },
    ]);
  });

  it('unlinks with clear when “Not an accessory” is chosen', async () => {
    const patches: unknown[] = [];
    const item = makeOwnedDetail({
      id: CASE_ID,
      name: 'Phone case',
      version: 2,
      parent_item_id: OWNED_PHONE,
      parent: {
        id: OWNED_PHONE,
        name: 'Pixel phone',
        price: money('60000.00'),
        status: 'owned',
        version: 3,
      },
    });
    server.use(...editHandlers(item, patches, false));
    const user = userEvent.setup();
    renderRoute(`/things-i-own/items/${CASE_ID}/edit`, { user: signedIn() });
    await findPageHeading('Edit item');
    // Disabled while your items load, then a picker.
    await waitFor(() => {
      expect(screen.getByLabelText(/^Accessory of/)).toBeEnabled();
    });
    const field = screen.getByLabelText(/^Accessory of/);
    expect(field).toHaveValue(OWNED_PHONE);
    await user.selectOptions(field, '');
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await findPageHeading('Phone case');
    expect(patches).toEqual([{ version: 2, clear: ['parent_item_id'] }]);
  });

  it('can’t make an item with accessories an accessory, and says why', async () => {
    const item = makeOwnedDetail({ accessories: [caseRef()], accessory_count: 1 });
    server.use(...editHandlers(item, []));
    renderRoute(`/things-i-own/items/${OWNED_PHONE}/edit`, { user: signedIn() });
    await findPageHeading('Edit item');
    const field = await screen.findByLabelText(/^Accessory of/);
    expect(field).toBeDisabled();
    expect(
      screen.getByText(
        'This item has 1 accessory of its own, so it can’t be an accessory of another item.',
      ),
    ).toBeInTheDocument();
  });
});

describe('Vehicle: fuel and mileage', () => {
  it('links a km-reading item to its Price Book fuel page', async () => {
    server.use(
      http.get(PHONE_URL, () =>
        HttpResponse.json(
          envelope(
            makeOwnedDetail({
              name: 'Hatchback',
              usage_settings: { method: 'readings', unit: 'km' },
            }),
          ),
        ),
      ),
    );
    renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
    await findPageHeading('Hatchback');
    expect(screen.getByRole('link', { name: 'Fuel and mileage' })).toHaveAttribute(
      'href',
      `/price-book/vehicles/${OWNED_PHONE}`,
    );
  });

  it('offers no fuel link for other items', async () => {
    server.use(http.get(PHONE_URL, () => HttpResponse.json(envelope(makeOwnedDetail()))));
    renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
    await findPageHeading('Pixel phone');
    expect(screen.queryByRole('link', { name: 'Fuel and mileage' })).not.toBeInTheDocument();
  });
});
