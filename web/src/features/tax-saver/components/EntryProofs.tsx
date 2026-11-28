import { Button } from '@/shared/components/Button';
import { IconButton } from '@/shared/components/IconButton';
import { formatFileSize } from '@/shared/files/uploadChecks';
import { FormAlert } from '@/shared/forms/FormAlert';
import { useI18n } from '@/shared/i18n/I18nContext';
import { taxApi } from '../api';
import type { TaxEntry } from '../types';
import { useEntryAction } from '../useTaxAction';
import { useOpenProof } from '../useOpenFile';
import { ProofUpload } from './ProofUpload';

/** Up to this many proofs per entry (the API answers record_limit_reached past it). */
export const MAX_PROOFS = 10;

/**
 * An entry's proofs: open each through a fresh short-lived link, detach
 * one, or attach another (also in a locked year; never on a removed entry).
 */
export function EntryProofs({
  entry,
  headingLevel = 'h3',
}: {
  entry: Pick<TaxEntry, 'id' | 'version' | 'proofs' | 'removed' | 'description'>;
  headingLevel?: 'h2' | 'h3' | 'h4';
}) {
  const { t, formatLocale } = useI18n();
  const { open, opening } = useOpenProof();
  const attach = useEntryAction(
    (fileId: string) => taxApi.attachProof(entry.id, entry.version, fileId),
    'taxSaver.proof.attached',
  );
  const detach = useEntryAction(
    (fileId: string) => taxApi.detachProof(entry.id, entry.version, fileId),
    'taxSaver.proof.detached',
  );
  const Heading = headingLevel;
  return (
    <div className="space-y-2">
      <Heading className="text-sm font-semibold text-fg">
        {t('taxSaver.proof.heading', { count: entry.proofs.length })}
      </Heading>
      {entry.proofs.length === 0 ? (
        <p className="text-sm text-fg-muted">{t('taxSaver.proof.none')}</p>
      ) : (
        <ul className="space-y-1">
          {entry.proofs.map((proof, index) => {
            const name = proof.name || t('taxSaver.proof.unnamed', { number: index + 1 });
            return (
              <li key={proof.file_id} className="flex flex-wrap items-center gap-2 text-sm">
                <Button
                  variant="ghost"
                  size="sm"
                  loading={opening === proof.file_id}
                  aria-label={t('taxSaver.proof.openNamed', { name })}
                  onClick={() => {
                    void open(proof.file_id);
                  }}
                >
                  {name}
                </Button>
                {proof.size_bytes ? (
                  <span className="text-fg-muted">
                    {formatFileSize(proof.size_bytes, formatLocale)}
                  </span>
                ) : null}
                {!entry.removed ? (
                  <IconButton
                    icon="x"
                    size="sm"
                    label={t('taxSaver.proof.detachNamed', { name })}
                    disabled={detach.pending}
                    onClick={() => {
                      detach.run(proof.file_id);
                    }}
                  />
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
      <FormAlert message={detach.error} />
      {!entry.removed && entry.proofs.length < MAX_PROOFS ? (
        <ProofUpload
          label={t('taxSaver.proof.attach')}
          error={attach.error}
          disabled={attach.pending}
          onUploaded={(file) => {
            attach.run(file.id);
          }}
        />
      ) : null}
    </div>
  );
}
