import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { money } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { UPLOAD_FILE, uploadHandlers } from '@/tests/receiptsFixtures';
import { makeOwnedDetail, OWNED_PHONE, WISHLIST_ID } from '@/tests/thingsIOwnFixtures';

const ITEM_URL = `${API}/owned-items/${OWNED_PHONE}`;

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function richItem() {
  return makeOwnedDetail({
    badges: ['in_warranty', 'extended_warranty'],
    service_due: true,
    value: { amount: money('45000.00'), basis: 'depreciated', estimated: true },
    depreciation_years: 4,
    check_it_now: {
      ends_on: '2026-12-01',
      items: ['any_issues', 'book_checkup', 'gather_documents'],
    },
    cost_of_ownership: [
      {
        currency: 'INR',
        parts: [
          { kind: 'purchase', amount: money('60000.00'), on: '2026-11-10' },
          { kind: 'service', amount: money('1500.00'), on: '2026-11-15', ref_id: 'svc-1' },
        ],
        total: money('61500.00'),
      },
      {
        currency: 'USD',
        parts: [
          {
            kind: 'extended_warranty',
            amount: money('49.00', 'USD'),
            on: '2026-11-10',
            detail: 'CarePlus',
          },
        ],
        total: money('49.00', 'USD'),
      },
    ],
    usage_settings: { method: 'estimated', estimate_count: 5, estimate_period: 'week' },
    cost_per_use: {
      method: 'estimated',
      unit: 'use',
      estimated: true,
      uses: 40,
      cost: money('61500.00'),
      per_use: money('1537.50'),
      first_month: {
        month: '2026-11',
        cost: money('61500.00'),
        per_use: money('3075.00'),
        uses: 20,
      },
      curve: [
        { month: '2026-11', cost: money('61500.00'), per_use: money('3075.00'), uses: 20 },
        { month: '2026-12', cost: money('61500.00'), per_use: money('1537.50'), uses: 40 },
      ],
      excluded_currencies: ['USD'],
    },
    wishlist: {
      wishlist_item_id: WISHLIST_ID,
      wishlist_version: 7,
      status: 'bought',
      regret_due_on: '2026-12-10',
    },
  });
}

