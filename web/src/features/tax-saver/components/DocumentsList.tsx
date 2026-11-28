import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { formatFileSize } from '@/shared/files/uploadChecks';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { documentKindLabel } from '../labels';
import type { TaxDocument } from '../types';
import { useDownloadDocument } from '../useOpenFile';

/**
 * Generated documents (rent receipts, proof packs), newest first. They are
 * private and expire; each download asks for a fresh short-lived link.
 */
export function DocumentsList({
  documents,
  emptyText,
}: {
  documents: readonly TaxDocument[];
  emptyText: string;
}) {
  const { t, formatLocale } = useI18n();
  const { download, busy } = useDownloadDocument();
  if (documents.length === 0) return <p className="text-fg-muted">{emptyText}</p>;
  return (
    <ul className="divide-y divide-line">
      {documents.map((document) => {
        const created = parseTimestamp(document.created_at);
        const expires = parseTimestamp(document.expires_at);
        const name = t('taxSaver.documents.item', {
          kind: t(documentKindLabel[document.kind]),
          date: created ? formatDateTime(created, formatLocale) : document.created_at,
        });
        const base = document.kind === 'rent_receipts' ? 'rent-receipts' : 'tax-proof-pack';
        return (
          <li key={document.id} className="space-y-2 py-3 first:pt-0 last:pb-0">
            <p className="font-semibold text-fg">{name}</p>
            <p className="text-sm text-fg-muted">
              {[
                t('taxSaver.fy', { fy: document.fy }),
                document.kind === 'rent_receipts'
                  ? t('taxSaver.documents.receipts', { count: document.receipt_count })
                  : null,
                document.pdf_size_bytes
                  ? formatFileSize(document.pdf_size_bytes, formatLocale)
                  : null,
                !document.expired && expires
                  ? t('taxSaver.documents.expires', {
                      date: formatDateTime(expires, formatLocale),
                    })
                  : null,
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
            {document.expired ? (
              <p className="text-sm text-fg-muted">{t('taxSaver.documents.expired')}</p>
            ) : (
              <div className="flex flex-wrap gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  loading={busy === `${document.id}-pdf`}
                  aria-label={t('taxSaver.documents.downloadPdfNamed', { name })}
                  onClick={() => {
                    void download(document.id, 'pdf', `${base}-${document.fy}.pdf`);
                  }}
                >
                  <Icon name="download" className="size-4" />
                  {t('taxSaver.documents.downloadPdf')}
                </Button>
                {document.has_csv ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    loading={busy === `${document.id}-csv`}
                    aria-label={t('taxSaver.documents.downloadCsvNamed', { name })}
                    onClick={() => {
                      void download(document.id, 'csv', `${base}-${document.fy}.csv`);
                    }}
                  >
                    <Icon name="table" className="size-4" />
                    {t('taxSaver.documents.downloadCsv')}
                  </Button>
                ) : null}
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
}
