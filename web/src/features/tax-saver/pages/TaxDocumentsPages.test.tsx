import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import { DOCUMENT_ID, makeDocument, makeLimits } from '@/tests/taxSaverFixtures';

const signedIn = () => makeUser({ onboarding_completed: true });

function serveDocuments(documents = [makeDocument()]) {
  const state = { documents };
  server.use(
    http.get(`${API}/tax-saver/years/2026/documents`, () =>
      HttpResponse.json(envelope({ documents: state.documents, limits: makeLimits() })),
    ),
  );
  return state;
}

function expectLimitsShown() {
  const limits = screen.getByRole('region', { name: 'Limits for FY 2026-27' });
  expect(within(limits).getByText('Pending review')).toBeVisible();
  expect(within(limits).getByText('FY 2026-27')).toBeVisible();
  expect(within(limits).getByText(/^Limits for FY 2026-27 as recorded by Montra\./)).toBeVisible();
}

describe('TaxRentReceiptsPage', () => {
  it('makes rent receipts without ever asking for a PAN', async () => {
    const state = serveDocuments([]);
    const sent: { body: unknown; key: string | null }[] = [];
    server.use(
      http.post(`${API}/tax-saver/years/2026/rent-receipts`, async ({ request }) => {
        sent.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
        const document = makeDocument({ receipt_count: 4 });
        state.documents = [document];
        return HttpResponse.json(envelope(document), { status: 201 });
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/tax-saver/years/2026/rent-receipts', {
      user: signedIn(),
    });
    await findPageHeading('Rent receipts');
    await screen.findByLabelText('Tenant’s name');
    expectLimitsShown();
    expect(screen.queryByLabelText(/PAN/)).not.toBeInTheDocument();
    expect(screen.getByText('The landlord’s PAN line is left blank')).toBeVisible();
    expect(screen.getByText('No rent receipts for this year yet.')).toBeVisible();
    await expectNoAxeViolations(container);

    await user.type(screen.getByLabelText('Tenant’s name'), 'Asha Rao');
    await user.type(screen.getByLabelText('Landlord’s name'), 'R. Mehta');
    await user.type(screen.getByLabelText(/^Property address/), 'Flat 4B, Indiranagar');
    await user.type(screen.getByLabelText(/^Monthly rent/), '25000');
    await user.selectOptions(screen.getByLabelText('From month'), '2026-04');
    await user.selectOptions(screen.getByLabelText('To month'), '2027-03');
    await user.click(screen.getByRole('radio', { name: 'Quarter' }));
    await user.click(screen.getByRole('button', { name: 'Make receipts' }));

    expect(await screen.findAllByText('4 rent receipts are ready')).not.toHaveLength(0);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.key).toMatch(/^web-/);
    expect(sent[0]?.body).toEqual({
      tenant_name: 'Asha Rao',
      landlord_name: 'R. Mehta',
      property_label: 'Flat 4B, Indiranagar',
      monthly_rent: '25000.00',
      from_month: '2026-04',
      to_month: '2027-03',
      frequency: 'quarterly',
    });
    expect(await screen.findByText(/^Rent receipts, made/)).toBeVisible();
  });

  it('maps contains_secret to the field it belongs to', async () => {
    serveDocuments([]);
    server.use(
      http.post(`${API}/tax-saver/years/2026/rent-receipts`, () =>
        HttpResponse.json(
          errorBody({
            code: 'VALIDATION_ERROR',
            details: [
              {
                field: 'body.landlord_name',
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
    renderRoute('/tax-saver/years/2026/rent-receipts', { user: signedIn() });
    await user.type(await screen.findByLabelText('Tenant’s name'), 'Asha Rao');
    await user.type(screen.getByLabelText('Landlord’s name'), 'R. Mehta ABCDE1234F');
    await user.type(screen.getByLabelText(/^Property address/), 'Flat 4B');
    await user.type(screen.getByLabelText(/^Monthly rent/), '25000');
    await user.click(screen.getByRole('button', { name: 'Make receipts' }));
    await vi.waitFor(() => {
      expect(screen.getByLabelText('Landlord’s name')).toHaveAccessibleDescription(
        expect.stringContaining('Remove the PAN, Aadhaar, card, account or policy number.'),
      );
    });
  });
});

describe('TaxProofPackPage', () => {
  it('exports a proof pack and downloads it through a fresh link', async () => {
    const state = serveDocuments([]);
    const accessed: unknown[] = [];
    const downloads: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      downloads.push(`${this.download} ${this.href}`);
    });
    server.use(
      http.post(`${API}/tax-saver/years/2026/proof-pack`, async ({ request }) => {
        expect(await request.json()).toEqual({ include_proofs: false });
        const pack = makeDocument({ kind: 'proof_pack', has_csv: true, receipt_count: 0 });
        state.documents = [pack];
        return HttpResponse.json(envelope(pack), { status: 201 });
      }),
      http.post(`${API}/tax-saver/documents/${DOCUMENT_ID}/access`, async ({ request }) => {
        accessed.push(await request.json());
        return HttpResponse.json(
          envelope({
            url: 'http://localhost:8080/api/v1/files/x/content?sig=1',
            filename: 'proof-pack-2026-27.pdf',
            content_type: 'application/pdf',
            expires_at: '2026-11-04T10:05:00Z',
            variant: 'original',
          }),
        );
      }),
    );
    const user = userEvent.setup();
    const { container } = renderRoute('/tax-saver/years/2026/proof-pack', { user: signedIn() });
    await findPageHeading('Proof pack');
    await screen.findByText('No documents for this year yet.');
    expectLimitsShown();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('checkbox', { name: /Include the proof files/ }));
    await user.click(screen.getByRole('button', { name: 'Export proof pack' }));
    expect(await screen.findAllByText('Your proof pack is ready')).not.toHaveLength(0);
    const list = await screen.findByText(/^Proof pack, made/);
    const item = list.closest('li')!;
    await user.click(within(item).getByRole('button', { name: /^Download PDF/ }));
    await vi.waitFor(() => {
      expect(downloads).toEqual([
        'proof-pack-2026-27.pdf http://localhost:8080/api/v1/files/x/content?sig=1',
      ]);
    });
    expect(accessed).toEqual([{ file: 'pdf' }]);
  });

  it('says when there is nothing to export', async () => {
    serveDocuments([]);
    server.use(
      http.post(`${API}/tax-saver/years/2026/proof-pack`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ code: 'tax_year_empty', message: 'Add an entry.' }],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/tax-saver/years/2026/proof-pack', { user: signedIn() });
    await user.click(await screen.findByRole('button', { name: 'Export proof pack' }));
    expect(
      await screen.findByText(
        'Add an entry or confirm a pulled amount before exporting a proof pack.',
      ),
    ).toBeVisible();
  });
});