describe('OwnedItemPage', () => {
  it('shows badges, Check it now, the per-currency cost of ownership and estimated figures', async () => {
    server.use(http.get(ITEM_URL, () => HttpResponse.json(envelope(richItem()))));
    const { container } = renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
    await findPageHeading('Pixel phone');
    expect(document.title).not.toContain('Pixel phone');

    const badges = screen.getAllByRole('list', { name: 'Status and cover' })[0]!;
    expect(within(badges).getByText('In warranty')).toBeInTheDocument();
    expect(within(badges).getByText('Extended warranty')).toBeInTheDocument();
    expect(within(badges).getByText('Service due')).toBeInTheDocument();

    const check = screen.getByRole('region', { name: 'Check it now' });
    expect(within(check).getByText(/Book a free check-up/)).toBeInTheDocument();

    // Cost of ownership: one table per currency, each part itemized, never added across currencies.
    const cost = screen.getByRole('region', { name: 'Total cost of ownership' });
    const inr = within(cost).getByRole('table', { name: 'In INR' });
    expect(within(inr).getByRole('rowheader', { name: 'Purchase' })).toBeInTheDocument();
    expect(within(inr).getByRole('rowheader', { name: 'Service or repair' })).toBeInTheDocument();
    expect(within(inr).getByText('₹61,500.00')).toBeInTheDocument();
    const usd = within(cost).getByRole('table', { name: 'In USD' });
    expect(within(usd).getByText(/Extended warranty/)).toBeInTheDocument();
    expect(within(usd).getAllByText('$49.00')).toHaveLength(2);

    // Estimated uses and depreciation always say so.
    const perUse = screen.getByRole('region', { name: 'Cost per use' });
    expect(within(perUse).getByText('Estimated')).toBeInTheDocument();
    expect(
      within(perUse).getAllByText('₹1,537.50 per use, down from ₹3,075.00 in month one.').length,
    ).toBeGreaterThan(0);
    expect(within(perUse).getByText(/aren’t counted here/)).toBeInTheDocument();
    expect(within(perUse).getByText(/The uses are estimated\./)).toBeInTheDocument();
    const overview = screen.getByRole('region', { name: 'Details' });
    expect(within(overview).getByText('Estimated')).toBeInTheDocument();
    expect(within(overview).getByText('Straight-line over 4 years')).toBeInTheDocument();

    await expectNoAxeViolations(container);
  });

  it('answers the Think Twice regret check with the wishlist version', async () => {
    const reviews: unknown[] = [];
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(richItem()))),
      http.post(`${API}/think-twice/items/${WISHLIST_ID}/review`, async ({ request }) => {
        reviews.push(await request.json());
        return HttpResponse.json(envelope({ id: WISHLIST_ID }));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
    await findPageHeading('Pixel phone');
    const regret = screen.getByRole('region', { name: 'Worth it?' });
    await user.click(within(regret).getByRole('button', { name: 'Save answer' }));
    expect(await within(regret).findByText('Choose an answer.')).toBeInTheDocument();
    await user.click(within(regret).getByRole('radio', { name: 'Worth it' }));
    await user.type(within(regret).getByLabelText(/Note/), 'Use it daily');
    await user.click(within(regret).getByRole('button', { name: 'Save answer' }));
    expect(await screen.findByText('Answer saved')).toBeInTheDocument();
    expect(reviews).toEqual([{ version: 7, answer: 'worth_it', note: 'Use it daily' }]);
  });

  it('records “Used it” with an idempotency key and no version', async () => {
    let item = makeOwnedDetail({
      usage_settings: { method: 'check_ins' },
      check_ins: 2,
      cost_per_use: {
        method: 'check_ins',
        unit: 'use',
        estimated: false,
        uses: 2,
        cost: money('60000.00'),
        per_use: money('30000.00'),
        curve: [],
        excluded_currencies: [],
      },
    });
    const checkIns: { body: unknown; key: string | null }[] = [];
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(item))),
      http.post(`${ITEM_URL}/check-ins`, async ({ request }) => {
        checkIns.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        item = { ...item, check_ins: 3, version: item.version + 1 };
        return HttpResponse.json(envelope(item), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
    await findPageHeading('Pixel phone');
    const perUse = screen.getByRole('region', { name: 'Cost per use' });
    expect(within(perUse).queryByText('Estimated')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Used it' }));
    expect(await screen.findByText('Use recorded')).toBeInTheDocument();
    expect(await screen.findByText('Used 3 times')).toBeInTheDocument();
    expect(checkIns).toHaveLength(1);
    expect(checkIns[0]?.key).toBeTruthy();
    expect(checkIns[0]?.body).not.toHaveProperty('version');
  });

  it('attaches the uploaded job card to a new service or repair', async () => {
    let item = makeOwnedDetail();
    const upload = uploadHandlers({ ids: [UPLOAD_FILE] });
    const services: { body: Record<string, unknown>; key: string | null }[] = [];
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(item))),
      ...upload.handlers,
      http.post(`${ITEM_URL}/services`, async ({ request }) => {
        services.push({
          body: (await request.json()) as Record<string, unknown>,
          key: request.headers.get('Idempotency-Key'),
        });
        item = { ...item, version: item.version + 1 };
        return HttpResponse.json(envelope(item));
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
    await findPageHeading('Pixel phone');
    await user.click(screen.getByRole('button', { name: 'Add service or repair' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add a service or repair' });
    const card = new File(['%PDF-1.4 job card'], 'job-card.pdf', { type: 'application/pdf' });
    await user.upload(within(dialog).getByLabelText('Add the job card'), card);
    // The name comes from the completed upload's record.
    expect(await within(dialog).findByText(/^Job card: /)).toBeInTheDocument();
    expect(upload.log.intents[0]).toMatchObject({ purpose: 'owned_item_document' });
    await user.click(within(dialog).getByRole('button', { name: 'Save' }));
    expect(await screen.findByText('Service added')).toBeInTheDocument();
    expect(services).toHaveLength(1);
    expect(services[0]?.key).toBeTruthy();
    expect(services[0]?.body).toMatchObject({
      version: makeOwnedDetail().version,
      documents: [{ file_id: UPLOAD_FILE, kind: 'job_card' }],
    });
  });

  it('shows “not found” for an item that is not yours', async () => {
    server.use(
      http.get(ITEM_URL, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'Not found.' }), {
          status: 404,
        }),
      ),
    );
    const { container } = renderRoute(`/things-i-own/items/${OWNED_PHONE}`, { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'Item not found' })).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Back to Things I own' }).length).toBeGreaterThan(0);
    await expectNoAxeViolations(container);
  });
});
