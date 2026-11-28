import { http, HttpResponse } from 'msw';
import type { PolicyListStatus } from '@/features/insurance/api';
import type {
  Claim,
  InsuranceSummary,
  Overview,
  Policy,
  PolicyDetail,
  PremiumCandidate,
  PremiumDue,
  PremiumPayment,
} from '@/features/insurance/types';
import { money } from './financeFixtures';
import { API, envelope } from './fixtures';
import { server } from './msw/server';

export const POLICY_ID = '33333333-3333-4333-8333-333333333333';
export const PAYMENT_ID = '44444444-4444-4444-8444-444444444444';
export const TX_ID = '55555555-5555-4555-8555-555555555555';
export const CLAIM_ID = '88888888-8888-4888-8888-888888888888';
export const INCOME_TX_ID = '99999999-9999-4999-8999-999999999999';

export function makePolicy(overrides: Partial<Policy> = {}): Policy {
  return {
    id: POLICY_ID,
    kind: 'health',
    label: 'Family floater',
    insurer_label: 'Care Health',
    ref_last4: '4321',
    currency: 'INR',
    covered_people: ['Me', 'Asha'],
    nominees: ['Asha'],
    status: 'in_grace',
    term_ended: false,
    term: {
      term_no: 1,
      start_on: '2025-11-10',
      end_on: '2026-11-09',
      cover: money('500000.00'),
      premium: money('18000.00'),
      frequency: 'yearly',
      first_due_on: '2026-11-10',
      grace_days: 30,
      current: true,
    },
    next_due_on: '2026-11-10',
    days_to_next_due: -8,
    grace_ends_on: '2026-12-10',
    days_to_end: 356,
    premium_per_year: money('18000.00'),
    version: 3,
    created_at: '2025-11-10T00:00:00Z',
    ...overrides,
  };
}

export function makeDue(overrides: Partial<PremiumDue> = {}): PremiumDue {
  return {
    due_on: '2026-11-10',
    amount: money('18000.00'),
    state: 'in_grace',
    grace_ends_on: '2026-12-10',
    days_left: -8,
    ...overrides,
  };
}

export function makeDetail(overrides: Partial<PolicyDetail> = {}): PolicyDetail {
  return {
    policy: makePolicy(),
    agent_label: 'Ravi (agent)',
    agent_phone: '+91 98765 43210',
    schedule: [makeDue()],
    payments: [],
    terms: [makePolicy().term],
    claims: [],
    documents: [],
    renewal_defaults: { start_on: '2026-11-10', end_on: '2027-11-09' },
    actions: {
      edit: true,
      edit_terms: true,
      pay_premium: true,
      reinstate: false,
      renew: true,
      end: true,
      reopen: false,
      add_claim: true,
      delete: true,
    },
    disclaimer: 'Montra records what you enter.',
    ...overrides,
  };
}

export function makeOverview(overrides: Partial<Overview> = {}): Overview {
  return {
    today: '2026-11-18',
    counts: { active: 1, in_grace: 1, lapsed: 0, ended: 0 },
    cover: [
      {
        currency: 'INR',
        life: {
          total: money('10000000.00'),
          parts: [
            {
              policy_id: '66666666-6666-4666-8666-666666666666',
              label: 'Term plan',
              kind: 'term_life',
              status: 'active',
              cover: money('10000000.00'),
            },
          ],
          target: money('20000000.00'),
          target_state: 'below',
          shortfall: money('10000000.00'),
        },
        health: {
          total: money('500000.00'),
          parts: [
            {
              policy_id: POLICY_ID,
              label: 'Family floater',
              kind: 'health',
              status: 'in_grace',
              cover: money('500000.00'),
            },
          ],
          target: money('500000.00'),
          target_state: 'met',
        },
        life_formula:
          'Life cover on record = Σ cover of term life and savings-linked life policies.',
        health_formula: 'Health cover on record = Σ cover of health policies.',
      },
      {
        currency: 'USD',
        life: { total: money('250000.00', 'USD'), parts: [], target_state: 'none' },
        health: { total: money('0.00', 'USD'), parts: [], target_state: 'none' },
        life_formula:
          'Life cover on record = Σ cover of term life and savings-linked life policies.',
        health_formula: 'Health cover on record = Σ cover of health policies.',
      },
    ],
    premiums_per_year: [
      {
        currency: 'INR',
        total: money('30000.00'),
        parts: [
          {
            policy_id: '66666666-6666-4666-8666-666666666666',
            label: 'Term plan',
            kind: 'term_life',
            premium: money('1000.00'),
            frequency: 'monthly',
            times_per_year: 12,
            per_year: money('12000.00'),
          },
          {
            policy_id: POLICY_ID,
            label: 'Family floater',
            kind: 'health',
            premium: money('18000.00'),
            frequency: 'yearly',
            times_per_year: 1,
            per_year: money('18000.00'),
          },
        ],
        single_premiums: 0,
        formula: 'Premiums per year = Σ (premium × premiums per year).',
      },
    ],
    upcoming: [
      {
        policy_id: POLICY_ID,
        label: 'Family floater',
        insurer_label: 'Care Health',
        kind: 'health',
        due_on: '2026-11-10',
        amount: money('18000.00'),
        state: 'in_grace',
        days_left: -8,
        grace_ends_on: '2026-12-10',
      },
    ],
    ending_soon: [],
    disclaimer: 'Montra records what you enter.',
    ...overrides,
  };
}

