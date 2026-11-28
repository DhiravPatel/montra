import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { SNAPSHOT_ID, makeMaskedPreview, makeMoneyMapDocument } from '@/tests/moneyMapFixtures';
import { server } from '@/tests/msw/server';
import { createTestQueryClient, findPageHeading, renderRoute } from '@/tests/render';

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

describe('MoneyMapSnapshotPage', () => {
  it('shows the read-only copy with its date, sections and the disclaimer', async () => {
    let opened = 0;
    server.use(
      http.get(`${API}/money-map/snapshots/:id`, ({ params }) => {
        expect(params.id).toBe(SNAPSHOT_ID);
        opened += 1;
        return HttpResponse.json(envelope(makeMoneyMapDocument()));
      }),
    );
    const { container } = renderRoute(`/money-map/trusted/snapshots/${SNAPSHOT_ID}`, {
      user: signedIn(),
    });
    await findPageHeading('Asha Rao’s Money Map');
    expect(screen.getByText(/^Snapshot as of .*2026$/)).toBeVisible();
    expect(screen.getByRole('heading', { name: 'Insurance' })).toBeVisible();
    expect(screen.getByText('LIC')).toBeVisible();
    expect(screen.getByText('The papers are in the blue file.')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Download PDF' })).toBeVisible();
    expect(
      screen.getAllByText(
        'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
      ).length,
    ).toBeGreaterThan(0);
    expect(opened).toBe(1);
    await expectNoAxeViolations(container);
  });

  it('shows a holding copied from Investments with its value and date', async () => {
    server.use(
      http.get(`${API}/money-map/snapshots/:id`, () =>
        HttpResponse.json(
          envelope(
            makeMoneyMapDocument({
              sections: [
                {
                  key: 'investments',
                  masked: false,
                  items: [
                    {
                      source_type: 'holding',
                      fields: {},
                      record: {
                        kind: 'holding',
                        id: '00000000-0000-4000-8000-0000000000a2',
                        available: true,
                        name: 'Index fund',
                        detail: 'Kuvera',
                        holding_type: 'mutual_fund',
                        amount: { amount: '12500.00', amount_minor: 1250000, currency: 'INR' },
                        value_basis: 'recorded',
                        value_as_of: '2026-07-01',
                        value_stale: true,
                        status: 'active',
                      },
                    },
                  ],
                },
              ],
            }),
          ),
        ),
      ),
    );
    renderRoute(`/money-map/trusted/snapshots/${SNAPSHOT_ID}`, { user: signedIn() });
    await findPageHeading('Asha Rao’s Money Map');
    expect(screen.getByRole('heading', { name: 'Investments' })).toBeVisible();
    expect(screen.getByText('Index fund')).toBeVisible();
    const line = screen.getByText(/^Mutual fund · Kuvera · /);
    expect(line).toBeVisible();
    expect(line.textContent).toMatch(/12,500.* as of .*2026 · value older than 90 days$/);
  });

  it('says the copy is not available once access is withdrawn', async () => {
    server.use(
      http.get(`${API}/money-map/snapshots/:id`, () =>
        HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
      ),
    );
    renderRoute(`/money-map/trusted/snapshots/${SNAPSHOT_ID}`, { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'This copy is not available' }),
    ).toBeVisible();
  });

  it('shows masked text as it is, without the owner’s note', async () => {
    server.use(
      http.get(`${API}/money-map/snapshots/:id`, () =>
        HttpResponse.json(envelope(makeMaskedPreview({ kind: 'release' }))),
      ),
    );
    renderRoute(`/money-map/trusted/snapshots/${SNAPSHOT_ID}`, { user: signedIn() });
    expect(await screen.findByText('SBI ••••8901')).toBeVisible();
    expect(screen.queryByText('Some text is masked')).not.toBeInTheDocument();
    expect(screen.queryByText('Some text in this section is masked.')).not.toBeInTheDocument();
  });

  it('shows a permission state when the copy is refused', async () => {
    server.use(
      http.get(`${API}/money-map/snapshots/:id`, () =>
        HttpResponse.json(errorBody({ code: 'FORBIDDEN' }), { status: 403 }),
      ),
    );
    renderRoute(`/money-map/trusted/snapshots/${SNAPSHOT_ID}`, { user: signedIn() });
    expect(
      await screen.findByRole('heading', { name: 'You don’t have access to this', level: 2 }),
    ).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Download PDF' })).not.toBeInTheDocument();
  });

  describe('the watermarked PDF', () => {
    afterEach(() => {
      vi.restoreAllMocks();
    });

    it('downloads it through the signed-in client as a file, never a public link', async () => {
      const requests: string[] = [];
      server.use(
        http.get(`${API}/money-map/snapshots/:id`, () =>
          HttpResponse.json(envelope(makeMoneyMapDocument())),
        ),
        http.get(`${API}/money-map/snapshots/:id/pdf`, ({ request }) => {
          requests.push(request.url);
          return new HttpResponse('%PDF-1.7', {
            headers: { 'Content-Type': 'application/pdf' },
          });
        }),
      );
      const created: Blob[] = [];
      Object.assign(URL, {
        createObjectURL: vi.fn((blob: Blob) => {
          created.push(blob);
          return 'blob:money-map';
        }),
        revokeObjectURL: vi.fn(),
      });
      const saved: { href: string; download: string }[] = [];
      vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
        this: HTMLAnchorElement,
      ) {
        saved.push({ href: this.href, download: this.download });
      });
      const events = userEvent.setup();
      renderRoute(`/money-map/trusted/snapshots/${SNAPSHOT_ID}`, { user: signedIn() });
      await events.click(await screen.findByRole('button', { name: 'Download PDF' }));
      expect(await screen.findByText('PDF downloaded')).toBeVisible();
      expect(requests).toHaveLength(1);
      expect(requests[0]).toContain(`/money-map/snapshots/${SNAPSHOT_ID}/pdf`);
      expect(created).toHaveLength(1);
      expect(created[0]?.type).toBe('application/pdf');
      expect(saved).toHaveLength(1);
      expect(saved[0]?.href).toBe('blob:money-map');
      expect(saved[0]?.download).toMatch(/^money-map-\d{4}-\d{2}-\d{2}\.pdf$/);
    });

    it('says why the PDF could not be downloaded', async () => {
      server.use(
        http.get(`${API}/money-map/snapshots/:id`, () =>
          HttpResponse.json(envelope(makeMoneyMapDocument())),
        ),
        http.get(`${API}/money-map/snapshots/:id/pdf`, () =>
          HttpResponse.json(errorBody({ code: 'NOT_FOUND' }), { status: 404 }),
        ),
      );
      const events = userEvent.setup();
      renderRoute(`/money-map/trusted/snapshots/${SNAPSHOT_ID}`, { user: signedIn() });
      await events.click(await screen.findByRole('button', { name: 'Download PDF' }));
      expect(await screen.findByText('It was not found. It may have been removed.')).toBeVisible();
      expect(screen.queryByText('PDF downloaded')).not.toBeInTheDocument();
    });
  });

  it('shows the copy in Hindi with the Hindi disclaimer', async () => {
    server.use(
      http.get(`${API}/money-map/snapshots/:id`, () =>
        HttpResponse.json(envelope(makeMoneyMapDocument())),
      ),
    );
    const { AppProviders } = await import('@/app/providers/AppProviders');
    const { routes } = await import('@/app/router/routes');
    const { createMemoryRouter, RouterProvider } = await import('react-router');
    const { render } = await import('@testing-library/react');
    const { testBackend } = await import('@/tests/msw/backend');
    const { CSRF_COOKIE } = await import('@/shared/api/csrf');
    testBackend.user = signedIn();
    document.cookie = `${CSRF_COOKIE}=csrf-cookie-token; path=/`;
    const router = createMemoryRouter(routes, {
      initialEntries: [`/money-map/trusted/snapshots/${SNAPSHOT_ID}`],
    });
    render(
      <AppProviders queryClient={createTestQueryClient()} language="hi">
        <RouterProvider router={router} />
      </AppProviders>,
    );
    expect(await screen.findByText(/तक की कॉपी$/)).toBeVisible();
    const disclaimer =
      'यह वसीयत या कानूनी नॉमिनेशन नहीं है। अपने बैंक और बीमा कंपनी के पास भी नॉमिनेशन अपडेट करें।';
    // On the page and at the end of the copy, never the server's English text.
    expect(screen.getAllByText(disclaimer)).toHaveLength(2);
    expect(
      screen.queryByText(
        'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
      ),
    ).not.toBeInTheDocument();
  });
});
