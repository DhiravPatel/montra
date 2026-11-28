import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { hasErrorCode } from '@/shared/api/errors';
import { useToast } from '@/shared/components/toast/ToastContext';
import type { FileAccess } from '@/shared/files/preview';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi } from './api';
import { taxErrorMessage } from './errors';
import { downloadFromLink } from './format';
import { taxKeys } from './keys';

/**
 * Opens a proof in a new tab through a fresh short-lived link (links are
 * never kept). The tab opens inside the click so pop-up blockers allow it.
 */
export function useOpenProof() {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const [opening, setOpening] = useState<string | null>(null);
  const open = async (fileId: string) => {
    if (opening) return;
    const tab = window.open('', '_blank');
    if (tab) tab.opener = null;
    setOpening(fileId);
    try {
      const access = await taxApi.fileAccess(fileId);
      if (tab) tab.location.href = access.url;
      else window.location.assign(access.url);
    } catch (error) {
      tab?.close();
      toast.show({
        tone: 'danger',
        title: t('taxSaver.proof.openFailed'),
        description: taxErrorMessage(error, t, formatLocale),
      });
    } finally {
      setOpening(null);
    }
  };
  return { open, opening };
}

/** Downloads a generated document (PDF or CSV) through a fresh short-lived link. */
export function useDownloadDocument() {
  const { t, formatLocale } = useI18n();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState<string | null>(null);
  const download = async (
    id: string,
    file: 'pdf' | 'csv',
    fallbackName: string,
  ): Promise<FileAccess | null> => {
    if (busy) return null;
    setBusy(`${id}-${file}`);
    try {
      const access = await taxApi.documentAccess(id, file);
      downloadFromLink(access.url, access.filename || fallbackName);
      return access;
    } catch (error) {
      toast.show({
        tone: 'danger',
        title: t('taxSaver.documents.downloadFailed'),
        description: taxErrorMessage(error, t, formatLocale),
      });
      // 410: it expired meanwhile; reload the list so it says so.
      if (hasErrorCode(error, 'GONE'))
        void queryClient.invalidateQueries({ queryKey: taxKeys.all });
      return null;
    } finally {
      setBusy(null);
    }
  };
  return { download, busy };
}