export function makeCandidate(overrides: Partial<PremiumCandidate> = {}): PremiumCandidate {
  return {
    transaction_id: TX_ID,
    local_date: '2026-11-12',
    amount: money('18000.00'),
    description: 'Premium',
    account_id: '77777777-7777-4777-8777-777777777777',
    account_name: 'Savings',
    exact_amount: true,
    days_from_due: 2,
    ...overrides,
  };
}

export function makePayment(overrides: Partial<PremiumPayment> = {}): PremiumPayment {
  return {
    id: PAYMENT_ID,
    term_no: 1,
    due_on: '2026-11-10',
    paid_on: '2026-11-12',
    amount: money('18000.00'),
    source: 'linked',
    counts: true,
    removed: false,
    transaction: {
      id: TX_ID,
      account_id: '77777777-7777-4777-8777-777777777777',
      amount: money('18000.00'),
      local_date: '2026-11-12',
      status: 'posted',
      deleted: false,
    },
    tax_saver: { year: 2026, category: 'health_insurance_self_family' },
    created_at: '2026-11-12T00:00:00Z',
    ...overrides,
  };
}

export function makeClaim(overrides: Partial<Claim> = {}): Claim {
  return {
    id: CLAIM_ID,
    policy_id: POLICY_ID,
    claim_date: '2026-11-01',
    what_for: 'Knee surgery',
    claimed: money('120000.00'),
    status: 'filed',
    documents: [],
    version: 1,
    created_at: '2026-11-01T00:00:00Z',
    ...overrides,
  };
}

export function makeInsuranceSummary(overrides: Partial<InsuranceSummary> = {}): InsuranceSummary {
  return {
    counts: { active: 1, in_grace: 1, lapsed: 0, ended: 0 },
    has_policies: true,
    more: 0,
    upcoming: makeOverview().upcoming,
    ...overrides,
  };
}

/** What the insurance pages sent, for assertions (tests only). */
export interface InsuranceCalls {
  created: { body: unknown; key: string | null }[];
  patched: unknown[];
  paid: { body: unknown; key: string | null }[];
  renewed: unknown[];
  reinstated: unknown[];
  claims: unknown[];
  targets: unknown[];
  settings: unknown[];
  deleted: string[];
  listed: string[];
  ended: unknown[];
  reopened: unknown[];
  removedPayments: string[];
  claimPatches: unknown[];
  claimDeletes: string[];
  renewKeys: (string | null)[];
}

/**
 * Serves the Insurance reads and writes from fixtures: the overview, the
 * policies list, one policy (`detail`) and its candidates; writes answer the
 * detail returned by `after` (defaults to `detail`).
 */
