import type {
  Loan,
  LoanComparison,
  LoanDetail,
  LoanExplanation,
  LoanInstallment,
  LoanPlannerResult,
  LoanPlannerSetup,
  LoanPreview,
  LoanRow,
  LoanSchedule,
  LoansSummary,
} from '@/features/loans/types';
import { ACCOUNT_CARD, money } from './financeFixtures';

/** Loans & EMI Planner fixtures shaped like the contract (tests only). */

export const LOAN_ID = 'c1c1c1c1-0000-4000-8000-000000000001';
export const LOAN_ACCOUNT = 'c1c1c1c1-0000-4000-8000-0000000000a1';
export const TX_EMI = 'c1c1c1c1-0000-4000-8000-0000000000b1';

export function makeExplanation(overrides: Partial<LoanExplanation> = {}): LoanExplanation {
  return {
    figure: 'emi',
    formula: 'EMI = P·r·(1+r)ⁿ ÷ ((1+r)ⁿ − 1)',
    inputs: [
      { key: 'principal', symbol: 'P', value: '100000.00' },
      { key: 'monthly_rate', symbol: 'r', value: '0.0075' },
      { key: 'tenure', symbol: 'n', value: '12' },
    ],
    exact: '8745.148',
    result: '8745.15',
    rounding: 'up',
    ...overrides,
  };
}

export function makeRow(number: number, overrides: Partial<LoanRow> = {}): LoanRow {
  return {
    number,
    kind: number === 12 ? 'final' : 'installment',
    due_on: `2026-${String(Math.min(number, 12)).padStart(2, '0')}-05`,
    annual_rate: '9',
    opening: money('100000.00'),
    emi: money('8745.15'),
    installment: money('8745.15'),
    interest: money('750.00'),
    interest_exact: '750.000000',
    principal: money('7995.15'),
    prepayment: money('0.00'),
    capitalized: money('0.00'),
    charge: money('0.00'),
    closing: money('92004.85'),
    refs: [],
    ...overrides,
  };
}

export function makeInstallment(
  number: number,
  overrides: Partial<LoanInstallment> = {},
): LoanInstallment {
  return {
    ...makeRow(number),
    status: 'upcoming',
    paid_amount: money('0.00'),
    paid_before_tracking: false,
    links: [],
    ...overrides,
  };
}

const totals = {
  capitalized: money('0.00'),
  charges: money('0.00'),
  installments: money('104941.80'),
  interest: money('4941.80'),
  paid: money('104941.80'),
  prepaid: money('0.00'),
  principal: money('100000.00'),
  rounding_difference: money('-0.05'),
};

export function makePreview(overrides: Partial<LoanPreview> = {}): LoanPreview {
  return {
    currency: 'INR',
    emi: money('8745.15'),
    end_on: '2027-10-05',
    first_due_on: '2026-11-05',
    tenure_months: 12,
    past_due: 0,
    totals,
    rows: [makeRow(1), makeRow(2)],
    explanations: [
      makeExplanation(),
      makeExplanation({
        figure: 'total_interest',
        formula: 'Σ interest',
        inputs: [{ key: 'interest_rows', symbol: 'Iₖ', value: '12' }],
        exact: undefined,
        result: '4941.80',
        rounding: 'none',
      }),
    ],
    ...overrides,
  };
}

export function makeLoan(overrides: Partial<Loan> = {}): Loan {
  return {
    id: LOAN_ID,
    account_id: LOAN_ACCOUNT,
    account_name: 'HDFC loan account',
    lender_label: 'HDFC home loan',
    loan_type: 'home',
    method: 'formula',
    currency: 'INR',
    annual_rate: '9',
    emi: money('8745.15'),
    end_on: '2027-10-05',
    installments: 12,
    paid_installments: 1,
    overdue_installments: 0,
    outstanding: money('92004.85'),
    principal: money('100000.00'),
    total_interest: money('4941.80'),
    state: 'active',
    next_due: { number: 2, due_on: '2026-12-05', amount: money('8745.15'), status: 'upcoming' },
    created_at: '2026-11-01T08:00:00Z',
    updated_at: '2026-11-01T08:00:00Z',
    version: 3,
    ...overrides,
  };
}

export function makeLoanDetail(overrides: Partial<LoanDetail> = {}): LoanDetail {
  return {
    ...makeLoan(),
    first_emi: money('8745.15'),
    terms: {
      annual_rate: '9',
      emi_day: 5,
      first_due_on: '2026-11-05',
      lender_revision: 0,
      paid_through: 0,
      principal: money('100000.00'),
      schedule_version: 1,
      start_on: '2026-10-05',
      tenure_months: 12,
    },
    totals,
    account: {
      account_id: LOAN_ACCOUNT,
      account_name: 'HDFC loan account',
      account_owed: money('95000.00'),
      schedule_outstanding: money('92004.85'),
      difference: money('2995.15'),
      matches: false,
      adjust_target_balance: money('-92004.85'),
      loans_on_account: 1,
    },
    events: [],
    explanations: [
      makeExplanation(),
      makeExplanation({
        figure: 'outstanding',
        formula: 'closing of the last installment due on or before today',
        inputs: [{ key: 'last_due', symbol: 'k', value: '1' }],
        exact: undefined,
        result: '92004.85',
        rounding: 'none',
      }),
    ],
    unlinked_past: 1,
    warnings: ['unlinked_past_installments', 'account_differs'],
    ...overrides,
  };
}

export function makeSchedule(overrides: Partial<LoanSchedule> = {}): LoanSchedule {
  return {
    loan_id: LOAN_ID,
    currency: 'INR',
    method: 'formula',
    schedule_version: 1,
    version: 3,
    totals,
    explanations: [],
    rows: [
      makeInstallment(1, { status: 'overdue', due_on: '2026-11-05' }),
      makeInstallment(2, { due_on: '2026-12-05' }),
    ],
    ...overrides,
  };
}

