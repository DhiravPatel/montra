import { useQueryClient } from '@tanstack/react-query';
import { useNavigate, useParams } from 'react-router';
import { Alert } from '@/shared/components/Alert';
import { PageHeader } from '@/shared/components/PageHeader';
import { useToast } from '@/shared/components/toast/ToastContext';
import { taxEntryPath } from '@/shared/config/paths';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { afterEntryWrite, taxApi, useTaxEntry } from '../api';
import { EntryForm } from '../components/EntryForm';
import { LimitsNotice } from '../components/LimitsNotice';
import { TaxQueryState } from '../components/States';
import { entryFormFrom, parseEntryUpdate } from '../entryForm';
import { isStaleTaxError, taxErrorMessage } from '../errors';
import { taxKeys } from '../keys';

/**
 * Edit an entry. The change carries the version the form was filled from:
 * an entry changed elsewhere answers 409 and the page reloads it.
 */
export function TaxEntryEditPage() {
  const { t, formatLocale } = useI18n();
  const { entryId = '' } = useParams();
  const navigate = useNavigate();
  const toast = useToast();
  const queryClient = useQueryClient();
  const entry = useTaxEntry(entryId);
  useDocumentTitle(t('taxSaver.entry.editTitle'));
  return (
    <>
      <PageHeader title={t('taxSaver.entry.editTitle')} />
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
        <div className="space-y-6">
          <LimitsNotice limits={entry.data.limits} />
          {entry.data.removed || entry.data.year_locked ? (
            <Alert tone="info" title={t('taxSaver.entry.cannotEdit')}>
              {entry.data.removed
                ? t('taxSaver.errors.entry_removed')
                : t('taxSaver.errors.tax_year_locked')}
            </Alert>
          ) : (
            <EntryForm
              key={entry.data.version}
              initial={entryFormFrom(entry.data, formatLocale)}
              limits={entry.data.limits}
              editing
              submitLabel={t('taxSaver.entry.save')}
              cancelTo={taxEntryPath(entry.data.id)}
              onSave={async (values) => {
                const { body, errors } = parseEntryUpdate(values, entry.data.version, {
                  locale: formatLocale,
                  t,
                  limits: entry.data.limits,
                });
                if (!body) return errors;
                try {
                  const saved = await taxApi.updateEntry(entry.data.id, body);
                  afterEntryWrite(queryClient, saved);
                  toast.show({ tone: 'success', title: t('taxSaver.entry.saved') });
                  void navigate(taxEntryPath(saved.id));
                  return null;
                } catch (failure) {
                  if (isStaleTaxError(failure)) {
                    // The form refills from the entry as it is now.
                    toast.show({
                      tone: 'warning',
                      title: taxErrorMessage(failure, t, formatLocale),
                    });
                    void queryClient.invalidateQueries({ queryKey: taxKeys.entry(entry.data.id) });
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
