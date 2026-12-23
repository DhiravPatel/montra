import { describe, expect, it } from 'vitest';
import { checkForm, createBody, emptyRenewalForm, last4Input, patchBody } from './form';

describe('renewal form', () => {
  it('keeps only the last 4 letters or digits of a number', () => {
    expect(last4Input('K-123 4567')).toBe('4567');
    expect(last4Input('ab1')).toBe('AB1');
    expect(last4Input('@@')).toBe('');
  });

  it('sends only what was filled in', () => {
    const values = { ...emptyRenewalForm(), label: '  Car PUC ', expiresOn: '2027-01-10', ref: '' };
    expect(createBody(values)).toEqual({
      kind: 'passport',
      label: 'Car PUC',
      expires_on: '2027-01-10',
      remind_days_before: 30,
      reminders_on: true,
    });
  });

  it('patches only the changed fields and clears with an empty string', () => {
    const before = {
      ...emptyRenewalForm(),
      label: 'Passport',
      holder: 'Asha',
      expiresOn: '2027-01-10',
    };
    expect(patchBody(before, { ...before, holder: ' ', remindDays: 90 }, 4)).toEqual({
      version: 4,
      holder_label: '',
      remind_days_before: 90,
    });
    expect(patchBody(before, before, 4)).toEqual({ version: 4 });
  });

  it('checks the name, the expiry date and the order of the dates', () => {
    expect(checkForm(emptyRenewalForm())).toEqual({ label: 'required', expiresOn: 'required' });
    expect(
      checkForm({
        ...emptyRenewalForm(),
        label: 'X',
        issuedOn: '2027-02-01',
        expiresOn: '2027-01-01',
      }),
    ).toEqual({ issuedOn: 'issuedAfter' });
  });
});
