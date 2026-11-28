import { useSearchParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { EmptyState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import { taxEntryNewPath, taxProofPackPath, taxRentReceiptsPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { useTaxYear, useTaxYears } from '../api';
import { CategorySummary } from '../components/CategorySummary';
import { LimitsNotice } from '../components/LimitsNotice';
import { SettingsCard } from '../components/SettingsCard';
import { SourcesCard } from '../components/SourcesCard';
import { LockedBadge, TaxQueryState } from '../components/States';
import { YearChoicesCard } from '../components/YearChoicesCard';
import { YearPicker } from '../components/YearPicker';
import { chooseYear, yearParam } from '../years';
import { warningLabel } from '../labels';
import type { TaxYearOverview, TaxYearWarning } from '../types';

/** Warnings said at the top (pending sources and investments are said in the sources card). */
const TOP_WARNINGS: readonly TaxYearWarning[] = ['table_pending_review', 'non_inr_sources_skipped'];

function Overview({ overview }: { overview: TaxYearOverview }) {
  const { t } = useI18n();
  const year = overview.limits.start_year;
  return (
    <div className="space-y-6">
      <LimitsNotice limits={overview.limits} />
      {overview.warnings
        .filter((warning) => TOP_WARNINGS.includes(warning))
        .map((warning) => (
          <Alert key={warning} tone="warning" title={t(warningLabel[warning].title)}>
            {t(warningLabel[warning].body)}
          </Alert>
        ))}
      <div className="grid gap-6 xl:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <div className="space-y-6">
          <Card
            title={t('taxSaver.categories.title')}
            description={t('taxSaver.categories.description')}
            actions={
              overview.locked ? null : (
                <ButtonLink to={taxEntryNewPath(year)} size="sm">
                  <Icon name="plus" className="size-4" />
                  {t('taxSaver.entry.add')}
                </ButtonLink>
              )
            }
          >
            <div className="space-y-4">
              <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
                {overview.locked ? <LockedBadge /> : null}
                <span>
                  {t('taxSaver.year.entryCount', {
                    count: overview.entry_count,
                    max: overview.max_entries,
                  })}
                </span>
              </p>
              {overview.entry_count === 0 && overview.sources.length === 0 ? (
                <EmptyState
                  titleAs="h3"
                  icon="receipt"
                  title={t('taxSaver.categories.empty')}
                  description={t('taxSaver.categories.emptyBody')}
                />
              ) : null}
              <ul className="divide-y divide-line">
                {overview.categories.map((row) => (
                  <li key={row.category} className="py-5 first:pt-0 last:pb-0">
                    <CategorySummary row={row} year={year} />
                  </li>
                ))}
              </ul>
            </div>
          </Card>
          <SourcesCard overview={overview} />
        </div>
        <div className="space-y-6">
          <Card
            title={t('taxSaver.documents.title')}
            description={t('taxSaver.documents.description')}
          >
            <ul className="space-y-3">
              <li className="flex items-start gap-2">
                <Icon name="key" className="mt-1 size-4 shrink-0 text-fg-muted" />
                <span>
                  <TextLink to={taxRentReceiptsPath(year)}>{t('taxSaver.rent.link')}</TextLink>
                  <span className="block text-sm text-fg-muted">{t('taxSaver.rent.linkHelp')}</span>
                </span>
              </li>
              <li className="flex items-start gap-2">
                <Icon name="download" className="mt-1 size-4 shrink-0 text-fg-muted" />
                <span>
                  <TextLink to={taxProofPackPath(year)}>{t('taxSaver.pack.link')}</TextLink>
                  <span className="block text-sm text-fg-muted">{t('taxSaver.pack.linkHelp')}</span>
                </span>
              </li>
            </ul>
          </Card>
          <YearChoicesCard overview={overview} />
          <SettingsCard />
        </div>
      </div>
    </div>
  );
}

/**
 * Tax Saver year overview (WAVE3 §6.4): each section's total against the
 * year's limits, sources pulled from Loans and Investments to confirm, the
 * senior-citizen choices, the lock, links to rent receipts and the proof
 * pack, and the reminder settings. A tracker, not tax advice.
 */
export function TaxSaverPage() {
  const { t } = useI18n();
  const [params, setParams] = useSearchParams();
  useDocumentTitle(t('taxSaver.title'));
  const years = useTaxYears();
  const year = years.data ? chooseYear(years.data, yearParam(params.get('year'))) : null;
  const overview = useTaxYear(year);

  let content;
  if (years.isPending || years.isError) {
    content = (
      <TaxQueryState
        isPending={years.isPending}
        error={years.error}
        retrying={years.isFetching}
        onRetry={() => {
          void years.refetch();
        }}
        loadingLabel={t('taxSaver.year.loading')}
        errorTitle={t('taxSaver.year.error')}
      />
    );
  } else if (year === null) {
    content = (
      <EmptyState
        titleAs="h2"
        icon="calendar"
        title={t('taxSaver.unsupported.title')}
        description={t('taxSaver.unsupported.body')}
      />
    );
  } else if (overview.isPending || overview.isError) {
    content = (
      <TaxQueryState
        isPending={overview.isPending}
        error={overview.error}
        retrying={overview.isFetching}
        onRetry={() => {
          void overview.refetch();
        }}
        loadingLabel={t('taxSaver.year.loading')}
        errorTitle={t('taxSaver.year.error')}
        year={year}
      />
    );
  } else {
    content = <Overview key={year} overview={overview.data} />;
  }

  return (
    <>
      <PageHeader
        title={t('taxSaver.title')}
        description={t('taxSaver.description')}
        actions={
          years.data && year !== null ? (
            <div className="w-full sm:w-64">
              <YearPicker
                years={years.data}
                value={year}
                onChange={(next) => {
                  setParams({ year: String(next) });
                }}
              />
            </div>
          ) : null
        }
      />
      {content}
    </>
  );
}
