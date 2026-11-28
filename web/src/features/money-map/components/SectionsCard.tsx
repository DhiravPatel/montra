import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { ProgressMeter } from '@/shared/components/ProgressMeter';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useToast } from '@/shared/components/toast/ToastContext';
import { moneyMapSectionPath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDate, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { Translate } from '@/shared/i18n/types';
import { afterMapWrite, moneyMapApi } from '../api';
import { moneyMapErrorMessage } from '../errors';
import { moneyMapKeys } from '../keys';
import { sectionHelp, sectionLabel } from '../labels';
import type { MoneyMapHome, MoneyMapSectionKey, MoneyMapSectionSummary } from '../types';

/** What a section holds, as on mobile: entries and live records, or whether the letter is written. */
function sectionCounts(section: MoneyMapSectionSummary, t: Translate): string {
  if (!section.relevant) return t('moneyMap.sections.notRelevant');
  if (section.key === 'letter') {
    return section.filled
      ? t('moneyMap.sections.letterWritten')
      : t('moneyMap.sections.letterNotWritten');
  }
  const parts = [t('moneyMap.sections.entries', { count: section.entries })];
  if (section.automatic > 0) {
    parts.push(t('moneyMap.sections.automatic', { count: section.automatic }));
  }
  return parts.join(' · ');
}

/** Sections with completeness (filled / marked relevant), relevance and the review dates. */
export function SectionsCard({ home }: { home: MoneyMapHome }) {
  const { t, formatLocale } = useI18n();
  const queryClient = useQueryClient();
  const toast = useToast();
  const [error, setError] = useState<string | null>(null);
  const onError = (failure: unknown) => {
    setError(moneyMapErrorMessage(failure, t));
    if (hasErrorCode(failure, 'VERSION_CONFLICT')) {
      void queryClient.invalidateQueries({ queryKey: moneyMapKeys.home() });
    }
  };
  const relevance = useMutation({
    mutationFn: (input: { section: MoneyMapSectionKey; relevant: boolean }) =>
      moneyMapApi.setRelevant(input.section, input.relevant, home.version),
    onSuccess: (next) => {
      setError(null);
      afterMapWrite(queryClient, next);
    },
    onError,
  });
  const review = useMutation({
    mutationFn: () => moneyMapApi.review(home.version),
    onSuccess: (next) => {
      setError(null);
      afterMapWrite(queryClient, next);
      toast.show({ tone: 'success', title: t('moneyMap.sections.reviewedToast') });
    },
    onError,
  });
  const { completeness } = home;
  const reviewed = parseTimestamp(home.last_reviewed_at);
  return (
    <Card
      title={t('moneyMap.sections.title')}
      description={t('moneyMap.sections.description')}
      actions={
        <Button
          variant="secondary"
          size="sm"
          loading={review.isPending}
          onClick={() => {
            review.mutate();
          }}
        >
          {t('moneyMap.sections.markReviewed')}
        </Button>
      }
    >
      <div className="space-y-4">
        <FormAlert message={error} />
        <div className="space-y-2">
          <p className="font-semibold text-fg">
            {t('moneyMap.sections.completeness', {
              filled: completeness.filled,
              relevant: completeness.relevant,
              percent: completeness.percent,
            })}
          </p>
          <ProgressMeter
            percentBp={completeness.percent * 100}
            label={t('moneyMap.sections.completenessLabel')}
            valueText={t('moneyMap.sections.completeness', {
              filled: completeness.filled,
              relevant: completeness.relevant,
              percent: completeness.percent,
            })}
          />
          <p className="text-sm text-fg-muted">
            {reviewed && home.next_review_on
              ? t('moneyMap.sections.reviewed', {
                  date: formatDate(reviewed, formatLocale),
                  next: formatLocalDate(home.next_review_on, formatLocale),
                })
              : null}
          </p>
        </div>
        <ul className="divide-y divide-line">
          {home.sections.map((section) => (
            <li
              key={section.key}
              className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h3 className="font-semibold text-fg">{t(sectionLabel[section.key])}</h3>
                  {section.filled ? (
                    <StatusBadge tone="success" icon="check-circle">
                      {t('moneyMap.sections.filled')}
                    </StatusBadge>
                  ) : (
                    <StatusBadge tone="neutral">{t('moneyMap.sections.empty')}</StatusBadge>
                  )}
                </div>
                <p className="text-sm text-fg">{sectionCounts(section, t)}</p>
                <p className="text-sm text-fg-muted">{t(sectionHelp[section.key])}</p>
                <Checkbox
                  label={t('moneyMap.sections.relevant', { section: t(sectionLabel[section.key]) })}
                  checked={section.relevant}
                  disabled={relevance.isPending}
                  onChange={(event) => {
                    relevance.mutate({ section: section.key, relevant: event.target.checked });
                  }}
                />
              </div>
              <ButtonLink
                to={moneyMapSectionPath(section.key)}
                variant="secondary"
                size="sm"
                aria-label={t('moneyMap.sections.openNamed', {
                  section: t(sectionLabel[section.key]),
                })}
              >
                {t('moneyMap.sections.open')}
              </ButtonLink>
            </li>
          ))}
        </ul>
      </div>
    </Card>
  );
}
