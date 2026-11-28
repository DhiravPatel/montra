import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useParams } from 'react-router';
import { useIdempotencyKey } from '@/shared/api/idempotency';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Checkbox } from '@/shared/components/Checkbox';
import { Icon } from '@/shared/components/Icon';
import { PageHeader } from '@/shared/components/PageHeader';
import { TextLink } from '@/shared/components/TextLink';
import { useToast } from '@/shared/components/toast/ToastContext';
import { taxYearPath } from '@/shared/config/paths';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useDocumentTitle } from '@/shared/hooks/useDocumentTitle';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi, useTaxDocuments } from '../api';
import { DocumentsList } from '../components/DocumentsList';
import { LimitsNotice } from '../components/LimitsNotice';
import { TaxNotFound, TaxQueryState } from '../components/States';
import { yearParam } from '../years';
import { taxErrorMessage } from '../errors';
import { taxKeys } from '../keys';
import type { TaxDocument } from '../types';
import { useDownloadDocument } from '../useOpenFile';

function ExportForm({ year }: { year: number }) {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const { download } = useDownloadDocument();
  const { key, renew } = useIdempotencyKey();
  const [includeProofs, setIncludeProofs] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [made, setMade] = useState<TaxDocument | null>(null);
  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (saving) return;
        setError(null);
        setMade(null);
        setSaving(true);
        taxApi
          .proofPack(year, includeProofs, key)
          .then((document) => {
            renew();
            setMade(document);
            void queryClient.invalidateQueries({ queryKey: taxKeys.documents(year) });
            toast.show({ tone: 'success', title: t('taxSaver.pack.made') });
          })
          .catch((failure: unknown) => {
            setError(taxErrorMessage(failure, t, formatLocale));
          })
          .finally(() => {
            setSaving(false);
          });
      }}
    >
      <FormAlert message={error} />
      {made ? (
        <Alert tone="success" title={t('taxSaver.pack.made')} live="polite">
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              onClick={() => {
                void download(made.id, 'pdf', `tax-proof-pack-${made.fy}.pdf`);
              }}
            >
              <Icon name="download" className="size-4" />
              {t('taxSaver.documents.downloadPdf')}
            </Button>
            {made.has_csv ? (
              <Button
                size="sm"
                variant="secondary"
                onClick={() => {
                  void download(made.id, 'csv', `tax-proof-pack-${made.fy}.csv`);
                }}
              >
                <Icon name="table" className="size-4" />
                {t('taxSaver.documents.downloadCsv')}
              </Button>
            ) : null}
          </div>
        </Alert>
      ) : null}
      <Checkbox
        label={t('taxSaver.pack.includeProofs')}
        description={t('taxSaver.pack.includeProofsHelp')}
        checked={includeProofs}
        onChange={(event) => {
          setIncludeProofs(event.target.checked);
        }}
      />
      <Button type="submit" loading={saving}>
        <Icon name="download" className="size-4" />
        {t('taxSaver.pack.submit')}
      </Button>
    </form>
  );
}

/**
 * Proof pack export (WAVE3 §6.2): a PDF and a CSV of the year's entries and
 * confirmed pulled amounts, optionally with the proof files, for the
 * employer's investment declaration. Private and expiring.
 */
export function TaxProofPackPage() {
  const { t } = useI18n();
  const params = useParams();
  const year = yearParam(params.year ?? null);
  const documents = useTaxDocuments(year);
  useDocumentTitle(t('taxSaver.pack.title'));
  if (year === null) {
    return (
      <>
        <PageHeader title={t('taxSaver.pack.title')} />
        <TaxNotFound />
      </>
    );
  }
  return (
    <>
      <PageHeader
        title={t('taxSaver.pack.title')}
        description={
          <TextLink to={taxYearPath(year)}>
            <Icon name="arrow-left" className="me-1 inline size-4" />
            {t('taxSaver.backToYear', { fy: documents.data?.limits.fy ?? String(year) })}
          </TextLink>
        }
      />
      {documents.isPending || documents.isError ? (
        <TaxQueryState
          isPending={documents.isPending}
          error={documents.error}
          retrying={documents.isFetching}
          onRetry={() => {
            void documents.refetch();
          }}
          loadingLabel={t('taxSaver.documents.loading')}
          errorTitle={t('taxSaver.documents.error')}
          year={year}
        />
      ) : (
        <div className="space-y-6">
          <LimitsNotice limits={documents.data.limits} />
          <Card title={t('taxSaver.pack.formTitle')} description={t('taxSaver.pack.description')}>
            <ExportForm year={year} />
          </Card>
          <Card title={t('taxSaver.documents.listTitle')}>
            <DocumentsList
              documents={documents.data.documents}
              emptyText={t('taxSaver.documents.none')}
            />
          </Card>
        </div>
      )}
    </>
  );
}
