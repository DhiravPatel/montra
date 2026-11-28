import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Fact, Facts } from '@/shared/components/Facts';
import { TextLink } from '@/shared/components/TextLink';
import { useI18n } from '@/shared/i18n/I18nContext';
import { citedRecords, recordText, seasonalityMonths, seasonalityText } from '../explain';
import { ruleLabel, subtypeLabel } from '../labels';
import type { Insight } from '../types';

/** Records shown before "Show more". */
const FIRST_RECORDS = 6;

/**
 * "Why am I seeing this": the rule that fired, how the period compares with
 * the same time in earlier years, and the person's own records the insight
 * is based on (links where the record has a page).
 */
export function WhyThis({ insight }: { insight: Insight }) {
  const { t, formatLocale } = useI18n();
  const context = { t, locale: formatLocale };
  const [showAll, setShowAll] = useState(false);
  const rule = ruleLabel(insight.rule_code);
  const ruleWords =
    rule !== null
      ? t(rule)
      : typeof insight.evidence.rule === 'string'
        ? insight.evidence.rule
        : null;
  const records = citedRecords(insight);
  const shown = showAll ? records : records.slice(0, FIRST_RECORDS);
  const season = insight.seasonality;
  const months = season ? seasonalityMonths(season, context) : null;
  return (
    <Facts>
      <Fact label={t('insights.why.type')}>{t(subtypeLabel(insight.subtype, insight.kind))}</Fact>
      {ruleWords ? <Fact label={t('insights.why.rule')}>{ruleWords}</Fact> : null}
      {season ? (
        <Fact label={t('insights.why.seasonality')}>
          <span className="block">{seasonalityText(season, context)}</span>
          {months ? <span className="block text-sm text-fg-muted">{months}</span> : null}
        </Fact>
      ) : null}
      {records.length > 0 ? (
        <Fact label={t('insights.why.records')}>
          <ul className="space-y-1">
            {shown.map((record) => (
              <li key={record.key}>
                {record.to ? (
                  <TextLink to={record.to} className="inline-flex min-h-9 items-center">
                    {recordText(record, context)}
                  </TextLink>
                ) : (
                  recordText(record, context)
                )}
              </li>
            ))}
          </ul>
          {records.length > shown.length ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setShowAll(true);
              }}
            >
              {t('insights.why.showMore', { count: records.length - shown.length })}
            </Button>
          ) : null}
          <p className="mt-1 text-sm text-fg-muted">{t('insights.why.recordsNote')}</p>
        </Fact>
      ) : null}
    </Facts>
  );
}
