import { describe, expect, it } from 'vitest';
import { claimsReimbursedView } from '@/shared/finance/reimbursementView';
import { money } from '@/tests/financeFixtures';
import { claimsReimbursedNote, reimbursementViewKey } from './reimbursementView';

describe('reimbursement view (optional contract fields)', () => {
  it('names the view only when the server sent one', () => {
    expect(reimbursementViewKey('net')).toBe('analytics.reimbursements.viewNet');
    expect(reimbursementViewKey('gross')).toBe('analytics.reimbursements.viewGross');
    // An older server leaves reimbursement_view out: never call figures "net".
    expect(reimbursementViewKey(undefined)).toBeNull();
  });

  it('shows what employers paid back only with both the view and the amount', () => {
    const paid = money('1200.00');
    expect(claimsReimbursedNote('net', paid)).toEqual({
      key: 'analytics.reimbursements.paidBackNet',
      money: paid,
    });
    expect(claimsReimbursedNote('gross', paid)?.key).toBe('analytics.reimbursements.paidBackGross');
    expect(claimsReimbursedNote(undefined, paid)).toBeNull();
    expect(claimsReimbursedNote('net', undefined)).toBeNull();
    expect(claimsReimbursedNote('net', money('0.00'))).toBeNull();
  });

  it('shares the decision with the dashboard', () => {
    expect(claimsReimbursedView('net', money('5.00'))).toBe('net');
    expect(claimsReimbursedView('gross', money('5.00'))).toBe('gross');
    expect(claimsReimbursedView(undefined, money('5.00'))).toBeNull();
    expect(claimsReimbursedView('net', undefined)).toBeNull();
    expect(claimsReimbursedView('gross', money('0.00'))).toBeNull();
  });
});
