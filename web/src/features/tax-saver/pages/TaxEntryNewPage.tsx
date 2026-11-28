import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router';
import { newIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { PageHeader } from '@/shared/components/PageHeader';
import { useToast } from '@/shared/components/toast/ToastContext';
import { taxCategoryPath, taxEntryPath, taxYearPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterEntryWrite, taxApi, useTaxYear } from '../api';
import { EntryForm } from '../components/EntryForm';
import { LimitsNotice } from '../components/LimitsNotice';
import { LockedBadge, TaxNotFound, TaxQueryState } from '../components/States';
import { yearParam } from '../years';
import { emptyEntryForm, parseNewEntry } from '../entryForm';
import { isStaleTaxError } from '../errors';
import { taxKeys } from '../keys';
import { isTaxCategory } from '../labels';

/**
 * Add a Tax Saver entry (WAVE3 §6.2): by hand or from a transaction, with
 * optional proofs. One Idempotency-Key for the whole form session: a retry
 * after a lost response returns the entry already added.
 */
export function TaxEntryNewPage() {
  const { t, formatLocale } = useI18n();
  const params = useParams();
  const [search] = useSearchParams();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [key] = useState(newIdempotencyKey);
  const year = yearParam(params.year ?? null);
  const category = search.get('category') ?? '';
  // Opened from a paid insurance premium: the transaction is chosen, nothing is added until saved.
  const transactionId = /^[0-9a-f-]{36}$/i.test(search.get('transaction_id') ?? '')
    ? (search.get('transaction_id') ?? '')
    : '';
  const overview = useTaxYear(year);
  useDocumentTitle(t('taxSaver.entry.newTitle'));

  if (year === null) {
    return (
      <>
        <PageHeader title={t('taxSaver.entry.newTitle')} />
        <TaxNotFound />
      </>
    );
  }
  const cancelTo = isTaxCategory(category) ? taxCategoryPath(year, category) : taxYearPath(year);
  return (
    <>
      <PageHeader
        title={t('taxSaver.entry.newTitle')}
        description={t('taxSaver.entry.newDescription')}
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
          {overview.data.locked ? (
            <Alert tone="info" title={t('taxSaver.entries.lockedTitle')}>
              <p className="flex flex-wrap items-center gap-2">
                <LockedBadge />
                {t('taxSaver.entries.lockedNote')}
              </p>
            </Alert>
          ) : (
            <EntryForm
              initial={emptyEntryForm(category, transactionId)}
              limits={overview.data.limits}
              submitLabel={t('taxSaver.entry.addSubmit')}
              cancelTo={cancelTo}
              onSave={async (values, proofIds) => {
                const { body, errors } = parseNewEntry(values, proofIds, {
                  locale: formatLocale,
                  t,
                  limits: overview.data.limits,
                });
                if (!body) return errors;
                try {
                  const entry = await taxApi.createEntry(year, body, key);
                  afterEntryWrite(queryClient, entry);
                  toast.show({ tone: 'success', title: t('taxSaver.entry.added') });
                  void navigate(taxEntryPath(entry.id));
                  return null;
                } catch (failure) {
                  // Locked (or unlocked) elsewhere: reload, so the page shows the year as it is.
                  if (isStaleTaxError(failure)) {
                    void queryClient.invalidateQueries({ queryKey: taxKeys.all });
                  }
                  throw failure;
                }
              }}
            />
          )}
        </div>
      )}
    </>
  );
}
