import { useT } from '@/shared/i18n/I18nContext';
import type { MessageKey } from '@/shared/i18n/types';
import { cx } from '@/shared/utils/cx';
import { delay } from './motion';
import { Words } from './Words';

interface SectionHeaderProps {
  /** The h2's id, referenced by the section's aria-labelledby. */
  titleId: string;
  eyebrow: MessageKey;
  title: MessageKey;
  body?: MessageKey;
  align?: 'start' | 'center';
  className?: string;
}

/** Eyebrow, a heading that reveals word by word, and the lede. */
export function SectionHeader({
  titleId,
  eyebrow,
  title,
  body,
  align = 'start',
  className,
}: SectionHeaderProps) {
  const t = useT();
  return (
    <div className={cx(align === 'center' && 'mx-auto max-w-3xl text-center', className)}>
      <p className={cx('ld-eyebrow ld-r', align === 'center' && 'justify-center')}>{t(eyebrow)}</p>
      <h2 id={titleId} className="ld-h2 mt-3" style={delay(1)}>
        <Words text={t(title)} />
      </h2>
      {body ? (
        <p className={cx('ld-lede ld-r mt-5', align === 'start' && 'max-w-xl')} style={delay(2)}>
          {t(body)}
        </p>
      ) : null}
    </div>
  );
}
