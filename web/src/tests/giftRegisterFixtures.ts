import type {
  Gift,
  GiftEnvelopeEntryResult,
  GiftEnvelopeSession,
  GiftEvent,
  GiftEventDetail,
  GiftFamily,
  GiftInvitation,
  GiftRegister,
  GiftSeason,
  GiftSuggestion,
} from '@/features/gift-register/types';
import { money } from './financeFixtures';

export const REGISTER_MINE = 'e1e1e1e1-0000-4000-8000-000000000001';
export const FAMILY_SHARMA = 'e2e2e2e2-0000-4000-8000-000000000001';
export const FAMILY_VERMA = 'e2e2e2e2-0000-4000-8000-000000000002';
export const EVENT_NEHA = 'e3e3e3e3-0000-4000-8000-000000000001';
export const EVENT_OURS = 'e3e3e3e3-0000-4000-8000-000000000002';
export const GIFT_WEDDING = 'e4e4e4e4-0000-4000-8000-000000000001';
export const GIFT_HOUSE = 'e4e4e4e4-0000-4000-8000-000000000002';
export const SEASON_WEDDINGS = 'e5e5e5e5-0000-4000-8000-000000000001';
export const SEASON_ALERT = 'e6e6e6e6-0000-4000-8000-000000000001';
export const INVITATION_RAVI = 'e7e7e7e7-0000-4000-8000-000000000001';
export const REGISTER_RAVI = 'e1e1e1e1-0000-4000-8000-000000000002';
export const ME = 'aaaaaaaa-0000-4000-8000-000000000001';
export const FRIEND_RAVI = 'ffffffff-0000-4000-8000-000000000001';

const NOW = '2026-11-17T10:00:00Z';

export function makeRegister(overrides: Partial<GiftRegister> = {}): GiftRegister {
  return {
    id: REGISTER_MINE,
    role: 'owner',
    owner: { user_id: ME, display_name: 'Asha' },
    default_currency: 'INR',
    rule: { kind: 'last_plus_percent', percent: 10, shagun_rounding: true },
    relation_amounts: [{ relation: 'relative', amount: money('2101.00') }],
    family_count: 2,
    gift_count: 3,
    max_families: 2000,
    max_gifts: 5000,
    notice: 'This is a record, not money owed.',
    notice_code: 'record_not_money_owed',
    version: 1,
    created_at: NOW,
    updated_at: NOW,
    ...overrides,
  };
}

export function makeFamily(overrides: Partial<GiftFamily> = {}): GiftFamily {
  return {
    id: FAMILY_SHARMA,
    register_id: REGISTER_MINE,
    name: 'Sharma family',
    relation: 'relative',
    city: 'Jaipur',
    members: [],
    status: 'active',
    gift_count: 3,
    last_gift_date: '2023-08-20',
    added_by: { kind: 'you', user_id: ME },
    version: 1,
    created_at: NOW,
    updated_at: NOW,
    ...overrides,
  };
}

export function makeEvent(overrides: Partial<GiftEvent> = {}): GiftEvent {
  return {
    id: EVENT_NEHA,
    register_id: REGISTER_MINE,
    title: 'Neha’s wedding',
    event_type: 'wedding',
    event_date: '2026-12-12',
    side: 'theirs',
    host_family: { id: FAMILY_SHARMA, name: 'Sharma family', status: 'active' },
    planned: money('2301.00'),
    suggestions_enabled: true,
    quiet: false,
    when: 'upcoming',
    days_from_today: 25,
    given_count: 0,
    received_count: 0,
    added_by: { kind: 'you', user_id: ME },
    version: 3,
    created_at: NOW,
    updated_at: NOW,
    ...overrides,
  };
}

export function makeSuggestion(overrides: Partial<GiftSuggestion> = {}): GiftSuggestion {
  return {
    available: true,
    amount: money('2301.00'),
    currency: 'INR',
    rule: { kind: 'last_plus_percent', percent: 10, shagun_rounding: true },
    rule_source: 'register',
    basis: 'last_plus_percent',
    fallback: false,
    rounded: true,
    steps: [
      {
        code: 'last_received',
        text: 'They last gave INR 2101.00 at Our wedding (2021-02-14).',
        amount: money('2101.00'),
        gift_id: GIFT_WEDDING,
        date: '2021-02-14',
        event_title: 'Our wedding',
      },
      {
        code: 'percent_added',
        text: '+ 10 % = INR 2311.10',
        amount: money('2311.10'),
        percent: 10,
      },
      {
        code: 'shagun_rounding',
        text: 'Shagun rounding',
        amount: money('2301.00'),
        from: money('2311.10'),
        rounded_to: money('100.00'),
      },
      { code: 'result', text: 'Suggested: INR 2301.00', amount: money('2301.00') },
    ],
    ...overrides,
  };
}

