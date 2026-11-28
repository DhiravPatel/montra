import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { paths, yearInReviewPath } from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { useYearReviewOverview } from '../api';
import { SettingsCard } from '../components/SettingsCard';
import { RecapQueryState } from '../components/States';
import { periodLabel } from '../labels';
import type { YearReviewOverview, YearReviewPeriod } from '../types';

function PeriodName({ period }: { period: YearReviewPeriod }) {
  const { t, formatLocale } = useI18n();
  const name = periodLabel(period, t, formatLocale);
  return <>{period.complete ? name : t('yearInReview.picker.soFarLabel', { period: name })}</>;
}

function PeriodList({
  title,
  periods,
}: {
  title: MessageKey;
  periods: readonly YearReviewPeriod[];
}) {
  const { t } = useI18n();
  return (
    <div>
      <h3 className="mb-1 text-xs font-bold tracking-[0.08em] text-fg-muted uppercase">
        {t(title)}
      </h3>
      {periods.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('yearInReview.picker.none')}</p>
      ) : (
        <ul className="flex flex-wrap gap-x-5 gap-y-1">
          {periods.map((period) => (
            <li key={period.key}>
              <TextLink
                to={yearInReviewPath(period.key)}
                className="inline-flex min-h-11 items-center"
              >
                <PeriodName period={period} />
              </TextLink>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function Overview({ overview }: { overview: YearReviewOverview }) {
  const { t, formatLocale } = useI18n();
  if (!overview.has_data) {
    return (
      <div className="grid gap-6 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <Card>
          <EmptyState
            titleAs="h2"
            icon="history"
            title={t('yearInReview.empty.title')}
            description={t('yearInReview.empty.body')}
            action={
              <ButtonLink to={paths.transactionNew}>
                <Icon name="plus" className="size-4" />
                {t('yearInReview.empty.action')}
              </ButtonLink>
            }
          />
        </Card>
        <SettingsCard settings={overview.settings} />
      </div>
    );
  }
  const featured = overview.featured;
  const thisYear = Number(overview.today.slice(0, 4));
  const thisYearOpen = overview.years.some((period) => period.year === thisYear);
  return (
    <div className="grid gap-6 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
      <div className="space-y-6">
        {featured ? (
          <Card title={t('yearInReview.featured.title')}>
            <div className="hero-surface space-y-5 rounded-2xl p-5 sm:p-7">
              <p className="text-2xl font-extrabold tracking-tight text-fg sm:text-3xl">
                {featured.complete
                  ? t('yearInReview.featured.body', {
                      period: periodLabel(featured, t, formatLocale),
                    })
                  : t('yearInReview.featured.bodySoFar', {
                      period: periodLabel(featured, t, formatLocale),
                    })}
              </p>
              <ButtonLink to={yearInReviewPath(featured.key)}>
                <Icon name="play" className="size-4" />
                {t('yearInReview.featured.open', {
                  period: periodLabel(featured, t, formatLocale),
                })}
              </ButtonLink>
            </div>
          </Card>
        ) : null}
        <Card
          title={t('yearInReview.picker.title')}
          description={t('yearInReview.picker.description')}
        >
          <div className="space-y-6">
            {thisYearOpen ? null : (
              <p className="text-sm text-fg">
                {t('yearInReview.picker.nextYear', {
                  date: formatLocalDate(overview.next_year_opens_on, formatLocale, 'long'),
                })}
              </p>
            )}
            <PeriodList title="yearInReview.picker.years" periods={overview.years} />
            <PeriodList
              title="yearInReview.picker.financialYears"
              periods={overview.financial_years}
            />
            <PeriodList title="yearInReview.picker.months" periods={overview.months} />
          </div>
        </Card>
      </div>
      <div className="space-y-6">
        <SettingsCard settings={overview.settings} />
      </div>
    </div>
  );
}

/**
 * Year in Review overview (WAVE3 §8): the recap to lead with, every
 * calendar year, financial year and month that is open, and the
 * notification and dashboard settings. Nothing is shown before there is
 * a recorded transaction (no sample data).
 */
export function YearInReviewPage() {
  const { t } = useI18n();
  useDocumentTitle(t('yearInReview.title'));
  const overview = useYearReviewOverview();
  return (
    <>
      <PageHeader title={t('yearInReview.title')} description={t('yearInReview.description')} />
      {overview.isPending || overview.isError ? (
        <RecapQueryState
          isPending={overview.isPending}
          error={overview.error}
          retrying={overview.isFetching}
          onRetry={() => {
            void overview.refetch();
          }}
          loadingLabel={t('yearInReview.loading')}
          errorTitle={t('yearInReview.error')}
        />
      ) : (
        <Overview overview={overview.data} />
      )}
    </>
  );
}
