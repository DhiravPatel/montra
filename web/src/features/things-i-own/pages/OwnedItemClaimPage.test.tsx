import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';
import {
  INVOICE_FILE,
  makeOwnedDetail,
  makePack,
  OWNED_PHONE,
  PACK_ID,
} from '@/tests/thingsIOwnFixtures';

const ITEM_URL = `${API}/owned-items/${OWNED_PHONE}`;
const SIGNED_URL = 'https://files.example.test/signed/claim-pack.pdf?sig=short-lived';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function itemWithInvoice() {
  return makeOwnedDetail({
    documents: [
      {
        file_id: INVOICE_FILE,
        kind: 'invoice',
        filename: 'invoice.pdf',
        content_type: 'application/pdf',
        status: 'ready',
        created_at: '2026-11-10T06:00:00Z',
      },
    ],
  });
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe('OwnedItemClaimPage', () => {
  it('sends only the ticked parts and gives a link only when downloading', async () => {
    const bodies: unknown[] = [];
    const access: string[] = [];
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(itemWithInvoice()))),
      http.post(`${ITEM_URL}/claim-packs`, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(envelope(makePack({ parts: ['invoice', 'issue_description'] })), {
          status: 201,
        });
      }),
      http.post(`${ITEM_URL}/claim-packs/:packId/access`, ({ params }) => {
        access.push(String(params.packId));
        return HttpResponse.json(
          envelope({
            url: SIGNED_URL,
            filename: 'claim-pack.pdf',
            content_type: 'application/pdf',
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
    const { container } = renderRoute(`/things-i-own/items/${OWNED_PHONE}/claim`, {
      user: signedIn(),
    });
    await findPageHeading('Warranty claim');
    expect(
      screen.getByText(
        'Always included: item name, model, purchase date, seller and warranty dates.',
      ),
    ).toBeInTheDocument();
    // Parts with something in them start ticked; the rest do not.
    expect(screen.getByRole('checkbox', { name: /Invoice/ })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: /Serial number/ })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: /Photos/ })).not.toBeChecked();
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('checkbox', { name: /Serial number/ }));
    await user.click(screen.getByRole('checkbox', { name: /Description of the issue/ }));
    await user.click(screen.getByRole('button', { name: 'Create claim pack' }));
    expect(await screen.findByText('Describe the issue, or untick it.')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Describe the issue'), 'Screen flickers since Monday');
    await user.click(screen.getByRole('button', { name: 'Create claim pack' }));

    const ready = await screen.findByRole('region', { name: 'Claim pack ready' });
    expect(bodies).toEqual([
      {
        parts: ['invoice', 'issue_description'],
        issue_description: 'Screen flickers since Monday',
      },
    ]);
    // No link until the person asks for the file.
    expect(access).toHaveLength(0);
    expect(container.querySelector(`a[href^="https://"]`)).toBeNull();
    expect(within(ready).getByText(/There is no public link/)).toBeInTheDocument();

    await user.click(within(ready).getByRole('button', { name: 'Download' }));
    await vi.waitFor(() => {
      expect(clicked).toEqual([SIGNED_URL]);
    });
    expect(access).toEqual([PACK_ID]);
    // The short-lived link is not kept on the page.
    expect(container.querySelector(`a[href="${SIGNED_URL}"]`)).toBeNull();

    // Share falls back to a download when the browser cannot share files.
    await user.click(within(ready).getByRole('button', { name: 'Share' }));
    await vi.waitFor(() => {
      expect(clicked).toHaveLength(2);
    });
    expect(access).toEqual([PACK_ID, PACK_ID]);
  });

  it('explains a ticked part that has nothing in it', async () => {
    server.use(
      http.get(ITEM_URL, () => HttpResponse.json(envelope(itemWithInvoice()))),
      http.post(`${ITEM_URL}/claim-packs`, () =>
        HttpResponse.json(
          errorBody({
            code: 'DOMAIN_RULE_VIOLATION',
            details: [{ code: 'claim_part_empty', message: 'Empty.', params: { part: 'photos' } }],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/things-i-own/items/${OWNED_PHONE}/claim`, { user: signedIn() });
    await findPageHeading('Warranty claim');
    await user.click(screen.getByRole('checkbox', { name: /Photos/ }));
    await user.click(screen.getByRole('button', { name: 'Create claim pack' }));
    expect(
      await screen.findByText(
        'There is nothing to include for “Photos”. Untick it or add it to the item first.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Claim pack ready' })).not.toBeInTheDocument();
  });
});
