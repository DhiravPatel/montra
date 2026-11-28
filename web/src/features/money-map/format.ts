import { formatLocalDate } from '@/shared/formatting/dates';
import { formatMoney } from '@/shared/formatting/money';
import type { Translate } from '@/shared/i18n/types';
import {
  decisionLabel,
  holdingTypeLabel,
  policyKindLabel,
  liveAccountTypeKey,
  liveFrequencyKey,
  loanTypeLabel,
  roleLabelKey,
  typeLabelKey,
} from './labels';
import type { MoneyMapFields, MoneyMapLive } from './types';

function money(live: MoneyMapLive, locale: string): string | null {
  if (!live.amount) return null;
  try {
    return formatMoney(live.amount.amount, live.amount.currency, locale);
  } catch {
    return null;
  }
}

/** A live record's facts in one line (no free text from other people). */
export function liveSummary(live: MoneyMapLive, t: Translate, locale: string): string {
  const parts: string[] = [];
  if (live.kind === 'holding') return holdingSummary(live, t, locale);
  if (live.kind === 'policy') return policySummary(live, t);
  if (live.detail) parts.push(live.detail);
  if (live.loan_type) parts.push(t(loanTypeLabel[live.loan_type]));
  if (live.account_type) {
    const key = liveAccountTypeKey(live.account_type);
    parts.push(key ? t(key) : live.account_type.replaceAll('_', ' '));
  }
  if (live.last_digits) parts.push(t('moneyMap.live.ending', { digits: live.last_digits }));
  const amount = money(live, locale);
  if (amount) parts.push(amount);
  if (live.frequency) {
    const key = liveFrequencyKey(live.frequency);
    parts.push(key ? t(key) : live.frequency.replaceAll('_', ' '));
  }
  if (live.next_date) {
    parts.push(
      live.kind === 'iou'
        ? t('moneyMap.live.promised', { date: formatLocalDate(live.next_date, locale) })
        : live.kind === 'loan'
          ? t('moneyMap.live.nextEmi', { date: formatLocalDate(live.next_date, locale) })
          : t('moneyMap.live.next', { date: formatLocalDate(live.next_date, locale) }),
    );
  }
  if (live.direction) {
    parts.push(
      live.direction === 'owed_to_me' ? t('moneyMap.live.owedToMe') : t('moneyMap.live.iOwe'),
    );
  }
  return parts.join(' · ');
}

/**
 * A holding's facts (Investments & Net Worth): its type, the institution
 * label, the value with its date (stale when older than 90 days) or "at
 * cost", and a deposit's maturity. Never a reference number.
 */
function holdingSummary(live: MoneyMapLive, t: Translate, locale: string): string {
  const parts: string[] = [];
  if (live.holding_type) parts.push(t(holdingTypeLabel[live.holding_type]));
  if (live.detail) parts.push(live.detail);
  const amount = money(live, locale);
  if (amount) {
    if (live.value_basis === 'cost') {
      parts.push(t('moneyMap.live.atCost', { amount }));
    } else if (live.value_as_of) {
      parts.push(
        t('moneyMap.live.valueAsOf', { amount, date: formatLocalDate(live.value_as_of, locale) }),
      );
    } else {
      parts.push(amount);
    }
  }
  if (live.value_stale) parts.push(t('moneyMap.live.stale'));
  if (live.matures_on) {
    parts.push(t('moneyMap.live.matures', { date: formatLocalDate(live.matures_on, locale) }));
  }
  return parts.join(' · ');
}

/**
 * A policy's facts (Insurance Tracker): its kind and the insurer label, and
 * "in grace" or "lapsed (as recorded)" when so. Never a policy number.
 */
function policySummary(live: MoneyMapLive, t: Translate): string {
  const parts: string[] = [];
  if (live.policy_kind) parts.push(t(policyKindLabel[live.policy_kind]));
  if (live.detail) parts.push(live.detail);
  if (live.status === 'in_grace') parts.push(t('moneyMap.live.policyInGrace'));
  if (live.status === 'lapsed') parts.push(t('moneyMap.live.policyLapsed'));
  return parts.join(' · ');
}

/** An entry's title: its label, kind or role (or the live record's name). */
export function entryTitle(
  fields: MoneyMapFields,
  live: MoneyMapLive | undefined,
  t: Translate,
): string {
  if (live) return live.available ? live.name : t('moneyMap.live.unavailable');
  if (fields.label) return fields.label;
  const kind = fields.type ? typeLabelKey(fields.type) : null;
  if (kind) return t(kind);
  const role = fields.role ? roleLabelKey(fields.role) : null;
  if (role) return t(role);
  return t('moneyMap.entry.untitled');
}

/** The typed fields as label/value pairs for display. */
export function fieldFacts(
  fields: MoneyMapFields,
  t: Translate,
  locale: string,
): { label: string; value: string }[] {
  const out: { label: string; value: string }[] = [];
  const add = (label: string, value: string | undefined | null) => {
    if (value) out.push({ label, value });
  };
  const kind = fields.type ? typeLabelKey(fields.type) : null;
  add(t('moneyMap.field.type'), kind ? t(kind) : fields.type);
  const role = fields.role ? roleLabelKey(fields.role) : null;
  add(t('moneyMap.field.role'), role ? t(role) : fields.role);
  add(t('moneyMap.field.institution'), fields.institution);
  add(t('moneyMap.field.branch'), fields.branch);
  add(t('moneyMap.field.last4'), fields.last4);
  add(t('moneyMap.field.sum_assured'), fields.sum_assured);
  add(t('moneyMap.field.nominee'), fields.nominee);
  add(
    t('moneyMap.field.renewal_on'),
    fields.renewal_on ? formatLocalDate(fields.renewal_on, locale) : null,
  );
  add(t('moneyMap.field.location'), fields.location);
  add(t('moneyMap.field.phone'), fields.phone);
  add(t('moneyMap.field.email'), fields.email);
  add(t('moneyMap.field.frequency'), fields.frequency);
  add(t('moneyMap.field.decision'), fields.decision ? t(decisionLabel[fields.decision]) : null);
  add(t('moneyMap.field.note'), fields.note);
  return out;
}
