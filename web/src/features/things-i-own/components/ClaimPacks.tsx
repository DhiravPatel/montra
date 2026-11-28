import { type ReactNode, useState } from 'react';
import { useCurrentUser } from '@/shared/auth/AuthContext';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { Icon } from '@/shared/components/Icon';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { formatFileSize } from '@/shared/files/uploadChecks';
import { FormAlert } from '@/shared/forms/FormAlert';
import { formatDateTime, parseTimestamp } from '@/shared/formatting/dates';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi } from '../api';
import { ownedErrorMessage } from '../errors';
import { canShareFiles, downloadFromLink, PACK_FILENAME } from '../files';
import { claimPartLabel } from '../labels';
import type { OwnedClaimPack } from '../types';

/**
 * Download and Share for one claim pack. The pack has no link of its own:
 * each press asks for a fresh short-lived signed link (POST .../access).
 * Share hands the PDF to the share sheet when the browser can share files,
 * and downloads it otherwise.
 */
export function PackActions({ itemId, pack }: { itemId: string; pack: OwnedClaimPack }) {
  const { t } = useI18n();
  const [busy, setBusy] = useState<'download' | 'share' | null>(null);
  const [error, setError] = useState<string | null>(null);

  const run = async (mode: 'download' | 'share') => {
    if (busy) return;
    setBusy(mode);
    setError(null);
    try {
      const access = await ownedApi.packAccess(itemId, pack.id);
      const filename = access.filename || PACK_FILENAME;
      if (mode === 'share' && canShareFiles()) {
        try {
          const response = await fetch(access.url, { credentials: 'omit' });
          if (!response.ok) throw new Error('download failed');
          const blob = await response.blob();
          const file = new File([blob], filename, { type: 'application/pdf' });
          if (navigator.canShare({ files: [file] })) {
            await navigator.share({ files: [file], title: t('thingsIOwn.pack.shareTitle') });
            return;
          }
        } catch (failure) {
          // The person closed the share sheet: nothing else to do.
          if (failure instanceof DOMException && failure.name === 'AbortError') return;
        }
      }
      downloadFromLink(access.url, filename);
    } catch (failure) {
      setError(ownedErrorMessage(failure, t));
    } finally {
      setBusy(null);
    }
  };

  if (pack.expired) {
    return (
      <StatusBadge tone="neutral" icon="clock">
        {t('thingsIOwn.pack.expired')}
      </StatusBadge>
    );
  }
  return (
    <div className="space-y-2">
      <FormAlert message={error} />
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          loading={busy === 'download'}
          disabled={busy !== null}
          onClick={() => {
            void run('download');
          }}
        >
          <Icon name="download" className="size-4" />
          {t('thingsIOwn.pack.download')}
        </Button>
        <Button
          size="sm"
          variant="secondary"
          loading={busy === 'share'}
          disabled={busy !== null}
          onClick={() => {
            void run('share');
          }}
        >
          <Icon name="share" className="size-4" />
          {t('thingsIOwn.pack.share')}
        </Button>
      </div>
    </div>
  );
}

/** One pack: what it includes, when it was made and until when it can be downloaded. */
export function PackSummary({ pack }: { pack: OwnedClaimPack }) {
  const { t, formatLocale } = useI18n();
  const user = useCurrentUser();
  const created = parseTimestamp(pack.created_at);
  const expires = parseTimestamp(pack.expires_at);
  return (
    <div className="space-y-1">
      <p className="text-sm text-fg">
        {t('thingsIOwn.pack.includes', {
          parts: pack.parts.map((part) => t(claimPartLabel[part])).join(', '),
        })}
      </p>
      <p className="text-sm text-fg-muted">
        {created
          ? t('thingsIOwn.pack.created', {
              date: formatDateTime(created, formatLocale, user.timezone),
            })
          : null}
        {pack.size_bytes ? ` · ${formatFileSize(pack.size_bytes, formatLocale)}` : ''}
        {expires && !pack.expired
          ? ` · ${t('thingsIOwn.pack.until', { date: formatDateTime(expires, formatLocale, user.timezone) })}`
          : ''}
      </p>
    </div>
  );
}

/** Every claim pack made for this item, newest first. */
export function ClaimPacksCard({
  itemId,
  packs,
  action,
}: {
  itemId: string;
  packs: readonly OwnedClaimPack[];
  action?: ReactNode;
}) {
  const { t } = useI18n();
  return (
    <Card title={t('thingsIOwn.pack.listTitle')} actions={action}>
      {packs.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('thingsIOwn.pack.none')}</p>
      ) : (
        <ul className="space-y-4">
          {packs.map((pack) => (
            <li key={pack.id} className="space-y-2 border-b border-line pb-4 last:border-b-0">
              <PackSummary pack={pack} />
              <PackActions itemId={itemId} pack={pack} />
            </li>
          ))}
        </ul>
      )}
      <p className="mt-4 text-sm text-fg-muted">{t('thingsIOwn.pack.private')}</p>
    </Card>
  );
}
