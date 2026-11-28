/**
 * Privacy-preserving contact discovery (FRND-003), client side.
 *
 * Contacts never leave the browser. Each address or number is normalized
 * here (lowercase email; E.164 phone number using the account country,
 * India by default), hashed with SHA-256 (WebCrypto), and only the hashes
 * go to `POST /social/contacts/match`, at most 500 per call. The server
 * re-hashes them with a secret key before comparing and never stores them.
 *
 * The normalization mirrors backend/internal/domain/contact (and the
 * mobile app); the three must agree or nothing matches.
 */

/** Most hashes one match request may carry (the API refuses more). */
export const CONTACT_HASH_LIMIT = 500;

export type ContactKind = 'email' | 'phone';

export interface NormalizedContact {
  kind: ContactKind;
  /** Lowercase email or E.164 number: what gets hashed. */
  value: string;
}

/** ISO 3166-1 alpha-2 region → calling code (the regions the account country offers). */
const CALLING_CODES: Readonly<Record<string, string>> = {
  IN: '91',
  US: '1',
  CA: '1',
  GB: '44',
  AE: '971',
  SG: '65',
  AU: '61',
  NZ: '64',
  DE: '49',
  FR: '33',
  NL: '31',
  IE: '353',
  ES: '34',
  IT: '39',
  PT: '351',
  CH: '41',
  AT: '43',
  BE: '32',
  SE: '46',
  NO: '47',
  DK: '45',
  FI: '358',
  PL: '48',
  JP: '81',
  KR: '82',
  HK: '852',
  MY: '60',
  TH: '66',
  ID: '62',
  PH: '63',
  VN: '84',
  LK: '94',
  BD: '880',
  NP: '977',
  PK: '92',
  SA: '966',
  QA: '974',
  KW: '965',
  OM: '968',
  BH: '973',
  ZA: '27',
  KE: '254',
  NG: '234',
  BR: '55',
  MX: '52',
  MU: '230',
  IL: '972',
  TR: '90',
};

export const DEFAULT_REGION = 'IN';

/** The calling code of a region; India's when the region is unknown. */
export function callingCode(region: string | null | undefined): string {
  return CALLING_CODES[(region ?? '').trim().toUpperCase()] ?? '91';
}

/** Lowercase, trimmed; null when it is not shaped like one address. */
export function normalizeEmail(raw: string): string | null {
  const s = raw.trim().toLowerCase();
  const at = s.lastIndexOf('@');
  if (at < 1 || at === s.length - 1 || s.length > 320 || /[\s,;<>]/.test(s)) return null;
  if (!s.slice(at + 1).includes('.')) return null;
  return s;
}

/**
 * E.164 from what people type or store: separators ignored, "00" means
 * "+", a number without a country code takes the region's after any trunk
 * "0"; Indian national numbers must be 10 digits starting 6-9. Null when
 * the number cannot be read (it is then skipped, never sent).
 */
export function normalizePhone(raw: string, region: string | null | undefined): string | null {
  const s = raw.trim();
  if (s === '') return null;
  let plus = false;
  let digits = '';
  for (let i = 0; i < s.length; i += 1) {
    const ch = s.charAt(i);
    if (ch >= '0' && ch <= '9') digits += ch;
    else if (ch === '+' && i === 0) plus = true;
    else if (!' -.() '.includes(ch)) return null;
  }
  if (!plus && digits.startsWith('00')) {
    plus = true;
    digits = digits.slice(2);
  }
  if (!plus) {
    const cc = callingCode(region);
    let national = digits.replace(/^0+/, '');
    if (cc === '91') {
      if (national.length === 12 && national.startsWith('91') && national.charAt(2) >= '6') {
        national = national.slice(2);
      }
      if (national.length !== 10 || national.charAt(0) < '6') return null;
    } else if (national.length < 6) {
      return null;
    }
    digits = cc + national;
  }
  if (digits.length < 8 || digits.length > 15 || digits.startsWith('0')) return null;
  return `+${digits}`;
}

