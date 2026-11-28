import { http, HttpResponse } from 'msw';
import type {
  TaxCategoryRow,
  TaxDocument,
  TaxEntry,
  TaxEntryDetail,
  TaxLimitsInfo,
  TaxSaverSettings,
  TaxSaverSummary,
  TaxSource,
  TaxYearOverview,
  TaxYears,
} from '@/features/tax-saver/types';
import { money } from './financeFixtures';
import { API, envelope } from './fixtures';
import { server } from './msw/server';

/** Tax Saver fixtures shaped like the contract (tests only). */

export const YEAR = 2026;
export const ENTRY_ID = 'd4d4d4d4-0000-4000-8000-000000000001';
export const LOAN_SOURCE = 'd4d4d4d4-0000-4000-8000-0000000000a1';
export const NPS_SOURCE = 'd4d4d4d4-0000-4000-8000-0000000000a2';
export const PROOF_FILE = 'd4d4d4d4-0000-4000-8000-0000000000f1';
export const DOCUMENT_ID = 'd4d4d4d4-0000-4000-8000-0000000000d1';

export function makeLimits(overrides: Partial<TaxLimitsInfo> = {}): TaxLimitsInfo {
  return {
    fy: '2026-27',
    start_year: YEAR,
    from: '2026-04-01',
    to: '2027-03-31',
    act: 'income_tax_act_2025',
    act_label: 'Income-tax Act, 2025',
    table_status: 'pending_review',
    pending_review: true,
    review_note: 'verify before release: section references and every limit',
    source: 'Carried over from FY 2025-26.',
    disclaimer_code: 'limits_as_recorded_old_regime_check_professional',
    disclaimer:
      'Limits for FY 2026-27 as recorded by Montra. These deductions apply only under the old tax regime. Check with a tax professional.',
    ...overrides,
  };
}

export function makeRow(overrides: Partial<TaxCategoryRow> = {}): TaxCategoryRow {
  return {
    category: 'investments_and_insurance',
    section_label: 'Income-tax Act, 2025 — section reference pending review',
    former_section: '80C',
    note: 'PPF, ELSS, life insurance premiums, tuition fees, home-loan principal and similar, together.',
    limit: money('150000.00'),
    senior_variant: false,
    entered: money('60000.00'),
    pulled: money('0.00'),
    included: money('45000.00'),
    total: money('105000.00'),
    counted: money('105000.00'),
    excess: money('0.00'),
    remaining: money('45000.00'),
    entry_count: 2,
    explanation: {
      formula:
        'total = entered + pulled + included; counted = min(total, limit); excess = total − counted; remaining = max(limit − total, 0)',
      inputs: [
        { name: 'entered', value: '60000.00' },
        { name: 'pulled', value: '0.00' },
        { name: 'included', value: '45000.00' },
        { name: 'limit', value: '150000.00' },
      ],
      result: '105000.00',
      rounding: 'none (exact paise)',
    },
    ...overrides,
  };
}

export function makeSource(overrides: Partial<TaxSource> = {}): TaxSource {
  return {
    kind: 'loan',
    id: LOAN_SOURCE,
    label: 'HDFC home loan',
    detail: 'home',
    currency: 'INR',
    status: 'pending',
    counted: false,
    version: 0,
    lines: [
      { part: 'principal_paid', category: 'home_loan_principal', amount: money('45000.00') },
      {
        part: 'interest_paid',
        category: 'home_loan_interest_self_occupied',
        amount: money('120000.00'),
      },
    ],
    ...overrides,
  };
}

