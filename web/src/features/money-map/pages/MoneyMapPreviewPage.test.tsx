import { screen, within } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { MoneyMapDocument } from '@/features/money-map/types';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import {
  CONTACT_ID,
  makeMaskedPreview,
  makeMoneyMapContact,
  makeMoneyMapDocument,
  makeMoneyMapHome,
} from '@/tests/moneyMapFixtures';
import { server } from '@/tests/msw/server';
import { findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

const PREVIEW = `/money-map/contacts/${CONTACT_ID}/preview`;
const MASKED_NOTE =
  'Some text looked like a full account or card number, a password or an ID, so it is masked (••••) here and in every copy. To change it, rename the record in Montra or edit the entry.';
const SECTION_NOTE = 'Some text in this section is masked.';

function servePreview(doc: MoneyMapDocument) {
  server.use(
    http.get(`${API}/money-map`, () =>
      HttpResponse.json(envelope(makeMoneyMapHome({ contacts: [makeMoneyMapContact()] }))),
    ),
    http.get(`${API}/money-map/contacts/:id/preview`, ({ params }) => {
      expect(params.id).toBe(CONTACT_ID);
      return HttpResponse.json(envelope(doc));
    }),
  );
}

describe('MoneyMapPreviewPage', () => {
  it('tells the owner which text is masked, on the copy and on its section', async () => {
    servePreview(makeMaskedPreview());
    const { container } = renderRoute(PREVIEW, { user: signedIn() });
    await findPageHeading('Preview as Ravi Kumar');
    expect(await screen.findByText('SBI ••••8901')).toBeVisible();
    expect(screen.getByText('Some text is masked')).toBeVisible();
    expect(screen.getByText(MASKED_NOTE)).toBeVisible();
    expect(
      within(screen.getByRole('region', { name: 'Accounts' })).getByText(SECTION_NOTE),
    ).toBeVisible();
    expect(
      within(screen.getByRole('region', { name: 'A letter' })).queryByText(SECTION_NOTE),
    ).not.toBeInTheDocument();
    expect(document.body).not.toHaveTextContent('30012345678901');
    await expectNoAxeViolations(container);
  });

  it('shows no note when nothing is masked', async () => {
    servePreview(makeMoneyMapDocument({ kind: 'preview' }));
    renderRoute(PREVIEW, { user: signedIn() });
    await findPageHeading('Preview as Ravi Kumar');
    expect(await screen.findByText('LIC')).toBeVisible();
    expect(screen.getByText(/^Preview as of .*2026$/)).toBeVisible();
    expect(screen.queryByText('Some text is masked')).not.toBeInTheDocument();
    expect(screen.queryByText(SECTION_NOTE)).not.toBeInTheDocument();
  });

  it('shows a permission state when the preview is refused', async () => {
    server.use(
      http.get(`${API}/money-map`, () => HttpResponse.json(envelope(makeMoneyMapHome()))),
      http.get(`${API}/money-map/contacts/:id/preview`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
    );
    renderRoute(PREVIEW, { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'You don’t have access to this', level: 2 }),
    ).toBeVisible();
    expect(screen.queryByRole('article')).not.toBeInTheDocument();
  });
});