/** One typed or pasted token as an email or a phone number, or null. */
export function normalizeContact(
  raw: string,
  region: string | null | undefined,
): NormalizedContact | null {
  const token = raw.trim().replace(/^["']|["']$/g, '');
  if (token === '') return null;
  if (token.includes('@')) {
    const email = normalizeEmail(token);
    return email ? { kind: 'email', value: email } : null;
  }
  const phone = normalizePhone(token, region);
  return phone ? { kind: 'phone', value: phone } : null;
}

/**
 * Emails and numbers out of free text or a CSV: split on line breaks,
 * commas, semicolons and tabs (quotes and names around addresses are
 * ignored), normalized and de-duplicated. Also returns how many tokens
 * could not be read.
 */
export function parseContactsText(
  text: string,
  region: string | null | undefined,
): { contacts: NormalizedContact[]; skipped: number } {
  const seen = new Set<string>();
  const contacts: NormalizedContact[] = [];
  let skipped = 0;
  for (const rawToken of text.split(/[\n\r,;\t]+/)) {
    let token = rawToken.trim();
    if (token === '') continue;
    // "Asha Rao <asha@example.com>" → the address.
    const angled = /<([^<>]+)>/.exec(token);
    if (angled?.[1] !== undefined) token = angled[1];
    const contact = normalizeContact(token, region);
    if (!contact) {
      skipped += 1;
      continue;
    }
    if (seen.has(contact.value)) continue;
    seen.add(contact.value);
    contacts.push(contact);
  }
  return { contacts, skipped };
}

/** Removes duplicates by value, keeping the first occurrence. */
export function dedupeContacts(contacts: readonly NormalizedContact[]): NormalizedContact[] {
  const seen = new Set<string>();
  return contacts.filter((contact) => {
    if (seen.has(contact.value)) return false;
    seen.add(contact.value);
    return true;
  });
}

/** SHA-256 of a UTF-8 string as lowercase hex (WebCrypto). */
export async function sha256Hex(value: string): Promise<string> {
  // Older browsers may lack WebCrypto; then nothing is hashed or sent.
  const subtle = (globalThis.crypto as Crypto | undefined)?.subtle;
  if (!subtle) throw new Error('WebCrypto is not available in this browser.');
  const digest = await subtle.digest('SHA-256', new TextEncoder().encode(value));
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, '0')).join('');
}

/** The hashes to send: distinct values, hashed, capped at CONTACT_HASH_LIMIT. */
export async function hashContacts(contacts: readonly NormalizedContact[]): Promise<string[]> {
  const distinct = dedupeContacts(contacts).slice(0, CONTACT_HASH_LIMIT);
  return Promise.all(distinct.map((contact) => sha256Hex(contact.value)));
}

// --- Contact Picker API (Chrome on Android) -------------------------------

interface PickedContact {
  email?: string[];
  tel?: string[];
}

interface ContactsManager {
  select(properties: string[], options?: { multiple?: boolean }): Promise<PickedContact[]>;
  getProperties?(): Promise<string[]>;
}

function contactsManager(): ContactsManager | null {
  const nav = globalThis.navigator as Navigator & { contacts?: ContactsManager };
  return nav.contacts && typeof nav.contacts.select === 'function' ? nav.contacts : null;
}

/** Whether `navigator.contacts.select` exists (Chrome on Android). */
export function supportsContactPicker(): boolean {
  return contactsManager() !== null;
}

/**
 * Opens the system contact picker for emails and numbers. The browser
 * shows only what the person picks; names are not requested. Returns the
 * normalized contacts (an empty list when the picker was dismissed).
 */
export async function pickContacts(
  region: string | null | undefined,
): Promise<NormalizedContact[]> {
  const manager = contactsManager();
  if (!manager) return [];
  const picked = await manager.select(['email', 'tel'], { multiple: true });
  const out: NormalizedContact[] = [];
  for (const contact of picked) {
    for (const email of contact.email ?? []) {
      const value = normalizeEmail(email);
      if (value) out.push({ kind: 'email', value });
    }
    for (const tel of contact.tel ?? []) {
      const value = normalizePhone(tel, region);
      if (value) out.push({ kind: 'phone', value });
    }
  }
  return dedupeContacts(out);
}
