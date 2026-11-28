import { Card } from '@/shared/components/Card';
import { Disclosure } from '@/shared/components/Disclosure';
import { MoneyText } from '@/shared/components/MoneyText';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useFormatMoney } from '@/shared/formatting/useFormatMoney';
import { useI18n } from '@/shared/i18n/I18nContext';
import { noSuggestionText, ruleSummary, stepText } from '../labels';
import type { GiftSuggestion } from '../types';

/**
 * The suggested amount from the person's own rule, with "Why this number"
 * expanding every step of the calculation. Nothing is guessed: with no
 * history and no relation amount there is no suggestion, and it says why.
 * An event with its own rule says so ("This event's rule: …").
 */
export function SuggestionBlock({ suggestion }: { suggestion: GiftSuggestion }) {
  const { t, formatLocale } = useI18n();
  const money = useFormatMoney();
  const eventRule = suggestion.rule_source === 'event';
  const ruleLine = eventRule
    ? t('gifts.suggestion.eventRule', { rule: ruleSummary(suggestion.rule, t) })
    : t('gifts.suggestion.rule', { rule: ruleSummary(suggestion.rule, t) });
  if (!suggestion.available || !suggestion.amount) {
    return (
      <div className="space-y-2">
        {eventRule ? <p className="text-sm text-fg-muted">{ruleLine}</p> : null}
        <p className="text-fg-muted">{noSuggestionText(suggestion, t)}</p>
      </div>
    );
  }
  return (
    <div className="space-y-2">
      <p className="text-sm text-fg-muted">{ruleLine}</p>
      <p className="text-2xl font-bold tracking-tight text-fg">
        <span className="sr-only">{t('gifts.suggestion.label')} </span>
        <MoneyText money={suggestion.amount} />
      </p>
      {suggestion.fallback ? (
        <p className="text-sm text-fg-muted">{t('gifts.suggestion.fallback')}</p>
      ) : null}
      <Disclosure summary={t('gifts.suggestion.why')}>
        <ol
          className="list-decimal space-y-1 ps-5 text-sm text-fg"
          aria-label={t('gifts.suggestion.why')}
        >
          {suggestion.steps.map((step, index) => (
            <li key={`${step.code}-${index}`}>
              {stepText(
                step,
                t,
                money,
                (d) => formatLocalDate(d, formatLocale),
                suggestion.currency,
              )}
            </li>
          ))}
        </ol>
      </Disclosure>
    </div>
  );
}

export function SuggestionCard({ suggestion }: { suggestion: GiftSuggestion }) {
  const { t } = useI18n();
  return (
    <Card title={t('gifts.suggestion.title')}>
      <SuggestionBlock suggestion={suggestion} />
    </Card>
  );
}
