import { describe, expect, it } from 'vitest';
import { checkHisaabForm, createBody, emptyHisaabForm, validQuantity } from './form';
import { isoWeekday, monthTitle, shiftMonth } from './month';

describe('hisaab form', () => {
  it('starts a helper on Monday to Saturday and a supply on every day', () => {
    expect(emptyHisaabForm('helper', 'INR', '2026-12-22').workDays).toEqual([1, 2, 3, 4, 5, 6]);
    expect(emptyHisaabForm('supply', 'INR', '2026-12-22').workDays).toHaveLength(7);
  });

  it('asks for a name, a rate, days and dates in order', () => {
    const values = {
      ...emptyHisaabForm('supply', 'INR', '2026-12-22'),
      defaultQuantity: '1.234',
      workDays: [],
    };
    const problems = checkHisaabForm({ ...values, endOn: '2026-12-01' }, false);
    expect([...problems].sort()).toEqual(['defaultQuantity', 'endOn', 'label', 'rate', 'workDays']);
    expect(
      checkHisaabForm(
        { ...values, label: 'Milk', rate: '60', defaultQuantity: '1.5', workDays: [1] },
        false,
      ).size,
    ).toBe(0);
    expect(
      checkHisaabForm(
        { ...values, label: 'Milk', rate: '', defaultQuantity: '1.5', workDays: [1] },
        true,
      ).size,
    ).toBe(0);
  });

  it('sends only what fits the kind', () => {
    const helper = createBody({
      ...emptyHisaabForm('helper', 'INR', '2026-12-01'),
      label: ' Sunita ',
      rate: '6,000',
      paidLeaves: '2',
      deductAbsences: true,
      workDays: [6, 1, 3],
    });
    expect(helper).toMatchObject({
      label: 'Sunita',
      rate: '6000',
      pay_basis: 'monthly',
      work_days: [1, 3, 6],
    });
    expect(helper).not.toHaveProperty('unit');
    const perDay = createBody({
      ...emptyHisaabForm('helper', 'INR', '2026-12-01'),
      payBasis: 'per_day',
      label: 'X',
      rate: '500',
      deductAbsences: true,
    });
    expect(perDay).not.toHaveProperty('deduct_absences');
    const milk = createBody({
      ...emptyHisaabForm('supply', 'INR', '2026-12-01'),
      label: 'Milk',
      rate: '60',
      defaultQuantity: '1.5',
    });
    expect(milk).toMatchObject({ pay_basis: 'per_unit', unit: 'litre', default_quantity: '1.5' });
  });

  it('checks quantities like the server', () => {
    expect(validQuantity('1.5')).toBe(true);
    expect(validQuantity('1000')).toBe(true);
    expect(validQuantity('0')).toBe(false);
    expect(validQuantity('1001')).toBe(false);
    expect(validQuantity('1.234')).toBe(false);
  });
});

describe('hisaab months', () => {
  it('moves across years and names the month', () => {
    expect(shiftMonth('2026-12', 1)).toBe('2027-01');
    expect(shiftMonth('2027-01', -1)).toBe('2026-12');
    expect(monthTitle('2026-12', 'en-IN')).toBe('December 2026');
    expect(isoWeekday('2026-12-06')).toBe(7);
    expect(isoWeekday('2026-12-07')).toBe(1);
  });
});
