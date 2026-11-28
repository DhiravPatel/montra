import * as RadixDialog from '@radix-ui/react-dialog';
import { type KeyboardEvent, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { IconButton } from '@/shared/components/IconButton';
import { Skeleton } from '@/shared/components/Skeleton';
import { ErrorState, LoadingState } from '@/shared/components/states';
import { useT } from '@/shared/i18n/I18nContext';
import { imageAlt, imageLabel, imageScanProblem, useCommunityImage } from '../media';

/** What a gallery needs of an image (post images and reported posts' images alike). */
export interface GalleryImage {
  file_id: string;
  position: number;
  alt_text?: string | undefined;
  width?: number | undefined;
  height?: number | undefined;
}

/**
 * Full view of a post's images (an accessible modal dialog): the image as
 * large as fits, its position as the title and its alt text as a visible
 * caption. Previous / Next buttons and the arrow keys move between images,
 * Escape closes, and focus returns to the image it was opened from (or the
 * one shown last).
 */
export function ImageLightbox({
  images,
  index,
  onIndexChange,
  onClose,
  returnFocus,
}: {
  images: readonly GalleryImage[];
  /** The image shown; null when closed. */
  index: number | null;
  onIndexChange: (index: number) => void;
  onClose: () => void;
  /** The element to focus after closing, for the image shown last. */
  returnFocus: (index: number) => HTMLElement | null;
}) {
  const t = useT();
  const count = images.length;
  const current = index === null ? null : (images[index] ?? null);
  // Remember the last image shown: `index` is already null while the dialog closes.
  const [lastIndex, setLastIndex] = useState(index ?? 0);
  if (index !== null && index !== lastIndex) setLastIndex(index);

  const go = (offset: -1 | 1) => {
    if (index === null) return;
    const next = index + offset;
    if (next >= 0 && next < count) onIndexChange(next);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === 'ArrowLeft') {
      event.preventDefault();
      go(-1);
    } else if (event.key === 'ArrowRight') {
      event.preventDefault();
      go(1);
    }
  };

  return (
    <RadixDialog.Root
      open={current !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <RadixDialog.Portal>
        <RadixDialog.Overlay className="fixed inset-0 z-40 bg-overlay" />
        <RadixDialog.Content
          className="fixed inset-2 z-50 mx-auto flex max-w-5xl flex-col gap-3 rounded-xl border border-line bg-surface p-4 text-fg shadow-overlay sm:inset-6"
          // Radix's focus scope sets its own onKeyDown on this element (Tab trapping), so the
          // arrow keys are read in the capture phase.
          onKeyDownCapture={onKeyDown}
          onCloseAutoFocus={(event) => {
            const target = returnFocus(lastIndex);
            if (target?.isConnected) {
              event.preventDefault();
              target.focus();
            }
          }}
        >
          {current && index !== null ? (
            <>
              <div className="flex items-start justify-between gap-3">
                <RadixDialog.Title className="text-lg font-semibold">
                  {imageLabel(index, count, t)}
                </RadixDialog.Title>
                <RadixDialog.Close asChild>
                  <IconButton icon="x" size="sm" label={t('common.close')} />
                </RadixDialog.Close>
              </div>
              <div className="flex min-h-0 flex-1 items-center justify-center">
                <LightboxImage
                  key={current.file_id}
                  image={current}
                  alt={imageAlt(current, index, count, t)}
                />
              </div>
              <RadixDialog.Description
                className={
                  current.alt_text?.trim()
                    ? 'text-sm break-words whitespace-pre-line text-fg'
                    : 'text-sm text-fg-muted italic'
                }
              >
                {current.alt_text?.trim() || t('communities.media.noAlt')}
              </RadixDialog.Description>
              {count > 1 ? (
                <div className="flex items-center justify-between gap-3">
                  <Button
                    variant="secondary"
                    size="sm"
                    // aria-disabled, not disabled: keyboard focus stays on the button at either end.
                    aria-disabled={index === 0 || undefined}
                    onClick={() => {
                      go(-1);
                    }}
                  >
                    <Icon name="chevron-left" className="size-4" />
                    {t('communities.media.previous')}
                  </Button>
                  <p className="text-sm text-fg-muted" aria-hidden="true">
                    {t('communities.media.keysHint')}
                  </p>
                  <Button
                    variant="secondary"
                    size="sm"
                    aria-disabled={index === count - 1 || undefined}
                    onClick={() => {
                      go(1);
                    }}
                  >
                    {t('communities.media.next')}
                    <Icon name="chevron-right" className="size-4" />
                  </Button>
                </div>
              ) : null}
            </>
          ) : null}
        </RadixDialog.Content>
      </RadixDialog.Portal>
    </RadixDialog.Root>
  );
}

function LightboxImage({ image, alt }: { image: GalleryImage; alt: string }) {
  const t = useT();
  const preview = useCommunityImage(image.file_id);
  const [broken, setBroken] = useState(false);
  if (preview.isPending) {
    return (
      <LoadingState label={t('communities.media.loading')}>
        <Skeleton className="h-64 w-80 max-w-full" />
      </LoadingState>
    );
  }
  if (preview.isError || broken || !preview.data.src) {
    // A file that is not clean (still being checked, blocked or unchecked) says so.
    const scan = preview.isError ? imageScanProblem(preview.error, t) : null;
    return (
      <ErrorState
        titleAs="p"
        title={t('communities.media.error')}
        error={preview.error}
        {...(scan ? { description: scan.message } : {})}
        retrying={preview.isFetching}
        // A blocked (infected) file is never served: trying again can't help.
        {...(scan && !scan.retry
          ? {}
          : {
              onRetry: () => {
                setBroken(false);
                void preview.refetch();
              },
            })}
      />
    );
  }
  return (
    <img
      src={preview.data.src}
      alt={alt}
      width={image.width}
      height={image.height}
      className="h-auto max-h-full w-auto max-w-full rounded-md object-contain"
      onError={() => {
        setBroken(true);
      }}
    />
  );
}
