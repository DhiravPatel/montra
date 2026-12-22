import type { AnalyticsBatch } from '@/shared/analytics/productAnalytics';
import { http, HttpResponse } from 'msw';
import type { components } from '@/shared/api/schema';
import { API, envelope, errorBody, testCurrencies } from '../fixtures';
import { currentSession, testBackend } from './backend';

const unauthenticated = () =>
  HttpResponse.json(
    errorBody({ code: 'UNAUTHENTICATED', message: 'Authentication is required.' }),
    { status: 401 },
  );

type Schemas = components['schemas'];

/** Default handlers shaped like the contract; individual tests override with server.use(). */
export const handlers = [
  http.get(`${API}/auth/session`, () => {
    const user = testBackend.user;
    if (!user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        status: 'authenticated',
        user,
        session: currentSession(),
        csrf_token: 'csrf-from-session',
      }),
    );
  }),
  http.post(`${API}/auth/refresh`, () =>
    HttpResponse.json(
      errorBody({ code: 'UNAUTHENTICATED', message: 'Your session has expired. Sign in again.' }),
      {
        status: 401,
      },
    ),
  ),
  http.post(`${API}/auth/logout`, () => {
    testBackend.user = null;
    return HttpResponse.json(envelope({ ok: true }));
  }),
  http.post(`${API}/auth/logout-all`, () => {
    testBackend.user = null;
    return HttpResponse.json(envelope({ ok: true }));
  }),
  http.get(`${API}/currencies`, () => HttpResponse.json(envelope(testCurrencies))),
  http.get(`${API}/me/sessions`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.sessions));
  }),
  // Optional sign-in methods (AUTH-014): Google is off unless a test enables it.
  http.get(`${API}/auth/providers`, () =>
    HttpResponse.json(envelope({ google: testBackend.googleEnabled, passkeys: true })),
  ),
  http.get(`${API}/me/passkeys`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.passkeys));
  }),
  http.get(`${API}/me/identities`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.identities));
  }),

  // The shell's notification bell polls this on every signed-in page.
  http.get(`${API}/notifications/unread-count`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope({ unread: 0 }));
  }),

  // Finance reference data (reads only).
  http.get(`${API}/accounts`, ({ request }) => {
    if (!testBackend.user) return unauthenticated();
    const archived = new URL(request.url).searchParams.get('include_archived') === 'true';
    return HttpResponse.json(
      envelope(testBackend.accounts.filter((account) => archived || account.status === 'active')),
    );
  }),
  http.get(`${API}/categories`, ({ request }) => {
    if (!testBackend.user) return unauthenticated();
    const archived = new URL(request.url).searchParams.get('include_archived') === 'true';
    return HttpResponse.json(
      envelope(
        testBackend.categories.filter((category) => archived || category.status === 'active'),
      ),
    );
  }),
  http.get(`${API}/tags`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.tags));
  }),
  http.get(`${API}/merchants`, ({ request }) => {
    if (!testBackend.user) return unauthenticated();
    const q = (new URL(request.url).searchParams.get('q') ?? '').toLowerCase();
    return HttpResponse.json(
      envelope(testBackend.merchants.filter((merchant) => merchant.name.toLowerCase().includes(q))),
    );
  }),
  http.get(`${API}/payment-methods`, ({ request }) => {
    if (!testBackend.user) return unauthenticated();
    const archived = new URL(request.url).searchParams.get('include_archived') === 'true';
    return HttpResponse.json(
      envelope(testBackend.paymentMethods.filter((method) => archived || !method.archived_at)),
    );
  }),
  http.get(`${API}/me/preferences`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.preferences));
  }),
  // Product analytics: 204 whether or not counted, like the API.
  http.post(`${API}/analytics/events`, async ({ request }) => {
    if (!testBackend.user) return unauthenticated();
    testBackend.analyticsBatches.push((await request.json()) as AnalyticsBatch);
    return new HttpResponse(null, { status: 204 });
  }),
  http.get(`${API}/me/onboarding`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.onboarding));
  }),
  http.get(`${API}/dashboard/widgets`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.widgets));
  }),
  http.get(`${API}/dashboard/planning`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.planning));
  }),
  http.get(`${API}/analytics/accounts`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.accountTotals));
  }),

  // People and groups to share with (reads only).
  http.get(`${API}/saved-filters`, ({ request }) => {
    const scope = new URL(request.url).searchParams.get('scope');
    return HttpResponse.json(
      envelope(testBackend.savedFilters.filter((item) => !scope || item.scope === scope)),
    );
  }),
  http.get(`${API}/connections`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.people));
  }),
  http.get(`${API}/groups`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope(testBackend.groups));
  }),
  // Every transaction detail page asks which automation rules changed it (none by default).
  http.get(`${API}/automation/transactions/:id/history`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope([]));
  }),
  http.get(`${API}/groups/:id`, ({ params }) => {
    if (!testBackend.user) return unauthenticated();
    const group = testBackend.groupDetails[String(params.id)];
    if (!group) {
      return HttpResponse.json(errorBody({ code: 'NOT_FOUND', message: 'Not found.' }), {
        status: 404,
      });
    }
    return HttpResponse.json(envelope(group));
  }),
  // Kitty: no kitties (the group expense form, Accounts and the dashboard widget read these).
  http.get(`${API}/groups/:id/kitties`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope([]));
  }),
  // Saved splits: none yet (the group expense form reads these).
  http.get(`${API}/groups/:id/split-presets`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope([]));
  }),
  http.get(`${API}/kitties`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope([]));
  }),
  http.get(`${API}/kitties/held`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope([]));
  }),
  // Things I Own: nothing tracked, and no "Track warranty?" prompt (pickers and transaction pages).
  http.get(`${API}/owned-items`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope([]));
  }),
  http.get(`${API}/owned-items/track-prompt`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        show: false,
        reason: 'not_expense',
        threshold: { amount_minor: 500000, amount: '5000.00', currency: 'INR' },
        existing_items: [],
      }),
    );
  }),
  // My Price Book: nothing found on a receipt (the receipt page asks once it is reviewed).
  http.get(`${API}/price-book/receipts/:id/suggestions`, ({ params }) => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        receipt_id: String(params.id),
        receipt_date: '2026-11-10',
        currency: 'INR',
        found_count: 0,
        added_count: 0,
        lines: [],
      }),
    );
  }),
  // Year in Review: nothing to recap, so the dashboard shows no recap card.
  http.get(`${API}/year-in-review`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        today: '2026-11-04',
        timezone: 'Asia/Kolkata',
        has_data: false,
        years: [],
        financial_years: [],
        months: [],
        next_year_opens_on: '2026-12-01',
        in_season: false,
        dashboard_card: false,
        settings: {
          yearly_notification: true,
          monthly_notification: false,
          dashboard_pinned: false,
          version: 0,
        },
      }),
    );
  }),
  // Dashboard feature cards (every widget in the API's registry is visible by
  // default): nothing recorded yet, so each card shows its empty state.
  http.get(`${API}/think-twice/summary`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        ready_to_decide: 0,
        waiting: 0,
        possible_purchases: 0,
        kept_this_month: [],
      } satisfies Schemas['WishlistSummary']),
    );
  }),
  http.get(`${API}/cash-drawer`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(envelope([] satisfies Schemas['CashDrawerDTO'][]));
  }),
  http.get(`${API}/lend-borrow/summary`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        totals: [],
        waiting_for_me: 0,
        items_lent_out: 0,
        items_borrowed: 0,
        items_overdue: 0,
        label: 'Recorded, not guaranteed.',
      } satisfies Schemas['LendBorrowSummaryDTO']),
    );
  }),
  http.get(`${API}/gift-register/upcoming`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        events: [],
        count: 0,
        planned: [],
        through: '2026-12-04',
      } satisfies Schemas['GiftUpcoming']),
    );
  }),
  http.get(`${API}/owned-items/summary`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        active: 0,
        returnable: 0,
        in_repair: 0,
        lent: 0,
        coverage_ending: [],
        service_due: [],
      } satisfies Schemas['OwnershipSummary']),
    );
  }),
  http.get(`${API}/claims/summary`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        counts: { draft: 0, submitted: 0, approved: 0, paid: 0, closed: 0, cancelled: 0, open: 0 },
        owed: [],
        totals: [],
        unclaimed_count: 0,
        recorded_label: 'Recorded, not guaranteed.',
        recorded_label_code: 'recorded_not_guaranteed',
      } satisfies Schemas['ClaimsSummaryDTO']),
    );
  }),
  http.get(`${API}/loans/summary`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        active_count: 0,
        overdue_count: 0,
        due_soon_count: 0,
        outstanding: [],
        monthly_emi: [],
        debt_free: [],
      } satisfies Schemas['LoansSummary']),
    );
  }),
  http.get(`${API}/net-worth`, () => {
    if (!testBackend.user) return unauthenticated();
    const current = { date: '2026-11-04', live: true, currencies: [] };
    return HttpResponse.json(
      envelope({
        from: '2026-10-06',
        to: '2026-11-04',
        points: [current],
        current,
        rule_code: 'no_double_counting',
        rule: 'Each rupee is counted once.',
        recorded_label_code: 'recorded_not_guaranteed',
        recorded_label: 'Recorded, not guaranteed.',
      } satisfies Schemas['NetWorthTimeline']),
    );
  }),
  http.get(`${API}/cards/summary`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        count: 0,
        totals: [],
        overdue: 0,
        due_soon: 0,
        to_record: 0,
        needs_setup: 0,
      } satisfies Schemas['CardsSummary']),
    );
  }),
  // Tax Saver: out of season, so the dashboard shows no Tax Saver card.
  http.get(`${API}/tax-saver/summary`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        show: false,
        in_season: false,
        pinned: false,
        supported: true,
        categories: [],
        pending_sources: 0,
        entry_count: 0,
        locked: false,
      } satisfies Schemas['TaxSaverSummary']),
    );
  }),
  // Quick Add: no favourites and no suggestions, so the row renders nothing.
  http.get(`${API}/quick-add/favourites`, () => {
    if (!testBackend.user) return unauthenticated();
    return HttpResponse.json(
      envelope({
        pins_version: 1,
        max_pins: 8,
        favourites: [],
        suggestions: [],
      } satisfies Schemas['QuickAddFavourites']),
    );
  }),
  // Cash Drawer: no envelopes (the transaction form reads a cash account's board).
  http.get(`${API}/cash-drawer/accounts/:id/envelopes`, ({ params }) => {
    if (!testBackend.user) return unauthenticated();
    const account = testBackend.accounts.find((item) => item.id === String(params.id));
    const balance = account?.balance ?? { amount: '0.00', amount_minor: 0, currency: 'INR' };
    return HttpResponse.json(
      envelope({
        account_id: String(params.id),
        currency: balance.currency,
        balance,
        unassigned: balance,
        envelopes: [],
      }),
    );
  }),
];
