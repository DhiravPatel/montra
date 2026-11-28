import { useEffect, useState } from 'react';
import { useParams, useSearchParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { Button, ButtonLink } from '@/shared/components/Button';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths } from '@/shared/config/paths';
import { formatLocalDateRange } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useYearReviewRecap } from '../api';
import { RecapQueryState } from '../components/States';
import { StoryView } from '../components/StoryView';
import { SummaryView } from '../components/SummaryView';
import { periodLabel, visibleSections } from '../labels';
import type { YearReviewRecap } from '../types';
import { useReducedMotion } from '../useReducedMotion';

type View = 'story' | 'summary';

function Recap({
  recap,
  period,
  view,
  reducedMotion,
  onView,
}: {
  recap: YearReviewRecap;
  period: string;
  view: View;
  reducedMotion: boolean;
  /** `moveFocus` when the control that asked is about to disappear. */
  onView: (view: View, moveFocus?: boolean) => void;
}) {
  const { t } = useI18n();
  // Only the sections the server lists, in its order; anything else is hidden.
  const sections = visibleSections(recap);
  if (sections.length === 0) {
    return (
      <EmptyState
        titleAs="h2"
        icon="history"
        title={t('yearInReview.recap.empty.title')}
        description={t('yearInReview.recap.empty.body', { period })}
        action={<ButtonLink to={paths.yearInReview}>{t('yearInReview.backToOverview')}</ButtonLink>}
      />
    );
  }
  return (
    <div className="space-y-6">
      {reducedMotion ? (
        <Alert tone="info">{t('yearInReview.view.reducedMotion')}</Alert>
      ) : (
        <div
          role="group"
          aria-label={t('yearInReview.view.label')}
          className="flex flex-wrap gap-2"
        >
          {(['story', 'summary'] as const).map((option) => (
            <Button
              key={option}
              size="sm"
              variant={view === option ? 'primary' : 'secondary'}
              aria-pressed={view === option}
              onClick={() => {
                onView(option);
              }}
            >
              {option === 'story' ? t('yearInReview.view.story') : t('yearInReview.view.summary')}
            </Button>
          ))}
        </div>
      )}
      {view === 'story' ? (
        <StoryView
          recap={recap}
          sections={sections}
          period={period}
          onSummary={() => {
            onView('summary', true);
          }}
        />
      ) : (
        <SummaryView recap={recap} sections={sections} period={period} />
      )}
    </div>
  );
}

/**
 * One recap (WAVE3 §8.3): a story (one screen per section, swipe or next)
 * or a single-page summary. Reduced motion (the device's or the account's
 * setting) shows the summary only. A period that has not opened yet says
 * when it opens.
 */
export function RecapPage() {
  const { t, formatLocale } = useI18n();
  const { period: key = '' } = useParams();
  const [params, setParams] = useSearchParams();
  const recap = useYearReviewRecap(key);
  const reducedMotion = useReducedMotion();
  const [focusHeading, setFocusHeading] = useState(false);
  const view: View = reducedMotion || params.get('view') === 'summary' ? 'summary' : 'story';
  const period = recap.data ? periodLabel(recap.data.period, t, formatLocale) : null;
  const title = period ? t('yearInReview.recap.title', { period }) : t('yearInReview.title');
  useDocumentTitle(title);

  // After "See the summary" the button is gone: the page heading takes focus.
  useEffect(() => {
    if (!focusHeading) return;
    document.querySelector<HTMLElement>('[data-page-heading]')?.focus();
  }, [focusHeading, view]);

  return (
    <>
      <PageHeader
        title={title}
        description={
          recap.data ? (
            <>
              <span className="block">
                {formatLocalDateRange(recap.data.period.from, recap.data.period.to, formatLocale)}
                {recap.data.period.complete ? null : ` · ${t('yearInReview.soFar')}`}
              </span>
              <span className="block text-sm">
                {t('yearInReview.recap.timezone', { timezone: recap.data.timezone })}
              </span>
            </>
          ) : null
        }
        help={<TextLink to={paths.yearInReview}>{t('yearInReview.backToOverview')}</TextLink>}
      />
      {recap.isPending || recap.isError ? (
        <RecapQueryState
          isPending={recap.isPending}
          error={recap.error}
          retrying={recap.isFetching}
          onRetry={() => {
            void recap.refetch();
          }}
          loadingLabel={t('yearInReview.recap.loading')}
          errorTitle={t('yearInReview.recap.error')}
        />
      ) : (
        <Recap
          // Another period starts over: the first screen, and a share card without amounts.
          key={recap.data.period.key}
          recap={recap.data}
          period={period ?? recap.data.period.label}
          view={view}
          reducedMotion={reducedMotion}
          onView={(next, moveFocus = false) => {
            setParams(next === 'summary' ? { view: 'summary' } : {}, { replace: true });
            setFocusHeading(moveFocus);
          }}
        />
      )}
    </>
  );
}