export function serveInsurance({
  overview = makeOverview(),
  policies = [makePolicy()],
  policiesByStatus = {},
  detail = makeDetail(),
  after = {},
}: {
  overview?: Overview;
  policies?: Policy[];
  /** The list answered for one status filter (defaults to `policies`). */
  policiesByStatus?: Partial<Record<PolicyListStatus, Policy[]>>;
  detail?: PolicyDetail;
  after?: {
    pay?: PolicyDetail;
    renew?: PolicyDetail;
    reinstate?: PolicyDetail;
    claim?: PolicyDetail;
    end?: PolicyDetail;
    reopen?: PolicyDetail;
    removePayment?: PolicyDetail;
    claimPatch?: PolicyDetail;
    claimDelete?: PolicyDetail;
  };
} = {}): InsuranceCalls {
  const calls: InsuranceCalls = {
    created: [],
    patched: [],
    paid: [],
    renewed: [],
    reinstated: [],
    claims: [],
    targets: [],
    settings: [],
    deleted: [],
    listed: [],
    ended: [],
    reopened: [],
    removedPayments: [],
    claimPatches: [],
    claimDeletes: [],
    renewKeys: [],
  };
  let current = detail;
  server.use(
    http.get(`${API}/insurance/overview`, () => HttpResponse.json(envelope(overview))),
    http.get(`${API}/insurance/policies`, ({ request }) => {
      const status = (new URL(request.url).searchParams.get('status') ??
        'open') as PolicyListStatus;
      calls.listed.push(status);
      return HttpResponse.json(envelope(policiesByStatus[status] ?? policies));
    }),
    http.get(`${API}/insurance/policies/:id`, () => HttpResponse.json(envelope(current))),
    http.get(`${API}/insurance/policies/:id/premium-candidates`, () =>
      HttpResponse.json(envelope([makeCandidate()])),
    ),
    http.get(`${API}/insurance/summary`, () => HttpResponse.json(envelope(makeInsuranceSummary()))),
    http.get(`${API}/insurance/settings`, () =>
      HttpResponse.json(
        envelope({
          remind_premium_due: true,
          remind_in_grace: true,
          remind_policy_ends: true,
          version: 0,
        }),
      ),
    ),
    http.put(`${API}/insurance/settings`, async ({ request }) => {
      const body = (await request.json()) as Record<string, unknown>;
      calls.settings.push(body);
      return HttpResponse.json(envelope({ ...body, version: 1 }));
    }),
    http.put(`${API}/insurance/cover-targets`, async ({ request }) => {
      calls.targets.push(await request.json());
      return HttpResponse.json(envelope(overview));
    }),
    http.post(`${API}/insurance/policies`, async ({ request }) => {
      calls.created.push({
        body: await request.json(),
        key: request.headers.get('Idempotency-Key'),
      });
      return HttpResponse.json(envelope(detail), { status: 201 });
    }),
    http.patch(`${API}/insurance/policies/:id`, async ({ request }) => {
      calls.patched.push(await request.json());
      return HttpResponse.json(envelope(current));
    }),
    http.post(`${API}/insurance/policies/:id/premiums`, async ({ request }) => {
      calls.paid.push({ body: await request.json(), key: request.headers.get('Idempotency-Key') });
      current = after.pay ?? current;
      return HttpResponse.json(envelope(current), { status: 201 });
    }),
    http.delete(`${API}/insurance/policies/:id/premiums/:paymentId`, ({ params }) => {
      calls.removedPayments.push(String(params.paymentId));
      current = after.removePayment ?? current;
      return HttpResponse.json(envelope(current));
    }),
    http.post(`${API}/insurance/policies/:id/end`, async ({ request }) => {
      calls.ended.push(await request.json());
      current = after.end ?? current;
      return HttpResponse.json(envelope(current));
    }),
    http.post(`${API}/insurance/policies/:id/reopen`, async ({ request }) => {
      calls.reopened.push(await request.json());
      current = after.reopen ?? current;
      return HttpResponse.json(envelope(current));
    }),
    http.patch(`${API}/insurance/claims/:claimId`, async ({ request }) => {
      calls.claimPatches.push(await request.json());
      current = after.claimPatch ?? current;
      return HttpResponse.json(envelope(current));
    }),
    http.delete(`${API}/insurance/claims/:claimId`, ({ request }) => {
      calls.claimDeletes.push(new URL(request.url).searchParams.get('version') ?? '');
      current = after.claimDelete ?? current;
      return HttpResponse.json(envelope(current));
    }),
    http.post(`${API}/insurance/policies/:id/renew`, async ({ request }) => {
      calls.renewKeys.push(request.headers.get('Idempotency-Key'));
      calls.renewed.push(await request.json());
      current = after.renew ?? current;
      return HttpResponse.json(envelope(current), { status: 201 });
    }),
    http.post(`${API}/insurance/policies/:id/reinstate`, async ({ request }) => {
      calls.reinstated.push(await request.json());
      current = after.reinstate ?? current;
      return HttpResponse.json(envelope(current));
    }),
    http.post(`${API}/insurance/policies/:id/claims`, async ({ request }) => {
      calls.claims.push(await request.json());
      current = after.claim ?? current;
      return HttpResponse.json(envelope(current), { status: 201 });
    }),
    http.delete(`${API}/insurance/policies/:id`, ({ request }) => {
      calls.deleted.push(new URL(request.url).searchParams.get('version') ?? '');
      return HttpResponse.json(envelope({}));
    }),
  );
  return calls;
}
