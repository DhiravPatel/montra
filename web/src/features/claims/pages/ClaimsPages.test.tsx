import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  CLAIM_ID,
  ITEM_B,
  makeClaim,
  makeClaimSettings,
  makeClaimSummaryRow,
  makeClaimsSummary,
  makeClaimTotals,
  PACK_ID,
} from '@/tests/claimsFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { money } from '@/tests/financeFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { previewConversion } from '../preview';

const user = () => makeUser({ onboarding_completed: true });

function claimsBackend() {
  server.use(
    http.get(`${API}/claims/summary`, () => HttpResponse.json(envelope(makeClaimsSummary()))),
    http.get(`${API}/claims/settings`, () => HttpResponse.json(envelope(makeClaimSettings()))),
    http.get(`${API}/claims`, ({ request }) => {
      const view = new URL(request.url).searchParams.get('view');
      const rows = view === 'open' ? [makeClaimSummaryRow()] : [];
      return HttpResponse.json({ ...envelope(rows), meta: { request_id: 'r', next_cursor: null } });
    }),
  );
}

describe('Claims list', () => {
  it('shows what employers owe, the open claims and the empty tabs', async () => {
    claimsBackend();
    renderRoute('/claims', { user: user() });
    await findPageHeading('Reimbursement claims');
    const owed = await screen.findByRole('region', { name: 'Owed by employers' });
    expect(await within(owed).findByText(/Acme Corp · INR/)).toBeInTheDocument();
    expect(within(owed).getByText('Recorded, not guaranteed.')).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: 'Q3 travel' })).toHaveAttribute(
      'href',
      `/claims/${CLAIM_ID}`,
    );
    await userEvent.click(screen.getByRole('radio', { name: 'Paid' }));
    expect(await screen.findByText('No paid claims yet')).toBeInTheDocument();
    await expectNoAxeViolations();
  });

  it('explains a failed load', async () => {
    claimsBackend();
    server.use(
      http.get(`${API}/claims`, () =>
        HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR' }), { status: 500 }),
      ),
    );
    renderRoute('/claims', { user: user() });
    expect(await screen.findByText('We couldn’t load your claims')).toBeInTheDocument();
  });
});

describe('Claim detail', () => {
  it('shows a draft with its actions and removes an expense', async () => {
    let removed = '';
    server.use(
      http.get(`${API}/claims/${CLAIM_ID}`, () => HttpResponse.json(envelope(makeClaim()))),
      http.delete(`${API}/claims/${CLAIM_ID}/items/:item`, ({ params }) => {
        removed = String(params.item);
        return HttpResponse.json(
          envelope(makeClaim({ items: [makeClaim().items[0]!], version: 2 })),
        );
      }),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    expect(screen.getByRole('button', { name: 'Submit' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Export claim pack' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Record a payment' })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Remove Client dinner' }));
    expect(removed).toBe(ITEM_B);
    await expectNoAxeViolations();
  });

  it('shows outstanding as approved minus paid and the packs without a public link', async () => {
    server.use(
      http.get(`${API}/claims/${CLAIM_ID}`, () =>
        HttpResponse.json(
          envelope(
            makeClaim({
              status: 'approved',
              actions: ['edit', 'record_payment', 'close', 'export'],
              totals: makeClaimTotals({
                approved: money('6000.00'),
                paid: money('5000.00'),
                outstanding: money('1000.00'),
                rejected: money('500.00'),
              }),
              packs: [
                {
                  id: PACK_ID,
                  parts: ['categories', 'csv'],
                  has_csv: true,
                  expires_at: '2030-01-01T00:00:00Z',
                  expired: false,
                  created_at: '2026-11-02T10:00:00Z',
                },
              ],
            }),
          ),
        ),
      ),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    await findPageHeading('Q3 travel');
    const totals = screen.getByRole('region', { name: 'Totals' });
    expect(
      within(totals).getByText('Still owed = approved − paid. Rejected expenses never count.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Record a payment' })).toBeInTheDocument();
    const packs = screen.getByRole('region', { name: 'Claim packs' });
    expect(within(packs).getByRole('button', { name: 'Download CSV' })).toBeInTheDocument();
    expect(within(packs).queryByRole('link')).not.toBeInTheDocument();
  });

  it('answers not found for a claim that is not yours', async () => {
    server.use(
      http.get(`${API}/claims/${CLAIM_ID}`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/claims/${CLAIM_ID}`, { user: user() });
    expect(await screen.findByText('Claim not found')).toBeInTheDocument();
  });
});

describe('previewConversion', () => {
  it('rounds the converted preview to the claim currency', () => {
    expect(previewConversion('12.35', '83.255', 2)).toBe('1028.20');
    expect(previewConversion('10', 'x', 2)).toBeNull();
  });
});
