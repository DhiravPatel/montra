import { type ChangeEvent, useEffect, useId, useRef, useState } from 'react';
import { Alert } from '@/shared/components/Alert';
import { Button } from '@/shared/components/Button';
import { buttonClasses } from '@/shared/components/buttonStyles';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { Skeleton } from '@/shared/components/Skeleton';
import { Spinner } from '@/shared/components/Spinner';
import { TextArea } from '@/shared/components/TextArea';
import { formatFileSize } from '@/shared/files/uploadChecks';
import { useI18n } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { ALT_TEXT_MAX, MAX_POST_IMAGES, MEDIA_POLICY, useCommunityImage } from '../media';
import type { ImageDraft, ImageDrafts } from './useImageDrafts';

type FocusTarget = { key: string; action: 'earlier' | 'later' } | 'add' | null;

/**
 * Images for a post (composer and edit form): "Add images" picks up to four
 * JPEG, PNG or WebP files, each uploaded at once with its own progress,
 * error and retry. Each image has alt text (encouraged, never required),
 * Move earlier / Move later buttons (no dragging needed) and Remove.
 */
export function PostImagesEditor({
  images,
  error,
  disabled = false,
}: {
  images: ImageDrafts;
  /** A problem with the list as a whole (e.g. too many images). */
  error?: string | null | undefined;
  disabled?: boolean;
}) {
  const { t, formatLocale } = useI18n();
  const helpId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLOListElement>(null);
  // Where keyboard focus goes after the list re-renders (moving or removing an image).
  const pendingFocus = useRef<FocusTarget>(null);
  const [announcement, setAnnouncement] = useState('');
  const { drafts } = images;
  const count = drafts.length;

  // Moving or removing an image re-renders the list: keep keyboard focus where the person was.
  useEffect(() => {
    const focusTarget = pendingFocus.current;
    if (!focusTarget) return;
    pendingFocus.current = null;
    if (focusTarget === 'add') {
      (inputRef.current ?? listRef.current)?.focus();
      return;
    }
    const item = listRef.current?.querySelector<HTMLElement>(
      `[data-image-key="${CSS.escape(focusTarget.key)}"]`,
    );
    const wanted = item?.querySelector<HTMLButtonElement>(
      `[data-action="${focusTarget.action}"]:not(:disabled)`,
    );
    const other = item?.querySelector<HTMLButtonElement>(
      '[data-action="earlier"]:not(:disabled), [data-action="later"]:not(:disabled)',
    );
    (wanted ?? other)?.focus();
  });

  const onPick = (event: ChangeEvent<HTMLInputElement>) => {
    images.add(Array.from(event.target.files ?? []));
    // Allow picking the same file again after removing it.
    event.target.value = '';
  };

  const move = (draft: ImageDraft, index: number, offset: -1 | 1) => {
    images.move(draft.key, offset);
    setAnnouncement(
      t('communities.media.moved', { position: index + offset + 1, count: drafts.length }),
    );
    pendingFocus.current = { key: draft.key, action: offset < 0 ? 'earlier' : 'later' };
  };

  const remove = (draft: ImageDraft, index: number) => {
    images.remove(draft.key);
    setAnnouncement(t('communities.media.removed', { number: index + 1 }));
    pendingFocus.current = 'add';
  };

  return (
    <fieldset className="space-y-3" aria-describedby={helpId}>
      <legend className="mb-1 text-sm font-medium text-fg">
        {t('communities.media.legend')}{' '}
        <span className="font-normal text-fg-muted">({t('common.optional')})</span>
      </legend>
      <p id={helpId} className="text-sm text-fg-muted">
        {t('communities.media.help', {
          max: MAX_POST_IMAGES,
          size: formatFileSize(MEDIA_POLICY.maxBytes, formatLocale),
        })}
      </p>
      {images.rejected.length > 0 ? (
        <Alert tone="warning" live="assertive" title={t('communities.media.rejectedTitle')}>
          <ul className="list-disc space-y-1 ps-5">
            {images.rejected.map((problem) => (
              <li key={problem}>{problem}</li>
            ))}
          </ul>
        </Alert>
      ) : null}
      {error ? (
        <p role="alert" className="flex items-start gap-1.5 text-sm font-medium text-danger">
          <Icon name="alert-circle" className="mt-0.5 size-4 shrink-0" />
          <span>
            <span className="sr-only">{t('common.errorPrefix')} </span>
            {error}
          </span>
        </p>
      ) : null}
      {count > 0 ? (
        <ol
          ref={listRef}
          tabIndex={-1}
          aria-label={t('communities.media.listLabel', { count })}
          className="space-y-3 outline-none"
        >
          {drafts.map((draft, index) => (
            <DraftItem
              key={draft.key}
              draft={draft}
              index={index}
              count={count}
              disabled={disabled}
              onMove={(offset) => {
                move(draft, index, offset);
              }}
              onRemove={() => {
                remove(draft, index);
              }}
              onRetry={() => {
                images.retry(draft.key);
              }}
              onAltChange={(alt) => {
                images.setAlt(draft.key, alt);
              }}
            />
          ))}
        </ol>
      ) : null}
      <div className="flex flex-wrap items-center gap-3">
        {images.full ? null : (
          <label
            className={buttonClasses(
              'secondary',
              'sm',
              cx(
                'cursor-pointer has-[:focus-visible]:outline-3 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-focus',
                disabled && 'pointer-events-none opacity-60',
              ),
            )}
          >
            <Icon name="image" className="size-4" />
            {count === 0 ? t('communities.media.add') : t('communities.media.addMore')}
            <input
              ref={inputRef}
              type="file"
              multiple
              accept={MEDIA_POLICY.accept}
              className="sr-only"
              aria-describedby={helpId}
              disabled={disabled}
              onChange={onPick}
            />
          </label>
        )}
        <p className="text-sm text-fg-muted">
          {t('communities.media.count', { count, max: MAX_POST_IMAGES })}
        </p>
      </div>
      <p className="sr-only" role="status" aria-live="polite">
        {announcement}
      </p>
    </fieldset>
  );
}

