import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  ACCOUNT_CASH,
  CATEGORY_GROCERIES,
  TX_GROCERIES,
  makeAccount,
  makeCategory,
  makePaymentMethod,
  makeSummary,
  makeTransaction,
} from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { testBackend } from '@/tests/msw/backend';
import { server } from '@/tests/msw/server';
import {
  TEMPLATE_CHAI,
  makeAskTemplate,
  makeBrokenTemplate,
  makeSuggestion,
  makeTemplate,
  makeUseResult,
} from '@/tests/quickAddFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';
import type { QuickAddSuggestion, QuickAddTemplate } from '../types';

const signedIn = () => makeUser({ onboarding_completed: true });

function onDashboard(favourites: QuickAddTemplate[], suggestions: QuickAddSuggestion[] = []) {
  testBackend.accounts = [makeAccount()];
  testBackend.widgets = [{ key: 'balances', position: 0, visible: true, settings: {} }];
  server.use(
    http.get(`${API}/dashboard/summary`, () => HttpResponse.json(envelope(makeSummary()))),
    http.get(`${API}/quick-add/favourites`, () =>
      HttpResponse.json(envelope({ pins_version: 4, max_pins: 8, favourites, suggestions })),
    ),
  );
}

function templateList(templates: QuickAddTemplate[], pinsVersion = 4) {
  return { pins_version: pinsVersion, max_pins: 8, max_templates: 100, templates };
}

