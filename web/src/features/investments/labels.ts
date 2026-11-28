import type { MessageKey } from '@/shared/i18n/types';
import type { Compounding, FlowKind, GoldForm, HoldingStatus, HoldingType } from './types';

export const HOLDING_TYPES = [
  'fd',
  'rd',
  'ppf',
  'epf',
  'nps',
  'mutual_fund',
  'stock',
  'gold',
  'real_estate',
  'other',
] as const satisfies readonly HoldingType[];

type MissingTypes = Exclude<HoldingType, (typeof HOLDING_TYPES)[number]>;
/** Compile-time check: every holding type in the contract is listed above. */
export const holdingTypesAreListed: [MissingTypes] extends [never] ? true : MissingTypes = true;

export const holdingTypeLabel: Readonly<Record<HoldingType, MessageKey>> = {
  fd: 'investments.type.fd',
  rd: 'investments.type.rd',
  ppf: 'investments.type.ppf',
  epf: 'investments.type.epf',
  nps: 'investments.type.nps',
  mutual_fund: 'investments.type.mutual_fund',
  stock: 'investments.type.stock',
  gold: 'investments.type.gold',
  real_estate: 'investments.type.real_estate',
  other: 'investments.type.other',
};

export const goldFormLabel: Readonly<Record<GoldForm, MessageKey>> = {
  physical: 'investments.gold.physical',
  digital: 'investments.gold.digital',
  sgb: 'investments.gold.sgb',
};

export const statusLabel: Readonly<Record<HoldingStatus, MessageKey>> = {
  active: 'investments.status.active',
  matured: 'investments.status.matured',
  closed: 'investments.status.closed',
  renewed: 'investments.status.renewed',
};

export const flowKindLabel: Readonly<Record<FlowKind, MessageKey>> = {
  invest: 'investments.flow.invest',
  sip: 'investments.flow.sip',
  redeem: 'investments.flow.redeem',
  payout: 'investments.flow.payout',
  fee: 'investments.flow.fee',
};

export const FLOW_KINDS = [
  'invest',
  'sip',
  'redeem',
  'payout',
  'fee',
] as const satisfies readonly FlowKind[];

export const compoundingLabel: Readonly<Record<Compounding, MessageKey>> = {
  monthly: 'investments.compounding.monthly',
  quarterly: 'investments.compounding.quarterly',
  half_yearly: 'investments.compounding.half_yearly',
  yearly: 'investments.compounding.yearly',
  simple: 'investments.compounding.simple',
};

export const COMPOUNDINGS = ['quarterly', 'monthly', 'half_yearly', 'yearly', 'simple'] as const;

/** Why XIRR has no answer: all read as "not enough data" with the reason. */
export const xirrReasonLabel: Readonly<Record<string, MessageKey>> = {
  too_few_flows: 'investments.xirr.reason.too_few_flows',
  no_sign_change: 'investments.xirr.reason.no_sign_change',
  no_solution: 'investments.xirr.reason.no_solution',
  no_value: 'investments.xirr.reason.no_value',
};

export function isDeposit(type: HoldingType): boolean {
  return type === 'fd' || type === 'rd';
}

export function isProjectable(type: HoldingType): boolean {
  return type === 'ppf' || type === 'epf';
}
