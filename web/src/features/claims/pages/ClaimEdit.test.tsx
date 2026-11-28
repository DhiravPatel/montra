import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { components } from '@/shared/api/schema';
import { expectNoAxeViolations } from '@/tests/axe';
import { CLAIM_ID, makeClaim, makeClaimItem, PAYER_ID, TX_A, TX_B } from '@/tests/claimsFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { money } from '@/tests/financeFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

type Schemas = components['schemas'];

const user = () => makeUser({ onboarding_completed: true, base_currency: 'INR' });
const OTHER_PAYER = 'c1a1c1a1-0000-4000-8000-000000000099';

function expense(
  id: string,
  amount: string,
  currency: string,
  description: string,
): Schemas['ReimbursableExpenseDTO'] {
  return {
    transaction_id: id,
    local_date: '2026-10-05',
    amount: money(amount, currency),
    account_name: 'Card',
    payer_id: PAYER_ID,
    payer_name: 'Acme Corp',
    status: 'unclaimed',
    has_receipt: false,
    source: 'manual',
    marked_at: '2026-10-05T10:00:00Z',
    description,
  };
}

function payer(id: string, name: string): Schemas['ClaimPayerDTO'] {
  return {
    id,
    name,
    archived: false,
    open_claims: 0,
    unclaimed_count: 0,
    version: 1,
    created_at: '2026-10-01T00:00:00Z',
  };
}

/** A draft with no expenses yet (the payer can still change). */
const emptyDraft = (overrides: Partial<Schemas['ClaimDTO']> = {}) =>
  makeClaim({ item_count: 0, items: [], actions: ['edit', 'add_items', 'cancel'], ...overrides });

function serveClaim(claim: () => Schemas['ClaimDTO']) {
  server.use(
    http.get(`${API}/claims/${CLAIM_ID}`, () => HttpResponse.json(envelope(claim()))),
    http.get(`${API}/claims/payers`, () =>
      HttpResponse.json(
        envelope([payer(PAYER_ID, 'Acme Corp'), payer(OTHER_PAYER, 'Globex Clients')]),
      ),
    ),
  );
}

