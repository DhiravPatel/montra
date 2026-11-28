import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { makeTransaction, money, TX_GROCERIES } from '@/tests/financeFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  ENTRY_ID,
  makeEntry,
  makeEntryDetail,
  makeLimits,
  makeOverview,
  PROOF_FILE,
  serveOverview,
} from '@/tests/taxSaverFixtures';

const signedIn = () => makeUser({ onboarding_completed: true });

function expectLimitsShown() {
  const limits = screen.getByRole('region', { name: 'Limits for FY 2026-27' });
  expect(within(limits).getByText('Pending review')).toBeVisible();
  expect(within(limits).getByText('Income-tax Act, 2025')).toBeVisible();
  expect(within(limits).getByText(/^Limits for FY 2026-27 as recorded by Montra\./)).toBeVisible();
}

describe('TaxEntryNewPage', () => {
  it('adds an entry by hand with one Idempotency-Key and opens it', async () => {
    serveOverview();
    const sent: { body: unknown; key: string | null }[] = [];
    server.use(
      http.post(`${API}/tax-saver/years/2026/entries`, async ({ request }) => {
        sent.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        return HttpResponse.json(envelope(makeEntryDetail()), { status: 201 });
      }),
      http.get(`${API}/tax-saver/entries/${ENTRY_ID}`, () =>
        HttpResponse.json(envelope(makeEntryDetail())),
      ),
    );
    const user = userEvent.setup();
    const { router, container } = renderRoute(
      '/tax-saver/years/2026/entries/new?category=health_insurance_self_family',
      { user: signedIn() },
    );
    await findPageHeading('Add a Tax Saver entry');
    await screen.findByLabelText('Category');
    expectLimitsShown();
    expect(screen.getByLabelText('Category')).toHaveValue('health_insurance_self_family');
    // Never a PAN or Aadhaar field.
    expect(screen.queryByLabelText(/PAN|Aadhaar/)).not.toBeInTheDocument();
    await expectNoAxeViolations(container);

    await user.type(screen.getByLabelText('Description'), 'Family floater premium');
    await user.type(screen.getByLabelText(/^Amount/), '30000');
    await user.type(screen.getByLabelText('Date'), '2026-07-10');
    await user.type(screen.getByLabelText(/^Reference/), '4821');
    await user.click(screen.getByRole('button', { name: 'Add entry' }));

    await findPageHeading('Family floater premium');
    expect(router.state.location.pathname).toBe(`/tax-saver/entries/${ENTRY_ID}`);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.key).toMatch(/^web-/);
    expect(sent[0]?.body).toEqual({
      category: 'health_insurance_self_family',
      description: 'Family floater premium',
      amount: '30000.00',
      date: '2026-07-10',
      reference_last4: '4821',
    });
  });

  it('says why a PAN, Aadhaar or full reference is refused, beside the field', async () => {
    serveOverview();
    server.use(
      http.post(`${API}/tax-saver/years/2026/entries`, () =>
        HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [
              { field: 'body.notes', code: 'contains_secret', message: 'Never store a PAN.' },
              {
                field: 'body.description',
                code: 'contains_secret',
                message: 'Never store a PAN.',
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/tax-saver/years/2026/entries/new?category=donations', { user: signedIn() });
    await screen.findByLabelText('Category');
    await user.type(screen.getByLabelText('Description'), 'Donation ABCDE1234F');
    await user.type(screen.getByLabelText(/^Amount/), '1000');
    await user.type(screen.getByLabelText('Date'), '2026-08-01');
    await user.click(screen.getByRole('radio', { name: '100 % eligible' }));
    await user.type(screen.getByLabelText(/^Notes/), 'PAN ABCDE1234F');
    await user.click(screen.getByRole('button', { name: 'Add entry' }));

    const message =
      'Remove the PAN, Aadhaar, card, account or policy number. Montra never stores them.';
    expect(await screen.findAllByText(message)).toHaveLength(2);
    expect(screen.getByLabelText(/^Notes/)).toHaveAccessibleDescription(
      expect.stringContaining(message),
    );
  });

  it('maps masked_only to the reference field, and checks it before sending', async () => {
    serveOverview();
    let posts = 0;
    server.use(
      http.post(`${API}/tax-saver/years/2026/entries`, () => {
        posts += 1;
        return HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [
              {
                field: 'body.reference_last4',
                code: 'masked_only',
                message: 'Keep only the last 4.',
              },
            ],
          }),
          { status: 422 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute('/tax-saver/years/2026/entries/new?category=investments_and_insurance', {
      user: signedIn(),
    });
    await screen.findByLabelText('Category');
    await user.type(screen.getByLabelText('Description'), 'LIC premium');
    await user.type(screen.getByLabelText(/^Amount/), '12000');
    await user.type(screen.getByLabelText('Date'), '2026-09-01');
    await user.type(screen.getByLabelText(/^Reference/), '12-4');
    await user.click(screen.getByRole('button', { name: 'Add entry' }));
    const masked =
      'Keep only the last 4 letters or digits of the reference, never the full number.';
    expect(await screen.findByText(masked)).toBeVisible();
    expect(posts).toBe(0);

    await user.clear(screen.getByLabelText(/^Reference/));
    await user.type(screen.getByLabelText(/^Reference/), 'AB12');
    await user.click(screen.getByRole('button', { name: 'Add entry' }));
    await vi.waitFor(() => {
      expect(posts).toBe(1);
    });
    expect(await screen.findByText(masked)).toBeVisible();
  });

  it('adds an entry from a transaction: amount and description default from it', async () => {
    serveOverview();
    const premium = makeTransaction({
      id: TX_GROCERIES,
      amount: money('18500.00'),
      merchant: { id: '99999999-9999-4999-8999-999999999902', name: 'Star Health' },
      description: 'Health premium',
      local_date: '2026-08-12',
    });
    const searched: URLSearchParams[] = [];
    const sent: unknown[] = [];
    server.use(
      http.get(`${API}/transactions`, ({ request }) => {
        searched.push(new URL(request.url).searchParams);
        return HttpResponse.json(envelope([premium]));
      }),
      http.get(`${API}/transactions/${TX_GROCERIES}`, () => HttpResponse.json(envelope(premium))),
      http.post(`${API}/tax-saver/years/2026/entries`, async ({ request }) => {
        sent.push(await request.json());
        return HttpResponse.json(
          envelope(makeEntryDetail({ source: 'transaction', transaction_id: TX_GROCERIES })),
          { status: 201 },
        );
      }),
      http.get(`${API}/tax-saver/entries/${ENTRY_ID}`, () =>
        HttpResponse.json(envelope(makeEntryDetail())),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/tax-saver/years/2026/entries/new?category=health_insurance_self_family', {
      user: signedIn(),
    });
    await user.click(await screen.findByRole('radio', { name: 'From a transaction' }));
    expect(screen.queryByLabelText('Date')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Choose a transaction' }));
    const dialog = await screen.findByRole('dialog', { name: 'Choose a transaction' });
    await user.click(await within(dialog).findByRole('radio', { name: /Star Health/ }));
    await user.click(within(dialog).getByRole('button', { name: 'Use this transaction' }));
    await vi.waitFor(() => {
      expect(screen.getByLabelText(/^Amount/)).toHaveValue('18500.00');
    });
    expect(screen.getByLabelText(/^Description/)).toHaveValue('Star Health');
    const query = searched[0];
    expect(query?.get('currency')).toBe('INR');
    expect(query?.get('direction')).toBe('outflow');
    expect(query?.get('from')).toBe('2026-04-01');
    expect(query?.get('to')).toBe('2027-03-31');

    await user.click(screen.getByRole('button', { name: 'Add entry' }));
    await findPageHeading('Family floater premium');
    expect(sent).toEqual([
      {
        category: 'health_insurance_self_family',
        amount: '18500.00',
        description: 'Star Health',
        transaction_id: TX_GROCERIES,
      },
    ]);
  });

  it('reloads the year when it was locked elsewhere, and says so', async () => {
    const state = serveOverview();
    server.use(
      http.post(`${API}/tax-saver/years/2026/entries`, () => {
        state.overview = makeOverview({ locked: true, locked_at: '2026-11-01T10:00:00Z' });
        return HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ code: 'tax_year_locked', message: 'This financial year is locked.' }],
          }),
          { status: 422 },
        );
      }),
    );
    const user = userEvent.setup();
    renderRoute('/tax-saver/years/2026/entries/new?category=donations', { user: signedIn() });
    await screen.findByLabelText('Category');
    await user.type(screen.getByLabelText('Description'), 'PM relief fund');
    await user.type(screen.getByLabelText(/^Amount/), '5000');
    await user.type(screen.getByLabelText('Date'), '2026-07-10');
    await user.click(screen.getByRole('radio', { name: '100 % eligible' }));
    await user.click(screen.getByRole('button', { name: 'Add entry' }));
    expect(await screen.findByText('This year is locked')).toBeVisible();
    expectLimitsShown();
  });

  it('shows no form in a locked year', async () => {
    serveOverview(makeOverview({ locked: true, locked_at: '2026-11-01T10:00:00Z' }));
    renderRoute('/tax-saver/years/2026/entries/new', { user: signedIn() });
    expect(await screen.findByText('This year is locked')).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Add entry' })).not.toBeInTheDocument();
  });
});

describe('TaxCategoryPage', () => {
  it('lists the section’s entries with their proofs and removes one after confirming', async () => {
    const state = serveOverview();
    const removed: unknown[] = [];
    let entries = [makeEntry()];
    server.use(
      http.get(`${API}/tax-saver/years/2026/entries`, ({ request }) => {
        expect(new URL(request.url).searchParams.get('category')).toBe(
          'health_insurance_self_family',
        );
        return HttpResponse.json(
          envelope({ entries, limits: makeLimits(), locked: state.overview.locked }),
        );
      }),
      http.post(`${API}/tax-saver/entries/${ENTRY_ID}/remove`, async ({ request }) => {
        removed.push(await request.json());
        entries = [];
        return HttpResponse.json(envelope(makeEntryDetail({ removed: true, version: 2 })));
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(
      '/tax-saver/years/2026/categories/health_insurance_self_family',
      { user: signedIn() },
    );
    await findPageHeading('Health insurance: you and family');
    const link = await screen.findByRole('link', { name: 'Family floater premium' });
    expect(link).toHaveAttribute('href', `/tax-saver/entries/${ENTRY_ID}`);
    expectLimitsShown();
    expect(screen.getByRole('button', { name: 'Open premium-receipt.pdf' })).toBeVisible();
    expect(screen.getByText(/Ref. ending 4821/)).toBeVisible();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Remove Family floater premium' }));
    const dialog = await screen.findByRole('dialog', { name: 'Remove this entry?' });
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }));
    expect(await screen.findByText('No entries here')).toBeVisible();
    expect(removed).toEqual([{ version: 1 }]);
  });

  it('detaches a proof with the entry’s version', async () => {
    serveOverview();
    const detached: string[] = [];
    server.use(
      http.get(`${API}/tax-saver/years/2026/entries`, () =>
        HttpResponse.json(
          envelope({ entries: [makeEntry()], limits: makeLimits(), locked: false }),
        ),
      ),
      http.delete(`${API}/tax-saver/entries/${ENTRY_ID}/proofs/${PROOF_FILE}`, ({ request }) => {
        detached.push(new URL(request.url).searchParams.get('version') ?? '');
        return HttpResponse.json(envelope(makeEntryDetail({ proofs: [], version: 2 })));
      }),
    );
    const user = userEvent.setup();
    renderRoute('/tax-saver/years/2026/categories/health_insurance_self_family', {
      user: signedIn(),
    });
    await user.click(
      await screen.findByRole('button', { name: 'Remove premium-receipt.pdf from this entry' }),
    );
    await vi.waitFor(() => {
      expect(detached).toEqual(['1']);
    });
  });
});

describe('TaxCategoryPage states', () => {
  it('still shows the year’s limits when the year fails to load', async () => {
    serveOverview();
    server.use(
      http.get(`${API}/tax-saver/years/:year`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/tax-saver/years/2026/categories/donations', { user: signedIn() });
    expect(await screen.findByText('We couldn’t load this financial year')).toBeVisible();
    await vi.waitFor(() => {
      expectLimitsShown();
    });
  });

  it('answers not found for an unknown category, with the year’s limits', async () => {
    serveOverview();
    renderRoute('/tax-saver/years/2026/categories/section_80c', { user: signedIn() });
    expect(await screen.findByText('Not found', { selector: 'h2' })).toBeVisible();
    await vi.waitFor(() => {
      expectLimitsShown();
    });
  });
});

describe('TaxEntryEditPage', () => {
  it('reloads the entry after a 409 and tells the person', async () => {
    let current = makeEntryDetail();
    const sent: unknown[] = [];
    server.use(
      http.get(`${API}/tax-saver/entries/${ENTRY_ID}`, () => HttpResponse.json(envelope(current))),
      http.patch(`${API}/tax-saver/entries/${ENTRY_ID}`, async ({ request }) => {
        sent.push(await request.json());
        current = makeEntryDetail({ description: 'Changed elsewhere', version: 2 });
        return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute(`/tax-saver/entries/${ENTRY_ID}/edit`, {
      user: signedIn(),
    });
    await findPageHeading('Edit entry');
    const description = await screen.findByLabelText('Description');
    expectLimitsShown();
    await expectNoAxeViolations(container);
    await user.clear(description);
    await user.type(description, 'Family floater premium 2026');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    expect(
      (
        await screen.findAllByText(
          'This changed somewhere else, so we reloaded it. Check it and try again.',
        )
      )[0],
    ).toBeVisible();
    await vi.waitFor(() => {
      expect(screen.getByLabelText('Description')).toHaveValue('Changed elsewhere');
    });
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({ version: 1 });
  });

  it('shows no form for an entry in a locked year, with the limits', async () => {
    server.use(
      http.get(`${API}/tax-saver/entries/${ENTRY_ID}`, () =>
        HttpResponse.json(envelope(makeEntryDetail({ year_locked: true }))),
      ),
    );
    renderRoute(`/tax-saver/entries/${ENTRY_ID}/edit`, { user: signedIn() });
    expect(await screen.findByText('This entry can’t be changed')).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Save changes' })).not.toBeInTheDocument();
    expectLimitsShown();
  });
});

describe('TaxEntryPage', () => {
  it('shows the entry, the year’s limits and its proofs; a locked year keeps it read-only', async () => {
    server.use(
      http.get(`${API}/tax-saver/entries/${ENTRY_ID}`, () =>
        HttpResponse.json(envelope(makeEntryDetail({ year_locked: true }))),
      ),
    );
    const { container } = renderRoute(`/tax-saver/entries/${ENTRY_ID}`, { user: signedIn() });
    await findPageHeading('Family floater premium');
    expectLimitsShown();
    expect(screen.getByText('₹30,000.00')).toBeVisible();
    expect(screen.getByText('Locked')).toBeVisible();
    expect(screen.queryByRole('link', { name: 'Edit' })).not.toBeInTheDocument();
    // Proofs can still be attached in a locked year.
    expect(screen.getByRole('button', { name: 'Attach a proof' })).toBeVisible();
    await expectNoAxeViolations(container);
  });

  it('answers not found for an entry that is not yours', async () => {
    server.use(
      http.get(`${API}/tax-saver/entries/${ENTRY_ID}`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/tax-saver/entries/${ENTRY_ID}`, { user: signedIn() });
    expect(await screen.findByText('Not found', { selector: 'h2' })).toBeVisible();
  });
});
