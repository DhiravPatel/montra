import { type CSSProperties, useRef, useState } from 'react';
import { Button } from '@/shared/components/Button';
import { Icon } from '@/shared/components/Icon';
import { Skeleton } from '@/shared/components/Skeleton';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import {
  imageAlt,
  imageRef,
  imageScanProblem,
  useCommunityImage,
  withheldImageCount,
} from '../media';
import type { Post } from '../types';
import { type GalleryImage, ImageLightbox } from './ImageLightbox';

/** A single image keeps its shape within these bounds (very tall or wide photos are cropped in the grid). */
const MIN_RATIO = 3 / 4;
const MAX_RATIO = 2;

function ratioOf(image: GalleryImage): number | null {
  if (!image.width || !image.height) return null;
  return Math.min(MAX_RATIO, Math.max(MIN_RATIO, image.width / image.height));
}

/** Tile shape: one image uses its own proportions (no layout shift); several share a grid. */
function tileStyle(image: GalleryImage, count: number, index: number): CSSProperties {
  if (count === 1) return { aspectRatio: String(ratioOf(image) ?? 4 / 3) };
  if (count === 3 && index === 0) return { aspectRatio: '2 / 1' };
  return { aspectRatio: '4 / 3' };
}

/**
 * A post's images in a responsive grid (one to four), each loaded through
 * its short-lived link with a skeleton while loading and a retry when it
 * fails. Selecting an image opens the full view. `compact` is the smaller
 * grid used in the moderators' report queue.
 */
export function ImageGallery({
  images,
  label,
  compact = false,
}: {
  images: readonly GalleryImage[];
  /** Accessible name of the list. */
  label: string;
  compact?: boolean;
}) {
  const ordered = [...images].sort((a, b) => a.position - b.position);
  const count = ordered.length;
  const [open, setOpen] = useState<number | null>(null);
  const openers = useRef<(HTMLButtonElement | null)[]>([]);
  if (count === 0) return null;
  return (
    <>
      <ul
        aria-label={label}
        className={cx(
          'grid gap-2',
          compact ? 'max-w-md grid-cols-4' : count === 1 ? 'grid-cols-1' : 'grid-cols-2',
        )}
      >
        {ordered.map((image, index) => (
          <GalleryTile
            key={image.file_id}
            image={image}
            index={index}
            count={count}
            compact={compact}
            openerRef={(element) => {
              openers.current[index] = element;
            }}
            onOpen={() => {
              setOpen(index);
            }}
          />
        ))}
      </ul>
      <ImageLightbox
        images={ordered}
        index={open}
        onIndexChange={setOpen}
        onClose={() => {
          setOpen(null);
        }}
        returnFocus={(index) => openers.current[index] ?? openers.current.find(Boolean) ?? null}
      />
    </>
  );
}

function GalleryTile({
  image,
  index,
  count,
  compact,
  openerRef,
  onOpen,
}: {
  image: GalleryImage;
  index: number;
  count: number;
  compact: boolean;
  openerRef: (element: HTMLButtonElement | null) => void;
  onOpen: () => void;
}) {
  const t = useT();
  // Compact grids show small squares: the thumb variant; full tiles the preview.
  const preview = useCommunityImage(image.file_id, true, compact ? 'thumb' : 'preview');
  const [broken, setBroken] = useState(false);
  const name = imageRef(index, count, t);
  const failed = preview.isError || broken || (preview.isSuccess && !preview.data.src);
  const src = !failed && preview.isSuccess ? preview.data.src : null;
  // A file that is not clean (still being checked, blocked or unchecked) says so.
  const scan = preview.isError ? imageScanProblem(preview.error, t) : null;
  return (
    <li
      className={cx(
        'relative overflow-hidden rounded-lg border border-line bg-surface-muted',
        !compact && count === 3 && index === 0 && 'col-span-2',
        !compact && count === 1 && 'max-h-[28rem]',
      )}
      style={compact ? { aspectRatio: '1 / 1' } : tileStyle(image, count, index)}
    >
      {src ? (
        <>
          <img
            src={src}
            alt={imageAlt(image, index, count, t)}
            width={image.width}
            height={image.height}
            className="absolute inset-0 size-full object-cover"
            onError={() => {
              setBroken(true);
            }}
          />
          <button
            ref={openerRef}
            type="button"
            aria-label={t('communities.media.open', { image: name })}
            className="absolute inset-0 size-full cursor-zoom-in rounded-lg focus-visible:outline-3 focus-visible:-outline-offset-3 focus-visible:outline-focus"
            onClick={onOpen}
          />
        </>
      ) : failed ? (
        <div className="absolute inset-0 flex flex-col items-center justify-center gap-2 p-2 text-center">
          <Icon name={scan ? 'alert-circle' : 'image'} className="size-5 text-fg-muted" />
          <p className={compact ? 'sr-only' : 'text-sm text-fg-muted'}>
            {scan?.message ?? t('communities.media.tileError')}
          </p>
          {scan && !scan.retry ? null : (
            <Button
              variant="secondary"
              size="sm"
              aria-label={t('communities.media.retryLoad', { image: name })}
              loading={preview.isFetching}
              onClick={() => {
                setBroken(false);
                void preview.refetch();
              }}
            >
              <Icon name="refresh" className="size-4" />
              {compact ? null : t('common.retry')}
            </Button>
          )}
        </div>
      ) : (
        <div role="status" className="absolute inset-0">
          <span className="sr-only">{t('communities.media.loadingNamed', { image: name })}</span>
          <Skeleton className="size-full rounded-none" />
        </div>
      )}
    </li>
  );
}

/**
 * A post's images as the viewer may see them. Images moderators withheld
 * (hidden or removed post) are counted in a notice; moderators, and the
 * author of a hidden post, see the images labelled as hidden or removed.
 */
export function PostImages({
  post,
  compact = false,
}: {
  post: Pick<Post, 'images' | 'image_count' | 'status' | 'mine'>;
  compact?: boolean;
}) {
  const t = useT();
  const withheld = withheldImageCount(post);
  const count = post.images.length;
  if (count === 0 && withheld === 0) return null;
  const moderated = count > 0 && (post.status === 'hidden' || post.status === 'removed');
  let moderatedNote: string | null = null;
  if (moderated && post.status === 'hidden') {
    moderatedNote = post.mine
      ? t('communities.media.hiddenMine', { count })
      : t('communities.media.hiddenOthers', { count });
  } else if (moderated) {
    moderatedNote = t('communities.media.removedVisible', { count });
  }
  return (
    <div className="space-y-2">
      {moderatedNote ? (
        <p className="flex items-start gap-1.5 text-sm font-medium text-warning">
          <Icon name="eye-off" className="mt-0.5 size-4 shrink-0" />
          <span>{moderatedNote}</span>
        </p>
      ) : null}
      <ImageGallery
        images={post.images}
        compact={compact}
        label={t('communities.media.galleryLabel', { count })}
      />
      {withheld > 0 ? (
        <p className="flex items-center gap-2 rounded-lg border border-dashed border-line-strong px-3 py-2.5 text-sm text-fg-muted">
          <Icon name="eye-off" className="size-4 shrink-0" />
          <span>
            {post.status === 'removed'
              ? t('communities.media.withheldRemoved', { count: withheld })
              : t('communities.media.withheldHidden', { count: withheld })}
          </span>
        </p>
      ) : null}
    </div>
  );
}
