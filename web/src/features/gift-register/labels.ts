import type { IconName } from '@/shared/components/Icon';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import type {
  GiftAddedBy,
  GiftEventType,
  GiftRelation,
  GiftRule,
  GiftRuleKind,
  GiftSuggestion,
  GiftSuggestionStep,
} from './types';

export const EVENT_TYPES = [
  'wedding',
  'engagement',
  'housewarming',
  'birthday',
  'festival',
  'naming_ceremony',
  'condolence',
  'other',
] as const satisfies readonly GiftEventType[];

export const eventTypeLabel: Readonly<Record<GiftEventType, MessageKey>> = {
  wedding: 'gifts.eventType.wedding',
  engagement: 'gifts.eventType.engagement',
  housewarming: 'gifts.eventType.housewarming',
  birthday: 'gifts.eventType.birthday',
  festival: 'gifts.eventType.festival',
  naming_ceremony: 'gifts.eventType.naming_ceremony',
  condolence: 'gifts.eventType.condolence',
  other: 'gifts.eventType.other',
};

/** Condolence events use a quiet style: no celebratory icon. */
export function eventIcon(type: GiftEventType): IconName {
  return type === 'condolence' ? 'calendar' : 'gift';
}

export const RELATIONS = [
  'close_family',
  'relative',
  'friend',
  'colleague',
  'neighbour',
  'other',
] as const satisfies readonly GiftRelation[];

export const relationLabel: Readonly<Record<GiftRelation, MessageKey>> = {
  close_family: 'gifts.relation.close_family',
  relative: 'gifts.relation.relative',
  friend: 'gifts.relation.friend',
  colleague: 'gifts.relation.colleague',
  neighbour: 'gifts.relation.neighbour',
  other: 'gifts.relation.other',
};

export function isRelation(value: string): value is GiftRelation {
  return (RELATIONS as readonly string[]).includes(value);
}

export const RULE_KINDS = [
  'match_last',
  'last_plus_percent',
  'relation_table',
  'average',
] as const satisfies readonly GiftRuleKind[];

export const ruleLabel: Readonly<Record<GiftRuleKind, MessageKey>> = {
  match_last: 'gifts.rule.match_last',
  last_plus_percent: 'gifts.rule.last_plus_percent',
  relation_table: 'gifts.rule.relation_table',
  average: 'gifts.rule.average',
};

export const ruleHelp: Readonly<Record<GiftRuleKind, MessageKey>> = {
  match_last: 'gifts.rule.match_lastHelp',
  last_plus_percent: 'gifts.rule.last_plus_percentHelp',
  relation_table: 'gifts.rule.relation_tableHelp',
  average: 'gifts.rule.averageHelp',
};

export function isRuleKind(value: string): value is GiftRuleKind {
  return (RULE_KINDS as readonly string[]).includes(value);
}

/** A rule in words: "What they last gave + 10 %, with shagun rounding". */
export function ruleSummary(rule: GiftRule, t: Translate): string {
  const base =
    rule.kind === 'last_plus_percent'
      ? t('gifts.rule.lastPlusPercentN', { percent: rule.percent })
      : t(ruleLabel[rule.kind]);
  return rule.shagun_rounding ? t('gifts.rule.withRounding', { rule: base }) : base;
}

/** "added by you", "added by Asha", "added by a former editor". */
export function addedByText(addedBy: GiftAddedBy, t: Translate): string {
  switch (addedBy.kind) {
    case 'you':
      return t('gifts.addedBy.you');
    case 'former_editor':
      return t('gifts.addedBy.former');
    case 'owner':
      return addedBy.display_name
        ? t('gifts.addedBy.name', { name: addedBy.display_name })
        : t('gifts.addedBy.owner');
    case 'co_editor':
      return addedBy.display_name
        ? t('gifts.addedBy.name', { name: addedBy.display_name })
        : t('gifts.addedBy.coEditor');
  }
}

/** "Voided by you on 18 Nov 2026" (the date already formatted). */
export function voidedByText(by: GiftAddedBy, date: string, t: Translate): string {
  switch (by.kind) {
    case 'you':
      return t('gifts.void.byYou', { date });
    case 'owner':
      return by.display_name
        ? t('gifts.void.byName', { name: by.display_name, date })
        : t('gifts.void.byOwner', { date });
    case 'co_editor':
      return by.display_name
        ? t('gifts.void.byName', { name: by.display_name, date })
        : t('gifts.void.byCoEditor', { date });
    case 'former_editor':
      return t('gifts.void.byFormer', { date });
  }
}

type FormatMoney = (money: { amount: string; currency: string }) => string;

/** One line of "Why this number" in the interface language (falls back to the server's English). */
export function stepText(
  step: GiftSuggestionStep,
  t: Translate,
  money: FormatMoney,
  date: (value: string) => string,
  currency: string,
): string {
  const amount = step.amount ? money(step.amount) : '';
  switch (step.code) {
    case 'last_received':
      if (!step.amount || !step.date) return step.text;
      return step.event_title
        ? t('gifts.why.lastReceivedAt', { amount, event: step.event_title, date: date(step.date) })
        : t('gifts.why.lastReceived', { amount, date: date(step.date) });
    case 'percent_added':
      return t('gifts.why.percent', { percent: step.percent ?? 0, amount });
    case 'average':
      return t('gifts.why.average', {
        count: step.count ?? 0,
        sum: step.sum ? money(step.sum) : '',
        amount,
      });
    case 'relation_amount':
      return t('gifts.why.relation', {
        relation: step.relation ? t(relationLabel[step.relation]) : '',
        amount,
      });
    case 'no_history':
      return t('gifts.why.noHistory', { currency });
    case 'shagun_rounding':
      return t('gifts.why.rounding', {
        from: step.from ? money(step.from) : '',
        step: step.rounded_to ? money(step.rounded_to) : '',
        amount,
      });
    case 'result':
      return t('gifts.why.result', { amount });
  }
}

/** Why there is no suggested amount. */
export function noSuggestionText(suggestion: GiftSuggestion, t: Translate): string {
  switch (suggestion.reason_code) {
    case 'suggestions_off':
      return t('gifts.suggestion.off');
    case 'no_family':
      return t('gifts.suggestion.noFamily');
    case 'no_relation':
      return t('gifts.suggestion.noRelation');
    case 'no_relation_amount':
      return t('gifts.suggestion.noRelationAmount');
    default:
      return t('gifts.suggestion.noHistory');
  }
}