export function makeGift(overrides: Partial<Gift> = {}): Gift {
  return {
    id: GIFT_WEDDING,
    register_id: REGISTER_MINE,
    direction: 'received',
    kind: 'cash',
    amount: money('2101.00'),
    estimated: false,
    gift_date: '2021-02-14',
    source: 'manual',
    family: { id: FAMILY_SHARMA, name: 'Sharma family', status: 'active' },
    added_by: { kind: 'you', user_id: ME },
    voided: false,
    version: 1,
    created_at: NOW,
    updated_at: NOW,
    ...overrides,
  };
}

/** A pending co-editor invitation addressed to you (your inbox). */
export function makeInvitation(overrides: Partial<GiftInvitation> = {}): GiftInvitation {
  return {
    id: INVITATION_RAVI,
    register_id: REGISTER_RAVI,
    owner: { user_id: FRIEND_RAVI, display_name: 'Ravi' },
    status: 'pending',
    invited_at: NOW,
    ...overrides,
  };
}

export function makeEventDetail(overrides: Partial<GiftEventDetail> = {}): GiftEventDetail {
  return {
    ...makeEvent(),
    gifts: [],
    totals: [],
    counts: [],
    suggestion: makeSuggestion(),
    reciprocity: {
      family_id: FAMILY_SHARMA,
      family_name: 'Sharma family',
      notice: 'This is a record, not money owed.',
      notice_code: 'record_not_money_owed',
      received: [
        {
          gift_id: GIFT_HOUSE,
          direction: 'received',
          kind: 'cash',
          amount: money('1101.00'),
          estimated: false,
          date: '2023-08-20',
          event_title: 'Housewarming',
          event_type: 'housewarming',
        },
        {
          gift_id: GIFT_WEDDING,
          direction: 'received',
          kind: 'cash',
          amount: money('2101.00'),
          estimated: false,
          date: '2021-02-14',
          event_title: 'Our wedding',
          event_type: 'wedding',
        },
      ],
      given: [
        {
          gift_id: 'e4e4e4e4-0000-4000-8000-000000000003',
          direction: 'given',
          kind: 'item',
          amount: money('1001.00'),
          estimated: true,
          item_name: 'Silver bowl',
          date: '2022-05-01',
          event_title: 'Ravi’s mundan',
          event_type: 'naming_ceremony',
        },
      ],
      totals: [
        {
          currency: 'INR',
          given: { cash: money('0.00'), items_estimated: money('1001.00'), count: 1 },
          received: { cash: money('3202.00'), items_estimated: money('0.00'), count: 2 },
        },
      ],
    },
    ...overrides,
  };
}

export function makeSession(overrides: Partial<GiftEnvelopeSession> = {}): GiftEnvelopeSession {
  return {
    event: makeEvent({
      id: EVENT_OURS,
      title: 'Our wedding',
      side: 'ours',
      host_family: undefined,
      planned: undefined,
    }),
    entries: [],
    totals: [],
    count: 0,
    next_envelope_number: 1,
    counts: [],
    ...overrides,
  };
}

export function makeEntryResult(
  gift: Gift,
  count: number,
  cashMinorTotal: string,
): GiftEnvelopeEntryResult {
  return {
    gift,
    family_created: false,
    totals: [
      {
        currency: 'INR',
        cash: money(cashMinorTotal),
        cash_count: count,
        items_estimated: money('0.00'),
        item_count: 0,
      },
    ],
    count,
    next_envelope_number: count + 1,
  };
}

export function makeSeason(overrides: Partial<GiftSeason> = {}): GiftSeason {
  return {
    id: SEASON_WEDDINGS,
    register_id: REGISTER_MINE,
    name: 'Wedding season',
    starts_on: '2026-11-01',
    ends_on: '2027-02-28',
    current: true,
    budgets: [money('10000.00')],
    usage: [
      {
        currency: 'INR',
        budget: money('10000.00'),
        given: money('5000.00'),
        planned: money('3000.00'),
        used: money('8000.00'),
        remaining: money('2000.00'),
        percent_bp: 8000,
        reached: [80],
      },
    ],
    alerts: [
      { id: SEASON_ALERT, currency: 'INR', threshold: 80, reached_at: NOW, status: 'active' },
    ],
    added_by: { kind: 'you', user_id: ME },
    version: 1,
    created_at: NOW,
    updated_at: NOW,
    ...overrides,
  };
}
