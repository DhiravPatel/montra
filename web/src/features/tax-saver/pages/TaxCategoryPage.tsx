import { useState } from 'react';
import { Link, useParams } from 'react-router';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { EmptyState } from '@/shared/components/states';
import { TextLink } from '@/shared/components/TextLink';
import {
  taxEntryEditPath,
  taxEntryNewPath,
  taxEntryPath,
  taxYearPath,
} from '@/shared/config/paths';
import { formatLocalDate } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi, useTaxEntries, useTaxYear } from '../api';
import { CategorySummary } from '../components/CategorySummary';
import { EntryProofs } from '../components/EntryProofs';
import { LimitsNotice } from '../components/LimitsNotice';
import { LockedBadge, TaxNotFound, TaxQueryState, YearLimits } from '../components/States';
import { yearParam } from '../years';
import { categoryLabel, checkupForLabel, eligibilityLabel, isTaxCategory } from '../labels';
import type { TaxCategory, TaxEntry } from '../types';
import { useEntryAction } from '../useTaxAction';

function EntryItem({
  entry,
  locked,
  onRemove,
}: {
  entry: TaxEntry;
  locked: boolean;
  onRemove: (entry: TaxEntry) => void;
}) {
  const { t, formatLocale } = useI18n();
  const details = [
    formatLocalDate(entry.date, formatLocale),
    entry.checkup_for ? t(checkupForLabel[entry.checkup_for]) : null,
    entry.donation_eligibility ? t(eligibilityLabel[entry.donation_eligibility]) : null,
    entry.reference_last4 ? t('taxSaver.entry.refShort', { last4: entry.reference_last4 }) : null,
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <li className="space-y-3 py-4 first:pt-0 last:pb-0">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1">
          <h3 className="font-semibold text-fg">
            <Link to={taxEntryPath(entry.id)} className="underline-offset-4 hover:underline">
              {entry.description}
            </Link>
          </h3>
          <p className="text-sm text-fg-muted">{details}</p>
          <p className="flex flex-wrap gap-2">
            {entry.source === 'transaction' ? (
              <StatusBadge tone="info" icon="link">
                {t('taxSaver.entry.fromTransaction')}
              </StatusBadge>
            ) : null}
            {entry.removed ? (
              <StatusBadge tone="neutral" icon="archive">
                {t('taxSaver.entry.removedBadge')}
              </StatusBadge>
            ) : null}
          </p>
        </div>
        <MoneyText money={entry.amount} className="shrink-0 font-semibold text-fg" />
      </div>
      <EntryProofs entry={entry} headingLevel="h4" />
      {!entry.removed && !locked ? (
        <div className="flex flex-wrap gap-2">
          <ButtonLink
            to={taxEntryEditPath(entry.id)}
            variant="secondary"
            size="sm"
            aria-label={t('taxSaver.entry.editNamed', { name: entry.description })}
          >
            <Icon name="pencil" className="size-4" />
            {t('taxSaver.entry.edit')}
          </ButtonLink>
          <Button
            variant="secondary"
            size="sm"
            aria-label={t('taxSaver.entry.removeNamed', { name: entry.description })}
            onClick={() => {
              onRemove(entry);
            }}
          >
            <Icon name="trash" className="size-4" />
            {t('taxSaver.entry.remove')}
          </Button>
        </div>
      ) : null}
    </li>
  );
}