function DraftItem({
  draft,
  index,
  count,
  disabled,
  onMove,
  onRemove,
  onRetry,
  onAltChange,
}: {
  draft: ImageDraft;
  index: number;
  count: number;
  disabled: boolean;
  onMove: (offset: -1 | 1) => void;
  onRemove: () => void;
  onRetry: () => void;
  onAltChange: (alt: string) => void;
}) {
  const { t, formatLocale } = useI18n();
  const number = index + 1;
  const name = t('communities.media.imageOf', { number, count });
  const statusText =
    draft.state === 'uploading'
      ? t('communities.media.state.uploading')
      : draft.state === 'failed'
        ? t('communities.media.state.failed')
        : draft.file
          ? t('communities.media.state.uploaded')
          : t('communities.media.state.onPost');
  const showAltPrompt = draft.state !== 'failed' && !draft.alt.trim() && !draft.altError;
  return (
    <li
      data-image-key={draft.key}
      className="flex flex-col gap-3 rounded-lg bg-surface-muted p-3 sm:flex-row"
    >
      <div className="relative size-24 shrink-0 overflow-hidden rounded-md bg-surface ring-1 ring-line">
        <DraftThumbnail draft={draft} />
        {draft.state === 'uploading' ? (
          <span className="absolute inset-0 flex items-center justify-center bg-surface/70">
            <Spinner size="sm" />
          </span>
        ) : null}
      </div>
      <div className="min-w-0 flex-1 space-y-2">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div className="min-w-0">
            <p className="text-sm font-medium text-fg">{name}</p>
            <p className="text-sm break-all text-fg-muted">
              {[
                draft.file
                  ? `${draft.file.name} · ${formatFileSize(draft.file.size, formatLocale)}`
                  : null,
                statusText,
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
          </div>
          <div className="flex shrink-0 gap-1">
            <IconButton
              icon="arrow-up"
              size="sm"
              data-action="earlier"
              label={t('communities.media.moveEarlier', { number })}
              disabled={disabled || index === 0}
              onClick={() => {
                onMove(-1);
              }}
            />
            <IconButton
              icon="arrow-down"
              size="sm"
              data-action="later"
              label={t('communities.media.moveLater', { number })}
              disabled={disabled || index === count - 1}
              onClick={() => {
                onMove(1);
              }}
            />
            <IconButton
              icon="trash"
              size="sm"
              label={t('communities.media.remove', { number })}
              disabled={disabled}
              onClick={onRemove}
            />
          </div>
        </div>
        {draft.error ? (
          <div className="flex flex-wrap items-center gap-2">
            <p role="alert" className="flex items-start gap-1.5 text-sm font-medium text-danger">
              <Icon name="alert-circle" className="mt-0.5 size-4 shrink-0" />
              <span>
                <span className="sr-only">{t('common.errorPrefix')} </span>
                {draft.error}
              </span>
            </p>
            {draft.state === 'failed' && draft.file ? (
              <Button
                variant="secondary"
                size="sm"
                aria-label={t('communities.media.retryNamed', { number })}
                disabled={disabled}
                onClick={onRetry}
              >
                <Icon name="refresh" className="size-4" />
                {t('common.retry')}
              </Button>
            ) : null}
          </div>
        ) : null}
        <TextArea
          label={t('communities.media.altLabel', { number })}
          help={
            showAltPrompt ? (
              <span className="flex items-start gap-1.5">
                <Icon name="info" className="mt-0.5 size-4 shrink-0" />
                <span>{t('communities.media.altPrompt')}</span>
              </span>
            ) : (
              t('communities.media.altHelp', { max: ALT_TEXT_MAX })
            )
          }
          optional
          rows={2}
          maxLength={ALT_TEXT_MAX}
          value={draft.alt}
          error={draft.altError ?? undefined}
          disabled={disabled}
          onChange={(event) => {
            onAltChange(event.target.value);
          }}
        />
      </div>
    </li>
  );
}

/** The picked file as read locally, or an image already on the post (loaded through its link). */
function DraftThumbnail({ draft }: { draft: ImageDraft }) {
  const preview = useCommunityImage(draft.fileId ?? '', !draft.file && Boolean(draft.fileId));
  const src = draft.localSrc ?? preview.data?.src ?? null;
  if (src) {
    // Decorative here: the item's heading and alt text field describe it.
    return <img src={src} alt="" className="size-full object-cover" />;
  }
  if (draft.file || preview.isPending) return <Skeleton className="size-full rounded-none" />;
  return (
    <span className="flex size-full items-center justify-center text-fg-muted">
      <Icon name="image" className="size-6" />
    </span>
  );
}
