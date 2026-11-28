import type {
  MoneyMapContact,
  MoneyMapDocument,
  MoneyMapEntry,
  MoneyMapHome,
  MoneyMapSection,
  MoneyMapTrustedPerson,
} from '@/features/money-map/types';

/** Money Map fixtures shaped like the contract (tests only). */

export const CONTACT_ID = 'f1f1f1f1-0000-4000-8000-000000000001';
export const CONTACT_USER = 'f2f2f2f2-0000-4000-8000-000000000002';
export const ENTRY_ID = 'f3f3f3f3-0000-4000-8000-000000000003';
export const SNAPSHOT_ID = 'f4f4f4f4-0000-4000-8000-000000000004';
export const OWNER_ID = 'f5f5f5f5-0000-4000-8000-000000000005';
export const REQUEST_ID = 'f6f6f6f6-0000-4000-8000-000000000006';
export const ACCOUNT_RECORD_ID = 'f7f7f7f7-0000-4000-8000-000000000007';

const SECTION_KEYS = [
  'accounts',
  'insurance',
  'investments',
  'liabilities',
  'owed_to_me',
  'recurring',
  'valuables',
  'people',
  'letter',
] as const;

export function makeMoneyMapHome(overrides: Partial<MoneyMapHome> = {}): MoneyMapHome {
  return {
    started: true,
    sections: SECTION_KEYS.map((key) => ({
      key,
      relevant: true,
      filled: key === 'accounts',
      entries: key === 'accounts' ? 1 : 0,
      automatic: 0,
    })),
    completeness: { filled: 1, relevant: 9, percent: 11 },
    letter_written: false,
    last_reviewed_at: '2026-11-18T05:00:00Z',
    next_review_on: '2027-05-18',
    rules: {
      enabled: false,
      inactivity_days: 90,
      waiting_days: 7,
      request_mode: 'any_one',
      notify_contacts: false,
      check_ins: 3,
      grace_days: 14,
    },
    consent: { type: 'money_map_release', version: '2026-11-18', recorded: false },
    release: {
      state: 'active_owner',
      state_changed_at: '2026-11-18T05:00:00Z',
      check_ins_sent: 0,
    },
    contacts: [],
    pending_requests: [],
    disclaimer:
      'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
    version: 3,
    ...overrides,
  };
}

export function makeNotStartedHome(): MoneyMapHome {
  return makeMoneyMapHome({
    started: false,
    sections: SECTION_KEYS.map((key) => ({
      key,
      relevant: true,
      filled: false,
      entries: 0,
      automatic: 0,
    })),
    completeness: { filled: 0, relevant: 9, percent: 0 },
    last_reviewed_at: undefined,
    next_review_on: undefined,
    version: 0,
  });
}

export function makeMoneyMapContact(overrides: Partial<MoneyMapContact> = {}): MoneyMapContact {
  return {
    id: CONTACT_ID,
    user_id: CONTACT_USER,
    display_name: 'Ravi Kumar',
    status: 'accepted',
    sections: ['accounts', 'letter'],
    invited_at: '2026-11-18T05:00:00Z',
    responded_at: '2026-11-18T06:00:00Z',
    version: 2,
    ...overrides,
  };
}

export function makeMoneyMapEntry(overrides: Partial<MoneyMapEntry> = {}): MoneyMapEntry {
  return {
    id: ENTRY_ID,
    section: 'insurance',
    fields: { type: 'life', institution: 'LIC', last4: '4321', nominee: 'Asha' },
    version: 1,
    created_at: '2026-11-18T05:00:00Z',
    updated_at: '2026-11-18T05:00:00Z',
    ...overrides,
  };
}

export function makeMoneyMapSection(overrides: Partial<MoneyMapSection> = {}): MoneyMapSection {
  return {
    key: 'insurance',
    relevant: true,
    filled: false,
    entries: [],
    automatic: [],
    version: 3,
    ...overrides,
  };
}

export function makeTrustedPerson(
  overrides: Partial<MoneyMapTrustedPerson> = {},
): MoneyMapTrustedPerson {
  return {
    contact_id: CONTACT_ID,
    owner_user_id: OWNER_ID,
    owner_name: 'Asha Rao',
    status: 'accepted',
    state: 'nothing_visible',
    can_request: false,
    requested: false,
    invited_at: '2026-11-18T05:00:00Z',
    responded_at: '2026-11-18T06:00:00Z',
    version: 2,
    ...overrides,
  };
}

export function makeMoneyMapDocument(overrides: Partial<MoneyMapDocument> = {}): MoneyMapDocument {
  return {
    owner_name: 'Asha Rao',
    kind: 'manual',
    snapshot_at: '2026-11-18T05:00:00Z',
    disclaimer:
      'This is not a will or a legal nomination. Update nominations with your bank and insurer too.',
    masked: false,
    sections: [
      {
        key: 'insurance',
        masked: false,
        items: [{ fields: { type: 'life', institution: 'LIC', last4: '4321', nominee: 'Ravi' } }],
      },
      { key: 'letter', masked: false, items: [], letter: 'The papers are in the blue file.' },
    ],
    ...overrides,
  };
}

/**
 * "Preview as {contact}" with an account pulled from Montra that is named
 * "SBI 30012345678901": the server masks the number in every copy and says
 * so on the copy and on its section.
 */
export function makeMaskedPreview(overrides: Partial<MoneyMapDocument> = {}): MoneyMapDocument {
  return makeMoneyMapDocument({
    kind: 'preview',
    masked: true,
    sections: [
      {
        key: 'accounts',
        masked: true,
        items: [
          {
            source_type: 'account',
            fields: { nominee: 'Ravi' },
            record: {
              kind: 'account',
              id: ACCOUNT_RECORD_ID,
              name: 'SBI ••••8901',
              account_type: 'savings',
              available: true,
            },
          },
        ],
      },
      { key: 'letter', masked: false, items: [], letter: 'The papers are in the blue file.' },
    ],
    ...overrides,
  });
}
