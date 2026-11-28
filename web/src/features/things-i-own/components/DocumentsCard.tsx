import { useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Card } from '@/shared/components/Card';
import { ConfirmDialog } from '@/shared/components/ConfirmDialog';
import { Icon } from '@/shared/components/Icon';
import { Select } from '@/shared/components/Select';
import { StatusBadge } from '@/shared/components/StatusBadge';
import { useI18n } from '@/shared/i18n/I18nContext';
import { ownedApi } from '../api';
import { documentKindLabel, PAPER_KINDS } from '../labels';
import type { OwnedDocument, OwnedDocumentKind, OwnedItemDetail } from '../types';
import { useOpenFile } from '../useOpenFile';
import { useItemAction } from './useItemAction';
import { ItemPhoto } from './ItemPhoto';
import { UploadButton } from './UploadButton';

function documentName(document: OwnedDocument, fallback: string): string {
  return document.filename ?? fallback;
}

/** Photos, the invoice, warranty card and job cards (private files; signed links only). */
export function DocumentsCard({ item, editable }: { item: OwnedItemDetail; editable: boolean }) {
  const { t } = useI18n();
  const files = useOpenFile();
  const [paperKind, setPaperKind] = useState<OwnedDocumentKind>('invoice');
  const [removing, setRemoving] = useState<OwnedDocument | null>(null);
  const attach = useItemAction(
    item.id,
    (input: { fileId: string; kind: OwnedDocumentKind }) =>
      ownedApi.addDocument(item.id, item.version, { file_id: input.fileId, kind: input.kind }),
    'thingsIOwn.document.added',
  );
  const remove = useItemAction(
    item.id,
    (document: OwnedDocument) => ownedApi.removeDocument(item.id, document.file_id, item.version),
    'thingsIOwn.document.removed',
    () => {
      setRemoving(null);
    },
  );
  const photos = item.documents.filter((document) => document.kind === 'photo');
  const papers = item.documents.filter((document) => document.kind !== 'photo');

  return (
    <Card title={t('thingsIOwn.document.title')} description={t('thingsIOwn.document.description')}>
      <div className="space-y-6">
        {attach.error ? (
          <p role="alert" className="text-sm text-danger">
            {attach.error}
          </p>
        ) : null}
        <section aria-labelledby="owned-photos" className="space-y-3">
          <h3 id="owned-photos" className="text-sm font-semibold text-fg">
            {t('thingsIOwn.document.photos')}
          </h3>
          {photos.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('thingsIOwn.document.noPhotos')}</p>
          ) : (
            <ul className="flex flex-wrap gap-3">
              {photos.map((photo, index) => (
                <li key={photo.file_id} className="space-y-1">
                  <ItemPhoto
                    fileId={photo.status === 'ready' ? photo.file_id : undefined}
                    name={t('thingsIOwn.document.photoNumber', {
                      name: item.name,
                      count: index + 1,
                    })}
                    className="size-24"
                  />
                  {editable ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        remove.reset();
                        setRemoving(photo);
                      }}
                    >
                      <Icon name="trash" className="size-4" />
                      <span className="sr-only">
                        {t('thingsIOwn.document.removePhoto', { count: index + 1 })}
                      </span>
                    </Button>
                  ) : null}
                </li>
              ))}
            </ul>
          )}
          {editable ? (
            <UploadButton
              purpose="owned_item_photo"
              label={t('thingsIOwn.form.addPhoto')}
              help={t('thingsIOwn.form.photoHelp')}
              disabled={attach.pending}
              onUploaded={(file) => {
                attach.run({ fileId: file.id, kind: 'photo' });
              }}
            />
          ) : null}
        </section>
        <section aria-labelledby="owned-papers" className="space-y-3">
          <h3 id="owned-papers" className="text-sm font-semibold text-fg">
            {t('thingsIOwn.document.papers')}
          </h3>
          {papers.length === 0 ? (
            <p className="text-sm text-fg-muted">{t('thingsIOwn.document.noPapers')}</p>
          ) : (
            <ul className="space-y-2">
              {papers.map((paper) => {
                const name = documentName(paper, t(documentKindLabel[paper.kind]));
                return (
                  <li
                    key={paper.file_id}
                    className="flex flex-wrap items-center gap-3 rounded-lg bg-surface-muted px-4 py-3"
                  >
                    <Icon name="file-text" className="size-4 text-fg-muted" />
                    <span className="min-w-0 flex-1">
                      <span className="block font-semibold text-fg">
                        {t(documentKindLabel[paper.kind])}
                      </span>
                      <span className="block text-sm break-all text-fg-muted">{name}</span>
                    </span>
                    {paper.status === 'ready' ? (
                      <Button
                        variant="secondary"
                        size="sm"
                        loading={files.opening === paper.file_id}
                        onClick={() => {
                          void files.open(paper.file_id);
                        }}
                      >
                        <Icon name="external-link" className="size-4" />
                        {t('thingsIOwn.document.open', { name })}
                      </Button>
                    ) : (
                      <StatusBadge tone="info" icon="clock">
                        {t('thingsIOwn.document.notReady')}
                      </StatusBadge>
                    )}
                    {editable ? (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                          remove.reset();
                          setRemoving(paper);
                        }}
                      >
                        <Icon name="trash" className="size-4" />
                        {t('thingsIOwn.document.remove', { name })}
                      </Button>
                    ) : null}
                  </li>
                );
              })}
            </ul>
          )}
          {editable ? (
            <div className="space-y-3">
              <Select
                label={t('thingsIOwn.form.paperKind')}
                options={PAPER_KINDS.map((kind) => ({
                  value: kind,
                  label: t(documentKindLabel[kind]),
                }))}
                value={paperKind}
                onChange={(event) => {
                  const kind = PAPER_KINDS.find((value) => value === event.target.value);
                  if (kind) setPaperKind(kind);
                }}
              />
              <UploadButton
                purpose="owned_item_document"
                label={t('thingsIOwn.form.addPaper')}
                help={t('thingsIOwn.form.paperHelp')}
                disabled={attach.pending}
                onUploaded={(file) => {
                  attach.run({ fileId: file.id, kind: paperKind });
                }}
              />
            </div>
          ) : null}
        </section>
      </div>
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={t('thingsIOwn.document.removeTitle')}
        description={t('thingsIOwn.document.removeBody')}
        confirmLabel={t('thingsIOwn.document.removeConfirm')}
        pending={remove.pending}
        error={remove.error}
        onConfirm={() => {
          if (removing) remove.run(removing);
        }}
      />
    </Card>
  );
}