export function makeOverview(overrides: Partial<TaxYearOverview> = {}): TaxYearOverview {
  return {
    limits: makeLimits(),
    categories: [
      makeRow(),
      makeRow({
        category: 'home_loan_principal',
        former_section: '80C',
        note: 'Counted inside the investments and insurance limit.',
        limit: undefined,
        remaining: undefined,
        within: 'investments_and_insurance',
        entered: money('0.00'),
        pulled: money('45000.00'),
        included: money('0.00'),
        total: money('45000.00'),
        counted: money('45000.00'),
        entry_count: 0,
      }),
      makeRow({
        category: 'health_insurance_self_family',
        former_section: '80D',
        note: '50,000 when you are a senior citizen.',
        limit: money('25000.00'),
        entered: money('30000.00'),
        included: money('0.00'),
        total: money('30000.00'),
        counted: money('25000.00'),
        excess: money('5000.00'),
        remaining: money('0.00'),
        entry_count: 1,
      }),
      makeRow({
        category: 'rent_paid',
        former_section: 'HRA',
        note: 'Rent paid and receipts only. Montra does not compute an HRA exemption.',
        limit: undefined,
        remaining: undefined,
        entered: money('0.00'),
        included: money('0.00'),
        total: money('0.00'),
        counted: money('0.00'),
        entry_count: 0,
      }),
    ],
    sources: [makeSource()],
    pending_sources: 1,
    locked: false,
    pulled_from: 'live',
    version: 0,
    current: true,
    self_senior: false,
    parents_senior: false,
    loans_connected: true,
    investments_connected: false,
    entry_count: 3,
    max_entries: 2000,
    warnings: ['table_pending_review', 'pending_sources', 'investments_not_connected'],
    ...overrides,
  };
}

export function makeYears(overrides: Partial<TaxYears> = {}): TaxYears {
  return {
    current_start_year: YEAR,
    years: [
      { limits: makeLimits(), current: true, locked: false, entry_count: 3 },
      {
        limits: makeLimits({
          fy: '2025-26',
          start_year: 2025,
          from: '2025-04-01',
          to: '2026-03-31',
          act: 'income_tax_act_1961',
          act_label: 'Income-tax Act, 1961',
        }),
        current: false,
        locked: false,
        entry_count: 0,
      },
    ],
    ...overrides,
  };
}

export function makeEntry(overrides: Partial<TaxEntry> = {}): TaxEntry {
  return {
    id: ENTRY_ID,
    category: 'health_insurance_self_family',
    description: 'Family floater premium',
    amount: money('30000.00'),
    date: '2026-07-10',
    fy: '2026-27',
    start_year: YEAR,
    source: 'manual',
    removed: false,
    proofs: [
      {
        file_id: PROOF_FILE,
        name: 'premium-receipt.pdf',
        content_type: 'application/pdf',
        size_bytes: 20480,
        status: 'ready',
        attached_at: '2026-07-11T09:00:00Z',
      },
    ],
    reference_last4: '4821',
    version: 1,
    created_at: '2026-07-11T09:00:00Z',
    updated_at: '2026-07-11T09:00:00Z',
    ...overrides,
  };
}

export function makeEntryDetail(overrides: Partial<TaxEntryDetail> = {}): TaxEntryDetail {
  return { ...makeEntry(), limits: makeLimits(), year_locked: false, ...overrides };
}

export function makeDocument(overrides: Partial<TaxDocument> = {}): TaxDocument {
  return {
    id: DOCUMENT_ID,
    kind: 'rent_receipts',
    fy: '2026-27',
    start_year: YEAR,
    receipt_count: 12,
    has_csv: false,
    pdf_size_bytes: 40960,
    expired: false,
    created_at: '2026-11-04T10:00:00Z',
    expires_at: '2026-11-11T10:00:00Z',
    ...overrides,
  };
}

export function makeSettings(overrides: Partial<TaxSaverSettings> = {}): TaxSaverSettings {
  return { version: 0, reminders_enabled: true, widget_pinned: false, ...overrides };
}

export function makeTaxSummary(overrides: Partial<TaxSaverSummary> = {}): TaxSaverSummary {
  const overview = makeOverview();
  return {
    show: true,
    in_season: true,
    pinned: false,
    supported: true,
    limits: makeLimits(),
    categories: overview.categories,
    pending_sources: 1,
    entry_count: 3,
    locked: false,
    ...overrides,
  };
}

/**
 * The overview page's reads: years, the year (as `state.overview` says now,
 * so a write can change what the next read answers), settings. Tests add
 * their own handlers on top.
 */
export function serveOverview(overview: TaxYearOverview = makeOverview()) {
  const state = { overview };
  server.use(
    http.get(`${API}/tax-saver/years`, () => HttpResponse.json(envelope(makeYears()))),
    http.get(`${API}/tax-saver/years/:year`, () => HttpResponse.json(envelope(state.overview))),
    http.get(`${API}/tax-saver/settings`, () => HttpResponse.json(envelope(makeSettings()))),
  );
  return state;
}