describe('Add expenses to a draft claim', () => {
  it('adds the chosen unclaimed expenses with the version shown and a rate per currency', async () => {
    const reads: URL[] = [];
    const posted: unknown[] = [];
    serveClaim(() => emptyDraft());
    server.use(
      http.get(`${API}/claims/reimbursables`, ({ request }) => {
        reads.push(new URL(request.url));
        return HttpResponse.json(
          envelope([
            expense(TX_A, '4000.00', 'INR', 'Hotel'),
            expense(TX_B, '50.00', 'USD', 'Software'),
          ]),
        );
      }),
      http.post(`${API}/claims/${CLAIM_ID}/items`, async ({ request }) => {
        posted.push(await request.json());
        return HttpResponse.json(
          envelope(makeClaim({ version: 2, items: [makeClaimItem({ description: 'Hotel' })] })),
        );
      }),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    await userEvent.click(screen.getByRole('button', { name: 'Add expenses' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add expenses to this claim' });
    expect(
      within(dialog).getByText('Reimbursable expenses for Acme Corp that are not in a claim yet.'),
    ).toBeInTheDocument();
    await within(dialog).findByRole('checkbox', { name: /^Hotel/ });
    expect(reads[0]?.searchParams.get('payer_id')).toBe(PAYER_ID);
    expect(reads[0]?.searchParams.get('status')).toBe('unclaimed');

    // Nothing chosen: nothing is sent.
    await userEvent.click(within(dialog).getByRole('button', { name: 'Add expenses' }));
    expect(within(dialog).getByRole('alert')).toHaveTextContent(
      'Choose at least one expense to add.',
    );
    expect(posted).toHaveLength(0);

    await userEvent.click(within(dialog).getByRole('button', { name: 'Select all' }));
    expect(within(dialog).getByText('2 selected')).toBeInTheDocument();
    const rate = within(dialog).getByRole('textbox', { name: /^Rate \(INR per 1 USD\)/ });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Add expenses' }));
    expect(rate).toHaveAccessibleDescription(/Enter a rate above zero for USD\./);
    expect(posted).toHaveLength(0);
    await expectNoAxeViolations();

    await userEvent.type(rate, '83.25');
    expect(within(dialog).getByText('4162.50 INR at 83.25 INR per 1 USD')).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole('button', { name: 'Add expenses' }));
    await waitFor(() => {
      expect(posted).toHaveLength(1);
    });
    expect(posted[0]).toEqual({
      version: 1,
      items: [{ transaction_id: TX_A }, { transaction_id: TX_B }],
      fx_rates: [{ currency: 'USD', rate: '83.25' }],
    });
    expect(await screen.findByText('Expenses added')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
  });

  it('says when the payer has nothing left to claim, and offers a retry on a failed load', async () => {
    let fail = true;
    serveClaim(() => emptyDraft());
    server.use(
      http.get(`${API}/claims/reimbursables`, () =>
        fail
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 })
          : HttpResponse.json(envelope([])),
      ),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    await userEvent.click(screen.getByRole('button', { name: 'Add expenses' }));
    const dialog = await screen.findByRole('dialog');
    expect(
      await within(dialog).findByText('We couldn’t load the reimbursable expenses'),
    ).toBeInTheDocument();
    fail = false;
    await userEvent.click(within(dialog).getByRole('button', { name: 'Try again' }));
    expect(
      await within(dialog).findByText('No unclaimed reimbursable expenses for this payer'),
    ).toBeInTheDocument();
  });

  it('is offered only while the claim is a draft', async () => {
    serveClaim(() =>
      makeClaim({ status: 'submitted', actions: ['edit', 'approve', 'cancel', 'export'] }),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    expect(screen.getByRole('button', { name: 'Edit details' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add expenses' })).not.toBeInTheDocument();
  });

  it('offers neither change on a cancelled claim', async () => {
    serveClaim(() => makeClaim({ status: 'cancelled', actions: ['export'] }));
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    expect(screen.queryByRole('button', { name: 'Edit details' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add expenses' })).not.toBeInTheDocument();
  });
});

describe('Edit claim details', () => {
  it('sends only what changed, with the version shown', async () => {
    const patches: unknown[] = [];
    let current = makeClaim({
      period_from: '2026-10-01',
      period_to: '2026-10-31',
      notes: 'Old note',
    });
    serveClaim(() => current);
    server.use(
      http.patch(`${API}/claims/${CLAIM_ID}`, async ({ request }) => {
        patches.push(await request.json());
        current = makeClaim({ title: 'Q3 client travel', period_to: '2026-11-15', version: 2 });
        return HttpResponse.json(envelope(current));
      }),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    await userEvent.click(screen.getByRole('button', { name: 'Edit details' }));
    const dialog = await screen.findByRole('dialog', { name: 'Edit claim details' });
    // A draft with expenses keeps its payer.
    const payerField = within(dialog).getByRole('textbox', { name: /^Payer/ });
    expect(payerField).toHaveValue('Acme Corp');
    expect(payerField).toHaveAttribute('readonly');
    expect(payerField).toHaveAccessibleDescription(
      'The payer changes only in a draft without expenses.',
    );
    await expectNoAxeViolations();

    const title = within(dialog).getByRole('textbox', { name: /^Title/ });
    await userEvent.clear(title);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    expect(title).toHaveAccessibleDescription(/Give the claim a title\./);

    await userEvent.type(title, 'Q3 client travel');
    const to = within(dialog).getByLabelText(/^Period to/);
    await userEvent.clear(to);
    await userEvent.type(to, '2026-09-30');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    expect(to).toHaveAccessibleDescription(/The period must end on or after the day it starts\./);
    expect(patches).toHaveLength(0);

    await userEvent.clear(to);
    await userEvent.type(to, '2026-11-15');
    await userEvent.clear(within(dialog).getByRole('textbox', { name: /^Notes/ }));
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(patches).toHaveLength(1);
    });
    expect(patches[0]).toEqual({
      version: 1,
      title: 'Q3 client travel',
      notes: '',
      period_from: '2026-10-01',
      period_to: '2026-11-15',
    });
    expect(await screen.findByText('Claim details saved')).toBeInTheDocument();
    expect(await findPageHeading('Q3 client travel')).toBeInTheDocument();
  });

  it('clears the period when both dates are emptied', async () => {
    const patches: unknown[] = [];
    serveClaim(() => makeClaim({ period_from: '2026-10-01', period_to: '2026-10-31' }));
    server.use(
      http.patch(`${API}/claims/${CLAIM_ID}`, async ({ request }) => {
        patches.push(await request.json());
        return HttpResponse.json(envelope(makeClaim({ version: 2 })));
      }),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    await userEvent.click(screen.getByRole('button', { name: 'Edit details' }));
    const dialog = await screen.findByRole('dialog');
    await userEvent.clear(within(dialog).getByLabelText(/^Period from/));
    await userEvent.clear(within(dialog).getByLabelText(/^Period to/));
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(patches).toEqual([{ version: 1, clear_period: true }]);
    });
  });

  it('changes the payer of an empty draft, and explains the payer-label limit', async () => {
    const patches: Record<string, unknown>[] = [];
    serveClaim(() => emptyDraft());
    server.use(
      http.patch(`${API}/claims/${CLAIM_ID}`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        patches.push(body);
        if (body.payer_name) {
          return HttpResponse.json(
            errorBody({
              code: 'DOMAIN_RULE_VIOLATION',
              details: [
                {
                  field: '',
                  code: 'record_limit_reached',
                  message: 'You can keep up to 200 of these.',
                  params: { resource: 'reimbursement_payers', limit: '200' },
                },
              ],
            }),
            { status: 422 },
          );
        }
        return HttpResponse.json(
          envelope(emptyDraft({ payer_id: OTHER_PAYER, payer_name: 'Globex Clients', version: 2 })),
        );
      }),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    await userEvent.click(screen.getByRole('button', { name: 'Edit details' }));
    const dialog = await screen.findByRole('dialog');
    const select = within(dialog).getByRole('combobox', { name: /^Payer/ });
    await within(dialog).findByRole('option', { name: 'Globex Clients' });
    await userEvent.selectOptions(select, '__new__');
    await userEvent.type(
      within(dialog).getByRole('textbox', { name: /^New payer name/ }),
      'Initech',
    );
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    expect(
      await within(dialog).findByText(
        'You can keep up to 200 payer labels, archived ones included. Choose an existing payer instead.',
      ),
    ).toBeInTheDocument();
    expect(patches[0]).toEqual({ version: 1, payer_name: 'Initech' });

    await userEvent.selectOptions(select, OTHER_PAYER);
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(patches).toHaveLength(2);
    });
    expect(patches[1]).toEqual({ version: 1, payer_id: OTHER_PAYER });
    expect(await screen.findByText('Claim details saved')).toBeInTheDocument();
  });

  it('reloads on 409 and shows the reloaded details before saving again', async () => {
    const patches: Record<string, unknown>[] = [];
    let current = makeClaim();
    serveClaim(() => current);
    server.use(
      http.patch(`${API}/claims/${CLAIM_ID}`, async ({ request }) => {
        const body = (await request.json()) as Record<string, unknown>;
        patches.push(body);
        if (body.version === 1) {
          // Someone renamed it elsewhere first.
          current = makeClaim({ title: 'Renamed elsewhere', notes: 'Added elsewhere', version: 2 });
          return HttpResponse.json(errorBody({ code: 'VERSION_CONFLICT' }), { status: 409 });
        }
        current = makeClaim({ title: 'Final title', notes: 'Added elsewhere', version: 3 });
        return HttpResponse.json(envelope(current));
      }),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    await userEvent.click(screen.getByRole('button', { name: 'Edit details' }));
    const dialog = await screen.findByRole('dialog');
    const title = within(dialog).getByRole('textbox', { name: /^Title/ });
    await userEvent.clear(title);
    await userEvent.type(title, 'My title');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    expect(await within(dialog).findByText(/changed somewhere else/i)).toBeInTheDocument();
    // The reloaded claim replaces the form.
    await waitFor(() => {
      expect(title).toHaveValue('Renamed elsewhere');
    });
    expect(within(dialog).getByRole('textbox', { name: /^Notes/ })).toHaveValue('Added elsewhere');
    await userEvent.clear(title);
    await userEvent.type(title, 'Final title');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(patches).toHaveLength(2);
    });
    expect(patches[1]).toEqual({ version: 2, title: 'Final title' });
    expect(await findPageHeading('Final title')).toBeInTheDocument();
  });
});