export function makeComparison(overrides: Partial<LoanComparison> = {}): LoanComparison {
  return {
    currency: 'INR',
    from_installment: 4,
    before: {
      emi: money('8745.15'),
      end_on: '2027-10-05',
      installments: 12,
      remaining_interest: money('3100.00'),
      rows: [makeRow(1)],
      total_interest: money('4941.80'),
      total_paid: money('104941.80'),
    },
    after: {
      emi: money('8745.15'),
      end_on: '2027-07-05',
      installments: 9,
      remaining_interest: money('1900.00'),
      rows: [makeRow(1)],
      total_interest: money('3741.80'),
      total_paid: money('103741.80'),
    },
    interest_saved: money('1200.00'),
    months_saved: 3,
    emi_change: money('0.00'),
    explanations: [
      makeExplanation({
        figure: 'interest_saved',
        formula: 'before interest − after interest',
        inputs: [
          { key: 'before_interest', symbol: 'A', value: '4941.80' },
          { key: 'after_interest', symbol: 'B', value: '3741.80' },
        ],
        exact: undefined,
        result: '1200.00',
        rounding: 'none',
      }),
    ],
    ...overrides,
  };
}

export function makeSummary(overrides: Partial<LoansSummary> = {}): LoansSummary {
  return {
    active_count: 2,
    overdue_count: 1,
    due_soon_count: 0,
    outstanding: [money('92004.85'), money('1500.00', 'USD')],
    monthly_emi: [money('8745.15'), money('120.00', 'USD')],
    debt_free: [
      { currency: 'INR', end_on: '2027-10-05' },
      { currency: 'USD', end_on: '2027-03-01' },
    ],
    next_emi: {
      loan_id: LOAN_ID,
      lender_label: 'HDFC home loan',
      number: 2,
      due_on: '2026-12-05',
      amount: money('8745.15'),
      status: 'upcoming',
    },
    ...overrides,
  };
}

export function makePlannerSetup(overrides: Partial<LoanPlannerSetup> = {}): LoanPlannerSetup {
  return {
    currencies: ['INR'],
    debts: [
      {
        id: LOAN_ID,
        kind: 'loan',
        label: 'HDFC home loan',
        currency: 'INR',
        balance: money('92004.85'),
        annual_rate: '9',
        min_payment: money('8745.15'),
        needs_terms: false,
        source: 'loan',
      },
      {
        id: ACCOUNT_CARD,
        kind: 'card',
        label: 'HDFC Credit',
        currency: 'INR',
        balance: money('2000.00'),
        needs_terms: true,
        source: 'account',
      },
    ],
    preset: {
      saved: false,
      strategy: 'avalanche',
      custom_order: [],
      excluded: [],
      cards: [],
    },
    ...overrides,
  };
}

export function makePlannerResult(overrides: Partial<LoanPlannerResult> = {}): LoanPlannerResult {
  return {
    currency: 'INR',
    start_month: '2026-12',
    assumptions: ['rates_fixed', 'loan_minimum_is_current_emi'],
    excluded: [],
    explanations: [
      makeExplanation({
        figure: 'planner_total_interest',
        formula: 'Σ monthly interest',
        inputs: [{ key: 'monthly_interest_rows', symbol: 'Iₘ', value: '2' }],
        exact: undefined,
        result: '1250.00',
        rounding: 'none',
        estimate: 'planner_assumptions',
      }),
    ],
    comparison: [
      {
        strategy: 'avalanche',
        finished: true,
        debt_free_on: '2027-01',
        months: 2,
        monthly_budget: money('10745.15'),
        total_interest: money('1250.00'),
        total_paid: money('95254.85'),
        interest_saved: money('300.00'),
      },
      {
        strategy: 'minimum',
        finished: true,
        debt_free_on: '2027-10',
        months: 11,
        monthly_budget: money('0.00'),
        total_interest: money('1550.00'),
        total_paid: money('95554.85'),
      },
    ],
    plan: {
      strategy: 'avalanche',
      finished: true,
      diverging: false,
      debt_free_on: '2027-01',
      months: 2,
      monthly_budget: money('10745.15'),
      total_interest: money('1250.00'),
      total_paid: money('95254.85'),
      order: [ACCOUNT_CARD, LOAN_ID],
      debts: [
        {
          id: ACCOUNT_CARD,
          kind: 'card',
          label: 'HDFC Credit',
          annual_rate: '42',
          balance: money('2000.00'),
          interest: money('70.00'),
          min_payment: money('100.00'),
          payoff_month: 1,
          payoff_on: '2026-12',
        },
        {
          id: LOAN_ID,
          kind: 'loan',
          label: 'HDFC home loan',
          annual_rate: '9',
          balance: money('92004.85'),
          interest: money('1180.00'),
          min_payment: money('8745.15'),
          payoff_month: 2,
          payoff_on: '2027-01',
        },
      ],
      months_detail: [
        {
          n: 1,
          month: '2026-12',
          opening: money('94004.85'),
          payment: money('10745.15'),
          interest: money('760.00'),
          closing: money('84019.70'),
          balance_minor: [0, 8401970],
          payment_minor: [207000, 868515],
          interest_minor: [7000, 69000],
        },
        {
          n: 2,
          month: '2027-01',
          opening: money('84019.70'),
          payment: money('84509.70'),
          interest: money('490.00'),
          closing: money('0.00'),
          balance_minor: [0, 0],
          payment_minor: [0, 8450970],
          interest_minor: [0, 49000],
        },
      ],
    },
    ...overrides,
  };
}
