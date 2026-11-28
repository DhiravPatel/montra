import { describe, expect, it } from 'vitest';
import { createTranslator } from '@/shared/i18n/translate';
import { liveSummary } from './format';
import type { MoneyMapLive } from './types';

// An open loan (Loans & EMI Planner) is included automatically in Loans and
// liabilities: its type, what the schedule says is owed and the next EMI.
const loan: MoneyMapLive = {
  kind: 'loan',
  id: '00000000-0000-4000-8000-000000000001',
  available: true,
  name: 'HDFC Home Loan',
  loan_type: 'home',
  amount: { amount: '300000.00', amount_minor: 30000000, currency: 'INR' },
  frequency: 'monthly',
  next_date: '2026-12-10',
  status: 'active',
};

describe('liveSummary for a loan', () => {
  it('names the loan type and the next EMI in English', () => {
    const line = liveSummary(loan, createTranslator('en', 'en-IN'), 'en-IN');
    expect(line).toContain('Home loan');
    expect(line).toContain('3,00,000');
    expect(line).toMatch(/next EMI .*2026/);
  });

  it('is translated in Hindi', () => {
    const line = liveSummary(loan, createTranslator('hi', 'hi-IN'), 'hi-IN');
    expect(line).toContain('अगली EMI');
    expect(line).not.toContain('home');
  });
});

// An active holding (Investments & Net Worth) is included automatically in
// Investments: its type, institution label, value with its date (or "at
// cost") and a deposit's maturity. Labels only: never a reference number.
const fd: MoneyMapLive = {
  kind: 'holding',
  id: '00000000-0000-4000-8000-000000000002',
  available: true,
  name: 'SBI FD',
  detail: 'SBI',
  holding_type: 'fd',
  amount: { amount: '100000.00', amount_minor: 10000000, currency: 'INR' },
  value_basis: 'cost',
  matures_on: '2031-11-10',
  status: 'active',
};

const fund: MoneyMapLive = {
  kind: 'holding',
  id: '00000000-0000-4000-8000-000000000003',
  available: true,
  name: 'Index fund',
  detail: 'Kuvera',
  holding_type: 'mutual_fund',
  amount: { amount: '12500.00', amount_minor: 1250000, currency: 'INR' },
  value_basis: 'recorded',
  value_as_of: '2026-07-01',
  value_stale: true,
  status: 'active',
};

describe('liveSummary for a holding', () => {
  it('names the type, the institution, the value at cost and the maturity in English', () => {
    const line = liveSummary(fd, createTranslator('en', 'en-IN'), 'en-IN');
    expect(line).toContain('Fixed deposit');
    expect(line).toContain('SBI');
    expect(line).toMatch(/1,00,000.* at cost/);
    expect(line).toMatch(/matures .*2031/);
    expect(line).not.toMatch(/as of|older than/);
  });

  it('shows a recorded value with its date and the stale mark', () => {
    const line = liveSummary(fund, createTranslator('en', 'en-IN'), 'en-IN');
    expect(line).toContain('Mutual fund');
    expect(line).toContain('Kuvera');
    expect(line).toMatch(/12,500.* as of .*2026/);
    expect(line).toContain('value older than 90 days');
    expect(line).not.toContain('at cost');
    expect(line).not.toContain('matures');
  });

  it('is translated in Hindi', () => {
    const t = createTranslator('hi', 'hi-IN');
    const deposit = liveSummary(fd, t, 'hi-IN');
    expect(deposit).toContain('सावधि जमा (एफ़डी)');
    expect(deposit).toContain('लागत पर');
    expect(deposit).toContain('को परिपक्व');
    expect(deposit).not.toMatch(/Fixed deposit|at cost|matures/);
    const stale = liveSummary(fund, t, 'hi-IN');
    expect(stale).toContain('म्यूचुअल फ़ंड');
    expect(stale).toContain('मूल्य 90 दिन से पुराना');
  });
});
