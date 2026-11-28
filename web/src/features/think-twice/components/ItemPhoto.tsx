import { Icon } from '@/shared/components/Icon';
import { Spinner } from '@/shared/components/Spinner';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { useItemPhoto } from '../api';

interface ItemPhotoProps {
  fileId: string | undefined;
  /** The item's name, for the image's text alternative. */
  name: string;
  variant?: 'thumb' | 'preview';
  className?: string;
}

/** The item's photo (signed link, kept in memory); a neutral tile without one. */
export function ItemPhoto({ fileId, name, variant = 'thumb', className }: ItemPhotoProps) {
  const t = useT();
  const photo = useItemPhoto(fileId, variant);
  let content;
  if (!fileId) {
    content = <Icon name="shopping-bag" className="size-6 text-fg-muted" />;
  } else if (photo.isPending) {
    content = <Spinner label={t('thinkTwice.photo.loading')} />;
  } else if (photo.data?.src) {
    content = (
      <img
        src={photo.data.src}
        alt={t('thinkTwice.photo.alt', { name })}
        className="size-full object-cover"
      />
    );
  } else {
    content = (
      <span className="px-1 text-center text-xs text-fg-muted">
        {t('thinkTwice.photo.unavailable')}
      </span>
    );
  }
  return (
    <div
      className={cx(
        'flex shrink-0 items-center justify-center overflow-hidden rounded-lg bg-surface-muted ring-1 ring-line',
        className,
      )}
    >
      {content}
    </div>
  );
}
