import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { IconButton } from '@/shared/components/IconButton';
import { useToast } from '@/shared/components/toast/ToastContext';
import { formatFileSize } from '@/shared/files/uploadChecks';
import { useI18n } from '@/shared/i18n/I18nContext';
import { insuranceApi } from '../api';
import { insuranceErrorMessage } from '../errors';
import type { InsuranceDocument } from '../types';

/**
 * Opens a document in a new tab through a fresh short-lived link (links are
 * never kept). The tab opens inside the click so pop-up blockers allow it.
 */
function useOpenDocument() {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const [opening, setOpening] = useState<string | null>(null);
  const open = async (fileId: string) => {
    if (opening) return;
    const tab = window.open('', '_blank');
    if (tab) tab.opener = null;
    setOpening(fileId);
    try {
      const access = await insuranceApi.fileAccess(fileId);
      if (tab) tab.location.href = access.url;
      else window.location.assign(access.url);
    } catch (error) {
      tab?.close();
      toast.show({
        tone: 'danger',
        title: t('insurance.document.openFailed'),
        description: insuranceErrorMessage(error, t, formatLocale),
      });
    } finally {
      setOpening(null);
    }
  };
  return { open, opening };
}

/** Attached documents: open each through a fresh link, or detach one (the file stays yours). */
export function DocumentList({
  documents,
  onDetach,
  detaching,
}: {
  documents: readonly InsuranceDocument[];
  onDetach?: (fileId: string) => void;
  detaching?: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const { open, opening } = useOpenDocument();
  if (documents.length === 0) {
    return <p className="text-sm text-fg-muted">{t('insurance.document.none')}</p>;
  }
  return (
    <ul className="space-y-1">
      {documents.map((doc, index) => {
        const name = doc.name || t('insurance.document.unnamed', { number: index + 1 });
        return (
          <li key={doc.file_id} className="flex flex-wrap items-center gap-2 text-sm">
            <Button
              variant="ghost"
              size="sm"
              loading={opening === doc.file_id}
              aria-label={t('insurance.document.openNamed', { name })}
              onClick={() => {
                void open(doc.file_id);
              }}
            >
              {name}
            </Button>
            {doc.size_bytes ? (
              <span className="text-fg-muted">{formatFileSize(doc.size_bytes, formatLocale)}</span>
            ) : null}
            {onDetach ? (
              <IconButton
                icon="x"
                size="sm"
                label={t('insurance.document.detachNamed', { name })}
                disabled={detaching}
                onClick={() => {
                  onDetach(doc.file_id);
                }}
              />
            ) : null}
          </li>
        );
      })}
    </ul>
  );
}