describe('Quick Add favourites row', () => {
  it('renders nothing when there are no favourites and no suggestions', async () => {
    onDashboard([]);
    renderRoute('/dashboard', { user: signedIn() });
    await findPageHeading('Home');
    await waitFor(() => {
      expect(
        screen.queryByRole('region', { name: 'Quick add favourites' }),
      ).not.toBeInTheDocument();
    });
  });

  it('records a one-tap favourite once, with an Idempotency-Key, and Undo voids it', async () => {
    const uses: { key: string | null }[] = [];
    let voided = '';
    onDashboard([makeTemplate()]);
    server.use(
      http.post(`${API}/quick-add/templates/:id/use`, async ({ request, params }) => {
        uses.push({ key: request.headers.get('Idempotency-Key') });
        expect(params.id).toBe(TEMPLATE_CHAI);
        expect(await request.json()).toEqual({});
        await new Promise((resolve) => setTimeout(resolve, 30));
        return HttpResponse.json(envelope(makeUseResult()), { status: 201 });
      }),
      http.delete(`${API}/transactions/:id`, ({ params }) => {
        voided = String(params.id);
        return HttpResponse.json(envelope(makeTransaction({ status: 'voided' })));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/dashboard', { user: signedIn() });
    const row = await screen.findByRole('region', { name: 'Quick add favourites' });
    const pill = within(row).getByRole('button', {
      name: /Record Morning chai, ₹45\.50, dated today/,
    });
    await user.click(pill);
    await user.click(pill); // a double tap while the first is in flight records nothing more
    const notice = await screen.findByText('Recorded Morning chai');
    expect(uses).toHaveLength(1);
    expect(uses[0]?.key).toMatch(/^web-/);
    expect(within(row).getByRole('link', { name: 'Manage' })).toHaveAttribute('href', '/quick-add');
    await expectNoAxeViolations(container);
    const status = notice.closest<HTMLElement>('[role="status"]')!;
    expect(within(status).getByRole('link', { name: 'Edit' })).toHaveAttribute(
      'href',
      `/transactions/${TX_GROCERIES}`,
    );
    await user.click(within(status).getByRole('button', { name: 'Undo' }));
    expect(await screen.findByText('Morning chai undone')).toBeInTheDocument();
    expect(voided).toBe(TX_GROCERIES);
  });

  it('asks only for the amount when the template has none', async () => {
    let body: unknown = null;
    onDashboard([makeAskTemplate()]);
    server.use(
      http.post(`${API}/quick-add/templates/:id/use`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(envelope(makeUseResult(makeAskTemplate())), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/dashboard', { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Record Lunch: enter the amount' }));
    const dialog = await screen.findByRole('dialog', { name: 'Record Lunch' });
    expect(within(dialog).getByRole('link', { name: 'Open in the full form' })).toHaveAttribute(
      'href',
      `/transactions/new?type=expense&template=${makeAskTemplate().id}`,
    );
    await user.click(within(dialog).getByRole('button', { name: 'Record' }));
    expect(await within(dialog).findByText('Enter an amount.')).toBeInTheDocument();
    await user.type(within(dialog).getByLabelText(/Amount/), '120');
    await user.click(within(dialog).getByRole('button', { name: 'Record' }));
    await screen.findByText('Recorded Lunch');
    expect(body).toEqual({ amount: '120.00' });
  });

  it('explains a template that needs fixing instead of recording it', async () => {
    let used = false;
    onDashboard([makeBrokenTemplate()]);
    server.use(
      http.post(`${API}/quick-add/templates/:id/use`, () => {
        used = true;
        return HttpResponse.json(envelope(null));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/dashboard', { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Old card needs fixing' }));
    const dialog = await screen.findByRole('dialog', { name: 'Old card needs fixing' });
    expect(dialog).toHaveTextContent('Its payment method was removed.');
    expect(within(dialog).getByRole('link', { name: 'Fix template' })).toHaveAttribute(
      'href',
      `/quick-add?edit=${makeBrokenTemplate().id}`,
    );
    expect(within(dialog).getByRole('link', { name: 'Open in the full form' })).toBeInTheDocument();
    expect(used).toBe(false);
  });

  it('saves a suggestion as a pinned favourite, or dismisses it for good', async () => {
    const created: unknown[] = [];
    const dismissed: unknown[] = [];
    onDashboard([], [makeSuggestion()]);
    server.use(
      http.post(`${API}/quick-add/templates`, async ({ request }) => {
        created.push(await request.json());
        return HttpResponse.json(envelope(makeTemplate({ name: 'Metro' })), { status: 201 });
      }),
      http.post(`${API}/quick-add/suggestions/dismissals`, async ({ request }) => {
        dismissed.push(await request.json());
        return HttpResponse.json(envelope({}));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/dashboard', { user: signedIn() });
    await user.click(
      await screen.findByRole('button', {
        name: /Save Metro, ₹40\.00, as a favourite: you recorded it 3 times/,
      }),
    );
    await waitFor(() => {
      expect(created).toHaveLength(1);
    });
    expect(created[0]).toEqual({
      name: 'Metro',
      type: 'expense',
      account_id: ACCOUNT_CASH,
      category_id: CATEGORY_GROCERIES,
      merchant_id: makeSuggestion().merchant.id,
      amount: '40.00',
      pin: true,
    });
    await user.click(screen.getByRole('button', { name: 'Don’t suggest Metro again' }));
    await waitFor(() => {
      expect(dismissed).toEqual([
        {
          type: 'expense',
          merchant_id: makeSuggestion().merchant.id,
          category_id: CATEGORY_GROCERIES,
          amount: '40.00',
          currency: 'INR',
        },
      ]);
    });
  });
});

describe('QuickAddPage', () => {
  it('lists templates with usage, favourites in order and needs-fixing in words', async () => {
    testBackend.accounts = [makeAccount()];
    server.use(
      http.get(`${API}/quick-add/templates`, () =>
        HttpResponse.json(
          envelope(templateList([makeTemplate(), makeAskTemplate(), makeBrokenTemplate()])),
        ),
      ),
    );
    const { container } = renderRoute('/quick-add', { user: signedIn() });
    await findPageHeading('Quick Add');
    expect(await screen.findByText('3 of 100 templates · 3 of 8 favourites')).toBeInTheDocument();
    const favourites = screen.getByRole('region', { name: 'Favourites' });
    expect(
      within(favourites)
        .getAllByRole('listitem')
        .map((item) => item.textContent),
    ).toEqual([
      expect.stringContaining('Morning chai'),
      expect.stringContaining('Lunch'),
      expect.stringContaining('Old card'),
    ]);
    const all = screen.getByRole('region', { name: 'All templates' });
    expect(all).toHaveTextContent('Used 3 times');
    expect(all).toHaveTextContent('Amount asked each time');
    expect(within(all).getByText('Needs fixing')).toBeInTheDocument();
    expect(all).toHaveTextContent('Its payment method was removed.');
    await expectNoAxeViolations(container);
  });

  it('reorders favourites with the list version and reloads on a version conflict', async () => {
    const sent: unknown[] = [];
    let lists = 0;
    testBackend.accounts = [makeAccount()];
    server.use(
      http.get(`${API}/quick-add/templates`, () => {
        lists += 1;
        return HttpResponse.json(envelope(templateList([makeTemplate(), makeAskTemplate()])));
      }),
      http.put(`${API}/quick-add/pins`, async ({ request }) => {
        sent.push(await request.json());
        return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT', message: 'stale' }), {
          status: 409,
        });
      }),
    );
    const user = userEvent.setup();
    renderRoute('/quick-add', { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Move Lunch up' }));
    expect(
      await screen.findByText('This changed somewhere else. We reloaded it; try again.'),
    ).toBeInTheDocument();
    expect(sent).toEqual([
      { pins_version: 4, template_ids: [makeAskTemplate().id, TEMPLATE_CHAI] },
    ]);
    await waitFor(() => {
      expect(lists).toBeGreaterThanOrEqual(2);
    });
  });

  it('says when 8 favourites are pinned instead of pinning a ninth', async () => {
    let pinned = false;
    const eight = Array.from({ length: 8 }, (_, i) =>
      makeTemplate({
        id: `cccccccc-cccc-4ccc-8ccc-cccccccccc0${i}`,
        name: `Fav ${i}`,
        pinned_position: i + 1,
      }),
    );
    const loose = makeTemplate({ name: 'Loose', pinned: false, pinned_position: undefined });
    delete loose.pinned_position;
    testBackend.accounts = [makeAccount()];
    server.use(
      http.get(`${API}/quick-add/templates`, () =>
        HttpResponse.json(envelope(templateList([...eight, loose]))),
      ),
      http.post(`${API}/quick-add/templates/:id/pin`, () => {
        pinned = true;
        return HttpResponse.json(envelope(templateList([])));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/quick-add', { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Pin Loose' }));
    expect(
      await screen.findByText('You can pin up to 8 favourites. Unpin one first.'),
    ).toBeInTheDocument();
    expect(pinned).toBe(false);
  });

  it('shows an empty state with one action', async () => {
    server.use(
      http.get(`${API}/quick-add/templates`, () => HttpResponse.json(envelope(templateList([])))),
    );
    renderRoute('/quick-add', { user: signedIn() });
    expect(await screen.findByRole('heading', { name: 'No templates yet' })).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'New template' })).toHaveLength(2);
  });
});

describe('Save as template and the full form', () => {
  it('saves a transaction as a template from its page', async () => {
    let body: unknown = null;
    let key: string | null = null;
    testBackend.categories = [makeCategory()];
    server.use(
      http.get(`${API}/transactions/:id`, () => HttpResponse.json(envelope(makeTransaction()))),
      http.get(`${API}/transactions/:id/audit`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/transactions/:id/attachments`, () => HttpResponse.json(envelope([]))),
      http.post(`${API}/quick-add/templates/from-transaction`, async ({ request }) => {
        key = request.headers.get('Idempotency-Key');
        body = await request.json();
        return HttpResponse.json(envelope(makeTemplate({ name: 'Big Bazaar' })), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/transactions/${TX_GROCERIES}`, { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Save as template' }));
    const dialog = await screen.findByRole('dialog', { name: 'Save as template' });
    expect(within(dialog).getByLabelText(/Name/)).toHaveValue('Big Bazaar');
    await user.click(within(dialog).getByLabelText(/Keep the amount/));
    await user.click(within(dialog).getByRole('button', { name: 'Save template' }));
    expect(await screen.findByText('Saved Big Bazaar as a template')).toBeInTheDocument();
    expect(body).toEqual({
      transaction_id: TX_GROCERIES,
      name: 'Big Bazaar',
      include_amount: false,
      pin: true,
    });
    expect(key).toMatch(/^web-/);
  });

  it('opens the full form with only the valid parts of a template', async () => {
    testBackend.accounts = [makeAccount()];
    testBackend.categories = [makeCategory()];
    testBackend.paymentMethods = [makePaymentMethod()];
    server.use(
      http.get(`${API}/quick-add/templates/:id`, () =>
        HttpResponse.json(envelope(makeBrokenTemplate())),
      ),
    );
    renderRoute(`/transactions/new?type=expense&template=${makeBrokenTemplate().id}`, {
      user: signedIn(),
    });
    await findPageHeading('Add a transaction');
    expect(
      await screen.findByText('Filled in from the template “Old card”. Check it, then save.'),
    ).toBeInTheDocument();
    expect(await screen.findByLabelText(/^Amount/)).toHaveValue('45.50');
    expect(screen.getByLabelText(/Merchant/)).toHaveValue('Chai Point');
    expect(screen.getByLabelText(/Payment method/)).toHaveValue('');
  });

  it('answers an unknown template honestly', async () => {
    testBackend.accounts = [makeAccount()];
    server.use(
      http.get(`${API}/quick-add/templates/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'gone' }), { status: 404 }),
      ),
    );
    renderRoute(`/transactions/new?template=${TEMPLATE_CHAI}`, { user: signedIn() });
    expect(
      await screen.findByText('That template could not be loaded. Fill in the form instead.'),
    ).toBeInTheDocument();
  });
});