function EntriesCard({
  year,
  category,
  locked,
}: {
  year: number;
  category: TaxCategory;
  locked: boolean;
}) {
  const { t } = useI18n();
  const [showRemoved, setShowRemoved] = useState(false);
  const [removing, setRemoving] = useState<TaxEntry | null>(null);
  const entries = useTaxEntries(year, category, showRemoved);
  const remove = useEntryAction(
    (entry: TaxEntry) => taxApi.removeEntry(entry.id, entry.version),
    'taxSaver.entry.removed',
    () => {
      setRemoving(null);
    },
  );
  let content;
  if (entries.isPending || entries.isError) {
    content = (
      <TaxQueryState
        isPending={entries.isPending}
        error={entries.error}
        retrying={entries.isFetching}
        onRetry={() => {
          void entries.refetch();
        }}
        loadingLabel={t('taxSaver.entries.loading')}
        errorTitle={t('taxSaver.entries.error')}
        titleAs="h3"
      />
    );
  } else if (entries.data.entries.length === 0) {
    content = (
      <EmptyState
        titleAs="h3"
        icon="receipt"
        title={t('taxSaver.entries.empty')}
        description={locked ? t('taxSaver.entries.emptyLocked') : t('taxSaver.entries.emptyBody')}
        action={
          locked ? undefined : (
            <ButtonLink to={taxEntryNewPath(year, category)}>{t('taxSaver.entry.add')}</ButtonLink>
          )
        }
      />
    );
  } else {
    content = (
      <ul className="divide-y divide-line">
        {entries.data.entries.map((entry) => (
          <EntryItem
            key={entry.id}
            entry={entry}
            locked={locked}
            onRemove={(next) => {
              remove.clearError();
              setRemoving(next);
            }}
          />
        ))}
      </ul>
    );
  }
  return (
    <Card
      title={t('taxSaver.entries.title')}
      actions={
        locked ? null : (
          <ButtonLink to={taxEntryNewPath(year, category)} size="sm">
            <Icon name="plus" className="size-4" />
            {t('taxSaver.entry.add')}
          </ButtonLink>
        )
      }
    >
      <div className="space-y-4">
        {locked ? (
          <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
            <LockedBadge />
            {t('taxSaver.entries.lockedNote')}
          </p>
        ) : null}
        <Checkbox
          label={t('taxSaver.entries.showRemoved')}
          checked={showRemoved}
          onChange={(event) => {
            setShowRemoved(event.target.checked);
          }}
        />
        {content}
      </div>
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open && !remove.pending) setRemoving(null);
        }}
        title={t('taxSaver.entry.removeTitle')}
        description={t('taxSaver.entry.removeBody', { name: removing?.description ?? '' })}
        confirmLabel={t('taxSaver.entry.remove')}
        pending={remove.pending}
        error={remove.error}
        onConfirm={() => {
          if (removing) remove.run(removing);
        }}
      />
    </Card>
  );
}

/**
 * One category of a year (WAVE3 §6.4 "Section detail"): its total against
 * the limit, and its entries with their proofs. Entries can be added,
 * edited and removed until the year is locked; proofs can always be
 * attached.
 */
export function TaxCategoryPage() {
  const { t } = useI18n();
  const params = useParams();
  const year = yearParam(params.year ?? null);
  const category = isTaxCategory(params.category) ? params.category : null;
  const overview = useTaxYear(year !== null && category !== null ? year : null);
  const name = category ? t(categoryLabel[category]) : t('taxSaver.notFound');
  useDocumentTitle(name);

  if (year === null || category === null) {
    return (
      <>
        <PageHeader title={t('taxSaver.notFound')} />
        <div className="space-y-6">
          {year !== null ? <YearLimits year={year} /> : null}
          <TaxNotFound />
        </div>
      </>
    );
  }
  const row = overview.data?.categories.find((item) => item.category === category);
  return (
    <>
      <PageHeader
        title={name}
        description={
          <TextLink to={taxYearPath(year)}>
            <Icon name="arrow-left" className="me-1 inline size-4" />
            {t('taxSaver.backToYear', { fy: overview.data?.limits.fy ?? String(year) })}
          </TextLink>
        }
      />
      {overview.isPending || overview.isError ? (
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
      ) : (
        <div className="space-y-6">
          <LimitsNotice limits={overview.data.limits} />
          {row ? (
            <Card>
              <CategorySummary row={row} year={year} link={false} headingLevel="h2" />
            </Card>
          ) : null}
          <EntriesCard year={year} category={category} locked={overview.data.locked} />
        </div>
      )}
    </>
  );
}
