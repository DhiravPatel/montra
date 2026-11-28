import { Icon } from '@/shared/components/Icon';
import { Spinner } from '@/shared/components/Spinner';
import { useT } from '@/shared/i18n/I18nContext';
import { cx } from '@/shared/utils/cx';
import { useGiftPhoto } from '../api';

/** A gift's photo (signed link, kept in memory); a neutral tile without one. */
export function GiftPhoto({
  fileId,
  name,
  className,
}: {
  fileId: string | undefined;
  name: string;
  className?: string;
}) {
  const t = useT();
  const photo = useGiftPhoto(fileId, 'thumb');
  let content;
  if (!fileId) {
    content = <Icon name="gift" className="size-6 text-fg-muted" />;
  } else if (photo.isPending) {
    content = <Spinner label={t('gifts.photo.loading')} />;
  } else if (photo.data?.src) {
    content = (
      <img
        src={photo.data.src}
        alt={t('gifts.photo.alt', { name })}
        className="size-full object-cover"
      />
    );
  } else {
    content = (
      <span className="px-1 text-center text-xs text-fg-muted">{t('gifts.photo.unavailable')}</span>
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
