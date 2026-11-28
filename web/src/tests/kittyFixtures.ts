import { http, HttpResponse } from 'msw';
import type {
  ClosePlan,
  ClosePlanLine,
  Kitty,
  KittyDetail,
  KittyPermissions,
  KittyPerson,
  Money,
} from '@/features/kitty/types';
import { API, envelope } from './fixtures';
import {
  ME,
  MEERA,
  MONEY_GROUP,
  RAVI,
  makeMoneyGroup,
  serveMoneyGroup,
} from './groupMoneyFixtures';
import { server } from './msw/server';

/** Kitty fixtures (shapes from the OpenAPI contract). Asha (ME) holds the kitty by default. */
export { ME, MEERA, RAVI, MONEY_GROUP };
export const KITTY_ID = '6b6b6b6b-0000-4000-8000-000000000001';
export const KITTY_2 = '6b6b6b6b-0000-4000-8000-000000000002';
export const CONTRIBUTION_ID = '6c6c6c6c-0000-4000-8000-000000000001';
export const SETTLEMENT_ID = '6d6d6d6d-0000-4000-8000-000000000001';
export const HANDOVER_ID = '6e6e6e6e-0000-4000-8000-000000000001';

export function inr(amount: string): Money {
  const [whole = '0', fraction = ''] = amount.replace('-', '').split('.');
  const minor = Number(whole) * 100 + Number(fraction.padEnd(2, '0').slice(0, 2));
  return { amount, amount_minor: amount.startsWith('-') ? -minor : minor, currency: 'INR' };
}

export function asha(): KittyPerson {
  return { user_id: ME, name: 'Asha Rao' };
}
export function meera(): KittyPerson {
  return { user_id: MEERA, name: 'Meera Rao' };
}
export function ravi(): KittyPerson {
  return { user_id: RAVI, name: 'Ravi Kumar' };
}

const noPermissions: KittyPermissions = {
  can_edit: false,
  can_start: false,
  can_accept_holding: false,
  can_start_spending: false,
  can_cancel: false,
  can_contribute: false,
  can_record_for_others: false,
  can_confirm: false,
  can_add_expense: false,
  can_advance: false,
  can_request_top_up: false,
  can_count: false,
  can_hand_over: false,
  can_replace_holder: false,
  can_cancel_handover: false,
  can_close: false,
  can_move_position: false,
  move_needs_rate: false,
  can_approve_treat: false,
  can_decline_treat: false,
  can_change_close_rule: false,
  can_set_account: false,
  can_add_member: false,
};

export const holderPermissions: KittyPermissions = {
  ...noPermissions,
  can_edit: true,
  can_contribute: true,
  can_record_for_others: true,
  can_confirm: true,
  can_add_expense: true,
  can_advance: true,
  can_request_top_up: true,
  can_count: true,
  can_hand_over: true,
  can_close: true,
  can_set_account: true,
  can_add_member: true,
};

export const memberPermissions: KittyPermissions = {
  ...noPermissions,
  can_contribute: true,
  can_add_expense: true,
  can_move_position: true,
};

export function makeKitty(overrides: Partial<Kitty> = {}): Kitty {
  return {
    id: KITTY_ID,
    group_id: MONEY_GROUP,
    group_name: 'Flat 4B',
    group_currency: 'INR',
    name: 'Goa trip',
    currency: 'INR',
    state: 'active',
    holder: asha(),
    holder_accepted: true,
    holder_declined: false,
    start_requested: true,
    created_by: ME,
    pledge_method: 'equal',
    close_rule: 'return_by_usage',
    unexplained_treatment: 'holder_absorbs',
    top_up_basis: 'pledge_method',
    repeat: 'none',
    repeat_leftover: 'carry_over',
    alert_level: inr('1000.00'),
    low_balance: false,
    cash_on_hand: inr('12000.00'),
    pledged: inr('15000.00'),
    confirmed: inr('15000.00'),
    paid_count: 2,
    pledged_count: 3,
    member_count: 3,
    my_role: 'holder',
    my_pledge: inr('5000.00'),
    my_confirmed: inr('5000.00'),
    my_pending: inr('0.00'),
    my_position: inr('4000.00'),
    my_advances: inr('0.00'),
    my_net: inr('4000.00'),
    to_confirm: 1,
    period_number: 1,
    series_id: KITTY_ID,
    version: 4,
    created_at: '2026-11-01T09:00:00Z',
    ...overrides,
  };
}

