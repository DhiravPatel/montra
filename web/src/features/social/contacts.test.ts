import { describe, expect, it } from 'vitest';
import {
  CONTACT_HASH_LIMIT,
  callingCode,
  hashContacts,
  normalizeContact,
  normalizeEmail,
  normalizePhone,
  parseContactsText,
  sha256Hex,
  supportsContactPicker,
} from './contacts';

describe('contact normalization (mirrors backend/internal/domain/contact)', () => {
  it('lowercases and trims emails and refuses anything else', () => {
    expect(normalizeEmail('  Asha.R@Example.COM ')).toBe('asha.r@example.com');
    expect(normalizeEmail('x@y.z')).toBe('x@y.z');
    for (const bad of [
      'nope',
      '@example.com',
      'a@b',
      'a b@example.com',
      'a@example.com,b@example.com',
    ]) {
      expect(normalizeEmail(bad)).toBeNull();
    }
  });

  it('turns numbers into E.164 using the account country, India by default', () => {
    expect(normalizePhone('98765 43210', 'IN')).toBe('+919876543210');
    expect(normalizePhone('098765-43210', 'IN')).toBe('+919876543210');
    expect(normalizePhone('+91 98765 43210', undefined)).toBe('+919876543210');
    expect(normalizePhone('0091 9876543210', 'IN')).toBe('+919876543210');
    expect(normalizePhone('91 9876543210', 'IN')).toBe('+919876543210');
    expect(normalizePhone('(415) 555-2671', 'US')).toBe('+14155552671');
    expect(normalizePhone('07911 123456', 'GB')).toBe('+447911123456');
    expect(normalizePhone('98765 43210', null)).toBe('+919876543210');
    expect(normalizePhone('98765 43210', 'XX')).toBe('+919876543210');
    for (const bad of ['12345', '5876543210', '98765 43210 x12', '+0123456789', '', 'call me']) {
      expect(normalizePhone(bad, 'IN')).toBeNull();
    }
    expect(callingCode('gb')).toBe('44');
    expect(callingCode(undefined)).toBe('91');
  });

  it('reads pasted text and CSV: emails, numbers, names around addresses, duplicates', () => {
    const { contacts, skipped } = parseContactsText(
      'Asha Rao <Asha@Example.com>, 98765 43210\nasha@example.com;+91 98765 43210\n"Ben",ben@example.com\tnot a contact',
      'IN',
    );
    expect(contacts).toEqual([
      { kind: 'email', value: 'asha@example.com' },
      { kind: 'phone', value: '+919876543210' },
      { kind: 'email', value: 'ben@example.com' },
    ]);
    expect(skipped).toBe(2);
    expect(normalizeContact(' "ben@example.com" ', 'IN')).toEqual({
      kind: 'email',
      value: 'ben@example.com',
    });
    expect(normalizeContact('Ben', 'IN')).toBeNull();
  });
});

describe('hashing', () => {
  it('is SHA-256 of the normalized value (same vectors as the backend test)', async () => {
    expect(await sha256Hex('asha@example.com')).toBe(
      'ea4e36a829983d27e865b649cd10fcb61f2f1bcd857b47ab709e7adbe941ab68',
    );
    expect(await sha256Hex('+919876543210')).toBe(
      'f3a47ce5ce3d4ca8ad15225a245b2759022f79489f5c62719b8c9490f7aab90e',
    );
  });

  it('sends distinct hashes only and never more than the cap', async () => {
    const many = Array.from({ length: CONTACT_HASH_LIMIT + 20 }, (_, i) => ({
      kind: 'phone' as const,
      value: `+9198765${String(i).padStart(5, '0')}`,
    }));
    const hashes = await hashContacts([...many, many[0]!]);
    expect(hashes).toHaveLength(CONTACT_HASH_LIMIT);
    expect(new Set(hashes).size).toBe(CONTACT_HASH_LIMIT);
    expect(hashes[0]).toMatch(/^[0-9a-f]{64}$/);
  });

  it('knows when the Contact Picker API is missing (jsdom has none)', () => {
    expect(supportsContactPicker()).toBe(false);
  });
});
