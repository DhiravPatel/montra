import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { EXPORT_FILE, makeInventory } from '@/tests/thingsIOwnFixtures';

const SIGNED_URL = 'https://files.example.test/signed/inventory.csv?sig=short-lived';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe('InventoryPage', () => {
  it('labels estimated values and totals per currency and exports a CSV', async () => {
    const queries: string[] = [];
    const exports: { body: unknown; key: string | null }[] = [];
    const access: string[] = [];
    server.use(
      http.get(`${API}/owned-items/inventory`, ({ request }) => {
        queries.push(new URL(request.url).search);
        return HttpResponse.json(envelope(makeInventory()));
      }),
      http.post(`${API}/owned-items/inventory/exports`, async ({ request }) => {
        exports.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        return HttpResponse.json(
          envelope({
            file_id: EXPORT_FILE,
            format: 'csv',
            size_bytes: 2048,
            expires_at: '2026-11-24T06:00:00Z',
          }),
          { status: 201 },
        );
      }),
      http.post(`${API}/owned-items/inventory/exports/:fileId/access`, ({ params }) => {
        access.push(String(params.fileId));
        return HttpResponse.json(
          envelope({
            url: SIGNED_URL,
            filename: 'inventory.csv',
            content_type: 'text/csv',
            expires_at: '2026-11-17T06:05:00Z',
            variant: 'original',
          }),
        );
      }),
    );
    const clicked: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      clicked.push(this.href);
    });
    const user = userEvent.setup();
    const { container } = renderRoute('/things-i-own/inventory', { user: signedIn() });
    await findPageHeading('Home inventory');

    const total = await screen.findByRole('list', { name: 'Total' });
    const [inr, usd] = within(total).getAllByRole('listitem');
    expect(within(inr!).getByText('₹75,000.00')).toBeInTheDocument();
    expect(within(inr!).getByText('Estimated')).toBeInTheDocument();
    expect(within(usd!).getByText('$300.00')).toBeInTheDocument();
    expect(within(usd!).queryByText('Estimated')).not.toBeInTheDocument();

    const table = screen.getByRole('table', { name: 'Bedroom' });
    const acRow = within(table).getByRole('row', { name: /Split AC/ });
    expect(within(acRow).getByText('Estimated')).toBeInTheDocument();
    expect(within(acRow).getByText('AC-9988')).toBeInTheDocument();
    const phoneRow = within(table).getByRole('row', { name: /Pixel phone/ });
    expect(within(phoneRow).getByText(/In repair/)).toBeInTheDocument();
    expect(within(phoneRow).queryByText('Estimated')).not.toBeInTheDocument();
    expect(queries[0]).toBe('?group_by=room&valuation=value');
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('radio', { name: 'Category' }));
    await vi.waitFor(() => {
      expect(queries.at(-1)).toBe('?group_by=category&valuation=value');
    });

    await user.click(screen.getByRole('radio', { name: 'CSV' }));
    await user.click(screen.getByRole('button', { name: 'Create export' }));
    const ready = await screen.findByRole('region', { name: 'Export ready' });
    expect(exports.map((entry) => entry.body)).toEqual([
      { format: 'csv', group_by: 'category', valuation: 'value' },
    ]);
    expect(exports[0]?.key).toBeTruthy();
    expect(access).toHaveLength(0);
    await user.click(within(ready).getByRole('button', { name: 'Download export' }));
    await vi.waitFor(() => {
      expect(clicked).toEqual([SIGNED_URL]);
    });
    expect(access).toEqual([EXPORT_FILE]);
  });

  it('shows the empty inventory and a load error', async () => {
    let fail = false;
    server.use(
      http.get(`${API}/owned-items/inventory`, () =>
        fail
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(
              envelope(makeInventory({ count: 0, groups: [], totals: [], valuation: 'purchase' })),
            ),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/things-i-own/inventory', { user: signedIn() });
    expect(await screen.findByText('Nothing in your inventory yet')).toBeInTheDocument();
    fail = true;
    await user.click(screen.getByRole('radio', { name: 'Purchase price' }));
    expect(await screen.findByText('We couldn’t load your inventory')).toBeInTheDocument();
  });
});
