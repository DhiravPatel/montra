import { useState } from 'react';
import { useParams } from 'react-router';
import { Button, ButtonLink } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Fact, Facts } from '@/shared/components/Facts';
import { Icon } from '@/shared/components/Icon';
import { MoneyText } from '@/shared/components/MoneyText';
import { PageHeader } from '@/shared/components/PageHeader';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { TextLink } from '@/shared/components/TextLink';
import { taxCategoryPath, taxEntryEditPath, transactionPath } from '@/shared/config/paths';
import { formatDateTime, formatLocalDate, parseTimestamp } from '@/shared/formatting/dates';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi, useTaxEntry } from '../api';
import { EntryProofs } from '../components/EntryProofs';
import { LimitsNotice } from '../components/LimitsNotice';
import { LockedBadge, TaxQueryState } from '../components/States';
import { categoryLabel, checkupForLabel, eligibilityLabel } from '../labels';
import type { TaxEntryDetail } from '../types';
import { useEntryAction } from '../useTaxAction';

function EntryDetail({ entry }: { entry: TaxEntryDetail }) {
  const { t, formatLocale } = useI18n();
  const [removing, setRemoving] = useState(false);
  const remove = useEntryAction(
    () => taxApi.removeEntry(entry.id, entry.version),
    'taxSaver.entry.removed',
    () => {
      setRemoving(false);
    },
  );
  const removedAt = parseTimestamp(entry.removed_at);
  const canChange = !entry.removed && !entry.year_locked;
  return (
    <div className="space-y-6">
      <LimitsNotice limits={entry.limits} />
      <Card
        title={t('taxSaver.entry.detailsTitle')}
        actions={
          canChange ? (
            <div className="flex flex-wrap gap-2">
              <ButtonLink to={taxEntryEditPath(entry.id)} variant="secondary" size="sm">
                <Icon name="pencil" className="size-4" />
                {t('taxSaver.entry.edit')}
              </ButtonLink>
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  remove.clearError();
                  setRemoving(true);
                }}
              >
                <Icon name="trash" className="size-4" />
                {t('taxSaver.entry.remove')}
              </Button>
            </div>
          ) : null
        }
      >
        <div className="space-y-4">
          <p className="flex flex-wrap gap-2">
            {entry.year_locked ? <LockedBadge /> : null}
            {entry.removed ? (
              <StatusBadge tone="neutral" icon="archive">
                {t('taxSaver.entry.removedBadge')}
              </StatusBadge>
            ) : null}
            {entry.source === 'transaction' ? (
              <StatusBadge tone="info" icon="link">
                {t('taxSaver.entry.fromTransaction')}
              </StatusBadge>
            ) : null}
          </p>
          {entry.removed && removedAt ? (
            <p className="text-sm text-fg">
              {t('taxSaver.entry.removedOn', { date: formatDateTime(removedAt, formatLocale) })}
            </p>
          ) : null}
          <Facts>
            <Fact label={t('taxSaver.entry.amount')}>
              <MoneyText money={entry.amount} className="font-semibold" />
            </Fact>
            <Fact label={t('taxSaver.entry.category')}>
              <TextLink to={taxCategoryPath(entry.start_year, entry.category)}>
                {t(categoryLabel[entry.category])}
              </TextLink>
            </Fact>
            <Fact label={t('taxSaver.entry.date')}>
              {formatLocalDate(entry.date, formatLocale)}
            </Fact>
            <Fact label={t('taxSaver.entry.year')}>{t('taxSaver.fy', { fy: entry.fy })}</Fact>
            {entry.checkup_for ? (
              <Fact label={t('taxSaver.form.checkupFor')}>
                {t(checkupForLabel[entry.checkup_for])}
              </Fact>
            ) : null}
            {entry.donation_eligibility ? (
              <Fact label={t('taxSaver.form.eligibility')}>
                {t(eligibilityLabel[entry.donation_eligibility])}
              </Fact>
            ) : null}
            {entry.reference_last4 ? (
              <Fact label={t('taxSaver.form.reference')}>
                {t('taxSaver.entry.refShort', { last4: entry.reference_last4 })}
              </Fact>
            ) : null}
            {entry.transaction_id ? (
              <Fact label={t('taxSaver.form.transaction')}>
                <TextLink to={transactionPath(entry.transaction_id)}>
                  {t('taxSaver.entry.openTransaction')}
                </TextLink>
              </Fact>
            ) : null}
            {entry.notes ? (
              <Fact label={t('taxSaver.form.notes')}>
                <span className="whitespace-pre-wrap">{entry.notes}</span>
              </Fact>
            ) : null}
          </Facts>
        </div>
      </Card>
      <Card title={t('taxSaver.proof.title')} description={t('taxSaver.proof.description')}>
        <EntryProofs entry={entry} />
      </Card>
      <ConfirmDialog
        open={removing}
        onOpenChange={(open) => {
          if (!remove.pending) setRemoving(open);
        }}
        title={t('taxSaver.entry.removeTitle')}
        description={t('taxSaver.entry.removeBody', { name: entry.description })}
        confirmLabel={t('taxSaver.entry.remove')}
        pending={remove.pending}
        error={remove.error}
        onConfirm={() => {
          remove.run(undefined);
        }}
      />
    </div>
  );
}

/** One entry (WAVE3 §6.4): its details and proofs, with edit and remove until the year is locked. */
export function TaxEntryPage() {
  const { t } = useI18n();
  const { entryId = '' } = useParams();
  const entry = useTaxEntry(entryId);
  useDocumentTitle(entry.data?.description ?? t('taxSaver.entry.title'));
  return (
    <>
      <PageHeader
        title={entry.data?.description ?? t('taxSaver.entry.title')}
        description={
          entry.data ? (
            <TextLink to={taxCategoryPath(entry.data.start_year, entry.data.category)}>
              <Icon name="arrow-left" className="me-1 inline size-4" />
              {t('taxSaver.backToCategory', { category: t(categoryLabel[entry.data.category]) })}
            </TextLink>
          ) : undefined
        }
      />
      {entry.isPending || entry.isError ? (
        <TaxQueryState
          isPending={entry.isPending}
          error={entry.error}
          retrying={entry.isFetching}
          onRetry={() => {
            void entry.refetch();
          }}
          loadingLabel={t('taxSaver.entry.loading')}
          errorTitle={t('taxSaver.entry.error')}
          notFound
        />
      ) : (
        <EntryDetail entry={entry.data} />
      )}
    </>
  );
}
