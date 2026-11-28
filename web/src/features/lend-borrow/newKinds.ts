import { paths, withQuery } from '@/shared/config/paths';
import type { MessageKey } from '@/shared/i18n/types';
import type { Direction } from './types';

export const NEW_KINDS = ['lent_money', 'borrowed_money', 'lent_thing', 'borrowed_thing'] as const;
export type NewKind = (typeof NEW_KINDS)[number];

export function isNewKind(value: string | null): value is NewKind {
  return value !== null && (NEW_KINDS as readonly string[]).includes(value);
}

export const newKindLabel: Readonly<Record<NewKind, MessageKey>> = {
  lent_money: 'lendBorrow.new.lent_money',
  borrowed_money: 'lendBorrow.new.borrowed_money',
  lent_thing: 'lendBorrow.new.lent_thing',
  borrowed_thing: 'lendBorrow.new.borrowed_thing',
};

export function kindDirection(kind: NewKind): Direction {
  return kind.startsWith('lent') ? 'lent' : 'borrowed';
}

export function isMoneyKind(kind: NewKind): boolean {
  return kind.endsWith('money');
}

/** The create form for a kind, optionally for a known person (friend id or typed name). */
export function newRecordPath(kind: NewKind, person?: { userId?: string; name?: string }) {
  return withQuery(paths.lendBorrowNew, {
    type: kind,
    friend: person?.userId,
    name: person?.userId ? undefined : person?.name,
  });
}