export function makeKittyDetail(overrides: Partial<KittyDetail> = {}): KittyDetail {
  return {
    ...makeKitty(),
    cash: {
      contributions: inr('15000.00'),
      expenses: inr('3000.00'),
      advances: inr('0.00'),
      refunds: inr('0.00'),
      top_ups: inr('0.00'),
      discrepancies: inr('0.00'),
      carry: inr('0.00'),
      total: inr('12000.00'),
    },
    members: [
      {
        person: asha(),
        member_status: 'active',
        holder: true,
        in_kitty: true,
        pledged: inr('5000.00'),
        contributed: inr('5000.00'),
        pending: inr('0.00'),
        paid: true,
        shares: inr('1000.00'),
        adjustments: inr('0.00'),
        position: inr('4000.00'),
        advances: inr('0.00'),
        net: inr('4000.00'),
      },
      {
        person: meera(),
        member_status: 'active',
        holder: false,
        in_kitty: true,
        pledged: inr('5000.00'),
        contributed: inr('10000.00'),
        pending: inr('0.00'),
        paid: true,
        shares: inr('1000.00'),
        adjustments: inr('0.00'),
        position: inr('9000.00'),
        advances: inr('0.00'),
        net: inr('9000.00'),
      },
      {
        person: ravi(),
        member_status: 'active',
        holder: false,
        in_kitty: true,
        pledged: inr('5000.00'),
        contributed: inr('0.00'),
        pending: inr('2000.00'),
        paid: false,
        shares: inr('1000.00'),
        adjustments: inr('0.00'),
        position: inr('-1000.00'),
        advances: inr('0.00'),
        net: inr('-1000.00'),
      },
    ],
    not_yet_paid: [ravi()],
    contributions: [
      {
        id: CONTRIBUTION_ID,
        contributor: ravi(),
        amount: inr('2000.00'),
        method: 'upi',
        paid_on: '2026-11-10',
        status: 'reported',
        version: 1,
        created_at: '2026-11-10T09:00:00Z',
      },
    ],
    expenses: [],
    top_ups: [],
    cash_counts: [],
    discrepancies: [],
    handovers: [],
    holders: [{ holder: asha(), from: '2026-11-01T09:00:00Z' }],
    history: [
      {
        id: 1,
        kind: 'created',
        actor: asha(),
        params: {},
        created_at: '2026-11-01T09:00:00Z',
      },
    ],
    settlements: [],
    treat_approvals: [],
    close_awaiting_rule: false,
    close_round: 1,
    permissions: holderPermissions,
    ...overrides,
  };
}

/**
 * The kitty as Asha sees it when Meera holds it and Asha is a member: other
 * people's pledges and contributions are left out, and so is "not yet paid".
 */
export function memberView(overrides: Partial<KittyDetail> = {}): KittyDetail {
  const holderView = makeKittyDetail();
  const rest: KittyDetail = { ...holderView };
  delete rest.not_yet_paid;
  return {
    ...rest,
    holder: meera(),
    my_role: 'member',
    to_confirm: 0,
    members: holderView.members.map((member) => {
      const holder = member.person.user_id === MEERA;
      if (member.person.user_id === ME) return { ...member, holder: false };
      return {
        person: member.person,
        member_status: member.member_status,
        holder,
        in_kitty: member.in_kitty,
        shares: member.shares,
        position: member.position,
        advances: member.advances,
        net: member.net,
      };
    }),
    contributions: [],
    holders: [{ holder: meera(), from: '2026-11-01T09:00:00Z' }],
    permissions: memberPermissions,
    ...overrides,
  };
}

function line(overrides: Partial<ClosePlanLine> & Pick<ClosePlanLine, 'person'>): ClosePlanLine {
  return {
    holder: false,
    position: inr('0.00'),
    advances: inr('0.00'),
    net: inr('0.00'),
    rule_adjustment: inr('0.00'),
    treat_share: inr('0.00'),
    remainder: inr('0.00'),
    entitlement: inr('0.00'),
    settle: inr('0.00'),
    ...overrides,
  };
}

/** Return by usage: Meera gets ₹9,000 back, Ravi tops up ₹1,000; it sums to zero. */
export function makeClosePlan(overrides: Partial<ClosePlan> = {}): ClosePlan {
  return {
    rule: 'return_by_usage',
    cash_on_hand: inr('12000.00'),
    advances: inr('0.00'),
    leftover: inr('12000.00'),
    treat: inr('0.00'),
    lines: [
      line({
        person: asha(),
        holder: true,
        contributed: inr('5000.00'),
        shares: inr('1000.00'),
        adjustments: inr('0.00'),
        position: inr('4000.00'),
        net: inr('4000.00'),
        entitlement: inr('4000.00'),
        settle: inr('-8000.00'),
      }),
      line({
        person: meera(),
        contributed: inr('10000.00'),
        shares: inr('1000.00'),
        adjustments: inr('0.00'),
        position: inr('9000.00'),
        net: inr('9000.00'),
        entitlement: inr('9000.00'),
        settle: inr('9000.00'),
      }),
      line({
        person: ravi(),
        contributed: inr('0.00'),
        shares: inr('1000.00'),
        adjustments: inr('0.00'),
        position: inr('-1000.00'),
        net: inr('-1000.00'),
        entitlement: inr('-1000.00'),
        settle: inr('-1000.00'),
      }),
    ],
    transfers: [
      { kind: 'refund', from: asha(), to: meera(), amount: inr('9000.00') },
      { kind: 'top_up', from: ravi(), to: asha(), amount: inr('1000.00') },
    ],
    sum: inr('0.00'),
    frozen: false,
    computed_at: '2026-11-17T09:00:00Z',
    ...overrides,
  };
}

/** Serves the group and one kitty; returns a setter for what later reads return. */
export function serveKitty(kitty: KittyDetail = makeKittyDetail()) {
  serveMoneyGroup(makeMoneyGroup());
  let current = kitty;
  server.use(
    http.get(`${API}/kitties/:id`, () => HttpResponse.json(envelope(current))),
    http.get(`${API}/groups/:id/kitties`, () => HttpResponse.json(envelope([makeKitty()]))),
  );
  return (next: KittyDetail) => {
    current = next;
  };
}
